import {
  act as reactAct,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { EdgeSessionKeys } from "./EdgeSessionKeys";
import { defaultEdgeKeyboard } from "../util/edge-keyboard";
import { EdgeKeyboardSettings } from "../components/EdgeKeyboardSettings";

describe("Edge keyboard controls", () => {
  it("uses one press per physical keypad key, including navigation codes with Num Lock off", () => {
    const act = vi.fn();
    render(<EdgeSessionKeys onAction={act} />);
    expect(
      screen.getByRole("button", { name: "Edge hotkeys active" }),
    ).not.toHaveAttribute("aria-pressed");
    const pad = document.body;
    for (const [code, key] of [
      ["Numpad5", "Clear"],
      ["Numpad4", "ArrowLeft"],
      ["Numpad6", "ArrowRight"],
      ["Numpad2", "ArrowDown"],
      ["NumpadEnter", "Enter"],
      ["Numpad0", "Insert"],
    ]) {
      fireEvent.keyDown(pad, { code, key });
      fireEvent.keyDown(pad, { code, key, repeat: true });
      fireEvent.keyUp(pad, { code, key });
    }
    fireEvent.keyDown(pad, { code: "Space", key: " " });
    fireEvent.keyDown(pad, { code: "Enter", key: "Enter" });
    expect(act.mock.calls.flat()).toEqual([
      "moving",
      "gentler",
      "faster",
      "still",
      "return",
      "stop",
    ]);
    fireEvent.blur(window);
    fireEvent.keyDown(pad, { code: "NumpadEnter", key: "Enter" });
    expect(act).toHaveBeenCalledTimes(6);
  });
  it("uses solitary Right Ctrl on release, reserves Space, and ignores modifier chords", () => {
    const act = vi.fn();
    render(
      <EdgeSessionKeys
        onAction={act}
        settings={{
          ...defaultEdgeKeyboard,
          preset: "compact",
          home_row_still: true,
        }}
      />,
    );
    const pad = document.body;
    fireEvent.keyDown(pad, {
      code: "ControlRight",
      key: "Control",
      ctrlKey: true,
    });
    fireEvent.keyDown(pad, { code: "KeyC", key: "c", ctrlKey: true });
    fireEvent.keyUp(pad, { code: "KeyC", ctrlKey: true });
    fireEvent.keyUp(pad, { code: "ControlRight" });
    fireEvent.keyDown(pad, { code: "Space", key: " " });
    fireEvent.keyUp(pad, { code: "Space", key: " " });
    expect(act).not.toHaveBeenCalled();
    fireEvent.keyDown(pad, {
      code: "ControlRight",
      key: "Control",
      ctrlKey: true,
    });
    expect(act).not.toHaveBeenCalled();
    fireEvent.keyUp(pad, { code: "ControlRight", key: "Control" });
    fireEvent.keyDown(pad, {
      code: "ShiftRight",
      key: "Shift",
      shiftKey: true,
    });
    fireEvent.keyDown(pad, { code: "ArrowUp", key: "ArrowUp", shiftKey: true });
    fireEvent.keyUp(pad, { code: "ArrowUp", shiftKey: true });
    fireEvent.keyUp(pad, { code: "ShiftRight" });
    fireEvent.keyDown(pad, { code: "KeyF", key: "f" });
    fireEvent.keyDown(pad, { code: "KeyJ", key: "j" });
    expect(act.mock.calls.flat()).toEqual(["stop", "return", "still", "still"]);
  });
  it("keeps the map collapsed, previews the selected preset, and records a shifted key only once", () => {
    const change = vi.fn();
    const motion = vi.fn();
    render(
      <>
        <EdgeSessionKeys onAction={motion} />
        <EdgeKeyboardSettings onChange={change} />
      </>,
    );
    expect(
      screen.getByText("Preview key layout").closest("details"),
    ).not.toHaveAttribute("open");
    expect(screen.getByRole("combobox")).toHaveValue("numpad");
    fireEvent.change(screen.getByRole("combobox"), {
      target: { value: "compact" },
    });
    expect(change.mock.lastCall?.[0].preset).toBe("compact");
    fireEvent.click(screen.getByText("Customize shortcuts"));
    const binding = screen.getByRole("button", {
      name: "Change shortcut for Return",
    });
    fireEvent.click(binding);
    fireEvent.keyDown(binding, {
      code: "ShiftRight",
      key: "Shift",
      shiftKey: true,
    });
    expect(change).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(binding, { code: "KeyR", key: "R", shiftKey: true });
    fireEvent.keyUp(binding, { code: "ShiftRight", key: "Shift" });
    expect(change.mock.lastCall?.[0].numpad.return).toBe("Shift+KeyR");
    expect(motion).not.toHaveBeenCalled();
  });

  it("suspends for typing and automatically returns on the hands-free control", () => {
    const action = vi.fn();
    render(
      <>
        <EdgeSessionKeys onAction={action} />
        <textarea aria-label="Message" />
        <button>Hands-free listening</button>
      </>,
    );
    const text = screen.getByRole("textbox");
    reactAct(() => text.focus());
    expect(screen.getByRole("button", { name: "Hotkey mode" })).not.toHaveAttribute("data-active");
    fireEvent.keyDown(text, { code: "Numpad5", key: "5" });
    fireEvent.keyDown(document, { code: "Numpad0", key: "0" });
    expect(action).not.toHaveBeenCalled();
    const mic = screen.getByRole("button", { name: "Hands-free listening" });
    reactAct(() => mic.focus());
    expect(
      screen.getByRole("button", { name: "Edge hotkeys active" }),
    ).toBeInTheDocument();
    fireEvent.keyDown(mic, { code: "Numpad2", key: "2" });
    expect(action.mock.calls.flat()).toEqual(["still"]);
  });

  it("preserves native arrows on selectors, radios and sliders with Num Lock off", () => {
    const action = vi.fn();
    const view = render(
      <>
        <EdgeSessionKeys onAction={action} />
        <select aria-label="Language"><option>English</option></select>
        <input type="radio" aria-label="Nearby device" />
        <input type="range" aria-label="Volume" />
      </>,
    );
    for (const role of ["combobox", "radio", "slider"] as const) {
      const widget = screen.getByRole(role);
      reactAct(() => widget.focus());
      expect(fireEvent.keyDown(widget, { code: "Numpad2", key: "ArrowDown" })).toBe(true);
    }
    expect(action).not.toHaveBeenCalled();
    view.rerender(
      <>
        <EdgeSessionKeys settings={{ ...defaultEdgeKeyboard, preset: "compact" }} onAction={action} />
        <input type="radio" aria-label="Nearby device" />
      </>,
    );
    const radio = screen.getByRole("radio");
    expect(fireEvent.keyDown(radio, { code: "ArrowDown", key: "ArrowDown" })).toBe(true);
    expect(action).not.toHaveBeenCalled();
  });

  it("leaves keypad Enter to a focused Emergency Stop button", () => {
    const action = vi.fn();
    render(<><EdgeSessionKeys onAction={action}/><button className="stop-button">Emergency stop</button></>);
    const stop=screen.getByRole("button",{name:"Emergency stop"});
    reactAct(()=>stop.focus());
    expect(fireEvent.keyDown(stop,{key:"Enter",code:"NumpadEnter"})).toBe(true);
    expect(action).not.toHaveBeenCalled();
  });

  it("leaves form activation and unavailable shortcuts to the browser", () => {
    const action = vi.fn();
    render(<><EdgeSessionKeys onAction={action} canRun={(a) => a !== "gentler"} /><button>Save settings</button></>);
    const save = screen.getByRole("button", { name: "Save settings" });
    expect(fireEvent.keyDown(save, { code: "NumpadEnter", key: "Enter" })).toBe(true);
    expect(fireEvent.keyDown(document.body, { code: "Numpad4", key: "ArrowLeft" })).toBe(true);
    expect(fireEvent.keyDown(document.body, { code: "Numpad4", key: "ArrowLeft", repeat: true })).toBe(true);
    expect(action).not.toHaveBeenCalled();
    expect(fireEvent.keyDown(document.body, { code: "NumpadEnter", key: "Enter" })).toBe(false);
    expect(action).toHaveBeenCalledWith("return");
  });

  it("keeps blocked keypad Enter from activating a different Edge button or muting hands-free", () => {
    const action = vi.fn();
    render(<><EdgeSessionKeys onAction={action} canRun={() => false} />
      <div className="edge-control"><button>Faster</button></div>
      <button className="voice-mic-button" data-active="true">Hands-free</button></>);
    for (const name of ["Faster", "Hands-free"]) {
      const button = screen.getByRole("button", { name });
      reactAct(() => button.focus());
      expect(fireEvent.keyDown(button, { code: "NumpadEnter", key: "Enter" })).toBe(false);
      expect(fireEvent.keyDown(button, { code: "NumpadEnter", key: "Enter", repeat: true })).toBe(false);
      fireEvent.keyUp(button, { code: "NumpadEnter", key: "Enter" });
    }
    expect(action).not.toHaveBeenCalled();
  });

  it("treats a Ctrl click or scroll as a chord", () => {
    const action = vi.fn();
    render(<EdgeSessionKeys settings={{ ...defaultEdgeKeyboard, preset: "compact" }} onAction={action} />);
    for (const gesture of [fireEvent.pointerDown, fireEvent.wheel]) {
      fireEvent.keyDown(document.body, { code: "ControlRight", key: "Control", ctrlKey: true });
      gesture(document.body, { ctrlKey: true });
      fireEvent.keyUp(document.body, { code: "ControlRight", key: "Control" });
    }
    fireEvent.keyDown(document.body, { code: "KeyC", key: "c" });
    fireEvent.keyDown(document.body, { code: "ControlRight", key: "Control", ctrlKey: true });
    fireEvent.keyUp(document.body, { code: "ControlRight", key: "Control" });
    fireEvent.keyUp(document.body, { code: "KeyC", key: "c" });
    expect(action).not.toHaveBeenCalled();
  });

  it("keeps Return in the current run of keypad controls until focus or pointer navigation", () => {
    const action = vi.fn();
    let canReturn = true;
    render(<><EdgeSessionKeys onAction={action} canRun={(key) => key !== "return" || canReturn} /><button>Start Autopilot</button></>);
    const other = screen.getByRole("button", { name: "Start Autopilot" });
    reactAct(() => other.focus());
    expect(fireEvent.keyDown(other, { code: "NumpadEnter", key: "Enter" })).toBe(true);
    fireEvent.keyDown(other, { code: "Numpad2", key: "ArrowDown" });
    fireEvent.keyUp(other, { code: "Numpad2", key: "ArrowDown" });
    fireEvent.wheel(other);
    fireEvent.keyDown(other, { code: "KeyQ", key: "q" });
    fireEvent.keyUp(other, { code: "KeyQ", key: "q" });
    fireEvent.blur(window);
    fireEvent.focus(window);
    expect(fireEvent.keyDown(other, { code: "NumpadEnter", key: "Enter" })).toBe(false);
    fireEvent.keyUp(other, { code: "NumpadEnter", key: "Enter" });
    canReturn = false;
    // The hold is over. A second tap or repeat must not start Autopilot.
    expect(fireEvent.keyDown(other, { code: "NumpadEnter", key: "Enter" })).toBe(false);
    expect(fireEvent.keyDown(other, { code: "NumpadEnter", key: "Enter", repeat: true })).toBe(false);
    fireEvent.keyUp(other, { code: "NumpadEnter", key: "Enter" });
    expect(action.mock.calls.flat()).toEqual(["still", "return"]);
    fireEvent.pointerDown(other);
    expect(fireEvent.keyDown(other, { code: "NumpadEnter", key: "Enter" })).toBe(true);
    fireEvent.keyDown(other, { code: "Numpad2", key: "ArrowDown" });
    fireEvent.keyUp(other, { code: "Numpad2", key: "ArrowDown" });
    reactAct(() => screen.getByRole("button", { name: "Edge hotkeys active" }).focus());
    reactAct(() => other.focus());
    expect(fireEvent.keyDown(other, { code: "NumpadEnter", key: "Enter" })).toBe(true);
  });
});
