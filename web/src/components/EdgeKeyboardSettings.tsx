import { useId, useRef, useState, type KeyboardEvent } from "react";
import type {
  EdgeAction,
  EdgeKeyboardSettings as Settings,
  EdgePreset,
} from "../api/edge-types";
import { t } from "../i18n";
import {
  bindingAction,
  defaultEdgeKeyboard,
  edgeActionLabel,
  edgeActions,
  edgeBinding,
  isEdgeModifier,
  keyName,
} from "../util/edge-keyboard";

const pads = [
  "Numpad7",
  "Numpad8",
  "Numpad9",
  "NumpadAdd",
  "Numpad4",
  "Numpad5",
  "Numpad6",
  "Numpad1",
  "Numpad2",
  "Numpad3",
  "NumpadEnter",
  "Numpad0",
  "NumpadDecimal",
];
const compact = [
  "",
  "ArrowUp",
  "",
  "ArrowLeft",
  "ArrowDown",
  "ArrowRight",
  "ControlRight",
  "Shift+ArrowUp",
];

function KeyboardDiagram({ settings }: { settings: Settings }) {
  const keys = settings[settings.preset];
  const codes = settings.preset === "numpad" ? pads : compact;
  const extra = edgeActions.filter((action) => !codes.includes(keys[action]));
  return (
    <div className="edge-key-layout">
      <div
        className={`edge-key-map ${settings.preset}`}
        role="group"
        aria-label={t("Keyboard layout")}
      >
        {codes.map((code, index) => {
          const action = bindingAction(keys, code, settings.home_row_still);
          return code ? (
            <div
              key={code}
              className="edge-keycap"
              data-code={code}
              data-action={action}
            >
              <kbd>{keyName(code)}</kbd>
              {action && <small>{edgeActionLabel(action)}</small>}
            </div>
          ) : (
            <span key={index} aria-hidden="true" />
          );
        })}
      </div>
      {extra.map((action) => (
        <div key={action}>
          <kbd>{keyName(keys[action])}</kbd> {edgeActionLabel(action)}
        </div>
      ))}
      {settings.home_row_still && (
        <p>{t("F and J also request Hold still.")}</p>
      )}
      <p className="hint-block">
        {t(
          "Esc always stops motion. Space is reserved for typing and playback.",
        )}
      </p>
    </div>
  );
}

export function EdgeKeyboardSettings({
  value = defaultEdgeKeyboard,
  onChange,
  disabled = false,
  setup = false,
}: {
  value?: Settings;
  onChange: (value: Settings) => void;
  disabled?: boolean;
  setup?: boolean;
}) {
  const id = useId();
  const [record, setRecord] = useState<EdgeAction | null>(null),
    [error, setError] = useState("");
  const keys = value[value.preset];
  const modifier = useRef("");
  function capture(e: KeyboardEvent<HTMLButtonElement>, action: EdgeAction) {
    if (record !== action || e.key === "Tab" || e.key === "Escape") return;
    e.preventDefault();
    if (e.repeat || e.nativeEvent.isComposing) return;
    const key = edgeBinding(e.nativeEvent);
    if (e.type === "keydown" && isEdgeModifier(e.code)) {
      modifier.current =
        !e.altKey &&
        !e.metaKey &&
        !(e.ctrlKey && e.shiftKey) &&
        !modifier.current
          ? key
          : "";
      return;
    }
    if (e.type === "keyup" && (!modifier.current || modifier.current !== key))
      return;
    modifier.current = "";
    if (!key) {
      setError(
        t(
          "Choose a letter, number, navigation key, or a single Ctrl or Shift key.",
        ),
      );
      return;
    }
    const taken = bindingAction(keys, key, value.home_row_still);
    if (taken && taken !== action) {
      setError(t("That key is already assigned."));
      return;
    }
    onChange({ ...value, [value.preset]: { ...keys, [action]: key } });
    setRecord(null);
    setError("");
  }
  return (
    <section
      className={
        setup ? "setup-section edge-key-settings" : "group edge-key-settings"
      }
      aria-labelledby={id}
    >
      {setup ? (
        <h2 id={id}>{t("Desktop keyboard controls")}</h2>
      ) : (
        <h3 className="group-title" id={id}>
          {t("Desktop keyboard controls")}
        </h3>
      )}
      <label className="field">
        <span className="label">{t("Keyboard layout")}</span>
        <select
          value={value.preset}
          disabled={disabled}
          onChange={(e) => {
            setRecord(null);
            setError("");
            onChange({ ...value, preset: e.target.value as EdgePreset });
          }}
        >
          <option value="numpad">{t("Number pad")}</option>
          <option value="compact">{t("Compact keyboard")}</option>
        </select>
      </label>
      <details>
        <summary>{t("Preview key layout")}</summary>
        <KeyboardDiagram settings={value} />
      </details>
      {setup ? (
        <p className="hint-block">
          {t("You can change individual keys later in Settings.")}
        </p>
      ) : (
        <>
          <p className="hint-block">
            {t(
              "Focus Session keys beside the Edge controls to use shortcuts. Tap a modifier on its own. Holding a key makes one adjustment.",
            )}
          </p>
          <details
            onToggle={(e) => {
              if (!e.currentTarget.open) setRecord(null);
            }}
          >
            <summary>{t("Customize shortcuts")}</summary>
            {edgeActions.map((action) => (
              <div className="edge-binding-row" key={action}>
                <span>{edgeActionLabel(action)}</span>
                <button
                  type="button"
                  className="btn btn-secondary"
                  aria-label={t("Change shortcut for {action}", {
                    action: edgeActionLabel(action),
                  })}
                  disabled={disabled}
                  onBlur={() => {
                    modifier.current = "";
                    setRecord(null);
                  }}
                  onClick={() => {
                    modifier.current = "";
                    setRecord(action);
                    setError("");
                  }}
                  onKeyDown={(e) => capture(e, action)}
                  onKeyUp={(e) => {
                    if (record === action && e.key === "Escape")
                      setRecord(null);
                    else capture(e, action);
                  }}
                >
                  {record === action
                    ? t("Press a key…")
                    : keyName(keys[action])}
                </button>
              </div>
            ))}
            <label className="toggle-line">
              <input
                type="checkbox"
                disabled={disabled}
                checked={value.home_row_still}
                onChange={(e) => {
                  const enabled = e.target.checked;
                  if (
                    enabled &&
                    (["numpad", "compact"] as const).some((p) =>
                      edgeActions.some(
                        (a) =>
                          a !== "still" &&
                          ["KeyF", "KeyJ"].includes(value[p][a]),
                      ),
                    )
                  ) {
                    setError(t("That key is already assigned."));
                    return;
                  }
                  setError("");
                  onChange({ ...value, home_row_still: enabled });
                }}
              />
              {t("Use F and J for Hold still")}
            </label>
            <button
              type="button"
              className="btn btn-secondary"
              disabled={disabled}
              onClick={() => {
                setRecord(null);
                setError("");
                onChange({
                  ...value,
                  [value.preset]: defaultEdgeKeyboard[value.preset],
                });
              }}
            >
              {t("Restore layout defaults")}
            </button>
            {error && <p role="alert">{error}</p>}
          </details>
        </>
      )}
    </section>
  );
}
