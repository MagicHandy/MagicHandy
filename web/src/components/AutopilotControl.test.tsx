import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import { AutopilotControl } from "./AutopilotControl";

const app = vi.hoisted(() => ({
  backendOnline: true,
  readOnly: false,
  state: { modes: {}, settings: {} } as {
    modes: {
      mode?: string;
      edge_hold?: { active: boolean };
      status_at?: string;
      segment_index?: number;
      decision_source?: string;
      planning_failures?: number;
      planning_failure_kind?: string;
      motion_change_in_ms?: number;
      motion_change_due_at?: string;
      speech_in_ms?: number;
      speech_due_at?: string;
      motion_planned?: boolean;
      speech_waiting_playback?: boolean;
      session_arc?: { enabled: boolean; percent: number; minutes: number };
    };
    settings: Record<string, unknown>;
    intiface_transport?: { solo_vibrator_block: string };
  },
  motion: { engine: { running: true, paused: false, target: { source: "autopilot" } } } as {
    engine?: { running?: boolean; starting?: boolean; completing?: boolean; paused?: boolean; target?: { source?: string } };
  },
  refresh: vi.fn(),
  show: vi.fn(),
}));

vi.mock("../api/client", () => ({
  api: {
    startMode: vi.fn(),
    stopMode: vi.fn(),
    pauseMotion: vi.fn(),
    resumeMotion: vi.fn(),
    saveAutopilotPreferences: vi.fn(),
    resetAutopilotArc: vi.fn(),
  },
}));

vi.mock("../state/app-state", () => ({
  useMotionState: () => app.motion,
  useAppState: () => app,
  useToast: () => ({ show: app.show }),
}));

const startMode = vi.mocked(api.startMode);
const stopMode = vi.mocked(api.stopMode);
const pauseMotion = vi.mocked(api.pauseMotion);
const resumeMotion = vi.mocked(api.resumeMotion);
const saveAutopilotPreferences = vi.mocked(api.saveAutopilotPreferences);
const resetAutopilotArc = vi.mocked(api.resetAutopilotArc);

const autopilotPreferences = {
  speech_cadence: "natural",
  speech_min_seconds: 35,
  speech_max_seconds: 120,
  motion_cadence: "scaled",
  motion_change_level: 4,
  motion_min_seconds: 20,
  motion_max_seconds: 60,
  speech_motion_authority: "chat_only",
  session_arc: false,
  session_arc_minutes: 30,
};

describe("AutopilotControl", () => {
  beforeEach(() => {
    vi.useRealTimers();
    app.backendOnline = true;
    app.readOnly = false;
    app.state = { modes: {}, settings: {} };
    app.motion = { engine: { running: true, paused: false, target: { source: "autopilot" } } };
    app.refresh.mockReset();
    app.show.mockReset();
    startMode.mockReset();
    stopMode.mockReset();
    pauseMotion.mockReset();
    resumeMotion.mockReset();
    saveAutopilotPreferences.mockReset();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("starts Autopilot from the Chat surface", async () => {
    startMode.mockResolvedValue({});
    render(<AutopilotControl />);

    await act(async () => screen.getByRole("button", { name: "Start Autopilot" }).click());

    expect(startMode).toHaveBeenCalledWith("autopilot");
    expect(app.show).toHaveBeenCalledWith("Autopilot is planning.");
    expect(app.refresh).toHaveBeenCalledOnce();
  });

  it("blocks a suspended sole output without disabling Stop", () => {
    app.state.intiface_transport = { solo_vibrator_block: "stopped" };
    const view = render(<AutopilotControl />);
    expect(screen.getByRole("button", { name: "Start Autopilot" })).toBeDisabled();
    expect(screen.getByRole("note")).toHaveTextContent("Resume now");
    app.state.modes = { mode: "autopilot", planning_failures: 2, planning_failure_kind: "geometry" };
    view.rerender(<AutopilotControl />);
    expect(screen.getByRole("button", { name: "Stop Autopilot" })).toBeEnabled();
    delete app.state.intiface_transport;
    view.rerender(<AutopilotControl />);
    expect(screen.getByRole("note")).toHaveTextContent("stroke widths conflict");
  });

  it("shows concise decision provenance and stops the active session", async () => {
    app.state = {
      modes: { mode: "autopilot", segment_index: 4, decision_source: "fallback" },
      settings: {},
    };
    stopMode.mockResolvedValue({});
    render(<AutopilotControl />);

    expect(screen.getByRole("status")).toHaveTextContent("Segment 4 · Planner fallback");
    await act(async () => screen.getByRole("button", { name: "Stop Autopilot" }).click());

    expect(stopMode).toHaveBeenCalledOnce();
    expect(app.show).toHaveBeenCalledWith("Autopilot stopped.");
  });

  it("says when Autopilot is holding because the user asked", () => {
    app.state = { modes: { mode: "autopilot", segment_index: 3, decision_source: "requested_hold" }, settings: {} };
    render(<AutopilotControl />);

    expect(screen.getByRole("status")).toHaveTextContent("Segment 3 · Keeping the motion as you asked");
  });

  it("shows repeated planning failures and clears the notice on recovery", () => {
    app.state = { modes: { mode: "autopilot", segment_index: 3, decision_source: "hold", planning_failures: 2 }, settings: {} };
    const view = render(<AutopilotControl />);
    expect(screen.getByRole("note")).toHaveTextContent("Autopilot couldn't plan the next change. It will retry.");
    expect(screen.getByRole("link", { name: "Diagnostics" })).toHaveAttribute("href", "#/settings/diagnostics");
    app.state.modes.planning_failures = 0;
    view.rerender(<AutopilotControl />);
    expect(screen.queryByRole("note")).not.toBeInTheDocument();
  });

  it("keeps the control visible but disabled for read-only clients", () => {
    app.readOnly = true;
    render(<AutopilotControl />);

    expect(screen.getByRole("button", { name: "Start Autopilot" })).toBeDisabled();
  });

  it("pauses and resumes an active Autopilot session", async () => {
    app.state = { modes: { mode: "autopilot", segment_index: 2, decision_source: "model" }, settings: {} };
    pauseMotion.mockResolvedValue({});
    resumeMotion.mockResolvedValue({});
    const result = render(<AutopilotControl />);

    await act(async () => screen.getByRole("button", { name: "Pause Autopilot" }).click());
    expect(pauseMotion).toHaveBeenCalledOnce();

    app.motion = { engine: { running: false, paused: true, target: { source: "autopilot" } } };
    result.rerender(<AutopilotControl />);
    await act(async () => screen.getByRole("button", { name: "Resume Autopilot" }).click());
    expect(resumeMotion).toHaveBeenCalledOnce();
  });

  it("keeps Pause unavailable until motion has actually started", () => {
    app.state = { modes: { mode: "autopilot" }, settings: {} };
    app.motion = {};

    render(<AutopilotControl />);

    expect(screen.getByRole("button", { name: "Pause Autopilot" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Stop Autopilot" })).toBeEnabled();
  });

  it("does not expose Autopilot pause controls for motion owned by manual testing", () => {
    app.state = { modes: { mode: "autopilot", segment_index: 2 }, settings: {} };
    app.motion = { engine: { running: false, paused: true, target: { source: "manual_ui" } } };

    render(<AutopilotControl />);

    expect(screen.getByRole("button", { name: "Pause Autopilot" })).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Resume Autopilot" })).not.toBeInTheDocument();
  });

  it("renders independent clocks and persists cadence choices", async () => {
    app.state = {
      modes: {
        mode: "autopilot",
        segment_index: 2,
        decision_source: "model",
        motion_change_in_ms: 31_000,
        speech_in_ms: 91_000,
      },
      settings: { autopilot: autopilotPreferences },
    };
    saveAutopilotPreferences.mockImplementation(async (next) => ({ autopilot: next }));
    render(<AutopilotControl />);

    expect(screen.getByText("Motion 31 s · Speech 1m 31s")).toBeInTheDocument();
    await act(async () => {
      fireEvent.change(screen.getByLabelText("How often it changes"), { target: { value: "5" } });
    });

    expect(saveAutopilotPreferences).toHaveBeenCalledWith({
      ...autopilotPreferences,
      motion_cadence: "scaled",
      motion_change_level: 6,
    });
  });

  it("renders every countdown second between backend snapshots", () => {
    vi.useFakeTimers();
    app.state = {
      modes: {
        mode: "autopilot",
        segment_index: 2,
        status_at: "2026-08-22T12:00:00Z",
        motion_change_due_at: "2026-08-22T12:00:14.5Z",
        motion_change_in_ms: 14_500,
      },
      settings: { autopilot: { ...autopilotPreferences, speech_cadence: "off" } },
    };
    render(<AutopilotControl />);

    expect(screen.getByText("Motion 15 s · Speech Off")).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(1_000));
    expect(screen.getByText("Motion 14 s · Speech Off")).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(1_000));
    expect(screen.getByText("Motion 13 s · Speech Off")).toBeInTheDocument();
  });

  it("renders every speech countdown second across slower backend polls", () => {
    vi.useFakeTimers();
    app.state = {
      modes: {
        mode: "autopilot",
        segment_index: 2,
        status_at: "2026-08-22T12:00:00Z",
        motion_planned: true,
        speech_due_at: "2026-08-22T12:01:34.5Z",
        speech_in_ms: 94_500,
      },
      settings: { autopilot: autopilotPreferences },
    };
    const result = render(<AutopilotControl />);

    expect(screen.getByText("Motion planned · Speech 1m 35s")).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(1_000));
    expect(screen.getByText("Motion planned · Speech 1m 34s")).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(1_000));
    expect(screen.getByText("Motion planned · Speech 1m 33s")).toBeInTheDocument();

    // A two-second state poll reconciles to the same absolute deadline without
    // falling back to a low-refresh countdown or double-consuming elapsed time.
    app.state = {
      ...app.state,
      modes: {
        ...app.state.modes,
        status_at: "2026-08-22T12:00:02Z",
        speech_in_ms: 92_500,
      },
    };
    result.rerender(<AutopilotControl />);
    expect(screen.getByText("Motion planned · Speech 1m 33s")).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(1_000));
    expect(screen.getByText("Motion planned · Speech 1m 32s")).toBeInTheDocument();
  });

  it("freezes the interpolated clock without jumping when Autopilot is paused", () => {
    vi.useFakeTimers();
    app.state = {
      modes: {
        mode: "autopilot",
        segment_index: 2,
        status_at: "2026-08-22T12:00:00Z",
        motion_change_due_at: "2026-08-22T12:00:14.5Z",
        motion_change_in_ms: 14_500,
      },
      settings: { autopilot: { ...autopilotPreferences, speech_cadence: "off" } },
    };
    const result = render(<AutopilotControl />);

    expect(screen.getByText("Motion 15 s · Speech Off")).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(2_000));
    expect(screen.getByText("Motion 13 s · Speech Off")).toBeInTheDocument();

    app.motion = { engine: { running: false, paused: true, target: { source: "autopilot" } } };
    result.rerender(<AutopilotControl />);
    act(() => vi.advanceTimersByTime(3_000));
    expect(screen.getByText("Motion 13 s · Speech Off")).toBeInTheDocument();
  });

  it("serializes timing edits without restoring a stale Edge permission", async () => {
    app.state = {
      modes: { mode: "autopilot" },
      settings: { autopilot: { ...autopilotPreferences, allow_edge_controls: true } },
    };
    let resolveFirst!: (value: { autopilot: typeof autopilotPreferences }) => void;
    saveAutopilotPreferences
      .mockImplementationOnce(() => new Promise((resolve) => { resolveFirst = resolve; }))
      .mockImplementation(async (next) => ({ autopilot: next }));
    render(<AutopilotControl />);

    const slider = screen.getByRole("slider", { name: "How often it changes" });
    fireEvent.change(slider, { target: { value: "4" } });
    fireEvent.change(slider, { target: { value: "7" } });
    expect(saveAutopilotPreferences).toHaveBeenCalledTimes(1);
    expect(saveAutopilotPreferences.mock.calls[0][0]).not.toHaveProperty("allow_edge_controls");

    await act(async () => {
      resolveFirst({ autopilot: { ...autopilotPreferences, motion_change_level: 5 } });
      await Promise.resolve();
    });
    await waitFor(() => expect(saveAutopilotPreferences).toHaveBeenCalledTimes(2));
    expect(saveAutopilotPreferences).toHaveBeenLastCalledWith({
      ...autopilotPreferences,
      motion_cadence: "scaled",
      motion_change_level: 8,
    });
  });

  // Session buildup is only defensible because it is visible. If it can be
  // enabled without appearing, the safety argument for the feature is gone.
  it("renders session buildup with its value when the backend reports one", () => {
    app.state = {
      modes: {
        mode: "autopilot",
        segment_index: 3,
        session_arc: { enabled: true, percent: 42, minutes: 30 },
      },
      settings: { autopilot: { ...autopilotPreferences, session_arc: true } },
    };
    render(<AutopilotControl />);

    const meter = screen.getByRole("meter", { name: "Session buildup" });
    expect(meter).toHaveAttribute("aria-valuenow", "42");
    expect(meter).toHaveAttribute("aria-valuemin", "0");
    expect(meter).toHaveAttribute("aria-valuemax", "100");
    expect(screen.getByText("42% of 30 min")).toBeInTheDocument();
    // The copy has to say the limits do not move, because that is the guarantee.
    expect(screen.getByText(/limits never move/i)).toBeInTheDocument();
  });

  it("shows no buildup while the switch is off", () => {
    app.state = {
      modes: { mode: "autopilot", segment_index: 3 },
      settings: { autopilot: autopilotPreferences },
    };
    render(<AutopilotControl />);
    expect(screen.queryByRole("meter", { name: "Session buildup" })).not.toBeInTheDocument();
  });

  // A bar the user cannot pull back would be a readout, not an override.
  it("lets the user reset the arc", async () => {
    resetAutopilotArc.mockResolvedValue({ session_arc: { enabled: true, percent: 0, minutes: 30 } });
    app.state = {
      modes: {
        mode: "autopilot",
        segment_index: 3,
        session_arc: { enabled: true, percent: 80, minutes: 30 },
      },
      settings: { autopilot: { ...autopilotPreferences, session_arc: true } },
    };
    render(<AutopilotControl />);

    fireEvent.click(screen.getByRole("button", { name: "Reset buildup" }));
    await act(async () => {
      await Promise.resolve();
    });
    expect(resetAutopilotArc).toHaveBeenCalledOnce();
  });

  it("saves session buildup on its own", async () => {
    saveAutopilotPreferences.mockResolvedValue({
      autopilot: { ...autopilotPreferences, session_arc: true },
    });
    app.state = {
      modes: { mode: "autopilot" },
      settings: { autopilot: autopilotPreferences },
    };
    render(<AutopilotControl />);
    fireEvent.click(screen.getByRole("checkbox", { name: "Session buildup" }));

    await act(async () => {
      await Promise.resolve();
    });
    expect(saveAutopilotPreferences).toHaveBeenCalledWith(expect.objectContaining({ session_arc: true }));
    expect(saveAutopilotPreferences.mock.calls[0][0]).not.toHaveProperty("session_tracking");
  });

  it("offers four check-in choices and keeps an older custom choice visible", async () => {
    saveAutopilotPreferences.mockImplementation(async (next) => ({ autopilot: next }));
    app.state = {
      modes: { mode: "autopilot" },
      settings: { autopilot: autopilotPreferences },
    };
    const result = render(<AutopilotControl />);
    const group = screen.getByRole("radiogroup", { name: "Spoken check-ins" });
    for (const name of ["Off", "Quiet", "Natural", "Talkative"]) expect(within(group).getByRole("radio", { name })).toBeInTheDocument();
    expect(within(group).queryByRole("radio", { name: "Custom" })).not.toBeInTheDocument();
    expect(screen.queryByRole("spinbutton", { name: "Speech minimum seconds" })).not.toBeInTheDocument();
    await act(async () => {
      fireEvent.click(screen.getByRole("radio", { name: "Quiet" }));
      await Promise.resolve();
    });
    expect(saveAutopilotPreferences).toHaveBeenCalledWith(expect.objectContaining({ speech_cadence: "quiet" }));

    app.state = {
      modes: { mode: "autopilot" },
      settings: { autopilot: { ...autopilotPreferences, speech_cadence: "custom" } },
    };
    result.rerender(<AutopilotControl />);
    expect(screen.getByRole("radio", { name: "Custom" })).toBeChecked();
  });

  it("renders How often it changes as an explicit numbered 1-8 scale", () => {
    app.state = {
      modes: { mode: "autopilot" },
      settings: { autopilot: autopilotPreferences },
    };
    render(<AutopilotControl />);
    expect(screen.getByText("Guides how long Autopilot stays with a pattern and when it changes.")).toHaveClass("autopilot-timing-hint");

    const slider = screen.getByRole("slider", { name: "How often it changes" });
    expect(slider).toHaveAttribute("aria-valuetext", "4");
    expect(screen.queryByText("1 = fewer · 7 = more")).not.toBeInTheDocument();
    expect(Array.from(
      slider.closest(".autopilot-setpoints")?.querySelectorAll(".setpoint-stop") ?? [],
      (stop) => stop.textContent,
    )).toEqual(["1", "2", "3", "4", "5", "6", "7", "8"]);
  });

  it.each([1, 24 * 60])("saves a %d minute custom buildup", async (minutes) => {
    saveAutopilotPreferences.mockImplementation(async (next) => ({ autopilot: next }));
    app.state = {
      modes: { mode: "autopilot" },
      settings: { autopilot: { ...autopilotPreferences, session_arc: true } },
    };
    render(<AutopilotControl />);
    const duration = screen.getByRole("spinbutton", { name: "Session buildup minutes" });

    await act(async () => {
      fireEvent.change(duration, { target: { value: String(minutes) } });
      fireEvent.blur(duration);
      await Promise.resolve();
    });

    expect(duration).toHaveAttribute("min", "1");
    expect(duration).not.toHaveAttribute("max");
    expect(saveAutopilotPreferences).toHaveBeenCalledWith(expect.objectContaining({
      session_arc_minutes: minutes,
    }));
  });

  it("preserves an edited buildup duration across background snapshots", async () => {
    saveAutopilotPreferences.mockImplementation(async (next) => ({ autopilot: next }));
    app.state = {
      modes: { mode: "autopilot" },
      settings: { autopilot: { ...autopilotPreferences, session_arc: true } },
    };
    const result = render(<AutopilotControl />);
    const duration = screen.getByRole("spinbutton", { name: "Session buildup minutes" });

    fireEvent.change(duration, { target: { value: "5" } });
    app.state = {
      ...app.state,
      settings: { autopilot: { ...autopilotPreferences, session_arc: true } },
    };
    result.rerender(<AutopilotControl />);

    expect(duration).toHaveValue(5);
    await act(async () => {
      fireEvent.blur(duration);
      await Promise.resolve();
    });
    expect(saveAutopilotPreferences).toHaveBeenCalledWith(expect.objectContaining({
      session_arc_minutes: 5,
    }));
  });

  it("never offers the retired timing switches", () => {
    app.state = {
      modes: { mode: "autopilot" },
      settings: {
        autopilot: autopilotPreferences,
        model_routing: { autopilot: { kind: "hosted", features: { auto_timing: true, prepare_decisions: true } } },
      },
    };
    render(<AutopilotControl />);
    fireEvent.click(screen.getByText("Advanced"));
    for (const name of ["Auto timing", "Prepare decisions early", "Adaptive motion timing", "Adaptive speech timing", "Session tracking"]) {
      expect(screen.queryByRole("checkbox", { name })).not.toBeInTheDocument();
    }
  });

  it("keeps counting down while a prepared decision waits for its boundary", () => {
    vi.useFakeTimers();
    app.state = {
      modes: {
        mode: "autopilot",
        segment_index: 3,
        status_at: "2026-08-22T12:00:00Z",
        motion_planned: true,
        motion_change_due_at: "2026-08-22T12:00:32Z",
        motion_change_in_ms: 32_000,
      },
      settings: { autopilot: { ...autopilotPreferences, speech_cadence: "off" } },
    };
    render(<AutopilotControl />);

    expect(screen.getByText("Motion 32 s, ready · Speech Off")).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(1_000));
    expect(screen.getByText("Motion 31 s, ready · Speech Off")).toBeInTheDocument();
  });

  it("offers extra planning only when the saved planner supports it, and saves both choices", async () => {
    saveAutopilotPreferences.mockImplementation(async (next) => ({ autopilot: next }));
    const settings = {
      autopilot: { ...autopilotPreferences, intermediate_planning: true },
      model_routing: {
        chat: { kind: "hosted", features: { intermediate_planning: false } },
        autopilot: { kind: "local", features: { intermediate_planning: true } },
      },
    };
    app.state = { modes: {}, settings };
    const view = render(<AutopilotControl />);
    const toggle = screen.getByRole("checkbox", { name: "Extra planning" });
    expect(toggle).toBeChecked();
    expect(toggle).toHaveAccessibleDescription(/0.4–0.7 s.*Gemma 12B/);
    await act(async () => fireEvent.click(toggle));
    expect(saveAutopilotPreferences).toHaveBeenLastCalledWith(expect.objectContaining({ intermediate_planning: false, motion_change_level: 4 }));
    expect(toggle).not.toBeChecked();
    await act(async () => fireEvent.click(toggle));
    expect(saveAutopilotPreferences).toHaveBeenLastCalledWith(expect.objectContaining({ intermediate_planning: true }));
    app.state = { modes: {}, settings: { ...settings, model_routing: {
      chat: { features: { intermediate_planning: true } },
      autopilot: { kind: "hosted", features: { intermediate_planning: false } },
    } } };
    view.rerender(<AutopilotControl />);
    expect(screen.queryByRole("checkbox", { name: "Extra planning" })).not.toBeInTheDocument();
  });

  it("restores the saved extra-planning choice when saving fails", async () => {
    saveAutopilotPreferences.mockRejectedValue(new Error("Save failed"));
    app.state = { modes: {}, settings: {
      autopilot: { ...autopilotPreferences, intermediate_planning: true },
      model_routing: { autopilot: { features: { intermediate_planning: true } } },
    } };
    render(<AutopilotControl />);
    const toggle = screen.getByRole("checkbox", { name: "Extra planning" });
    await act(async () => fireEvent.click(toggle));
    expect(toggle).toBeChecked();
    expect(app.show).toHaveBeenCalledWith("Save failed", "error");
  });

});


it("keeps pause available and hides due clocks during an Edge hold", async () => {
  app.state.modes = { mode: "autopilot", segment_index: 2, decision_source: "edge_hold", edge_hold: { active: true } };
  app.state.settings = { autopilot: autopilotPreferences };
  app.motion = { engine: { running: true, paused: false, target: { source: "edge" } } };
  app.backendOnline = true; app.readOnly = false;
  render(<AutopilotControl />);
  expect(screen.getByText("Gentle holding pattern")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Pause Autopilot" })).toBeEnabled();
  expect(screen.queryByText(/Motion Due/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Pause Autopilot" }));
  await waitFor(() => expect(pauseMotion).toHaveBeenCalled());
});
