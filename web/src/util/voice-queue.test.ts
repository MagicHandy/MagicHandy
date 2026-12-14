import { describe, expect, it, vi } from "vitest";
import { VoiceSegmentQueue, type VoiceSegment } from "./voice-queue";

const transcripts = new WeakMap<Blob, string>();

function segment(text: string, brief = false): VoiceSegment {
  const wav = new Blob();
  transcripts.set(wav, text);
  return { wav, sequence: 7, brief };
}

function transcript(item: VoiceSegment) {
  return Promise.resolve(transcripts.get(item.wav));
}

describe("completed phrase priority", () => {
  it("recognizes a brief candidate first but retains ordinary delivery order without decoding twice", async () => {
    const q = new VoiceSegmentQueue();
    const decode = vi.fn(transcript);
    const earlier = segment("What is playing?");
    const later = segment("Do not stop yet.", true);
    q.add(earlier);
    q.add(later);
    expect(await q.next(decode)).toBeUndefined();
    expect(decode).toHaveBeenCalledWith(later);
    expect((await q.next(decode))?.text).toBe("What is playing?");
    expect((await q.next(decode))?.text).toBe("Do not stop yet.");
    expect(decode).toHaveBeenCalledTimes(2);
    expect(q.length).toBe(0);
  });

  it.each(["Pause.", "Stop now!"])("reserves one bounded slot for %s and retires older requests to review", async control => {
    const q = new VoiceSegmentQueue();
    for (let i = 0; i < 3; i++) expect(q.add(segment("Older"))).toBe(true);
    expect(q.add(segment("overflow"))).toBe(false);
    expect(q.add(segment(control, true))).toBe(true);
    expect(q.add(segment("more", true))).toBe(false);
    expect(await q.next(transcript)).toMatchObject({ text: control, sequence: 7 });
    while (q.length) expect(await q.next(transcript)).toMatchObject({ text: "Older", review: true });
  });

  it("never promotes a fragment to an ordinary request or a reviewed phrase to a command", async () => {
    const q = new VoiceSegmentQueue();
    q.add({ ...segment("do not stop", true), controlOnly: true });
    q.add({ ...segment("Stop", true), review: true });
    expect(await q.next(transcript)).toBeUndefined();
    expect(await q.next(transcript)).toMatchObject({ text: "Stop", review: true });
  });

  it("backs off after a priority turn to avoid starving regular work", async () => {
    const q = new VoiceSegmentQueue();
    q.add(segment("One"));
    q.add(segment("Two", true));
    q.add(segment("Three", true));
    expect(await q.next(transcript)).toBeUndefined();
    expect((await q.next(transcript))?.text).toBe("One");
    expect(await q.next(transcript)).toBeUndefined();
    expect((await q.next(transcript))?.text).toBe("Two");
    expect((await q.next(transcript))?.text).toBe("Three");
  });
});
