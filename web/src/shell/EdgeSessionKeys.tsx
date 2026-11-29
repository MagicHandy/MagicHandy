import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyEvent,
} from "react";
import type { EdgeAction, EdgeKeyboardSettings } from "../api/edge-types";
import { t } from "../i18n";
import {
  bindingAction,
  defaultEdgeKeyboard,
  edgeBinding,
  isEdgeModifier,
} from "../util/edge-keyboard";

// A focused, explicitly armed control owns these shortcuts. Esc remains with
// the mounted Stop button. A lone modifier acts on release so a chord cannot
// accidentally stop or resume the device.
export function EdgeSessionKeys({
  settings = defaultEdgeKeyboard,
  onAction,
}: {
  settings?: EdgeKeyboardSettings;
  onAction: (action: EdgeAction) => void;
}) {
  const [armed, setArmed] = useState(false);
  const modifier = useRef("");
  const disarm = useCallback(() => {
    modifier.current = "";
    setArmed(false);
  }, []);
  useEffect(() => {
    const visibility = () => {
      if (document.hidden) disarm();
    };
    window.addEventListener("blur", disarm);
    document.addEventListener("visibilitychange", visibility);
    return () => {
      window.removeEventListener("blur", disarm);
      document.removeEventListener("visibilitychange", visibility);
    };
  }, [disarm]);
  const signature = JSON.stringify([
    settings.preset,
    settings[settings.preset],
    settings.home_row_still,
  ]);
  useEffect(() => {
    disarm();
  }, [signature, disarm]);
  const binding = (code: string) =>
    bindingAction(settings[settings.preset], code, settings.home_row_still);
  function down(e: ReactKeyEvent<HTMLButtonElement>) {
    if (
      !armed ||
      e.nativeEvent.isComposing ||
      e.key === "Escape" ||
      e.key === "Tab"
    ) {
      modifier.current = "";
      return;
    }
    if (e.code === "Space") {
      modifier.current = "";
      e.preventDefault();
      return;
    }
    if (e.repeat) {
      if (binding(edgeBinding(e.nativeEvent))) e.preventDefault();
      return;
    }
    if (isEdgeModifier(e.code)) {
      const solo =
        !e.altKey &&
        !e.metaKey &&
        !(e.ctrlKey && e.shiftKey) &&
        !modifier.current;
      modifier.current = solo ? e.code : "";
      return;
    }
    modifier.current = "";
    const action = binding(edgeBinding(e.nativeEvent));
    if (action) {
      e.preventDefault();
      onAction(action);
    }
  }
  function up(e: ReactKeyEvent<HTMLButtonElement>) {
    if (armed && e.code === "Space") e.preventDefault();
    const solo = modifier.current;
    modifier.current = "";
    if (
      armed &&
      solo === e.code &&
      !e.nativeEvent.isComposing &&
      !e.altKey &&
      !e.metaKey
    ) {
      const action = binding(solo);
      if (action) {
        e.preventDefault();
        onAction(action);
      }
    }
  }
  return (
    <button
      type="button"
      className="edge-session-keys"
      aria-pressed={armed}
      onKeyDown={down}
      onKeyUp={up}
      onBlur={disarm}
      onClick={() => {
        modifier.current = "";
        setArmed(!armed);
      }}
      title={t(
        "Activate the selected keyboard layout while this control has focus.",
      )}
    >
      {armed ? t("Session keys active") : t("Session keys")}
    </button>
  );
}
