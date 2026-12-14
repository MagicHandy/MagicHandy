import { VoiceActivitySegmenter, type SpeechDetector, type VoiceActivityOptions } from "./voice-activity";

// Start loading with microphone permission. A missing asset, slow link,
// unsupported Web Crypto or failed integrity check keeps the RMS detector.
export async function prepareDetector(signal: AbortSignal): Promise<SpeechDetector | undefined> {
  if (!globalThis.crypto?.subtle || !globalThis.fetch) return;
  const request = new AbortController();
  const abort = () => request.abort();
  signal.addEventListener("abort", abort, { once: true });
  const timeout = window.setTimeout(abort, 1500);
  try {
    const stopped = new Promise<undefined>(resolve => {
      request.signal.addEventListener("abort", () => resolve(undefined), { once: true });
    });
    const loading = import("./silero").then(({ loadSilero }) => {
      request.signal.throwIfAborted();
      return loadSilero(request.signal);
    });
    return await Promise.race([stopped, loading]);
  } catch {
    return;
  } finally {
    window.clearTimeout(timeout);
    signal.removeEventListener("abort", abort);
  }
}

// Carry playback provenance with the samples, even through pre-roll,
// normal release and an ASR backlog. A VAD cannot identify a speaker.
export class HandsFreeInput {
  private readonly vad: VoiceActivitySegmenter;
  private readonly prefixFrames: number;
  private playbackLeft = 0;
  private sinceOverlap = Infinity;
  private overlap = false;

  constructor(options: VoiceActivityOptions) {
    this.vad = new VoiceActivitySegmenter(options);
    this.prefixFrames = Math.ceil(options.sampleRate * 0.5);
  }

  push(samples: Float32Array, playing: boolean) {
    if (playing) this.playbackLeft = this.prefixFrames;
    const result = this.vad.push(samples);
    const overlapping = this.playbackLeft > 0;
    this.sinceOverlap = overlapping ? 0 : this.sinceOverlap + samples.length;
    this.overlap ||= overlapping;
    this.playbackLeft = Math.max(0, this.playbackLeft - samples.length);
    const review = this.overlap;
    if (!result.speaking) this.overlap = false;
    // A phrase split at the length cap carries only the speech after it.
    // Keep review for that remainder only if playback overlapped it.
    else if (result.segment) this.overlap = this.sinceOverlap < (result.carried ?? 0);
    return { ...result, review };
  }

  flush() {
    const review = this.overlap;
    this.overlap = false;
    return { segment: this.vad.flush(), review };
  }
}
