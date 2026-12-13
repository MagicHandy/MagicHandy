# Vibrator-only Autopilot and pattern flow

## Outcome

Autopilot and Freestyle now reject an unavailable sole vibrator before a
mode starts. The device snapshot distinguishes connection, selection, stale
connection, Stop, Test, zero Max, unusable step and zero model level. With
a selected, suspended simulator, Test reached 25% and returned to zero.
Starting Autopilot then returned HTTP 409, left the mode inactive and used
zero model calls. Explicit Resume left playback idle until a fresh start.
The same simulated sequence on v1.0.0 entered a retry loop. A linked
stroker may still play when its companion is suspended.

The backend retains the existing shared motion engine, Max, selection
epochs, Stop fences, manual chat permit and device cadence. No hardware
was connected. These are commanded estimates from simulation.

## Model and control checks

The test harness used clean conversations and the in-process Buttplug
simulator with two 20-step motors. Solo runs used a 40% Max, zero minimum,
depth following toward the tip, model control and a 1–42% speed band.
The initial autonomous change setting was 8/8.

- With local Gemma 4 12B Q4_K_M at Intermediate, the four ready Layered
  starts all produced positive commands on the first attempt. Two of four
  required a second attempt in the initial comparison. The new runs chose
  alternate ends three times and full band once. The local model shapes
  vibration indirectly with the shared timeline. Its six completed
  generations across Layered, Simple and explicit resume had a median
  latency of 1.46 seconds including model loading.
- GPT-6.1 Terra at Advanced with low reasoning passed a stopped text-only
  question, explicit vibration-only wave start and off, each in one call
  without repair or fallback. Ready Layered, explicit Resume, Simple and
  linked starts produced positive motor levels. A pending linked follow-up
  was canceled during test teardown. Median latency was 2.52 seconds over
  ten completed requests in the short scenarios.
- A forced incompatible full-band width was rejected. The next scheduled
  turn received the applicable width constraint, left out the rejected
  reply and recovered. The report retained the rejection after recovery.
  A settings-only level or follow response did not clear Stop.

Small, stochastic startup comparisons establish the exercised behaviors.
They do not estimate a population success rate. No installed user chats
were sent to a model.

## Pattern variability with no Handy

Two 86-second, speech-disabled runs at 8/8 used the actual scheduler with
GPT-6.1 Terra, one in each continuous motion mode. The model selected its
own timing and independent vibration. Each 50 ms observation collected
new scalar writes by command number before the 128-event ring rolled over.
The sequences were contiguous. There were 133 writes in Layered and 118
in Simple, including initial zeros. The two motors shared one command.
All 16 model calls completed, with median latency 2.38 seconds and a
2.18–4.23 second range.

| Observation | Layered | Simple |
| --- | ---: | ---: |
| Selected envelopes | 8 | 8 |
| Wave / pulse | 4 / 4 | 4 / 4 |
| Changes of shape | 7 of 7 | 7 of 7 |
| Cycle lengths | 3.2–6 s | 3–7 s |
| Longest gap between changed commands during playback | 2.2 s | 3.1 s |
| Boundary drops of at least 15 percentage points | 5 of 7 | 3 of 7 |

All 16 parameter tuples were distinct. Both sessions nevertheless repeated
the sequence wave, pulse, wave, pulse. Layered chose 3.5 seconds for three
of its four pulses. The last segment began at the capture boundary in
each run, so the records cover its entry only. The other fourteen
segments covered roughly 8–17 seconds each. A gap between changes is a
plateau when the motor is holding a level. It does not establish loss of
connection.

Every large downward jump coincided with an envelope replacement.
Aligning the first write within 55 ms of each observed change gave a
median absolute change of 15 percentage points of motor range, maximum
20. The other 235 adjacent-write changes were at most 10 points.
The engine restarts a new wave or pulse at its low phase. A high outgoing
level can therefore fall several steps at a single boundary.

The position atlas contained 29 snapshots and 13 distinct underlying
curves. The hidden position curve stayed the same within each independent
run even when the motor commands changed. A review of the position
overview and the longest full-band and highest-acceleration alternation
showed smooth planned turns and a close fit to sampled points. The
independent scalar charts revealed the boundary drops. A position-only
review would miss them.

### Does lowering the change setting help?

Repeating both 86-second runs at 4/8 produced two replacements per run,
down from seven. Both played wave, pulse, wave. Layered spent about 43
and 34 seconds on the first two shapes. Simple spent 36 and 29 seconds.
The last shapes were cut short by the observation window. Each run also
prepared a fourth proposal. The fourth Simple proposal was another wave.
It did not play. The eight requests completed in 2.16–3.36 seconds
with median 2.40 seconds. Neither run had a planning failure.

The scalar command numbers were contiguous across 60 and 87 writes.
The first Simple shape appeared twice in the sampled status as the mode
reported startup. It counted once. The nine position snapshots resolved
to two distinct curves. The largest drops still measured 20 points in
Layered and 15 in Simple. Layered held one step for 4.3 seconds during
the 10-second pulse. A lower setting gave the selected patterns more
time and reduced how often a reset occurred. It did not smooth the
resets themselves. Each setting has just one run per mode, and the model
chose both cycle length and range. No default was changed.

### Depth following versus independent drive

For each of the four openings, replay the same saved position points
as tip-depth following and compare with the independent wave. Use the
proposal's percentage range for both, the production renderer and
quantizer, 100 ms ticks, and two sampling offsets. Count level changes
in seconds 2–11, after startup fade and before any replacement. These
are offline comparisons using Advanced follow ranges. The user's
ordinary profile can have a different floor and strength.

| Opening | Tip-depth changes at 0 / 50 ms | Independent changes at 0 / 50 ms | Distinct levels, depth / independent |
| --- | ---: | ---: | ---: |
| Layered 8/8 | 20 / 20 | 6 / 6 | 2 / 3 |
| Simple 8/8 | 21 / 21 | 13 / 13 | 3 / 4 |
| Layered 4/8 | 15 / 15 | 4 / 4 | 2 / 3 |
| Simple 4/8 | 8 / 4 | 5 / 5 | 3 / 3 |

Depth usually changed faster, sometimes toggling just two steps.
Independent waves reached one extra level in three pairs. Their timing
was more stable in the fourth, where a 50 ms offset left the depth
renderer holding a single step for 4.9 seconds. Count both the rhythm
and the step range when assessing variety.

## Motor resolution

Run `go test ./internal/motion -run TestIndependentVibrationResolution -count=1`.
Set `MAGICHANDY_VIBRATION_RESOLUTION_REPORT` to a private output file to
retain samples. The 180 cases cover two shapes, five periods, three ranges,
three Max values and two tick offsets. Each samples 20 seconds of the
shared engine's frames through the real renderer and quantizer. It
excludes radio timing, latency and physical motor response.

At Max 40%, eight nonzero steps were available. The narrow 40–50% of Max
range produced only two levels across the post-fade sample window.
A 20–60% wave at 4 seconds produced four. The wide 10–90% wave produced
seven at 4 seconds but only three at 0.5 seconds. At Max 20%, all 20
narrow-range cases settled to a constant command over the last 12 seconds.
A larger number of JSON choices does not guarantee distinguishable output.
Never raise the user's Max to compensate.

## How much would preserving phase help?

First, hold the observed outgoing level fixed at each 8/8 boundary.
Search the new cycle in 10 ms increments. Exclude initial increases
above the higher of the outgoing step and the new quantized minimum.
Prefer the closest level, then the smallest peak step in the next
500 ms. Twelve of fourteen entries matched exactly. The other two
differed by one step.

Then replay all four sequences end to end. Carry the result of each
choice into the next. Round change times to the nearest 100 ms relative
to playback start. Use the shared engine frames, fade, timeline,
renderer and quantizer with the same reset of quantizer history on
each revision. Compare the same proposals at the same times under each
rule. The third rule also considers the direction of the previous
500 ms and penalizes extending an already long plateau.

| Offline rule, 0 ms offset | Unchanged on entry | Median / largest jump in points | Longest post-fade plateau | Mean level of full motor range |
| --- | ---: | ---: | ---: | ---: |
| Start at the low point | 2 of 18 | 15 / 20 | 4.3 s | 18.17% |
| Match the previous level | 16 of 18 | 0 / 5 | 5.2 s | 18.63% |
| Also consider direction and dwell | 17 of 18 | 0 / 5 | 4.5 s | 18.50% |

At a 50 ms offset the entry counts and jump statistics held. The
longest plateaus were 4.3, 5.1 and 4.4 seconds respectively. Visual
inspection showed the clearest tradeoff at the end of the slow Layered
pulse. Matching a high step can extend that peak. The third rule
shortened this hold and avoided the two immediate direction reversals
seen with level matching alone in 16 transitions with 500 ms on both
sides. The final two transitions only had entry samples.

These are controlled replays of four short runs. They assume a known
sampling offset, omit transport jitter and hold later model decisions
fixed. Rounding change times can shift an individual boundary by one
step relative to the captured commands. The slight increase in mean
level warrants a check on longer sequences before adopting any rule.

## Recommended next changes

1. **Match phase, direction and dwell for cyclic changes.** Evaluate a
   bounded set of entry phases in the shared engine when replacing an
   active wave or pulse. Check sensitivity to imperfect timing, different
   motor resolutions and long holds. Keep explicit accents and requested
   low starts intact. Off, Stop, lowered limits and startup fade must
   remain authoritative.
2. **Remember the last few applied changes.** Keep a bounded summary of
   applied shape, period, actual step span, duration and longest plateau
   beside the existing motion history. Distinguish a retained linear
   pattern from a changed envelope. Offer this history to the planner as
   observations. Avoid mandatory rotations and respect intentional holds.
3. **Evaluate candidate envelopes after quantization.** Reuse the shared
   renderer for a short preview of effective step count, dwell, boundary
   jump and timing sensitivity. Flag indistinguishable proposals before
   accepting a claim of variation. Prefer a different rhythm within the
   requested range over adjusting the user's limit.
4. **Consider a bounded phrase format only after those checks.** A few
   cycles with different rise, hold and rest proportions could express
   grouped accents without adding a transport loop. Compile inside the
   shared engine. Preserve one cancellation path and one clock.

The phase replay is an experiment only. The production envelope equation,
phase reset, motor pacing and physical transport are unchanged.
