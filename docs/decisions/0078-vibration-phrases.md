# ADR 0078 — Independent vibration phrases and transitions

Implemented for Advanced continuous planning on 2026-12-11. Physical
acceptance remains open. Extends [ADR 0057](0057-independent-vibration-envelope.md)
and [ADR 0061](0061-model-controlled-vibration-level.md).

## Context

Changing an independent wave or pulse restarted the next cycle at the
low point. In two 86-second simulated Autopilot sessions this caused
eight drops of 15–20 percentage points at fourteen changes. All sixteen
specifications were different, yet both runs alternated the same two
shapes. Faster beats, rests, accents and unequal rises and falls require
structure within a single model decision.

## Decision

Keep one clock, one envelope per selected vibrator and one Stop path.
Advanced models can group wave or pulse beats on the existing timeline.
Every group repeats, with the same optional fields for both modes.

| Field | Semantics |
| --- | --- |
| `period_seconds` | Duration of the complete group, including its final rest, from 0.5 to 30 seconds |
| `beats` | 1–6 evenly spaced beats in the active portion, default 1 |
| `rest_percent` | 0–75% of the period spent at the requested minimum after the final beat, default 0 |
| `rise_percent` | 20–80% of each beat until its peak, default 50 |
| `accent` | `even` by default. For 2–6 beats, `first` puts later excursions at 55% of the first, `build` grows from 40% to 100% and `fade` reverses that progression |
| `restart` | A single explicit instruction to enter at the low point. The engine consumes it and leaves it out of saved target state |

The active portion must allow at least 500 ms per beat. The app rejects
invalid combinations. The accent scales the excursion above the floor.
A rest is silent only with a zero floor. The old four-field contract still
describes a single symmetric cycle. Off, steady and follow keep their old
semantics. Simple and Intermediate capability keep their level-only
contract. Simple motion with an Advanced model still supports phrases.

Only the motion engine defines the waveform. It samples beats shorter
than 1.5 seconds every 50 ms and other beats every 100 ms. This fits
the existing 64-point frame limit with room for timing offsets. The
transport continues to interpolate, fade in, quantize and enforce Max
at its original cadence. No new goroutine or transport operation is
needed.

When one active cyclic pattern replaces another, score at most 301
entry phases. Estimate the outgoing step and trend over the preceding
two seconds using the coarsest usable motor, current Max and timing
offset. Prefer matching its last step, then limit the next half-second's
largest jump, consider direction and avoid extending long plateaus.
For groups and rests, search only the first rise so the first peak
remains in the phrase. Honor the new range immediately. An explicit
restart, a new session, a return from off and a noncyclic change skip
phase matching. A repeated identical pattern keeps its original phase.
An authored lower peak or a raised floor can still cause a jump.

The engine retains up to four admitted envelopes for the current run,
including the active one. Proposals waiting for a boundary never enter
this list. Before the next decision, preview a complete cycle at two
tick offsets and report the smaller distinct step count. This also
works for lookahead generated immediately after startup. Estimate dwell
and distinct levels over at most the last 30 seconds of each pattern.
These are nominal estimates that omit startup fade, radio timing and
physical response. The model receives neither device identifiers nor
raw commands. For solo improvisation, the prompt calls attention to
repeating accents, floor, spacing and shape. User intent takes priority.
The engine never widens the requested range to manufacture variation.
For a linked stroker, the continuous planning prompt describes holds
separately for linear motion and vibration. Empty linear edits can
accompany a vibration change. A request to hold both can leave both
unchanged. The ordinary planning rule remains in use when independent
vibration is unavailable.

## Consequences

The first partial cycle can be shorter. Explicit restart is available
when the beginning matters. Levels may merge on a coarse motor, and
matching a high outgoing level can extend a plateau. Quantization
estimates inform the next decision without initiating another model
request. Actual actuator behavior remains subject to the transport,
the device, the user's limits and Stop. See the
[evaluation](../vibration-phrase-review-2026-12-11.md).
