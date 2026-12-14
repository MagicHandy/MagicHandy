# ADR 0077: Cloud starvation recovery, refill slack and visible faults

## Status

Accepted 2026-11-30 at the owner's direction. Implemented and tested in
simulation; one Cloud session on the Handy is still open (Validation).

It amends:
- the 2026-07-22 [motion pathway review](../motion-pathway-review-2026-07-20.md)
  decision that "starvation remains fail-stopped", for interactive Cloud motion;
- [HSP invariant 13](../hsp-v4-invariants.md), the Cloud refill margin.

## Context

The owner reported device motion pausing "for no apparent reason" on the
installed alpha.93 (Handy 2 Pro over Cloud REST). Their last session showed:
- **No pause from them.** The access audit holds no Pause or Stop before their
  Emergency Stop.
- **The run before an Autopilot restart had faulted.** The restart built a new
  engine, which only happens after a run that ended with an engine error.
- **No trace of the fault.** The archive kept only the final 100 seconds,
  which were healthy: every refill landed 1.4–2.2 s ahead of playback.

The mechanism, from the code and Codex's alpha.91 regression:
1. Cloud refills were scheduled to land with about 1.5 s of motion left.
2. One delivery slower than that ran the device dry. HSP `pause_on_starving`
   paused it in place.
3. The next reply reported starving, and the engine stopped the whole run on
   its next 200 ms tick.
4. Autopilot restarted motion only after its next planning call, several
   seconds later. Chat-driven or manual motion stayed stopped.
5. The UI said only Idle: the motion state omitted the stopped engine, and
   Now playing ([ADR 0071](0071-vacuglide-native-tempo.md)) never showed a
   reason. The next run's Stop then overwrote the faulted run's trace.

## Confirmed vibrator removal (December 2026)

A selected vibrator removed by Intiface produces the bounded event
`device_removed` and an explicit `vibrator_disconnected` fault if the
session must stop. A lost socket produces a separate `session_failed`
event. A playback buffer that runs dry still uses starvation recovery.
The distinction comes from the binding that lost the device. It does
not depend on a user label, server message or matching a raw error string.

The existing continue-healthy policy preserves a running linked engine
across edits after that removal. Its owner identity stays tied to the
original selection until the run ends or another selection replaces it.
The transport itself immediately rejects the old binding. A scalar-only
edit that encounters removal cannot report success. No hot rejoin, change
in saved policy, automatic reconnect or unconfirmed acknowledgement is
introduced. See the [reproduction and trace review](../linked-vibrator-removal.md).

## Decision

1. **More slack for Cloud refills.** Interactive Cloud refills aim to land
   with 2.5 s of motion left, up from 1.5 s.
   - The trigger adds one dispatch tick and the slowest recent round trip,
     capped at one second.
   - The edit lead keeps its 2 s interactive ceiling. Clock-locked media keeps
     its own 10 s lead.
   - Retarget latency rises by about a second, because a change splices in
     after the buffered motion.
2. **A brief starvation no longer ends an interactive run.** This applies when
   the owner pauses on starvation and can read its own playhead, as Cloud REST
   does.
   - The first starving report of an episode reads HSP `current_time` and
     re-anchors the engine clock to it.
   - The anchor uses the moment the read was sent, so the engine can be at or
     slightly ahead of the device, never behind it. Ahead only means the next
     refill comes a little early.
   - The run timer and Autopilot's session clock stay continuous.
   - If the read fails, the clock is left alone, which errs the same way.
3. **The old fail-stop remains wherever resuming is not safe or not known:**
   - an episode lasting more than 4 s;
   - a fifth episode within one minute;
   - a playhead more than 30 s from the engine clock;
   - a device that reports paused, stopped or not initialized. A paused device
     was paused by someone else, so refills must not resume it.
   - clock-locked media, which would otherwise trail its video;
   - linked multi-device sessions and Browser Bluetooth, whose state arrives
     separately from each refill. In linked sessions, independent vibration
     envelopes size their lookahead/refill trigger from the linked transport's
     interactive refill margin (up to 5.5 s / 128 points) so Cloud latency
     spikes do not starve a local vibrator ahead of the primary, and `FanOut`
     lets the opted-in Intiface vibrator complete its bounded silent grace
     window (`"starving"` → `"starved"`, enforced strictly at the 750 ms
     deadline) before latching as `"starved"`.
4. **Faults are named, shown and kept.**
   - When the engine ends a run itself, it records the cause as a stable
     kind: starved, device paused, device stopped, device unavailable,
     delivery failed, frame rejected, stroke range failed or output failed.
   - The server keeps the latest fault beside the motion state, across the
     engine being replaced, until a later run or a Stop supersedes it. A
     recovery reached from a request archives its fault after releasing the
     engine, so an Emergency Stop also remembers the fault the stopped engine
     held. That fault arrives settled if it is archived after the Stop.
   - Now playing and the status pill show "Stopped on its own" with the reason
     and time. While motion is unavailable, for example after a restart before
     a Bluetooth device reconnects, Now playing still explains an unsettled
     fault and the state reads Unavailable. A run that starts after a fault
     notes the restart for three minutes. The notification center records each
     fault once, at the time the fault happened.
   - Chat shows the same reason and time above the composer while the fault
     is active.
   - The on-screen record is persisted under
     `diagnostics.motion_fault_view.v1`, so a fault that nothing had settled
     when the app closed is shown again after it restarts. The time gains its
     date when the fault is from an earlier day. A settled fault is not
     restored, since no surface shows it once no run is live.
   - The faulted run's trace is archived under
     `diagnostics.last_motion_fault.v1` and served at
     `GET /api/traces/last-fault` (host only), so the next run cannot
     overwrite it.

## Consequences

- Live changes over Cloud land about a second later.
- One late refill now costs a short pause of the device, not the run.
- Persistent or recurring starvation still stops, now with a reason on screen.
- Other faults (a failed delivery, a device that stopped) still end the run.
  Autopilot restarts on its next decision as before, and the UI now says why
  it stopped.

## Validation

- `internal/motion`:
  - re-anchor and continue, with the timer continuous;
  - the persist limit, the recurrence bound and the implausible-clock bound;
  - paused, stopped and no-capability owners still fail-stop;
  - a failed read keeps the clock;
  - the next start clears the fault;
  - the refill lead and its latency cap.
- The Cloud refill regression runs through the production encoder at 25% pace
  and delays the eighth active append. The table gives the margin at
  acceptance:

  | Injected delay | 1.5 s margin (alpha.91–93) | 2.5 s margin |
  | --- | ---: | ---: |
  | 1.0 s | +504 ms | +1,566 ms |
  | 1.8 s | −296 ms, run stopped | +766 ms |
  | 2.4 s | not measured | +166 ms |
  | 3.2 s | not measured | −634 ms: one starve, one re-anchor, later minimum +1,030 ms, still running |

  Emergency Stop still cancels a held append.
- `internal/transport`: the Cloud capability, the 2.5 s margin and the
  `current_time` read.
- `internal/httpapi`: the fault in the motion state, the archive route,
  settling on a later run and on Stop, a recovery fault archived after a Stop
  arriving settled, an active fault restored after a restart, a Stop-settled
  one not restored, and an invalid record ignored.
- Frontend: the Now playing fault state, also while motion is unavailable, the
  restart note, one notification per fault at the fault's own time, the chat
  note until the fault settles, and the date on a fault from an earlier day.
- **Hardware (open).** One Cloud session on the Handy with induced Wi-Fi delay
  should confirm three things:
  - the Handy reports `play_state` 4 (starving), not 3 (paused), while paused
    on starvation;
  - it resumes when the next refill lands;
  - `current_time` agrees with the re-anchored engine clock within a few
    hundred milliseconds.

  If it reports 3, this build still fail-stops as before, and the fault is now
  named on screen.
