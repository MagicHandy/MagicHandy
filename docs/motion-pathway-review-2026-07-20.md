# Motion Pathway Review - 2026-07-20

**Correction, September 20, 2026:** the historical Bluetooth 0..1000 / 0.1%
claims below were incorrect. The manufacturer specifies integer 0..100 HSP
positions. The encoder and sampler capability are now corrected; see the
[reference review](bluetooth-intiface-review-2026-09-20.md).

## Scope

This review followed every production motion source through pattern import,
normalization, interpolation, retargeting, frame generation, and the three
dispatch owners. It also compared the relevant ScriptPlayer implementation at
commit `19eb92ff76478c19de03933db7ab9be343918a52`.

The production path remains singular:

`chat / Autopilot / Freestyle / library / program -> MotionTarget -> MotionPlan -> Curve -> Engine frame -> Transport`

Only `internal/motion` calls `transport.AppendPoints`, `SetStrokeWindow`, or
`Play`. Pattern and program imports produce definitions; they never construct
wire commands. This audit removed the unused controller-only Cloud and
Bluetooth stroke/HSP add/play HTTP routes, which were an unintentional raw
motion bypass. Connection checks, state/events, diagnostics, and emergency
Stop remain available.

## Confirmed Jitter Sources And Fixes

1. **Fixed-grid aliasing.** The old 125 ms frame could miss authored peaks,
   dwells, or reversals between sampler ticks. `Hard and Regular` has meaningful
   125-167 ms knot spacing and exposed this directly. Buffered owners now merge
   authored knot times with 25 ms curve probes, then reduce the frame with a
   0.3 percentage-point vertical-error bound. Output is capped at 128 essential
   points per one-second nominal frame; pathological content fails clearly
   instead of flooding a transport.
2. **Loop-seam stops.** Loop PCHIP previously assigned zero velocity to both
   endpoints unconditionally. A loop whose final and first legs continued in
   the same direction therefore decelerated to a false stop once per cycle.
   Closed loops now use the cyclic weighted harmonic slope when the adjacent
   secants agree; true seam reversals still have zero velocity.
3. **Noise amplification during import.** A loop selection with only 1% source
   span could be expanded to the full semantic 0-100 range. Pattern import now
   requires at least 5% source span. Rapid extrema whose smaller adjacent swing
   is at most 2% are removed before bounded-error simplification. The cadence
   check is relative to cycle length and capped at 250 ms, so a slow, deliberate
   1-2% excursion is preserved. Finite programs remain source-exact.
4. **Discontinuous retargets.** The old path inserted one bridge point only for
   jumps over 12%; smaller changes snapped, while the sample after a large
   bridge could still jump. Retargets now use a 750 ms smootherstep crossfade
   between effective paths. Position and velocity are continuous at both ends,
   and rapid retarget phase selection uses the effective path position and
   direction rather than an underlying plan hidden by an earlier transition.
   Crossfading two moving curves can itself create a tiny extra turn, so the
   final transition frame removes rapid reversals at or below 2% while
   protecting both handoff endpoints. All catalog pattern-pair and 10% focus
   transitions are checked for that property at semantic and Cloud resolution.
   Transition history expires against estimated playback time, not merely when
   its future points enter the buffer, so a queued retarget still samples the
   effective path. The trace field remains `bridge_points` for schema
   compatibility.
5. **Premature and unaccounted Handy quantization.** The shared frame already
   carries `float64`, but both Handy owners rounded it to whole percent. Browser
   Bluetooth now maps to firmware's native 0-1000 point scale, preserving 0.1%
   resolution. Cloud REST must still use the API v3 integer `PointPosition`; it
   advertises that one-percent limit to the shared sampler. Both owners quantize
   the semantic position before mirroring the native step, so reverse mode is
   an exact reflection instead of differing by one step at half-way ties. A
   second bounded reduction removes rounded dwell/catch-up knots only when the
   resulting wire line remains within the owner-specific error bound. Curve
   fitting stays in the engine rather than becoming a second transport motion
   model.
6. **Immediate-mode cadence.** Intiface continues to use the selected device's
   `DeviceMessageTimingGap` plus its scheduler margin. The shared engine does
   not inject authored knots below that floor; tests inspect the emitted frame,
   not only the configured interval.

PCHIP interpolation itself remained shape-preserving and did not overshoot.
The Intiface pacer also schedules absolute `LinearCmd` segment deadlines and
does not wait for each acknowledgement before the next deadline; neither was a
reason to introduce another motion model.

## Quantitative Check

The catalog check covers all 29 built-ins over two cycles with a 10% focus
window, where integer output is most vulnerable to stair steps. Stationary time
is more useful than duplicate ratio alone because it measures how long a
whole-percent wire path dwells before catching up.

- Fixed 125 ms sampling: 3,413 points, 788 duplicate edges, and 97,191 ms of
  rounded stationary segments.
- Adaptive 25 ms probe plus 0.3% semantic reduction: 1,767 points, 438 duplicate
  edges, and 36,633 ms stationary, while preserving every tested semantic curve
  within 0.35%.
- Cloud-aware 0.8% bounded fitting: 1,247 points, 106 duplicate edges, and
  14,135 ms stationary. This cuts rounded stationary time by 85% relative to
  the old grid; worst measured wire error is 0.818% (`Hard and Regular`).
- The old fixed grid missed a `Hard and Regular` peak by 3.125%.

## Follow-Up Review - 2026-07-21

The first review's algorithms were retained, but four boundary defects were
confirmed and fixed:

1. API v3 returns `play_state` as enum integers (`0..4`). Treating only strings
   as valid made an online Handy look HSP-unavailable. The state parser now maps
   the documented enum, and stopped/not-initialized are accepted only during
   startup. Either state during an established run forces the shared recovery
   Stop.
2. The Cloud engine clock began before stroke setup, HSP setup, initial add, and
   Play. On the live device it ran about 1.4-1.5 seconds ahead of HSP
   `current_time`, causing avoidable old-plan buffering and late-feeling
   retargets. Cloud and Browser Bluetooth now report the successful Play request
   midpoint as their stream origin, matching the existing Intiface post-anchor
   clock contract.
3. Intiface exposed `StepCount` in diagnostics but did not expose it to the
   shared sampler. A 100-step actuator behind a 20-80% stroke window has an
   effective semantic resolution of about 1.67%, not 1%. The engine now scales
   physical resolution through the current window before its bounded reduction.
   Positions remain floats until the owner boundary; this is not a transport
   deadband or a second motion model.
4. Cloud accepted engine frames up to 128 points although API v3 permits at
   most 100 points per `/hsp/add`. The owner advertises and validates the
   100-point cap, so dense content fails before an oversized HTTP request.
5. The lead calculation spent its 250 ms safety allowance on a dispatch loop
   that can notice a low buffer 200 ms late. In the captured Cloud trace,
   ordinary adds were sometimes acknowledged with only 80-125 ms left in the
   prior buffer; three acknowledgements crossed the tail, including -540 ms on
   a 958 ms request. With `pause_on_starving` enabled, those underruns are the
   reported micro-stops. Cloud now declares a 1.5-second minimum accepted lead,
   startup prebuffers to it, the dynamic calculation reserves a dispatch tick,
   and checks use the actual last emitted timestamp instead of a nominal frame
   boundary.
6. API v3 can return an HTTP 200 response containing an `error` envelope. The
   Cloud owner treated that as accepted and advanced its cumulative point
   index, leaving an unfilled interval in the device buffer. Error envelopes
   now fail the command without advancing the tail; response messages are not
   copied into errors or diagnostics.

A catalog probe covered all 29 built-ins at 5%, 10%, 20%, and full focus;
20%, 40%, and 100% speed; and both 1% Cloud and 1.67% effective Intiface
resolution. No rapid one-native-step reversal remained at normal 20% or wider
focus. Very narrow 5-10% focus can intentionally collapse a pattern to only a
few physical steps; it was not replaced with ScriptPlayer's fixed 10-unit
deadband because that would make the requested subtle motion static.

*Superseded on 2026-07-24.* The width sweep below shows a 5-point window is a
four-second stop rather than subtle motion. 20 points is now the enforced
minimum.

Two capped 20% Cradle clock runs and one full 30%-maximum retarget checklist
were completed over Cloud REST. Before alignment, sampled engine/device clocks
were about 1.4-1.5 seconds apart. After alignment they were 120-160 ms apart
while the state read itself crossed the network. The full checklist completed
15 transport commands with zero failures, ten add batches / 90 points, Cloud
latency of 307-355 ms, retarget lead of 668-1,141 ms, and an explicit successful
Emergency Stop. The pre-fix comparison emitted 13 add batches / 125 points.

Whole-percent Cloud output still has a physical resolution floor. The fix
removes avoidable aliasing and premature rounding; it does not claim that a 10%
stroke window can contain more than roughly eleven distinct Cloud positions.

## Follow-Up Review - 2026-07-22

The reported paired-script failure was reproduced from the retained Cloud
trace and the source actions around video time 1:17. The source sequence is
strictly increasing and alternates cleanly: `76157/46 -> 77134/81 -> 78088/41`.
Parsing and media slicing preserved those actions. The later media sampler did
not: it treated the configured maximum as an amplitude multiplier around 50%.
At a 30% maximum, for example, `81 -> 41 -> 66` became approximately
`59.3 -> 47.3 -> 54.8`. That was not a speed limit. It collapsed ordinary
subtle strokes toward the device's resolution floor and made each true
zero-velocity reversal feel like a dwell. The center-amplitude transform is
removed. A video now follows authored positions by default; an explicit
Settings > Media option can instead apply a causal semantic rate cap without
changing timestamps.

The same trace exposed only about 2.1 seconds of accepted Cloud coverage and
one `/hsp/add` request per second. Every observed request returned HTTP 200,
but `pause_on_starving` makes any downstream delivery jitter visible as a
physical stop. Clock-locked media now prebuffers and maintains ten seconds,
batches multiple sampler windows under the owner's 100-point cap, and refills
with up to four seconds of extra headroom. Interactive targets retain the
1.5-second horizon because their future queue is also their retarget latency.

[Syncopathy's HSP player](https://github.com/ofs69/syncopathy/blob/main/lib/player/handy_native_hsp_mixin.dart)
was reviewed as a reference. It keeps up to 30 seconds eager-buffered, groups
15 actions per buffer, primes multiple buffers before playback, and periodically
resynchronizes the device clock. MagicHandy adopts the deeper fixed-stream
buffering lesson, not Syncopathy's separate motion path or
`pauseOnStarving: false`; starvation remains fail-stopped here.
*Superseded for interactive Cloud motion on 2026-11-30 by
[ADR 0077](decisions/0077-cloud-starvation-recovery-and-visible-faults.md):
a brief starvation re-anchors to `current_time` and the run continues.*

A separate pattern defect matched the report that slow chat patterns lingered
at reversals. Zero PCHIP slope at an extremum shaped the entire interval on
both sides, producing a smooth but prolonged endpoint ease. Loop patterns now
use backend-only trapezoidal velocity guides capped at 75 ms per side. The
stroke body remains constant-speed, authored extrema and the exact
zero-velocity instant remain intact, and internal guides are not forced onto
the wire. *Partly superseded on 2026-07-24:* the guides remain, but 75 ms is
now only the cap. A fixed length did not shrink with playback speed or focus
width, so the report recurred; the length is an acceleration budget. Quantized retarget frames receive the same final <=2% chatter cleanup
as semantic frames.

The speed audit found no second multiplier at a transport boundary. Loop
patterns and finite programs interpret speed by stretching their content
timeline; they do not contract amplitude. Cloud and Browser Bluetooth encode
the engine's timed semantic points, while Intiface derives segment duration
from the same frame. Startup acquisition is the separate exception: it remains
bounded by the configured maximum before any media clock starts.

Finite linear media now uses an exact-knot sampler. It emits authored actions
rather than an unrelated probe grid, does not insert a synthetic point at each
nominal one-second engine chunk, and adds a stationary tail only after the final
action. The optional video cap is a forward semantic slew limiter applied while
constructing the plan. Switching it, or changing the maximum while it is
enabled, Stops and invalidates active synchronized media so buffered old-policy
points cannot mix with new-policy points. Pattern motion still refreshes speed
without stopping.

Automated tests pin the reported 1:17 sequence, exact finite knot dispatch,
media-only lead selection, batched prebuffering and owner point caps, reversal
profile, acceleration/no-overshoot limits, approximation error, whole-percent
stationary time, post-quantization retarget chatter, default-off and opt-in
video speed policies, and policy-change re-arm behavior.

A post-fix Cloud run at 01:17 kept sixteen 750 ms heartbeats in `following`
with 1 ms calibrated drift. The trace retained `81 -> 41 -> 66 -> 37 -> 67 ->
35 -> 70`, append requests completed in 327-364 ms with about ten seconds
accepted ahead, and a separate 01:16 to 01:30 seek re-armed once and remained
healthy. A capped pattern trace had no duplicate positions or explicit holds.
Subjective comparison after removing media amplitude contraction, plus matched
Browser Bluetooth and Intiface evidence, remains open.

The first capped run also exposed a separate startup defect before those
continuity checks could be judged: the very first action moved abruptly toward
the pattern's first position. Its trace began with semantic position 0 at
stream time zero while the physical position was unknown. HSP timing constrains
segments after that anchor; it cannot constrain acquisition of the anchor
itself. The old start order also applied the requested 20-80% stroke window
before any physical observation, which could independently clamp a parked
slider outside that range.

Cloud startup is now position-aware. It first issues an HSP Stop, reads the
physical slider and existing stroke window, uses a non-narrowing union window
for a speed-bounded two-point HSP lead-in when needed, verifies arrival, and
only then applies the requested window and starts the main stream. At the
observed 20% cap, full physical travel requires at least five seconds. The
lead-in is cancelable through the ordinary engine Stop barrier, and media time
does not begin until it completes. Automated tests cover the observed
90%-to-20% case, no-op alignment, malformed Cloud state, and Stop during the
lead-in.

The first corrective hardware run also caught an API-coordinate trap and
failed stopped before the main stream: live firmware's `position` value was
relative to its active 17-80% window rather than full travel. Startup now uses
the absolute slider position and absolute stroke endpoints to reconstruct the
full-travel coordinate. In the repeat capped run it observed 29.33 mm, issued a
500 ms bounded lead-in toward the 24.57 mm first target, verified 24.67 mm with
zero reported speed inside the final 20-80% window, and did not issue the main
Play until after that verification and final-window application. The remaining
validation sequence completed and its final emergency Stop returned HTTP 200.
The objective startup gate therefore passes; subjective confirmation that the
first action no longer feels abrupt remains open.

A subsequent video run exposed one remaining parser assumption: with a 25-70%
stroke window and the stopped slider at 5.33 mm below that window, API v3
correctly returned a window-relative `position` of `-0.547983`. Startup treated
that extrapolated value as malformed and failed before queuing the paired
script. The Cloud parser now accepts finite relative extrapolation; the engine
continues to calculate from the 5.33 mm absolute position and the absolute
stroke endpoints, and its calibrated full-travel bounds remain the safety gate.
Media synchronization also returns that redacted motion error instead of an
opaque generic 502 when startup state is genuinely unusable.

A later live trace exposed a sequencing defect in that verification. The
engine waited only for the scheduled HSP duration, issued Stop, and then read
the slider. The Cloud-controlled device was still physically catching up, so
Stop froze it short of the target; each user retry moved it another fraction
of the same distance. Startup now polls physical arrival while the final
lead-in target remains active, bounded to six cancelable observations. It Stops
only after stationary in-window arrival, then performs a second post-Stop read.
Persistent lag, malformed geometry, post-Stop drift, and Emergency Stop all
prevent main playback and leave the transport stopped. Automated tests pin the
command/read order, bounded exhaustion, post-Stop guard, and cancellation.

That rerun reached the calibrated 0% target (5.00 mm) but reported 4.67 mm at
zero speed, or -0.34% after endpoint extrapolation. Target arrival already
allowed 1% calibration tolerance while the separate final-window comparison
incorrectly required an exact boundary. Both checks now use the same 1%
tolerance; the commanded window itself is not widened. Automated coverage pins
the finite endpoint case. The repeated capped Cloud run then measured 92.00 mm
(88.93%), led to the 5.00 mm endpoint at a 10% setting, observed 4.67 mm with
zero reported speed while the lead-in remained active, issued Stop, and
verified the same position again before main Play. The start returned HTTP 200
and the final safety Stop returned HTTP 200. During the complete startup, all
128 concurrent `/api/state` probes succeeded in 1-5 ms. This rules out a motion
startup lock in the state handler; a visible Core-offline banner during process
replacement remains transient and recovered polling must clear it.

This evidence and correction apply to Cloud REST. Browser Bluetooth does not
currently perform a slider-state read because that probe has destabilized live
GATT sessions, and Intiface has no actuator-position feedback even though its
initial `LinearCmd` has a duration. Those owners still need a separately
validated way to bound worst-case first-point acquisition; the engine keeps
their existing behavior rather than claiming an unavailable measurement.

## Follow-Up Review - 2026-07-24

Two reports were investigated together and turned out to share one cause:
requesting motion on a specific area was unreliable and too subtle, and slow
repeating patterns still stopped at every reversal.

### The reversal ramp was a constant, not a budget

The 2026-07-22 fix gave loop reversals a trapezoidal velocity ramp capped at
75 ms per side. That cap was a fixed length in authored curve time, so it did
not shrink when playback slowed or when a focus window compressed the stroke.
The time a stroke spends within one whole-percent wire step of its extremum is
proportional to `sqrt(ramp / velocity)`, and slowing playback both lengthens
the ramp and lowers the velocity, so the near-stationary window grew roughly in
proportion to the speed factor. Confining the same pattern to a zone lowered
the velocity again without shrinking the ramp.

Measured on `Waves` at 20% speed inside the `tip` zone, one complete up-stroke
reached the device as four points:

```
t=   0ms  wire=76
t= 975ms  wire=84
t=1250ms  wire=84   <- 275ms commanded to hold
t=1975ms  wire=76
```

The ramp is now an acceleration budget. For an authored leg of `delta` over
`d`, the shortest ramp inside the budget is the smaller root of
`b*(d-b) = delta/a`, evaluated in played coordinates so the speed factor and
the focus amplitude both enter it. The budget is two thirds of the catalog
acceleration ceiling, which leaves the rest of the curve its own headroom and
keeps a full-span full-speed stroke leg on the existing 75 ms cap - so the fast
full-range feel that constant was tuned for is unchanged. A short floor
remains: with no guide at all, the zero PCHIP slope at an extremum eases the
whole leg, which is the original defect and worse than any ramp.

### A confined pattern shrank twice

`applyTargetFocus` mapped the semantic 0-100 range onto the focus window, so a
pattern that did not itself use the whole stroke shrank once by its own
authored span and again by the window. `Cradle` spans 24-76; inside the 34-point
`tip` zone it occupied 17.7 points, and behind a 20-80 stroke window that is
about 10% of physical travel. A loop pattern confined to a window now re-expands
its own span to fill that window, so asking for a smaller region changes where
the stroke happens without also making the shape too subtle to feel. Finite
programs and clock-locked media keep authored amplitude, and an unfocused
pattern is unchanged - a window covering the whole stroke is normalized to "no
focus" so that rule has no exception.

### Narrow windows are refused rather than delivered as a hold

With the ramp and amplitude fixed, focus width was swept across the whole
catalog at 20% speed with whole-percent output over two cycles each:

| focus width | stationary | runs over 150 ms | worst run |
| --- | --- | --- | --- |
| full (100) | 0.4% | 8 | 250 ms |
| tip (34) | 0.4% | 8 | 275 ms |
| 20 | 0.2% | 2 | 203 ms |
| 10 | 1.0% | 19 | 643 ms |
| 5 | 5.2% | 47 | 4,000 ms |

The line between usable and unusable falls sharply between 10 and 20, so 20 is
the engine-owned minimum window width. Narrower requests
are widened around their own center. The manual settings validator and slider
that originally accompanied this rule were retired on 2026-07-28; target
normalization remains authoritative. This replaces the 2026-07-21 position that
a 5-10% window "can intentionally collapse a pattern to only a few physical
steps": the sweep shows that is not subtle motion, it is a four-second stop.

Every remaining run over 150 ms at full and `tip` width belongs to
`playful jerk`, whose authored curve contains deliberate pauses. No unintended
hold remains in the catalog at slow speed.

### Net effect

The whole-percent catalog fit, same test and same 40-60 window before and after:

| | before | after |
| --- | --- | --- |
| adaptive points / duplicate edges / stationary | 2,452 / 619 / 39,565 ms | 1,669 / 160 / 5,325 ms |
| whole-percent fitted | 1,549 / 136 / 11,910 ms | 1,318 / 21 / 1,048 ms |
| worst wire error | 0.844% | 0.894% |

Rounded stationary time falls 91% with fewer points on the wire. The cost is
0.05 percentage points of peak wire error: sharper ramps concentrate curvature
near the apex. The bound is now one full wire step, because a whole-percent
owner cannot assert sub-step fidelity in the first place.

### Manual focus range (retired 2026-07-28)

`Settings > Limits > Focus` is a live quick control, separate from the stroke
window on purpose. The stroke window is the physical envelope every source
obeys, including video and startup positioning; the focus range is where a
pattern's shape plays. A chat zone request subdivides the configured range
rather than replacing it, so nothing the model asks for moves motion outside
the region the user chose. Requested zones stay in full-stroke coordinates on
the target and are composed with the configured range when the plan builds its
projection, so re-normalizing a running target - which happens on every
retarget and settings refresh - cannot walk the window inward.

The control was later removed. It was not part of the double-shrink fix above:
the engine already measures a loop pattern's authored span and expands it into
the requested semantic zone. As a persistent pattern-only setting beside
global connection limits, it added a niche outer envelope while implying that
all motion sources obeyed it; video deliberately did not. Retired persisted
fields are ignored so an old non-default range cannot remain as an invisible
constraint. Named area requests and their automatic 20-point minimum remain.

### Area requests in chat

The lexical gate recognized exactly one phrasing: `focus on the tip` (or shaft
or base) behind a directive prefix. `just the tip`, `stay near the top`,
`work the base`, `keep it shallow`, and `concentrate on the shaft` were all
refused, which is indistinguishable from being ignored. A zone name plus a
placement word now authorizes an area change without the directive prefix.
That branch reaches only `target`, which re-aims motion already running;
starting motion still requires `authorizesMotionStart`, and the negation,
conversation, and permission-question gates run first and are unchanged.

Not verified on hardware: this review is measurement and automated tests only.
Reversal feel at 20-40% speed, and a focused pattern at the 20-point minimum,
still want one Cloud REST pass and one Browser Bluetooth pass.

### Open question: live input over HSP (unmeasured)

Driving the device from a **live input source** — a mouse or slider moved in
real time, rather than a recorded script — is not something MagicHandy does
today, and its per-owner behavior has never been measured here.

It is written down because it constrains a feature already on the ideas list
(authoring by demonstration / mouse-tracked authoring). There is reason to
expect the two owners to differ, from what is already documented above: HSP is a
buffered protocol, MagicHandy prebuffers 1.5 s for interactive targets and about
10 s for clock-locked media, and `pause_on_starving` makes any delivery jitter a
physical stop. A live source wants the opposite of a deep buffer, so the
buffering that protects scripted playback is exactly what would add latency to
live pass-through. Intiface's immediate-mode `LinearCmd` pacing has no such
queue.

That is an expectation, not a result. Until one instrumented capture per owner
exists, record-then-play is the safe default for any authoring-by-demonstration
work, and live pass-through needs its own evidence before it is designed.

## Follow-Up Review - 2026-07-25

A stopped-chat trace exposed a higher-level interaction that the catalog sweeps
did not cover. `just the base` projected a full-range loop into 0–34 but kept
the same cycle time, cutting physical travel rate by roughly two thirds. The
focus then survived four Autopilot decisions because decision prompts did not
receive the engine's live area, and `keep changing it up` was not recognized as
a variation directive. The semantic validator also demanded a fresh pattern,
then synthesized one deterministically after a repeated model no-op. That made
conversational taste a second hard-coded motion policy without clearing the
stale focus that caused the poor feel.

### Focus changes position without imposing slow motion

A focused repeating pattern now contracts its played cycle with its projected
travel. When proportional contraction would exceed the source pattern's
acceleration envelope, an authored-duration floor contracts only by the square
root of focus gain (`distance / time^2`). This preserves requested travel rate
when possible and preserves authored acceleration when both cannot hold. Media
and finite programs remain clock-locked or author-timed and are unchanged.

The adaptive curve fitter now probes focused curves at 5 ms resolution with up
to 512 internal candidates while retaining the existing 128-point wire-output
cap. Authored knots remain mandatory for stable loops; transition fitting may
remove tiny reversal chatter instead of preserving it as a device command.

### The model owns conversational variation

Explicit variation may change any meaningful combination of pattern, speed, or
area. Recent patterns remain prompt context, not a deterministic exclusion
list. A semantic no-op receives one repair pass; if the model repeats it, no
synthetic physical command is invented. Deterministic code still owns current-
turn authorization, capability and enabled-content gates, configured limits,
normalization, Stop epochs, transport ownership, and engine admission.

Autopilot decisions now receive the engine's live pattern, speed, and area.
While an interactive chat target is applying, autonomous decisions are paused;
a successful target is adopted as the current Autopilot segment and cancels any
stale in-flight decision. The generation-tokened handoff rejects late adoption
after Stop or a mode change. Plain conversation and pacing-only requests
preserve a named area, while broad variation may move or clear it unless the
user asked to stay there.

Automated coverage includes focused travel rate, long authored-cycle
acceleration floors, area-only variation, repeated no-op handling, current-state
Autopilot decisions, and interactive chat/Autopilot handoff. Real-device feel
remains unverified in this follow-up; any hardware pass must stay below 40% and
capture owner telemetry and a trace export.

## Cradle Playback Follow-Up - 2026-07-30

Physical feedback reported intermittent stops while the built-in Cradle pattern
was playing through Cloud REST. The captured Pattern Library run used 30% speed
and the full 0-100 stroke window. Its 54 refill appends all succeeded, averaged
336.6 ms latency, peaked at 399 ms, and retained at least 2,028.9 ms of accepted
buffer lead. There was no transport failure, recovery Stop, or buffer
starvation during the reported run.

Static analysis did not find an authored hold. Whole-percent simulation at 8%,
20%, and 37% produced no repeated-position interval; at 100% the longest was
15 ms and total stationary time was 30 ms. It did expose an independent defect
in the shared buffered-pattern sampler: every one-second internal fit was
forced to retain its last probe, producing unrelated HSP waypoints at `995`,
`1995`, and subsequent fixed window tails. This was the same firmware-facing
restart risk already removed from the linear media path: an append boundary
became a device segment boundary even when the authored motion had no event
there.

Buffered owners with a declared output resolution now fit with bounded
lookahead and end each append at the first trajectory point retained with
future context, or at an authored knot. The final lookahead point is recognized
as forced and is not selected unless it is authored; lookahead expands to at
most three ordinary sampler windows before falling back. Cloud keeps its
100-point HSP limit, semantic approximation remains bounded, and transports
without this buffered quantized contract retain their prior cadence. The
change also lets startup use one prebuffer append when that fitted chunk already
covers the owner's minimum lead.

A second physical run tested that correction at 20% through Cloud REST. All 17
appends succeeded, averaged 326.5 ms latency, peaked at 402 ms, and retained
2,273.6-3,441.7 ms of accepted buffer lead. Every refill ended on an authored
Cradle knot rather than an arbitrary sampler boundary. The motion nevertheless
remained perceptibly discontinuous. Two of the curve's narrow legs travel only
about 17.5 and 18.8 percentage points per second at that setting. The evidence
does not establish a universal device speed threshold, but it does establish
that this curve is not reliable default content on the tested hardware.

Cradle is therefore absent from the generated default catalog and recorded in
the retired built-in ID list. Library reconciliation deletes only a matching
row whose origin is `builtin`; it does not delete unrelated user-imported or
user-authored content. Regression coverage checks both catalog exclusion and
persistent built-in cleanup, while a representative retained pattern verifies
that buffered chunks avoid fixed sampler-window tails.

Intentionally unchanged: the user's global speed and stroke limits, the finite
linear-media sampler, immediate-mode Intiface pacing, and all other default
patterns. Further physical reports should be evaluated per pattern rather than
used to infer an unverified universal low-speed cutoff.

## ScriptPlayer Comparison

Useful ideas retained from
[ScriptPlayer](https://github.com/FredTungsten/ScriptPlayer):

- [`MainViewModel.cs`](https://github.com/FredTungsten/ScriptPlayer/blob/19eb92ff76478c19de03933db7ab9be343918a52/ScriptPlayer/ScriptPlayer/ViewModels/MainViewModel.cs)
  derives each action duration from the next timestamp and commands the next
  endpoint. This supports MagicHandy's absolute timed-point/segment model.
- Device command spacing and explicit late-command handling reinforce the need
  for bounded host pacing on immediate-mode owners.

Behavior deliberately not copied:

- [`Device.cs`](https://github.com/FredTungsten/ScriptPlayer/blob/19eb92ff76478c19de03933db7ab9be343918a52/ScriptPlayer/ScriptPlayer.Shared/Devices/Device.cs)
  replaces queued commands when transformed positions differ by less than 10.
  That can erase an entire subtle MagicHandy focus window.
- The common path transforms positions to bytes before dispatch, losing useful
  precision. MagicHandy keeps floats until the owner encoding boundary.
- [`HandyScriptServer.cs`](https://github.com/FredTungsten/ScriptPlayer/blob/19eb92ff76478c19de03933db7ab9be343918a52/ScriptPlayer/ScriptPlayer.HandyApi/ScriptServer/HandyScriptServer.cs)
  expands any partial source range to 0-100. MagicHandy allows this only for an
  explicitly selected loop with a meaningful source span; programs retain
  source amplitude.
- The current Buttplug position branch sends immediate position output while
  its duration-aware linear call is commented out. MagicHandy's deadline-paced
  `LinearCmd` owner is the stronger reference for linear actuators.
- ScriptPlayer's HSSP upload architecture is not a model for firmware-v4 HSP
  incremental buffering, retargeting, or Stop ownership.

## Residual Risk And Hardware Gate

- Cloud REST integer position encoding is unavoidable under the current API v3
  [schema](https://www.handyfeeling.com/api/handy-rest/v3/docs/). Browser
  Bluetooth has 0.1% HSP encoding. Intiface resolution is device-specific and
  is now included in shared sampling after stroke-window projection.
- Stroke-window and reverse settings are owner-level envelope changes. HSP may
  apply them to already buffered points immediately, while Intiface snapshots
  reverse at append time. A cross-owner ramped-envelope design needs matched
  hardware evidence; it should not be inferred from source code alone.
- Automated tests establish continuity, timing, bounded approximation error,
  Stop ownership, and goroutine teardown. Subjective feel still requires the
  same pattern and 10%/20% focus cases on Cloud, Browser Bluetooth, and
  Intiface, capped below 40% speed, with trace export and owner telemetry.
