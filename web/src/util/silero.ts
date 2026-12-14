// Fixed-shape evaluation of the pinned 16 kHz Silero graph. Only the
// reviewed model is accepted. No ONNX interpreter, network service, WASM
// runtime or microphone data is needed to initialize it. See the reference
// parity test before changing the graph or its tensor layout.
const digest = "9e2449e1087496d8d4caba907f23e0bd3f78d91fa552479bb9c23ac09cbb1fd6";
const modelURL = "/assets/silero-9e2449e1.onnx";
type Vector = Float32Array;
const vector = (length: number) => new Float32Array(length);
const sigmoid = (x: number) => 1 / (1 + Math.exp(-x));

function dot(matrix: Vector, row: number, x: Vector, start = 0, length = x.length) {
  let sum = 0;
  let index = row * length;
  for (let i = start; i < start + length; i++) sum += x[i] * matrix[index++];
  return sum;
}

// Raw tensor byte positions from the SHA-pinned graph (some are unaligned).
// Copy each tensor once. Only recurrent state and scratch space are per stream.
function tensors(model: ArrayBuffer) {
  const weights = (offset: number, n: number) => new Float32Array(model.slice(offset, offset + n * 4));
  function block(inputs: number, outputs: number, depth: number, depthBias: number,
    point: number, pointBias: number, conv: number, convBias: number, skip?: number, skipBias?: number) {
    return {
      inputs, outputs, depth: weights(depth, inputs * 5), depthBias: weights(depthBias, inputs),
      point: weights(point, inputs * outputs), pointBias: weights(pointBias, outputs),
      conv: weights(conv, outputs * outputs), convBias: weights(convBias, outputs),
      skip: skip && skipBias ? { matrix: weights(skip, inputs * outputs), bias: weights(skipBias, outputs) } : null,
    };
  }
  function recurrent(input: number, hidden: number, bias: number) {
    return { input: weights(input, 256 * 64), hidden: weights(hidden, 256 * 64), bias: weights(bias, 512) };
  }
  return {
    basis: weights(18338, 258 * 256), filter: weights(282574, 7),
    blocks: [
      block(258, 16, 282649, 287850, 288931, 305481, 350592, 351640, 305589, 322134),
      block(16, 32, 322242, 322598, 322706, 324792, 351734, 355856, 324959, 327040),
      block(32, 32, 327212, 327890, 328062, 332196, 356014, 360136),
      block(32, 64, 332369, 333048, 333221, 341452, 360296, 376706, 341748, 349974),
    ],
    lstm: [recurrent(376995, 442564, 508129), recurrent(510210, 575779, 641344)],
    output: weights(350270, 64), bias: weights(350558, 1)[0],
  };
}

type Model = ReturnType<typeof tensors>;

export async function verifySilero(bytes: ArrayBuffer) {
  const sha = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
  if (Array.from(sha, b => b.toString(16).padStart(2, "0")).join("") !== digest) {
    throw new Error("Unexpected voice detector model");
  }
  return tensors(bytes);
}

let cached: Model | undefined;
export async function loadSilero(signal: AbortSignal) {
  if (!cached) {
    const response = await fetch(modelURL, { signal, credentials: "same-origin", redirect: "error" });
    if (!response.ok) throw new Error("Voice detector unavailable");
    cached = await verifySilero(await response.arrayBuffer());
  }
  return new Silero(cached);
}

const reflect = (index: number, last: number) => index < 0 ? -index : index > last ? 2 * last - index : index;

function encoder(block: Model["blocks"][number], steps: number) {
  const { inputs, outputs, skip } = block;
  const depth = vector(inputs);
  const residual = vector(outputs);
  const result = Array.from({ length: Math.max(1, steps / 2) }, () => vector(outputs));
  return (frames: Vector[]) => {
    // The following 1x1 convolution subsamples. Skip computing outputs
    // it will discard, retaining every frame for the depthwise kernel.
    for (let t = 0; t < frames.length; t += 2) {
      for (let c = 0; c < inputs; c++) {
        let value = block.depthBias[c];
        for (let j = Math.max(0, t - 2); j <= Math.min(t + 2, frames.length - 1); j++) {
          value += frames[j][c] * block.depth[5 * c + j - t + 2];
        }
        depth[c] = Math.max(0, value);
      }
      for (let c = 0; c < outputs; c++) {
        const projection = skip ? dot(skip.matrix, c, frames[t]) + skip.bias[c] : frames[t][c];
        residual[c] = Math.max(0, projection + dot(block.point, c, depth) + block.pointBias[c]);
      }
      for (let c = 0; c < outputs; c++) {
        result[t / 2][c] = Math.max(0, dot(block.conv, c, residual) + block.convBias[c]);
      }
    }
    return result;
  };
}

function recurrentLayer(layer: Model["lstm"][number]) {
  const hidden = vector(64), cell = vector(64), gates = vector(256);
  return (input: Vector) => {
    for (let i = 0; i < 256; i++) {
      gates[i] = dot(layer.input, i, input) + dot(layer.hidden, i, hidden) + layer.bias[i] + layer.bias[256 + i];
    }
    // ONNX stores the gates in input, output, forget, cell order.
    for (let i = 0; i < 64; i++) {
      cell[i] = sigmoid(gates[128 + i]) * cell[i] + sigmoid(gates[i]) * Math.tanh(gates[192 + i]);
      hidden[i] = sigmoid(gates[64 + i]) * Math.tanh(cell[i]);
    }
    return hidden;
  };
}

export class Silero {
  private readonly padded = vector(704);
  private readonly features = Array.from({ length: 8 }, () => vector(258));
  private readonly means = vector(8);
  private readonly encode;
  private readonly recurrent;

  constructor(private readonly model: Model) {
    this.encode = model.blocks.map((block, i) => encoder(block, 8 >> i));
    this.recurrent = model.lstm.map(recurrentLayer);
  }

  // The graph expects contiguous, non-overlapping 32 ms windows.
  probability(samples: Vector): number {
    if (samples.length !== 512) throw new Error("Invalid detector frame");
    const { padded, features, means, model } = this;
    padded.set(samples, 96);
    for (let i = 0; i < 96; i++) {
      padded[i] = samples[96 - i];
      padded[608 + i] = samples[510 - i];
    }
    for (let t = 0; t < 8; t++) {
      let sum = 0;
      for (let f = 0; f < 129; f++) {
        const re = dot(model.basis, f, padded, 64 * t, 256);
        const im = dot(model.basis, f + 129, padded, 64 * t, 256);
        const magnitude = Math.sqrt(re * re + im * im);
        features[t][f] = magnitude;
        sum += features[t][129 + f] = Math.log1p(1048576 * magnitude);
      }
      means[t] = sum / 129;
    }
    let baseline = 0;
    for (let t = 0; t < 8; t++) {
      for (let i = 0; i < 7; i++) baseline += means[reflect(t + i - 3, 7)] * model.filter[i] / 8;
    }
    for (const row of features) for (let i = 129; i < 258; i++) row[i] -= baseline;
    let frames = features;
    for (const run of this.encode) frames = run(frames);
    let state = frames[0];
    for (const run of this.recurrent) state = run(state);
    let logit = model.bias;
    for (let i = 0; i < 64; i++) logit += Math.max(0, state[i]) * model.output[i];
    return sigmoid(logit);
  }
}
