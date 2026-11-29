import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { act } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";
import { streamChat } from "./api/client";
import type {
  BluetoothBridgeSnapshot,
  ConnectionCheckResult,
  IntifaceTransportSnapshot,
  LLMModelManagerSnapshot,
  ManagedLLMDuplicateSnapshot,
  MediaSummary,
  SetupJob,
  TransportDiagnostics,
} from "./api/types";
import { AppStateProvider, ToastProvider } from "./state/app-state";
import { AuthProvider } from "./state/auth";

// These tests guard the safety-critical UI invariants from
// docs/decisions/0009-react-frontend.md and docs/ui-design.md.

const baseState = {
  version: "test",
  commit: "abc",
  uptime_seconds: 1,
  stop_sequence: 7,
  settings: {
    version: 1,
    server: { port: 49717 },
    ui: { locale: "en", theme: "steel-azure", setup_completed: true, update_check_mode: "automatic" },
    device: { hsp_dispatch_owner: "cloud_rest", intiface_server_address: "ws://127.0.0.1:12345", firmware_api_requirement: "firmware_v4_api_v3_required", api_application_id_source: "bundled_app_id", connection_key_set: false },
    motion: { speed_min_percent: 20, speed_max_percent: 80, stroke_min_percent: 0, stroke_max_percent: 100, reverse_direction: false, apply_video_speed_limit: false, style: "balanced", handy_model: "handy_original" },
    llm: { provider: "llama_cpp", llama_cpp_mode: "managed", llama_cpp_base_url: "", llama_cpp_context_size: 32768, ollama_base_url: "", model: "", prompt_set: "default", request_timeout_ms: 120000, max_output_tokens: 256, reasoning_mode: "off" },
    voice: { enabled: false, tts_provider: "none", asr_provider: "none", tts_worker_path: "", tts_worker_args: [], asr_worker_path: "", asr_worker_args: [], parakeet_source: "app_managed", input_mode: "hands_free", input_sensitivity: 55, input_silence_ms: 900, input_noise_suppression: true, speak_replies: false, tts_auto_launch: false, tts_base_url: "http://127.0.0.1:8991", tts_model: "Qwen/Qwen3-TTS-12Hz-0.6B-Base", tts_voice: "default", tts_response_format: "wav", tts_health_path: "/health", tts_module_root: "", tts_server_port: 8991, tts_reference_wav: "", tts_reference_text: "", tts_language: "Auto", tts_device: "auto", tts_seed: 1337, tts_seed_mode: "fixed", tts_tone_preset: "natural", tts_tone_prompt: "", elevenlabs_key_set: false, openai_tts_key_set: false },
    chat: { startup_behavior: "previous", keep_unsaved_on_exit: false },
    diagnostics: { verbosity: "normal" },
    options: {
      hsp_dispatch_owners: ["cloud_rest", "browser_bluetooth", "intiface"],
      api_application_id_sources: ["bundled", "developer_override"],
      diagnostics_verbosities: ["normal", "debug", "trace"],
      llm_providers: ["llama_cpp", "ollama"],
      llama_cpp_modes: ["managed", "external"],
      llama_cpp_context_sizes: [16384, 32768, 65536, 131072],
      local_model_capabilities: [{ level: "simple", minimum_context: 16384, minimum_output: 64 }, { level: "intermediate", minimum_context: 32768, minimum_output: 512 }, { level: "advanced", minimum_context: 65536, minimum_output: 1024 }],
      llm_reasoning_modes: ["off", "auto"],
      llm_max_output_tokens: [128, 256, 512, 1024],
      prompt_sets: ["default"],
      tts_providers: ["none", "elevenlabs", "faster_qwen3_tts", "chatterbox_tts", "openai_compatible", "custom"],
      asr_providers: ["none", "parakeet_managed", "openai_compatible", "custom"],
      parakeet_sources: ["app_managed", "custom_local"],
      tts_devices: ["auto", "cuda", "cpu"],
      chat_startup_behaviors: ["previous", "new"],
      themes: ["steel-azure", "midnight-gold"],
    },
  },
  controller: { active: true, read_only: false },
  motion: { available: true },
  modes: {},
  memory: { enabled: true, memories: [] },
  chat: { available: true, latest_seq: 0, active_session_id: "chat-test" },
};

const libraryFixture = {
  patterns: [
    { id: "stroke", name: "Stroke", description: "Even full-span reversals.", origin: "builtin", kind: "routine", enabled: true, weight: 1, cycle_ms: 6600, points: [{ time_ms: 0, position_percent: 0 }, { time_ms: 3300, position_percent: 100 }, { time_ms: 6600, position_percent: 0 }], preview_samples: [{ time_ms: 0, position_percent: 0 }, { time_ms: 1650, position_percent: 50 }, { time_ms: 3300, position_percent: 100 }, { time_ms: 6600, position_percent: 0 }], tags: ["steady"], created_at: "now", updated_at: "now" },
    { id: "pulse", name: "Pulse", description: "Alternating peaks.", origin: "builtin", kind: "routine", enabled: false, weight: 0.8, cycle_ms: 6600, points: [{ time_ms: 0, position_percent: 15 }, { time_ms: 3300, position_percent: 100 }, { time_ms: 6600, position_percent: 15 }], preview_samples: [{ time_ms: 0, position_percent: 15 }, { time_ms: 3300, position_percent: 100 }, { time_ms: 6600, position_percent: 15 }], tags: ["rhythmic"], created_at: "now", updated_at: "now" },
  ],
  programs: [
    { id: "program-demo", name: "Demo program", origin: "imported", duration_ms: 10000, points: [{ time_ms: 0, position_percent: 0 }, { time_ms: 10000, position_percent: 100 }], preview_samples: [{ time_ms: 0, position_percent: 0 }, { time_ms: 5000, position_percent: 50 }, { time_ms: 10000, position_percent: 100 }], created_at: "now", updated_at: "now" },
  ],
  feedback: [],
  auto_disable: false,
};

const modelManagerFixture: LLMModelManagerSnapshot = {
  models: [
    {
      id: "managed-model-a1b2c3",
      display_name: "Managed model",
      provider: "llama_cpp",
      source: "ollama",
      source_name: "fixture:latest",
      format: "gguf",
      family: "llama",
      parameter_size: "3B",
      quantization: "Q4_K_M",
      size_bytes: 2_147_483_648,
      sha256: "a".repeat(64),
      model_path: "C:\\MagicHandy\\models\\managed-model-a1b2c3\\model.gguf",
      imported_at: "now",
      updated_at: "now",
      state: "ready",
    },
  ],
  imports: [],
  store_path: "C:\\MagicHandy\\models",
  suggested_ollama_path: "C:\\Users\\Test User\\.ollama\\models",
  runtime: {
    state: "ready",
    installed: true,
    current: true,
    build_supported: true,
    supported_backends: ["auto", "cpu", "cuda"],
    expected_version: "b11533",
    version: "b11533",
    commit: "c749cb041706647f460bb918cccc9d91995205ab",
    backend: "cpu",
    source: "built_from_source",
    built_at: "2026-07-11T00:00:00Z",
    message: "Managed llama.cpp b11533 (cpu) is installed.",
  },
};

const ollamaScanFixture = {
  path: "D:\\Ollama\\models",
  candidates: [
    {
      id: "ollama-candidate-1",
      name: "qwen-test:latest",
      format: "gguf",
      family: "qwen",
      parameter_size: "7B",
      quantization: "Q4_K_M",
      size_bytes: 4_294_967_296,
      digest: `sha256:${"b".repeat(64)}`,
      license: "Apache 2.0",
      importable: true,
    },
  ],
};

function jsonRes(data: unknown) {
  return { ok: true, status: 200, text: async () => JSON.stringify(data) } as Response;
}

type TestState = typeof baseState & {
  bluetooth_bridge?: BluetoothBridgeSnapshot;
  cloud_transport?: TransportDiagnostics;
  intiface_transport?: IntifaceTransportSnapshot;
  media?: MediaSummary;
};

interface InstallFetchOptions {
  state?: TestState;
  memory?: unknown;
  fail?: boolean;
  stopError?: string;
  stopStatus?: number;
  stateGate?: Promise<void>;
  connectionCheckGate?: Promise<void>;
  connectionCheckResult?: ConnectionCheckResult;
  intifaceConnectError?: string;
  chatLog?: unknown[];
  voiceStatus?: unknown;
  llmDuplicates?: ManagedLLMDuplicateSnapshot;
  library?: typeof libraryFixture;
  modelManager?: LLMModelManagerSnapshot;
  pickedPath?: string;
  setupInstallation?: SetupJob;
}

function installFetch(opts: InstallFetchOptions = {}) {
  const state = JSON.parse(JSON.stringify(opts.state ?? baseState)) as TestState;
  const chatLog = opts.chatLog ?? [];
  let intiface: IntifaceTransportSnapshot = state.intiface_transport ?? {
    dispatch_owner: "intiface",
    address: state.settings.device.intiface_server_address,
    status: { connected: false, scanning: false, playback_state: "idle", max_ping_time_ms: 0, queue_depth: 0, devices: [] },
    diagnostics: {},
  };
  const fn = vi.fn(async (input: RequestInfo | URL, _init?: RequestInit) => {
    const u = String(input);
    if (u.includes("/api/auth/status")) return jsonRes({
      initialized: false,
      authentication_required: false,
      authenticated: false,
      bootstrap_available: true,
      ui_locale: "en",
      account: null,
      control_identities: null,
    });
    if (opts.fail) throw new Error("offline");
    if (u.includes("/api/motion/stop")) {
      const status = opts.stopStatus ?? 200;
      return {
        ok: status >= 200 && status < 300,
        status,
        text: async () => JSON.stringify(opts.stopError ? { error: opts.stopError } : {}),
      } as Response;
    }
    if (u.includes("/api/transport/cloud/connect")) {
      await opts.connectionCheckGate;
      const check = opts.connectionCheckResult ?? { ok: true, status: "http_200", hsp_available: true, playback_state: "idle", latency_ms: 42 };
      state.cloud_transport = { connected: check.ok };
      return jsonRes(check);
    }
    if (u.includes("/api/transport/cloud/disconnect")) {
      state.cloud_transport = { connected: false, playback_state: "stopped" };
      return jsonRes({ released: true, stopped: true, diagnostics: state.cloud_transport });
    }
    if (u.includes("/api/transport/cloud/check")) {
      await opts.connectionCheckGate;
      const check = opts.connectionCheckResult ?? { ok: true, status: "http_200", hsp_available: true, playback_state: "idle", latency_ms: 42 };
      state.cloud_transport = { connected: check.ok };
      return jsonRes(check);
    }
    if (u.includes("/api/transport/intiface")) {
      if (u.endsWith("/connect") && opts.intifaceConnectError) throw new Error(opts.intifaceConnectError);
      if (u.endsWith("/connect")) intiface = { ...intiface, status: { ...intiface.status, connected: true, max_ping_time_ms: 500, devices: [{ device_index: 7, device_name: "Test Linear", linear_actuators: [{ index: 0, feature_descriptor: "Position" }] }] } };
      if (u.endsWith("/disconnect")) intiface = { ...intiface, status: { ...intiface.status, connected: false, devices: [] } };
      if (u.endsWith("/scan")) intiface = { ...intiface, status: { ...intiface.status, scanning: _init?.method !== "DELETE" } };
      if (u.endsWith("/select")) intiface = { ...intiface, status: { ...intiface.status, selected_device_index: 7, selected_actuator_index: 0 } };
      return jsonRes(intiface);
    }
    if (u.includes("/api/transport/bluetooth/status")) return jsonRes({ status: "success", dispatch_owner: state.settings.device.hsp_dispatch_owner, bluetooth: state.bluetooth_bridge ?? {} });
    if (u.includes("/api/chat/sessions")) return jsonRes({
      active_session_id: "chat-test",
      sessions: [{ id: "chat-test", title: "New chat", saved: false, active: true, message_count: chatLog.length, latest_seq: chatLog.length, created_at: "now", updated_at: "now" }],
    });
    if (u.includes("/api/chat/messages")) return jsonRes({ messages: chatLog, latest_seq: chatLog.length, cursor: 0, session_id: "chat-test" });
    if (u.includes("/api/chat/cursor")) return jsonRes({ cursor: chatLog.length, session_id: "chat-test" });
    if (u.includes("/api/voice/status")) return jsonRes(opts.voiceStatus ?? {});
    if (u.includes("/api/setup/parakeet/install")) return jsonRes({ installation: {
      id: "parakeet-repair", kind: "parakeet", module: "parakeet", device: "cpu", status: "queued",
      message: "Parakeet installation queued.", started_at: "now", updated_at: "now",
    } });
    if (u.includes("/api/setup/install") && _init?.method === "DELETE") return jsonRes({ installation: opts.setupInstallation });
    if (u.endsWith("/api/setup")) return jsonRes({ installation: opts.setupInstallation });
    if (u.includes("/api/host/path-picker")) return jsonRes({ path: opts.pickedPath ?? "C:\\selected\\file.exe", canceled: false });
    if (u.includes("/api/library")) return jsonRes({ library: opts.library ?? libraryFixture });
    if (u.includes("/api/llm/ollama/scan")) return jsonRes(ollamaScanFixture);
    if (u.includes("/api/llm/ollama/models")) return jsonRes({ available: true, models: [{ name: "qwen-test:latest", size_bytes: 4_294_967_296, format: "gguf", family: "qwen", parameter_size: "7B", quantization: "Q4_K_M" }] });
    if (u.includes("/api/llm/imports/ollama")) return jsonRes({ import: { id: "import-1", source: "ollama", display_name: "qwen-test:latest", status: "copying", bytes_copied: 1024, total_bytes: 4_294_967_296, started_at: "now", updated_at: "now" } });
    if (u.includes("/api/llm/runtime/build")) return jsonRes({ build: { id: "runtime-build-1", backend: "auto", status: "queued", message: "Queued managed llama.cpp installation.", started_at: "now", updated_at: "now" } });
    if (u.includes("/api/llm/duplicates/terminate")) return jsonRes({ managed: true, runner_name: "llama-server.exe", processes: [] });
    if (u.includes("/api/llm/duplicates")) return jsonRes(opts.llmDuplicates ?? { managed: true, runner_name: "llama-server.exe", processes: [] });
    if (u.includes("/api/llm/models")) return jsonRes(opts.modelManager ?? modelManagerFixture);
    if (u.includes("/api/llm/status")) return jsonRes({ provider: state.settings.llm.provider, base_url: "http://127.0.0.1:8080", model: state.settings.llm.model, available: false, managed: state.settings.llm.llama_cpp_mode === "managed", loaded: false, models: state.settings.llm.llama_cpp_mode === "external" ? ["server-model-a", "server-model-b"] : undefined, message: `llama.cpp runner is not loaded${state.settings.llm.model ? ` (saved model: ${state.settings.llm.model})` : ""}` });
    if (u.includes("/api/diagnostics/prompt-composition")) return jsonRes({
      provider: state.settings.llm.provider,
      model: state.settings.llm.model,
      prompt_set: state.settings.llm.prompt_set,
      persona_id: "",
      persona_name: "",
      lore: { mode: "off", considered: 0, selected: 0, characters: 0, entry_ids: [] },
      composition: {
        prompt: "Fixture system prompt.",
        characters: 22,
        bytes: 22,
        sections: [{ id: "behavior", title: "Behavior profile", text: "Fixture system prompt.", characters: 22, bytes: 22 }],
      },
    });
    if (u.includes("/api/settings")) {
      if (_init?.method === "PATCH" && _init.body) {
        const { changes } = JSON.parse(String(_init.body));
        if (changes.llm) state.settings.llm = { ...state.settings.llm, ...changes.llm };
        if (changes.voice) state.settings.voice = { ...state.settings.voice, ...changes.voice };
      }
      if (_init?.method === "PUT" && _init.body) {
        const update = JSON.parse(String(_init.body)) as { connection_key?: string; llm?: typeof state.settings.llm };
        if (u.endsWith("/device/connection-key") && update.connection_key) state.settings.device.connection_key_set = true;
        if (update.llm) state.settings.llm = { ...state.settings.llm, ...update.llm };
      }
      return jsonRes({ settings: state.settings });
    }
    if (u.includes("/api/memory")) return jsonRes(opts.memory ?? baseState.memory);
    if (u.includes("/api/prompt-sets")) return jsonRes({ sets: [] });
    if (u.includes("/api/state")) {
      await opts.stateGate;
      // The state snapshot carries the live Intiface session, as the core's does.
      return jsonRes(state.intiface_transport || intiface.status.connected ? { ...state, intiface_transport: intiface } : state);
    }
    return jsonRes({});
  });
  vi.stubGlobal("fetch", fn);
  return fn;
}

class FakeEventSource {
  onerror: ((e: unknown) => void) | null = null;
  addEventListener() {}
  close() {}
}

function go(hash: string) {
  act(() => {
    window.location.hash = hash;
    window.dispatchEvent(new Event("hashchange"));
  });
}

function renderApp() {
  return render(
    <AuthProvider>
      <AppStateProvider>
        <ToastProvider>
          <App />
        </ToastProvider>
      </AppStateProvider>
    </AuthProvider>,
  );
}

beforeEach(() => {
  vi.stubGlobal("EventSource", FakeEventSource);
  window.sessionStorage.clear();
  window.location.hash = "#/chat";
  delete document.documentElement.dataset.theme;
});

describe("app shell safety invariants", () => {
  it("keeps Stop mounted outside the status bar on every route", async () => {
    installFetch();
    renderApp();
    const stop = await screen.findByRole("button", { name: /emergency stop/i });
    await screen.findByText("No messages yet");
    const status = screen.getByRole("region", { name: /status/i });
    expect(status).not.toContainElement(stop);
    for (const hash of ["#/modes", "#/library", "#/videos", "#/settings", "#/chat"]) {
      go(hash);
      expect(screen.getByRole("button", { name: /emergency stop/i })).toBeInTheDocument();
      if (hash === "#/chat") await screen.findByText("No messages yet");
    }
  });

  it("applies the backend theme snapshot to the whole document", async () => {
    installFetch({
      state: {
        ...baseState,
        settings: {
          ...baseState.settings,
          ui: { locale: "en", theme: "midnight-gold", setup_completed: true, update_check_mode: "automatic" },
        },
      },
    });
    renderApp();

    await screen.findByRole("button", { name: /emergency stop/i });
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "midnight-gold"));
    // The tab icon is repainted with the palette, and the rail shows the mark.
    expect(document.querySelector('link[rel="icon"]')?.getAttribute("href")).toMatch(/^data:image\/svg\+xml,/);
    expect(document.querySelector(".nav-brand-mark svg.brand-mark")).toBeInTheDocument();
  });

  it("asks before terminating an exact-path duplicate managed model process", async () => {
    const fetch = installFetch({
      llmDuplicates: {
        managed: true,
        runner_name: "llama-server.exe",
        processes: [{ pid: 55620, executable: "llama-server.exe" }],
      },
    });
    renderApp();

    const dialog = await screen.findByRole("dialog", { name: "Another model process is running" });
    expect(within(dialog).getByText(/PID 55620/)).toBeInTheDocument();
    expect(within(dialog).getByText(/will not launch another copy/i)).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Terminate duplicate" }));

    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Another model process is running" })).toBeNull());
    const terminateCall = fetch.mock.calls.find(([url]) => String(url).includes("/api/llm/duplicates/terminate"));
    expect(terminateCall?.[1]).toEqual(expect.objectContaining({
      method: "POST",
      body: JSON.stringify({ pids: [55620] }),
    }));
  });

  it("leaves a duplicate model process running when the recovery dialog is dismissed", async () => {
    const fetch = installFetch({
      llmDuplicates: {
        managed: true,
        runner_name: "llama-server.exe",
        processes: [{ pid: 55620, executable: "llama-server.exe" }],
      },
    });
    renderApp();

    const dialog = await screen.findByRole("dialog", { name: "Another model process is running" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Leave running" }));

    expect(screen.queryByRole("dialog", { name: "Another model process is running" })).toBeNull();
    expect(fetch.mock.calls.some(([url]) => String(url).includes("/api/llm/duplicates/terminate"))).toBe(false);
  });

  it("keeps only shell disclosures in the compact top bar", async () => {
    installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    const status = screen.getByRole("region", { name: /status/i });
    expect(within(status).queryByRole("slider")).toBeNull();
    expect(within(status).getAllByRole("button")).toHaveLength(2);
    expect(within(status).getByRole("button", { name: /^notifications/i })).toBeInTheDocument();
    expect(within(status).getByRole("button", { name: /open the device panel/i })).toBeInTheDocument();
  });

  it("shows a running startup scan as live activity without duplicating it in history", async () => {
    installFetch({
      state: {
        ...baseState,
        media: {
          available: true,
          scan: {
            running: true,
            trigger: "startup",
            cancellable: true,
            cancelled: false,
            started_at: "2026-07-28T12:00:00Z",
            files_visited: 42,
            videos_found: 11,
            summary: { locations: 1, added: 0, updated: 0, missing: 0, removed: 0, skipped: 0, issues: [] },
          },
        },
      },
    });
    renderApp();

    const trigger = await screen.findByRole("button", { name: /notifications, activity in progress/i });
    fireEvent.click(trigger);

    const panel = screen.getByRole("region", { name: "Notifications" });
    expect(within(panel).getByText("Startup library scan")).toBeInTheDocument();
    expect(within(panel).getByText("42 files checked · 11 videos found")).toBeInTheDocument();
    expect(within(panel).getByText("No recent notifications.")).toBeInTheDocument();
    const clearHistory = within(panel).getByRole("button", { name: "Clear notification history" });
    expect(clearHistory.querySelector('path[d="M5 7h14"]')).toBeInTheDocument();
  });

  it("keeps device status and the live limits in one floating panel on every route", async () => {
    installFetch();
    renderApp();
    const trigger = await screen.findByRole("button", { name: /devices\. the handy needs setup/i });
    for (const hash of ["#/modes", "#/library", "#/videos", "#/settings", "#/chat"]) {
      go(hash);
      expect(screen.getByRole("button", { name: /devices\. the handy needs setup/i })).toBeInTheDocument();
    }
    fireEvent.click(trigger);
    const close = screen.getByRole("button", { name: /^close the device panel$/i });
    await waitFor(() => expect(close).toHaveFocus());
    fireEvent.click(close);
    await waitFor(() => expect(trigger).toHaveFocus());
    fireEvent.click(trigger);
    const panel = screen.getByRole("region", { name: "Devices" });
    for (const name of [/speed min/i, /speed max/i, /stroke min/i, /stroke max/i]) {
      expect(within(panel).getByRole("slider", { name })).toBeInTheDocument();
    }
    // Forms and calibration live on the Handy's page; the panel links there.
    expect(within(panel).queryByRole("switch", { name: /reverse direction/i })).toBeNull();
    expect(within(panel).queryByRole("radiogroup", { name: /handy model/i })).toBeNull();
    expect(within(panel).queryByLabelText(/connection key/i)).toBeNull();
    expect(within(panel).getByRole("link", { name: "Set up The Handy" })).toHaveAttribute("href", "#/settings/devices/handy");
    for (const link of within(panel).getAllByRole("link", { name: "Device settings" })) expect(link).toHaveAttribute("href", "#/settings/devices");
    const motionControls = screen.getByRole("complementary", { name: /motion controls/i });
    expect(within(motionControls).queryByRole("slider", { name: /speed min/i })).toBeNull();
    expect(within(motionControls).queryByRole("switch", { name: /reverse direction/i })).toBeNull();
    expect(within(within(motionControls).getByRole("radiogroup", { name: "Style" })).getByRole("radio", { name: "Balanced" })).toBeChecked();
  });

  it("lists no device until the first backend snapshot arrives", async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => { release = resolve; });
    installFetch({ stateGate: gate });
    renderApp();

    fireEvent.click(await screen.findByRole("button", { name: /devices\. checking/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    expect(within(panel).getByText(/checking devices/i)).toBeInTheDocument();
    expect(within(panel).queryByRole("switch")).toBeNull();

    await act(async () => release());
    await screen.findByRole("button", { name: /devices\. the handy needs setup/i });
  });

  it("never overlaps slow backend-state polls", async () => {
    vi.useFakeTimers();
    try {
      let release!: () => void;
      const gate = new Promise<void>((resolve) => { release = resolve; });
      const fetch = installFetch({ stateGate: gate });
      const rendered = renderApp();
      await act(async () => { await Promise.resolve(); });
      expect(fetch.mock.calls.filter(([url]) => String(url).includes("/api/state"))).toHaveLength(1);
      expect(screen.getByText("core starting")).toBeInTheDocument();
      expect(screen.queryByText("controller: you")).not.toBeInTheDocument();

      await act(async () => { vi.advanceTimersByTime(7000); });
      expect(fetch.mock.calls.filter(([url]) => String(url).includes("/api/state"))).toHaveLength(1);

      await act(async () => release());
      rendered.unmount();
    } finally {
      vi.useRealTimers();
    }
  });

  it("reads a failed browser Bluetooth link as lost and offers Reconnect", async () => {
    installFetch({
      state: {
        ...baseState,
        settings: { ...baseState.settings, device: { ...baseState.settings.device, hsp_dispatch_owner: "browser_bluetooth" } },
        bluetooth_bridge: { connected: false, ready: false, status: "error", message: "Bluetooth connection failed" },
      },
    });
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy connection lost/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    expect(within(panel).getByText("Connection lost")).toBeInTheDocument();
    expect(within(panel).getByRole("button", { name: "Reconnect The Handy" })).toBeInTheDocument();
  });

  it("saves the Cloud connection key on the Handy's page through the scoped redacted endpoint", async () => {
    const fetchMock = installFetch();
    renderApp();
    await screen.findByRole("button", { name: /devices\. the handy needs setup/i });
    go("#/settings/devices/handy");
    const key = await screen.findByLabelText(/^connection key$/i, {}, { timeout: 5000 });
    expect(key).toHaveAttribute("type", "password");
    fireEvent.change(key, { target: { value: "test-connection-key" } });
    fireEvent.click(screen.getByRole("button", { name: /^save$/i }));

    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input]) => String(input).endsWith("/api/settings/device/connection-key"));
      expect(call).toBeDefined();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({ connection_key: "test-connection-key" });
    });
    await waitFor(() => expect(screen.getByLabelText(/^connection key$/i)).toHaveValue(""));
  });

  it("applies a floating limit change through the semantic quick API", async () => {
    const fetchMock = installFetch();
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy needs setup/i }));
    fireEvent.change(screen.getByRole("slider", { name: /speed maximum/i }), { target: { value: "40" } });
    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input]) => String(input).includes("/api/motion/quick"));
      expect(call).toBeDefined();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({ speed_max_percent: 40 });
    });
  });

  it("keeps the stroke bounds distinct and sends only the changed bound", async () => {
    const fetchMock = installFetch();
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy needs setup/i }));
    const minimum = screen.getByRole("slider", { name: /stroke minimum/i });
    expect(minimum).toHaveAttribute("aria-valuemax", "99");

    fireEvent.change(minimum, { target: { value: "100" } });
    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input]) => String(input).includes("/api/motion/quick"));
      expect(call).toBeDefined();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({ stroke_min_percent: 99 });
    });
  });

  it("lets pointer users drag either bound from the shared range track", async () => {
    const fetchMock = installFetch();
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy needs setup/i }));
    const speed = screen.getByRole("group", { name: /^speed$/i });
    const track = speed.querySelector(".range-slider-track") as HTMLDivElement;
    vi.spyOn(track, "getBoundingClientRect").mockReturnValue({ left: 0, width: 100 } as DOMRect);

    fireEvent(track, new MouseEvent("pointerdown", { bubbles: true, button: 0, clientX: 10 }));
    fireEvent(track, new MouseEvent("pointermove", { bubbles: true, clientX: 30 }));
    fireEvent(track, new MouseEvent("pointerup", { bubbles: true, clientX: 30 }));
    expect(within(speed).getByRole("slider", { name: /minimum/i })).toHaveValue("31");

    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input]) => String(input).includes("/api/motion/quick"));
      expect(call).toBeDefined();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({ speed_min_percent: 31 });
    });
  });

  it("merges rapid quick changes without adding untouched sibling bounds", async () => {
    const fetchMock = installFetch();
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy needs setup/i }));
    fireEvent.change(screen.getByRole("slider", { name: /speed minimum/i }), { target: { value: "30" } });
    fireEvent.change(screen.getByRole("slider", { name: /stroke maximum/i }), { target: { value: "90" } });

    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input]) => String(input).includes("/api/motion/quick"));
      expect(call).toBeDefined();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({ speed_min_percent: 30, stroke_max_percent: 90 });
    });
  });

  it("keeps Cloud REST status backend-authoritative and separates Check from Disconnect", async () => {
    const fetchMock = installFetch({
      state: {
        ...baseState,
        settings: { ...baseState.settings, device: { ...baseState.settings.device, connection_key_set: true } },
        cloud_transport: { connected: true },
      },
    });
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy connected/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    expect(within(panel).getByText("Connected")).toBeInTheDocument();
    expect(within(panel).getByRole("button", { name: "Disconnect The Handy" })).toBeInTheDocument();
    // Check is a diagnostic on the Handy's page: it never reconnects or releases.
    go("#/settings/devices/handy");
    fireEvent.click(await screen.findByRole("button", { name: /^check$/i }));
    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input]) => String(input).endsWith("/api/transport/cloud/check"));
      expect(call).toBeDefined();
    });
    expect(fetchMock.mock.calls.some(([input]) => String(input).endsWith("/api/transport/cloud/disconnect"))).toBe(false);
  });

  it("releases Cloud control and changes the row's action back to Connect", async () => {
    const fetchMock = installFetch({
      state: {
        ...baseState,
        settings: { ...baseState.settings, device: { ...baseState.settings.device, connection_key_set: true } },
        cloud_transport: { connected: true },
      },
    });
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy connected/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    fireEvent.click(within(panel).getByRole("button", { name: "Disconnect The Handy" }));

    await waitFor(() => expect(fetchMock.mock.calls.some(
      ([input]) => String(input).endsWith("/api/transport/cloud/disconnect"),
    )).toBe(true));
    await waitFor(() => expect(within(panel).getByRole("button", { name: "Connect The Handy" })).toBeInTheDocument());
    expect(within(panel).getByText("Not connected")).toBeInTheDocument();
  });

  it("shows Connecting while The Handy connects", async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => { release = resolve; });
    installFetch({
      connectionCheckGate: gate,
      state: {
        ...baseState,
        settings: { ...baseState.settings, device: { ...baseState.settings.device, connection_key_set: true } },
      },
    });
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy not connected/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    fireEvent.click(within(panel).getByRole("button", { name: "Connect The Handy" }));
    await waitFor(() => expect(within(panel).getByRole("button", { name: "Connect The Handy" })).toHaveAttribute("aria-busy", "true"));
    expect(within(panel).getAllByText("Connecting…").length).toBeGreaterThan(0);
    await act(async () => release());
    await waitFor(() => expect(within(panel).getByRole("button", { name: "Disconnect The Handy" })).toBeInTheDocument());
  });

  it("shows the backend explanation when Cloud responds without HSP", async () => {
    installFetch({
      connectionCheckResult: {
        ok: false,
        status: "http_200",
        hsp_available: false,
        playback_state: "unsupported",
        latency_ms: 42,
        message: "HSP is unavailable for this device/API state",
      },
      state: {
        ...baseState,
        settings: { ...baseState.settings, device: { ...baseState.settings.device, connection_key_set: true } },
      },
    });
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy not connected/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    fireEvent.click(within(panel).getByRole("button", { name: "Connect The Handy" }));
    expect(await screen.findByText("HSP is unavailable for this device/API state")).toBeInTheDocument();
    await waitFor(() => expect(within(panel).getByText(/last attempt failed/i)).toBeInTheDocument());
  });

  it("shows startup recovery without exposing controls backed by missing state", async () => {
    installFetch({ fail: true });
    renderApp();
    expect(await screen.findByText(/core did not return its startup state/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /retry core connection/i })).toBeInTheDocument();
    expect(screen.queryByRole("img", { name: /the handy wireless connection/i })).toBeNull();
    // Stop is still present so an offline client can still attempt it.
    expect(screen.getByRole("button", { name: /emergency stop/i })).toBeInTheDocument();
  });

  it("locks command controls for a read-only client but keeps Stop", async () => {
    installFetch({ state: { ...baseState, controller: { active: false, read_only: true } } });
    renderApp();
    const box = await screen.findByPlaceholderText(/read-only/i);
    expect(box).toBeDisabled();
    expect(screen.getByRole("button", { name: /emergency stop/i })).toBeEnabled();
  });

  it("renders Settings as a route, not a stacked overlay", async () => {
    installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings");
    expect(await screen.findByRole("navigation", { name: /settings sections/i })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /^settings$/i })).toBeInTheDocument();
  });

  it("renders the Phase 14 library as a backend-backed catalog", async () => {
    installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/library");
    expect(await screen.findByText("Stroke")).toBeInTheDocument();
    expect(screen.getByText(/1 pattern enabled/i)).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: /enable stroke/i })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: /enable pulse/i })).not.toBeChecked();
    expect(screen.getByRole("button", { name: /audition stroke/i })).toBeEnabled();
    expect(screen.getByRole("button", { name: /audition pulse/i })).toBeDisabled();
  });

  it("keeps library exports available read-only while locking mutations", async () => {
    installFetch({ state: { ...baseState, controller: { active: false, read_only: true } } });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/library");
    expect(await screen.findByRole("button", { name: /export stroke/i })).toBeEnabled();
    expect(screen.getByRole("checkbox", { name: /enable stroke/i })).toBeDisabled();
    expect(screen.getByRole("button", { name: /rate stroke up/i })).toBeDisabled();
  });

  it("keeps programs, authoring, and training in one library workspace", async () => {
    installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/library");
    fireEvent.click(await screen.findByRole("tab", { name: /^programs$/i }));
    expect(screen.getByText("Demo program")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^play$/i })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("tab", { name: /^author$/i }));
    expect(screen.getByLabelText(/pattern drawing canvas/i)).toBeInTheDocument();
    expect(screen.getByText(/saved knots/i)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("tab", { name: /^training$/i }));
    expect(screen.getByRole("button", { name: /audition/i })).toBeInTheDocument();
    expect(screen.getByText(/auto-disable at low weight/i)).toBeInTheDocument();
  });

  it("keeps program speed inside the backend speed envelope", async () => {
    const state = {
      ...baseState,
      settings: {
        ...baseState.settings,
        motion: { ...baseState.settings.motion, speed_max_percent: 25 },
      },
    };
    installFetch({ state });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/library");
    fireEvent.click(await screen.findByRole("tab", { name: /^programs$/i }));
    const speed = screen.getByRole("slider", { name: /^speed/i });
    expect(speed).toHaveAttribute("max", "25");
    await waitFor(() => expect(speed).toHaveValue("25"));
  });

  it("shows the deterministic curation fallback when every pattern is disabled", async () => {
    const disabled = { ...libraryFixture, patterns: libraryFixture.patterns.map((pattern) => ({ ...pattern, enabled: false })) };
    installFetch({ library: disabled });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/library");
    expect(await screen.findByText(/deterministic fallback active/i)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("tab", { name: /^training$/i }));
    expect(screen.getByText(/no enabled patterns/i)).toBeInTheDocument();
  });

  it("renders every settings section without blanking the app", async () => {
    installFetch({ memory: { enabled: true } });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    for (const hash of ["#/settings/device", "#/settings/model", "#/settings/voice", "#/settings/prompts", "#/settings/diagnostics"]) {
      go(hash);
      expect(await screen.findByRole("navigation", { name: /settings sections/i })).toBeInTheDocument();
      expect(screen.queryByText(/this view could not render/i)).toBeNull();
    }
  });

  it("renders backend-managed models and selects one through the settings form", async () => {
    const fetch = installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/model");

    expect(await screen.findByText("Managed model")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /import from ollama/i })).toBeEnabled();
    expect(screen.getByText(/built from pinned source/i)).toBeInTheDocument();
    expect(screen.getByText(/runner is not loaded/i)).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: /llama-server path/i })).toBeNull();
    expect(screen.queryByRole("textbox", { name: /gguf model path/i })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /^use$/i }));

    expect(screen.getByRole("button", { name: /^selected$/i })).toBeDisabled();
    expect(screen.getByRole("button", { name: /^load$/i })).toBeDisabled();
    expect(screen.getByText(/save settings to check this configuration/i)).toBeInTheDocument();
    expect(screen.getByText(/save settings before runtime actions/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /save settings/i }));
    await waitFor(() => expect(fetch.mock.calls.some(([, init]) => (init as RequestInit | undefined)?.method === "PATCH")).toBe(true));
    const [, request] = fetch.mock.calls.find(([, init]) => (init as RequestInit | undefined)?.method === "PATCH") ?? [];
    const payload = JSON.parse(String((request as RequestInit).body)).changes;
    expect(payload.llm.model).toBe("managed-model-a1b2c3");
    expect(payload.llm).not.toHaveProperty("llama_cpp_runner_path");
    expect(payload.llm).not.toHaveProperty("llama_cpp_model_path");
    expect(await screen.findByText(/saved model: managed-model-a1b2c3/i)).toBeInTheDocument();
  });

  it("presents the Cloud REST firmware requirement as a notice, not a disabled field", async () => {
    installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/devices/handy");

    const notice = await screen.findByRole("note", { name: /firmware \/ api requirement/i });
    expect(notice).toHaveTextContent(/firmware v4 with API v3 access/i);
    expect(screen.queryByRole("textbox", { name: /firmware \/ api requirement/i })).toBeNull();
  });

  it("saves bounded output and reasoning optimizations with effect warnings", async () => {
    const fetch = installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/model");

    expect(await screen.findByRole("combobox", { name: /maximum output/i })).toHaveValue("256");
    expect(screen.getByRole("combobox", { name: /thinking \/ reasoning/i })).toHaveValue("off");
    expect(screen.getByText(/recommended for compact structured replies/i)).toBeInTheDocument();
    fireEvent.change(screen.getByRole("combobox", { name: /maximum output/i }), { target: { value: "128" } });
    fireEvent.change(screen.getByRole("combobox", { name: /thinking \/ reasoning/i }), { target: { value: "auto" } });
    expect(screen.getByText(/may improve difficult intent interpretation/i)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /save settings/i }));

    await waitFor(() => expect(fetch.mock.calls.some(([, init]) => (init as RequestInit | undefined)?.method === "PATCH")).toBe(true));
    const [, request] = fetch.mock.calls.find(([, init]) => (init as RequestInit | undefined)?.method === "PATCH") ?? [];
    const payload = JSON.parse(String((request as RequestInit).body)).changes;
    expect(payload.llm.max_output_tokens).toBe(128);
    expect(payload.llm.reasoning_mode).toBe("auto");
  });

  it("scans a user-selected Ollama path and starts an explicit copy", async () => {
    const fetch = installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/model");
    fireEvent.click(await screen.findByRole("button", { name: /import from ollama/i }));

    const path = screen.getByRole("textbox", { name: /ollama models path/i });
    fireEvent.change(path, { target: { value: "D:\\Ollama" } });
    fireEvent.click(screen.getByRole("button", { name: /scan library/i }));
    expect(await screen.findByText("qwen-test:latest")).toBeInTheDocument();
    expect(screen.getByText(/4.00 GiB/i)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /import copy/i }));

    await waitFor(() => expect(fetch.mock.calls.some(([url]) => String(url).includes("/api/llm/imports/ollama"))).toBe(true));
    const [, scanRequest] = fetch.mock.calls.find(([url]) => String(url).includes("/api/llm/ollama/scan")) ?? [];
    expect(JSON.parse(String((scanRequest as RequestInit).body))).toEqual({ path: "D:\\Ollama" });
    const [, importRequest] = fetch.mock.calls.find(([url]) => String(url).includes("/api/llm/imports/ollama")) ?? [];
    expect(JSON.parse(String((importRequest as RequestInit).body))).toEqual({ path: "D:\\Ollama\\models", candidate_id: "ollama-candidate-1" });
  });

  it("lists and selects models reported by an external llama.cpp server", async () => {
    const state = {
      ...baseState,
      settings: {
        ...baseState.settings,
        llm: { ...baseState.settings.llm, llama_cpp_mode: "external", model: "server-model-a" },
      },
    };
    installFetch({ state });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/model");

    const list = await screen.findByLabelText(/models reported by llama\.cpp/i);
    expect(within(list).getByText("server-model-a")).toBeInTheDocument();
    fireEvent.click(within(list).getByRole("button", { name: /^use$/i }));
    await waitFor(() => expect(screen.getByRole("combobox", { name: /^model$/i })).toHaveValue("server-model-b"));
  });

  it("keeps model inventory visible but locks model mutations for read-only clients", async () => {
    installFetch({ state: { ...baseState, controller: { active: false, read_only: true } } });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/model");
    expect(await screen.findByText("Managed model")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /import from ollama/i })).toBeDisabled();
    expect(screen.getByRole("button", { name: /^use$/i })).toBeDisabled();
    expect(screen.getByRole("button", { name: /remove managed model/i })).toBeDisabled();
  });

  it("keeps the saved managed model protected while provider edits are unsaved", async () => {
    const state = {
      ...baseState,
      settings: {
        ...baseState.settings,
        llm: { ...baseState.settings.llm, model: "managed-model-a1b2c3" },
      },
    };
    installFetch({ state });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/model");

    const remove = await screen.findByRole("button", { name: /remove managed model/i });
    expect(remove).toBeDisabled();
    // The managed store belongs to managed llama.cpp; switching the draft to
    // Ollama hides it, and switching back still protects the saved model.
    fireEvent.change(screen.getByRole("combobox", { name: /^runtime$/i }), { target: { value: "ollama" } });
    await screen.findByLabelText(/models reported by ollama/i);
    expect(screen.queryByRole("button", { name: /remove managed model/i })).not.toBeInTheDocument();
    fireEvent.change(screen.getByRole("combobox", { name: /^runtime$/i }), { target: { value: "managed" } });
    expect(await screen.findByRole("button", { name: /remove managed model/i })).toBeDisabled();
  });

  it("refreshes provider health after a managed runtime build finishes", async () => {
    const fetch = installFetch({
      modelManager: {
        ...modelManagerFixture,
        runtime_build: {
          id: "runtime-build-complete",
          backend: "cpu",
          status: "complete",
          message: "Managed llama.cpp b11533 (cpu) is installed.",
          started_at: "now",
          updated_at: "now",
        },
      },
    });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/model");
    expect((await screen.findAllByText(/managed llama\.cpp b11533 \(cpu\) is installed/i)).length).toBeGreaterThanOrEqual(1);

    await waitFor(() => {
      const statusCalls = fetch.mock.calls.filter(([url]) => String(url).includes("/api/llm/status"));
      expect(statusCalls.length).toBeGreaterThanOrEqual(2);
    });
  });

  it("shows voice worker status as readouts and hides unavailable controls", async () => {
    installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/voice");
    expect(await screen.findByRole("heading", { name: /^voice$/i })).toBeInTheDocument();
    // Provider choices remain visible, but an unconfigured role does not add a
    // second, redundant status card below its provider field.
    expect(screen.getByRole("heading", { name: /^speech output$/i })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /^speech input$/i })).toBeInTheDocument();
    expect(screen.queryByRole("status", { name: /speech (input|output) status/i })).toBeNull();
    expect(screen.queryByText(/^disabled$/i)).toBeNull();
    expect(screen.queryByRole("region", { name: /voice queue/i })).toBeNull();
    // A missing/disabled worker never blocks the app or adds a row of unusable controls.
    expect(screen.queryByRole("button", { name: /^(start|stop|try again|load model|unload model|play sample|test input)$/i })).toBeNull();
    expect(screen.getByRole("button", { name: /emergency stop/i })).toBeEnabled();
  });

  it("separates the installed Parakeet module from custom paths and explains how to enable it", async () => {
    const state = {
      ...baseState,
      settings: {
        ...baseState.settings,
        voice: { ...baseState.settings.voice, asr_provider: "parakeet_managed", parakeet_source: "app_managed" },
      },
    };
    const fetch = installFetch({
      state,
      voiceStatus: {
        voice: {
          enabled: false,
          protocol_version: 1,
          workers: { asr: { role: "asr", state: "disabled", configured: true, worker_queue_depth: 0, queue_depth: 0 } },
          modules: { parakeet: { state: "ready", installed: true, worker_installed: true, runtime_installed: true, message: "MagicHandy's Parakeet worker, runner, and model are installed." } },
        },
        requests: [],
      },
    });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/voice");

    expect(await screen.findByRole("combobox", { name: /speech input provider/i })).toHaveValue("parakeet_managed");
    expect(screen.queryByText(/runtime source/i)).toBeNull();
    // An installed module is a fact for the details; the status says what to do next.
    expect(await screen.findByRole("status", { name: /speech input status/i })).toHaveTextContent(/turn on enable voice above, then save/i);
    fireEvent.click(screen.getByText("Technical details"));
    expect(screen.getByText(/worker, runner, and model are installed/i)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /repair parakeet/i }));
    await waitFor(() => expect(fetch.mock.calls.some(([url, init]) => String(url).includes("/api/setup/parakeet/install") && (init as RequestInit | undefined)?.method === "POST")).toBe(true));
    expect(await screen.findByRole("status", { name: /speech input status/i })).toHaveTextContent(/installing/i);
    expect(screen.queryByRole("textbox", { name: /custom parakeet-server path/i })).toBeNull();

    fireEvent.click(screen.getByText("Advanced"));
    fireEvent.click(screen.getByRole("checkbox", { name: /custom local server/i }));
    expect(screen.getByRole("textbox", { name: /custom parakeet-server path/i })).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: /custom gguf model path/i })).toBeInTheDocument();
  });

  it("preserves hidden custom worker arguments when another provider is selected", async () => {
    const fetch = installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/voice");

    const providers = await screen.findAllByRole("combobox", { name: /provider/i });
    fireEvent.change(providers[0], { target: { value: "custom" } });
    fireEvent.change(await screen.findByRole("textbox", { name: /worker arguments/i }), {
      target: {
        value: "-server-path\nC:\\Program Files\\MagicHandy\\parakeet-server.exe\n-server-model\nC:\\Users\\Test User\\AppData\\Roaming\\MagicHandy\\voice\\parakeet\\model.gguf",
      },
    });
    fireEvent.change(providers[0], { target: { value: "none" } });
    fireEvent.click(screen.getByRole("button", { name: /save settings/i }));

    await waitFor(() => {
      expect(fetch.mock.calls.some(([, init]) => (init as RequestInit | undefined)?.method === "PATCH")).toBe(true);
    });
    const [, request] = fetch.mock.calls.find(([, init]) => (init as RequestInit | undefined)?.method === "PATCH") ?? [];
    const payload = JSON.parse(String((request as RequestInit).body)).changes;
    expect(payload.voice.asr_worker_args).toEqual([
      "-server-path",
      "C:\\Program Files\\MagicHandy\\parakeet-server.exe",
      "-server-model",
      "C:\\Users\\Test User\\AppData\\Roaming\\MagicHandy\\voice\\parakeet\\model.gguf",
    ]);
  });

  it("uses a host path picker for the managed TTS reference WAV", async () => {
    const fetch = installFetch({ pickedPath: "C:\\Voice\\sample.wav" });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/voice");
    const providers = await screen.findAllByRole("combobox", { name: /provider/i });
    fireEvent.change(providers[1], { target: { value: "faster_qwen3_tts" } });

    expect(screen.queryByRole("button", { name: /browse for module folder/i })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /browse for reference wav/i }));
    await waitFor(() => expect(screen.getByRole("textbox", { name: /reference wav/i })).toHaveValue("C:\\Voice\\sample.wav"));
    const pickerCall = fetch.mock.calls.find(([url]) => String(url).includes("/api/host/path-picker"));
    expect(JSON.parse(String((pickerCall?.[1] as RequestInit).body))).toEqual({ kind: "wav", current: "" });
  });

  it("hides the chat voice controls when voice is not configured", async () => {
    installFetch();
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    expect(screen.queryByRole("button", { name: /start hands-free listening/i })).toBeNull();
    expect(screen.queryByText(/speak replies/i)).toBeNull();
  });

  it("disables the mic button when the ASR worker is not running", async () => {
    const state = {
      ...baseState,
      settings: { ...baseState.settings, voice: { ...baseState.settings.voice, enabled: true, asr_provider: "parakeet_managed" } },
      voice: { enabled: true, protocol_version: 1, workers: { asr: { role: "asr", state: "stopped", configured: true, worker_queue_depth: 0, queue_depth: 0 } } },
    };
    installFetch({ state });
    renderApp();
    const mic = await screen.findByRole("button", { name: /start hands-free listening/i });
    expect(mic).toBeDisabled();
    expect(mic.getAttribute("title")).toMatch(/settings/i);
  });

  it("keeps the mic disabled until the running ASR model is ready", async () => {
    const state = {
      ...baseState,
      settings: { ...baseState.settings, voice: { ...baseState.settings.voice, enabled: true, asr_provider: "parakeet_managed" } },
      voice: { enabled: true, protocol_version: 1, workers: { asr: { role: "asr", state: "running", configured: true, model_state: "unloaded", worker_queue_depth: 0, queue_depth: 0 } } },
    };
    installFetch({ state });
    renderApp();
    const mic = await screen.findByRole("button", { name: /start hands-free listening/i });
    expect(mic).toBeDisabled();
    expect(mic.getAttribute("title")).toMatch(/start and load/i);
  });

  it("places Send beside the composer and exposes voice mode and input controls", async () => {
    const state = {
      ...baseState,
      settings: { ...baseState.settings, voice: { ...baseState.settings.voice, enabled: true, asr_provider: "parakeet_managed" } },
      voice: { enabled: true, protocol_version: 1, workers: { asr: { role: "asr", state: "running", configured: true, model_state: "ready", worker_queue_depth: 0, queue_depth: 0 } } },
    };
    installFetch({ state });
    renderApp();

    const mic = await screen.findByRole("button", { name: /start hands-free listening/i });
    const message = screen.getByLabelText("Message");
    const send = screen.getByRole("button", { name: "Send" });
    const row = message.closest(".chat-compose-row");
    expect(row).toContainElement(mic.closest(".voice-input"));
    expect(row).toContainElement(send);
    expect(mic.compareDocumentPosition(message) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(message.compareDocumentPosition(send) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    const menu = screen.getByRole("button", { name: /open voice input menu/i });
    fireEvent.click(menu);
    expect(menu).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("button", { name: "Hold to talk" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Hands-free" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("combobox", { name: "Microphone" })).toHaveValue("default");
    fireEvent.click(screen.getByRole("button", { name: /close voice input menu/i }));
    expect(screen.getByRole("button", { name: /open voice input menu/i })).toHaveAttribute("aria-expanded", "false");
  });

  it("stamps typed chat with the current Emergency Stop sequence", async () => {
    const fetch = installFetch();
    renderApp();
    const message = await screen.findByLabelText("Message");
    fireEvent.change(message, { target: { value: "hello" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    await waitFor(() => expect(fetch.mock.calls.some(([url]) => String(url).includes("/api/chat/stream"))).toBe(true));
    const call = fetch.mock.calls.find(([url]) => String(url).includes("/api/chat/stream"));
    expect(new Headers((call?.[1] as RequestInit).headers).get("X-MagicHandy-Stop-Sequence")).toBe("7");
  });

  it("keeps the speak-replies toggle hidden while voice workers are globally disabled", async () => {
    const state = {
      ...baseState,
      settings: { ...baseState.settings, voice: { ...baseState.settings.voice, enabled: false, tts_provider: "elevenlabs" } },
    };
    installFetch({ state });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    expect(screen.queryByText(/speak replies/i)).toBeNull();
  });

  it("shows a status-bar voice readout only when speak-replies cannot deliver", async () => {
    const state = {
      ...baseState,
      settings: { ...baseState.settings, voice: { ...baseState.settings.voice, enabled: true, tts_provider: "elevenlabs", speak_replies: true } },
      voice: { enabled: true, protocol_version: 1, workers: { tts: { role: "tts", state: "stopped", configured: true, worker_queue_depth: 0, queue_depth: 0 } } },
    };
    installFetch({ state });
    renderApp();
    expect(await screen.findByText(/voice not ready/i)).toBeInTheDocument();
    // Voice remains a readout; only the two shell disclosures are controls.
    const status = screen.getByRole("region", { name: /status/i });
    expect(within(status).getAllByRole("button")).toHaveLength(2);
    expect(within(status).getByRole("button", { name: /^notifications/i })).toBeInTheDocument();
    expect(within(status).getByRole("button", { name: /open the device panel/i })).toBeInTheDocument();
  });

  it("locks worker controls behind unsaved voice edits", async () => {
    const state = {
      ...baseState,
      settings: { ...baseState.settings, voice: { ...baseState.settings.voice, enabled: true, tts_provider: "custom", tts_worker_path: "C:/workers/tts.exe" } },
    };
    installFetch({
      state,
      voiceStatus: {
        voice: { enabled: true, protocol_version: 1, workers: { tts: { role: "tts", state: "stopped", configured: true, worker_queue_depth: 0, queue_depth: 0 }, asr: { role: "asr", state: "disabled", configured: false, worker_queue_depth: 0, queue_depth: 0 } } },
        requests: [],
      },
    });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/voice");
    const start = await screen.findByRole("button", { name: /^start$/i });
    expect(start).toBeEnabled();
    const providers = screen.getAllByRole("combobox", { name: /provider/i });
    fireEvent.change(providers[1], { target: { value: "elevenlabs" } });
    // The status stays the saved worker's, and says so while the draft differs.
    expect(await screen.findByText(/this status is for the saved provider, custom worker\. save settings/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^start$/i })).toBeDisabled();
  });

  it("locks worker controls while an ElevenLabs key change is unsaved", async () => {
    const state = {
      ...baseState,
      settings: { ...baseState.settings, voice: { ...baseState.settings.voice, enabled: true, tts_provider: "elevenlabs" } },
    };
    installFetch({
      state,
      voiceStatus: {
        voice: { enabled: true, protocol_version: 1, workers: { tts: { role: "tts", state: "stopped", configured: true, worker_queue_depth: 0, queue_depth: 0 } } },
        requests: [],
      },
    });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/voice");

    const start = await screen.findByRole("button", { name: /^start$/i });
    expect(start).toBeEnabled();
    fireEvent.change(screen.getByLabelText(/^api key/i), { target: { value: "new-key" } });
    expect(await screen.findByText(/save settings to apply/i)).toBeInTheDocument();
    expect(start).toBeDisabled();
  });

  it("locks settings, prompt, and memory mutations for read-only clients", async () => {
    installFetch({ state: {
      ...baseState,
      controller: { active: false, read_only: true },
      settings: { ...baseState.settings, device: { ...baseState.settings.device, connection_key_set: true } },
    } });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/general");
    expect(await screen.findByRole("button", { name: /save settings/i })).toBeDisabled();
    go("#/settings/devices/handy");
    expect(await screen.findByLabelText(/^connection key$/i)).toBeDisabled();
    expect(screen.getByRole("button", { name: /^save$/i })).toBeDisabled();
    expect(screen.getByRole("button", { name: /^check$/i })).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: /devices\. the handy not connected/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    expect(within(panel).getByText(/another tab controls magichandy/i)).toBeInTheDocument();
    expect(within(panel).getByRole("button", { name: /take control/i })).toBeInTheDocument();
    expect(within(panel).queryByRole("button", { name: "Connect The Handy" })).toBeNull();
    expect(within(panel).getByRole("switch", { name: /use the handy in playback/i })).toBeDisabled();
    go("#/settings/prompts");
    expect(await screen.findByRole("button", { name: /duplicate as new/i })).toBeDisabled();
    expect(await screen.findByRole("button", { name: /add memory/i })).toBeDisabled();
  });

  it("shows the browser Bluetooth details on the Handy's page", async () => {
    installFetch({
      state: {
        ...baseState,
        settings: { ...baseState.settings, device: { ...baseState.settings.device, hsp_dispatch_owner: "browser_bluetooth" } },
        bluetooth_bridge: { connected: false, ready: false, status: "disconnected", message: "Bluetooth disconnected" },
      },
    });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/devices/handy");
    expect(await screen.findByText("Device connection")).toBeInTheDocument();
    expect(screen.getAllByText(/bluetooth disconnected/i).length).toBeGreaterThan(0);
    // Connect and Disconnect are the device row's; the page shows the details.
    expect(screen.queryByRole("button", { name: /connect bluetooth/i })).toBeNull();
    expect(screen.queryByLabelText(/^connection key$/i)).toBeNull();
  });

  it("reports an unreachable transport after preserving local Stop state", async () => {
    installFetch({ stopError: "stop could not reach the configured transport" });
    renderApp();
    const stop = await screen.findByRole("button", { name: /emergency stop/i });
    fireEvent.click(stop);
    expect(await screen.findByText(/stop could not reach the configured transport/i)).toBeInTheDocument();
  });

  it("shows the backend delivery error when transport Stop fails", async () => {
    installFetch({ stopError: "Intiface Stop was rejected", stopStatus: 502 });
    renderApp();
    const stop = await screen.findByRole("button", { name: /emergency stop/i });
    fireEvent.click(stop);
    expect(await screen.findByText(/Intiface Stop was rejected/i)).toBeInTheDocument();
  });

  it("connects and selects a discovered Intiface linear actuator", async () => {
    const fetchMock = installFetch({
      state: {
        ...baseState,
        settings: { ...baseState.settings, device: { ...baseState.settings.device, hsp_dispatch_owner: "intiface" } },
        intiface_transport: {
          dispatch_owner: "intiface",
          address: "ws://127.0.0.1:12345",
          status: { connected: false, scanning: false, playback_state: "idle", max_ping_time_ms: 0, queue_depth: 0, devices: [] },
          diagnostics: {},
        },
      },
    });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    fireEvent.click(screen.getByRole("button", { name: /devices\. the handy not connected/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    fireEvent.click(within(panel).getByRole("button", { name: "Connect The Handy" }));
    // Connected to Intiface with no actuator chosen: the row sends you to the page.
    expect(await within(panel).findByRole("link", { name: "Set up The Handy" })).toHaveAttribute("href", "#/settings/devices/handy");
    go("#/settings/devices/handy");
    expect(await screen.findByRole("radio", { name: /test linear/i })).toBeChecked();
    fireEvent.click(screen.getByRole("button", { name: "Use this device" }));
    await waitFor(() => expect(fetchMock.mock.calls.some(([input]) => String(input).endsWith("/api/transport/intiface/select"))).toBe(true));
    await waitFor(() => expect(within(panel).getByRole("button", { name: "Disconnect The Handy" })).toBeInTheDocument());
  });

  it("keeps a failed Intiface connection attempt on the Handy's row", async () => {
    installFetch({
      intifaceConnectError: "Intiface Central is not reachable",
      state: {
        ...baseState,
        settings: { ...baseState.settings, device: { ...baseState.settings.device, hsp_dispatch_owner: "intiface" } },
        intiface_transport: {
          dispatch_owner: "intiface",
          address: "ws://127.0.0.1:59999",
          status: { connected: false, scanning: false, playback_state: "idle", max_ping_time_ms: 0, queue_depth: 0, devices: [] },
          diagnostics: {},
        },
      },
    });
    renderApp();
    fireEvent.click(await screen.findByRole("button", { name: /devices\. the handy not connected/i }));
    const panel = screen.getByRole("region", { name: "Devices" });
    expect(within(panel).queryByText(/last attempt failed/i)).toBeNull();
    fireEvent.click(within(panel).getByRole("button", { name: "Connect The Handy" }));
    await waitFor(() => expect(within(panel).getByText(/last attempt failed/i)).toBeInTheDocument());
    expect(within(panel).getByRole("button", { name: "Connect The Handy" })).toBeEnabled();
  });

  it("shows and copies paced Intiface diagnostics", async () => {
    const writeText = vi.fn(async (_text: string) => undefined);
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
    installFetch({
      state: {
        ...baseState,
        intiface_transport: {
          dispatch_owner: "intiface",
          address: "ws://127.0.0.1:12345",
          status: {
            connected: true,
            scanning: false,
            playback_state: "playing",
            max_ping_time_ms: 1000,
            queue_depth: 8,
            queue_coverage_ms: 875,
            pending_acks: 2,
            last_ack_latency_ms: 11,
            max_ack_latency_ms: 29,
            last_send_lateness_ms: 3,
            max_send_lateness_ms: 8,
            selected_resolution_percent: 1,
            devices: [],
          },
          diagnostics: {},
        },
      },
    });
    renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    go("#/settings/diagnostics");
    // The report is one text block, so pacing is asserted against its content
    // rather than as separate elements.
    const report = await screen.findByLabelText("Diagnostics report");
    expect(report.textContent).toContain("8 queued / 875ms");
    expect(report.textContent).toContain("11ms last / 29ms max");
    expect(report.textContent).toContain("Intiface pending ACKs: 2");

    fireEvent.click(screen.getByRole("button", { name: /copy report/i }));
    await waitFor(() => expect(writeText).toHaveBeenCalledOnce());
    // What is shown is exactly what is copied.
    expect(String(writeText.mock.calls[0][0])).toBe(report.textContent);
  });

  it("seeds chat history from the shared server log", async () => {
    installFetch({
      chatLog: [
        { seq: 1, role: "user", content: "hello from another tab", created_at: "2026-07-09T00:00:00Z" },
        { seq: 2, role: "assistant", content: "reply preserved across reloads", created_at: "2026-07-09T00:00:01Z" },
      ],
    });
    renderApp();
    expect(await screen.findByText(/hello from another tab/i)).toBeInTheDocument();
    expect(screen.getByText(/reply preserved across reloads/i)).toBeInTheDocument();
  });

  it("renders the selected Handy model from the commanded engine estimate", async () => {
    const state = {
      ...baseState,
      motion: {
        available: true,
        engine: {
          running: true,
          paused: false,
          current_sample: { position_percent: 72, time_ms: 1000 },
          last_sample: { position_percent: 90, time_ms: 1750 },
          settings: { ...baseState.settings.motion, stroke_min_percent: 20, stroke_max_percent: 80 },
          target: { label: "Steady stroke", source: "chat", pattern_id: "stroke", pattern_name: "Stroke", speed_percent: 35 },
        },
      },
    };
    installFetch({ state });
    const { container } = renderApp();
    await screen.findByRole("button", { name: /emergency stop/i });
    // Now playing draws the device once; the status bar shows the one pill.
    expect(screen.getAllByRole("img", { name: /commanded position estimate 63 percent/i })).toHaveLength(1);
    const detailed = container.querySelector(".visualizer:not(.mini)");
    expect(detailed).toHaveAttribute("data-state", "running");
    expect(detailed?.querySelector(".viz-body")).toBeInTheDocument();
    expect(detailed?.querySelector(".viz-track")).toBeInTheDocument();
    expect(detailed?.querySelector(".viz-stroke-range")).toBeInTheDocument();
    expect(detailed?.querySelector(".viz-carriage")).toBeInTheDocument();
    expect(detailed?.querySelector(".viz-device")).toHaveAttribute("data-position", "63");
    expect(detailed?.querySelector(".viz-device")).toHaveAttribute("data-range-min", "20");
    expect(detailed?.querySelector(".viz-device")).toHaveAttribute("data-range-max", "80");
    expect(within(detailed as HTMLElement).getByText("commanded")).toBeInTheDocument();
    // The fixture's original Handy reads millimetres of its 110 mm travel; the percent stays in the title.
    expect(detailed).toHaveAttribute("data-kind", "handy-original");
    expect(within(detailed as HTMLElement).getByText("70 mm")).toBeInTheDocument();
    expect(detailed?.querySelector(".viz-commanded")).toHaveAttribute("title", "63% of nominal travel for this model");
    const card = container.querySelector(".now-playing") as HTMLElement;
    expect(within(card).getByText("Stroke")).toBeInTheDocument();
    expect(within(card).getByText("From chat")).toBeInTheDocument();
    expect(within(card).getByRole("meter", { name: "Pace: 35%" })).toBeInTheDocument();
    expect(screen.getByRole("status", { name: "Now playing: Stroke, Pace 35%" })).toBeInTheDocument();
  });
});

describe("chat stream API", () => {
  it("throws JSON error responses before trying to read an SSE body", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: false, status: 409, json: async () => ({ error: "read-only client" }) } as Response)));
    await expect(streamChat("chat-test", "hello", () => undefined)).rejects.toThrow("read-only client");
  });

  it("parses final message events", async () => {
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new TextEncoder().encode('event: message\ndata: {"reply":"Hi","motion":{"action":"none"}}\n\nevent: done\ndata: {"ok":true}\n\n'));
        controller.close();
      },
    });
    const fetchMock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => ({ ok: true, status: 200, body } as Response));
    vi.stubGlobal("fetch", fetchMock);
    const events: Array<{ event: string }> = [];
    await streamChat("chat-test", "hello", (event) => events.push(event));
    expect(events).toEqual([
      expect.objectContaining({ event: "message" }),
      expect.objectContaining({ event: "done" }),
    ]);
    const request = fetchMock.mock.calls[0]?.[1] as RequestInit | undefined;
    expect(JSON.parse(String(request?.body))).toEqual({ session_id: "chat-test", message: "hello" });
  });

  it("parses CRLF frames split across network chunks and flushes the final frame", async () => {
    const encoder = new TextEncoder();
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(encoder.encode('event: delta\r\ndata: {"text":"Hel'));
        controller.enqueue(encoder.encode('lo"}\r\n\r'));
        controller.enqueue(encoder.encode('\nevent: done\r\ndata: {"ok":true}'));
        controller.close();
      },
    });
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: true, status: 200, body } as Response)));
    const events: Array<{ event: string; data: unknown }> = [];

    await streamChat("chat-test", "hello", (event) => events.push(event));

    expect(events).toEqual([
      { event: "delta", data: { text: "Hello" } },
      { event: "done", data: { ok: true } },
    ]);
  });

  it("surfaces malformed stream frames", async () => {
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new TextEncoder().encode('event: delta\ndata: {not-json}\n\n'));
        controller.close();
      },
    });
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: true, status: 200, body } as Response)));

    await expect(streamChat("chat-test", "hello", () => undefined)).rejects.toThrow("malformed JSON");
  });

  it("rejects a stream that closes before its terminal event", async () => {
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new TextEncoder().encode('event: message\ndata: {"reply":"partial"}\n\n'));
        controller.close();
      },
    });
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: true, status: 200, body } as Response)));

    await expect(streamChat("chat-test", "hello", () => undefined)).rejects.toThrow("before completion");
  });
});
