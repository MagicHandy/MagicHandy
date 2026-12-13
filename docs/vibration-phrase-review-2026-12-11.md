# Independent vibration patterns and intent

## What changed

The Advanced planner can now ask the shared engine for a group of
beats with a timed rise, rest, and accent. The engine scores possible
entry phases and keeps the last four applied envelopes. The planner
sees an estimate of how many distinct levels the selected motor can
produce. Model capability, user limits, the two-second fade, manual
rearming after Stop, device ownership and transport cadence are
unchanged. This extends the [initial investigation](vibrator-autopilot-review-2026-12-11.md).
See [ADR 0078](decisions/0078-vibration-phrases.md) for the field contract.

## Reference material

The private reference set contained 19 files matching `*.vib.funscript`
and 212,417 actions. All timestamps increased within their own files.
All positions were within 0â€“100. No file was inverted. Analysis ran
locally. No filenames, file content or user conversation entered a
model request or the exported test data.

For analysis, linearly interpolate each action stream at 20 ms intervals.
Track alternating extrema with at least a 20-point change before accepting
a turn. Compare consecutive peaks with a complete preceding trough.
There were 20,989 such intervals. The threshold discards small ripples.

| Measurement | 25th percentile | Median | 75th percentile |
| --- | ---: | ---: | ---: |
| Peak spacing | 260 ms | 380 ms | 600 ms |
| Rise | 140 ms | 200 ms | 300 ms |
| Fall | 120 ms | 180 ms | 260 ms |
| Rise share of rise plus fall | 48% | 50% | 56.25% |
| Excursion above the preceding trough | 53.6 | 72.0 | 92.3 |
| Trough | 0.88 | 4.2 | 18.68 |

The median of the 19 per-file median peak intervals was 400 ms.
About 38% of measured troughs were at least 10. Counting levels at
or below 1 as quiet, 343 quiet spans lasted a second or longer. The
distribution includes pauses inherent in authored material. A typical
peak interval does not specify a suitable default playback rate.

As a second reference, the [public beat-based vibrator collection](https://github.com/LilCockHero/Vibrator-Funscripts/tree/297f3dcfbb8ad30b8a9b5291c5d9f19f05985d5a/funscripts)
contains 31 examples with 362,120 actions. Measuring intervals between
actions at or above 90 gave a median 448 ms. Its [generator](https://github.com/LilCockHero/Vibrator-Funscripts)
emphasizes beats. Its 50 ms median rising edge is shorter than the
typical motor command tick. The two collections use different peak
detectors because their authoring conventions differ.

The design borrows the idea of rhythm within a longer group. It keeps
the half-second minimum per beat and the existing motor cadence. There
is no script copying, new import path, or automatic adjustment of Max.

## Request accuracy

The same 11 synthetic requests ran in Layered and Simple motion using
GPT-6.1 Terra with low reasoning and a 65,536-token context. Score
the parsed structure, specified percentages and timing, unchanged
linear score, nonempty reply, one provider call and no repair or
fallback. Keep invalid and missing responses in the denominator.
The initial 32K setup probe was retained separately because the
Layered prompt exceeded its input budget before model generation.

| Trial | One-call intent matches | Median completed call |
| --- | ---: | ---: |
| Original grammar | 8/22 | 2.70 s |
| Phrase grammar | 22/22 | 2.99 s |
| Expanded suite with connected rhythm, slower timing, unbroken accented pulses and a timed rest | 29/30 | 3.20 s |

The baseline correctly handled ordinary waves, hold, steady and off.
The new cases intentionally exercise previously unavailable controls.
This comparison measures support for those requests. It is a small
sample without an estimate of general model reliability. The expanded
run had one 60-second timeout on a Simple motion text-only hold.
A separate retry passed in 2.07 seconds. That result is kept separate
from the 29 first-pass matches.

The existing 24-case live interactive suite passed both modes, including
vibration-only starts with an idle Handy, combined changes, hold,
explanation, refusal to select a single motor and suspended output.
In an additional linked Autopilot trial, two hold requests exceeded the
60-second deadline. Simple also held both channels on a request to hold
only the Handy and set the vibrator to 45% of Max. The generic
continuation instruction described holds as global. The revised linked
prompt handles each channel separately. All four requests passed on two
successive runs after the change, including both holds and both
vibration-only changes. The timeouts remain in the evidence. The cause
of the provider delays is unknown.

Two additional six-turn conversations exercised the actual streaming
chat handler and simulator. Both started after controller loss and
suspension. The initial text-only turn left the engine stopped, then
a fresh manual start chose three growing pulses. A relative instruction
reversed the accents and preserved the range, count and period. A
text-only hold kept the current group. Switching to a pair with a
one-second silent interval gave the requested timing. Vibration Off
sent zero. Each of the 12 turns completed in one provider call without
repair or fallback. Median latency was 2.79 s.

With local Gemma 4 12B at Intermediate, two ready Layered starts, a
Simple start and a start after explicit Resume produced positive
commands. A Test during suspension left a subsequent Autopilot start
blocked before inference. Intermediate still shapes the underlying
timeline and has a live chat level. It does not gain independent phrase
authority. The new fields require Advanced capability, model control and
a supported motion mode.

## Motor output and transitions

Replaying each accepted independent choice through the production
frame sampler, timeline, renderer and quantizer produced these peaks
after the startup fade. Values are motor step numbers out of 20.
The results below held at both 0 and 50 ms sampling offsets.

| Requested group | Max 40% | Max 20% |
| --- | --- | --- |
| Two equal pulses, then one second of silence | 4, 4 | 2, 2 |
| First pulse accented | 6, 4, 4 | 3, 2, 2 |
| Three growing pulses | 3, 4, 6 | 1, 2, 3 |
| Four shrinking swells | 6, 5, 4, 3 | 3, 2, 2, 1 |

At 20% Max the middle peaks in the last row merge. The simulator
cannot establish physical perception. The double pulse remained two
distinct beats with a silent rest at all four tested tick offsets
(0, 25, 50 and 75 ms) at 40% Max. Asymmetric wave timing retained
the requested peak placement. The fade softens the very first group.

The controlled comparison replays the four previous 86-second runs,
including the 4/8 cadence pair. The order, requested ranges, periods,
and replacement times rounded to the nearest 100 ms are fixed. Each
run carries its own current level through all changes. Repeating with
a 50 ms sampling offset gave the same jump statistics.

| Transition metric | Restart at low point | New engine |
| --- | ---: | ---: |
| Entries on unchanged motor step | 2/18 | 17/18 |
| Median absolute change in percentage points of motor range | 15 | 0 |
| Largest absolute change in points | 20 | 5 |
| Longest unchanged level after fade | 4.3 s | 4.5 s |
| Mean motor level, 0 ms offset | 18.17% | 18.49% |

The first implementation looked only 500 ms forward. It extended a
long high plateau to 5.2 seconds. Checking up to 1.5 seconds for a
sustained entry reduced the longest hold to 4.5 seconds while keeping
the largest jump within one step. For accented groups the entry must
still leave the first peak ahead. A loud outgoing level followed by a
soft first beat may require a larger change than this replay shows.

## Free-running model trials

The scheduler ran four pairs of 86-second trials with speech off, change
preference 8/8, GPT-6.1 Terra at low reasoning, and the same isolated
two-motor Intiface simulator. The two motors received identical scalar
commands under the 40% ceiling. Each pair includes Layered and Simple.
The counts include changes applied in the window only, excluding prepared
lookahead. The last group may be incomplete. Short trials cannot establish
long-term novelty or a population success rate.

| Trial | Played | Multi-beat | Largest change at a replacement | Median generation |
| --- | ---: | ---: | ---: | ---: |
| Original two runs | 16 | 0 | 20 points | 2.38 s |
| Group and rest support | 15 | 10 | 10 points | 2.80 s |
| Connected rhythm guidance | 14 | 8 | 10 points | 2.87 s |
| Repetition feedback for timing and shape | 14 | 10 | 15 points | 2.88 s |
| Feedback for repeated accents across groups | 14 | 10 | 5 points | 2.77 s |

The first trial overused gaps. In Layered every applied group had a
zero floor and the motor spent about 35% of the sampled interval at zero.
The next trial overcorrected, using the same 15% floor and no extra rest
in every group. The third varied floors and grouping but nine of ten
multi-beat patterns were builds. The last pass compared accents across
groups even when a single slow wave intervened. Seven groups built,
two faded and one emphasized its first beat. Four longer waves separated
those groups. Both openings still favored three growing pulses. Further
evaluation should check sustained novelty over longer conversations.

The final pair produced 459 recorded scalar writes and no planner
failures. The first incoming write was identified within 55 ms of
each observed replacement. Eleven of twelve matched the outgoing
command and one increased by a single five-point step. Individual
accents inside each group can have larger steps. The strongest command
was 30% of full motor range. Beats lasted 0.9–1.1 seconds in grouped
patterns and 4.5–7 seconds in the long waves. The final Layered and
Simple runs averaged about 14.9% and 13.2% of full motor range, lower
than 19.6% and 17.4% in the original runs. These are time-sampled
estimates from 200 ms after first admission. The controlled replay
above isolates the effect of phase matching from different model choices.

The final writes were contiguous. The first experimental Layered capture
had one missing command number between two startup zeros. All active
sequences were contiguous. The finite transport event ring rolls over
during longer runs. The evidence uses the continuously collected levels
to avoid truncating command counts to the final ring snapshot.

We rendered 156 independent proposals, including repeated choices,
prepared patterns and accepted proposals from unsuccessful intent cases.
Two additional follow selections return to the ordinary shared profile.
Across the ten final multi-beat choices, the requested direction of
accent was retained at both tested offsets. Quantization merged at
least two adjacent peaks for some four- and five-beat groups.

The position atlas covered 80 snapshots and 15 distinct curves. The
highest acceleration, highest jerk and longest-period samples showed
rounded turns and close agreement
with the initial sampled positions. Each solo independent run retained
one underlying position curve across scalar edits. The motor plots
expose changes a position-only review misses. See the
[performance measurements](perf-baseline.md) for resource costs.
