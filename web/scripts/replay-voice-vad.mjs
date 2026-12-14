// Offline benchmark companion to scripts/compare-voice-vad.py. No app,
// browser, device, microphone or external recognizer connection.
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

const web = fileURLToPath(new URL("..", import.meta.url));
const dir = process.argv[2];
const { outputFiles } = await build({
  stdin: {
    contents: 'export * from "./voice-activity"; export * from "./silero";',
    resolveDir: join(web, "src", "util"),
  },
  bundle: true, format: "esm", write: false,
});
const { VoiceActivitySegmenter, Silero, verifySilero } = await import(
  "data:text/javascript;base64," + Buffer.from(outputFiles[0].contents).toString("base64")
);
const model = await verifySilero(Uint8Array.from(readFileSync(join(web, "assets/silero-9e2449e1.onnx"))).buffer);
const cases = JSON.parse(readFileSync(join(dir, "cases.json"), "utf8")).map(row => ({
  ...row, samples: new Float32Array(Uint8Array.from(readFileSync(join(dir, row.id + ".bin"))).buffer),
}));
function start(neural) {
  return new VoiceActivitySegmenter({
    sampleRate: 16000, sensitivity: 55, silenceMillis: 900,
    detector: neural ? new Silero(model) : undefined,
  });
}

function run(vad, row, saveTo) {
  const ends = [];
  let starts = 0, active = false;
  for (let off = 0; off + 320 <= row.samples.length; off += 320) {
    const result = vad.push(row.samples.subarray(off, off + 320));
    if (result.speaking && !active) starts++;
    active = result.speaking;
    if (result.segment) {
      if (saveTo && !ends.length) writeFileSync(saveTo, new Uint8Array(result.segment.buffer,
        result.segment.byteOffset, result.segment.byteLength));
      ends.push((off + 320 - row.end) / 16);
    }
  }
  return { starts, ends, active };
}

const report = {};
for (const neural of [false, true]) {
  const name = neural ? "browser Silero" : "energy";
  const started = performance.now();
  const decode = process.argv.includes("--decode");
  const rows = cases.map(row => run(start(neural), row,
    decode ? join(dir, name + "-" + row.id + ".pcm") : undefined).ends);
  const ms = performance.now() - started;
  report[name] = { rows, ms };
  if (process.argv.includes("--soak")) {
    const stream = cases.filter(row => !/^(cold|mix|tts|pause)/.test(row.mode));
    const vad = start(neural);
    const soak = { samples: 0, intended: 0, starts: 0, ends: 0, mismatched: 0, heap: [] };
    for (let i = 0; soak.samples < 1800 * 16000; i++) {
      const row = stream[(i * 17) % stream.length];
      const expected = Number(row.mode !== "motorOnly");
      const { starts, ends, active } = run(vad, row);
      soak.starts += starts;
      soak.intended += expected;
      soak.ends += ends.length;
      if (ends.length !== expected || active || ends.some(delay => delay < 0)) soak.mismatched++;
      soak.samples += row.samples.length - row.samples.length % 320;
      if (soak.samples >= (soak.heap.length + 1) * 300 * 16000) {
        global.gc?.();
        soak.heap.push(process.memoryUsage().heapUsed);
      }
    }
    report[name].soak = soak;
  }
}
console.log(JSON.stringify(report));
