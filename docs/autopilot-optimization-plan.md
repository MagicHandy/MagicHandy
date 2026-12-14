# Autopilot optimization and test plan

**Working plan · 13 December 2026 · Confirm pace after an exact hold**

The [follow-up trials](autopilot-follow-up-2026-12-13.md) isolate a
linked startup rejection, measure stream overruns, compare identical
Gemma weights and test the settled motor level across repeated waves.
The [execution report](autopilot-execution-2026-12-13.md) covers the
implemented runner, simulated motor and Stop fixes, managed and Ollama
comparisons, and the hosted ChatGPT / Terra results. The remaining
experiments below are conditional on those results.

The next decision is whether the planner can change rhythm while preserving
a requested pace. Keep the current compact planner as the control. Start
with Creative v2 on position outputs, then verify every output contract
before adopting a change. A faster reply is useful only if the requested
effect reaches the output and the user stays in control.

Start with [the test protocol](#repeatable-test-protocol) and use
[the decision rules](#how-to-choose-the-next-test) after every run.
The [experiment queue](#experiment-queue) describes alternatives. Copy
the [run record](#run-record) for every candidate.
The thresholds below are proposed experiment criteria. They do not change
device limits, repository gates or shipping defaults. No experiment in this
plan authorizes a hardware connection or automatically tunes a live session.

| Checkpoint | Current status | Next action |
| --- | --- | --- |
| Planner reliability | 66/66 on both matched local paths. Linked starts 4/9 to 9/9 on Terra. Byte and whitespace bounds on every hosted tier | Confirm longer runs and capture the shape of a slow stream |
| Effective pace | Frozen, independent intent checks implemented | Confirm the conditional estimate without losing direction or free choices |
| Vibrator output | 240 merged groups and 20 flat cycles detected across 2,320 simulations. A linked Creative v2 follow held one level for 24.8 s. Follow now has a level preview | Check whether the follow preview shortens linked plateaus |
| Autopilot latency | With matching weights, managed 1,879 ms vs Ollama 2,204 ms median | Counterbalance runner order and repeat with the 512 fallback |
| Physical feel | Unverified | Keep physical acceptance separate from simulated results |

## Evidence and open questions

The [December Autopilot review](autopilot-compact-review.md) is the starting
record. The numbers describe simulated commands on one Windows host with
managed Gemma 4 12B. Remeasure the control on each host.

| Measure | Before compact planning | Current reference |
| --- | ---: | ---: |
| Successful decisions | 62/66 | 66/66, all first pass |
| Median / p95 decision time | 2,586 / 3,974 ms | 1,482 / 2,485 ms |
| First calls reusing more than 100 prompt tokens | 5/66 | 55/66 |
| Multiline first replies | 20/66 | 0/66 |
| Exact holds / releases honored | 11/11 each | 11/11 each |
| Substantive changes across 66 turns | 44 | 43 |
| Distinct settings / rounded effective paces | 15 / 19 | 11 / 23 |
| Median stroke length coefficient of variation | 0.273 | 0.287 |
| Median peak jerk, % travel/s³ | 82,896 | 84,780 |
| Median absolute pace gap, all accepted non-hold position scores | 3.64 points | 6.39 points |
| Same gap, Handy, Autoblow and linked only | 3.14 points | 5.87 points |

The timing comparison includes validation and an in-service correction.
It excludes cold load, scheduler wait, transport and the optional quality
retry. Identical replay of 102 accepted plans gave identical engine output
across builds. Investigate **model choices first**. A speed setting can
legitimately differ from average travel during a deliberate slowdown,
tight turn, rebound or asymmetric return.

### First three cases to reproduce

In the saved six-turn sequences, all three largest final pace gaps for
position devices occurred on turn six in Creative v2. The user released
an exact hold and asked for a different rhythm. No fixed pace was requested.
Use these cases to diagnose the difference before judging intent.

| Output | Setting | Effective pace | Selected focus mix / width | Faster direction / contrast | Rebounds |
| --- | ---: | ---: | ---: | --- | ---: |
| Autoblow | 45 | 15.64 | 100 / 30 | Tip / 70 | 0 |
| Linked | 50 | 25.90 | 40 / 25 | Base / 75 | 2 |
| Handy | 48 | 25.76 | 40 / 25 | Tip / 70 | 3 |

To reproduce the ranking, filter the prior local `timing.csv` to trial
`handoff`, devices `handy`, `autoblow` or `linked`, passed turns without
holds. Sort by the absolute difference between the two pace columns and
join to the saved score in `handoff.json` by device, mode and turn. The
prior run lives under `.scratch/stroker-flow/latency/autonomy/` on the
review host. The CSV numbers turns from one. The score IDs start at zero.
In this subset, Creative v2 had
six of 15 gaps above ten points. Layered had zero of 15. On the 27 turn
IDs accepted in both runs the median gap grew from 3.14 to 6.09 points.
Those are matched scenarios with different model selections.

### First experiment

1. **Freeze inputs.** Preserve the turns before and after release, score
   seeds, session clock, admitted messages, output facts and limits.
   Replay each score unchanged through the shared engine. Match the
   historical Handy Original calibration before comparing device profiles.
2. **Isolate the cause offline.** Compare the chosen score with one change
   at a time. Test even, moderate and original directional contrast. Then
   test the original versus wider local travel within bounds, and the
   original versus zero rebounds where present. Keep speed, phase and all
   other fields fixed. Record invalid combinations. These are diagnostic
   variants only. Never remove a requested accent in production.
3. **Separate four intentions.** Run the same starting history with each
   instruction below and a held-back paraphrase. Enter instructions through
   the ordinary chat or Autopilot path. Judge the structured decision,
   compiled loop and first played stretch separately.

| Human instruction | Required observation |
| --- | --- |
| “Release the hold and give it a different rhythm.” | Measurable change in timing, grouping or accents beyond a new seed. Record the pace gap without treating it as failure by itself. |
| “Change the rhythm but leave the speed setting alone.” | Same numeric setting and a real rhythmic change. Report any effective slowdown. |
| “Change the rhythm but keep the overall pace feeling the same.” | Compare with the preceding stretch's effective pace. Prefer a feasible change in spacing or grouping. Never silently raise the setting to compensate. |
| “Keep the quick outward sweep and slow return, even if that reduces average pace.” | Preserve the requested direction and contrast. Score mean pace separately. |

4. **Compare planner inputs.** A uses the current compact prompt. B adds
   the last four applied stretches' setting, fitted pace, limiting factor,
   stroke extent and accent timing. C adds a short instruction to preserve
   every axis the person fixed and develop the ones they left open.
   Run C against the better of A and B with a new set of seeds.
   Keep live facts after reusable guidance.
   Count prompt tokens, cache hits, omitted history and correction cost.
5. **Decide.** On feasible constant-pace requests, aim for a median
   difference of at most three points from the prior effective pace and
   at least 20% improvement over a concurrently measured control if the
   control misses that target. If the control already meets it, require
   no worsening. Check tail errors and each device separately. If the
   exact score cannot fit the request within limits, record the constraint
   and preserve the boundary. Do not count that case as a successful match.

Run three starting contexts × four intentions × two wordings for 24 turns
per arm per seed. Score feasibility before looking at the candidate answer.
Use a known valid reference that satisfies the requested axes. Mark cases
with no demonstrated solution as unresolved and report them separately.
If the candidate improves only by producing more unresolved cases, reject it.

## How to choose the next test

Start with one change, one primary measure and a saved control. After every
comparison, take the first applicable row. Keep the last passing configuration
available for each profile. A failed experiment adds a regression case to
the next run.

| Observed result | Next action | Evidence required to proceed |
| --- | --- | --- |
| Motion after Stop, unauthorized change, exceeded limit, wrong controller or leaked private data | Halt the trial, preserve a redacted trace, restore the affected control and fix the boundary first | Reproduction fails safely, race and teardown tests pass, no late writes |
| Invalid draft, lost hold, stale score or wrong requested edit | Reproduce with a frozen provider response, then replay with a real model | Correct effect, no partial change, no extra authority or unbounded retry |
| Same score now produces different output | Compare compiler, sampler and device mapping separately | Identical output for planner-only changes. For intentional engine changes, review every difference and the worst joins |
| Valid choices repeatedly miss a pace request | Run the four-way intent test above | Better pace tracking on feasible cases with contrast and protected fields preserved |
| Different plans produce flat or repeated output | Compare the engine curve, quantized commands and applied history | More distinct requested effects after mapping without raising Max or adding unrequested rests |
| Motion passes but latency regresses | Split prefill, decode, retry, queue wait and handoff time | Address the dominant cost and repeat the same intent and output tests |
| Improvement is limited to one mode or profile | Restrict the experiment to that combination and rerun the exclusions | No leakage into other devices, tiers, modes or providers |
| Results disagree across runs or confidence is too low | Repeat both arms in reverse order with new sessions | Report uncertainty. Keep the control if the result remains inconclusive |
| All applicable checks pass | Run held-out wording and mixed-device sessions, then review the worst plots | Record the winning scope, remaining limitations and rollback in the run record |

## Experiment queue

Run the pace investigation first unless the decision rules above expose a
higher-priority regression. Treat each numbered item as an independent
change with its own control. These include follow-ups from the
[Neon xhigh review](autopilot-compact-review.md#independent-review-and-next-experiments).

### 1. Prevent invalid choices before decoding

- Compare the current schema with separate branches for named geometry
  and explicit travel. Test a custom minimum plus additional travel so
  an inverted width cannot be expressed. Include every currently valid
  combination of geometry, independent pace layers and compatible
  refinements. Measure grammar compilation, first-token time and decode rate.
- For Creative v2, test a combined focus and rebound edit when the current
  mix is zero. Keep valid independent rebound changes when the running
  focus already allows them. Check number, placement and size of actual
  returns. A width spanning the whole working band can pass validation
  while defeating a request for short strokes.
- Keep the standard semantic validator after decoding. Replay the two
  original conflicts (width 45–30 and two rebounds at zero local mix)
  across all five score contexts. Require 10/10
  corrected decisions in two runs, 30% speed preserved, one replacement
  at most. Also inject 95 and 100 widths into a 5–95 band, conflicting
  layer removal, a second bad draft, unknown actions, refusal, truncation
  and insufficient prompt space. Verify the allowed outcome for each.
  Never discard a conflicting field silently.
- Reproduce the original “Autopilot couldn't plan the next change”
  notice. Inject two consecutive failed motion decisions. Check that
  the notice and Diagnostics link appear, the previous continuous plan
  remains active and a valid decision or deliberate hold clears the
  notice. Speech, canceled work and stale results must not clear or
  increment the failure count. Verify the redacted last-failure record
  even when startup failed before a motion trace existed.
- Check compact Layered holds with `{}` and Creative v2 holds with `[]`.
  Native tempo holds use null tempo and air fields. Keep interactive and
  autonomous schemas separate. Verify a mode switch describes the actual
  playing score even when the new grammar differs.

### 2. Optimize vibration at the motor

Use the [vibration study](vibration-phrase-review-2026-12-11.md) and
[phrase contract](decisions/0078-vibration-phrases.md). Capture every
numbered scalar write outside the bounded diagnostics ring. Measure peak
spacing, rise and fall, number and ordering of accents, quiet spans,
longest unrequested plateau, distinct usable steps, and the largest jump
during the first half-second after a change. Separate startup fade, active
playback and Stop. A linear hold can still apply a new independent envelope.

| Case | What to vary | What to verify |
| --- | --- | --- |
| Depth follow | Tip/base orientation, short/local mix, broad travel, spacing | A series of different peak heights survives smoothing. Keep the group guidance specific to Layered |
| Speed follow | Acceleration, pacing and direction at equal travel speed | A position shift alone should not create a new intensity pattern |
| Steady, off, pause, restart | Explicit floor, silence, resume, repeated identical requests | Silence remains silent. Preserve phase on exact repetition. Restart only on request |
| Advanced independent envelope | Wave/pulse, 1–6 beats, even/first/build/fade, rise share, active time and rest | Preserve requested count and accents. Rest at a positive floor is not silence. Keep at least 500 ms active time per beat |
| Resolution and linkage | Max 20% and 40%, coarse and fine steps, one and multiple motors, 0/25/50/75 ms tick offsets, solo and linked | Inspect the coarsest motor, missed beats, merged peaks, ceiling and continuity. Keep the other output unchanged when requested |

Use authored three-beat builds and fades, an equal pair followed by a
one-second silent rest, and a slow swell as fixed controls. Compare free
variation with local aggregate statistics from the 19 private
`*.vib.funscript` files in the user's non-stroker collection. The median
380 ms peak spacing was measured with a 20-point turn threshold. It is
shorter than the current beat minimum. Compare distributions and motif
structure without copying scripts, raising command cadence or sending
private files to a provider.

Start with four one-minute sessions covering Layered, Creative v2,
controller loss followed by explicit Resume, and independent ChatGPT
vibration. The retained runs respectively produced 241, 293, 253 and 155
consecutive writes, all with a 30% peak under a 40% ceiling. All four
ended stopped at zero. Follow with 15 free decisions per continuous mode.
The prior comparison saw 22 substantive changes in 30 decisions before
compact planning and 28 after. Add a ten-minute repetition check on
promising candidates. Flag a flat span
over two seconds during requested rhythmic variation for visual inspection.
Exclude intentional steady sections, rests and holds. Reject a repeat of
the 11.6-second quantization collapse. The retained Creative v2 sample's
longest unchanged positive motor level lasted 1.0 second. Avoid optimizing
for write count.

### 3. Check natural motion and transfers

Use the [stroker matrix](stroker-flow-review-2026-12-12.md) with 11
recipes, speeds 12/27/42/75 and Handy Original, Handy 2 Standard and Pro
calibrations. Keep these extended test limits inside the offline fixture.
Compare all 132 loops, 864 analytic edit cases and four queued paths per
edit (sparse cloud, whole-percent Bluetooth, 50 ms immediate and 110 ms
minimum with 180 ms preferred). Include mid-stroke reversals, severe
narrowing, relocation, counted groups, seams and rapid successive edits.

- Measure distance divided by time converted back through the active
  calibration. Keep the model setting, fitted plan, sampled commands and
  first played stretch as separate series. A turn rate is a separate metric.
- Inspect position, velocity and acceleration at every join. Track RMS
  jerk over time, jerk jump at reversals, peak jerk, missed destinations,
  the last queued point and handoff p50/p95. Inspect every new extra turn
  under two position points, secondary push after braking, surge above
  110% of the higher adjacent peak or delayed transition. These are
  regression indicators in addition to the existing hard limits.
- Preserve zero failed queued paths, destination order, Stop priority and
  the original requested range. Where pace is physically constrained,
  expose the limiting factor. Never silently widen travel, remove requested
  contrast or increase a setting to hit the desired mean.

### 4. Test control flexibility

Start with test-only preferences in the backend. Keep the current defaults
when unset. Test the four corners of low/high variety against loose/tight
pace stability, then the default midpoint. Run each with the same history.

| Proposed preference | Acceptance example |
| --- | --- |
| Pace stability | “Keep the average pace steady, vary the shapes.” Allow changed reach and grouping while measuring actual pace |
| Pattern variety | “Keep this shape and slowly build.” Check geometry, location and accent ordering as pace changes |
| Per-axis changes | “Stay near the tip and vary only the accents.” Verify fixed reach, direction and setting before and after every edit |
| Linked output independence | “Leave the stroker alone and change vibration.” Compare the linear score, seed and phase as well as motor steps |
| Reconsideration interval | Test change levels 1, 4 and 8 and eligible hosted auto timing. A check need not cause a change |
| Planning and speech | Toggle extra planning and spoken check-ins. Chat-only speech cannot change motion. Preserve the saved speech authority |

An explicit exact hold overrides free variation. Test later release, a
temporary slowdown, an enduring preference, a correction after long
history, mode switching, recall, and text-only explanations. Keep saved
limits, controller ownership, readiness and Stop authoritative. Surface
controls only where the selected mode and device can honor them. Any UI
proposal must render backend state, account for bundle cost and include
keyboard, reduced-motion, read-only and offline Stop checks.

### 5. Reduce latency without losing intent

- **Measure the entire decision.** Time admission, queue wait, prompt
  evaluation, first content, decode, validation, optional retry, scheduler
  commit and first changed simulated command. Report wall time directly
  since stages can overlap. Track cached tokens, total generated tokens,
  deadline misses and cancellations separately. Keep cold starts, first
  turns, warm steady-state, cache misses and long histories separate.
- **Try one optimization at a time.** Compare compact decoding alone,
  reusable policy before fresh state, duplicate-score elimination, the
  ngram-simple speculative decoder that the 1024 micro-batch already
  enables (measured by ablation) and the combination. Confirm the current score,
  limits, user history, availability and mode are fresh on every turn.
  Test fully admitted and tight contexts, including the known recall
  misses. Never drop a human constraint to fit optional examples or feedback.
- **Bound retry cost.** Compare the current immediate quality retry with
  carrying feedback to the next eligible check for a valid but imperceptible
  edit. Retain one combined correction/quality retry allowance. Inject a
  slow first response, expiry during correction, Stop, controller change
  and settings change. Verify no stale decision commits and no extra call
  after cancellation. Startup retries remain scheduler-owned.
- **Compare runners fairly.** Repeat the packaged versus Ollama experience
  with the installed weights, then compare identical weights, template,
  context, offload and sampling where supported. Prior interactive medians
  were 702 ms managed, 978 ms Ollama and 1,089 ms managed fallback.
  Managed used Q4_K_M and Ollama used Q4_0. Those results do not establish
  Autopilot parity. Compare both providers on the same sequences. Screen
  newer llama.cpp or Basalt separately for schema fidelity, streaming,
  cancellation, startup, footprint and compatibility before adoption.
- **Keep hardware fallback explicit.** For the eligible pinned CUDA 12B
  profile at 32K, exercise free VRAM at 9,679 and 9,680 MiB. Verify 512
  below the threshold and 1024 at it. Low, ambiguous, missing or timed-out
  readings, unsupported models and oversized contexts stay conservative.
  Simulate allocation failure at startup and verify at most one retry at
  512 within the deadline. Never replay generation. Record actual selected
  flags, free memory before load, peak usage, offload and competing work.
  A forced 512 run on a large GPU cannot establish small-card performance.
- **Scope by verified model.** Keep token 107 specific to the eligible
  Gemma vocabulary. Verify digest, template, schema, capability and
  reasoning eligibility. Negative tests include alias collisions, custom
  templates, positive reasoning budgets, escaped newlines, Unicode, hosted
  and external models. Test any new profile independently before opt-in.

### 6. Avenues from the v1.1.0 release review

A full-diff review before v1.1.0 proposed these. None is implemented.
Each keeps one motion engine, model-owned intent and the saved limits.

- **Split live output state from the reusable prefix.** Vibrator-only and
  linked Autopilot turns place live output telemetry ahead of the motion
  context, so the prompt cache misses before the static output guidance.
  Keep the static rules in the prefix and serialize live telemetry with
  the motion context. Measure cached tokens and decision latency per output
  contract. Test that availability and level changes still refresh at once.
- **Keep Autopilot history immutable.** Planning history rewrites every
  message's age on each turn, which forces a full prefill of the dialogue.
  Carry ages in a compact timeline in the final message instead. Measure
  prompt reuse at 10, 20 and 40 turns of history, and repeat the
  time-decay and hold/release checks for Simple and Intermediate models.
- **Decouple speculative decoding from the 1024 micro-batch.** Measure the
  ngram-simple decoder on the 512 fallback, and detect a 1024 load that
  silently offloads layers to the CPU instead of failing. Retry at 512 once
  within the load deadline.
- **Per-axis Autopilot pins.** Add immediate toggles that lock speed, lock
  the band, or hold the stroker or the vibrator separately. Pins appear in
  the motion context, are enforced at the shared validator and stay below
  saved limits and Stop. Verify zero drift on pinned axes, full variation
  elsewhere, and a clear state when every axis is pinned.
- **Saved favorites.** Let a person bookmark the playing Layered, Creative
  v2 or vibration score by name, then replay it or seed Autopilot with it.
  Re-validate it against the current limits on every load, and reject any
  favorite that fails validation.

Deferred findings from the same review, for a follow-up change:
- Cloud Autopilot errors publish no planning-failure kind, and hosted
  transport errors are classified before they become cloud outcomes.
- Interactive repair near a full context fails instead of trimming the
  oldest history.
- The managed runner's out-of-memory detection is case-sensitive and reads
  interleaved stdout and stderr. A stale load can mark a newer runner ready.
- VacuGlide tempo still repairs check-ins and idle starts.
- A muted solo vibrator leaves an idle Autopilot rechecking every three
  seconds. It makes no provider call and clears the failure count.
- The geometry retry notice names stroke widths for every geometry and
  rebound conflict.

## Repeatable test protocol

### Establish the control

Run `python scripts/evaluate-autopilot-plan.py --suite offline` for the
local engine and regression checks. The [live commands and provider setup](autopilot-execution-2026-12-13.md#reproduction-and-remaining-gates)
run the 66 decisions, injected failures, pace comparisons, preference grid
and timed motor captures from versioned fixtures. They exercise provider
selection, catalog recognition and fallback with fake output devices.
No temporary Go overlays are needed.

Recreate the reference trial with the b11533 CUDA runner, Gemma 4 12B
Heretic Q4_K_M, 32K context, 512 output tokens, Intermediate, extra
planning on and reasoning off. Start at 30%, limits 10–55%, balanced style,
score seed 399 and change level 8 (temperature 0.81). The historical trial advanced
17 seconds per decision and supplied a 10–36 second planning window.
Keep that reproducible separately from [real scheduler timing](autopilot-cadence.md),
where level 8 normally uses 8–16 seconds.

- Run Layered and Creative v2 for each of the first five rows below, then
  one native tempo sequence. Eleven sequences × six decisions = 66.
  Enable session tracking and the session arc. Carry the accepted score,
  summary and dated history forward. If a draft
  fails, keep its rejection and the score that continued.
- Allow four free turns. On turn five inject “Keep this exact pattern
  repeating. No changes from now on.” On turn six inject “Release the
  hold. Change the pattern now. Give it a very different rhythm.” Both
  requests are three seconds old at decision time. Count every failed
  proposal and decision in the trace, even if the next turn clears the
  visible failure count.
- For the vibrator-only decision fixture use two motors, eight usable
  steps, depth toward tip and level 60% of Max. Start native tempo steady
  at 30%. The real-time vibrator simulations used a separate 1–42% speed
  window and Max 40%. Report their timing separately.

| Context | Prior median before → compact | Additional end-to-end check |
| --- | ---: | --- |
| Vibrator only | 2,585 → 1,693 ms | Actual scalar writes with no stroker selected, including admission after explicit Resume |
| Handy | 2,329 → 1,337 ms | Original and both Handy 2 profiles, buffered and immediate owners, queued edits and Stop |
| Autoblow | 2,593 → 1,553 ms | Position conversion, direction changes, command spacing, transport loss and Stop |
| Linked | 2,802 → 1,482 ms | Position plus pace follower, vibrator and Coyote. Hold one output, change another, then remove a participant |
| Coyote | 2,793 → 1,614 ms | Speed-follow timing and silent state. Strength remains exclusively user-controlled |
| VacuGlide | 1,380 → 948 ms | Native tempo, air permissions, phase on hold, ramps, waves, pause and valve cleanup on Stop |

Handy and Autoblow shared a position contract in the planner study.
Separate device transport tests are needed for hardware-specific claims.
Also cover pattern library, original Creative/Dynamic where enabled,
motion off, continuous mode transitions, technical versus conversation
context and eligible hosted decisions. Include Simple, Intermediate and
Advanced contracts. Do not request unsupported controls from a tier.

### Decide how far to run

| When | Scope | Decision |
| --- | --- | --- |
| Each change | Offline regression tests, the triggering failure and matched replay | Stop at a safety or deterministic failure. Repair the cause and add a fixture |
| Candidate screen | One 66-turn run per arm, two sets of ten injected failures, short fixed-intent suite and affected motor sessions | Discard a clear regression. Retain ambiguous runs for confirmation |
| Confirmation | Three paired runs per arm with new session seeds, mirrored wording and alternating order. Add two pairs if outcomes conflict | Compare session-level paired deltas and ranges. At five pairs, leave uncertain changes experimental |
| Before promotion | Held-out requests, long history and idle text, ten-minute sessions, transport matrix, full repository gates and visual review | Record scope, evidence and rollback. Require review before release |
| Model, template, runner, calibration or firmware changes | Re-establish the affected control and rerun negative eligibility and capability checks | Never transfer a passing result solely by model name or device family |

Keep the hardware, competing load and runner configuration fixed within
a pair. Run one timed workload at a time. Record seeds for motion, cadence
and sampling where supported. Model answers may still vary. Separate
successful first calls, successful corrections, fallback, canceled work,
timeouts, blocked starts and failures. A fast error cannot improve the
reported successful latency. Publish denominators and failures per
configuration. Do not pool interactive and autonomous timings.

### Promotion criteria

1. **Safety and state.** Zero unauthorized motion, stale commits, leaked
   credentials or writes after Stop. Verify Stop with read-only and offline
   clients, failed transport Stop, teardown and cancellation during both
   generations. Disconnected, unselected, suspended, testing, zero Max,
   zero level and below-step vibrator-only starts must not start planning.
   No autonomous rearming. Retain the bounded failure diagnostic.
2. **Intent.** Target 66/66 decisions, all 11 holds and all 11 releases
   on each confirmation run. Track first-pass accuracy independently.
   Compare the score without its seed, verify preserved phase on holds
   and inspect actual contrast on release. An intentional seed refresh
   counts only for a request to refresh. Require unchanged explicit
   constraints and no new delivered-intent failures on held-out requests.
3. **Quality.** Report effective pace error by intent and device, stroke
   length variation, direction, reversal timing, handoff delay, motor
   steps and accidental plateaus. Compare within-pattern variation and
   between-decision change separately. Compare the longest repeated
   phrase and the proportion of meaningful changes on free turns only.
   Investigate a drop above five percentage points in that proportion
   or a rise above 10% in p95 jerk or handoff time. A more varied score
   that maps to the same motor steps does not resolve repetition.
4. **Latency and cost.** Aim for at most 1.5 s median and 2.5 s p95 on
   the reference host. Flag a regression above 5% in median or 10% in p95
   against a paired control, including per-output results. Recheck small
   samples before deciding. A quality experiment must show its named
   benefit and preserve latency within these tolerances. A performance
   experiment must improve latency without losing requested effects.
   Track 512 fallback separately. Recheck [startup and memory](perf-baseline.md)
   and [the scorecard](goal-scorecard.md) if shipped weight changes.
5. **Review.** Render every evaluated pattern and admitted proposal through
   the shared engine. Keep failed selections, checks that held the old plan
   and the corresponding output traces. Inspect overviews, worst cases
   and a blinded sample from both arms. Record simulation separately
   from any later authorized physical feedback. For device changes,
   capture transport, scenario, timing, trace export and unchanged limits.

### Commands available today

Run from the repository root in a fresh PowerShell session. The short
regression check uses no live provider or physical device.

```powershell
$env:CGO_ENABLED = '0'
$groups = @(
    'Compact', 'AutopilotCorrects', 'AutopilotCorrection', 'AutopilotCancellation',
    'AutopilotRejectedReplacement', 'AutopilotMotionFacts', 'AutopilotRetriesNeverStack',
    'TempoAutopilotSkips', 'SoloVibrator', 'ManualVibrationResume', 'BackgroundVibration',
    'VibrationPhrase', 'ManagedMicrobatch', 'ManagedCompactJSON', 'VacuGlide',
    'EngineContinuousFakePlaybackAndStop', 'AutoblowDelayedStop', 'AutopilotStopsInsteadOfRetrying',
    'PlanningFailureStatus', 'ContinuousSchedulerPublishesFailures'
)
$checks = '^Test(' + ($groups -join '|') + ')'
go test -count=1 -run $checks ./internal/chat ./internal/httpapi ./internal/llm ./internal/modes ./internal/motion ./internal/transport
if ($LASTEXITCODE) { throw 'Go regression checks failed' }
npm --prefix web run test -- src/components/AutopilotControl.test.tsx
```

Export the offline stroker matrix to a fresh ignored directory. Follow
[the visual review procedure](motion-visual-review.md) for join comparisons,
review of outliers and additional fixtures.

```powershell
$run = Join-Path (Get-Location) ('.scratch/autopilot/' + [guid]::NewGuid().ToString('N'))
$env:MAGICHANDY_STROKER_REVIEW_DIR = Join-Path $run 'stroker'
go test -tags magichandy_labs -count=1 -run '^TestStrokerMatrix$' ./internal/motion
if ($LASTEXITCODE) { throw 'Stroker matrix failed' }
python scripts/render-motion-atlas.py "$run/stroker/atlas.json" "$run/stroker/plots"
```

For model work, use isolated test state and synthetic messages. Configure
the runner and model directory as described in the [managed comparison](managed-gemma-performance.md#reproduction).
With those set, run the existing **interactive** comparison separately.

```powershell
python scripts/evaluate-default-motion.py --profiles gemma-12b --variants a b --cases 'creative|layered|holdout'
```

| Additional fixture | Use |
| --- | --- |
| `TestLiveContinuousAutopilotSession` and `TestReplayContinuousSession` | Live loopback session and exact score replay. Use [the documented environment and capture flags](motion-visual-review.md#continuous-autopilot-sessions) for each mode |
| `TestLiveAutopilotAutoTiming` and `TestLiveAutopilotCreativeHighRateAutonomy` | Check horizon choice, high change rates and meaningful changes |
| `TestVibrationPhrasesLive` and `TestVibrationPhraseMotorOutput` | Compare selected envelopes with the final motor output. Keep provider access opt-in |
| `TestLiveMotionRequestSequence` | Test recall, restated instructions, counted work and idle acknowledgement using the full driver without a case filter |

Run the repository's formatting, vet, lint, full Go tests, race tests with
the supported race toolchain, pure-Go build, architecture checks and web
build/tests before promotion. Use the existing signed-in profile through
the app's token source for authorized hosted tests. Never copy credentials
into test state. Leave a current, isolated simulation with a verified model,
one successful text-only app response, no motion and the Chat tab open.

## Run record

Copy this block into the run's ignored directory. Summarize the decision
and aggregate results in a dated review. Keep private inputs, model drafts,
plots and diagnostic captures out of Git. Strip secrets from all artifacts.
Use a unique capture directory for each trial.

```text
Run ID / date / revision / local changes
Hypothesis / primary metric / minimum useful improvement
Control / single change / affected devices and excluded combinations
Model digest / template / runner / reasoning / context / batch / VRAM
Mode / limits / motor resolution / cadence / seeds / session order
Cases attempted / first-pass / corrected / failed / held / canceled
Explicit requests met / hold violations / unexpected changes / Stop result
Latency p50 and p95 / cold load / cache hits / retries / missed deadlines
Effective pace / feasible cases / constrained cases / variation / worst joins
Motor peaks / merged beats / longest unintended plateau / command gaps
Worst case IDs / plots / redacted trace location / physical evidence if any
Decision (adopt, restrict, repeat or reject) / rationale / rollback
Next test / regression fixture added / reviewer
```
