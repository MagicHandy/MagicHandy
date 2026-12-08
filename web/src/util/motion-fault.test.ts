import { describe, expect, it } from "vitest";
import { motionFaultTime } from "./motion-fault";

describe("motionFaultTime", () => {
  const at = new Date(2026, 10, 29, 17, 13);

  it("gives only the time for a fault from today", () => {
    const time = motionFaultTime(at.toISOString(), new Date(2026, 10, 29, 23, 59));
    expect(time).toBe(new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" }).format(at));
  });

  // A fault restored after a restart can be from an earlier day.
  it("adds the date for a fault from another day", () => {
    const time = motionFaultTime(at.toISOString(), new Date(2026, 10, 30, 0, 1));
    expect(time).toBe(new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" }).format(at));
    expect(time).not.toBe(motionFaultTime(at.toISOString(), at));
  });

  it("gives nothing for an unreadable time", () => {
    expect(motionFaultTime("not a time")).toBe("");
  });
});
