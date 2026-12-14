import { t } from "../i18n";
import { useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import { MicrophoneIcon } from "../shell/icons";
import { encodePCM16WAV, recordingToWAV } from "../util/recording";
import {
  isExternalDenoiserMic,
  negotiateMicrophoneDSP,
  normalizeAudioProcessing,
  resolveMicrophoneConstraints,
  type MicrophoneDSPVerification,
  type VoiceInputAudioProcessing,
} from "../util/mic-dsp";
import { HandsFreeInput, prepareDetector } from "../util/hands-free";
import { VoiceSegmentQueue, type VoiceSegment } from "../util/voice-queue";
import { hasSpeechPlayback } from "../util/audio";
import { openPCMStream, type PCMStream } from "../util/voice-capture";
import { transcribeRecording } from "../util/transcription";
import { RangeInput } from "./RangeInput";

const HOLD_RECORDING_LIMIT_SECONDS = 30;
const WARM_MICROPHONE_MS = 60_000;
const VOICE_STOP_EVENT = "magichandy:emergency-stop";

type CaptureMode = "hands_free" | "hold";

export interface VoiceInputPreferences {
  input_mode: CaptureMode | string;
  input_sensitivity: number;
  input_silence_ms: number;
  input_noise_suppression: boolean;
  input_audio_processing?: VoiceInputAudioProcessing | string;
}

interface VoiceComposerControlsProps {
  disabled: boolean;
  ready: boolean;
  unavailableTitle: string;
  preferences: VoiceInputPreferences;
  stopSequence?: number;
  onActivityChange: (active: boolean) => void;
  // Handoff ends when the composer accepts the words. Recognition of the
  // next phrase can start even while the conversation model is answering.
  onTranscript: (transcript: string, stopSequence?: number, review?: boolean) => void | Promise<void>;
  queuedTranscripts?: number;
  showError: (message: string) => void;
}

interface AudioInput {
  deviceId: string;
  label: string;
}

interface CaptureInput {
  pcm: PCMStream;
  vad: HandsFreeInput | null;
  session: number;
  sequence?: number;
  held: Float32Array[];
  frames: number;
}

function joinBlocks(blocks: Float32Array[], frames: number) {
  const samples = new Float32Array(frames);
  let offset = 0;
  for (const block of blocks) {
    samples.set(block, offset);
    offset += block.length;
  }
  return samples;
}

export function VoiceComposerControls({
  disabled,
  ready,
  unavailableTitle,
  preferences,
  stopSequence,
  onActivityChange,
  onTranscript,
  queuedTranscripts = 0,
  showError,
}: VoiceComposerControlsProps) {
  const [mode, setMode] = useState<CaptureMode>(normalizeMode(preferences.input_mode));
  const [sensitivity, setSensitivity] = useState(preferences.input_sensitivity);
  const [silenceMillis, setSilenceMillis] = useState(preferences.input_silence_ms);
  const [noiseSuppression, setNoiseSuppression] = useState(preferences.input_noise_suppression);
  const [audioProcessing, setAudioProcessing] = useState<VoiceInputAudioProcessing>(normalizeAudioProcessing(preferences.input_audio_processing));
  const [detectedDenoiser, setDetectedDenoiser] = useState("");
  const [dspVerification, setDspVerification] = useState<MicrophoneDSPVerification>("pending");
  const [savingPreferences, setSavingPreferences] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const [selectedDevice, setSelectedDevice] = useState("default");
  const [audioInputs, setAudioInputs] = useState<AudioInput[]>([]);
  const [arming, setArming] = useState(false);
  const [listening, setListening] = useState(false);
  const [speechDetected, setSpeechDetected] = useState(false);
  const [recording, setRecording] = useState(false);
  const [processing, setProcessing] = useState(false);
  const [microphoneReady, setMicrophoneReady] = useState(false);
  const [recordingSecondsLeft, setRecordingSecondsLeft] = useState(HOLD_RECORDING_LIMIT_SECONDS);
  const [inputLevel, setInputLevel] = useState(0);
  const [queuedSegments, setQueuedSegments] = useState(0);
  const queued = queuedSegments + queuedTranscripts;
  const mounted = useRef(true);
  const wantsCapture = useRef(false);
  const recorder = useRef<MediaRecorder | null>(null);
  const microphoneStream = useRef<MediaStream | null>(null);
  const decoderContext = useRef<AudioContext | null>(null);
  const input = useRef<CaptureInput | null>(null);
  const openingPCM = useRef<AbortController | null>(null);
  const wasSpeaking = useRef(false);
  const segmentQueue = useRef(new VoiceSegmentQueue());
  const [neural, setNeural] = useState(false);
  const drainingSession = useRef<number | null>(null);
  const activeRequestAbort = useRef<AbortController | null>(null);
  const captureSession = useRef(0);
  const recordingTimer = useRef<number | null>(null);
  const countdownTimer = useRef<number | null>(null);
  const warmTimer = useRef<number | null>(null);
  const lastLevelUpdate = useRef(0);
  const lastStopSequence = useRef<number | undefined>(undefined);
  const stopSequenceRef = useRef(stopSequence);
  const selectedDeviceRef = useRef(selectedDevice);
  const onTranscriptRef = useRef(onTranscript);
  const deferredPreferences = useRef<VoiceInputPreferences | null>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  onTranscriptRef.current = onTranscript;
  stopSequenceRef.current = stopSequence;
  selectedDeviceRef.current = selectedDevice;
  const active = arming || listening || recording || processing;

  useEffect(() => onActivityChange(active), [active, onActivityChange]);

  useEffect(() => {
    const next = { ...preferences };
    if (active || wantsCapture.current) {
      deferredPreferences.current = next;
      return;
    }
    deferredPreferences.current = null;
    applyPreferences(next);
  }, [
    preferences.input_mode,
    preferences.input_sensitivity,
    preferences.input_silence_ms,
    preferences.input_noise_suppression,
    preferences.input_audio_processing,
  ]);

  useEffect(() => {
    if (active || wantsCapture.current || !deferredPreferences.current) return;
    const next = deferredPreferences.current;
    deferredPreferences.current = null;
    applyPreferences(next);
  }, [active]);

  function applyPreferences(next: VoiceInputPreferences) {
    setMode(normalizeMode(next.input_mode));
    setSensitivity(next.input_sensitivity);
    setSilenceMillis(next.input_silence_ms);
    const nextProcessing = normalizeAudioProcessing(next.input_audio_processing);
    if (next.input_noise_suppression !== noiseSuppression || nextProcessing !== audioProcessing) {
      releaseMicrophone();
      setDspVerification("pending");
    }
    setNoiseSuppression(next.input_noise_suppression);
    setAudioProcessing(nextProcessing);
  }

  useEffect(() => {
    mounted.current = true;
    const emergencyStop = () => abortCapture();
    window.addEventListener(VOICE_STOP_EVENT, emergencyStop);
    window.addEventListener("pagehide", emergencyStop);
    return () => {
      mounted.current = false;
      window.removeEventListener(VOICE_STOP_EVENT, emergencyStop);
      window.removeEventListener("pagehide", emergencyStop);
      abortCapture();
      onActivityChange(false);
    };
  }, []);

  useEffect(() => {
    if (stopSequence === undefined) return;
    if (lastStopSequence.current !== undefined && stopSequence !== lastStopSequence.current) abortCapture();
    lastStopSequence.current = stopSequence;
  }, [stopSequence]);

  useEffect(() => {
    if (!ready || disabled) abortCapture();
  }, [ready, disabled]);

  useEffect(() => {
    if (!menuOpen) return;
    void refreshAudioInputs();
    const onPointerDown = (event: PointerEvent) => {
      if (!menuRef.current?.contains(event.target as Node)) setMenuOpen(false);
    };
    window.addEventListener("pointerdown", onPointerDown);
    return () => window.removeEventListener("pointerdown", onPointerDown);
  }, [menuOpen]);

  useEffect(() => {
    const mediaDevices = navigator.mediaDevices;
    if (!mediaDevices?.addEventListener) return;
    const onDeviceChange = () => void refreshAudioInputs();
    mediaDevices.addEventListener("devicechange", onDeviceChange);
    return () => mediaDevices.removeEventListener("devicechange", onDeviceChange);
  }, []);

  async function refreshAudioInputs() {
    if (!navigator.mediaDevices?.enumerateDevices) return;
    try {
      const devices = (await navigator.mediaDevices.enumerateDevices()).filter((device) => device.kind === "audioinput");
      setAudioInputs(devices.map((device, index) => ({
        deviceId: device.deviceId,
        label: device.label || t("Microphone {index}", { index: index + 1 }),
      })));
      const selected = selectedDeviceRef.current;
      const liveTrackLabel = microphoneStream.current?.getAudioTracks().find((track) => track.readyState === "live")?.label;
      const activeInput = devices.find((device) => device.deviceId === selected) ?? devices[0];
      if (mounted.current && !liveTrackLabel && activeInput?.label) {
        setDetectedDenoiser(isExternalDenoiserMic(activeInput.label) ? activeInput.label : "");
      }
      if (selected !== "default" && !devices.some((device) => device.deviceId === selected)) {
        abortCapture();
        setSelectedDevice("default");
      }
    } catch {
      // Device labels can remain unavailable until microphone permission is granted.
    }
  }

  async function acquireMicrophone(session: number): Promise<MediaStream | null> {
    const current = microphoneStream.current;
    if (current?.getAudioTracks().some((track) => track.readyState === "live")) return current;
    if (!navigator.mediaDevices?.getUserMedia) {
      showError(t("Microphone capture requires localhost or HTTPS in a supported browser."));
      return null;
    }

    try {
      const knownLabel = audioInputs.find((entry) => entry.deviceId === selectedDevice)?.label;
      const resolved = resolveMicrophoneConstraints({
        processing: audioProcessing,
        noiseSuppression,
        deviceId: selectedDevice,
        deviceLabel: knownLabel,
      });
      const initialStream = await navigator.mediaDevices.getUserMedia({ audio: resolved.audio });
      if (!mounted.current || !wantsCapture.current || session !== captureSession.current) {
        initialStream.getTracks().forEach((track) => track.stop());
        return null;
      }
      // Publish stream ownership immediately so Emergency Stop, unmount, or a
      // newer capture session always stops live tracks during DSP negotiation.
      microphoneStream.current = initialStream;
      const ownsStream = (candidate: MediaStream) =>
        mounted.current &&
        wantsCapture.current &&
        session === captureSession.current &&
        microphoneStream.current === candidate;

      const negotiated = await negotiateMicrophoneDSP({
        initialStream,
        initialBypass: resolved.bypassBrowserDSP,
        processing: audioProcessing,
        noiseSuppression,
        selectedDevice,
        knownLabel,
        ownsStream,
        replaceStream: (next) => {
          if (microphoneStream.current === initialStream) microphoneStream.current = next;
        },
        openStream: (audio) => navigator.mediaDevices.getUserMedia({ audio }),
      });
      const stream = negotiated.stream;
      if (!stream || !ownsStream(stream)) {
        stream?.getTracks().forEach((track) => track.stop());
        if (microphoneStream.current === initialStream || microphoneStream.current === stream) {
          microphoneStream.current = null;
        }
        return null;
      }
      setDetectedDenoiser(negotiated.detectedDenoiser);
      setDspVerification(negotiated.verification);
      setMicrophoneReady(true);
      for (const track of stream.getAudioTracks()) {
        track.addEventListener("ended", () => {
          if (microphoneStream.current !== stream) return;
          abortCapture();
          setSelectedDevice("default");
          if (mounted.current) showError(t("The selected microphone became unavailable."));
        }, { once: true });
      }
      void refreshAudioInputs();
      return stream;
    } catch (error) {
      if (mounted.current && session === captureSession.current) {
        releaseMicrophone();
        showError(error instanceof Error ? error.message : t("Microphone permission was denied."));
      }
      return null;
    }
  }

  async function startCapture(handsFree: boolean) {
    if (disabled || !ready || active || wantsCapture.current || recorder.current || input.current) return;
    const direct = handsFree || typeof AudioWorkletNode !== "undefined";
    if (!direct && typeof MediaRecorder === "undefined") {
      showError(t("Hold-to-talk requires MediaRecorder support in this browser."));
      return;
    }
    const session = ++captureSession.current;
    const sequence = stopSequenceRef.current;
    wantsCapture.current = true;
    setArming(true);
    clearWarmTimer();
    const controller = new AbortController();
    openingPCM.current = controller;
    const preparing = handsFree ? prepareDetector(controller.signal) : undefined;
    const stream = await acquireMicrophone(session);
    if (!mounted.current || session !== captureSession.current) return;
    if (!stream || !wantsCapture.current) {
      controller.abort();
      openingPCM.current = null;
      wantsCapture.current = false;
      setArming(false);
      return;
    }
    if (direct) {
      try {
        const detector = preparing && await preparing;
        if (session !== captureSession.current || controller.signal.aborted) return;
        const pcm = await openPCMStream(stream, (samples) => {
          if (session === captureSession.current) acceptSamples(samples);
        }, controller.signal, () => {
          if (session !== captureSession.current) return;
          abortCapture();
          showError(t("The browser could not record from the selected microphone."));
        });
        if (session !== captureSession.current || !wantsCapture.current) {
          pcm.stop();
          return;
        }
        const vad = handsFree ? new HandsFreeInput({ sampleRate: pcm.sampleRate, sensitivity, silenceMillis, detector }) : null;
        input.current = { pcm, vad, sequence, session, held: [], frames: 0 };
        setArming(false);
        if (handsFree) {
          setNeural(!!detector);
          setListening(true);
          setSpeechDetected(false);
        } else {
          setRecording(true);
          startRecordingTimers();
        }
        return;
      } catch (error) {
        controller.abort();
        if (session !== captureSession.current) return;
        if (handsFree || typeof MediaRecorder === "undefined") {
          abortCapture();
          showError(error instanceof Error ? error.message : t("Continuous microphone capture could not start."));
          return;
        }
        // A browser without working AudioWorklet can still use hold-to-talk.
      } finally {
        if (openingPCM.current === controller) openingPCM.current = null;
      }
    }
    openingPCM.current = null;
    startRecorder(stream, session, sequence);
  }

  function acceptSamples(samples: Float32Array) {
    const current = input.current;
    if (!current) return;
    const { pcm, vad, sequence, session } = current;
    if (!vad) {
      // Limit by audio time as well as the UI timer in a throttled tab.
      const left = pcm.sampleRate * HOLD_RECORDING_LIMIT_SECONDS - current.frames;
      if (left <= 0) return;
      const block = samples.length <= left ? samples : samples.subarray(0, left);
      current.held.push(block);
      current.frames += block.length;
      if (samples.length >= left) stopHoldRecording();
      return;
    }
    const result = vad.push(samples, hasSpeechPlayback());
    if (result.speaking !== wasSpeaking.current) {
      wasSpeaking.current = result.speaking;
      setSpeechDetected(result.speaking);
    }
    const now = performance.now();
    if (now - lastLevelUpdate.current >= 80) {
      lastLevelUpdate.current = now;
      setInputLevel(result.level);
    }
    if (result.segment) {
      const { brief, controlOnly, review } = result;
      enqueueSegment(result.segment, pcm.sampleRate, session, { sequence, brief, controlOnly, review });
    }
  }

  async function finishPCM() {
    const current = input.current;
    if (!current || !wantsCapture.current) return;
    wantsCapture.current = false;
    const { session, pcm, vad, sequence } = current;
    setListening(false);
    setRecording(false);
    setProcessing(true);
    try {
      // finish() has a bounded drain inside the worklet adapter.
      if (pcm.finish) await pcm.finish();
      else pcm.stop();
    } catch {
      if (session === captureSession.current) {
        abortCapture();
        showError(t("The browser could not record from the selected microphone."));
      }
      return;
    }
    if (current !== input.current || session !== captureSession.current) return;
    input.current = null;
    wasSpeaking.current = false;
    setSpeechDetected(false);
    setInputLevel(0);
    if (vad) releaseMicrophone();
    else scheduleWarmRelease();
    const final = vad?.flush();
    const samples = vad ? final?.segment : joinBlocks(current.held, current.frames);
    if (!vad && !samples?.some(value => Math.abs(value) >= 1 / 65536)) {
      // Skip only digital silence. A minimum-duration gate can lose a
      // very short instruction, and manual capture allows quiet words.
      showError(t("No speech was recognized."));
    } else if (samples?.length) {
      enqueueSegment(samples, pcm.sampleRate, session, { sequence, manual: !vad, review: final?.review });
    }
    if (drainingSession.current === null) setProcessing(false);
  }

  function enqueueSegment(samples: Float32Array, rate: number, session: number, options: Omit<VoiceSegment, "wav">) {
    if (session !== captureSession.current) return;
    // Keep only recognizer-rate PCM16 while the worker is busy. Apply gentle
    // RMS normalization so quiet/raw captures stay clear for local ASR.
    const wav = new Blob([encodePCM16WAV([samples], rate, { normalize: true })], { type: "audio/wav" });
    if (!segmentQueue.current.add({ wav, ...options })) {
      showError(t("Voice transcription is falling behind; pause briefly before continuing."));
      return;
    }
    setQueuedSegments(segmentQueue.current.length);
    setProcessing(true);
    void drainSegmentQueue(session);
  }

  async function drainSegmentQueue(session: number) {
    if (drainingSession.current !== null) return;
    drainingSession.current = session;
    try {
      while (session === captureSession.current && segmentQueue.current.length) {
        const queue = segmentQueue.current;
        const pending = queue.next(item => recognize(item, session));
        setQueuedSegments(queue.length);
        const next = await pending;
        if (!mounted.current || session !== captureSession.current) return;
        setQueuedSegments(queue.length);
        if (!next) continue;
        try {
          if (next.review) await onTranscriptRef.current(next.text, next.sequence, true);
          else await onTranscriptRef.current(next.text, next.sequence);
        } catch (error) {
          // One failed handoff must not strand the phrases queued behind it.
          if (mounted.current && session === captureSession.current) {
            showError(error instanceof Error ? error.message : t("Transcription failed."));
          }
        }
      }
    } catch (error) {
      if (mounted.current && session === captureSession.current) {
        showError(error instanceof Error ? error.message : t("Transcription failed."));
      }
    } finally {
      if (drainingSession.current === session) {
        drainingSession.current = null;
        if (mounted.current && (!input.current || wantsCapture.current)) setProcessing(false);
      }
    }
  }

  async function recognize({ wav, sequence, manual }: VoiceSegment, session: number) {
    if (!mounted.current || session !== captureSession.current) return;
    const job = new AbortController();
    activeRequestAbort.current = job;
    try {
      const transcript = await transcribeRecording(wav, sequence, job);
      if (!mounted.current || session !== captureSession.current) return;
      if (transcript) return transcript;
      if (manual) showError(t("No speech was recognized."));
    } catch (error) {
      if (mounted.current && session === captureSession.current) {
        showError(error instanceof Error ? error.message : t("Transcription failed."));
      }
    } finally {
      if (activeRequestAbort.current === job) activeRequestAbort.current = null;
    }
  }

  function startRecorder(stream: MediaStream, session: number, captureStopSequence?: number) {
    try {
      const preferred = ["audio/webm;codecs=opus", "audio/webm", "audio/ogg;codecs=opus"]
        .find((mime) => MediaRecorder.isTypeSupported(mime));
      const nextRecorder = preferred ? new MediaRecorder(stream, { mimeType: preferred }) : new MediaRecorder(stream);
      const chunks: Blob[] = [];
      recorder.current = nextRecorder;
      nextRecorder.ondataavailable = (event) => { if (event.data.size > 0) chunks.push(event.data); };
      nextRecorder.onerror = () => {
        if (session !== captureSession.current || recorder.current !== nextRecorder) return;
        showError(t("The browser could not record from the selected microphone."));
        abortCapture();
      };
      nextRecorder.onstart = () => {
        if (!mounted.current || session !== captureSession.current || !wantsCapture.current || nextRecorder !== recorder.current) return;
        setArming(false);
        setRecording(true);
        startRecordingTimers();
      };
      nextRecorder.onstop = () => {
        if (session !== captureSession.current || recorder.current !== nextRecorder) return;
        recorder.current = null;
        wantsCapture.current = false;
        setArming(false);
        clearRecordingTimers();
        scheduleWarmRelease();
        if (mounted.current) setRecording(false);
        setProcessing(true);
        void finishHoldRecording(nextRecorder.mimeType || preferred || "audio/webm", chunks, session, captureStopSequence);
      };
      nextRecorder.start(100);
    } catch (error) {
      recorder.current = null;
      setArming(false);
      wantsCapture.current = false;
      releaseMicrophone();
      if (mounted.current) showError(error instanceof Error ? error.message : t("The browser could not start microphone recording."));
    }
  }

  function stopHoldRecording(discard = false) {
    clearRecordingTimers();
    if (!discard && input.current && !input.current.vad) {
      void finishPCM();
      return;
    }
    if (!discard && wantsCapture.current && !recorder.current) {
      abortCapture();
      return;
    }
    wantsCapture.current = false;
    const current = recorder.current;
    if (discard) recorder.current = null;
    if (current && current.state !== "inactive") {
      if (!discard && mounted.current) setProcessing(true);
      current.stop();
    }
    if (mounted.current) {
      setArming(false);
      setRecording(false);
    }
  }

  async function finishHoldRecording(mimeType: string, chunks: Blob[], session: number, captureStopSequence?: number) {
    const blob = new Blob(chunks, { type: mimeType });
    if (blob.size === 0 || !mounted.current || session !== captureSession.current) {
      if (mounted.current && session === captureSession.current) setProcessing(false);
      return;
    }
    try {
      const context = decoderContext.current ?? new AudioContext();
      decoderContext.current = context;
      const wav = await recordingToWAV(blob, context, { normalize: true });
      const transcript = await recognize({ wav, sequence: captureStopSequence, manual: true }, session);
      if (transcript && mounted.current && session === captureSession.current) {
        await onTranscriptRef.current(transcript, captureStopSequence);
      }
    } catch (error) {
      if (mounted.current && session === captureSession.current) showError(error instanceof Error ? error.message : t("Transcription failed."));
    } finally {
      if (mounted.current && session === captureSession.current) {
        setProcessing(false);
        scheduleWarmRelease();
      }
    }
  }

  function abortCapture() {
    captureSession.current++;
    wantsCapture.current = false;
    segmentQueue.current = new VoiceSegmentQueue();
    drainingSession.current = null;
    wasSpeaking.current = false;
    openingPCM.current?.abort();
    openingPCM.current = null;
    input.current?.pcm.stop();
    input.current = null;
    activeRequestAbort.current?.abort();
    activeRequestAbort.current = null;
    stopHoldRecording(true);
    releaseMicrophone();
    if (mounted.current) {
      setQueuedSegments(0);
      setArming(false);
      setListening(false);
      setSpeechDetected(false);
      setRecording(false);
      setProcessing(false);
      setInputLevel(0);
    }
  }

  function releaseMicrophone() {
    clearWarmTimer();
    microphoneStream.current?.getTracks().forEach((track) => track.stop());
    microphoneStream.current = null;
    if (mounted.current) setMicrophoneReady(false);
    const context = decoderContext.current;
    decoderContext.current = null;
    if (context) void context.close().catch(() => undefined);
  }

  function startRecordingTimers() {
    clearRecordingTimers();
    setRecordingSecondsLeft(HOLD_RECORDING_LIMIT_SECONDS);
    const startedAt = Date.now();
    countdownTimer.current = window.setInterval(() => {
      const left = HOLD_RECORDING_LIMIT_SECONDS - Math.floor((Date.now() - startedAt) / 1000);
      setRecordingSecondsLeft(Math.max(0, left));
    }, 1000);
    recordingTimer.current = window.setTimeout(() => stopHoldRecording(), HOLD_RECORDING_LIMIT_SECONDS * 1000);
  }

  function clearRecordingTimers() {
    if (recordingTimer.current !== null) window.clearTimeout(recordingTimer.current);
    if (countdownTimer.current !== null) window.clearInterval(countdownTimer.current);
    recordingTimer.current = null;
    countdownTimer.current = null;
  }

  function scheduleWarmRelease() {
    if (warmTimer.current !== null || !microphoneStream.current || !mounted.current) return;
    warmTimer.current = window.setTimeout(() => {
      warmTimer.current = null;
      if (!recorder.current && !input.current && !wantsCapture.current) releaseMicrophone();
    }, WARM_MICROPHONE_MS);
  }

  function clearWarmTimer() {
    if (warmTimer.current !== null) window.clearTimeout(warmTimer.current);
    warmTimer.current = null;
  }

  async function savePreference(patch: Partial<VoiceInputPreferences>) {
    setSavingPreferences(true);
    try {
      const saved = await api.saveVoiceInputPreferences(patch as Parameters<typeof api.saveVoiceInputPreferences>[0]);
      setMode(normalizeMode(saved.input_mode));
      setSensitivity(saved.input_sensitivity);
      setSilenceMillis(saved.input_silence_ms);
      const nextProcessing = normalizeAudioProcessing(saved.input_audio_processing ?? patch.input_audio_processing ?? audioProcessing);
      if ((saved.input_noise_suppression !== noiseSuppression || nextProcessing !== audioProcessing) && !wantsCapture.current) releaseMicrophone();
      setNoiseSuppression(saved.input_noise_suppression);
      setAudioProcessing(nextProcessing);
    } catch (error) {
      if (!wantsCapture.current) releaseMicrophone();
      setMode(normalizeMode(preferences.input_mode));
      setSensitivity(preferences.input_sensitivity);
      setSilenceMillis(preferences.input_silence_ms);
      setNoiseSuppression(preferences.input_noise_suppression);
      setAudioProcessing(normalizeAudioProcessing(preferences.input_audio_processing));
      setDspVerification("pending");
      showError(error instanceof Error ? error.message : t("Voice input preference could not be saved."));
    } finally {
      setSavingPreferences(false);
    }
  }

  function selectInput(deviceId: string) {
    if (active || deviceId === selectedDevice) return;
    releaseMicrophone();
    setSelectedDevice(deviceId);
    setDspVerification("pending");
    const label = audioInputs.find((entry) => entry.deviceId === deviceId)?.label;
    setDetectedDenoiser(isExternalDenoiserMic(label) ? label ?? "" : "");
  }

  const label = arming
    ? t("Cancel microphone startup")
    : listening
      ? t("Stop hands-free listening")
      : recording
        ? t("Stop and transcribe, {seconds} seconds remaining", { seconds: recordingSecondsLeft })
        : processing
          ? t("Finishing voice transcription")
          : mode === "hands_free"
            ? t("Start hands-free listening")
            : t("Hold to talk");
  const title = ready ? label : unavailableTitle;

  return (
    <div className="voice-input" ref={menuRef} data-open={menuOpen || undefined}>
      <div className="voice-input-control">
        <button
          type="button"
          className="voice-mic-button"
          data-active={listening || recording || undefined}
          data-state={arming ? "arming" : processing ? "processing" : microphoneReady ? "ready" : undefined}
          disabled={disabled || !ready || (processing && !listening)}
          aria-label={label}
          aria-pressed={listening || recording}
          title={title}
          onClick={mode === "hands_free" ? () => arming ? abortCapture() : listening ? void finishPCM() : void startCapture(true) : undefined}
          onPointerDown={mode === "hold" ? (event) => {
            event.preventDefault();
            event.currentTarget.setPointerCapture(event.pointerId);
            void startCapture(false);
          } : undefined}
          onPointerUp={mode === "hold" ? (event) => { event.preventDefault(); stopHoldRecording(); } : undefined}
          onPointerCancel={mode === "hold" ? abortCapture : undefined}
          onLostPointerCapture={mode === "hold" ? () => { if (wantsCapture.current) abortCapture(); } : undefined}
          onBlur={mode === "hold" ? () => { if (wantsCapture.current) abortCapture(); } : undefined}
          onKeyDown={mode === "hold" ? (event) => {
            if ((event.key === " " || event.key === "Enter") && !event.repeat) {
              event.preventDefault();
              void startCapture(false);
            }
          } : undefined}
          onKeyUp={mode === "hold" ? (event) => {
            if (event.key === " " || event.key === "Enter") {
              event.preventDefault();
              stopHoldRecording();
            }
          } : undefined}
        >
          <MicrophoneIcon size={20} />
          {recording && <span className="voice-mic-countdown" aria-hidden="true">{recordingSecondsLeft}</span>}
          {active && <span className="voice-capture-label" aria-hidden="true">
            {arming ? t("Starting microphone") : listening ? (speechDetected ? t("Speech detected") : t("Listening continuously")) : processing ? t("Transcribing") : t("Listening")}
          </span>}
        </button>
        <button
          type="button"
          className="voice-menu-trigger"
          aria-label={menuOpen ? t("Close voice input menu") : t("Open voice input menu")}
          aria-controls="voice-input-menu"
          aria-expanded={menuOpen}
          disabled={active}
          onClick={() => setMenuOpen((open) => !open)}
        >
          <span className="voice-menu-triangle" aria-hidden="true" />
        </button>
      </div>

      <div id="voice-input-menu" className="voice-input-menu" hidden={!menuOpen} aria-label={t("Voice input options")}>
        <span className="field-label">{t("Voice mode")}</span>
        <div className="voice-mode-toggle" aria-label={t("Voice mode")}>
          <button type="button" disabled={savingPreferences} aria-pressed={mode === "hold"} onClick={() => { setMode("hold"); void savePreference({ input_mode: "hold" }); }}>{t("Hold to talk")}</button>
          <button type="button" disabled={savingPreferences} aria-pressed={mode === "hands_free"} onClick={() => { setMode("hands_free"); void savePreference({ input_mode: "hands_free" }); }}>{t("Hands-free")}</button>
        </div>
        {mode === "hands_free" && <span className="voice-input-hint">
          {listening && (neural ? t("Silero active.") : t("Energy detector active."))}{" "}
          {t("Clear speech can finish early. Speech during playback goes to the draft.")}
        </span>}
        <label className="field-label" htmlFor="voice-input-device">{t("Microphone")}</label>
        <select id="voice-input-device" value={selectedDevice} disabled={active} onChange={(event) => selectInput(event.target.value)}>
          <option value="default">{t("Default microphone")}</option>
          {audioInputs.filter((input) => input.deviceId && input.deviceId !== "default").map((input) => (
            <option key={input.deviceId} value={input.deviceId}>{input.label}</option>
          ))}
        </select>
        <label className="voice-range-label" htmlFor="voice-input-sensitivity">
          <span>{t("Sensitivity")}</span><output>{sensitivity}</output>
        </label>
        <RangeInput
          id="voice-input-sensitivity"
          min={1}
          max={100}
          value={sensitivity}
          disabled={active || savingPreferences}
          onChange={(event) => setSensitivity(Number(event.target.value))}
          onPointerUp={() => void savePreference({ input_sensitivity: sensitivity })}
          onKeyUp={() => void savePreference({ input_sensitivity: sensitivity })}
        />
        <label className="voice-range-label" htmlFor="voice-input-silence">
          <span>{t("End-of-speech delay")}</span><output>{t("{seconds} s", { seconds: (silenceMillis / 1000).toFixed(1) })}</output>
        </label>
        <RangeInput
          id="voice-input-silence"
          min={300}
          max={3000}
          step={100}
          value={silenceMillis}
          disabled={active || savingPreferences}
          onChange={(event) => setSilenceMillis(Number(event.target.value))}
          onPointerUp={() => void savePreference({ input_silence_ms: silenceMillis })}
          onKeyUp={() => void savePreference({ input_silence_ms: silenceMillis })}
        />
        <label className="field-label" htmlFor="voice-input-processing">{t("Mic processing")}</label>
        <select
          id="voice-input-processing"
          value={audioProcessing}
          disabled={active || savingPreferences}
          onChange={(event) => {
            const next = normalizeAudioProcessing(event.target.value);
            if (!wantsCapture.current) releaseMicrophone();
            setDspVerification("pending");
            setAudioProcessing(next);
            void savePreference({ input_audio_processing: next });
          }}
        >
          <option value="auto">{t("Auto (recommended)")}</option>
          <option value="browser">{t("Browser filtering")}</option>
          <option value="raw">{t("Raw (external denoiser)")}</option>
        </select>
        {(audioProcessing === "raw" || (audioProcessing === "auto" && Boolean(detectedDenoiser))) ? (
          <span className="voice-input-hint" role="status">
            {dspVerification === "unconfirmed"
              ? t("The browser could not confirm that filtering is off.")
              : detectedDenoiser
                ? (dspVerification === "bypassed"
                  ? t("External noise cancellation detected ({device}); browser filtering is off.", { device: detectedDenoiser })
                  : t("External noise cancellation detected ({device}); browser filtering will be disabled when recording starts.", { device: detectedDenoiser }))
                : (dspVerification === "bypassed"
                  ? t("Browser filtering is off for external denoiser input.")
                  : t("Browser filtering will be disabled when recording starts."))}
          </span>
        ) : (
          <label className="voice-menu-toggle">
            <input
              type="checkbox"
              checked={noiseSuppression}
              disabled={active || savingPreferences}
              onChange={(event) => {
                if (!wantsCapture.current) releaseMicrophone();
                setNoiseSuppression(event.target.checked);
                void savePreference({ input_noise_suppression: event.target.checked });
              }}
            />
            <span>{t("Noise suppression")}</span>
          </label>
        )}
        <div className="voice-level" aria-label={t("Microphone level {percent} percent", { percent: Math.round(inputLevel * 100) })}>
          <span style={{ width: `${Math.round(inputLevel * 100)}%` }} />
        </div>
        {queued > 0 && <span className="voice-queue-status" role="status">{queued === 1 ? t("1 phrase queued") : t("{count} phrases queued", { count: queued })}</span>}
        {microphoneReady && <button type="button" className="voice-release-button" disabled={active} onClick={abortCapture}>{t("Release microphone")}</button>}
      </div>
    </div>
  );
}

function normalizeMode(mode: string): CaptureMode {
  return mode === "hold" ? "hold" : "hands_free";
}
