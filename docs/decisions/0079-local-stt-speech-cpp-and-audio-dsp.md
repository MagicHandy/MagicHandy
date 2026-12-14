# ADR 0079: Managed `speech.cpp` Local Speech Recognition, Two-Tier Model Catalog, and Browser Audio DSP

- **Status:** Accepted
- **Date:** 2026-12-14
- **Supersedes / Extends:** ADR 0003 (voice worker boundary), ADR 0007 (voice backend), ADR 0037 (Easy Setup)

## Context

In v1.2.0, MagicHandy ships a single managed local ASR path: `parakeet.cpp v0.4.0` (CPU-only) running `tdt-0.6b-v3-q4_k.gguf`. Real-world hands-free use revealed two distinct accuracy problems, even without device motor noise:

1. **Double noise suppression in the browser:** `VoiceComposerControls.tsx` requests `echoCancellation: true`, `autoGainControl: true`, and `noiseSuppression: true` by default. When a user's active microphone is already processed by a virtual denoiser (such as NVIDIA Broadcast, RTX Voice, or Krisp), Chromium applies a second pass of WebRTC noise suppression, AGC pumping, and onset gating on top of the denoised signal. Empirical benchmarks on 32 expressive MagicHandy commands and conversational phrases showed short-command exact match dropping from `80%` (raw) to `50%` (single neural NS) to `45%` (double NS + WebRTC), wiping out soft/breathy words (`Pause`, `Slower`, `Gentler`, `Edge`).
2. **Model limitations of Parakeet TDT-0.6B-v3 Q4_K:** Acoustic-only 25-language decoding with no language pinning produced `15.91%` WER on close-mic conversational speech (`AMI IHM`), `13.16%` on multi-accent spontaneous speech (`Earnings22`), `9/16` silence/motor hallucinations, and zero support for Japanese (`ja`) or Chinese (`zh`) UI locales.

## Benchmark Summary (Local-Only Candidates)

Benchmarked on Windows x64 (`24`-thread desktop CPU + RTX 5070 Ti `16 GiB` VRAM via Vulkan) across 19 local models on 722 clips (`AMI IHM`, `AMI SDM`, `Earnings22`, `LibriSpeech`, Gemini expressive domain commands, NVIDIA Broadcast / WebRTC DSP degradation sets, and motor/silence hallucination traps):

- **`cohere-transcribe-2.0` (`2.1B Q4_K`, `1.14 GiB` model / `1.17 GiB` initial download with runner + VAD, Apache-2.0)** on `speech.cpp v0.18.0` (MIT, `28.8 MiB` Vulkan+CPU archive) ranked #1 overall (`10.05%` real-human WER; **`8.24%` on `AMI IHM`**, `-48%` vs baseline; **`8.70%` on `Earnings22`**, `-34%` vs baseline), beat `Q8_0` (`10.73%`) at half the VRAM/size, runs in `74 ms` on Vulkan GPU (`1.24 GiB` VRAM) and `304 ms` on CPU (`1.28 GiB` RAM, `0 MiB` VRAM), supports all 5 MagicHandy locales (`en, es, pt, ja, zh`) with explicit `--language` pinning, and hits **`0/16` hallucinations with `0` dropped whispery commands** when paired with bundled `silero-vad` (`1.18 MiB`, `threshold=0.25`, `min_speech_duration_ms=100`).
- **`parakeet-tdt-0.6b-v3` (`0.6B Q8_0`, `637 MiB` model / `667 MiB` initial download with runner + VAD, CC-BY-4.0)** on the same `speech.cpp` runtime improves `AMI IHM` by `-23%` over v1.2.0 `Q4_K` (`12.22%` vs `15.91%`), leads far-field speech (`AMI SDM 24.88%`), runs in `29 ms` GPU / `134 ms` CPU, and provides a compact, bounded-decode fallback for constrained hardware.
- **Disqualified:** `cohere-transcribe-2.0-nano` entered a 223-word repetition loop under double-NS (`341%` WER); `Qwen3-ASR-1.7B` looped on silence without VAD and catastrophically regurgitated `--prompt` verbatim (`181.9%` WER); `Whisper Large v3 / Turbo` scored `21–22%` on `AMI IHM` and `2.5 s/clip` on CPU; `Parakeet Ultra` trailed standard `v3 Q8_0` on `AMI IHM` (`15.06%`) and failed to stop synthetic traps with `--vad-run-gate 0.92`; server-side `RE-USE` denoising added `+200 ms` with `0%` WER gain.

## Pinned Assets & Verification (`internal/httpapi/setup_asr_catalog.go`)

| Artifact | Pinned Identity | Exact Size (bytes) | License | SHA-256 |
| --- | --- | ---: | --- | --- |
| `speech.cpp` Windows x64 Vulkan archive | `v0.18.0` `speech-0.18.0-windows-x64-vulkan.zip` | `30,192,722` | MIT | `b77068a7a03bad90e9d3f1727f064f3bdd1a379d28ad59f43ac4669f256f6d6c` |
| Extracted `speech.exe` | inside archive | `47,808,000` | MIT | `edb20cde1f6a3a80718af0cc8acfe4591a97d50e27fdb8b0e91dc4264bdb8623` |
| Extracted `speech.dll` | inside archive | `46,047,744` | MIT | `940476607ac0dd7cd52d7529aa230c90a488738cca9c9590c294aee67e0d5952` |
| Silero VAD v6.2 | `sakasegawa/silero-vad-GGUF` rev `7fcb7aa2` | `1,238,624` | MIT | `2fc312514e5fc4fa4ffd02b25c76a4853fa4130e8fb9777d01502183b01238cb` |
| Cohere Transcribe 2.0 2.1B Q4_K | `sakasegawa/cohere-transcribe-2.0-GGUF` rev `2216e3e0` | `1,223,161,888` | Apache-2.0 | `f211ccfaa8babe6765906848b49d4e348d40f7132cae4634ba68664f440615c2` |
| Parakeet TDT 0.6B v3 Q8_0 | `sakasegawa/parakeet-tdt-0.6b-v3-GGUF` rev `b7ed82db` | `668,107,680` | CC-BY-4.0 | `7e61f3f5bb8db536ae649a541eb23349833d3d62565aff1da5bcd7c4f163639a` |

## Decision

1. **Pure-Go core preserved (`CGO_ENABLED=0`):** Extend `voice-parakeet-worker` (ADR 0003) with `-server-engine speech`, `-server-vad-model`, `-server-device`, and `-language` flags so the same bundled Go worker manages `speech.cpp v0.18.0` (`speech serve`) on loopback with zero new core CGo or Python dependencies. Reject truncated `X-Speech-Stop: model_limit` responses with `RejectedLowConfidence`, enforce `speech.cpp`'s 25 MiB upload ceiling (`24 MiB` audio cap), and map HTTP 400/413/422 errors to non-retryable `invalid_request`.
2. **Two curated local STT options under `asr_provider: "speech_local"`** (keeping legacy `parakeet_managed` intact for existing v1.2.0 installs):
   - **`cohere_transcribe_2_q4`** (*Cohere Transcribe 2.0*, `1.14 GiB` model, Apache-2.0) — High-accuracy option supporting all 5 MagicHandy app languages (`en`, `es`, `pt`, `ja`, `zh`) with explicit language steering (defaults to following `ui.locale`).
   - **`parakeet_v3_q8`** (*Parakeet v3*, `637 MiB` model, CC-BY-4.0) — Lightweight/fast option for European languages (`en`, `es`, `pt`; automatic language detection; unsupported for `ja`/`zh`).
   - Both share one verified `speech.cpp v0.18.0` Vulkan+CPU runner and bundled `silero-vad` (`threshold=0.25`, `min_speech_duration_ms=100`, sent via `chunking_strategy=auto`).
   - Downloads, resumable `Content-Range` validation, SHA-256 verification, and staged zip extraction happen directly in pure Go (`internal/httpapi/setup_asr_download.go`), never interrupting a running worker during downloads and never overwriting live runner files until all entries pass SHA-256 verification.
   - Preflight verifies Windows `vulkan-1.dll` loader availability (required by the pinned Vulkan build even when `--device cpu` is selected) before downloading any multi-hundred-MiB model.
   - Standalone Settings > Voice downloads (`POST /api/setup/asr/install`) download and verify assets without mutating saved settings (avoiding Settings Save 409 conflicts) and immediately reconcile the live supervisor when assets satisfy the already-saved selection.
3. **Hardware- and locale-aware Setup auto-selection:**
   - Compute `spareVRAM = availableVRAM - chatVRAM - ttsVRAM - desktopReserve(1024 MiB)` against the user's selected chat/TTS options (`GET /api/setup?chat_mode=...&voice_module=...&voice_device=...`), treating unmeasured local models and existing external local servers conservatively (`spareVRAM = 0`, CPU).
   - Auto-select `cohere_transcribe_2_q4` on **GPU** when an NVIDIA GPU has `spareVRAM >= 1536 MiB` (AMD/Intel Vulkan users can explicitly select `GPU (Vulkan)` or `Auto` in Custom Setup or Settings > Voice), or on **CPU** (`0 MiB` VRAM) when locale is `ja`/`zh-Hans` or the host has `>= 8` logical CPU threads and known `>= 12 GiB` RAM.
   - Auto-select `parakeet_v3_q8` on constrained or unknown-RAM hosts (`< 8` threads or `< 12 GiB` / unknown RAM) with European locales.
   - Reassess immediately after the Welcome step saves language choices and reactively when chat/TTS choices change so first-time Japanese/Chinese setups never inherit an English Parakeet recommendation.
4. **Updating-user performance/specification budget check and upgrade/update flow:**
   - For existing managed local speech users (`parakeet_managed` app-managed or `speech_local`), `internal/httpapi/voice_asr_upgrade.go` evaluates the host's estimated saved LLM (including `RetryRefusalLocally` fallback) + TTS VRAM footprint, desktop reserve (`1024 MiB`), system Vulkan loader (`NewLazySystemDLL`), CPU threads, RAM, verified free disk space, effective language, and cached SHA-256 verification across all four pinned assets (`speech.exe`, `speech.dll`, `silero-vad`, and selected model GGUF).
   - Depending on the budget verdict, Settings > Voice (`SpeechModelUpgrade`) offers a controller-only 1-click **Upgrade to Cohere Transcribe 2.0**, **Upgrade to Parakeet v3**, **Update speech model** (preserving any deliberate execution device), or Settings-only **Switch to Parakeet v3** action (`POST /api/voice/asr/upgrade` and `DELETE /api/voice/asr/upgrade`), while `NotificationCenter` links active controllers directly to `#/settings/voice` when an upgrade or update is available.
   - Activation stages verified files with rollback backups, locks out late cancellation at commit time, validates concurrent settings changes before stopping any worker, and restores the prior worker on pre-commit failure.
   - When verified, up to date, and within specs, Settings > Voice shows a compact one-line system check readout naming the saved execution device without extra action chrome.
5. **Browser audio-capture DSP fixes:**
   - Add `input_audio_processing` (`auto` | `browser` | `raw`, default `auto`) to voice input preferences (including reduced remote-controller settings snapshots).
   - Detect known virtual denoiser mics (`NVIDIA Broadcast`, `RTX Voice`, `Krisp`, `SteelSeries Sonar`, `VoiceMeeter`, `RNNoise`) before and after `getUserMedia`. After `getUserMedia`, inspect `track.getSettings()`; if Chromium's `applyConstraints()` resolves without disabling WebRTC DSP, close the initial stream and reopen the device once with explicit `{ exact: false }` constraints while maintaining strict stream ownership across Emergency Stop, unmount, and session switches.
   - Apply active-sample RMS normalization (`targetRMS = 0.1` / `-20 dBFS`, `maxGain = 4.0` / `+12 dB`, peak ceiling `10^(-1/20)` / `-1 dBFS`, active threshold `> 0.001`) before PCM16 WAV encoding.

## Consequences

- Existing v1.2.0 `parakeet_managed` installations continue working unchanged and are preserved as an explicit `Parakeet (legacy)` option during Setup reconfiguration.
- All shipped dependencies remain pure-Go / MIT / Apache-2.0 / CC-BY-4.0 (GPL-3.0-only compatible).
- Windows x64 hosts with a Vulkan loader get automatic GPU/CPU placement and immediate local transcription accuracy gains without any CUDA runtime download.
