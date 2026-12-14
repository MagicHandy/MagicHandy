// Easy Setup's backend-authoritative verdict for this machine. Reasons are
// stable codes the browser words in the user's language.
export type LocalASRModel = "cohere_transcribe_2_q4" | "parakeet_v3_q8";
export type ASRDevice = "auto" | "gpu" | "cpu";
export type ASRChoice = "none" | "parakeet_legacy" | LocalASRModel;

export function isLocalASRModel(value: string | undefined): value is LocalASRModel {
  return value === "cohere_transcribe_2_q4" || value === "parakeet_v3_q8";
}

export function isASRDevice(value: string | undefined): value is ASRDevice {
  return value === "auto" || value === "gpu" || value === "cpu";
}

export interface SetupRequirement {
  status: "met" | "partial" | "unmet";
  reason: string;
  // Free disk space the feature still needs, in bytes.
  bytes: number;
  vram_mib?: number;
  min_vram_mib?: number;
}

export interface SetupASROption {
  model: LocalASRModel | string;
  name: string;
  summary: string;
  device: "gpu" | "cpu" | string;
  installed: boolean;
  download_size: string;
  download_bytes?: number;
  license: string;
  model_license: string;
  vram_mib: number;
  ram_mib: number;
  supports_cjk: boolean;
  supported_app_languages?: string[];
  requirement: SetupRequirement;
}

export interface SetupASRModelCatalog {
  id: LocalASRModel | string;
  name: string;
  summary: string;
  model: string;
  runner_version: string;
  runner_license: string;
  model_license: string;
  download_size: string;
  size_bytes: number;
  download_bytes?: number;
  vram_mib: number;
  ram_mib: number;
  supports_cjk: boolean;
  supported_app_languages?: string[];
  languages?: string[];
}

export interface SetupASRVramBudget {
  available_vram_mib: number;
  chat_vram_mib: number;
  tts_vram_mib: number;
  desktop_reserve_mib: number;
  spare_vram_mib: number;
}

export interface SetupAssessment {
  free_disk_bytes: number;
  chat: SetupRequirement;
  voice_output: SetupRequirement;
  voice_input: SetupRequirement;
  model_id?: string;
  model_installed_id?: string;
  model_name?: string;
  runtime_backend: "cpu" | "cuda";
  voice_module: string;
  voice_device: "cpu" | "cuda";
  voice_options?: SetupVoiceOption[];
  asr_model?: LocalASRModel | string;
  asr_device?: "gpu" | "cpu" | string;
  asr_options?: SetupASROption[];
  asr_vram_budget?: SetupASRVramBudget;
}

export interface SetupVoiceMemory {
  status: "fits" | "insufficient" | "unknown" | "cpu";
  llm_known: boolean;
  llm_vram_mib: number;
  voice_vram_mib: number;
  reserve_mib: number;
  required_mib: number;
  available_mib: number;
}

export interface SetupVoiceOption {
  module: "faster-qwen3-tts" | "chatterbox";
  device: "cpu" | "cuda";
  requirement: SetupRequirement;
  memory: SetupVoiceMemory;
}

export interface VoiceASRBudget {
  cpu_threads: number;
  ram_mib: number;
  nvidia: boolean;
  gpu_name?: string;
  available_vram_mib: number;
  chat_vram_mib: number;
  tts_vram_mib: number;
  desktop_reserve_mib: number;
  spare_vram_mib: number;
  vram_known: boolean;
  free_disk_bytes: number;
  required_bytes: number;
  download_bytes: number;
  effective_language: string;
  fits_gpu: boolean;
  fits_spec: boolean;
  disk_checked?: boolean;
  disk_sufficient: boolean;
}

export type VoiceASRUpgradeAction = "none" | "upgrade" | "update" | "switch_lighter";
export type VoiceASRUpgradeReason =
  | "up_to_date"
  | "legacy_upgrade"
  | "locale_upgrade"
  | "higher_accuracy_fits"
  | "runtime_update"
  | "budget_recommends_lighter";

export interface VoiceASRUpgrade {
  checked: boolean;
  available: boolean;
  supported: boolean;
  install_state?: "missing" | "incomplete" | "verified" | "unsupported" | string;
  unsupported_reason?: "platform" | "vulkan_missing" | "worker_missing" | string;
  id?: string;
  action?: VoiceASRUpgradeAction | string;
  reason?: VoiceASRUpgradeReason | string;
  current_provider?: string;
  current_model?: string;
  current_device?: string;
  recommended_provider?: string;
  recommended_model?: LocalASRModel | string;
  recommended_model_name?: string;
  recommended_device?: "gpu" | "cpu" | string;
  target_device?: "auto" | "gpu" | "cpu" | string;
  runner_version?: string;
  budget?: VoiceASRBudget;
  busy?: boolean;
  last_activated_job_id?: string;
  job?: SetupJob;
}

export interface SetupJob {
  retry_available?: boolean;
  id: string;
  kind: "llama_runtime" | "parakeet" | "speech_asr" | "asr_upgrade" | "voice_module" | string;
  module: string;
  device: string;
  status: "queued" | "running" | "complete" | "failed" | "cancelled" | string;
  phase?: string;
  upgrade_id?: string;
  committed?: boolean;
  message: string;
  output?: string;
  output_truncated?: boolean;
  steps?: Array<{
    id: string;
    label: string;
    status: "queued" | "running" | "complete" | "failed" | "cancelled" | string;
    message?: string;
    model?: string;
    device?: string;
  }>;
  completed_steps?: number;
  total_steps?: number;
  bytes_completed?: number;
  bytes_total?: number;
  started_at: string;
  updated_at: string;
}

export interface SetupInstallPlan {
  llama?: { backend: "auto" | "cpu" | "cuda" };
  model?: { catalog_id: string };
  voice?: { module: string; device: "cpu" | "cuda"; auto_launch: boolean; reference?: { wav: string; transcript: string } };
  asr?: { model: LocalASRModel; device?: ASRDevice };
  parakeet: boolean;
  enable_voice?: boolean;
}

export interface SetupVoiceModule {
  id: "faster-qwen3-tts" | "chatterbox" | string;
  name: string;
  provider: string;
  summary: string;
  license: string;
  model: string;
  model_license: string;
  python_version: string;
  disk_estimate: string;
  supported_devices: string[];
  recommended_for_nvidia: boolean;
  ready_after_install?: boolean;
  reference_requirement: string;
  source_url: string;
  source_revision: string;
  port: number;
}

export interface SetupStatus {
  required: boolean;
  data_dir: string;
  hardware: {
    platform: string;
    nvidia: boolean;
    cuda: boolean;
    vulkan_loader?: boolean;
    gpu_name?: string;
    vram_mib?: string;
    cpu_threads?: number;
    ram_mib?: number;
  };
  voice_modules: SetupVoiceModule[];
  llama_runtime: {
    name: string;
    summary: string;
    license: string;
    source_version: string;
    disk_estimate: string;
    build_dependencies: string[];
    backends: Array<"auto" | "cpu" | "cuda">;
  };
  parakeet: {
    name: string;
    summary: string;
    runner_license: string;
    model_license: string;
    download_size: string;
    runner_version: string;
    model: string;
    preselected: boolean;
  };
  asr_models?: SetupASRModelCatalog[];
  installation?: SetupJob;
  assessment?: SetupAssessment;
  scripts_present: boolean;
  helpers: { llama: boolean; parakeet: boolean; asr?: boolean; voice: boolean };
}
