# Local Speech Recognition Workers (`speech.cpp` and Legacy `parakeet.cpp`)

MagicHandy's local speech-recognition path runs through a small, pure-Go worker
(`cmd/voice-parakeet-worker`) that speaks the ADR 0003 protocol over stdio while
keeping the model in a separate loopback server process. No Python, CGo, ONNX
Runtime, or model code enters the MagicHandy core.

## Current Curated Local Path (`speech_local`, ADR 0079)

New setups use **Local speech (managed)** (`speech_local`), powered by pinned
[speech.cpp](https://github.com/nyosegawa/speech.cpp) `v0.18.0` (MIT, Vulkan +
CPU) with bundled **Silero VAD v6.2** (`silero-vad-309K-v6.2-F32.gguf`,
`threshold=0.25`, `min_speech_duration_ms=100`, `chunking_strategy=auto`):

- **Cohere Transcribe 2.0 2.1B Q4_K** (`cohere_transcribe_2_q4`, `1.17 GiB`,
  Apache-2.0) — default high-accuracy model covering all 5 MagicHandy locales
  (`en`, `es`, `pt`, `ja`, `zh`).
- **Parakeet TDT 0.6B v3 Q8_0** (`parakeet_v3_q8`, `670 MiB`, CC-BY-4.0) —
  compact, fast fallback for constrained CPUs/RAM (European languages `en`,
  `es`, `pt` only; Japanese/Chinese always require Cohere Transcribe 2.0).

Setup automatically assesses spare GPU VRAM (after local chat LLM + TTS +
desktop reserve), CPU threads, system RAM, and locale to recommend the optimal
model and GPU/CPU device. Browser microphone capture also supports
`input_audio_processing` (`auto` | `browser` | `raw`), automatically pausing
Chromium's WebRTC noise suppression/AGC when an external virtual denoiser
microphone (such as NVIDIA Broadcast, RTX Voice, Krisp, SteelSeries Sonar,
VoiceMeeter, or RNNoise) is active, alongside soft post-capture RMS
normalization before WAV upload. See
[ADR 0079](decisions/0079-local-stt-speech-cpp-and-audio-dsp.md) for verified
checksums, design rationale, and benchmark measurements.

## Legacy Parakeet Runner (`parakeet_managed`)

Existing `parakeet_managed` installations continue to work unchanged via
[parakeet.cpp](https://github.com/mudler/parakeet.cpp). The sections below
document the original `parakeet.cpp` path.

## Runner Choice

The first managed path is `parakeet.cpp` v0.4.0 with the local
`tdt-0.6b-v3-q4_k.gguf` model.

- It publishes small Windows CPU, CUDA, and Vulkan runner archives and includes
  `parakeet-server`, which accepts local GGUF files and exposes
  `POST /v1/audio/transcriptions`.
- The server has a narrow, stable readiness endpoint (`GET /health`), binds to
  loopback when requested, and needs no downloader at worker load time.
- `achetronic/parakeet` remains compatible as an externally managed server, but
  requires an ONNX Runtime deployment. It is not the installer default.
- `sherpa-onnx` remains a strong future provider for model breadth, VAD, and
  streaming. Its native runtime/binding distribution and lack of this
  ready-made OpenAI server would make the first Windows path materially larger.

The worker is therefore a lifecycle wrapper, not a custom inference port. It
owns only the `parakeet-server` process it starts and never kills an external
server.

## Installer

`install.ps1` builds the small Parakeet Go adapter with the rest of the app, then
offers the external runner/model setup explicitly after the LLM questions. It
downloads only after consent, verifies both SHA-256 values, and places the
optional assets under the selected MagicHandy data folder. `update.ps1`
preserves this choice unless the user elects to reconfigure it:

| Artifact | Version / file | Size | License | Verification |
| --- | --- | ---: | --- | --- |
| Runner | `parakeet.cpp` v0.4.0 Windows CPU | 1.4 MB | MIT | GitHub release SHA-256 |
| Model | `tdt-0.6b-v3-q4_k.gguf` | 644 MiB | CC-BY-4.0 | Hugging Face LFS SHA-256 |
| Worker | `voice-parakeet-worker.exe` | built locally | GPL-3.0-only | Go build |

The installer does not enable or start voice. In
**Settings > Voice**, enable voice workers, select **Parakeet (managed, local)**
as the Speech input provider, and save. The backend discovers the
installer-owned `parakeet-server.exe`, GGUF model, and
`voice-parakeet-worker.exe`; the normal managed-module UI does not expose paths,
ports, or a runtime-source selector. Its single module readout distinguishes a
complete installation from an adapter-only or otherwise incomplete setup and
names the missing worker, runner, and/or model plus any resumable partial. The
same readout owns **Repair Parakeet**, its byte progress, and cancellation; the
action starts the existing backend setup job directly instead of sending the
user to a script or another settings page. Use **Start** in the Speech input
status row for immediate use; Start also loads the model and succeeds only when
ASR is ready. On later app launches, enabled speech input starts and loads its
configured ASR worker automatically. The managed endpoint remains fixed to
loopback and uses the installer-owned default port `127.0.0.1:8990`.

Installation, enablement, and process start remain separate actions: the
installer writes files only and voice remains opt-in. Startup autoload is driven
only by saved enabled/provider settings; installing assets alone does not start
a worker. The installer prints the exact Settings > Voice sequence after
provisioning.

### Repair and fresh-machine resilience

The in-app repair path performs these operations in order:

1. creates and write-probes the app-owned Parakeet directory;
2. checks the remaining volume space against the model, runner staging, and any
   resumable bytes already present;
3. detects an active app-managed ASR worker and stops it before replacing files;
4. downloads the pinned runner and model through Go's HTTPS client, with byte
   ranges, bounded retries, visible byte progress, and retained partial files;
5. verifies both SHA-256 values before the existing PowerShell helper performs
   the runner archive's staged activation;
6. verifies the final runner and model, applies the app-managed settings, and
   only then restores a worker that had been running before repair.

This makes the packaged app independent of Windows PowerShell's Schannel path
for the large network transfers while retaining the same extraction and
rollback logic used by source installations. The Hugging Face model URL is
pinned to repository revision
`bf0af9f425fa01809cadec671b3cb672709d13e9` as well as the model SHA-256;
`main` is never used as an install identity.

Terminal setup results are stored as a small `setup-last-install.json` record in
the app data directory. Only bounded, control-character-sanitized job metadata
is retained; command output is not. The source installer writes the same schema,
so a failure remains visible after installing or opening the packaged app. On a
setup rerun, Parakeet is preselected when its managed provider was saved, either
runtime asset exists, or a resumable partial exists.

The first installer path intentionally uses the portable CPU runner. Users can
replace it with a compatible parakeet.cpp CUDA or Vulkan runner later without
changing the worker contract. Acceleration selection belongs in a measured
hardware-fit slice, not in the first voice install path.

## Manual Setup

Build the worker:

```powershell
go build -o voice-parakeet-worker.exe ./cmd/voice-parakeet-worker
```

For a manual parakeet.cpp setup, expand **Advanced**, enable **Custom local
server**, and provide the server/model paths. This exception stays out of the
default managed-module path. The worker launches:

```text
parakeet-server --model <local GGUF> --host 127.0.0.1 --port 8990
```

For a user-managed compatible server instead, select **OpenAI-compatible
server** and set its Base URL and model name. Raw worker paths and argument
lists are exposed only by the **Custom worker** provider. The load response
names missing paths, model files, unreachable servers, and port conflicts
directly.

## Runner tuning

On hosts with at least 24 logical processors available to Go, the app
suggests 12 threads for the pinned CPU runner through the worker's
`MAGICHANDY_PARAKEET_THREADS` environment variable. The worker accepts
`-server-threads N` for explicit managed launches. Zero leaves the server
default intact. Custom runner paths get no automatic hint. The review
host also tested GPU runners through the existing custom local option.
See the [runtime comparison](speech-detectors-2026-12-13.md).

## Worker Behavior

- Load starts a managed runner, then waits for `GET /health`. External servers
  are checked through `/health` first and `/v1/models` as a compatibility
  fallback. No readiness check sends a transcription request.
- Unload, worker shutdown, and stdin EOF cancel in-flight work and stop only
  the managed child process. The core remains usable when a voice worker fails.
- The current parakeet.cpp example server accepts WAV audio. The worker rejects
  missing audio and whitespace-only transcripts as `no_speech`; it never puts
  an empty transcript into chat.
- Cancellation aborts the in-flight HTTP request. The runner serializes
  inference, while the core-owned worker queue remains bounded and visible.
- The Settings test action sends a valid, silent WAV to exercise the real
  decode path without inserting spoken content into chat or motion.
- A failed automatic load fails Start and stops the just-started adapter; the UI
  never treats a running but unloaded worker as microphone-ready.
- Both capture modes prefer mono PCM from an AudioWorklet. A 16 kHz context
  lets Web Audio filter and resample before sending 20 ms blocks to the
  page. If only a native-rate context works, the encoder uses a windowed
  sinc filter before downsampling. Hold-to-talk can also fall back to
  MediaRecorder with filtered Web Audio conversion. The raw PCM16 WAV
  upload avoids browser base64/JSON expansion. The core validates
  the bytes and stages a private, process-session `audio_ref` that is removed on
  completion, cancellation, failure, or clean shutdown; stale crashed sessions
  older than the bounded request window are reaped at startup. The managed API
  rejects a compressed payload or fake WAV header instead of forwarding it to
  the runner and surfacing its opaque HTTP 400.

Browser microphone capture is implemented on localhost. The Chat control
defaults to a user-started hands-free session that transcribes successive
silence-delimited phrases until the user stops it. Hands-free mode uses
local Silero inference with an energy fallback. Confident phrases can
end sooner at settings up to 900 ms. Longer waits remain fixed. Speech
overlapping local app playback goes to the message draft for review.
Hold-to-talk does not use VAD or this playback rule.
The backend stores sensitivity, end-of-speech delay, noise suppression
and input mode. The microphone menu also offers device selection, level
and queue status. Hold-to-talk bypasses the detector and caps audio at
30 seconds. An ordinary release drains the last partial block. Emergency
Stop discards it immediately.

Three ordinary phrases can wait as 16 kHz PCM16 WAVs. One extra slot
is available for a brief candidate. Controls require a complete transcript.
Ordinary transcripts retain their capture order. Each phrase is
uploaded once. An unfinished upload receipt is followed by a bounded
status wait that wakes on completion, failure or cancellation. See the
[speech input evaluation](speech-input-review-2026-12-13.md).

Recognized speech uses the same chat and motion safety path as typed chat; it
never bypasses limits, smoothing, controller ownership, or Emergency Stop. The
Stop path also discards browser capture, invalidates voice results, cancels
in-flight chat, and fences stale request generations before dispatch. The WebM/Opus-to-WAV
mismatch and repeated cold-start path from R24 are fixed in code and covered by
capture-lifecycle, WAV encoder, and managed-boundary tests. A real Chrome/Edge
plus pinned-model transcription smoke test remains release evidence rather than
an unresolved format design.

## Validation

The worker tests cover external `/v1/models` compatibility, parakeet.cpp
`/health` readiness, a managed child process starting only once, port conflict
errors, unload, shutdown, cancellation, and no-speech handling. On 2026-07-15,
the final stripped app started the installed CPU runner and pinned
`tdt-0.6b-v3-q4_k.gguf` model through the production API. The official 7.45 s
Dave WAV was normalized to the browser contract (16 kHz mono PCM16 with a
canonical 44-byte header), accepted as a raw `audio/wav` upload, completed in
the managed queue, and produced a recognizable transcript. The API then
unloaded the worker and no MagicHandy, adapter, or `parakeet-server` process
remained. This validates the app/worker/runner boundary with a real model; it is
not evidence for microphone permission, browser DSP, VAD segmentation, or
first-word behavior. A real Chrome/Edge microphone run remains required before
closing R24 and should record runner version, model checksum, CPU/GPU mode,
load time, phrase latency, and the no-speech result without retaining raw audio
or credentials.

## Related

- ADR 0003 and [voice worker protocol](voice-worker-protocol.md)
- ADR 0007 (voice backend choice)
- [installation automation plan](installation-automation.md)
- Phase 13.4 in [IMPLEMENTATION_PLAN.md](../IMPLEMENTATION_PLAN.md)
