import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api } from "../api/client";
import type { ControllerSnapshot } from "../api/types";
import { validController } from "./observation-order";

const HEARTBEAT_MS = 2000;
const HEARTBEAT_TIMEOUT_MS = 3000;
// The server's controller lease. A hidden tab cannot still hold control this
// long after its last successful observation, so it stops watching then.
const LEASE_MS = 15_000;

interface ControllerObservation {
  snapshot: ControllerSnapshot | null;
  fresh: boolean;
}

export interface ControllerConnection extends ControllerObservation {
  /** Renews now if a hidden tab's own renewal is due. Cheap to call often. */
  pulse: () => void;
}

// Controller liveness cannot wait behind /api/state's database/model diagnostics.
// This channel owns one request and one timer. A tab on the user's own network
// keeps renewing while hidden, so switching tabs or covering the window does
// not end its session (ADR 0080). Any other hidden tab only observes: it learns
// whether its phone remote holds the session, and the command tickets that
// phone's renewals issue (ADR 0056).
export function useControllerConnection(enabled: boolean): ControllerConnection {
  const [connection, setConnection] = useState<ControllerObservation>({ snapshot: null, fresh: false });
  const pulseNow = useRef<() => void>(() => undefined);
  const pulse = useCallback(() => pulseNow.current(), []);
  useEffect(() => {
    if (!enabled) { setConnection({ snapshot: null, fresh: false }); return; }
    let closed = false;
    let generation = 0;
    let known: ControllerSnapshot | null = null;
    let observedAt = Number.NEGATIVE_INFINITY;
    let active: AbortController | null = null;
    let timer: number | undefined;
    let timeout: number | undefined;
    let failures = 0;
    let startedAt = Number.NEGATIVE_INFINITY;
    const visible = () => document.visibilityState !== "hidden";
    const holds = () => Boolean(known?.active && known.background_hold);
    const watching = () => visible() || Boolean(known?.active && performance.now() - observedAt <= LEASE_MS);
    const cancel = () => {
      generation++;
      window.clearTimeout(timer);
      window.clearTimeout(timeout);
      const previous = active;
      active = null;
      previous?.abort();
    };
    const update = async () => {
      if (closed || active || !watching()) return;
      const background = !visible();
      const admitted = generation;
      const request = new AbortController();
      active = request;
      startedAt = performance.now();
      timeout = window.setTimeout(() => request.abort(), HEARTBEAT_TIMEOUT_MS);
      try {
        let next = known?.heartbeat_required && (!background || holds())
          ? background ? await api.controllerHeartbeat(request.signal, true) : await api.controllerHeartbeat(request.signal)
          : await api.controllerState(request.signal, background);
        if (closed || admitted !== generation || request.signal.aborted) return;
        if (!validController(next)) throw new Error("Invalid controller snapshot");
        // Discovery is read-only for protected sessions. Renew explicitly once
        // its backend epoch/generation have been learned by the API client.
        if (!background && !known?.heartbeat_required && next.heartbeat_required) {
          next = await api.controllerHeartbeat(request.signal);
        }
        if (closed || admitted !== generation || request.signal.aborted) return;
        if (!validController(next)) throw new Error("Invalid controller snapshot");
        known = next;
        observedAt = performance.now();
        failures = 0;
        setConnection({ snapshot: next, fresh: true });
      } catch {
        if (closed || admitted !== generation) return;
        failures++;
        setConnection((current) => ({ ...current, fresh: false }));
      } finally {
        if (active === request) {
          window.clearTimeout(timeout);
          active = null;
          if (!closed && admitted === generation && watching()) {
            // A controller's 15-second lease cannot survive exponential
            // backoff after two 3-second WAN timeouts. Keep its one bounded
            // request on the normal cadence; only discovery/observers back off.
            const renewing = (visible() || holds()) && known?.heartbeat_required && known.active && !known.read_only;
            const base = renewing ? HEARTBEAT_MS : Math.min(8000, HEARTBEAT_MS * 2 ** Math.min(failures, 2));
            const delay = failures && !renewing ? base * (0.8 + Math.random() * 0.4) : base;
            timer = window.setTimeout(() => void update(), delay);
          }
        }
      }
    };
    // Browsers slow a hidden page's timers, some to once a minute, but not the
    // messages it receives. The live motion stream calls this at least once a
    // second, so a hidden tab renews well inside its 15-second lease.
    pulseNow.current = () => {
      if (closed || visible() || !holds()) return;
      const waited = performance.now() - startedAt;
      if (active) {
        if (waited > HEARTBEAT_TIMEOUT_MS) active.abort();
      } else if (waited >= HEARTBEAT_MS) {
        window.clearTimeout(timer);
        void update();
      }
    };
    const changed = (event: Event) => {
      // Watching survives a visibility change only if it was current, so a
      // hidden owner keeps its fresh view and returns without a read-only gap.
      // A tab that keeps its own session tries for as long as its lease could last.
      const recent = !visible() && holds() ? LEASE_MS : HEARTBEAT_MS + HEARTBEAT_TIMEOUT_MS;
      const current = event.type !== "pageshow" && Boolean(known?.active) && performance.now() - observedAt <= recent;
      cancel();
      failures = 0;
      if (visible()) {
        // Rediscover, then renew, as on first load.
        known = null;
        if (!current) setConnection((value) => ({ ...value, fresh: false }));
      } else if (!current) {
        known = null;
        setConnection((value) => ({ ...value, fresh: false }));
      }
      void update();
    };
    document.addEventListener("visibilitychange", changed);
    window.addEventListener("pageshow", changed);
    void update();
    return () => {
      closed = true;
      pulseNow.current = () => undefined;
      cancel();
      document.removeEventListener("visibilitychange", changed);
      window.removeEventListener("pageshow", changed);
    };
  }, [enabled]);
  return useMemo(() => ({ ...connection, pulse }), [connection, pulse]);
}
