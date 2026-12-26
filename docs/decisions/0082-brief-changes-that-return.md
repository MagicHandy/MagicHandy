# ADR 0082: Autopilot changes that return by themselves

## Status

Accepted 2026-12-26 at the owner's request for very short timing. Amends
[ADR 0050](0050-hosted-autopilot-auto-timing.md) and
[ADR 0072](0072-autopilot-timing-without-switches.md).

## Context

An Advanced planner chooses how long its motion plays before the next
decision, down to four seconds. The answer itself takes three to six seconds,
so no shorter moment was possible: a two-second dip lasted until the next
answer arrived.

## Decision

1. **A decision can end its own change.** Auto-timed Layered and Creative v2
   turns on a stroker also return `return_after_seconds`. Zero keeps the
   change. From 2 to 15 the change plays that long, varied by up to 12%, and
   the interrupted motion then comes back for the rest of the stretch.
2. **The return belongs to the decision already admitted.** It makes no model
   call, applies through the shared engine like any segment, and leaves the
   stretch's deadline alone apart from giving the returned motion at least two
   seconds. The next decision and spoken check-ins wait for it, so both build
   on the motion that came back. The returned phrase keeps its age, and the
   planner sees the brief change among its recent scores.
3. **People come first.** Motion from chat, Edge, a second opinion, Stop or a
   new run discards the return. Edge pressed during a brief change goes back to
   what that change interrupted. Pause freezes it. A chat turn that leaves
   motion alone finds the motion unchanged while it is read, and the return
   follows. Asked to keep the motion exactly as it is, the change stays instead:
   the person means what they feel while saying it. If a return cannot be
   applied, the planner decides again at once.
4. **The shortest stretch a planner may ask for is two seconds.** Its answer
   time remains the practical floor, and one decision is in flight at most.
5. **Pace guidance describes a place to return to.** A requested increase is
   the new ground. A dip that climbs back is welcome, and a slow drift down is
   not. Nothing in the backend enforces either.

## Consequences

- Contrast can be shorter than a model's answer without more requests.
- The field is required by the hosted schema wherever it is offered. A missing
  or unusable value keeps the change.
- Vibration-only and tempo-only plans, speech and local sampled timing are
  unchanged.

## Validation

Scheduler tests cover the return, its bounds, the retained age and memory, and
precedence of chat, a wish to stay, Pause and Stop. Live results are in the
[review](../natural-motion-review-2026-12-26.md). Nothing here has been felt on
hardware.
