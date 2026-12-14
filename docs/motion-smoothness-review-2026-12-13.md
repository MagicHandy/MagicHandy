# Motion smoothness after v1.1.0, compared with Android 0.1.10

13 December 2026. This review compared commanded motion across desktop alpha.89
(`1b80d72e`), v1.0.0 (`5e188fc6`) and v1.1.0 (`4498a3da`), and against
MagicHandy Mobile 0.1.10 (`6c99895`), whose motion engine ports alpha.89.

No hardware was connected. The figures are commands from the shared engine and
its sampler, with in-memory owners. They do not establish carriage tracking,
comfort or firmware behaviour.

## Summary

Steady motion did not regress:
- v1.0.0 changed nothing in `internal/motion`, `internal/transport` or
  `internal/handyble` relative to alpha.94.
- In a ten-minute replay of the Android team's 210-case sampler atlas, 139
  cases were identical between v1.0.0 and v1.1.0.
- The other 71 changed through v1.1.0's rounded turns and Creative v2 pace
  correction. On an Original Handy over Cloud, the busiest second moved by at
  most three points and total points by +0.6%.

The problems were in edits, Edge and long fast sessions. Four are fixed here:
- **Since alpha.89:** point bursts beside a join, and playback stopping on an
  unsent lookahead probe or an unreachable crossfade start.
- **In v1.0.0 and worse in v1.1.0:** an edit arriving during an earlier join
  crossfaded and surged. The worst surges measured were 1.35× the faster plan's
  peak in v1.0.0, against 1.49× in our probe and 1.85× in Neon's for v1.1.0.
- **Since alpha.92:** the Edge moving hold widened to the full stroke.

## Fixed

### Points beside a join

**Affected:** an Original Handy over Cloud, for every edit, Autopilot change and
Edge press.

**Problem:** a join made every stroke in its 2–3 s lookahead window use the
precise fit.

**Change:** each run of strokes between mandatory points now uses the allowance
of the one plan that defines it. A join, a crossfade, or a span that changes
plan stays precise. Simplification, refinement and retiming use each span's
allowance. Chatter removal still runs over the whole window, so the end of a
span is never mistaken for a reversal. Android 0.1.10 made the same split.

**Result:** after a change from a full sweep to a short stroke, the busiest
second fell from a median of 29 points to 12. Other scenarios are in the table
below.

### Playback stopping on unsent or unreachable points

**Affected:** all buffered owners, mostly at 85–100% pace and at mode switches.

**Problem:**
- The window's last lookahead probe is never sent. Even so, it could fail the
  velocity limit or the fidelity check two milliseconds after a real turn.
- A crossfade's pinned start on the first unsent millisecond could need a
  whole-percent step in one millisecond.

**Change:**
- When the final leg starts at a mandatory point at or past the required tail,
  it is left for the next window. Android 0.1.10 fixed only the velocity form.
- A crossfade start is released only when the old path crosses a whole percent
  in that millisecond. Otherwise it stays exact. The sent tail already marks
  the old path at the handoff. A turn of the incoming plan at that millisecond
  does not keep the start pinned, because the incoming plan has no weight there
  yet.
- Each transition in a chain pins its own crossfade boundaries.

**Result:**
- High-pace runs (three minutes each): 3 failures in 756 fell to 0.
- Drift-seed runs: 6 of 180 fell to 0.
- Edit runs: 2 of 1,488 fell to 0.
- The default score at 100% no longer stops after 204 s on an Original Handy
  over Bluetooth.

### An edit during an unfinished join

**Affected:** all buffered strokers.

**Problem:** an edit or Edge press that arrived while an earlier join was still
running fell back to a 750 ms crossfade of two moving oscillators.

**Change:**
- If the earlier join has not begun, join from the motion still playing.
  Nothing of the queued join was sent. This applies through a chain of queued
  joins.
- Otherwise let the earlier join finish, then join from its target.
- Edge is acknowledged only by a frame that reaches its first stroke.

**Result:** in 496 back-to-back runs there were no crossfades and no surges.
v1.1.0 had 5, the worst at 1.49× the higher plan peak. The second handoff took
297 ms instead of 750 ms.

### Edge hold width

**Affected:** moving holds from about 25–45% pace.

**Problem:** Edge either held a 50% band or jumped to the full stroke. Turns
came roughly half as often, with long slow sweeps.

**Change:** when the narrow band would turn faster than the outgoing motion,
two widths are tried: the band that keeps the outgoing cadence at the hold
pace, and the band halfway between narrow and full. A quicker remembered entry
chooses its band again at that pace. Android's HoldFit does the same.

**Result:** see the Edge table below. All 17 tested quicker entries kept their
pace.

### Edit density on an Original Handy over Cloud

**Run set:**
- Each scenario alternates every 3 s with six edits per run, across 31 edit
  timings.
- "Steady" is the busiest second before the first edit.
- The v1.1.0 and revised columns give the busiest second over the whole run,
  as the median and maximum across the 31 timings.
- The points column is each run's change in total points: the median, then
  the range.

| Scenario | Steady | v1.1.0 | Revised | Points per run |
| --- | ---: | ---: | ---: | ---: |
| Full 25% ↔ short 32% | 6 | 29 / 31 | 12 / 13 | −23% (−29 to −17) |
| Full 25% ↔ compound 40% | 6 | 23 / 27 | 16 / 17 | −19% (−27 to −13) |
| Default 30% ↔ regional 45% | 10 | 32 / 32 | 19 / 20 | −19% (−25 to −8) |
| Full 25% ↔ full 45% | 6 | 20 / 20 | 12 / 15 | −26% (−27 to −22) |
| Cadence 50% ↔ minimum width 90% | 6 | 18 / 28 | 14 / 15 | −12% (−23 to −11) |
| Default 100% ↔ short 100% | 21 | 29 / 34 | 21 / 21 | −14% (−19 to −11) |
| Creative v2 60% ↔ short 20% | 15–16 | 25 / 27 | 25 / 27 | −6% (−7 to −5) |
| Compound 70% ↔ Creative v2 35% | 12 | 28 / 32 | 28 / 39 | −7% (−17 to +12) |

- **Small extra turns:** none in any run.
- **Bluetooth and Handy 2 runs:** unchanged, except the two that used to stop.
  The probe covered only the Cloud and Bluetooth samplers, not immediate
  owners.
- **Mode switches** between Creative v2 and Layered still crossfade at the
  precise fit. Where that crossfade falls depends on earlier windows. Across
  all 186 compound ↔ Creative v2 edits, the per-edit busiest second fell from
  a median of 25 to 22, and the 90th percentile stayed at 28. One edit moment,
  reached by three adjacent runs, now lands in a denser crossfade phase with 39
  points.

### Edge hold

Measurements use default limits. Values are the half-stroke time between turns
and the end dwell within one percentage point.

| Original Handy, full sweep | v1.1.0 hold | Revised hold |
| --- | --- | --- |
| 25% (908 ms between turns) | 0–100, 1,072 ms, 141 ms dwell | 7–92, 912 ms, 130 ms dwell |
| 35% (695 ms) | 0–100, 1,072 ms, 141 ms dwell | 17–82, 697 ms, 113 ms dwell |
| 45% (563 ms) | 0–100, 1,072 ms, 141 ms dwell | 23–76, 569 ms, 100 ms dwell |
| 50% (514 ms) | 25–75, 536 ms, 98 ms dwell | unchanged |

- **Default Layered score at 25%:** v1.1.0 held 5–91 at 922 ms. The revised
  hold is 22–74 at 558 ms; the outgoing motion turned every 556 ms.
- **Handy 2 Standard and Pro** behave the same way.
- **Peak speed** never exceeds v1.1.0's.
- **Quicker entries:** a remembered entry at 24–28% keeps that pace. For a 30%
  full sweep at 26%, for example, the band widens to 5–94. In the first
  revision such entries fell back to 20%.

The hold no longer jumps from the full stroke to a half-width band between 45%
and 50%. A Creative v2 score keeps its span, as before.

This reverses the alpha.92 choice recorded in the [Edge feedback
review](edge-feedback-review.md). That review halved the turn rate at 35% by
widening the hold to the full stroke. Android's owner judged that longer
turnaround a defect on 3 December. The hold now keeps the outgoing cadence at a
lower peak speed.

## Compared with Android 0.1.10

| Area | Smoother | Notes |
| --- | --- | --- |
| Turn shape at reversals | Desktop | The Android port lacks v1.1.0's balanced turns. |
| Single-edit joins | Desktop | The Android port lacks v1.1.0's monotone joins and crest transfers. |
| Edits during a join | Desktop | Android rejects an edit when no bridge fits. |
| Edit windows on Cloud | Equal | Both fit each side of a join separately. |
| Lookahead fail-stops | Desktop | Android fixed the velocity form only. Neon found the fidelity form in Android 0.1.10. |
| Edge hold width | Equal | Both keep the outgoing cadence. |
| Original Handy over Bluetooth | Android, pending hardware | Android uses the sparse fit and adds a point near slow turns: 83 points in 12 s of 25% full sweeps. Desktop sends 149, and Cloud sends 56. |
| Vibration phrases and entry | Desktop | Android has no phrases or entry matching. |

## Not changed here

- **Original Handy over Bluetooth** still gets the precise fit. Enabling the
  sparse preference for a single Original Handy is a one-line capability
  change. Android's own record still asks for a physical comparison, so do an
  A/B on the device first.
- **Mode switches** between Layered and Creative v2 still crossfade. A C2
  transfer across modes would remove the remaining dense crossfade moments.
- **Intiface 110 ms edits.** Neon measured 13 of 66 live edits stopping on a
  reversal closer than the transport interval, down from 30 in v1.0.0.
- **Catalog pattern speed changes** can switch speed instantly in mid-leg
  (Neon).
- **Steady or follow vibration** entering a wave or pulse drops to the phrase
  minimum (Neon).
- **Android's clock, Intiface and Pause corrections** are listed in its port
  deviations.
- **An optional point inside a leg that will be sent** can still fail the
  fidelity check after clamping. We did not see it once the unsent tail was
  excluded.

## Verification

**Regression tests.** New tests cover:
- the density after a join;
- precise joins and crossfades between different plans, with and without a
  sent tail, at 138 handoffs;
- the artificial final probe;
- a final leg that may be dropped only after a mandatory point;
- the 204-second full-pace stop;
- the 2.2-second drift-seed stop;
- the unreachable and reachable crossfade starts, including an incoming turn
  at the handoff;
- both in-flight join cases and a three-edit chain;
- the Edge cadence band with a quicker entry.

On unmodified v1.1.0, the full-pace and drift stops and the join density fail.
The join-precision test fails on the first revision of this change.

**Gates.** The full Go suite, vet and both lint configurations pass. The
existing tests that require a crossfade's exact handoff are unchanged.

**Probes.** These are kept under `.scratch` and replay the shipping Cloud and
Bluetooth sampler configurations:
- the 210 atlas cases for 600 s;
- 1,488 edit runs;
- 756 high-pace runs;
- 180 drift-seed runs;
- 496 back-to-back runs;
- 2,976 phase-preserving pace changes;
- the Edge hold and quicker-entry cases.

Steady output is byte-identical to v1.1.0 in 209 of the 210 cases. The
remaining case is the one that used to stop. No pace change failed, before or
after.

## Independent review

**First review.** Gemini 4 Neon at xhigh reviewed the same question in
parallel, with its own probes across four desktop versions and Android. We
integrated four of its findings:
- the sampler density;
- both lookahead fail-stops, using its broader rule for the fidelity form;
- the in-flight join;
- the Edge cadence band.

**Second review.** Neon reviewed the first revision and reproduced its
measurements. It found three defects in that revision:
- per-span chatter removal deleted real turns beside a span end, by up to
  3.04 percentage points;
- the Edge band slowed quicker remembered entries back to 20%;
- a final leg could be dropped after an optional point beneath a nested
  crossfade.

It also found four smaller gaps:
- a queued chain still played a dropped join;
- Edge could be acknowledged before its stroke was sent;
- a sparse span could precede imported media;
- test coverage, and some figures in this review, were incomplete or wrong.

All of these are fixed above. The fixes have tests, and the figures here are
corrected.

Neon also proposed unpinning every crossfade start to remove the remaining
mode-switch stop. That broke three existing tests that keep a crossfade's exact
handoff. Only a start that cannot be reached is released instead.

**Third review.** A third Neon pass covered that revision:
- It confirmed all seven earlier findings fixed, with zero differences inside
  joins and crossfades across 1,035 checked windows.
- It confirmed all 17 quicker entries keep their pace, with no Edge violation
  in 11,223 combinations.
- Every figure in this review reproduced.
- One defect remained: an unreachable crossfade start stayed pinned when the
  incoming plan had a turn at that millisecond, and playback stopped. Neon
  measured this in 1 of 78 natural mode-switch boundaries. The fix and its
  test are included, and the sweeps above are unchanged.
