import type {
  EdgeAction,
  EdgeBindings,
  EdgeKeyboardSettings,
} from "../api/edge-types";
import { t } from "../i18n";

export const defaultEdgeKeyboard: EdgeKeyboardSettings = {
  preset: "numpad",
  home_row_still: false,
  numpad: {
    moving: "Numpad5",
    still: "Numpad2",
    gentler: "Numpad4",
    faster: "Numpad6",
    return: "NumpadEnter",
    stop: "Numpad0",
  },
  compact: {
    moving: "ArrowDown",
    still: "ArrowUp",
    gentler: "ArrowLeft",
    faster: "ArrowRight",
    return: "Shift+ArrowUp",
    stop: "ControlRight",
  },
};
export const edgeActions: EdgeAction[] = [
  "moving",
  "still",
  "gentler",
  "faster",
  "return",
  "stop",
];
export function edgeActionLabel(action: EdgeAction) {
  return {
    moving: t("Moving hold"),
    still: t("Hold still"),
    gentler: t("Gentler"),
    faster: t("Faster"),
    return: t("Return"),
    stop: t("Stop"),
  }[action];
}
export const isEdgeModifier = (code: string) =>
  /^(Shift|Control)(Left|Right)$/.test(code);
export function edgeBinding(
  event: Pick<
    KeyboardEvent,
    "code" | "ctrlKey" | "altKey" | "metaKey" | "shiftKey"
  >,
) {
  if (event.metaKey || event.altKey) return "";
  if (isEdgeModifier(event.code)) return event.code;
  if (
    event.ctrlKey ||
    !/^(Key[A-Z]|Digit[0-9]|Numpad([0-9]|Enter|Add|Subtract|Multiply|Divide|Decimal)|Arrow(Up|Down|Left|Right)|Home|End|PageUp|PageDown|Backspace|Delete|Minus|Equal|Comma|Period|Slash|BracketLeft|BracketRight)$/.test(
      event.code,
    )
  )
    return "";
  return (event.shiftKey ? "Shift+" : "") + event.code;
}
export function bindingAction(
  keys: EdgeBindings,
  key: string,
  homeRow: boolean,
) {
  if (homeRow && (key === "KeyF" || key === "KeyJ")) return "still";
  return edgeActions.find((action) => keys[action] === key);
}
export function keyName(code: string): string {
  if (code.startsWith("Shift+"))
    return t("Shift + {key}", { key: keyName(code.slice(6)) });
  const names: Record<string, string> = {
    ControlRight: t("Right Ctrl"),
    ControlLeft: t("Left Ctrl"),
    ShiftRight: t("Right Shift"),
    ShiftLeft: t("Left Shift"),
    ArrowLeft: "←",
    ArrowRight: "→",
    ArrowUp: "↑",
    ArrowDown: "↓",
    NumpadEnter: t("Keypad Enter"),
    NumpadAdd: "+",
    NumpadSubtract: "−",
    NumpadDivide: "/",
    NumpadMultiply: "×",
    NumpadDecimal: ".",
    Minus: "−",
    Equal: "=",
    Comma: ",",
    Period: ".",
    Slash: "/",
    BracketLeft: "[",
    BracketRight: "]",
  };
  return names[code] ?? code.replace(/^(Key|Digit|Numpad)/, "");
}
