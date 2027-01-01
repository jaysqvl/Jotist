# Recoverable transcription: current implementation and operations

Implementation status: 2026-10-02. This guide describes recoverable transcription and unified automatic recovery in the working tree, following the [technical design](design/adaptive-transcription-pipeline.md). Real Canary CPU/GPU qualification is documented separately in [the qualification report](canary-stage-qualification.md). Production deployment remains separate.

## What is recoverable today

The normal database-backed service saves completed adapter results before a downstream stage runs. Checkpoints are private serialized results, separate from downloaded model weights and GPU memory.

| Boundary | Current behavior |
| --- | --- |
| WhisperX | Recognition, optional phoneme alignment, and optional inline Pyannote speaker assignment are separate workers and checkpoints. Alignment or speaker failure preserves the latest completed upstream result. |
| Canary | Native recognition and CTC alignment are separate workers and checkpoints. The recognition checkpoint retains hypotheses, cut/sample identities and partial text. |
| Local ASR catalogue and legacy Voxtral alias | All 12 catalogue entries checkpoint recognition before optional Qwen forced alignment. Granite Speech 4.1 Plus already emits native word timestamps and therefore has recognition only. |
| VibeVoice ASR BitNet | Its CPU recognizer checkpoints before optional Qwen forced alignment. The recognizer and aligner are never resident together. |
| Parakeet | One recognition worker emits native timestamps. Its completed result is durable, but there is no artificial second stage. |
| Canary-Qwen | One bounded, chunked recognition worker uses completion-aware generation. Its completed result is durable; individual audio chunks are not separate checkpoints. |
| OpenAI Whisper API | One remote request is the atomic recognition boundary. A successful response is durable; the hosted request has no internal local stage to resume. |
| Standalone speaker diarization | An independent checkpoint after the diarizer returns; a failure here preserves an already completed recognition result. |
| Multiple audio tracks | Separate `track-<hashed track identity>.…` nodes under the exact parent execution. Completed tracks retain their selections when the parent resumes. |
| Preparation and final assembly | Source/prepared audio are hashed; preprocessing can run again. Final speaker assignment/assembly and publication use completed results, without a separately advertised recoverable stage. |

Canary preserves its native recognition chunking, timestamp prompt and numerical policy. Its separate CTC stage starts with the recorded native chunk batch and FP32 precision. Disabling timestamps skips any optional alignment stage. The recovery view chooses the furthest completed stage for a track and retains recognition if a later stage fails. Distinct audio tracks are never deduplicated merely because their words match.

Executions and stages have distinct identities. An attempt commits only while its exact execution generation remains authorized, uncancelled and within its saved deadline. Cancellation fences stale writers before their processes stop. A generation change alone does not authorize overlapping attempts: the previous attempt must have stopped and been terminalized.

### Cohere audio preparation

Cohere automatically uses the shared speech detection hook before recognition. This is normal model execution and does not require Strong recovery. The pinned Silero VAD 6.2.3 TorchScript detector runs on the resolved recognition device, then unloads before the recognizer loads. Required detection failures stop with an audio preparation diagnostic; the worker does not silently retry unfiltered audio.

Recognition consumes padded speech ranges on the original timeline, bounded by the existing model window setting. Jotist keeps the full prepared waveform for word alignment and speaker diarization; it does not concatenate speech or shift timestamps. The versioned contract retains short detected utterances, adds 500 ms of context on each side, and merges nearby ranges. It uses a speech classifier rather than an amplitude cutoff. WhisperX continues using its own internal VAD; other recognizers retain their current preparation.

Detector implementation, asset checksum and settings are included in checkpoint compatibility. Existing results remain intact, but a result made without this preparation cannot satisfy a new Cohere recognition stage. Compatible completed recognition results still skip inference.

Cohere's publisher recommends VAD for hallucinations on quiet background noise ([model limitations](https://huggingface.co/CohereLabs/cohere-transcribe-03-2026#limitations)). Detection can still miss speech or classify noise as speech, so completion alone is not an accuracy guarantee. Decoder end-marker validation and the existing recovery permissions remain in force.

## Automatic recovery, scheduling and limits

Settings → Transcription has one global Automatic recovery switch and a strength:

| Strength | Permitted actions |
| --- | --- |
| Standard | Retry an eligible failed stage with the same settings; reduce only adapter-qualified batches. Keep the selected device and audio context. |
| Strong | Standard, plus qualified shorter stage windows and supported model-internal window splits or native timing repairs. These may change context and output. |
| Aggressive | Strong, then an eligible CPU fallback after permitted GPU candidates are exhausted. Use a declared supported CPU precision (FP32 by default); saved device locks still win. |

Stage separation, model unloading, GPU admission and saving completed stages are normal execution behavior wherever supported. Turning recovery off stops automatic retries; it does not disable those boundaries.

New runs inherit global settings unless their profile or request explicitly selects an override. Older profiles without a policy source also inherit when a **new** run is admitted, without rewriting the profile or original execution rows. Queued runs and manual resumes retain their saved policy. Each profile/run override uses the same switch and strengths; optional stage constraints may narrow the permissions.

The configurable retry budget is shared by durable stage retries **and** decoder/window/timing recovery inside a model worker. Backoff doubles up to the saved maximum, and cancellation stops the supervised worker group. The default budgets are three for Standard, five for Strong and six for Aggressive; a customized limit remains explicit. Exact nonzero token limits remain exact. Auto token-budget expansion can retry in Standard; changing the audio context or repairing native timing requires Strong/Aggressive and any saved stage grant. Worker actions are stored as bounded counters and safe action names, including on failed attempts. Run diagnostics distinguish stage retries from worker recovery and do not infer recovery merely from an enabled setting. Worker output changes are not learned as successful full-context capacity observations.

Recovery evidence must be saved before another automatic attempt. If an interrupted invocation has no saved worker evidence, a manual resume can run once with automatic retries disabled; it cannot replenish an unknown retry budget. Historical plans without a saved strength retain their older worker behavior.

The following modes remain compatible with immutable historical plans; the UI no longer asks users to choose numbered levels:

| `recovery_mode` | Automatic behavior |
| --- | --- |
| `fixed` | Checkpoints, strict reuse and shared GPU admission. No automatic device, precision, batch or window change. |
| `stage_management` | The same behavior plus one eligible cleanup retry following structured CUDA memory/runtime failure, using the same settings. |
| `batch_management` | Adds up to two adapter-qualified smaller batches within the configured minimum. |
| `cpu_fallback` | Adds one CPU attempt for each explicitly allowed, unlocked stage, with a selected supported CPU precision. |
| `shorter_windows` | Adds up to two explicitly selected, qualified windows with validated overlap/stitching, after permitted full-window capacity attempts are exhausted. |
| Empty or omitted in an existing execution | Preserves that execution's legacy Auto behavior, including its eligible CUDA-to-CPU FP32 retry. New admissions resolve global settings. |

For explicit plans, Auto resolves against the saved GPU inventory and preserves the requested starting precision. CPU fallback requires Aggressive recovery, or an eligible historical mode, plus any saved stage constraints; a device lock prevents it. Fixed mode executes saved concrete overrides without further adaptation. Unsupported CPU precision is rejected rather than silently converted. Models, language, prompts, vocabulary, decoding, VAD and speaker settings are not adaptive controls. Legacy Auto retains its existing GPU-to-CPU FP32 behavior; a Canary recognition fallback also keeps subsequent legacy alignment on CPU.

Generation completion follows an explicit contract for every adapter that exposes `max_new_tokens`:

- Local generated decoders use a duration-based Auto budget of at least 1,024 output tokens when `max_new_tokens=0` and require the backend's completion marker. If an Auto window still reaches its cap, only that window is divided once near a quiet midpoint and both halves are retried. An explicit nonzero value remains exact. CTC, transducer and realtime architectures do not expose an artificial output-token cap.
- Local Cohere starts at 768 output tokens per audio window when the decoder advertises enough context and retries a cutoff once, up to 1000 tokens or 24 below its advertised sequence length. If it still reaches the limit, Auto divides only that window once near a quiet midpoint and tries both parts. All samples are retained and each part is aligned separately.
- Canary-Qwen Auto uses audio duration to choose 512–2048 tokens per chunk. A missing EOS marker triggers a larger retry and then bounded recursive splitting of only the affected chunk. A nonzero value is an exact cap and fails closed on truncation.
- VibeVoice BitNet uses its generous 16,384-token context budget and requires the patched native end marker before accepting output.

These generation rules use the same saved policy and remaining stage retry budget for new runs. No adapter currently checkpoints each recognition window or chunk, so a recognition failure reruns that recognition stage. A decoder that exhausts its bounded recovery fails instead of publishing partial text.

The server registration test asserts the exact production ASR and diarization adapter IDs. Every registered adapter must publish a resilience contract, every declared stage must be recoverable and versioned, and every adapter exposing `max_new_tokens` must publish a generation-completion policy. Adding, removing or replacing a registered model without updating and satisfying that matrix fails the test suite.

The current scheduler admits one Jotist GPU operation at a time, conservatively across all GPU ordinals. Queue workers, quick processing, track children and runtime preparation use that admission path. External applications remain outside this lock. Before launch, low measured headroom causes a bounded wait: the reserve is at least 1 GiB or 15% of capacity. CPU admission also checks host/cgroup headroom when available. Unavailable readings remain unknown and never create a fit guarantee.

Limits are currently code-defined:

- GPU admission waits at most ten minutes, bounded by the enclosing context.
- The new maximum ladder is initial → cleanup → two smaller batches → two shorter GPU windows → CPU. Standard stops before window changes; Strong stops before CPU. Historical saved modes keep their earlier CPU-before-window order. Unsupported, locked or unpermitted candidates are skipped. Worker recoveries consume the same configurable retry budget, and the durable seven-attempt ceiling spans resumes.
- Only structured CUDA OOM/runtime evidence authorizes GPU recovery; batch/window reductions require a capacity failure. CPU window reduction requires structured host allocator OOM. Dependency, model access, input, cancellation and deadline errors do not qualify.
- Confirmed external GPU contention does not justify reducing model context or learning a clean capacity result. Docker/NVML PID ownership uncertainty is recorded separately, permits the eligible recovery ladder, and prevents promotion.
- Each stage has a saved seven-attempt ceiling, including attempts across explicit resumes. A resume does not reset the count. Waiting attempts can consume an attempt number.
- Checkpoint persistence can be retried three times using the same attempt and output, without rerunning inference.
- Execution deadlines are inherited only when the caller supplies one. Ordinary queue and quick jobs have no default wall-clock deadline. Resume preserves any deadline already saved by an older or explicitly bounded execution.

Cancelled executions cannot resume. An expired deadline or exhausted attempt budget requires a new run; a new run can reuse only qualified compatible artifacts.

## Shared worker lifecycle and release checks

One process supervisor covers environment setup, recognition, alignment and speaker processing across the registered runtimes. SDK adapters still translate checkpoint formats, runtime calls and output schemas; they share stage parameter projection, cancellation, activity observation, resource collection, durable attempt recovery and strict output validation. Recognition receives a copy of the final request with later alignment/external-speaker work disabled. Native recognition keeps its speaker labels.

Worker and audio metadata commands use `processutil.Run`, `Output` or `CombinedOutput` with the supervised context. `Output` retains stdout separately so diagnostics cannot corrupt duration/metadata payloads. Calling an `exec.Cmd` output or run method directly bypasses that supervision; bounded GPU telemetry queries retain their own short query deadlines.

The Linux supervisor watches the exact worker and its descendants, including PID start identity, monotonic progress counters, CPU/disk activity and scheduling evidence. It stops a worker only after sustained observable inactivity; runnable or I/O-blocked work, contention and missing telemetry defer that decision. A GPU worker also requires confirmed device idleness. The configurable default is thirty idle minutes. There is no default two-hour or hidden twenty-four-hour execution cap. See [the policy and its limits](model-comparison.md#long-cpu-jobs).

Local decoder recovery remains bounded. Native timestamps outside a window can reuse the shared quiet-boundary split once, on the same model and device, for recognizers without native speaker identity. A naturally completed native speaker result with exactly one terminal untimed turn can use the existing forced aligner for that retained turn. Malformed middle content, generation cutoff and invalid timing remain failures. Both forms of recovery are reported as recovery, not ordinary completion; neither guesses an end timestamp or discards the terminal text.

PR and release validation run shared Python contracts, installed-runtime imports, dependency audits and the actual staged Whisper CPU path on a pinned small public speech fixture. The opt-in `TestRuntimeQualification` uses isolated temporary workers and a host reservation to serialize model restoration. Target checks reuse installed runtimes and cached models without modifying production environments or queue items. A changed backend still needs focused target inference where its behavior cannot be established by the shared gate.

These checks prove the exercised contracts and runtime paths. They do not establish word/speaker accuracy without a reviewed reference, every model's full-recording completion, or safe concurrent inference with unrelated applications.

## Exact reuse and fresh runs

Reuse is restricted to the same recording. Compatibility includes original/prepared audio hashes, preprocessing, relevant settings, adapter/runtime identity and numerical/device policy. Prompts and vocabulary affect the settings hash; credentials and callback destinations do not. Manifests contain hashes and controlled provenance, not credentials or raw prompts. Result files contain private transcript content and follow the recording's access boundary.

Cross-execution reuse currently requires a declared immutable model revision and a qualified runtime fingerprint, including the server binary and available lock/runtime files. An unresolved model revision is scoped to its original execution. Unqualified auxiliary alignment/diarization paths and hosted recognition do not receive cross-execution reuse. These conservative restrictions mean a valid earlier result may still require recomputation in a new run.

Same-execution resume uses its already selected immutable checkpoint after input/settings/runtime and integrity validation. A changed multi-track layout (track identities, names or offsets) requires a new execution. It does not silently switch to the newest result. A fresh run gets a distinct artifact ID even when its compatibility key matches an earlier run. Corrupt/missing selected data blocks that resume and requires recomputation through a new run.

`reuse_checkpoints` is an optional boolean. Omitted/`true` permits qualified reuse; `false` forces fresh artifacts without disabling persistence. Queue and immediate start/rerun requests accept this override when using a saved profile, without rewriting that profile. For example, the existing authenticated queue endpoint accepts:

```http
POST /api/v1/transcription/<recording-id>/queue
Content-Type: application/json

{"profile_id":"<saved-profile-id>","reuse_checkpoints":false}
```

## Storage configuration and cleanup

| Environment variable | Default | Meaning |
| --- | --- | --- |
| `CHECKPOINT_DIR` | `checkpoints` beside the configured transcript/output directory | Persistent checkpoint root. |
| `CHECKPOINT_MAX_BYTES` | `5368709120` (5 GiB) | Total checkpoint-file quota. Explicit `0` means unbounded; negative or invalid values are rejected. |

Place the root on persistent storage and retain it with the database. Moving only the database leaves missing checkpoint references. The directory layout uses a hash of the recording identity rather than a source filename:

```text
<root>/<recording-sha256>/<compatibility-sha256>/<checkpoint-uuid>/
    manifest.json
    result.json
    auxiliary-artifacts/  # when a caller supplies them
```

Files are written in a private temporary directory on the same filesystem, validated and flushed, then atomically renamed. The database advertises the checkpoint only after a fenced transaction succeeds. Checksums cover the manifest, result and every auxiliary file. Timestamp validation rejects missing/null/nonfinite/out-of-range bounds while preserving valid overlapping turns. Selected downstream artifacts also validate their upstream files.

A crash between rename and database commit leaves an unreferenced artifact, never a reusable database hit. Startup cleanup retries pending recording deletions and collects eligible storage. Default ages are 30 days for unreferenced committed artifacts and 24 hours for abandoned temporary/orphan artifacts. These ages are repository policy defaults, not additional environment variables. Quota pressure may collect eligible unreferenced artifacts sooner.

Retained execution selections, their upstream dependency closure and active attempts are protected. If protected data fills the quota, persistence fails clearly; it does not discard recoverable work or continue without its checkpoint. Startup collection can also block inference dispatch while the UI remains available. Increase the quota or delete recordings through the normal application flow, then restart with the corrected configuration. There is no dedicated public checkpoint-GC endpoint or periodic GC scheduler in this rollout.

Recording deletion first writes a durable tombstone to reject late commits, then removes that recording's derived files and references. A filesystem failure leaves retryable cleanup; the normal delete endpoint retains the original recording and asks the operator to retry. Startup retries tombstoned cleanup. Checkpoint GC never removes source audio, published transcripts or model-weight caches as a space remedy. A source-recording deletion remains the application's separate authorized operation.

## Restart, resume and publication

The shared Qwen word aligner restricts timestamp classes to the supplied audio
duration before selecting and repairing the model's predictions. Its full
timestamp vocabulary covers five minutes even when it receives a much shorter
window. Previously, an out-of-window prediction could exceed the post-decoding
tolerance and fail a complete meeting. The bounded decoding applies to both
staged and integrated LocalASR alignment, legacy Voxtral, and VibeVoice BitNet.
Recognition text and word coverage still pass the existing strict validation.
Alignment failures now include the affected window number without retaining
private transcript or library exception text.

The server holds an exclusive `<database path>.server.lock` lease. This supports one Jotist coordinator per deployment; multiple independent databases do not share GPU admission. File-lock acquisition alone does not prove old inference workers have exited.

On Linux, a verified clean shutdown or a changed boot/PID-namespace/PID-1 boundary supplies the current restart proof. An unclean restart inside the same process/container boundary can leave old workers unverified. In that case inference pauses while the UI remains accessible for inspection. Restart the container so its prior worker processes are terminated; a host-native deployment may require a host restart to establish a changed boundary. Do not remove the lease file to bypass this check. Broader multi-server coordination and independent orphan-process adoption are not implemented.

Stopping the server does not cancel a run that is still active. The run ends as interrupted, keeps its finished checkpoints and can be resumed after the next start. Only a user's cancellation is final.

The startup barrier runs before ordinary queue recovery and promotion. Interrupted executions remain visible and require explicit same-plan resume. The existing authenticated API exposes:

- `GET /api/v1/transcription/:id/runs/:run_id/recovery`: actual stages/attempts, resume eligibility and reason, and available partial transcript. Older executions have no retroactive checkpoints.
- `POST /api/v1/transcription/:id/runs/:run_id/resume`: resumes the exact saved execution/settings after ownership, deadline, budget and checkpoint checks. It accepts no quality/context overrides. Required credentials are resolved through the existing authorized configuration; changed settings require a new run.

Existing completed/pinned execution results and the last published transcript remain available while a replacement runs or fails. Requested output must exist before the new execution is published complete; successful publication clears any summary associated with the replaced transcript. Partial text can be viewed and downloaded from the selected run’s recovery panel. Stage states describe actual storage boundaries (`pending`, `waiting_for_resource`, `running`, `succeeded`, `retryable`, `blocked`, `failed`, `cancelled`, `interrupted`). Each immutable attempt records the actual device, precision, batch, window, overlap, stitching version, reason and measurements.

Quick transcription uses shared admission and temporary checkpointing during processing. After processing returns, it removes its temporary database/checkpoint state. It does not offer retained-run resume after completion. Queued and processing audio is protected from expiry; the six-hour result/file retention period starts when processing becomes terminal, with hourly expired-item cleanup. It is not a durable recording workflow.

Completion callbacks receive one durable dispatch claim per execution. A crash after the claim can lose delivery: this is not a transactional outbox. The existing webhook sender may make up to three HTTP attempts, so receivers should deduplicate by `metadata.execution_id` or the stable `Idempotency-Key: jotist-execution-<execution-id>` header. Partial results do not trigger completed-result callbacks.

## Learning, measured capacity and fixed profiles

Learning is optional per saved profile. Admission captures the exact profile revision, learning generation and selected immutable plan IDs before work is queued. Explicit parameter requests cannot forge that identity; editing a profile or promoting a later plan never changes an already admitted run. A stage that has begun keeps its immutable initial plan on resume, even if fresh capacity differs.

Observations contain controlled settings, hashes, workload buckets, duration/channels and measurements; they contain no transcript, prompt, token or audio path. Scope includes fixed settings, exact model artifacts/runtime, hardware and memory capacity, stage, source window and workload. A successful adapter result is not a WER measurement. Cache hits, imported/synthetic data, partial work, unknown ownership/measurements, cancellation and external contention do not establish clean learning evidence.

Promotion needs at least three eligible full-stage successes across at least two recordings, measured peak/time and a reserve of at least 1 GiB or 15% of capacity. A starting plan must still fit fresh available memory and current stage permissions. CPU plans use their own host/cgroup capacity domain while retaining the original fixed-settings identity. There is no silent model or precision substitution.

A learned shorter-window start additionally retains failure evidence for **every permitted full-window candidate**, including CPU when allowed. GPU and host proof must match the same fixed/runtime/model/hardware/workload identity and record the appropriate OOM. Selection requires fresh readings for every exhausted memory domain; missing readings, changed capacity, or more available memory than the retained failures return to the full-window plan. A successful shorter window alone cannot establish exhaustion or an accuracy improvement.

The profile's **Learning** view exposes observations, supporting plan IDs, selected plans and saved revisions. **Freeze** materializes the selected plan and inherited transcription context into a new fixed revision. **Reset** advances the learning generation and clears selection without erasing history. **Restore** creates a new revision from stored parameters. Actions use revision/generation compare-and-swap checks. Metadata-only profile edits preserve compatible selections; numerical/context changes invalidate them conservatively. Credentials remain governed by the saved/default token controls.

The authenticated profile endpoints are `GET /api/v1/profiles/:id/adaptive-policy`, `POST .../freeze-adaptive`, `POST .../reset-adaptive`, and `POST .../restore-revision`. Action bodies include positive `expected_revision` and `expected_generation`; Freeze also takes `plan_id`, Restore takes `revision`.

Linux sampling reports host/cgroup RAM, verified process RSS, device-wide GPU usage and verified process VRAM separately. Canary additionally emits process-owned RSS and PyTorch allocated/reserved peaks. Polling can miss brief allocations; PyTorch values exclude non-PyTorch/driver allocations. Container PID namespace uncertainty is shown explicitly and prevents learning promotion rather than being mislabeled external contention. Selector memory estimates remain separate from these measured attempts.

## Adapter qualification and validation

All controller levels are implemented. Controls are gated by concrete adapter declarations, not an assumed equivalence between similarly named batch/window arguments. Canary CTC currently qualifies native batch reduction to 1 and 20/10-second encoder windows with two seconds of context per side, unchanged full-cut Viterbi and exact frame-grid stitching. Other adapters expose their actual combined or diarization boundary and explicit CPU precision support; undeclared batch/window reductions remain unavailable.

Real public-audio Canary tests on the Ryzen 7 5700G/RTX 3060 verified original-versus-split parity, CPU/GPU CTC batch reduction, short inputs, reduced-window stitching and CPU alignment from a saved recognition artifact after an actual constrained GPU OOM. Reduced windows retained all words on those fixtures but shifted some word boundaries by up to 0.24 seconds. These fixtures are not long-meeting WER/DER benchmarks. See [exact results and memory figures](canary-stage-qualification.md).

Local automated coverage includes ownership/cancellation/deadline fences, atomic artifact failures, checksums/upstream integrity, quota/deletion cleanup, strict selected/fresh reuse, the complete seven-attempt ladder, resume after failed alignment/diarization, canonical stage settings, workload-scoped learning, mixed-domain exhaustion proof, immutable admission, freeze/reset/restore and profile revision conflicts. UI tests cover the selectable levels, qualified controls, measured/unknown memory presentation and learning actions. Rendered preview and final suite results are recorded in the task's completion report.

Operational limits: one coordinator per database/deployment, conservative global GPU admission, no independent orphan-worker adoption, and temporary quick-transcription results rather than retained-run resume. Production deployment and long-meeting accuracy/peak-memory evaluation remain separate activities.

### Completed validation, 2026-09-12

- Full Go package/test suite passed: `go test ./api-docs ./cmd/... ./internal/... ./pkg/... ./tests -count=1`.
- `go vet` passed across the same scope. Repository, API and transcription suites passed with `-race`; adapter/registry and GPU ownership classifier race checks also passed.
- Python contract suite passed: 62 tests and 23 subtests. Four existing NVIDIA hardware tests require separately installed local model environments and were not run successfully on the Mac; actual staged Canary CPU/GPU tests ran in the isolated NAS workers documented above.
- Frontend: 72 tests, full lint and production TypeScript/Vite/PWA build passed.
- LAN UI at `192.168.10.8:8193`: created and reopened a saved Level 4 profile, verified CPU permissions/window bounds and invalid-configuration save blocking, confirmed GPU selection updates precision defaults, and used the real Reset endpoint (generation 1 → 2). Desktop and 390×844 mobile learning/profile dialogs were rendered and inspected. Freeze/promotion and restore were verified by API/repository tests; the preview has no fabricated qualified observations.
- The preview uses its own database, no model workers, and explicitly synthetic recovery-demo text. Production data/configuration were not changed.
