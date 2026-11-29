import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { EdgeAction, EdgeKeyboardSettings } from "../api/edge-types";
import { t } from "../i18n";
import {
  bindingAction,
  defaultEdgeKeyboard,
  edgeBinding,
  isEdgeModifier,
} from "../util/edge-keyboard";

function textEntry(target: EventTarget | null) {
  if (!(target instanceof Element)) return false;
  if (target.matches(":disabled")) return false;
  const editable = target.closest("[contenteditable]");
  if (editable && editable.getAttribute("contenteditable") !== "false")
    return true;
  if (target.closest("textarea, [role=textbox]")) return true;
  const input = target.closest("input");
  return Boolean(
    input &&
      ![
        "button",
        "submit",
        "reset",
        "checkbox",
        "radio",
        "range",
        "file",
        "color",
        "image",
        "hidden",
      ].includes(input.type),
  );
}

const liveControls = ".edge-control, .voice-mic-button[data-active=true]";

function nativeNavigation(event: KeyboardEvent, shortcutTarget: EventTarget | null) {
  const target = event.target;
  if (!(target instanceof Element)) return false;
  if (event.code === "NumpadEnter" && target.closest(".stop-button")) return true;
  if (event.code === "NumpadEnter" && target !== shortcutTarget && target.closest("button, a[href], summary, input[type=button], input[type=submit]") &&
      !target.closest(liveControls)) return true;
  // Num Lock changes a key's meaning to the focused widget, while its physical
  // code still identifies the same session shortcut elsewhere.
  const navigates = event.code === "NumpadEnter" || /^(Arrow|Page|Home$|End$)/.test(event.key || event.code);
  return navigates && Boolean(target.closest(
    "select, input[type=range], input[type=radio], [role=slider], [role=radiogroup], [role=tablist], [role=listbox], video[controls]",
  ));
}

export function EdgeSessionKeys({
  settings = defaultEdgeKeyboard,
  onAction,
  canRun,
}: {
  settings?: EdgeKeyboardSettings;
  onAction: (action: EdgeAction) => void;
  canRun?: (action: EdgeAction) => boolean;
}) {
  const [active, setActive] = useState(
    () => !document.hidden && !textEntry(document.activeElement),
  );
  const latest = useRef({ settings, onAction, canRun });
  const modifier = useRef("");
  useLayoutEffect(() => {
    latest.current = { settings, onAction, canRun };
  });
  const signature = JSON.stringify([
    settings.preset,
    settings[settings.preset],
    settings.home_row_still,
  ]);
  useEffect(() => {
    modifier.current = "";
  }, [signature]);

  useEffect(() => {
    let foreground = true;
    let shortcutTarget: EventTarget | null = null;
    const pressed = new Set<string>();
    const consumed = new Set<string>();
    const available = (target: EventTarget | null) =>
      foreground && !document.hidden && !textEntry(target);
    function refresh(target: EventTarget | null) {
      consumed.clear();
      pressed.clear();
      modifier.current = "";
      setActive(available(target));
    }
    function focusChanged(target: EventTarget | null) {
      if (target !== shortcutTarget) shortcutTarget = null;
      refresh(target);
    }
    const focusIn = (event: FocusEvent) => focusChanged(event.target);
    const focusOut = (event: FocusEvent) => refresh(event.relatedTarget);
    const focus = () => {
      foreground = true;
      focusChanged(document.activeElement);
    };
    const blur = () => {
      foreground = false;
      refresh(null);
    };
    const visibility = () => refresh(document.activeElement);
    const lookup = (code: string) => {
      const { settings } = latest.current;
      return bindingAction(
        settings[settings.preset],
        code,
        settings.home_row_still,
      );
    };
    function skip(e: KeyboardEvent) {
      return (
        e.isComposing ||
        e.defaultPrevented ||
        !available(e.target) ||
        textEntry(document.activeElement) ||
        e.key === "Escape" ||
        e.key === "Tab" ||
        nativeNavigation(e, shortcutTarget)
      );
    }
    function down(e: KeyboardEvent) {
      if (skip(e)) {
        modifier.current = "";
        return;
      }
      if (e.repeat) {
        if (consumed.has(e.code)) e.preventDefault();
        return;
      }
      pressed.add(e.code);
      if (isEdgeModifier(e.code)) {
        modifier.current =
          pressed.size === 1 &&
          !e.altKey &&
          !e.metaKey &&
          !(e.ctrlKey && e.shiftKey) &&
          !modifier.current
            ? e.code
            : "";
        return;
      }
      modifier.current = "";
      const action = lookup(edgeBinding(e));
      if (!action) return;
      const runnable = latest.current.canRun?.(action) !== false;
      // Once a keypad sequence owns Enter, even an extra tap after the last
      // Return must not activate a previously focused button.
      const ownsEnter = e.code === "NumpadEnter" && (e.target === shortcutTarget || e.target instanceof Element && e.target.closest(liveControls));
      if (!runnable && !ownsEnter) return;
      e.preventDefault();
      consumed.add(e.code);
      if (runnable) {
        shortcutTarget = e.target;
        latest.current.onAction(action);
      }
    }
    function up(e: KeyboardEvent) {
      pressed.delete(e.code);
      consumed.delete(e.code);
      const solo = modifier.current;
      modifier.current = "";
      if (!solo || solo !== e.code || skip(e) || e.altKey || e.metaKey) return;
      const action = lookup(solo);
      if (action && latest.current.canRun?.(action) !== false) {
        e.preventDefault();
        shortcutTarget = e.target;
        latest.current.onAction(action);
      }
    }
    const cancelModifier = () => { modifier.current = ""; };
    const pointerDown = (event: PointerEvent) => {
      cancelModifier();
      if (shortcutTarget instanceof Element && event.target instanceof Node && shortcutTarget.contains(event.target)) {
        shortcutTarget = null;
      }
    };
    refresh(document.activeElement);
    document.addEventListener("focusin", focusIn);
    document.addEventListener("focusout", focusOut);
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("blur", blur);
    window.addEventListener("focus", focus);
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    window.addEventListener("pointerdown", pointerDown, true);
    window.addEventListener("wheel", cancelModifier, { capture: true, passive: true });
    return () => {
      modifier.current = "";
      document.removeEventListener("focusin", focusIn);
      document.removeEventListener("focusout", focusOut);
      document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("blur", blur);
      window.removeEventListener("focus", focus);
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
      window.removeEventListener("pointerdown", pointerDown, true);
      window.removeEventListener("wheel", cancelModifier, true);
    };
  }, []);

  return (
    <button
      type="button"
      className="edge-session-keys"
      data-active={active || undefined}
      onClick={(event) => event.currentTarget.focus()}
      title={t(
        "Edge hotkeys work outside text fields, including while hands-free voice is listening.",
      )}
    >
      {active ? t("Edge hotkeys active") : t("Hotkey mode")}
    </button>
  );
}
