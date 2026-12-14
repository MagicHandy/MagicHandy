import { useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import type { SetupJob, VoiceASRBudget, VoiceASRUpgrade } from "../api/types";
import { formatNumber, t, translateKnown, type MessageKey } from "../i18n";
import { formatBytes } from "../util/format";
import { SetupFailureReport } from "./SetupFailureReport";

const MODEL_LABELS: Partial<Record<string, MessageKey>> = {
  cohere_transcribe_2_q4: "Cohere Transcribe 2.0",
  parakeet_v3_q8: "Parakeet v3",
};

interface Props {
  upgrade?: VoiceASRUpgrade;
  locked: boolean;
  dirty?: boolean;
  refresh: () => Promise<void>;
  onComplete: () => void;
}

function modelLabel(upgrade: VoiceASRUpgrade): string {
  const key = upgrade.recommended_model ? MODEL_LABELS[upgrade.recommended_model] : undefined;
  return key ? translateKnown(key) : translateKnown(upgrade.recommended_model_name || upgrade.recommended_model || "");
}

function deviceLabel(device?: string): string {
  if (device === "auto") return t("Auto (GPU when available)");
  return device === "gpu" ? t("GPU (Vulkan)") : t("CPU");
}

function formatMiB(mib: number): string {
  return formatBytes(mib * 1024 * 1024);
}

function budgetSummary(budget?: VoiceASRBudget): string {
  if (!budget || budget.cpu_threads <= 0) return "";
  const threads = formatNumber(budget.cpu_threads);
  if (budget.fits_gpu && budget.spare_vram_mib > 0) {
    if (budget.ram_mib > 0) {
      return t("Estimated system budget: {threads} CPU threads, {ram} RAM, {vram} spare GPU memory.", {
        threads,
        ram: formatMiB(budget.ram_mib),
        vram: formatMiB(budget.spare_vram_mib),
      });
    }
    return t("Estimated system budget: {threads} CPU threads, {vram} spare GPU memory.", {
      threads,
      vram: formatMiB(budget.spare_vram_mib),
    });
  }
  if (budget.ram_mib > 0) {
    return t("Estimated system budget: {threads} CPU threads, {ram} RAM (CPU mode keeps GPU memory free).", {
      threads,
      ram: formatMiB(budget.ram_mib),
    });
  }
  return t("Estimated system budget: {threads} CPU threads (CPU mode keeps GPU memory free).", { threads });
}

function phaseLabel(job?: SetupJob): string {
  switch (job?.phase) {
    case "checking_storage":
      return t("Checking storage and prerequisites…");
    case "downloading":
      return t("Downloading verified speech files…");
    case "verifying":
      return t("Extracting and verifying runtime files…");
    case "activating":
      return t("Activating speech model…");
    case "restoring_worker":
      return t("Loading speech input worker…");
    default:
      return job?.message ? translateKnown(job.message) : "";
  }
}

function reasonSummary(upgrade: VoiceASRUpgrade, model: string, device: string): string {
  switch (upgrade.reason) {
    case "legacy_upgrade":
      return t("{model} on {device} replaces legacy Parakeet with higher accuracy and built-in voice activity detection.", { model, device });
    case "locale_upgrade":
      return t("{model} is required for your selected language. Parakeet v3 covers English, Spanish, and Portuguese only.", { model });
    case "higher_accuracy_fits":
      return t("Your system fits {model} on {device} for stronger conversational accuracy.", { model, device });
    case "runtime_update":
      return t("Updated or repaired {model} files are ready to install. Your execution device setting ({device}) will be preserved.", { model, device });
    case "budget_recommends_lighter":
      return t("This machine is below Cohere Transcribe 2.0's recommended specs. {model} on {device} is smaller and faster for your language.", { model, device });
    default:
      return "";
  }
}

function blockerMessage(upgrade: VoiceASRUpgrade): string {
  if (!upgrade.supported) {
    if (upgrade.unsupported_reason === "vulkan_missing") {
      return t("Install or update your GPU driver so the Windows Vulkan runtime (vulkan-1.dll) is available before upgrading.");
    }
    if (upgrade.unsupported_reason === "worker_missing") {
      return t("The bundled speech input worker is missing. Repair or reinstall MagicHandy first.");
    }
    return t("Managed speech model upgrades are supported on Windows x64.");
  }
  if (upgrade.budget && !upgrade.budget.disk_sufficient) {
    if (upgrade.budget.disk_checked === false) {
      return t("Could not verify free disk space for this upgrade. Check storage permissions and refresh Voice settings.");
    }
    return t("Not enough free disk space: {available} available, about {required} needed.", {
      available: formatBytes(upgrade.budget.free_disk_bytes),
      required: formatBytes(upgrade.budget.required_bytes),
    });
  }
  return "";
}

function actionLabel(upgrade: VoiceASRUpgrade, model: string): string {
  if (upgrade.action === "update") return t("Update speech model");
  if (upgrade.action === "switch_lighter") return t("Switch to {model}", { model });
  return t("Upgrade to {model}", { model });
}

export function SpeechModelUpgrade({ upgrade, locked, dirty = false, refresh, onComplete }: Props) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const completed = useRef("");
  const watchedJob = useRef("");
  const completeCallback = useRef(onComplete);
  completeCallback.current = onComplete;

  const job = upgrade?.job;
  const active = job?.status === "queued" || job?.status === "running";

  useEffect(() => {
    if (active && job?.id) {
      watchedJob.current = job.id;
      return;
    }
    if (job?.status === "complete" || (job?.status === "failed" && job.committed)) {
      watchedJob.current = "";
      if (completed.current !== job.id) {
        completed.current = job.id;
        completeCallback.current();
      }
      return;
    }
    if (!watchedJob.current || pending) {
      return;
    }
    const watched = watchedJob.current;
    if (job?.id === watched && (job.status === "failed" || job.status === "cancelled")) {
      watchedJob.current = "";
      return;
    }
    // The backend strips completed asr_upgrade jobs once upgrade.available
    // flips false, but keeps last_activated_job_id as an authoritative receipt
    // for the committed job.
    if (upgrade?.last_activated_job_id === watched) {
      watchedJob.current = "";
      if (completed.current !== watched) {
        completed.current = watched;
        completeCallback.current();
      }
    }
  }, [active, job?.committed, job?.id, job?.status, pending, upgrade?.last_activated_job_id]);

  async function run(action: () => Promise<unknown>, trackUpgrade = false) {
    setPending(true);
    setError("");
    try {
      const response = await action();
      if (trackUpgrade && response && typeof response === "object" && "installation" in response) {
        const started = (response as { installation?: SetupJob }).installation;
        if (started?.id) {
          watchedJob.current = started.id;
        }
      }
    } catch (reason) {
      setError(reason instanceof Error ? translateKnown(reason.message) : t("Request failed"));
    } finally {
      try {
        await refresh();
      } finally {
        setPending(false);
      }
    }
  }

  if (!upgrade || (!upgrade.checked && !job)) return null;

  const targetModel = modelLabel(upgrade);
  const effectiveTargetDevice = upgrade.target_device || upgrade.recommended_device;
  const targetDevice = deviceLabel(effectiveTargetDevice);
  const specsLine = budgetSummary(upgrade.budget);

  if (!upgrade.available && !job) {
    if (!upgrade.supported) {
      return <p className="hint-block" role="status" aria-live="polite">{blockerMessage(upgrade)}</p>;
    }
    // Only show an "up to date" readout once the selected model is actually
    // verified on disk; missing/incomplete installs are owned by VoiceWorkers.
    if (upgrade.install_state && upgrade.install_state !== "verified") {
      return null;
    }
    const savedDevice = deviceLabel(upgrade.current_device || upgrade.recommended_device);
    const deviceHint = upgrade.current_device === "gpu" && upgrade.recommended_device === "cpu"
      ? t("CPU mode is recommended in Advanced settings to keep GPU memory free.")
      : upgrade.current_device === "cpu" && upgrade.recommended_device === "gpu"
        ? t("GPU acceleration is available in Advanced settings.")
        : "";
    const specNote = upgrade.budget?.fits_spec === false
      ? t("System check: {model} on {device} is up to date. Required for your selected language; recognition may run slower on this hardware.", { model: targetModel, device: savedDevice })
      : t("System check: {model} on {device} fits your system and is up to date.", { model: targetModel, device: savedDevice });
    const summary = [specNote, specsLine, deviceHint].filter(Boolean).join(" ");
    return (
      <p className="hint-block" role="status" aria-live="polite">
        {summary}
      </p>
    );
  }

  const blocker = upgrade.available ? blockerMessage(upgrade) : "";
  const diskBlocked = Boolean(upgrade.budget && !upgrade.budget.disk_sufficient);
  const buttonDisabled = locked || dirty || pending || Boolean(upgrade.busy) || !upgrade.supported || !upgrade.id || diskBlocked;
  const tone = active
    ? "working"
    : job?.status === "failed"
      ? "error"
      : job?.status === "complete" && !upgrade.available
        ? "ready"
        : "warn";

  let heading = t("Speech model upgrade available");
  if (active) heading = upgrade.action === "update" ? t("Updating speech model…") : t("Upgrading speech model…");
  else if (job?.status === "failed") heading = t("Speech model upgrade failed");
  else if (job?.status === "cancelled" && !upgrade.available) heading = t("Speech model upgrade cancelled");
  else if (job?.status === "complete" && !upgrade.available) heading = t("Speech model updated");
  else if (upgrade.action === "update") heading = t("Speech model update available");
  else if (upgrade.action === "switch_lighter") heading = t("Lighter speech model recommended");

  const downloadNote = upgrade.available && upgrade.budget
    ? (upgrade.budget.download_bytes > 0
      ? t("Download size: {size}.", { size: formatBytes(upgrade.budget.download_bytes) })
      : t("Already downloaded; switches without a new download."))
    : "";

  const progressText = active && job?.bytes_total
    ? t("{completed} of {total}", { completed: formatBytes(job.bytes_completed ?? 0), total: formatBytes(job.bytes_total) })
    : "";

  return (
    <div className="voice-status" data-tone={tone} aria-busy={active || pending || undefined}>
      <div className="voice-status-head">
        <div className="voice-status-readout">
          <span className="voice-status-line" role="status" aria-live="polite">
            <span className="status-dot" data-state={tone} aria-hidden="true" />
            <strong className="voice-status-label">{heading}</strong>
          </span>
          {active && (
            <span className="voice-status-message">
              {[phaseLabel(job), progressText].filter(Boolean).join(" ")}
            </span>
          )}
          {!active && job?.status === "complete" && !upgrade.available && (
            <span className="voice-status-message">{t("Speech model upgrade completed.")}</span>
          )}
          {!active && job?.status === "cancelled" && (
            <span className="voice-status-message">{t("Upgrade cancelled. Any partial download was kept for resume.")}</span>
          )}
          {!active && upgrade.available && (
            <>
              <span className="voice-status-message">{reasonSummary(upgrade, targetModel, targetDevice)}</span>
              {(specsLine || downloadNote) && (
                <span className="voice-status-message">
                  {[specsLine, downloadNote].filter(Boolean).join(" ")}
                </span>
              )}
              <span className="voice-status-message">
                {t("Your current voice settings stay active while downloading; speech input switches automatically once verified.")}
              </span>
            </>
          )}
          {blocker && <span className="voice-status-message">{blocker}</span>}
          {!active && upgrade.available && dirty && (
            <span className="voice-status-message">{t("Save or reset settings before upgrading.")}</span>
          )}
        </div>
        <div className="row-actions voice-status-actions">
          {active && job && (
            <button
              type="button"
              className="btn btn-secondary"
              disabled={locked || pending}
              onClick={() => void run(() => api.cancelASRModelUpgrade(job.id))}
            >
              {t("Cancel")}
            </button>
          )}
          {upgrade.available && !active && (
            <button
              type="button"
              className={upgrade.action === "switch_lighter" ? "btn btn-secondary" : "btn btn-primary"}
              disabled={buttonDisabled}
              onClick={() => void run(() => api.upgradeASRModel(upgrade.id!), true)}
            >
              {pending ? t("Starting…") : actionLabel(upgrade, targetModel)}
            </button>
          )}
        </div>
      </div>
      {active && Boolean(job?.bytes_total) && (
        <div className="voice-status-progress">
          <progress aria-label={t("Installation progress")} max={job?.bytes_total ?? 0} value={job?.bytes_completed ?? 0} />
        </div>
      )}
      {!active && job?.status === "failed" && job.message && (
        <p className="voice-status-error" role="alert">{translateKnown(job.message)}</p>
      )}
      <SetupFailureReport job={job} />
      {error && <p className="voice-status-error" role="alert">{error}</p>}
    </div>
  );
}
