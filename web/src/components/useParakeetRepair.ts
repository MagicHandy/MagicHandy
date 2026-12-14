// In-app install/repair of managed local ASR modules (speech.cpp or legacy
// Parakeet) through the backend setup job.
import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import { isASRDevice, isLocalASRModel, type ASRDevice, type LocalASRModel, type SetupJob } from "../api/setup-assessment-types";
import { voiceStatusError } from "./useVoiceRuntimeStatus";

export interface ParakeetRepair {
  job?: SetupJob;
  setupBusy: boolean;
  error: string;
  repair: () => Promise<void>;
  cancel: () => Promise<void>;
}

export interface ManagedASRRepairOptions {
  kind?: "parakeet" | "speech_local";
  model?: string;
  device?: string;
}

function setupJobIsActive(job?: SetupJob) {
  return job?.status === "queued" || job?.status === "running";
}

function setupJobMatchesASR(job: SetupJob | undefined, kind: "parakeet" | "speech_local", model: LocalASRModel) {
  if (!job) return false;
  if (kind === "parakeet") {
    if (job.kind === "parakeet") return true;
    return Boolean(job.steps?.some((step) => step.id === "parakeet" && step.status !== "queued"));
  }
  if (job.kind === "speech_asr") {
    return !job.module || job.module === model;
  }
  return Boolean(job.steps?.some((step) => step.id === "speech_asr" && step.status !== "queued" && (!step.model || step.model === model)));
}

export function useParakeetRepair(
  enabled: boolean,
  onComplete: () => void,
  options: ManagedASRRepairOptions = {},
): ParakeetRepair {
  const kind = options.kind ?? "parakeet";
  const model: LocalASRModel = isLocalASRModel(options.model) ? options.model : "cohere_transcribe_2_q4";
  const device: ASRDevice = isASRDevice(options.device) ? options.device : "auto";
  const [job, setJob] = useState<SetupJob>();
  const [setupBusy, setSetupBusy] = useState(false);
  const [error, setError] = useState("");
  const mounted = useRef(false);
  const completedJob = useRef("");
  const issued = useRef(0);
  const applied = useRef(0);
  const onCompleteRef = useRef(onComplete);
  onCompleteRef.current = onComplete;

  // Status reads and repair/cancel calls overlap while a job runs. Apply only
  // the newest answer: a status read sent before Repair must not replace the
  // job Repair returned (which would also end the progress poll).
  const begin = () => ++issued.current;
  const current = (sequence: number) => {
    if (!mounted.current || sequence < applied.current) return false;
    applied.current = sequence;
    return true;
  };

  const refresh = useCallback(async () => {
    const sequence = begin();
    try {
      const response = await api.setupStatus();
      if (!current(sequence)) return;
      const installation = response.installation;
      setSetupBusy(setupJobIsActive(installation));
      const matchedJob = setupJobMatchesASR(installation, kind, model) ? installation : undefined;
      setJob(matchedJob);
      setError("");
      if (matchedJob?.status === "complete" && completedJob.current !== matchedJob.id) {
        completedJob.current = matchedJob.id;
        onCompleteRef.current();
      }
    } catch (reason) {
      if (current(sequence)) setError(voiceStatusError(reason));
    }
  }, [kind, model]);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    if (!enabled) return;
    void refresh();
  }, [enabled, refresh]);

  useEffect(() => {
    if (!enabled || !setupBusy) return;
    const timer = window.setInterval(() => void refresh(), 1000);
    return () => window.clearInterval(timer);
  }, [enabled, refresh, setupBusy]);

  const repair = useCallback(async () => {
    const sequence = begin();
    setError("");
    try {
      const response = kind === "speech_local"
        ? await api.installSetupASR(model, device)
        : await api.installSetupParakeet();
      if (!current(sequence)) return;
      setJob(response.installation);
      setSetupBusy(true);
    } catch (reason) {
      if (current(sequence)) setError(voiceStatusError(reason));
    }
  }, [device, kind, model]);

  const cancel = useCallback(async () => {
    const sequence = begin();
    setError("");
    try {
      const response = await api.cancelSetupInstall(job?.id);
      if (current(sequence)) setJob(response.installation);
    } catch (reason) {
      if (current(sequence)) setError(voiceStatusError(reason));
    }
  }, [job?.id]);

  return { job, setupBusy, error, repair, cancel };
}
