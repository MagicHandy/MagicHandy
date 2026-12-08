import { render, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import type { VoiceModuleUpdate } from "../api/types";
import { setLocaleForTest } from "../i18n";
import english from "../i18n/locales/en.json";
import { NotificationCenter } from "./NotificationCenter";

const app = vi.hoisted(() => ({
  mode: "automatic",
  push: vi.fn(),
  voiceEnabled: false,
  workers: undefined as Record<string, { state: string; started_at?: string }> | undefined,
  ttsUpdate: undefined as VoiceModuleUpdate | undefined,
  motion: null as unknown,
}));

vi.mock("../api/client", () => ({
  api: { updateStatus: vi.fn() },
}));

vi.mock("../state/app-state", () => ({
  useAppState: () => ({
    backendOnline: true,
    startupError: "",
    state: {
      version: "1.0.0",
      settings: {
        ui: { setup_completed: true, update_check_mode: app.mode },
        voice: { enabled: app.voiceEnabled },
      },
      voice: { workers: app.workers, modules: { tts: { update: app.ttsUpdate } } },
    },
  }),
  useMotionState: () => app.motion,
  useNotifications: () => ({
    items: [],
    unreadCount: 0,
    push: app.push,
    markRead: vi.fn(),
    markAllRead: vi.fn(),
    clear: vi.fn(),
  }),
}));

const updateStatus = vi.mocked(api.updateStatus);

describe("NotificationCenter release checks", () => {
  beforeEach(() => {
    setLocaleForTest("en", english);
    app.mode = "automatic";
    app.voiceEnabled = false;
    app.workers = undefined;
    app.ttsUpdate = undefined;
    app.motion = null;
    app.push.mockReset();
    updateStatus.mockReset();
    updateStatus.mockResolvedValue({ state: "current", current_version: "1.0.0" });
  });

  it("records one actionable notification for an available stable release", async () => {
    updateStatus.mockResolvedValue({
      state: "available",
      current_version: "1.0.0",
      latest: { version: "1.1.0", tag: "v1.1.0", url: "https://github.com/MagicHandy/MagicHandy/releases/tag/v1.1.0" },
    });
    render(<NotificationCenter open={false} onOpenChange={vi.fn()} />);

    await waitFor(() => expect(app.push).toHaveBeenCalledWith(expect.objectContaining({
      title: "New MagicHandy release",
      href: "#/settings/general",
      sourceKey: "update-available:v1.1.0",
    })));
  });

  it("does not contact GitHub when checks are manual only", () => {
    app.mode = "manual";
    render(<NotificationCenter open={false} onOpenChange={vi.fn()} />);

    expect(updateStatus).not.toHaveBeenCalled();
  });

  it("offers a managed TTS update even with voice off and release checks manual", async () => {
    app.mode = "manual";
    app.ttsUpdate = { available: true, supported: true, id: "bundle-fingerprint", module: "chatterbox" };
    render(<NotificationCenter open={false} onOpenChange={vi.fn()} />);
    await waitFor(() => expect(app.push).toHaveBeenCalledWith(expect.objectContaining({
      title: "TTS module update available", category: "voice", href: "#/settings/voice",
      sourceKey: "tts-module-update:bundle-fingerprint",
    })));
    expect(updateStatus).not.toHaveBeenCalled();
  });

  it("records a voice worker crash without treating startup loading as history", async () => {
    app.voiceEnabled = true;
    app.workers = {
      tts: { state: "crashed", started_at: "2026-08-02T12:00:00Z" },
      asr: { state: "starting", started_at: "2026-08-02T12:00:01Z" },
    };

    render(<NotificationCenter open={false} onOpenChange={vi.fn()} />);

    await waitFor(() => expect(app.push).toHaveBeenCalledWith(expect.objectContaining({
      title: "Voice worker crashed",
      category: "voice",
      href: "#/settings/voice",
      sourceKey: "voice-worker-crashed:tts:2026-08-02T12:00:00Z",
    })));
    expect(app.push).not.toHaveBeenCalledWith(expect.objectContaining({
      sourceKey: expect.stringContaining("asr"),
    }));
  });
});

describe("NotificationCenter motion faults", () => {
  beforeEach(() => {
    setLocaleForTest("en", english);
    app.mode = "manual";
    app.motion = null;
    app.push.mockReset();
    updateStatus.mockReset();
    updateStatus.mockResolvedValue({ state: "current", current_version: "1.0.0" });
  });

  it("records each run the engine ended on its own once, keyed by when it happened", () => {
    app.motion = { available: true, fault: { id: 1, kind: "device_paused", at: "2026-11-29T03:57:21Z", run_ms: 5000, active: true } };
    const view = render(<NotificationCenter open={false} onOpenChange={vi.fn()} />);
    const faults = () => app.push.mock.calls.map(([draft]) => draft).filter((draft) => draft.sourceKey?.startsWith("motion-fault:"));
    expect(faults()).toEqual([expect.objectContaining({
      title: "Motion stopped on its own",
      detail: "The device paused playback itself, for example from its button or another app.",
      category: "system",
      tone: "warning",
      sourceKey: "motion-fault:2026-11-29T03:57:21Z",
      // A restored fault keeps its own time rather than the reopen time.
      createdAt: "2026-11-29T03:57:21Z",
    })]);

    // Settling the same fault is not a new one.
    app.motion = { available: true, fault: { id: 1, kind: "device_paused", at: "2026-11-29T03:57:21Z", run_ms: 5000, active: false } };
    view.rerender(<NotificationCenter open={false} onOpenChange={vi.fn()} />);
    expect(faults()).toHaveLength(1);
  });
});
