import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import type { VoiceASRBudget, VoiceASRUpgrade } from "../api/types";
import { SpeechModelUpgrade } from "./SpeechModelUpgrade";

const baseBudget: VoiceASRBudget = {
  cpu_threads: 24,
  ram_mib: 32768,
  nvidia: true,
  gpu_name: "RTX 5070 Ti",
  available_vram_mib: 16384,
  chat_vram_mib: 0,
  tts_vram_mib: 0,
  desktop_reserve_mib: 1024,
  spare_vram_mib: 15360,
  vram_known: true,
  free_disk_bytes: 20 * 1024 ** 3,
  required_bytes: 2 * 1024 ** 3,
  download_bytes: 1254593234,
  effective_language: "en",
  fits_gpu: true,
  fits_spec: true,
  disk_sufficient: true,
};

afterEach(() => {
  vi.restoreAllMocks();
});

describe("SpeechModelUpgrade", () => {
  it("shows Cohere GPU upgrade button for legacy Parakeet on a capable GPU host and triggers upgrade API", async () => {
    const upgradeASRModel = vi.spyOn(api, "upgradeASRModel").mockResolvedValue({
      installation: {
        id: "job-1",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "queued",
        message: "Cohere Transcribe 2.0 upgrade queued.",
        started_at: "2026-12-14T00:00:00Z",
        updated_at: "2026-12-14T00:00:00Z",
      },
    });
    const refresh = vi.fn().mockResolvedValue(undefined);
    const upgrade: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "upgrade-cohere-gpu",
      action: "upgrade",
      reason: "legacy_upgrade",
      current_provider: "parakeet_managed",
      current_model: "parakeet_legacy",
      recommended_provider: "speech_local",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: baseBudget,
    };

    render(<SpeechModelUpgrade upgrade={upgrade} locked={false} refresh={refresh} onComplete={vi.fn()} />);

    expect(screen.getByText("Speech model upgrade available")).toBeInTheDocument();
    expect(screen.getByText(/replaces legacy Parakeet/i)).toBeInTheDocument();
    expect(screen.getByText(/24 CPU threads/i)).toBeInTheDocument();

    const button = screen.getByRole("button", { name: "Upgrade to Cohere Transcribe 2.0" });
    expect(button).toBeEnabled();
    fireEvent.click(button);

    await waitFor(() => expect(upgradeASRModel).toHaveBeenCalledWith("upgrade-cohere-gpu"));
    expect(refresh).toHaveBeenCalled();
  });

  it("shows Parakeet v3 upgrade button for legacy Parakeet on a constrained CPU host", () => {
    const upgrade: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "upgrade-parakeet-cpu",
      action: "upgrade",
      reason: "legacy_upgrade",
      current_provider: "parakeet_managed",
      recommended_model: "parakeet_v3_q8",
      recommended_model_name: "Parakeet v3",
      recommended_device: "cpu",
      budget: {
        ...baseBudget,
        cpu_threads: 4,
        ram_mib: 8192,
        nvidia: false,
        available_vram_mib: 0,
        spare_vram_mib: 0,
        fits_gpu: false,
        download_bytes: 699539026,
      },
    };

    render(<SpeechModelUpgrade upgrade={upgrade} locked={false} refresh={vi.fn()} onComplete={vi.fn()} />);
    expect(screen.getByRole("button", { name: "Upgrade to Parakeet v3" })).toBeEnabled();
    expect(screen.getByText(/4 CPU threads/i)).toBeInTheDocument();
  });

  it("shows Update speech model button when runtime/model files are outdated", () => {
    const upgrade: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "update-runtime",
      action: "update",
      reason: "runtime_update",
      current_provider: "speech_local",
      current_model: "cohere_transcribe_2_q4",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: baseBudget,
    };

    render(<SpeechModelUpgrade upgrade={upgrade} locked={false} refresh={vi.fn()} onComplete={vi.fn()} />);
    expect(screen.getByText("Speech model update available")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Update speech model" })).toBeEnabled();
  });

  it("shows Switch to Parakeet v3 when Cohere exceeds host spec budget", () => {
    const upgrade: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "switch-lighter",
      action: "switch_lighter",
      reason: "budget_recommends_lighter",
      current_provider: "speech_local",
      current_model: "cohere_transcribe_2_q4",
      recommended_model: "parakeet_v3_q8",
      recommended_model_name: "Parakeet v3",
      recommended_device: "cpu",
      budget: { ...baseBudget, cpu_threads: 4, ram_mib: 8192, nvidia: false, fits_gpu: false, fits_spec: false },
    };

    render(<SpeechModelUpgrade upgrade={upgrade} locked={false} refresh={vi.fn()} onComplete={vi.fn()} />);
    expect(screen.getByText("Lighter speech model recommended")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Switch to Parakeet v3" })).toBeEnabled();
  });

  it("disables upgrade button when Vulkan is missing, disk space is low, or settings are dirty", () => {
    const base: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: false,
      unsupported_reason: "vulkan_missing",
      id: "up-1",
      action: "upgrade",
      reason: "legacy_upgrade",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "cpu",
      budget: baseBudget,
    };

    const { rerender } = render(<SpeechModelUpgrade upgrade={base} locked={false} refresh={vi.fn()} onComplete={vi.fn()} />);
    expect(screen.getByText(/vulkan-1\.dll/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Upgrade to Cohere Transcribe 2.0" })).toBeDisabled();

    rerender(
      <SpeechModelUpgrade
        upgrade={{ ...base, supported: true, unsupported_reason: undefined, budget: { ...baseBudget, disk_sufficient: false } }}
        locked={false}
        refresh={vi.fn()}
        onComplete={vi.fn()}
      />,
    );
    expect(screen.getByText(/Not enough free disk space/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Upgrade to Cohere Transcribe 2.0" })).toBeDisabled();

    rerender(<SpeechModelUpgrade upgrade={{ ...base, supported: true, unsupported_reason: undefined }} locked={false} dirty refresh={vi.fn()} onComplete={vi.fn()} />);
    expect(screen.getByText("Save or reset settings before upgrading.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Upgrade to Cohere Transcribe 2.0" })).toBeDisabled();
  });

  it("renders a concise up-to-date system check readout with actual saved device when verified", () => {
    const upgrade: VoiceASRUpgrade = {
      checked: true,
      available: false,
      supported: true,
      install_state: "verified",
      action: "none",
      reason: "up_to_date",
      current_provider: "speech_local",
      current_model: "cohere_transcribe_2_q4",
      current_device: "cpu",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: { ...baseBudget, download_bytes: 0, required_bytes: 0 },
    };

    render(<SpeechModelUpgrade upgrade={upgrade} locked={false} refresh={vi.fn()} onComplete={vi.fn()} />);
    expect(screen.getByRole("status")).toHaveTextContent(/Cohere Transcribe 2\.0 on CPU fits your system and is up to date/i);
    expect(screen.getByRole("status")).toHaveTextContent(/GPU acceleration is available in Advanced settings/i);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("hides up-to-date readout on missing installs and shows blocker or terminal error messages", () => {
    const missing: VoiceASRUpgrade = {
      checked: true,
      available: false,
      supported: true,
      install_state: "missing",
      action: "none",
      reason: "up_to_date",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_device: "gpu",
      budget: baseBudget,
    };
    const { container, rerender } = render(<SpeechModelUpgrade upgrade={missing} locked={false} refresh={vi.fn()} onComplete={vi.fn()} />);
    expect(container).toBeEmptyDOMElement();

    rerender(
      <SpeechModelUpgrade
        upgrade={{ ...missing, supported: false, unsupported_reason: "worker_missing", install_state: "unsupported" }}
        locked={false}
        refresh={vi.fn()}
        onComplete={vi.fn()}
      />,
    );
    expect(screen.getByText(/bundled speech input worker is missing/i)).toBeInTheDocument();

    rerender(
      <SpeechModelUpgrade
        upgrade={{
          ...missing,
          available: true,
          install_state: "incomplete",
          id: "up-fail",
          action: "update",
          reason: "runtime_update",
          job: {
            id: "job-fail",
            kind: "asr_upgrade",
            module: "cohere_transcribe_2_q4",
            device: "cpu",
            status: "failed",
            message: "SHA-256 verification failed",
            started_at: "2026-12-14T00:00:00Z",
            updated_at: "2026-12-14T00:00:01Z",
          },
        }}
        locked={false}
        refresh={vi.fn()}
        onComplete={vi.fn()}
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent("SHA-256 verification failed");
  });

  it("shows progress bar and cancels an active upgrade job", async () => {
    const cancelASRModelUpgrade = vi.spyOn(api, "cancelASRModelUpgrade").mockResolvedValue({
      installation: {
        id: "job-7",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "cancelled",
        message: "Cancelled.",
        started_at: "2026-12-14T00:00:00Z",
        updated_at: "2026-12-14T00:00:01Z",
      },
    });
    const refresh = vi.fn().mockResolvedValue(undefined);
    const upgrade: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "up-7",
      action: "upgrade",
      reason: "legacy_upgrade",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: baseBudget,
      busy: true,
      job: {
        id: "job-7",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "running",
        message: "Downloading Cohere Transcribe 2.0 model.",
        bytes_completed: 500_000_000,
        bytes_total: 1_200_000_000,
        started_at: "2026-12-14T00:00:00Z",
        updated_at: "2026-12-14T00:00:01Z",
      },
    };

    render(<SpeechModelUpgrade upgrade={upgrade} locked={false} refresh={refresh} onComplete={vi.fn()} />);
    expect(screen.getByRole("progressbar")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(cancelASRModelUpgrade).toHaveBeenCalledWith("job-7"));
  });

  it("calls onComplete when a running upgrade completes and backend clears the completed job", () => {
    const onComplete = vi.fn();
    const running: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "up-cohere",
      action: "upgrade",
      reason: "legacy_upgrade",
      current_provider: "parakeet_managed",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: baseBudget,
      busy: true,
      job: {
        id: "job-8",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "running",
        message: "Downloading Cohere Transcribe 2.0 model.",
        started_at: "2026-12-14T00:00:00Z",
        updated_at: "2026-12-14T00:00:01Z",
      },
    };
    const { rerender } = render(<SpeechModelUpgrade upgrade={running} locked={false} refresh={vi.fn()} onComplete={onComplete} />);
    expect(onComplete).not.toHaveBeenCalled();

    rerender(
      <SpeechModelUpgrade
        upgrade={{
          ...running,
          available: false,
          busy: false,
          install_state: "verified",
          action: "none",
          reason: "up_to_date",
          current_provider: "speech_local",
          current_model: "cohere_transcribe_2_q4",
          current_device: "gpu",
          last_activated_job_id: "job-8",
          job: undefined,
        }}
        locked={false}
        refresh={vi.fn()}
        onComplete={onComplete}
      />,
    );
    expect(onComplete).toHaveBeenCalledTimes(1);
  });

  it("calls onComplete after a fast cached retry resolves with an authoritative activation receipt", async () => {
    const onComplete = vi.fn();
    const failedUpgrade: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "up-cohere",
      action: "upgrade",
      reason: "legacy_upgrade",
      current_provider: "parakeet_managed",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: baseBudget,
      job: {
        id: "job-failed-1",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "failed",
        message: "Sharing violation",
        started_at: "2026-12-14T00:00:00Z",
        updated_at: "2026-12-14T00:00:13Z",
      },
    };
    const resolvedUpgrade: VoiceASRUpgrade = {
      ...failedUpgrade,
      available: false,
      install_state: "verified",
      action: "none",
      reason: "up_to_date",
      current_provider: "speech_local",
      current_model: "cohere_transcribe_2_q4",
      current_device: "gpu",
      last_activated_job_id: "job-retry-2",
      job: undefined,
    };

    vi.spyOn(api, "upgradeASRModel").mockResolvedValue({
      installation: {
        id: "job-retry-2",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "queued",
        message: "Queued.",
        started_at: "2026-12-14T00:00:30Z",
        updated_at: "2026-12-14T00:00:30Z",
      },
    });

    let rerenderSelf: ((next: VoiceASRUpgrade) => void) | undefined;
    const refresh = vi.fn().mockImplementation(async () => {
      rerenderSelf?.(resolvedUpgrade);
    });

    const { rerender } = render(
      <SpeechModelUpgrade upgrade={failedUpgrade} locked={false} refresh={refresh} onComplete={onComplete} />,
    );
    rerenderSelf = (next) => {
      rerender(<SpeechModelUpgrade upgrade={next} locked={false} refresh={refresh} onComplete={onComplete} />);
    };

    fireEvent.click(screen.getByRole("button", { name: "Upgrade to Cohere Transcribe 2.0" }));
    await waitFor(() => expect(onComplete).toHaveBeenCalledTimes(1));
  });

  it("does not call onComplete when recommendation id changes without activation", () => {
    const onComplete = vi.fn();
    const running: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "up-cohere-gpu",
      action: "upgrade",
      reason: "legacy_upgrade",
      current_provider: "parakeet_managed",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: baseBudget,
      busy: true,
      job: {
        id: "job-9",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "running",
        message: "Downloading.",
        started_at: "2026-12-14T00:00:00Z",
        updated_at: "2026-12-14T00:00:01Z",
      },
    };
    const { rerender } = render(<SpeechModelUpgrade upgrade={running} locked={false} refresh={vi.fn()} onComplete={onComplete} />);
    rerender(
      <SpeechModelUpgrade
        upgrade={{
          ...running,
          id: "up-cohere-cpu",
          recommended_device: "cpu",
          busy: false,
          job: undefined,
        }}
        locked={false}
        refresh={vi.fn()}
        onComplete={onComplete}
      />,
    );
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("calls onComplete while keeping the failure alert visible when a committed upgrade fails worker restore", () => {
    const onComplete = vi.fn();
    const upgrade: VoiceASRUpgrade = {
      checked: true,
      available: false,
      supported: true,
      current_provider: "speech_local",
      current_model: "cohere_transcribe_2_q4",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: baseBudget,
      last_activated_job_id: "job-restore-fail",
      job: {
        id: "job-restore-fail",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "failed",
        committed: true,
        message: "Cohere Transcribe 2.0 activated, but speech input did not finish loading: timeout",
        started_at: "2026-12-14T00:00:00Z",
        updated_at: "2026-12-14T00:00:05Z",
      },
    };
    render(<SpeechModelUpgrade upgrade={upgrade} locked={false} refresh={vi.fn()} onComplete={onComplete} />);
    expect(onComplete).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("alert")).toHaveTextContent(/did not finish loading/i);
  });

  it("does not call onComplete when a retried upgrade fails again", async () => {
    const onComplete = vi.fn();
    const initial: VoiceASRUpgrade = {
      checked: true,
      available: true,
      supported: true,
      id: "up-cohere",
      action: "upgrade",
      reason: "legacy_upgrade",
      current_provider: "parakeet_managed",
      recommended_model: "cohere_transcribe_2_q4",
      recommended_model_name: "Cohere Transcribe 2.0",
      recommended_device: "gpu",
      budget: baseBudget,
    };
    vi.spyOn(api, "upgradeASRModel").mockResolvedValue({
      installation: {
        id: "job-fail-2",
        kind: "asr_upgrade",
        module: "cohere_transcribe_2_q4",
        device: "gpu",
        status: "queued",
        message: "Queued.",
        started_at: "2026-12-14T00:00:30Z",
        updated_at: "2026-12-14T00:00:30Z",
      },
    });
    let rerenderSelf: ((next: VoiceASRUpgrade) => void) | undefined;
    const refresh = vi.fn().mockImplementation(async () => {
      rerenderSelf?.({
        ...initial,
        job: {
          id: "job-fail-2",
          kind: "asr_upgrade",
          module: "cohere_transcribe_2_q4",
          device: "gpu",
          status: "failed",
          message: "Failed again",
          started_at: "2026-12-14T00:00:30Z",
          updated_at: "2026-12-14T00:00:32Z",
        },
      });
    });

    const { rerender } = render(
      <SpeechModelUpgrade upgrade={initial} locked={false} refresh={refresh} onComplete={onComplete} />,
    );
    rerenderSelf = (next) => {
      rerender(<SpeechModelUpgrade upgrade={next} locked={false} refresh={refresh} onComplete={onComplete} />);
    };

    fireEvent.click(screen.getByRole("button", { name: "Upgrade to Cohere Transcribe 2.0" }));
    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("Failed again"));
    expect(onComplete).not.toHaveBeenCalled();
  });
});
