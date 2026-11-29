# LLM Motion Control Modes

This document defines how the local LLM can drive the device, how users choose
that control surface, what the engine can do that the model still cannot reach,
and the remaining ideas for widening LLM control. The user-facing **Creative**
mode is the default and uses the internal Dynamic contract; Pattern Library and
Off remain explicit persisted alternatives. Real-device comparison remains an
open acceptance boundary rather than an excuse to hide that default status.

It is grounded in two things: MagicHandy's current code
(`internal/chat/contract.go`, `internal/motion/target.go`) and the reference
app's own hard-won motion-control notes
(`StrokeGPT-ReVibed/docs/motion_control_modes.md` and `ROADMAP.md` items #3,
#12, #15, #16). Where the reference app already reasoned about a direction, we
cite it rather than re-derive it.

## The one invariant every idea must keep

Every LLM control path — present or proposed — routes through the shared
sampler/sanitizer and the transport boundary, and the model never sees
transport details. This is [ADR 0006](decisions/0006-drop-legacy-motion.md)
(one motion backend, one neutral frame) and
[ADR 0002](decisions/0002-motion-transport-contract.md) (semantic intent vs
physical transport), and it matches the reference app's explicit guardrail:

> Avoid designing new LLM modes that directly expose transport details like HSP
> replacement, HDSP position frames, morph duration, or phase offsets. Those
> should remain backend implementation details with tests and trace fields.
> — `StrokeGPT-ReVibed/docs/motion_control_modes.md`

So the model emits **semantic intent** (bounded geometry or an opaque pattern
handle plus speed). Deterministic code compiles that into motion and clamps it
to the user's speed/stroke/limit envelope. Speed and stroke limits stay
engine/transport caps, never prompt-only behavior. Emergency Stop stays
independent of every generation, upload, and playback latency.

A DG-LAB Coyote follows the same frame through its conversion profile
([ADR 0044](decisions/0044-coyote-estim-output.md)). The model has no Coyote
control: channel strength and ceilings belong to the user alone. Since
[ADR 0063](decisions/0063-perceptible-following-and-coyote-facts.md) every
capability level is told the facts when a Coyote plays: it follows the
movement, only the user changes or silences it (device panel, **Zero both**),
how movement shapes its pulses, and whether it is connected and can be felt.
No strength numbers are sent and the schema gains nothing. A stimulation
vocabulary (rhythm, texture, envelope, channel relationship) is a recorded
follow-up that needs its own ADR.

An Intiface vibrator differs ([ADR 0061](decisions/0061-model-controlled-vibration-level.md)):
with model control on, Simple (Layered) and Intermediate models set one
`vibration_level` (percent of the user's Max) and Advanced models an envelope
in percent of Max. Max, model control, playback participation and lifting a
Stop pause belong to the user.

Advanced (no reasoning) models
([ADR 0065](decisions/0065-advanced-no-reasoning-and-openrouter-limits.md))
emit the Advanced contract. In interactive Layered and Creative v2 chat they
also write a required private `basis` string before `edits`. The parser removes
it before validation. It is never reply text, speech, memory or a motion
command, and it grants no authority.

The Autoblow Ultra counts as a linear stroker.

A VacuGlide counts as a pace-only stroker
([ADR 0069](decisions/0069-autoblow-cloud-devices.md)): it makes its own
strokes. Beside a Handy or an Ultra it follows their pace. When it is the only
stroker, chat and Autopilot use the tempo contract
([ADR 0071](decisions/0071-vacuglide-native-tempo.md)):

- **Shapes.**
  - Simple: steady, pause and routines.
  - Intermediate: adds ramp, wave and pulse.
  - Advanced: adds sequences.
- **Air.** Air steps (−2..2) are offered only when the person allowed them,
  within three per session.
- **Stop.** A reply can still stop the session.

The Handy-only prompt keeps its bytes.

Replies and motion descriptions still assume a linear stroker, which is
untrue when only the Coyote or a vibrator plays. The
[device-aware model responses plan](device-aware-prompts-plan-2026-10-15.md)
sets out per-configuration prompt changes and their tests as later work.

## What the LLM can emit today

`internal/chat/contract.go` accepts exactly one `AssistantResponse`: required
user-facing `reply`, optional semantic `motion`, and optional `new_mood` for
interactive non-utility chat. `new_mood` is a strict 17-value reply-register
enum. It is persisted as session diagnostics and shown as backend-reported Chat
state, but it has no representation in `MotionCommand`, `MotionContext`,
`MotionTarget`, or transport dispatch.

One persisted mode selects one model-facing vocabulary. Dynamic and Pattern
Library fields are never advertised together:

| Mode | Model surface | Runtime behavior |
| --- | --- | --- |
| **Dynamic** | speed plus one center/span or ordered-anchor route, or 2–4 complete semantic sections; optional stroke-length envelopes, slow center/rhythm variation, and a decision horizon | compiles one ephemeral C2 loop through the shared motion engine; no pattern catalog enters the prompt |
| **Pattern Library** | enabled opaque `pattern_id`, speed, and optional named area focus | resolves an authored library shape through the shared motion engine |
| **Off** | reply text and optional mood only | rejects model motion while every user Stop path remains available |

The Chat Controls sidebar exposes all three modes beside Autopilot. Settings >
Model exposes the same list with the Pattern-only area-focus and
experimental-content gates. The permanent navigation rail remains a list of
destinations. The scoped mode endpoint persists immediately and requires
controller ownership. Changing mode cancels Autopilot planning so an in-flight
decision from the old vocabulary cannot land late; it does not stop
already-running engine motion. Dispatch rechecks the saved mode before applying
a result. `stop` is exempt from that rejection and remains unconditional even
after switching to Off.

`MotionCommand`, the only model-authored motion union the parser accepts:

| Field | Values | Meaning |
| --- | --- | --- |
| `action` | `none` / `start` / `target` / `update` / `stop` | Pattern Library uses `target`; Dynamic uses `update`; both start and stop only through the engine |
| `speed_percent` | 1–100 | semantic playback speed, clamped again by the user's limits |
| `pattern_id` | an opaque **enabled** catalog handle | Pattern Library only: resolve one enabled authored shape |
| `area` | `tip` / `shaft` / `base` / `full` | Pattern Library only: select a named stroke zone; `full` clears focus |
| `center_percent` | 0–100 | Dynamic only: midpoint of the requested loop |
| `span_percent` | 20–100 | Dynamic only: total travel around the midpoint; the floor avoids stall-prone micro-motion |
| `span_min_percent` | 20–outer span | Dynamic only: lower bound for stroke length inside an explicit envelope |
| `span_profile` | `steady` / `breathe` / `wander` / `contrast` | Dynamic only: fixed length, slow swell, organic correlated movement, or irregular tight/medium/broad grouping |
| `anchors` | 2–6 of `base`, `lower`, `middle`, `upper`, `tip` | Dynamic only: ordered semantic route; consecutive duplicates and routes narrower than 20% are rejected |
| `variation_percent` | 0–100 | Dynamic only: bounded deterministic center/rhythm texture, independent of an explicit span profile and never high-frequency noise |
| `segment_seconds` | 4–120 | Dynamic only: model decision horizon, not a stop timer |
| `sections` | 2–4 complete section objects | Dynamic only: replace the single top-level geometry/texture with several movement ideas; each section has one geometry, optional envelope/variation, and `cycles` 2–12 |

Validation enforces the mode-specific combinations. A Dynamic start requires
speed and either center plus span, anchors, or complete sections. Sections are
mutually exclusive with top-level geometry/texture; speed and the decision
horizon remain phrase-wide. A Dynamic update may omit fields
to preserve their live values but must change at least one value. A Pattern
Library start or target cannot include Dynamic fields. `none` and `stop` carry
no target fields in either mode. The decoder still accepts the retired
`intensity` alias from old saved responses, immediately normalizes it to
`speed_percent`, and never advertises it to a model. When both fields are
present, `speed_percent` wins. If a Dynamic response supplies a valid ordered
anchor route and also copies center/span window fields, anchors win and the
window fields are discarded before validation. This is a bounded,
information-preserving normalization: every anchor still passes the same name,
count, duplicate, and minimum-span checks. A stopped engine accepts only `start`; neither
`target` nor `update` starts motion as a side effect. A running Pattern Library
shape change may omit pace, and a Dynamic update may omit any unchanged field.
Disabled or unknown pattern ids are rejected. Dynamic never reads pattern
storage or receives catalog names.

A complete `start` object emitted while Creative is already running is
unambiguously normalized to `update`; this preserves its semantic fields and
keeps playback on the retarget path instead of spending the one repair turn on
an action-word redundancy. The reverse is not inferred: a stopped `update`
cannot start hardware. Pace-only interactive updates discard copied geometry,
texture, section, and horizon fields before dispatch, while position-only
updates discard copied pace/texture fields. An explicit pace request must
actually move speed in the requested direction, and an unsatisfied position
report must change geometry before reply text may claim success.

Pattern choices describe shape and relative rhythm only. The prompt strips
storage/status tags (`experimental`, `curated`, `imported`) and never exposes
persisted IDs whose historical names imply a pace. The engine independently
normalizes each loop's total travel to the requested speed, subject to the
configured maximum and curve-specific acceleration/reversal safety floors.

After parsing, deterministic current-turn authorization strips `start` or a
Pattern Library `target` unless the current user message contains a positive,
action-specific motion request in one of the supported prompt languages.
Dynamic `update` deliberately has broader admission while Dynamic motion is
already running: any non-empty current turn may carry the model's choice to
update or not update. A scoped negative qualifier preserves only the named
semantic axis; an unscoped refusal remains inert. This keeps semantic taste and
non-deterministic action/no-action ownership with the model instead of
reconstructing the legacy phrase ruleset. Dynamic `start` still requires
explicit current-turn authority.
An unauthorized command returns as inert reply text before semantic repair, so
fallback cannot recreate it. Autopilot is the sole exception to the user-turn
matcher: its decision message is generated inside the mode manager and carries
that existing autonomous-mode authority, while still passing capability,
semantic, enabled-pattern, mode-lifecycle, engine, and transport gates.
Authorization never widens capabilities: an allowed command still passes every
existing combination, state, speed-band, engine, and transport check. `stop`
remains unconditionally safe, and conservative exact Chat Stop phrases bypass
the model in every built-in prompt language.

A standalone embodied partner-action request such as `fuck me`, `suck me`,
`kiss it`, `stroke me`, or `ride me` can grant current-turn permission for a
`start` from stopped or a `target` from running even when it does not mention
the device. That permission is not a
deterministic instruction to move: the model decides from the current wording
and conversation whether to return `start` or no motion. The backend never
synthesizes an omitted start. Ordinary chat retains stochastic model sampling
(`temperature=0.3`, `top_p=0.95`), so repeated equivalent turns can produce
different model-owned action/no-action choices; there is no backend coin flip
or phrase-to-action ruleset. The matcher's only role is to prevent an otherwise
valid model command from exceeding the user's current-turn authority; negated
requests, quoted wording, definitions, stories, and conversational expletives
such as `well, fuck me` remain inert. A model-selected semantic start still
passes normal engine admission, target normalization, configured speed/range
limits, Stop epochs, and the selected transport; it is not a private motion
path.

Each interactive turn also receives one authoritative runtime snapshot:
stopped/running/paused state, current speed, and the persisted speed envelope
split into low/middle/high bands. Pattern Library adds the active pattern/area
and up to four recent chat-selected opaque handles. Dynamic instead adds the
live center, outer span, span floor/profile, ordered anchors, center/rhythm
variation, decision horizon, and the current section count. This state
is prompt data, not a second frontend motion model. It is derived from the
engine snapshot and bounded trace ring, so it is runtime-only and requires no
database migration.

Opted-in interactive non-utility chat receives a separate backend-owned conversation
snapshot: bounded persona/anatomy settings, the effective session mood, and the
latest three canonical assistant lines (one line and 180 Unicode characters
each). User-authored profile values and prior replies are JSON-quoted as data.
This snapshot never enters the user message or semantic motion validator. Mood
is stored in the existing `diagnostics_json`, so it also needs no schema
migration. The broader 12-message history is likewise rebuilt from the selected
server-side session rather than trusted from the request. Utility prompts remain
profile-free, do not update mood, and suppress its readout; Autopilot motion
decisions deliberately exclude profile context so quoted persona data cannot
steer an autonomous motion decision.

Continuity and variation are separate intents. In Pattern Library mode,
ordinary conversation, "continue", and steady/hold requests preserve motion;
pacing-only requests preserve content and area. In Dynamic mode, omitted fields
preserve live geometry and a valid `none` remains authoritative even for a
variation request. The backend does not force a random change merely to differ.

Semantic no-op targets receive one repair pass. If the model repeats a no-op,
deterministic recovery drops the motion command and preserves the valid reply;
it does not synthesize a pattern change. Authorization, capability gates,
enabled-content checks, configured limits, and the shared motion engine remain
deterministic. Content-selection taste and conversational variation stay with
the model instead of a second hard-coded motion policy.

Chat Autopilot reuses the selected contract at bounded decision boundaries. In
Pattern Library mode it may curate an enabled pattern/speed or hold. In Dynamic
mode its autonomous `update` supplies initial geometry or changes the live
geometry, and `segment_seconds` is clamped to the user's Autopilot motion-cadence
range. The user-facing Motion change rate control is a numbered 1–8 scale
spanning 90–240 seconds down to a tighter 8–16 seconds; levels 1–7 retain their
previous windows and level 4 preserves the former Natural 20–60 second default.
Dynamic provider failure holds the
current Dynamic target or waits for a model decision; it never falls back to a
deterministic library pattern. The same rule applies when a valid initial model
decision chooses to hold before any Dynamic target exists: Autopilot remains
waiting and asks again instead of substituting a catalog pattern. An accepted
interactive chat target temporarily suspends decision dispatch and then becomes
Autopilot's current segment. A
generation token prevents late adoption after Stop or a mode change. This is
orchestration of the shared engine, not a second motion loop.

Autopilot composes its dedicated motion or speech decision message instead of
reusing interactive Chat's state instructions. The latter require `start` from
a stopped engine, while autonomous startup deliberately uses `update` to supply
the scheduler's first Dynamic target. Keeping both blocks would create a
contradictory prompt and make a hold disproportionately likely.

## What the engine already supports that the model cannot reach

`internal/motion/target.go` — `MotionTarget`, the app-level semantic intent the
engine actually consumes — is richer than the chat contract that feeds it:

| Engine field | Capability | Reachable from chat today? |
| --- | --- | --- |
| `PatternID` | repeatable pattern | **yes** |
| `SpeedPercent` | speed within limits | **yes** |
| `AreaFocus{MinPercent,MaxPercent}` | constrain sampling to a **stroke region** | **yes**, through named zones |
| `Dynamic` | ephemeral center/span or named-anchor loop with slow variation | **yes**, in Dynamic mode |
| `SoftAnchor{PositionPercent,WeightPercent}` | gently bias motion toward a point | **no** |
| `ProgramID` | play a finite **program/funscript** | **no** |

Soft anchors and program playback already exist in the engine and its tests but
remain outside the model contract. The near-term ideas below are mostly about
*safely exposing existing engine capability through a versioned contract*, not
about building new motion.

## Capability gates and live-provider evidence

The Edge button requests a hold through the shared engine. Any model assigned
to **Advanced (with reasoning)** can use a same-chat button observation and
human feedback when it plans the next automatic moving hold. The selected
planner's conversation-sharing policy governs access. An Advanced conversation
model can describe the last button press and whether its planner can use the
feedback. While live chat owns motion, the Advanced conversation role can
enter a moving or still hold, read its current and previous paces, adjust the
moving hold, stay until manual Return, resume a paused layer, return to the
previous motion, replace the hold with explicitly requested movement, or
Stop. It can also save or clear a one-use note when the selected planner
accepts conversation feedback. A future-only instruction leaves current
playback alone. Shortcut preferences are edited in setup and Settings.
The default model authority is message-only. An opt-in in Settings → General
also lets the Advanced-with-reasoning Autopilot motion planner invoke Edge
now or Pause on an already running eligible plan. Reversible Pause retains
its resume destination.
[Edge feedback and model routing](decisions/0076-edge-feedback-in-the-planning-role.md)

The sidebar and Settings > Model expose the persisted Dynamic / Pattern Library
/ Off mode list. Pattern mode additionally exposes area focus and experimental
patterns. Disabled methods are absent from the prompt and stripped from model
noise before dispatch. The setting lives in the existing versioned settings
JSON document in SQLite; an older document without the field adopts Creative,
except an existing chat-only capability maps to Off. Explicit saved Pattern
Library or Off choices remain unchanged. No
schema/table migration is needed.

The 2026-07-20 live matrix exercised the final service against both supported
provider paths with a 20–40% test envelope and no transport dispatch:

- managed `llama.cpp b9966` CUDA with the installed Gemma 4 11.9B Q4_0 model:
  13/13 first-pass valid turns; start 23%, relative increase 33%, pattern
  targets 30%; hold, area clear, and chat-only behavior were correct; five
  repeated variation requests selected five distinct patterns before an older
  choice became eligible
- Ollama with Granite 4.1 3B Q4_K_M as a deliberately weaker small-model case:
  all scenarios completed within the contract, with repair used where needed;
  the same five-turn variation sequence avoided immediate reuse and every speed
  stayed at or below 40%

This closes the Pattern Library interactive provider/prompt evidence. A
2026-08-20 managed llama.cpp/Gemma Dynamic matrix then passed 9/9 interactive
scenarios without repair or transport dispatch. A follow-up regression run on
the reported Utility exchange produced four valid holds across four identical
turns, preserving the active target with no capability disclaimer, and a
separate no-current-target Autopilot turn produced a complete initial Dynamic
update. The final output guard now keeps reply wording consistent with the
selected motion action rather than attempting to enumerate conversational edge
cases.
The 2026-08-20 range-envelope follow-up added 16 repeated first-response cases
on the installed managed 12B Gemma model, then reran the broader nine-case
Creative matrix. All 25 passed without repair, fallback, an engine, or a
transport. Dynamic now has managed-provider, parser, prompt-isolation,
shared-engine, adaptive phase/velocity retarget, Autopilot, trace, and frontend
coverage. A matched real-device feel comparison remains open.

The latest-conversation follow-up reproduced three failed position corrections:
tip and full-length wording could receive reply-only output or geometry that did
not cover the claimed region, and terse "still not" feedback lost the preceding
axis during validation. Dynamic now validates claims against the effective
running window, carries the preceding user position request into an elliptical
correction, and scopes a position-only update to geometry. Unsolicited pace,
span texture, variation, and horizon fields are discarded as unauthorized
model noise. The exact sequence passed 9/9 repeated managed-model decisions;
this is semantic validation, not deterministic phrase-to-motion planning.

The 2026-08-22 follow-up added a compact multi-section phrase instead of
exposing arrays of timed points. Two to four model-selected sections compile to
one loop-closed C2 curve with at least 60 seconds of maximum-reference travel.
Successive section occurrences receive deterministic micro-timing variation,
and an explicit replacement advances one bounded seed from the authoritative
current target. Speed-only updates preserve the phrase; a scalar correction
returns to the currently effective section. The locally installed Ollama model
passed a focused four-case start/replace/pace/correction matrix without an
engine or transport. This is focused evidence only; a broader supported-
provider and real-device comparison remains open.

The alpha.29 follow-up diagnosed the installed max-rate session rather than
adding a deterministic change timer. Level 8 was correctly reconsidering about
every 12 seconds, but six consecutive model-authored holds preserved one phrase
for roughly 92 seconds. The model could see session age and speed age, not the
age of the effective motion phrase, how many times it had reconsidered that
phrase, or its consecutive hold count. It also could not see the current
decision horizon, and the autonomous Dynamic contract omitted already accepted
span-envelope and section fields.

Autopilot now supplies those observations and records their exact values in the
trace. Phrase identity excludes pace, horizon, and backend novelty seeds, so a
speed-only update cannot pretend the physical idea is new. The prompt explains
that a higher Motion change rate welcomes more frequent meaningful differences
but remains a preference, never a deadline or requirement to change. The active
Gemma llama.cpp model still chose hold in 3/3 short-age initial probes, then
chose valid updates in 3/3 otherwise identical long-age/six-hold probes. A
12-decision transport-free run produced one hold, 11 semantic phrase changes,
11 variable range envelopes, four decision horizons, and no repair or fallback.
Sections remained optional and were not forced. This evidence supports making
Creative the default while leaving the matched physical-feel comparison open.

The alpha.30 output-fidelity follow-up replaces schema-field freshness with a
summary of the actual compiled curve. Autopilot now sees rounded commanded mean
travel, peak carriage velocity, mean stroke length, and the least-varied
12-second stroke CV/range. The scheduler compares accumulated changes against a
retained perceptual baseline, excluding pace because speed age is already a
separate fact. A renamed JSON field or tiny scalar nudge therefore cannot make a
repeated felt phrase look new.

The autonomous prompt uses one general phrase distinction: one geometry is one
coherent movement idea, while an ongoing request for several distinct or
evolving sequences uses the existing 2–4 `sections` vocabulary. It does not
require a section or change at an elapsed threshold. Against the installed
Gemma llama.cpp model, three repeated five-decision runs produced 15 valid
three-section responses. Every response was mapped and compiled through the
shared motion planner; least-varied local windows measured 9.5–26.4% stroke CV
and 15.9–57.1 points of length range. The same max-rate context at a simulated
180-second phrase age returned `action:none` when recent conversation asked to
keep motion exactly unchanged. No eval created an engine or transport.

## Ideas, ranked by leverage-to-risk

Each idea notes whether it **restores** reference-app parity or is **net-new**,
its main dependency, and an honest disposition. Ordering is a suggestion, not a
commitment.

### A. Stroke-region focus (parity; low risk) — **shipped 2026-07-20**

Implemented: the chat contract accepts `"area":"tip"|"shaft"|"base"|"full"` on
start/target; named zones localize to bounded windows in deterministic code
(tip 66–100, shaft 33–67, base 0–34; `full` clears). Focus persists through
ordinary chat and pacing-only adjustments. Broad variation may change or clear
it; a named focus is temporary unless the user explicitly asks to stay. A
focused loop contracts its cycle with the narrowed travel so it does not also
become physically slow, bounded by the source pattern's authored acceleration
budget. Region changes ride the engine's normal retarget path, and Autopilot
decisions carry the same field. Gated by the **Model motion control** checkbox
list in Settings > Model
(`llm.motion_capabilities`: motion / patterns / area focus / experimental
patterns) — disabled methods are never described to the model and are stripped
if emitted, without failing the turn. Live-verified against a local Ollama 3B:
`{"action":"target","area":"tip","speed_percent":25}` for "focus on the tip,
keep it gentle".

Revised 2026-07-24 after a report that area requests were unreliable and too
subtle. Three changes, measured in
[the motion pathway review](motion-pathway-review-2026-07-20.md#follow-up-review---2026-07-24):

- A zone request is authorized by a zone name plus a placement word, not by the
  single literal phrase `focus on the tip` behind a directive prefix. That
  branch reaches only `target`; starting motion is unchanged.
- A pattern confined to a zone re-expands its own span to fill it, so a
  narrow-amplitude pattern is not squashed twice.
- Named zones are semantic target state rather than a persistent user setting.
  `full` clears area focus, and requests narrower than the measured 20-point
  minimum are widened automatically.

### B. Program / script selection (parity; low–moderate risk)

Extend curation so the model can pick an enabled **program** (funscript), not
only a pattern — the reference app's historical item #16 `{script_id, intensity}` shape.
The engine already accepts `ProgramID`; the library already separates finite
programs from loops ([pattern-library.md](pattern-library.md)).

- Dependency: expose enabled program ids to the model as data (same
  enabled-only, curation-gated rule as patterns) and add a `program_id` branch
  to the contract with the same `speed_percent` field used by patterns.
- Disposition: good, but respect the reference app's own caution — with a small
  catalog "the LLM keeps picking the same two scripts" becomes the failure
  mode. Worth doing; pair with a note that catalog size gates its value.

### C. Bounded relative deltas (net-new polish; low risk) — **partially shipped**

Map "a little faster", "deeper", "shorter strokes" to bounded *relative*
adjustments of the current target, clamped **once** at the transport boundary.
The reference sweeps flag a real bug here: clamping speed at multiple layers
compounded. Keep it single-clamp and visible.

- Current state: the authoritative snapshot lets the model translate phrases
  such as "a little faster" into a nearby absolute semantic speed while
  preserving content and area. Deterministic speed-band prompt tests and both
  live providers cover that path. Raw model-authored delta fields and
  stroke-depth deltas are still intentionally absent.

### D. Style / mood bias as visible state (parity; low risk) — **partially shipped**

The model already biases Freestyle indirectly; make the **Motion Style**
(gentle/balanced/intense) a visible, model-readable, model-settable field rather
than hidden prompt drift, surfaced in diagnostics. Reference ROADMAP #4 reached
the same conclusion ("steer model behavior without hidden prompt drift").

- Current state: model-reported reply mood is now a strict, visible,
  backend-authoritative per-session state. It is deliberately inert metadata,
  not inferred sentiment and not a motion-style shortcut.
- Remaining disposition: making **Motion Style** model-settable remains a
  separate idea. It must be an explicit semantic field consumed by deterministic
  scoring, never hidden prompt drift or an interpretation of `new_mood`.

### E. Dynamic model-authored motion (reference direction; moderate risk) — **shipped, acceptance open**

Dynamic implements the useful part of the reference app's default non-library
control without copying its private timers, UI state, or transport writes. The
model requests bounded center/span geometry or an ordered route through named
anchors, pace, slow variation, and a 4–120 second decision horizon. The backend
compiles that request into ordinary sampled content and `MotionPlan`; the shared
engine still owns startup, retargeting, limits, transport framing, and Stop.

Interior anchor knots carry a non-zero tangent so they are pass-through points,
not accidental stops. True route endpoints reverse with whole-leg
shape-preserving easing. Variation is deterministic, bounded, and loop-closed,
but its local center, span, and timing texture changes within a few cycles
instead of holding one length across a long carrier phrase; it cannot add
high-frequency shake. Active retarget phase selection scores position, direction, and bounded
velocity mismatch, and the existing C1 handoff remains the only bridge. A
horizon-only update preserves content identity and phase.

The remaining acceptance gate is empirical: compare Dynamic and Pattern Library
on the same local models and real device at capped speed, including slow narrow
motion, route reversals, repeated conversational updates, Autopilot handoffs,
and Stop. Creative is now the default by explicit product choice after iterative
installed-session feedback; that choice does not turn transport-free evaluation
into physical acceptance evidence.

The first transport-free provider gate passed on 2026-08-20 against the
installed verified b9966 CUDA llama.cpp runtime and the installed
Gemma-4-26B-A4B-Abliterated Q3_K_S model. Nine stopped/running cases covered
explicit and ordered starts, chat-only and negated turns, pacing, local focus,
broad variation, continue, and Stop. All final responses passed without repair;
the ordered request resolved to `base` / `middle` / `tip`. No motion engine,
transport, connection key, or device command was present in the harness.

That gate also moved the volatile authoritative motion snapshot behind stable
identity, profile, memory, and voice sections while retaining the final output
guard last. llama.cpp could then retain roughly 74-97% of the prompt prefix on
the measured state changes, re-evaluating 12-559 tokens after the initial turn
instead of as many as about 1,865. In the final run, the first turn produced its
first delta in 1.619 seconds and completed in 2.428 seconds; the eight warm turns
produced first deltas in 109-286 ms and completed in 366 ms-1.161 seconds. GPU
graph warm-up also improved generation throughput during the session, so the
end-to-end reduction is not attributed to prompt order alone. Capped real-device
A/B acceptance remains open.

### F. Chat Autopilot session controls (partially implemented; moderate)

The initial explicit session control now lives on Chat, not Preset Modes. While
enabled, the model curates authored pattern content at segment boundaries from
bounded conversation context; the shared mode manager remains only the backend
execution/lifecycle owner. This placement keeps assistant autonomy with the
conversation and leaves Freestyle as the clearly separate deterministic preset
behavior.

The cadence and speech-authority portion is specified in
[autopilot-cadence.md](autopilot-cadence.md): motion evolution and speech use
independent clocks, model timing is categorical and code-bounded, and a hold is
scheduler-only. The sidebar now provides the visible session-level choice
between curated authored content and Dynamic geometry. Off prevents Autopilot
start. A guarded `mode_action` field is still needed before the model itself may
enter or leave Autopilot, especially from voice transcripts. Model-triggered
mode changes remain off until that explicit opt-in exists.

### G. Soft-anchor waypoints (parity; moderate)

The Dynamic contract now accepts an ordered loop through 2–6 named anchors
(tip/upper/middle/lower/base), and the engine compiles interior anchors as
pass-through knots. This is not the existing weighted `SoftAnchor` field: it is
ephemeral route geometry and cannot be persisted or selected as a preset.

- Remaining disposition: saved, visible weighted-anchor presets are still
  attractive after Dynamic A/B acceptance. Prefer the model selecting an
  inspectable preset over exposing raw `SoftAnchor` weights.

## New ideas not in the reference notes

These are not in the StrokeGPT-ReVibed docs; offered for consideration with the
same skepticism.

- **Suggest-then-confirm previews.** For a large change (new arrangement, new
  program), the model proposes and the UI shows a one-line summary the user
  accepts before it drives the device. Reuses the backend preview sampler the
  library already renders. Turns "the model surprised me" into an approval step
  without adding a stop.
- **Named user presets as first-class model choices.** Let users save an
  arrangement/region/anchor set as a named preset; the model then selects a
  *preset id* the same way it selects a pattern id. Keeps the model's surface
  small and inspectable and lets users curate what it may reach.
- **Typed/spoken control parity.** Whatever contract fields exist must behave
  identically whether the turn arrived by keyboard or by ASR transcript — with
  the reference app's caveat that model-selected *mode changes* from voice stay
  behind their own explicit gate.
- **Trace-visible "what changed."** Every model-driven change (region, pattern,
  program, style, mode, speed) should be legible in diagnostics/trace, so a user
  can always answer "why did it do that?" This is a documentation/observability
  requirement on all of the above, not a feature.
- **Sentiment-paced drift — flagged, not recommended.** Tie speed drift to
  conversational escalation. Tempting, but it is hidden state and easy to
  overfit; the reference app reached the same verdict on fuzzy controllers
  ("likely too noisy without large-scale human input; treat as a research
  spike"). Record it here so it is not re-proposed as a quick win.

## Review-build LLM readiness

Every review build is handed off with a working configured LLM, including
isolated-data builds. A healthy core and a populated model list are not enough:
the selected provider must report the model available and loaded, and that
model must complete a real text generation. On Windows, run:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File `
  scripts/check-review-llm.ps1 -BaseUrl http://127.0.0.1:<review-port>
```

The script reads the exact app's provider/model status and sends one direct
OpenAI-compatible completion to that configured endpoint. It never acquires a
controller lease, enters MagicHandy chat, persists a message, or reaches the
motion engine. For llama.cpp it disables the thinking template so the probe's
small token budget measures visible generation instead of being consumed by
hidden reasoning. For changes to chat, LLM motion, or Autopilot, additionally send
one text-only turn through the app and require a non-empty response without a
semantic fallback, repair, or motion command. Configure isolated review data
explicitly rather than copying installed settings or credentials. If the host
has no working model endpoint, the build is not ready for review and the final
handoff must say so.

When motion, LLM motion, or Autopilot itself must run in a review process, start
that process with `-simulate-motion`. The flag injects the in-process
`fake_handy` transport at the shared engine boundary for that process only; it
does not change saved device ownership and cannot dispatch Cloud, Bluetooth, or
Intiface motion. Before exercising motion, confirm that the isolated settings
report no saved connection key. During the run, `/api/state` must identify the
engine transport results as `fake_handy`; a Cloud or hardware transport result
means the review is not isolated and must be stopped immediately.

## Hosted Layered operations

Hosted Layered chat, Autopilot and second-opinion corrections use one operation
per control: `{"op":"set","value":20}` supplies an absolute value and
`{"op":"adjust","value":-5}` supplies a relative change. The schema has
disjoint operation branches, so an individual control cannot simultaneously
set and adjust itself. Layer timing uses the same choice in `period_cycles`;
`variation_mode` only supports `set`. Unchanged fields are omitted, or nullable
on strict provider wires and restored to omission by the existing adapter.

Hosted composition is explicit: `manual` permits all custom controls and
layers; `geometry` supplies a named shape with independent pace and outer-band
edits; `full_slider` replaces the band with 0–100. Named composition excludes
competing width, anchor, variation-mode and range/center-layer fields. Each
layer axis chooses `{"op":"edit","value":{...}}` or `{"op":"remove"}`.
The model chooses the operation before any optional patch values, preventing
strict decoding from committing to an operation through unrelated fields.

The backend translates these explicit choices into the existing domain edit
before recall, semantic validation and lifecycle authorization. It preserves
zero values, rejects duplicate fields and competing legacy groups, and never
guesses which conflicting instruction to keep. Rejected proposals remain
atomic and visible in diagnostics; no extra model call or repair is added.
The raw diagnostic response keeps the model's operation form.

Local Ollama/llama.cpp and Labs retain their compact `controls`/`change_by`
contract. Provider selection, including a local retry, selects the matching
contract. A hosted second opinion uses the reviewer's contract while the
immediate local choice retains its own. Persona text and conversation history
are not rewritten. Creative v2's edit grammar is unchanged. Hosted continuous
Autopilot guidance asks the model to resolve active human constraints before
developing open dimensions. Time, repetition and change preference do not
cancel lasting directions; later human directions can replace them. There is
no language classifier or inferred motion lock in code. One-time settings and
temporary intervals are distinguished from lasting restrictions; an expired
interval can return to already granted autonomy without a fresh human message.
Praise does not create a restriction. See the
[October 18 review](hosted-layered-operations-review-2026-10-18.md) for the
captured failures, final 44/44 live ChatGPT checks and evaluation limits.
The [lifetime follow-up](constraint-lifetime-review-2026-10-18.md) tests the
opposite failure: retaining a one-time setting for too long while autonomy is
active. It includes matched multi-turn results and retained failed trials.

Named centered/base/tip operations retain their existing stroke-width envelope
only as far as an explicitly narrowed outer band permits. Smaller widths and
independent pace stay unchanged; a zero ceiling continues to mean the whole
band. The structured operation remains subject to atomic validation.

### External request budget and history

Each external connection owns its `context_window` admission budget. Optional
`history_size` (`recent`, `long`, `extended`) can reduce the history included in
that budget without reducing room for instructions and motion state. Omission
matches the historical window-based policy. The request window caps history
even when a saved history preference is larger. Chat and conversation-aware
Autopilot use the same resolved limits; technical-only planning and second
opinions retain their limited input policy. Local-model limits are unchanged.

For interactive chats with at least 64 prior messages or omitted dialogue,
the model can request a read-only lookup of the user's original words. Opening
lookups read a continuous prefix of committed user messages. A deletion or
retention gap makes original order unverifiable. Named-detail lookups search
the retained messages in the same chat and prefer complete phrase matches.
Each lookup admits at most 16 whole user messages and 4 KiB of source text.
The provider request also respects its configured input budget.

An answer field must cite a message ID and a matching passage. The app returns
the original wording and marks missing fields unavailable. Archived commands
reach only this text reader. A fresh instruction to apply an earlier pattern
uses the normal motion contract. Simple and Intermediate local models route
the current message in a short, separate generation because later settings in
the full prompt led them to guess earlier values. For an opening pace sequence
the reader extracts set and adjust requests from up to four source rows at a
time. The app verifies each quote against its own row and reads until it can
resolve the requested settings and following change. Other models choose the
lookup in their ordinary response. The extra generation cost applies to local
long-chat routing and to retrieving evidence, and is reported as generation
time in response diagnostics.

Named lookups require one to four nonempty search terms. Opening lookups
carry an empty term list. An incomplete or mixed lookup is rejected. A
complete read-only choice with unusable search terms gives a localized
message explaining that the search could not run, and the diagnostics mark
the fallback. “Unavailable” identifies evidence the reader could not verify.
A compact router authorizes the ordinary prompt only with its
explicit ordinary choice. For providers configured without schema enforcement,
the reader also accepts one complete JSON object inside a Markdown code fence.

First provider activity includes archive routing. First token measures the
first token from the ordinary answer or the evidence reader, measured from
the start of the turn. An archive lookup that ends before answer generation
has no answer token. Citation checks can add time before the answer appears.

When chat uses a hosted connection, an assigned local Autopilot or refusal
fallback model has its own status and managed Load and Unload controls. The
local editor targets the saved local runtime. Changing the worker retires it
after its active request drains. A managed runtime installation reserves the
local request slot through completion, then reapplies the saved load policy.

## Cross-references

Layered's explicit `full_slider` geometry sets semantic 0–100 and a constant
full stroke width. `full_band` preserves the current outer endpoints and fills
that band. Both remove center/range layers while preserving independent pace
variation, speed and seed. Conflicting accompanying edits reject the complete
proposal. The shared engine and saved device envelope still bound dispatch.
Local examples put controls before geometry; hosted examples choose composition
before its independent controls. Autopilot
examples place the required standing-wish decision after reply and describe the
backend's current hold state. See the
[October 15 review](release-motion-review-2026-10-15.md).

- Current contract: `internal/chat/contract.go`; engine intent:
  `internal/motion/target.go`; system-prompt assembly: `internal/chat/prompts.go`.
- [ADR 0015](decisions/0015-selectable-llm-motion-modes.md) — the persisted
  Dynamic / Pattern Library / Off decision and acceptance gate.
- [motion-retargeting.md](motion-retargeting.md) — the sampler/retarget model
  any new intent compiles through.
- [pattern-library.md](pattern-library.md) — patterns vs programs, enabled-only
  curation, and the LLM catalog rule.
- [IMPLEMENTATION_PLAN.md](../IMPLEMENTATION_PLAN.md) — the initial Chat
  Autopilot slice and the still-open arrangement/session controls (ideas E/F).
- Reference: `StrokeGPT-ReVibed/docs/motion_control_modes.md` (route policy and
  "Future LLM Control Modes") and `ROADMAP.md` items #3, #4, #7, #12, #15, #16.
