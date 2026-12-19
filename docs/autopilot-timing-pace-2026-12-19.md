# Autopilot timing and fitted pace · December 19, 2026

## What changed

The numbered scale is a preference for Advanced motion decisions. Every level
can now select 4–300 seconds. The usual windows still guide the planner.
Simple, Intermediate and speech keep their previous sampled intervals.
A check may preserve the current motion. The scheduler still applies its
seeded timing variation and invalidates a prepared change on chat or Stop.
Shorter choices can increase provider usage.

Advanced Layered planning sees up to six recent speed settings paired with
available estimates of fitted mean pace. Chat-applied steps are marked. A hold
carries forward the latest fit, even when a speed or seed change left the
phrase identity intact. Unknown
or mismatched estimates are omitted. Technical planning, vibrator-only and
native tempo turns do not get this travel-specific advice.

For English interactive chat with an active position score on a hosted
Advanced Layered route, `directional_speed` offers a narrow way to change
the speed setting and the two directional rates together. It uses the same
validation and application code as ordinary edits. The schema and parser
exclude shape, layers, seed refresh and recall in that operation. The existing
`speed_only` form still changes just the base setting. The model chooses
the operation. There is no classifier for user language and no automatic
boost. A speed ceiling still bounds the setting. A ceiling with no permitted
timing change calls for holding.

## Evidence and method

The installed v1.3.2 instance retained a short trace in which a setting
increase of two points near the cap produced less than 0.1 point of fitted
pace change. A subsequent timing edit had substantially more effect. Some
changes of pattern also left travel practically identical. Two prompt rules
disagreed about whether a request for more travel at the cap could ease an
unrequested slowdown. Conversation rows alone do not record every silent
decision or prove which motion was sent. The read-only inspection used the
overlapping trace for that distinction. No private transcript or trace was
used as a model input. Connection retries were excluded.

The comparison used ChatGPT GPT-6.1 Terra and GPT-6.2 Sol with low reasoning.
The simulated Original used Layered, a 1–62 setting range and a fixed starting
seed. The main fixture had an asymmetric return, a pace wave and varying
stroke length. Each scenario starts afresh. Follow-up decisions use the
previous output, projected chat age and the model's nominal check time.
The first comparison used production v1.3.2 prompts and timing floors.
The retained trace showed planning latency of roughly 4–9 seconds.
Only aggregate findings are included here.
The fixture calls the chat services and shared compiler without dispatch.
There was no hardware connection or change to transport, sampling, fitting,
pause, Stop, or device limits.

Fitted pace is the engine's whole-loop mean travel converted to the equivalent
speed scale. A second measure samples the first six seconds from phase zero.
Both are commanded estimates. Neither includes retarget delay, actual carriage
feedback, or a claim about perception. The clock experiment measures model
choices. A separate fake-clock test asks for four seconds, delays the next
answer nine seconds, and checks that the following choice gets a fresh four
seconds from application. No catch-up retarget is allowed.

## Timing and open-ended variation

The matched Terra comparison below uses eight explicit variety turns, five
turns without a request and three turns in a requested build. Holds, level 1
and level 4 are separate probes. Each cell summarizes one run per condition.

| Terra at level 8 | v1.3.2 | Revised |
| --- | ---: | ---: |
| Median requested interval | 12 s | 9.5 s |
| Range | 9–15 s | 6–14 s |
| Requests below 8 s | 0/16 | 4/16 |
| Median planning latency | 5.19 s | 6.09 s |
| Median projected interval with preparation | 12 s | 10 s |
| Median absolute step in fitted pace | 3.61 | 4.20 |
| Median absolute step with no request | 1.37 | 2.19 |
| Median absolute step with requested variety | 7.87 | 8.25 |

Projected intervals take the longer of the current choice and the following
call latency for the 13 within-scenario transitions. They exclude seeded
jitter, transport and interruptions. A four-second choice can overrun.
At level 1 Terra chose 110 and 175 seconds in a calm case, yet chose 4
seconds and an actual accent when explicitly asked, compared with a 45-second
hold before. The exact hold stayed unchanged with a 120-second check. All
three steps of the build increased pace.

Sol's initial comparison without fitted history also shortened the median from 12 to
9 seconds, but a quiet sequence had almost no pace change. With fitted
history the first run delivered 14 valid level-8 decisions out of 15 attempted
(median 9.5 seconds). A further eight variety turns and five quiet turns
completed, with a median of 11 seconds and two checks below eight seconds.
The three-step build rose throughout. The calm accent moved from 45 to
4 seconds, and an explicit hold kept its 300-second check.

Variability remains uneven. In one baseline Sol sequence the final four
settings were all 50 while fitted pace stayed at 11.1–11.7. The revised
eight-turn sequence varied from 13.0 to 35.2, including a large 35.2 to 13.0
drop. Changing stroke lengths under a fixed pace request can still affect
fitted travel. Across three post-chat prompt variants the retained wording
kept Terra within 2.6 points of 38.5 for three explicitly steady decisions.
In a separate one-time change trial it held 38.5 for one decision then eased
to 32.5. A single request does not impose a permanent lock.

## Interactive speed requests

The paired five cases start at 40, 52, 60, 62 and 59 with a repeated request.
The first and last comparisons use the same scores. A different score at 62
with no controllable slowdown is measured separately.

| Measure | Terra before | Terra revised | Sol before | Sol revised |
| --- | ---: | ---: | ---: | ---: |
| Median effective gain over the five cases | +1.9 | +8.4 | +1.9 | +10.0 |
| Fitted pace after starting at setting 60 and pace 42.0 | 43.2 | 51.7 | 43.2 | 52.0 |
| Fitted pace after starting at setting 62 and pace 43.2 | 43.2 | 51.7 | 43.2 | 53.5 |
| Median response time over the five cases | 2.47 s | 2.44 s | 3.00 s | 3.40 s |

The final interactive matrix had 14 decisions per model. Nine increases
per model included three repeats of the same near-cap scenario, a request
to keep the setting unchanged and a counted phrase. All 18 increased both
whole-loop and six-second travel. Both models kept counts and endpoints,
slowed on both slower requests, changed only the setting on an exact +2
request, and held in both a fully saturated case and a setting-only request
at the cap. All 28 took one call each without repair or fallback. This small
sample includes repeats and does not establish a general success rate.

### Does a shorter window hide the increase?

An offline sensitivity check replayed the five matched cases on each model.
For each accepted score and the starting score, the shared motion plan was
sampled every millisecond over 4, 6, 10 and 16 seconds, starting at 32 equally
spaced fractions of each loop. Faster means more absolute position travel
per second. With matched starting fractions, the four-second result improved
from 254/320 to 320/320 comparisons. At each longer duration the change was
256/320 to 320/320. These are repeated measurements of ten pairs of scores,
not independent model trials.

For the same five cases, each revised four-second window also beat every
sampled window of the original starting motion, even across unrelated phases.
For a separate counted-phrase case Sol improved 988 of 1,024 cross-phase
pairs and all 32 matched phases. A short excerpt can still obscure a real
whole-loop increase. The comparison models steady loops without transport
buffering or joins.

## Rejected trials and visual inspection

Across 318 attempted decisions in the baseline, exploratory and final runs,
four failed to return a usable proposal. One Sol quiet turn had a layer
error. A Terra repeat run lost one fixed-setting edit, one post-chat plan
to a padding guard and one variety plan without a usable response. The
planner cases remain possible failures. The live fixture retains these
rows and ends a failed sequence. A held curve on a failed row represents the
previous score.

A separate valid Terra proposal lowered 59 to 19 and rewrote the geometry
on a repeated request to go quicker. The detailed curve showed markedly
smaller travel and the fitted pace fell from 41.4 to 4.5. This prompted the
narrow directional operation. With that form alone Terra chose the setting
ceiling three times, gaining only 1.9 points. Supplying the remaining
setting room and absolute directional rates moved all three to 51.7.
The full manual contract remains available for other requests.

All runs were rendered through the shared engine. Overview sheets and
selected detailed plots showed why changing the envelope alone can leave a
similar mean. Slow long returns and rapid short groups coexisted in the
baseline. The final near-cap examples kept the upper endpoint, varied lower
turns and rounded reversals. The counted output retained its two shorter
strokes and one long stroke. The fitted curves still show substantial
instantaneous velocity variation. These are steady-loop observations.

## Alternating chat and Autopilot

The optional `chain` scenario alternates four short requests to increase
speed with four autonomous decisions. It uses only synthetic history, applies
each accepted score to the next step and models a nine-second post-chat
interval. A chat hold brings reconsideration forward immediately. This is
a service and engine test, independent of the scheduler clock test.

| Model | Initial | Chat 1 / Auto 1 | Chat 2 / Auto 2 | Chat 3 / Auto 3 | Chat 4 / Auto 4 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Terra | 31.2 | 38.5 / 38.5 | 51.6 / 49.3 | 56.0 / 61.3 | 61.3 / 60.7 |
| Sol | 31.2 | 38.5 / 38.3 | 50.2 / 49.3 | 55.1 / 55.1 | 56.1 / 56.1 |

All seven chat increases survived the following decision relative to the
pre-request starting pace. Terra held the last request near the setting
ceiling. The gain was sometimes partially lost on the next variation.
An exploratory run without a starting history entry saw a larger initial
drop from 38.5 to 33.6 on Terra. The final fixture includes the already
playing stretch as the app does. The three independent near-cap repeats
above measure a different case.

These 32 additional decisions across the exploratory and final sequences
completed without repair. Three earlier attempts yielded no proposal at the
first turn, including an unavailable usage error. These are separate from
the original 318. Failed decisions remain in the local evaluation outputs.

## Reproduction

Use the opt-in fixture with an existing authorized signed-in test profile in
`MAGICHANDY_HOSTED_DATA_DIR`. Use a fresh output path for each model.
`MAGICHANDY_ADAPTIVE_CASES` optionally filters by comma-separated case names.
The fixture writes bounded decision records and an atlas under the chosen
directory. Keep generated files outside version control.

```powershell
$env:CGO_ENABLED = '0'
$env:MAGICHANDY_LIVE_MODEL = 'gpt-6.1-terra'
$env:MAGICHANDY_AUTOPILOT_DIR = Join-Path (Get-Location) '.scratch/terra-pace-review'
go test -tags liveeval,magichandy_labs ./internal/httpapi -run '^TestLiveAdaptiveDecisions$' -count=1 -timeout 25m
python scripts/render-motion-atlas.py "$env:MAGICHANDY_AUTOPILOT_DIR/decisions-atlas.json" "$env:MAGICHANDY_AUTOPILOT_DIR/plots"
```
