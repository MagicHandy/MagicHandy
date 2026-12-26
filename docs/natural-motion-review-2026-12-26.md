# Natural motion and session review, 26 December 2026

This review looked for places where recent changes (v1.1.0 to v1.4.0 and an
unreleased patch prepared earlier the same day) made motion less natural, and
for reasons a session stops when it should not. Every fix is in
[ADR 0080](decisions/0080-own-network-pages-keep-their-session.md) to
[ADR 0083](decisions/0083-natural-pace-variation.md).

Motion figures are engine estimates and model trials used synthetic requests
with simulated motion. **Nothing here has been felt on hardware.**

## What had flattened motion

| Cause | Evidence |
| --- | --- |
| The unreleased prompt for a full buildup | In its recorded runs all 8 finishes, on both models, were one identical score without any accent |
| The unreleased cue to hold after a speed increase | Autopilot held its pattern in 8 of 8 decisions after "faster" |
| One clock for a whole directional phrase | 10 of 84 phrases evaluated fell more than 5 points short of the requested pace, and some ignored the setting entirely |
| The unreleased pair fit for that problem | Eligible for 18 of those 84 phrases, changed 2 |
| Rounder turns skipped directional motion (v1.1.0) | 228 of 299 scores evaluated use a directional rate |
| Default breathing cut (v1.1.0) | Swing around the pace fell from about 10% to 3% |
| Pace edits reset a pattern's age (v1.4.0) | A long-running pattern looked new to the planner after each speed request |

## What changed in the engine

| Measure | v1.4.0 | Now |
| --- | --- | --- |
| Phrases more than 5 points short of plan, Original | 10 | 1 |
| The same, Handy 2 Standard | 8 | 1 |
| Mixed short and long strokes, setting 40 → 74 | 25.2 → 25.2 | 29.5 → 42.9 |
| Median step in jerk at turns (%/s³), directional fields | 59,000 | 41,200 |
| The same, directional phrases | 53,600 | 42,300 |
| Breathing at setting 45: average and swing | 42.8, 3% | 43.8, 9% |
| Cloud points per broad stroke in mixed loops | 4.52 | 3.30 |
| Busiest second of those streams, in points | 36 | 19 |

No phrase became slower and no stroke exceeds the saved maximum on three device
profiles. The final engine splices 1,506 of 1,512 matrix edits, one more than
the unreleased patch, with no sampler error. The six others are the same local
to local cases that v1.4.0 also restarts. Peak acceleration keeps its bound.
Compiling a score takes about 6% longer (6.2 to 6.7 ms).

Some short directional strokes still cannot reach a high setting. That is a
real limit on jerk at the turn: a balanced turn recovered only 4 to 8% there.
Timing the two halves of a stroke separately was tried and rejected, because
it raised time spent nearly still from 1.1% to 4.9%.

## Planner trials

About 540 calls went to GPT-6.1 Terra and GPT-6.2 Sol through a test profile.

- **After "faster".** The unreleased build held its pattern in 4 of 4 decisions
  on each model. With the new guidance 34 of 36 such decisions developed it,
  usually within two points of the requested pace. Dips climb back: in one Terra
  run 41 fell to 38, then rose to 41, 43 and 59.
- **Open finishes** keep a light accent at roughly 89 to 98% of full travel.
- **Asked to keep changing things up,** Terra ranged between 25 and 47 and Sol
  between 25 and 34, with every return at the top as requested.
- **Brief changes.** Asked for "a very brief accent now, then back to normal",
  Terra chose 3 or 4 seconds and Sol 2 or 3 inside stretches of 90 to 120. Sol
  also chose a six-second dip that returned by itself in a session without
  any request.
- **Exact requests.** Holds, locked settings, limits, slowdowns, counts and exact
  edits: 23 of 23 on both models with the first version. The final wording
  passed every adaptive case and all 16 request cases on both.

An earlier draft of the pace facts made Terra strip every accent in quiet
sessions. The facts now appear only while a pace set in chat is recent. The
strong effect of one sentence is why these cues stay advice and are measured.

The overview of the final choices showed smooth curves, distinct groups and no
flat or repeated stretch. The most uneven choice had no jump in velocity or
acceleration, and its Cloud points follow the plan closely.

## Why sessions stopped

The report was that an unused vibrator in the device list stopped motion. That
vibrator could not have done it. The app stops motion itself when it loses the
page in control, and two ordinary things made it lose one:

- **Signing in again in the same browser.** The new cookie replaces the one the
  controlling page uses, so its heartbeats no longer match its session.
- **Hiding the page.** With accounts enabled it gave up control 15 seconds later.

Nothing on screen said so, which left the device in the list to take the blame.
In Firefox 162:

| | v1.4.0 | Now |
| --- | --- | --- |
| Tab hidden while motion plays | Stops after 14 s, no reason shown | Still playing after 8 minutes |
| Tab closed | Stops within 15 s | Stops after 14 to 15 s, reason shown |

Chrome gave the same result for the new build. Renewals were never more than 2.1
seconds apart, although browsers slow hidden pages' timers.

Checking the build turned up a related fault that v1.4.0 has too. A page that
is hidden when it first renders, such as a browser opening behind another
window, and comes to the front before sign-in completes missed that event. It
then stayed on "Starting the core" until it was hidden and shown again. It now
checks when it is enabled.

The report also led to real device problems. With only the Handy playing,
changing the failure policy or including an unused vibrator stopped it. Every
change to a companion ended the whole run. A live run now keeps its devices.
A vibrator that drops its Bluetooth link often returns within seconds. No
keepalive was added: why a radio drops is not known, so it would be a guess.

## What a second review found

A review of the whole change before release looked for ways a device could move,
or keep moving, that v1.4.0 did not have. Each has a test that fails without its
fix. v1.4.0 passes the probes for the first three.

| Found | Now |
| --- | --- |
| After a vibrator dropped under **Stop every device**, Autopilot or Freestyle kept retrying. The vibrator prepares itself when it returns, so every device could start again with nobody asking | The mode ends with the run, and a person starts the next one |
| A run with only a vibrator waited out the minute and resumed under any policy | It ends at once |
| Under **Keep going on healthy devices**, a vibration-only start whose vibrator had just gone would have moved the stroker | The engine refuses it |
| A refill still on its way to a companion that was taken out could end the run | Its late answer is ignored |
| A vibrator that became ready while a start stopped the previous run played unlisted, so taking it out left it running | A run is named by the devices it was built for |
| Asked to stay exactly like this during a brief change, Autopilot brought the earlier motion back | The change stays |

## Not verified

- Physical feel of any motion change, and a physical radio drop with this build.
- The race detector runs in CI only.
- A live model switch between Handy models keeps the old timing for Layered and
  Simple until the next start. This predates the review and is unchanged.
