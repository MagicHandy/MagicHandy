import { describe, expect, it } from "vitest";
import { HandsFreeInput } from "./hands-free";
import { VoiceActivitySegmenter } from "./voice-activity";

const chunk = (value: number, frames = 50) => new Float32Array(frames).fill(value);

describe("VoiceActivitySegmenter", () => {
  it("discards short noise at the silence boundary and accepts the next phrase", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 1000, sensitivity: 55, silenceMillis: 300 });
    for (let index = 0; index < 5; index++) vad.push(chunk(0));
    vad.push(chunk(0.2));
    vad.push(chunk(0.2));
    let result = vad.push(chunk(0));
    for (let index = 1; index < 6; index++) result = vad.push(chunk(0));
    expect(result.speaking).toBe(false);
    expect(result.segment).toBeUndefined();
    for (let index = 0; index < 400; index++) expect(vad.push(chunk(0)).segment).toBeUndefined();
    for (let index = 0; index < 6; index++) vad.push(chunk(0.2));
    expect(vad.flush()?.length).toBeGreaterThanOrEqual(300);
  });
  it("segments repeated phrases without ending the listening session", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 1000, sensitivity: 55, silenceMillis: 300 });
    for (let index = 0; index < 5; index += 1) vad.push(chunk(0));
    for (let index = 0; index < 6; index += 1) vad.push(chunk(0.15));
    let first: Float32Array | undefined;
    for (let index = 0; index < 6; index += 1) first = vad.push(chunk(0)).segment ?? first;
    expect(first?.length).toBeGreaterThan(300);

    for (let index = 0; index < 5; index += 1) vad.push(chunk(0.12));
    let second: Float32Array | undefined;
    for (let index = 0; index < 6; index += 1) second = vad.push(chunk(0)).segment ?? second;
    expect(second?.length).toBeGreaterThan(250);
  });

  it("flushes a final phrase when listening is stopped manually", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 1000, sensitivity: 55, silenceMillis: 600 });
    vad.push(chunk(0));
    for (let index = 0; index < 8; index += 1) vad.push(chunk(0.2));
    expect(vad.flush()?.length).toBeGreaterThan(200);
    expect(vad.flush()).toBeUndefined();
  });

  it("uses sensitivity to reject or accept quiet speech", () => {
    const low = new VoiceActivitySegmenter({ sampleRate: 1000, sensitivity: 5, silenceMillis: 300 });
    const high = new VoiceActivitySegmenter({ sampleRate: 1000, sensitivity: 95, silenceMillis: 300 });
    for (let index = 0; index < 5; index += 1) {
      low.push(chunk(0));
      high.push(chunk(0));
    }
    for (let index = 0; index < 5; index += 1) {
      low.push(chunk(0.008));
      high.push(chunk(0.008));
    }
    expect(low.flush()).toBeUndefined();
    expect(high.flush()).toBeDefined();
  });

  it("calibrates steady room noise before accepting louder speech", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 1000, sensitivity: 55, silenceMillis: 300 });
    for (let index = 0; index < 12; index += 1) vad.push(chunk(0.02));
    expect(vad.flush()).toBeUndefined();

    for (let index = 0; index < 5; index += 1) vad.push(chunk(0.12));
    expect(vad.flush()).toBeDefined();
  });

  it("keeps a clear short word spoken before calibration finishes", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 16000, sensitivity: 55, silenceMillis: 300 });
    for (let i = 0; i < 10; i++) vad.push(chunk(0.1, 320));
    let result;
    for (let i = 0; i < 15; i++) result = vad.push(chunk(0, 320));
    expect(result?.segment?.length).toBe(3200 + 4000);
    expect(result?.segment?.[0]).toBeCloseTo(0.1);
    expect(vad.flush()).toBeUndefined();
  });

  it("keeps a soft ending but requires a full onset to interrupt a pause", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 16000, sensitivity: 55, silenceMillis: 300 });
    for (let i = 0; i < 15; i++) vad.push(chunk(0, 320));
    for (let i = 0; i < 10; i++) vad.push(chunk(0.1, 320));
    for (let i = 0; i < 20; i++) expect(vad.push(chunk(0.0038, 320)).speaking).toBe(true);
    vad.push(chunk(0, 320));
    for (let i = 0; i < 13; i++) expect(vad.push(chunk(0.0038, 320)).segment).toBeUndefined();
    expect(vad.push(chunk(0, 320)).segment).toBeDefined();
  });

  it("detects a quiet word rising above a quiet startup background", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 16000, sensitivity: 55, silenceMillis: 300 });
    for (let i = 0; i < 3; i++) vad.push(chunk(0.001, 320));
    for (let i = 0; i < 10; i++) vad.push(chunk(0.012, 320));
    expect(vad.flush()).toBeDefined();
  });

  it.each([0, 0.002, 0.01, 0.02])("ignores room tone %f after device startup silence and isolated clicks", (amplitude) => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 16000, sensitivity: 55, silenceMillis: 300 });
    for (let i = 0; i < 2; i++) vad.push(chunk(0, 320));
    for (let i = 0; i < 250; i++) {
      const result = vad.push(chunk(i % 25 === 20 ? 0.15 : amplitude, 320));
      expect(result.segment).toBeUndefined();
      expect(result.speaking).toBe(false);
    }
    expect(vad.flush()).toBeUndefined();
  });

  it("learns a sustained loud background without uploading it, then detects a voice above it", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 16000, sensitivity: 55, silenceMillis: 300 });
    for (let i = 0; i < 1200; i++) {
      const result = vad.push(chunk(i < 100 ? 0.004 : 0.05 + 0.003 * Math.sin(i / 4), 320));
      expect(result.segment).toBeUndefined();
    }
    expect(vad.flush()).toBeUndefined();
    for (let i = 0; i < 15; i++) vad.push(chunk(0.17, 320));
    for (let i = 0; i < 14; i++) expect(vad.push(chunk(0.05, 320)).segment).toBeUndefined();
    expect(vad.push(chunk(0.05, 320)).segment).toBeDefined();
  });

  it("splits at a recent pause without duplicating or losing the resumed words", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 1000, sensitivity: 55, silenceMillis: 500, maxPhraseSeconds: 5 });
    const phrase = [];
    for (let i = 0; i < 100; i++) {
      const block = chunk(i < 80 ? (i % 2 ? 0.08 : 0.25) : i < 84 ? 0 : 0.4);
      const result = vad.push(block);
      if (result.segment) phrase.push(result.segment);
    }
    expect(phrase).toHaveLength(1);
    expect(phrase[0]).toHaveLength(4200);
    expect(vad.flush()).toEqual(chunk(0.4, 800));
  });
});

describe("hands-free detector edge cases", () => {
  // A short word after silence has fewer than four texture blocks, so the
  // motor threshold cannot be applied yet. Silero p=0.85 clears the onset.
  it("keeps a short confident word right after silence", () => {
    const detector = { probability: (samples: Float32Array) => samples.some(v => Math.abs(v) > 0.001) ? 0.85 : 0 };
    const vad = new VoiceActivitySegmenter({ sampleRate: 16000, sensitivity: 55, silenceMillis: 900, detector });
    const silence = new Float32Array(320);
    for (let i = 0; i < 10; i++) vad.push(silence);
    for (const hz of [200, 1800, 450, 2600, 320, 1400, 700]) {
      vad.push(Float32Array.from({ length: 320 }, (_, i) => 0.08 * Math.sin(2 * Math.PI * hz * i / 16000)));
    }
    const emitted = [];
    for (let i = 0; i < 60; i++) {
      const result = vad.push(silence);
      if (result.segment) emitted.push(result);
    }
    expect(emitted).toHaveLength(1);
    expect(emitted[0].controlOnly).toBe(true);
  });

  // Sound above the model's 8 kHz band at a 48 kHz capture rate is
  // filtered before Silero, so it must not make changing speech look steady.
  it("measures texture in the band the model hears", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 48000, sensitivity: 55, silenceMillis: 900, detector: { probability: () => 0.85 } });
    let spoke = false;
    [200, 1800, 400, 2400, 300, 1600, 500, 2200, 350, 1500, 250, 2000].forEach((hz, b) => {
      const block = Float32Array.from({ length: 960 }, (_, i) => {
        const t = (b * 960 + i) / 48000;
        return 0.04 * Math.sin(2 * Math.PI * hz * t) + 0.08 * Math.sin(2 * Math.PI * 14000 * t);
      });
      spoke ||= vad.push(block).speaking;
    });
    expect(spoke).toBe(true);
  });

  // A hot microphone can clip loud speech into a level that never varies.
  // The energy fallback must not learn that as the room's noise floor.
  it("does not learn clipped speech as background", () => {
    const vad = new VoiceActivitySegmenter({ sampleRate: 16000, sensitivity: 55, silenceMillis: 900 });
    const silence = new Float32Array(320);
    for (let i = 0; i < 15; i++) vad.push(silence);
    const segments = [];
    for (const [value, blocks] of [[1, 75], [0.15, 25], [0, 50]] as const) {
      for (let i = 0; i < blocks; i++) {
        const result = vad.push(new Float32Array(320).fill(value));
        if (result.segment) segments.push(result.segment);
      }
    }
    expect(segments).toHaveLength(1);
  });

  it("clears playback review once a long phrase is split after playback", () => {
    const detector = { probability: (samples: Float32Array) => samples.some(v => v !== 0) ? 0.999 : 0 };
    const input = new HandsFreeInput({ sampleRate: 1000, sensitivity: 55, silenceMillis: 500, maxPhraseSeconds: 5, detector });
    const reviews: boolean[] = [];
    const push = (value: number, playing: boolean) => {
      const result = input.push(chunk(value), playing);
      if (result.segment) reviews.push(result.review);
    };
    for (let i = 0; i < 3; i++) push(0.1, true);
    for (let i = 0; i < 110; i++) push(0.1, false);
    for (let i = 0; i < 20; i++) push(0, false);
    expect(reviews).toEqual([true, false]);
    // Playback inside the remainder carried past a pause keeps it for
    // review. The cut part stays conservative, as before.
    const carried = new HandsFreeInput({ sampleRate: 1000, sensitivity: 55, silenceMillis: 500, maxPhraseSeconds: 5, detector });
    const kept: boolean[] = [];
    for (let i = 0; i < 130; i++) {
      const result = carried.push(chunk(i >= 80 && i < 83 ? 0 : i < 110 ? 0.1 : 0), i === 90);
      if (result.segment) kept.push(result.review);
    }
    expect(kept).toEqual([true, true]);
    // A manual flush reports the review once and resets it.
    const flushed = new HandsFreeInput({ sampleRate: 1000, sensitivity: 55, silenceMillis: 500, detector });
    for (let i = 0; i < 6; i++) flushed.push(chunk(0.1), i === 0);
    expect(flushed.flush().review).toBe(true);
    expect(flushed.flush().review).toBe(false);
  });
});
