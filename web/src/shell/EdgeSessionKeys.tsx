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

function nativeNavigation(target: EventTarget | null, code: string) {
  if (code === "NumpadEnter" && target instanceof Element && target.closest(".stop-button")) return true;
  // Preserve a focused widget's own navigation. Unrelated keypad actions still work.
  return (
    target instanceof Element &&
    Boolean(
      target.closest(
        "select, input[type=range], [role=slider], [role=tablist], [role=listbox], video[controls]",
      ),
    ) &&
    /^(Arrow|Page|Home$|End$|NumpadEnter$)/.test(code)
  );
}

export function EdgeSessionKeys({
  settings = defaultEdgeKeyboard,
  onAction,
}: {
  settings?: EdgeKeyboardSettings;
  onAction: (action: EdgeAction) => void;
}) {
  const [active, setActive] = useState(
    () => !document.hidden && !textEntry(document.activeElement),
  );
  const latest = useRef({ settings, onAction });
  const modifier = useRef("");
  useLayoutEffect(() => {
    latest.current = { settings, onAction };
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
    const available = (target: EventTarget | null) =>
      foreground && !document.hidden && !textEntry(target);
    function refresh(target: EventTarget | null) {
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
        nativeNavigation(e.target, e.code)
      );
    }
    function down(e: KeyboardEvent) {
      if (skip(e)) {
        modifier.current = "";
        return;
      }
      if (e.repeat) {
        if (lookup(edgeBinding(e))) e.preventDefault();
        return;
      }
      if (isEdgeModifier(e.code)) {
        modifier.current =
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
      if (action) {
        e.preventDefault();
        latest.current.onAction(action);
      }
    }
    function up(e: KeyboardEvent) {
      const solo = modifier.current;
      modifier.current = "";
      if (!solo || solo !== e.code || skip(e) || e.altKey || e.metaKey) return;
      const action = lookup(solo);
      if (action) {
        e.preventDefault();
        latest.current.onAction(action);
      }
    }
    refresh(document.activeElement);
    document.addEventListener("focusin", focusIn);
    document.addEventListener("focusout", focusOut);
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("blur", blur);
    window.addEventListener("focus", focus);
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    return () => {
      modifier.current = "";
      document.removeEventListener("focusin", focusIn);
      document.removeEventListener("focusout", focusOut);
      document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("blur", blur);
      window.removeEventListener("focus", focus);
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
    };
  }, []);

  return (
    <button
      type="button"
      className="edge-session-keys"
      aria-pressed={active}
      onClick={(event) => event.currentTarget.focus()}
      title={t(
        "Edge hotkeys work outside text fields, including while hands-free voice is listening.",
      )}
    >
      {active ? t("Edge hotkeys active") : t("Hotkey mode")}
    </button>
  );
}
