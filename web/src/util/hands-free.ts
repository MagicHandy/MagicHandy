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
  private overlap = false;

  constructor(options: VoiceActivityOptions) {
    this.vad = new VoiceActivitySegmenter(options);
    this.prefixFrames = Math.ceil(options.sampleRate * 0.5);
  }

  push(samples: Float32Array, playing: boolean) {
    if (playing) this.playbackLeft = this.prefixFrames;
    const result = this.vad.push(samples);
    this.overlap ||= this.playbackLeft > 0;
    this.playbackLeft = Math.max(0, this.playbackLeft - samples.length);
    const review = this.overlap;
    if (!result.speaking) this.overlap = false;
    return { ...result, review };
  }

  flush() { return { segment: this.vad.flush(), review: this.overlap }; }
}
