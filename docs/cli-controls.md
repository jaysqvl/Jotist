# Jotist CLI controls

The executable is `jotist`. Install or update it from the server's Settings page,
which has one command for macOS and Linux and one for Windows. On Windows it goes
in `%LOCALAPPDATA%\Programs\Jotist`; set `JOTIST_INSTALL_DIR` to choose another
folder on any system.

Configuration is saved to `~/.jotist.yaml`. `--config FILE` selects another
file explicitly.
`JOTIST_SERVER_URL`, `JOTIST_TOKEN`, `JOTIST_DEVICE_NAME`, and
`JOTIST_WATCH_FOLDER` override saved configuration. Upload session state is
stored under `jotist` in the user's configuration directory. When upgrading an
existing installation, follow the [migration guide](jotist-migration.md).

The background service is `jotist-watcher`. `jotist logs` follows its log, which
is `/var/log/jotist-service.log`, or `%ProgramFiles%\Jotist\jotist-service.log`
on Windows. After updating the CLI, restart the service with `sudo jotist stop`
and `sudo jotist start`. On Windows it runs its own copy of the CLI, so run
`jotist uninstall`, `jotist install` and `jotist start` as administrator instead.

## Transcribe from another machine

```sh
jotist login --server http://192.168.10.253:8084
jotist transcribe meeting.m4a
jotist transcribe meeting.m4a --profile Meetings --format srt -o meeting.srt
jotist transcribe *.m4a -o transcripts/
```

`transcribe` uploads a recording, runs it on the server with your default profile
or the one in `--profile`, and prints the transcript with its speaker names.
`--format` is `text`, `srt` or `json`. `-o` writes to a file, or to a folder if it
ends in `/` or there are several recordings. It replaces existing files.

In scripts, or when an agent runs the CLI:

- Stdout holds only transcripts, or recording IDs with `--no-wait`. Progress and
  errors go to stderr.
- The exit status is 0 on success, 1 on failure and 124 when `--timeout` ends the
  wait. The server keeps working after a timeout.
- Repeating a command that was interrupted, timed out or failed continues it.
  Uploads resume, finished recordings are not transcribed again, and failed ones
  are tried again as new recordings. If your commands can only run for ten
  minutes, use `--timeout 8m` and repeat the command while it exits with 124. The
  timeout does not include the upload. This needs the upload session state above.
  If it cannot be saved, the command says so and exits with 1 at the timeout.
- `--no-wait` prints each recording ID once it is uploaded. Continue with
  `jotist jobs wait JOB_ID` and `jotist jobs transcript JOB_ID`.
- `login` needs a browser on the same machine. Without one, set
  `JOTIST_SERVER_URL` and `JOTIST_TOKEN` to the `server_url` and `token` in the
  configuration file of a machine that is signed in. The token signs in as you
  for a year, so store it as a secret. If it leaks, change your password, which
  signs out every CLI, and delete API keys that you do not recognize.

A later `jotist login` without `--server` uses the saved server.

## Find CLI recordings in the web app

The home page splits recordings into two tabs, and **All recordings** shows both
together:

- **Web** opens first. It has every recording that the CLI has not worked on,
  including any added with an API key.
- **CLI** has the recordings that the CLI added or asked to transcribe, latest
  request first, with the device that did it. `jotist jobs list --cli` prints the
  same list.

A web recording moves to **CLI** once the CLI transcribes it. Recordings that the
CLI sent before the server had these tabs are under **Web**, because the server
did not record where they came from.

The server stamps each of these recordings with the computer's name and the IP
address it connected from. There is nothing to set up. Scripts that use the CLI's
token show only the address, unless they send a name in `X-Jotist-CLI-Device`. A
router or proxy between the two can hide the real address behind its own; for a
reverse proxy, set `TRUSTED_PROXIES` on the server.

To use another name, set `device_name` in the configuration file or
`JOTIST_DEVICE_NAME`. Containers need this, because their hostnames change.

## Choose a model

A saved profile holds the model and its settings, so choosing a model means
choosing a profile. Profiles are easiest to create in the web app, under
Settings > Transcription.

```sh
jotist profiles list
jotist transcribe meeting.m4a --profile Meetings
jotist profiles default Meetings
```

The default profile is the one the web app shows. `transcribe` uses it when
`--profile` is missing, and so does automatic transcription when it is on.

## Control the server

```sh
jotist models
jotist profiles list
jotist jobs list --search standup
jotist jobs status JOB_ID
jotist jobs wait JOB_ID --timeout 8m
jotist jobs transcript JOB_ID --format json
jotist runs list JOB_ID
jotist runs recovery JOB_ID RUN_ID
jotist runs logs JOB_ID RUN_ID
jotist runs transcript JOB_ID RUN_ID
jotist runs resume JOB_ID RUN_ID
jotist jobs cancel JOB_ID
```

Commands print JSON and return a nonzero exit status for server errors. In a
terminal, `models` and `profiles list` print a table instead; `--format json` or
`--format table` chooses either one anywhere.
`jobs transcript` prints the transcript in the chosen format, and `jobs wait`
only reports progress on stderr. `jobs list` and `jobs status` leave out
transcripts; `jotist api GET /api/v1/transcription/JOB_ID` prints the complete
record. Recovery responses include stage/attempt state, effective settings, checkpoint availability
and resume eligibility. The server applies the same ownership and compatibility
checks as the web UI. A resumed execution retains its original parameter snapshot;
queue a new run to use newly saved settings or an incompatible updated runtime.

Queue another run of a recording with your default profile, or the one in
`--profile`:

```sh
jotist queue add JOB_ID --profile Meetings
jotist queue list JOB_ID
jotist queue cancel JOB_ID QUEUE_ITEM_ID
```

For explicit model/device/recovery settings, `--body FILE` accepts the API's
`parameters` object, for example:

```json
{
  "parameters": {
    "model_family": "cohere_transcribe",
    "model": "CohereLabs/cohere-transcribe-03-2026",
    "device": "cpu",
    "nvidia_precision": "float32",
    "language": "en",
    "no_align": false,
    "diarize": true,
    "diarize_model": "pyannote",
    "diarization_device": "cpu",
    "hf_token_source": "default",
    "recovery_mode": "fixed"
  }
}
```

`profiles create`, `profiles update PROFILE_ID`, `queue order JOB_ID`, and
`settings update` accept API-shaped JSON through `--body FILE` or `--body -`
(stdin). Use a private file or stdin for secrets; do not place a token in shell
arguments. Settings updates omit unchanged values; `hf_token` sets the saved
default, and an empty string clears it. Reading settings never reveals the token.

Profile learning controls are available as `profiles policy`, `reset-adaptive`,
`freeze-adaptive`, and `restore-revision`, with a profile ID. Write commands accept
the corresponding API JSON body, including revision checks. All remaining routes
are accessible with `jotist api METHOD /api/v1/PATH --body FILE`. Requests and
credentials stay on the configured server: the CLI follows a redirect only from
`http` to `https` on the same host.

These commands operate the server's local workers. The model catalog also retains
the optional OpenAI cloud provider; choose a local model family to keep inference
on your server.
