import { readFileSync } from "node:fs";
import { webcrypto } from "node:crypto";
import { describe, expect, it, vi } from "vitest";
import { Silero, verifySilero } from "./silero";
import { HandsFreeInput, prepareDetector } from "./hands-free";
import { VoiceActivitySegmenter } from "./voice-activity";

describe("hands-free detection", () => {
  it("checks the pinned asset and matches recurrent ONNX Runtime outputs", async () => {
    vi.stubGlobal("crypto", webcrypto);
    try {
      const bytes = Uint8Array.from(readFileSync("assets/silero-9e2449e1.onnx"));
      const model = await verifySilero(bytes.buffer);
      bytes[100] ^= 1;
      await expect(verifySilero(bytes.buffer)).rejects.toThrow("Unexpected");
      // Reference: one CPU thread, x=[1,512], zero initial h,c=[2,1,64].
      // Pure tones nearly cancel in many bins. ONNX CPU accumulates in
      // float32 while JS accumulates dot products in double precision.
      const golden = [0.0414758, 0.0428662, 0.0704249, 0.1079309, 0.1570998, 0.1556351,
        0.1469356, 0.1413306, 0.1202318, 0.0933625, 0.0684623, 0.050502, 0.0360378,
        0.0269878, 0.020764, 0.0168759, 0.0737877, 0.2945279, 0.4820262, 0.4511869];
      for (let pass = 0; pass < 2; pass++) {
        const detector = new Silero(model);
        golden.forEach((expected, k) => {
          const frame = Float32Array.from({ length: 512 }, (_, i) =>
            k < 2 || k > 15 ? 0 : 0.04 * [110 + 3 * k, 220 + 6 * k, 920 + 7 * k]
              .reduce((sum, hz) => sum + Math.sin(2 * Math.PI * hz * i / 16000), 0));
          expect(Math.abs(detector.probability(frame) - expected)).toBeLessThan(0.0002);
        });
      }
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("computes the spectrum with a verified FFT that matches the basis product", async () => {
    vi.stubGlobal("crypto", webcrypto);
    try {
      const model = await verifySilero(Uint8Array.from(readFileSync("assets/silero-9e2449e1.onnx")).buffer);
      const fast = new Silero(model);
      const reference = new Silero(model);
      expect(fast.fft).toBeDefined();
      reference.fft = undefined;
      let seed = 7;
      const noise = () => ((seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648) - 0.5;
      for (let k = 0; k < 40; k++) {
        const frame = Float32Array.from({ length: 512 }, (_, i) =>
          0.03 * Math.sin(2 * Math.PI * (180 + 37 * k) * i / 16000) + 0.02 * noise());
        expect(Math.abs(fast.probability(frame) - reference.probability(frame))).toBeLessThan(1e-5);
      }
      // A basis that is not a windowed DFT keeps the original product.
      const altered = { ...model, basis: model.basis.slice() };
      altered.basis[129 * 256 + 3] += 0.01;
      expect(new Silero(altered).fft).toBeUndefined();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("handles a missing asset, timeout and cancellation before retrying with fresh recurrent state", async () => {
    const bytes = Uint8Array.from(readFileSync("assets/silero-9e2449e1.onnx"));
    const request = vi.fn()
      .mockResolvedValueOnce({ ok: false })
      .mockImplementationOnce(() => new Promise(() => {}))
      .mockImplementationOnce(() => new Promise(() => {}))
      .mockResolvedValue({ ok: true, arrayBuffer: async () => bytes.buffer });
    vi.stubGlobal("crypto", webcrypto);
    vi.stubGlobal("fetch", request);
    vi.useFakeTimers();
    try {
      const session = new AbortController();
      expect(await prepareDetector(session.signal)).toBeUndefined();
      const pending = prepareDetector(session.signal);
      await vi.advanceTimersByTimeAsync(1500);
      expect(await pending).toBeUndefined();
      expect(request.mock.calls[1][1].signal.aborted).toBe(true);
      const canceled = prepareDetector(session.signal);
      await vi.advanceTimersByTimeAsync(0);
      session.abort();
      expect(await canceled).toBeUndefined();
      expect(request.mock.calls[2][1].signal.aborted).toBe(true);
      const first = await prepareDetector(new AbortController().signal);
      const another = await prepareDetector(new AbortController().signal);
      expect(first).toBeDefined();
      expect(first).not.toBe(another);
      expect(request).toHaveBeenCalledTimes(4);
      expect(request).toHaveBeenLastCalledWith("/assets/silero-9e2449e1.onnx",
        expect.objectContaining({ credentials: "same-origin", redirect: "error" }));
    } finally {
      vi.useRealTimers();
      vi.unstubAllGlobals();
    }
  });

  const options = { sampleRate: 16000, sensitivity: 55, silenceMillis: 900 };
  const voice = new Float32Array(320).fill(0.04);
  const quiet = new Float32Array(320);
  const detector = { probability: samples => samples.some(n => n) ? 0.999 : 0 };

  it("waits through a pause, ends confident phrases early and honors longer settings", () => {
    for (const silenceMillis of [900, 1500]) {
      const vad = new VoiceActivitySegmenter({ ...options, silenceMillis, detector });
      for (let n = 0; n < 2; n++) {
        for (let j = 0; j < 20; j++) vad.push(voice);
        for (let j = 0; j < 30; j++) expect(vad.push(quiet).segment).toBeUndefined();
      }
      let elapsed = 600;
      while (elapsed <= 1500) {
        elapsed += 20;
        if (vad.push(quiet).segment) break;
      }
      expect(elapsed).toBe(silenceMillis === 900 ? 720 : 1500);
    }
  });

  it("only relaxes the duration floor on completed, control-only candidates", () => {
    const vad = new VoiceActivitySegmenter({ ...options, detector });
    for (let j = 0; j < 8; j++) vad.push(voice);
    expect(vad.flush()).toBeUndefined();
    for (let j = 0; j < 8; j++) vad.push(voice);
    const emitted = Array.from({ length: 50 }, () => vad.push(quiet)).filter(item => item.segment);
    expect(emitted).toMatchObject([{ brief: true, controlOnly: true }]);
  });

  it("does not turn an amplitude-modulated hum into repeated phrases", () => {
    const vad = new VoiceActivitySegmenter({ ...options, detector: { probability: () => 0.93 } });
    for (let i = 0; i < 1200; i++) {
      const motor = Float32Array.from(voice, (_, j) => (0.05 + 0.03 * Math.sin(i / 5)) * Math.sin(j * Math.PI / 40));
      expect(vad.push(motor)).toMatchObject({ speaking: false });
    }
    expect(vad.flush()).toBeUndefined();
  });

  it("preserves analysis window cadence and original PCM at native device rates", () => {
    for (const sampleRate of [16000, 44100, 48000]) {
      const probability = vi.fn(() => 0.999);
      const vad = new VoiceActivitySegmenter({ ...options, sampleRate, detector: { probability } });
      const block = new Float32Array(sampleRate / 50).fill(0.003);
      for (let j = 0; j < 16; j++) vad.push(block);
      expect(probability).toHaveBeenCalledTimes(10);
      expect(probability.mock.calls[0][0]).toHaveLength(512);
      const phrase = vad.flush();
      expect(phrase.length).toBe(16 * block.length);
      expect(phrase[0]).toBeCloseTo(0.003);
    }
  });

  it("keeps the draft disposition through pre-roll and normal release", () => {
    const input = new HandsFreeInput({ ...options, detector });
    input.push(quiet, true);
    for (let j = 0; j < 45; j++) input.push(voice, false);
    expect(input.flush()).toMatchObject({ review: true, segment: expect.any(Float32Array) });
  });
});
