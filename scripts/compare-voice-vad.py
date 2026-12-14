"""Compare local detector boundaries on twelve synthetic, mono 16 kHz WAVs.

See docs/speech-detectors-2026-12-13.md for inputs and reference settings.
The only subprocess runs the repository's browser detector offline via Node.
"""
import argparse
import hashlib
from http.client import HTTPConnection
import io
import re
import json
from pathlib import Path
import subprocess
import tempfile
import time
import wave

import numpy as np
import sherpa_onnx as sherpa

ROOT = Path(__file__).resolve().parents[1]
RATE = 16000
RMS = 0.045
SILERO = ROOT / "web/assets/silero-9e2449e1.onnx"
TEN_HASH = "718cb7eef47e3cf5ddbe7e967a7503f46b8b469c0706872f494dfa921b486206"


def normalized(signal):
    return signal * (RMS / np.mean(signal * signal) ** 0.5)


def read_clip(path):
    with wave.open(str(path), "rb") as audio:
        if (audio.getnchannels(), audio.getsampwidth(), audio.getframerate()) != (1, 2, RATE):
            raise ValueError(f"{path.name} must be mono 16 kHz PCM16")
        samples = np.frombuffer(audio.readframes(audio.getnframes()), "<i2").astype(np.float32) / 32768
    bounds = np.flatnonzero(abs(samples) > 0.01)
    if not len(bounds):
        raise ValueError(f"{path.name} has no usable signal")
    return normalized(samples[bounds[0]:bounds[-1]+1])


def motor(size, seed):
    rng = np.random.default_rng(seed)
    t = np.arange(size) / RATE
    hz = 127 + 5 * seed + 48 * np.sin(2 * np.pi * (0.6 + seed * 0.04) * t)
    phase = 2 * np.pi * np.cumsum(hz + 11 * np.sin(2 * np.pi * 2.3 * t)) / RATE
    y = np.sin(phase) + 0.35 * np.sin(2 * phase) + 0.21 * np.sin(4 * phase)
    y += 0.13 * np.sin(7 * phase) + 0.12 * rng.normal(size=size)
    y *= 0.63 + 0.37 * np.sin(phase[0] + t * (9.7 + 0.08 * seed))
    for pos in range(RATE // 2, size - 240, RATE + seed * 733):
        y[pos:pos+240] += rng.normal(size=240) * np.linspace(1, 0, 240)
    return normalized(y)


def pause(clip, millis):
    # Stress timing only. The lowest-energy frame may be inside a word.
    energy = np.mean(clip[:len(clip)//160*160].reshape(-1, 160)**2, axis=1)
    third = len(energy) // 3
    cut = (np.argmin(energy[third:2*third]) + third) * 160
    return np.concatenate((clip[:cut], np.zeros(millis * 16), clip[cut:]))


def mixtures(folder):
    clips = [read_clip(folder / f"{prefix}{n}.wav") for prefix in ("", "z") for n in range(6)]
    for mode in ("clean", "cold", "quiet", "motor12", "motor6", "motor0", "mix12",
                 "mix6", "motorOnly", "ttsOnly", "pause400", "pause600"):
        for i, clip in enumerate(clips):
            background = clips[11 if i < 6 else 5]
            if mode.endswith("Only"):
                clip = np.zeros(len(background))
            if mode.startswith("pause"):
                if i in (0, 1, 6, 7):
                    continue
                clip = pause(clip, int(mode[-3:]))
            start = 0 if mode == "cold" else RATE
            end = start + len(clip)
            signal = np.zeros(end + 2 * RATE)
            signal[start:end] = clip * (0.08 if mode == "quiet" else 1)
            if mode.startswith("motor"):
                db = 6 if mode == "motorOnly" else int(mode[5:])
                signal += motor(len(signal), i) * 10 ** (-db / 20)
            if mode.startswith("mix") or mode == "ttsOnly":
                other = background[:len(clip) + 6400]
                db = 6 if mode == "ttsOnly" else int(mode[3:])
                signal[start-3200:start-3200+len(other)] += other * 10 ** (-db / 20)
            yield dict(id=f"{mode}_{i}", mode=mode, end=end), signal.clip(-1, 1).astype("<f4")


def reference(name, path, corpus, threshold, destination):
    cfg = sherpa.VadModelConfig()
    model = getattr(cfg, name + "_vad")
    model.model = str(path)
    model.threshold = threshold
    model.min_speech_duration = 0.1
    model.min_silence_duration = 0.5
    model.window_size = 512 if name == "silero" else 256
    vad = sherpa.VoiceActivityDetector(cfg, buffer_size_in_seconds=60)
    rows = []
    start = time.perf_counter()
    for row, samples in corpus:
        vad.reset()
        ends = []
        for offset in range(0, len(samples) - 319, 320):
            vad.accept_waveform(samples[offset:offset+320])
            while not vad.empty():
                if destination and not ends:
                    segment = vad.front
                    left = max(0, segment.start - 5000)
                    right = min(offset + 320, segment.start + len(segment.samples) + 4000)
                    samples[left:right].tofile(destination / f"{name} {threshold}-{row['id']}.pcm")
                ends.append((offset + 320 - row["end"]) / 16)
                vad.pop()
        rows.append(ends)
    return dict(rows=rows, ms=1000 * (time.perf_counter() - start))


# Fixed synthetic prompts in the order produced by new-voice-vad-fixtures.ps1.
PROMPTS = (
    "Stop", "Pause", "Keep the same speed", "Please slow down a little",
    "What is playing right now", "Tell me how to change the pattern without changing the speed",
    "Stop", "Pause", "Please continue", "Do not stop yet", "Keep the speed the same",
    "I want to know which pattern is playing",
)


def loopback_decoder(port):
    """Call a user-selected local Parakeet runner directly. Never send text to Chat."""
    if not 1 <= port <= 65535:
        raise ValueError("Invalid loopback port")

    def decode(samples):
        pcm = np.floor(samples.clip(-1, 1) * np.where(samples < 0, 32768., 32767.) + 0.5)
        buffer = io.BytesIO()
        with wave.open(buffer, "wb") as output:
            output.setparams((1, 2, RATE, 0, "NONE", ""))
            output.writeframes(pcm.astype("<i2").tobytes())
        data = (b'--vadbench\r\nContent-Disposition: form-data; name="file"; filename="test.wav"\r\n'
                b'Content-Type: audio/wav\r\n\r\n' + buffer.getvalue() + b'\r\n--vadbench--\r\n')
        connection = HTTPConnection("127.0.0.1", port, timeout=30)
        try:
            connection.request("POST", "/v1/audio/transcriptions", data,
                               {"Content-Type": "multipart/form-data; boundary=vadbench"})
            response = connection.getresponse()
            if response.status != 200:
                raise RuntimeError(f"Runner returned HTTP {response.status}")
            return json.loads(response.read(65536))["text"]
        finally:
            connection.close()

    return decode


def memory_decoder(model, threads):
    recognizer = sherpa.OfflineRecognizer.from_transducer(
        encoder=str(model / "encoder.int8.onnx"), decoder=str(model / "decoder.int8.onnx"),
        joiner=str(model / "joiner.int8.onnx"), tokens=str(model / "tokens.txt"),
        model_type="nemo_transducer", provider="cpu", decoding_method="greedy_search",
        num_threads=threads)

    def decode(samples):
        stream = recognizer.create_stream()
        stream.accept_waveform(RATE, samples)
        recognizer.decode_stream(stream)
        return stream.result.text

    return decode


def score(decoder, folder, report, manifest):
    def words(text):
        return re.findall("[a-z]+", text.lower())

    for name, run in report.items():
        correct, times = {}, []
        for row, ends in zip(manifest, run["rows"]):
            if len(ends) != 1 or row["mode"].endswith("Only"):
                continue
            samples = np.fromfile(folder / f"{name}-{row['id']}.pcm", "<f4")
            tick = time.perf_counter()
            text = decoder(samples)
            times.append(1000 * (time.perf_counter() - tick))
            target = PROMPTS[int(row["id"].split("_")[1])]
            correct[row["mode"]] = correct.get(row["mode"], 0) + int(words(text) == words(target))
        run["exact"] = correct
        if times:
            run["decode_ms"] = np.percentile(times, [50, 95]).round(1).tolist()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("wav", type=Path)
    parser.add_argument("--ten", type=Path, help="Verified TEN model for local comparison only")
    parser.add_argument("--soak", action="store_true")
    parser.add_argument("--sweep", action="store_true")
    decode = parser.add_mutually_exclusive_group()
    decode.add_argument("--runner-port", type=int, help="Send synthetic audio to a local Parakeet server")
    decode.add_argument("--memory-model", type=Path, help="Directory of mobile int8 transducer files")
    parser.add_argument("--threads", type=int, default=8)
    args = parser.parse_args()
    decoder = None
    if args.runner_port is not None:
        decoder = loopback_decoder(args.runner_port)
    if args.memory_model:
        if not 1 <= args.threads <= 256:
            parser.error("Use 1 to 256 threads")
        decoder = memory_decoder(args.memory_model, args.threads)
    if args.ten and hashlib.sha256(args.ten.read_bytes()).hexdigest() != TEN_HASH:
        parser.error("TEN model checksum mismatch")
    corpus = list(mixtures(args.wav))
    with tempfile.TemporaryDirectory() as temp:
        for row, signal in corpus:
            signal.tofile(Path(temp) / (row["id"] + ".bin"))
        manifest = [row for row, _ in corpus]
        (Path(temp) / "cases.json").write_text(json.dumps(manifest), encoding="utf8")
        command = ["node", "--expose-gc", str(ROOT / "web/scripts/replay-voice-vad.mjs"), temp]
        if args.soak:
            command.append("--soak")
        destination = Path(temp) if decoder else None
        if decoder:
            command.append("--decode")
        report = json.loads(subprocess.check_output(command))
        for name, path in (("silero", SILERO), ("ten", args.ten)):
            if path:
                for value in ([0.35, 0.5, 0.65] if args.sweep else [0.5]):
                    report[f"{name} {value}"] = reference(name, path, corpus, value, destination)
        if decoder:
            score(decoder, destination, report, manifest)
    print("One segment per clip and median endpoint ms. For controls, any output is unwanted.")
    for name, run in report.items():
        print(f"\n{name} ({run['ms']:.0f} ms offline)")
        for mode in dict.fromkeys(row["mode"] for row in manifest):
            outputs = [ends for row, ends in zip(manifest, run["rows"]) if row["mode"] == mode]
            single = [ends[0] for ends in outputs if len(ends) == 1]
            if mode.endswith("Only"):
                print(mode, "any output", sum(bool(x) for x in outputs), "/", len(outputs))
            else:
                delay = round(np.median(single)) if single else "-"
                exact = f" exact {run['exact'].get(mode, 0)}" if decoder else ""
                print(mode, len(single), "/", len(outputs), delay, exact)
        if "decode_ms" in run:
            print("Decode p50/p95 ms", run["decode_ms"])
        if "soak" in run:
            print("30-minute replay", run["soak"])


if __name__ == "__main__":
    main()
