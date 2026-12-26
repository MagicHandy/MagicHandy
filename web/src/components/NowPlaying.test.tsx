import { act, cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { engineStateLabel } from "./diagnostics-report";
import type { AppState } from "../api/types";
import { MotionFaultNote } from "./MotionFaultNote";
import { NowPlayingCard, NowPlayingPill } from "./NowPlaying";

const app = vi.hoisted(() => ({
  state: {} as Record<string, unknown>,
  motion: null as unknown,
  ctx: {} as Record<string, unknown>,
}));

vi.mock("../state/app-state", () => ({
  useAppState: () => ({ state: app.state, backendOnline: true, readOnly: false, refresh: vi.fn() }),
  useMotionState: () => app.motion,
}));
vi.mock("../devices/runtime", () => ({ useDeviceWatch: () => undefined, useDeviceContext: () => ({ waiting: (app.state as { motion?: { waiting_devices?: string[] } } | null)?.motion?.waiting_devices ?? [], ...app.ctx }) }));
vi.mock("./StartupRecoveryNotice", () => ({ StartupRecoveryNotice: () => null }));
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

function tempoRun() {
  app.state = { settings: { device: { configured_devices: ["vacuglide"], playback_devices: ["vacuglide"] } }, modes: { mode: "autopilot" } };
  app.motion = { available: true, engine: { running: true, paused: false, running_ms: 252_000,
    target: { tempo_only: true, tempo: { mode: "routine", routine: "swells" } },
    tempo: { mode: "routine", routine: "swells", level_percent: 47.6, ahead: [50, 55, 60, 64, 68, 70, 69, 66] } } };
  app.ctx = { autoblow: { vacuglide: { connected: true, commanded_percent: 49.2, stroke_steps: 1, round_trip_ms: 84 } } };
}

describe("Now playing", () => {
  beforeEach(() => tempoRun());

  it("shows a VacuGlide routine as tempo, who chose it, and what was sent", () => {
    render(<NowPlayingCard />);
    expect(screen.getByText("Playing")).toBeInTheDocument();
    expect(screen.getByText("Autopilot is choosing")).toBeInTheDocument();
    expect(screen.getByText("Swells")).toBeInTheDocument();
    expect(screen.getByText("VacuGlide routine")).toBeInTheDocument();
    expect(screen.getByRole("meter", { name: "Tempo: 48%" })).toHaveAttribute("value", "48");
    expect(screen.getByRole("img", { name: "Tempo over the next 8 seconds" })).toBeInTheDocument();
    expect(screen.getByText("Motor 49% sent · stroke +1 · cloud 84 ms")).toBeInTheDocument();
    expect(screen.queryByRole("img", { name: /^Motion / })).not.toBeInTheDocument();
    expect(screen.getByText("04:12")).toBeInTheDocument();
  });

  it("lists every device in a mixed run, with the VacuGlide following the pace", () => {
    app.state = { settings: { device: { configured_devices: ["handy", "vacuglide", "vibrator"], playback_devices: ["handy", "vacuglide", "vibrator"] } } };
    app.motion = { available: true, engine: { running: true, paused: false, current_sample: { position_percent: 62 },
      target: { source: "chat", pattern_name: "Long strokes", speed_percent: 70, tempo: { mode: "follow" } }, pace: { effective_percent: 62, requested_percent: 70, limited: false },
      settings: { stroke_min_percent: 20, stroke_max_percent: 85 } } };
    app.ctx = { autoblow: { vacuglide: { connected: true, commanded_percent: 52 } }, intiface: { vibrator: { motors: [{ index: 0, level_percent: 40 }] } } };
    render(<NowPlayingCard />);
    expect(screen.getByText("From chat")).toBeInTheDocument();
    expect(screen.getByRole("meter", { name: "Pace: 62%" })).toBeInTheDocument();
    expect(screen.getByRole("img", { name: /^Motion / })).toBeInTheDocument();
    const devices = screen.getByRole("list", { name: "In this run" });
    expect(within(devices).getByText("follows the pace")).toBeInTheDocument();
    expect(within(devices).getByText("60%")).toBeInTheDocument();
    expect(within(devices).getByText("motor at 52%")).toBeInTheDocument();
    expect(within(devices).getByText("40%")).toBeInTheDocument();
  });

  it("omits stroke artwork after the last position device retires from a mixed run", () => {
    app.state = { settings: { device: { playback_devices: ["handy", "coyote"] } } };
    app.motion = { available: true, engine: { running: true, target: { speed_percent: 50 },
      linked_session: { status: "degraded", retired_devices: ["handy"] } } };
    render(<NowPlayingCard />);
    expect(screen.queryByRole("img", { name: /^Motion / })).not.toBeInTheDocument();
    expect(screen.getByText("Unavailable")).toBeInTheDocument();
  });

  it.each([[true, "Idle", "idle"], [false, "Unavailable", "unavailable"]] as const)("agrees with diagnostics when readiness is %s and the engine is absent", (available, label, phase) => {
    app.motion = { available };
    render(<NowPlayingPill />);
    expect(screen.getByRole("status", { name: label })).toBeInTheDocument();
    expect(engineStateLabel({ motion: app.motion } as AppState)).toBe(phase);
  });

  it("says nothing plays when stopped, and the pill names only the state", () => {
    app.motion = { available: true, engine: { running: false, paused: false } };
    render(<><NowPlayingCard /><NowPlayingPill /></>);
    expect(screen.getByText("Nothing playing")).toBeInTheDocument();
    expect(screen.queryByRole("meter")).not.toBeInTheDocument();
    expect(screen.getByRole("status", { name: "Idle" })).toBeInTheDocument();
    expect(screen.queryByText("00:00")).not.toBeInTheDocument();
    expect(screen.queryByText("Commanded values, not measurements.")).not.toBeInTheDocument();
  });

  it("says why motion stopped when the engine ended the run itself", () => {
    app.motion = { available: true, engine: { running: false, paused: false },
      fault: { id: 1, kind: "starved", at: "2026-11-29T17:13:40Z", run_ms: 360_000, active: true } };
    render(<><NowPlayingCard /><NowPlayingPill /></>);
    expect(screen.getAllByText("Stopped on its own").length).toBeGreaterThan(0);
    expect(screen.getByText(/^Motion stopped at /)).toBeInTheDocument();
    expect(screen.getByText("The connection was too slow to keep the device supplied with motion.")).toBeInTheDocument();
    expect(screen.getByRole("status", { name: "Motion stopped on its own: The connection was too slow to keep the device supplied with motion." })).toBeInTheDocument();
    expect(screen.queryByRole("meter")).not.toBeInTheDocument();
    expect(document.querySelector(".now-dot")).toHaveAttribute("data-state", "fault");
  });

  it("reports a removed vibrator and offers a settings path without starting playback", () => {
    app.motion = { available: false,
      fault: { id: 8, kind: "vibrator_disconnected", at: "2026-12-14T20:43:52Z", run_ms: 52153, active: true } };
    const view = render(<><NowPlayingCard /><MotionFaultNote /></>);
    expect(screen.getAllByText(/vibrator disconnected from Intiface/)).toHaveLength(2);
    expect(screen.getByRole("link", { name: "Device settings" })).toHaveAttribute("href", "#/settings/devices");
    app.motion = { available: false };
    view.rerender(<MotionFaultNote />);
    expect(screen.queryByText(/vibrator disconnected/)).not.toBeInTheDocument();
  });

  it("explains an unsettled fault while motion is unavailable, and keeps the state honest", () => {
    // After a restart, a Bluetooth device is not connected yet.
    app.motion = { available: false, error: "Connect the device first.",
      fault: { id: 1, kind: "dispatch_failed", at: "2026-11-29T17:13:40Z", run_ms: 1000, active: true } };
    render(<><NowPlayingCard /><NowPlayingPill /></>);
    expect(screen.getByText(/^Motion stopped at /)).toBeInTheDocument();
    expect(screen.getByText("A motion update could not be delivered to the device.")).toBeInTheDocument();
    expect(screen.queryByText("Nothing playing")).not.toBeInTheDocument();
    expect(screen.getByRole("status", { name: "Unavailable" })).toBeInTheDocument();
    expect(document.querySelector(".now-dot")).toHaveAttribute("data-state", "unavailable");

    // Once settled, nothing is left to explain.
    cleanup();
    app.motion = { available: false, fault: { id: 1, kind: "dispatch_failed", at: "2026-11-29T17:13:40Z", run_ms: 1000, active: false } };
    render(<NowPlayingCard />);
    expect(screen.getByText("Nothing playing")).toBeInTheDocument();
  });

  it("notes a recent restart after a fault, and forgets an old or settled-by-Stop one", () => {
    const at = new Date(Date.now() - 30_000).toISOString();
    app.motion = { ...(app.motion as object), fault: { id: 2, kind: "dispatch_failed", at, run_ms: 1000, active: false } };
    (app.motion as { engine: { started_at: string } }).engine.started_at = new Date(Date.now() - 20_000).toISOString();
    const view = render(<NowPlayingCard />);
    expect(screen.getByRole("note")).toHaveTextContent(/^Restarted after a stop at .+\. A motion update could not be delivered to the device\.$/);

    (app.motion as { engine: { started_at: string } }).engine.started_at = new Date(Date.now() - 60_000).toISOString();
    view.rerender(<NowPlayingCard />);
    expect(screen.queryByRole("note")).not.toBeInTheDocument();
  });

  it("shows motor commands for a solo follow timeline, including a silent run", () => {
    app.state = { settings: { device: { configured_devices: ["vibrator"], playback_devices: ["vibrator"] } } };
    app.motion = { available: true, engine: { running: true, target: { source: "autopilot", speed_percent: 40 } } };
    app.ctx = { intiface: { vibrator: { motors: [{ level_percent: 0 }], silent_reason: "level_zero" } } };
    const view = render(<NowPlayingCard />);
    expect(screen.getByText("Silent")).toBeInTheDocument();
    expect(screen.getByText("The model level is zero.")).toBeInTheDocument();
    expect(screen.getByRole("meter", { name: "Vibration: 0%" })).toBeInTheDocument();
    app.ctx = { intiface: { vibrator: { motors: [{ level_percent: 15 }] } } };
    view.rerender(<NowPlayingCard />);
    expect(screen.getByRole("meter", { name: "Vibration: 15%" })).toBeInTheDocument();
    expect(screen.queryByText("Silent")).not.toBeInTheDocument();
    // A zero inside the pattern, such as a rest or a trough, is not silence.
    app.ctx = { intiface: { vibrator: { motors: [{ level_percent: 0 }], silent_reason: "pattern_zero" } } };
    view.rerender(<NowPlayingCard />);
    expect(screen.getByRole("meter", { name: "Vibration: 0%" })).toBeInTheDocument();
    expect(screen.queryByText("Silent")).not.toBeInTheDocument();
    expect(screen.queryByText("Timeline running at zero vibration")).not.toBeInTheDocument();
  });

  it("shows a vibrator without a Handy as vibration, with no drawing or pace", () => {
    app.state = { settings: { device: { configured_devices: ["vibrator"], playback_devices: ["vibrator"] } } };
    app.motion = { available: true, engine: { running: true, paused: false, running_ms: 30_000,
      target: { vibration_only: true, source: "chat", label: "Waves" } } };
    app.ctx = { intiface: { vibrator: { motors: [{ index: 0, level_percent: 35 }, { index: 1, level_percent: 60 }] } } };
    render(<NowPlayingCard />);
    expect(screen.getByText("Waves")).toBeInTheDocument();
    expect(screen.getByRole("meter", { name: "Vibration: 60%" })).toHaveAttribute("value", "60");
    expect(screen.queryByRole("img", { name: /^Motion / })).not.toBeInTheDocument();
    expect(screen.getByText("Last commands sent to Intiface, not measured vibration.")).toBeInTheDocument();
  });

  it("gives the status bar one readout with the title and level", () => {
    render(<NowPlayingPill />);
    expect(screen.getByRole("status", { name: "Now playing: Swells, Tempo 48%" })).toBeInTheDocument();
  });

  it("keeps a paused tempo's name without claiming that it plays", () => {
    app.motion = { available: true, engine: { paused: true, running: false,
      target: { tempo_only: true }, tempo: { mode: "wave", level_percent: 40 } } };
    render(<NowPlayingCard />);
    expect(screen.getByText("Paused")).toBeInTheDocument();
    expect(screen.getByText("Waves")).toBeInTheDocument();
    expect(screen.queryByText("Stopped")).not.toBeInTheDocument();
    expect(screen.getByRole("meter", { name: "Tempo: 0%" })).toBeInTheDocument();
  });

  it("reports idle and retired participants from the backend instead of saying they follow", () => {
    app.state = { settings: { device: { playback_devices: ["vacuglide", "coyote", "vibrator"] } } };
    app.motion = { available: true, engine: { running: true, target: { tempo_only: true },
      linked_session: { status: "degraded", idle_devices: ["coyote"], retired_devices: ["vibrator"] },
      tempo: { mode: "steady", level_percent: 40 } } };
    render(<NowPlayingCard />);
    const list = screen.getByRole("list", { name: "In this run" });
    expect(within(list).getByText("Idle")).toBeInTheDocument();
    expect(within(list).getByText("Unavailable")).toBeInTheDocument();
    expect(within(list).queryByText("follows")).not.toBeInTheDocument();
  });

  it("says which devices are coming back and which join later", () => {
    app.state = { settings: { device: { playback_devices: ["handy", "coyote", "vibrator"] } }, motion: { waiting_devices: ["coyote"] } };
    app.motion = { available: true, engine: { running: true, linked_session: { status: "degraded", retired_devices: [], away_devices: ["vibrator"] } } };
    render(<NowPlayingCard />);
    const list = screen.getByRole("list", { name: "In this run" });
    expect(within(list).getByText(/waiting for it to return/)).toBeInTheDocument();
    expect(within(list).getByText(/joins at the next start/)).toBeInTheDocument();
    expect(within(list).queryByText("follows")).not.toBeInTheDocument();
  });

  it("names an Edge hold even while Autopilot owns the session", () => {
    app.motion = { available: true, engine: { running: true, target: { source: "edge", tempo_only: true }, tempo: { mode: "steady", level_percent: 10 } } };
    render(<NowPlayingCard />);
    expect(screen.getByText("Edge hold")).toBeInTheDocument();
    expect(screen.queryByText("Autopilot is choosing")).not.toBeInTheDocument();
  });

  it.each([
    ["queued", "Edge requested"],
    ["slowing", "Slowing"],
    ["holding", "Edge hold"],
  ])("shows the backend's %s handoff phase in Now playing", (phase, label) => {
    app.motion = { available: true, engine: { running: true, edge_phase: phase, target: { source: "edge", tempo_only: true }, tempo: { mode: "steady", level_percent: 10 } } };
    render(<NowPlayingCard />);
    expect(screen.getByText(label)).toBeInTheDocument();
    if (phase !== "holding") expect(screen.queryByText("Edge hold")).not.toBeInTheDocument();
  });

  it("keeps position status for an Ultra with a vibrator", () => {
    app.state = { settings: { device: { playback_devices: ["autoblow", "vibrator"] } } };
    app.motion = { available: true, engine: { running: true, target: { speed_percent: 60 } } };
    render(<NowPlayingCard />);
    expect(screen.getByRole("meter", { name: "Pace: 60%" })).toBeInTheDocument();
    expect(screen.getByRole("img", { name: /^Motion / })).toBeInTheDocument();
  });

  it("reads linked positions at the same display time as the drawing and leaves motor levels alone", () => {
    let now = 0;
    let frame: FrameRequestCallback | undefined;
    vi.spyOn(performance, "now").mockImplementation(() => now);
    vi.stubGlobal("requestAnimationFrame", (fn: FrameRequestCallback) => { frame = fn; return 1; });
    vi.stubGlobal("cancelAnimationFrame", () => { frame = undefined; });
    vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
    app.state = { settings: { device: { playback_devices: ["handy", "autoblow", "vibrator"] } } };
    app.ctx = { intiface: { vibrator: { motors: [{ level_percent: 37 }] } } };
    app.motion = { available: true, engine: { running: true, current_sample: { position_percent: 20 },
      settings: { stroke_min_percent: 10, stroke_max_percent: 90, reverse_direction: true },
      stroke_playback: { at_ms: 0, points: [[0, 20], [100, 80]] } } };
    const view = render(<NowPlayingCard />);
    act(() => { now = 100; frame?.(now); });
    const devices = within(screen.getByRole("list", { name: "In this run" }));
    expect(devices.getAllByText("26%")).toHaveLength(2);
    expect(devices.getByText("37%")).toBeVisible();
    expect(view.container.querySelector(".viz-device")).toHaveAttribute("data-position", "26");
    expect(screen.getByRole("img", { name: /commanded position estimate 26 percent/ })).toBeVisible();
  });
});
