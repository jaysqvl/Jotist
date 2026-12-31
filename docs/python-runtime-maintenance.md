# Python model runtime maintenance

Jotist uses a shared PyTorch implementation across its model adapters. Separate
Python environments isolate conflicting package requirements; they are not
security sandboxes. Several models already share each environment.

Preparation must refresh retained dependency graphs during coordinated security
updates, including environments whose recipes did not change. Readiness also
removes obsolete installed packages. Deployment acceptance requires testing the
actual preparation methods on retained environments in the published image;
manually deleting a copied lockfile does not establish that an upgrade works.

## Runtime groups

| Environment | Models/integration | Runtime baseline |
| --- | --- | --- |
| NVIDIA ASR | Canary, Parakeet, Sortformer | NeMo 3.0, Transformers 5.17 |
| Canary-Qwen | NeMo HF-SALM | NeMo 3.0, Transformers 5.17, PEFT 0.20 |
| Local ASR | Qwen3, Granite, Voxtral, Cohere, ARK, MOSS | Transformers 5.17, Accelerate 1.15 |
| WhisperX | Whisper recognition, alignment and diarization | Jotist compatibility port of WhisperX 3.8.7rc1 |
| Pyannote | Standard speaker diarization | pyannote.audio 4.0.7 |
| SUPlime | Optional research diarization | SUPlime 0.2, pyannote.audio 4.0.7 |
| DiariZen | Optional research diarization | Bundled DiariZen and its custom pyannote.audio |
| Model downloads | File prefetch only, no inference | Hugging Face Hub 1.31, filelock 4.3.0, tqdm 4.70.1; no Torch |

All seven inference environments pin PyTorch 2.14.0, TorchAudio 2.11.0, TorchCodec 0.16.0
and Hugging Face Hub 1.31.0. TorchAudio 2.11 uses PyTorch's stable ABI and supports
Torch 2.11 or later ([official compatibility table](https://docs.pytorch.org/audio/stable/installation.html)); their version numbers no longer need to match. Native
companion wheels must still come from the same CPU/CUDA index. WhisperX also
pins TorchVision 0.29.0.

The separate `model-downloads` helper is audited on Python 3.11 and 3.12, but
does not install/import Torch or exercise a native audio decoder. This exception
is specific to file prefetch; all inference groups retain their import/decode
checks. It uses the official Hub cache/locks and immutable revision resolution
without loading publisher model code. Direct NeMo/BitNet destinations share a
server lock with automatic preparation; their staging Hub cache lives on the
same environment mount so weights can be hardlinked rather than duplicated.
Both locations are included in storage/retention accounting.

Every environment that uses Lightning directly pins both `lightning` and
`pytorch-lightning` to 2.6.6. WhisperX and Canary-Qwen also directly pin NLTK
3.10.4. Successful resolution must select these versions; the verifier rejects
recipes that leave security pins to transitive resolution or keep an older
derived lockfile.

Python 3.12 supports all groups. DiariZen requires it. The other groups retain
Python 3.11 support. Native model runtimes require Python 3.11 or newer; Python
3.10 is no longer supported because its Pillow and filelock versions retain
unpatched advisories. The Docker images continue to use Python 3.12. Existing
managed Pyannote pins on 3.10 move to 3.12 before exact synchronization, while
supported 3.11/3.12 pins and custom interpreter requests are preserved. The
coordinated dependency generation refreshes old derived locks once. Modern PyTorch
wheels are unavailable for Intel macOS; run those workers on a supported Linux
host. CPU, CUDA 12.6 (`cu126`), and CUDA 13 (`cu130`) are the supported backends.
Torch 2.14 has no CUDA 12.8 wheel, so that configuration fails with migration
guidance. The Blackwell image uses CUDA 13.0 and requires a compatible NVIDIA
driver. Package resolution alone does not establish that a GPU architecture was
tested.

All container variants use Ubuntu 24.04 and its Python 3.12 packages. Runtime
image builds apply the distribution's available package updates before adding
audio and compiler dependencies. The compiler and Python development headers
remain available for first-use native builds. CI pulls the current base images
and bypasses the runtime stage cache so cached APT layers cannot retain old
security packages. The checksum-pinned uv 0.12.5 binary includes Quinn 0.11.15,
fixing [GHSA-4w2j-m93h-cj5j](https://github.com/advisories/GHSA-4w2j-m93h-cj5j)
in the older embedded QUIC implementation. Image vulnerability checks cover the actual installed
system packages and bundled binaries separately from the adapter audits.

### Kernel header applicability in image scans

Ubuntu's `linux-libc-dev` package supplies exported userspace headers needed by
the native compiler toolchain. Kernel implementation CVEs can be attributed to
that source package even though its installed payload has no kernel modules or
executables. This does not establish the security of the host's kernel.

`scripts/container-header-review.json` records the exact Ubuntu package PURL,
version, architecture, path manifest and individually reviewed CVE fix commits.
The current package is `6.8.0-163.163`.

The December 31 review compared the official AMD64 and ARM64 packages with the
previously reviewed `6.8.0-151.151` and matched their file paths and complete
payload hashes to all three built images. The installed paths are unchanged.
Five headers and the package changelog changed: the BPF header adds a field, the
PCI header names more error bits, the AMD64 KVM header drops a field, and two
headers change comments only. All three scans reported the same 401 findings,
337 of them new. None of the 1,848 mainline and stable commits cited for the new
findings changes an installed path, an exported header or a syscall table.
[Ubuntu security notice USN-9900-1](https://ubuntu.com/security/notices/USN-9900-1).

The November 15 review compared the official AMD64 and ARM64 packages with the
previously reviewed versions and matched their complete file hashes to the CI
images. The twelve changed
headers contain userspace API declarations, include order changes and comments.
The November 19 review matched the same package payload in all three CI images.
It checked 264 stable kernel commits cited for 45 additional findings against
both architectures' installed file manifests. None changed an exported
header or a shipped path. The netfilter header remains byte-identical, with
the kernel-only definition removed by the upstream export step.

The November 19 release build picked up Ubuntu's `6.8.0-151.151` package.
The official AMD64 and ARM64 archives matched the file paths and complete
payload hashes in all three built images. Only two headers and the package
changelog changed. The next-hop header adds a weight accessor and the PCI
header adds names for existing register constants. All 227 findings in each
build were already covered by the reviewed kernel fixes.
[Ubuntu security notice USN-9173-1](https://ubuntu.com/security/notices/USN-9173-1).

Each built image must independently verify its actual payload: 990 files on
AMD64 or 962 files on ARM64. They must be regular exported headers or the two
expected documentation files, with matching path and complete content hashes.
The ARM64 review is separate and bound to the exact shared upstream-fix set;
925 common payload files are byte-identical across both architectures, and its
37 additional files are exported ARM asm headers. A changed fix set invalidates
the ARM review until it is rechecked. `prepare_container_vex.py` then produces version-specific
[OpenVEX](https://trivy.dev/docs/latest/supply-chain/vex/file/) statements with
`vulnerable_code_not_present`. The original scan, actual file inspection,
generated VEX and final scan are retained together. The review expires on
2027-01-30. Changed package identity or payload, expired reviews, and missing
evidence fail qualification. New CVEs and findings on any other package retain
the HIGH/CRITICAL gate, including findings without an available fix. The image
gate runs before signed qualification and alias promotion.

## Coordinated compatibility changes

WhisperX and DiariZen contain small, explicitly documented compatibility ports.
Their immutable upstream revisions, original licenses, and changes are recorded
in their `vendor` directories. The custom DiariZen pyannote implementation is
required by its model architecture; replacing it with stock pyannote 4 would
change the implementation. Its surrounding runtime is upgraded, and checkpoint
loading uses restricted deserialization with scoped, known local types.

NeMo 3.0 requests Lightning <=2.4 and Hydra <=1.3.2, which retain published
vulnerabilities. The NVIDIA recipes explicitly override only these dependency
bounds, pinning Lightning and PyTorch Lightning 2.6.6 and Hydra 1.3.8. Hydra 1.3.8
also closes the unsafe YAML target gap in GHSA-wf6j-7hvr-gr93 while retaining the
mutable target-policy fix. This is a
Jotist-maintained compatibility choice, not a claim that the stock NeMo metadata
supports these versions. Native imports and actual inference must be repeated
when these bounds change. The two-file OneLogger Lightning integration is
bundled with a matching `save_checkpoint` signature; its implementation and
override validation remain intact. A version-checked bootstrap also supplies a
fail-closed placeholder for the removed Neptune logger that NeMo imports eagerly.
Requesting that retired integration raises an error; inference does not enable
it. Original licenses are included in
`THIRD_PARTY_NOTICES.md`.

## Upgrading an existing environment

A hash marker identifies each managed runtime's embedded project definition,
reconciled Python pin and dependency generation. On first adoption, or when any
of these changes, preparation removes the derived `uv.lock` so uv resolves the
updated recipe. The marker is written atomically. uv synchronizes the existing
environment and may rebuild it
when its Python interpreter changes. Downloaded models and application data are
preserved; ordinary preparation with unchanged inputs retains the resolved lock
rather than refreshing all dependencies on every restart.

Advance `pythonRuntimeDependencyGeneration` in
`internal/transcription/adapters/adapter_python_environment.go` for coordinated
transitive security updates, even when a runtime's direct requirements remain
unchanged. A previously valid project/pin marker must not preserve old
transitive versions through that update. Keep the generation stable for ordinary
application releases, and qualify all affected runtime groups after advancing it.

Readiness synchronizes the installed environment exactly. Where readiness uses
`uv run`, it passes `--exact`, removing packages that are no longer part of the
resolved environment instead of leaving old orphan distributions importable.
This applies even when an earlier attempt already rewrote the project file:
the adoption/hash marker still requires the lock migration. A failed preparation
does not establish readiness and must not be accepted for deployment.

## Checks required for a runtime update

1. Update the full runtime group, including companion wheel indexes and local
   compatibility packages. Do not merge isolated Torch or Transformers bumps
   while their dependent packages still require incompatible versions.
2. Run `python scripts/verify-python-adapter-envs.py --mode lock --python 3.12`
   for each explicit `--torch-index cpu`, `cu126`, and `cu130`. The verifier checks
   resolved versions and copies the actual bundled compatibility source. For
   Python 3.11, select the six supported adapters explicitly, excluding DiariZen.
3. On Linux with FFmpeg, run the same command with `--mode import --torch-index
   cpu`. This installs the resolved graph, imports the actual adapter, and
   exercises TorchCodec and TorchAudio on generated PCM audio. An import that
   merely warns about a broken decoder is insufficient.
4. Audit the installed distributions, including transitive packages. Inspect
   advisory conditions and relevant installed code; distinguish a malformed
   advisory version range from an actual vulnerable implementation. Any
   exception must identify the exact package version, advisory and reviewed
   source/callers, and must be revisited after those change. Pass `--audit` to the
   import verifier to run the installed OSV audit. The policy in
   `scripts/python-adapter-audit-policy.json` expires on its recorded review date
   and requires exact reviewed source hashes. Network failure or a new finding
   fails the check; matched exceptions remain visible in the JSON report.
5. Load the actual model checkpoints and run recognition/alignment/diarization
   on a known public fixture. On supported GPU hardware, repeat CUDA paths and
   CPU recovery where relevant. Preserve precision, model revisions, alignment
   and chunking settings. A short smoke test establishes integration, not WER,
   DER, or accuracy on a user's meetings.
6. Test migration using the application's actual preparation methods on a
   private copy of existing runtime volumes, retaining their old project,
   interpreter pin, adoption marker and lockfile. Also test a fresh environment.
   After exact readiness, compare the complete installed
   package/version graph with the reviewed qualification graph and run the
   installed audit. Review and requalify any difference, including extra
   packages; checking only the directly pinned versions is insufficient.
7. Run the backend tests and vulnerability check, publish from the reviewed
   source commit, and qualify the resulting image before production cutover.
   After cutover, require the full live installed graph to equal the qualified
   staged graph and repeat the installed audit with the actual caller files.

CI resolves all supported backend/Python combinations and automatically runs
Linux CPU imports, native decoding, and installed dependency audits for adapter pull requests. GPU and full
checkpoint qualification require the corresponding hardware and model assets.

CPU runtime imports/audits also run natively on Linux ARM64 with Python 3.12.
Whisper recognition/alignment and DiariZen speaker processing have small public
CPU inference gates on both architectures. Their retained numeric reports record
the actual architecture; other checkpoint combinations must be qualified
separately. See [ARM64 support](arm64.md).

The opt-in `TestRuntimeQualification` harness covers actual Canary, Parakeet,
Canary-Qwen and Sortformer checkpoint loading, as well as the shared local-ASR,
WhisperX and research diarizer paths. Set `JOTIST_RUNTIME_MODEL`,
`JOTIST_RUNTIME_ENV`, `JOTIST_RUNTIME_AUDIO` and `JOTIST_RUNTIME_DEVICE` for the
selected installed runtime and known fixture. Use a qualified isolated runtime;
the harness deliberately skips installation and does not update production
dependencies. It runs one qualification worker per host and retains only numeric
output evidence. Listing a supported path does not mean it has passed on the
current release.

The expired NLTK and Lightning exceptions have been removed. The NLTK 3.10.4
update includes model-path guards, including the Weka model path missed by the
earlier release; the application continues to use fixed Punkt resources for
alignment.

Installed dependency audits run against the actual materialized Jotist callers.
Two exceptions are active until 2027-01-30, both for code that Jotist never runs:

- `transformers serve`, the web server included in Transformers
  ([GHSA-p9cj-vqc4-6qf6](https://github.com/advisories/GHSA-p9cj-vqc4-6qf6)).
  Remove this exception by qualifying Transformers 5.25.0 or newer with the
  actual model checkpoints.
- Pillow's ImageMath module
  ([GHSA-rr9w-vmjp-9cg9](https://github.com/advisories/GHSA-rr9w-vmjp-9cg9)). No
  fixed release exists yet. Remove this exception when one does.

Neither exception is bound to caller files, because no caller uses the affected
code. Instead, a test fails when Jotist's own code, scripts or images start to use
it. The test does not look into installed libraries or into model code that is
loaded from Hugging Face, so check those again when an exception is renewed.

Direct security-sensitive dependencies are pinned. Other transitive requirements
still resolve through uv at installation; the saved validation graphs describe
what was actually tested, rather than promising every future installation has
an identical full dependency graph.

Dependency updates do not remove the existing authority of model subprocesses.
Separating workers from application credentials/data remains an architectural
hardening task. Model weight licenses and remote model-code review also remain
separate from dependency version checks.
