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

function nativeNavigation(event: KeyboardEvent, shortcutTarget: EventTarget | null) {
  const target = event.target;
  if (!(target instanceof Element)) return false;
  if (event.code === "NumpadEnter" && target.closest(".stop-button")) return true;
  if (event.code === "NumpadEnter" && target !== shortcutTarget && target.closest("button, a[href], summary, input[type=button], input[type=submit]") &&
      !target.closest(".edge-control, .voice-mic-button[data-active=true]")) return true;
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
      shortcutTarget = null;
      consumed.clear();
      pressed.clear();
      modifier.current = "";
      setActive(available(target));
    }
    const focusIn = (event: FocusEvent) => refresh(event.target);
    const focusOut = (event: FocusEvent) => refresh(event.relatedTarget);
    const focus = () => {
      foreground = true;
      refresh(document.activeElement);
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
        shortcutTarget = null;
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
      if (!action) shortcutTarget = null;
      if (action && latest.current.canRun?.(action) !== false) {
        e.preventDefault();
        consumed.add(e.code);
        // Keep a keypad sequence on the Edge controls even when the last Tab
        // left focus on another button. A new focus or click restores that
        // button's native Enter. Emergency Stop always keeps native priority.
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
        latest.current.onAction(action);
      }
    }
    const pointerChord = () => { modifier.current = ""; shortcutTarget = null; };
    refresh(document.activeElement);
    document.addEventListener("focusin", focusIn);
    document.addEventListener("focusout", focusOut);
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("blur", blur);
    window.addEventListener("focus", focus);
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    window.addEventListener("pointerdown", pointerChord, true);
    window.addEventListener("wheel", pointerChord, { capture: true, passive: true });
    return () => {
      modifier.current = "";
      document.removeEventListener("focusin", focusIn);
      document.removeEventListener("focusout", focusOut);
      document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("blur", blur);
      window.removeEventListener("focus", focus);
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
      window.removeEventListener("pointerdown", pointerChord, true);
      window.removeEventListener("wheel", pointerChord, true);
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
