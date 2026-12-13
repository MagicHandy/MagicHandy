import { t } from "../i18n";

// These are backend reasons. A momentary zero at a turnaround is not a
// start block. Never rearm output from a UI readiness change.
export function vibrationBlockMessage(reason?: string): string {
  switch (reason) {
    case "stopped": return t("Vibration is paused by Stop. Choose Resume now in Devices before starting.");
    case "not_connected": return t("Connect the vibrator in Devices.");
    case "not_selected": return t("Select a vibrator in Devices.");
    case "stale": return t("Reconnect the vibrator and select it again.");
    case "max_zero": return t("The vibrator Max is zero.");
    case "below_motor_step": return t("The max is below this device’s smallest motor step.");
    case "testing": return t("Wait for the vibrator test to finish.");
    case "level_zero": return t("The model level is zero.");
    default: return "";
  }
}
