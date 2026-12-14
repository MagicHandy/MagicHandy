import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import { openPCMStream } from "../util/voice-capture";
import { VoiceComposerControls } from "./VoiceComposerControls";

vi.mock("../api/client", () => ({
  api: {
    voiceTranscribe: vi.fn(),
    voiceRequest: vi.fn(),
    voiceRequestCancel: vi.fn(),
    saveVoiceInputPreferences: vi.fn(),
  },
}));
vi.mock("../util/recording", () => ({
  recordingToWAV: vi.fn(async () => new Blob(["wav"], { type: "audio/wav" })),
  encodePCM16WAV: vi.fn(() => new Uint8Array(48)),
}));
vi.mock("../util/voice-capture", () => ({ openPCMStream: vi.fn() }));

class FakeTrack extends EventTarget {
  readyState: MediaStreamTrackState = "live";
  stop = vi.fn(() => { this.readyState = "ended"; });
}
class FakeStream {
  constructor(readonly track: FakeTrack) {}
  getTracks = () => [this.track] as unknown as MediaStreamTrack[];
  getAudioTracks = () => [this.track] as unknown as MediaStreamTrack[];
}

describe("VoiceComposerControls queued phrases", () => {
  let emitPCM: (samples: Float32Array) => void;
  let stopPCM: ReturnType<typeof vi.fn>;
  let track: FakeTrack;

  beforeEach(() => {
    track = new FakeTrack();
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: vi.fn(async () => new FakeStream(track)),
        enumerateDevices: vi.fn(async () => []),
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      },
    });
    stopPCM = vi.fn();
    vi.mocked(openPCMStream).mockImplementation(async (_stream, onSamples) => {
      emitPCM = onSamples;
      return { sampleRate: 1000, stop: stopPCM };
    });
    vi.mocked(api.voiceTranscribe).mockResolvedValue({
      request: { id: "asr-1", role: "asr", type: "transcribe", state: "done", created_at: "now", transcript: [{ text: "phrase", confidence: 1 }] },
    });
    vi.mocked(api.voiceRequestCancel).mockResolvedValue({
      request: { id: "asr-1", role: "asr", type: "transcribe", state: "canceled", created_at: "now" },
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("keeps draining queued phrases after a failed handoff", async () => {
    let releaseFirst!: () => void;
    let calls = 0;
    const onTranscript = vi.fn(async () => {
      calls++;
      if (calls === 1) {
        await new Promise<void>(resolve => { releaseFirst = resolve; });
        throw new Error("chat handoff failed");
      }
    });
    const showError = vi.fn();
    render(
      <VoiceComposerControls
        disabled={false}
        ready
        unavailableTitle="Unavailable"
        preferences={{ input_mode: "hands_free", input_sensitivity: 55, input_silence_ms: 300, input_noise_suppression: true }}
        onActivityChange={() => undefined}
        onTranscript={onTranscript}
        showError={showError}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    await screen.findByRole("button", { name: /stop hands-free listening/i });

    const speak = () => {
      for (let i = 0; i < 6; i++) emitPCM(new Float32Array(50).fill(0.2));
      for (let i = 0; i < 6; i++) emitPCM(new Float32Array(50));
    };
    act(speak);
    await waitFor(() => expect(onTranscript).toHaveBeenCalledTimes(1));
    // Queue second phrase while first is awaiting onTranscript.
    act(speak);
    await screen.findByText("1 phrase queued");
    // The first handoff fails. The second phrase must still be delivered.
    await act(async () => releaseFirst());
    await waitFor(() => expect(showError).toHaveBeenCalledWith("chat handoff failed"));
    await waitFor(() => expect(onTranscript).toHaveBeenCalledTimes(2), { timeout: 500 });
  });
});
