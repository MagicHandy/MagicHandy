import { afterEach, describe, expect, it, vi } from "vitest";
import { openPCMStream } from "./voice-capture";

function fixture(nativeRateOnly = false) {
  const stream = {} as MediaStream;
  const close = vi.fn(async () => undefined);
  const revoke = vi.fn();
  const addModule = vi.fn(async (): Promise<void> => undefined);
  const port = {
    onmessage: null as ((message: { data: unknown }) => void) | null,
    postMessage: vi.fn(), close: vi.fn(),
  };
  const source = { connect: vi.fn(), disconnect: vi.fn() };
  const node = { port, connect: vi.fn(), disconnect: vi.fn() };
  vi.stubGlobal("URL", { createObjectURL: () => "blob:synthetic", revokeObjectURL: revoke });
  vi.stubGlobal("AudioContext", class {
    constructor(options: AudioContextOptions) {
      if (nativeRateOnly && options.sampleRate) throw new DOMException("rate", "NotSupportedError");
    }
    sampleRate = nativeRateOnly ? 48000 : 16000;
    close = close;
    audioWorklet = { addModule };
    createMediaStreamSource = () => source;
    createGain = () => ({ gain: { value: 1 }, connect: vi.fn(), disconnect: vi.fn() });
    resume = async () => {};
  });
  vi.stubGlobal("AudioWorkletNode", class { constructor() { return node; } });
  return { stream, close, port, revoke, addModule };
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("PCM capture lifetime", () => {
  it("drains a partial block only on ordinary release and closes once", async () => {
    const { stream, port, close, revoke } = fixture();
    const onSamples = vi.fn();
    const pcm = await openPCMStream(stream, onSamples);
    expect(pcm.sampleRate).toBe(16000);
    expect(revoke).toHaveBeenCalledOnce();
    const finished = pcm.finish!();
    const late = port.onmessage!;
    late({ data: new Float32Array(128) });
    late({ data: null });
    await finished;
    late({ data: new Float32Array(128) });
    pcm.stop();
    expect(onSamples).toHaveBeenCalledOnce();
    expect(close).toHaveBeenCalledOnce();
    expect(port.close).toHaveBeenCalledOnce();
  });

  it("immediately stops during a stalled native-rate drain", async () => {
    const { stream, port, close } = fixture(true);
    const controller = new AbortController();
    const send = vi.fn();
    const pcm = await openPCMStream(stream, send, controller.signal);
    expect(pcm.sampleRate).toBe(48000);
    const late = port.onmessage!;
    const finishing = pcm.finish!();
    controller.abort();
    late({ data: new Float32Array(240) });
    await finishing;
    expect(send).not.toHaveBeenCalled();
    expect(close).toHaveBeenCalledOnce();
  });

  it("bounds a missing drain acknowledgement", async () => {
    vi.useFakeTimers();
    const { stream, close } = fixture();
    const pcm = await openPCMStream(stream, vi.fn());
    const finishing = pcm.finish!();
    await vi.advanceTimersByTimeAsync(251);
    await finishing;
    expect(close).toHaveBeenCalledOnce();
  });

  it("closes the audio context even while the worklet module is loading", async () => {
    const { stream, addModule, close, revoke } = fixture();
    const controller = new AbortController();
    let complete!: () => void;
    addModule.mockReturnValueOnce(new Promise<void>(resolve => { complete = resolve; }));
    const start = openPCMStream(stream, vi.fn(), controller.signal);
    controller.abort();
    expect(close).toHaveBeenCalledOnce();
    complete();
    await expect(start).rejects.toMatchObject({ name: "AbortError" });
    expect(revoke).toHaveBeenCalledOnce();
    expect(close).toHaveBeenCalledOnce();
  });
});

describe("PCM capture suspension", () => {
  function suspendable(resumes: boolean) {
    const listeners = new Set<() => void>();
    const context = {
      state: "running" as AudioContextState,
      sampleRate: 16000,
      close: vi.fn(async () => undefined),
      audioWorklet: { addModule: vi.fn(async () => undefined) },
      createMediaStreamSource: () => ({ connect: vi.fn(), disconnect: vi.fn() }),
      createGain: () => ({ gain: { value: 1 }, connect: vi.fn(), disconnect: vi.fn() }),
      resume: vi.fn(async () => { if (resumes) context.state = "running"; }),
      addEventListener: (_type: string, listener: () => void) => { listeners.add(listener); },
      removeEventListener: (_type: string, listener: () => void) => { listeners.delete(listener); },
    };
    const port = { onmessage: null, postMessage: vi.fn(), close: vi.fn() };
    vi.stubGlobal("URL", { createObjectURL: () => "blob:synthetic", revokeObjectURL: vi.fn() });
    vi.stubGlobal("AudioContext", class { constructor() { return context; } });
    vi.stubGlobal("AudioWorkletNode", class { constructor() { return { port, connect: vi.fn(), disconnect: vi.fn() }; } });
    const suspend = () => {
      context.state = "suspended";
      for (const listener of [...listeners]) listener();
    };
    return { context, listeners, suspend };
  }

  it("ends capture visibly when a suspended context cannot resume", async () => {
    vi.useFakeTimers();
    const { context, listeners, suspend } = suspendable(false);
    const onFailure = vi.fn();
    const pcm = await openPCMStream({} as MediaStream, vi.fn(), undefined, onFailure);
    suspend();
    await vi.advanceTimersByTimeAsync(1000);
    expect(onFailure).toHaveBeenCalledOnce();
    expect(context.close).toHaveBeenCalledOnce();
    expect(listeners.size).toBe(0);
    pcm.stop();
    expect(onFailure).toHaveBeenCalledOnce();
  });

  it("keeps capturing after one successful resume", async () => {
    vi.useFakeTimers();
    const { context, listeners, suspend } = suspendable(true);
    const onFailure = vi.fn();
    const pcm = await openPCMStream({} as MediaStream, vi.fn(), undefined, onFailure);
    suspend();
    await vi.advanceTimersByTimeAsync(1000);
    expect(onFailure).not.toHaveBeenCalled();
    expect(context.close).not.toHaveBeenCalled();
    pcm.stop();
    expect(context.close).toHaveBeenCalledOnce();
    expect(listeners.size).toBe(0);
  });
});
