import { useState } from "react";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { EasySetupStep } from "../components/EasySetupStep";
import { VoiceStep } from "../components/SetupSteps";
import { VoiceSettingsPanel } from "../components/VoiceSettingsPanel";
import type { PublicSettings, SetupStatus } from "../api/types";
import { api } from "../api/client";

const mockedUseAppState = vi.fn();
vi.mock("../state/app-state", () => ({
  useAppState: () => mockedUseAppState(),
  useToast: () => ({ show: vi.fn() }),
}));
vi.mock("../state/voice-playback", () => ({
  useVoicePlayback: () => ({ queueSpeech: vi.fn() }),
}));

afterEach(() => {
  vi.restoreAllMocks();
});

const curatedSetup: SetupStatus = {
  required: true,
  data_dir: "C:\\data",
  hardware: { platform: "windows/amd64", nvidia: true, cuda: true, vulkan_loader: true, gpu_name: "RTX 5070 Ti", vram_mib: "16303", cpu_threads: 24, ram_mib: 32768 },
  voice_modules: [
    {
      id: "chatterbox",
      name: "Chatterbox Turbo",
      provider: "chatterbox_tts",
      summary: "A smaller GPU budget.",
      license: "MIT",
      model: "chatterbox-turbo",
      model_license: "MIT",
      python_version: "3.10",
      disk_estimate: "6 GiB",
      supported_devices: ["cpu", "cuda"],
      recommended_for_nvidia: false,
      ready_after_install: true,
      reference_requirement: "",
      source_url: "",
      source_revision: "",
      port: 8992,
    },
  ],
  llama_runtime: { name: "Managed llama.cpp", summary: "", license: "MIT", source_version: "v1", disk_estimate: "", build_dependencies: [], backends: ["auto", "cpu", "cuda"] },
  parakeet: { name: "Parakeet", summary: "", runner_license: "MIT", model_license: "CC-BY-4.0", download_size: "646 MiB", runner_version: "v0.4.0", model: "TDT", preselected: false },
  asr_models: [
    {
      id: "cohere_transcribe_2_q4",
      name: "Cohere Transcribe 2.0",
      summary: "Best accuracy for conversation. Supports all five app languages.",
      model: "Cohere Transcribe 2.0 2.1B Q4_K + Silero VAD",
      runner_version: "speech.cpp v0.18.0",
      runner_license: "MIT",
      model_license: "Apache-2.0",
      download_size: "1.17 GiB",
      size_bytes: 1223161888,
      download_bytes: 1254593234,
      vram_mib: 1536,
      ram_mib: 1536,
      supports_cjk: true,
      supported_app_languages: ["en", "es", "pt", "ja", "zh"],
    },
    {
      id: "parakeet_v3_q8",
      name: "Parakeet v3",
      summary: "Smaller, faster model for English, Spanish, and Portuguese.",
      model: "Parakeet TDT 0.6B v3 Q8_0 + Silero VAD",
      runner_version: "speech.cpp v0.18.0",
      runner_license: "MIT",
      model_license: "CC-BY-4.0",
      download_size: "670 MiB",
      size_bytes: 668107680,
      download_bytes: 699539026,
      vram_mib: 1024,
      ram_mib: 1024,
      supports_cjk: false,
      supported_app_languages: ["en", "es", "pt"],
    },
  ],
  assessment: {
    free_disk_bytes: 200 * 2 ** 30,
    chat: { status: "met", reason: "gpu_fits", bytes: 8 * 2 ** 30, vram_mib: 8144, min_vram_mib: 10240 },
    voice_output: { status: "met", reason: "gpu", bytes: 6 * 2 ** 30 },
    voice_input: { status: "met", reason: "gpu", bytes: 1400 * 2 ** 20, vram_mib: 1536 },
    model_id: "gemma4",
    runtime_backend: "cuda",
    voice_module: "chatterbox",
    voice_device: "cuda",
    asr_model: "cohere_transcribe_2_q4",
    asr_device: "gpu",
    asr_options: [
      {
        model: "cohere_transcribe_2_q4",
        name: "Cohere Transcribe 2.0",
        summary: "Best accuracy for conversation.",
        device: "gpu",
        installed: false,
        download_size: "1.17 GiB",
        download_bytes: 1254593234,
        license: "MIT",
        model_license: "Apache-2.0",
        vram_mib: 1536,
        ram_mib: 1536,
        supports_cjk: true,
        supported_app_languages: ["en", "es", "pt", "ja", "zh"],
        requirement: { status: "met", reason: "gpu", bytes: 1400 * 2 ** 20, vram_mib: 1536 },
      },
      {
        model: "parakeet_v3_q8",
        name: "Parakeet v3",
        summary: "Smaller, faster model.",
        device: "gpu",
        installed: false,
        download_size: "670 MiB",
        download_bytes: 699539026,
        license: "MIT",
        model_license: "CC-BY-4.0",
        vram_mib: 1024,
        ram_mib: 1024,
        supports_cjk: false,
        supported_app_languages: ["en", "es", "pt"],
        requirement: { status: "met", reason: "gpu", bytes: 800 * 2 ** 20, vram_mib: 1024 },
      },
    ],
  },
  scripts_present: true,
  helpers: { llama: true, parakeet: true, asr: true, voice: true },
};

const baseSettings = {
  version: 1,
  server: { port: 49717 },
  ui: { locale: "en", setup_completed: false },
  device: { hsp_dispatch_owner: "cloud_rest", connection_key_set: false },
  motion: { speed_min_percent: 10, speed_max_percent: 80, stroke_min_percent: 0, stroke_max_percent: 100, reverse_direction: false, apply_video_speed_limit: false, style: "balanced", handy_model: "handy_original" },
  autopilot: { enabled: false },
  llm: { provider: "llama_cpp", llama_cpp_mode: "managed", model: "gemma4", prompt_set: "magichandy_motion_v1", chat_voice: "utility" },
  voice: {
    enabled: true,
    tts_provider: "none",
    asr_provider: "speech_local",
    asr_local_model: "cohere_transcribe_2_q4",
    asr_device: "auto",
    asr_language: "",
    tts_auto_launch: false,
    tts_seed: 1337,
    tts_seed_mode: "fixed",
    tts_tone_preset: "natural",
    parakeet_source: "app_managed",
    input_mode: "hands_free",
    input_sensitivity: 55,
    input_silence_ms: 900,
    input_noise_suppression: true,
    input_audio_processing: "auto",
  },
  diagnostics: { verbosity: "normal" },
  options: {
    asr_providers: ["none", "speech_local", "parakeet_managed", "openai_compatible", "custom"],
    asr_local_models: ["cohere_transcribe_2_q4", "parakeet_v3_q8"],
    asr_devices: ["auto", "gpu", "cpu"],
    tts_providers: ["none"],
  },
} as unknown as PublicSettings;

describe("Curated local speech.cpp ASR UI", () => {
  it("shows both speech models in Easy Setup with shared radio group name", () => {
    const setASRChoice = vi.fn();
    render(
      <EasySetupStep
        setup={curatedSetup}
        settings={baseSettings}
        catalog={null}
        voiceChoice="none"
        voiceInput={true}
        asrChoice="cohere_transcribe_2_q4"
        connectionKey=""
        locked={false}
        qwenReference={{ wav: "", transcript: "", later: false, locked: false, setWAV: vi.fn(), setTranscript: vi.fn(), setLater: vi.fn() }}
        aiSetup={null}
        useLocalAI={true}
        chatEnabled={true}
        setChatVoice={vi.fn()}
        setVoiceOutput={vi.fn()}
        setVoiceChoice={vi.fn()}
        setVoiceInput={vi.fn()}
        setASRChoice={setASRChoice}
        setConnectionKey={vi.fn()}
      />,
    );

    const cohereRadio = screen.getByRole("radio", { name: /Cohere Transcribe 2\.0/ }) as HTMLInputElement;
    const parakeetRadio = screen.getByRole("radio", { name: /Parakeet v3/ }) as HTMLInputElement;
    expect(cohereRadio).toBeChecked();
    expect(cohereRadio.name).toBeTruthy();
    expect(cohereRadio.name).toBe(parakeetRadio.name);
    expect(screen.getByText("Recommended")).toBeInTheDocument();
    fireEvent.click(parakeetRadio);
    expect(setASRChoice).toHaveBeenCalledWith("parakeet_v3_q8");
  });

  it("distinguishes TTS and ASR device labels, disables unavailable models, and offers CJK switch action", () => {
    const setASRChoice = vi.fn();
    const setASRDevice = vi.fn();
    const cjkSetup: SetupStatus = {
      ...curatedSetup,
      assessment: {
        ...curatedSetup.assessment!,
        asr_options: [
          curatedSetup.assessment!.asr_options![0],
          {
            ...curatedSetup.assessment!.asr_options![1],
            requirement: { status: "partial", reason: "locale_unsupported", bytes: 800 * 2 ** 20 },
          },
        ],
      },
    };
    const setParakeetSelected = vi.fn();
    render(
      <VoiceStep
        setup={cjkSetup}
        choice="chatterbox"
        device="cuda"
        autoLaunch={true}
        enableAfterInstall={true}
        parakeetSelected={true}
        asrChoice="parakeet_v3_q8"
        asrDevice="gpu"
        locked={false}
        setChoice={vi.fn()}
        setDevice={vi.fn()}
        setAutoLaunch={vi.fn()}
        setEnableAfterInstall={vi.fn()}
        setParakeetSelected={setParakeetSelected}
        setASRChoice={setASRChoice}
        setASRDevice={setASRDevice}
      />,
    );

    expect(screen.getByRole("combobox", { name: "Speech output device" })).toBeInTheDocument();
    fireEvent.change(screen.getByRole("combobox", { name: "Speech recognition device" }), { target: { value: "cpu" } });
    expect(setASRDevice).toHaveBeenCalledWith("cpu");
    fireEvent.click(screen.getByRole("button", { name: "Use Cohere Transcribe 2.0" }));
    expect(setASRChoice).toHaveBeenCalledWith("cohere_transcribe_2_q4");
    // Must never invoke legacy boolean setter when setASRChoice is supplied (prevents P0.2 overwrite to parakeet_legacy).
    expect(setParakeetSelected).not.toHaveBeenCalled();
  });

  it("keeps the running Cohere worker controllable while installing an uninstalled draft Parakeet model", async () => {
    mockedUseAppState.mockReturnValue({ state: { settings: baseSettings } });
    vi.spyOn(api, "voiceStatus").mockResolvedValue({
      voice: {
        enabled: true,
        protocol_version: 1,
        workers: {
          asr: { role: "asr", state: "running", configured: true, model_state: "ready", queue_depth: 0, worker_queue_depth: 0 },
        },
        modules: {
          speech_local: {
            state: "ready",
            installed: true,
            worker_installed: true,
            runtime_installed: true,
            message: "Cohere Transcribe 2.0, speech.cpp runtime, and Silero VAD are installed.",
            models: {
              cohere_transcribe_2_q4: { state: "ready", installed: true, message: "Installed." },
              parakeet_v3_q8: { state: "missing", installed: false, download_bytes: 668107680, message: "Not installed." },
            },
          },
        },
      },
      requests: [],
    });
    vi.spyOn(api, "setupStatus").mockResolvedValue(curatedSetup);
    const installASR = vi.spyOn(api, "installSetupASR").mockResolvedValue({
      installation: { id: "asr-2", kind: "speech_asr", module: "parakeet_v3_q8", device: "auto", status: "running", message: "Downloading Parakeet v3...", started_at: "now", updated_at: "now" },
    });

    function StatefulHarness() {
      const [settings, setSettings] = useState(baseSettings);
      return (
        <VoiceSettingsPanel
          settings={settings}
          locked={false}
          dirty={settings.voice !== baseSettings.voice}
          patch={(changes) => setSettings((current) => ({ ...current, voice: { ...current.voice, ...changes } }))}
          newKey=""
          setNewKey={vi.fn()}
          clearKey={false}
          setClearKey={vi.fn()}
        />
      );
    }

    render(<StatefulHarness />);

    // Initially saved Cohere worker is running and Stop button is available.
    expect(await screen.findByRole("button", { name: "Stop" })).toBeEnabled();

    // Switch draft model to uninstalled Parakeet v3.
    fireEvent.change(screen.getByRole("combobox", { name: "Speech model" }), { target: { value: "parakeet_v3_q8" } });

    // Running Cohere worker MUST remain controllable (Stop still present!).
    expect(screen.getByRole("button", { name: "Stop" })).toBeEnabled();
    // Draft Parakeet download card appears and targets parakeet_v3_q8 directly!
    const installButton = await screen.findByRole("button", { name: "Install speech model" });
    fireEvent.click(installButton);
    await waitFor(() => expect(installASR).toHaveBeenCalledWith("parakeet_v3_q8", "auto"));
  });
});
