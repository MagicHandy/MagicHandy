# HSP v4 Invariants

## Purpose

These invariants preserve lessons learned from StrokeGPT-ReVibed's Handy firmware v4/API v3 work. They should become executable tests before live transport behavior is built on top of MagicHandy.

## Invariant 1: HSP Position Units

The shared engine uses semantic `0..100` positions. Both Cloud API v3 and
firmware-v4 Bluetooth `Point.x` encode integer percent in `0..100`. Each owner
advertises 1% resolution to the shared sampler and rounds at its boundary.
The manufacturer's September 2026 public RPC definition explicitly corrects
an older misleading range comment: values above 100 clamp to the endpoint.
The former Bluetooth `0..1000` mapping was a bug, not extra device precision.
See the [reference review and reproduction](bluetooth-intiface-review-2026-09-20.md).

Test expectation:

- generated HSP point payloads never contain `x` outside `0..100` for normal sampled motion
- Cloud and Bluetooth payloads both encode whole-percent points in `0..100`
- Both Handy owners' declared 1% resolution may reduce redundant knots only in the
  shared engine and only under the combined 0.8% wire-error bound
- quantize before reverse mapping so forward and reversed output are exact
  mirrors in native endpoint steps
- one Cloud `/hsp/add` contains at most the API v3 limit of 100 points
- timestamps fit uint32 milliseconds and increase strictly within each append;
  Play start time fits a non-negative int32
- buffer tail indices are zero-based absolute point indices across appends;
  Bluetooth chunking preserves the backend-issued tail
- intentional invalid data is rejected before stream setup or transport dispatch

## Invariant 2: Stroke Range Is A Transport Envelope

Local stroke-depth calibration and user stroke range should not be pre-applied to every HSP point.

HSP point positions describe the sampled motion in HSP units. Physical stroke window/range is applied through the relevant stroke-window transport command.

Test expectation:

- changing stroke range emits/updates a stroke-window command
- sampled HSP points remain in semantic `0..100` units
- Cloud JSON and Bluetooth protobuf stroke-window floats encode `0..1`;
  semantic percentages are divided by 100 exactly once at the wire boundary

## Invariant 3: Reverse Direction Is Transport-Boundary Mapping

Reverse direction is a physical mounting/orientation setting.

It must invert outgoing physical positions at the transport boundary without changing semantic target meaning or pattern phase.

Test expectation:

- semantic target remains unchanged after reverse is toggled
- outgoing transport positions are inverted
- sampled phase is preserved for same-pattern active streams

## Invariant 4: Semantic Speed Is Not Physical Velocity Feedback

LLM/user speed percent is intent. HSP timed-point spacing and point deltas
encode motion speed for HSP streams. Physical velocity calculations must not
overwrite semantic speed and then feed back into the motion engine. A video
speed cap is an explicit plan policy, not transport-derived feedback.

Test expectation:

- semantic target speed remains the requested/clamped intent speed
- transport-specific physical velocity fields do not alter stored semantic state

## Invariant 5: HSP Timestamp Spacing Is The Speed Contract

HSP stream timing must preserve authored or sampled timing. Do not stretch HSP timestamps through point-to-point velocity budgets intended for direct-position transports.

Test expectation:

- HSP point timestamps follow the sampled plan timing
- buffered frames include authored knots and a bounded adaptive approximation,
  rather than relying on an unrelated fixed tick to happen near each reversal
- unsent batching boundaries are preferred partitions, not immutable motion
  knots; quantized fitting may move them while preserving submitted tails,
  true reversals and the existing velocity/error bounds
- wire-error fitting reserves between-probe interpolation error as well as
  whole-percent rounding, retaining the combined 0.8% bound
- clock-locked media keeps a transport-declared deeper accepted buffer than
  interactive patterns, while append batching remains under the owner's point
  cap; interactive retargets must not inherit the media-sized horizon
- interactive speed limits do not flatten HSP slopes into a fixed transport
  velocity budget
- clock-locked video preserves authored timestamps and positions by default
- the optional video cap may causally limit over-speed positions, but it never
  stretches media timestamps or becomes transport feedback
- changing an effective video cap during playback stops and re-arms because
  already-buffered HSP points cannot be rewritten

## Invariant 6: Same-Pattern Updates Preserve Phase

A same-pattern update, including speed changes and settings refreshes, should preserve semantic phase.

Test expectation:

- same-pattern update does not restart at phase zero
- trace marks phase preservation
- a tempo-only update with a position-continuous handoff does not crossfade two
  differently paced copies of the same path

## Invariant 7: New-Pattern Retargets Choose Low-Jump Handoff

A new-pattern replacement may change shape, but it should not blindly start at phase zero. It should choose a handoff phase that minimizes jump and avoids immediate opposing-direction turns when practical.

Test expectation:

- replacement phase selection considers current sampled position
- generated 750 ms continuity transitions do not snap to a stale endpoint or
  phase-zero position without an explicit recovery reason

## Invariant 8: HSP Unavailable Is A Clear Error, Not A Fallback

If firmware v4/API v3/HSP prerequisites fail, the app reports HSP unavailable with a clear, actionable error and does not move the device. There is no legacy fallback transport (see ADR 0006); the user fixes settings rather than being silently downgraded.

A successful HTTP status alone is not an HSP connection check. The response
must contain a recognized positive availability, success, or playback-state
signal; empty, malformed, and unrelated JSON bodies are unavailable. Errors
from the SSE endpoint are sanitized before diagnostics because its required
query string contains the private connection key.

The API v3 Application ID and the Handy connection key are distinct. The app may
ship a public Application ID, but diagnostics still need to distinguish a missing,
invalid, revoked, or overridden Application ID from a malformed user connection
key. An Application ID failure is not a connection-key problem.

Connection keys follow the current API v3 `ConnectionKey` schema: 5–64 ASCII
letters or digits, with case preserved. Trim only pasted outer whitespace.
The older manufacturer help article describes generated keys as 5–32
characters; its minimum agrees with the API, and neither supports an
eight-character minimum. See the [Cloud API reference review](handy-cloud-api-review-2026-10-07.md).

Test expectation:

- missing/invalid API v3 Application ID reports HSP unavailable and dispatches no motion (there is no HDSP path)
- malformed connection key reports a specific validation error
- five-, six- and seven-character keys are valid for the read-only connection probe;
  64-character keys are valid, while short, overlong and non-alphanumeric keys
  fail locally without exposing the key
- auth failure marks HSP unavailable

## Invariant 9: Active Settings Changes Refresh Motion Immediately

Active interactive speed-limit, stroke-range, and reverse-direction changes
must update motion without waiting for a later LLM or mode retarget. The
buffered-media exception is explicit: a change to its effective speed policy
Stops and invalidates the synchronized run, then requires a clean Play re-arm.

Test expectation:

- changing interactive speed limits while active emits a phase-preserving
  refresh/replacement or active transport update
- changing an effective video speed policy while active stops media and cannot
  stop unrelated pattern motion
- changing stroke range while active emits a stroke-window update/replacement
- changing reverse direction while active refreshes outgoing transport mapping

## Invariant 10: Diagnostics Must Preserve Transport Truth

Transport diagnostics should report command path, status, elapsed time, safe body fields, error text, and device playback state when available. Speed-only visualizer fields are not transport truth.

Test expectation:

- diagnostics expose safe transport metadata
- secrets are redacted
- trace rows distinguish planner waits from transport/API rejection

## Invariant 11: HSP Stream Replacement Sequencing

Replacing the active stream (pattern swap, retarget) must reuse the active HSP
session, not tear it down. Real Cloud HSP sessions reported stop/go playback
after morphs when this was done wrong, and it recurred repeatedly.

- bridge into an exact point at the active stream's replacement time
- append replacement points at the future handoff and update the cumulative
  tail threshold; only the first add of a newly set-up HSP stream uses `flush`
- do not replay play while firmware reports a healthy active stream
- keep flushed replacement indexes and thresholds local to the newly added
  buffer; do not carry old stream indexes into a flushed replacement
- schedule the first replacement point far enough ahead to cover recent command
  latency, or a healthy firmware clock skips the bridge points before they arrive

Test expectation:

- a replacement does not issue a new play on a stream firmware reports healthy
- replacement indexes/threshold are buffer-local, not inherited from the old stream
- the first replacement point's lead is at least the recent command-latency estimate

## Invariant 12: Playback Time Starts At Accepted Play

Setup, initial buffering, browser bridge work, and Intiface anchoring are not
elapsed playback. Each owner reports its best monotonic stream origin after
Play is accepted. The engine uses that origin before starting lead management
or selecting retarget handoffs.

Test expectation:

- setup/add latency does not advance semantic phase before playback starts
- Cloud and Browser Bluetooth use the successful Play request/acknowledgement
  midpoint; Intiface uses its completed startup anchor
- API v3 numeric `play_state` values are mapped to named health states
- stopped/not-initialized is tolerated only while starting; it triggers
  recovery Stop during an established run

## Invariant 13: Buffered Lead Is Accepted Coverage

The lead calculation uses the timestamp of the last point actually emitted,
not the nominal end of its sampling window. It accounts for both observed
append latency and the dispatch-loop polling interval. A buffered owner may
declare a higher minimum; the engine must reach it before Play and maintain it
while active. Interactive Cloud REST targets 2.5 seconds of remaining coverage
when the refill arrives ([ADR 0077](decisions/0077-cloud-starvation-recovery-and-visible-faults.md);
1.5 seconds through alpha.93). The trigger adds one dispatch interval (normally
200 ms) and the slowest recent command round trip, capped at one second. The
edit lead keeps its 2 second interactive ceiling. The same threshold primes
playback. Retargets still splice at the first uncommitted point, and fixed media
uses its own lead.

At 25% pace, delaying the eighth active append to a simulated Original Handy
gave the following margins against the previous accepted tail. A negative
margin means the peer reported starvation. Each run used the production Cloud
encoder and a deterministic clock.

| Injected delay | alpha.90 scheduler | 1.5 s arrival margin | 2.5 s arrival margin |
| --- | ---: | ---: | ---: |
| 1.0 s | +304 ms | +504 ms | +1,566 ms |
| 1.4 s | −96 ms | +104 ms | not measured |
| 1.8 s | −496 ms | −296 ms | +766 ms |
| 2.4 s | not measured | not measured | +166 ms |
| 3.2 s | not measured | not measured | −634 ms, re-anchored |

Through alpha.93 a negative margin stopped the run. An interactive Cloud run now
re-anchors its clock to HSP `current_time` on the first starving report and
continues; after the 3.2 s case the smallest later margin was +1,030 ms. An
episode longer than 4 seconds, a fifth episode within a minute, a paused,
stopped or uninitialized device, clock-locked media, linked sessions and
Browser Bluetooth still fail-stop. The anchor uses the moment the read was sent,
so the engine clock is never behind the device.

The regression also retargets during a delayed append, cancels a held request
with Emergency Stop, and observes eight seconds for subsequent movement
writes. [Cloud refill regression](../internal/motion/cloud_refill_test.go)

An HTTP 2xx status is not proof that an HSP command was accepted. API v3 error
envelopes are failures and must not advance the cumulative point index.

Test expectation:

- Cloud has at least 1.5 seconds of emitted-point coverage before Play
- lead checks compare against the emitted tail and reserve one dispatch tick
- a brief Cloud starvation re-anchors to `current_time` and keeps the run;
  persistent, recurring, paused-device, media and linked-session starvation
  still fail-stop
- a 2xx `error` envelope records a failed command and leaves the HSP tail index
  unchanged, so a retry retains first-add flush/index semantics

## Invariant 14: The First Point Is Not An Implicit Reposition

An HSP point at stream time zero declares where playback begins; it does not
describe a duration for reaching that position. Starting a stream whose first
point differs from the physical slider position can therefore produce an
unbounded startup snap even when every later segment respects sampled timing.
Applying a narrower stroke window first can cause the same defect if the
physical slider is outside the new window.

Before Cloud HSP Start or Resume, the shared engine stops stale HSP playback
and reads both `/slider/state` and the current `/slider/stroke`. Live firmware
reports `position` relative to the active stroke window and extrapolates it
below zero or above one when the physical slider is parked outside that window.
The owner therefore accepts any finite relative value, while the engine derives
full-travel position from the shared absolute position/endpoints and still
rejects an absolute position outside calibrated travel. If the physical
position differs from the plan's first point by more than one percentage point,
the engine widens the stroke window only to the union needed to contain the
current position and target, then plays a separate two-point HSP lead-in. Its
duration treats semantic speed as a conservative full-travel rate: at 20%, a
full physical stroke is scheduled for at least five seconds. Cloud device
motion can lag that HSP schedule, so the engine keeps the final lead-in target
active while it performs a bounded series of physical arrival reads. Only
after the slider is stationary at the target and inside the final window under
the same calibrated 1% tolerance does the engine Stop the lead-in and verify
those conditions again before applying that window and starting the real
stream. This accommodates finite endpoint measurement error without widening
the commanded window. Media time remains zero throughout positioning.

This is not an HDSP fallback or a transport-owned motion loop. The lead-in is
an engine-owned semantic timed-point stream behind the same run epoch, command
serialization, trace, and Stop barrier as ordinary motion. Missing, malformed,
moving, or unverifiable physical state fails stopped rather than reverting to
the unsafe time-zero start.

Test expectation:

- a measured 90% position moving to a 20% first point at a 20% speed cap gets
  at least 3.5 seconds, not a time-zero displacement
- a narrowing stroke window is applied only after the slider is verified
  inside it
- lagging physical arrival is observed while the lead-in remains active; it is
  not frozen by a premature Stop
- persistent lag and post-Stop drift fail stopped without main playback
- Stop during the lead-in prevents the main stream from playing
- a device already within one percentage point of the first point does not
  receive an unnecessary lead-in
