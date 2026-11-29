# Edge controls and Now Playing review

Gemini 4 Neon at xhigh and Claude Opus 5.5 reviewed the Edge changes and
the surrounding app from a clean source snapshot at `fe9ddb1b`. The review
covered mode switching, chat and hands-free input, device dispatch, phone
control, provider scheduling, persisted preferences, and the playback display.
Private session data was used only for the maintainer's local replay.

## Edge controls and the broader app

- The mode scheduler could wait for a user-control lock held by a mode
  switch that was waiting for the scheduler to exit. Both autonomous Edge
  and Pause reproduced this with a deterministic gate. They now yield to
  the user before recording any intent. A rejected autonomous action also
  respects the running scheduler's retry interval.
- A literal chat Stop previously reached a narrower set of devices than
  the red Stop button. A model-selected Stop could also leave older work
  valid. Both paths reach the common emergency dispatch. Tests include a
  separately connected Handy, a simulated Coyote, a failed acknowledgement
  and a superseded reply.
- Exact Pause reaches the reversible button during eligible Advanced
  playback, even while an earlier reply is still generating. Repeated Pause
  leaves the same hold in place. Conditional wording still goes to the
  model. The hands-free recognizer can hear another phrase while the model
  answers. An interrupt returns recognized, unsent earlier requests to the
  draft. Phone chat uses the same backend admission checks.
- A browser disconnect after admission used to cancel exact Pause, and an
  older chat edit could still win a race for the same playback stream. The
  admitted operation now keeps a bounded lifetime tied to the controller
  and stream. A pending model edit checks cancellation under the engine's
  plan lock. A newer manual edit, controller takeover, chat switch or Stop
  still takes precedence. Two exact Pauses that arrive before the first
  device acknowledgement now produce a single device operation. Both
  retain the reversible hold. Reaffirming an Autopilot-authored Pause
  preserves its authorship and original Return destination.
- A queued change to Autopilot timing previously resent a stale value for
  its Edge permission. Timing saves now omit that field. Keyboard tests
  cover Num Lock off in selectors and radio groups, native button activation,
  and Ctrl-click and Ctrl-scroll. An extra keypad Return after the last hold
  ends no longer activates an unrelated button left focused before the hold.
  Opus 5.5 Max also caught accidental activation after a trackpad scroll
  and on a focused hands-free mic when Return was unavailable. Scrolling
  now preserves the keypad sequence while cancelling a solo modifier.
- A failed speculative nudge no longer prevents preparing another choice
  for the same hold. A provider failure waits five seconds before another
  speculative attempt at the same inputs. An explicit button press can
  query immediately, and preemption by chat frees the preload for retry.
  Preloading uses the capability of the model actually
  answering the button. A restarted return planner receives the accepted
  holding pace and its latest applied feedback. Narrowing live limits also
  updates the pace range and the Return destination shown by the controls.

Signed-in Terra completed 216 of 216 steps across three runs of the four
motion modes. In the closing run, exact Pause took 1–7 ms with zero model
calls. Conversational requests for stillness took 2.04–2.78 s and one
completion. These timings cover the app's chat handler and simulated
device receipts. Both local Gemmas also passed their three ordinary-chat
and Stop cases.

## Now Playing

The previous drawing animated toward its latest sample for 130 ms after
each observation arrived. A cache shared for the full 125 ms observation
interval could also repeat a snapshot for the next tick. Two browser
subscribers each received 11 duplicates in 56 intervals in the baseline
capture. With a shorter sharing window, both subscribers shared the same
56 subsequent observations and received zero duplicates. Median delivery
cadence stayed at 125 ms.

The browser now interpolates the accepted position commands at its display
refresh rate. The engine supplies up to 375 ms ahead of its transport-aligned
clock and 120 ms of recent history for the scanning bar's trail. Each
window has at most 40 points. At its endpoint the drawing freezes until
fresh evidence arrives. The engine owns the clock, command selection and
dispatch. The browser only draws. Position controls, motor-only readouts,
reduced motion, stream replacement, Emergency Stop and dormant tabs have
separate test coverage.

The linked-device list and the drawing's accessible description use the
same rounded position as the visual readout. In a five-second Handy 2
browser capture with a companion motor row, the old list agreed with the
drawing on 172 of 651 frames. Its 95th-percentile discrepancy was 24
percentage points. The revised list agreed on all 650 frames. The extra
device row was supplied by the browser fixture. Motor readouts keep each
output's own commanded level.

Pause also wakes passive viewers when the backend reaches the paused state.
Over 16 requests at different phases of the 125 ms observation interval,
median time from sending Pause to a second local client's paused observation
dropped from 80 ms to 6 ms. The longest in those runs was 137 ms before and
25 ms after. The test used the transport simulator and exercised Resume
between pauses.

Chromium recorded the rendered SVG carriage every display frame on Windows.
Each simulator run used a 15–85% stroke window, started at 72% pace, entered
a moving Edge hold, and finished with Pause. The Handy 2 and generic display
also used reverse direction. The reference trajectory comes from the timed
points in that same run's successful transport receipts. All three drawings
held still after Pause.

| Drawing | Best-fit display lag, before → after | 95th-percentile position error, before → after |
| --- | --- | --- |
| Original Handy carriage | 163 → 8 ms | 42.09 → 1.98 percentage points |
| Handy 2 dot display | 181 → 7 ms | 48.42 → 1.77 percentage points |
| Generic linear scanning bar | 178 → 7 ms | 48.82 → 1.72 percentage points |

All 3,692 frames in the final comparison were within three percentage points
of the accepted path. An earlier run measured 6–7 ms of lag across the three
drawings. The generic comparison selected the production Intiface artwork
in the browser while retaining the simulator's acknowledged position stream.

A change of direction preserves the orientation of previously accepted Handy
and Intiface points until their handoff. The Ultra chooses direction when
sending a GoTo. Its position display waits out that interval. A device that
retires from a linked run also loses its position graphic when it was the
last remaining position output.

A separate running reversal test compared the first second after changing
direction with the orientation in effect when each point was accepted.
The 95th-percentile screen error was 1.88 points for the Original Handy
and 1.79 points for the generic display.

The Handy millimetre readout can reuse its validated startup geometry. In
the installed Handy 2 Pro trace, the full stroke covered 5.00–119.66 mm.
The new conversion gives 84 mm and 105 mm at the two distinct stationary
readings, matching the reported 84.00 mm and 104.67 mm after rounding. A
connection without calibration uses labelled nominal model travel. The API
specifies millimetres for the absolute slider and stroke coordinates.
[Handy API v3 schema](https://www.handyfeeling.com/api/handy-rest/v3/docs/spec.yaml)

A local replay used 8,847 accepted position commands from 393.7 seconds of
recorded Handy 2 Pro Cloud playback. Across 32 combinations of observation
and display phase, the old display model averaged 22.39 percentage points
of stroke error and the clocked model averaged 0.18. The replay used the
same playback clock and zero added browser transit in both cases. A
hypothetical 20 ms clock offset increased the new result to 4.13 points.
The installed trace contains stationary startup checks and command
receipts. No continuous encoder measurements were available during the run.

## Product ideas

Neon suggested letting hands-free control phrases interrupt slow replies.
The exact Pause comparison above exercises that change. Both reviewers also
suggested an offline pace ladder or a timed arithmetic fallback for
Gentler/Faster. Either would trade model-selected nudges for predictable
offline latency. The current controls keep the owner's model-selection
preference. Opus suggested reducing idle event traffic. A useful trial
would measure idle CPU and bytes with two subscribers together with the
latency of the first visible movement after Start.

Opus also suggested giving each linked position device its own playback
window and explicit validity time. This would let the list show different
accepted paths when two transports retire or hand off at different times.
It would add a window per participant to the observation payload. A paired
run with independently recorded device feedback would provide a reference
for deciding whether the added detail improves accuracy.
