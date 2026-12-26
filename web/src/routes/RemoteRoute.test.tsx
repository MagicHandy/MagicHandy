import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, api } from "../api/client";
import type { RemoteState } from "../api/remote-types";
import type { MediaVideo } from "../api/types";
import { RemoteRoute as RemotePage } from "./RemoteRoute";
import { useRemoteState } from "../remote/useRemoteState";

function RemoteRoute() {
  const canControl = (app.value.state.capabilities as { control?: boolean } | undefined)?.control !== false;
  const view = useRemoteState(app.value.backendOnline && canControl);
  return <RemotePage remote={{...view, state:view.state ? {...view.state,stop_sequence:app.value.state.stop_sequence as number} : null}} canControl={canControl} />;
}

const app = vi.hoisted(() => ({
  value: { backendOnline: true, readOnly: true, state: { stop_sequence: 3, capabilities: { control: true }, chat: { latest_seq: 4 } } as Record<string, unknown> },
}));

vi.mock("../state/app-state", () => ({ useAppState: () => app.value }));
vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return {
    ...actual,
    api: {
      remoteState: vi.fn(),
      remoteEventsURL: () => "/api/remote/events?client_id=phone",
      sendRemoteCommand: vi.fn(),
      remoteVideos: vi.fn(),
      remoteMessages: vi.fn(),
    },
  };
});

class FakeEventSource {
  static instances: FakeEventSource[] = [];
  readonly listeners = new Map<string, Set<(event: MessageEvent) => void>>();
  onerror: (() => void) | null = null;
  closed = false;
  constructor(readonly url: string) {
    FakeEventSource.instances.push(this);
  }
  addEventListener(type: string, listener: (event: MessageEvent) => void) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type)!.add(listener);
  }
  close() {
    this.closed = true;
  }
  emit(type: string, data: unknown) {
    for (const listener of this.listeners.get(type) ?? []) listener(new MessageEvent(type, { data: JSON.stringify(data) }));
  }
}

const catalog: MediaVideo[] = [
  { id: "take-7", location_path: "C:/media", display_name: "take07.mp4", title: "Evening take", size_bytes: 1, modified_at: "2026-09-01T00:00:00Z", duration_ms: 90_000, has_funscript: true, missing: false, scanned_at: "2026-09-01T00:00:00Z", tags: ["calm"] },
  { id: "other", location_path: "C:/media", display_name: "other.mp4", size_bytes: 1, modified_at: "2026-09-01T00:00:00Z", duration_ms: 30_000, has_funscript: false, missing: false, scanned_at: "2026-09-01T00:00:00Z", tags: [] },
];

function desktop(patch: Partial<RemoteState> = {}): RemoteState {
  return {
    revision: 3, connected: true, route: "videos", pending: 0, recent: [],
    video: { video_id: "take-7", title: "Evening take", playing: false, position_ms: 12_000, duration_ms: 90_000, volume: 0.8, muted: false, rate: 1, synchronized: true, sync_state: "idle", ready: true },
    ...patch,
  };
}

function publish(state: RemoteState) {
  act(() => FakeEventSource.instances[FakeEventSource.instances.length - 1].emit("state", state));
}

describe("phone remote", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    localStorage.clear();
    FakeEventSource.instances = [];
    vi.stubGlobal("EventSource", FakeEventSource);
    app.value = { backendOnline: true, readOnly: true, state: { stop_sequence: 3, capabilities: { control: true }, chat: { latest_seq: 4 } } };
    vi.mocked(api.remoteVideos).mockResolvedValue({ videos: catalog.map(video => ({id:video.id,title:video.title || video.display_name,duration_ms:video.duration_ms,has_funscript:video.has_funscript})), has_more:false,next_offset:catalog.length });
    vi.mocked(api.remoteState).mockResolvedValue({ remote: desktop({ connected: false, video: undefined }) });
    vi.mocked(api.sendRemoteCommand).mockImplementation(async (command) => ({
      command: { id: "sent-1", sequence: 1, stop_sequence: 3, issued_at: "", ...command },
    }));
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it("does not let an old HTTP read overwrite reconnected stream state", async () => {
    vi.useFakeTimers();
    let finish!: (value: { remote: RemoteState }) => void;
    vi.mocked(api.remoteState).mockImplementationOnce(() => new Promise((resolve) => { finish = resolve; }));
    render(<RemoteRoute />);
    publish(desktop());
    act(() => FakeEventSource.instances[0].onerror?.());
    expect(screen.queryByRole("button", { name: "Play" })).not.toBeInTheDocument();
    await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
    publish(desktop({ revision: 4, video: { ...desktop().video!, video_id: "other", title: "New video" } }));
    await act(async () => finish({ remote: desktop({ connected: false, video: undefined }) }));
    expect(screen.getByRole("heading", { name: "New video" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Play" })).toBeInTheDocument();
  });

  it.each(["video", "stop"])("discards a pending scrub when the %s changes", async (change) => {
    vi.useFakeTimers();
    const view = render(<RemoteRoute />);
    publish(desktop());
    fireEvent.change(screen.getByRole("slider", { name: "Position" }), { target: { value: "45000" } });
    if (change === "video") publish(desktop({ revision: 4, video: { ...desktop().video!, video_id: "other" } }));
    else {
      app.value = { ...app.value, state: { ...app.value.state, stop_sequence: 4 } };
      view.rerender(<RemoteRoute />);
    }
    await act(async () => { await vi.advanceTimersByTimeAsync(400); });
    expect(api.sendRemoteCommand).not.toHaveBeenCalled();
  });

  it("does not restore controls from a read that finishes after going offline", async () => {
    let finish!: (value: { remote: RemoteState }) => void;
    vi.mocked(api.remoteState).mockImplementationOnce(() => new Promise((resolve) => { finish = resolve; }));
    const view = render(<RemoteRoute />);
    publish(desktop());
    act(() => FakeEventSource.instances[0].onerror?.());
    app.value = { ...app.value, backendOnline: false };
    view.rerender(<RemoteRoute />);
    await act(async () => finish({ remote: desktop() }));
    expect(screen.queryByRole("button", { name: "Play" })).not.toBeInTheDocument();
  });

  it("keeps a live session in view while its desktop tab takes no commands", () => {
    render(<RemoteRoute />);
    publish(desktop({ connected: false, video: undefined, session: { alive: true, stop_on_expiry: true, running: true, edge_allowed: true } }));
    expect(screen.getAllByText("The desktop tab is not taking commands. This phone is keeping its session going.").length).toBeGreaterThan(0);
    expect(screen.getByText(/locking this phone ends the session within 15 seconds/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Play" })).not.toBeInTheDocument();
    expect(screen.queryByText("No desktop is taking commands. On the desktop, take control in MagicHandy and keep that tab in front.")).not.toBeInTheDocument();
  });

  it("keeps controlling a desktop tab in the background and says this phone holds it", () => {
    render(<RemoteRoute />);
    publish(desktop({ background: true, route: "videos", session: { alive: true, stop_on_expiry: true, running: true, edge_allowed: true } }));
    expect(screen.getByText("Connected to the desktop in the background: Videos")).toBeInTheDocument();
    expect(screen.getByText(/This phone keeps the session going while the desktop tab is in the background/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Play" })).toBeEnabled();
    expect(screen.queryByText(/Video and chat return when the desktop tab is in front/)).not.toBeInTheDocument();
  });

  it("says when a hidden desktop keeps the session itself", () => {
    render(<RemoteRoute />);
    publish(desktop({ background: true, session: { alive: true, desktop_held: true, running: true } }));
    expect(screen.getByText("The desktop keeps the session going in the background. You can lock this phone.")).toBeInTheDocument();
    expect(screen.queryByText(/This phone keeps the session going/)).not.toBeInTheDocument();
  });

  it.each([false, true])("does not promise Stop on expiry for an unprotected local session (connected: %s)", (connected) => {
    render(<RemoteRoute />);
    publish(desktop({ connected, background: connected, session: { alive: true, stop_on_expiry: false } }));
    expect(screen.queryByText(/locking this phone ends the session within 15 seconds/)).not.toBeInTheDocument();
    expect(screen.getByText(connected
      ? "This phone keeps the session going while the desktop tab is in the background."
      : "Video and chat return when the desktop tab is in front. Edge and Stop work from here.")).toBeInTheDocument();
  });

  it("explains how to get a desktop when none is taking commands", () => {
    render(<RemoteRoute />);
    publish(desktop({ connected: false, video: undefined }));
    expect(screen.getByText("No desktop is taking commands. On the desktop, take control in MagicHandy and keep that tab in front.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Play" })).not.toBeInTheDocument();
  });

  it("drives the desktop video and shows why a command failed", async () => {
    render(<RemoteRoute />);
    publish(desktop());
    expect(screen.getByText("Connected to the desktop: Videos")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Evening take" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(api.sendRemoteCommand).toHaveBeenCalledWith({ target: "video", action: "play", video_id: "take-7" }, 3));
    fireEvent.click(screen.getByRole("button", { name: "Forward 10 s" }));
    await waitFor(() => expect(api.sendRemoteCommand).toHaveBeenLastCalledWith({ target: "video", action: "seek_by", ms: 10_000, video_id: "take-7" }, 3));

    publish(desktop({ revision: 4, recent: [{ command_id: "sent-1", ok: false, error: "The video is not ready for that yet." }] }));
    expect(screen.getByRole("alert")).toHaveTextContent("The video is not ready for that yet.");
  });

  it("switches what moves the device on the desktop", async () => {
    render(<RemoteRoute />);
    publish(desktop({ video: { ...desktop().video!, motion_source: "script", has_script: true } }));
    const source = within(screen.getByRole("group", { name: "Motion source" }));
    expect(source.getByRole("radio", { name: "Script" })).toBeChecked();
    expect(screen.getByText("The script moves the device. The chat talks but cannot change the motion.")).toBeInTheDocument();
    fireEvent.click(source.getByRole("radio", { name: "Chat" }));
    await waitFor(() => expect(api.sendRemoteCommand).toHaveBeenCalledWith({ target: "video", action: "source", source: "chat", video_id: "take-7" }, 3));

    publish(desktop({ revision: 4, video: { ...desktop().video!, synchronized: false, motion_source: "off", has_script: false } }));
    expect(within(screen.getByRole("group", { name: "Motion source" })).getByRole("radio", { name: "Script" })).toBeDisabled();
  });

  it("opens a catalog video on the desktop", async () => {
    render(<RemoteRoute />);
    publish(desktop({ video: undefined }));
    expect(screen.getByText("The desktop is not showing a video. Open one below.")).toBeInTheDocument();
    fireEvent.click(await screen.findByRole("button", { name: /Evening take/ }));
    await waitFor(() => expect(api.sendRemoteCommand).toHaveBeenCalledWith({ target: "video", action: "open", video_id: "take-7" }, 3));
  });

  it("words refused commands itself", async () => {
    vi.mocked(api.sendRemoteCommand).mockRejectedValue(new ApiError("the desktop is not showing that: no video is open on the desktop", 409, { code: "target_unavailable" }));
    render(<RemoteRoute />);
    publish(desktop());
    fireEvent.click(screen.getByRole("button", { name: "Close video" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("The desktop is not showing that right now.");
  });

  it("sends chat through the desktop and keeps a message the desktop could not send", async () => {
    vi.mocked(api.remoteMessages).mockResolvedValue({
      messages: [
        { seq: 1, role: "user", content: "Hi there" },
        { seq: 2, role: "assistant", content: "Hello from the desktop" },
      ],
    });
    localStorage.setItem("magichandy-remote-mode", "chat");
    render(<RemoteRoute />);
    publish(desktop({ route: "chat", video: undefined, chat: { session_id: "session-2", persona_name: "Nova", busy: false, ready: true } }));
    expect(await screen.findByText("Hello from the desktop")).toBeInTheDocument();
    expect(screen.getByText("Nova")).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Slower please" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(api.sendRemoteCommand).toHaveBeenCalledWith({ target: "chat", action: "send", text: "Slower please", session_id: "session-2" }, 3));
    expect(screen.getByLabelText("Message")).toHaveValue("");

    publish(desktop({ revision: 5, route: "chat", video: undefined, chat: { session_id: "session-2", busy: true, ready: true },
      recent: [{ command_id: "sent-1", ok: false, error: "The desktop is still answering. Send again when the reply finishes." }] }));
    await waitFor(() => expect(screen.getByLabelText("Message")).toHaveValue("Slower please"));
    expect(screen.getByRole("alert")).toHaveTextContent("The desktop is still answering. Send again when the reply finishes.");
  });

  it("offers to open the chat when the desktop shows none", async () => {
    localStorage.setItem("magichandy-remote-mode", "chat");
    render(<RemoteRoute />);
    publish(desktop());
    fireEvent.click(screen.getByRole("button", { name: "Open chat on the desktop" }));
    await waitFor(() => expect(api.sendRemoteCommand).toHaveBeenCalledWith({ target: "chat", action: "open" }, 3));
  });

  it("refreshes committed messages when a reply finishes between presence reports", async () => {
    vi.mocked(api.remoteMessages).mockResolvedValueOnce({ messages: [{ seq: 1, role: "user", content: "Before" }] })
      .mockResolvedValueOnce({ messages: [{ seq: 2, role: "assistant", content: "Fast completed reply" }] });
    render(<RemoteRoute />);
    const chat = { session_id: "session-2", busy: false, ready: true, latest_seq: 1, revision: 1 };
    publish(desktop({ route: "chat", video: undefined, chat }));
    expect(await screen.findByText("Before")).toBeInTheDocument();
    publish(desktop({ revision: 8, route: "chat", video: undefined, chat: { ...chat, latest_seq: 2, revision: 2 } }));
    expect(await screen.findByText("Fast completed reply")).toBeInTheDocument();
    expect(screen.queryByText("Before")).not.toBeInTheDocument();
  });

  it("tells another account and observers what they can do", () => {
    const view = render(<RemoteRoute />);
    publish({ revision: 0, connected: true, other_account: true, pending: 0, recent: [] });
    expect(screen.getByText("The desktop is signed in to another account.")).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Open a video on the desktop" })).not.toBeInTheDocument();
    view.unmount();

    FakeEventSource.instances = [];
    app.value = { ...app.value, state: { capabilities: { control: false } } };
    render(<RemoteRoute />);
    expect(screen.getByText("Ask the administrator for a control permission to use this remote.")).toBeInTheDocument();
    expect(FakeEventSource.instances).toHaveLength(0);
  });
});
