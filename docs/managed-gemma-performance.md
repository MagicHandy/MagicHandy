# Managed Gemma latency and motion review

12 December 2026 · Windows amd64 · RTX 5070 Ti, 16 GB

## What changed

The [original comparison](gemma-local-latency-2026-12-12.md) found two
large costs in the packaged default. The runner was reprocessing almost
the entire prompt, and the model was generating indentation in JSON.

- [Managed startup](../internal/llm/managed_microbatch.go) checks free GPU
  memory on a cold load. On the pinned CUDA build, a known catalog digest
  and a context of at most 32,768 tokens qualify for a 1,024-token physical
  microbatch if free memory covers the catalog footprint plus 1,280 MiB.
  That is 9,680 MiB free for the default Q4_K_M. The margin covers the
  observed 0.4–0.7 GiB increase and leaves headroom for other GPU clients.
  Low, missing, ambiguous or timed-out readings use 512. The probe has a
  one-second deadline and releases the process lock. Older builds, CPU,
  larger contexts and unknown imports stay at 512.
- If a 1,024 startup exits reporting an allocation failure, the load may
  retry once at 512 within the same deadline. Cancellation, explicit unload
  and close prevent a late retry. A generation is never replayed. The
  fallback does not guarantee that the model itself fits a small card.
- For the exact default 12B digest with its original template, the large
  microbatch also uses llama.cpp's ngram-simple speculative decoder with a
  two-token match and up to seven draft tokens. The same model verifies
  drafts. The single live slot keeps its KV prefix. RAM prompt swapping
  and context checkpoints are disabled to avoid copying that state on
  each edit. A miss can cost a full prefill, especially after a change
  of mode or with a long history. Low priority, one slot, context size
  and the model file are unchanged.
- In ordinary English Intermediate Creative v2 and Layered position chat,
  the [prompt builder](../internal/chat/interactive_prompt.go) groups stable
  guidance ahead of the live score. It still refreshes score, limits and
  effective pace every turn. Optional examples fall back to the prior
  budget-aware placement if they would displace dialogue. A whole-band
  shift shows both deltas in decoder order, upper endpoint first. The
  guidance distinguishes a fresh variation from an exact hold and a
  rebound count from a focus change.
- [Compact generation](../internal/llm/llama_cpp.go) applies to Simple and
  Intermediate motion requests on the managed catalog model: chat, Autopilot
  and VacuGlide tempo. It requires that model's full catalog digest, its
  standard template, a JSON schema and reasoning off with no budget.
  A negative logit bias on the standalone LF token (107 in this GGUF)
  discourages indentation. Normal spaces and escaped line breaks in
  strings remain available. Other vocabularies and external endpoints
  never receive this bias. The initial comparison below predates the
  [Autopilot and device coverage follow-up](autopilot-compact-review.md).
  At that point Autopilot, independent vibration, pause/resume and
  pace-only contracts retained their prompts. No motion parser, sampler,
  transfer limit, Stop behavior or device protocol changed.

## Reproduction

Use the existing `TestLiveMotionRequestSequence` fixture in
[the visual review procedure](motion-visual-review.md). Use build tags
`liveeval,magichandy_labs`, run the `creative|layered|holdout` subtests
with both mirror settings and capture each pass separately. The managed
profile is `gemma-12b`. Direct Ollama runs use Intermediate with the
installed igorls QAT Q4_0 tag. The pinned executable was b11533 (64df9183f).
The packaged Q4_K_M (digest prefix `239ec3629639`) and Ollama's Q4_0
(`1bdd95189f67`) are different weights. This measures the two actual
configurations, not a speed comparison of two binaries on identical weights.

Each pair of wordings has 32 real model turns and six direct Stops.
Times measure warm handler entry through completion. They exclude Stops,
initial model loading and offline rendering. The model used a 32,768-token
context, up to 512 output tokens and reasoning off. All dispatch went to
test transports. No physical device, hosted credentials or user chat
history were used. Background load can move the timings on this host.

## Results

Two complete pairs ran on each backend. One additional pair used the CUDA
runner with the conservative options, selected by withholding the CUDA
profile from the evaluation harness. The fallback test measures its
settings with full offload. It does not emulate paging or a smaller GPU.

| Warm metric | Ollama | Managed 1024 | Managed 512 fallback |
| --- | ---: | ---: | ---: |
| Model requests | 64 | 64 | 32 |
| First attempt and delivered intent passed | 64 | 64 | 32 |
| Median completion | 977.5 ms | 701.5 ms | 1,088.5 ms |
| Mean completion | 1,128.3 ms | 946.3 ms | 1,315.7 ms |
| 90th percentile completion | 1,582 ms | 1,591 ms | 2,045 ms |
| Longest completion | 2,209 ms | 1,831 ms | 2,222 ms |
| Median time to first content | 469 ms | 297 ms | 529.5 ms |
| Median prompt evaluation | 422.5 ms | 193.5 ms | 379 ms |
| Median generated tokens | 37.5 | 38.5 | 40 |
| Mean absolute effective pace error | 7.15 points | 7.10 points | 8.85 points |

The medians for the two 32-turn managed runs were 701.5 and 718.5 ms.
The pooled median fell 28.2% below Ollama and 66.8% below the earlier
2,112.5 ms packaged result. That earlier run had 32 requests and was
measured at a different time. The individual components overlap and
their medians do not add to total completion time.

- On 40 turns with more than 100 cached input tokens, managed generation
  won all 40 pairs. Median elapsed time was 658.5 ms against 894 ms.
- On the other 24 turns it won 10. Median elapsed time was 1,370.5 ms
  against 1,317.5 ms. Retaining the whole conversation and full motion
  contract has a visible cost on a fresh prefill.
- The measured p90s differed by 9 ms. This small, correlated sample
  does not establish a tail latency advantage. These are structured
  interactive request timings, not a promise for long replies or autonomous
  decisions.

## Intent and motion review

The same tests checked the selected edits and effective engine state. The
managed and Ollama runs chose the same speed on all 64 pairs. Each changed
the seed on all four refresh requests and preserved it on all twelve exact
holds or explain-only turns. Neither needed repair on this set. Creative
stroke-width variation remained visible. Median stroke length coefficient
of variation for Creative was 0.325 managed and 0.352 Ollama. Median peak
jerk over all compiled turns was approximately 30,900 and 31,199 percent
of travel per second cubed respectively. The largest commanded peak on
the managed runs was 99.85% of the configured velocity ceiling.

Visual review used the shared engine's position, velocity and mock
transport plots. Narrow starts stayed at the requested end. Mixed moves
alternated broad travel with short returns. Exact holds retained their
trace, refreshes changed its sequence, and replacing alternate ends
restored full sweeps. Paired endpoint translations retained width. None
of these curves establish physical feel.

The largest divergence between selected and effective pace is still
short, asymmetric travel. In one 22-point case the model chose speed 42.
An intermediate version selected contrast 80 and delivered an estimated
12.5. The final opening guide selected contrast 60 on both runs and the
estimates were 17.1 and 19.3. In the 512 trial, the same request still
produced contrast 80 and an estimate of 10.8. A wider band tracked a
six-point change from 32 to 38 at approximately 30.3 to 36.0. No speed
compensation was added. The engine retains authority over turn limits.

### Rejected settings and broader checks

A compact instruction alone missed three of 32 in the earlier investigation.
In this round, suppressing an opening brace could drop a rebound edit.
Suppressing LF and enabling drafting alone also passed only 29 of 32.
A prompt-order trial shortened the first-content time but moved one request
to the wrong end. A contrast-only cue twice produced a 10-point band
instead of 22. The final guide shows how the requested width determines
the upper endpoint at the base and treats directional contrast as optional.
None of these trials changed the schema, trusted generated prose as motion
or accepted a failed edit to improve the score.

A separate extended-history comparison exercised 20 model turns per
configuration, including idle acknowledgements, conversational corrections,
recall and read-back. Both the prior 512 settings and the optimized candidate
passed 16 first-pass checks and 18 delivered-intent checks. With 40 filler
pairs the correction fell outside the admitted prompt. Both routes used
the history lookup path. Two follow-ups exceeded the single-call criterion,
and the two recall turns did not meet the requested outcome. The short
correction and conversation scenarios passed. The comparison predates
the last Creative opening example and uses Layered throughout. Long-history
recall remains an independent limitation.

## Vibrator-only Autopilot before compact planning

This is a separate regression check of the runner. It does not use the
interactive compact-JSON contract. The local Intermediate model ran with
only the in-process Buttplug vibrator selected, following depth toward
the tip with a 40% ceiling. The shared engine supplies that reference
even when there is no physical stroker. A null independent vibration
edit is not evidence of silence. The scalar writes are the output.

Four 86-second sessions produced 29 segments. Of these, 26 applied a model
change and three held the prior motion. Two holds followed rejected proposals.
The third repeated an existing geometry without a planning failure. The
median of the 29 completed model calls was 2,343 ms, including the cold
load in the first call. Stop canceled one additional in-flight request.
The simulator also correctly blocked startup after a motor test while
suspended, before making any model request.

| Scenario | Start | Segments | Simulated scalar writes | Peak | Rejections |
| --- | ---: | ---: | ---: | ---: | ---: |
| Layered A | 6,493 ms | 7 | 386 | 30% | 0 |
| Layered B | 3,326 ms | 8 | 282 | 30% | 1 |
| Creative v2 | 3,123 ms | 7 | 359 | 35% | 1 |
| Layered after Resume | 1,860 ms | 7 | 324 | 30% | 0 |

The bounded diagnostics ring rolled over. Polling captured all 1,351
numbered scalar writes without a sequence gap. All four sessions reached
nonzero output, stayed within the ceiling, and ended suspended at zero
after Stop. The first two sessions had 14 model changes across 15 segments.

The second Layered run rejected an inverted stroke width (minimum 45,
maximum 30) at 38.5 seconds. The next accepted segment arrived at
49.5 seconds. Creative v2 rejected two rebounds with the local mix still
at zero at 42.6 seconds. The next accepted segment arrived at 54.8 seconds.
Both held the exact preceding plan. Comparing the compiled samples before
and during each hold confirmed equality. Neither was a transport failure.
A final failure count of zero does not mean that every attempt succeeded.
The ordinary validators and retry behavior remain in place. These runs
alone cannot attribute stochastic autonomous misses to a runtime change.

The ignored working directory `.scratch/stroker-flow/latency/opt` holds
per-request `timing.csv`, `latency.png`, the matched `delivered-plots`
atlas, `fallback-plans-plots` and the earlier `trials-plots`,
`refinement-plots` and `contrast-probe-plots`. Each gallery includes
the nonmoving and failed cases alongside the accepted plans. The interactive
`review.html` compares the two wordings and both repetitions. The
`vibration.png` timeline marks the two rejected edits in orange. The
`vibe` directory retains the simulated motor traces and selections, and
`vibration-plots` contains the underlying compiled plan for every segment.
Only the fresh interactive comparison and its fallback appear in the
latency table.
