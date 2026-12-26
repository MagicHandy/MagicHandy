# Autopilot cadence and autonomy

## Preserving a choice across decisions

Creative v2 keeps an explicitly repeated sweep, inertia or rebound group
while changing other controls. Recalling the full score retains all three.
An omitted accent can still relax. A local planner can spend its existing
single correction on a positive rebound edit that makes no difference
to the seeded travel, or a Layered edit that removes and updates one axis.
The previous plan remains active on rejection.

The independent vibration planner can see when motor resolution and
quantizer hysteresis could merge distinct accents. The preview checks four possible
tick offsets on the coarsest motor. This is advice for a free choice.
Requested counts, levels, output limits and holds remain authoritative.
The [December experiments](autopilot-execution-2026-12-13.md) also
compare pace guidance and preferences. These remain opt-in tests.

For interactive chat, the saved diagnostics separate the validated
proposal from transport delivery. The main motion action can remain
`none` alongside a proposed vibration change. The optional
`proposed_outputs` block records a proposed speed setting and flags for
vibration envelope, level, tempo and air steps. Missing data in older
history does not establish whether any of those outputs changed.

## Hosted motion reliability

The vibration response schema separates follow, steady, cyclic modes
(wave and pulse) and off. Steady takes a single `level_percent` of Max.
The parser also accepts earlier valid steady envelopes with equal endpoints
and a zero period. Only the cyclic branch accepts
beat, rise, rest, accent and restart controls. Null preserves an existing
output when the action allows it. Starting still requires a concrete
choice. Missing, paused and suspended devices retain their restrictions.

For continuous autonomous ChatGPT motion, the Responses adapter discards
a structured draft exceeding 8,192 decoded UTF-8 bytes. An overrun holds
motion through the existing failure path. Only a complete, validated
proposal may enter the engine. This bound is local to the application and
does not affect ordinary chat, spoken check-ins or local models.
The trace records `planner_stream_limit` or `planner_stream_deadline`
with event timing, draft byte counts and segment number. It omits content.
See the [follow-up trials](autopilot-follow-up-2026-12-13.md).

## Independent vibration phrases

For a vibrator playing independently, Advanced models can plan up to six
beats and one final rest per group. The change preference controls how
often the planner revisits the pattern. A group can repeat many times
between decisions. The planner measures repeating motor steps after
allowing the quantizer to settle for one cycle. It distinguishes long
unchanged positive levels from silence and authored rests. An available
linked vibrator following a moving source can also report a positive
command unchanged for more than two seconds. This is advice when the
pattern is free. It does not force a change to the level or following mode.

The last four admitted envelopes include estimates
of motor resolution and holds. Repetition feedback guides improvisation
and leaves explicit user holds in force. See
[ADR 0078](decisions/0078-vibration-phrases.md) and the
[simulator review](vibration-phrase-review-2026-12-11.md).

## Vibration readiness and correction

Before a vibrator-only start, the backend checks the selected output. A
blocked request returns a conflict without scheduling a mode or asking a
model. Rechecks at engine admission and before planning protect against
changed availability. A user Stop retains its normal fencing. Test and
autonomous plans cannot rearm a suspended vibrator.

Intermediate Layered planning keeps compact edits and the capability tier
that supplies the output facts. Solo decisions receive the follow profile,
usable motor steps and, when playing, the last command as a share of Max.
Only the live-chat contract has the Simple/Intermediate level field.

The scheduler owns startup and its retries. During an active local
Simple or Intermediate run, the planner can regenerate one rejected edit
for conflicting geometry, impossible stroke widths or rebounds without
local strokes. It keeps the admitted history, limits and schema. Both
proposals go through the ordinary validator. A correction and a retry
for a barely perceptible change share a single retry allowance. If the
decision still fails, the scheduler can use fixed guidance on the next
eligible decision. Success, an adopted chat target, new settings or a new
run clear that guidance. VacuGlide's native tempo planner keeps its earlier
single local repair for any invalid reply, check-ins included; hosted tempo
replies are held as cloud outcomes. See the [compact Autopilot
review](autopilot-compact-review.md) for model and output coverage.
The optional traces section of diagnostics includes
`motion/last-planning-failure.json` even when no motion trace was started.
It stores the latest time, motion mode, capability, reason, attempt count
and latency. Zero attempts means start admission was blocked.
[Review and output measurements](vibrator-autopilot-review-2026-12-11.md)

## Planning admission and failure visibility (2026-10-26)

Autopilot's generated context uses the complete model request budget rather
than the 4 KiB limit for typed chat messages. The interactive limit is unchanged.
The backend counts consecutive failed motion decisions; two failures show a
short retry notice and Diagnostics link in the Autopilot panel. Valid plans or
deliberate holds clear it, but spoken check-ins do not. Invalidated work cannot
change the counter. Continuous modes keep their current motion on failure;
pattern-mode fallback is unchanged. Check-in diagnostics carry the resolved
conversation provider/model from generation through publication. See the
[review and live replay](autopilot-admission-review-2026-10-26.md).

## Continuous motion follow-up

Layered and Creative v2 Autopilot read up to eight recent human lines and
judge which still apply, such as a pace, a region, a feel or a wish to keep the
motion exactly as it is. They develop whatever those lines leave open, within
saved limits. While Autopilot composes, live chat declares that wish with
`stay_unchanged`. The server then holds planning boundaries without inference
and reports `requested_hold` until chat releases the wish or a new run starts.
Questions do not erase earlier directions from the retained session.

Continuous planning also sees time. Each recent human line carries how long ago
it was said, both in the motion context and in the planning history. The
planning facts give the speeds of the stretches that began in the last three
minutes and how long pace has stayed in the lower third of the saved range. A
live chat turn that leaves the motion unchanged moves the next planning
boundary to now, so the planner answers a remark that chat answered only in
words within seconds. Chat that changes the motion re-arms its own segment as
before. Live chat, but never planning, can bring back one of the run's earlier
distinct scores. The
adapter forwards session observations and sampling preferences. Speech gets
mode-specific semantic controls even with chat-only authority. See
[ADR 0031](decisions/0031-model-judged-autopilot-continuity.md), the
[naturalness review](motion-naturalness-review-2026-09-24.md) and the
[full-build review](llama-autopilot-review-2026-09-05.md).

Status: implementation contract (2026-08-22)

This document defines how Chat Autopilot decides when to change motion and when
to speak. It is intentionally separate from motion-style scoring and from voice
worker configuration.

## Problem

The first Autopilot implementation used one segment-boundary loop for two
different jobs:

1. ask the model for the next motion target; and
2. require a line to speak immediately.

That coupling made the selected motion style accidentally control speaking
frequency, made model latency extend every segment, and caused a deliberate
"hold" to retarget the engine with the same target. The result could feel
chatty, mechanically periodic, and unnecessarily busy at the motion boundary.

StrokeGPT-ReVibed proved three useful contract shapes:

- autospeech has its own bounded clock;
- the user can switch autonomous speech off; and
- speech can have a separately bounded level of motion authority.

Its implementation is not copied directly. It used one synchronous mode loop,
numeric model-authored delays, short 12-45 second defaults, and full motion
authority by default. Those choices can synchronize unrelated work, encourage
repeated timing values, and allow speech generation latency to disturb motion.

## Invariants

- Motion evolution and autonomous speech have independent backend-owned clocks.
- Motion cadence, speech cadence, and deterministic pattern selection use
  independent random streams; changing one preference cannot perturb another
  stream's future sequence.
- Motion style selects motion character. Motion cadence selects how often
  Autopilot considers a semantic change.
- A hold changes scheduler state and diagnostics only. It never calls
  `ApplyTarget`, rebuilds a motion plan, or dispatches transport work.
- The model selects only a timing category: `soon`, `normal`, or `later`.
  Deterministic code samples the actual delay inside the user's saved bounds.
  With [Auto timing](#auto-timing-advanced-planners), an Advanced motion
  planner chooses whole seconds. The scheduler varies and bounds that choice.
- A model failure falls back to deterministic motion planning. A speech failure
  postpones speech; it cannot stall or stop motion.
- User chat invalidates stale autonomous decisions, blocks new autonomous
  inference until the interactive turn finishes, and resets the speech clock.
  In the continuous modes, a chat turn that leaves the motion unchanged also
  brings the next planning boundary forward to now.
- Autopilot never deepens an existing TTS backlog.
- When audio is enabled, the next speech interval begins after browser playback
  completes. A bounded fallback prevents a lost browser acknowledgement from
  freezing speech forever.
- Runtime deadlines, pending choices, and playback acknowledgements are
  ephemeral. Only user preferences are persisted.
- Status snapshots publish the backend observation time and absolute motion/
  speech deadlines. A client may interpolate presentation between snapshots,
  but it cannot select, extend, or rewrite those deadlines.
- Every motion target still enters the one shared motion engine and all normal
  clamps remain authoritative.

## User preferences

Preferences live in the versioned settings document and apply to the active
Autopilot session without restarting motion.

### Spoken check-ins

| Preset | Delay range |
| --- | --- |
| Off | Disabled |
| Quiet | 90-240 seconds |
| Natural | 35-120 seconds |
| Talkative | 15-60 seconds |
| Custom | 8-600 seconds |

### Motion evolution

| Level | Sampled window and Advanced reference |
| --- | --- |
| 1 | 90-240 seconds |
| 2 | 60-150 seconds |
| 3 | 45-120 seconds |
| 4 | 20-60 seconds |
| 5 | 14-45 seconds |
| 6 | 10-35 seconds |
| 7 | 8-24 seconds |
| 8 | 8-16 seconds |

Motion change rate defaults to level 4 and spoken check-ins default to `Natural`.
Stored Steady/Natural/Dynamic values migrate to levels 3/4/6, and an old custom
motion window migrates to the nearest level midpoint. Speech retains its custom
minimum/maximum inputs. Sampled intervals have an eight-second floor.
Advanced motion decisions can be shorter.

The numbered setting guides how often Autopilot **reconsiders** the semantic
target. It leaves acceleration and transport unchanged. Higher values favor
more frequent differences while lower values favor continuity. Without Auto
timing the scheduler bounds Creative `segment_seconds` by the level's window.
With Auto timing that field sets the duration of one pass through a sections
phrase and `next_check_seconds` sets the decision interval.

Autopilot itself is the user's continuing authorization for bounded autonomous
choices; an empty or quiet chat is not implicitly a request to hold. The rate is
rendered to the model as a continuity bias over the whole felt phrase, not a
per-decision command. The same rate modestly widens the motion turn's sampling
temperature, so high rates explore more readily without mapping a level to a
fixed geometry. The code-owned motion system prompt states that the active mode
and saved controls are the ongoing user request; this resolves the default
behavior profile's otherwise-conservative reading of a hidden turn with no new
chat message. An explicit request to keep motion unchanged always wins and
produces `action:none`, regardless of elapsed time or rate.

Spoken check-ins use one independent moderate sampling temperature rather than
inheriting Motion change rate. This gives autonomous language more room to vary
while leaving its strict JSON contract, persona context, recent-line memory,
and separate speech cadence unchanged.

Creative motion turns name one short destination intent before encoding
numbers. The intent is diagnostic planning context, not executable motion. A
model-elected geometry update is compiled through the ordinary planner before
admission; if its normalized perceptual distance is still continuity, it
becomes a true hold. A simultaneous pace change remains valid but retains the
current geometry. The aggregate distance rejects nearby scalar nudges but still
admits a combined near-full expansion in position, stroke length, and texture.
At levels 6–8 the model gets one semantic quality retry that
may choose `none` or reconsider the motion concept in one step. The retry never
supplies coordinates, chooses a replacement, or requires a change.

### Speech motion authority

- `Chat only`: an autonomous line cannot change motion.
- `Style only`: a line may adjust speed or named area while preserving the
  current pattern.
- `Full motion`: a line may select any enabled pattern as well as speed or area.

`Chat only` is the default. This setting affects only autonomous spoken
check-ins; interactive user chat keeps its existing capability gates.

### Model timing

The model's `soon`, `normal` or `later` always shapes the delay
([ADR 0072](decisions/0072-autopilot-timing-without-switches.md)). The
scheduler draws from a triangle inside the selected window:
- soon covers the first 40%, peaking at 12%;
- normal covers the middle 50%;
- later covers the last 40%, peaking at 88%.

Apart from Auto timing below, the model never emits seconds or a deadline.

Without Auto timing, Creative v2 and Layered return no category and sample
the `normal` portion of the window.

### Auto timing (Advanced planners)

[ADR 0050](decisions/0050-hosted-autopilot-auto-timing.md) and
[ADR 0072](decisions/0072-autopilot-timing-without-switches.md) describe
the scheduler. The numbered scale guides the typical duration for Advanced
and Advanced without reasoning. A planner can choose a brief accent even
at level 1 or keep an exact hold at level 8. The setting carries no speed
instruction. Simple and Intermediate continue sampling the windows above.

An Advanced motion decision supplies `next_check_seconds` from 2 to 300.
The scheduler applies seeded variation of up to ±12%, rounds and clamps
the result. An answer takes several seconds, so that is the floor in practice.
For anything shorter the same decision sets `return_after_seconds`: its change
plays for 2 to 15 seconds and the interrupted motion then comes back by itself
for the rest of the stretch. Zero keeps the change. Chat, Edge, Pause and Stop
outrank the return, and a wish to stay exactly like this keeps the change
([ADR 0082](decisions/0082-brief-changes-that-return.md)). A retained custom or legacy cadence keeps its previous minimum
of half the lower bound with an eight-second floor. Missing choices still
use the sampled window. Holds carry a check time and preserve the playing
timeline. The last six bounded choices help the planner avoid monotonous
timing. A chat-applied target still gets the sampled early interval. Speech,
pause, Stop and invalidation on new input retain their own rules.

Advanced Layered position planning can also see the last six settings paired
with available fitted mean pace estimates. The pairs mark edits applied in
chat. This helps the model distinguish a delivered change from an ongoing
build and notice when slow phases compound. A speed-setting edit keeps the
existing pattern. For a request for faster travel near the setting ceiling,
the model can instead ease an unconstrained slow phase while respecting
explicit controls. The engine still fits every edit within the saved limits.
See the [timing and pace evaluation](autopilot-timing-pace-2026-12-19.md).

### Prepared decisions (external planners)

With preparation enabled by the planner's capabilities, the next decision
starts when the stretch begins. A ready result waits for the deadline. If
planning takes longer, the current motion continues. A late result starts
a fresh stretch on application. There is no queue of missed changes. The
decision's scheduler facts (session time, speed and phrase ages, recent
speeds, buildup) and the chat ages it reads are projected to the deadline:
without an interruption, they are what will be true when it applies.

Chat activity, settings changes and Stop discard a prepared decision. Once
chat finishes, Autopilot prepares again with the person's words, and a chat
turn that leaves the motion unchanged still brings the decision forward to now
in the continuous modes. Pause shifts the deadline and keeps the prepared
choice. Spoken check-ins are never prepared. Planners without preparation
keep the just-in-time lead.
While a prepared decision waits, the Chat sidebar keeps counting down to the
deadline and marks the motion ready. Traces record `prepared=<seconds>` on
each prepared decision.

The status API carries `status_at`, `motion_change_due_at`, and
`speech_due_at` as RFC3339 timestamps, with the former remaining-millisecond
fields retained for compatibility. The Chat sidebar subtracts the backend
observation time once, advances the display at 250 ms resolution, and replaces
that local anchor on every ordinary two-second state poll. This is presentation
only: the scheduler still fires solely from its backend `time.Time` deadline.
Pause freezes the displayed remainder, including when its SSE state arrives
before a fresh status poll; resume continues from the reconciled backend value.

### Autonomous target variation

The model still decides whether a motion turn changes anything. `action:none`
remains a first-class hold and never retargets the engine. When the model does
request a pattern change, the turn-specific catalog temporarily omits recently
played patterns whenever at least four other enabled choices remain. The
omission is a strict allow-list for that autonomous turn, not a hidden library
toggle: interactive chat always receives the complete enabled catalog, and the
model can keep the current pattern while changing only pace by omitting
`pattern_id` and using `speed_percent`.

A pattern outside the turn-specific catalog receives the normal single repair
attempt only on interactive chat. Autonomous motion skips that repair and lets
the established planner fallback supply a bounded semantic target immediately:
live testing found a 26B model copied the unavailable current ID into both its
first answer and repair, doubling latency without recovering. Model-visible
status therefore also describes an omitted current pattern without repeating
its unavailable ID. This avoids silently accepting a latched output while
preserving model ownership of the hold/change decision.

Area focus is not backend-randomized. Every motion turn names the three areas
that differ from the live area and highlights one context-derived suggestion to
avoid presenting a small model with three equally weighted optional choices.
The suggestion varies with the segment and current pattern but authorizes
nothing: the model may use it when it fits or omit `area` to deliberately
preserve the live focus. This makes spatial contrast explicit without forcing a
focus change or overriding conversation context.

### Intra-segment sway

Longer cadence windows created a second problem the first pass did not solve.
The pre-existing midpoint drift fired one speed step at exactly `duration/2` and
only when a segment carried `DriftToSpeedPercent`, which **only the Freestyle
planner sets** — so Autopilot's model-chosen segments never had intra-segment
variation at all, before or after the cadence work. Routing Autopilot to its own
scheduler then left `driftAt`/`driftDone` write-only, and a Steady target could
hold perfectly constant for two minutes.

Sway replaces it with a sampled schedule of **speed-only** waypoints across the
segment interior:

- Speed only, inside the current pattern and area, so a waypoint can never be a
  semantic change in disguise and does not disturb the recognizable feel that
  longer segments exist to establish.
- Offsets are sampled inside evenly divided slots rather than fixed at the
  midpoint, so the texture is not metronomic. Two consecutive schedules for the
  same segment length differ, while consecutive waypoints remain at least six
  seconds apart.
- Count is earned by segment length (one per 8s after a 16s floor, hard cap 6),
  then scaled by the model's variability category. Edge guards, six-second
  spacing, and a one-second jitter reserve can lower that count when a short
  segment cannot fit genuinely sampled timing. This **self-balances against the
  change level**: a 10s level-6 segment has no room and gets none because it
  is already changing constantly, while a 120s Steady segment earns the most
  because it is the one at risk of feeling static.
- Amplitude is a share of the user's own speed band (14% normal, 26% restless),
  and every waypoint is clamped inside it. Sway widens nothing.
- A waypoint equal to the current speed is dropped, because that is exactly the
  no-op retarget this work removed from the hold path.
- Waypoints pop on read, not on success. Retrying a failing adjustment would let
  one bad waypoint starve the speech clock queued behind it.
- Every schedule carries the segment generation that created it. Chat handoffs,
  settings changes, Stop, and other generation changes discard stale waypoints
  so texture sampled for one target cannot modify its replacement.
- Pause shifts waypoint, session-buildup, and speed-history clocks with the segment
  deadline. Resume continues the remaining schedule instead of firing a burst
  of overdue adjustments or counting paused time as motion progress.

**Measured combined retarget rate** (one boundary plus earned waypoints; the
pre-change loop produced roughly 4-9/min):

| Legacy-equivalent level | Segment | settled | normal | restless |
| --- | --- | --- | --- | --- |
| 6 (Dynamic) | 10s | 6.0 | 6.0 | 6.0 |
| 6 (Dynamic) | 35s | 1.7 | 5.1 | 6.9 |
| 4 (Natural) | 20s | 3.0 | 6.0 | 6.0 |
| 4 (Natural) | 60s | 1.0 | 4.0 | 7.0 |
| 3 (Steady) | 45s | 1.3 | 5.3 | 8.0 |
| 3 (Steady) | 120s | 0.5 | 2.0 | 3.5 |

Worst case is 8.0/min, under the churn this work removed, and the texture lands
where it was missing: a two-minute Steady target went from 0.5 changes/min to
3.5. `TestCombinedRetargetRateStaysUnderThePreChangeChurn` prints this table and
fails if any cell exceeds 9.

### Variability

`variability` is a second model axis beside `next`, and the two are independent:
a long stretch can still breathe, and a short one can stay flat.

| Category | Effect |
| --- | --- |
| `settled` | No waypoints. The target holds flat until the next boundary. |
| `normal` | About half the earned allowance, 14% amplitude. |
| `restless` | The full allowance, 26% amplitude. |

It is a category rather than a number for the same reason `next` is: a local
model emits a category reliably, and backend sampling guarantees variety even
when the model answers `normal` every turn. Motion turns require this field.
That keeps a deliberate model hold from acquiring backend-invented sway merely
because the field was omitted; a missing or unknown category gets the normal
one-shot repair path, then the explicit planner fallback if repair fails. A
spoken check-in also requires the field when its saved authority admits a target
motion. Chat-only speech omits both motion and variability, so speech cannot
silently acquire a backend-selected texture either.

### Session tracking

An independent switch, on by default, that lets the model see elapsed session
time, how long the current speed has held, whether speed has been rising or
easing, and accumulated motion sameness. The latter is expressed as the age of
the current semantic phrase, how many reconsiderations preserved it, and the
current consecutive hold count. Phrase identity includes spatial geometry,
range envelope, texture, and section structure while excluding pace and the
scheduler horizon; a small speed nudge therefore cannot disguise a repeated
shape as a new phrase.

These values are **inert read-only observations**. They are backend-computed,
included with decision traces, and authorize nothing. There is no maximum hold
duration and no deterministic "change now" threshold: the model remains free
to hold at every age, while finally having enough context to recognize when a
series of individually reasonable holds has accumulated into prolonged
repetition. Off omits all of the facts from the prompt rather than sending
zeros, because a model cannot reason from a number that means "unknown".

Creative's strict autonomous JSON contract lists the same phrase fields as the
semantic parser, including span envelopes and multi-section phrases. Variable
span profiles require an inner span of at least 20 and strictly below the
effective widest span. The prompt provides the usable range for the current
target, and validation returns the complete invariant to the one-shot repair
path so a narrow current span can be widened in the same update instead of
producing repeated malformed plans.

The model also receives a compact summary measured from the final compiled
curve: commanded position band, mean travel, peak carriage velocity, mean
stroke length, and the least-varied 12-second stroke CV/range. Hidden motion
turns are not chat history, so the manager also retains the four most recent
compiled position bands and labels them as observations rather than targets.
That bounded memory lets the model recognize a repeated midpoint band or one
range character dominating without a deterministic alternation schedule.
Phrase freshness uses one normalized perceptual distance over compiled position
bounds, stroke metrics, profile, and topology. Speed is intentionally excluded
because pace age is tracked separately. Cosmetic scalar edits remain continuity;
a materially different felt curve resets phrase age. The exact values are
recorded beside the decision's session facts in diagnostics.

When the ongoing direction calls for several distinct or evolving sequences,
the autonomous contract identifies `sections` as the matching 2–4-idea macro
vocabulary. One geometry still means one coherent idea, and a section array is
not required for an ordinary adjustment or hold. A semantically new textured
single phrase receives a fresh deterministic bounded seed; speed-only,
horizon-only, and semantic no-op updates preserve the current seed and plan.

### Session buildup

A separate switch, **off by default**, that renders a visible fill bar and tells
the model to aim higher within the allowed speed range as it fills.

The reason this is not the hidden-escalation pattern
[goals-and-guardrails.md](goals-and-guardrails.md) rules out comes down to four
properties, all load bearing:

- **Visible.** The value is rendered in the Autopilot card, so nothing about the
  progression is hidden from the person it is happening to.
- **User-armed.** Off is the default, and off removes the buildup from the prompt
  entirely — the same discipline the capability gates use.
- **Bounded.** A percentage with a full mark, not a counter that grows.
- **Backend-owned.** Active elapsed time is the only automatic input to the bar.
  The model sees the percentage and may react to it, but its response cannot
  advance, ease, or write the clock.

The buildup positions intent *inside* the user's existing speed band. It never
widens the band, the focus range, or any capability gate.

Advanced Layered conversation planning for linear motion compares the last
two available consecutive estimates when the latest setting still matches.
A change of up to one point reads as level. A trend expires after a minute.
The low-pace duration stops at a missing estimate. For 20 seconds after chat
applied a requested increase, the prompt calls that pace the new ground: let it
land, then play around it. A dip that climbs back is welcome and a slow drift
down is not. Length, region and sequence stay the planner's to develop. While
such a request is recent, the prompt also says which stroke lengths hold the
pace, from the compiler's own estimate. These cues neither schedule a check nor
rewrite a target.

At full buildup the model is asked to consider sustained mean travel and
unrequested slowdowns across directions, groups and layers. Current holds,
easing, chosen contrast, shape and speed constraints have priority. Strong does
not mean uniform: one light accent keeps over 90% of the travel, and a short dip
that comes back as strong is fine. An earlier version of this advice led both
hosted models to one identical, accent-free score. See the
[natural motion review](natural-motion-review-2026-12-26.md).

The configured duration is authoritative: absent pause or explicit user
placement, a 30-minute buildup reaches 50% after 15 active minutes and 100% after
30. Autopilot pause freezes the clock. The user can place or reset it; either
operation re-anchors elapsed progress at that value. Duration accepts any
positive whole number of minutes; there is no product-level maximum, only an
implementation guard against overflowing Go's duration type. Placement is
refused with a 409 while no Autopilot session exists — `Start` clears buildup for
a fresh run, so accepting a placement beforehand would store a value discarded a
moment later. Buildup requires session tracking; the settings validator rejects
the combination rather than letting the document express a state the runtime
would silently ignore.

The active-time regression also covers the reported 20-minute setting: it
advances exactly one percentage point per 12 active seconds, reads 30% after six
active minutes, remains 30% through five simulated paused minutes, and reaches
60% only after another six active minutes.

In the Chat control:
- **How often it changes** is an explicit numbered 1–8 scale.
- **Spoken check-ins** is a four-way choice: Off, Quiet, Natural or Talkative.
  An older Custom choice shows until it is changed.
- **Session buildup** and its duration are primary controls.

Only speech-motion authority remains under Advanced. Session facts always
reach the planner (ADR 0072).

## Scheduling

Motion is the higher-priority clock. The manager starts the first target
immediately, then plans the next target shortly before its due time using the
last measured decision latency, or, for an external planner with
[prepared decisions](#prepared-decisions-external-planners), as soon as the
stretch is armed. Planning runs while the current pattern keeps
playing. A result is applied only if its mode generation is still current.

Speech is checked after due motion work. If TTS is already queued or active,
the check-in is postponed without calling the model. Publishing a line and
queueing its audio remain lockstep operations through the canonical chat and
voice paths. A speech-authorized target is applied only after that line has been
committed to canonical Chat, so a persistence failure cannot leave an
unexplained device change. Browser playback reports completion to the backend
so the next speech interval begins from what the user actually heard, not from
inference completion.

**The acknowledgement fires on any terminal outcome, not only on success.** The
first implementation acknowledged only after audio played, so failed synthesis or
blocked autoplay skipped it and the backend waited out its full two-minute
fallback — silently turning a Talkative 15-60s cadence into one line every two
minutes with nothing on screen to explain it. Autoplay blocking is the common
trigger: Chrome rejects `play()` without a prior user gesture. Whether the audio
was heard or not, the turn is over and the clock should restart. A worker-side
cancellation is excluded, because the backend cancels and reschedules that case
itself, and `/played` now accepts `done` or `failed` but still refuses
`canceled`. The bounded fallback covers a genuinely lost HTTP call, which is what
it was always meant to be for.

Pause freezes both cadence clocks, intra-segment waypoints, session progress,
and speed-history time. The mode manager latches user pause intent before the
transport Stop round-trip, covering the interval where the engine is no longer
running but has not yet published `paused=true`; recovery cannot mistake that
gap for a transport failure and restart motion. A successful Resume releases
the latch and preserves the remaining schedule. Emergency Stop cancels both
clocks, in-flight model work, pending speech, and playback exactly as it does
today.

## Model contracts

Motion planning and spoken check-ins use separate strict JSON contracts and
separate prompts.

Motion:

```json
{"motion":{"action":"target","pattern_id":"p-...","speed_percent":35},"next":"normal","variability":"restless"}
```

`motion` may be omitted or use `{"action":"none"}` for a hold. No reply is
requested or accepted.

Speech:

```json
{"reply":"...","next":"later"}
```

Depending on the saved speech authority, `motion` is either unavailable,
restricted to speed/area changes, or fully available. The existing semantic
motion parser, enabled-pattern lookup, and settings clamps still validate any
motion field. When speech includes target motion, it must also include
`"variability":"settled"|"normal"|"restless"`; variability is omitted when
speech does not change motion.

## Diagnostics and acceptance

Mode status exposes independent motion and speech due times, whether a motion
choice is planned, and whether speech is waiting for playback. Motion trace rows
record the model timing category, sampled dwell, decision latency, semantic
change, fallback, and scheduler-only hold. Speech traces record the timing
category plus backlog, publication, playback, and fallback transitions.

Acceptance requires:

- a hold produces zero engine retargets;
- speech and motion ranges can be changed independently;
- user chat discards a stale plan and postpones autonomous speech;
- TTS backlog produces no additional line or request;
- playback completion starts the next speech interval;
- failed synthesis and blocked autoplay also start the next interval, and a
  worker-side cancellation does not;
- a missing playback acknowledgement eventually uses the bounded fallback
  (covered by `TestSpeechPlaybackFallbackRecoversALostAcknowledgement`, which the
  first pass left untested);
- sway never leaves the user speed band and never plans a no-op waypoint;
- session buildup never widens a limit, and a disabled switch keeps its section
  out of the prompt entirely;
- pause preserves remaining time and Stop leaves no autonomous goroutine or
  voice request alive; and
- frontend controls render backend snapshots and remain locked while offline or
  read-only;
- the transport-free `TestLiveAutopilotCreativeHighRateAutonomy` scorecard uses
  the production prompt, mapper, compiler, and retained phrase baseline, and
  requires both a materially different felt curve and changed range character
  over a short max-rate run without prescribing a turn on which either occurs;
- `TestLiveAutopilotCreativeCompiledPhrase` still honors an explicit hold after
  a long max-rate phrase; and
- `TestLiveAutopilotSpeechNovelty` exercises the recent-line summary and rejects
  repeated lines or monotonous sentence openings without prescribing persona
  prose.
