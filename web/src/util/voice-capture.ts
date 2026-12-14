export interface PCMStream {
  sampleRate: number;
  // Ordinary release drains the partial audio block. Emergency Stop
  // always calls stop directly and discards anything still in transit.
  finish?: () => Promise<void>;
  stop: () => void;
}

const PROCESSOR_NAME = "magichandy-pcm-capture";
const PROCESSOR_SOURCE = `
class MagicHandyPCMCapture extends AudioWorkletProcessor {
  constructor() {
    super();
    this.blockSize = Math.round(sampleRate / 50);
    this.pending = new Float32Array(this.blockSize);
    this.offset = 0;
    this.finished = false;
    this.port.onmessage = () => {
      this.finished = true;
      if (this.offset) this.emit();
      this.port.postMessage(null);
    };
  }
  emit() {
    const ready = this.pending.subarray(0, this.offset);
    this.port.postMessage(ready, [ready.buffer]);
    this.offset = 0;
  }
  process(inputs) {
    if (this.finished) return false;
    const mono = inputs[0]?.[0];
    if (!mono) return true;
    for (let i = 0; i < mono.length; i++) {
      this.pending[this.offset++] = mono[i];
      if (this.offset === this.blockSize) {
        this.emit();
        this.pending = new Float32Array(this.blockSize);
      }
    }
    return true;
  }
}
registerProcessor("${PROCESSOR_NAME}", MagicHandyPCMCapture);
`;

function microphoneContext(stream: MediaStream) {
  // Let the browser perform filtered rate conversion once, before its
  // worklet posts anything to the main thread. Some engines only accept
  // a source at the microphone's native context rate.
  let context: AudioContext | undefined;
  try {
    context = new AudioContext({ latencyHint: "interactive", sampleRate: 16000 });
    return { context, source: context.createMediaStreamSource(stream) };
  } catch (error) {
    if (context) void context.close().catch(() => undefined);
    if (!(error instanceof DOMException && error.name === "NotSupportedError")) throw error;
    const fallback = new AudioContext({ latencyHint: "interactive" });
    try {
      return { context: fallback, source: fallback.createMediaStreamSource(stream) };
    } catch (failure) {
      void fallback.close().catch(() => undefined);
      throw failure;
    }
  }
}

export async function openPCMStream(
  stream: MediaStream,
  onSamples: (samples: Float32Array) => void,
  signal?: AbortSignal,
  onFailure?: () => void,
): Promise<PCMStream> {
  signal?.throwIfAborted();
  const { context, source } = microphoneContext(stream);
  let capture: AudioWorkletNode | undefined;
  let silence: GainNode | undefined;
  let stopped = false;
  let drained: (() => void) | undefined;
  let drainTimer: number | undefined;
  let resumeTimer: number | undefined;
  let recovering = false;
  // A suspended or interrupted context delivers no samples and raises no
  // processor error. Try one resume. If capture does not run again within
  // a second, end it visibly instead of listening to nothing.
  function stateChanged() {
    if (stopped || recovering || context.state === "running" || context.state === "closed") return;
    recovering = true;
    const timedOut = new Promise<boolean>(resolve => { resumeTimer = window.setTimeout(() => resolve(false), 1000); });
    const resumed = context.resume().then(() => context.state === "running", () => false);
    void Promise.race([resumed, timedOut]).then(running => {
      window.clearTimeout(resumeTimer);
      recovering = false;
      if (running || stopped) return;
      stop();
      onFailure?.();
    });
  }
  function stop() {
    if (stopped) return;
    stopped = true;
    signal?.removeEventListener("abort", stop);
    context.removeEventListener?.("statechange", stateChanged);
    window.clearTimeout(drainTimer);
    window.clearTimeout(resumeTimer);
    if (capture) {
      capture.port.onmessage = null;
      capture.onprocessorerror = null;
      capture.port.close();
      capture.disconnect();
    }
    source.disconnect();
    silence?.disconnect();
    void context.close().catch(() => undefined);
    drained?.();
  }
  signal?.addEventListener("abort", stop, { once: true });
  let moduleURL = "";
  try {
    if (!context.audioWorklet) throw new Error("Continuous voice input requires AudioWorklet support.");
    moduleURL = URL.createObjectURL(new Blob([PROCESSOR_SOURCE], { type: "text/javascript" }));
    await context.audioWorklet.addModule(moduleURL);
    signal?.throwIfAborted();
    capture = new AudioWorkletNode(context, PROCESSOR_NAME, { channelCount: 1, channelCountMode: "explicit" });
    capture.onprocessorerror = () => {
      stop();
      onFailure?.();
    };
    silence = context.createGain();
    silence.gain.value = 0;
    source.connect(capture);
    capture.connect(silence);
    silence.connect(context.destination);
    await context.resume();
    signal?.throwIfAborted();
    if (stopped) throw new Error("Microphone capture ended during startup.");
    capture.port.onmessage = (event: MessageEvent<unknown>) => {
      if (stopped) return;
      if (event.data === null) stop();
      else if (event.data instanceof Float32Array && event.data.length) onSamples(event.data);
    };
    context.addEventListener?.("statechange", stateChanged);
  } catch (error) {
    stop();
    throw error;
  } finally {
    if (moduleURL) URL.revokeObjectURL(moduleURL);
  }

  let finishing: Promise<void> | undefined;
  return {
    sampleRate: context.sampleRate,
    stop,
    finish: () => finishing ??= new Promise<void>((resolve) => {
      if (stopped) return resolve();
      drained = resolve;
      drainTimer = window.setTimeout(stop, 250);
      try { capture!.port.postMessage("finish"); } catch { stop(); }
    }),
  };
}
