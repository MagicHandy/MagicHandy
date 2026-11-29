import { useRef, useState } from "react";
import { api } from "../api/client";
import type {
  EdgeAction,
  EdgeHoldView,
  EdgeKeyboardSettings,
} from "../api/edge-types";
import { t, translateKnown } from "../i18n";
import { useAppState, useMotionState, useToast } from "../state/app-state";
import { EdgeSessionKeys } from "./EdgeSessionKeys";

type Action = Exclude<EdgeAction, "stop">;
interface Props {
  hold?: EdgeHoldView;
  allowed: boolean;
  phase?: string;
  still?: boolean;
  targetPace?: number;
  unavailable: boolean;
  activate: () => Promise<unknown>;
  holdStill: () => Promise<unknown>;
  resumeStill: () => Promise<unknown>;
  resume: () => Promise<unknown>;
  adjust: (
    action: "gentler" | "faster" | "stay",
    id: string,
  ) => Promise<unknown>;
  onSettled?: () => unknown;
  className?: string;
  keyboard?: EdgeKeyboardSettings;
  desktop?: boolean;
}

function caption(
  hold: EdgeHoldView | undefined,
  phase: string | undefined,
  still: boolean | undefined,
  pending: Action | null,
) {
  if (pending === "still") return t("Pausing");
  if (pending === "return") return t("Resuming");
  if (pending === "gentler" || pending === "faster") return t("Adjusting pace...");
  if (still) return t("Holding still until you resume");
  if (hold?.phase === "failed" && hold.message)
    return translateKnown(hold.message);
  if (pending === "moving" || phase === "queued" || hold?.phase === "applying")
    return t("Edge requested");
  if (phase === "slowing") return t("Slowing");
  if (!hold?.active) return "";
  if (hold.phase === "answering")
    return hold.automatic
      ? t("Answering · return timer paused")
      : t("Answering · manual return");
  if (hold.phase === "clarifying")
    return t("Waiting for your answer · holding");
  if (hold.phase === "planning") return t("Planning the return…");
  if (hold.automatic && hold.resume_in_seconds)
    return t("Autopilot returns in {seconds} s", {
      seconds: hold.resume_in_seconds,
    });
  return hold.automatic
    ? t("Autopilot will resume")
    : t("Holding until you resume");
}

function destination(label: string, pace: number | undefined) {
  return pace ? t("{action} · {pace}%", { action: label, pace }) : label;
}

function paceText(pace?: number) {
  return pace ? `${pace}%` : "—";
}

export function EdgeControl({
  hold,
  allowed,
  unavailable,
  phase,
  still,
  targetPace,
  activate,
  holdStill,
  resumeStill,
  resume,
  adjust,
  onSettled,
  className,
  keyboard,
  desktop,
}: Props) {
  const [pending, setPending] = useState<Action | null>(null);
  const busy = useRef<Action | null>(null);
  const operation = useRef(0);
  const { show } = useToast();
  const active = Boolean(hold?.active),
    moving = active && !still;
  const canTune =
    moving &&
    allowed &&
    Boolean(hold?.id) &&
    phase !== "queued" &&
    phase !== "slowing" &&
    hold?.phase !== "applying";
  const choosingPace = pending === "gentler" || pending === "faster";
  const disabled = unavailable || (pending !== null && !choosingPace);
  const canMove = allowed && !still && (!active || Boolean(hold?.automatic));
  const canReturn = Boolean(still || (moving && allowed));
  const canGentle =
    canTune && (hold?.holding_pace ?? 0) > (hold?.min_pace ?? 1);
  const canFaster =
    canTune && (hold?.holding_pace ?? 100) < (hold?.max_pace ?? 100);
  const status = caption(hold, phase, still, pending);
  const countdown =
    moving &&
    hold?.automatic &&
    hold.phase === "holding" &&
    (!phase || phase === "holding") &&
    Boolean(hold.resume_in_seconds) &&
    !pending;
  function canRun(action: EdgeAction) {
    if (action === "stop") return true;
    const pacePending = busy.current === "gentler" || busy.current === "faster";
    if (unavailable || (busy.current && (!pacePending || action === "gentler" || action === "faster"))) return false;
    return { moving: canMove, still: allowed && !still, return: canReturn, gentler: canGentle, faster: canFaster }[action];
  }
  async function run(action: EdgeAction) {
    if (!canRun(action)) return;
    if (action === "stop") {
      window.dispatchEvent(new Event("magichandy:request-stop"));
      return;
    }
    let request: () => Promise<unknown>;
    switch (action) {
      case "moving":
        request =
          active && hold?.id ? () => adjust("stay", hold.id!) : activate;
        break;
      case "still":
        request = holdStill;
        break;
      case "return":
        request = still ? resumeStill : resume;
        break;
      case "gentler":
      case "faster":
        if (!hold?.id) return;
        request = () => adjust(action, hold.id!);
        break;
    }
    busy.current = action;
    const sequence = ++operation.current;
    setPending(action);
    try {
      await request();
    } catch (error) {
      if (operation.current === sequence) show(
        translateKnown(
          error instanceof Error
            ? error.message
            : "The holding pattern could not be applied.",
        ),
        "error",
      );
    } finally {
      try {
        await onSettled?.();
      } finally {
        if (operation.current === sequence) {
          busy.current = null;
          setPending(null);
        }
      }
    }
  }
  return (
    <div
      className={className ? `edge-control ${className}` : "edge-control"}
      data-active={active || still || undefined}
    >
      <div className="edge-header">
        <strong>{t("Edge")}</strong>
      </div>
      <div className="edge-actions">
        {still ? (
          <button
            type="button"
            className="edge-return"
            disabled={disabled}
            onClick={() => void run("return")}
          >
            {destination(
              active ? t("Resume hold") : t("Resume motion"),
              active ? hold?.holding_pace : targetPace,
            )}
          </button>
        ) : (
          <button
            type="button"
            className="edge-button"
            title={active && hold?.automatic ? t("Stay here") : undefined}
            aria-pressed={active}
            disabled={disabled || !canMove}
            onClick={() => void run("moving")}
          >
            {active ? t("Edging...") : t("Edge now")}
          </button>
        )}
        <button
          type="button"
          className="edge-still"
          aria-pressed={Boolean(still)}
          disabled={disabled || !allowed || still}
          onClick={() => void run("still")}
        >
          {still ? t("Holding...") : t("Pause")}
        </button>
      </div>
      {moving && (
        <>
          <div className="edge-readout">
            <span>
              {hold?.tempo_only
                ? t("Hold tempo target")
                : t("Hold pace target")}
            </span>
            <strong>{paceText(hold?.holding_pace)}</strong>
          </div>
          <div className="edge-actions">
            <button
              type="button"
              disabled={disabled || choosingPace || !canGentle}
              onClick={() => void run("gentler")}
            >
              {t("Gentler")}
            </button>
            <button
              type="button"
              disabled={disabled || choosingPace || !canFaster}
              onClick={() => void run("faster")}
            >
              {t("Faster")}
            </button>
          </div>
        </>
      )}
      {status && (
        <span
          className="edge-caption"
          role="status"
          aria-live={countdown ? "off" : "polite"}
        >
          {status}
        </span>
      )}
      {moving && (
        <button
          type="button"
          className="edge-return"
          disabled={disabled || !canReturn}
          onClick={() => void run("return")}
        >
          {destination(t("Return to previous"), hold?.previous_pace)}
        </button>
      )}
      {desktop && (
        <EdgeSessionKeys
          settings={keyboard}
          canRun={canRun}
          onAction={(action) => void run(action)}
        />
      )}
    </div>
  );
}

export function EdgeButton() {
  const { state, readOnly, stale, backendOnline, refresh } = useAppState();
  const live = useMotionState();
  const motion = (live ?? state?.motion)?.engine,
    hold = state?.modes?.edge_hold;
  return (
    <EdgeControl
      hold={hold}
      allowed={Boolean(motion?.edge_allowed)}
      phase={motion?.edge_phase}
      still={motion?.still_hold}
      targetPace={
        motion?.target?.tempo_only
          ? motion.tempo?.level_percent
          : motion?.target?.speed_percent
      }
      unavailable={readOnly || stale || !backendOnline}
      desktop
      keyboard={state?.settings?.ui?.edge_keyboard}
      activate={api.activateEdge}
      resume={() => api.resumeEdge(hold?.id)}
      holdStill={api.holdStill}
      resumeStill={api.resumeStillHold}
      adjust={api.adjustEdge}
      onSettled={refresh}
    />
  );
}
