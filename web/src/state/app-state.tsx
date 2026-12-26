// Backend-authoritative app state. Polls /api/state, streams live motion over
// SSE, tracks backend availability and the controller read-only lock, and hosts
// the single feedback channel. React holds no parallel motion/settings model.
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { api, clientId, COMMAND_RECOVERED_EVENT, REMOTE_COMMAND_EVENT } from "../api/client";
import type { AppState, MotionInfo, NotificationCategory } from "../api/types";
import { notificationCategories } from "../notification-preferences";
import { useControllerConnection } from "./controller-connection";
import { controllerIsNewer, validObservation } from "./observation-order";

interface AppStateValue {
  state: AppState | null;
  backendOnline: boolean;
  stale: boolean;
  readOnly: boolean;
  /**
   * This tab holds control and keeps its session while hidden, either itself
   * (ADR 0080) or through its phone remote (ADR 0056). Hidden, it then stays
   * awake: replies keep arriving and speaking, and phone commands are carried out.
   */
  staysAwake: boolean;
  startupError: string;
  refresh: () => Promise<void>;
}

const AppStateContext = createContext<AppStateValue | null>(null);
const MotionStateContext = createContext<MotionInfo | null>(null);

const POLL_MS = 2000;
const STATE_TIMEOUT_MS = 8000;

export function AppStateProvider({ children, enabled = true }: { children: ReactNode; enabled?: boolean }) {
  const [state, setState] = useState<AppState | null>(null);
  const [backendOnline, setBackendOnline] = useState(true);
  const [stale, setStale] = useState(false);
  const [liveMotion, setLiveMotion] = useState<MotionInfo | null>(null);
  const [startupError, setStartupError] = useState("");
  const [streamGeneration, setStreamGeneration] = useState(0);
  const inFlight = useRef<Promise<void> | null>(null);
  const activeRequest = useRef<AbortController | null>(null);
  const pollingEnabled = useRef(false);
  const lifecycle = useRef(0);
  const motionRevision = useRef(0);
  const stateObservation = useRef<AppState | null>(null);
  const liveObservation = useRef<MotionInfo | null>(null);
  const freshnessBarrier = useRef(0);
  const polledAt = useRef(Number.NEGATIVE_INFINITY);
  const connection = useControllerConnection(enabled);
  const { pulse } = connection;
  const controller = connection.snapshot && controllerIsNewer(connection.snapshot, state?.controller)
    ? connection.snapshot : state?.controller;
  // A hidden tab sleeps: no state poll or motion stream, and it rediscovers
  // before acting again. One that keeps its session stays awake: on the user's
  // own network it renews control itself (ADR 0080); elsewhere its phone remote
  // must hold the session, and the tab renews nothing (ADR 0056).
  const staysAwake = Boolean(controller?.active && !controller.read_only && (controller.remote_held || controller.background_hold));
  const [awake, setAwake] = useState(() => document.visibilityState !== "hidden");
  const awakeRef = useRef(awake);
  const staysAwakeRef = useRef(staysAwake);
  useLayoutEffect(() => { staysAwakeRef.current = staysAwake; });

  const performRefresh = useCallback((): Promise<void> => {
    if (!enabled || !pollingEnabled.current || !awakeRef.current) return Promise.resolve();
    if (inFlight.current) return inFlight.current;
    const controller = new AbortController();
    activeRequest.current = controller;
    polledAt.current = performance.now();
    const revisionAtStart = motionRevision.current;
    const admittedFreshness = freshnessBarrier.current;
    const timeout = window.setTimeout(() => controller.abort(), STATE_TIMEOUT_MS);
    const task = (async () => {
      try {
        const next = await api.getState(controller.signal, document.visibilityState === "hidden");
        if (controller.signal.aborted || activeRequest.current !== controller) return;
        const previous = stateObservation.current;
        if (validObservation(next.observation) && validObservation(previous?.observation) &&
          next.observation.epoch === previous.observation.epoch && next.observation.revision <= previous.observation.revision) return;
        const live = liveObservation.current;
        const epochChanged = next.observation?.epoch !== previous?.observation?.epoch;
        stateObservation.current = next;
        setState(next);
        const ordered = validObservation(next.motion?.observation) && validObservation(live?.observation);
        if (epochChanged || (ordered
          ? next.motion!.observation!.revision >= live!.observation!.revision
          : motionRevision.current === revisionAtStart)) {
          liveObservation.current = null;
          setLiveMotion(null);
        }
        setBackendOnline(true);
        if (admittedFreshness === freshnessBarrier.current) {
          setStale(false);
          setStartupError("");
        }
      } catch (error) {
        if (controller.signal.aborted && activeRequest.current !== controller) return;
        setBackendOnline(false);
        setStale(true);
        setStartupError(error instanceof DOMException && error.name === "AbortError"
          ? "The core is taking longer than expected to become ready."
          : "The core did not return its startup state.");
      } finally {
        window.clearTimeout(timeout);
        if (activeRequest.current === controller) activeRequest.current = null;
      }
    })();
    const tracked = task.finally(() => {
      if (inFlight.current === tracked) inFlight.current = null;
    });
    inFlight.current = tracked;
    return tracked;
  }, [enabled]);

  // Hiding, returning and a new backend epoch each invalidate the current
  // view: a request admitted earlier can no longer clear the stale marker,
  // so the page stays read-only until a fresh snapshot arrives.
  const invalidate = useCallback(() => {
    const previous = activeRequest.current;
    activeRequest.current = null;
    inFlight.current = null;
    previous?.abort();
    freshnessBarrier.current++;
    setStale(true);
  }, []);

  // A returning page keeps its last view on screen, stale and read-only,
  // while it rediscovers state and reopens the event stream. Discarding the
  // view would remount every route and lose drafts, and a page that turns
  // visible repeatedly would never finish loading.
  const revalidate = useCallback(() => {
    if (!enabled || !pollingEnabled.current) return;
    invalidate();
    setStreamGeneration((value) => value + 1);
    void performRefresh();
  }, [enabled, invalidate, performRefresh]);

  // A new backend epoch discards the old process's view entirely.
  const resync = useCallback(() => {
    if (!enabled || !pollingEnabled.current) return;
    invalidate();
    stateObservation.current = null;
    liveObservation.current = null;
    setState(null);
    setLiveMotion(null);
    setStreamGeneration((value) => value + 1);
    void performRefresh();
  }, [enabled, invalidate, performRefresh]);

  useEffect(() => {
    const currentEpoch = stateObservation.current?.observation?.epoch;
    const observedEpoch = connection.snapshot?.epoch;
    if (currentEpoch && observedEpoch && currentEpoch !== observedEpoch) resync();
  }, [connection.snapshot, resync]);

  const refresh = useCallback(async () => {
    const admittedLifecycle = lifecycle.current;
    if (inFlight.current) await inFlight.current;
    if (lifecycle.current !== admittedLifecycle) return;
    await performRefresh();
  }, [performRefresh]);

  useEffect(() => {
    if (!enabled) return;
    const recover = () => { void refresh(); };
    window.addEventListener(COMMAND_RECOVERED_EVENT, recover);
    return () => window.removeEventListener(COMMAND_RECOVERED_EVENT, recover);
  }, [enabled, refresh]);

  useEffect(() => {
    const generation = ++lifecycle.current;
    pollingEnabled.current = enabled;
    if (!enabled) {
      stateObservation.current = null;
      liveObservation.current = null;
      setState(null);
      setLiveMotion(null);
      setStale(false);
      setStartupError("");
      return;
    }
    let stopped = false;
    let timer: number | undefined;
    const poll = async () => {
      await performRefresh();
      if (!stopped) timer = window.setTimeout(() => void poll(), POLL_MS);
    };
    void poll();
    return () => {
      stopped = true;
      pollingEnabled.current = false;
      lifecycle.current = generation + 1;
      window.clearTimeout(timer);
      const controller = activeRequest.current;
      activeRequest.current = null;
      inFlight.current = null;
      controller?.abort();
    };
  }, [enabled, performRefresh]);

  const sleep = useCallback(() => {
    awakeRef.current = false;
    setAwake(false);
    invalidate();
  }, [invalidate]);

  const wake = useCallback(() => {
    awakeRef.current = true;
    setAwake(true);
    revalidate();
  }, [revalidate]);

  // A tab kept awake stays current, so it returns to the front without
  // rediscovering; a page restored from the back-forward cache always does.
  useEffect(() => {
    if (!enabled) return;
    const changed = (event: Event) => {
      if (document.visibilityState === "hidden") {
        if (!staysAwakeRef.current) sleep();
      } else if (event.type === "pageshow" || !awakeRef.current) {
        wake();
      }
    };
    document.addEventListener("visibilitychange", changed);
    window.addEventListener("pageshow", changed);
    // The page may have come to the front before this listener existed, for
    // example while signing in, and that event will not repeat.
    if (document.visibilityState !== "hidden" && !awakeRef.current) wake();
    return () => {
      document.removeEventListener("visibilitychange", changed);
      window.removeEventListener("pageshow", changed);
    };
  }, [enabled, sleep, wake]);

  // While hidden, the hold decides: a phone's can end (it went quiet) or begin
  // again before this tab's lease lapses.
  useEffect(() => {
    if (!enabled || document.visibilityState !== "hidden") return;
    if (staysAwake && !awakeRef.current) wake();
    else if (!staysAwake && awakeRef.current) sleep();
  }, [enabled, staysAwake, sleep, wake]);

  // Live motion over SSE for a responsive visualizer; the poll snapshot remains
  // the source of truth and reconciles this between events.
  useEffect(() => {
    if (!enabled || !awake) return;
    let source: EventSource | null = null;
    let closed = false;
    let retryTimer: number | undefined;
    let failures = 0;
    const retry = () => {
      if (closed || !awakeRef.current) return;
      failures++;
      const delay = Math.min(10000, 1000 * 2 ** Math.min(failures - 1, 4) * (0.8 + Math.random() * 0.4));
      retryTimer = window.setTimeout(connect, delay);
    };
    const connect = () => {
      if (closed || !awakeRef.current) return;
      let currentSource: EventSource;
      try {
        currentSource = new EventSource(`/api/motion/events?client_id=${encodeURIComponent(clientId)}`);
      } catch { retry(); return; }
      source = currentSource;
      const active = () => !closed && source === currentSource;
      currentSource.addEventListener("motion", (ev) => {
        if (!active()) return;
        // A hidden page's timers are slowed, but this stream is not: let it
        // drive the renewal and the state poll that brings new replies.
        pulse();
        if (document.visibilityState === "hidden" && performance.now() - polledAt.current >= 2 * POLL_MS) void performRefresh();
        try {
          const next = JSON.parse((ev as MessageEvent).data) as MotionInfo;
          if (typeof next?.available !== "boolean") return;
          const current = stateObservation.current;
          if (validObservation(next.observation)) {
            if (!validObservation(current?.observation)) return;
            if (next.observation.epoch !== current.observation.epoch) {
              closed = true;
              source?.close();
              resync();
              return;
            }
            const previous = liveObservation.current ?? current.motion;
            if (validObservation(previous?.observation) && next.observation.revision <= previous.observation.revision) return;
          } else if (validObservation(current?.observation) || current?.controller?.heartbeat_required) return;
          failures = 0;
          motionRevision.current++;
          liveObservation.current = next;
          setLiveMotion(next);
        } catch {
          /* ignore */
        }
      });
      // The desktop that holds control receives phone commands on this stream
      // (ADR 0032); the remote executor, not app state, carries them out.
      currentSource.addEventListener("remote_command", (ev) => {
        if (!active()) return;
        try {
          window.dispatchEvent(new CustomEvent(REMOTE_COMMAND_EVENT, { detail: JSON.parse((ev as MessageEvent).data) as unknown }));
        } catch {
          /* ignore */
        }
      });
      currentSource.onerror = () => {
        if (active()) {
          currentSource.close();
          source = null;
          // Keep the newest known observation until a fresher snapshot arrives;
          // falling back immediately could restore an older running/stopped view.
          freshnessBarrier.current++;
          setStale(true);
          void refresh();
          retry();
        }
      };
    };
    connect();
    return () => {
      closed = true;
      window.clearTimeout(retryTimer);
      source?.close();
    };
  }, [enabled, awake, state?.observation?.epoch, streamGeneration, refresh, resync, performRefresh, pulse]);

  const epochMismatch = !!(connection.snapshot?.epoch && state?.observation?.epoch && connection.snapshot.epoch !== state.observation.epoch);
  const readOnly = !state || stale || !backendOnline || epochMismatch || controller?.read_only === true ||
    (controller?.heartbeat_required === true && (!connection.fresh || !validObservation(state.observation)));
  const motion = liveMotion ?? state?.motion ?? null;
  const observedState = useMemo(() => state && controller ? { ...state, controller } : state, [state, controller]);
  const appValue = useMemo(() => ({ state: observedState, backendOnline, stale, readOnly, staysAwake, startupError, refresh }),
    [observedState, backendOnline, stale, readOnly, staysAwake, startupError, refresh]);

  return (
    <AppStateContext.Provider value={appValue}>
      <MotionStateContext.Provider value={motion}>{children}</MotionStateContext.Provider>
    </AppStateContext.Provider>
  );
}

export function useAppState(): AppStateValue {
  const value = useContext(AppStateContext);
  if (!value) throw new Error("useAppState must be used within AppStateProvider");
  return value;
}

// Subscribe only where a live backend motion observation is rendered. Keeping
// this separate prevents 125 ms events from invalidating settings/chat consumers.
export function useMotionState(): MotionInfo | null {
  return useContext(MotionStateContext);
}

// ---- Feedback: transient toast plus bounded notification history ----
export type NotificationTone = "info" | "success" | "warning" | "error";

export interface AppNotification {
  id: string;
  title: string;
  detail?: string;
  category: NotificationCategory;
  tone: NotificationTone;
  createdAt: string;
  read: boolean;
  href?: string;
  sourceKey?: string;
}

export interface NotificationDraft {
  title: string;
  detail?: string;
  category?: AppNotification["category"];
  tone?: NotificationTone;
  href?: string;
  sourceKey?: string;
  /** When the event happened, if earlier than now (a restored fault, say). */
  createdAt?: string;
}

interface ToastValue {
  show: (message: string, tone?: NotificationTone) => void;
}

interface NotificationsValue {
  items: AppNotification[];
  unreadCount: number;
  push: (notification: NotificationDraft) => void;
  markRead: (id: string) => void;
  markAllRead: () => void;
  clear: () => void;
}

const ToastContext = createContext<ToastValue | null>(null);
const NotificationsContext = createContext<NotificationsValue | null>(null);
const MAX_NOTIFICATIONS = 40;
const MAX_NOTIFICATION_SOURCE_KEYS = 160;
const NOTIFICATION_SESSION_KEY = "magichandy-notifications-v1";

interface NotificationSession {
  items: AppNotification[];
  sourceKeys: string[];
}

export function ToastProvider({ children, audience = "local" }: { children: ReactNode; audience?: string }) {
  const appState = useContext(AppStateContext);
  const [toast, setToast] = useState<{ message: string; tone: string; visible: boolean }>({
    message: "",
    tone: "info",
    visible: false,
  });
  const [initialSession] = useState(() => readNotificationSession(audience));
  const [items, setItems] = useState<AppNotification[]>(initialSession.items);
  const consumedSourceKeys = useRef(new Set(initialSession.sourceKeys));
  const timer = useRef<number | undefined>(undefined);
  const sequence = useRef(0);
  const notificationPreferencesReady = Boolean(appState?.state?.settings);
  const enabledCategoryKey = notificationCategories(appState?.state?.settings?.ui?.notification_categories).join("|");
  const enabledCategories = useMemo(() => new Set(enabledCategoryKey.split("|").filter(Boolean)), [enabledCategoryKey]);

  const push = useCallback((draft: NotificationDraft) => {
    const rememberedSource = Boolean(draft.sourceKey && rememberNotificationSource(consumedSourceKeys.current, draft.sourceKey));
    if (draft.sourceKey && !rememberedSource) return;
    if (!enabledCategories.has(draft.category ?? "app")) {
      // Persist newly consumed backend event keys even when their category is
      // hidden, otherwise the same stale completion can reappear on refresh.
      if (rememberedSource) setItems((current) => current.slice());
      return;
    }
    setItems((current) => {
      const next: AppNotification = {
        id: `notification-${Date.now()}-${++sequence.current}`,
        title: draft.title,
        detail: draft.detail,
        category: draft.category ?? "app",
        tone: draft.tone ?? "info",
        createdAt: notificationTime(draft.createdAt),
        read: false,
        href: draft.href,
        sourceKey: draft.sourceKey,
      };
      return [next, ...current].slice(0, MAX_NOTIFICATIONS);
    });
  }, [enabledCategories]);

  useEffect(() => {
    if (!notificationPreferencesReady) return;
    setItems((current) => current.filter((item) => enabledCategories.has(item.category)));
  }, [enabledCategories, notificationPreferencesReady]);

  useEffect(() => {
    writeNotificationSession({
      items,
      sourceKeys: Array.from(consumedSourceKeys.current),
    }, audience);
  }, [items, audience]);

  const show = useCallback((message: string, tone: NotificationTone = "info") => {
    window.clearTimeout(timer.current);
    setToast({ message, tone, visible: true });
    push({ title: message, tone });
    timer.current = window.setTimeout(() => setToast((t) => ({ ...t, visible: false })), 3200);
  }, [push]);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const markRead = useCallback((id: string) => {
    setItems((current) => current.map((item) => item.id === id ? { ...item, read: true } : item));
  }, []);

  const markAllRead = useCallback(() => {
    setItems((current) => current.map((item) => item.read ? item : { ...item, read: true }));
  }, []);

  const clear = useCallback(() => setItems([]), []);
  const unreadCount = items.reduce((count, item) => count + (item.read ? 0 : 1), 0);

  return (
    <NotificationsContext.Provider value={{ items, unreadCount, push, markRead, markAllRead, clear }}>
      <ToastContext.Provider value={{ show }}>
        {children}
        <div className="toast" role="status" aria-live="polite" data-visible={toast.visible} data-tone={toast.tone}>
          {toast.message}
        </div>
      </ToastContext.Provider>
    </NotificationsContext.Provider>
  );
}

function readNotificationSession(audience: string): NotificationSession {
  try {
    const raw = window.sessionStorage.getItem(NOTIFICATION_SESSION_KEY);
    if (!raw) return { items: [], sourceKeys: [] };
    const stored = JSON.parse(raw) as { items?: unknown; sourceKeys?: unknown; audience?: unknown };
    if ((stored.audience ?? "local") !== audience) return { items: [], sourceKeys: [] };
    const items = Array.isArray(stored.items)
      ? stored.items.map(readStoredNotification).filter((item): item is AppNotification => item !== null).slice(0, MAX_NOTIFICATIONS)
      : [];
    const sourceKeys = new Set<string>();
    if (Array.isArray(stored.sourceKeys)) {
      for (const key of stored.sourceKeys) {
        if (typeof key === "string" && key) sourceKeys.add(key);
      }
    }
    for (const item of [...items].reverse()) {
      if (item.sourceKey) sourceKeys.add(item.sourceKey);
    }
    return {
      items,
      sourceKeys: Array.from(sourceKeys).slice(-MAX_NOTIFICATION_SOURCE_KEYS),
    };
  } catch {
    return { items: [], sourceKeys: [] };
  }
}

// A draft keeps the time its event happened. An unreadable or future time is
// stamped now, so a skewed clock cannot date an entry ahead of the present.
function notificationTime(value: string | undefined): string {
  const now = Date.now();
  const at = value ? Date.parse(value) : Number.NaN;
  return new Date(Number.isFinite(at) && at <= now ? at : now).toISOString();
}

function readStoredNotification(value: unknown): AppNotification | null {
  if (!value || typeof value !== "object") return null;
  const stored = value as Record<string, unknown>;
  if (
    typeof stored.id !== "string" ||
    typeof stored.title !== "string" ||
    typeof stored.createdAt !== "string" ||
    typeof stored.read !== "boolean" ||
    !isNotificationCategory(stored.category) ||
    !isNotificationTone(stored.tone)
  ) {
    return null;
  }
  return {
    id: stored.id,
    title: stored.title,
    category: stored.category,
    tone: stored.tone,
    createdAt: stored.createdAt,
    read: stored.read,
    detail: typeof stored.detail === "string" ? stored.detail : undefined,
    href: typeof stored.href === "string" ? stored.href : undefined,
    sourceKey: typeof stored.sourceKey === "string" ? stored.sourceKey : undefined,
  };
}

function isNotificationCategory(value: unknown): value is AppNotification["category"] {
  return value === "app" || value === "library" || value === "system" || value === "voice" || value === "updates";
}

function isNotificationTone(value: unknown): value is NotificationTone {
  return value === "info" || value === "success" || value === "warning" || value === "error";
}

function rememberNotificationSource(sourceKeys: Set<string>, sourceKey: string): boolean {
  if (sourceKeys.has(sourceKey)) return false;
  sourceKeys.add(sourceKey);
  while (sourceKeys.size > MAX_NOTIFICATION_SOURCE_KEYS) {
    const oldest = sourceKeys.values().next();
    if (oldest.done) break;
    sourceKeys.delete(oldest.value);
  }
  return true;
}

function writeNotificationSession(session: NotificationSession, audience: string): void {
  try {
    window.sessionStorage.setItem(NOTIFICATION_SESSION_KEY, JSON.stringify({ ...session, audience }));
  } catch {
    // Notifications still work in memory when browser storage is unavailable.
  }
}

export function useToast(): ToastValue {
  const value = useContext(ToastContext);
  if (!value) throw new Error("useToast must be used within ToastProvider");
  return value;
}

export function useNotifications(): NotificationsValue {
  const value = useContext(NotificationsContext);
  if (!value) throw new Error("useNotifications must be used within ToastProvider");
  return value;
}

// ---- Tiny hash router ----
export function useHashRoute(): string {
  const [hash, setHash] = useState(() => window.location.hash || "#/chat");
  useEffect(() => {
    const onChange = () => setHash(window.location.hash || "#/chat");
    window.addEventListener("hashchange", onChange);
    return () => window.removeEventListener("hashchange", onChange);
  }, []);
  return hash;
}
