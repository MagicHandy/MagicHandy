import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { EdgeSessionKeys } from "./EdgeSessionKeys";
import { defaultEdgeKeyboard } from "../util/edge-keyboard";
import { EdgeKeyboardSettings } from "../components/EdgeKeyboardSettings";

describe("Edge keyboard controls", () => {
  it("uses one press per physical keypad key, including navigation codes with Num Lock off", () => {
    const act = vi.fn();
    render(<EdgeSessionKeys onAction={act} />);
    const pad = screen.getByRole("button", { name: "Hotkey mode" });
    expect(pad).toHaveAttribute("aria-pressed","false");
    fireEvent.keyDown(pad, { key: "5", code: "Numpad5" });
    expect(act).not.toHaveBeenCalled();
    fireEvent.click(pad);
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
    fireEvent.blur(pad);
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
    const pad = screen.getByRole("button", { name: "Hotkey mode" });
    fireEvent.click(pad);
    fireEvent.keyDown(pad, {
      code: "ControlRight",
      key: "Control",
      ctrlKey: true,
    });
    fireEvent.keyDown(pad, { code: "KeyC", key: "c", ctrlKey: true });
    fireEvent.keyUp(pad, { code: "KeyC", ctrlKey: true });
    fireEvent.keyUp(pad, { code: "ControlRight" });
    fireEvent.keyDown(pad, { code: "Space", key: " " });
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
    render(<EdgeKeyboardSettings onChange={change} />);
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
  });
});
