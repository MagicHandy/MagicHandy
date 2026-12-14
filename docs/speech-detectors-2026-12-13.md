# Hands-free speech detection and recognition

13 December 2026, Windows amd64, Ryzen 9 9950X3D and RTX 5070 Ti

## What ships

Hands-free capture starts loading the pinned [Silero VAD model](https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/silero_vad.onnx) alongside the microphone request. The app serves its own copy. No audio goes to the detector over the network. The [Silero license](../web/assets/silero-LICENSE.txt) ships beside the model. The browser checks SHA-256 before using the fixed tensor layout. A missing asset, unavailable Web Crypto, load error, integrity failure or 1.5 second startup timeout selects the original energy detector for that session. Hold-to-talk skips this step. Both capture paths still send completed WAVs to the configured ASR worker.

The [browser evaluator](../web/src/util/silero.ts) implements only this exact model. It uses 512-sample windows at 16 kHz, recurrent state scoped to one capture and shared read-only weights. Native-rate capture uses the existing filtered sampler. The evaluator's peak absolute probability difference from ONNX Runtime on 821 speech and noise windows was below 0.00001. Pure tone tests allow 0.0002 because of near-cancelling spectral bins. Changing the model requires a new digest, tensor layout, license check and reference comparison. The model is stored once outside the generated Vite tree and embedded by Go. No inference package or native library was added to the core.

- The detector raises quiet analysis windows by up to 6×. Recognition receives the original waveform. A 140 ms history of high-frequency energy relative to total energy helps identify steady motor sounds even when their amplitude changes. Isolated high and low outliers do not count as a change.
- The neural path retains up to 440 ms at onset and 250 ms after speech. Strong phrases that clearly decay can finish after 76% of the selected pause for short speech or 80% otherwise, with a 300 ms floor. Uncertain speech and selections over 900 ms retain the full wait. Analysis lag and block rounding still affect actual latency.
- Completed phrases with 100 to under 180 ms of detected speech can only deliver an exact control recognized by the existing phrase matcher. Shorter clips are discarded. A short completed candidate can use a fourth queue slot beyond the ordinary three. At most one candidate jumps ahead before normal FIFO service resumes. Ordinary results keep their order. A recognized Pause or Stop moves superseded requests to review. There is no speculative command on an interim transcript. The original controller and Stop sequence still apply.
- The browser tracks its own scheduled and playing speech sources, including streaming TTS. Hands-free phrases overlapping those sources or their immediate pre-roll go to the message draft, including apparent commands. This conservative rule can also hold a real interruption for review. It cannot detect another tab, external speakers or residual sound after playback. Hold-to-talk remains explicit. Keep the permanent Emergency Stop available.

## Matched comparison

Two synthetic English voices each supplied six utterances including Stop, Pause and longer requests. The samples were trimmed at absolute amplitude 0.01 and scaled to RMS 0.045. Quiet speech used 8% amplitude. The motor fixture combines a frequency sweep, harmonics, amplitude modulation, seeded noise and intermittent clicks. Playback cases mix another synthetic voice directly into the input. They are detector stress cases. No acoustic echo-rejection test was run.

The table counts **one emitted segment / exact transcript** out of twelve trials per row. A missing, unfinished or split result earns no exact match. Matching ignores case and punctuation. The same local CUDA Parakeet server decoded each result. Reference detectors use sherpa-onnx with 0.50 probability, 100 ms minimum speech and 500 ms silence. Their decoded clips include up to 312.5 ms before and 250 ms after the detected span, bounded by emission. Desktop paths use their own pre-roll and endpoint logic at sensitivity 55 and 900 ms. These are complete configurations with different silence policies.

| Condition | Previous energy | Silero reference | TEN reference | Tuned browser Silero |
| --- | ---: | ---: | ---: | ---: |
| Clean | 12 / 12 | 12 / 12 | 12 / 12 | 12 / 12 |
| No startup silence | 12 / 12 | 12 / 12 | 12 / 12 | 12 / 12 |
| Quiet | 9 / 5 | 10 / 9 | 12 / 12 | 12 / 12 |
| Motor +12 dB speech | 12 / 12 | 12 / 12 | 9 / 9 | 12 / 12 |
| Motor +6 dB speech | 4 / 3 | 12 / 11 | 5 / 3 | 12 / 11 |
| Motor equal level | 0 / 0 | 9 / 9 | 7 / 3 | 12 / 11 |
| Other voice +12 dB speech | 12 / 1 | 12 / 0 | 12 / 1 | 12 / 0 |
| Other voice +6 dB speech | 12 / 0 | 12 / 0 | 12 / 0 | 12 / 0 |

The baseline emitted two clips each on 3/12 motor-only trials and sometimes stayed active through the end. TEN at 0.50 emitted on 7/12 motor-only trials. Tuned Silero emitted none. At 0.65 TEN removed those outputs but returned only three single segments in equal-level motor noise. Silero at 0.65 returned twelve there and nine on quiet speech. The tuned hybrid kept the soft onsets. All three detectors treated synthetic playback alone as speech. The mixed cases show why speaker identity cannot be inferred from a VAD probability.

Clean median endpoint delay was 892 ms for energy, 553 ms for reference Silero, 561 ms for reference TEN and 724 ms for the tuned browser path. The shorter reference waits cost continuity. With a 600 ms gap inserted at a low-energy frame, 3/8 Silero and 0/8 TEN reference trials remained single segments. The browser kept 8/8 at both 400 and 600 ms. Insertions can split a phoneme, so these trials measure segmentation only. The tuned browser averaged 0.23 ms per 20 ms block with p99 of 0.47 ms in Node on this host.

## Edge worklet check

A synthetic 48 kHz Web Audio stream in Microsoft Edge fed the actual capture worklet at 16 kHz. The browser loaded and verified Silero, ignored the motor-only interval and produced one WAV each for a +6 dB motor mixture and a quiet short word. The two WAVs measured 54,124 and 23,404 bytes. There were 217,856 sample frames and zero late frames after normal drain. This used a media-stream destination with no speaker or physical microphone access.

## Longer replay and runtime selection

A separate run used the same two voices at SAPI rate +3. The tuned detector returned one segment on every speech case and none for 12 motor-only cases. Energy missed two cold starts and six quiet phrases and emitted on four motor-only trials. This tests a faster cadence, not independent speakers.

The continuous replay used 30 minutes of accelerated audio, preserving recurrent state across successive clean, quiet, motor-mixed and motor-only cases. It produced 346 starts and 346 completed clips, with no extras or omissions. An earlier version produced 368 clips. Resetting recurrent state on silence made it worse at 397. That finding motivated the frequency variation check. The energy baseline produced 219 clips and sometimes remained open across cases. Post-GC Node heap was 5.49 MB at five minutes and 5.58 MB at thirty. Process RSS moved from 97.6 to 100.4 MB including the harness and resident fixtures. This is an offline replay, not a half-hour live microphone soak.

Every emitted clip was converted to production-equivalent PCM16, submitted sequentially over loopback to the isolated app and collected with one completion wait. There were 346 successful ASR responses, 335 exact transcripts, no staged files after cleanup, and no requests to chat or hardware from the benchmark. Measured service time peaked at 70.7 ms on the repeat run against a minimum replay interval of 3,080 ms, so no backlog was predicted at the recorded cadence. The separate queue tests force a backlog and verify bounded admission, priority, review, order and cancellation. Adding measured service time to each audio endpoint yielded the following estimates.

| Measure | Median | p95 |
| --- | ---: | ---: |
| Audio end to segment | 781 ms | 1,138 ms |
| Upload to text | 44 ms | 65 ms |
| Combined per phrase | 831 ms | 1,186 ms |

A second workload ran concurrently with the first end-to-end pass, which produced the same 335 exact matches and measured 65 ms median upload to text and 839 ms combined. The table uses the repeat run after the concurrent comparison ended.

Clean and quiet exact counts were 70/70 and 69/69. The +12, +6 and 0 dB motor groups scored 69/69, 63/69 and 64/69 respectively. Stop scored 58/58 and Pause 47/58. All eleven errors were one synthetic voice saying Pause recognized as 'Toss' at +6 or 0 dB. Shortening pre-roll from 480 to 440 ms removed five other errors, including two cases of Stop recognized as 'Stopped'. The shortest retained lead was 80 ms in the replay. High-pass filtering, speed changes, adding more silence, spectral subtraction and harmonic suppression gave inconsistent results or erased words. The app keeps the original waveform and does not map sound-alikes to controls. None of these measurements establish real-world command reliability.

Each runtime below decoded 36 warm clean clips in the same order. The runner used parakeet.cpp v0.4.0 and Q4_K GGUF over loopback. The in-memory experiment used sherpa-onnx 2.0.4 with the mobile int8 transducer, a persistent recognizer, a fresh stream per clip and greedy decoding. The latter includes a different model representation and excludes worker IPC. All matched the clean text. On the long replay in-memory int8 matched 326/346 versus 335/346 for CUDA GGUF, so the in-memory prototype stays outside the shipped worker.

| Runtime | Median ms | p95 ms |
| --- | ---: | ---: |
| CPU runner default | 86.5 | 152.8 |
| CPU 1 / 2 / 4 threads | 464.4 / 225.3 / 125.5 | 891.1 / 424.0 / 245.2 |
| CPU 6 / 8 threads | 97.8 / 79.4 | 178.6 / 149.7 |
| CPU 12 / 16 threads | 73.0 / 71.5 | 129.9 / 125.7 |
| Vulkan | 31.7 | 369.0 |
| CUDA | 32.2 | 37.2 |
| In-memory CPU 8 threads | 75.6 | 118.2 |

The app suggests 12 threads only to the bundled CPU runner on hosts where Go has at least 24 logical processors available. That leaves more headroom for local language models than the 16-thread test for a 1.5 ms median difference here. Treat this host-derived threshold as provisional. Other hosts and custom runners keep their existing defaults. CUDA was selected explicitly for the review app. The installer and existing user configurations remain unchanged. No GPU runner, CUDA runtime or TEN model is redistributed.

## Reproduce the detector comparison

Use Windows with David and Zira installed, Node 22 or newer, the locked web dependencies, and a separate Python 3.12 environment with NumPy and sherpa-onnx 2.0.4. Use fresh output paths. The [TEN reference model](https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/ten-vad.onnx) is optional. Supply a local copy under its upstream terms. The script checks its SHA-256 and never downloads it.

```powershell
./scripts/new-voice-vad-fixtures.ps1 -OutputDirectory .scratch/vad-normal
./scripts/new-voice-vad-fixtures.ps1 -OutputDirectory .scratch/vad-fast -Rate 3
python scripts/compare-voice-vad.py .scratch/vad-normal --ten .scratch/ten-vad.onnx --sweep --soak
python scripts/compare-voice-vad.py .scratch/vad-fast --ten .scratch/ten-vad.onnx
npm --prefix web test -- src/util/silero.test.js src/util/voice-queue.test.ts src/components/VoiceComposerControls.test.tsx
```

By default the benchmark evaluates boundaries and continuous replay without any ASR connection. To also score synthetic transcripts, add `--runner-port PORT` for an already running Parakeet server on 127.0.0.1 or `--memory-model PATH --threads 8` for a trusted mobile int8 directory containing the encoder, decoder, joiner and tokens. The benchmark reports aggregate accuracy and timings. It never posts a chat message. Per-clip ASR rows, runtime experiments and local review state stay under the ignored `.scratch/stt-neural/` directory on the test host. No recorded user speech or account credentials are included.

## Planned work

**Acoustic echo-rejection testing is planned and was not performed.** Measure the playback reference, speaker-to-microphone path, simultaneous speech and residual audio across headset and speaker setups before changing the draft safeguard. Separate release checks still need real Chrome and Edge microphone sessions, real device noise, multilingual speakers, Bluetooth changes, CPU contention and longer wall-clock stability. Record only with consent. Keep hardware disconnected during speech evaluation.

## Review follow-up

An independent review found four detector edge cases, each fixed with a
test. Until four texture blocks are measured, the texture counts as
unknown rather than steady, so a short word after silence keeps the
ordinary onset. Texture is measured on the 16 kHz signal the model
hears. The energy fallback no longer learns clipped blocks as its floor.
A phrase split at the length cap keeps playback review only if playback
overlapped the carried remainder. Capture now tries one resume when the
audio context is suspended or interrupted, then ends with a visible
failure. A failed transcript handoff no longer strands queued phrases.

These changes left every replay row and the 30-minute soak unchanged.
A radix-2 FFT now computes the windowed spectrum after a one-time basis
check, and the resampler keeps its kernels. One inference fell from
0.42 to 0.11 ms and four seconds of 44.1 kHz audio from 141 to 44 ms in
Node on this host. The model is cached as immutable and served
uncompressed. Results are in the [Autopilot follow-up](autopilot-follow-up-2026-12-13.md#speech-detector-cost).
