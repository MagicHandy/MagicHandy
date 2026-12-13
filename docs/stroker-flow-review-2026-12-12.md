# Stroker motion and effective pace

12 December 2026. The measurements below describe commands from the shared
engine and simulated appends. There was no physical playback. Nothing here
establishes carriage tracking, comfort or a hardware rating.

## What changed

Chat and Autopilot still choose semantic scores. The compiler generates
stroke destinations from the seed, fits their timing, and gives the shared
engine one continuous curve. The engine joins an edit to the first unsent
part of the current path. The sampler then has to represent that path at
the command resolution and spacing of its dispatch owner.

The review found three distinct problems along that path.

* **Pace.** In new Layered scores, two default timing fields both reduced
  speed. They now start at 4% variation and 8% pace-layer depth, down from
  12% and 20%. Both time scales and the independent spatial drift remain.
  Explicit rates and saved scores keep their own values. In Creative v2,
  an accent already present in the requested clock could impose its full
  ratio again on the minimum duration of the return. At short reaches
  this made multiple speed settings produce identical timings.
* **Reversals.** Adjacent strokes often want different accelerations at
  their common endpoint. The fitter now weighs the mismatch by each leg's
  duration and limits the correction on the more sensitive side. A second
  pass uses the settled clock and retains the old fit if the new one
  violates an envelope or adds a second acceleration within a segment.
  Rests, explicit softness, cruise profiles and the dedicated Layered
  directional clock keep their existing shaping.
* **Edits.** Crossfading opposing strokes could briefly brake, double
  back or accelerate sharply. Compatible Creative and Layered edits first
  try a monotone connection matching position, velocity and acceleration.
  The fitter compares nearby valid durations and can join inside a stroke
  or near the speed crests of two strokes. The [retargeting spec](motion-retargeting.md)
  documents the fallback for other changes. Stop, queue ownership, hardware
  ceilings and transport implementations are unchanged.

## What the model requested and what the curve delivered

The comparison replays 60 start or update decisions from two wordings
of multi-turn sessions with signed-in ChatGPT Terra Low and local Gemma
12B Intermediate. It reuses the exact scores, settings and seeds, replacing
only the two inherited Layered defaults for the new-score counterfactual.
All comparisons use the Handy Original calibration. Model choice is held
fixed. This isolates the effect of the compiler and defaults from the
randomness of a fresh generation.

The setting is the model-selected speed on the 1–100 control. Effective
pace converts total distance divided by loop time back to that same
calibration. It measures neither the frequency of turns nor the peak
velocity. Deliberately slower groups contribute to the mean, so a
difference from the selected setting can be correct.

| Request family | Decisions | Mean setting | Before | Revised |
| --- | ---: | ---: | ---: | ---: |
| Creative v2, including short directional work | 20 | 44.60 | 26.29 | 29.72 |
| Layered range and alternation | 16 | 42.75 | 36.53 | 39.51 |
| Unfamiliar wording for full-band edits | 16 | 42.00 | 36.53 | 39.94 |
| Counted groups and a deliberate slowdown | 8 | 35.00 | 30.86 | 30.86 |
| All decisions | 60 | 42.13 | 32.36 | 35.21 |

Mean absolute gap fell from **9.77 to 6.93 points**. The median fell from
6.34 to 2.52. At a 0.01-point threshold, 52 improved, eight were unchanged
and none got farther from the setting. All 60 revised plans also passed
two full loops through both buffered sampling configurations.

The hardest case was a narrow band with a directional accent. Four
seven-point increases had produced no change at all. After fitting,
mean effective pace rose from 18.95 to 19.66 for those edits. In one
18-point tip request, settings 36 and 43 had both delivered 12.69.
They now deliver 17.00 and 17.69. Reaching 43 would require giving up
other requested properties or exceeding limits. The controller never
widens the band or raises the selected setting to chase a number.

Seven timing trials compared stronger joint corrections, different
directional floors and different amounts of default drift. Removing all
default drift and compressing the accent most aggressively reduced the
overall gap to 5.47, but erased full-band pace texture and raised mean
peak jerk on short pace edits to about 149,000 percentage points/s³.
A trial using only a relaxed return floor also failed one quantized
append. The selected fit retained two drift scales and averaged about
110,000 on the short pace edits. Under strong constraints the average
fast-to-slow rate ratio on those edits compressed from 1.49 to 1.21.
Maximum directional contrast keeps its full minimum ratio. A loop-wide
check restores the intended faster direction where local timing limits
would otherwise reverse it. Explicitly steady strokes stay identical.

A sweep of 9,360 Creative v2 loops used three profiles, five widths,
six contrast levels, four inertia values, two variation levels and
13 speeds from 8 to 100. All compiled with the requested faster side.
No adjacent tested increase in speed lengthened a loop by more than
0.2%. This is a finite sweep, not proof of strict monotonicity at every
intermediate setting.

The counted example at 38 kept its 195 ms ordinary short legs while a
requested half-rate broad leg went from 552 to 1,104 ms. The two short
legs touching that sweep needed 202 ms to make the turn. Releasing the
slowdown restored the original timing. The lower mean for this edit is
intentional.

## Live requests and review of the follow-up changes

The follow-up worktree shared the same base commit. I compared its changed
files with the development tree and brought the reviewed changes into the
development tree. The separate checkout remains intact.

| Issue found | Resolution |
| --- | --- |
| A relative move recomputed both marks from older dialogue or example values. | The Intermediate prompt supplies the applied range and asks for a signed change on the moved endpoint alone. The example changes the opposite end from the evaluation case. |
| A model split independent deltas across two objects. Another provider supplied a relative move and the same absolute result. | Merge only disjoint, nonempty partial control groups. Count an absolute value and its delta once when integer arithmetic agrees with the actual parse base. Conflicts, repeated fields, nulls, and fractional deltas still fail. |
| The model selected rebounds while disabling all local reach. | A new positive rebound edit requires local reach. Reject the entire contradictory edit with a correction cue. A focus-only switch to full strokes can leave previous rebound settings dormant. |
| A ChatGPT stream reported a nested usage-limit code. | Accept both top-level and nested codes, preserving top-level precedence. Keep provider prose and secrets out of error reports. The additional full-prompt dump hook was omitted. |
| The mixed-stroke candidate tested the drift before final shaping and allowed an 84-point stroke to stand in for full reach. | Test actual compiled turns, including the failing live seed. See the reach measurements below. |

Two matched sequences per backend used the normal and mirrored requests
from the live harness. The hosted run includes the extra counted conversation.
The reconnected hosted profile completed both runs. Local results below
are from reruns after the matching-delta fix, with the same Intermediate
grammar on the managed runner and Ollama.

| Backend | First-pass outcomes | Model replies | Direct Stops | Model response median / p95 |
| --- | ---: | ---: | ---: | ---: |
| ChatGPT Terra Low | 50/50 | 42 | 8 | 2.95 / 6.05 s |
| Managed Gemma 12B | 38/38 | 32 | 6 | 2.11 / 3.37 s |
| Ollama Gemma 12B | 38/38 | 32 | 6 | 0.98 / 1.89 s |

These are scenario checks, including 20 holds or readbacks. No final turn
needed a second model call. The 86 starts and updates averaged 42.47 on
the control and 35.49 on the effective scale. The one-end edits landed at
26–75 and 20–77 on all three backends. Earlier failures remain in the
local capture history. The prompts were tuned using these scenarios, so
the numbers measure regression coverage rather than general accuracy.
These timings were observed on a busy development host with different
runtime settings and should not be used to rank providers. The
[matched Gemma latency investigation](gemma-local-latency-2026-12-12.md)
separates prompt reuse, model-file differences and JSON formatting.

The extra continuous Autopilot harness starts at speed 25. At turn zero
the user asks for full travel between 15 and 80 at 33. At turn two the
user requests five more speed points, and at turn four an exact hold.
Using Gemma with the harness's default full capability contract produced
an invalid 100-point width inside a 65-point band. A Layered proposal
also reached 95 instead of 80. Under Intermediate settings the initial
test rejected an invalid width, and one Creative v2 correction used the
last chat setting after Autopilot had already increased the pace.

For a running Intermediate session the current applied speed now
accompanies the edit guidance. The Layered prompt distinguishes full
coverage of the current interval from a fixed 100-point stroke. The
simulator used the app's Intermediate capabilities and current compiled
summary. All six subsequent six-turn sessions (three per mode, including
the comparison runs) kept the 15–80 marks, applied the increase from
33 to 38, and held the score through the last two stretches. In one
Layered session Autopilot subsequently moved the speed to 40 before the
hold. No inference during the hold was required. The Advanced-style
Gemma trial remains a known weaker configuration.

## Replaying a missed reach

A model chose 50% mix, 40-point local width, three rebounds retaining
70%, a held base and a 0–100 outer range. Seed 3441561361 produced a
maximum of only 80.72. The output missed the request even though the
model supplied a valid score. Stretching only the underlying drift
still allowed the landing and flurry passes to erase the broadest stroke.

The revised fit uses the widths after both passes. At a fixed focus it
checks which extremes the normal drift excursion would reach. Where
an extreme is missing, a quadratic correction varies monotonically with
realized width. A mostly local score keeps its local emphasis. The pure
and roaming cases keep their original landing behavior. For the missed
seed the revised maximum is 100 and the complete loop takes 47.12 s
instead of 43.10 s. Effective pace rose from 31.13 to 31.76 at setting
43. The longer loop covers more distance.

A synthetic sweep used 600 seeds per cell, both fixed ends, variation
50 or 100, and nine mixes. At 50% mix, each loop should include a full
pass and at least one stroke no wider than the 40-point local width.
The table counts loops without even a 92-point pass using the live
test's minimum coverage threshold.

| Loop length | Original | Stretch before landing | Fit after landing |
| --- | ---: | ---: | ---: |
| 4 cycles | 449 | 341 | 0 |
| 16 cycles | 268 | 175 | 0 |
| 64 cycles | 36 | 30 | 0 |

All 1,800 balanced loops reached 100 and included local strokes. For
64 cycles the mean coefficient of variation in stroke width stayed at
0.46 rounded. Four-cycle loops have less room to travel between the two
extremes. Their mean absolute change in consecutive widths rose from 18.4
to 37.8 points. The result is more conspicuous contrast in a short loop.
An earlier trial also stretched roaming scores. Some slow cases gained
nearly 80% in peak jerk. Keeping roaming separate returned the entire
132-loop reference matrix to the preceding fit.

A second simulation compiled 360 fixed-focus loops, combining three device
profiles, four speeds, three loop lengths, two anchors and five seeds.
It sampled at least a full loop and at least 12 seconds in each of four
command configurations. One of 1,440 runs failed before the rounding fix.
The prior append ended on a genuine reversal at 9,003 ms. An optional
probe at 9,004 ms was only 0.00000037 position points closer to the
fractional extremum. The immediate sampler mistook the same turn for two.
It now discards only a redundant adjacent probe following that exact
committed turn, within tolerance, on an unchanged generated path.
The same 1,440 runs passed after the change. There were no interval or
rounded velocity violations. A regression test protects the actual
turn, new knots and cross-plan boundaries.

## Fluidity and command checks

The [offline matrix](motion-visual-review.md) uses 11 recipes, four
settings (12, 27, 42 and 75) and three calibrations (Original, Handy 2
Standard and Pro). The 132 loops kept every authored destination in order.
124 kept their periods. Eight directional loops became faster. Of the 88
same-period loops with changed fits, the median RMS jump in jerk at a
reversal fell 92.7%. Time-weighted RMS jerk fell 3.9% and peak jerk fell
8.4% at the median in that subset. The former integrates squared quadratic
jerk on every quintic by three-point quadrature. The jump metric compares
the one-sided jerk at each reversal, including the loop seam.

Faster travel has a cost. Five of the eight retimed directional cases
increased time-weighted RMS jerk, by up to 15.3%. Peak acceleration rose
by at most 7.0% across the matrix. All stayed within the existing physical
and software envelopes. These measures describe different aspects of
smoothness and should not be combined into one quality score.

Twelve edit types, six starting phases, four speeds and three profiles
gave 864 analytic comparisons. The same edits were then queued separately
against four sampler configurations with the last sent point preserved.

| Measure | Before | Revised |
| --- | ---: | ---: |
| Matched continuous joins | 376 | 858 |
| Extra turns under two position points | 54 | 0 |
| Fitted joins with a second push after braking | 74 | 0 |
| Edits over 110% of the higher plan peak | 173 | 0 |
| Highest velocity relative to the higher plan peak | 3.22× | 1.00× |
| Median time from handoff to new plan | 750 ms | 304 ms |
| 95th percentile | 759 ms | 1,052 ms |
| Longest handoff | 1,527 ms | 2,483 ms |

Six cases were already continuous and needed no connecting stroke.
Position was sampled every 2 ms around the edit with a centered velocity
estimate. Small turns are successive reversals less than two points apart
through 200 ms past the join, with 350 ms of preceding context. The
comparison to both plan peaks describes a surge relative to those plans.
It is distinct from the device safety ceiling.

Median completion improved. Some long relocations take more time.
The slowest entry into a narrow band finished in 2.48 seconds. In a
separate case, the old stroke continued for 1.36 seconds before the
connection began. These are commanded-path durations after the queued
handoff, excluding model latency and material already buffered. They
do not delay Stop.

| Sampler configuration | Failures before | Failures after |
| --- | ---: | ---: |
| Sparse whole-percent Cloud | 6 | 0 |
| Whole-percent Bluetooth | 11 | 0 |
| 50 ms immediate | 20 | 0 |
| 110 ms minimum, 180 ms preferred | 121 | 0 |

The queues start from time zero and advance to the next actual append
boundary, capped at the first boundary past ten seconds for long loops.
Their timing can differ from the analytic phase. The 110 ms row includes
36 failures before an edit. Some original loops had turns only 101 ms
apart. For supported immediate owners up to the existing 120 ms
generated-motion allowance, only loops with too little spacing get a
proportional period increase and a reported reversal-spacing limit.
A smooth join no longer forces an artificial point one millisecond
after the accepted tail. Real turns remain mandatory. Unsupported timing
still fails closed.

## Visual inspection

Reviewed position and velocity sheets for each profile, the full edit
matrix, the matched pace trials, live proposals and fake-transport
timelines. At low speed the worst alternating-to-local change now carries
speed through a single long transfer. The previous curve ran ahead, backed
up and then entered the narrow band. A short local pace change previously
flattened into a double crest before resuming. The new curve separates
the intended turns. The slow wide-to-local outlier finishes the old stroke
before crossing the band. At high speed the broad cases retain their long
velocity plateaus and the shortest cases still look dense. The immediate
samples look coarser than the buffered path, particularly near a turn.

All plots, selected and rejected proposals, simulator traces, and replay
inputs are local under the ignored `.scratch/stroker-flow` directory.
The review used synthetic dialogue. No installed history or credential
files are included in the artifacts.
