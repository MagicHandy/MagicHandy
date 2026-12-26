# MagicHandy Risk Register

## R42: Motion-driven VacuGlide air

Level: Medium, open until hardware calibration (2026-11-12)

With the person's permission, chat and Autopilot may open the VacuGlide's
stroke valves ([ADR 0071](decisions/0071-vacuglide-native-tempo.md)). Drawing
air out tightens and lengthens the stroke. Nothing measures the air, so the
effect of a step is open-loop and unknown on hardware.

Mitigation:

- The permission is off by default, on the VacuGlide's page.
- Steps happen only while a session plays, at most three either way from
  where it began, inside the existing 12 per connection. A model step is one
  or two at a time.
- Each step opens one valve for 300 ms. Stop closes both valves, and nothing
  changes the air after Stop.
- The model is told the steps are relative to how the person set the device,
  and its reply cannot claim a change it did not make.

Residual risk: without calibration, three steps may tighten more or less than
expected, and air already drawn out stays after Stop until the person changes
it.

## R41: Autoblow cloud-only Stop

Level: High, accepted at the owner's direction (2026-11-11)

The Autoblow Ultra and the VacuGlide take commands only through Autoblow's
cloud ([ADR 0069](decisions/0069-autoblow-cloud-devices.md)). Stop travels the
same way, so it needs the person's internet connection and Autoblow's servers.
The VacuGlide's target-speed mode has no keepalive: if MagicHandy exits
uncleanly or loses the cloud, the motor keeps its last speed until the device
is switched off or its own four-hour limit stops it. While online, the devices'
buttons are sent as events, so they stop motion only through MagicHandy.

Mitigation:

- Emergency Stop reaches every connected Autoblow device beside the engine's
  Stop, whether or not it plays. A command still on the wire after 300 ms is
  canceled, and Stop is sent again 750 ms later in case the cloud applies it
  late.
- Commands are fenced by a generation and sent one at a time, so nothing
  queued before Stop follows it.
- A frame that runs out stops the VacuGlide's motor at once.
- Closing the app stops connected devices.
- A health read every five seconds marks a device that left online mode as
  lost and ends its run.
- The Ultra's pause button and the VacuGlide's mode button run Emergency Stop.
- The device pages say that Stop needs the internet and Autoblow's cloud, and
  to switch the device off when either is down.

Residual risk: a lost connection, an Autoblow outage or a crash leaves a
VacuGlide running at its last speed and an Ultra at rest or finishing its last
move. Stop latency is one cloud round trip and is unmeasured on hardware.
Valve steps are open-loop: nothing reports the air in the sleeve.

## R40: Hidden desktops acting for their phone

Level: Medium

A hidden desktop tab held by its phone remote stays awake and keeps carrying
out commands: its paired video, chat replies and speech continue with nobody
in front of that tab, using command tickets the phone's renewals issue.

Mitigation:

- the hidden tab never renews anything itself; it acts only with tickets from
  the phone's live-lease renewals, which carry the R39 admission, so it loses
  device authority within 10 seconds of the phone going quiet and the session
  stops with the lease at 15 seconds
- background observations never renew a lease, protected or local, and a tab
  that hides without a phone watches its lease for at most 15 seconds
- phone commands keep their one-shot claim, ten-second expiry, Stop-sequence
  fencing and the desktop's own control admission; the phone shows that the
  desktop is in the background and that locking the phone ends the session
- Browser Bluetooth still disconnects when its tab hides

Residual risk: a browser that freezes, discards or throttles a background tab
can stop it mid-command; a muted paired video's sync can lapse after several
minutes in the background, which stops its motion. See
[ADR 0056](decisions/0056-hidden-desktop-acts-for-its-phone.md).

## R39: Phone-sustained sessions and phone Edge

Level: Medium

A phone remote in front renews a hidden desktop's control lease, so it now
holds the dead-man's switch. A phone left open on a table keeps a session
going with nobody watching the desktop, and Edge from the phone acts without
the desktop tab that used to carry every remote intent.

Mitigation:

- renewal needs remote-control permission, an active login and grant and the
  same desktop account as the live controller; it never claims control, issues
  command tickets, crosses a Stop or handoff, or revives an expired lease
- only a visible remote page renews; a locked or hidden phone stops renewing,
  and the session then stops within about 15 seconds as before; keepalives do
  not extend login idle time, so idle sign-out still ends a forgotten phone
- phone Edge and Return need the same admission plus the current Emergency
  Stop sequence, share the desktop's server path and plan guards, and are
  audited under the phone's login; Stop stays public on both listeners
- other accounts see no session details

Residual risk: a phone kept awake and open sustains a session as long as it
stays signed in. Physical latency of phone Edge over WAN is not measured. See
[ADR 0055](decisions/0055-phone-remote-keepalive-and-edge.md).

## R38: Holding override intent ordering and physical delay

Level: Medium

An older model reply or scheduled return could overwrite a newer holding/Stop
intent. Motion command receipts, mode generations, cancellation and engine
plan-ID guards fence these operations. Repeated Edge is idempotent; Return is
separate. Stop clears the override, a lost transport latches recovery off, and
model errors retain a manual hold. A qualified Advanced chat turn suspends
the countdown while its answer is pending. The remaining time resumes after
a readback or pace edit. An ambiguous correction holds for clarification.
Other chat configurations and newer limits revoke automatic return.
Current engine snapshots reconcile changed plans before exposing holding state.
A chat reply that Edge cancels says Edge interrupted it, or once saved that Edge
canceled its motion and speech, and its failure record names `edge` rather than
a settings change or Emergency Stop.

The displayed hold ID fences pace buttons and Return against a different
hold. A still hold requires an explicit resume. One-use feedback belongs to
the active chat and its clear operation checks the note revision. Desktop
shortcuts yield to focused text entry, ignore key repeat, and cancel pending
modifiers on focus loss. Hands-free listening leaves them available. Escape and the mounted Stop keep their independent
paths.

Preloaded pace choices contain candidate numbers only and are tied to the
current hold, plan, model, chat and Stop sequence. The pressed direction and
its valid bounds are checked on the server. Only an applied adjustment enters
that chat's history. Pause, Return and Stop remain available during inference.

An autonomous Edge or Pause requires the saved opt-in, a qualifying motion
planner, the original running plan and the same Autopilot generation at
dispatch. Edge is offered only with a planner that can plan the return; the
Decisions planner is offered Pause alone. The offer, the decision and the
dispatch read the same saved settings. Revoking permission discards prepared
work. A scheduled Pause cannot resume itself. A control that fails keeps
Autopilot's retry delay unless newer intent replaced it. Autonomous choices
are recorded as mode events and do not add evidence of a human press.

An accepted Edge command cannot erase device-buffered points. The UI explains
that queued motion may briefly continue and retains the independent Stop
control. Compiled transition tests and visual review do not establish physical
comfort or latency. Hardware feedback is required before release; see the
[holding review](edge-hold-review-2026-10-23.md).

## R37: Counted Layered intent and reach-edit transients

Level: Medium

A plausible reply or valid motion schema does not establish the requested
counts, typical endpoint coverage, or preservation of unrelated pace. A narrow
new stroke can also give a joining stroke too little time if its remaining
travel is inferred from the new width alone.

Mitigation: hosted counted phrases supply explicit semantic turn pairs to the
existing fitter; bounds, counts and seams validate atomically. Typical turn
coverage supplements whole-loop extrema. Phrase reach splices account for the
actual remaining distance and are bounded by the old/new legs' selected peaks,
with an old-pair completion when needed. Real-model tests assess actual edits,
retain wrong selections, and render accepted plans and fake transport output.
Local prompt/schema and ordinary field behavior remain separate. No prose
classifier or deterministic language correction is introduced.

October 23 follow-up: changed Layered grammar can join a nearby authored turn
with a monotone C2 stroke rather than crossfading independent oscillators. The
search rejects interior braking shoulders and retains selected pace bounds;
active blends and infeasible joins keep the existing fallback. The tested
counted cases lose their four spurious small reversals. The
[follow-up review](motion-smoothness-review-2026-10-23.md) retains every candidate
and fallback and separates numerical results from physical acceptance.

The later slow-turn review reproduced obsolete regional timing surviving a
field-to-phrase replacement, and velocity steps in low-speed whole-percent
output. Hosted timing-scope guidance and bounded buffered velocity refinement
are proposed; local prompts and immediate transports are unchanged. A separate
shorter-turn profile remains experimental. The user deferred physical testing:
the [documented A/B and Stop checklist](layered-slow-turn-review-2026-10-23.md#physical-acceptance-required-before-the-next-update)
must pass before the next update includes these motion changes. Lower sampled
velocity error does not establish smoother carriage movement.

Expanded response testing also found one autonomous band violation and a
historical failed request leaking into a later partial edit. Hosted guidance now
distinguishes human restrictions from model-selected coverage and applied
state from historical intentions. The [response-depth review](model-response-depth-review-2026-10-23.md)
records 106/106 final focused checks, retained failures and known local-model
misses. This is finite semantic evidence, not a guarantee that prose restrictions
become hard engine limits. Saved motion limits remain authoritative.

October 24 physical acceptance supersedes the unaccepted sampler above: the
maintainer preferred sparse D and confirmed the final production slow/compound
runs and Stops. The [review](cloud-sampling-review-2026-10-24.md) records all
29 runs, rejected variants, corrected speed comparison and remaining turn
hesitation. A bounded scale-aware policy applies only to a single Original
Handy Cloud generated path. Extra velocity refinement remains test-only;
multi-device, other profiles/transports, media and transition fits are unchanged.

Remaining limits: model intent is not guaranteed by a finite fixture. Some
count/order changes can still use the general transition, and commanded endpoints do
not establish physical carriage reach. Acceptance covers the tested Original
Handy Cloud fixtures, not every count/order change. See [ADR 0052](decisions/0052-counted-layered-phrases.md)
and [the evaluation](layered-range-review-2026-10-23.md).

On November 17, a short local Granite 8B chat started simulated motion when
asked to acknowledge a future pattern and stay idle. Its reply also described
the simulator as idle. The explicit text-only path issued zero commands. The
multi-turn harness records both the admitted motion action and the reply, and
scores a start on an acknowledgement request as a failure. Longer-history
recall improved, while prospective definitions remain a distinct intent risk.
[Local and hosted motion request review](motion-request-quality-2026-11-17.md)

In the November 18 default-model comparison, local E4B and 12B each went
from zero to two exact applications of delayed corrected cues in two cases.
E4B still changed a Creative loop on one exact-hold request and could read a
newly restated definition without reliably applying it under context pressure.
Both Gemmas missed a single-endpoint edit after translating a band. Terra
once reapplied a previously described range during a speed-only update.
[Measured defaults and context limits](default-model-motion-review-2026-11-18.md)

In a retained-history replay, a short request for more pace at the saved
ceiling sometimes changed the active layers or counted phrase. The hosted
speed-only grammar accepts one control and uses the ordinary saved-limit
validator. Live chat also gets the last distinct commanded pace in this run
when asked to restore it. The release comparisons exercise both the original
E4B regression fixture and the setup-selected GGUFs. [Installed-history
measurements and remaining errors](installed-chat-replay-2026-11-18.md)

## R36: Local port denial and ambiguous startup ownership

Level: Medium

An occupied or Windows-reserved local port can prevent the control UI from
starting. Blind port scanning, reusing an unrelated service, or launching two
backends for one data directory would make recovery unsafe or misleading.

The October 20 first pass binds bounded local alternatives and holds the winning
sockets before constructing application services. Explicit fixed addresses,
custom saved ports and hosted network deployments stay strict. A per-profile
OS lock and fresh identity proof prevent duplicate runtime creation and stale
or unrelated endpoint reuse. Private Windows ACLs/Unix permissions protect the
identity record; diagnostics never export its token. Launchers use the verified
actual URL and preserve a process when readiness cannot be confirmed. Reports
retain native error codes without raw errors, keys, settings, paths or chat;
unwritable profile storage falls back to a private temporary report. The standard
diagnostic report includes the current and retained startup records. HNS and
system reservations are never reset automatically. See
[ADR 0051](decisions/0051-local-startup-recovery.md).

Remaining limits: hosted-instance browser rediscovery and legacy builds without
the identity protocol are not automatically reused; Windows reservation/service
inspection and a degraded optional-remote mode are deferred. Error 10013 alone
does not identify HNS as the cause. Simulator and local socket tests do not
establish behavior under every endpoint-security policy.

## R35: External Autopilot planners choosing and preparing their timing

Level: Medium

October 26: rich generated contexts were rejected by the typed-message limit
before inference. They now use the complete request budget. Consecutive failed
motion decisions are visible separately from deliberate holds, and spoken
check-ins retain their generating provider/model. A 12-turn hosted replay
confirms autonomous development while preserving counted motifs and explicit
holds; a second model's unavailable responses are retained as failures. See
the [follow-up](autopilot-admission-review-2026-10-26.md).

With Auto timing on, a hosted planner sets how long each stretch plays. A model
could keep one pattern far longer than the person wants, settle on one length,
or choose short horizons that raise request volume and plan usage. It could also
read an old remark as a reason for a long or short stretch. A prepared decision
is planned up to a whole stretch before it applies, so anything that changes
during the stretch without an interruption is not in its context, and each
interruption discards one prepared call.

Mitigation:

- Auto timing is off by default, honored only on a hosted planning route, and
  offered only there; local planners keep the sampled window because Gemma 12B
  settled on one value in measured sessions
- the backend keeps the deadline: it varies the model's value by up to ±12% and
  clamps it to 8–300 seconds, so the worst case is the fastest fixed level's
  floor of 7.5 calls per minute
- the prompt gives the Motion change rate window as the reference for an
  ordinary stretch and lists the planner's recent horizons as observations;
  nothing text-matched decides a length
- a prepared decision's facts and chat ages are projected to its deadline; chat
  activity, settings changes and Stop discard it, and the generation fence
  rejects a late result. Local planners never prepare, so chat keeps their
  single model slot
- a chat turn still brings the next decision forward, and a missing or invalid
  horizon falls back to the sampled window; hosted failures still hold without
  repair or local fallback

Residual risk: simulated sessions are small, neutral and transport-free. Plan
usage under long sessions, other hosted models and physical feel are not
established. See [ADR 0050](decisions/0050-hosted-autopilot-auto-timing.md).

## R34: Vibrator output through a shared Intiface connection

Level: High

A vibrator keeps its last level until it is told otherwise; the Coyote, by
contrast, stops within 0.1 s of its last packet. A level the user did not
choose, or output that continues after Stop or after MagicHandy stops
responding, could cause an unwanted sensation. The vibrator also shares one
Intiface connection with a linear actuator, so a fault in one path could
reach the other.

Mitigation:

- the user owns Max (default 40%), which caps every output and is rechecked
  at write. With model control on, the model chooses a level beneath it under
  ADR 0061 (Simple/Intermediate glide; Advanced envelopes in % of Max), but
  cannot raise Max, change participation or lift a Stop pause. A capability choice, local or on a connection such as LM Studio, is
  not proof of model quality; Simple remains the default for the local model and
  new compatible servers, and the tested 12B model is recommended only through
  Intermediate
- Pause, Stop, coverage loss, the end of Test, exclusion and removal send an
  explicit zero; Stop adds `StopDeviceCmd`, and generation fencing keeps any
  older `ScalarCmd` from following a Stop
- Emergency Stop closes write admission and sends `StopAllDevices` on a live
  session whatever the engine and selections are. It also suspends the
  vibrator, and an unconfirmed stop fails the session
- a fresh manual chat request may lift that suspension under
  [ADR 0061](decisions/0061-model-controlled-vibration-level.md), as can
  Resume now or reselection. Permission binds the same selection and control
  generation; questions and autonomous work cannot use it, and a failed
  dispatch suspends again without undoing newer controls. Removing the
  per-session arming step is accepted: a vibrator in playback vibrates at the
  model's level under Max when a run starts
  No model-selected strength or language rule grants this permission
- a watchdog stops a stalled pacer and allows only silence until the run
  stops, and a stalled pacer stops the keepalive so Intiface's own watchdog
  stops the devices too
- a rejected or missing response faults only the owner that sent it, socket
  loss faults both, and one device cannot hold both roles
- raises and Test need the controlling host and the current Stop sequence,
  and are refused after any Stop, selection or session change
- independent scalar edits share the engine clock and Stop admissions; stale
  replies, retired recipients and canceled decisions cannot restart an output
- unavailable vibrator-only sessions expose a reply-only continuous contract;
  validation enforces the same restriction without constrained decoding. Tier
  changes retire prepared work and repair offers; output arming stays human-owned
- simulation covers the protocol; automated tests never reach hardware

Residual risk: physical acceptance is still needed for each of these:

- Stop-to-silence time
- whether Intiface stops the toy on a core crash, a missed ping or radio loss
- playback when Intiface Central reports no ping timeout: the row says so,
  but playback is still allowed
- radio contention beside the native Bluetooth worker
- the feel of each profile

See [ADR 0047](decisions/0047-intiface-vibrator-output.md) and
[intiface.md](intiface.md#vibrator).

## R33: Electrical stimulation output (DG-LAB Coyote)

Level: High

A Coyote applies current through electrodes on the body. Wrong placement, a
strength the user did not choose, output that continues after Stop or after
MagicHandy loses control, or a ceiling that silently disappears could hurt
someone. Unlike a stroker, the effect of a level depends on electrode type and
placement, so MagicHandy cannot pick a safe level for the user.

Mitigation:

- the user alone raises channel strength (an app step or the device's own
  switches); automation, modes, scripts and the model only shape pulse width
  and rate beneath it, and no conversion profile maps position to strength
- ceilings (default 30 of 200 per channel) are written on every connection;
  requested and applied limits are tracked separately, and a failed update
  zeroes and retires the connection until an explicit reconnect reapplies them
- each connection sends zero; successful GATT delivery is labeled as a
  commanded baseline rather than a device report. Timeouts never invent a
  value or overwrite newer physical-switch reports; lost relative-change
  confirmation discards queued increases
- idle strength changes never play. A separate bounded Test action requires
  the controlling host, current Stop sequence, idle output, applied limits and
  a known baseline; lowering and zeroing cannot initiate this waveform
- the global Stop invalidates queued output and keeps admission closed until
  both devices finish. Its zero cannot be canceled by ordinary Stop, and failure
  is propagated to every overlapping Stop response instead of claiming success
- each worker write waits for native-call completion; a timed-out write kills
  the worker before returning, preventing a hidden queue of stale frames
- a lost link, a stalled pacer, a missing frame or a crashed core all end
  output by sending nothing; the worker writes a zero last will when stdin
  closes and dies with the core through a job object
- connecting requires the host to accept the safety notes (electrodes below
  the waist, no pacemaker, heart condition, epilepsy or pregnancy)
- simulation covers the full protocol without a device; automated tests never
  reach hardware
- chat models are told a playing Coyote's facts and that only the user changes
  or silences it ([ADR 0063](decisions/0063-perceptible-following-and-coyote-facts.md)),
  so a request for stronger, weaker or no e-stim points to the device panel
  instead of a claimed change; they receive no strength numbers or control
- reading speed on the saved Handy band never widens the pulses past the
  earlier curve at any speed, so that change can only soften output at a given
  strength; the panel reads Silent while motion plays at zero strength

Residual risk: physical feel, Stop latency (including decay after the last
packet), Windows Bluetooth behavior and the
ceilings' interaction with the device's switches need the user's own
acceptance on a Coyote 3.0. Ceilings persist on the device after disconnecting,
which is safe but limits other apps until changed. See
[ADR 0044](decisions/0044-coyote-estim-output.md) and [estim.md](estim.md).

## 2026-10-11 Diagnostic report inclusion boundaries

Combining diagnostic evidence risks disclosing unselected content, leaking
credentials embedded in text, or adding resource pressure during motion.
Defaults include technical status/settings/traces and failure metadata only;
history, raw output and personalization are explicit choices. Decoded values
cross stored-credential and common-secret/location redaction before serialization.
One admitted export, paged history, a 64 MiB ceiling, cancellation and a 30-second
generation deadline bound work independently of Stop/status admission. Tests
verify exclusions, escaped credentials, full retained history, failed archive
rejection and access boundaries. Captured prompts can contain other personal
text; the UI and manifest explain this. Reports describe retained evidence,
not atomic backups. See [ADR 0043](decisions/0043-selectable-diagnostic-reports.md).

## R32: Failed-response privacy and check-in quality

Level: Medium

Inspecting rejected model output is useful but may reveal private conversation
or personalization. Schema 31 retains only the latest 24 interactive failures,
with bounded content, credential redaction before persistence and after reads,
host-only access, and explicit inclusion of prompt/output on copy. Clearing or
deleting the chat removes its records. Failures never enter model history or TTS.

A model-chosen quiet response reduces timer-driven repetition without a language
filter. The ordinary bounded cadence still applies, and quiet output cannot carry
motion. Quality remains model-dependent: Gemma's measured improvement does not
generalize to Vanessa, and stronger silence prompts were rejected for missing
useful contributions. No hidden cloud scorer or extra language retry is added.
See [the evaluation](user-report-review-2026-10-11.md) and
[ADR 0041](decisions/0041-inspectable-chat-failures-and-model-chosen-checkins.md).

## R31: Unnecessary or obsolete motion-review corrections

Level: High

An optional reviewer can misjudge a reasonable local choice or return after the
user has moved on. Review is off by default, applies only to local Chat/Autopilot,
and requires a high-confidence material defect. Cosmetic reseeds are blocked in
code. One bounded worker, a ten-second deadline, controller/command/Stop/mode/
session/settings checks, and the shared engine's atomic plan check reject obsolete
work. Stop cancels without waiting for the network. Errors/refusals leave the local
choice intact. The reviewer cannot start, resume, change limits, or insert chat.

Enabling review shares up to eight recent user messages and motion state with its
selected provider, even when primary chat is local. The settings explain this
before save; personas, memories, assistant replies and autonomous speech are not
sent. Removal/disabling invalidates outstanding reviews. An in-app notice reports
kept/corrected/skipped/unavailable outcomes from backend state and can be dismissed.

Remaining: broader independent judgments, live OpenRouter/provider comparisons,
long sessions and physical comfort feedback. The small tested Creative v2 set
establishes intent examples, not universal motion quality or calibrated confidence.
See [evidence](motion-second-opinion-review-2026-10-11.md) and [ADR 0040](decisions/0040-asynchronous-motion-second-opinion.md).

## R30: Hosted model privacy, authorization and late-result risk

Level: High

Opting into cloud conversation sends included messages, enabled persona and
memory to the chosen provider. Technical Autopilot uses an allowlist of semantic
motion, bounds and recent numeric state, excluding conversation and custom
labels. Easy setup distinguishes these choices; no cloud provider is silently
selected for a fresh installation. OpenRouter retention/fallback requests are
routing constraints, not guarantees about accepted content or retention.

Hosted incomplete streams, quota and network failures hold without dispatch.
An explicit opt-in permits one local generation after a typed provider refusal;
ordinary refusal wording never triggers that route. The October 23
[ADR 0053](decisions/0053-hosted-chat-response-repair.md) amendment permits one
correction of rejected interactive hosted JSON, enabled by default or requested
through a single-use chat action when disabled. The original request, schema,
validator and context-budget gates remain authoritative. Refusals and provider
failures are ineligible, and a refusal during correction cannot add a third
local request. Rejected content has no partial motion, speech or history effects;
diagnostics retain each attempted correction. Manual actions expire on new
turns, sessions, motion owners, settings, controller or engine-plan changes, or
after five minutes. Autopilot policies are unchanged. The separately evaluated
local continuous-chat adaptation permits one automatic regeneration from the
original request and validator feedback, without replaying the invalid draft.
It keeps the full contract and original latest request or declines the extra
call on budget failure; Stop/cancellation still prevent late effects. Broader
local start-authorization changes were rejected after live tests produced false
starts on questions and hypotheticals. Existing local authorization remains.
Stop cancels all connection lanes;
account/provider/settings/session/personalization changes reject stale results.
Fixture tests include providers that ignore cancellation. Valid output still
passes shared semantic validation and the existing engine and transport boundary.

ChatGPT credentials live in a private host-only store, outside settings, logs,
exports and browser storage. PKCE, state, nonce, verified identity claims,
per-account registrations and serialized rotating refresh protect authorization.
The October 18 amendment encrypts this store with current-user DPAPI on Windows
and adds explicit recovery for unreadable/moved stores. macOS/Linux still use
owner-only files; same-user malware remains outside this protection. OAuth
network waits no longer hold local state/storage locks, and persisted revisions
reject late refresh results after account changes in another process. See the
[authentication review](cloud-auth-hardening-review-2026-10-18.md).
Loss of inference scope invalidates readiness and old token sources. Connection
tests require real text generation and bind their result to exact connection
metadata and credentials. Admission tests require controller/administrator and
host-browser authority for the relevant mutations; Stop remains independent.

Remaining: final independent implementation/security review, live own-key API
vendor acceptance, WAN deployment and physical feedback. The latency follow-up
recommends GPT-6 Sol / Low after passing compound production edits at median
3.47 seconds, maximum 5.81 seconds. Small fixtures do not establish p95 or
comfort. Adaptive and phrase prototypes remain experimental after visual intent
failures; valid JSON alone does not establish correct motion. Local prompts
remain unchanged, and lazy credential storage removes the profiled local-only
working-set overhead. The scorecard retains the initial increase and later
measurements without a new exemption. See the
[latency and visual review](cloud-motion-latency-review-2026-10-08.md),
[ADR 0039](decisions/0039-hosted-model-connections.md) and the
[review](cloud-model-review-2026-10-08.md).

## 2026-09-27 Phone remote and library curation

A second device can now make the desktop act. A phone signed in to the same
account can play, pause and seek the desktop's video, open another one, and
send to its chat; with a paired script, play starts synchronized motion as a
press on the desktop would. The phone never holds control: the desktop tab that
does runs each command through its own player and composer, with its own
controller authority and Stop fence. Commands wait at most ten seconds, are
dropped by Emergency Stop and by a change of desktop, and reach only the tab
that holds control. Another account cannot send commands and sees only that a
desktop is present; observers see nothing. Opening a video never starts it,
and a play the desktop browser would refuse for sound, on a page nobody has
clicked, is refused before paired motion arms. A motion source switch (Script,
Chat or Off) now names one owner while a video plays: switching stops the old
source first, and while the script or Off drives, the chat beside the video can
only talk. The model is told who drives; in a live check it declined every
motion request, but a model can still word a reply loosely, and only the
device state is enforced.
The desktop shows no sign that a remote is connected, so anyone signed in to
the same account elsewhere can drive it; that is the same trust as taking
control from that account. Curation needs control permission and writes only
catalog rows. Physical acceptance of phone control over a paired video remains
open with R25. See [ADR 0032](decisions/0032-video-curation-and-remote.md).

## 2026-09-26 Page return keeps the last view

Returning to a hidden page used to discard the app state, which remounted every
route. Unsent chat drafts were lost on each tab switch, and a page that turned
visible every few seconds, as an embedded or occluded browser can, restarted
its work on each return and never finished loading Chat. A return now keeps
the last view on screen, stale and read-only, while it rediscovers state and
controller status and reopens the event stream. The view can show old values
for the moment that rediscovery takes. It cannot enable controls, reclaim
control or resume motion, and events from the closed stream are still ignored.
A new backend epoch still discards the view. Kinematic limits, Stop,
controller ownership and the transport path are unchanged.

## 2026-09-26 LLM Lab stroke score and immediate test switches

The LLM Lab can play a new Lab-only score that describes strokes by where
they turn. It compiles through FlowTarget, the joint leg fit's velocity,
acceleration and jerk budgets, and the shared engine. Stop, saved limits,
controller ownership and the transport path are unchanged. Live motion and
Autopilot are now switches: turning Live motion on starts motion at once,
where a separate Start was needed before. It remains an explicit action on a
Labs page that is off by default, and opening the page starts nothing. Compare
modes makes one model request per main mode and never plays, records or
dispatches. Accents add occasional strokes to the base or across the whole
length even when the usual strokes stay shallow, but only when a reply adds
them. Loops hold 64 strokes, so short tip work repeats every 16–30
seconds, as in Creative v2. Physical acceptance remains open; see the
[review](lab-stroke-modes-review-2026-09-26.md).

## 2026-09-25 Depth language in continuous motion

Every prompt that can move the device now states one depth frame: 0 is the
base and deepest point, 100 the tip. The Creative v2 and Layered contracts
named the ends only by number, and in a reported session a request to go
deeper sent strokes toward the tip while the reply described the opposite. The
frame defines depth rather than matching words, so a misreading stays
possible. In the Gemma 12B depth suite, Creative v2 chat met the requested
depth in 44 of 45 turns, against 19 of 45 on `main`, and no turn moved the
wrong way (5 before). Layered moved the right way in 35 of 45 turns, against
25, but met the requested depth in only 9 (none on `main`): its anchors and
widths act inside the outer band, and Gemma rarely moves the band, so base
anchoring can stop at the band's floor while the reply claims the base.
Kinematic limits, Stop, controller ownership, the stroke window and the
transport path are unchanged. Physical acceptance remains open; see the
[review](motion-depth-review-2026-09-25.md).

## 2026-09-25 Autopilot continuity and motion phrasing

Word lists no longer govern Autopilot continuity. Creative v2 and Layered
Autopilot judge the latest human lines. Within saved limits, an automatic
decision may now raise speed or widen the band after a human request if the
model judges that the request no longer applies. A misreading could raise pace
after an earlier "slower", inside the user's band. The mitigations are the
prompt, the standing hold and the visible status, not a host rule. Live chat
declares a standing wish to keep the motion unchanged. A misread there freezes
Autopilot until chat or a fresh run releases it, and the status shows the hold.
Unrequested accents fade at random, so live runs differ, but every accepted
score and seed can be replayed. At high speed a Creative v2 rest lasts about as
long as a stroke. Layered pace falls 1–5% for mixed and variable-reach
geometries, while alternating ends gain up to 39%. Kinematic limits, Stop,
controller ownership and the transport path are unchanged. Physical acceptance
remains open; see the [review](motion-naturalness-review-2026-09-24.md).

The built-in prompt sets no longer tell the model not to escalate beyond what
the person asks; they say to follow the person's cues and to lead when the
choice is left to the model. After a slow stretch the person asked for,
Autopilot may rebuild pace without a new request, within saved limits. In the
Gemma 12B runs it held near the minimum for 40–70 s after "that's too much"
and then rebuilt to at most 40 within three minutes. After "don't let me
finish yet" it sometimes rebuilt within 15–30 s. A person who wants it slow
for longer says so, and a lasting wish keeps pace in the lower third. Live
chat can bring back an earlier score exactly; it picked the score the person
meant in about half of the test runs, and one chat line undoes a wrong pick.

## 2026-09-06 datastore and observation follow-up

Canceled/expired writers no longer wait behind an unrelated transaction before
returning; the single writer, rollback and panic-release contracts remain.
The second lifecycle review reproduced shutdown leaving an unregistered chat
read waiting. Conversation preflight, admission and status now link the process
lifetime before SQL, and chat prompt preparation carries its turn context.
Model-inventory errors preserve cancellation classification, and full inventory
reads release SQL rows before filesystem checks.

Motion-only browser events no longer invalidate the slow app context. Compact
model status avoids unselected file inspection and checks selected-file changes
without adding a stale status cache. Regression/profile evidence is in the
[follow-up review](data-observation-review-2026-09-06.md). Existing hardware
acceptance, memory waiver, cold-start risk, and broader orchestration debt remain.

## 2026-09-06 conversation ownership and mode state follow-up

An older canceled chat completion could clear activity belonging to a newer
reply and allow Autopilot planning during that reply. A failing regression
reproduced this; activity IDs now fence completion to its owner. Conversation
admission/cancellation moves behind an application service, with tests proving
Stop does not wait for blocked session storage and rejects overtaken admission.
Mode state is grouped by responsibility under the original mutex; seeded
cadence, control-order, teardown and race tests remain green. The
[implementation review](chat-mode-boundaries-2026-09-06.md) records simulator and
text-only LLM acceptance. Cancellable datastore admission, further HTTP
orchestration extraction, and physical-device acceptance remain open.

## 2026-09-06 request and observation lifecycle audit

Canceled starts could survive mode admission waits and launch a persistent
loop; already-canceled chat could preempt live autonomous inference. Both now
check cancellation at admission, with mode checks repeated after previous-loop
teardown. Browser refreshes and SSE callbacks are fenced to the active
subscription, and completed polls reconcile older motion observations. New
regressions cover these gaps while preserving accepted mode lifetimes and the
existing Stop path. The [architecture audit](architecture-review-2026-09-06.md)
records remaining coordination and polling debt. R9, R12, R15, and R23 retain
their broader scope, including outstanding physical-device validation.

## 2026-09-06 continuous-chat request interpretation

English keyword/negation rules rejected valid compound requests and
translations in Creative v2 and Layered. Live chat now declares an action;
backend-state schema branches and runtime validation enforce holds, paused
state, start/update boundaries and valid scores. No user-text classifier
grants these continuous edits. Model interpretation still makes mistakes:
E4B can confuse pace with layer variation or choose an imperceptible local
mix, and even Gemma 12B misses some compound requests. Structural acceptance
is not proof of request fidelity or physical feel. All failed experiments and
accepted mismatches remain in the [review evidence](continuous-request-review-2026-09-06.md).

## 2026-09-05 Autopilot mode-switch crash

A retained Layered score was formatted as Creative v2 after changing the
selected mode, causing a nil-map panic in the scheduler goroutine and closing
the app. Motion facts now follow the active score's schema, distinguish it from
the selected edit grammar, and handle absent gestures without a panic. Both
switch directions have production-path coverage and a live llama.cpp test with
the previous score retained. See the [incident and validation](autopilot-mode-switch-crash-2026-09-05.md).

## 2026-09-05 Creative v2 example and endpoint bias

The default 100% focus, fixed-anchor variation and specific prompt examples
reinforced upper-end repetition. Fresh scores now roam without a preferred
end, and independent location control can release a temporary anchor. Prompt
examples teach edit mechanics. Tests distinguish parameter changes from actual
space to move and retain missed model selections. Narrowing the outer band can
still limit variation; no deterministic itinerary or safety exception was
introduced. See the [roaming review](creative-v2-roaming-review-2026-09-05.md).

## 2026-09-05 Creative v2 flow refactor

Physical feedback identified separated pattern blocks despite smooth position
joins. The refactor removes binary local/full scheduling, shares reversal
acceleration, and keeps score edits near the current stroke. Kinematic fitting,
sanitization, Stop and dispatch ownership remain unchanged. Finite repetition,
large model-selected changes of intent and imperfect descriptions remain risks;
the command plots do not establish physical feel. See the
[flow review](creative-v2-flow-review-2026-09-05.md).

## 2026-09-05 continuous-mode session review

Full-build llama.cpp tests found contradictory continuous reply/history
contracts, seed-only autonomous choices and ungrounded spoken check-ins.
Mode-specific history/guards, bounded longer context and active semantic speech
facts address these defects. Compound mapping remains model-dependent,
especially with Granite 3B; phase descriptions and very long session recall can
still be wrong. Simulated curves are not physical telemetry. No motion-path or
kinematic-limit exception was introduced. See the
[review evidence](llama-autopilot-review-2026-09-05.md), including retained failures.

## Purpose

The replacement library is public under ADR 0020; ten continuous recipes replace
81 deprecated built-ins in model/default selection. Saved content remains
manually available. Exact derivative and wire checks cover the new path, while
an inert visual atlas exposes acceleration seams and model intent failures.
Granite still misses some valid movement requests despite schema constraints.
The [library review](motion-library-review-2026-09-04.md) records those failures,
current build evidence and the disconnected-device limit on physical acceptance.

Natural-motion follow-up: [the redesign review](motion-lab-redesign-2026-09-04.md)
records the user's rejection of directional timing, its near-ceiling commanded
peaks, and remaining model/schema failures. Continuous flow replaces the
experimental authoring framework while retaining one engine; final quantized
path checks preserve easing after duplicate removal. Optional Motion
Lab and LLM Lab keep previews inert, check saved limits before audition, expose
raw failures and cancel trials on Stop. Schemas constrain syntax, not intent;
successful compilation does not establish natural physical feel. Every release
now includes Labs behind a saved setting that defaults off (ADR 0021).
Backend gates reject disabled requests and auditions. Disabling cancels pending
lab work and stops lab motion; completed observations remain inert review data.
Real-device acceptance remains open.

This register tracks rewrite risks that should survive between phases. A risk stays open until it is explicitly accepted, mitigated, or closed with evidence.

## Risk Levels

- High: can derail the rewrite or produce major user-facing regressions.
- Medium: likely to slow delivery or cause support burden.
- Low: manageable but worth tracking.

## R1: Real-Device Motion Validation Risk

Level: High

Status 2026-10-29: the owner reported that speed never reaches The Handy's
maximum. Effective pace saturated near 79% for full strokes from about 85%
requested, because rounded turns met the velocity ceiling. Above a 75% knee
the envelope now widens and cruise ramps may shorten
([ADR 0064](decisions/0064-top-speed-reversals.md)). 100% reaches 86.6% for
full strokes with estimated peak acceleration near 1.3 g; these are software
turn-quality limits, not manufacturer acceleration ratings. All 198 tested
outputs up to 75% match alpha.79, including transmitted points, after fixing
the proposal's false acceleration estimate at rounded append anchors.
Narrow strokes still saturate at timing limits. The widened envelope does not
shorten strokes below 120 ms (existing faster feasible strokes are retained).
The first [Original Handy Cloud comparison](top-speed-cloud-audition-2026-10-29.md)
accepted full, short and compound patterns at 100%: B was faster while keeping
smoothness and the compound rhythm. Intermediate speeds, live transitions and
other hardware/transports still need physical acceptance; the earlier accepted
top feel now sits near 84% requested.
The [whole-path review](motion-path-review-2026-10-29.md) retains filter-removal
failures, 690 final Cloud/BLE/immediate sampling cases, 180 monotone joins and
simulated-latency Stop evidence. None is a substitute for physical acceptance.

Status 2026-10-11: a renewed Cloud / Creative v2 report reproduces premature
velocity-crest saturation in the shared compiler (full-range requested 75%
delivered 56.72% effective pace). Bounded whole-phrase cruise fitting reaches
74.82% while preserving geometry and existing physical budgets. An independent
whole-percent sampling failure at unsent partition anchors is also corrected;
the strict 0.8% wire-fidelity bound remains intact. All 72 final atlas cases,
visual inspection, normal/race gates and a simulated 350 ms Cloud-latency
start/retarget/Stop capture pass. The user's Handy generation and physical trace
were not supplied. No actual hardware was commanded; matched feel/telemetry
acceptance remains open. See the [review](creative-v2-speed-review-2026-10-11.md).

Description:
Simulated transport tests cannot fully reproduce Handy cloud REST latency, firmware buffering, HSP playback state, or physical feel. Source-only reasoning produced incorrect motion fixes in the old app.

Mitigation:

- validate motion retargeting on real hardware early
- capture trace exports for failed runs
- convert real traces into fixtures where possible
- keep diagnostics specific enough to distinguish planner behavior from device/API rejection

Exit evidence:

- real-device checklist passes for area focus, speed changes, stroke range changes, reverse changes, same-pattern updates, cross-pattern retargets, and emergency stop

Status 2026-07-14: Phase 7 and Cloud REST have current capped real-device
evidence. The 2026-07-02 Browser Bluetooth run moved and stopped the device but
predates the reverse-direction fix and lacks endurance evidence. Phase 14's
generated/imported curves pass automated safety checks, but routine-cycle feel
still needs a capped hardware check. The revised Intiface pacer also needs a
matched `motion_trace.v3` hardware run and subjective feel confirmation.

Status 2026-07-21: review of a 194-row Cloud run found three HSP adds accepted
after the preceding buffer tail, including a 958 ms request that crossed it by
540 ms. The engine now prebuffers and maintains the Cloud owner's 1.5-second
minimum using actual emitted coverage, and HTTP 200 API error envelopes no
longer masquerade as accepted points. The device reported
`DeviceNotConnected` during the follow-up, so a capped post-fix feel/trace run
remains required.

Status 2026-07-22: the retained paired-video run preserved the reported 1:17
source reversals exactly, but maintained only about 2.1 seconds of accepted HSP
coverage while issuing one append per second. Fixed media now uses a batched
10-second Cloud lead and four-second refill headroom; interactive targets keep
the 1.5-second retarget horizon. Loop-pattern reversal easing is confined to a
75 ms trapezoidal velocity ramp instead of the full stroke interval. Automated
timing, acceleration, wire-error, stationary-time, and chatter gates pass; the
capped post-fix subjective run remains open.

The first action in that capped follow-up jerked toward the stream's time-zero
point. The trace proved the old startup had no physical anchor: it applied the
new stroke window, buffered a semantic endpoint at `t=0`, and played without
reading slider position. Cloud Start/Resume now stop stale HSP, observe slider
and stroke state, use a speed-bounded HSP lead-in under a non-narrowing union
window, verify arrival, and only then begin semantic/media time. State failure
is fail-stopped and Stop cancels the lead-in. A corrected capped Cloud trace
then calibrated the window-relative API state through absolute endpoints,
verified stationary arrival inside the final window before main Play, completed
the validation sequence, and stopped successfully. A later replay showed that
API v3 extrapolates its relative `position` below zero when the stopped slider
is physically outside the active stroke window; finite extrapolation is now
accepted while absolute calibrated travel remains fail-closed. R1 remains High
pending the user's subjective confirmation that the first action no longer
feels abrupt.

A subsequent trace showed that scheduled HSP completion and physical arrival
are not equivalent: Stop was issued before the lagging slider reached the
target, freezing it short and making retries advance only incrementally. The
engine now observes arrival while the final lead-in target remains active,
with six cancelable reads, then Stops and verifies again. Exhaustion or drift
fails stopped without main playback. A capped 10% repeat covered an 88.93%-to-0%
lead-in, verified the stationary endpoint before main Play, and completed with
a successful safety Stop. All 128 concurrent state probes returned in 1-5 ms,
so the startup path did not block the core. R1 remains open for subjective
first-action and low-speed reversal feel rather than this objective startup
failure.

This correction is intentionally scoped to Cloud REST, the owner used by the
observed run and the one that exposes usable absolute slider/stroke state.
Browser Bluetooth currently avoids a state read because it can destabilize the
GATT session, while Intiface can time an initial `LinearCmd` but cannot observe
the actuator's starting position. Their unknown-position startup behavior
remains open under R1; closing it requires either reliable position feedback or
a conservative owner contract whose first command is bounded for worst-case
travel by the configured speed.

Status 2026-09-06: the installed alpha.42 Cloud REST seek failure compared
measured arrival against an unencoded fractional endpoint. The shared engine
now projects the owner's encoded target for the temporary/final window before
checking the unchanged 1% arrival bound. Captured-state regressions, failed-
arrival Stop checks and the full race suite pass; post-fix hardware confirmation
remains open. See the [startup-arrival review](startup-arrival-review-2026-09-06.md).

Status 2026-08-01: a read-only trace for a reported speed-limit regression
showed the target correctly clamped to the configured 35% maximum, but the
selected generated `curated-fast-drive-20` curve contained 40 ms reversals that
had bypassed catalog acceleration/reversal gates through a broad imported-curve
test exemption. The 171 generated clips remain active, but none receives that
exemption: 165 unsafe source curves are time-bucketed, all low-prominence
reversal chatter is removed, and every result passes the normal catalog fitter.
The existing feel envelope leaves 170 visibly experimental and one normally
labeled. Exact timing exceptions name only the two previously hardware-accepted
user patterns. Accepted calibration excursions also retain their raw observed
position for startup decisions, so clamping cannot skip the verified lead-in.
No post-fix hardware motion was run; capped Cloud REST startup and restored
pattern-feel evidence remain open.

Status 2026-08-13: pattern choice no longer determines global playback pace.
The prior catalog spanned roughly 57.6–436.4% travel/s at authored timing while
the full 1–100 speed control changed a selected loop by less than 2x. The shared
planner now measures each loop and targets `180 * speed_percent / 100` mean
semantic travel per second, then lengthens only where that curve's acceleration
or reversal floor requires it. The retained generated set is 59 of the original
171 (nine accepted, 50 experimental); together with six experimental designed
patterns, 31 of 87 built-ins are model-visible by default. Simulation covers
cross-pattern rate equality, proportional 20/40/80 pacing, focus compression
and expansion, soft anchoring, loop-seam reversals, and all-built-in safety at
100%. No post-change hardware motion was issued, so subjective
low-speed and reversal feel remain open under this risk.

Status 2026-08-20: selectable Dynamic LLM motion adds ephemeral center/span or
named-anchor geometry through the same planner and sampler. Tests bound span,
variation, reversal dwell, interior-anchor velocity, and active handoff
position/direction/velocity, but those checks do not establish physical feel.
Dynamic remains opt-in until a managed llama.cpp/Ollama prompt matrix and a
capped matched-device A/B run cover slow narrow loops, anchor pass-throughs,
reversals, conversational updates, Autopilot boundaries, and Stop.

Status 2026-08-20 calibration follow-up: qualitative device feedback reported
that Dynamic remained robotic and that a selected 73% felt slow relative to
other applications. The report did not include transport mode, latency, or a
`motion_trace.v3` export, so it establishes a feel regression but cannot isolate
transport timing. The shared planner's 100% reference was only 180% travel/s,
making 73% 131.4%/s (about 145 mm/s over a 110 mm reference stroke), and the
450 ms catalog authoring gap was also reused as a runtime floor for every
reversal. The engine now maps 1–100 through a selected Original / Handy 2
Standard / Handy 2 Pro profile using the published 110/125 mm travel and
32–400/450 mm/s normal envelopes. It evaluates a separate 7500%/s² and 100 ms
runtime envelope against the exact rendered curve, keeps
fractional authored phase, and gives nonzero Dynamic variation a long bounded
spatial-and-timing phrase. Ordered Chat settings are labeled set-point sliders;
categorical motion modes remain segmented choices, and the Connection menu
exposes the model calibration with its travel/top-speed evidence. No published
per-model acceleration limits were found, so no motor-RPM inference or Pro
overclock mode was added. Automated calibration,
acceleration, reversal, continuity, Dynamic determinism, UI, and Stop lifecycle
coverage is retained. No post-change hardware command was issued. A capped
matched run must still record selected model/profile, transport, latency,
trace, subjective continuity,
and Emergency Stop before physical acceptance is claimed. See
`docs/motion-calibration.md`.

Status 2026-10-26 Layered speed integration: the former quiet envelope and
duplicated conservative clock caused early pace saturation. Alpha.75 adopts
the physically accepted shared Creative envelope and cruise fitting, within
the same device velocity ceiling, while retaining explicit softness and rate
contrast. The UI shows effective/requested pace as a command estimate. Exact
kinematic and monotonicity checks gate large speed handoffs, including joins
inside the same next stroke when a turn-only join is infeasible. A 132-case
rendered matrix and simulated Cloud retarget/Stop capture cover integration.
Physical feedback covers three Original Handy Cloud fixtures only; other
transports/models and arbitrary modulation remain unverified. The reported
installed full-range run still felt slower than matched command timing, so
that discrepancy is not declared fixed. See
`docs/layered-speed-support-review-2026-10-26.md` and the alpha.75 review.

October 26 independent-review follow-up: feasible slow legs no longer receive
their fast neighbor's cruise shaping, gentle joins have a plan-relative
derivative envelope, and completed buffered transitions can splice without
losing their queued history. Planned pace is distinguished from physical
limiting. A contended Stop, all three model profiles and 50/110 ms dispatch
floors are covered. A 200 ms floor still explicitly rejects unrepresentable
128 ms strokes; automatic transport-aware retiming remains open. Physical
transition feel and the installed-app discrepancy are not declared resolved.
See [the measured follow-up](layered-review-followup-2026-10-26.md).

Status 2026-08-20 range-envelope follow-up: Creative now separates outer
geometry, a model-selected 20%-or-wider span floor/profile, center/rhythm
variation, pace, and decision horizon. Breathe, wander, and contrast compile to
deterministic, loop-closed phrases lasting at least about 30 seconds at the
fastest supported normal profile; steady clears the envelope. Planner tests
cover bounds, acceleration, all three Handy profiles, trace identity, and
adaptive continuous retargets. The installed managed 12B Gemma model passed
25/25 first-response Creative cases with no repair and no engine or transport.
This reduces schema/prompt risk but does not establish physical feel: the
matched-device trace/Stop run above and the supported Ollama matrix remain open.

Status 2026-08-20 natural-turn follow-up: the latest installed Cloud REST trace
provided the missing diagnostic separation. Across 439 points and 85 legs, the
contrast envelope contracted from about 80% to about 32% and then spent more
than 30 reversals inside roughly 31–35% span. Most successful append
acknowledgements were about 330–341 ms; one network error occurred, and the
user's Stop succeeded in 330 ms. The trace therefore showed both a
stroke-length plateau and a piecewise-linear endpoint feel rather than
high-frequency sample jitter alone. Creative now gives wander/contrast local
seeded range choices at about two-cycle cadence and tests minimum exploration
in every circular four- and six-cycle window. Its true turns use whole-leg
shape-preserving PCHIP easing instead of compressing braking into the stored-
pattern guide, while the same exact 7500%/s² planner limit, sampler, transport,
and Stop path remain authoritative. Buffered 1%-resolution tests retain the
easing at the transport boundary.

The accompanying conversation review found reply/motion disagreement: a model
could claim tip or full-length coverage while producing no accepted update or
geometry that omitted an endpoint. Effective-window validation, elliptical
correction context, and position-only axis scoping now reject or normalize
those cases without a phrase-by-phrase prompt catalog. The reproduced sequence
passed 9/9 managed-model decisions and the broader matrix retained 25/25. No
new hardware command was issued, so the post-fix matched subjective run and
supported Ollama matrix remain open.

Status 2026-08-22 alpha.29 follow-up: the installed max-rate session showed the
scheduler did reconsider inside its 8–16 second window, while the model chose
six consecutive holds and preserved one semantic phrase for about 92 seconds.
Autopilot now reports semantic phrase age, reconsideration count, hold streak,
and current horizon without setting a forced-change threshold. The active Gemma
model retained 3/3 short-age holds, changed 3/3 otherwise identical long-age
cases, and completed a 12-turn transport-free run with one hold, 11 semantic
changes, 11 range envelopes, four horizons, and no repair/fallback. Creative is
now the product default by explicit choice; this model evidence does not close
the matched physical-feel gate.

The same installed profile had six disabled canonical built-ins and no disabled
user-authored rows. Alpha.29 retires those six, reducing the active catalog from
87 to 81 and the non-experimental model catalog from 31 to 25. Numeric catalog
gates remain necessary but cannot overrule direct physical curation. Startup
reconciliation deletes only built-in-origin rows, and no post-change hardware
motion was commanded.

Status 2026-08-22 alpha.30 output-fidelity follow-up: historical command
streams confirmed a speed plateau independent of the newer C2 change. The same
Creative geometry compiled to about 109.8%/s mean travel at selected speeds 42,
52, 62, and 72 because one unsafe interval globally slowed the entire phrase.
Creative now fits intervals locally against exact peak velocity, acceleration,
jerk, and reversal-gap extrema. The retained fixture's 42–72 mean rate rises
from 103.8 to 167.5%/s while its peak follows the selected Original-Handy
calibration from 167.6 to 269.0%/s. Breathe's additive/clamped shelf is replaced
by a smooth bounded blend, and compiled 12-second diversity floors cover every
span profile.

The installed Gemma provider then passed three repeated five-decision exact-
Autopilot runs: all 15 outputs used three sections, all compiled through the
shared planner, and least-varied windows measured 9.5–26.4% stroke CV with
15.9–57.1 points of length range. An explicit hold still won at max change rate
and a simulated 180-second phrase age. This closes the demonstrated commanded-
curve plateau and prompt/schema regressions, not subjective physical
acceptance. The installed app, controller, and device were not modified; a
matched capped Cloud run with current-source trace, latency, Stop, and felt
comparison remains required.

Status 2026-08-22 alpha.33 startup follow-up: the installed alpha.32 trace
isolated a separate Autopilot retry loop. All 15 model decisions produced valid
Creative targets, but all 15 starts stopped during position-aware preflight and
failed before main Play. The stationary Original Handy reported 111.33 mm while
its 0–100% stroke response reported 5.00–102.83 mm, mapping the park to 108.7%
of inferred travel; the existing 3% calibration-excursion allowance rejected
it. There were no trace drops, slider speed was zero, and failures recurred at
roughly 5–15 second intervals as LLM latency and the three-second retry backoff
combined. The shared engine now admits at most a 10% initial calibration
excursion into its existing speed-bounded acquisition lead-in, retaining the
raw distance and strict stationary 1% post-command arrival check. Larger
excursions remain rejected before Play and end only the exact failed mode
generation, preventing both an unchanged retry loop and a stale teardown of a
new run. Transient transport/model failures retain their retry path. Automated
tests replay the exact measured geometry, the tolerance boundaries, the
unsafe-state circuit, stale-generation protection, transient recovery, and
Stop lifecycle. No post-change physical motion was commanded; a capped
installed-device confirmation remains open under R1.

Status 2026-08-22 range/pause follow-up: the installed alpha.33 Cloud trace
contained 4,824 emitted points over 403.5 seconds. Only 1.46% of commanded time
was below position 10 and 0.45% above 90; the first 15 retained Creative phrases
clustered around center 48–52 and span 40–45 until explicit chat requested the
base. The same trace captured two user Pauses whose transport Stops succeeded,
followed about 2.2 seconds later by autonomous startup recovery and Play. Pause
had killed the engine loop before `paused=true` was published, so the mode loop
misread that transport-I/O gap as an unexpected idle engine.

The mode manager now latches Pause before transport I/O and cancels in-flight
autonomous work; repeated ticks over the exact `running=false, paused=false`
gap cannot decide, Start, or retarget, while explicit Resume preserves the mode
and phrase. Creative's motion-only system prompt now treats active Autopilot as
the user's ongoing bounded request, carries four recent compiled position bands,
and gives high-rate cosmetic updates one non-prescriptive semantic retry. The
active installed 12B Gemma completed three repeated six-turn evaluations during
tuning; the final qualitative prompt then completed an extended ten-turn
transport-free evaluation, moving from localized motion to materially different
base-reaching/near-full bands without giving the model a numeric broad-range
target or forcing a change. Wander's smooth high envelope phase also approaches
the model-selected outer span more often without reaching a forced endpoint.
The final explicit-direction run produced five valid three-section phrases and
still obeyed an explicit long-age hold. After one low-temperature Hei speech
sample overused first-person openings, an independent moderate speech
temperature passed three repeated four-line novelty runs; the motion slider
does not affect it.
No post-change physical motion was commanded; subjective feel, latency, Pause,
Resume, and Stop on the capped installed device remain open under R1.

Status 2026-08-23 alpha.35 fluidity follow-up: a read-only alpha.34 Cloud trace
reproduced the reported stop-and-shudder feel as whole-percent stationary edges.
Transition windows bypassed generated-motion quantization cleanup, retaining
36-80 ms reversal plateaus, and ordinary appends could repeat the immutable
previous wire endpoint. Post-Codex mode and intent changes did not alter the
steady sampler; they were not the source of this running-motion defect.

Generated-motion cleanup now applies to transition windows and compares each
new append with the previous wire tail while preserving authored transition
boundaries and fitted buffer coverage. Regressions replay the reported Wander
seed, 95/40 span envelope, and 38-to-32 speed handoff, plus an all-one-wire-step
transition. A user-driven current-source Cloud run at speed 65 / span 80 / floor
20 then emitted 195 active points over 10.395 seconds with strictly increasing
timestamps and no rounded duplicate edge. Ten of 11 appends succeeded at
328-379 ms (343.1 ms average); one failed with a 15 ms network error, and user
Stop completed in 328 ms. The trace was exported outside the repository. The
shared engine, semantic curve, transport boundary, and Stop path are unchanged.
Subjective feel was not reported, so matched physical acceptance remains open.

Status 2026-08-23 effective-pace follow-up: alpha.35 still interpreted the
selected percentage as the instantaneous crest of an eased stroke, so felt
mean pace remained substantially lower, and timing-resolved Creative loops
still inherited a generic 500 ms Pattern Library floor. Creative now requests
calibrated mean travel, uses the selected profile's 100% rate only as its hard
velocity ceiling, and derives one geometry-stable physical floor before
distributing authored timing. Short strokes retain a quiet rounded turn; long
strokes gain a cruise-like C2 body. Higher settings are monotonic and saturate
honestly against device velocity, the shared 7500%/s² acceleration budget, the
150000%/s³ smoothness budget, or 100 ms turn spacing. The backend publishes
effective/requested pace and limiter names, and Stop retains that run's
sanitized trace in a 128-row/1 MiB SQLite envelope exportable after restart.
This is compiler/diagnostic evidence only; no device command was issued, so the
matched capped subjective run remains open.

## R2: Two-Codebase Drift

Level: High

Description:
StrokeGPT-ReVibed may continue changing while MagicHandy is being rewritten. Feature parity may drift, and agent time may be split across two architectures.

Mitigation:

- define parity milestones
- avoid porting every legacy behavior immediately
- preserve only important invariants/specs early
- decide when to freeze, continue, backport, or abandon

Exit evidence:

- documented parity/default-app decision

## R3: Motion Retargeting Complexity

The November 17 simulator regression bounds ten successive speed edits at the first uncommitted handoff and compares actual point positions. Resume and stale-form tests also enforce the saved physical envelope. A deterministic fitting failure after Play now triggers a recovery Stop. Hardware response under sustained edits remains an open acceptance item. [Regression evidence](architecture-review-implementation-2026-11-17.md)

Level: High

Description:
Smoothly changing active timed-point streams under variable command latency is the hardest part of the rewrite. If underspecified, MagicHandy can reproduce the same stop/start or hard-reset behavior.

Mitigation:

- maintain `docs/motion-retargeting.md`
- make retarget reasons traceable
- test same-pattern and cross-pattern handoffs
- use real-device validation before broad feature work

October 28: an installed alpha.77 trace identified chat canceling an Autopilot
upload after its target had committed. Recovery correctly stopped the ambiguous
stream, but this normal handoff should not have canceled the upload. Active
retarget dispatch now completes under bounded engine-run ownership; canceled
pending targets remain rejected and Stop/Pause still revoke the run. The
[overlap review](autopilot-chat-continuity-review-2026-10-28.md) records the
before/after regression and the remaining physical acceptance check.

Exit evidence:

- real-device retarget tests pass without regular stop/go behavior

## R4: HSP v4 Contract Regression

Level: High

Description:
Known HSP schema and behavior constraints can be forgotten during a ground-up rewrite.

Mitigation:

- maintain `docs/hsp-v4-invariants.md`
- port invariants as executable tests before live transport
- review transport changes against those tests

Exit evidence:

- HSP invariant test suite exists and passes in CI

## R5: Bluetooth Implementation Risk

Level: Medium

Description:
Native Bluetooth on Windows may be costly or unreliable. Browser-owned Web Bluetooth requires an active tab and robust bridge state.

Mitigation:

- default to browser-owned Bluetooth early
- keep no-silent-fallback rule
- document bridge status clearly
- preserve percentage units at the BLE encoder boundary
- invalidate stale command batches and deliver Stop directly from an already-connected browser when the backend is unavailable
- defer native Go Bluetooth until justified by a prototype

Exit evidence:

- Bluetooth ownership decision remains current and a working bridge passes manual checks

Status 2026-07-16: automated browser tests cover percentage encoding, malformed
protobuf rejection, direct Stop during backend loss, command-poll cancellation,
and Stop-before-disconnect teardown. The existing hardware run predates these
changes, the reverse-direction correction, and endurance testing, so R5 remains
open pending the documented capped real-device matrix.

## R6: Optional Python Worker Complexity

Level: Medium

Description:
Moving ML dependencies out of the core app avoids core install failures but introduces IPC, process lifecycle, cancellation, and protocol-version complexity.

Mitigation:

- version the worker protocol
- app must run without workers
- implement stub workers before real ML providers
- surface worker status and crash diagnostics

Exit evidence:

- worker protocol tests pass and core app starts without Python workers

## R7: Packaging And Signing Risk

Level: Medium

Description:
Binary release expectations can expand to installers, code signing, auto-update, bundled optional workers, and bundled or downloadable llama.cpp runner variants.

Mitigation:

- start with portable zip
- document signing/auto-update decisions separately
- keep core-only release separate from voice-worker bundles

Exit evidence:

- repeatable GitHub release artifact exists and can run from a clean directory

## R8: User Migration Risk

Level: Medium

Description:
Users may have settings, memories, prompt sets, patterns, programs, and assets in StrokeGPT-ReVibed. A rewrite can lose or misinterpret those files.

Mitigation:

- non-destructive import
- dry-run compatibility report
- unsupported-field report
- representative migration fixtures

Exit evidence:

- migration tests pass and manual import produces a clear report

Status 2026-07-11: schema v8 safely opens the divergent Rockfire v7 database,
preserves its settings/prompt data, and leaves its LSO-only tables untouched.
That is database-lineage compatibility, not the Phase 15 user importer; dry-run
mapping from StrokeGPT-ReVibed and LSO content remains open.

## R9: UI Regression Risk

Level: Medium

Description:
The current app has many UX learnings around settings organization, quick controls, visualizer mapping, and error visibility. A simpler UI should not lose critical controls or hide diagnostics.

Mitigation:

- preserve major settings mental model
- quick settings must apply immediately
- visualizer reads backend state
- browser tests once UI exists

Exit evidence:

- desktop/mobile visual checks and UI tests pass for settings, quick controls, stop, and diagnostics

Status 2026-07-19: every top-level route, settings subsection, and Phase 14
Browse/Programs/Author/Training view passes rendered checks at 1440x900 and
390x844 with no horizontal overflow, unnamed controls, duplicate IDs, or nested
interactive elements. Route titles, heading progression, mobile navigation,
manual Speed, and speech-provider names have focused coverage. Backend preview
samples, not frontend interpolation, render every playback-preview curve. The
Import tab additionally passes 1280x800 and 390x844 rendered checks with fixed
trim targets and no overflow. Its client-side editor can only produce bounded
motion-content input for the normal validated import endpoint; it cannot start
motion or construct transport payloads.

Status 2026-11-25: alpha.89 shipped a styling regression that route-level
checks did not catch. Seven shared stylesheets loaded only with their owning
route chunk. Chat's Autopilot card then showed the browser's default fieldset
border, and the persona switcher, the device connection choices and several
settings hints lost their layout. The fault was visible only on a first visit
that skipped the owning route. Alpha.90 restores those sheets to the app
shell. `web/scripts/check-route-styles.mjs` models the bundler's entry chunks
and runs with `npm test`. It fails when a component names a class defined only
in a stylesheet its chunk does not load. Class names built in variables
outside a `className` attribute remain outside that check.

## R10: Scope Creep Toward Legacy Parity

Level: High

Description:
Trying to port all legacy modes, pattern authoring, voice providers, and setup flows before the core is proven can stall the rewrite.

Mitigation:

- follow phase order
- keep explicit out-of-scope lists
- require real-device motion milestone before broad feature parity
- prefer small PRs with clear done criteria

Exit evidence:

- Phase 17 parity review recommends default/continue/freeze/backport with clear evidence

## R11: Rewrite Goals Left Unmeasured

Level: High

Description:
Maintainability, lower core memory, and shippable binaries are the stated
reasons for the rewrite, but they are easy to claim and easy to lose. Go does
not deliver them by itself: a god-package, a CGo dependency, or GC-held memory
can each defeat a goal silently. Without targets and enforcement, the rewrite
can complete without achieving its purpose.

Mitigation:

- maintain `docs/goals-and-guardrails.md` with measurable targets
- capture the Python core baseline and Go idle RSS in Phase 1
- enforce CI gates (lint, import boundaries, size norms, `CGO_ENABLED=0`)
- measure RSS at motion/app milestones, not just at idle

Exit evidence:

- recorded baseline plus Go numbers per milestone, and CI enforcing the gates

## R12: Frontend Debt Carryover

Level: Medium

Description:
The Go core owns only the backend. The canonical frontend is now React, but its
route lifecycle, asynchronous backend snapshots, optional worker surfaces, and
large integration harness can still recreate a shared-state god-module or hide
failed reads behind plausible empty UI. The unshipped legacy JavaScript is a
reference only and must not become a second implementation.

Mitigation:

- follow `docs/decisions/0004-frontend-strategy.md`: rebuild fresh, minimal-first,
  backend-state-driven; old JS is reference, not base
- apply the size/no-god-module norms to `web/`
- keep route/component state scoped, distinguish loading/error/data explicitly,
  and give independent mutation domains their own admission guards
- keep focused component tests beside the existing app integration harness

Exit evidence:

- canonical React UI built without a ported god-registry; `web/` respects size
  norms; full-route desktop/mobile checks and focused lifecycle tests pass;
  parity review documents remaining UI gaps

Status 2026-07-18: route lifetime, teardown writes, failed-read honesty,
cross-tab chat retry, mutation admission, mobile names, titles, and heading
progression have dedicated tests. All 141 frontend tests and the full rendered
route matrix pass; changed production files remain below the 800-line guideline.

## R13: llama.cpp Runner And Model Management Risk

Level: High

Description:
MagicHandy is intentionally making llama.cpp the quality-first Windows/NVIDIA LLM path. That improves control over model choice and runtime behavior, but it also makes runner packaging, CUDA compatibility, model downloads, GGUF metadata, disk usage, licenses, and hardware-fit reporting part of the product. A broken runner or unclear model manager can make the primary chat path harder to use than Ollama.

Mitigation:

- keep the Go core pure-Go and manage llama.cpp as an external `llama-server` process
- pin official runner releases, archive digests, and compatibility metadata
- start with a small curated GGUF catalog instead of an open-ended model zoo
- support importing a local GGUF without forcing a download
- keep model metadata in SQLite and model bytes in one private managed store;
  guard removal of the selected file
- treat Ollama's library as read-only: bounded manifest parsing, explicit copy,
  manifest SHA-256 verification, and clear rejection of split/auxiliary layers
- require explicit download confirmation with visible size, license, checksum, and expected hardware fit
- verify downloads before install and move files atomically
- keep Ollama available as the secondary cross-platform provider
- surface runner stderr, health, model-load errors, and hardware-fit warnings in diagnostics
- bound compact intent output, make hidden reasoning policy explicit, and
  separate cold load, prompt evaluation, reasoning, visible generation, and
  repair rate before attributing latency to the provider

Exit evidence:

- Phase 9 can load and chat with a GGUF model on a supported Windows/NVIDIA setup
- Ollama still works as the secondary provider
- startup/status checks do not download models
- model install/import/load/unload paths are tested and documented

Current evidence (2026-07-11): schema v9 inventory, standalone GGUF import,
Ollama daemon listing, configurable filesystem scan/import, atomic verified
copies, cancellation, deduplication, and selected-model removal protection are
implemented and fixture-tested. A live Windows library with 16 manifests scans
as 16 compatible models without starting a copy. Managed llama.cpp now pins
`b9966` / `c749cb0`, builds from source through an embedded controller-gated
helper, validates an app-owned manifest, resolves models by inventory ID, and
starts the runner offline with its UI disabled. A fresh Windows CPU build was
verified end to end (54.2 s, 18,432,916 installed bytes), as were idempotent
reuse and the Ollama-without-managed-runtime path. R13 remains High until CUDA
load/chat, curated downloads, and hardware-fit guidance have real-system
evidence.

Source-install mitigation (2026-07-13): `install.ps1` now provisions and verifies
missing Go/Git/CMake/MSVC/Windows SDK/CUDA/Ollama dependencies before a selected
build, while `update.ps1` reuses atomic non-secret choices unless the user opts
to revise them. Windows PowerShell 5.1 plan tests cover managed CUDA and
Ollama-only dependency graphs. This reduces manual setup drift but is not CUDA
load/chat evidence and does not lower R13 yet. A same-process CUDA environment
fix was then verified by building the pinned `b9966` runtime with CUDA 13.3 and
MSVC 19.51 and probing the installed `c749cb0` runner. This supplies CUDA build
evidence, but model load/chat remains unverified and R13 stays High.

Source-update lifecycle hardening (2026-07-13): rebuilds now send Emergency Stop
to a running checkout-owned app, terminate its process tree before replacing
executables, stage Go outputs, clean legacy `*.exe~` backups, and verify that the
new process owns the configured port before opening the browser. This prevents a
hidden bind failure from reopening an older embedded UI. It does not add CUDA
load/chat evidence or lower R13.

Latency-control mitigation (2026-07-13): requests use a reviewed output-token cap
(default 256), explicit automatic/off reasoning maps to provider-native fields,
repair temperature zero is serialized, and warm managed calls skip repeated
health/model-list preflights. A live managed Gemma 4 12B Q4 regression probe then
showed automatic reasoning consuming both 256- and 512-token limits with zero
visible JSON. Reasoning-off and a 128-token managed reasoning budget both
produced valid JSON for the same request. Reasoning now defaults off, the current
pinned managed automatic path receives half the total budget, length finishes are explicit,
and repair retains context while requesting reasoning off. This is one diagnostic case,
not broad fixed-model quality evidence; R13 remains High.

Live-provider follow-up (2026-07-20): the installed managed `llama.cpp b9966`
CUDA runner loaded the imported Gemma 4 11.9B Q4_0 model on an isolated port and
completed a 13-turn state-aware motion matrix with no repairs or malformed
responses. Start/relative/curated speeds stayed within the test's 20–40%
envelope; hold, area clear, and chat-only turns were correct; five repeated
variation requests selected five distinct patterns before an older choice was
eligible. The same final service completed the matrix against Ollama/Granite
4.1 3B, using the bounded repair path where that smaller model needed it. This
supplies real CUDA load/chat and secondary-provider evidence without dispatching
to hardware. Curated downloads and hardware-fit guidance remain open, so R13
stays High.

Distribution mitigation (2026-08-02): a fresh Windows install exposed that a
present CUDA Toolkit is not sufficient for a Visual Studio CMake build when
NVIDIA's VS build customizations are missing. The managed path now downloads
the official `b9966` CPU archive or CUDA 12.4 runner/runtime archives, verifies
fixed sizes and SHA-256 digests, rejects unsafe archive paths, stages atomically,
probes commit `c749cb0`, and requires CUDA device detection before activation.
It ships the pinned MIT license and provenance manifest, needs no Git/CMake/
MSVC/MSYS2/CUDA Toolkit, and preserves valid legacy source-built runtimes. Real
network CPU and CUDA installs completed locally; the CUDA runner detected the
RTX GPU. R13 remains High for curated model downloads and hardware-fit guidance.

Runtime update follow-up (2026-09-30): the pin moved to `b11149` / `d2e5458`
(upstream `v0.5.0`). The E4B, 12B and 12B QAT catalog models measured the same
on it. An installed older runtime now updates at startup with the backend
already in use unless `ui.runtime_update_mode` is `manual`. The notification
center announces available, running and finished runtime updates (ADR 0036).

Managed-endpoint hardening (2026-07-21): live diagnosis found NVIDIA Broadcast
occupying the former fixed managed port 8080 while the installed CUDA runner and
Gemma model loaded normally on an isolated loopback port. Managed mode now keeps
8080 when available, otherwise selects a free loopback port before constructing
its HTTP client, and reports an early runner exit with bounded stderr instead of
polling an unrelated service for the full load timeout. Collision and early-exit
paths have regression coverage. This removes one local-service conflict but does
not change the remaining curated-download and hardware-fit work, so R13 stays
High.

Latency-consistency follow-up (2026-08-01): direct warm production-prompt probes
were stable at roughly 128-141 ms to first token and 553-654 ms total while two
persisted app turns took 32-34 seconds. The tail correlated with a cold
Autopilot decision, shared-GPU TTS that continued after cancellation, and a
dead-parent managed runner retaining about 7.1 GB. Managed startup preload is
now the default with an on-demand memory-saving option; Chat preempts in-flight
autonomous inference; speech interruption is an explicit policy; Faster Qwen
closes canceled streaming generators; and Windows children use Job Object
containment. Exact-path duplicate detection blocks a second managed launch and
requires user confirmation plus backend path revalidation before termination.
Per-message phase timings make future attribution inspectable. Eight isolated
complete-route turns measured one 1.836-second cache-fill request followed by
seven 379-614 ms requests, with one provider call and no repair in every turn.
Live simultaneous-TTS cancellation acceptance remains required, so R13 stays
High.

Ollama-import compatibility follow-up (2026-08-03): one Ollama manifest exposed
a single model layer, but its GGUF embedded Gemma 4 audio and vision components;
Ollama loaded that fused artifact while the pinned stock llama.cpp text runner
failed with a tensor-count mismatch. Managed import and inventory now parse a
bounded GGUF metadata section, reject split shards and embedded audio, vision,
or projector components with an actionable Ollama/text-only explanation, and
cache compatibility until the file changes. The parser accepted the installed
12B text-only Gemma and rejected the reported fused model in 40 ms total. Chat
also keeps a visible first-pass draft stable while a repair streams, preventing
the repair pass from looking like repeated generation. Fixture and UI regression
tests cover both paths; R13 remains High for the existing open work.

## R14: Per-Source Motion Path Divergence

Status 2026-10-01 (Freestyle): the generated stream supplies finite semantic
windows to the same engine, sampler, sanitizer and transport interface. It owns
no dispatch loop. Exact-overlap tests and a regression retaining timing/event
control history protect queued continuations. New session shapes freeze on
pause and never revive a stopped or finishing run. All 81 evaluated shared-plan
outputs and fake-transport captures are retained for visual review; hardware
feel remains open under R1. See [the review](freestyle-stream-review-2026-10-01.md).

Status 2026-09-05 (Creative v2 review): a native stroke vocabulary compiles into
the same prepared motion plan, sampler, sanitizer and conditional retargeting
path. It owns no additional motion loop or transport policy. Its local timing
uses the existing Creative runtime envelope; shared safety constants and
historical Flow fitting are unchanged. New seed selection happens on authored
edits/evolution, not during sampling. Mode changes, controller handoff and Stop
invalidate late replies. Two local models were evaluated with all failed
selections retained; Granite still omits compound requested edits, so schema
validity is not treated as intent verification. No new physical-device claim
is made. See [the Creative v2 evidence](creative-v2-motion-review-2026-09-05.md).

Status 2026-09-05 (Layered review): production chat, production Autopilot and
LLM Lab now carry cloned semantic Flow scores into the existing engine. There
is no independent motion loop or transport policy. Layered continuations
preserve the active score on failure and do not fall back to library patterns
or the legacy extra pace modulation. Fresh seeds change the realization;
captured seeds reproduce it. Shared-engine/fake-transport tests cover real model
responses, continuous retargeting, late mode changes and Stop; global Stop also
recognizes "Stop motion now" without waiting for inference. Planned motion and
captured wire output are reviewed separately from physical feel, which remains
open under R1. See [the Layered evidence](layered-motion-review-2026-09-05.md).

Level: High

Description:
StrokeGPT-ReVibed handled motion separately for chat, Freestyle, Edge/Milk,
trained patterns, and imported scripts. Protections (velocity caps, depth-jump
splitting, turn smoothing, stop/pause boundaries) added for one path did not
reach the others, which caused recurring mode-specific motion bugs.

Mitigation:

- one shared sampler/sanitizer for all sources (see `docs/motion-retargeting.md`,
  "Shared Sampling And Smoothing Protections")
- new sources produce semantic targets, never a parallel motion path
- import-boundary rules keep `modes`/`chat`/`llm` off `transport`

Exit evidence:

- a test asserts no motion source bypasses the shared path; protections are
  applied once and inherited by every caller

Status 2026-07-11: Phase 14 pattern and finite-program playback both construct
semantic `MotionTarget` content and enter the existing engine. API tests assert
engine ownership and disabled-pattern rejection; finite completion performs an
engine-owned Stop. Import-boundary tests still keep `patterns`, `chat`, and
`modes` away from transport internals. The audited Rockfire `manualqueue`
transport owner was deliberately not merged.

Status 2026-07-19: Chat Autopilot reuses Freestyle's mode lifecycle and emits
only resolved semantic pattern targets through `Engine.Start`/`ApplyTarget`.
Its control moved to Chat for information architecture, but the frontend still
sends only `mode:"autopilot"`; it does not construct motion or transport
payloads. Integration tests assert one continuous wire play across multiple
model-curated boundaries.

Status 2026-07-20: the full producer-to-owner audit still finds one dispatch
path. Buffered frames now merge authored knots with 25 ms probes under a 0.3%
error bound, loop seams preserve velocity when they are not reversals, and
retargets use a bounded C1 path blend. Import hygiene rejects <5% loop spans and
removes only rapid <=2% reversal chatter; slow subtle motion and finite programs
remain intact. Cloud's declared 1% endpoint resolution enables an engine-owned
0.8%-bounded fit that cuts catalog shallow-focus stationary wire time by 74%.
Unused raw Cloud/Bluetooth stroke/add/play HTTP routes were removed, so only the
engine calls mutating transport methods other than emergency Stop. Physical
feel and immediate stroke-envelope changes remain covered by R1/R22 rather than
being declared solved from simulation.

Status 2026-08-01: the bulk generated pattern regression did not create a
second dispatch path, but it exposed a parallel safety-policy exception in the
catalog tests. The active catalog includes those 171 clips through the ordinary
normalization and fitter path, while 170 remain behind the experimental-pattern
gate. The only exact-curve exemptions are the canonical `hard-and-regular` and
`playful-jerk` IDs carrying the `curated` tag. User-authored/imported content
still resolves to semantic targets and runs through the same engine; explicit
user library rows remain non-destructive data rather than being reclassified as
built-ins.

Status 2026-08-12: Autopilot's denser intra-segment speed texture remains a
same-pattern semantic `ApplyTarget` through the shared engine, so phase-preserving
handoffs and transport-independent bounds still apply. Timing-space guards keep
sampled waypoints at least six seconds apart with room for jitter, and the
worst measured boundary-plus-sway rate is 8.0 retargets/minute versus the
pre-change 9/minute ceiling. Pattern recency changes only the model-facing
allow-list; it does not create another motion or transport path.

Status 2026-08-13: normalized pattern speed is implemented inside the shared
motion planner, after semantic target admission and before the existing sampler
and transport owner. Chat, Autopilot, library audition, and programs still
produce `MotionTarget` values and do not gain a private clock or dispatch loop.
Video funscripts remain media-clock-locked and intentionally bypass loop-rate
normalization.

Status 2026-08-20: Dynamic LLM geometry also produces a semantic
`MotionTarget.Dynamic` and compiles to ordinary resolved loop content before
entering `Engine.Start`/`ApplyTarget`. It has no goroutine, transport import, or
dispatch API of its own. Interior anchors, slow variation, and velocity-aware
phase selection live in the shared planner; an API integration test verifies a
Dynamic start and update issue only one transport Play. Pattern and Dynamic
prompts are mutually exclusive, and an in-flight result is rejected if the
persisted mode changed before dispatch.

Status 2026-08-20 (alpha.25): a full-span Creative phrase at 96% variation
reproduced a process-ending empty-curve sample after floating-point endpoint
rounding reached `100.00000000000001`. The final semantic projection is now
clamped, plan compilation errors remain attached to the plan, and every Engine
admission/retarget path rejects them before transport work. Zero-value sampling
also fails stationary rather than panicking. Exhaustive variation/profile tests
cover the reduced case without adding a source-specific sampler or transport
path.

Status 2026-08-20 (alpha.26): explicit Creative span envelopes are compiled
inside the same `dynamicContent` resolver before ordinary curve validation.
They add no goroutine, transport method, device window mutation, or frontend
motion state. The trace records outer span, floor/profile, and backend-derived
phrase seed. Long-phrase phase search now scales with authored curve complexity
and scores the direction actually available after handoff; continuity tests
cover profile-to-profile retargets through the existing transition path.

Status 2026-08-22: multi-section Creative phrases remain one semantic
`MotionTarget.Dynamic` and one compiled loop; sections are not mode segments,
transport commands, goroutines, or queued playback owners. The Creative curve
profile is now C2 quintic Hermite with exact acceleration/jerk fitting, and its
whole-percent timing-aware simplifier still feeds the shared sampler and
declared transport resolution. Catalog/imported fitting is deliberately
unchanged. Focused tests cover C2 knot/seam continuity, monotonicity, all three
Handy profiles, quantized short-stroke timing, section reversal-length
diversity, one Play across retargets, and Stop-era lifecycle gates. No
post-change device command was issued, so R1/R22 subjective feel and transport
acceptance remain open.

## R15: Chat And Voice Delivery Ordering

Level: Medium

Description:
The old app sometimes spoke a reply the chat panel never displayed, and a
destructively drained global queue let one browser tab consume another's
messages.

Mitigation:

- lockstep chat-emit and TTS-enqueue; per-client cursors over a shared log;
  single-owner audio lease; model-error path kept out of history/TTS/motion
  (see ADR 0003, "Message And Audio Delivery Ordering")
- autonomous replies carry an ephemeral speech-request id on their canonical
  chat row, so the controller browser can play new lines without replaying
  initial history; an occupied TTS queue leaves later autonomous lines visible
  but does not deepen the speech backlog
- Phase 12 landed the substrate: versioned worker protocol with cancellation
  and queue-depth reporting, a core-owned serialized bounded queue, no-speech
  rejection (never an empty transcript into chat), and worker errors that
  terminate in the voice request log — never in history, TTS, or motion.
  The ordering trio itself (shared log + cursors, lockstep emit/enqueue,
  audio lease) is the first Phase 13 work item, before any real provider is
  wired to chat, because there is no audio playback to order against yet.

Exit evidence:

- tests cover spoken-equals-shown, multi-client cursor isolation, and the
  model-error path — **all three landed with the Phase 13 delivery-ordering
  foundation**: `TestSpokenReplyAlwaysMatchesDisplayedReply` (the enqueued
  TTS text is byte-identical to the logged reply, and only the controller
  can fetch the clip), `TestChatCursorsAreIsolatedAndMonotonicOverHTTP`, and
  `TestModelErrorsNeverEnterHistoryOrTTS`. The risk stays listed until a
  real provider (not the stub) has exercised the same path end to end.

Status 2026-07-19: PR #101 extends the same ordering to Chat Autopilot. Tests
cover browser-discoverable speech ids, no initial-history replay, and canceled
announcements staying out of the log. Real-provider and long-session queue
acceptance remain open.

## R16: Handy HSP Firmware v4 / API v3 Scope

Level: Medium

Description:
Dropping HAMP, HDSP, and firmware v3 (ADR 0006) means MagicHandy's Cloud REST
and Browser Bluetooth owners require Handy firmware v4 plus API v3 access and
have no fallback owner. Firmware v3 Handy hardware is unsupported. A missing,
revoked, or incompatible app Application ID also blocks Cloud REST HSP until
fixed, even if the user's connection key is valid. Intiface is a separate
transport-neutral owner for one selected `LinearCmd` actuator and does not
restore legacy Handy protocols.

Mitigation:

- ship and manage the app's own API v3 Application ID if Handy API terms allow;
  treat it as a public client identifier, not a secret, and keep a developer
  override for testing or future revocation
- the connection key stays the user's private credential
- detect and clearly report HSP-unavailable with concrete fix steps (Invariant 8)
- document the Handy-owner firmware v4 / API v3 requirement up front in
  README/setup, separately from Intiface requirements
- before Phase 16 packaging claims device support: review current Handy API
  docs for Handy 2 / Handy 2 Pro deltas (including the documented overclock
  mode) and expose per-device max-speed limits only from documentation —
  never guessed values (legacy notes item; see
  `docs/legacy-parity-sweep-2026-07.md` §D)
- keep StrokeGPT-ReVibed available for unsupported setups

Exit evidence:

- connect and HSP-unavailable paths give actionable guidance; the requirement is
  documented before first run; ordinary users do not have to find or paste an
  Application ID unless using the developer override

## R17: Local TTS Quality, Performance, And Module Lifecycle

Level: Medium

October 26 follow-up: a mid-stream CUDA allocation failure was reproduced with
an alive but unusable Qwen process. Managed stream failures now invalidate
readiness and explicit retry replaces the owned child. Loading has its own
supervisor-owned state, health polls cannot overwrite it, and canceled/stale
callers cannot stop a replacement. Parakeet child failures persist across
polls. The [pressure review](voice-reliability-review-2026-10-26.md) includes
recovery and shared-GPU measurements. The reporter's exact 12 GB configuration
remains untested, so the risk stays open.

Description:
The NeuTTS experiment proved the optional worker boundary and fast persistent
GPU synthesis, but repeated listening still found slurring, inconsistent
articulation, and fragile reference conditioning. ADR 0012 retires that
runtime rather than shipping a large custom codec and native-runner surface
that did not meet release quality.

Local cloning now uses one bounded OpenAI-compatible Go adapter with optional
Faster Qwen3-TTS or Chatterbox server modules. Those modules improve the model
choices but add isolated Python/PyTorch environments, multi-gigabyte downloads,
hardware-specific wheels, and long first loads. Quality, warm latency, clean
cancellation, browser playback, and GPU coexistence with the chat LLM require
direct acceptance; protocol compatibility alone cannot prove them.

Mitigation:

- keep Python, Torch, CUDA, and model code in an optional child process behind
  ADR 0003; preserve the `CGO_ENABLED=0` core
- install each module only through the main decision tree or explicit module
  script; both show the pinned source revision, license, model, hardware
  target, install root, and expected disk impact before consent
- serialize Hugging Face model-file finalization on Windows and materialize
  Faster Qwen into ordinary app-owned files rather than runtime snapshot links;
  bind those files to the selected repository with a checked manifest, reject
  linked materialized paths, and retry with retained files and local metadata
  only for that same repository after failure
- prepare updates in a fresh permanent version directory under an exclusive
  install lock; share app-owned uv downloads and copy same-repository Qwen model
  seeds without modifying the live environment; promote the home index only
  after settings accept the candidate, retaining the old runtime for recovery
- keep Faster Qwen reference selection in Settings > Voice; command-line
  installation may finish without a reference, app status must distinguish
  that state from missing runtime files, and module updates must preserve
  GUI-owned reference values
- recommend Faster Qwen3-TTS only for NVIDIA/CUDA systems; use Chatterbox as
  the CPU/broader-hardware fallback and never advertise an unsupported Faster
  Qwen CPU mode
- bind managed servers to loopback, reject occupied ports, launch without a
  shell, suppress the Chatterbox standalone browser, and stop only a child the
  worker started
- bound request text, error bodies, response audio, queue depth, and deadlines;
  repair streamed WAV headers only after the bounded clip is retained; keep the
  playable core retention ceiling at 8 MiB per clip and nine clips (72 MiB
  worst case), with the same 8 MiB ceiling in each real TTS worker
- default managed Faster Qwen to fixed seed `1337`, expose explicit New seed
  and Varied controls, and reseed Python, NumPy, and Torch inside the server's
  serialized inference lock; never add this extension to generic compatible
  providers; bound managed generation to a generous text-proportional window so
  a sampled failure to emit an end token cannot monopolize the queue
- carry Faster Qwen seed and tone controls on each speech request so normal
  delivery edits preserve the loaded model and reference cache; for actual
  process-configuration changes, reconfigure and restore the persisted
  auto-launch roles instead of leaving a stopped worker behind
- verify the owned model-server child during health checks and clear stale
  readiness when it exits, so an explicit Start can relaunch it rather than
  returning success from the still-running adapter process
- recommend a clean, exact-transcript, 3-to-10-second Faster Qwen reference and
  retest with a shorter excerpt before treating stochastic sampling as the sole
  cause of inconsistent cloning
- keep bearer credentials environment-only, redact provider errors, and clear
  adapter credentials before launching a managed model server
- migrate retired provider selections to voice output off instead of silently
  choosing a replacement with different privacy and hardware implications
- keep ElevenLabs as an independent cloud option while local acceptance is
  incomplete

Exit evidence:

- on representative clean reference WAVs, capped listening finds no persistent
  slurring, truncation, speaker drift, or unexpected pace changes
- cold load, time to first playable audio, warm completion, and repeat latency
  are recorded for supported hardware and remain usable beside the selected
  local LLM
- cancellation terminates the active request, the next request succeeds, and
  unload/app shutdown leave no owned server process
- Firefox and Chromium play retained WAV output; auto-launch off never stops an
  external service; occupied-port and startup-failure states are actionable
- installer plan-only and saved-choice update paths change no files or settings

Status 2026-07-31: NeuTTS code, settings, UI, runner, reference encoder, and
llama.cpp coupling are removed. The generic adapter, main-installer and
standalone Faster Qwen3-TTS/Chatterbox paths, provider-scoped settings,
auto-launch ownership, migration, and automated protocol/lifecycle tests are
implemented. The clean-host path repairs WinGet, installs Git/uv, provisions
module-compatible Python 3.10 or 3.11 plus PyTorch/model assets, and does not
require a preinstalled compiler. Faster Qwen installation now deliberately
defers its reference WAV and exact transcript to Settings > Voice without
blocking runtime installation or allowing updates to erase those values.
Windows model downloads serialize finalization, materialize the Faster Qwen
runtime outside cache snapshot links, and retry with retained files and local
metadata, avoiding `WinError 1314` and incomplete-link failures on ordinary
non-Developer-Mode accounts. Interrupted installs can resume before module
state exists without
discarding completed packages or treating installer-generated metadata as a
source edit, and nested module verification no longer invalidates the parent
installer: TTS module scripts now run in an isolated Windows PowerShell process
before launcher and state finalization continue. Qwen seed and tone saves now
apply per request without stopping the resident model; true runtime changes
restore auto-launch policy, and owned-child exits invalidate cached readiness.
A one-frame full-path warm-up reduced the measured local cold start from 14.82
to 13.06 seconds while retaining about 0.40 seconds to first audio. Live
listening, broader latency, browser, and VRAM
acceptance remains open. Historical NeuTTS measurements remain in
`docs/goal-scorecard.md` and `docs/perf-baseline.md`; they are not evidence for
the replacement modules.

Status 2026-09-08: [ADR 0028](decisions/0028-ai-runtime-lifetimes.md) and the
[AI implementation](ai-runtime-improvements-2026-09-08.md) add permanent staged
runtimes, atomic voice terminal transitions, bounded pipe writes and shared
adapter job cancellation. Qwen/Chatterbox use a bounded asynchronous inference
bridge and private child routes. PCM speech streams through the Go worker/core
and controller-gated browser playback; scoped ElevenLabs account-read denial
does not veto speech. Automated lifecycle, framing and installer fixtures pass.
Real-model listening, full-install activation/rollback recovery, first-audible
latency and simultaneous local-LLM GPU acceptance remain open; R17 stays Medium.

Status 2026-11-25: ElevenLabs speech had stopped working for new and
restricted keys. The default voice had become a Voice Library voice that free
plans cannot use through the API. ElevenLabs had also started answering a
missing key permission with `401` instead of `403`, so restricted keys failed
the worker's account probe. Speak replies did not start the worker, and
30–60 second timeouts cut off long replies. The worker now probes the model
list and treats a missing permission as non-fatal. Old settings move to a
default voice that every plan can use. Classified ElevenLabs errors (plan,
credits, paused free use, rate limits) reach the Chat status line. ElevenLabs
can change account rules without notice. The opt-in live test
(`docs/voice-elevenlabs.md`) is the check to rerun when reports arrive.
Spoken text follows ElevenLabs' Prohibited Use Policy, and Settings states that
plainly. See [ADR 0075](decisions/0075-elevenlabs-catalog-in-core.md).

## R18: LAN And Mobile Secure-Context Requirements

Level: Medium

Description:
Web Bluetooth and browser microphone capture only work in secure contexts.
`http://localhost` qualifies, so the default single-machine setup is fine, but
any LAN/mobile use of Bluetooth dispatch or voice input requires HTTPS on a
LAN address. StrokeGPT-ReVibed needed a generated local CA, an Android
certificate-helper endpoint, and exact-IP certificate SANs to make mobile
Chrome work — a large support surface that is easy to promise accidentally by
saying "works on your phone".

Mitigation:

- keep localhost HTTP as the default boundary with no surprise login or
  certificate requirement
- allow LAN only as ADR 0017's atomic boundary: one exact private/link-local
  address, TLS 1.2+, a currently valid matching IP SAN, an operator-trusted CA,
  and at least one enabled backend account; reject wildcard, hostname, public,
  plain-HTTP, and uninitialized-account configurations before serving
- keep automatic local CA creation, renewal, client trust installation, and an
  Android certificate helper out until a real mobile pass defines a supportable
  lifecycle
- retain exact same-origin/Host enforcement, login throttling, opaque secure
  sessions, the controller lease, and authentication-independent Emergency Stop
- never describe Bluetooth or voice features as LAN/mobile-capable before the
  secure-context story exists

Exit evidence:

- a recorded decision on LAN/mobile scope, and — if in scope — a working
  documented HTTPS flow verified from a real mobile browser

Status 2026-07-09: Phase 13 records **localhost-only** microphone support.
MagicHandy does not claim LAN/mobile voice input. HTTPS, local CA, exact-IP
SANs, and Android certificate support remain a Phase 16 exposure decision.

Status 2026-08-28: Phase 20 and ADR 0017 implement the fail-closed backend
foundation without changing the default. `localhost`, IPv4 loopback, and IPv6
loopback HTTP remain available. An opt-in LAN listener requires an exact
private/link-local IP, a valid certificate/key matching that IP, and an enabled
account; every private route is authenticated, browser origins are exact, and
expired sessions can still issue Stop. Wildcard/hostname/public/HTTP LAN binds
fail before serving. Account GUI, automatic CA/trust lifecycle, and the real
mobile exit run remain open, so MagicHandy still does not claim supported
LAN/mobile microphone or Web Bluetooth behavior.

## R19: Datastore Migration And Budget Risk

Level: Medium

Description:
Moving the three JSON stores (settings, memory, prompt sets) into a single
SQLite datastore (ADR 0008, `modernc.org/sqlite`) introduces a schema, a
migration surface, a one-time JSON→SQLite import, and a new dependency that adds
binary size and RSS. A botched import or migration could lose user data; an
unmeasured dependency could erode the memory and binary budgets that justify the
rewrite; and SQLite's single-writer model can surface `database is locked` if
concurrency is handled naively.

Mitigation:

- pure-Go driver only (`modernc.org/sqlite`), preserving `CGO_ENABLED=0` and
  free cross-builds; never a CGo driver
- non-destructive one-time import: keep the JSON file contents (renamed
  `*.migrated`) rather than deleting them; each legacy domain imports inside a
  SQLite transaction and archives only after commit, with settings import
  reported in load status
- forward-only migrations keyed on `PRAGMA user_version`, run transactionally at
  open; negative and newer-than-binary versions are clear errors, never an
  index panic or silent downgrade; current schemas are checked for required
  tables, columns, indexes, foreign-key enforcement, and referential integrity
- schema v8 reserves the divergent Rockfire v4-v7 lineage and reconciles its
  core settings/prompt shapes idempotently while preserving uninterpreted LSO
  tables for the explicit migration phase
- one process-owned connection pool shared by all logical domains, with WAL,
  per-connection pragmas, a bounded four-connection pool, one warm idle
  connection, `busy_timeout`, and one serialized writer
- re-measure binary size and idle/active RSS when Phase 11B lands and record in
  `docs/goal-scorecard.md`; the Phase 11B RSS miss is recorded as a waiver, not
  silently relaxed
- preserve the redaction contract: the connection key is never returned by
  reads, diagnostics, or exports; the `.db` file carries the same at-rest
  sensitivity as `settings.json` did
- corrupt-store startup: `quick_check(1)` identifies physical corruption,
  quarantines the exact DB/WAL/SHM files in a private recovery directory, starts
  a fresh current schema, and reports only the backup path; logical schema
  damage still fails clearly rather than discarding data
- schema v10 archives invalid or oversized active settings documents before
  defaults become active, caps recovery history at 20, and never exposes the
  preserved document through public state or diagnostics
- restrict the data directory to `0700` and database sidecars to `0600` on
  POSIX; Windows uses the current user's profile ACL

Exit evidence:

- Phase 11B: settings, memory, and prompt sets round-trip through SQLite with
  tests; the JSON import is covered by fixtures (present, absent, corrupt);
  binary size remains within target; RSS has a recorded waiver; redaction tests
  still pass
- Phase 14: patterns, programs, and reversible feedback round-trip through
  SQLite; synthetic main-v2 and Rockfire-v7 fixtures migrate to v8 without data
  loss; pure-Go build and size budget remain green
- 2026-07-18 persistence audit: physical-corruption quarantine, settings
  recovery history, negative/newer-version handling, current-schema and
  foreign-key validation, transaction-panic rollback, private POSIX modes, and
  one shared production pool have focused regression coverage; the stripped
  binary remains below 30 MB and current idle RSS remains within the SQLite
  waiver

Relates to R8 (user migration) and R11 (goals unmeasured).

## R20: MagicHandy + LSO Merge Integration Risk

Level: Medium

Description:
Merging LSO's feature set (Intiface/Buttplug transport, motion blocks/queue,
personas, a feature-rich frontend, localization) onto the Go core brings large,
fast-moving surface from a different lineage and different structure/style
preferences. Without shared, enforced standards a merge of this size can erode
the properties that justify the rewrite: a second motion path or a transport
that bypasses the engine (R14), duplicated personalization/content systems that
drift, a heavier browser footprint than the efficiency goal allows, oversized
files or weakened CI gates slipped in to "make it pass," and committed runtime
data or duplicated build artifacts. Two parallel frontends or two motion-content
models shipping at once is the concrete failure mode.

Mitigation:

- one shared floor for every contributor and agent (`AGENTS.md`), enforced by CI
  on every branch before it merges to `main`; gates are strengthened, not
  weakened, as the surface grows
- new transports (e.g., Intiface) implement the `transport` interface only and
  are covered by the motion safety gate; every motion source produces semantic
  targets for the shared engine (no parallel path, R14)
- converge duplicated systems: one canonical frontend, one personalization
  model, one motion-content model — decided deliberately and recorded as ADRs
  (`docs/lso-merge-integration.md`, `docs/lso-merge-alternatives.md`), not
  defaulted-into by merge order
- re-measure RSS, binary size, and browser bundle cost as capability lands, and
  record it in `docs/goal-scorecard.md`; heavy UI features must earn their weight
- repository hygiene: no committed `*.db`/`-wal`/`-shm`, caches, `node_modules`,
  `.scratch/`, or duplicated large binaries; split oversized files rather than
  raising the budget by default

Exit evidence:

- the merged app ships one frontend, one motion path, and one personalization
  model; CI (Go + frontend) is green with no weakened gates; budgets are
  re-measured and recorded; the open merge decisions are settled as ADRs

Relates to R14 (per-source motion divergence), R11 (goals unmeasured), R9 (UI
regression), and R8 (user migration).

## R21: Imported Motion Content Risk

Level: High

Description:
Pattern share files and third-party funscripts are untrusted inputs that can be
huge, malformed, nearly stationary, unexpectedly long, or physically harsh.
Treating media-timed scripts as repeatable patterns can also preserve long
inactive gaps or normalize an unusable span into misleading motion.

Mitigation:

- cap source files and request bodies at 8 MiB, browser-inspected sources at
  20,480 actions, selected/backend payloads at 4096 actions, durations at 24
  hours, and stored pattern/program capacities; reject unknown declared schemas,
  malformed metadata, missing positions, and non-finite/out-of-range values in
  both the browser inspection path and backend parser
- distinguish finite programs from repeatable patterns at schema, API, and
  engine levels; only explicit pattern import strips long stationary gaps and
  normalizes relative amplitude
- validate/simplify authoring input server-side and preview with the exact
  backend sampler; merge backend-owned knots into compact rendered previews so
  long-cycle reversals cannot disappear through uniform-sample aliasing; never
  execute raw file payloads or construct transport commands from imported data
- snap trims to source actions and display their exact duration; keep waveform,
  selection shading, pointer mapping, and fixed-size trim targets in one
  coordinate system; keep zoom/pan independent from selected and submitted
  content, provide direct proportional viewport scrolling, release wheel input
  at zoom limits, preserve every selected knot when importing a finite program,
  and reject loop selections above the 255 essential-knot storage bound without
  imposing a false 6.6-second maximum
- route all playback through the shared engine and user speed/stroke envelope;
  controller ownership, Pause, and global Stop remain unchanged
- for generated catalog loops, reject repeated fixed-endpoint micro-strokes and
  repeated same-span runs before the acceleration/reversal fitter; keep
  user-tested timing-preserved promotions visibly `curated` instead of implying
  that generated-motion budgets were applied

Exit evidence:

- malformed/bounds/inversion/gap fixtures pass; imported program completion and
  shared-engine ownership pass at the HTTP layer; a capped real-device sample
  confirms generated and imported content has no unexpected stop, step, or
  reversal behavior

Status 2026-07-19: browser/backend malformed-input tests pass. The Import tab
also passes focused zoomed-coordinate and payload tests plus rendered 1280x800
and 390x844 checks. Both trim targets measure 44 CSS pixels, fitted boundaries
remain inside the frame, vertical wheel input zooms around the cursor, horizontal
wheel input pans, and a proportional pointer/keyboard scrollbar moves the
viewport directly. An isolated backend persisted the trimmed fixture at the
displayed 4:15 duration with all 16 selected knots. Physical-feel evidence
remains open. Three real-world scratch funscripts (3,536-7,394 actions over
20-37 minutes) confirmed that valid 12-20 second loop slices preserve their
duration, while the old 74-point card preview omitted 102-190 stored knot times.
Compact previews now insert saved knots, and impossible dense selections are
blocked before upload by the backend's essential-knot contract.

Status 2026-07-20: live curation identified and retired six built-ins that
combined a fixed return point with 10-20% micro-strokes or repeated 30-40%
spans near the reversal floor. Six replacement source cycles now have a 30%
per-travel floor, at least four amplitude bands, bounded endpoint reuse, and no
long equal-amplitude run before the existing acceleration/reversal fit. Only
those six carry the experimental gate. `Hard and Regular` and `playful jerk`
preserve their accepted user timing under a `curated` tag. Automated hardware
motion was not run for the replacements; their below-40% physical-feel pass
remains open.

Status 2026-08-01: a later bulk generator placed 171 clips into the enabled
catalog without the generator motion budgets above; one traced clip reversed
20% of travel every 40 ms. All 171 remain active without a bulk exemption. A v3
manifest and tests enforce source identity, normal speed controls, complete
roughly 450 ms resampling for the 165 source curves outside hard budgets,
low-prominence reversal removal, and final acceleration/reversal compliance.
The established feel envelope labels 170 experimental and leaves only `Easy
Drive 4` normally labeled. The offline generator has no live-app posting path,
and the Go bulk importer requires explicit experimental acknowledgment. These
controls do not substitute for capped hardware acceptance.

Status 2026-08-13: the quality pass now ships 59 generated survivors rather
than all 171. Fifty remain experimental and nine clear the fitted-feel gate.
Model-facing metadata was rewritten around geometry and relative rhythm;
legacy pace-biased IDs remain only for persistence and are replaced by opaque
handles in prompts. A narrow seed migration updates untouched legacy default
names while preserving user renames, enablement, weights, and feedback. Runtime
speed normalization prevents authored travel rate from silently overriding the
LLM or user's requested pace. Capped physical acceptance remains required.

Status 2026-08-14: a retained Cloud trace separated a reported stop in `Hard
and Regular` from transport starvation. HSP point times stayed continuous and
accepted, but mean-rate normalization stretched its disproportionately long
26-point return into a roughly one-second sub-perceptual leg at 40%. A catalog
sweep found the same accidental runtime dwell in `Deep-Partial Sequence`.
Two-cycle sampling also found a 360 ms `Tease` slowdown split across its loop
seam. Their turning positions remain unchanged while the bad leg timing is
rebalanced. Planner and Cloud-resolution tests now cap continuous motion below
45% travel/s at 250 ms for default patterns without intentional holds. The
post-fix physical-feel check remains open; the failing scenario used Cloud REST
at 35-40%, roughly 322-379 ms request latency, with one later unrelated network
failure followed by a successful Stop.

Relates to R1 (real-device validation), R8 (migration), and R14 (one motion
path).

## R22: Third Dispatch Owner (Intiface) Surface Risk

Level: Medium

Description:
ADR 0010 adds Intiface/Buttplug as a third dispatch owner. Unlike the two
Handy owners, it is immediate-mode: a host-side pacer schedules every command
in wall time, with no device-side buffer, starving report, or stroke-window
projection. New failure modes (timer drift, underrun, missed stop-preemption,
double or missed window projection) could make the same motion feel different
per owner or, worse, weaken stop behavior on one path. Buttplug-side devices
also vary widely in actuator limits the Handy owners never see.

Mitigation:

- one owner-agnostic contract suite (Phase 14B.0): exactly-once window
  projection, exactly-once reverse mapping, stop preemption, honest health
  reporting, and no resampling — run against every owner including a fake
  Buttplug server
- motion-feel shaping (PCHIP, acceleration/reversal budgets, cycle and dwell
  floors) stays engine/generator-side so owners cannot diverge by design
- the pacer detects its own underrun and reports honest playback state; the
  stop-and-report rule (ADR 0006) applies — never a silent fallback
- absolute-deadline writes do not await the preceding ACK; an eight-command
  bounded ledger correlates responses under transport-owned deadlines, while
  missing/rejected ACKs invalidate the generation and force Stop without retry
- expired segments are discarded instead of replayed in a burst; live lateness
  has a 25% duration-compression bound, and per-wire timing/ACK telemetry is
  included in `motion_trace.v3`
- startup anchors the first neutral point before the shared playback clock
  starts; reverse mapping is fixed at append time while the min/max envelope
  retains the cross-owner immediate-update contract
- selected `DeviceMessageTimingGap` raises the shared sampler cadence and
  selected `StepCount` is exposed as an honest physical resolution limit
- Buttplug ping keepalive stays enabled so Intiface attempts device Stop if
  MagicHandy dies; the installed driver must actually implement that Stop
- live validation drives the same Handy through all three owners as a direct
  like-for-like consistency measurement before the owner is recommended

Exit evidence:

- contract suite green for all owners; Stop/owner-switch/goroutine-lifecycle
  gates extended to Intiface; a real-device session confirms matched feel on
  the same Handy over Cloud REST and Intiface and clean stop behavior on a
  non-Handy Buttplug device if available

Implementation status (updated 2026-07-13): the neutral-frame and shared Stop-preemption
suites plus fake-server handshake, keepalive, selection, underrun, rejection,
Stop, Close, HTTP runtime, and UI tests are implemented. Matched capped Handy
runs over Intiface and Cloud REST passed Start, Pause, phase-preserving Resume,
reverse quick refresh, active and repeated-idle Stop, and close-time Stop where
applicable, without starvation. Automated delayed/missing/rejected ACK,
deadline, coalescing, startup-anchor, timing-capability, concurrent Stop/Close,
and wire-telemetry cases now cover the immediate-mode deficiencies found in the
follow-up review. The risk remains Medium until the revised pacer receives a
matched subjective run; no non-Handy linear device was available for the
conditional run.

Review update 2026-07-20: adaptive buffered owners preserve authored knots,
while an Intiface frame deliberately stays on the selected device timing floor
and is tested not to inject a closer knot. The claimed 0.1% Bluetooth firmware
resolution was incorrect (see September 20 correction below); both Handy HSP
owners use integer percent. A matched subjective run of shallow patterns and active envelope
changes is still required, so the risk remains Medium.

Review update 2026-07-21: selected Intiface `StepCount` now participates in the
shared quantization-aware reduction after scaling through the stroke window.
Cloud and Browser Bluetooth align the engine clock to accepted Play rather than
including setup/prebuffer time. A capped Cloud retarget checklist completed 15
commands without failure or starvation and ended in confirmed Stop; corrected
clocking reduced the run from 13 add batches / 125 points to 10 / 90. The risk
remains Medium pending the matched subjective Intiface run and a non-Handy
linear-device check.

Review update 2026-10-15: matched Original Handy firmware 4.3.0 runs at 20%/35%
reproduced hesitation and catch-up on Intiface Central 3.2.2+46, while Cloud was
smoother. Equivalent planned mean travel does not establish equivalent physical
motion. The real device advertises a 100 ms command gap (110 ms with margin);
normal server ACKs precede the 50 ms device-task batch and GATT write. No late
host sends were recorded, leaving downstream timing and HDSP dynamics open.
The sampler experiments are parked because modest fit improvements do not
resolve that distinction. See the [release review](release-motion-review-2026-10-15.md).

Physical follow-up: the operator found the denser sampler worse, but wider
spacing smoother on full sweeps and pace waves, fairly close to Cloud, and
natural in a repeated Creative v2 comparison. The integrated 180 ms preference
preserves the server's hard limit and exact reversal times; it does not reject
otherwise representable fast turns. The 144-case review preserves Cloud and
generic linear-device output and records increased intermediate curve error,
especially at higher speeds. Physical evidence is limited to the original
Handy at 35%; restricted-window and higher-speed feel remain open. See the
[sampling report](intiface-smoothness-review-2026-10-15.md). R23 remains a
separate upstream Stop-delivery issue.

Relates to R1 (real-device validation), R14 (one motion path), R16 (device
coverage), and R20 (LSO merge integration).

## R23: Emergency Stop Delivery Gaps

Level: Critical

Review update 2026-10-15: a verified-source audit of Central 3.2.2+46's pinned
buttplug_server 12.0.2 found that generic Stop generation skips position
features. For the tested Handy's sole position feature, an empty Stop returns
`Ok` without a hardware command or device-task barrier. Pre-Stop commands can
remain queued downstream after this ACK. App-side generation fencing cannot
cancel that server queue, and neither a v4 migration nor a guessed position
hold fixes it. The previously recorded Intiface Stop receipts must not be
described as physical-stop proof. Release acceptance requires the device Stop
and queue ordering to be fixed/verified, followed by an observed unloaded test;
firmware final-target/coast behavior and motor-stop latency remain unmeasured.
Native Handy HSP/Cloud retain their actual Stop paths, with command receipt
still distinguished from physical feedback. See the
[October 15 evidence and next checks](release-motion-review-2026-10-15.md).

Upstream follow-up: [Buttplug issue 971](https://github.com/buttplugio/buttplug/issues/971)
includes a public HDSP Stop/write-result candidate with eight passing focused
regressions. It is not installed or bundled. Deferred-command ordering,
aggregate Stop results and physical validation remain open, so R23 stays
Critical. See the [integration record](release-device-integration-2026-10-15.md).

Release-scope follow-up: the maintainer directed continued publication work
after the observed smoothness comparison, leaving the Stop fix upstream.
[ADR 0049](decisions/0049-alpha62-external-stop-limitation.md) records this
disclosed alpha limitation. It does not close the above physical Stop exit
criteria or weaken app-side cancellation, dispatch or CI requirements.

Description:
The permanent Stop control is mounted outside routes. Active, paused,
repeated-idle, and no-engine requests cancel local work and attempt the selected
owner, with explicit errors when transport delivery fails. An unreachable
backend still cannot forward a Browser Bluetooth command, and no path may infer
physical delivery from local stopped state alone.

Implementation status (2026-07-12): active, paused, idle-engine, and no-engine
paths now attempt the selected transport; unavailable owners preserve local
stopped state while returning an explicit error. Intiface hardware produced
distinct successful active and repeated-idle Stop commands plus a recorded
close-time Stop. Browser-backend loss and current Cloud/Browser hardware retry
evidence remain open, so the risk stays Critical.

Implementation status (2026-07-27): all public owner Stop routes now enter one
global coordinator that advances the Stop epoch, invalidates media/chat/voice
work without waiting behind ordinary media lifecycle work, stops modes, and
then stops the engine or selected owner. Disconnect and owner-selection paths
use the same admission closure before owner-specific teardown. Automated race,
stale-media, canceled-dispatch, and shutdown-stream regressions cover the new
coordination; hardware retry evidence remains open.

Mitigation:

- retain regression coverage that every Stop request attempts the selected
  dispatch owner whenever available, including idle-engine and no-engine states
- preserve the current invariant that local planners and motion state stop even
  when transport delivery fails; surface the failure instead of claiming
  physical delivery
- complete current Cloud REST and Browser Bluetooth hardware checks for retry,
  owner-switch, and failed-delivery reporting; retain backend-loss coverage
- keep Stop mounted outside routes and controller ownership gates

Exit evidence:

- automated tests prove unconditional delivery attempts and local teardown for
  active, paused, idle, no-engine, read-only, owner-switch, and transport-error
  paths; capped hardware checks record Cloud REST and Browser Bluetooth results

Relates to R1 (real-device validation), R3 (transport behavior), and R9 (UI
safety regression).

## R24: Browser Microphone And Managed ASR Format Mismatch

Level: High

Description:
Browser voice input records WebM/Opus or Ogg, while the managed parakeet.cpp
path accepts WAV input. The original implementation forwarded compressed bytes
unchanged and was incompatible with the default managed microphone path. The UI
now decodes the recording, downmixes and resamples it to 16 kHz mono, and emits
real PCM16 WAV before submission; the managed API rejects non-WAV content.
The original control also acquired and destroyed the microphone for every
utterance, so speech begun during browser device/DSP startup was unrecoverable.
Its first "hands-free" revision merely recorded one fixed interval and stopped,
which did not satisfy the interaction contract.

Mitigation:

- run an end-to-end browser MediaRecorder sample through the pinned managed
  runner before claiming push-to-talk acceptance
- keep browser-side WAV conversion bounded; native audio dependencies must not
  enter the pure-Go core
- keep user-started hands-free capture active until manual stop; use bounded
  browser VAD with pre-roll, calibration, sensitivity/end-of-speech controls,
  and a bounded queue of three phrases plus one reserved short candidate.
  The browser owns microphone permission and device selection
- upload raw audio and use a private process-session worker `audio_ref`; never
  log or diagnose captures, remove terminal work immediately, remove the owned
  session on shutdown, and reap stale crashed sessions after the bounded request
  window
- reject unsupported formats with a visible actionable error rather than
  forwarding bytes optimistically
- retain fixture tests for every accepted browser format and the WAV provider
  contract

Exit evidence:

- Chrome/Edge localhost push-to-talk and repeated hands-free phrases produce
  accurate transcripts through the pinned managed Parakeet install, with
  format/error tests and no core CGo dependency

Status 2026-07-15: the deterministic format mismatch, repeated cold-start path,
and fixed-interval pseudo-hands-free behavior are fixed. Hands-free now uses an
AudioWorklet, bounded VAD/pre-roll, sequential phrase submission, persisted
tuning controls, raw HTTP upload, session-scoped `audio_ref` staging, backend
Stop-generation fencing, and lifecycle/boundary regression tests. The engine
also rejects starts admitted before its latest Stop, covering delayed non-chat
motion requests. A production-boundary fixture run started the installed CPU
runner and pinned model, transcribed the official Dave WAV after canonical
16 kHz normalization, stopped the worker, and left no related process running.
A real Chrome/Edge run through the pinned runner/model remains required to close
the risk and quantify first-word accuracy and end-to-end latency.

On 13 December 2026 the [Silero evaluation](speech-detectors-2026-12-13.md)
confirmed two expected WAVs and no late frames in Edge with a synthetic
media stream. The isolated CUDA ASR run completed 346/346 uploads and
matched 335 prompts exactly. Noise can still change Pause or Stop into a
different word. All detectors accepted speech playback alone. Hands-free
overlap with scheduled app speech stays in the draft. Acoustic echo-rejection
testing is planned. The independent Emergency Stop remains essential.
Physical microphone acceptance remains open.

Relates to R17 (voice dependency and latency risk) and R18 (browser security and
LAN microphone access).

## R25: Browser-Clock Media Sync Alignment

Level: High

Description:
Phase 18's synchronized funscript player uses the browser video as
its clock while device commands cross transports with different buffering and
wire latency. Poor anchoring, over-eager drift correction, a lost heartbeat, or
a seek race could make motion visibly late, jump phases, or continue after the
player is no longer authoritative.

Mitigation:

- keep media as a semantic client of the one motion engine; it never imports or
  dispatches to a transport directly
- make the video clock authoritative through explicit controller-gated
  play/pause/seek/heartbeat events, one bounded sync session, and generation
  fencing around seeks and replacement
- use app-owned paired-video controls with explicit scrub start/commit/cancel;
  hold the video at one captured timestamp until motion is armed instead of
  inferring intent from browser event timing
- fence every mounted player with a random session id and monotonic event
  sequence so late close/arm requests cannot cross session ownership
- Stop and explicitly re-arm on seek completion, rate change, confirmed/hard
  drift, or an effective video-speed-policy change; never phase-jump or rewrite
  an already buffered transport queue
- require future browser data before arming; actual `waiting` and decode failure
  Stop motion, while an advisory `stalled` event alone does not stop a player
  that still has buffered data
- stop after bounded heartbeat loss, preserve unconditional Stop, and expose
  anchor/drift/re-arm and media-speed-policy state in `motion_trace.v3`
- require fake-transport integration tests before device use, followed by a
  capped real-device alignment session across the supported owners

Exit evidence:

- M2 tests cover play readiness, seek, pause, resume, waiting/recovery, decode
  failure, ended, stale/reordered session events, calibrated/confirmed/hard
  drift, heartbeat loss, Stop, media speed-policy changes, and controller loss
  with one engine play path and no goroutine leaks
- M3 records trace-derived drift and subjective alignment on real hardware

Status 2026-07-22: M1-M2 are implemented. Exact-name scripts share one bounded
loader between the timeline and engine. The fake-transport path covers explicit
play after browser readiness, passive heartbeat, seek Stop/re-arm, pause,
waiting/canplay recovery, decode failure, end, heartbeat loss, Emergency Stop
generation fencing, closed-player request reordering, controller gates, and
clean invalidation when the effective video speed policy changes. Heartbeats
cannot start motion. The UI holds video while arming, labels read-only playback
as timeline-only, and leaves ordinary video usable when a script is invalid or
complete. R25 remains High until subjective alignment and supported-owner
evidence satisfy M3.

Review update 2026-07-22: the retained failing trace exposed both shallow Cloud
coverage and a later center-amplitude transform that was incorrectly labeled a
speed limit. Media now selects a 10-second Cloud minimum, prebuffers in
owner-capped batches, emits exact authored knots across engine chunks, and
preserves authored positions by default. The optional cap bounds each authored
segment's displacement without changing its timestamp or direction, and an
active policy change requires Stop/re-arm.

A capped post-fix Cloud run at 01:17 kept sixteen heartbeats `following` with
1 ms calibrated drift, 327-364 ms successful append latency, source-exact
reversals, and no starvation. A separate 01:16 to 01:30 seek re-armed once and
stayed healthy. R25 remains High for subjective continuity confirmation and
matched Browser Bluetooth/Intiface evidence.

Review update 2026-07-30: paired videos no longer expose native controls that
can advance the media clock before the application takes over. Play freezes at
the click timestamp until the backend confirms an active arm. Long pointer
scrubs preserve their start-time play intent without a timeout, issue one Stop,
and re-arm once at the committed timestamp; paused scrubs stay paused. Script
filter writes use the same freeze/stop/re-arm lifecycle. Focused browser tests
cover these paths, but no new real-device run was authorized for this pass, so
R25 remains High and M3 is unchanged.

Review update 2026-09-06: pending scrub/filter continuations are revoked on Stop
and controller loss; obsolete heartbeat results cannot overwrite current
playback. Failed Stop barriers cannot auto-resume, repeated buffering preserves
the outstanding barrier, metadata does not reset a live session, and canceled
backend arms are rejected before replacing motion. Decoder `seeked` readiness,
latest-commit ordering, and held keyboard gestures have regression coverage.
Equivalent incremental smoothing removes a reproduced 9.99-second maximum-size
seek stall without changing filter policy. Simulator browser seeks and Stop,
full race/goleak gates, and 10,000 filter-equivalence fixtures pass. See the
[review](video-playback-review-2026-09-06.md). R25 remains High; no new physical
transport or subjective-alignment evidence is claimed.

Relates to R1 (real-device validation), R3 (transport behavior), R9 (UI safety
regression), R14 (one motion path), and R23 (Stop delivery).

Filter-quality review 2026-09-06: local shared-engine rounding now joins
position/velocity/acceleration; conservative smoothing preserves major peaks,
and backend reports expose reduced reach, shifted apex times and skipped
corners. The 216-case compiled/wire atlas and simulator filter/seek/Stop trace
are retained in the [review](funscript-filter-review-2026-09-06.md). Deliberate
hold shoulders, short skipped corners and quantization remain explicit limits.
R25 remains High; no physical alignment or smoothness acceptance is claimed.

## R26: Library Auto-Scan And Catalog Cleanup

Level: Medium

Description:
An opted-in startup scan performs bounded filesystem IO without a foreground
browser action. Automatic cleanup could also erase useful catalog state when a
removable/network location is offline, only partly readable, or truncated by a
scan bound. Follow-up thumbnail generation or conversion can amplify that work.

Mitigation:

- startup scanning is off by default, runs at most once per core start, and has
  no timer or watcher
- manual and startup triggers use one scanner, one polled backend state, one
  cancellation path, and one structured scan summary
- cleanup deletes catalog rows and owned cached thumbnails only, never source
  media, and only after the corresponding root was enumerated completely
- unavailable, cancelled, permission-failed, and file-limit-truncated roots
  preserve every unseen row regardless of the cleanup preference
- a cancelled or failed scan never starts thumbnail or conversion follow-up
  work; successful follow-ups remain bounded, cancellable, and visible in the
  shell notification center
- tests cover startup opt-in, cleanup on/off, complete-root deletion, partial
  root preservation, and legacy-setting defaults

Exit evidence:

- automated scanner/config/HTTP tests stay green and a temporary-root UI run
  shows startup activity, completion, warning, and cleanup summaries without
  touching source media

Status 2026-07-28: mitigations are implemented. The risk remains Medium pending
a Windows removable-drive and unavailable-network-root acceptance pass.

## R27: Portable Persona Archive Input Risk

Level: Low

Description:
Persona share files combine user-authored prompt text, lore, and an optional
image in a ZIP container. A malformed or hostile archive could attempt path
traversal, decompression amplification, oversized allocation, ID collision,
unsupported future semantics, or smuggling of settings and motion privileges.

Mitigation:

- accept exactly `persona.json` and an optionally declared `portrait.jpg`;
  reject directories, non-regular files, unknown/duplicate names, unknown JSON
  fields, and unsupported schema versions
- cap the compressed request at 4 MiB and independently cap declared and actual
  uncompressed manifest/portrait reads before allocation
- decode and dimension-check the JPEG, and apply the same persona/lore bounds
  used by direct editing before any database write
- generate fresh persona, lore, and custom behavior-profile IDs; resolve
  built-in profiles to the importing build's trusted local definition
- never carry sessions, timestamps, controller state, settings, memories,
  anatomy, capability gates, motion limits, or executable content
- require the active controller and the normal chat/Autopilot mutation lock for
  import; keep export read-only and serve it as a nosniff attachment

Exit evidence:

- store and HTTP tests cover round trips, fresh IDs, custom/built-in behavior
  profiles, lore/portrait preservation, runtime-metadata exclusion, traversal,
  unknown fields/files, asset mismatches, decompression bounds, controller
  ownership, and oversized bodies

Status 2026-07-30: mitigations and automated evidence are implemented. Keep the
risk open at Low until archives exported on one release are imported by a later
release during release-upgrade acceptance.

## R28: Windows Packaging And Optional Provisioning Trust

Level: High

Description:
The Windows setup shell installs an executable that can later launch
multi-gigabyte optional provisioning: managed runtime archives, Python
environments, GPU runtime packages, and model downloads. Unsigned development
artifacts also trigger Windows reputation warnings and provide no publisher
identity. A stale helper, unverified payload, accidental release publication,
or silent replay of old installer choices could change the machine or replace a
working runtime without informed consent.

Mitigation:

- build the setup EXE and portable ZIP from one staged payload with exact commit
  provenance, GPL source URL, per-file SHA-256 manifest, and outer checksums
- keep the pull-request workflow read-only and artifact-only; label its unsigned
  setup output `unsigned-ci`, retain it briefly, and give it no release path
- require `ReviewedUnsignedPublic` plus Microsoft's completed false-positive
  case ID and the explicitly approved alpha.8 through alpha.11 and alpha.13 through alpha.37 versions for unsigned setup
  publication; build into a dedicated public directory and lifecycle-test that
  exact setup before publishing three explicit paths
- retain `PortablePublic` as a fail-closed fallback: build no setup, verify the
  ZIP and one-entry checksum, scan the exact public directory, and publish only
  those two explicit paths
- keep Inno Setup thin: files, shortcuts, uninstall metadata, and launch only;
  all optional decisions and progress remain in the backend-authoritative GUI
- download curated chat models only from a built-in catalog of
  content-addressed registry blobs pinned by size and SHA-256, never from a
  user-supplied URL; resume partials, hash every byte before commit, and show
  license and source before the reviewed plan runs (ADR 0034)
- collect optional runtime/voice choices without executing them, show purpose,
  license, hardware, and disk cost first, then require one controller-gated GUI
  action to submit the reviewed installation plan
- keep that plan in one sequential cancellable backend queue with per-component
  state, bounded terminal output, process-tree teardown, and resumable partial
  downloads
- install managed llama.cpp only from official pinned CPU/CUDA archives with
  fixed size and SHA-256 checks, safe extraction, a bundled upstream license,
  staged commit/device probes, and atomic activation; do not provision a C++ or
  CUDA compiler toolchain for that path
- make source updates core-only so saved legacy installer state cannot silently
  rebuild llama.cpp, Parakeet, or a Python environment
- make uninstall data disposition explicit: recommend a bounded purge of the
  packaged `%APPDATA%\MagicHandy` root for clean reinstall, support explicit
  retention, and never infer or delete external/custom paths
- keep packaged defaults on loopback; Phase 20's LAN HTTPS/account flags remain
  explicit operator configuration outside the installer GUI until R18 mobile
  trust/renewal evidence exists. Automatic update application remains deferred
  until its signing, rollback, and motion-stop design exists
- keep release discovery read-only and opt-out: query only the canonical GitHub
  release list, select the highest backend-compatible stable or progressive
  prerelease version, cache and conditionally revalidate it, construct the
  release link locally, send no credentials, and never download or execute an artifact

Exit evidence:

- CI verifies payload/outer hashes and performs silent install, version, and
  uninstall smoke tests
- a clean standard Windows account installs, configures, updates, repairs an
  interrupted optional module, and uninstalls without preinstalled developer
  dependencies or undisclosed prompts
- a public setup release has valid, timestamped Authenticode on the installer
  and every payload executable through a documented protected process

Status 2026-08-03: the unsigned alpha.6 setup executable was classified at
launch as `Behavior:Win32/DefenseEvasion.A!ml` and its GitHub Release was
withdrawn. Exact checksum and CI provenance did not mitigate the absent
publisher identity or justify a security bypass. The file was submitted to
Microsoft for analysis. Microsoft completed case
`15c1e36d-fb35-4c5d-85de-83707169818a` with final determination `Not malware`,
reported no current cloud or client detection, and removed the detection.
ADR 0014 now separates pull-request `UnsignedCI`, version-bound reviewed alpha.8
through alpha.11 and alpha.13 through alpha.37, withdrawn portable-only alpha.12, and timestamped
`SignedPublic` policies. Release acceptance still
verifies every staged and outer hash, custom and Program Files installs,
shortcut/ARP metadata, active-process over-install, retained settings, explicit
data retention, bounded clean purge, and fresh state after reinstall. R28
remains High pending broader clean-machine voice acceptance and provisioned
production signing. The managed llama.cpp CPU and CUDA bundle paths have passed
real-network install, checksum, extraction, activation, and runner probes
without developer toolchains.

The exact alpha.6 setup hash showed 4 of 71 detections on VirusTotal. Its
sandbox summary reported no direct detection but attached generic obfuscation
and self-delete behavior tags to the unsigned Inno Setup overlay. Microsoft's
completed determination is authoritative for that submitted hash; alpha.6 stays
withdrawn and its immutable tag is not reused.

A controlled same-payload packaging comparison subsequently removed two
avoidable structural triggers from the CI setup: the 32-bit loader around an
amd64 payload and the solid `lzma2/ultra64` stream. The native-x64, non-solid
`zip/9` candidate passed PE-machine checks, the isolated installer lifecycle,
and a current Defender custom scan with no threats. Its larger approximately
17.9 MB size is an accepted transparency tradeoff. Alpha.8 through alpha.11 and
alpha.13 through alpha.37 may publish this hardened shape only through `ReviewedUnsignedPublic`,
bound to the completed case, alpha.9-and-later exact-artifact Defender scan, and
full lifecycle acceptance. This does not lower R28: each new hash is still
unsigned and trusted Authenticode remains the production exit evidence.

Alpha.12's portable-only GitHub Release was withdrawn and its immutable tag was
retained. Alpha.13 is the corrected distribution and explicitly restores the
three-artifact reviewed setup path without reusing or moving alpha.12.

## R29: Authenticated LAN Session And Credential Risk

Level: High

Review update 2026-10-25: Emergency Stop during a signed-in reply reset its
HTTP/2 stream through the immediate cancellation deadline, so browsers showed
only their own “network error”. That unanchored failure then resurfaced below
every later reply. Stop now cancels with its own cause and a bounded two-second
socket grace, so the stream closes with its Stop reason. Takeover, ownership
loss, revocation and expiry still interrupt at once. Reads share the grace:
during verification, an immediate read deadline left a cleanly closed HTTP/1.1
keep-alive connection serving the tab's later requests already canceled, and
session checks returned 503 for seconds. The browser cancels its own reply when
its Stop is pressed and anchors live failures to their requests. HTTP/2,
HTTP/1.1 keep-alive and browser regressions cover these; see the
[review](stop-network-error-review-2026-10-25.md).

The [saved recovery checkpoint](lan-wan-account-recovery.md) closes password
verification/reset races and binds password/code mutations to still-live proof
inside their transaction. Recovery invalidates all logins/codes, cancels active
streams and retires shared control without automatic login. Codes are stored
only as digests and excluded from logs/audit/status. Concurrent redemption,
audit rollback, stale password changes and HTTP/1/2 retirement are covered.
Stolen codes remain password-reset credentials; stronger WAN authentication,
enrollment, lost-all-credentials recovery and real deployment acceptance remain.

The [request-pressure checkpoint](lan-wan-request-pressure.md) reserves bounded
controller/gateway capacity before authentication, bounds temporary storage
waits without erasing valid cookies, and releases stalled HTTP/1 and HTTP/2
content receivers. Overlapping HTTP Stops invalidate every intent while sharing
one active dispatch with bounded waiters and honest pending replies. A delayed
request cannot reuse confirmation from before a newer run. Application limits
and the 20-spectator loopback fixture do not establish connection-flood,
public-WAN or physical-device limits; the full load/fault matrix remains open.

The [bounded audit checkpoint](lan-wan-audit-history.md) records transactional
access changes and bounded runtime outcomes without credentials or raw content.
Administrators can inspect/export retained pages with explicit history-loss
status. Stop is tested against blocked audit storage; trace persistence now
runs independently of the response. This does not provide tamper-proof history
or establish WAN load/device acceptance.

The [session management checkpoint](lan-wan-session-management.md) adds
account-owned management IDs, transaction-level actor revalidation and active
request/gateway/controller retirement. Self-revocation retains a bounded
acknowledgement without retaining authority. A 213-route admission table tests
roles and implicit HEAD, and exact setup status now requires administrator
access. This is admission coverage; full payload redaction, handler/UI scope,
invitations, exhaustive audit attribution and real WAN/mobile/device acceptance remain open.

Implementation update 2026-09-12: the LAN/WAN branch adds session-and-tab-bound
control, a process epoch and ownership generation, explicit foreground
heartbeats, a periodic stop watchdog, stream/session cancellation and expiring
administrator-issued operator permissions. Direct HTTPS and trusted proxy
modes require an explicit network policy; the legacy restrictions below still
describe default/legacy startup. Exact public origins, trusted immediate peers
and local-dialog isolation have regression coverage. [ADR 0029](decisions/0029-session-bound-network-control.md)
and the [deployment guide](self-hosted-https.md) record the new contract.

Implementation update 2026-09-13: protected commands now have bounded receipts,
delivery expiry and sequence checks; settings transactions respect cancellation,
and delayed chat/Lab motion is rejected after newer control intentions. Lost
JSON responses query the original receipt without repeating a mutation. The
[delivery contract](lan-wan-command-delivery.md) records bounds and simulator
evidence, including interrupted handlers and pre-Stop delayed requests.

The [observation checkpoint](lan-wan-observations.md) separates controller
heartbeats from slow full-state reads, orders motion and controller observations
by backend revisions, and resyncs after restart or browser visibility changes.
Old callbacks and pre-failure polls cannot restore fresh status or obsolete
motion. Backgrounding and recovery tests use simulated browser lifecycle events;
physical phone sleep, partitions and measured multi-client state age remain open.

The [Bluetooth gateway checkpoint](lan-wan-bluetooth-gateway.md) closes a
reproduced copied-ID command-drain gap with session/tab/connection binding and
keeps gateway dispatch independent of remote controller handoff. Retired
connections cannot poll or acknowledge replacement work. Gateway loss uses
shared engine Stop; browser failure/backgrounding has a bounded local Stop and
GATT teardown attempt. Automatic POST bookkeeping no longer renews login idle
time. Fake transport/browser regressions cover these boundaries; physical Stop,
mobile scheduling and WAN load/partition measurements remain open.

The [chat recovery checkpoint](lan-wan-chat-recovery.md) closes a reproduced
cross-login read-cursor collision and separates committed revisions from
display sequence. A later commit below an observed display head remains
recoverable. Coherent database pages, cancellation, bounded read markers and
browser resync prevent skipped durable replies and obsolete response merging.
Migration preserves conversation content, and recovery does not replay old
speech. These guarantees cover read tracking within the existing shared-data
policy; they do not establish tenant isolation. History pages now have a 256 KiB
encoded limit, resumable reset windows, explicit previews and authenticated
full-content downloads. Publication waits cancel; downloads bound materialized
chunks and release database connections before writes. Broader stream/load and
real-network acceptance remain open.

The risk remains open: exhaustive route/apply-time fault coverage, stronger WAN login and
owner recovery, durable auditing, multi-client load/partition testing, proxy
deployment and real mobile/device acceptance are unfinished. Green simulator
tests do not reduce this risk to a claim of robust internet exposure.

Description:
Opt-in LAN access moves private chat, personas, media metadata, model controls,
device configuration, and physical commands beyond the operating-system user's
loopback boundary. Weak passwords, credential stuffing, stolen cookies, an
over-broad bind, a certificate mismatch, cross-origin requests, or confused
controller/account authority could expose intimate data or command hardware.
Adding login identities does not by itself make the shared installation safe
for internet exposure or mutually untrusted tenants.

Mitigation:

- make LAN an atomic fail-closed startup mode: exact private/link-local address,
  TLS 1.2+, valid matching SAN, and at least one enabled account; reject public,
  wildcard, hostname, and plaintext bindings
- store salted Argon2id hashes with bounded parameters and generic failures;
  keep independent bounded per-IP and per-username login token buckets plus one
  cancelable global hash slot so a request burst cannot multiply memory cost
- enforce an eight-Unicode-character usability floor and a 1024-byte ceiling,
  show exact confirmation feedback without exposing the value, and continue to
  recommend a longer unique passphrase because the floor is not a strength claim
- store only random-session digests, use host-only HttpOnly Secure
  SameSite-Strict cookies, enforce idle/absolute/session-count bounds, and
  revoke sessions after password changes or disabling
- revoke the bootstrap session when protected first-run setup is saved so the
  administrator password is exercised immediately; normal reconfiguration does
  not silently revoke an independently authenticated session
- keep browser scheme/host/port exact and retain the controller lease as a
  second, separate authorization boundary; authentication never grants a new
  motion path or bypasses stop-first takeover
- leave the native host path picker loopback-only and keep raw passwords,
  session tokens, and private-key contents out of logs, settings, diagnostics,
  exports, and frontend storage
- keep Emergency Stop authentication-independent while every start, retarget,
  configuration write, private read, and takeover remains authenticated
- keep signed-in identity, per-session linked control context, and the
  controller lease separate; Self is the session default, inactive/unlinked
  targets are rejected, and no current motion API consumes the context
- bound profile images as decoded JPEGs, store them only under app-owned data,
  authorize reads to the owner/admin/active link, and reconcile interrupted or
  orphaned files at startup
- document LAN-only scope and forbid port forwarding, tunnels, public binds,
  reverse-proxy assumptions, and claims of per-user data isolation

Exit evidence:

- focused schema, credential, session, throttle, role, origin, startup, and Stop
  tests pass under the race and pure-Go gates
- a security review exercises CSRF, DNS/Host rebinding, JSON login/logout and
  local bootstrap, brute-force throttling, cookie theft/replay, session revocation,
  certificate expiration/renewal, and last-admin recovery
- a real second-device LAN run proves authenticated read-only/controller
  semantics and Stop without exposing the port outside the intended interface

Status 2026-08-28: ADR 0017's backend foundation and ADR 0018's account GUI are
implemented. Setup/Settings opt-in, React login/logout, session-expiry recovery,
administrator management, profile-image bounds/visibility, and Self-by-default
per-session linked context have focused automated coverage. Link invitations
and motion grants, MFA/recovery, automatic certificate lifecycle, formal
security review, race-suite evidence, and real second-device acceptance remain
open. The feature must continue to be described as opt-in LAN support, not
internet remote control or multi-tenant isolation.

Implementation update 2026-09-20: the historical LAN-only restriction above is
superseded by the explicit self-hosted HTTPS/proxy policy in ADR 0029 and the
[September 19 security/reliability evidence](lan-wan-release-readiness-2026-09-19.md).
[ADR 0030](decisions/0030-guided-https-certificates.md) adds guided Local/LAN/Public
setup, bounded public-address discovery, per-installation LAN trust, and managed
public certificates. Administrator consent, account prerequisites, exact origin
checks and transactional network saves remain enforced. Initial certificate
validation serves no app data; listeners and outbound operations are bounded and
joined at teardown. Tests cover real TLS validation against a local authority,
expired-cache recovery and failed-renewal retention. Public IP detection is not
proof of inbound routing. Router/firewall changes, client trust enrollment,
dynamic public-address changes and external-client acceptance remain deployment
responsibilities; certificate automation does not imply multi-tenant isolation.

## September 20, 2026 transport protocol correction

The historical R14/R15-era claims of 0.1% Bluetooth HSP precision were wrong.
Manufacturer definitions confirm integer 0-100 points and normalized 0-1 stroke
window floats. Both wire mappings, the declared sampling resolution, and
zero-based buffer tail indices are corrected. Bounded connection-specific BLE
writes, ordered Intiface discovery/scan handling, early keepalive, and Cloud
preflight/response/Stop checks have regression coverage. See the
[reference review and evidence](bluetooth-intiface-review-2026-09-20.md).
Matched physical acceptance remains open: simulator output establishes command
correctness, not perceived comfort or radio performance.

## October 11, 2026 longer conversation windows

ADR 0042 makes chat and conversation-aware Autopilot history explicitly bounded
per external connection. Retention grows to 1,000 messages; models still receive
only complete recent messages within the chosen row/byte and request budgets.
Omission counts are visible in response details. Longer inputs can increase usage
and latency and may still forget or misinterpret old agreements. The 77-call
synthetic review is evidence for continuity, not universal recall or physical feel.
Context-capacity errors hold motion and suggest a smaller window; they do not
silently rewrite dialogue. Local prompt limits, technical-only privacy, optional
reviewer scope, current-state validation and Stop remain unchanged. See the
[evaluation and limitations](long-context-review-2026-10-11.md).


### Linked session state and reconnect (2026-10-14)

October 15 hardware follow-up: normal Handy reconnect, user-observed playback,
concurrent Handy/COYOTE output and both failure policies have now been exercised.
An unexpected COYOTE loss no longer reports confirmed Stop/zero. Failure markers
remain visible after the engine stops. Forced worker termination can still block
reconnection while a companion remains connected on this Windows host; releasing
both links and sometimes repeating explicit Connect was required. This remains
open and must not be described as seamless crash recovery. Physical radio-loss
decay, loaded electrical output and quantitative alignment are still unmeasured.
See the [linked hardware review](native-linked-hardware-review-2026-10-15.md).

A saved device is not proof of readiness or participation. ADR 0045 separates
these states and defaults faults to Stop all. Continue-healthy is explicit,
retires the failed participant for the rest of the run, and reports degraded
state. Session binding prevents delayed commands from using a replacement
Coyote or browser BLE connection. Test/calibration and playback cannot overlap.
Physical radio-loss decay, Stop latency and actual dual-device timing remain
hardware acceptance items; simulation does not establish these measurements.

### Native Handy Bluetooth process and buffer lifetime (2026-10-14)

COYOTE follow-up: an already-bound unit can omit its name and advertise a private
identifier. Discovery now labels candidates and requires explicit selection,
with full GATT validation before writes. No company ID or RSSI alone establishes
identity. Native COYOTE uses Write Without Response; v4 IPC exposes that fact,
and a queued zero leaves strength unknown until a device report. Discovery-only
workers never write, and selected/remembered devices cannot silently fall back
to a different address. Windows now refreshes the selected advertisement and
waits for connected state before GATT discovery. Real zero-only tests verified
connection, battery and device-reported zeros, including five global Stops while
already at zero. The later upstream service-disposal fix passed repeated immediate
COYOTE reconnects and unloaded playback at strength 5, with per-channel routing,
retargeting and fresh zero reports after Stop. Physical output decay under load
and concurrent-device behavior remain open. See the
[reconnect/playback review](native-ble-reconnect-review.md).

Hardware follow-up: original Handy firmware 4.3 connection and Stop succeeded,
but immediate Windows reconnect sometimes yields GATT AccessDenied and an empty
characteristic list. The disposal correction is validated on COYOTE and ten
immediate normal Handy reconnects. Native Stop uses the firmware's
mode-independent command (4.0.13+). The pinned upstream library removes recursive
disconnect and closes GATT services synchronously; worker exit is the fallback
for hung native cleanup. No physical playback/failure-decay claim follows
from these connection-only checks; see the [hardware report](native-handy-hardware-review-2026-10-14.md).

ADR 0046 extends Handy HSP to a host-owned worker without a new motion path.
Native and browser owners share point validation, units, stream indices and
Stop admission. Worker instances are isolated per device; simulated process
termination confirms one instance can fail without killing the other. Remembered
Handy discovery never silently chooses another address, and ambiguous scans fail.

An OS write completion is not physical position feedback. The native worker's
last-will Stop is best effort: kill-on-parent-exit, a hung native API or radio
loss can prevent delivery. The driver sends no infinite loops and pauses on
starvation, but previously buffered Handy points can remain after controller
loss. Physical Stop delay, failure decay, negotiated MTU/write properties and
simultaneous Handy/COYOTE radio performance remain explicit acceptance items.
See [software evidence and hardware checklist](native-handy-bluetooth-review-2026-10-14.md).


## Multi-Handy follow-up (2026-10-23)

Mixed transports share a commanded timeline, not measured physical phase.
Per-slider Cloud startup and elapsed-time companion starts mitigate position
mismatch and serial request delay; the strictest sampling/timing constraints
and slowest participating model bound the shared plan. Physical multi-Handy
synchronization, adapter link capacity and soak remain unverified. Generation
leases and the existing linked failure policy prevent reconnect hot-joins;
Global Stop also reaches prepared/excluded instances. Cross-protocol identities
cannot be compared, so do not assign one physical Handy to both Cloud and BLE
instances. Existing upstream Intiface Stop limitations remain unchanged.
See [review](multi-handy-review-2026-10-23.md).

## Kept sessions and returning vibrators (2026-12-26)

An administrator's page on this computer or its private network now keeps its
session while hidden, so hiding it no longer stops motion there. Closing the
page, a crash, sleep or a lost network still stops motion within about 15
seconds, and the login's own limits still apply. A tunnel that presents every
visitor as a private address extends this to administrators beyond it. Pages
across the internet, operators and the phone remote are unchanged. See
[ADR 0080](decisions/0080-own-network-pages-keep-their-session.md).

Under **Keep going on healthy devices** a vibrator may resume by itself for one
minute after its link drops. The residual risk is a device that someone switched
off on purpose and on again within that minute: it rises from zero to the run's
level. Stop and Pause end the wait, the default policy never waits, and strokers
and electrical output never rejoin. Where the loss ends the run, the mode driving
it ends too, so a vibrator that returns later cannot make Autopilot or Freestyle
start the devices again unattended. A vibration-only run is refused without its
vibrator, because a lone stroker would play the positions it carries. A physical
drop has not been tested. See
[ADR 0081](decisions/0081-live-runs-keep-their-devices.md).

Taking a companion out relies on that device confirming its own Stop while the
others play. An unconfirmed Stop is reported, and global Stop still reaches it.
