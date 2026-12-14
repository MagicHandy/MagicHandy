export const ASR_SAMPLE_RATE = 16000;

export async function recordingToWAV(
  recording: Blob,
  decoder?: AudioContext,
  options?: { normalize?: boolean },
): Promise<Blob> {
  const context = decoder ?? new AudioContext();
  try {
    const decoded = await context.decodeAudioData(await recording.arrayBuffer());
    const frameCount = Math.max(1, Math.ceil(decoded.duration * ASR_SAMPLE_RATE));
    const resampler = new OfflineAudioContext(1, frameCount, ASR_SAMPLE_RATE);
    const source = resampler.createBufferSource();
    // Web Audio performs filtered sample-rate conversion and its standard
    // channel downmix without a browser-rate JavaScript copy.
    source.buffer = decoded;
    source.connect(resampler.destination);
    source.start();
    const rendered = await resampler.startRendering();
    return new Blob([encodePCM16WAV([rendered.getChannelData(0)], ASR_SAMPLE_RATE, options)], { type: "audio/wav" });
  } catch (error) {
    const detail = error instanceof Error ? `: ${error.message}` : "";
    throw new Error(`The browser could not convert the microphone recording to WAV${detail}`);
  } finally {
    if (!decoder) await context.close().catch(() => undefined);
  }
}

// Active-sample RMS boost with a low-amplitude cutoff for quiet microphone
// captures (e.g. raw mode without browser AGC) before ASR upload. Never
// exceeds +12 dB (4x) and respects a -1 dBFS peak ceiling so speech never clips.
export function normalizeSpeechForASR(samples: Float32Array): Float32Array {
  const activeThreshold = 0.001;
  const minActiveSamples = 160; // ~10 ms at 16 kHz
  const targetRMS = 0.1; // -20 dBFS
  const maxGain = 4.0; // +12 dB
  const maxPeak = 10 ** (-1 / 20); // -1 dBFS (~0.8913)

  let sumSq = 0;
  let activeCount = 0;
  let peak = 0;
  for (let i = 0; i < samples.length; i++) {
    const abs = Math.abs(samples[i]);
    if (abs > peak) peak = abs;
    if (abs > activeThreshold) {
      sumSq += abs * abs;
      activeCount++;
    }
  }
  if (activeCount < minActiveSamples || peak <= activeThreshold) return samples;
  const activeRMS = Math.sqrt(sumSq / activeCount);
  if (activeRMS <= 0 || activeRMS >= targetRMS) return samples;
  const gain = Math.min(maxGain, targetRMS / activeRMS, maxPeak / peak);
  if (gain <= 1.05) return samples;

  const scaled = new Float32Array(samples.length);
  for (let i = 0; i < samples.length; i++) {
    scaled[i] = samples[i] * gain;
  }
  return scaled;
}

export function encodePCM16WAV(
  channels: Float32Array[],
  sourceSampleRate: number,
  options?: { normalize?: boolean },
): Uint8Array<ArrayBuffer> {
  if (!channels.length || !channels[0]?.length || !Number.isFinite(sourceSampleRate) || sourceSampleRate <= 0) {
    throw new Error("Recorded audio contains no samples.");
  }
  const sourceFrames = Math.min(...channels.map((channel) => channel.length));
  const outputFrames = Math.max(1, Math.round(sourceFrames * ASR_SAMPLE_RATE / sourceSampleRate));
  const bytes = new Uint8Array(44 + outputFrames * 2);
  const view = new DataView(bytes.buffer);

  writeASCII(bytes, 0, "RIFF");
  view.setUint32(4, bytes.length - 8, true);
  writeASCII(bytes, 8, "WAVE");
  writeASCII(bytes, 12, "fmt ");
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, ASR_SAMPLE_RATE, true);
  view.setUint32(28, ASR_SAMPLE_RATE * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  writeASCII(bytes, 36, "data");
  view.setUint32(40, outputFrames * 2, true);

  if (sourceSampleRate === ASR_SAMPLE_RATE && channels.length === 1) {
    const mono = options?.normalize ? normalizeSpeechForASR(channels[0]) : channels[0];
    for (let frame = 0; frame < outputFrames; frame++) {
      view.setInt16(44 + frame * 2, pcm16(mono[frame]), true);
    }
    return bytes;
  }

  const mono = channels.length === 1 ? channels[0] : new Float32Array(sourceFrames);
  if (channels.length > 1) {
    for (let frame = 0; frame < sourceFrames; frame++) {
      let sum = 0;
      for (const channel of channels) sum += channel[frame];
      mono[frame] = sum / channels.length;
    }
  }
  const sampleAt = filteredSampler(mono, sourceSampleRate / ASR_SAMPLE_RATE);
  if (options?.normalize) {
    const resampled = new Float32Array(outputFrames);
    for (let frame = 0; frame < outputFrames; frame++) {
      resampled[frame] = sampleAt(frame);
    }
    const normalized = normalizeSpeechForASR(resampled);
    for (let frame = 0; frame < outputFrames; frame++) {
      view.setInt16(44 + frame * 2, pcm16(normalized[frame]), true);
    }
    return bytes;
  }
  for (let frame = 0; frame < outputFrames; frame++) {
    view.setInt16(44 + frame * 2, pcm16(sampleAt(frame)), true);
  }
  return bytes;
}

// The worklet normally runs in a 16 kHz context. On browsers that require
// the device rate, suppress energy above the output Nyquist limit instead
// of simply taking every third sample. Reuse each fractional-delay kernel
// for the rest of the phrase (one kernel for the common 48 kHz fallback).
// Kernels depend only on the rate ratio and phase. Keep them across calls:
// hands-free detection resamples every 20 ms block at native capture rates.
const samplerKernels = new Map<number, Float32Array[]>();

export function filteredSampler(input: Float32Array, step: number) {
  if (step === 1) return (i: number) => input[i];
  const radius = Math.min(128, Math.ceil(14 * Math.max(step, 1)));
  const cutoff = 0.875 / Math.max(step, 1);
  let kernels = samplerKernels.get(step);
  if (!kernels) samplerKernels.set(step, kernels = []);
  function kernel(phase: number) {
    const weights = new Float32Array(radius * 2);
    let sum = 0;
    for (let k = 0; k < weights.length; k++) {
      const x = Math.PI * (k - radius + 1 - phase / 128);
      const sinc = x === 0 ? cutoff : Math.sin(cutoff * x) / x;
      weights[k] = sinc * (0.5 + 0.5 * Math.cos(x / radius));
      sum += weights[k];
    }
    for (let k = 0; k < weights.length; k++) weights[k] /= sum;
    return weights;
  }
  return (i: number) => {
    const at = i * step;
    const center = Math.floor(at);
    const phase = Math.round((at - center) * 128);
    const weights = kernels[phase] ??= kernel(phase);
    const start = center - radius + 1;
    let sample = 0;
    for (let k = 0; k < weights.length; k++) {
      sample += weights[k] * input[Math.max(0, Math.min(input.length - 1, start + k))];
    }
    return sample;
  };
}

function pcm16(sample: number) {
  const value = Math.max(-1, Math.min(1, sample));
  return Math.round(value * (value < 0 ? 32768 : 32767));
}

function writeASCII(target: Uint8Array, offset: number, value: string) {
  for (let index = 0; index < value.length; index += 1) target[offset + index] = value.charCodeAt(index);
}
