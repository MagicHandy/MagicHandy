import { describe, expect, it } from "vitest";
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
