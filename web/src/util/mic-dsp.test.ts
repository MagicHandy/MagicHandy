import { describe, expect, it, vi } from "vitest";
import { isExternalDenoiserMic, negotiateMicrophoneDSP, normalizeAudioProcessing, resolveMicrophoneConstraints } from "./mic-dsp";

describe("mic-dsp", () => {
  it("normalizes audio processing preference safely", () => {
    expect(normalizeAudioProcessing("raw")).toBe("raw");
    expect(normalizeAudioProcessing("browser")).toBe("browser");
    expect(normalizeAudioProcessing("auto")).toBe("auto");
    expect(normalizeAudioProcessing(undefined)).toBe("auto");
    expect(normalizeAudioProcessing("unknown")).toBe("auto");
  });

  it("detects common virtual denoiser microphone labels", () => {
    expect(isExternalDenoiserMic("Microphone (NVIDIA Broadcast)")).toBe(true);
    expect(isExternalDenoiserMic("Default - Microphone (NVIDIA Broadcast)")).toBe(true);
    expect(isExternalDenoiserMic("RTX Voice (Virtual Audio Device)")).toBe(true);
    expect(isExternalDenoiserMic("Krisp Microphone")).toBe(true);
    expect(isExternalDenoiserMic("SteelSeries Sonar - Microphone")).toBe(true);
    expect(isExternalDenoiserMic("VoiceMeeter Output (VB-Audio VoiceMeeter VAIO)")).toBe(true);
    expect(isExternalDenoiserMic("RNNoise Virtual Microphone")).toBe(true);
    expect(isExternalDenoiserMic("Shure MV7 USB Microphone")).toBe(false);
    expect(isExternalDenoiserMic("")).toBe(false);
    expect(isExternalDenoiserMic(undefined)).toBe(false);
  });

  it("bypasses browser DSP automatically for NVIDIA Broadcast in auto mode", () => {
    const resolved = resolveMicrophoneConstraints({
      processing: "auto",
      noiseSuppression: true,
      deviceId: "default",
      deviceLabel: "Default - Microphone (NVIDIA Broadcast)",
    });
    expect(resolved.bypassBrowserDSP).toBe(true);
    expect(resolved.detectedDenoiser).toBe(true);
    expect(resolved.audio).toEqual({
      echoCancellation: false,
      autoGainControl: false,
      noiseSuppression: false,
    });
  });

  it("keeps browser DSP enabled for normal microphones in auto mode", () => {
    const resolved = resolveMicrophoneConstraints({
      processing: "auto",
      noiseSuppression: true,
      deviceId: "mic-1",
      deviceLabel: "Blue Yeti Stereo Microphone",
    });
    expect(resolved.bypassBrowserDSP).toBe(false);
    expect(resolved.detectedDenoiser).toBe(false);
    expect(resolved.audio).toEqual({
      echoCancellation: true,
      autoGainControl: true,
      noiseSuppression: true,
      deviceId: { exact: "mic-1" },
    });
  });

  it("honors explicit browser override even on NVIDIA Broadcast", () => {
    const resolved = resolveMicrophoneConstraints({
      processing: "browser",
      noiseSuppression: true,
      deviceId: "default",
      deviceLabel: "Microphone (NVIDIA Broadcast)",
    });
    expect(resolved.bypassBrowserDSP).toBe(false);
    expect(resolved.audio).toEqual({
      echoCancellation: true,
      autoGainControl: true,
      noiseSuppression: true,
    });
  });

  it("honors explicit raw mode on any microphone", () => {
    const resolved = resolveMicrophoneConstraints({
      processing: "raw",
      noiseSuppression: true,
      deviceId: "default",
      deviceLabel: "Blue Yeti Stereo Microphone",
    });
    expect(resolved.bypassBrowserDSP).toBe(true);
    expect(resolved.audio).toEqual({
      echoCancellation: false,
      autoGainControl: false,
      noiseSuppression: false,
    });
  });

  it("reports unconfirmed when track getSettings() omits DSP flags", async () => {
    const track = {
      label: "Microphone (NVIDIA Broadcast)",
      applyConstraints: vi.fn().mockResolvedValue(undefined),
      getSettings: () => ({}),
      stop: vi.fn(),
    } as unknown as MediaStreamTrack;
    const stream = {
      getAudioTracks: () => [track],
      getTracks: () => [track],
    } as unknown as MediaStream;

    const result = await negotiateMicrophoneDSP({
      initialStream: stream,
      initialBypass: true,
      processing: "auto",
      noiseSuppression: true,
      selectedDevice: "default",
      ownsStream: () => true,
      replaceStream: vi.fn(),
      openStream: vi.fn(),
    });
    expect(result.verification).toBe("unconfirmed");
  });
});
