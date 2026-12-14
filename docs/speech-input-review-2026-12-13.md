# Speech input review

13 December 2026 · Windows amd64 · Parakeet CPU · simulated motion

This page records the first pass, before neural detection. The
[detector and runtime comparison](speech-detectors-2026-12-13.md)
supersedes its fixed timing, queue limit and detector descriptions.

## Result

The main avoidable delay was the gap between recognition finishing and
the client reading the words. The same local worker took about 85 ms in
both configurations. Waiting for its terminal event removed most of that
gap. The microphone still waits for the user's configured end-of-speech
delay in hands-free mode. The default is 900 ms. Hold-to-talk submits on
release and skips that pause.

| Loopback HTTP measure | Immediate reads every 150 ms | Completion wait |
| --- | ---: | ---: |
| Warm submissions | 48 | 48 |
| Expected transcript | 48 | 48 |
| Status reads | 97 | 48 |
| Upload to text, median | 173.4 ms | 94.5 ms |
| Upload to text, nearest-rank p95 | 205.7 ms | 171.5 ms |
| Backend request completion, median | 85.5 ms | 84.5 ms |
| Median observation delay per request | 97.8 ms | 7.8 ms |

These two paired runs used an isolated instance of the current Go
server, a real managed Parakeet worker, six synthetic English clips and
alternating groups of six requests. Both clients submitted the same
WAVs. The old client strategy used an immediate status GET and repeated
it after 150 ms when pending. The new client asked for `?wait=1` on
the same route. A separate pre-change handler run and a post-change run
with 18 requests each measured 151.0 and 86.5 ms respectively.

The HTTP measure starts at the WAV upload and ends at receipt of a
terminal snapshot. It excludes microphone startup, VAD silence, browser
encoding, cold load, assistant generation and speech synthesis. The
observation delay is the median of paired differences. Each run left
zero staged recordings. No real microphone or hardware was used.

## What changed

- [PCM capture](../web/src/util/voice-capture.ts) requests a 16 kHz
  context and explicit mono downmix. The worklet sends fixed 20 ms
  blocks using transferable buffers. Both input modes use the same
  capture path when available. Normal release drains a partial block,
  with a 250 ms bound if the worklet is suspended. Stop discards input
  and closes capture immediately. Hold-to-talk can fall back to the
  browser recorder and offline Web Audio conversion.
- [Endpoint detection](../web/src/util/voice-activity.ts) distinguishes
  a strong first word from room calibration. A quiet word can also
  start on a rise above an observed quiet floor. A lower continuation
  threshold retains soft endings. A pause requires a full onset to resume.
  A sustained, nearly constant level over 1.4 seconds can teach the
  detector a louder background while a phrase is active. Near the
  20-second cap it prefers a pause of at least 120 ms in the last
  quarter of the phrase and carries subsequent audio into the next turn.
- [Encoding](../web/src/util/recording.ts) has a direct mono PCM16 path.
  When a browser requires native-rate capture, the encoder filters
  before reducing the sample rate. The former 48 kHz path could fold
  12 kHz into 4 kHz at full amplitude. With a synthetic tone the final
  fallback reduced it by about 53 dB over the entire clip. Interior
  signal tests cover 44.1, 48 and 96 kHz with 1 and 5 kHz passband tones.
- [The composer](../web/src/components/VoiceComposerControls.tsx) queues
  up to three waiting WAVs instead of retaining full device-rate float
  arrays. A 20-second waiting phrase takes about 640 KB of PCM payload
  versus 3.84 MB for 48 kHz floats. These sizes cover sample data alone. Permission, capture, decode and queue
  callbacks are scoped to the session that started them.
- [Transcription delivery](../web/src/util/transcription.ts) owns the ID,
  timeouts and cancellation of one upload. It can use an already complete
  receipt, checks the returned ID and role, retries transient reads and
  cancels a late acceptance. It never retries the upload. Older servers
  returning a pending status immediately retain the delayed polling path.
- [The backend](../internal/httpapi/voice_transcription.go) bounds raw
  and legacy JSON uploads and validates managed WAVs. Browser uploads
  with a known length up to 1 MiB use a single size-based buffer.
  [Request completion](../internal/voice/requests.go) wakes all waiting
  readers on success, rejection, failure, cancellation, timeout or
  invalidation. An observer disconnect does not cancel another consumer's
  job. Emergency Stop also clears invalidated transcript candidates.

## Capture and recognition checks

The local study generated audio with Windows speech synthesis. David
and Zira each spoke six phrases, including “Stop” and “Pause”. Both
sets used normal volume, 12% amplitude, immediate onset and deterministic
added noise. Zira supplied six additional quiet, immediate onsets. The
desktop segmenter ran with sensitivity 55 and 900 ms silence. Compare
results by counting missing segments as failures, then checking the
actual returned words against the known phrases.

| Capture variant | Original | Final |
| --- | ---: | ---: |
| First voice, four conditions | 23/24 | 24/24 |
| Second voice, five conditions | 25/30 | 30/30 |
| Combined | 48/54 | 54/54 |

The six original misses happened before recognition. Five were quiet
cold starts. In an additional test, the recognizer recovered “What is
playing right now?” over a continuous 120 Hz hum. Real-user word error rates remain unmeasured.

One-minute negative controls used silence, isolated impulses, a
modulated 110 Hz hum, broadband noise and a tenfold noise amplitude
step. Before steady-background handling, the latter three produced
three unwanted clips apiece. All five produced zero in the revised
detector. A browser check routed generated tones from a 48 kHz Web Audio
stream through the actual worklet. It delivered 320-frame blocks at
16 kHz, a 256-frame final block, one detected phrase and no callbacks
after abort. The check needed no microphone permission.

## Android comparison and independent review

Reviewed the Kotlin voice package in MagicHandy Mobile at `6c99895`.
Android code was read only. The comparison covers source behavior,
without a phone benchmark.

| Mobile implementation | Desktop decision |
| --- | --- |
| `SpeechSegmenter.kt`, `AudioHistory.kt` and `Endpointer.kt` use fixed detector windows, padding, hysteresis and bounded turns | Adopt fixed time windows and separate onset and continuation thresholds. Retain the desktop user's sensitivity and silence settings |
| `AutoLevel.kt` uses detector-informed digital gain for Android capture | Retain browser gain control, echo cancellation and the saved noise suppression choice. Do not stack another uncalibrated gain stage |
| `RecognizerQueue.kt` budgets waiting audio and prioritizes short checks | Bound completed desktop clips at recognition rate. Preserve ordered chat handoff and the existing overflow warning |
| `Transcriber.kt` uses an in-memory Sherpa ONNX recognizer with serial decoding | Keep the separately managed local worker, pure-Go core and one serial recognition queue |
| `SpokenStopWatch.kt` and `VoiceDecoder.kt` check short sounds and rolling windows for Stop | Preserve the desktop authority boundary. Only accepted whole transcripts enter the existing chat control path. The Emergency Stop button remains independent of ASR |

Claude Opus 5.5 at max effort reviewed selected desktop and Kotlin
excerpts with tools disabled. Its sustained-noise objection reproduced,
and its suggestions informed the pause-aware cap, drain-failure and
restart tests. The worklet already bounds normal draining and emits
fixed-duration windows. The production composer accepts a transcript
before the assistant finishes. Adding another delivery queue would
duplicate that behavior. A suggested 250 ms manual gate could discard
a short instruction, so manual PCM filters digital silence only.
The subsequent [Silero revision](speech-detectors-2026-12-13.md) adopted
the mobile model and tested TEN. Desktop prioritizes completed short
phrases and retains the existing Stop path. Android's rolling spoken-Stop
decoder remains mobile-only. Never rely on a detector as an emergency switch.

## Reproduction and remaining work

From the repository root, the following checks run without a microphone,
hardware connection or hosted provider.

```powershell
go test -count=1 ./internal/voice/... ./internal/httpapi -run 'TestTranscriptionWait|TestReadRecording|TestVoiceTranscription|TestManagedParakeetTranscription'
go test ./internal/httpapi -run '^$' -bench '^BenchmarkReadRecording$' -benchmem
npm --prefix web test -- src/components/VoiceComposerControls.test.tsx src/util/voice-activity.test.ts src/util/voice-capture.test.ts src/util/recording.test.ts src/util/transcription.test.ts
```

The synthetic clip generators, local worker harness, benchmark rows
and review state remain under the ignored `.scratch/stt-1213/` directory
on the review host. They are separate from the repository unit tests.
For release acceptance, test real Chrome and Edge microphone paths,
several speakers and languages, nearby playback, fluctuating noise and
Bluetooth headset changes. Inspect early cutoffs on long sustained
sounds and false starts on speech-like noise. The desktop detector
uses signal energy and cannot reliably separate speech from other
sounds. Track onset misses, unwanted submissions, transcription errors
and end-of-speech to text separately. Keep actual recordings private.
