// Motion faults (ADR 0077): the engine ended a run without being asked. The
// backend names the cause; these helpers only translate it for people.
import type { MotionFault } from "../api/types";
import { t } from "../i18n";

/** How long a recovered fault stays noted in Now playing. */
const RECENT_FAULT_MS = 3 * 60_000;

export function motionFaultReason(kind: string): string {
  switch (kind) {
    case "starved": return t("The connection was too slow to keep the device supplied with motion.");
    case "device_paused": return t("The device paused playback itself, for example from its button or another app.");
    case "device_stopped": return t("The device stopped playback itself.");
    case "device_unavailable": return t("The device stopped accepting motion.");
    case "dispatch_failed": return t("A motion update could not be delivered to the device.");
    case "frame_rejected": return t("The motion plan could not continue.");
    case "stroke_window_failed": return t("The stroke range could not be applied to the device.");
    case "output_failed": return t("A device output stopped responding.");
    default: return t("Motion stopped after a device problem.");
  }
}

/** The fault's local time, with its date when it was not today: a restored
 * fault can be from an earlier day. */
export function motionFaultTime(at: string, now = new Date()): string {
  const date = new Date(at);
  if (Number.isNaN(date.getTime())) return "";
  const today = date.toDateString() === now.toDateString();
  return new Intl.DateTimeFormat(undefined, today
    ? { hour: "numeric", minute: "2-digit" }
    : { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" }).format(date);
}

/** A settled fault that a run started after, within the last few minutes. */
export function recentlyRecovered(fault: MotionFault | undefined, startedAt: string | undefined, now = Date.now()): boolean {
  if (!fault || fault.active || !startedAt) return false;
  const at = Date.parse(fault.at);
  const started = Date.parse(startedAt);
  return Number.isFinite(at) && Number.isFinite(started) && started >= at && now - at <= RECENT_FAULT_MS;
}
