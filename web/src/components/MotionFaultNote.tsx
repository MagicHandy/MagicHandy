// The chat's view of a motion fault (ADR 0077). When the engine ended a run on
// its own, the conversation says why above the composer until a later run or a
// Stop settles the fault, including after the app restarts. It reads the motion
// stream in its own component so the 8 Hz updates re-render only this.
import { t } from "../i18n";
import { useMotionState } from "../state/app-state";
import { motionFaultReason, motionFaultTime } from "../util/motion-fault";

export function MotionFaultNote() {
  const fault = useMotionState()?.fault;
  if (!fault?.active) return null;
  const time = motionFaultTime(fault.at);
  return (
    <aside className="motion-fault-note" role="status">
      <strong>{time ? t("Motion stopped at {time}", { time }) : t("Motion stopped")}</strong>
      <span>{motionFaultReason(fault.kind)}{fault.kind === "vibrator_disconnected" && (
        <> <a href="#/settings/devices">{t("Device settings")}</a></>
      )}</span>
    </aside>
  );
}
