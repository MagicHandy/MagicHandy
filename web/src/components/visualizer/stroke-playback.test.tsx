import { act, render } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { MotionInfo } from "../../api/types";
import { MotionVisualizer } from "../MotionVisualizer";

afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

it("draws accepted reversals on the browser clock and retires the clock on Stop", () => {
  let now = 0;
  vi.spyOn(performance, "now").mockImplementation(() => now);
  let frame: FrameRequestCallback | undefined;
  vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => { frame = callback; return 1; });
  vi.stubGlobal("cancelAnimationFrame", () => { frame = undefined; });
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  const motion: MotionInfo = { available: true, stop_sequence: 7, engine: {
    running: true, paused: false, stream_id: "one",
    current_sample: { time_ms: 0, position_percent: 25 },
    stroke_playback: { at_ms: 0, points: [[0, 25], [64, 75], [128, 25]] },
  } };
  const view = render(<MotionVisualizer motion={motion} kind="handy-original" />);
  const carriage = view.container.querySelector<SVGGElement>(".viz-carriage")!;
  const tick = (t: number) => act(() => { now = t; const current = frame; frame = undefined; current?.(t); });
  act(() => { window.dispatchEvent(new CustomEvent("magichandy:emergency-stop", { detail: { stopSequence: 7 } })); });
  tick(32);
  expect(carriage.style.getPropertyValue("--viz-frame-y")).toBe("110px");
  tick(64);
  expect(carriage.style.getPropertyValue("--viz-frame-y")).toBe("86px");
  tick(500);
  expect(carriage.style.getPropertyValue("--viz-frame-y")).toBe("134px");
  expect(frame).toBeUndefined();
  view.rerender(<MotionVisualizer motion={{ ...motion }} kind="handy-original" />);
  act(() => { window.dispatchEvent(new Event("magichandy:emergency-stop")); });
  view.rerender(<MotionVisualizer motion={{ ...motion }} kind="handy-original" />);
  expect(frame).toBeUndefined();
  view.rerender(<MotionVisualizer motion={{ ...motion, stop_sequence: 8 }} kind="handy-original" />);
  expect(frame).toBeUndefined();
  view.rerender(<MotionVisualizer motion={{ ...motion, stop_sequence: 8, engine: { ...motion.engine!, stream_id: "two" } }} kind="handy-original" />);
  expect(frame).toBeDefined();
});

it("uses the sampled position without a frame loop when reduced motion is requested", () => {
  vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  const raf = vi.fn();
  vi.stubGlobal("requestAnimationFrame", raf);
  const view = render(<MotionVisualizer kind="scan" motion={{ available: true, engine: {
    running: true, paused: false, current_sample: { position_percent: 40, time_ms: 0 },
    stroke_playback: { at_ms: 0, points: [[0, 40], [80, 80]] },
  } }} />);
  expect(view.container.querySelector("svg")).toHaveAttribute("data-position", "40");
  expect(raf).not.toHaveBeenCalled();
});
