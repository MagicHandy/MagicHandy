import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import { transcribeRecording } from "./transcription";

vi.mock("../api/client", () => ({
  api: {
    voiceTranscribe: vi.fn(),
    voiceRequest: vi.fn(),
    voiceRequestCancel: vi.fn(async () => ({})),
  },
}));

const audio = new Blob(["wav"]);
const queued = { id: "asr-1", type: "transcribe", role: "asr", state: "queued", created_at: "now" };
const done = { ...queued, state: "done", transcript: [{ text: " Speech. ", confidence: 1 }] };

afterEach(() => {
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe("transcription delivery", () => {
  it("uses a terminal upload response without a redundant read", async () => {
    vi.mocked(api.voiceTranscribe).mockResolvedValueOnce({ request: done });
    expect(await transcribeRecording(audio, 8, new AbortController())).toBe("Speech.");
    expect(api.voiceRequest).not.toHaveBeenCalled();
    expect(api.voiceRequestCancel).not.toHaveBeenCalled();
  });

  it("cancels a late acceptance without starting a read", async () => {
    const controller = new AbortController();
    vi.mocked(api.voiceTranscribe).mockResolvedValueOnce({ request: queued });
    const result = transcribeRecording(audio, 8, controller);
    controller.abort();
    expect(await result).toBe("");
    expect(api.voiceRequest).not.toHaveBeenCalled();
    expect(api.voiceRequestCancel).toHaveBeenCalledOnce();
    expect(api.voiceRequestCancel).toHaveBeenCalledWith("asr-1");
  });

  it("rejects a different job without canceling it", async () => {
    vi.mocked(api.voiceTranscribe).mockResolvedValueOnce({ request: queued });
    vi.mocked(api.voiceRequest).mockResolvedValueOnce({ request: { ...done, id: "asr-2" } });
    await expect(transcribeRecording(audio, 8, new AbortController())).rejects.toThrow(/wrong request/);
    expect(api.voiceRequestCancel).toHaveBeenCalledOnce();
    expect(api.voiceRequestCancel).toHaveBeenCalledWith("asr-1");
  });

  it("cancels a long read once at the recognition deadline", async () => {
    vi.useFakeTimers();
    vi.mocked(api.voiceTranscribe).mockResolvedValueOnce({ request: queued });
    vi.mocked(api.voiceRequest).mockImplementationOnce((_id, signal) => new Promise((_resolve, reject) => {
      signal?.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")));
    }));
    const result = expect(transcribeRecording(audio, 8, new AbortController())).rejects.toThrow(/timed out/);
    await vi.advanceTimersByTimeAsync(90_001);
    await result;
    expect(api.voiceRequestCancel).toHaveBeenCalledOnce();
    expect(api.voiceRequestCancel).toHaveBeenCalledWith("asr-1");
    expect(api.voiceTranscribe).toHaveBeenCalledOnce();
  });
});
