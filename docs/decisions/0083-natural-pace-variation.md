# ADR 0083: Pace variation that keeps the requested pace

## Status

Accepted 2026-12-26. Amends [ADR 0023](0023-persistent-layered-motion.md),
[ADR 0052](0052-counted-layered-phrases.md) and
[ADR 0064](0064-top-speed-reversals.md). See the
[review](../natural-motion-review-2026-12-26.md).

## Context

Several correct limits combined into motion that felt flat or ignored a speed
request:

- Strokes with unequal direction rates shared one clock, so the tightest short
  turn stretched every stroke of a phrase. Raising the setting from 40 to 74
  could change nothing.
- Smoother turns were skipped for a whole loop when any stroke cruised, and
  never reached directional motion. Of 299 scores evaluated, 228 use a
  directional rate.
- Breathing around the pace was lowered in v1.1.0 from about 10% to 3%,
  because it could only slow motion and so cost average pace.
- The sparse Cloud stream used the shortest stroke's tolerance for the whole
  loop, spending points on long strokes that did not need them.

## Decision

1. **Strokes share a slowdown only as far as they are alike.** Two neighbouring
   strokes of equal length share it fully, one twice as long shares none, with a
   straight line between. This applies to counted phrases and regions. Plain
   fields keep the physically approved rule for neighbours. The common clock
   remains only as a fallback. This replaces the paired fit added earlier the
   same day, which applied to 18 of 84 directional phrases evaluated and changed two.
2. **Turns are rounded one at a time.** Only a turn that touches a cruising
   stroke is left alone. Stroke timing is unchanged.
3. **Breathing is centered on the pace.** A new score varies by 14 around its
   setting instead of only below it, using the room left under the saved
   maximum. Saved scores keep their former meaning until their variation is
   edited. No stroke exceeds the saved maximum.
4. **Cloud sampling tolerance follows each stroke's own length:** 12% of it,
   between 0.3 and 3 points.
5. **Easing a direction for pace keeps the phrase's age.** It is the same
   motion, faster, so it no longer hides that a pattern has played for long.

## Consequences

- The person's speed setting reaches phrases that mix short and long strokes.
- A phrase's narrow and wide strokes can change relative timing.
- `pace_centered` is a new optional field of a saved score.

## Validation

The review gives the measurements: requested against estimated pace on three
device profiles, turn jerk, point counts, breathing, and an unchanged splice
rate over 1,512 edits. These are engine estimates. Physical feel is unverified.
