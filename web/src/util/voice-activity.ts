import { filteredSampler } from "./recording";

export interface SpeechDetector {
  probability(samples: Float32Array): number;
}

export interface VoiceActivityOptions {
  sampleRate: number;
  sensitivity: number;
  silenceMillis: number;
  maxPhraseSeconds?: number;
  detector?: SpeechDetector;
}

export interface VoiceActivityResult {
  level: number;
  speaking: boolean;
  segment?: Float32Array;
  brief?: boolean;
  controlOnly?: boolean;
}

// Browser-side VAD only decides phrase boundaries. The recorded speech still
// goes to the configured backend ASR worker; no transcript or command state is
// inferred in the frontend.
export class VoiceActivitySegmenter {
  private readonly neural?: NeuralGate;
  private readonly postRollFrames: number;
  private readonly fixedThreshold: number;
  private readonly noiseMultiplier: number;
  private readonly silenceFrames: number;
  private readonly maxPhraseFrames: number;
  private readonly minSpeechFrames: number;
  private readonly startFrames: number;
  private readonly preRollFrames: number;
  private readonly calibrationFrames: number;
  private readonly calibrationCeiling: number;
  private readonly stable: SteadyBackground;
  private noiseFloor = 0.0015;
  private calibratedFrames = 0;
  private preRoll: Float32Array[] = [];
  private preRollLength = 0;
  private phrase: Float32Array[] = [];
  private phraseLength = 0;
  private voicedLength = 0;
  private quietLength = 0;
  private activeStreak = 0;
  private active = false;
  private readonly breakFrames: number;
  private lastBreak?: { index: number; frames: number; voiced: number; quiet: number };

  constructor(options: VoiceActivityOptions) {
    if (!Number.isFinite(options.sampleRate) || options.sampleRate <= 0) throw new Error("Voice input sample rate is invalid.");
    const { sampleRate } = options;
    const sensitivity = clamp(options.sensitivity, 1, 100);
    if (options.detector) this.neural = new NeuralGate(options.detector, sampleRate, sensitivity);
    this.fixedThreshold = 10 ** ((-30 - sensitivity * 0.3) / 20);
    this.noiseMultiplier = 1.8 + (100 - sensitivity) * 0.012;
    this.silenceFrames = Math.round(sampleRate * clamp(options.silenceMillis, 300, 3000) / 1000);
    this.maxPhraseFrames = Math.round(sampleRate * clamp(options.maxPhraseSeconds ?? 20, 5, 30));
    this.minSpeechFrames = Math.round(sampleRate * 0.18);
    this.startFrames = Math.round(sampleRate * 0.05);
    this.postRollFrames = Math.round(sampleRate * 0.25);
    // Include scorer lag and first consonants while limiting the amount
    // of motor noise the recognizer sees before a short word.
    this.preRollFrames = this.neural ? Math.round(sampleRate * 0.44) : this.postRollFrames;
    this.breakFrames = Math.round(sampleRate * 0.12);
    this.calibrationFrames = Math.round(sampleRate * 0.25);
    this.stable = new SteadyBackground(sampleRate);
    this.calibrationCeiling = 0.003 + (100 - sensitivity) * 0.00026;
  }

  push(samples: Float32Array): VoiceActivityResult {
    if (!samples.length) return { level: 0, speaking: this.active };
    const rms = rootMeanSquare(samples);
    const level = rmsLevel(rms);
    const speech = this.neural?.observe(samples, rms, this.active && !this.quietLength);
    const threshold = Math.max(this.fixedThreshold, this.noiseFloor * this.noiseMultiplier);
    if (!this.active) {
      // Only train on background. A clear first word must not become
      // the noise floor or wait for an entire calibration period.
      const calibrating = this.calibratedFrames < this.calibrationFrames;
      // After observing a quiet background, recognize a rise relative
      // to it. Digital silence alone is not a microphone noise sample.
      const cold = Math.max(this.fixedThreshold, this.calibrationCeiling * 1.5);
      const onset = this.calibratedFrames && this.noiseFloor > 0 ? Math.min(cold, threshold) : cold;
      const voiced = speech ?? (rms >= (calibrating ? onset : threshold));
      if (!this.neural && !voiced && rms < 0.08) {
        const weight = calibrating ? (this.calibratedFrames === 0 || this.noiseFloor === 0 ? 1 : 0.25) : 0.04;
        const floor = this.noiseFloor + (rms - this.noiseFloor) * weight;
        this.noiseFloor = calibrating ? Math.min(this.calibrationCeiling, floor) : floor;
      }
      if (calibrating) this.calibratedFrames += samples.length;
      this.pushPreRoll(samples);
      this.activeStreak = voiced ? this.activeStreak + samples.length : 0;
      if (this.activeStreak >= this.startFrames) {
        this.active = true;
        this.phrase = this.preRoll;
        this.phraseLength = this.preRollLength;
        this.voicedLength = this.activeStreak;
        this.preRoll = [];
        this.preRollLength = 0;
      }
      return { level, speaking: this.active };
    }

    // Keep quiet word endings, but require another full onset to
    // interrupt a pause. Don't extend a phrase with the room floor.
    const voiced = speech ?? (rms >= (this.quietLength ? threshold : Math.max(this.fixedThreshold * 0.65, this.noiseFloor * 1.5)));
    // At the cap, prefer a recent word boundary. Keep every block
    // after the pause in the next phrase without duplicating speech.
    if (voiced && this.quietLength >= this.breakFrames &&
        this.phraseLength >= this.maxPhraseFrames * 0.75 && this.voicedLength >= this.minSpeechFrames) {
      this.lastBreak = { index: this.phrase.length, frames: this.phraseLength, voiced: this.voicedLength, quiet: this.quietLength };
    }
    this.phrase.push(samples);
    this.phraseLength += samples.length;
    if (voiced) {
      this.voicedLength += samples.length;
      this.quietLength = 0;
    } else {
      this.quietLength += samples.length;
    }
    // A sustained noise rise can start as apparent speech. Learn it
    // even while active, or it can keep reopening maximum-length clips.
    const steady = this.neural ? 0 : this.stable.observe(voiced ? rms : 0, samples.length);
    if (steady) {
      this.noiseFloor = rms;
      this.calibratedFrames = this.calibrationFrames;
      this.voicedLength -= steady;
      this.quietLength = steady;
    }
    const brief = !!this.neural && this.voicedLength <= this.minSpeechFrames * 3;
    const wait = this.neural?.delay(this.silenceFrames, brief) ?? this.silenceFrames;
    if (this.quietLength >= wait) {
      // Only a completed, neural-confirmed utterance can use the lower
      // duration floor. Manual flush and hard cuts keep the regular floor.
      const controlOnly = this.voicedLength < this.minSpeechFrames;
      if (controlOnly && this.neural && this.voicedLength >= this.startFrames * 2) {
        const segment = this.copyPhrase(this.phraseLength, this.quietLength);
        this.reset();
        return { level, speaking: false, segment, brief, controlOnly };
      }
      return { level, speaking: false, segment: this.flush(), brief };
    }
    if (this.phraseLength >= this.maxPhraseFrames) {
      if (!this.quietLength && this.lastBreak) {
        const cut = this.lastBreak;
        const segment = this.copyPhrase(cut.frames, cut.quiet);
        this.phrase = this.phrase.slice(cut.index);
        this.phraseLength -= cut.frames;
        this.voicedLength -= cut.voiced;
        this.lastBreak = undefined;
        return { level, speaking: true, segment };
      }
      const continuing = this.quietLength === 0;
      const segment = this.flush();
      this.active = continuing;
      return { level, speaking: continuing, segment };
    }
    return { level, speaking: true };
  }

  flush(): Float32Array | undefined {
    if (!this.active || this.voicedLength < this.minSpeechFrames) {
      this.reset();
      return undefined;
    }
    const segment = this.copyPhrase(this.phraseLength, this.quietLength);
    this.reset();
    return segment;
  }

  reset() {
    this.preRoll = [];
    this.preRollLength = 0;
    this.phrase = [];
    this.phraseLength = 0;
    this.voicedLength = 0;
    this.quietLength = 0;
    this.activeStreak = 0;
    this.lastBreak = undefined;
    this.stable.reset();
    this.neural?.endPhrase();
    this.active = false;
  }

  private pushPreRoll(samples: Float32Array) {
    this.preRoll.push(samples);
    this.preRollLength += samples.length;
    while (this.preRollLength > this.preRollFrames && this.preRoll.length > 1) {
      const removed = this.preRoll.shift();
      this.preRollLength -= removed?.length ?? 0;
    }
  }

  private copyPhrase(frames: number, quiet: number): Float32Array {
    const outputFrames = Math.max(1, frames - quiet + Math.min(quiet, this.postRollFrames));
    const output = new Float32Array(outputFrames);
    let offset = 0;
    for (const chunk of this.phrase) {
      if (offset >= outputFrames) break;
      const length = Math.min(chunk.length, outputFrames - offset);
      output.set(chunk.subarray(0, length), offset);
      offset += length;
    }
    return output;
  }
}

// Bridge worklet-sized blocks to contiguous 512-sample inference windows.
// Keep recurrent state across phrases. A new capture starts a fresh stream.
class NeuralGate {
  private readonly window = new Float32Array(512);
  private offset = 0;
  private probability = 0;
  private peak = 0;
  private readonly texture = new Float32Array(7);
  private position = 0;
  private variableTail = 0;
  private readonly onset: number;

  constructor(private readonly detector: SpeechDetector, private readonly rate: number, sensitivity: number) {
    this.onset = 0.48 + (55 - sensitivity) * 0.005;
  }

  observe(block: Float32Array, rms: number, continuing: boolean) {
    const step = this.rate / 16000;
    const count = Math.round(block.length / step);
    const sample = step === 1 ? undefined : filteredSampler(block, step);
    for (let i = 0; i < count; i++) {
      this.window[this.offset++] = sample ? sample(i) : block[i];
      if (this.offset === this.window.length) {
        // Raise low-level input for classification only. Leave the
        // microphone waveform and the recognizer's PCM untouched.
        const gain = Math.min(6, 0.025 / Math.max(rootMeanSquare(this.window), 0.0001));
        if (gain > 1) for (let j = 0; j < this.window.length; j++) this.window[j] *= gain;
        this.probability = this.detector.probability(this.window);
        this.offset = 0;
      }
    }
    // A motor starting up can briefly score like speech. Compare the
    // high-frequency fraction (first-difference RMS / RMS) across 140 ms.
    // A changing level alone is insufficient. Ignore single click outliers.
    let difference = 0;
    for (let i = 1; i < block.length; i++) difference += (block[i] - block[i - 1]) ** 2;
    this.texture[this.position] = rms > 0.00012 ? Math.sqrt(difference / block.length) / rms : 0;
    this.position = (this.position + 1) % this.texture.length;
    let low = Infinity, high = 0, secondLow = Infinity, secondHigh = 0;
    for (const value of this.texture) {
      if (!value) continue;
      secondLow = Math.min(secondLow, Math.max(value, low));
      secondHigh = Math.max(secondHigh, Math.min(value, high));
      low = Math.min(low, value);
      high = Math.max(high, value);
    }
    const varied = secondHigh >= 1.2 * secondLow;
    this.variableTail = varied ? this.rate * 0.08 : Math.max(0, this.variableTail - block.length);
    const steady = !varied && !(continuing && this.variableTail);
    const threshold = steady ? Math.min(0.99, 0.97 + (this.onset - 0.48) * 0.25) : this.onset;
    const active = rms > 0.00012 && this.probability >= threshold - (continuing ? (steady ? 0.12 : 0.15) : 0);
    if (active) this.peak = Math.max(this.peak, this.probability);
    return active;
  }

  delay(limit: number, brief: boolean) {
    if (limit > this.rate * 0.9 || this.peak < 0.85 || this.probability >= this.onset - 0.15) return limit;
    return Math.min(limit, Math.round(Math.max(this.rate * 0.3, limit * (brief ? 0.76 : 0.8))));
  }

  endPhrase() {
    this.peak = 0;
  }
}

// Require a long uninterrupted run of similar energy before treating
// a loud fan or hum as background. Brief quiet passages, syllables and
// deliberate pauses must not raise the onset threshold.
class SteadyBackground {
  private readonly minimumFrames: number;
  private frames = 0;
  private low = 0;
  private high = 0;

  constructor(sampleRate: number) {
    this.minimumFrames = Math.ceil(sampleRate * 1.4);
  }

  reset() { this.frames = 0; }

  observe(rms: number, length: number) {
    if (!rms) {
      this.reset();
      return 0;
    }
    if (!this.frames || Math.max(rms, this.high) > Math.min(rms, this.low) * 1.5) {
      this.frames = 0;
      this.low = this.high = rms;
    }
    this.low = Math.min(this.low, rms);
    this.high = Math.max(this.high, rms);
    this.frames += length;
    return this.frames >= this.minimumFrames ? this.frames : 0;
  }
}

function rootMeanSquare(samples: Float32Array): number {
  let sum = 0;
  for (const sample of samples) sum += sample * sample;
  return Math.sqrt(sum / samples.length);
}

function rmsLevel(rms: number): number {
  if (rms <= 0) return 0;
  return clamp((20 * Math.log10(rms) + 60) / 60, 0, 1);
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}
