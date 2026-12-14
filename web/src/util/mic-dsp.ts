export type VoiceInputAudioProcessing = "auto" | "browser" | "raw";
export type MicrophoneDSPVerification = "pending" | "bypassed" | "browser" | "unconfirmed";

// Virtual microphone denoisers that already apply aggressive neural noise
// suppression and level gating. Stacking Chromium's WebRTC noiseSuppression
// and autoGainControl on top of these clips quiet consonant onsets and degrades
// short speech commands.
const EXTERNAL_DENOISER_PATTERNS = [
  "nvidia broadcast",
  "rtx voice",
  "krisp",
  "steelseries sonar",
  "voicemeeter",
  "rnnoise",
];

export function normalizeAudioProcessing(value?: string | null): VoiceInputAudioProcessing {
  if (value === "browser" || value === "raw") return value;
  return "auto";
}

export function isExternalDenoiserMic(label?: string | null): boolean {
  if (!label) return false;
  const normalized = label.toLowerCase();
  return EXTERNAL_DENOISER_PATTERNS.some((pattern) => normalized.includes(pattern));
}

export interface MicrophoneConstraintResolution {
  audio: MediaTrackConstraints;
  bypassBrowserDSP: boolean;
  detectedDenoiser: boolean;
}

export function resolveMicrophoneConstraints({
  processing,
  noiseSuppression,
  deviceId,
  deviceLabel,
}: {
  processing?: string | null;
  noiseSuppression: boolean;
  deviceId: string;
  deviceLabel?: string | null;
}): MicrophoneConstraintResolution {
  const mode = normalizeAudioProcessing(processing);
  const detectedDenoiser = isExternalDenoiserMic(deviceLabel);
  const bypassBrowserDSP = mode === "raw" || (mode === "auto" && detectedDenoiser);
  const audio: MediaTrackConstraints = {
    echoCancellation: !bypassBrowserDSP,
    autoGainControl: !bypassBrowserDSP,
    noiseSuppression: bypassBrowserDSP ? false : noiseSuppression,
    ...(deviceId && deviceId !== "default" ? { deviceId: { exact: deviceId } } : {}),
  };
  return { audio, bypassBrowserDSP, detectedDenoiser };
}

export function browserDSPDisabled(settings?: MediaTrackSettings | null): boolean {
  if (!settings) return false;
  return settings.echoCancellation === false
    && settings.autoGainControl === false
    && settings.noiseSuppression === false;
}

export function browserDSPMatchesDesired(
  settings: MediaTrackSettings | undefined,
  desired: { bypassBrowserDSP: boolean; noiseSuppression: boolean },
): boolean | null {
  if (!settings) return null;
  const hasAny = settings.echoCancellation !== undefined
    || settings.autoGainControl !== undefined
    || settings.noiseSuppression !== undefined;
  if (!hasAny) return null;
  if (desired.bypassBrowserDSP) {
    return browserDSPDisabled(settings);
  }
  return settings.echoCancellation !== false
    && settings.autoGainControl !== false
    && settings.noiseSuppression === desired.noiseSuppression;
}

function readTrackSettings(track?: MediaStreamTrack): MediaTrackSettings | undefined {
  if (!track || typeof track.getSettings !== "function") return undefined;
  try {
    return track.getSettings();
  } catch {
    return undefined;
  }
}

export interface MicrophoneNegotiationResult {
  stream: MediaStream | null;
  detectedDenoiser: string;
  verification: MicrophoneDSPVerification;
}

// Reconciles the live track's actual WebRTC DSP state against the desired
// processing policy after getUserMedia reveals the real microphone label.
// On Chromium, applyConstraints() often resolves without tearing down the
// WebRTC audio processing graph; when getSettings() shows DSP is still active,
// this closes the initial stream and reopens the device once with explicit
// constraints while preserving ownership checks around every async boundary.
export async function negotiateMicrophoneDSP({
  initialStream,
  initialBypass,
  processing,
  noiseSuppression,
  selectedDevice,
  knownLabel,
  ownsStream,
  replaceStream,
  openStream,
}: {
  initialStream: MediaStream;
  initialBypass: boolean;
  processing: VoiceInputAudioProcessing;
  noiseSuppression: boolean;
  selectedDevice: string;
  knownLabel?: string;
  ownsStream: (stream: MediaStream) => boolean;
  replaceStream: (next: MediaStream | null) => void;
  openStream: (audio: MediaTrackConstraints) => Promise<MediaStream>;
}): Promise<MicrophoneNegotiationResult> {
  let activeStream = initialStream;
  let track = activeStream.getAudioTracks()[0];
  const label = track?.label || knownLabel || "";
  const desired = resolveMicrophoneConstraints({
    processing,
    noiseSuppression,
    deviceId: selectedDevice,
    deviceLabel: label,
  });
  const detectedDenoiser = desired.detectedDenoiser ? label : "";

  const matches = (currentTrack?: MediaStreamTrack) =>
    browserDSPMatchesDesired(readTrackSettings(currentTrack), {
      bypassBrowserDSP: desired.bypassBrowserDSP,
      noiseSuppression,
    });

  const initialMatch = matches(track);
  const needsNegotiation = desired.bypassBrowserDSP !== initialBypass || initialMatch === false;

  if (needsNegotiation && track && typeof track.applyConstraints === "function") {
    await track.applyConstraints({
      echoCancellation: !desired.bypassBrowserDSP,
      autoGainControl: !desired.bypassBrowserDSP,
      noiseSuppression: desired.bypassBrowserDSP ? false : noiseSuppression,
    }).catch(() => undefined);
    if (!ownsStream(activeStream)) {
      activeStream.getTracks().forEach((entry) => entry.stop());
      return { stream: null, detectedDenoiser, verification: "pending" };
    }
  }

  // If getSettings() explicitly confirms the pipeline still disagrees with our
  // desired DSP state (common on Chromium for echoCancellation/AGC/NS), reopen
  // the exact device once with explicit constraints.
  if (matches(track) === false) {
    const actualDeviceId = readTrackSettings(track)?.deviceId;
    const deviceConstraint = actualDeviceId
      ? { deviceId: { exact: actualDeviceId } }
      : (selectedDevice && selectedDevice !== "default" ? { deviceId: { exact: selectedDevice } } : {});
    const reopenConstraints: MediaTrackConstraints = desired.bypassBrowserDSP
      ? {
        ...deviceConstraint,
        echoCancellation: { exact: false },
        autoGainControl: { exact: false },
        noiseSuppression: { exact: false },
      }
      : {
        ...deviceConstraint,
        echoCancellation: true,
        autoGainControl: true,
        noiseSuppression,
      };
    const fallbackConstraints: MediaTrackConstraints = {
      ...deviceConstraint,
      echoCancellation: !desired.bypassBrowserDSP,
      autoGainControl: !desired.bypassBrowserDSP,
      noiseSuppression: desired.bypassBrowserDSP ? false : noiseSuppression,
    };

    activeStream.getTracks().forEach((entry) => entry.stop());
    let reopened: MediaStream | null = null;
    try {
      reopened = await openStream(reopenConstraints);
    } catch {
      if (!ownsStream(activeStream)) {
        return { stream: null, detectedDenoiser, verification: "pending" };
      }
      reopened = await openStream(fallbackConstraints);
    }
    if (!ownsStream(activeStream)) {
      reopened.getTracks().forEach((entry) => entry.stop());
      return { stream: null, detectedDenoiser, verification: "pending" };
    }
    replaceStream(reopened);
    activeStream = reopened;
    track = activeStream.getAudioTracks()[0];
  }

  const finalMatch = matches(track);
  const verification: MicrophoneDSPVerification = desired.bypassBrowserDSP
    ? (finalMatch === true ? "bypassed" : "unconfirmed")
    : (finalMatch === true ? "browser" : "unconfirmed");

  return { stream: activeStream, detectedDenoiser, verification };
}
