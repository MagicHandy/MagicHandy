# Layered control and output review, 26 December 2026

> Partly superseded the same day by the
> [natural motion review](natural-motion-review-2026-12-26.md). Its pair fit was
> replaced by a general rule, and its one-hold and full-buildup guidance was
> rewritten after both models turned it into one repeated, accent-free score.
> Its measurements describe that earlier build.

The clearest defect in v1.4.0 was a speed increase that barely changed
travel for counted strokes of different lengths. Independently, the planner
could deliver an increase and undo part of it on its first variation.
The fixes address different points in the same path.

## Evidence and scope

The setup recommendation was ChatGPT GPT-6.1 Terra, and GPT-6.2 Sol was the
second model. The review started from two reports: pace that stayed low at a
full buildup, and one setting that could give quite different travel. Only
synthetic requests and independently authored scores went through the live
evaluation, with Advanced Layered and the Original Handy profile.

Claude Opus 5.6 and Neon independently identified the loop-wide timing
bottleneck, mismatch between the adaptive test history and the live planner,
and a need to check the actual sampling policy. The review used their
findings to select tests. The timing and model results below are measurements
from those tests. No live hardware was connected.

## Counted travel

The reference repeats two 28-point excursions to the top and one full
stroke, at group rates of 100 and directional rates of 80 up and 100 down.
At a setting change of 40 to 60, mean travel expressed on each device's
equivalent speed scale was as follows.

| Profile | v1.4.0 | Field fitter trial | Accepted pair fit |
| --- | --- | --- | --- |
| Original | 29.6 → 29.5 | 31.7 → 34.5 | 33.6 → 42.4 |
| Handy 2 Standard | 34.5 → 34.6 | 34.5 → 39.1 | 34.6 → 45.4 |
| Handy 2 Pro | 30.4 → 30.6 | 32.3 → 35.5 | 33.9 → 43.1 |

The original common scale gave the short turns enough time by stretching
the entire motif. The field fitter still spread the slowdown to neighbors.
The [paired fit](decisions/0052-counted-layered-phrases.md) lets the longer
excursion recover time while preserving both directions of each excursion.
It retains the original fit on failure or a tie. Extremely short strokes can
still saturate. The setting remains an input to a constrained plan.

The 60-case regression crosses three profiles, both shared endpoints, both
directions and five settings from 30 to 74. It checks increasing pace,
counts, destinations, relative pair timing, bounds and derivative continuity
including the loop seam. Additional cases cover variable modulation and
explicit group rates. The comparison plots also included symmetric and
99/100 timing.

On the Original profile the two models both changed exactly the setting
in the counted reference. The initial six-second analytic estimate rose
from 33.7 to 41.3. Travel from the sparse Cloud point stream rose from
34.0 to 42.4 over the separately exported point interval. Whole-loop
stroke-length CV was unchanged at 0.653.

## Planning and intent

TestLiveControlQuality runs real chat streaming and real Autopilot
decisions against a fake transport advertising the Cloud REST sampling
capabilities. It starts a score and applies edits through the shared engine.
It captures the starting score, reference and selection, including failures.
The setup uses limits 1–66, level 8, a 16-minute buildup, and synthetic
elapsed times. The reference scores are withheld from the models.
A new score is reviewed from its origin. Live transition behavior is checked
separately. Initial comparisons used the generic point capture, so the
before and after model comparison uses the compiled mean, never a comparison
between different point policies.

| Scenario | Reference mean | Terra before → after | Sol before → after |
| --- | ---: | ---: | ---: |
| Faster at the cap, with contrast | 51.2 | 52.0 → 52.0 | 49.8 → 52.0 |
| Full buildup from a slow score | 64.1 | 38.8 → 64.1 | 51.2 → 64.1 |
| Full buildup at a high setting with slow legs | 64.1 | 51.6 → 64.1 | 47.5 → 64.1 |
| Resume after temporary easing expired | 64.1 | 53.8 → 64.1 | 64.1 → 64.1 |
| Approach at 93% | 42.0 | 23.7 → 33.8 | 22.7 → 23.5 |
| Explicit exact hold at full buildup | 17.9 | 17.9 → 17.9 | 17.9 → 17.9 |

The full-buildup instruction is conditional on an armed, completed buildup.
Active requests for relief still reduced the 64.1 starting mean to 29.3
and 33.2. A separate instruction fixed only setting 24 and rates 88/100.
Both preserved those numbers while varying other dimensions. Their means
were 21.5 and 17.6. Holding specific controls and holding an entire
pattern have different effects.

In the wave case, Terra initially set width bounds and left irregular
drift active, even after a prose reminder. A concrete range-layer example
helped both models select a 12-cycle wave with lengths of 35–100, retaining
the top endpoint. My reference used seven cycles and 36–100. The period
was open. Both models reached 51.3 versus the reference's 50.8.
The case checks for actual modulation, the anchor and a close pace.

In the final pass both models met 16 of 16 scenario checks, one call
each, one simulated start per case, no repair or fallback. Median elapsed
times through selection and application were 3.60 s for Terra and 3.71 s
for Sol, with maxima of 4.69 s and 6.49 s. The runs overlapped and the
sample is small. These numbers describe the local test host and provider
during the run. Scoring is scenario-specific. For example, the 93% case
checks for a rise, the full cases require at least 85% of reference travel
over two horizons and the open case checks for a valid next decision.
The gap at 93% remains interesting. No forced speed curve was added.

### Repeated requests and variation

The adaptive harness now calls the production history selector on the full
synthetic exchange. It supplies the request timeline separately and uses the
Cloud sampling policy. The harness still advances a synthetic decision clock
and cannot measure cancellation or transport latency.

In the first Terra chain, gains to 38.5 and 48.3 fell to 35.5 and 43.8 on
the following variations. Recent fitted movement now takes priority over a
contradictory setting trend. A recent chat increase can prompt one hold.
Starting at 31.2, four successive requests reached 38.5, 50.5, 55.2 and
56.9 on Terra and 37.8, 50.5, 55.6 and 56.9 on Sol. Both retained all
four gains on the next check. The follow-up intervals were 6–12 s and
7–14 s. Longer exact holds selected 120 and 300 s.

Asked to vary length at a fixed pace of 38.5, Terra initially fell to 33.7
at an unchanged setting. Guidance to vary sequence and period while
keeping widths comparable kept the final three decisions at 38.5–39.0
on Terra and 38.8–39.4 on Sol. A separate eight-decision Terra run inviting
large variations covered 18.9–43.7 with 6–14 s checks. The jumps can be
pronounced. The short sample leaves long-session repetition unmeasured.

## Visual and transition checks

Inspected overview sheets and detailed outputs for the constrained motif,
the mirrored loop, the original drift miss, the accepted wave, the slow
variation and the full finish. At setting 60 the longer arcs occupy less
time and the two short returns remain distinct. The full-buildup reference
keeps its rolling change of length. The fastest sparse point plots retain
visible steps in interpolated velocity. Continuous derivatives in the plan
cannot establish carriage smoothness.

The expanded stroker matrix rendered 156 plans and 1,152 edits. The 288
new edits include mirrored timing, speed changes and switches to and from
other shapes. All 288 used a stroke splice with zero extra tiny reversals
or shoulder flags. All 1,152 associated queued trials joined across Cloud,
BLE, generic and Intiface simulation. Median analytic edit duration was
355.5 ms. The longest delay to start the splice was 844 ms at setting 12 on
Handy 2 Standard. Across all 4,608 queued trials there were zero sampler
errors. Seven pre-existing trials followed an alternate transition path.
The dispatch policy, Stop path, device limits, vibration planner and
controller ownership are unchanged.

Use the [visual review procedure](motion-visual-review.md) for the matrix.
For hosted checks, select a signed-in evaluation profile in place with
MAGICHANDY_HOSTED_DATA_DIR, select the model with MAGICHANDY_LIVE_MODEL,
and choose a fresh private MAGICHANDY_AUTOPILOT_DIR for each run. Run the
following from the repository root.

```powershell
go test -tags liveeval,magichandy_labs -timeout 15m ./internal/httpapi -run '^TestLiveControlQuality$' -count=1
$env:MAGICHANDY_ADAPTIVE_CASES = 'chain,fixedPace,varied,hold'
go test -tags liveeval,magichandy_labs -timeout 15m ./internal/httpapi -run '^TestLiveAdaptiveDecisions$' -count=1
```

Keep captures private and retain failures. Future comparisons should test
more seeds and languages, real queue latency, long sessions, shape changes
near the cap and physical feel at the low-speed handoff. Changes to point
density, live profile recalibration, phase identity and speculative request
scheduling need separate evidence and scope.
