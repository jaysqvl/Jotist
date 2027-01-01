# Changelog

## [3.4.0](https://github.com/jaysqvl/Jotist/compare/v3.3.0...v3.4.0) (2027-01-01)


### Features

- Transcribe from another machine with `jotist transcribe FILE`. It uploads the recording, runs it on your server and prints the transcript. Repeat an interrupted command to continue it.
- Find recordings from the CLI in their own **CLI** tab on the home page, with the computer that sent them. **Web** has the rest, and **All recordings** shows both.
- Use the CLI and its folder watcher on Windows, macOS and Linux. Each installs with one command from **Settings → CLI**.
- Choose a model by its profile: `jotist profiles list` shows your profiles, `--profile NAME` uses one, and `jotist profiles default NAME` changes the default.

### Bug Fixes

- Stopping the server during a transcription no longer hangs. The run is marked interrupted and can be resumed.
- The Transcribe buttons of a recording act on that recording, even while others are selected.
- Form controls no longer animate when your system asks for reduced motion.

### Security

- Build with Go 1.26.12, and update React Router, Vite and other dependencies with recent security fixes.

### Upgrading

- Update the CLI from **Settings → CLI** to get the new commands. Older CLIs keep working.
- If you use the folder watcher, restart it after the update with `sudo jotist stop` and `sudo jotist start`. Its log is now `/var/log/jotist-service.log`.
- Recordings that the CLI sent to an older server stay under **Web**.

See [CLI controls](https://github.com/jaysqvl/Jotist/blob/v3.4.0/docs/cli-controls.md) for all commands.

## [3.3.0](https://github.com/jaysqvl/Jotist/compare/v3.2.1...v3.3.0) (2026-11-19)


### API reference

- Open `/swagger/` after signing in to browse the API and copy cURL commands, including file uploads.
- Use **Quick checks** to try four read-only requests with your recordings and runs.
- Import the OpenAPI 3.1 specification into Postman. The events reference includes the required `job_id` and examples of stream messages.

## [3.2.1](https://github.com/jaysqvl/Jotist/compare/v3.2.0...v3.2.1) (2026-11-15)


### Bug Fixes

- Keep speaker names in place while you edit, and load the latest saved names when you open the editor.
- Follow the audio in both Compare panes. Click a timestamp in either run to play from there.
- Use the correct server paths in the Swagger spec and download it from the API reference.

### Security

- Build with Go 1.26.11 and update the Go networking dependency to v0.62.0.

## [3.2.0](https://github.com/jaysqvl/Jotist/compare/v3.1.0...v3.2.0) (2026-11-03)


### Features

- Run the CPU Docker image on Linux ARM64 as well as AMD64. Docker selects the matching image automatically, and the CLI installer now serves Linux ARM64 binaries.
- New profiles on ARM servers start with CPU settings and CPU Quick Add presets. Existing saved profiles and AMD64 GPU defaults are preserved.
- Qualify model runtimes and image publication natively on both CPU architectures. CUDA images continue to target AMD64.

### Upgrading

When moving between CPU architectures, retain your data and compatible model weights but use a separate directory for installed Python environments and native executables. See [ARM64 support and qualification limits](https://github.com/jaysqvl/Jotist/blob/v3.2.0/docs/arm64.md).

## [3.1.0](https://github.com/jaysqvl/Jotist/compare/v3.0.1...v3.1.0) (2026-11-02)


### Features

* **models:** add weight downloads and profile details in Settings ([#54](https://github.com/jaysqvl/Jotist/issues/54)) ([aca7cad](https://github.com/jaysqvl/Jotist/commit/aca7cad16c3c363837bfb45473a2ab8a7b7b5765))

## [3.0.1](https://github.com/jaysqvl/Jotist/compare/v3.0.0...v3.0.1) (2026-11-02)


### Bug fixes

* Fix installed apps showing an outdated interface after a server upgrade, including missing model-storage controls. [Details](https://github.com/jaysqvl/Jotist/pull/52).

## [3.0.0](https://github.com/jaysqvl/Jotist/compare/v2.3.2...v3.0.0) (2026-11-02)

### Changes

- Automatically remove unused downloaded model weights after 14 days by default. Change the retention period or turn cleanup off in Settings → Models.
- Mark individual models **Keep downloaded** to protect them from automatic cleanup and manual cache clears.
- Preview eligible models before clearing their downloaded weights. Active models stay protected; ordinary profiles download missing weights when needed. Recordings, profiles and run history remain available.
- Update build and model-runtime dependencies with coordinated security fixes.

### Upgrade notes

- Native model runtimes now require Python 3.11 or newer; DiariZen requires Python 3.12. Docker continues to use Python 3.12.
- Managed runtimes refresh their dependency locks on first use. Older managed Pyannote environments move from Python 3.10 to 3.12 automatically, preserving downloaded weights.

[Full changes](https://github.com/jaysqvl/Jotist/compare/v2.3.2...v3.0.0)

## [2.3.2](https://github.com/jaysqvl/Jotist/compare/v2.3.1...v2.3.2) (2026-10-10)


### Fixes

- Fix downloaded Hugging Face models incorrectly appearing as audit-only when their cache includes repository file listings.
- Show each model inspection warning once, while retaining checks that prevent unsafe removal.

## [2.3.1](https://github.com/jaysqvl/Jotist/compare/v2.3.0...v2.3.1) (2026-10-10)


### Bug Fixes

* **ci:** promote releases after reused validation ([#39](https://github.com/jaysqvl/Jotist/issues/39)) ([22f9ae4](https://github.com/jaysqvl/Jotist/commit/22f9ae45d3e3e94bb017eb2a05439e6bde4659e6))

## [2.3.0](https://github.com/jaysqvl/Jotist/compare/v2.2.0...v2.3.0) (2026-10-10)


### Features

* manage cached models and harden release qualification ([#37](https://github.com/jaysqvl/Jotist/issues/37)) ([60abc89](https://github.com/jaysqvl/Jotist/commit/60abc89f3c5d5e1d0f67f26dd32248f77e5254cc))

## [2.2.0](https://github.com/jaysqvl/Jotist/compare/v2.1.0...v2.2.0) (2026-10-02)


- Choose Standard, Strong, or Aggressive recovery in Settings, with matching optional overrides for profiles and individual runs. Retry limits and delays also govern recovery inside model workers.
- Automatic recovery and reuse of compatible completed stages are enabled by default. Existing preferences, saved profiles, and queued run settings are preserved.
- Quick Add offers GPU presets first and inherits global recovery settings. New custom runs also start with global settings instead of carrying over an earlier run's overrides.
- The CLI installation command connects to the server you are viewing.

[Full changes](https://github.com/jaysqvl/Jotist/compare/v2.1.0...v2.2.0)

## [2.1.0](https://github.com/jaysqvl/Jotist/compare/v2.0.0...v2.1.0) (2026-10-02)


- Search saved profiles when adding a run, running again, or transcribing in bulk. Filter by language and sort by published WER, memory estimates, name, or recent updates.
- Remember the selected profile, language filter, and sort order in your browser for each account. Existing profiles and their saved settings are preserved.

[Full changes](https://github.com/jaysqvl/Jotist/compare/v2.0.0...v2.1.0)

## [2.0.0](https://github.com/jaysqvl/Jotist/compare/v1.9.0...v2.0.0) (2026-10-02)

- Install and run the CLI as `jotist`. Configuration uses `~/.jotist.yaml` and
  `JOTIST_*` variables, and the watcher service is `jotist-watcher`.
- New containers and archives use `jotist-server` and default to `jotist.db`.
  Existing installations must retain their data and signing secret, migrate
  configuration and scripts, and sign in again. There are no Scriberr aliases
  or automatic fallbacks; follow the [migration guide](https://github.com/jaysqvl/Jotist/blob/v2.0.0/docs/jotist-migration.md).
- Jotist names now cover installers, CLI downloads, browser storage, webhooks,
  runtime messages, and source modules.

## [1.9.0](https://github.com/jaysqvl/Jotist/compare/v1.8.0...v1.9.0) (2026-10-02)


- Configure automatic recovery globally in Settings, with optional overrides per
  transcription profile.
- See jobs across recordings in one queue, including recording names, waiting
  targets, and numbered stage progress. Expand the two queued rows to see all jobs.
- Improve mobile recording controls, run selection, and model browsing. Detailed
  run statistics and diagnostics are available in Settings → Statistics.
- Use the complete transcription and diarization model selectors, with referenced
  publisher benchmarks and local timing and GPU memory observations.

The queue now defaults to one simultaneous recording. Change the limit in
Settings; an existing `QUEUE_WORKERS` environment override still takes precedence.
Saved recordings, profiles, preferences, and run history are retained. Stage
numbers are recorded for new runs; older runs without those fields keep their
stage labels.

## [1.8.0](https://github.com/jaysqvl/Jotist/compare/v1.7.6...v1.8.0) (2026-09-29)


### Features

* supervise active transcriptions and clarify run evidence ([d833578](https://github.com/jaysqvl/Jotist/commit/d8335780e0a0d8913f1e6bd442ba57c0ed5350fc))

## [1.7.6](https://github.com/jaysqvl/Jotist/compare/v1.7.5...v1.7.6) (2026-09-27)

- Prevent shared Qwen word alignment from failing a recording when a predicted
  timestamp falls beyond its audio window. Timestamp decoding now selects only
  times within the supplied audio while preserving the recognized text.
- Include the affected window number in alignment errors. This applies to
  LocalASR, legacy Voxtral, and VibeVoice BitNet paths using the shared aligner.

Start a new run after upgrading to use the corrected runtime. Existing failed
runs and their saved recognition text remain available; checkpoint reuse requires
compatible runtime identities. See the [full changes](https://github.com/jaysqvl/Jotist/compare/v1.7.5...v1.7.6).

## [1.7.5](https://github.com/jaysqvl/Jotist/compare/v1.7.4...v1.7.5) (2026-09-27)

- Require every registered ASR and diarization adapter to declare and test its
  durable-result and generation-completion behavior.
- Preserve WhisperX recognition before alignment and inline speaker assignment,
  and preserve VibeVoice BitNet recognition before word alignment.
- Give generated local ASR models a generous duration-based Auto token budget;
  retry or split only a truncated window. Canary-Qwen now uses the same
  completion-aware default with bounded retries and chunk splitting.

Explicit nonzero token limits remain fixed. Bounded recovery still fails rather
than publishing an incomplete transcript. See [recoverable transcription](https://github.com/jaysqvl/Jotist/blob/v1.7.5/docs/recoverable-transcription.md)
and [the full changes](https://github.com/jaysqvl/Jotist/compare/v1.7.4...v1.7.5).

## [1.7.4](https://github.com/jaysqvl/Jotist/compare/v1.7.3...v1.7.4) (2026-09-27)

- Keep completed local ASR recognition as a durable checkpoint before word
  alignment, and retry an isolated alignment failure once with identical
  quality settings.
- Pin the Cohere Transcribe and Qwen forced-aligner revisions, and preserve
  punctuation-only recognition windows with honest coarse timing instead of
  failing the complete meeting.

Rerun a failed transcription after upgrading. A run that failed on v1.7.3 has
no recognition checkpoint and must recognize the recording once; future
alignment retries reuse the saved recognition result. See the
[full changes](https://github.com/jaysqvl/Jotist/compare/v1.7.3...v1.7.4).

## [1.7.3](https://github.com/jaysqvl/Jotist/compare/v1.7.2...v1.7.3) (2026-09-22)

- Recover a Cohere Auto decoder cutoff by splitting only the affected audio window and retrying its two parts. Explicit token limits remain fixed.

Rerun an existing failed transcription to use this fix. If either shorter part still reaches the decoder limit, the run fails rather than saving incomplete text. Combined recognition stages do not checkpoint individual windows. See [recoverable transcription](https://github.com/jaysqvl/Jotist/blob/v1.7.3/docs/recoverable-transcription.md).

## [1.7.2](https://github.com/jaysqvl/Jotist/compare/v1.7.1...v1.7.2) (2026-09-22)

- Restore saved CPU Canary profiles and make recovery controls easier to use.
- Show word-aligned transcripts as readable speaker turns, without repeated words, and clarify the models recorded for each run.
- Retry Cohere Auto token cutoffs within the model's decoder limit and report the failed audio window if a cutoff persists.
- Update speaker memory guidance using NAS measurements.

Back up existing data and model environments before upgrading. A window that reaches the model's decoder limit still fails rather than publishing incomplete text; combined recognition stages have no per-window checkpoint. See [recoverable transcription](https://github.com/jaysqvl/Jotist/blob/v1.7.2/docs/recoverable-transcription.md).

## [1.7.1](https://github.com/jaysqvl/Jotist/compare/v1.7.0...v1.7.1) (2026-09-14)

- Move container files to `deploy/` and remove unused assets and editor files.
- Keep web tooling with each app and check Compose configurations in CI.

Alternate Compose commands now need `--project-directory .` from the repository root. Keep the same project name and storage mappings; see the [deployment guide](https://github.com/jaysqvl/Jotist/blob/v1.7.1/deploy/README.md). Use `make build` instead of the root `build.sh`. Application behavior and model runtimes are unchanged.

## [1.7.0](https://github.com/jaysqvl/Jotist/compare/v1.6.1...v1.7.0) (2026-09-14)

- Introduce Jotist's name, indigo styling, and independent releases.
- Add more local models, saved profiles, meeting context, and vocabulary settings.
- Compare multiple transcription runs, queue profiles, and recover supported runs from checkpoints.
- Fix session refresh, upload retries, recording deletion, and audio playback.
- Update model dependencies and improve upgrades of existing model environments.

Back up existing data and model environments before upgrading; the `scriberr` CLI remains compatible. See the [migration guide](https://github.com/jaysqvl/Jotist/blob/v1.7.0/docs/jotist-migration.md).

NLTK's advisory remains unpatched, with narrowly reviewed [dependency exceptions](https://github.com/jaysqvl/Jotist/blob/v1.7.0/scripts/python-adapter-audit-policy.json). Model workers share the app's permissions; Blackwell inference remains unverified. Model weights have [separate license terms](https://github.com/jaysqvl/Jotist/blob/v1.7.0/THIRD_PARTY_NOTICES.md).

## [1.6.1](https://github.com/jaysqvl/Jotist/compare/v1.6.0...v1.6.1) (2026-09-05)


### Bug Fixes

* **audio:** restore streaming and responsive layouts ([912a67e](https://github.com/jaysqvl/Jotist/commit/912a67ed225d489c82c81d09d29719df3d26594c))

## [1.6.0](https://github.com/jaysqvl/Jotist/compare/v1.5.17...v1.6.0) (2026-09-05)


### Features

* **queue:** add sequential transcription runs ([ccc8f46](https://github.com/jaysqvl/Jotist/commit/ccc8f46f68fd994140b883212f789756ef8cd65f))


### Bug Fixes

* **transcription:** harden execution lifecycle ([90df973](https://github.com/jaysqvl/Jotist/commit/90df9735015a0ef1f594ed9401e97baf0729aa31))
* **transcription:** prevent blank TXT and SRT downloads ([39f9ac9](https://github.com/jaysqvl/Jotist/commit/39f9ac99abf993691546be97b1c1d9a07bf3a031))
