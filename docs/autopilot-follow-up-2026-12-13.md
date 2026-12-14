# Autopilot follow-up trials

December 13, 2026 · Windows amd64 · loopback simulation

## Decisions

- Restrict vibration fields in the response schema to the modes that can
  use them. Keep semantic validation, the existing single motion path,
  caller authority, user limits and Stop behavior.
- Bound structured ChatGPT continuous Autopilot motion at 8,192 decoded
  output bytes. Preserve the current plan on failure. Trace the timing
  of oversized or stalled streams without saving draft content.
- Check repeating motor levels after quantization has settled. Report
  prolonged positive levels separately from silence and authored rests.
  Give the linked planner an observation about a sustained written level.
- Keep the existing production choices for inference, pace guidance and
  history. Neither a single latency win nor one successful prompt screen
  meets the [promotion criteria](autopilot-optimization-plan.md#promotion-criteria).

The [first execution report](autopilot-execution-2026-12-13.md) includes
the installed session review that motivated these experiments. The Handy
connection interruption remains excluded from model scoring. All live
provider calls here used synthetic scenarios. The existing signed-in
ChatGPT profile supplied authentication in place.

## Linked startup

The real scheduler initially failed to start in two linked Layered
scenarios, including Resume. Both received completed replies, then the
application reported an unavailable plan. A separate run started correctly.
Nine isolated decisions through the same hosted planning and mapping path
reproduced five rejections at the phrase-field check in
`internal/chat/vibration_control.go`. The old schema allowed a fixed mode
to carry fields reserved for a cycling envelope. Even a false restart
field is invalid there. No raw response is required for the regression.

The schema now separates follow and steady, wave and pulse, off, and null.
Only wave and pulse have phrase fields. Starting requires a concrete mode.
A paused or missing output cannot be activated. An unavailable suspended
output retains its prior off-only permission. The negative tests reject
a malformed follow object and check every mode and the actual presence
of a null option. Merely having several valid alternatives is insufficient
to make the field nullable.

On GPT-6.1 Terra the isolated comparison went from **4/9** admitted
starts to **9/9**. Median elapsed time over all nine attempts was 5,336
versus 4,836 ms. Invalid decisions remain in the denominator. The new
versioned startup fixture independently checks both output proposals.
That second series also admitted all nine starts, at a median 4,982 ms.

### Vibrator only

After the first split, an independent session started successfully but
rejected its next two plans. A second run isolated an invalid steady
choice with unequal endpoints, first 15 and 70, then 15 and 60. The old
format made the provider repeat an identical strength twice. The final
schema uses one integer `level_percent` for steady. The backend derives
equal endpoints and a zero period, with existing range validation.
Previously valid steady objects still work. Mixed, duplicate, null,
fractional and out-of-range inputs are rejected.

A subsequent 60-second vibrator-only trial with Terra completed six
provider decisions and 208 consecutive scalar writes, with seven levels,
a 30% peak under the 40% Max and a longest unchanged positive interval
of 1.3 s. The trace shows groups of three and four beats and intervals
of follow behavior. It ended at zero with no observed late write.
A single active trial does not establish long-run reliability.

## Hosted response timing

The adapter counts text bytes before terminal completion. It still
delivers output only after a successful terminal event and strict
conversion. The host trace contains segment, first and last event time,
first and last text time, byte count and elapsed time when a motion
stream crosses the limit or its deadline. Stop cancellations stay distinct.

| Observation | First text | Last text | Draft bytes | Result |
| --- | ---: | ---: | ---: | --- |
| Linked Creative v2 with rhythm feedback, prior to the guard | 1,526 ms | 44,871 ms | 38,817 | 45 s deadline |
| Linked Creative v2 with guard | 2,003 ms | 8,672 ms | 8,218 | Rejected on the crossing event |
| Linked Layered with guard | 1,656 ms | 44,932 ms | 5,606 | 45 s deadline |

These are different decisions. The first two show why an output bound
helps. The third shows why the deadline must remain. A separate successful
Creative v2 decision produced 4,068 bytes. In a successful first screen
one stream took 2,912 ms after its last text event before delivery.
Timing alone cannot identify the cause of excess generation.
The guard can reject a legitimate unusually large structured proposal.
It never truncates a proposal into a valid command. It does not change
local, interactive or speech requests, or issue a second hosted request.

An instruction to make sparse decisions passed 12/12 with a 3,929 ms
median versus 12/12 and 3,108 ms for the control. A separate compact
formatting instruction passed 12/12 at 3,256 ms versus 10/12 at 3,711 ms
for the control, which experienced both failures above. Latencies
exclude rejected decisions. Neither prompt is enabled. The comparisons
preceded the mode-specific schema change, so repeat both arms under
that change before attributing an improvement to formatting.

## Following intent and preserving variety

The 13-case [initial continuity screen](autopilot-execution-2026-12-13.md#session-inspired-interactive-comparison)
was extended to three other bands and seeds, eight instructions per band
and two interleaved arms. The initial checks counted higher mean travel
at a fixed speed as a success even if the model changed geometry.
The stricter analysis also requires preservation of the band, anchor
and width for timing-only tasks. This uncovered unintended full strokes
and cases where the model copied previous turns into the allowed range.

| Trial | Control | Candidate | Successful median, control / candidate |
| --- | ---: | ---: | ---: |
| Full pace and range guidance | 20/24 | 21/24 | 3,278 / 3,567 ms |
| Shorter cue naming the current band | 22/24 | 21/24 | 3,085 / 3,389 ms |

In the first comparison the original broader scoring gave 22 and 23.
Both results are retained. One shorter-cue decision timed out during
interactive chat. No new wording cleared the latency and intent checks.

The Creative v2 study compared eight consecutive choices on each of
three synthetic position contexts. Adding recent estimated mean pace,
turn count, stroke-length variation and sweep information reduced median
adjacent change in pace from 3.75 to 0.49 points. It also reduced the
number of adjacent free stretches with substantial changes from 15/15
to 9/14. The comparison counts a semantic change plus at least three
turns of difference or 0.05 change in stroke-length coefficient of
variation. A missed decision splits a sequence. Within-pattern variation
remained close (0.290 and 0.293) while p95 jerk increased about 27%.
The control passed 24/24. The experiment passed 23/24. A better next
experiment would provide pace history only when the user fixes pace.

## Local runners

Both used the identical Gemma 4 12B Q4_K_M file, SHA-256 beginning
`239ec3629639`, a 32K context, a 512-token output budget and the
same 11 six-turn scenarios. The temporary Ollama 0.40.21 loopback
server imported the GGUF in an isolated store and reported 49/49 GPU
layers. The packaged b11533 CUDA runner selected a 1,024 microbatch
automatically after available VRAM reached 10,043 MiB. No threshold
was overridden. The extra Ollama instance was shut down after testing.

| Measure | Packaged llama.cpp | Ollama |
| --- | ---: | ---: |
| Passed | 66/66 | 66/66 |
| First pass | 65/66 | 64/66 |
| Holds and releases | 11 and 11 | 11 and 11 |
| Injected correction sets | 10/10 twice | 10/10 twice |
| Median / p95 | 1,879 / 2,759 ms | 2,204 / 3,718 ms |
| Median prefill / decode | 818 / 1,220 ms | 977 / 1,118 ms |
| Free changes | 34/44 | 36/44 |
| Median setting versus fitted gap | 6.95 points | 5.35 points |

The packaged median was 14.8% lower in this pair. Template handling,
structured decoding, caching and load differed. The Ollama run overlapped
other test work. The 1.5 s median and 2.5 s p95 targets are still open.
Keep the automatic 512 fallback. Independently repeat the pair in reverse
order without competing test load and compare the slow tail.

## Motor output

The 2,320-case study includes 240 additional low-amplitude slow waves.
A wave at 35–50% of a 20% Max on a 20-step motor can cross a threshold
once and then stay at one positive level. The second cycle retains the
quantizer state and detects all 20 such cases without false positives
in this fixture. The existing preview still identified all 240 merged
accent groups. With the same peak, a 25% floor produced two levels in
the paired slow-wave example. The app never applies that change by itself.

A positive step lasting over two seconds occurred in 99 simulated
outputs. The planner estimate flagged 100, including one borderline
2,100 ms estimate with a 2,000 ms observed interval. The study counts
the first tick of a plateau. Silence and the authored rest are excluded.
The planner separately observes time since the last positive linked
command during active follow playback. It never infers physical response.

| Linked Terra simulation after separating phrase fields | Writes | Peak under 40% Max | Longest unchanged positive interval |
| --- | ---: | ---: | ---: |
| Layered | 81 | 15% | 2.3 s |
| Creative v2 | 116 | 15% | 6.0 s |
| Controller loss and explicit Resume | 100 | 15% | 3.5 s |

All three 60-second simulated Intiface sessions completed with consecutive
writes, zero on Stop and no write in the following 300 ms. A pre-fix
linked session had a 15 s positive shelf. Different model choices prevent
a causal comparison. The linked advisory reached a Creative v2 decision,
but it cannot guarantee shorter plateaus. Long shelves need further work.

## Reproduction

Use the [provider setup](autopilot-execution-2026-12-13.md#reproduction-and-remaining-gates).
For an isolated Ollama comparison set `MAGICHANDY_AUTOPILOT_OLLAMA_PORT`
to the loopback port and `MAGICHANDY_LIVE_MODEL` to the imported model.
The live suites consume provider calls and are opt-in. The studies run
against simulated devices only.

```powershell
python scripts/test_autopilot_plan.py
python scripts/evaluate-autopilot-plan.py --suite offline
python scripts/evaluate-autopilot-plan.py --profile chatgpt --suite starts
python scripts/evaluate-autopilot-plan.py --profile chatgpt --suite linked
python scripts/evaluate-autopilot-plan.py --profile chatgpt --suite linked-compact
python scripts/evaluate-autopilot-plan.py --profile chatgpt --suite ranges
python scripts/evaluate-autopilot-plan.py --profile chatgpt --suite focus
python scripts/evaluate-autopilot-plan.py --profile chatgpt --suite rhythm
python scripts/evaluate-autopilot-plan.py --profile chatgpt --suite motors --linked-motors --extended
python scripts/evaluate-autopilot-plan.py --profile gemma-12b --suite matrix
python scripts/evaluate-autopilot-plan.py --profile ollama --suite matrix
```

The local captures under `.scratch/autopilot-next/` include rejected
trials, engine plots, stream counters, simulated scalar traces, runner
summaries and the paired-launch measurements. Two interrupted initial
test processes were restarted in new output directories. Only complete
comparisons appear in the tables. No credentials, generated plots,
runtime databases or installed conversation content are committed.

## Continuation after an independent review

### Linked sessions on the final schema

The interrupted linked capture was repeated with Terra on simulated
devices. Layered made five decisions with 139 writes, a 25% peak under
the 40% Max and a longest unchanged positive level of 2.4 s. Creative v2
made six decisions but only 28 writes, and one level held for 24.8 s.
The linked advisory reached decisions four and five. Decision five chose
a two-beat wave. The Resume scenario made four decisions before the
ChatGPT plan reported its usage limit. The two failures that followed
were quota refusals, not planning failures. A one-request probe
confirmed the limit. The remaining hosted comparisons wait for it.

The 24.8 s level is a rendering limit, not a transport fault. Depth
follow at 15-45% of a 40% Max spans about 2.4 steps of the 20-step
motor. Depth is weighted by its 1.5 power, so a mid-band stroke moves
less than the 0.75-step hysteresis and stays on one step. A wider range
or a longer stroke crosses steps, but the planner could not see this:
the cycle preview covered only waves and pulses.

### Changes

- **Follow preview.** `cycle_preview_levels` now also estimates follow
  over the next eight seconds of the playing stroke. It uses the
  transport's renderer, range mapping and quantizer after a two-second
  settle. A narrow mid-band stroke at 15-45% previews one level. A full
  stroke at 0-100% previews five or more. This is planning feedback only.
- **Whitespace bound.** Plan sign-in cannot send an output token limit.
  A hosted autonomous draft is now also rejected as soon as it contains
  a whitespace run longer than 256 bytes, which no valid plan needs.
  Both bounds keep the current plan. The stream trace and live trials
  record whitespace bytes and the longest run, never content. No live
  draft has crossed this bound yet.
- **Every hosted tier.** The byte and whitespace bounds now cover
  autonomous motion at Simple and Intermediate and native tempo, not
  only Advanced. Local inference and spoken check-ins stay unbounded.

### Independent review

A separate offline review of the changes since v1.1.0 left a failing
test for each defect. All are fixed, and each test is kept and fails
without its fix.

| Finding | Fix |
| --- | --- |
| A zero `ScalarCmd` prepared during an ordinary vibrator Stop could reach the wire after Stop returned. A rejected one could make the next tick write again. Present in v1.1.0 | A confirmed silence retires prepared output, as the emergency path already did, unless a new run or test has started |
| Fewer than four texture blocks after silence forced the 0.97 motor threshold, so a short word could be dropped | Texture counts as steady only once four blocks are measured |
| At a native capture rate, texture included sound above the model's band | Texture is measured on the 16 kHz signal the model hears |
| The energy fallback learned sustained clipped speech as its noise floor | Clipped blocks never train the floor |
| Playback review spread to every later part of a phrase split at the length cap | A split keeps review only if playback overlapped the carried remainder. Flush resets it |
| A failed transcript handoff stranded the queued phrases | The failure is reported and draining continues |
| A suspended or interrupted audio context stalled capture silently | One resume is attempted. Otherwise capture ends with a visible failure |
| The content-addressed speech model was served without cache headers | It is cached as immutable and served uncompressed. Gzip saves 18.7%, and the compressed copy would stay resident |
| Vibration branches listed numeric fields before `mode` for local decoders, and an escaped mode was rejected | `mode` is first in every branch and is decoded as a string |

The replay of the 136 synthetic speech cases and the 30-minute soak gave
identical results before and after the detector changes: one segment
per speech case, none for motor-only audio, and 346 starts and clips
with no mismatch. Splitting the wave and pulse branch into single-beat
and multi-beat forms would prevent more invalid drafts, but it changes
the decoded contract and needs a live comparison first.

### Speech detector cost

The detector's spectrum is a windowed 256-point DFT. After a one-time
check of the model's basis, a radix-2 FFT computes it. Any other basis
keeps the matrix product. Outputs stay within 1e-5 of the product and
within the existing ONNX Runtime reference. The resampler also keeps
its kernels between blocks. Node on this host, alternating runs:

| Measure | Before | After |
| --- | ---: | ---: |
| One 512-sample inference | 0.42 ms | 0.11 ms |
| 4 s of 16 kHz audio through the detector | 55 ms | 16 ms |
| 4 s of 44.1 kHz audio through the detector | 141 ms | 44 ms |
| Replay of the 136 cases | 6,788 ms | 2,193 ms |

### Still open

- Once hosted usage is available, confirm the conditional pace estimate
  with `--confirm-terra`. Repeat the compact linked comparison under the
  final schema and capture the shape of a slow stream.
- Counterbalance the managed and Ollama runners without concurrent test
  load, including the 512 fallback.
- Measure before adopting:
  - the single-beat and multi-beat vibration branches;
  - static output guidance placed before live data, for prompt caching;
  - planning history whose ages do not rewrite earlier messages;
  - detection off the main thread;
  - the Parakeet thread threshold on other hosts.
