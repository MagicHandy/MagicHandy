# Linked vibrator disconnection

> Amended 2026-12-26 by [ADR 0081](decisions/0081-live-runs-keep-their-devices.md):
> **Keep going on healthy devices** is now the default; under it a vibrator
> that returns within a minute resumes its run, and a new run can start without
> it. The evidence below is unchanged.

## Evidence

A v1.3.1 Windows Autopilot session linked a Cloud REST Handy to an
Intiface vibrator with two motors. The application recorded
`device_unavailable` after 52.153 seconds. All 49 running refills reported
HTTP 200. Median latency was 315 ms, p95 357 ms and maximum 594 ms.
The last archived motor event was an acknowledgement 156 ms before the
fault. There was no coverage loss or rejected scalar command in the
retained window.

Intiface recorded a Bluetooth disconnect followed by `DeviceRemoved`
103 ms after its last pair of motor writes. The Intiface WebSocket
remained connected. The linked transport's summary reduced the lost
binding to `stale`, and the UI used its generic device error. The
recovery Stop recorded HTTP 200 for the primary and an unconfirmed
combined result. A removed device cannot acknowledge a new Stop.

The radio's reason for disconnecting is unknown. An earlier long
session sustained comparable command traffic. No pacing, smoothing,
strength, stroke geometry, retry timing or buffer limits were changed.
A real removal still ends participation immediately. The starvation
grace period cannot make a disconnected device safe to reuse.

## Behavior

- The vibrator records a bounded `device_removed` event only when
  Intiface removes the current selection. A lost Intiface session records
  `session_failed`. Neither event records device names, addresses,
  credentials or untrusted server text.
- When a removal requires stopping the run, the engine publishes
  `vibrator_disconnected`. The same cause survives a health poll or
  a failing append. Chat and Now playing explain which output was
  lost. Chat links to device settings.
- **Stop every device** remains the default. Under **Keep going on
  healthy devices**, an established linked run retains its engine after
  the vibrator leaves or the Intiface session fails. A subsequent edit
  can still change the healthy participant. Previously the lost selection
  changed the engine key, so admission tore down the surviving run and
  tried to construct a fresh one with the missing device.
- A vibration-only or tempo-only edit racing retirement reports the
  absent recipient. The retired binding cannot send an append, play on a
  reconnected device, pollute a replacement device's diagnostics, or stop
  a newly selected binding. A new run must pass the normal readiness
  checks. Emergency Stop retains its existing reach.

## Verification

The loopback test uses a fake Handy and the simulated two-motor Intiface
device. It waits for acknowledged output before sending the removal on
the open WebSocket. It checks the fault archive, transport Stop, continued
retargeting under the alternate policy, stale binding rejection and
reselection. The targeted race tests also cover the existing starvation
grace. The review server loads a synthetic active notice with motion
simulation enabled. It never connects to the physical devices.

```powershell
go test -race -count=10 -run '^Test(VibratorRemovedFencesOldBinding|VibratorSessionFailurePreservesLinkedRunEpochWithoutDisconnectFault|LinkedVibratorRemoval|LinkedVibratorSessionDrop|LinkedVibratorSurvivesTransientStarving|VibratorGraceBoundary)' ./internal/transport ./internal/httpapi
npm --prefix web run test -- src/components/NowPlaying.test.tsx
```

A local timing-only CSV export is retained outside source control on the
review host. Physical Bluetooth stability has not been verified.
