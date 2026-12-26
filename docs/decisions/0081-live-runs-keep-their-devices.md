# ADR 0081: A live run keeps its devices, and a dropped vibrator can return

## Status

Accepted 2026-12-26 at the owner's request. Amends
[ADR 0045](0045-device-inventory-and-linked-sessions.md),
[ADR 0047](0047-intiface-vibrator-output.md),
[ADR 0054](0054-named-handy-connections.md) and
[ADR 0077](0077-cloud-starvation-recovery-and-visible-faults.md). See the
[review](../natural-motion-review-2026-12-26.md).

## Context

Any change to the playback set or to the failure policy stopped every device.
With only the Handy playing and an unreachable vibrator in the list, choosing
another failure policy or including the vibrator stopped the Handy, and the
second choice also blocked the next start. Excluding, removing, disconnecting
or choosing a companion again ended the whole run as well.

Drops can be brief. A Bluetooth vibrator often comes back within seconds. It
then had to be chosen again by hand and could not rejoin the run.

## Decision

1. **The saved list describes the next start. A live run keeps the devices it
   started with.** A device added meanwhile joins at the next start, and the
   app says so. A device the run does not drive can be changed freely.
2. **Taking a companion out stops only that companion.** This covers exclude,
   remove, disconnect and choosing another device. Its Stop is a fault Stop,
   which also zeroes electrical output. The run still ends when its clock (the
   first included device) leaves or changes its connection, when no other
   device is playing, or while it is starting. Leaving marks the device out
   first and stops it afterwards, so a companion that answers slowly never
   holds up Emergency Stop for the others. A refill that was still on its way
   to that companion cannot end the run when it fails.
3. **A changed failure policy applies to the live run** and stops nothing.
4. **Keep going on healthy devices is now the default and also covers starting
   and resuming.** A companion that is not ready or fails to start is left out.
   The run clock must start. **Stop every device** remains available as an
   explicit option and still requires every included device. A run that plays
   vibration alone still needs its vibrator: no other device ever takes its
   place.
5. **A dropped vibrator is remembered while the Intiface session lasts.** When
   the same device returns, it is claimed and stopped and is then ready for the
   next start. A different device is a person's choice.
6. **During a run it may resume by itself for up to a minute, under Keep going
   on healthy devices only.** The owner keeps the run's clock and frames and
   sends nothing. A device that returns in time rises from zero over two
   seconds to the level the run has reached. Stop and Pause end the wait, and a
   suspension that Stop left stays in force. After a minute it leaves the run.
7. **A vibrator that comes back never starts motion.** Where its loss ends the
   run, under **Stop every device** or as the only device playing, the mode that
   was driving it ends as well. Autopilot and Freestyle retry after other faults,
   because other devices return only when a person reconnects them. A person
   starts the next run, and the vibrator is ready for it.

## Consequences

- This replaces "changing participation or policy stops the current run" and,
  for a vibrator within its minute, "a reconnected device cannot rejoin".
  Strokers and the Coyote still never rejoin: a stroker may rest anywhere on
  its rail, and electrical output needs a deliberate start.
- A vibrator that is switched off and on again within the minute resumes under
  the default **Keep going on healthy devices** policy. **Stop every device**
  never waits, and neither does a run whose only device is the vibrator.
- After a vibrator is lost under **Stop every device** (or as the only device
  playing), Autopilot or Freestyle has to be started again, as before.
- Changing credentials of a connection method the Handy does not use, or the
  Intiface address when no playing device uses it, no longer stops motion.

## Validation

Transport tests cover the return, its rise, the minute's end, a late return,
Stop, emergency Stop and Pause while away, a replacement device, leaving
during a run and during a start, a refill that fails after its device left, and
a policy change with a device missing. Engine and mode tests cover a lone
vibrator that drops, a vibration-only run without a vibrator, and modes that end
with the run that lost one.
A server test holds a leaving companion's Stop open and checks that Emergency
Stop still reaches the Handy at once. Another returns a dropped vibrator and
checks that nothing starts until a person does. Others apply every device action
to an unused vibrator, reachable and not, and to a companion, and check that the
Handy receives no Stop, keeps its engine and accepts the next edit. They use the
Intiface simulator and a fake Handy. No physical radio drop has been tested with
this build.
