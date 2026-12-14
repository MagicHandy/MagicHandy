import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import type { PublicSettings } from "../api/types";
import { setLocaleForTest } from "../i18n";
import english from "../i18n/locales/en.json";
import japanese from "../i18n/locales/ja.json";
import { SettingsRoute } from "./SettingsRoute";

const app = vi.hoisted(() => ({
  hostAdministration: true,
  hasState: true,
  device: undefined as PublicSettings["device"] | undefined,
  settings: undefined as PublicSettings | undefined,
  hash: "#/settings/diagnostics",
  refresh: vi.fn(),
  show: vi.fn(),
}));

vi.mock("../components/AccountSettingsPanel", () => ({ AccountSettingsPanel: () => <div>Own sign-ins fixture</div> }));

vi.mock("../components/VoiceSettingsPanel", () => ({
  VoiceSettingsPanel: ({ settings, patch, onRuntimeChanged }: {
    settings: PublicSettings;
    patch: (next: Partial<PublicSettings["voice"]>) => void;
    onRuntimeChanged: () => void;
  }) => <>
    <span data-testid="asr-provider-fixture">{settings.voice.asr_provider}/{settings.voice.asr_local_model || ""}</span>
    <input aria-label="Reference transcript fixture" value={settings.voice.tts_reference_text || ""} onChange={(event) => patch({ tts_reference_text: event.target.value })} />
    <button onClick={onRuntimeChanged}>Complete module update fixture</button>
  </>,
}));

vi.mock("../api/client", () => ({
  api: {
    getSettings: vi.fn(),
    saveSettings: vi.fn(),
    resetSettings: vi.fn(),
    updateStatus: vi.fn(),
    exportTrace: vi.fn(),
    startManualTest: vi.fn(),
    stopMotion: vi.fn(),
    mediaVideos: vi.fn(() => Promise.resolve({ videos: [] })),
    mediaScan: vi.fn(() => Promise.resolve({ scan: { running: false, cancellable: false, cancelled: false, files_visited: 0, videos_found: 0 } })),
    getPromptSets: vi.fn(() => Promise.resolve({ prompt_sets: [], selected: "default" })),
    getMemory: vi.fn(() => Promise.resolve({ enabled: false, items: [] })),
    promptComposition: vi.fn(() => Promise.resolve({
      provider: "llama_cpp",
      model: "",
      prompt_set: "default",
      persona_id: "",
      persona_name: "",
      lore: { mode: "off", considered: 0, selected: 0, characters: 0, entry_ids: [] },
      composition: {
        prompt: "Fixture system prompt.",
        characters: 22,
        bytes: 22,
        sections: [{ id: "behavior", title: "Behavior profile", text: "Fixture system prompt.", characters: 22, bytes: 22 }],
      },
    })),
    llmModels: vi.fn(() => Promise.reject(new Error("model store unavailable"))),
    llmStatus: vi.fn(() => Promise.resolve({ provider: "llama_cpp", base_url: "", model: "", available: false, message: "No model loaded" })),
  },
}));

vi.mock("../state/app-state", () => ({
  useMotionState: () => ({ engine: { running: true, target: { source: "autopilot" } } }),
  useAppState: () => ({
    backendOnline: true,
    readOnly: false,
    refresh: app.refresh,
    motion: { engine: { running: true, target: { source: "autopilot" } } },
    state: app.hasState ? { capabilities: { configure_host: app.hostAdministration }, settings: app.settings ?? (app.device ? { device: app.device } : undefined), version: "test", commit: "abc", uptime_seconds: 10, motion: { available: true } } : null,
  }),
  useHashRoute: () => app.hash,
  useToast: () => ({ show: app.show }),
}));

const getSettings = vi.mocked(api.getSettings);
const saveSettings = vi.mocked(api.saveSettings);
const resetSettings = vi.mocked(api.resetSettings);

function settings(verbosity: string): PublicSettings {
  return {
    version: 1,
    server: { port: 49717 },
    ui: { locale: "en", theme: "steel-azure", update_check_mode: "automatic" },
    media: {
      library_paths: ["C:\\Media"],
      auto_scan_on_startup: false,
      remove_missing_on_scan: true,
      script_offset_ms: 125,
      script_smoothing_percent: 3,
      peak_rounding_ms: 84,
    },
    device: {
      hsp_dispatch_owner: "cloud_rest",
      intiface_server_address: "ws://127.0.0.1:12345",
      firmware_api_requirement: "firmware_v4_api_v3_required",
      api_application_id_source: "bundled",
      api_application_id_override: "",
      connection_key_set: true,
    },
    motion: {
      speed_min_percent: 10,
      speed_max_percent: 40,
      stroke_min_percent: 20,
      stroke_max_percent: 80,
      reverse_direction: false,
      apply_video_speed_limit: false,
      style: "balanced",
    },
    llm: {
      provider: "llama_cpp",
      llama_cpp_mode: "managed",
      llama_cpp_base_url: "",
      llama_cpp_context_size: 32768,
      ollama_base_url: "",
      model: "",
      prompt_set: "default",
      request_timeout_ms: 120000,
      max_output_tokens: 256,
      reasoning_mode: "off",
      chat_voice: "utility",
      user_anatomy: "penis",
      custom_anatomy: "",
      persona_description: "",
    },
    voice: {
      enabled: false,
      tts_provider: "none",
      asr_provider: "none",
      tts_worker_path: "",
      tts_worker_args: [],
      asr_worker_path: "",
      asr_worker_args: [],
      speak_replies: false,
      parakeet_source: "app_managed",
      input_mode: "hands_free",
      input_sensitivity: 55,
      input_silence_ms: 900,
      input_noise_suppression: true,
      tts_auto_launch: false,
      tts_base_url: "http://127.0.0.1:8991",
      tts_model: "Qwen/Qwen3-TTS-12Hz-0.6B-Base",
      tts_voice: "default",
      tts_response_format: "wav",
      tts_health_path: "/health",
      tts_module_root: "",
      tts_server_port: 8991,
      tts_reference_wav: "",
      tts_reference_text: "",
      tts_language: "Auto",
      tts_device: "auto",
      tts_seed: 1337,
      tts_seed_mode: "fixed",
      tts_tone_preset: "natural",
      tts_tone_prompt: "",
      elevenlabs_key_set: false,
      openai_tts_key_set: false,
    },
    chat: { startup_behavior: "previous", keep_unsaved_on_exit: false },
    diagnostics: { verbosity },
    options: {
      hsp_dispatch_owners: ["cloud_rest", "browser_bluetooth", "intiface"],
      api_application_id_sources: ["bundled", "developer_override"],
      diagnostics_verbosities: ["normal", "debug", "trace"],
      motion_styles: ["gentle", "balanced", "intense"],
      llm_providers: ["llama_cpp", "ollama"],
      llama_cpp_modes: ["managed", "external"],
      llama_cpp_context_sizes: [16384, 32768, 65536, 131072],
      local_model_capabilities: [{ level: "simple", minimum_context: 16384, minimum_output: 64 }, { level: "intermediate", minimum_context: 32768, minimum_output: 512 }, { level: "advanced", minimum_context: 65536, minimum_output: 1024 }],
      llm_reasoning_modes: ["off", "auto"],
      llm_max_output_tokens: [128, 256, 512],
      llm_chat_voices: ["utility", "warm", "intimate", "explicit"],
      llm_user_anatomies: ["penis", "vagina", "custom"],
      prompt_sets: ["default"],
      tts_providers: ["none"],
      asr_providers: ["none"],
      parakeet_sources: ["app_managed"],
      tts_devices: ["auto", "cuda", "cpu"],
      tts_tone_presets: ["natural", "warm", "playful", "tender", "commanding", "excited", "custom"],
      chat_startup_behaviors: ["previous", "new"],
      locales: ["en", "es", "pt-BR", "zh-Hans", "ja"],
      themes: ["steel-azure", "midnight-gold", "harbor"],
    },
  } as unknown as PublicSettings;
}

describe("SettingsRoute", () => {
  it("opens Devices for the former Device bookmark without loading the host draft", async () => {
    app.hash = "#/settings/device";
    app.settings = settings("normal");
    render(<SettingsRoute />);
    expect(await screen.findByRole("heading", { name: "Your devices" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Devices" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByText("Changes save as you make them")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save settings" })).toBeNull();
    expect(getSettings).not.toHaveBeenCalled();
  });

  it("follows device and motion changes saved elsewhere and leaves the device blocks out of Save", async () => {
    app.hash = "#/settings/general";
    const initial = settings("normal");
    initial.device.linked_failure_policy = "stop_all";
    app.settings = initial;
    getSettings.mockResolvedValue({ settings: initial });
    const view = render(<SettingsRoute />);
    await screen.findByRole("button", { name: "Save settings" });
    app.settings = {
      ...initial,
      server: { port: 49718 },
      device: { ...initial.device, linked_failure_policy: "continue_healthy", intiface_server_address: "ws://127.0.0.1:23456" },
      motion: { ...initial.motion, reverse_direction: true },
    };
    view.rerender(<SettingsRoute />);
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));
    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes).toEqual({});

  });

  beforeEach(() => {
    app.hostAdministration = true;
    app.hasState = true;
    app.device = undefined;
    app.settings = undefined;
    vi.clearAllMocks();
    setLocaleForTest("en", english);
    app.hash = "#/settings/diagnostics";
    app.refresh.mockReset();
    app.show.mockReset();
    getSettings.mockReset();
    saveSettings.mockReset();
    resetSettings.mockReset();
    saveSettings.mockResolvedValue({ settings: settings("normal") });
    resetSettings.mockResolvedValue({ settings: settings("normal") });
  });

  it("waits for capabilities when settings arrive before the backend snapshot", async () => {
    app.hasState = false;
    app.hash = "#/settings/model";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    const view = render(<SettingsRoute />);
    await waitFor(() => expect(getSettings).toHaveBeenCalled());
    expect(screen.getByText("Loading settings…")).toBeInTheDocument();
    expect(api.llmModels).not.toHaveBeenCalled();
    app.hasState = true;
    app.hostAdministration = false;
    view.rerender(<SettingsRoute />);
    expect(screen.getByText("Own sign-ins fixture")).toBeInTheDocument();
    expect(api.llmModels).not.toHaveBeenCalled();
  });

  it("opens account settings without waiting for or fetching host configuration", () => {
    app.hash = "#/settings/access/security";
    getSettings.mockImplementationOnce(() => new Promise(() => undefined));
    render(<SettingsRoute />);
    expect(screen.getByText("Own sign-ins fixture")).toBeInTheDocument();
    expect(getSettings).not.toHaveBeenCalled();
    expect(screen.queryByRole("button", { name: "Save settings" })).not.toBeInTheDocument();
  });

  it("preserves an unsaved host-settings draft while visiting account settings", async () => {
    app.hash = "#/settings/voice";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    const view = render(<SettingsRoute />);
    fireEvent.change(await screen.findByLabelText("Reference transcript fixture"), { target: { value: "unsaved reference draft" } });
    app.hash = "#/settings/access/security"; view.rerender(<SettingsRoute />);
    expect(screen.getByText("Own sign-ins fixture")).toBeInTheDocument();
    app.hash = "#/settings/voice"; view.rerender(<SettingsRoute />);
    expect(screen.getByLabelText("Reference transcript fixture")).toHaveValue("unsaved reference draft");
    expect(getSettings).toHaveBeenCalledOnce();
  });

  it.each(["#/settings/model", "#/settings/diagnostics", "#/settings/voice"])("keeps own sign-ins accessible from an operator bookmark at %s", async (hash) => {
    app.hostAdministration = false;
    app.hash = hash;
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);
    expect(await screen.findByText("Host settings and diagnostics are managed by an administrator.")).toBeInTheDocument();
    expect(screen.getByText("Own sign-ins fixture")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save settings" })).not.toBeInTheDocument();
    expect(api.llmModels).not.toHaveBeenCalled();
    expect(api.promptComposition).not.toHaveBeenCalled();
    expect(screen.queryByRole("textbox", { name: "Reference transcript fixture" })).not.toBeInTheDocument();
  });

  it("keeps unsaved voice edits after activation and saves with the new runtime root", async () => {
    app.hash = "#/settings/voice";
    const initial = settings("normal");
    initial.voice.tts_provider = "faster_qwen3_tts";
    initial.voice.tts_module_root = "old-runtime";
    initial.voice.tts_reference_text = "Original transcript.";
    const installed = { ...initial, voice: { ...initial.voice, tts_module_root: "new-runtime" } };
    getSettings.mockResolvedValueOnce({ settings: initial }).mockResolvedValue({ settings: installed });
    render(<SettingsRoute />);
    const transcript = await screen.findByRole("textbox", { name: "Reference transcript fixture" });
    fireEvent.change(transcript, { target: { value: "My unsaved transcript." } });
    fireEvent.click(screen.getByRole("button", { name: "Complete module update fixture" }));
    await waitFor(() => expect(getSettings).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.getByRole("button", { name: "Save settings" })).toBeEnabled());
    expect(transcript).toHaveValue("My unsaved transcript.");
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));
    await waitFor(() => expect(saveSettings).toHaveBeenCalledWith(expect.objectContaining({
      changes: { voice: { tts_reference_text: "My unsaved transcript." } },
    })));
  });

  it("persists interface language and remote sidebar visibility together", async () => {
    app.hash = "#/settings/general";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    const language = await screen.findByRole("combobox", { name: "Language" });
    expect(language).toHaveValue("en");
    expect(screen.getByRole("option", { name: "Português (Brasil)" })).toHaveValue("pt-BR");
    expect(screen.getByRole("checkbox", { name: "Show Remote in sidebar" })).toBeChecked();
    fireEvent.click(screen.getByRole("checkbox", { name: "Show Remote in sidebar" }));
    fireEvent.change(language, { target: { value: "ja" } });
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.ui).toEqual({
      locale: "ja",
      show_remote_navigation: false,
    });
  });


  it("lists backend-supported themes and persists the selected palette", async () => {
    app.hash = "#/settings/general";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    const themeMenu = await screen.findByText("Theme", { selector: "summary" });
    expect(screen.getByRole("radio", { name: /Steel Azure/ })).not.toBeVisible();
    fireEvent.click(themeMenu);
    const steel = await screen.findByRole("radio", { name: /Steel Azure/ });
    expect(steel).toBeChecked();
    expect(screen.getAllByRole("radio")).toHaveLength(3);
    expect(screen.queryByRole("radio", { name: "Forest Brass" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("radio", { name: "Midnight Gold" }));
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.ui).toEqual({
      theme: "midnight-gold",
    });
  });

  it("keeps autonomous Edge message-only by default and saves an explicit opt-in", async () => {
    app.hash = "#/settings/general";
    const initial = settings("normal");
    getSettings.mockResolvedValue({settings:{...initial,autopilot:{...initial.autopilot,allow_edge_controls:false}}});
    render(<SettingsRoute/>);
    const field = await screen.findByRole("combobox",{name:"When the model can use Edge now or Pause"});
    expect(field).toHaveValue("message");
    fireEvent.change(field,{target:{value:"autopilot"}});
    fireEvent.click(screen.getByRole("button",{name:"Save settings"}));
    await waitFor(()=>expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.autopilot).toEqual({allow_edge_controls:true});
  });

  it("uses quiet notification defaults and persists category changes", async () => {
    app.hash = "#/settings/general";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    expect(await screen.findByRole("checkbox", { name: /Routine app feedback/ })).not.toBeChecked();
    expect(screen.getByRole("checkbox", { name: /Core and device status/ })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: /Library and media tasks/ })).not.toBeChecked();
    expect(screen.getByRole("checkbox", { name: /Voice worker alerts/ })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: /Software updates/ })).toBeChecked();

    fireEvent.click(screen.getByRole("checkbox", { name: /Library and media tasks/ }));
    fireEvent.click(screen.getByRole("checkbox", { name: /Software updates/ }));
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.ui?.notification_categories).toEqual(["system", "voice", "library"]);
  });

  it("does not overwrite immediate playback filters from a stale settings draft", async () => {
    app.hash = "#/settings/general";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    fireEvent.click(await screen.findByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes).not.toHaveProperty("media");
  });

  it("localizes settings navigation and chat option labels", async () => {
    setLocaleForTest("ja", japanese);
    getSettings.mockResolvedValue({ settings: settings("normal") });

    app.hash = "#/settings/general";
    const generalView = render(<SettingsRoute />);
    expect(await screen.findByRole("link", { name: "一般" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: japanese.Devices })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "メディアライブラリ" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: japanese.Chat })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "診断" })).toBeInTheDocument();
    generalView.unmount();

    app.hash = "#/settings/prompts";
    render(<SettingsRoute />);
    expect(await screen.findByRole("option", { name: "実用（中立的なアシスタント）" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "プロンプトとメモリ" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "ペニス" })).toBeInTheDocument();
  });

  it("keeps Settings > Devices to one card layer", async () => {
    app.hash = "#/settings/devices";
    app.settings = settings("normal");
    const view = render(<SettingsRoute />);

    await screen.findByRole("heading", { level: 2, name: "Devices" });
    const panel = view.container.querySelector(".panel");
    expect(panel).not.toBeNull();
    expect(panel?.querySelector(":scope > h2.section-title")).toHaveTextContent("Devices");
    expect(panel?.querySelectorAll(".group .group")).toHaveLength(0);
    expect(panel?.querySelectorAll(":scope > label.field, :scope > label.toggle-line")).toHaveLength(0);
  });

  it("uses one top-level card layer for model settings", async () => {
    app.hash = "#/settings/model";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    const view = render(<SettingsRoute />);

    await screen.findByRole("heading", { level: 3, name: "Model" });
    await screen.findByRole("alert");
    const panel = view.container.querySelector(".panel");
    expect(panel).not.toBeNull();
    expect(panel?.querySelector(":scope > h2.section-title")).toHaveTextContent("Chat");
    expect(screen.getByRole("region", { name: "Model roles" })).toBeInTheDocument();
    const models = screen.getByRole("region", { name: "Models" });
    expect(within(models).getByRole("button", { name: "Close · Local model" })).toBeInTheDocument();
    expect(panel?.querySelectorAll(".group .group")).toHaveLength(0);
    // Reply length and the motion mode have one home each, outside the model tab.
    expect(screen.queryByRole("group", { name: "Motion generation" })).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "Reply length" })).not.toBeInTheDocument();
  });

  it("saves managed llama.cpp context size through the shared dirty form", async () => {
    app.hash = "#/settings/model";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    const contextSize = await screen.findByRole("combobox", { name: "Context" });
    expect(contextSize).toHaveValue("32768");
    expect(contextSize).toHaveAccessibleDescription("Simple needs at least 16K. Larger contexts use more RAM and VRAM. Applied after Save.");
    fireEvent.change(contextSize, { target: { value: "65536" } });
    expect(screen.getByText("Save settings to check this configuration.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.llm?.llama_cpp_context_size).toBe(65536);
    expect(app.refresh).toHaveBeenCalledOnce();
  });

  it("reloads the routed form after factory reset before it can be saved again", async () => {
    let current = settings("trace");
    getSettings.mockImplementation(async () => ({ settings: current }));
    resetSettings.mockImplementation(async () => {
      current = settings("normal");
      return { settings: current };
    });
    render(<SettingsRoute />);
    expect(await screen.findByRole("combobox", { name: "Diagnostics verbosity" })).toHaveValue("trace");

    fireEvent.click(screen.getByRole("button", { name: "Reset all settings" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm reset all settings" }));

    await waitFor(() => expect(screen.getByRole("combobox", { name: "Diagnostics verbosity" })).toHaveValue("normal"));
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));
    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes).toEqual({});
  });

  it("renders a persistent first-load error and recovers through Retry", async () => {
    getSettings
      .mockRejectedValueOnce(new Error("settings database unavailable"))
      .mockResolvedValueOnce({ settings: settings("normal") });

    render(<SettingsRoute />);

    expect(await screen.findByRole("alert")).toHaveTextContent("settings database unavailable");
    expect(screen.queryByText("Loading settings…")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));

    await waitFor(() => expect(screen.getByRole("combobox", { name: "Diagnostics verbosity" })).toHaveValue("normal"));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("deduplicates Save while the first settings request is pending", async () => {
    getSettings.mockResolvedValue({ settings: settings("normal") });
    let release!: (value: { settings: PublicSettings }) => void;
    saveSettings.mockImplementation(() => new Promise((resolve) => { release = resolve; }));
    render(<SettingsRoute />);
    const button = await screen.findByRole("button", { name: "Save settings" });

    fireEvent.click(button);
    fireEvent.click(button);

    expect(saveSettings).toHaveBeenCalledOnce();
    release({ settings: settings("normal") });
    await waitFor(() => expect(screen.getByRole("button", { name: "Save settings" })).toBeEnabled());
  });

  it("applies reset defaults when runtime teardown reports a partial failure", async () => {
    getSettings.mockResolvedValue({ settings: settings("trace") });
    resetSettings.mockRejectedValue(Object.assign(
      new Error("Settings were reset, but the active runtime could not be stopped."),
      { body: { settings: settings("normal") } },
    ));
    render(<SettingsRoute />);
    expect(await screen.findByRole("combobox", { name: "Diagnostics verbosity" })).toHaveValue("trace");

    fireEvent.click(screen.getByRole("button", { name: "Reset all settings" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm reset all settings" }));

    await waitFor(() => expect(screen.getByRole("combobox", { name: "Diagnostics verbosity" })).toHaveValue("normal"));
    expect(app.show).toHaveBeenCalledWith(
      "Settings were reset, but the active runtime could not be stopped.",
      "error",
    );
  });

  it("makes clean-start behavior incompatible with retaining an unsaved draft", async () => {
    app.hash = "#/settings/chat";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    const startup = await screen.findByRole("combobox", { name: /When MagicHandy starts/ });
    const retain = screen.getByRole("checkbox", { name: /Keep an unsaved current chat/ });
    expect(retain).toBeEnabled();

    fireEvent.change(startup, { target: { value: "new" } });
    expect(retain).not.toBeChecked();
    expect(retain).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.chat).toEqual({
      startup_behavior: "new",
    });
  });

  it("persists the selected chat voice from the prompts section", async () => {
    app.hash = "#/settings/prompts";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    const voice = await screen.findByRole("combobox", { name: /Chat voice/ });
    expect(voice).toHaveValue("utility");
    fireEvent.change(voice, { target: { value: "explicit" } });
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.llm?.chat_voice).toBe("explicit");
  });

  it("persists anatomy and persona prompt context", async () => {
    app.hash = "#/settings/prompts";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    const anatomy = await screen.findByRole("combobox", { name: /User anatomy/ });
    expect(screen.queryByRole("textbox", { name: /Custom anatomy wording/ })).not.toBeInTheDocument();
    fireEvent.change(anatomy, { target: { value: "custom" } });
    const custom = screen.getByRole("textbox", { name: /Custom anatomy wording/ });
    const persona = screen.getByRole("textbox", { name: /Persona description/ });
    fireEvent.change(custom, { target: { value: "😀".repeat(121) } });
    fireEvent.change(persona, { target: { value: "😀".repeat(501) } });
    expect(custom).toHaveValue("😀".repeat(120));
    expect(persona).toHaveValue("😀".repeat(500));
    fireEvent.change(custom, { target: { value: "chosen wording" } });
    fireEvent.change(persona, { target: { value: "An energetic partner" } });
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.llm).toMatchObject({
      user_anatomy: "custom",
      custom_anatomy: "chosen wording",
      persona_description: "An energetic partner",
    });
  });

  it("persists the opt-in video script speed limit", async () => {
    app.hash = "#/settings/media";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    const toggle = await screen.findByRole("checkbox", { name: /Apply motion speed limit to video scripts/ });
    fireEvent.click(toggle);
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.motion?.apply_video_speed_limit).toBe(true);
  });

  it.each(["#/settings/model", "#/settings/chat/model", "#/settings/prompts", "#/settings/chat/prompts"])("keeps %s inside the consolidated Chat settings", async (hash) => {
    app.hash = hash;
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);
    const navigation = await screen.findByRole("navigation", { name: "Settings sections" });
    expect(within(navigation).getAllByRole("link")).toHaveLength(7);
    expect(within(navigation).queryByRole("link", { name: "Model" })).not.toBeInTheDocument();
    expect(within(navigation).queryByRole("link", { name: "Prompts & memory" })).not.toBeInTheDocument();
    expect(within(navigation).getByRole("link", { name: "Chat" })).toHaveAttribute("aria-current", "page");
    const chat = screen.getByRole("navigation", { name: "Chat sections" });
    expect(within(chat).getAllByRole("link")).toHaveLength(3);
    const label = hash.endsWith("model") ? "Model" : "Prompts & memory";
    expect(within(chat).getByRole("link", { name: label })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("heading", { name: label, level: 3 })).toBeInTheDocument();
  });

  it("keeps one draft and one Save across Chat sections without refetching host settings", async () => {
    app.hash = "#/settings/chat/conversation";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    const view = render(<SettingsRoute />);
    fireEvent.change(await screen.findByLabelText(/When MagicHandy starts/), { target: { value: "new" } });
    app.hash = "#/settings/chat/prompts"; view.rerender(<SettingsRoute />);
    fireEvent.change(await screen.findByLabelText(/Chat voice/), { target: { value: "warm" } });
    app.hash = "#/settings/chat/model"; view.rerender(<SettingsRoute />);
    expect(await screen.findByRole("heading", { name: "Model", level: 3 })).toBeInTheDocument();
    expect(getSettings).toHaveBeenCalledOnce();
    expect(screen.getAllByRole("button", { name: "Save settings" })).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));
    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.chat?.startup_behavior).toBe("new");
    expect(saveSettings.mock.calls[0][0].changes.llm?.chat_voice).toBe("warm");
  });

  it("opens conversation for an unknown Chat child without adding a sidebar to General", async () => {
    app.hash = "#/settings/chat/unknown";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    const view = render(<SettingsRoute />);
    expect(await screen.findByLabelText(/When MagicHandy starts/)).toBeInTheDocument();
    app.hash = "#/settings/general"; view.rerender(<SettingsRoute />);
    expect(screen.queryByRole("navigation", { name: "Chat sections" })).not.toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Access sections" })).not.toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Language" })).toBeInTheDocument();
  });

  it("persists startup and missing-file scan policy", async () => {
    app.hash = "#/settings/media";
    getSettings.mockResolvedValue({ settings: settings("normal") });
    render(<SettingsRoute />);

    const autoScan = await screen.findByRole("checkbox", { name: /Scan library when MagicHandy starts/ });
    const removeMissing = screen.getByRole("checkbox", { name: /Remove missing catalog entries/ });
    expect(autoScan).not.toBeChecked();
    expect(removeMissing).toBeChecked();
    fireEvent.click(autoScan);
    fireEvent.click(removeMissing);
    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettings).toHaveBeenCalledOnce());
    expect(saveSettings.mock.calls[0][0].changes.media).toMatchObject({
      auto_scan_on_startup: true,
      remove_missing_on_scan: false,
    });
  });

  it("reconciles an ASR upgrade that completes while viewing another Settings section", async () => {
    app.hash = "#/settings/voice";
    const before = settings("normal");
    before.voice.asr_provider = "parakeet_managed";
    before.voice.asr_local_model = "";
    const after = {
      ...before,
      voice: {
        ...before.voice,
        asr_provider: "speech_local",
        asr_local_model: "cohere_transcribe_2_q4",
        asr_device: "gpu",
      },
    };
    app.settings = before;
    getSettings.mockResolvedValueOnce({ settings: before }).mockResolvedValue({ settings: after });

    const view = render(<SettingsRoute />);
    expect(await screen.findByTestId("asr-provider-fixture")).toHaveTextContent("parakeet_managed/");
    fireEvent.change(screen.getByLabelText("Reference transcript fixture"), { target: { value: "keep my edit" } });

    // Navigate away from Voice (unmounting SpeechModelUpgrade), then receive the
    // backend snapshot update after activation completes.
    app.hash = "#/settings/general";
    view.rerender(<SettingsRoute />);
    app.settings = after;
    view.rerender(<SettingsRoute />);

    await waitFor(() => expect(getSettings).toHaveBeenCalledTimes(2));

    app.hash = "#/settings/voice";
    view.rerender(<SettingsRoute />);
    expect(await screen.findByTestId("asr-provider-fixture")).toHaveTextContent("speech_local/cohere_transcribe_2_q4");
    expect(screen.getByLabelText("Reference transcript fixture")).toHaveValue("keep my edit");
    expect(screen.getByRole("button", { name: "Save settings" })).toBeEnabled();
  });

  it("recovers loading and Save enabled if navigating to Access interrupts an in-flight load(true)", async () => {
    app.hash = "#/settings/voice";
    const before = settings("normal");
    before.voice.asr_provider = "parakeet_managed";
    const after = {
      ...before,
      voice: {
        ...before.voice,
        asr_provider: "speech_local",
        asr_local_model: "cohere_transcribe_2_q4",
        asr_device: "gpu",
      },
    };
    let resolveInterrupted: ((value: { settings: PublicSettings }) => void) | undefined;
    getSettings
      .mockResolvedValueOnce({ settings: before })
      .mockImplementationOnce(() => new Promise((resolve) => { resolveInterrupted = resolve; }))
      .mockResolvedValue({ settings: after });

    const view = render(<SettingsRoute />);
    expect(await screen.findByTestId("asr-provider-fixture")).toHaveTextContent("parakeet_managed/");

    // Start load(true), then immediately leave for Access before it resolves.
    fireEvent.click(screen.getByRole("button", { name: "Complete module update fixture" }));
    await waitFor(() => expect(getSettings).toHaveBeenCalledTimes(2));

    app.hash = "#/settings/access/security";
    view.rerender(<SettingsRoute />);
    expect(screen.getByText("Own sign-ins fixture")).toBeInTheDocument();

    // Settle the invalidated in-flight request while away, then return to Voice.
    resolveInterrupted?.({ settings: after });
    app.hash = "#/settings/voice";
    view.rerender(<SettingsRoute />);

    await waitFor(() => expect(getSettings).toHaveBeenCalledTimes(3));
    expect(await screen.findByTestId("asr-provider-fixture")).toHaveTextContent("speech_local/cohere_transcribe_2_q4");
    await waitFor(() => expect(screen.getByRole("button", { name: "Save settings" })).toBeEnabled());
  });
});
