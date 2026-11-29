import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import type { MotionInfo, StrokePlayback } from "../../api/types";
import { clampPercent } from "../../util/format";
import { travelY } from "./types";

export function physicalStrokePosition(semantic: number, min: number, max: number, reverse: boolean): number {
  const position = clampPercent(semantic, 50);
  return min + (reverse ? 100 - position : position) * (max - min) / 100;
}

/** Interpolate only the supplied command segments, holding either endpoint outside the window. */
export function strokePositionAt(points: [number, number][], at: number): number {
  if (at <= points[0][0]) return points[0][1];
  let index = 1;
  while (index < points.length && points[index][0] < at) index++;
  if (index === points.length) return points[index - 1][1];
  const [t0, p0] = points[index - 1], [t1, p1] = points[index];
  return p0 + (p1 - p0) * (at - t0) / (t1 - t0);
}

// The app continues receiving eight observations a second. Only the SVG's
// moving parts use the display clock; the rest of the app does no frame work.
export function useStrokePlayback(
  ref: RefObject<SVGSVGElement | null>, motion: MotionInfo | null, kind: string, mini: boolean,
  min: number, max: number, reversed: boolean,
) {
  const remoteClock = useRef({ epoch: "", offset: Infinity });
  const interrupted = useRef("");
  const [readout, setReadout] = useState<{ view: StrokePlayback; position: number }>();
  useLayoutEffect(() => {
    const svg = ref.current;
    if (!svg) return;
    const markers = Array.from(svg.querySelectorAll<SVGGElement>(".viz-carriage")).flatMap(node => {
      const geometry = node.closest<SVGElement>("[data-travel-bottom]");
      if (!geometry) return [];
      return [{ node, bottom: Number(geometry.dataset.travelBottom), top: Number(geometry.dataset.travelTop), delay: Number(node.dataset.trailMs ?? 0) }];
    });
    const state = motion?.engine;
    const view = state?.stroke_playback;
    const stream = [motion?.observation?.epoch, state?.stream_id, state?.started_at].join("/");
    if (view && interrupted.current === stream) return;
    for (const { node } of markers) node.style.removeProperty("--viz-frame-y");
    if (!view?.points.length || !state?.running || state.starting || state.paused || state.completing || !markers.length || document.hidden) return;
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)");
    const arrived = performance.now();
    const stamp = Date.parse(motion?.observation?.observed_at ?? "");
    let captured = arrived;
    if (Number.isFinite(stamp)) {
      if (["localhost", "127.0.0.1", "[::1]"].includes(location.hostname)) {
        captured -= Math.max(0, Date.now() - stamp);
      } else {
        // Remote browsers need no synchronized wall clock. The least-delayed
        // observation estimates the server-to-monotonic clock offset.
        const epoch = motion?.observation?.epoch ?? "";
        if (remoteClock.current.epoch !== epoch) remoteClock.current = { epoch, offset: Infinity };
        remoteClock.current.offset = Math.min(remoteClock.current.offset, arrived - stamp);
        captured = stamp + remoteClock.current.offset;
      }
    }
    const end = view.points[view.points.length - 1][0];
    let frame = 0, nextReading = 0;
    const draw = (now: number) => {
      const at = Math.min(end, view.at_ms + Math.max(0, now - captured));
      const position = physicalStrokePosition(strokePositionAt(view.points, at), min, max, reversed);
      for (const { node, bottom, top, delay } of markers) {
        const marker = delay === 0 ? position : physicalStrokePosition(strokePositionAt(view.points, at - delay), min, max, reversed);
        node.style.setProperty("--viz-frame-y", travelY(marker, bottom, top) + "px");
      }
      // Keep the larger digits on this same clock while avoiding a React
      // render on every high-refresh frame just to change a number.
      if (!mini && (now >= nextReading || at === end)) {
        nextReading = now + 32;
        setReadout({ view, position });
      }
      if (at < end) frame = requestAnimationFrame(draw);
    };
    const stop = () => cancelAnimationFrame(frame);
    const stopStream = (event: Event) => {
      // A full-state poll can report an earlier Stop after SSE has already
      // shown a newly started stream. Only freeze playback the Stop supersedes.
      const sequence = event instanceof CustomEvent ? event.detail?.stopSequence : undefined;
      if (typeof sequence === "number" && motion?.stop_sequence !== undefined && sequence <= motion.stop_sequence) return;
      interrupted.current = stream;
      stop();
    };
    const visibility = () => { if (document.hidden) stop(); };
    const preference = () => {
      stop();
      if (!reduced.matches && !document.hidden && interrupted.current !== stream) draw(performance.now());
      else {
        setReadout(undefined);
        for (const { node } of markers) node.style.removeProperty("--viz-frame-y");
      }
    };
    preference();
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("magichandy:emergency-stop", stopStream);
    reduced.addEventListener("change", preference);
    return () => {
      stop();
      document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("magichandy:emergency-stop", stopStream);
      reduced.removeEventListener("change", preference);
    };
  }, [ref, motion, kind, mini, min, max, reversed]);
  return readout && readout.view === motion?.engine?.stroke_playback ? readout.position : undefined;
}
