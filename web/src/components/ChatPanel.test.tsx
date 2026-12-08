import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, streamChat } from "../api/client";
import { ChatPanel } from "./ChatPanel";
import type { ControllerSnapshot, BackendObservation, MotionInfo } from "../api/types";

const app = vi.hoisted(() => ({
  sessionId: "chat-test",
  readOnly: false,
  remoteHeld: false,
  backendOnline: true,
  state: {
    controller: undefined as ControllerSnapshot | undefined,
    observation: undefined as BackendObservation | undefined,
    uptime_seconds: 1,
    stop_sequence: 1,
    chat: { latest_seq: 0, active_session_id: "chat-test" },
    settings: { voice: { enabled: false, asr_provider: "none" } },
  },
  show: vi.fn(),
  queueSpeech: vi.fn(),
  refresh: vi.fn(),
  motion: null as MotionInfo | null,
}));
const SESSION_ID = app.sessionId;

vi.mock("../api/client", () => ({
  api: {
    getChatMessages: vi.fn(),
    advanceChatCursor: vi.fn(),
  },
  streamChat: vi.fn(),
  streamChatRepair: vi.fn(),
}));

vi.mock("../state/app-state", () => ({
  useAppState: () => ({
    backendOnline: app.backendOnline,
    readOnly: app.readOnly,
    remoteHeld: app.remoteHeld,
    state: app.state,
    refresh: app.refresh,
  }),
  useToast: () => ({ show: app.show }),
  useMotionState: () => app.motion,
}));

vi.mock("../state/voice-playback", () => ({
  useVoicePlayback: () => ({ queueSpeech: app.queueSpeech }),
}));

const getChatMessages = vi.mocked(api.getChatMessages);
const advanceChatCursor = vi.mocked(api.advanceChatCursor);
const streamChatMock = vi.mocked(streamChat);

describe("ChatPanel history", () => {
  beforeEach(() => {
    app.state = {
      controller: undefined,
      observation: undefined,
      uptime_seconds: 1,
      stop_sequence: 1,
      chat: { latest_seq: 0, active_session_id: SESSION_ID },
      settings: { voice: { enabled: false, asr_provider: "none" } },
    };
    app.readOnly = false;
    app.remoteHeld = false;
    app.backendOnline = true;
    app.motion = null;
    app.show.mockReset();
    app.queueSpeech.mockReset();
    app.refresh.mockReset();
    app.refresh.mockResolvedValue(undefined);
    getChatMessages.mockReset();
    advanceChatCursor.mockReset();
    streamChatMock.mockReset();
    advanceChatCursor.mockResolvedValue({ cursor: 0, session_id: SESSION_ID });
  });

  // BUG-05: the conversation says why motion stopped, not only Now playing.
  it("says above the composer why motion stopped until the fault is settled", async () => {
    getChatMessages.mockResolvedValue({ session_id: SESSION_ID, cursor: 0, latest_seq: 0, messages: [] });
    const at = new Date(2026, 10, 29, 17, 13).toISOString();
    app.motion = { available: true, fault: { id: 1, kind: "starved", at, run_ms: 360_000, active: true } };
    const view = render(<ChatPanel sessionId={SESSION_ID} />);
    expect(await screen.findByText("No messages yet")).toBeInTheDocument();
    const note = screen.getByText(/^Motion stopped at /).closest("aside")!;
    expect(note).toHaveAttribute("role", "status");
    expect(note).toHaveTextContent(/^Motion stopped at .+The connection was too slow to keep the device supplied with motion\.$/);
    expect(note.compareDocumentPosition(screen.getByRole("textbox", { name: "Message" })) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    app.motion = { available: true, fault: { id: 1, kind: "starved", at, run_ms: 360_000, active: false } };
    view.rerender(<ChatPanel sessionId={SESSION_ID} />);
    expect(screen.queryByText(/^Motion stopped at /)).not.toBeInTheDocument();
  });

  it("offers a direct download beside an explicitly labeled long-message preview", async () => {
    getChatMessages.mockResolvedValueOnce({ session_id: SESSION_ID, cursor: 0, latest_seq: 1,
      messages: [{ seq: 1, revision: 1, role: "assistant", content: "Visible preview", content_bytes: 100000, content_truncated: true, created_at: "now" }],
    });
    render(<ChatPanel sessionId={SESSION_ID} />);
    const download = await screen.findByRole("link", { name: "Download full message" });
    expect(screen.getByText("Long message preview.")).toBeInTheDocument();
    expect(download).toHaveAttribute("download");
    expect(download).toHaveAttribute("href", `/api/chat/messages/1/content?session_id=${SESSION_ID}&revision=1`);
    expect(getChatMessages).toHaveBeenCalledOnce();
  });

  it("reconciles messages missed during SSE without duplicates or replaying speech", async () => {
    const metadata = { server_epoch: "chat-process", first_seq: 1, has_more: false, history_limit: 200, cursor: 0, cursor_revision: 0, session_id: SESSION_ID };
    getChatMessages.mockResolvedValueOnce({ ...metadata, revision: 1, next_revision: 1, latest_seq: 1, reset: true,
      messages: [{ seq: 1, revision: 1, role: "user", content: "Earlier", created_at: "now" }] })
      .mockResolvedValueOnce({ ...metadata, revision: 4, next_revision: 4, latest_seq: 4, reset: false, messages: [
        { seq: 2, revision: 2, role: "assistant", content: "Missed while streaming", created_at: "now", speech_request_id: "older-speech" },
        { seq: 3, revision: 3, role: "user", content: "New request", created_at: "now" },
        { seq: 4, revision: 4, role: "assistant", content: "Committed reply", created_at: "now", speech_request_id: "live-speech" },
      ] });
    streamChatMock.mockImplementation(async (_id, _text, onEvent) => {
      onEvent({ event: "status", data: { user_seq: 3 } });
      onEvent({ event: "message", data: { seq: 4, reply: "Committed reply" } });
      onEvent({ event: "speech", data: { request_id: "live-speech" } });
      onEvent({ event: "done", data: { ok: true } });
    });
    render(<ChatPanel sessionId={SESSION_ID} />);
    expect(await screen.findByText("Earlier")).toBeInTheDocument();
    fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "New request" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Missed while streaming")).toBeInTheDocument();
    expect(screen.getAllByText("New request")).toHaveLength(1);
    expect(screen.getAllByText("Committed reply")).toHaveLength(1);
    expect(getChatMessages).toHaveBeenLastCalledWith(SESSION_ID, 1, expect.objectContaining({ revision: 1 }));
    expect(app.queueSpeech).toHaveBeenCalledOnce();
    expect(app.queueSpeech).toHaveBeenCalledWith("live-speech");
    expect(advanceChatCursor).toHaveBeenLastCalledWith(SESSION_ID, 4, expect.objectContaining({ revision: 4 }));
  });

  it("distinguishes a failed history read from an empty conversation and retries", async () => {
    getChatMessages
      .mockRejectedValueOnce(new Error("chat database unavailable"))
      .mockResolvedValueOnce({
        messages: [{ seq: 1, role: "assistant", content: "Recovered conversation", created_at: "now" }],
        latest_seq: 1,
        cursor: 0,
        session_id: SESSION_ID,
      });

    render(<ChatPanel sessionId={SESSION_ID} />);

    expect(await screen.findByRole("alert")).toHaveTextContent("chat database unavailable");
    expect(screen.queryByText("No messages yet")).not.toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Message" })).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));

    expect(await screen.findByText("Recovered conversation")).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Message" })).toBeEnabled();
  });

  it("addresses the active persona in the composer placeholder and keeps the default fallback", async () => {
    getChatMessages.mockResolvedValue({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });

    const result = render(<ChatPanel sessionId={SESSION_ID} personaName="Hei" />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    expect(textbox).toHaveAttribute("placeholder", "Message Hei…");

    result.rerender(<ChatPanel sessionId={SESSION_ID} personaName="  " />);
    expect(textbox).toHaveAttribute("placeholder", "Message MagicHandy…");
  });

  it("retries a transient tail failure on the next state poll", async () => {
    getChatMessages
      .mockResolvedValueOnce({
        messages: [{ seq: 1, role: "user", content: "First", created_at: "now" }],
        latest_seq: 1,
        cursor: 1,
        session_id: SESSION_ID,
      })
      .mockRejectedValueOnce(new Error("temporary read failure"))
      .mockResolvedValueOnce({
        messages: [{ seq: 2, role: "assistant", content: "Second", created_at: "now" }],
        latest_seq: 2,
        cursor: 1,
        session_id: SESSION_ID,
      });
    app.state = { ...app.state, chat: { latest_seq: 1, active_session_id: SESSION_ID } };
    const result = render(<ChatPanel sessionId={SESSION_ID} />);
    expect(await screen.findByText("First")).toBeInTheDocument();

    app.state = { ...app.state, uptime_seconds: 2, chat: { latest_seq: 2, active_session_id: SESSION_ID } };
    result.rerender(<ChatPanel sessionId={SESSION_ID} />);
    expect(await screen.findByText(/Conversation updates delayed/)).toHaveTextContent("temporary read failure");
    expect(getChatMessages).toHaveBeenCalledTimes(2);

    app.state = { ...app.state, uptime_seconds: 3 };
    result.rerender(<ChatPanel sessionId={SESSION_ID} />);

    expect(await screen.findByText("Second")).toBeInTheDocument();
    await waitFor(() => expect(getChatMessages).toHaveBeenCalledTimes(3));
  });

  it("plays new autonomous replies but does not replay speech from initial history", async () => {
    getChatMessages
      .mockResolvedValueOnce({
        messages: [{
          seq: 1,
          role: "assistant",
          content: "Earlier line",
          created_at: "now",
          speech_request_id: "tts-old",
        }],
        latest_seq: 1,
        cursor: 1,
        session_id: SESSION_ID,
      })
      .mockResolvedValueOnce({
        messages: [{
          seq: 2,
          role: "assistant",
          content: "New autonomous line",
          created_at: "now",
          speech_request_id: "tts-new",
        }],
        latest_seq: 2,
        cursor: 1,
        session_id: SESSION_ID,
      });
    app.state = { ...app.state, chat: { latest_seq: 1, active_session_id: SESSION_ID } };
    const result = render(<ChatPanel sessionId={SESSION_ID} />);
    expect(await screen.findByText("Earlier line")).toBeInTheDocument();
    expect(app.queueSpeech).not.toHaveBeenCalled();

    app.state = { ...app.state, uptime_seconds: 2, chat: { latest_seq: 2, active_session_id: SESSION_ID } };
    result.rerender(<ChatPanel sessionId={SESSION_ID} />);

    expect(await screen.findByText("New autonomous line")).toBeInTheDocument();
    expect(app.queueSpeech).toHaveBeenCalledWith("tts-new");
  });

  it("exposes persisted model-run diagnostics from the assistant avatar", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [{
        seq: 1,
        role: "assistant",
        content: "Diagnosed reply",
        created_at: "now",
        diagnostics: {
          source: "interactive",
          provider: "llama_cpp",
          model: "gemma-3",
          prompt_set: "magichandy_motion_v1",
          request_ms: 184,
          preparation_ms: 12,
          scheduler_wait_ms: 31,
          first_token_ms: 96,
          generation_ms: 141,
          repair_ms: 22,
          provider_calls: 2,
          motion_action: "target",
          refusal_fallback_from: "chatgpt",
          refusal_fallback_model: "hosted-model",
          declined_request_ms: 80,
        },
      }],
      latest_seq: 1,
      cursor: 1,
      session_id: SESSION_ID,
    });

    render(<ChatPanel sessionId={SESSION_ID} />);

    expect(await screen.findByText("Diagnosed reply")).toBeInTheDocument();
    expect(screen.getByText("Local retry after a provider refusal.")).toBeInTheDocument();
    const avatar = screen.getByRole("button", { name: "Show response diagnostics" });
    expect(avatar).toHaveAttribute("title", expect.stringContaining("Model: gemma-3"));
    fireEvent.focus(avatar);
    expect(screen.getByRole("log")).not.toContainElement(screen.getByRole("tooltip"));
    expect(screen.getByRole("tooltip")).toHaveTextContent(/Run time\s*184 ms/);
    expect(screen.getByRole("tooltip")).toHaveTextContent(/First token\s*96 ms/);
    expect(screen.getByRole("tooltip")).toHaveTextContent(/Model queue\s*31 ms/);
    expect(screen.getByRole("tooltip")).toHaveTextContent(/Repair\s*22 ms/);
    expect(screen.getByRole("tooltip")).toHaveTextContent(/Provider calls\s*2/);
    expect(screen.getByRole("tooltip")).toHaveTextContent(/Declined provider\s*chatgpt · hosted-model/);
    expect(screen.getByRole("tooltip")).toHaveTextContent(/Before local retry\s*80 ms/);
    fireEvent.blur(avatar);
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });

  it("marks persona changes from persisted assistant provenance", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [
        {
          seq: 1,
          role: "assistant",
          content: "Rowan line",
          created_at: "now",
          diagnostics: {
            source: "interactive",
            persona_id: "persona-rowan",
            persona_name: "Rowan",
          },
        },
        { seq: 2, role: "user", content: "Switch", created_at: "now" },
        {
          seq: 3,
          role: "assistant",
          content: "Mara line",
          created_at: "now",
          diagnostics: {
            source: "interactive",
            persona_id: "persona-mara",
            persona_name: "Mara",
          },
        },
        {
          seq: 4,
          role: "assistant",
          content: "Still Mara",
          created_at: "now",
          diagnostics: {
            source: "autopilot",
            persona_id: "persona-mara",
            persona_name: "Mara",
          },
        },
      ],
      latest_seq: 4,
      cursor: 4,
      session_id: SESSION_ID,
    });

    render(<ChatPanel sessionId={SESSION_ID} />);

    expect(await screen.findByText("Mara line")).toBeInTheDocument();
    expect(screen.getAllByRole("separator")).toHaveLength(1);
    expect(screen.getByRole("separator")).toHaveTextContent("Persona changed to Mara");
    expect(screen.queryByText("Persona changed to Rowan")).not.toBeInTheDocument();
    expect(screen.getAllByText("Mara").length).toBeGreaterThanOrEqual(2);
  });

  it("refreshes authoritative state before completing a chat turn", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    streamChatMock.mockImplementation(async (_sessionId, _message, onEvent) => {
      onEvent({ event: "status", data: { state: "deterministic_stop", user_seq: 1, stop_sequence: 0 } });
      onEvent({ event: "message", data: { reply: "Stopped.", seq: 2 } });
      onEvent({ event: "done", data: { ok: true } });
    });
    let finishRefresh: (() => void) | undefined;
    app.refresh.mockReturnValue(new Promise<void>((resolve) => { finishRefresh = resolve; }));
    const onSessionChanged = vi.fn();
    render(<ChatPanel sessionId={SESSION_ID} onSessionChanged={onSessionChanged} />);

    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "please stop" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    await waitFor(() => expect(app.refresh).toHaveBeenCalledTimes(1));
    expect(onSessionChanged).not.toHaveBeenCalled();
    finishRefresh?.();
    await waitFor(() => expect(onSessionChanged).toHaveBeenCalledTimes(1));
  });

  it("keeps the initial reply stable while a repair streams", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    let emit: Parameters<typeof streamChat>[2] | undefined;
    let finish: (() => void) | undefined;
    streamChatMock.mockImplementation((_sessionId, _message, onEvent) => {
      emit = onEvent;
      return new Promise<void>((resolve) => { finish = resolve; });
    });

    const onBusyChange = vi.fn();
    render(<ChatPanel sessionId={SESSION_ID} onBusyChange={onBusyChange} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "say something" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(emit).toBeDefined());

    act(() => emit?.({ event: "delta", data: { text: "{\"reply\":\"First draft\"" } }));
    expect(await screen.findByText("First draft")).toBeInTheDocument();

    act(() => {
      emit?.({ event: "malformed", data: {} });
      emit?.({ event: "repair_delta", data: { text: "{\"reply\":\"Replacement still streaming" } });
      emit?.({ event: "delta", data: { phase: "repair", text: " more" } });
    });
    expect(screen.getByText("First draft")).toBeInTheDocument();
    expect(screen.queryByText("Replacement still streaming")).not.toBeInTheDocument();

    await act(async () => {
      emit?.({ event: "message", data: { reply: "Repaired reply", seq: 2, initial_malformed: true } });
      emit?.({ event: "done", data: { ok: true } });
      finish?.();
      await Promise.resolve();
    });
    expect(await screen.findByText("Repaired reply")).toBeInTheDocument();
    expect(screen.queryByText("First draft")).not.toBeInTheDocument();
    expect(onBusyChange).toHaveBeenLastCalledWith(false);
  });

  it("replaces rejected drafts when the repair also stays malformed", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    streamChatMock.mockImplementation(async (_sessionId, _message, onEvent) => {
      onEvent({ event: "delta", data: { text: "{\"reply\":\"Rejected first draft" } });
      onEvent({ event: "malformed", data: { recoverable: true } });
      onEvent({ event: "repair_delta", data: { text: "{\"reply\":\"Rejected repair" } });
      onEvent({ event: "malformed", data: { recoverable: false } });
      onEvent({ event: "done", data: { ok: false, malformed: true } });
    });

    render(<ChatPanel sessionId={SESSION_ID} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "say something" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    expect(await screen.findByText("Malformed model response.")).toBeInTheDocument();
    expect(screen.queryByText("Rejected first draft")).not.toBeInTheDocument();
    expect(screen.queryByText("Rejected repair")).not.toBeInTheDocument();
  });

  it("sends with Enter while preserving Shift+Enter and IME composition", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    streamChatMock.mockResolvedValue(undefined);

    render(<ChatPanel sessionId={SESSION_ID} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "first line" } });

    fireEvent.keyDown(textbox, { key: "Enter", shiftKey: true });
    fireEvent.keyDown(textbox, { key: "Enter", isComposing: true });
    expect(streamChatMock).not.toHaveBeenCalled();

    fireEvent.change(textbox, { target: { value: "first line\nsecond line" } });
    fireEvent.keyDown(textbox, { key: "Enter" });

    await waitFor(() => expect(streamChatMock).toHaveBeenCalledWith(
      SESSION_ID,
      "first line\nsecond line",
      expect.any(Function),
      expect.any(AbortSignal),
      1,
      undefined,
    ));
  });

  it.each(["Pause!", "「一時停止。」"])("submits exact %s during a pending reply and leaves conditional wording in the draft", async phrase => {
    getChatMessages.mockResolvedValue({ session_id: SESSION_ID, cursor: 0, latest_seq: 0, messages: [] });
    let slow: AbortSignal | undefined;
    streamChatMock.mockImplementation(async (_id, text, receive, signal) => {
      if (text === "Keep talking") {
        slow = signal;
        receive({ event: "status", data: { state: "thinking", user_seq: 1 } });
        await new Promise<void>(resolve => signal!.addEventListener("abort", () => resolve(), { once: true }));
      } else {
        receive({ event: "status", data: { state: "deterministic_pause", user_seq: 2, stop_sequence: 1 } });
        receive({ event: "message", data: { reply: "Paused.", seq: 3 } });
        receive({ event: "done", data: { ok: true } });
      }
    });
    render(<ChatPanel sessionId={SESSION_ID} />);
    const box = await screen.findByRole("textbox", { name: "Message" });
    const send = screen.getByRole("button", { name: "Send" });
    fireEvent.change(box, { target: { value: "Keep talking" } });
    fireEvent.click(send);
    fireEvent.change(box, { target: { value: "Pause if I ask later" } });
    fireEvent.keyDown(box, { key: "Enter" });
    expect(box).toHaveValue("Pause if I ask later");
    expect(send).toBeDisabled();
    expect(streamChatMock).toHaveBeenCalledTimes(1);
    fireEvent.change(box, { target: { value: phrase } });
    expect(send).toBeEnabled();
    fireEvent.click(send);
    expect(await screen.findByText("Paused.")).toBeInTheDocument();
    expect(slow?.aborted).toBe(true);
    expect(streamChatMock.mock.calls.map(call => [call[1], call[4]])).toEqual([["Keep talking", 1], [phrase, 1]]);
  });

  it("surfaces a deterministic Stop transport failure", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    streamChatMock.mockImplementation(async (_sessionId, _message, onEvent) => {
      onEvent({ event: "status", data: { state: "deterministic_stop", stop_sequence: 2 } });
      onEvent({ event: "message", data: { reply: "Stopping motion.", seq: 2 } });
      onEvent({ event: "motion", data: { applied: true, action: "stop", error: "transport timed out" } });
      onEvent({ event: "done", data: { ok: false } });
    });

    render(<ChatPanel sessionId={SESSION_ID} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "stop" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    await waitFor(() => expect(app.show).toHaveBeenCalledWith(
      "Device Stop could not be confirmed: transport timed out",
      "error",
    ));
    expect(await screen.findByText("Stopping motion.")).toBeInTheDocument();
  });

  it("keeps a committed reply visible when Stop cancels only its motion and speech", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    streamChatMock.mockImplementation(async (_sessionId, _message, onEvent) => {
      onEvent({ event: "message", data: { reply: "Easing into it.", seq: 4 } });
      onEvent({ event: "error", data: {
        message: "Emergency Stop canceled this reply's motion and speech.",
        reply_retained: "true",
      } });
      onEvent({ event: "done", data: { ok: false } });
    });

    render(<ChatPanel sessionId={SESSION_ID} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "start slow" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    await waitFor(() => expect(app.show).toHaveBeenCalledWith(
      "Emergency Stop canceled this reply's motion and speech.",
      "error",
    ));
    // The reply is already in canonical history; replacing it with the error
    // would contradict what a reload shows.
    expect(await screen.findByText("Easing into it.")).toBeInTheDocument();
    expect(screen.queryByText("Emergency Stop canceled this reply's motion and speech.")).not.toBeInTheDocument();
  });

  it("still replaces the bubble when the whole turn is canceled before a reply", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    streamChatMock.mockImplementation(async (_sessionId, _message, onEvent) => {
      onEvent({ event: "error", data: { message: "Chat canceled by Emergency Stop." } });
      onEvent({ event: "done", data: { ok: false } });
    });

    render(<ChatPanel sessionId={SESSION_ID} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "start slow" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    expect(await screen.findByText("Chat canceled by Emergency Stop.")).toBeInTheDocument();
  });

  it.each(["ownership", "generation", "epoch", "hidden"])("keeps an admitted WAN turn through status delays but cancels on %s loss", async (loss) => {
    app.state.controller = { active: true, read_only: false, heartbeat_required: true, generation: 4, epoch: "test-process", revision: 1 };
    app.state.observation = { epoch: "test-process", revision: 1, observed_at: "2026-10-22T12:00:00Z" };
    getChatMessages.mockResolvedValue({ messages: [], latest_seq: 0, cursor: 0, session_id: SESSION_ID,
      server_epoch: "test-process", revision: 0, next_revision: 0, first_seq: 0, has_more: false, reset: true });
    let signal: AbortSignal | undefined;
    streamChatMock.mockImplementation((_id, _message, _event, abort) => {
      signal = abort;
      return new Promise<void>((_resolve, reject) => abort?.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")), { once: true }));
    });
    const view = render(<ChatPanel sessionId={SESSION_ID} />);
    await waitFor(() => expect(screen.getByRole("textbox", { name: "Message" })).toBeEnabled());
    fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "Continue the conversation" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(signal).toBeDefined());
    app.readOnly = true;
    app.backendOnline = false;
    view.rerender(<ChatPanel sessionId={SESSION_ID} />);
    expect(signal?.aborted).toBe(false);
    expect(screen.getByRole("textbox", { name: "Message" })).toBeDisabled();
    if (loss === "ownership") app.state.controller = { ...app.state.controller, active: false, read_only: true };
    if (loss === "generation") app.state.controller = { ...app.state.controller, generation: 5 };
    if (loss === "epoch") app.state.observation = { ...app.state.observation, epoch: "new-process" };
    const visibility = vi.spyOn(document, "visibilityState", "get");
    if (loss === "hidden") {
      visibility.mockReturnValue("hidden");
      act(() => document.dispatchEvent(new Event("visibilitychange")));
    }
    view.rerender(<ChatPanel sessionId={SESSION_ID} />);
    await waitFor(() => expect(signal?.aborted).toBe(true));
    visibility.mockRestore();
    expect(await screen.findByText(loss === "ownership" || loss === "generation"
      ? "The reply was interrupted because this browser lost control of the session. Take control, then try again."
      : "The reply was interrupted before it finished. Please try again.")).toBeInTheDocument();
  });

  it("keeps a reply streaming while hidden when its phone remote holds the session", async () => {
    app.remoteHeld = true;
    app.state.controller = { active: true, read_only: false, heartbeat_required: true, generation: 4, epoch: "test-process", revision: 1, remote_held: true };
    app.state.observation = { epoch: "test-process", revision: 1, observed_at: "2026-10-22T12:00:00Z" };
    getChatMessages.mockResolvedValue({ messages: [], latest_seq: 0, cursor: 0, session_id: SESSION_ID,
      server_epoch: "test-process", revision: 0, next_revision: 0, first_seq: 0, has_more: false, reset: true });
    let signal: AbortSignal | undefined;
    streamChatMock.mockImplementation((_id, _message, _event, abort) => {
      signal = abort;
      return new Promise<void>((_resolve, reject) => abort?.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")), { once: true }));
    });
    const view = render(<ChatPanel sessionId={SESSION_ID} />);
    await waitFor(() => expect(screen.getByRole("textbox", { name: "Message" })).toBeEnabled());
    fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "Keep going" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(signal).toBeDefined());
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    act(() => document.dispatchEvent(new Event("visibilitychange")));
    view.rerender(<ChatPanel sessionId={SESSION_ID} />);
    expect(signal?.aborted).toBe(false);
    visibility.mockRestore();
  });

  it("aborts the active stream without callbacks when the panel unmounts", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    let streamSignal: AbortSignal | undefined;
    streamChatMock.mockImplementation((_sessionId, _message, onEvent, signal) => {
      streamSignal = signal;
      onEvent({ event: "delta", data: { text: "{\"reply\":\"Uncommitted draft" } });
      onEvent({ event: "malformed", data: { recoverable: true } });
      onEvent({ event: "repair_delta", data: { text: "{\"reply\":\"Uncommitted repair" } });
      return new Promise<void>((_resolve, reject) => {
        signal?.addEventListener(
          "abort",
          () => reject(new DOMException("Aborted", "AbortError")),
          { once: true },
        );
      });
    });
    const onBusyChange = vi.fn();
    const result = render(<ChatPanel sessionId={SESSION_ID} onBusyChange={onBusyChange} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "keep talking" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(streamChatMock).toHaveBeenCalledOnce());
    expect(await screen.findByText("Uncommitted draft")).toBeInTheDocument();

    result.unmount();
    expect(streamSignal?.aborted).toBe(true);
    await Promise.resolve();
    await Promise.resolve();

    expect(app.show).not.toHaveBeenCalled();
    expect(app.queueSpeech).not.toHaveBeenCalled();
    expect(app.refresh).not.toHaveBeenCalled();
    expect(onBusyChange).toHaveBeenLastCalledWith(false);
  });

  it("aborts the active stream and unlocks composition after Emergency Stop", async () => {
    getChatMessages.mockResolvedValueOnce({
      messages: [],
      latest_seq: 0,
      cursor: 0,
      session_id: SESSION_ID,
    });
    let streamSignal: AbortSignal | undefined;
    streamChatMock.mockImplementation((_sessionId, _message, onEvent, signal) => {
      streamSignal = signal;
      onEvent({ event: "delta", data: { text: "{\"reply\":\"Uncommitted draft" } });
      onEvent({ event: "malformed", data: { recoverable: true } });
      onEvent({ event: "repair_delta", data: { text: "{\"reply\":\"Uncommitted repair" } });
      return new Promise<void>((_resolve, reject) => {
        signal?.addEventListener(
          "abort",
          () => reject(new DOMException("Aborted", "AbortError")),
          { once: true },
        );
      });
    });
    const result = render(<ChatPanel sessionId={SESSION_ID} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "keep talking" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(streamChatMock).toHaveBeenCalledOnce());
    expect(await screen.findByText("Uncommitted draft")).toBeInTheDocument();

    app.state = { ...app.state, stop_sequence: 2 };
    result.rerender(<ChatPanel sessionId={SESSION_ID} />);

    await waitFor(() => expect(streamSignal?.aborted).toBe(true));
    await waitFor(() => expect(screen.getByRole("textbox", { name: "Message" })).toBeEnabled());
    expect(screen.queryByText("Uncommitted draft")).not.toBeInTheDocument();
    expect(screen.getByText("Chat canceled by Emergency Stop.")).toBeInTheDocument();
    expect(app.show).not.toHaveBeenCalled();
    expect(app.queueSpeech).not.toHaveBeenCalled();
    expect(app.refresh).not.toHaveBeenCalled();
  });

  it("removes a staged reply when Emergency Stop races its commit", async () => {
    getChatMessages
      .mockResolvedValueOnce({
        messages: [],
        latest_seq: 0,
        cursor: 0,
        session_id: SESSION_ID,
      })
      .mockResolvedValueOnce({
        messages: [{ seq: 1, role: "user", content: "keep talking", created_at: "now" }],
        latest_seq: 1,
        cursor: 0,
        session_id: SESSION_ID,
      });
    let streamSignal: AbortSignal | undefined;
    streamChatMock.mockImplementation((_sessionId, _message, onEvent, signal) => {
      streamSignal = signal;
      onEvent({ event: "message", data: { reply: "Staged but not committed", seq: 2 } });
      return new Promise<void>((_resolve, reject) => {
        signal?.addEventListener(
          "abort",
          () => reject(new DOMException("Aborted", "AbortError")),
          { once: true },
        );
      });
    });
    const result = render(<ChatPanel sessionId={SESSION_ID} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "keep talking" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Staged but not committed")).toBeInTheDocument();

    app.state = { ...app.state, stop_sequence: 2 };
    result.rerender(<ChatPanel sessionId={SESSION_ID} />);

    await waitFor(() => expect(streamSignal?.aborted).toBe(true));
    await waitFor(() => expect(screen.queryByText("Staged but not committed")).not.toBeInTheDocument());
    expect(getChatMessages).toHaveBeenCalledTimes(2);
  });

  const bubbleTexts = () => [...document.querySelectorAll(".chat-message .chat-bubble")].map(node => node.textContent);

  it("explains a dropped connection and keeps it under its own request", async () => {
    const interrupted = "The reply was interrupted before it finished. Please try again.";
    getChatMessages
      .mockResolvedValueOnce({ messages: [], latest_seq: 0, cursor: 0, session_id: SESSION_ID })
      .mockResolvedValueOnce({ messages: [{ seq: 1, role: "user", content: "First request", created_at: "now" }],
        latest_seq: 1, cursor: 0, session_id: SESSION_ID })
      .mockResolvedValueOnce({ messages: [
        { seq: 2, role: "user", content: "Second request", created_at: "now" },
        { seq: 3, role: "assistant", content: "Second reply", created_at: "now" },
      ], latest_seq: 3, cursor: 0, session_id: SESSION_ID });
    streamChatMock
      .mockImplementationOnce(async (_sessionId, _message, onEvent) => {
        onEvent({ event: "status", data: { user_seq: 1 } });
        // What Chromium's stream reader throws when the response is reset.
        throw new TypeError("network error");
      })
      .mockImplementationOnce(async (_sessionId, _message, onEvent) => {
        onEvent({ event: "status", data: { user_seq: 2 } });
        onEvent({ event: "message", data: { seq: 3, reply: "Second reply" } });
        onEvent({ event: "done", data: { ok: true } });
      });

    render(<ChatPanel sessionId={SESSION_ID} />);
    fireEvent.change(await screen.findByRole("textbox", { name: "Message" }), { target: { value: "First request" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText(interrupted)).toBeInTheDocument();
    expect(screen.queryByText("network error")).not.toBeInTheDocument();
    expect(app.show).toHaveBeenCalledWith(interrupted, "error");
    await waitFor(() => expect(getChatMessages).toHaveBeenCalledTimes(2));

    await waitFor(() => expect(screen.getByRole("textbox", { name: "Message" })).toBeEnabled());
    fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "Second request" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(getChatMessages).toHaveBeenCalledTimes(3));
    await waitFor(() => expect(bubbleTexts()).toEqual(["First request", interrupted, "Second request", "Second reply"]));
  });

  it("cancels the reply as soon as this tab presses Stop and keeps that notice in place", async () => {
    getChatMessages
      .mockResolvedValueOnce({ messages: [], latest_seq: 0, cursor: 0, session_id: SESSION_ID })
      .mockResolvedValueOnce({ messages: [
        { seq: 1, role: "user", content: "First request", created_at: "now" },
        { seq: 2, role: "user", content: "Second request", created_at: "now" },
        { seq: 3, role: "assistant", content: "Second reply", created_at: "now" },
      ], latest_seq: 3, cursor: 0, session_id: SESSION_ID });
    let firstSignal: AbortSignal | undefined;
    streamChatMock
      .mockImplementationOnce((_sessionId, _message, onEvent, signal) => {
        firstSignal = signal;
        onEvent({ event: "status", data: { user_seq: 1 } });
        return new Promise<void>((_resolve, reject) => {
          signal?.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")), { once: true });
        });
      })
      .mockImplementationOnce(async (_sessionId, _message, onEvent) => {
        onEvent({ event: "status", data: { user_seq: 2 } });
        onEvent({ event: "message", data: { seq: 3, reply: "Second reply" } });
        onEvent({ event: "done", data: { ok: true } });
      });

    render(<ChatPanel sessionId={SESSION_ID} />);
    fireEvent.change(await screen.findByRole("textbox", { name: "Message" }), { target: { value: "First request" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(firstSignal).toBeDefined());
    // The Stop button announces itself before its request; the next state
    // snapshot (stop_sequence) has not arrived yet.
    act(() => { window.dispatchEvent(new Event("magichandy:emergency-stop")); });
    expect(firstSignal?.aborted).toBe(true);
    expect(await screen.findByText("Chat canceled by Emergency Stop.")).toBeInTheDocument();

    await waitFor(() => expect(screen.getByRole("textbox", { name: "Message" })).toBeEnabled());
    fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "Second request" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(getChatMessages).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(bubbleTexts()).toEqual(["First request", "Chat canceled by Emergency Stop.", "Second request", "Second reply"]));
  });

  it("lets an early Stop wait for the request it cancels, so its notice keeps its place", async () => {
    getChatMessages
      .mockResolvedValueOnce({ messages: [], latest_seq: 0, cursor: 0, session_id: SESSION_ID })
      .mockResolvedValueOnce({ messages: [
        { seq: 1, role: "user", content: "First request", created_at: "now" },
        { seq: 2, role: "user", content: "Second request", created_at: "now" },
        { seq: 3, role: "assistant", content: "Second reply", created_at: "now" },
      ], latest_seq: 3, cursor: 0, session_id: SESSION_ID });
    let firstSignal: AbortSignal | undefined;
    let confirmRequest = () => {};
    streamChatMock
      .mockImplementationOnce((_sessionId, _message, onEvent, signal) => {
        firstSignal = signal;
        confirmRequest = () => onEvent({ event: "status", data: { user_seq: 1 } });
        return new Promise<void>((_resolve, reject) => {
          signal?.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")), { once: true });
        });
      })
      .mockImplementationOnce(async (_sessionId, _message, onEvent) => {
        onEvent({ event: "status", data: { user_seq: 2 } });
        onEvent({ event: "message", data: { seq: 3, reply: "Second reply" } });
        onEvent({ event: "done", data: { ok: true } });
      });

    render(<ChatPanel sessionId={SESSION_ID} />);
    fireEvent.change(await screen.findByRole("textbox", { name: "Message" }), { target: { value: "First request" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(firstSignal).toBeDefined());
    act(() => { window.dispatchEvent(new Event("magichandy:emergency-stop")); });
    // The request this reply answers is not confirmed yet.
    expect(firstSignal?.aborted).toBe(false);
    act(() => confirmRequest());
    expect(firstSignal?.aborted).toBe(true);
    expect(await screen.findByText("Chat canceled by Emergency Stop.")).toBeInTheDocument();

    await waitFor(() => expect(screen.getByRole("textbox", { name: "Message" })).toBeEnabled());
    fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "Second request" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(getChatMessages).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(bubbleTexts()).toEqual(["First request", "Chat canceled by Emergency Stop.", "Second request", "Second reply"]));
  });

  it("reports Stop when the canceled request ends before its reply begins", async () => {
    getChatMessages.mockResolvedValueOnce({ messages: [], latest_seq: 0, cursor: 0, session_id: SESSION_ID });
    let rejectRequest = () => {};
    streamChatMock.mockImplementationOnce(() => new Promise<void>((_resolve, reject) => {
      rejectRequest = () => reject(new Error("chat requires the current Emergency Stop sequence"));
    }));

    render(<ChatPanel sessionId={SESSION_ID} />);
    fireEvent.change(await screen.findByRole("textbox", { name: "Message" }), { target: { value: "First request" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(streamChatMock).toHaveBeenCalledOnce());
    act(() => { window.dispatchEvent(new Event("magichandy:emergency-stop")); });
    await act(async () => rejectRequest());
    expect(await screen.findByText("Chat canceled by Emergency Stop.")).toBeInTheDocument();
    expect(screen.queryByText("chat requires the current Emergency Stop sequence")).not.toBeInTheDocument();
  });

  it("restores a committed reply when Stop wins the retention-event race", async () => {
    getChatMessages
      .mockResolvedValueOnce({
        messages: [],
        latest_seq: 0,
        cursor: 0,
        session_id: SESSION_ID,
      })
      .mockResolvedValueOnce({
        messages: [
          { seq: 1, role: "user", content: "keep talking", created_at: "now" },
          { seq: 2, role: "assistant", content: "Committed before Stop", created_at: "now" },
        ],
        latest_seq: 2,
        cursor: 0,
        session_id: SESSION_ID,
      });
    let streamSignal: AbortSignal | undefined;
    streamChatMock.mockImplementation((_sessionId, _message, onEvent, signal) => {
      streamSignal = signal;
      onEvent({ event: "message", data: { reply: "Committed before Stop", seq: 2 } });
      return new Promise<void>((_resolve, reject) => {
        signal?.addEventListener(
          "abort",
          () => reject(new DOMException("Aborted", "AbortError")),
          { once: true },
        );
      });
    });
    const result = render(<ChatPanel sessionId={SESSION_ID} />);
    const textbox = await screen.findByRole("textbox", { name: "Message" });
    fireEvent.change(textbox, { target: { value: "keep talking" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Committed before Stop")).toBeInTheDocument();

    app.state = { ...app.state, stop_sequence: 2 };
    result.rerender(<ChatPanel sessionId={SESSION_ID} />);

    await waitFor(() => expect(streamSignal?.aborted).toBe(true));
    await waitFor(() => expect(getChatMessages).toHaveBeenCalledTimes(2));
    expect(screen.getByText("Committed before Stop").closest(".chat-message")).not.toHaveAttribute("data-streaming");
  });
});
