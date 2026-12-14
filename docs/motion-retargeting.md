# Motion Retargeting Spec

## Purpose

The opt-in [Motion Lab](motion-lab-review-2026-09-04.md) evaluates range anchoring
and per-stroke directional timing before the shared C2 fitter. Preview controls
never retarget live output; explicit auditions use existing admission and Stop.
Neutral controls produce the existing Creative baseline, and non-lab sources
strip experimental fields.

This spec defines how MagicHandy changes active motion while a device is already moving. It exists because hard resets, stationary bridge holds, stale buffer assumptions, and phase-zero restarts caused repeated motion regressions in StrokeGPT-ReVibed.

The goal is not to make every retarget invisible. The goal is to keep motion continuous, bounded, explainable, and recoverable.

## Interactive queue lead

Several edits can arrive before the next refill. The latest target joins the trajectory already accepted by the transport at the first uncommitted point. Once an interactive owner has its required lead plus a full sampling frame, its normal refill sends that target. The resulting horizon is bounded by the owner lead plus two frames during a burst on a continuously interactive stream. Playback estimates before the handoff follow the accepted trajectory. Fixed media retains its transport-specific prebuffer. [Ten-edit regression and measurements](architecture-review-implementation-2026-11-17.md)

## Terms

Semantic target:
The app-level motion request: speed intent, depth/focus, range, label, pattern, or anchors.

Plan:
A repeatable motion description that can be sampled over time.

Active stream:
The currently scheduled transport output and its associated semantic plan/target.

Handoff time:
The future playback time where replacement output becomes authoritative.

Lead time:
The minimum future buffer time required so a replacement reaches the device before it is needed.

Bridge points:
The legacy trace name for a bounded continuity transition around handoff. The
current engine uses a path blend rather than one stationary bridge sample.

## Shared Sampling And Smoothing Protections

Every motion source -- pattern and Dynamic chat targets, Freestyle, mode
planners, trained patterns, and imported scripts/programs -- runs through one
shared sampler and sanitizer. Per-source motion paths were a root cause of
mode-specific motion bugs in StrokeGPT-ReVibed: a protection added for one
caller did not reach the others.

The shared path must:

- apply the same generation/stop/pause boundary to every source, so any motion
  is interruptible and replaceable the same way
- cap velocity against the current user maximum-speed setting, not only against
  pattern-local speed
- split large depth jumps and protect against oversized single steps
- smooth turn apexes and direction reversals
- compile Dynamic named-anchor routes so interior anchors retain a pass-through
  tangent and only true route endpoints reverse. Slow center/rhythm variation
  and an optional long span envelope transform the whole route coherently; they
  must not inject per-sample noise
- sample with wall-time-parameterized monotone interpolation (PCHIP /
  Fritsch-Carlson style). Loop patterns use backend-only velocity guides to
  confine acceleration and deceleration to at most 75 ms on each side of a
  true reversal; the stroke body remains constant-speed, the authored apex is
  exact with one zero-velocity instant, and non-reversing loop seams retain a
  cyclic derivative. The guides are not authored knots and are not forced onto
  the wire. Do not use an index/phase-parameterized Catmull-Rom spline, which
  can overshoot or carry nonzero velocity through a reversal
- for buffered owners, merge authored knots with 25 ms probes and simplify the
  emitted frame to at most 0.3 percentage-point vertical error; reject more
  essential points than the owner accepts (100 for one Cloud `/hsp/add`, 128
  otherwise) instead of flooding a transport
- when an owner declares a coarser endpoint resolution, run a second
  quantization-aware reduction in the shared engine. Cloud and Browser Bluetooth
  use their 1% endpoint scale with a combined 0.8% bound to remove redundant
  rounded knots; Intiface scales the selected
  actuator's physical `StepCount` through the active stroke window first
- for immediate-mode owners, honor the selected device timing floor and do not
  inject authored knots that violate its minimum command interval
- never weaken hardware safety clamping (speed, range, step size) for
  convenience or smoothness

Mutating transport calls are serialized and tagged with the engine run epoch.
Stop first invalidates the epoch and cancels the run context, then waits for an
in-flight append/setup call to drain before issuing the final wire Stop. A
request-originated retarget waiting behind that barrier cannot attach itself to
a later run. If an append fails with an uncertain acceptance state, the engine
stops the run explicitly instead of advancing past the missing chunk.

A new motion source is added by producing a semantic target/plan for this path,
never by building a parallel sampler or transport path.

### Position-aware startup

The first point in a buffered stream is an anchor, not a speed-limited move.
Cloud Start and Resume therefore stop stale HSP playback and observe the
physical slider position and existing stroke window before changing either the
window or stream. The live API's relative `position` is window-relative, so
full-travel position is calibrated from the absolute slider/stroke fields. When
the first planned position is not already within 1%:

1. Widen the physical window only to the union of the old window, current
   position, requested window, and first target.
2. Play an engine-owned two-point HSP lead-in from measured position to target.
   Duration is at least `physical distance / requested speed`, using N as a
   conservative startup schedule of N full-travel percentage points per second
   with a 500 ms floor. This startup-only mapping does not redefine the regular
   pattern speed setting as a measured physical velocity.
3. After the scheduled lead-in time, keep its final target active while polling
   physical position through a bounded, cancelable arrival window. This avoids
   freezing a Cloud-controlled slider that is still catching up to HSP time.
4. Once the slider is at the physical target, stationary, and inside the
   requested window within the same calibrated 1% tolerance, Stop the lead-in
   and verify the same conditions again.
5. Apply the requested stroke window, build the ordinary lead buffer, and Play
   the main stream from semantic time zero.

The Start request remains in `starting` state during this sequence, so video
and finite-program clocks do not advance during positioning. Every read, wait,
append, Play, and Stop uses the run context; Emergency Stop invalidates the run
and prevents main playback. A state-capable owner must fail stopped if it
cannot establish current geometry or settle within the bounded arrival window.
It must not silently use the old unanchored first point. Failed arrival and
post-Stop drift both issue a fail-safe Stop before Start returns.

The stopped slider may be reported just beyond the full-travel endpoints
inferred from the current stroke response. This is a different check from
arrival at a point the app commanded. A finite excursion of at most 10% of
inferred full travel is recoverable: the engine retains the raw observation for
lead-in distance and timing, clamps only the acquisition point to the nearest
valid boundary, and then requires the fresh stationary reading and strict 1%
arrival check above. A larger excursion is classified as an unsafe startup
state before any Play command. Autonomous and Chat keepalive loops end that
mode instead of retrying unchanged unsafe geometry; a new explicit start may
re-evaluate it after the device position or calibration changes. Transient
transport and model failures keep their bounded retry behavior.

### Phase 14 content semantics

Phase 14 adds two content shapes to the shared path:

- A **pattern** is a repeatable curve authored over a semantic 0–100 relative
  span. The motion engine samples its wall-clock knots with PCHIP and the
  bounded reversal profile above, then the transport maps that semantic result
  into the configured stroke window exactly once. The library never
  preprojects points into the physical window.
- A **program** is a finite curve that retains its original knot timing and
  relative spacing. The player uniformly scales that timeline through the same
  bounded intensity/speed control used by the engine; it does not rewrite or
  loop the imported actions. Reaching its final knot causes an engine-owned
  explicit Stop; the completed phase remains 1.0 for an honest readout, and a
  new Start is rejected until that Stop returns.

Routine patterns are stretched in time to a 6600 ms minimum cycle while burst
patterns retain a 500 ms floor. This changes time only, never amplitude. The
generated catalog is checked against wall-clock acceleration and reversal-gap
budgets. Stopped or paused playback freezes semantic phase instead of allowing
the UI estimate to advance while no motion is commanded.

## Route Policy Learned On Hardware

StrokeGPT-ReVibed's June 2026 real-device testing produced a route policy that
MagicHandy must not rediscover. The regression: routing routine chat retargets
(plain "faster"/"slower", numeric adjustments, active focus changes) through
flushed HSP stream replacements produced repeated stop/go, "brick wall" feel on
hardware even after buffering and cadence fixes. Two design hazards were
identified in replacement-based morphs:

- A spatial morph blends from the predicted old position into a new moving
  cyclic sample; depending on the selected phase, the blend can cancel part of
  the cycle and create near-hold segments.
- A replacement scheduled at a fixed future lead can land while the old stream
  is moving opposite to the new target, which feels like hitting an endpoint.

Policy for MagicHandy:

- **Prefer adjusting the active plan over replacing the active stream** for
  routine changes: speed, stroke range, direction, and area-focus emphasis
  should retune the running plan and transport envelope (stroke-window,
  timestamp spacing) rather than flush-and-replace the timed stream.
- **Reserve stream replacement for genuine pattern changes**, and when
  replacing, follow Invariant 11 sequencing (`docs/hsp-v4-invariants.md`) plus
  the handoff-selection rules below.
- **Localize wide semantic focus requests** before dispatch: `tip`, `shaft`,
  and `base` become bounded local transport windows, not raw broad targets.
  Trace both the requested and the transport-resolved focus window so a
  "motion left the requested region" report is diagnosable.
- **Ramp envelope changes at a capped transition speed**, then restore the
  requested speed once the new window is active; do not trade a morph stop for
  a sudden high-speed correction into a new focus area.
- **Keepalive/recovery restarts motion only when the transport is actually
  inactive** or the active stream reports stale playback — never because state
  from a previous, already-replaced stream looks starved.
- **Higher-level variation goes through a semantic contract**, not per-turn
  stream replacement: Pattern Library mode selects an authored shape; Dynamic
  mode requests bounded center/span or named-anchor geometry, slow variation,
  pace, and a decision horizon. Deterministic code compiles either request into
  the same plan and transition rules. LLM-facing contracts never expose HSP
  replacement, morph duration, phase offsets, or timed transport points.

## Active Stream Representation

The motion engine must track at least:

- active plan identity
- active semantic target
- active generation ID
- transport-aligned stream start monotonic time (post-anchor for Intiface,
  successful Play request midpoint for buffered owners)
- semantic phase offset
- transport stream offset
- last scheduled tail time
- last scheduled tail index
- recent command latency samples
- last known device playback state, if available
- whether the stream is healthy, paused, starved, rejected, or stale

The current semantic target is not the tail of a future HSP buffer. For active continuous playback, current target estimates come from the active plan clock and sampled phase.

## Retarget Inputs

A retarget can be triggered by:

- LLM motion update
- mode planner update
- quick settings speed-limit change
- quick settings stroke-range change
- reverse-direction change
- explicit user motion command
- transport recovery
- pattern or area-focus change

Every retarget must record a trace reason.

## Lead Time Policy

Replacement points must be scheduled far enough into the future to survive observed command latency.

The lead time should be derived from:

- rolling recent command latency
- fixed safety padding
- minimum lead floor
- maximum lead cap
- transport type
- current device playback state, when available

A replacement must not schedule its first required point only a few milliseconds ahead of estimated playback time. If the app cannot schedule enough lead, it should either continue the old stream briefly or enter a recovery path instead of sending expired points.

## Handoff Selection

For same-pattern retargets:

- preserve phase
- adjust speed/range/depth without restarting at phase zero
- avoid changing semantic phase just because physical settings changed

For new-pattern retargets:

- choose a candidate phase whose sampled position is close to the current sampled position
- prefer candidates that do not immediately oppose current travel direction
- include bounded velocity mismatch in the candidate score so two candidates at
  the same position prefer the one with the more continuous physical handoff
- avoid candidates at near-hold segments if they would feel like a stop
- use the effective path (including a transition already in progress) for phase
  selection, then apply the bounded continuity transition only when paths differ
- scale candidate-phase search with authored curve complexity. A 30-second
  Creative phrase must not inherit the same coarse search grid as a short motif
- score the forward direction available after handoff; a replacement plan
  cannot sample time before its own handoff

For area-focus retargets:

- treat regions as emphasis ranges, not hard lock points
- move into the new region smoothly
- do not command a fast jump to the exact center/start of the new region

## Bridge Point Rules

Bridge points are allowed when they reduce discontinuity. They must obey:

- bounded depth delta
- bounded range delta
- no long stationary hold unless the user explicitly requested a hold
- no reset to a stale endpoint
- exact point at replacement stream time when needed to prevent snap
- trace annotation marking bridge points

### Generated strokes

Within Layered or within Creative v2, the engine first tries to finish the
current stroke with one monotone quintic. It matches position, velocity and
acceleration at both ends. A pace-only change keeps the ordinal destination.
A same-slot counted edit also retains its stroke order. A new shape can join
a nearby stroke, including at an interior point when connecting directly to
a reversal would require a second acceleration. For a large relocation the
search can connect two speed crests. The previous path continues during any
deferral. Stop cancels the run immediately.

Each candidate must satisfy the velocity, acceleration and jerk limits, stay
monotone and avoid a second push after braking. The fitter compares feasible
durations near the requested time, penalizing high peak jerk and large timing
changes. A smooth internal boundary is a probe. A real turn, even at a splice
boundary, remains an exact sampler knot. When a supported immediate transport
needs more than the ordinary reversal interval, the engine stretches the
generated loop clock proportionally and updates its effective pace estimate.
A first turn too close to the submitted tail can instead join later. The
sampler continues to reject unrepresentable commands.

An edit, or an Edge press, can arrive while an earlier join is still queued
or playing.
- If that join has not begun, none of it or its target was sent, so the new
  join starts from the motion still playing. This also applies through a
  chain of queued joins.
- If it has begun, the earlier join finishes and the new one starts from its
  target.

In either case the handoff time is unchanged. Only when neither fits does the
crossfade below apply. Crossfading out of an unfinished join could oppose two
oscillators and briefly exceed both plans' peak speed. Edge is acknowledged
only by a frame that reaches its first stroke.

The [stroker review](stroker-flow-review-2026-12-12.md) records observed
timing tradeoffs, pace calibration, wire checks and remaining limitations.

### General transition fallback

Other spatial or content changes crossfade the old effective path into the new plan
for 750 ms with a smootherstep weight. The weight has zero first derivative at
both boundaries, so the handoff does not introduce a position or velocity snap.
Because two moving curves can crossfade into a small extra turn, the final
transition frame removes rapid reversals at or below 2% prominence while
protecting its start and end. The start is the first unsent millisecond. If
the old path crosses a whole percent within that millisecond, no command can
reach it. The sampler then releases that one point, because the sent tail
already marks the old path at the handoff. A phase-preserving tempo-only update whose
authored curve, spatial projection, and travel direction are unchanged switches
pace directly at an already-continuous handoff (within 0.05%). Crossfading two
differently paced copies of the same moving curve can cancel their velocities
and manufacture a brief stop; a larger handoff mismatch still takes the bounded
bridge. The old `bridge_points=true` trace annotation is retained for
compatibility.

## Settings Retargets

Speed-limit changes:

- preserve semantic intent when possible
- retarget active physical output immediately
- do not feed physical velocity back into semantic target

Stroke-range changes:

- update the active transport envelope immediately
- preserve semantic depth/focus meaning
- do not pre-bake the new envelope into every HSP point

Reverse-direction changes:

- update transport-boundary mapping immediately
- preserve semantic phase
- do not reverse pattern phase unless the user explicitly requested phase reversal as a future feature

## Recovery Behavior

An interactive turn may supersede Autopilot while its target update is being
acknowledged. Request cancellation is not a device failure. The engine checks
the caller after acquiring target ownership and again after replenishing the
existing stream, before committing a replacement. Canceled pending targets do
not apply. Once committed, the update completes under the active run's
cancellation and a ten-second dispatch deadline, rather than the superseded
chat/planner request. This is the same ownership principle used for admitted
vibration edits.

Stop/Pause still cancel every wire operation through the run context and fence
later dispatch. A transport failure, acknowledgement timeout, or ambiguous
accepted command still enters recovery Stop. Startup remains cancelable by its
request; this policy only completes updates to motion that is already active.
The [chat/Autopilot overlap investigation](autopilot-chat-continuity-review-2026-10-28.md)
records the observed failure and regression coverage.

If device state reports paused, starved, rejected, or past buffered tail:

- do not keep appending points to a stream the device is not playing
- attempt resume/play only when the transport state supports it
- otherwise stop the active stream and report recovery failure
- preserve diagnostics with command path, status, error, and playback state

## Trace Requirements

Every retarget trace should include:

- source
- retarget reason
- previous plan identity
- next plan identity
- previous semantic target
- next semantic target
- motion kind and, for Dynamic targets, center, outer span, span floor/profile,
  phrase seed, anchor names, center/rhythm variation, and decision horizon
- estimated current sampled position
- selected handoff time
- lead time
- recent command latency summary
- whether phase was preserved
- whether bridge points were inserted
- transport command result

## Initial Implementation Allowance

The first version may use a conservative retarget algorithm, but it must be explicit, testable, and instrumented. If a case cannot be smoothed safely, the engine should choose a visible recovery path and diagnostics rather than pretending the transition is smooth.

## Phase 7 Validation Workflow

`go run ./cmd/retarget-validate` runs the hardware checklist against Cloud REST
HSP with an enforced automated speed cap of 40 percent. The default maximum is
35 percent. The private Handy connection key is read from
`MAGICHANDY_HANDY_CONNECTION_KEY` or stdin; the public API v3 application ID is
bundled and can be overridden with `-app-id`.

The runner exports cumulative trace JSON files for:

- area changes while already moving
- speed changes while already moving
- stroke range changes while already moving
- reverse direction changes while already moving
- same-pattern changes that preserve phase
- cross-pattern changes that choose a low-jump handoff
- emergency stop after retargeting

The exported traces are written to `traces/` by default and are intended as
review artifacts or future fixtures. They must not contain the private Handy
connection key.

## Current Limitations

- The main UI exposes motion controls (Phase 8) and the engine binds to the
  selected live dispatch owner. The Cloud REST and Browser Bluetooth browser
  UI/chat paths have both been validated on real hardware in Phase 9B. Browser
  Bluetooth still requires a real browser user gesture, an active tab, and a
  stable browser-owned GATT session.
- The Cloud REST transport now follows the live API v3 wire shape used by
  StrokeGPT-ReVibed, but MagicHandy's motion timing, phase selection, and
  retarget policy are independent Go implementations.
- Browser Bluetooth is still a dispatch-owner bridge, not the source of motion
  behavior. The experimental Python Bluetooth motion path from ReVibed is not
  treated as a reference implementation because its physical motion was poor.
- Pattern and program sampling now uses the Phase 14 PCHIP implementation and
  shared engine path. Loop patterns additionally bound reversal easing to the
  apex; finite programs retain their source PCHIP curve and media timelines
  remain source-linear. Automated curve, projection, completion, stop, and
  lifecycle checks pass. Authored-knot/adaptive-frame checks now cover subtle
  focus windows and loop seams; the 6.6 s routine floor still needs a capped
  real-device feel check because that threshold was hardware-derived.
- Dynamic LLM geometry compiles to the same PCHIP content and shared engine.
  Its true endpoints use whole-leg shape-preserving easing while stored
  patterns retain their shorter acceleration-budgeted reversal guides; both
  remain under the exact runtime acceleration limiter. Automated checks cover
  interior-anchor velocity, reversal dwell, short-window and loop-closed
  center/rhythm and span-profile variation, buffered 1% output shape, and adaptive
  position/direction/velocity-aware retargeting. The installed managed model
  passed the transport-free prompt matrices; Ollama and capped real-device A/B
  feel evidence remain open, so Dynamic is selectable but Pattern Library
  remains the default.
- Stroke-window and reverse changes remain immediate owner-envelope operations.
  Their interaction with points already buffered by HSP needs matched hardware
  traces before introducing a separate ramped-envelope contract.
- Recovery currently stops and reports unhealthy playback states when the
  transport reports paused, starved, rejected, or stale playback. More nuanced
  resume/play recovery can be added after real-device traces prove the state
  transitions are reliable.
