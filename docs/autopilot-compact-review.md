# Compact Autopilot planning review

December 13, 2026 · Windows amd64 · simulated outputs

The [optimization and test plan](autopilot-optimization-plan.md) turns
these findings into repeatable experiments, starting with effective
pace after an exact hold.

## Failure and correction

The [previous vibrator-only run](managed-gemma-performance.md) exposed
two invalid proposals. In Layered, a short stroke's minimum was larger
than the maximum. In Creative v2, the planner added rebounds to a score
with no local strokes. A wider comparison found a third problem. A
5–95 position band allows 90 points of travel, so widths of 95 or 100
are invalid even when they look like reasonable endpoints.

The motion prompt now explains these relationships. The Layered state
for the optimized planner includes the available width. The hold
instruction uses the actual grammar of the turn, including an empty
object in compact Layered and an empty list in Creative v2. The original
interactive and autonomous dialects still have separate schemas.

A local planner with an active score can try one complete replacement
for a recognized width, geometry or rebound conflict. VacuGlide's native
tempo planner keeps its earlier single local repair for any invalid reply. The correction
uses the same current score and schema. It appends bounded validator
feedback to the final request, preserves the history admitted on the
first call, and removes sampling and reasoning for that correction.
If there is no room for the feedback, the decision fails. The invalid
proposal is never applied or presented as an assistant turn. The
scheduler still owns startup, retry timing and safe continuation.
Stop cancels pending work. The app retains its diagnostic for a failed
decision. No device commands or authorization flow through this logic.

## What was measured

The local comparison reused one managed CUDA llama.cpp b11533 server
with the catalog Gemma 4 12B Heretic Q4_K_M, a 32K context and 1024
microbatch. The harness used the real streaming client and Autopilot
service against the same loopback model. It set the client's existing
catalog eligibility for this known runner. The application checks the
full digest, template, structured request and reasoning settings at
the provider. The single-token newline bias stays specific to that model.

Each sequence began at 30%, with saved limits of 10–55%, change level
8, Intermediate planning and reasoning off. Four free decisions were
followed by an exact hold and an explicit release with a request for
a different rhythm. The user messages were three seconds old on their
respective turns. Each accepted score became the next input. Failed
decisions retained the preceding score. Eleven sequences gave 66
decisions per trial. The comparisons used the same scenarios and
starting score seed. Model draws were stochastic, in sequential runs.

Handy and Autoblow are independent samples of the same position-capable
contract. Linked output combines a position device, pace follower,
vibrator and Coyote. Coyote follows speed without giving the model
strength control. The dedicated VacuGlide run uses its native tempo
contract. No physical device was connected. These timings include
parsing and any correction inside a planner decision. They exclude
transport, model loading, scheduler delays and a separate optional
retry for a barely perceptible change.

## Controlled comparison

| Trial | Passed | Corrections | Median ms | First calls with >100 cached tokens | Multiline first calls |
| --- | ---: | ---: | ---: | ---: | ---: |
| Before | 62/66 | 0 | 2,586 | 5 | 20 |
| Compact decoding, first policy layout | 66/66 | 0 | 2,399 | 16 | 0 |
| Also reuse policy and avoid double score | 66/66 | 2 | 1,739 | 53 | 0 |
| Also explicit width | 66/66 | 1 | 1,551 | 54 | 0 |
| Final guidance | 66/66 | 0 | 1,482 | 55 | 0 |

| Output context | Turns | Before, ms | Final, ms |
| --- | ---: | ---: | ---: |
| Vibrator only | 12 | 2,585 | 1,693 |
| Handy | 12 | 2,329 | 1,337 |
| Autoblow | 12 | 2,593 | 1,553 |
| Linked | 12 | 2,802 | 1,482 |
| Coyote | 12 | 2,793 | 1,614 |
| VacuGlide tempo | 6 | 1,380 | 948 |

The median decreased by 42.7%. The nearest-rank 95th percentile fell
from 3,974 to 2,485 ms. All 11 exact holds and 11 releases passed.
Each final release changed the score beyond a seed refresh or changed
the tempo. Each of the four baseline errors was an invalid width.

The exact hold and release checks test continued playback and departure
from the hold. They cannot by themselves establish how different the
new pattern feels. Pattern catalog decisions, speech, chat, paused
states and model eligibility also have deterministic tests. The timing
table covers continuous and native tempo planning only.

## Visual and simulated output review

The overview compared the shared engine's position curves and native
tempo samples, retaining failed selections and plotting what remained
active. Detailed plots include the wire points, velocity, acceleration
and phase portrait. The highest-jerk Handy example in the explicit-width
trial alternated tight groups at opposite ends, joined by longer travel.
The corrected depth-follow example alternated longer sweeps with short
groups at the low end. Planned reversals were continuous even where the
simulated wire points were coarser. The native tempo hold remained
level and its released plan produced a wave.

Four one-minute runs exercised the real scheduler and an in-process
Buttplug vibrator following depth toward the tip. Max was 40%. Numbered
scalar writes were captured continuously, including after the diagnostic
ring rolled over. All four runs ended stopped at zero. Two in-flight
calls were canceled at teardown. The suspended motor-test case was
blocked before generation.

| Scenario | Applied decisions | Writes | Peak | Planning failures |
| --- | ---: | ---: | ---: | ---: |
| Layered A | 5 | 198 | 30% | 0 |
| Layered B | 5 | 231 | 20% | 0 |
| Creative v2 | 5 | 263 | 30% | 0 |
| Layered after Resume | 5 | 237 | 25% | 0 |

The 20 completed calls had a 2,092 ms median. All 929 writes were
consecutive within their runs. Layered A developed clusters at the
crests. Creative v2 mixed broad pulses, accents and plateaus. The
resumed run stayed regular despite changes to the pace layer.

## Failure replay and tuning

For a separate stress test, the harness injected either an inverted
width edit or a positive rebound count with local work disabled. The
real model then had one chance to regenerate. The requests specified
full strokes mixed with short ones at the base, or full strokes mixed
with short ones and two tip rebounds, both at an unchanged speed. Each
ran across the five score-based output contexts.

Validation feedback alone recovered 7/10. Two replacements gave both
distances the full band width, one exceeded the band and several valid
Creative replies left too little distinction between broad and local
work. Adding guidance specific to the failed constraint recovered
10/10 in each of two runs. All retained 30% speed. The Layered answers
chose full and base geometry. Creative v2 chose a 50% mix, width 30,
fixed tip focus and two rebounds. These are examples from regeneration.
The application does not silently substitute these numbers.

Two other experiments stayed out of the build.

- A general instruction to vary one feature at a time lowered median
  peak jerk across accepted score turns but still missed one geometry
  decision. The median pace error stayed above six points.
- An instruction to simplify the rhythm before speeding up increased
  median absolute pace error from 5.63 to 6.42 points on Handy,
  Autoblow and linked turns compared with the explicit-width trial.
  These exploratory runs shared a model with another test part of the
  time and were excluded from the latency comparison.

The longer vibrator test used 15 unprompted decisions in each mode.
The original produced 22 changes after excluding seed-only refreshes.
Compact planning produced 28. An additional instruction about spacing
and height of motor peaks gave Layered varied reach throughout the
15-turn session. Without this instruction the last five Layered plans
had constant stroke length. The simulator showed clearer grouped peaks
and different spacing after Resume. In Creative v2 the same advice
produced an 11.6-second stretch at a single motor level. The final build
limits that advice to the local Intermediate Layered depth follower.
It does not change speed-follow, steady or independent vibration.

The retained Layered, Layered after Resume and Creative v2 runs each
applied five decisions without correction or planning failure. They
produced 241, 253 and 293 consecutive writes respectively. All three
peaked at 30% and stopped at zero. With the Creative guidance reverted,
the longest observed interval between positive writes on that run was
1.0 second. The earlier experimental run had reached 11.6 seconds at
one level. The 15 retained calls had a 2,443 ms median with some other
test activity. These were real-time simulator runs with a 1–42% speed
window. The separate 66-turn comparison measured planner latency.

A separate signed-in ChatGPT Terra Low test used independent vibration.
Five decisions went from three building pulses to a wave, four building
pulses, an accented triplet and a longer wave. Four were reported as
linear holds while changing vibration. The simulator captured 155
numbered writes with no gaps, a 30% peak under the 40% limit, zero
planning failures and a final stop at zero. The five completed calls had
a 3,272 ms median. Stop canceled an in-flight sixth call. None received
the local decoder bias.


## Motion quality and limitations

Replaying the same 102 accepted non-hold plans from the before and
final runs through the previous and current motion code gave identical
SHA-256 digests of the serialized engine reviews and tempo samples. The
differences below come from the plans selected by the model. This check
does not cover physical hardware or changing transport conditions.

| Across accepted non-hold position scores | Before | Final |
| --- | ---: | ---: |
| Scores | 46 | 50 |
| Distinct speed settings | 15 | 11 |
| Distinct effective paces rounded to whole points | 19 | 23 |
| Median stroke length coefficient of variation | 0.273 | 0.287 |
| Median peak finite-segment jerk (% travel/s³) | 82,896 | 84,780 |
| Median absolute speed-to-pace gap (points) | 3.64 | 6.39 |

Counting the full 66 turns, substantive changes excluding seed-only
refreshes and holds were 44 before and 43 after. In the position-device
and linked subset the median pace gap grew from 3.14 to 5.87 points.
Speed settings are control inputs. Short reversals and strong asymmetry
can intentionally reduce mean travel. The selected curves retained a
range of shapes, including long sweeps, tight local groups and uneven
returns. The highest-jerk final example used a Creative v2 score for the Coyote
follower. It showed a cluster of shorter, rising then falling strokes
between broad sweeps. The final Handy Layered sample stayed near one pace for several
turns. This small sample shows a tradeoff in pace tracking. It cannot
establish equivalent feel. No automatic speed compensation was added.

## Independent review and next experiments

Antigravity CLI ran Gemini 4 Neon xhigh on source excerpts. The review
helped identify mismatched hold instructions, the coupling of decoder
formatting to chat-only prompt reuse, the missing travel bound and the
risk of stacking an edit correction and a quality retry. A follow-up
raised possible history loss. The budget function starts with the prior
omission count. A regression test starts with a nonzero count and
rejects feedback that would displace another message.

1. Test a schema branch for named geometry and another for custom
   distances. Let the custom branch express minimum plus extra travel.
   Preserve valid refinements, avoiding silent removal of requested
   edits. Benchmark the grammar cost and the first-call recovery rate.
2. Expose separate preferences for pace stability and pattern variety.
   Feed back a short history of realized pace and motor steps to help
   the planner distinguish a cosmetic change from a meaningful one.
   Test with explicit holds, fixed-speed requests and real motor step
   counts. Keep user limits and live settings authoritative.
3. Compare a deferred quality retry at the next decision with the
   current immediate retry for small changes. Keep invalid proposals
   out of playback in both cases. Compare deadlines and latency tails.
4. Test tokenizer-specific compact formatting on other managed models
   using a verified profile and golden requests. A newline token from
   one GGUF cannot safely be assumed to have the same meaning elsewhere.

Generated plots, rejected edits, numbered scalar traces and timing data
stay local under the ignored scratch directory. No transport mappings,
intensity authority, hardware calibration, Stop behavior or safety limits
were changed by this follow-up.
