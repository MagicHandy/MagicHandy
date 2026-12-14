import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, streamChat } from "../api/client";
import { recordingToWAV } from "../util/recording";
import * as audio from "../util/audio";
import { openPCMStream } from "../util/voice-capture";
import { VoiceComposerControls, type VoiceInputPreferences } from "./VoiceComposerControls";
import { EdgeSessionKeys } from "../shell/EdgeSessionKeys";
import { ChatPanel } from "./ChatPanel";

const chatApp = vi.hoisted(() => ({
  backendOnline: true, readOnly: false, remoteHeld: false, refresh: vi.fn(async () => undefined),
  state: {
    stop_sequence: 7, uptime_seconds: 1, chat: { active_session_id: "voice-chat", latest_seq: 0 },
    settings: { voice: { enabled: true, asr_provider: "parakeet", input_silence_ms: 300 } },
    voice: { workers: { asr: { state: "running", model_state: "ready" } } },
  },
}));
vi.mock("../state/app-state", () => ({ useAppState: () => chatApp, useToast: () => ({ show: vi.fn() }), useMotionState: () => null }));
vi.mock("../state/voice-playback", () => ({ useVoicePlayback: () => ({ queueSpeech: vi.fn() }) }));

vi.mock("../api/client", () => ({
  api: {
    voiceTranscribe: vi.fn(),
    voiceRequest: vi.fn(),
    voiceRequestCancel: vi.fn(),
    saveVoiceInputPreferences: vi.fn(),
    getChatMessages: vi.fn(),
    advanceChatCursor: vi.fn(),
  },
  streamChat: vi.fn(),
  streamChatRepair: vi.fn(),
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

class FakeMediaRecorder {
  static instances: FakeMediaRecorder[] = [];
  static failConstruction = false;
  static isTypeSupported = () => true;
  state: RecordingState = "inactive";
  mimeType: string;
  ondataavailable: ((event: BlobEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  onstart: ((event: Event) => void) | null = null;
  onstop: ((event: Event) => void) | null = null;

  constructor(_stream: MediaStream, options?: MediaRecorderOptions) {
    if (FakeMediaRecorder.failConstruction) throw new Error("recorder startup failed");
    this.mimeType = options?.mimeType ?? "audio/webm";
    FakeMediaRecorder.instances.push(this);
  }

  start() {
    this.state = "recording";
    this.onstart?.(new Event("start"));
  }

  stop() {
    this.state = "inactive";
    this.ondataavailable?.({ data: new Blob(["recording"], { type: this.mimeType }) } as BlobEvent);
    this.onstop?.(new Event("stop"));
  }
}

const voiceTranscribe = vi.mocked(api.voiceTranscribe);
const voiceRequest = vi.mocked(api.voiceRequest);
const voiceRequestCancel = vi.mocked(api.voiceRequestCancel);
const saveVoiceInputPreferences = vi.mocked(api.saveVoiceInputPreferences);
const openPCM = vi.mocked(openPCMStream);

const preferences = {
  input_mode: "hands_free" as const,
  input_sensitivity: 55,
  input_silence_ms: 300,
  input_noise_suppression: true,
};

describe("VoiceComposerControls", () => {
  let track: FakeTrack;
  let getUserMedia: ReturnType<typeof vi.fn>;
  let enumerateDevices: ReturnType<typeof vi.fn>;
  let emitPCM: (samples: Float32Array) => void;
  let stopPCM: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    FakeMediaRecorder.instances = [];
    FakeMediaRecorder.failConstruction = false;
    track = new FakeTrack();
    getUserMedia = vi.fn(async () => new FakeStream(track));
    enumerateDevices = vi.fn(async () => [
      { kind: "audioinput", deviceId: "usb-mic", label: "Studio microphone", groupId: "group", toJSON: () => ({}) },
    ]);
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: { getUserMedia, enumerateDevices, addEventListener: vi.fn(), removeEventListener: vi.fn() },
    });
    vi.stubGlobal("MediaRecorder", FakeMediaRecorder);
    vi.stubGlobal("AudioContext", class { close = vi.fn(async () => undefined); });
    stopPCM = vi.fn();
    openPCM.mockImplementation(async (_stream, onSamples) => {
      emitPCM = onSamples;
      return { sampleRate: 1000, stop: stopPCM };
    });
    voiceTranscribe.mockResolvedValue({ request: { id: "asr-3", role: "asr", type: "transcribe", state: "queued", created_at: "now" } });
    voiceRequest.mockResolvedValue({ request: { id: "asr-3", role: "asr", type: "transcribe", state: "done", created_at: "now", transcript: [{ text: "hello", confidence: 1 }] } });
    voiceRequestCancel.mockResolvedValue({ request: { id: "asr-3", role: "asr", type: "transcribe", state: "canceled", created_at: "now" } });
    saveVoiceInputPreferences.mockImplementation(async (patch) => ({ ...preferences, ...patch }));
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  function renderControls(onTranscript = vi.fn(async () => undefined), inputPreferences: VoiceInputPreferences = preferences) {
    const result = render(
      <VoiceComposerControls
        disabled={false}
        ready
        unavailableTitle="Unavailable"
        preferences={inputPreferences}
        onActivityChange={() => undefined}
        onTranscript={onTranscript}
        showError={() => undefined}
      />,
    );
    return { ...result, onTranscript };
  }

  it("keeps hands-free listening active across phrase transcriptions", async () => {
    const hotkey = vi.fn();
    render(<EdgeSessionKeys onAction={hotkey}/>);
    const { onTranscript } = renderControls();

    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    const listening=await screen.findByRole("button", { name: /stop hands-free listening/i });
    act(()=>listening.focus());
    fireEvent.keyDown(listening,{code:"Numpad5",key:"5"});
    expect(hotkey).toHaveBeenCalledWith("moving");
    act(() => {
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50).fill(0.2));
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50));
    });
    await waitFor(() => expect(onTranscript).toHaveBeenCalledWith("hello", undefined));
    expect(screen.getByRole("button", { name: /stop hands-free listening/i })).toBeInTheDocument();
    expect(track.stop).not.toHaveBeenCalled();

    act(() => {
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50).fill(0.2));
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50));
    });
    await waitFor(() => expect(onTranscript).toHaveBeenCalledTimes(2));
    expect(getUserMedia).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: /stop hands-free listening/i }));
    expect(stopPCM).toHaveBeenCalled();
    expect(track.stop).toHaveBeenCalled();
  });

  async function startVoiceChat(words: string[]) {
    vi.mocked(api.getChatMessages).mockResolvedValue({ session_id: "voice-chat", cursor: 0, latest_seq: 0, messages: [] });
    vi.mocked(api.advanceChatCursor).mockResolvedValue({ cursor: 0, session_id: "voice-chat" });
    let asrCount = 0;
    voiceRequest.mockImplementation(async () => ({
      request: { id: "asr-3", role: "asr", type: "transcribe", state: "done", created_at: "now",
        transcript: [{ text: words[asrCount++], confidence: 1 }] },
    }));
    render(<ChatPanel sessionId="voice-chat" />);
    const mic = await screen.findByRole("button", { name: /start hands-free listening/i });
    await waitFor(() => expect(mic).toBeEnabled());
    fireEvent.click(mic);
    await screen.findByRole("button", { name: /stop hands-free listening/i });
    return async () => {
      const expected = asrCount + 1;
      act(() => {
        for (let j = 0; j < 6; j++) emitPCM(new Float32Array(50).fill(0.2));
        for (let j = 0; j < 6; j++) emitPCM(new Float32Array(50));
      });
      await waitFor(() => expect(asrCount).toBe(expected));
    };
  }

  it("delivers ordinary recognized phrases in order once an earlier reply finishes", async () => {
    const words = ["First question", "Second question", "Third question"];
    const chat = vi.mocked(streamChat);
    chat.mockReset();
    let release!: () => void;
    chat.mockImplementationOnce(() => new Promise<void>(resolve => { release = resolve; }));
    chat.mockResolvedValue(undefined);
    const speak = await startVoiceChat(words);
    for (let i = 0; i < words.length; i++) await speak();
    expect(chat.mock.calls.map(call => call[1])).toEqual([words[0]]);
    expect(await screen.findByText("2 phrases queued")).toBeInTheDocument();
    await act(async () => release());
    await waitFor(() => expect(chat.mock.calls.map(call => call[1])).toEqual(words));
    expect(screen.queryByText(/phrases? queued/)).toBeNull();
  });

  it("recognizes new speech during a slow reply and sends a spoken Pause before queued requests", async () => {
    const words = ["Tell me something", "A little faster", "Pause if I say so", "Pause.", "What just happened?"];
    const chat = vi.mocked(streamChat);
    chat.mockReset();
    chat.mockImplementation(async (_id, text, receive, signal) => {
      if (text === words[0]) {
        receive({ event: "status", data: { state: "thinking", user_seq: 1 } });
        await new Promise<void>(resolve => signal!.addEventListener("abort", () => resolve(), { once: true }));
      } else if (text === "Pause.") {
        receive({ event: "status", data: { state: "deterministic_pause", user_seq: 2, stop_sequence: 7 } });
        receive({ event: "message", data: { reply: "Paused.", seq: 3 } });
      }
    });
    const speak = await startVoiceChat(words);
    for (let i = 0; i < words.length; i++) {
      await speak();
      if (i === 2) {
        expect(chat.mock.calls.map(call => call[1])).toEqual([words[0]]);
        expect(await screen.findByText("2 phrases queued")).toBeInTheDocument();
      }
      if (i === 3) expect(await screen.findByText("Paused.")).toBeInTheDocument();
    }
    await waitFor(() => expect(chat.mock.calls.map(call => [call[1], call[4]])).toEqual([
      [words[0], 7], ["Pause.", 7], [words[4], 7],
    ]));
    expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("A little faster\nPause if I say so");
    expect(getUserMedia).toHaveBeenCalledOnce();
    expect(voiceTranscribe).toHaveBeenCalledTimes(5);
  });

  it("returns speech captured during local playback to the draft even for a control", async () => {
    const playback = vi.spyOn(audio, "hasSpeechPlayback").mockReturnValue(true);
    const chat = vi.mocked(streamChat);
    chat.mockReset();
    const speak = await startVoiceChat(["Pause."]);
    await speak();
    playback.mockReturnValue(false);
    await waitFor(() => expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("Pause."));
    expect(chat).not.toHaveBeenCalled();
  });

  it("recovers a dropped transcript poll without submitting the recording twice", async () => {
    voiceRequest.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const { onTranscript } = renderControls();
    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    await screen.findByRole("button", { name: /stop hands-free listening/i });
    act(() => {
      for (let index = 0; index < 6; index++) emitPCM(new Float32Array(50).fill(0.2));
      for (let index = 0; index < 6; index++) emitPCM(new Float32Array(50));
    });
    await waitFor(() => expect(onTranscript).toHaveBeenCalledWith("hello", undefined));
    expect(voiceTranscribe).toHaveBeenCalledOnce();
    expect(voiceRequest).toHaveBeenCalledTimes(2);
    expect(onTranscript).toHaveBeenCalledOnce();
  });

  it("keeps the capture-start Stop sequence when the final phrase is flushed", async () => {
    const props = {
      disabled: false,
      ready: true,
      unavailableTitle: "Unavailable",
      preferences,
      onActivityChange: () => undefined,
      onTranscript: async () => undefined,
      showError: () => undefined,
    };
    const result = render(<VoiceComposerControls {...props} stopSequence={4} />);
    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    await screen.findByRole("button", { name: /stop hands-free listening/i });
    act(() => {
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50).fill(0.2));
    });

    result.rerender(<VoiceComposerControls {...props} stopSequence={undefined} />);
    fireEvent.click(screen.getByRole("button", { name: /stop hands-free listening/i }));

    await waitFor(() => expect(voiceTranscribe).toHaveBeenCalled());
    expect(voiceTranscribe).toHaveBeenCalledWith(expect.any(Blob), "wav", 4, expect.any(AbortSignal));
  });

  it("continues draining queued phrases after one transcription fails", async () => {
    let rejectFirst!: (reason: Error) => void;
    voiceTranscribe.mockImplementationOnce(() => new Promise((_, reject) => { rejectFirst = reject; }));
    const onTranscript = vi.fn(async () => undefined);
    const showError = vi.fn();
    render(
      <VoiceComposerControls
        disabled={false}
        ready
        unavailableTitle="Unavailable"
        preferences={preferences}
        onActivityChange={() => undefined}
        onTranscript={onTranscript}
        showError={showError}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    await screen.findByRole("button", { name: /stop hands-free listening/i });
    const phrase = () => {
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50).fill(0.2));
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50));
    };
    act(phrase);
    await waitFor(() => expect(voiceTranscribe).toHaveBeenCalledTimes(1));
    act(phrase);
    await screen.findByText(/1 phrase queued/i);
    await act(async () => rejectFirst(new Error("first phrase failed")));

    await waitFor(() => expect(onTranscript).toHaveBeenCalledWith("hello", undefined));
    expect(showError).toHaveBeenCalledWith("first phrase failed");
    expect(screen.getByRole("button", { name: /stop hands-free listening/i })).toBeInTheDocument();
  });

  it("aborts an in-flight transcription poll on Emergency Stop", async () => {
    let pollSignal: AbortSignal | undefined;
    voiceRequest.mockImplementation((_id, signal) => new Promise((_resolve, reject) => {
      pollSignal = signal;
      signal?.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")), { once: true });
    }));
    const showError = vi.fn();
    render(
      <VoiceComposerControls
        disabled={false}
        ready
        unavailableTitle="Unavailable"
        preferences={preferences}
        onActivityChange={() => undefined}
        onTranscript={async () => undefined}
        showError={showError}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    await screen.findByRole("button", { name: /stop hands-free listening/i });
    act(() => {
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50).fill(0.2));
      for (let index = 0; index < 6; index += 1) emitPCM(new Float32Array(50));
    });
    await waitFor(() => expect(voiceRequest).toHaveBeenCalled());

    await act(async () => window.dispatchEvent(new Event("magichandy:emergency-stop")));

    await waitFor(() => expect(pollSignal?.aborted).toBe(true));
    expect(voiceRequestCancel).toHaveBeenCalledWith("asr-3");
    expect(track.stop).toHaveBeenCalled();
    expect(showError).not.toHaveBeenCalled();
  });

  it("persists input mode, sensitivity, delay, and noise suppression", async () => {
    renderControls();
    fireEvent.click(screen.getByRole("button", { name: /open voice input menu/i }));
    fireEvent.click(screen.getByRole("button", { name: "Hold to talk" }));
    await waitFor(() => expect(saveVoiceInputPreferences).toHaveBeenCalledWith({ input_mode: "hold" }));

    saveVoiceInputPreferences.mockClear();
    const sensitivity = screen.getByRole("slider", { name: /sensitivity/i });
    fireEvent.change(sensitivity, { target: { value: "72" } });
    fireEvent.pointerUp(sensitivity);
    fireEvent.blur(sensitivity);
    await waitFor(() => expect(saveVoiceInputPreferences).toHaveBeenCalledWith({ input_sensitivity: 72 }));
    expect(saveVoiceInputPreferences).toHaveBeenCalledTimes(1);

    saveVoiceInputPreferences.mockClear();
    const delay = screen.getByRole("slider", { name: /end-of-speech delay/i });
    fireEvent.change(delay, { target: { value: "1300" } });
    fireEvent.pointerUp(delay);
    await waitFor(() => expect(saveVoiceInputPreferences).toHaveBeenCalledWith({ input_silence_ms: 1300 }));

    saveVoiceInputPreferences.mockClear();
    fireEvent.click(screen.getByRole("checkbox", { name: /noise suppression/i }));
    await waitFor(() => expect(saveVoiceInputPreferences).toHaveBeenCalledWith({ input_noise_suppression: false }));
  });

  it("offers hold-to-talk and sends the selected input constraint", async () => {
    renderControls();
    fireEvent.click(screen.getByRole("button", { name: /open voice input menu/i }));
    const input = await screen.findByRole("combobox", { name: "Microphone" });
    fireEvent.change(input, { target: { value: "usb-mic" } });
    fireEvent.click(screen.getByRole("button", { name: "Hold to talk" }));
    fireEvent.click(screen.getByRole("button", { name: /close voice input menu/i }));

    const mic = screen.getByRole("button", { name: "Hold to talk" });
    fireEvent.keyDown(mic, { key: "Enter" });
    await screen.findByRole("button", { name: /stop and transcribe/i });
    fireEvent.keyUp(mic, { key: "Enter" });

    expect(getUserMedia).toHaveBeenCalledWith({ audio: {
      autoGainControl: true,
      deviceId: { exact: "usb-mic" },
      echoCancellation: true,
      noiseSuppression: true,
    } });
    await waitFor(() => expect(voiceTranscribe).toHaveBeenCalled());
    await screen.findByRole("button", { name: "Hold to talk" });
  });

  it("discards active capture immediately on Emergency Stop", async () => {
    const { onTranscript } = renderControls();
    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    await screen.findByRole("button", { name: /stop hands-free listening/i });

    await act(async () => window.dispatchEvent(new Event("magichandy:emergency-stop")));

    await waitFor(() => expect(track.stop).toHaveBeenCalled());
    expect(stopPCM).toHaveBeenCalled();
    expect(onTranscript).not.toHaveBeenCalled();
    expect(voiceTranscribe).not.toHaveBeenCalled();
  });

  it("rejects a microphone stream that resolves after startup is canceled", async () => {
    let resolveStream!: (stream: FakeStream) => void;
    getUserMedia.mockReturnValue(new Promise<FakeStream>((resolve) => { resolveStream = resolve; }));
    renderControls();

    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    fireEvent.click(await screen.findByRole("button", { name: /cancel microphone startup/i }));
    await act(async () => resolveStream(new FakeStream(track)));

    await waitFor(() => expect(track.stop).toHaveBeenCalled());
    expect(FakeMediaRecorder.instances).toHaveLength(0);
    expect(voiceTranscribe).not.toHaveBeenCalled();
  });

  it("falls back to the default input when a selected device disappears", async () => {
    renderControls();
    fireEvent.click(screen.getByRole("button", { name: /open voice input menu/i }));
    const input = await screen.findByRole("combobox", { name: "Microphone" });
    fireEvent.change(input, { target: { value: "usb-mic" } });
    expect(input).toHaveValue("usb-mic");

    enumerateDevices.mockResolvedValue([]);
    fireEvent.click(screen.getByRole("button", { name: /close voice input menu/i }));
    fireEvent.click(screen.getByRole("button", { name: /open voice input menu/i }));

    await waitFor(() => expect(screen.getByRole("combobox", { name: "Microphone" })).toHaveValue("default"));
  });

  it("clears parent activity when removed during capture", async () => {
    const onActivityChange = vi.fn();
    const result = render(
      <VoiceComposerControls
        disabled={false}
        ready
        unavailableTitle="Unavailable"
        preferences={preferences}
        onActivityChange={onActivityChange}
        onTranscript={async () => undefined}
        showError={() => undefined}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    await screen.findByRole("button", { name: /stop hands-free listening/i });
    await waitFor(() => expect(onActivityChange).toHaveBeenCalledWith(true));

    result.unmount();

    expect(onActivityChange).toHaveBeenLastCalledWith(false);
    expect(track.stop).toHaveBeenCalled();
  });

  it("aborts capture when another client advances the Stop sequence", async () => {
    const props = {
      disabled: false,
      ready: true,
      unavailableTitle: "Unavailable",
      preferences,
      onActivityChange: () => undefined,
      onTranscript: async () => undefined,
      showError: () => undefined,
    };
    const result = render(<VoiceComposerControls {...props} stopSequence={4} />);
    fireEvent.click(screen.getByRole("button", { name: /start hands-free listening/i }));
    await screen.findByRole("button", { name: /stop hands-free listening/i });

    result.rerender(<VoiceComposerControls {...props} stopSequence={5} />);

    await waitFor(() => expect(track.stop).toHaveBeenCalled());
    expect(voiceTranscribe).not.toHaveBeenCalled();
  });

  it("releases the stream when recorder construction fails", async () => {
    const showError = vi.fn();
    FakeMediaRecorder.failConstruction = true;
    render(
      <VoiceComposerControls
        disabled={false}
        ready
        unavailableTitle="Unavailable"
        preferences={{ ...preferences, input_mode: "hold" }}
        onActivityChange={() => undefined}
        onTranscript={async () => undefined}
        showError={showError}
      />,
    );

    const mic = screen.getByRole("button", { name: /hold to talk/i });
    fireEvent.keyDown(mic, { key: "Enter" });

    await waitFor(() => expect(track.stop).toHaveBeenCalled());
    expect(showError).toHaveBeenCalledWith("recorder startup failed");
  });

  it("prefers PCM for hold-to-talk, drains the last block and skips lossy decoding", async () => {
    vi.stubGlobal("AudioWorkletNode", class {});
    const encoder = vi.mocked((await import("../util/recording")).encodePCM16WAV);
    const finish = vi.fn(async () => emitPCM(new Float32Array(67)));
    openPCM.mockImplementationOnce(async (_stream, push) => {
      emitPCM = push;
      return { sampleRate: 16000, stop: stopPCM, finish };
    });
    const { onTranscript } = renderControls(vi.fn(), { ...preferences, input_mode: "hold" });
    const mic = screen.getByRole("button", { name: "Hold to talk" });
    fireEvent.keyDown(mic, { key: "Enter" });
    await screen.findByRole("button", { name: /stop and transcribe/i });
    act(() => emitPCM(new Float32Array(320).fill(0.1)));
    fireEvent.keyUp(mic, { key: "Enter" });
    await waitFor(() => expect(onTranscript).toHaveBeenCalledTimes(1));
    expect(finish).toHaveBeenCalledOnce();
    expect(encoder.mock.calls[encoder.mock.calls.length - 1]?.[0][0]).toHaveLength(387);
    expect(FakeMediaRecorder.instances).toHaveLength(0);
    expect(voiceRequest).toHaveBeenCalledWith("asr-3", expect.any(AbortSignal), true);
  });

  it("does not let an old permission failure shut down a newer microphone", async () => {
    let fail!: (reason: Error) => void;
    getUserMedia.mockReturnValueOnce(new Promise((_, reject) => { fail = reject; }));
    renderControls();
    fireEvent.click(screen.getByRole("button", { name: /start hands-free/i }));
    fireEvent.click(await screen.findByRole("button", { name: /cancel microphone/i }));
    fireEvent.click(screen.getByRole("button", { name: /start hands-free/i }));
    await screen.findByRole("button", { name: /stop hands-free/i });
    await act(async () => fail(new Error("stale")));
    expect(track.stop).not.toHaveBeenCalled();
    expect(stopPCM).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: /stop hands-free/i })).toBeEnabled();
  });

  it("discards a hold when Stop arrives during worklet drain", async () => {
    vi.stubGlobal("AudioWorkletNode", class {});
    let drained!: () => void;
    openPCM.mockImplementationOnce(async (_stream, push) => {
      emitPCM = push;
      return { sampleRate: 16000, stop: stopPCM, finish: () => new Promise<void>((resolve) => { drained = resolve; }) };
    });
    renderControls(vi.fn(), { ...preferences, input_mode: "hold" });
    const mic = screen.getByRole("button", { name: "Hold to talk" });
    fireEvent.keyDown(mic, { key: "Enter" });
    await screen.findByRole("button", { name: /stop and transcribe/i });
    act(() => emitPCM(new Float32Array(320)));
    fireEvent.keyUp(mic, { key: "Enter" });
    await act(async () => {
      window.dispatchEvent(new Event("magichandy:emergency-stop"));
      drained();
    });
    expect(stopPCM).toHaveBeenCalledOnce();
    expect(track.stop).toHaveBeenCalledOnce();
    expect(voiceTranscribe).not.toHaveBeenCalled();
  });

  it("never uploads a recording after Stop during fallback decoding", async () => {
    let finish!: (wav: Blob) => void;
    vi.mocked(recordingToWAV).mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    renderControls(vi.fn(), { ...preferences, input_mode: "hold" });
    const mic = screen.getByRole("button", { name: "Hold to talk" });
    fireEvent.keyDown(mic, { key: "Enter" });
    await screen.findByRole("button", { name: /stop and transcribe/i });
    fireEvent.keyUp(mic, { key: "Enter" });
    await act(async () => {
      window.dispatchEvent(new Event("magichandy:emergency-stop"));
      finish(new Blob(["wav"]));
    });
    expect(voiceTranscribe).not.toHaveBeenCalled();
  });

  it("drops digital silence on manual release", async () => {
    vi.stubGlobal("AudioWorkletNode", class {});
    renderControls(vi.fn(), { ...preferences, input_mode: "hold" });
    const mic = screen.getByRole("button", { name: "Hold to talk" });
    fireEvent.keyDown(mic, { key: "Enter" });
    await screen.findByRole("button", { name: /stop and transcribe/i });
    act(() => emitPCM(new Float32Array(640)));
    fireEvent.keyUp(mic, { key: "Enter" });
    await screen.findByRole("button", { name: "Hold to talk" });
    expect(voiceTranscribe).not.toHaveBeenCalled();
  });

  it("recovers the microphone if the final worklet drain fails", async () => {
    openPCM.mockResolvedValueOnce({ sampleRate: 16000, stop: stopPCM, finish: async () => { throw new Error("closed"); } });
    renderControls();
    fireEvent.click(screen.getByRole("button", { name: /start hands-free/i }));
    fireEvent.click(await screen.findByRole("button", { name: /stop hands-free/i }));
    expect(await screen.findByRole("button", { name: /start hands-free/i })).toBeEnabled();
    expect(track.stop).toHaveBeenCalledOnce();
    expect(voiceTranscribe).not.toHaveBeenCalled();
  });

  it("isolates a new session from late upload acceptance after Stop", async () => {
    let accept!: (response: Awaited<ReturnType<typeof api.voiceTranscribe>>) => void;
    voiceTranscribe.mockReturnValueOnce(new Promise(resolve => { accept = resolve; }));
    const { onTranscript } = renderControls();
    const start = async () => {
      fireEvent.click(screen.getByRole("button", { name: /start hands-free/i }));
      await screen.findByRole("button", { name: /stop hands-free/i });
      act(() => {
        for (let i = 0; i < 6; i++) emitPCM(new Float32Array(50).fill(0.2));
        for (let i = 0; i < 6; i++) emitPCM(new Float32Array(50));
      });
    };
    await start();
    expect(voiceTranscribe).toHaveBeenCalledOnce();
    act(() => { window.dispatchEvent(new Event("magichandy:emergency-stop")); });
    track = new FakeTrack();
    await start();
    await waitFor(() => expect(onTranscript).toHaveBeenCalledOnce());
    await act(async () => accept({ request: { id: "asr-older", created_at: "now", role: "asr", type: "transcribe", state: "active" } }));
    expect(voiceRequestCancel).toHaveBeenCalledWith("asr-older");
    expect(onTranscript).toHaveBeenCalledOnce();
    expect(track.stop).not.toHaveBeenCalled();
  });

  it("pauses browser DSP automatically when NVIDIA Broadcast is detected and persists mic processing mode", async () => {
    let settings: MediaTrackSettings = { echoCancellation: true, autoGainControl: true, noiseSuppression: true, deviceId: "nv-1" };
    const applyConstraints = vi.fn().mockImplementation(async (next: MediaTrackConstraints) => {
      settings = { ...settings, echoCancellation: Boolean(next.echoCancellation), autoGainControl: Boolean(next.autoGainControl), noiseSuppression: Boolean(next.noiseSuppression) };
    });
    const nvTrack = Object.assign(new FakeTrack(), {
      label: "Microphone (NVIDIA Broadcast)",
      applyConstraints,
      getSettings: () => settings,
    });
    getUserMedia.mockResolvedValueOnce({ getAudioTracks: () => [nvTrack], getTracks: () => [nvTrack] });

    renderControls(vi.fn(), { ...preferences, input_audio_processing: "auto" });
    fireEvent.click(screen.getByRole("button", { name: /start hands-free/i }));
    await screen.findByRole("button", { name: /stop hands-free/i });

    expect(applyConstraints).toHaveBeenCalledWith({
      echoCancellation: false,
      autoGainControl: false,
      noiseSuppression: false,
    });

    fireEvent.click(screen.getByRole("button", { name: /stop hands-free/i }));
    await screen.findByRole("button", { name: /start hands-free/i });

    fireEvent.click(screen.getByRole("button", { name: /open voice input menu/i }));
    const processing = screen.getByRole("combobox", { name: /mic processing/i });
    expect(processing).toHaveValue("auto");
    fireEvent.change(processing, { target: { value: "raw" } });
    await waitFor(() => expect(saveVoiceInputPreferences).toHaveBeenCalledWith({ input_audio_processing: "raw" }));
    // When bypassed, the misleading Noise suppression checkbox is replaced by an honest status hint.
    expect(screen.queryByRole("checkbox", { name: /noise suppression/i })).toBeNull();
    expect(
      screen.getByText(/browser filtering will be disabled when recording starts/i),
    ).toHaveAttribute("role", "status");
  });

  it("reopens microphone once when Chromium applyConstraints resolves without disabling DSP", async () => {
    const firstTrack = Object.assign(new FakeTrack(), {
      label: "Microphone (NVIDIA Broadcast)",
      applyConstraints: vi.fn().mockResolvedValue(undefined),
      getSettings: () => ({ echoCancellation: true, autoGainControl: true, noiseSuppression: true, deviceId: "nv-42" }),
    });
    const reopenedTrack = Object.assign(new FakeTrack(), {
      label: "Microphone (NVIDIA Broadcast)",
      applyConstraints: vi.fn().mockResolvedValue(undefined),
      getSettings: () => ({ echoCancellation: false, autoGainControl: false, noiseSuppression: false, deviceId: "nv-42" }),
    });
    getUserMedia
      .mockResolvedValueOnce({ getAudioTracks: () => [firstTrack], getTracks: () => [firstTrack] })
      .mockResolvedValueOnce({ getAudioTracks: () => [reopenedTrack], getTracks: () => [reopenedTrack] });

    renderControls(vi.fn(), { ...preferences, input_audio_processing: "auto" });
    fireEvent.click(screen.getByRole("button", { name: /start hands-free/i }));
    await screen.findByRole("button", { name: /stop hands-free/i });

    expect(firstTrack.stop).toHaveBeenCalledOnce();
    expect(getUserMedia).toHaveBeenCalledTimes(2);
    expect(getUserMedia).toHaveBeenNthCalledWith(2, {
      audio: {
        deviceId: { exact: "nv-42" },
        echoCancellation: { exact: false },
        autoGainControl: { exact: false },
        noiseSuppression: { exact: false },
      },
    });
    expect(reopenedTrack.stop).not.toHaveBeenCalled();
  });

  it("stops newly acquired microphone stream if Emergency Stop fires during DSP negotiation", async () => {
    let resolveApply!: () => void;
    const applyPending = new Promise<void>((resolve) => { resolveApply = resolve; });
    const nvTrack = Object.assign(new FakeTrack(), {
      label: "Microphone (NVIDIA Broadcast)",
      applyConstraints: vi.fn().mockReturnValue(applyPending),
      getSettings: () => ({ echoCancellation: true, autoGainControl: true, noiseSuppression: true }),
    });
    getUserMedia.mockResolvedValueOnce({ getAudioTracks: () => [nvTrack], getTracks: () => [nvTrack] });

    renderControls(vi.fn(), { ...preferences, input_audio_processing: "auto" });
    fireEvent.click(screen.getByRole("button", { name: /start hands-free/i }));
    await waitFor(() => expect(nvTrack.applyConstraints).toHaveBeenCalledOnce());

    await act(async () => { window.dispatchEvent(new Event("magichandy:emergency-stop")); });
    expect(nvTrack.stop).toHaveBeenCalled();

    await act(async () => {
      resolveApply();
      await Promise.resolve();
    });
    expect(openPCM).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: /start hands-free/i })).toBeEnabled();
  });
});
