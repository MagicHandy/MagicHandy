import { act, cleanup, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, COMMAND_RECOVERED_EVENT } from "../api/client";
import type { AppState, MotionInfo } from "../api/types";
import { AppStateProvider, useAppState, useMotionState } from "./app-state";

vi.mock("../api/client", () => ({ api: { getState: vi.fn(), controllerState: vi.fn(), controllerHeartbeat: vi.fn() }, clientId: "test-tab", COMMAND_RECOVERED_EVENT: "magichandy:command-recovered", REMOTE_COMMAND_EVENT: "magichandy:remote-command" }));

class FakeEventSource {
  static instances: FakeEventSource[] = [];
  readonly listeners = new Map<string, EventListener>();
  onerror?: () => void;
  close = vi.fn();
  constructor() { FakeEventSource.instances.push(this); }
  addEventListener(name: string, listener: EventListener) { this.listeners.set(name, listener); }
  emit(motion: MotionInfo) { this.listeners.get("motion")?.(new MessageEvent("motion", { data: JSON.stringify(motion) })); }
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

const idle = { available: true } as MotionInfo;
const running = { available: true, engine: { running: true } } as MotionInfo;
const snapshot = (version = "current") => ({ version, controller: { read_only: false }, motion: idle }) as AppState;
let current: ReturnType<typeof useAppState> & { motion: MotionInfo | null };
function Harness() { current = { ...useAppState(), motion: useMotionState() }; return null; }
const view = (enabled = true) => <AppStateProvider enabled={enabled}><Harness /></AppStateProvider>;

beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(api.getState).mockReset().mockResolvedValue(snapshot());
  vi.mocked(api.controllerHeartbeat).mockReset();
  vi.mocked(api.controllerState).mockReset().mockResolvedValue({ active: true, read_only: false });
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("backend snapshot lifecycle", () => {
  it("refreshes canonical state after receipt recovery and removes that listener when disabled", async () => {
    const rendered = render(view());
    await act(async () => {});
    vi.mocked(api.getState).mockResolvedValue(snapshot("reconciled"));
    await act(async () => { window.dispatchEvent(new Event(COMMAND_RECOVERED_EVENT)); });
    expect(current.state?.version).toBe("reconciled");
    const calls = vi.mocked(api.getState).mock.calls.length;
    rendered.rerender(view(false));
    await act(async () => { window.dispatchEvent(new Event(COMMAND_RECOVERED_EVENT)); });
    expect(api.getState).toHaveBeenCalledTimes(calls);
  });
  it("establishes a protected lease with a client heartbeat before enabling control", async () => {
    const state = snapshot();
    state.controller = { active: false, read_only: true, heartbeat_required: true, generation: 0, epoch: "server", revision: 1 };
    state.observation = { epoch: "server", revision: 1, observed_at: "2026-09-13T00:00:00Z" };
    vi.mocked(api.getState).mockResolvedValue(state);
    vi.mocked(api.controllerState).mockResolvedValue(state.controller);
    const heartbeat = deferred<NonNullable<AppState["controller"]>>();
    vi.mocked(api.controllerHeartbeat).mockReturnValue(heartbeat.promise);
    vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
    render(view());
    await act(async () => {});
    expect(current.state?.version).toBe("current");
    expect(current.readOnly).toBe(true);
    expect(api.controllerHeartbeat).toHaveBeenCalledOnce();
    await act(async () => heartbeat.resolve({ active: true, read_only: false, generation: 1, heartbeat_required: true, epoch: "server", revision: 2 }));
    expect(current.state?.controller?.generation).toBe(1);
    expect(current.readOnly).toBe(false);
  });

  it("does not renew protected control from a hidden document or telemetry", async () => {
    const state = snapshot();
    state.controller = { active: true, read_only: false, heartbeat_required: true, generation: 2, epoch: "server", revision: 3 };
    state.observation = { epoch: "server", revision: 1, observed_at: "2026-09-13T00:00:00Z" };
    vi.mocked(api.getState).mockResolvedValue(state);
    vi.mocked(api.controllerState).mockResolvedValue(state.controller);
    vi.mocked(api.controllerHeartbeat).mockResolvedValue(state.controller);
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
    render(view());
    await act(async () => {});
    const source = FakeEventSource.instances[FakeEventSource.instances.length - 1];
    const heartbeats = vi.mocked(api.controllerHeartbeat).mock.calls.length;
    const polls = vi.mocked(api.getState).mock.calls.length;
    visibility.mockReturnValue("hidden");
    act(() => document.dispatchEvent(new Event("visibilitychange")));
    act(() => source.emit(running));
    await act(async () => vi.advanceTimersByTimeAsync(20000));
    expect(source.close).toHaveBeenCalled();
    expect(api.controllerHeartbeat).toHaveBeenCalledTimes(heartbeats);
    expect(api.getState).toHaveBeenCalledTimes(polls);
    expect(current.readOnly).toBe(true);
  });

  it("keeps a hidden document awake while its phone holds the session, never renewing control itself", async () => {
    const held = { active: true, read_only: false, heartbeat_required: true, generation: 2, epoch: "server", revision: 3, remote_held: true };
    const released = { ...held, remote_held: false };
    const state = snapshot();
    state.controller = held;
    state.observation = { epoch: "server", revision: 1, observed_at: "2026-09-13T00:00:00Z" };
    vi.mocked(api.getState).mockResolvedValue(state);
    vi.mocked(api.controllerState).mockResolvedValue(held);
    vi.mocked(api.controllerHeartbeat).mockResolvedValue(held);
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
    render(view());
    await act(async () => {});
    expect(current.staysAwake).toBe(true);
    const source = FakeEventSource.instances[FakeEventSource.instances.length - 1];
    const heartbeats = vi.mocked(api.controllerHeartbeat).mock.calls.length;
    const polls = vi.mocked(api.getState).mock.calls.length;

    visibility.mockReturnValue("hidden");
    act(() => document.dispatchEvent(new Event("visibilitychange")));
    await act(async () => vi.advanceTimersByTimeAsync(20000));
    expect(source.close).not.toHaveBeenCalled();
    expect(current.readOnly).toBe(false);
    expect(api.controllerHeartbeat).toHaveBeenCalledTimes(heartbeats);
    expect(vi.mocked(api.getState).mock.calls.length).toBeGreaterThan(polls + 5);
    expect(api.getState).toHaveBeenLastCalledWith(expect.any(AbortSignal), true);
    expect(api.controllerState).toHaveBeenLastCalledWith(expect.any(AbortSignal), true);

    // The phone went quiet: the document sleeps but keeps watching its lease.
    vi.mocked(api.controllerState).mockResolvedValue(released);
    await act(async () => vi.advanceTimersByTimeAsync(2000));
    expect(source.close).toHaveBeenCalled();
    expect(current.readOnly).toBe(true);
    const asleep = vi.mocked(api.getState).mock.calls.length;
    await act(async () => vi.advanceTimersByTimeAsync(6000));
    expect(api.getState).toHaveBeenCalledTimes(asleep);

    // Held again before that lease lapsed: it wakes, still without renewing.
    const sources = FakeEventSource.instances.length;
    vi.mocked(api.controllerState).mockResolvedValue({ ...held, revision: 4 });
    vi.mocked(api.getState).mockResolvedValue({ ...state, controller: { ...held, revision: 4 }, observation: { ...state.observation, revision: 2 } });
    await act(async () => vi.advanceTimersByTimeAsync(2000));
    expect(FakeEventSource.instances.length).toBeGreaterThan(sources);
    expect(current.readOnly).toBe(false);
    expect(api.controllerHeartbeat).toHaveBeenCalledTimes(heartbeats);
  });

  // A browser that opens behind another window renders the page hidden. It can
  // come to the front before sign-in enables this provider, and that event is
  // gone by then. The page used to wait on "Starting the core" for good.
  it("wakes a page that came to the front before it was enabled", async () => {
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    const rendered = render(view(false));
    visibility.mockReturnValue("visible");
    act(() => document.dispatchEvent(new Event("visibilitychange")));
    rendered.rerender(view());
    await act(async () => {});
    expect(current.state?.version).toBe("current");
    expect(current.stale).toBe(false);
    expect(FakeEventSource.instances.length).toBeGreaterThan(0);
  });

  // Switching tabs or covering the window on the user's own network must not
  // end the session after the 15-second lease (ADR 0080).
  const ownSession = () => {
    const own = { active: true, read_only: false, heartbeat_required: true, generation: 2, epoch: "server", revision: 3, background_hold: true };
    const state = snapshot();
    state.controller = own;
    state.observation = { epoch: "server", revision: 1, observed_at: "2026-09-13T00:00:00Z" };
    vi.mocked(api.getState).mockResolvedValue(state);
    vi.mocked(api.controllerState).mockResolvedValue(own);
    vi.mocked(api.controllerHeartbeat).mockResolvedValue(own);
    return vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
  };

  it("keeps its own session while hidden where the server allows it", async () => {
    const visibility = ownSession();
    render(view());
    await act(async () => {});
    const source = FakeEventSource.instances[FakeEventSource.instances.length - 1];
    visibility.mockReturnValue("hidden");
    act(() => document.dispatchEvent(new Event("visibilitychange")));
    const heartbeats = vi.mocked(api.controllerHeartbeat).mock.calls.length;
    await act(async () => vi.advanceTimersByTimeAsync(20000));
    expect(vi.mocked(api.controllerHeartbeat).mock.calls.length).toBeGreaterThan(heartbeats + 5);
    expect(api.controllerHeartbeat).toHaveBeenLastCalledWith(expect.any(AbortSignal), true);
    expect(source.close).not.toHaveBeenCalled();
    expect(current.readOnly).toBe(false);

    // Moving to a network where it may not: the tab stops renewing and sleeps.
    const foreground = { active: true, read_only: false, heartbeat_required: true, generation: 2, epoch: "server", revision: 4 };
    vi.mocked(api.controllerHeartbeat).mockResolvedValue(foreground);
    vi.mocked(api.controllerState).mockResolvedValue(foreground);
    await act(async () => vi.advanceTimersByTimeAsync(2000));
    const ended = vi.mocked(api.controllerHeartbeat).mock.calls.length;
    await act(async () => vi.advanceTimersByTimeAsync(10000));
    expect(api.controllerHeartbeat).toHaveBeenCalledTimes(ended);
    expect(source.close).toHaveBeenCalled();
  });

  it("renews from the live stream when the browser holds back a hidden page's timers", async () => {
    const visibility = ownSession();
    render(view());
    await act(async () => {});
    const source = FakeEventSource.instances[FakeEventSource.instances.length - 1];
    let now = performance.now();
    vi.spyOn(performance, "now").mockImplementation(() => now);
    visibility.mockReturnValue("hidden");
    await act(async () => { document.dispatchEvent(new Event("visibilitychange")); });
    const heartbeats = vi.mocked(api.controllerHeartbeat).mock.calls.length;
    const polls = vi.mocked(api.getState).mock.calls.length;
    // No timer fires for a minute; only stream messages arrive, one a second.
    for (let second = 0; second < 60; second++) {
      now += 1000;
      await act(async () => { source.emit(running); });
    }
    expect(vi.mocked(api.controllerHeartbeat).mock.calls.length - heartbeats).toBeGreaterThanOrEqual(25);
    expect(vi.mocked(api.getState).mock.calls.length).toBeGreaterThan(polls + 10);

    // In front, the ordinary timer is enough.
    visibility.mockReturnValue("visible");
    await act(async () => { document.dispatchEvent(new Event("visibilitychange")); });
    const front = vi.mocked(api.controllerHeartbeat).mock.calls.length;
    for (let second = 0; second < 5; second++) {
      now += 1000;
      await act(async () => { source.emit(running); });
    }
    expect(api.controllerHeartbeat).toHaveBeenCalledTimes(front);
  });

  it("returns a document kept awake to the front without a read-only gap", async () => {
    const held = { active: true, read_only: false, heartbeat_required: true, generation: 2, epoch: "server", revision: 3, remote_held: true };
    const state = snapshot();
    state.controller = held;
    state.observation = { epoch: "server", revision: 1, observed_at: "2026-09-13T00:00:00Z" };
    vi.mocked(api.getState).mockResolvedValue(state);
    vi.mocked(api.controllerState).mockResolvedValue(held);
    vi.mocked(api.controllerHeartbeat).mockResolvedValue(held);
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
    const readOnly: boolean[] = [];
    function Recorder() { readOnly.push(useAppState().readOnly); return null; }
    render(<AppStateProvider><Recorder /><Harness /></AppStateProvider>);
    await act(async () => {});
    visibility.mockReturnValue("hidden");
    act(() => document.dispatchEvent(new Event("visibilitychange")));
    await act(async () => vi.advanceTimersByTimeAsync(4000));
    const sources = FakeEventSource.instances.length;
    const before = readOnly.length;
    visibility.mockReturnValue("visible");
    act(() => document.dispatchEvent(new Event("visibilitychange")));
    await act(async () => vi.advanceTimersByTimeAsync(2000));
    expect(readOnly.slice(before).every((value) => !value)).toBe(true);
    expect(FakeEventSource.instances).toHaveLength(sources);
    expect(api.controllerHeartbeat).toHaveBeenLastCalledWith(expect.any(AbortSignal));
  });

  it("does not restart a waiting explicit refresh after access is disabled", async () => {
    const pending = deferred<AppState>();
    vi.mocked(api.getState).mockReturnValueOnce(pending.promise);
    const rendered = render(view());
    let refresh!: Promise<void>;
    act(() => { refresh = current.refresh(); });
    rendered.rerender(view(false));
    await act(async () => {
      pending.reject(new DOMException("Aborted", "AbortError"));
      await refresh;
    });
    expect(api.getState).toHaveBeenCalledTimes(1);
    expect(current.state).toBeNull();
    expect(current.stale).toBe(false);
  });

  it("starts a fresh poll immediately after re-enabling and ignores the old request", async () => {
    const old = deferred<AppState>();
    vi.mocked(api.getState).mockReturnValueOnce(old.promise);
    const rendered = render(view());
    let refresh!: Promise<void>;
    act(() => { refresh = current.refresh(); });
    rendered.rerender(view(false));
    await act(async () => { rendered.rerender(view()); });
    expect(api.getState).toHaveBeenCalledTimes(2);
    expect(current.state?.version).toBe("current");
    await act(async () => { old.resolve(snapshot("old")); await refresh; });
    expect(api.getState).toHaveBeenCalledTimes(2);
    expect(current.state?.version).toBe("current");
  });

  it("ignores queued callbacks from a closed motion event stream", async () => {
    const rendered = render(view());
    await act(async () => {});
    const oldSource = FakeEventSource.instances[0];
    rendered.rerender(view(false));
    act(() => { oldSource.emit(running); });
    expect(oldSource.close).toHaveBeenCalledOnce();
    expect(current.motion).toBeNull();
    await act(async () => { rendered.rerender(view()); });
    act(() => { FakeEventSource.instances[1].emit(running); oldSource.onerror?.(); });
    expect(current.motion).toEqual(running);
  });

  it("reconciles an older live event with a newer completed state poll", async () => {
    render(view());
    await act(async () => {});
    act(() => { FakeEventSource.instances[0].emit(running); });
    expect(current.motion).toEqual(running);
    await act(async () => { await current.refresh(); });
    expect(current.motion).toEqual(idle);
  });

  it("preserves live events received while a state poll is in flight", async () => {
    render(view());
    await act(async () => {});
    const pending = deferred<AppState>();
    vi.mocked(api.getState).mockReturnValueOnce(pending.promise);
    let refresh!: Promise<void>;
    act(() => { refresh = current.refresh(); });
    act(() => { FakeEventSource.instances[0].emit(running); });
    await act(async () => { pending.resolve(snapshot()); await refresh; });
    expect(current.motion).toEqual(running);
  });
});
