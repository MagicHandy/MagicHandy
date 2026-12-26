# UI Design

## Vibrator-only availability

The device snapshot supplies `solo_vibrator_block`. Autopilot and Freestyle
explain the block beside Start. Stop stays available. A mode acceptance
starts planning. A settings-only chat event leaves playback stopped.
Now Playing shows motor commands for both independent and movement-following
solo vibration, including a silent timeline. A positional hold that changes
the vibration envelope reports vibration as its source.

## Holding control

The desktop rail and the phone controller keep **Edge now**, **Pause**,
**Gentler** and **Faster** in consistent positions above permanent Stop. Their
enabled states follow the shared engine. During a moving hold, the pace row
shows the commanded target. The moving button reads **Edging...**. A second
press cancels automatic return. Gentler and Faster request a model-chosen
nudge within the displayed hold's limits. **Return to previous** shows the
saved pace and restores that movement. During a pause the button reads
**Holding...**. **Resume hold** or **Resume motion** identifies exactly
which layer will run. A pace nudge leaves a still hold paused.

The desktop and phone use the backend’s eligibility decision. Vibration-only
playback, video and finite programs are ineligible. Stop stays reachable for
offline and read-only clients and during an outstanding action. Short desktop
windows scroll the rail contents above Stop. On phones the measured footer
height reserves room for the live controls and navigation.

The control shows **Edge requested** while previously queued movement may
still play, **Slowing** during the estimated transition, and the holding
state or countdown afterward. The estimate uses the stream clock and the
transport’s acknowledgment. Return appears while the backend owns the hold.
Screen readers announce phase changes and the selected pending action, while
the per-second countdown stays quiet. Autopilot retains Pause during a moving hold.
The phone acts through its own authenticated controller session.
[Edge measurements](edge-feedback-review.md) · [Phone control](decisions/0055-phone-remote-keepalive-and-edge.md)

## Setup and settings

Easy setup introduces **Hotkeys** after **Your Handy** on **Your setup**.
Custom setup puts it on **Device**. Both default to **Number pad** on a new
installation, retain an existing choice and offer a collapsed **Preview key
layout**. Settings → General → Hotkeys adds per-action rebinding, optional
F/J for Pause, and restore-defaults for the selected preset.

Hotkeys are active automatically in the foreground desktop app. The rail
reads **Edge hotkeys active**. Focusing a text field returns the keys to
typing and the rail reads **Hotkey mode**. Moving focus out reactivates the
keys, including while hands-free voice listens or sends a spoken message.
The raised 5 on a number pad anchors the hand. The left and right keys adjust
the moving hold. The wide 0 is Stop. Compact uses the arrow cluster.

| Live action | Number pad | Compact keyboard |
| --- | --- | --- |
| Edge now / stay here | 5 | Down arrow |
| Pause | 2 | Up arrow |
| Gentler / Faster | 4 / 6 | Left / Right arrow |
| Return one layer | Keypad Enter | Shift + Up arrow |
| Emergency Stop | 0 | Tap right Ctrl alone |

Escape remains the immediate global Stop. A session binding fires once per
press. Tapping a modifier alone takes effect on release. Typing another key,
clicking, scrolling, leaving the window or hiding the tab cancels the pending
modifier. Sliders, selectors and radio groups keep their native navigation
keys, including keypad arrows with Num Lock off. Keypad Enter activates a
focused form button, link or disclosure. The Edge controls and listening mic
keep the session shortcuts. After a live keypad shortcut, keypad Enter
continues the same sequence as Return, including after a scroll. An extra
tap after the last hold has returned does nothing. Moving focus or clicking
the focused widget gives Enter back to that widget. The focused red Stop
always takes keypad Enter. On an Edge control or an active hands-free mic,
an unavailable keypad action cannot activate the focused button.
Other unavailable shortcuts leave their key available to the browser.
Space has no session
action. Each preset retains its own custom bindings.

Settings → General → **Edge controls** defaults to **Only in response to
a message**. Typed and spoken requests can use the two buttons with an
Advanced-with-reasoning conversation model. **Also during Advanced Autopilot**
lets the selected Advanced-with-reasoning motion planner choose either button
between messages on eligible running motion. A model-initiated Pause waits
for an explicit resume.

An exact Pause or Stop can be submitted while an earlier reply is running.
Matching ignores case and surrounding punctuation, including punctuation
inserted by speech recognition. A conditional phrase stays in normal chat.
Hands-free capture transcribes one phrase at a time while chat answers.
Ordinary phrases wait in capture order. An exact control goes straight to
the chat endpoint, which checks the current authority and playback state.
Earlier recognized phrases still waiting to be sent return to the composer
for review. The phone forwards an exact control to its open desktop chat
under the same session and Emergency Stop sequence.

Access → Sessions includes an administrator-only Automatic sign-out group.
A compact native select applies the installation's idle policy immediately:
30 minutes, 1/2/4/8 hours, or Off. The selected value comes from the backend;
an unconfirmed write keeps the old value and offers a read-only refresh.
Nearby copy distinguishes inactivity from the 12-hour absolute login lifetime
and controller connection-loss Stop. Existing session details display Off when
there is no idle deadline. The reduced remote interface keeps only its own
session management; it cannot configure this host policy.

Diagnostics has one report group with Download diagnostic report and a
Customize report disclosure button. Inset rows use dividers and existing switches;
chat content uses a select that stacks on narrow screens. A visible summary
reflects the inclusions even with the menu closed. Private content is opt-in,
and captured prompt dependencies are explained beside their switch. The copyable
status summary is folded by default. Download choices do not change application
settings or require device-control ownership.

Recent request failures belongs only in Settings > Diagnostics, in a collapsed
section for the backend's active chat. Opening it loads retained failure metadata;
prompt and model output still require explicit inclusion. It is absent from the
main chat and video chat composer. Diagnostic report downloads continue to cover
failures across retained chats.

Settings and setup use the Graphite card treatment: one card per group with a
header row, label-left/control-right field rows that stack in narrow columns, a
switch row for every on/off setting, and short help at the relevant decision.
Cards never nest. Navigation uses filled selection (the Settings section list,
Chat and Access sub-section tabs, setup progress), never a line-based active
indicator. Advanced details remain available through labeled disclosures;
errors, routing/privacy consequences and incomplete requirements are not hidden
to make the screen look cleaner. The shared rules and responsive behavior are
documented in [UI design guidelines](ui-design-guidelines.md#cards-sections-fields).

When Chat or Autopilot uses a Simple or Intermediate model, local or on a
connection, Model roles include a **Second opinion** row, off by default.
Choosing one of the existing providers enables it and states the sharing of
recent user messages. Correction mechanics stay in a disclosure; backend
outcomes use the standard dismissible notice in Chat. Removing its provider
turns the second opinion off.

An Advanced Chat model in Layered or Creative v2 also exposes **Answer roleplay
cues with motion** below it, on by default
([ADR 0068](decisions/0068-quicker-replies-without-scene-motion.md)). Its hint
states the trade: cues move the device and replies describe only what it does,
but replies that change motion take longer, while off keeps replies quicker and
motion changes mostly when asked for.

An Advanced Chat model, external or local, exposes **Automatically repair rejected chat responses**
in Model roles, using the shared switch row and the normal Save settings flow.
It defaults on and discloses the extra request, waiting time and potential quota
use. With it off, the backend can offer **Repair response** directly below the
eligible error in Chat. This is a single attempt against the same model, separate
from refusal fallback to a local model. Autopilot behavior is unchanged.
Repair progress occupies one compact line beneath that message; successful
repair becomes an ordinary reply, with provenance in its diagnostic tooltip,
without duplicating the user turn. A failed response uses a short application
notice and a Diagnostics link, not the persona's wording or a duplicate toast.
The server owns eligibility and validation. New turns, Stop, controller or video
motion-source changes clear the live action; the backend rejects stale context
or configuration changes. The normal conversation stream handles cancellation and recovery, and
Emergency Stop stays reachable throughout. Reloading keeps canonical chat
history; expired repair actions are not reconstructed from diagnostic records.

Interrupted replies use short, localized application explanations for a model
timeout, changed settings, lost control or expired sign-in. An unknown cause,
including a dropped connection, asks the user to retry without claiming
Emergency Stop; the browser's raw error text is never shown. Stop pressed in
this tab cancels its reply at once with “Chat canceled by Emergency Stop.”.
Each failure stays beneath the request it answers, so later replies never move
it. A committed reply stays
visible when only its follow-up motion or speech was interrupted. Technical
causes remain in Diagnostics; cancellation does not offer response repair.

Local Layered/Creative v2 can make one automatic correction under the existing
local repair policy. They reuse the compact progress line and diagnostic
provenance, without another setting, error bubble or manual continuation.
The repair switch controls Advanced chat models only. A local correction
that cannot fit the configured context leaves the original failure visible
instead of silently dropping the profile or latest request.

## Launch console

On Windows, the Start menu and desktop shortcuts start `magichandy.exe` in a
console window. That window is now a branded launch console instead of a
stream of JSON logs.

- **Header.** A magic wand with a twinkling star and sparkles sits beside a
  MAGICHANDY block wordmark, with the tagline and version. Windows Terminal
  and other ConPTY hosts get ✦ ★ ✧ glyphs. The classic console host gets
  ASCII sparkles, because its fonts lack those symbols and would show boxes.
- **Status.** "Running" appears once the listener is bound, with the app
  address as an OSC 8 hyperlink that Windows Terminal opens on Ctrl+click.
  The window title carries the same address. Access follows the Setup terms
  (Local only, LAN + local, Public, trusted proxy) and notes sign-in, and a
  simulated run says no device moves.
- **Recent activity.** Log records appear as plain sentences with their
  details. Warnings and failed HTTP requests remain visible; warnings are amber.
  Successful request lines are hidden until Details is on, because the browser
  polls several times a second. Visible activity and the full request history
  each retain up to 400 records independently, so background polling cannot
  erase the normal view. Details shows the latest combined stream; switching
  back restores the retained activity. An empty view says there is no activity
  to display yet.
- **Keys.** O opens the app in the browser, C copies the link, S or Esc stops
  motion, D toggles details, and Q asks for a second Q before quitting.
  Ctrl+C and closing the window still shut the app down cleanly.
- **Colour roles.** The console uses the Steel Azure palette: azure for
  things you can act on, green only for Running, amber for warnings and red
  only for Stop.
- **Failure.** If the app stops with an error and the window belongs to it
  alone, the reason stays on screen until a key is pressed. Otherwise the
  window would close before it could be read.

The console draws from one goroutine fed by a bounded queue, so logging never
waits on the terminal, and a paused console selection cannot stall the server.
Redirected output, configuration-only runs and `-console plain` keep the
structured JSON logs that scripts and diagnostics read. Other platforms keep
them too.

## Mobile Chat layout

The shell follows the dynamic viewport height. Its status readouts can shrink
and wrap independently of the controller, profile, notification and connection
actions, so a long status never pushes the connection trigger off screen.
The connection trigger uses a bounded grid row and balanced padding: its icon
box is centered on both axes in the compact button and vertically aligned in
the desktop button.

Below 900px, Chat uses the available workspace height for the conversation,
leaving the first control card's heading (Motion status) visible underneath.
The control cards remain in the same scrolling workspace. The message log absorbs height changes; the composer stays
below the log and above the permanent Stop/navigation footer. At phone widths,
8px outer margins, smaller internal gaps and full available bubble widths
recover reading space. Chat tabs keep the desktop treatment (fill plus one
bottom accent); persona, tab and new-chat controls share a centered row.

The workspace establishes a positioning context for its absolute accessibility
labels, preventing off-screen controls from creating an extra document scrollbar.
Keep dynamic resizing, read-only clients, connection panels and short viewports
in the visual checks. See [mobile Chat review](chat-mobile-review-2026-09-20.md).

## Video curation and the phone remote

Video cards keep opening the player; a separate pencil action edits the title,
rating, notes and tags. The grid adds tag, rating and script filters, and
Manage tags renames or removes a tag everywhere. Ratings are outline stars
that fill in the accent hue. Tags are compact chips, never pills. The player
heading holds only the title and its actions. The file name, size, location,
script pairing, rating, tags and notes sit in a Details section below the video
and its timeline, folded each time a video opens, so the picture leads.

The watch page follows livestream sites: the picture comes first and takes
the whole workspace width and the height the status bar leaves, with no page
heading above it and no content-width cap. One bar under the picture holds a
back arrow, the title, the motion source switch (Motion: Script, Chat, Off),
the Chat toggle and an edit icon. Chat opens as a full-height column beside
the picture and keeps playing while it opens or closes; below 1000px the chat
stacks under the video. With the chat open, fullscreen takes the video and the
chat together. The chat column's note says who moves the device for the chosen
source, and Script is dimmed with an explanation when a video has none.

The rail's Remote link opens the dedicated remote origin in another tab. General
settings has a saved "Show Remote in sidebar" switch; it changes the shortcut
across browsers without shutting down the listener. Older settings writes preserve
that choice. The legacy `#/remote` bookmark only links there. The remote has its own sign-in and
account self-service, without the main rail, controller acquisition or host
settings. It is laid out like Chat: the header carries the product lockup,
the connection readout and the account chip; desktop widths show the Chat
conversation card beside a column of control cards (Now playing, Video
library), and phones show one of them at a time through a filled Video/Chat
segmented choice, with the connection readout on its own row. Cards, rows,
messages and the composer are the shared Graphite classes, with 40px targets
(44px on touch screens). Library rows form one bordered list with the open video
tinted. Play is the filled green start button; the remote also has whole-second
clocks, 10-second skips, mute, volume, speed, source choice and searchable
catalog pages.
Opening a video never starts it. Committed chat text stays bounded to the active
conversation. Selected choices use a filled surface, never a left accent or
underline. A stale connection hides controls; errors remain explicit. Red is
reserved for the always-mounted Stop in a footer outside the scrolling content;
Edge sits beside it in the same footer and both share the width on phones.
A desktop tab hidden while this phone holds its session keeps taking
commands: the readout says the phone is connected to the desktop in the
background, a notice says this phone keeps the session going and that locking
it ends the session within 15 seconds, and the footer says the session is kept
alive from this phone. A desktop on the user's own network keeps its session
itself, and the notice then says that the phone can be locked
([ADR 0080](decisions/0080-own-network-pages-keep-their-session.md)). When the session lives but no desktop tab takes
commands (closed, frozen by the browser or offline), the readout says so, and a
notice explains that video and chat return when that tab is in front.
See [ADR 0033](decisions/0033-remote-listener-and-account-scope.md),
[ADR 0055](decisions/0055-phone-remote-keepalive-and-edge.md) and
[ADR 0056](decisions/0056-hidden-desktop-acts-for-its-phone.md).

## Informational notices

Explanatory notices use the shared dismissal component and catalog. Their ×
asks **Just this time** or **Don't show again**. Saved choices follow the account;
sign-in choices belong to the current browser. All durable choices are stored
in the existing SQLite database, with restoration only under Access → Your profile.
Both dismissal choices leave no link, placeholder or indicator outside Settings.
Notices use a neutral surface and
thin outline, with no colored left-edge accent. Inline dismissal choices leave
Emergency Stop reachable. Live errors, status and required workflow messages
remain current-state information. See the [notice contract](informational-notices.md).

## Modal backdrops

Modal backdrops cover the entire viewport and are exempt from the workspace's
content-width and centering rules. Apply size limits to the dialog surface,
never the scrim: setup and duplicate-model prompts are direct workspace children
and otherwise inherit its 980 px cap. Emergency Stop remains above the backdrop
and is included in the modal keyboard focus cycle. Check coverage at the page
edges on wide desktop layouts as well as narrow layouts.

## Settings organization

Access setup uses three compact radio rows: **Local only**, **LAN + local**, and
**Public**. The selected row has the quiet accent tint used by every choice
list; there is no accent stripe or underline. Local password protection is an optional checkbox rather than a
second set of large choice cards. Initial setup and Access settings share the
HTTPS fields and numbered checklist. Show exact inbound and forwarding ports,
separate detected addresses from verified reachability, and keep advanced manual
certificate/proxy fields in a disclosure. Save only backend-validated results;
report preparation errors inline while retaining the active local connection.
See [ADR 0030](decisions/0030-guided-https-certificates.md).

The primary settings destinations are **General**, **Access**, **Devices**,
**Media library**, **Chat**, **Voice** and **Diagnostics**. Chat combines the
former Chat, Model and Prompts pages behind a shared sidebar: **Conversation**,
**Model** and **Prompts & memory**. The canonical routes are
`#/settings/chat/conversation`, `#/settings/chat/model` and
`#/settings/chat/prompts`. Existing `#/settings/model` and `#/settings/prompts`
bookmarks retain their destination inside Chat; `#/settings/chat` defaults to
Conversation. The parent owns the settings draft and Save action, so moving
between these sections does not discard edits or fetch another host snapshot.
Prompt-set and memory operations keep their existing immediate-save behavior.

Only Chat and Access use secondary navigation. Devices lists the saved devices
and opens a page per device (`#/settings/devices/handy`, `/coyote`,
`/vibrator`) with a breadcrumb back; it has no draft and no Save, because each
option saves as it changes (the Handy connection key keeps an explicit Save).
`#/settings/device` bookmarks open Devices. General, Media library, Voice and
Diagnostics remain single pages with flat sections, sentence-case headings and
restrained horizontal dividers. General displays the current
theme in a disclosure; expanding it reveals the existing full theme chooser.
Narrow settings layouts use compact 32px action buttons. Model import actions
wrap as complete buttons rather than squeezing into equal-width columns. Model
generation fields adapt to the content column, including beside the new sidebar.
See the [settings review](settings-review-2026-09-19.md) for the page-by-page
decisions and validation.

## Network access and account control

Recovery codes are an on-demand panel under Access → Security. Current-password
confirmation precedes issuance/removal; only the backend's count is retained
after the one-time display closes. A small **Forgot password?** text button on
the sign-in screen reveals saved-code recovery. The recovery form
requires replacement-password confirmation and directs the user to sign in
separately after success. Unknown outcomes never trigger automatic retries or
restore old authority. See the [recovery contract](lan-wan-account-recovery.md).

Access uses task navigation with stable bookmarkable routes. Personal links are
**Your profile**, **Security** and **Sessions**. Administrators also see
**Accounts & permissions**, **Remote access** and **Access history**. The legacy
`#/settings/access` route opens Profile. An unavailable or unauthorized child
route resolves to the caller's own profile, without fetching administrator data.
These links are ordinary keyboard-accessible anchors with `aria-current` in
labeled lists. Settings sections are a 196px vertical list beside the content;
Access and Chat sub-sections are a row of compact tabs at the top of the
content, with a hairline divider between link groups. A neutral filled surface
and heavier label identify the selected link everywhere; neither an underline
nor a left-edge marker is used. Section rows are 34px and sub-section tabs 32px.
Below 1000px the section list becomes a horizontally scrolling row of the same
filled tabs with compact labels. Profile, Accounts, History, Media and Prompts
use shorter visual labels in that layout while retaining their full accessible
names and titles. A tab's own heading stays available to assistive technology
without repeating the tab label on screen.
Small arrows expose overflow without selecting another page; the active route
stays visible on entry, route changes and resizing without scrolling the page
vertically. Group labels remain available to assistive technology. No wrapped
button grid or additional data requests are introduced.
Emergency Stop stays in the shell.

Only the chosen area mounts its data panels. Profile does not request the
account directory, grants, sessions, network status or audit history. Access
does not wait on the general host-settings request. Existing host-setting
drafts survive a visit to Access, while password and recovery-code drafts are
discarded on changing account area or login. Directory and grant reads have
ten-second limits and are canceled when their view closes.

Access uses one surface with flat sections instead of nested rounded panels.
Sentence-case headings and compact, consistently aligned actions establish the
content hierarchy. Session rows lead with the browser label, inline
current/controller/gateway indicators, last activity and sign-out actions.
Creation/expiry timestamps are available under **Session details**. Account rows
group name, role, enabled state and last sign-in together; actions stay in a
separate column and wrap below when the content width requires it. Enabled
accounts use neutral text, not the green reserved for running motion. Narrow
settings pages use 32px action buttons and icon controls with compact padding;
session detail disclosures keep the same tight rhythm as their metadata.
Account creation opens
explicitly; control permission
loads only for the chosen operator. Empty future-feature placeholders are omitted.
The live network boundary and restart-only configuration remain distinct.

The information architecture draws on documented patterns from
[GitHub's session management](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/viewing-and-managing-your-sessions)
(a dedicated session list with expandable details),
[Home Assistant's personal security](https://www.home-assistant.io/docs/authentication/)
(account security separate from installation management), and
[Tailscale's user administration](https://tailscale.com/docs/manage-users)
(user access and administrative roles organized as explicit tasks). These
references guide navigation; MagicHandy's backend permissions and shared Stop
contract remain authoritative.

The compact mode follows [Carbon's responsive tab guidance](https://carbondesignsystem.com/components/tabs/usage/)
to keep horizontal tabs on one scrolling line. Its selected surface draws on
[Radix's compact segmented controls](https://www.radix-ui.com/themes/docs/components/segmented-control),
while [Shopify's navigation guidance](https://shopify.dev/docs/apps/design/navigation)
informs the short, scannable labels. These visual references retain ordinary
URL links, focus order and bookmarks rather than introducing toggle semantics.

Access settings separate the running network boundary from the policy saved
for restart. Administrators validate the host configuration and confirm their
current password before saving. No saved form value changes the active socket
or installs trust/firewall rules. Other accounts see their observer/control
capabilities from the backend. Host mutations remain administrator-only even
when an operator has a temporary control permission.

Protected ownership is renewed by an explicit foreground heartbeat, not by
state polling or received events. Hidden documents stop renewing it. Loss,
revocation or expiry fences old commands and requires explicit stop-first
reacquisition. Server epochs and generations travel as transport metadata; they
do not create frontend ownership. Emergency Stop remains mounted for observers
and signed-out/offline clients. The one-click connection report omits private
paths, addresses and content and encourages sharing with the developer.

Protected commands carry backend delivery metadata. A lost JSON response causes
a bounded receipt lookup and a canonical-state refresh; the browser never
automatically repeats a mutation with a new ID. An unknown outcome is labeled
unconfirmed. Emergency Stop remains outside that recovery path. A delayed model
reply can retain its text while reporting that newer controls superseded its
motion. See the [delivery contract](lan-wan-command-delivery.md).

See [Self-hosted HTTPS](self-hosted-https.md) and the open
[LAN/WAN acceptance checklist](lan-wan-control-checklist.md).

## Backend observation lifecycle

Access settings includes the current account's signed-in browsers. The backend
supplies names, coarse client hints, activity/expiry times and controller or
Bluetooth-browser indicators. Observers may rename or sign out their own
logins without taking control. Names are labels, not verified identity. A
sign-out confirmation explains that control/gateway retirement requests Stop;
the UI does not claim physical confirmation. Canceled reads cannot overwrite
newer results, and a lost action response is reconciled without replay. See
the [login management contract](lan-wan-session-management.md).

The Bluetooth panel distinguishes the device connection in this browser from
one in another browser. An observer can view the connection without publishing
its own disconnected/unsupported state over the owning browser's status.
Choosing a native device requires host configuration permission. Gateway
dispatch remains available when the device browser becomes a controller
observer; its local Disconnect and Emergency Stop remain reachable.
Gateway channel failure or document hiding attempts local Stop and releases
the GATT session with explicit reconnection required. A slow state poll alone
does not tear down a healthy device channel. See the
[gateway contract](lan-wan-bluetooth-gateway.md).

State polling and live motion subscriptions belong to the current enabled app
session. Disabling access cancels its poll, releases the request slot, and
ignores queued events and waiting refreshes from that session. Re-enabling
starts a fresh poll. App and motion captures carry a server epoch and revision;
motion packets are reconciled by their own capture revisions rather than HTTP
completion or local arrival order. Controller reads have a separate revision
counter. These remain backend observations, never a parallel frontend motion
model. See the [observation contract](lan-wan-observations.md) and the original
[lifecycle audit](architecture-review-2026-09-06.md).

The controller heartbeat runs independently of full-state polling. A stream
error retains the newest known motion and requires a fresh state request before
clearing the stale/read-only indicator. A hidden document stops its requests,
heartbeat and stream, unless it keeps its session. On the user's own network an
administrator's page keeps its poll, stream and heartbeat
([ADR 0080](decisions/0080-own-network-pages-keep-their-session.md)). Elsewhere
its phone remote must hold the session: the page then keeps its poll and stream
and observes control without renewing it
([ADR 0056](decisions/0056-hidden-desktop-acts-for-its-phone.md)). Either way it
returns to the front without a stale period. Otherwise
returning keeps the last view on screen, stale and
read-only, until a fresh snapshot arrives, so routes and drafts survive
switching tabs or unlocking a phone. Server restart retires
old responses and event callbacks. Neither reconnect nor visibility return
automatically reclaims control or resumes motion. Retry timers are bounded and
jittered, and malformed protected controller metadata leaves controls disabled.

`useAppState` subscribes to the slower app snapshot and connection/controller
status. `useMotionState` subscribes separately to reconciled live motion.
Components that render live motion opt into that hook; Chat's visualizer and
the library's program player subscribe below their route so stream events do
not invalidate the conversation or pattern browser. The slower context value
is memoized. No second engine model or client-side state prediction is added,
and each tab retains its existing poll/SSE lifecycle and controller heartbeat.
The [subscription profile](data-observation-review-2026-09-06.md) records the
large-view fixture and the limits of that measurement.

## Purpose

The pattern browser leads with ten continuous recipes and hides the 81
deprecated built-ins behind Show legacy patterns. Legacy entries are labeled
as excluded from LLM selection; saved manual preferences remain intact.
Continuous previews use actual engine output at a labeled 25% reference pace.
LLM Lab's New library interface exposes opaque, descriptive and action-name
contracts in a separate naming selector. See
[the library review](motion-library-review-2026-09-04.md).

Every release includes an optional Labs sidebar entry with LLM Lab, Motion Lab,
Guided tests and Observations tabs. Settings > General > Enable Labs toggles the workspace
immediately; the saved app-wide setting defaults off. The previous Settings
lab routes redirect to the enabled workspace.
Motion Lab compares Creative, anchored range and continuous flow using
backend-computed curves and estimates. LLM Lab owns a separate conversation,
editable experimental prompts, simple/sequence/layer/relative-edit contracts, raw replies
and applied-field diagnostics. Chat and its composer fill the main column
under one row of mode buttons and immediate Live motion and Autopilot
switches; the current preview and any mode comparison live beside it, and
setup stays in Configure. Accepted changes are labeled “Preview updated,”
without claiming confirmed intent or physical quality. Replies, comparisons
and score edits affect previews only; turning on Live motion, Start or
Audition explicitly begins motion. The permanent Stop stays reachable.
The workspace and its CSS load on demand. Disabled lab endpoints and auditions
are rejected by the backend; disabling Labs cancels pending lab work and stops
lab auditions through the shared engine. Guided tests presents one captured
result at a time, with neutral progress, three ratings, review basis and an
optional comment. Saving or skipping advances only after the backend confirms
the answer; progress survives restart. Completion distinguishes reviews from
skips and does not reward positive ratings. Auditions require an explicit
action and Stop before advancing; no round starts automatically. Old captures
cannot be auditioned from the guide after limits or compiled output change.
Continuous flow additionally exposes waves/drift, turn softness and steady
beat. Hints explain repeatability, middle-stroke concentration and lower
effective pace. Compare motion experiments captures a labeled five-round
reference/drift/softness/beat/combined sequence using the selected score.
Historical generators hide these inapplicable controls. Relative and layer
edits is an LLM experiment setup choice with matching prompt/schema defaults;
applied-field diagnostics remain separate from the model's prose.
See ADR 0021,
[the redesign review](motion-lab-redesign-2026-09-04.md) and
[the workspace guide](labs-workspace.md). Observations are saved review records
with explicit source and database location. They have no automatic effect on
prompts, preferences or motion; Use in chat opens a draft that the user sends.

The backend explicitly reports `motion_simulated` when launched with
`--simulate-motion`. A persistent Motion simulator readout, a connection
manager notice, and a Motion Lab notice and Start simulated test label expose
this routing even when a physical device is connected. Lab exports retain
the flag; a healthy Cloud/Bluetooth connection does not prove that motion is
being dispatched to it.

This defines the MagicHandy UI. It is designed to avoid the specific UI flaws
observed in StrokeGPT-ReVibed, not to reproduce its layout. It complements
ADR 0004 (frontend rebuilt fresh, minimal-first, backend-state-driven) and is
implemented starting in Phase 8.

The app controls hardware in real time. The UI's first duties are to show what
the device is actually doing and to stop it instantly. Everything else is
secondary, and the layout reflects that priority.

## Principles

Each principle maps to a concrete flaw; see "Flaws Explicitly Avoided".

1. The backend is the single source of truth. The UI renders motion-engine
   state and never keeps a parallel motion state model or guesses position.
2. There is exactly one authoritative device visualizer, not competing meters
   plus a separate cylinder.
3. Emergency stop is always visible and always reachable. It is never inside a
   collapsible region or hidden by the on-screen keyboard.
4. Live device controls apply immediately. No save button stands between the
   user and the device for speed, range, or direction.
5. Control idioms are consistent and predictable. A control's immediacy is
   obvious from its type; the user never wonders whether a change took effect.
6. There is one feedback channel, and a modal/route can never occlude it.
7. Navigation is flat. No modal is stacked on another modal.
8. Layout is flexible. Regions size to content with min-heights; overlays use a
   dedicated top layer, not fixed-height `overflow:hidden` containers escaped by
   absolute/fixed positioning hacks.
9. The UI is accessible by construction: real controls (not ARIA-retrofitted
   artwork), status as text + icon + color, defined focus order, reduced-motion.
10. Exactly one client controls the device. Others open read-only by design,
    not by after-the-fact warning.
11. Appearance is optional customization, not a second UI implementation.
    Steel Azure remains the default; a saved theme changes shared color tokens
    from the backend settings snapshot while Stop/Go/Warning roles, layout,
    typography, motion behavior, and control semantics remain unchanged.

## Layout

> **As built (2026-07-08, React shell).** The app is the **permanent left
> navigation sidebar that switches pages** from
> [ui-navigation-redesign.md](ui-navigation-redesign.md): a nav rail
> (Chat / Preset Modes / Pattern Library / Videos / Settings) with **Stop pinned to
> the rail footer on every page**, a compact status-led top bar (dot+text
> readouts, stopwatch, mini visualizer, account control context, notifications,
> and the device chip), and
> workspaces as routed pages under a hash router. The shell-owned device panel
> (2026-10-15) stays available on every route and holds the live jobs: each
> device's status, its one connection action and In playback switch, the Coyote
> and vibrator levels, and the speed/stroke limits. Chat keeps Autopilot, motion
> style, and the visualizer. Setup and configuration live in Settings > Devices,
> which gives each device its own page; the Handy's page holds its model and
> direction (Calibration) and the manual motion test.
> Settings is a routed page with sibling sections
> (`#/settings/devices|model|voice|prompts|diagnostics` — provider-scoped
> compaction implemented in Slice 13.5; see
> [settings-compaction.md](settings-compaction.md)). Token and component
> specifics live in [ui-design-guidelines.md](ui-design-guidelines.md).
>
> The subsections below marked **Historical** describe the pre-React shell
> (status bar + single control sidebar + settings window). They are kept
> because their rationale shaped the current shell — especially the compact
> control column and immediate-apply grouping — but they no longer describe
> the build. The manual motion test now lives on the Handy's page in Settings >
> Devices.

### Historical: persistent control bar (pre-React shell)

A slim, always-on bar owns **status only** — it is not a control strip:

- connection/transport/controller status, live
- the motion stopwatch (accumulated run time; freezes on pause, resets on stop)
- the one device visualizer in compact form
- the clickable profile button that opens the settings window

This bar is fixed to the viewport, never collapsible, and not hidden when the
keyboard opens. Controls — including Stop — live in the sidebar panel; the
bar carries the state the user glances at.

### Historical: primary content (pre-React shell)

- The conversation is the main scrollable region and should use available
  desktop width. Do not reintroduce the narrow-chat regression from the old app;
  constrain line length inside message bubbles rather than constraining the
  entire chat column unnecessarily.
- One navigation affordance — the profile button in the bar — opens Settings
  as a single window over the control view; deeper areas are sibling sections
  inside that one window, never stacked modals.

### Historical: sidebar control rail (now the Chat control column)

Controls live in **one always-visible sidebar panel** next to the chat — the
shape the old app proved out — not in the top bar (top-bar controls read as
awkward) and not between the chat log and composer. It is organized by use,
top to bottom:

1. **Controls** — Freestyle start/stop, Pause/Resume (phase-preserving,
   disabled when idle), the live run readout, and the chat-keepalive toggle
   (restarts after transport recovery only — never after a user stop or
   pause).
2. **Quick settings** — speed/stroke/reverse plus the motion style
   (gentle/balanced/intense) that biases Freestyle's deterministic scoring;
   immediate-apply.
3. **Manual motion** — Start/Stop test, pattern, speed, **explicitly badged
   "testing"** with a hint that it drives the device directly to test the
   connection; normal motion comes from chat (and modes in Phase 11).
4. **Stop** — full-width, red, at the bottom, with the Esc hint.

The panel is never collapsible. On narrow viewports it stacks **above** the
chat, and Stop detaches into a fixed bottom bar so it is always on screen.

### Mobile (as built)

The nav rail becomes a bottom tab bar with Stop sharing a reserved footer
that never overlays content (fixed in the Phase 13.4 shell pass); the
keyboard never hides device state or Stop; Settings pages fit the viewport
with Save reachable.

### Implemented structure (as built, React shell)

`#/chat` is the primary workspace: the main column holds the canonical
conversation, while the control column holds the compact Autopilot session
control, voice shortcuts, motion style, and the motion
visualizer in an aligned bottom status section. Autopilot Pause/Resume stays in
that control sidebar and its generated lines appear in the conversation instead
of a duplicate status card.
The footer remains visible while the control stack scrolls independently. The
route uses the full remaining workspace width and height rather than the
default content-width cap. Its compact `Chat` title occupies the leading edge
of the horizontal session strip instead of a separate route heading, leaving
the conversation more vertical room. Active tabs use symmetric top corners and
one bottom accent rather than mixing a three-sided outline with the strip
baseline. Tabs use a generous preferred width, then compact evenly to a readable
minimum before horizontal overflow; the native scrollbar stays hidden while
wheel, touch, keyboard focus, and active-session changes keep overflow usable.
New Chat follows the rightmost tab in a dedicated trailing hit area; the icon is
borderless at rest, and only the tab list scrolls when it overflows, so the
command cannot be clipped or covered by a tab menu. Tabs with no available
Save/Delete action omit the menu trigger instead of exposing a disabled target.
Saved sessions remain available across restarts, while at most one unsaved
working tab exists. Starting a new chat always confirms the active session;
leaving an unsaved tab requires an explicit Save or discard choice.
The same Save action is available in the visible tab menu and its right-click
menu. Only one backend session is active, only that session can stream or own
Autopilot, and session changes are rejected while a reply is in flight.
Settings > Chat chooses new-versus-previous startup behavior and whether the
current unsaved draft is retained after shutdown; saved tabs are unaffected.
Starting clean always discards the prior draft, so its retention toggle is off
and unavailable in that mode. A clean exit applies the choice immediately and
the next startup repeats it after a crash.

Conversation history uses backend committed revisions independently of display
sequence numbers. Late committed replies merge into their display position;
stream placeholders reconcile with durable rows without duplicates. Returning
from a hidden/offline browser or a server restart refreshes retained history
without replaying old speech or taking control. The existing compact history
status area reports read failures and retention gaps, with a direct Retry
action for unavailable history. Cursor acknowledgements are passive read
tracking and do not participate in controller command delivery. The
[recovery contract](lan-wan-chat-recovery.md) records the lifecycle and bounds.

Large history windows load in bounded pages across state polls. Recovery keeps
its continuation and does not replay speech while catching up. A message longer
than the history preview limit shows **Long message preview.** with a nearby
**Download full message** link. This downloads the exact retained UTF-8 message
directly; it does not add a full-message Blob or permanent expanded text to the
conversation cache. The preview is explicit, and storage/retention are unchanged.

The manual motion test is the **Test** section of the Handy's page
(`#/settings/devices/handy`) — it drives the device, so it belongs with the
connection that carries it rather than among read-only diagnostics — and it
identifies an active test from the backend motion target's `manual_ui` source,
never from the generic engine-running flag. Starting a manual test stops any
active run and drains its autonomous owner before the diagnostic claims the
shared engine. The manual-target API also rejects retargeting unless that
`manual_ui` session is still active, so an idle or autonomous target cannot be
relabeled by a stale diagnostic control. The shell-level device panel owns each
saved device's connection action and In playback switch, and the immediate
speed/stroke limits, on every route. `#/modes` hosts deterministic Preset Modes (Freestyle and
future saved arrangements), `#/library` hosts the
Browse / Programs / Import / Author / Training workspace, `#/videos` hosts
the local media catalog and player, and `#/settings` hosts configuration.
`#/personas` sits second in the rail, directly under Chat, because a persona is
chat furniture rather than a content library; its portrait tile grid is a sibling
of the video grid rather than a reuse of it (portrait aspect, copy overlaid on a
scrim), while every interaction state — hover/focus border, focus ring, disabled
opacity — is borrowed verbatim so the two grids read as one app
([persona-page.md](persona-page.md) §5). The leading dashed footprint is split
by a horizontal rule into equal New and Import actions rather than adding a
second utility card. The editor's fixed action bar owns portable Export beside
Save and Duplicate; export stays read-only but waits for visible text/lore
edits to be saved, so the archive cannot disagree with the window.

**Every settings tab has the same shape**: an `h2.section-title` naming the tab,
then `.group` cards with an `h3.group-title` naming each category. No control
sits loose under the h2, and no panel invents its own heading class. The model
tab follows this structure without a separate heading or divider system.

Within a section, distinct categories are `.group` cards rather than runs of
content separated by rules. A rule says "something changed"; a bordered card
says "this is a different thing", which is what a reader scanning a long section
needs. Sections long enough to scroll — media, prompts, diagnostics, voice —
are grouped this way; a section that fits on one screen does not need it. Two
adjacent cards need no rule between them: the borders already draw the
boundary, and a divider states it twice.

**Vertical rhythm is owned by the container, not by each control.** Settings
spacing is exactly three values: `10px` from a heading to what it labels, `12px`
between stacked controls, `18px` before the section's own actions. The rule
lives on `.group` / `.media-settings` / `.media-tools-settings` as an
adjacent-sibling ("owl") rule that also zeroes the children's own bottom
margins. This is not stylistic tidiness: when each control type declared its own
margin, `.field` and `.hint-block` had one and `.toggle-line` had none, so a
toggle followed by a field sat flush against it with no gap at all. Declaring it
once means a control type added later cannot arrive with no spacing, and cannot
double it either. The selectors are deliberately doubled (`.group.group > …`)
so a control's own margin, which carries equal specificity and often appears
later in the cascade, cannot silently win.

**A container-owned rhythm still needs its children to be block-level.** Vertical
margins do not apply to inline boxes, so a bare `<label>` inside a `.group`
silently ignores the whole rule — the persona editor measured 1px where 10 was
intended and 23px where 12 was, until its labels used the existing
`<label className="field">`, which supplies `display: flex; flex-direction: column`.
A field wrapper is therefore not decoration: it is what makes the container's
spacing reach the control. This is the same failure as the `<legend>` case (a
legend used as a heading needs `display: block`, or it sits in the fieldset's
border box where spacing cannot reach it) arriving through a different element.

The same applies to the video player: `.media-player` owns a flow gap so the
incompatible-file notice, the playback error row, and the funscript timeline
cannot render flush against the picture.

Paired-video seeking owns an explicit gesture. Pointer release and keyboard
release/blur commit one final target; key repeats preview within that gesture.
The prior motion Stop and video decoder seek can overlap, but both must finish
before a ready synchronized arm. Stop, controller loss, or a failed Stop barrier
revokes automatic resume. Persisting decoder duration metadata updates the
controls without resetting a live session. See the
[September 6 playback review](video-playback-review-2026-09-06.md).

`#/settings/devices|media|model|chat|voice|prompts|diagnostics` are sibling sections
of the routed Settings page — deep-linkable, no window, no stacked overlays.
Stop lives in the nav-rail footer on every route (plus Escape), outside the
route tree so no navigation state can unmount it; backend loss shows the
persistent banner and locks backend-required controls while Stop stays
enabled. Nothing renders as a dashboard; new surfaces join an existing
workspace or become a nav destination. Only compact safety and status tools,
including Stop and the device panel, remain route-independent.

## The Device Visualizer

One component, one source of truth.

- Renders live motion-engine state: sampled position, active stroke-range
  envelope, relative speed, active pattern/label, and transport health.
- Has explicit visual states for moving, idle, paused, starved/recovering, and
  disconnected. A still frame is never ambiguous between "idle" and "stalled".
- The engine supplies a short, timestamped window of accepted position
  commands on its playback clock. The carriage interpolates those segments
  on each display frame and holds at the last supplied endpoint if updates
  are interrupted. Readouts use the same coordinates. Reduced motion uses
  the observed sample. Pause freezes the position and a new stream starts
  with fresh evidence. Missing position evidence shows a dash.
- Distinguishes commanded/estimated position from device-confirmed position, and
  never presents a planned point slope as a measured device speed; when only an
  estimate is available, it is labeled as an estimate.
- Draws the device the backend dispatches to: the Handy 2's dot display (Handy
  2 Standard and Pro), the original Handy's front view, or a scanning bar for
  Intiface's generic linear strokers. The stroke window is shown with the
  position inside it. A Handy with validated startup bounds uses its own
  millimetre calibration. Other Handy connections show nominal model travel,
  identified in the readout tooltip. Scalar-only playback uses its own
  readouts. Detailed telemetry names
  state, target speed, range, source, and the backend-resolved active pattern
  without adding controls to the artwork. The Handy 2 front view and the
  Intiface ribbon timeline ship disabled (see ui-design-guidelines.md).
- Is never itself a click target: controls are separate, labeled elements
  (limits live in the device panel, direction on the Handy's page; style lives
  in Chat), not artwork turned into a mystery button.

## Quick Controls

Handy model calibration, speed limits, stroke range, reverse direction, and
motion style.

- Apply immediately to active motion (ADR 0002, invariant 9). No save step.
- Speed and stroke live in the device panel's Limits (Stroke while the Handy
  plays); the Handy's model and reverse direction live in the Calibration
  section of its page in Settings > Devices; style stays in Chat's motion-style
  group. The device chip remains visible on every route, and the phone sheet
  clears the reserved mobile Stop footer.
- Each uses one dual-thumb control. Thumb changes send only the changed backend
  field; Stroke always keeps at least one percentage point between its minimum
  and maximum to match backend validation.
- Named chat area focus is automatic engine target state, not a persistent
  connection limit. A focused repeating pattern expands its own authored span
  to fill the requested zone, and requests narrower than 20 points are widened
  because smaller windows measurably stall at reversals on whole-percent
  devices
  ([measurements](motion-pathway-review-2026-07-20.md#follow-up-review---2026-07-24)).
- Reflect engine state live; if the engine clamps or resolves a value, the
  control shows the resolved value inline rather than via a status line
  elsewhere on screen.

## Settings

> **As built: Settings is a routed page**, reached from the profile lockup,
> with sibling sections under `#/settings/*` — the window-over-chat decision
> below (2026-07-03) is historical. The value the window protected — never
> leaving the current task for a quick change — is kept by the floating
> device panel. The immediate-apply, single-layer, and
> confirmed-destructive rules below are unchanged and still enforced.
>
> **As built:** provider-scoped disclosure is implemented for Model and Voice.
> Fields render only when the selected provider/mode makes them meaningful;
> status readouts remain visible. Model imports expand inline within the routed
> page rather than opening a second modal layer.

Preserve the familiar grouping (Persona, Model, Voice, Device, Motion,
Diagnostics) but fix the structural flaws:

- Settings is **one window layered over the control view** (product decision
  2026-07-03, matching the old app's settings-in-a-window shape): chat stays
  visible behind it, the persistent bar and Stop stay above it, and sub-areas
  are sibling sections inside that one window. The anti-flaw substance is
  unchanged — exactly one layer, never a modal stacked on a modal, and it can
  never occlude the feedback channel or Stop.
- Live device settings apply immediately. The few genuinely expensive or
  destructive actions (changing transport, clearing memory) use an explicit,
  clearly labeled action with confirmation.
- A commit/destructive affordance can never be removed by a single style rule;
  its presence is covered by a UI test.
- Idioms are consistent: a toggle applies now; a button commits an explicit
  action. There is no mix where some checkboxes auto-save and others need a
  button.
- Advanced and experimental settings live under a clearly marked, collapsed
  "Advanced" area, not interleaved with everyday controls.
- New features ship with a minimal settings surface. Tuning knobs start as
  diagnostics instrumentation and are promoted to settings only when real use
  proves users need them. (StrokeGPT's voice tab grew ~12 recognition knobs —
  beam size, VAD thresholds, noise floors — before defaults were validated,
  making reliability feel like the user's tuning problem.)

## Visual Language

The app is dark, layered, and hue-coded. StrokeGPT-ReVibed's visual strengths
(a semantic multi-hue system, colored section identity, chat bubbles with real
anatomy, surface depth) are kept; its weaknesses (an external font fetch, ad
hoc per-widget colors) are not.

- **Surface layering, not hairlines alone**: page < panel < raised element <
  overlay, each a distinct value with shadows. Insets (chat log, inputs) drop
  below the panel value so regions read at a glance.
- **Hue roles are semantic and fixed**: steel azure is the single interactive
  hue — headings, navigation state, app actions (Send, Save), toggles, and
  focus. Green strictly means running/go — the Start button, the active
  visualizer, ok status. Amber = warning, red = stop/danger. Everything else
  stays neutral graphite; the user's chat bubble is a muted slate. Purple and
  pale blue-green decorative tones are explicitly banned (they read as
  distracting); a new feature picks an existing role, it does not invent a
  hue.
- **Chat messages have anatomy**: speaker label with timestamp, avatar chip,
  tail-cornered bubble with shadow, right/left role alignment, a streaming
  cursor while the model is generating, and a subtle entry animation. All
  animation respects `prefers-reduced-motion`. Hovering or focusing an
  assistant avatar reveals persisted non-secret response provenance (provider,
  model, prompt set, elapsed time, parser/fallback state, and motion action)
  without exposing prompt content, memories, raw requests, or credentials.
- **Native controls render dark**: the `color-scheme` meta is `dark` so
  scrollbars, selects, and checkboxes match (a light scrollbar on a dark app
  is a bug), with thin themed scrollbars on top.
- **No network-fetched fonts or assets**: system font stack, everything
  embedded and offline.

## Feedback And Status

- One shell-owned feedback system, layered above content, that a modal or route
  cannot cover. A transient bottom toast gives immediate feedback; enabled
  categories also enter the top-bar notification center's bounded
  current-session history.
- Every status carries severity as text + icon + color, never color alone.
- Transient confirmations appear inline next to the control that changed; system
  events (connection lost, device offline, worker crash) use the persistent
  notification area.
- The notification center separates live **Activity** (library scan, thumbnail
  generation, conversion), current **Attention** states (core/voice failures),
  and **Recent** history. It reads activity and health from backend snapshots;
  it does not invent a second job state. Read/clear state and consumed backend
  event IDs survive page reloads in browser-session storage, but are not
  persisted to the application database. Clearing history must not let a stale
  completion snapshot recreate a notification; a new backend event ID may.
- General settings persist five history categories in the application database:
  routine app feedback, core/device status, library/media tasks, voice worker
  alerts, and software updates. The default keeps system, voice, and update
  history while excluding routine confirmations and successful background
  work. This preference affects the bell and unread badge only; live Activity,
  current Attention, backend locking, and Emergency Stop remain visible.
- This separation follows the useful parts of three established notification
  models: VS Code lets users suppress a source while retaining its notification
  center; Windows configures banners separately from notification-center
  retention; and Slack lets users choose which event types enter Activity.
  MagicHandy keeps fewer controls because it has five product-owned categories
  rather than an extension or messaging ecosystem. References:
  <https://code.visualstudio.com/docs/editing/userinterface#_configure-notification-behavior>,
  <https://support.microsoft.com/en-us/windows/experience/notifications-and-do-not-disturb-in-windows>,
  and <https://slack.com/help/articles/201355156-Configure-your-Slack-notifications>.
- The account-context, notification, and device disclosures occupy the top
  bar and are mutually exclusive: opening one closes the others. Their panels
  link to the owning Settings route and close after navigation.
- Errors state what failed and what to do, surfacing safe backend/transport
  detail (path, status) per the diagnostics contract, not a generic "error".

## Emergency Stop

- "Stop": full-width, red, at the bottom of the never-collapsible
  sidebar panel (the old app's placement, minus its collapsibility flaw);
  large touch target; high contrast.
- Always on screen: it renders above the settings backdrop (never dimmed or
  occluded by the settings window), and on small viewports it detaches into a
  fixed bottom bar so scrolling cannot hide it.
- Has a documented, visible global keyboard shortcut (Esc; with the settings
  window open, the first Esc closes the window and the second stops).
- Backed by ADR 0002's stop contract: it cancels motion, stops planners,
  clears any paused state, and marks stopped even if the transport call
  fails. The UI shows "stopped" immediately, then reconciles with engine
  state.
- Never disabled by a transient UI state. If the backend is unreachable, Stop
  still attempts and the UI reports whether it succeeded. Read-only clients
  can always trigger it.
- The Windows launch console offers the same Stop on S or Esc. It uses the
  Stop button's emergency-stop path, admission and audit, so the device can be
  stopped even when no browser is open.
- Pause is not Stop: Pause/Resume is a control action (read-only clients
  cannot trigger it) that freezes phase for continuation; Stop is the safety
  path and always resets everything, including the run clock.

## Connection And Single-Controller

- An authenticated session shows a compact account image/monogram and
  **Control profile** selector in the top bar. Self is the default. Backend-
  authorized linked accounts may appear, but selection is session attribution
  only: it never changes the signed-in role, impersonates another account,
  transfers the controller lease, or constructs a motion payload. This narrow
  non-modal disclosure is the explicit shell-context exception to the general
  rule that motion controls do not belong in the top bar. See
  [account-gui-design.md](account-gui-design.md).
- Device state is always visible in the top-bar device chip: one glyph and
  status dot per saved device, what plays, and the one current problem.
  Opening it shows the device panel (the 2026-10-15 device-management review,
  option A), which holds live jobs only: per device, its status word and
  details, exactly one action (Connect, Disconnect, Set up or Reconnect) and
  its own **In playback** switch; then the speed/stroke limits and a
  **Device settings** button. Setup and configuration live in Settings >
  Devices and each device's page, so no option has two homes: the Handy's
  connection method, key, API ID source and calibration; the Coyote's safety
  notes, discovery and output; the vibrator's device choice and output; and
  the Intiface Central address. See
  [the guidelines](ui-design-guidelines.md#device-chip-and-device-panel).
- The Handy's Connect follows its saved method: Cloud REST explicitly connects
  or releases backend command admission, browser Bluetooth uses the
  browser-owned session, native Bluetooth uses the helper, and Intiface Central
  opens The Handy's lease on the shared connection. **Check connection** on its
  page asks The Handy for its state and does not reacquire a released session.
  A method applies only through an explicit **Use this method**, and the
  backend stops motion before changing methods. The connection key is
  write-only, with an explicit Save and a confirmed **Forget key**.
- **Add device** in Settings > Devices offers the supported devices that are
  not added yet: one Handy, one Coyote and one vibrator. Adding uses the
  backend output setting, stops motion, and saves the device ready to set up;
  it never connects it or starts playback. **Remove**, at the foot of each
  device page, asks first. Lists and status change only after backend
  confirmation.
- The Coyote (ADR 0044) needs its safety notes accepted on its page before the
  first connection. Connected, its row shows battery and one level per
  channel: the device-reported strength, its ceiling, neutral `−`/`+` steps
  (44px targets on coarse pointers), a green **Test** that plays a bounded
  pulse while motion is paused, and a quiet **Zero both** for the pair.
  Strength steps never begin output. Raising and Test need the controlling
  host, applied limits, and an eligible strength baseline. A delivered zero
  command is labeled distinctly from a device-reported strength. Unknown or
  pending strength blocks raising and testing; Stop remains available
  regardless of controller ownership. The panel keeps no strength state of its
  own. Commanded pulse widths are labeled as commanded, never as measured
  output.
- The vibrator (ADRs 0047 and 0061) connects its own lease on Intiface
  Central, and its page chooses the device from those with vibration motors
  (**Use this vibrator**). Its **Max** level shows the saved Max with neutral
  `−`/`+` steps and a green **Test** that plays while motion is paused; steps
  save the same setting as the page's Max slider and never begin output. When
  the chat model can set vibration, a **Model sets level** switch shows the
  model's level as a share of Max. After Stop the caption reads **Paused by
  Stop** with a quiet **Resume now**. A note says when the motors' steps lower
  the effective Max; Settings > Devices > Connections says which devices share
  the Intiface session and whether it has a keepalive timeout.
- Status is the dot and word on each row; the panel has no connection artwork.
  [Connection artwork](connection-artwork.md) records the retired strip.
- Exactly one client may command the device. Additional clients open read-only:
  they can watch state and trigger Stop, but cannot send motion, rather than
  racing and showing a warning banner after the fact.
- Read-only clients show a compact **Take control** action in the status bar.
  Activation requires confirmation because the backend runs global Emergency
  Stop before transferring ownership. During handoff every client is visibly
  read-only; concurrent handoffs are rejected. A physical Stop delivery failure
  is reported as a warning instead of being mistaken for a clean handoff.
- The current owner remains a status readout rather than an action. At compact
  widths the read-only takeover action keeps its icon and accessible label so
  ownership recovery is not hidden on mobile.
- Controls that require a backend or a connection are disabled with a visible
  reason (inline text/tooltip), never a silent no-op.

## Accessibility

- Interactive elements are real semantic controls. Decorative artwork stays
  `aria-hidden`; the visualizer's controls are separate, labeled elements, not a
  role bolted onto live-updating text.
- Full keyboard operability, visible focus, logical order. The device panel is
  a non-modal disclosure: opening focuses its Close button and closing restores
  the device chip; it does not capture Escape, which remains Stop.
- Focused media/reference dialogs keep the shell-level Emergency Stop in their
  keyboard focus cycle and below no overlay layer; they do not claim that the
  rest of the app is inert while this safety control remains operable.
- Status is never color-only.
- `prefers-reduced-motion` is respected for visualizer animation and transitions.
- Live regions are minimal and intentional: one polite region for status; the
  visualizer is not a chatty live region.
- Text and essential UI meet WCAG AA contrast.

## Responsive And Layout Mechanics

- Regions use flexible sizing with min-heights, not fixed heights with
  `overflow:hidden`. Content that must overlay (popovers, menus) lives in a
  dedicated top layer and is positioned from measured geometry, never by relying
  on `100vw`/`100vh` (which can resolve to 0 in some embedded/headless contexts).
- Touch targets meet a minimum size on mobile.
- No critical real-time information is hidden by the on-screen keyboard.
- The same components render across breakpoints; breakpoints change arrangement,
  not which safety-critical controls exist.

## Implementation Constraints

- Per ADR 0004: rebuilt fresh, minimal-first, ES modules, no global mutable
  god-registry, no required runtime build step, assets embedded in the binary.
- No client-side duplication of motion state; the engine state stream is the
  model.
- `web/` obeys the size and no-god-module norms in
  `docs/goals-and-guardrails.md`.
- UI tests guard: Stop is present and reachable in every layout; commit and
  destructive affordances exist; quick controls apply immediately; the
  visualizer reflects engine state including the stale and disconnected cases;
  desktop chat uses the available content width.

## Flaws Explicitly Avoided

Observed in StrokeGPT-ReVibed, then the design response here:

- Two visualizers (bottom speed/depth meters plus a sidebar cylinder) with an
  ambiguous click target -> one authoritative visualizer with an explicit,
  labeled quick-settings control.
- Quick-settings popover clipped by a fixed-height `overflow:hidden` strip,
  requiring fixed-position JS and breaking when `100vw` resolved to 0 -> flexible
  layout plus a dedicated overlay layer positioned from measured geometry.
- Visualizer/UI showing guessed state -> the UI renders pushed engine state, with
  an explicit stale/disconnected state.
- A single stale CSS rule once hid every settings Save button -> immediate-apply
  by default, minimal explicit-commit affordances, and a UI test asserting they
  exist.
- Emergency Stop in a *collapsible* sidebar, and the motion strip hidden when
  the mobile keyboard opened -> Stop lives in a never-collapsible sidebar
  panel, renders above the settings backdrop, and pins to a fixed bottom bar
  on small viewports; device state stays in the persistent bar.
- Mixed checkbox / toggle / save-on-change idioms -> one consistent, predictable
  immediacy model.
- Status scattered across many spans and occluded by the settings modal -> one
  layered notification system, never occluded, severity not color-only.
- Modals launched from inside the settings modal -> flat, routed navigation.
- `aria-hidden` artwork turned into a button, and `role="button"` on
  live-updating text -> real semantic controls; decorative stays decorative.
- Multi-tab hardware hazard handled by a warning banner -> an enforced single
  active controller; extra clients are read-only.

## Functional Parity Baseline

StrokeGPT-ReVibed's UI was aesthetically flawed but **functionally good**, and
much of that function was hard-won from real bug reports. Avoiding its visual
and structural flaws must not silently drop its behavior. This section is the
checklist of functional behaviors the old app proved out; a MagicHandy phase
that touches an area owns the corresponding rows. Compared 2026-07-01 against
`main` (post-Phase 9).

### Historical post-Phase-9 snapshot — all rows now closed

The following rows were open on 2026-07-01. The closure evidence appears in the
sections below; none remains an active parity regression:

1. **Backend-loss handling.** The old app showed a persistent connection-lost
   banner and locked `data-requires-backend` controls the moment any fetch
   failed, restoring them on the next success. MagicHandy shrinks this to a
   small "Core unavailable" pill and a failed-save toast; controls stay
   enabled and look functional while the backend is gone — the exact "tab
   keeps pretending to save" failure the old app fixed.
2. **Chat scrollback.** The old app learned near-bottom stickiness: background
   messages never yank the user away from older content, with a visible
   "jump to latest" affordance. MagicHandy force-scrolls to the bottom on
   every streamed delta.
3. **Connection verification.** The old app had a visible connection panel
   with key status; MagicHandy has a cloud connection-check endpoint but no UI
   affordance to run it, and no transport/connection state in the persistent
   bar (this document requires it). A user cannot confirm their key works
   without starting motion.
4. **Estimate honesty in the visualizer.** The old app documented that the
   position line is a commanded estimate, not a device readout. MagicHandy
   renders engine sample position with no estimate/confirmed labeling (this
   document requires the distinction).
5. **Pause/Resume.** The old app had pause/resume as a first-class control
   next to Stop, including chat-driven pause. MagicHandy has only Stop; the
   engine has no pause state (Phase 11 with the mode work, since resume must
   preserve phase).
6. **Copyable diagnostics.** *Closed.* Diagnostics is now a sectioned
   plain-text report with a Copy button, in the shape StrokeGPT-ReVibed used:
   `Section` / `- key: value`, readable in place and pasteable into a bug
   report. What is displayed is byte-for-byte what is copied, so nobody has to
   trust a hidden bundle. It adds a **Browser** section reporting which video
   codecs this browser will actually decode, which is the one thing a user
   cannot learn from the app's own state and the usual reason a video will not
   play. Secrets cannot reach it: the report is built from the public settings
   projection, where keys exist only as `*_key_set` booleans.
7. **Reset to defaults.** The old app had an explicit settings reset;
   MagicHandy only auto-recovers from a corrupt file (Phase 10 with the
   settings UI).
8. **Stop shortcut visibility.** Escape triggers Stop but nothing in the UI
   says so; this document requires the shortcut to be documented and visible.
9. **Chat continuity.** The old app kept a server-side message log with
   per-client cursors; MagicHandy chat history was a 12-turn client array
   lost on reload and invisible to a second tab. **Closed by the Phase 13
   delivery-ordering foundation** (ADR 0003), then extended to session tabs in
   schema v12: SQLite chat sessions and messages are canonical, each panel
   seeds from its selected session, other browser clients pick up active-session
   rows via the state poll, and each client advances only its own per-session
   cursor (reads are never destructive).

### Post-Phase-10 shell pass

Row 5 (pause/resume) is closed early: the engine gained phase-preserving
Pause/Resume (`/api/motion/pause`, `/api/motion/resume`) with a run clock
(`running_ms`) that freezes on pause and resets on stop, surfaced as the
Pause/Resume control in the sidebar panel and the stopwatch in the status
bar. Chat-driven pause maps to the deterministic stop fast-path until Phase
11 wires planners. Row 9 (server-side chat continuity) closed with the Phase
13 delivery-ordering foundation, completing the parity baseline.

### Phase 10 parity implementation

Row 7 (reset to defaults) is closed: Settings > Diagnostics has an explicit
double-confirm "Reset all settings" action backed by `POST /api/settings/reset`;
memories and prompt sets are deliberately untouched by it.

### Phase 9B parity implementation

The Phase 9B UI pass closes rows 1-4, 6, and 8 at the current architecture
level: backend loss now shows a persistent banner and locks backend-required
controls; chat scrolling keeps the user's scrollback position unless they are
already near the bottom; the connection panel exposes a non-motion connection
check; the visualizer and diagnostics label position as a commanded estimate;
diagnostics has a one-click copyable summary; and the persistent Stop control
shows the Esc shortcut. Pause/resume remains Phase 11 because it needs
phase-preserving engine state. Reset to defaults remains Phase 10 with the
settings UI. Server-side chat continuity remains Phase 12 with ADR 0003.

### Phase 14 library implementation

The library closes the planned pattern/training/player surface without copying
the reference app's visual density or creating a second motion model. Browse
exposes enabled state and visible weights. A compact pencil beside each pattern
name opens an inline 80-character editor with explicit save/cancel icons,
Enter-submit form behavior, and Escape cancellation. The backend owns the
result; renamed display text persists for built-ins and user rows while IDs and
built-in curves remain immutable. Programs keeps finite funscripts separate
from loops; Import owns file intake — funscripts render a client-side
raw-source trim timeline whose waveform, highlight, and fixed-size draggable
action-snapped handles share one coordinate system. A compact icon toolbar makes
pan, zoom, fit-selection, and fit-all actions discoverable. Vertical wheel input
zooms around the cursor, horizontal or Shift-wheel input pans, and a proportional
scrollbar supports direct viewport movement; outward vertical input is released
at zoom limits. `+`, `-`, `0`, and arrow-key equivalents remain available.
Kept and excluded regions use deliberately stronger contrast while exact time
and persistent selected-length readouts remain visible. The zoom viewport never
changes the trim or payload. Loop selection has no artificial 6.6-second maximum;
the UI instead blocks shapes over the backend's 255 essential-knot limit. A
program/loop-pattern choice is made before the trimmed selection is submitted
through the normal validated import endpoint, while MagicHandy share files
import as-is; Author reduces
freehand input to editable knots; Training
auditions the same enabled catalog with original/smooth/crisp feel choices and
reversible ratings. Pattern previews combine samples produced by the backend
playback interpolator with backend-owned saved knots so long cycles do not alias
away reversals; the Import plot is explicitly a raw source-action inspection
view, not a playback preview. Playback controls remain controller-
gated, Stop remains outside the route, and program intensity is capped by the
backend settings envelope.

### Model-manager implementation

Settings > Model separates the saved runtime snapshot from the editable form.
Load/Unload is shown only for managed llama.cpp and locks whenever the visible
form differs from saved settings. Managed mode shows backend-authoritative
runtime version/backend/build state and offers an explicit CPU/CUDA/auto source
build; it never renders runner or GGUF path settings. Build and cancellation are
controller-gated, flat controls rather than a setup card. The inventory is also
backend-authoritative: managed GGUF rows expose source, size, quantization, file
state, ID-based selection, and guarded removal. External llama.cpp and Ollama
both show server-reported model rows with the same **Use/Selected** behavior.
Import GGUF and Import from Ollama are inline disclosures;
the latter accepts a persisted library path, scans bounded manifest metadata,
shows incompatibility reasons, filters the list, and reports copy progress and
cancellation. Repeated rows stay flat and compact on desktop/mobile; they are
not nested cards or oversized download tiles.

Generation optimizations are a compact three-field row: maximum output,
thinking/reasoning, and timeout. Managed llama.cpp has one narrow fourth-field
exception: a backend-advertised context-size select with only the reviewed
16,384/32,768/65,536/131,072-token allocations. It is hidden for external
llama.cpp and Ollama, saves through the normal dirty form, and warns that larger
values consume more RAM/VRAM while a value below the prompt length cannot fit
the request. Maximum output uses backend-advertised reviewed choices; reasoning
exposes only `Disabled when supported` (the recommended small-model default
request) and `Automatic / provider default`. Inline notice text explains that
low caps can still truncate JSON, the current managed automatic reasoning path
is bounded to half the cap, and repair requests reasoning off to leave more
budget for JSON. Unsupported external models may ignore or reject the override.
These controls never claim an unmeasured general speedup or expose unproven
threads/GPU/cache knobs. Context size remains the managed-only reviewed
exception, not a general provider tuning surface. Context size, maximum output,
reasoning, timeout and their guidance sit under a collapsed **Advanced
generation settings** disclosure; Model loading stays visible because it trades
first-reply latency against idle memory. The LLM motion select carries a
one-sentence description of the selected mode. Managed models begin with
**Download a tested model**: each curated entry shows size, measured graphics
memory against the detected GPU, license and source links, and a Download,
Resume download, or In your store state; progress uses the ordinary import
rows (ADR 0034).

Device requirements and app-managed voice modules are status/notice surfaces,
not fake form fields. Cloud REST firmware v4/API v3 appears as a semantic note.
Parakeet separates **MagicHandy module** from **Custom local server**: the former
shows backend-inspected installation state and no paths; only the latter exposes
server/model paths. With voice off, text explicitly says Enable, Save, then
Start. A successful Start includes model load, and microphone input remains
disabled until the backend reports the ASR model ready.

The Chat composer is one compact row: microphone split control, flexible text
entry, then Send. The graphite microphone uses the existing mic artwork with
inset physical depth, not a decorative glow. Its primary action starts or stops
a continuous hands-free session; silence ends a phrase for transcription but
does not turn off the microphone. The adjacent moving triangle opens upward to
hold-to-talk, browser input selection, sensitivity, end-of-speech delay, noise
suppression, level, and queue status. Active/ready states use steel azure, never
Stop red or running green. Emergency Stop closes capture and invalidates queued
transcription and speech playback before recognized text can enter Chat; stale
request generations cannot dispatch motion afterward.

During hands-free capture the menu identifies Silero or the energy
fallback. Confident neural endpoints may shorten pauses set to 900 ms
or less. Hands-free speech captured during local playback goes to the
message draft for review, including apparent controls. The permanent
Emergency Stop and hold-to-talk remain available through their existing
paths. See [speech detection](speech-detectors-2026-12-13.md).

Local TTS uses one provider dropdown: Faster Qwen3-TTS (managed),
Chatterbox Turbo (managed), an external OpenAI-compatible endpoint, ElevenLabs,
or a custom worker. Managed choices expose only their module root, model,
reference inputs, supported device, loopback port, and explicit auto-launch
toggle. Faster Qwen visibly requires NVIDIA/CUDA and never offers CPU;
Chatterbox carries the CPU/broader-hardware path. The separate installer owns
model download and reference-file setup, so Settings does not pretend it can
generate model-specific voice codes.

The external compatible provider shows URL, model, voice, and a write-only
optional bearer key. Advanced contains format, health path, and worker-binary
override. Module state is a backend-inspected readout rather than a client-side
guess. Active ASR and TTS work shares one labeled, boxed voice queue; provider
sections show worker state but do not repeat request rows.

### Not yet built — planned, not regressions

Still planned rather than regressed: richer Chat Autopilot controls (bounded
speech cadence, arrangement/program/region requests, session shaping, and
"I'm close"), live-model and long-session acceptance, the Phase 15 importer and Phase 16 setup
wizard,
curated model downloads/hardware-fit recommendations (`docs/model-management.md`),
the bounded speed-test button, raw-model diagnostics, and live device-position layer
(post-parity backlog). Modes, memory/prompts, voice controls, multi-tab
controller enforcement, and the Phase 14 pattern/training/player surface have
landed.

### Second parity sweep (2026-07-09)

A re-read of the legacy working notes and StrokeGPT-ReVibed PRs #319–#333
after Phase 13.4 added a small UI backlog. The Chat speak-replies quick toggle
has since landed; the remaining follow-ups have design-conforming placements
(`docs/legacy-parity-sweep-2026-07.md` §E/§F):

- a scrolling motion-history readout fed by the trace ring — a readout,
  never a control; the library kept this out of the authoring surface, so it
  remains a diagnostics follow-up;
- a per-slider "test this speed for ~3 s" affordance on the speed bounds;
- raw-LLM-output visibility at the highest diagnostics verbosity
  (display-only, never persisted into history).

### Improved — keep these wins

One authoritative visualizer driven by engine state; Stop in a persistent bar
(the old app hid it in a collapsible sidebar); immediate-apply quick controls
with no Save between the user and the device; flat navigation without stacked
modals; strict JSON chat contract with visible repair/malformed states; a
single motion path with no per-source divergence; trace export as one click.

## Deferred And Open

- Real-device validation must confirm that the 6.6 s routine floor and backend
  preview produce the intended physical feel; browser screenshots and fake-
  transport tests cannot establish that.
- Advanced authoring history/transforms and multi-pattern sequencing remain
  deliberately out of Phase 14. Any future editor must preserve backend-owned
  sampling and shared-engine playback.

## Relationship To Other Docs

- ADR 0004: frontend strategy (fresh, minimal, backend-driven).
- ADR 0009: React frontend migration, keeping backend-authoritative state and
  static embedded output.
- ADR 0002: stop contract and the semantic/transport split the UI reflects.
- `docs/ui-navigation-redesign.md`: the newer sidebar-shell information
  architecture that supersedes this document's current-build layout notes.
- `docs/ui-design-guidelines.md`: the token, component, and visual-language
  details for implementing the sidebar shell.
- `docs/controller-dispatch-semantics.md`: active-controller lease, read-only
  clients, motion SSE, and dispatch-owner switch behavior.
- `docs/goals-and-guardrails.md`: maintainability norms for `web/`.
- `docs/risk-register.md`: R9 (UI regression) and R12 (frontend debt).


## Freestyle controls (2026-10-01)

The Preset Modes workspace exposes backend-owned Gentle/Balanced/Intense/Custom
feels, named-stop controls for pace, stroke length, focus, roaming and variety,
direction accent, and Steady/Slow build/Waves/Edge/Cooldown shapes. Edits save
immediately and ease into unqueued strokes. A moved control becomes Custom; a
named feel's actual values come from the backend acknowledgement. Pending edits
merge only the fields changed while a request is in flight.

Shape phase/progress is backend state and its clock freezes during pause. A new
shape starts from zero. Slow build and Cooldown expose a 1–240-minute arc; queued
wind-down is shown as Coming to rest and disables preferences until it ends.
The global Emergency Stop remains outside the workspace and available offline
and to read-only clients. Global motion style no longer changes Freestyle's
separate preferences after upgrade initialization. See [ADR 0038](decisions/0038-freestyle-stroke-stream.md).

## Hosted model setup (2026-10-08)

Easy setup first offers Local-only AI, ChatGPT and API / Cloud. OpenRouter and
other API providers appear only after the third choice. Connection and model
selection come before a separate combining question: keeping chat local assigns
cloud Autopilot technical motion context, excluding conversation, personas and
memories. Its wording explains that this planner varies current motion without
reading chat. Cloud-only sends the included conversation context to the chosen
provider and avoids local model/runtime downloads. Saved custom roles and local
servers are preserved until explicitly changed.

ChatGPT presents disconnected, pending, connected and reconnect states. A
connected account is one compact status line; management actions are collapsed.
The first-use plan acknowledgement is an ordinary note, without a fake modal.
Catalog discovery is automatic after connection; Check model is explicit and
explains that it uses text generation without motion. Manual IDs and longer
privacy explanations are disclosures. Continue gives a reason when a model check,
controller permission, backend connection or disk space is missing.

Settings > Chat > Model has two cards. Model roles chooses the Chat and Autopilot
models from connections that already exist, with the backend-resolved saved
routing as each row's explanation; choosing a role never creates a provider.
External providers lists every ChatGPT, OpenRouter, OpenAI API, compatible and
Decisions API entry with its status, the roles that use it, Edit and Remove. The
open entry's editor (shared with Setup) sits under its row. Remove confirms
inline, names the roles that move to the local model, and is a draft like any
other change; the backend deletes the removed connection's stored key only after
the settings save succeeds. A provider's editable name never replaces its
identity. Adding a provider does not assign a role. Model choices
remain drafts until Save; accounts and keys save immediately. Discard restores
only model drafts and explicitly preserves saved credentials. A different hosted
Autopilot defaults to motion-only sharing. Missing saved connections display as
unavailable. Readiness survives
an unchanged editor switch or browser reload and is invalid after an endpoint,
model, routing or credential change. Local Autopilot hides irrelevant sharing
controls. All new text fields use the existing app styles and the global Stop
remains reachable on desktop, narrow screens and read-only views.

Hosted Chat editors include a default-off local retry toggle. Its expanded
explanation names the saved local model, requires an available local endpoint,
and limits retries to explicit provider refusals. The local configuration
disclosure reuses the existing editor without presenting the hosted Chat model's
runtime status/actions as local readiness. Saving adds an On refusal destination
to the backend routing summary. Streaming and persisted host-visible replies
identify a local retry; diagnostics identify the declining and answering models.
The toggle does not alter Autopilot or silently rewrite refusal text.

Long provider/model explanations use the shared dismissible-notice catalog.
They offer Just this time and Don't show again, with restoration through
Informational notices. Their close controls work for read-only clients without
unlocking model or credential controls. Routing rows, unsaved state, active
errors and readiness are live state, not dismissible guidance. Compact unboxed
notice styling keeps these explanations from adding another layer of cards.

New ChatGPT choices recommend GPT-6.1 Terra with Low reasoning, based on the
[October 28 matched evaluation](chatgpt-terra-evaluation-2026-10-28.md). Setup
and Settings keep this to one line and a collapsed Response speed disclosure.
Catalog discovery preselects Terra only for an empty ChatGPT model choice;
when unavailable, it retains the GPT-6 Sol, GPT-6.1 Sol, then first available
fallback order. Saved model and reasoning choices are preserved. Effort choices
follow account metadata. Local model
controls are unchanged. A successful check displays elapsed seconds without
presenting a single text probe as a motion latency guarantee. Effort changes
invalidate readiness. Small catalogs omit search; manual IDs stay secondary.
No Fast tier is offered without verified plan support.

See [ADR 0039](decisions/0039-hosted-model-connections.md) and the
[review evidence](cloud-model-review-2026-10-08.md).


### External context budget and history (2026-10-18)

External provider editors in Setup and Settings expose **External context
budget** independently of local-model context settings. **Conversation history
and usage** contains a **History sent** choice, so a larger external request
budget can retain a shorter conversation. Omitted history preferences preserve
existing behavior. Advertised model capacity bounds selectable budgets; unknown
endpoints require checking their actual configured capacity. The backend caps
history to the chosen budget. Both controls respect read-only clients and take
effect through the existing saved-settings flow. See the
[October 18 review](constraint-lifetime-review-2026-10-18.md).

### Optional local backup after hosted setup (2026-10-09)

When Chat uses ChatGPT or an API connection, Easy and Custom setup both show a
separate Local backup (optional) step after the primary model configuration.
New setups require an explicit choice; reconfiguration retains an enabled backup.
Declining keeps automatic local retry off and schedules no backup download.
Accepting reuses the local runtime/model controls and normal install plan while
preserving the hosted Chat route. A backup requires a concrete model, rather
than the primary local flow's "Add a model later" engine-only choice.

Finish offers an explicit, text-only local generation check. Discovery alone
cannot enable the final action. The probe uses the saved local configuration,
never the hosted Chat route, conversation history or motion dispatch. Stop and
controller takeover cancel the request. Descriptive refusal guidance remains
dismissible; backup selection and check errors remain visible. Step navigation
resets the inner setup scroller so the next question appears at the top.


## Devices (2026-10-15)

The top-bar device panel holds live jobs and Settings > Devices holds setup,
replacing the connection manager's mix of both (option A of the 2026-10-15
device-management review). Every device renders from one descriptor in
`web/src/devices/`, so the panel row, the chip, the Settings list and the
device page cannot drift apart, and a new device adds a descriptor rather than
a panel of its own. Device options save as they change through
`PATCH /api/settings/device`, which accepts only the fields it names; the
server port moved to Settings > Access.

Adding a device saves one, ready to set up; it does not connect it or include
it in playback. Each row has its own **In playback** switch, and its status
stays visible while excluded. Removing the last device is valid and leaves
chat-only use. Settings > Devices > Playback holds **On device failure** (keep going on
healthy devices by default, or stop every device) and each device's
timing offset. A degraded linked run shows one notice naming the devices it
continues without, and marks them Connection lost. Taking a companion out or
changing the policy does not stop the others, and a device added during a run
joins at the next start. Only a vibrator that drops may resume by itself, within
a minute and under Keep going on healthy devices, and the row says so while it
waits ([ADR 0081](decisions/0081-live-runs-keep-their-devices.md)). Emergency Stop remains unconditional and reaches all outputs.

## Autoblow devices (2026-11-11)

The Autoblow Ultra and the VacuGlide are two more descriptors
([ADR 0069](decisions/0069-autoblow-cloud-devices.md)); neither adds a panel.

- **Add device** lists them after the Handys, in run-clock order. Each says how
  it reaches the device; the VacuGlide's notice says that it follows pace and
  makes its own strokes.
- **Device pages.** Each page's Connection section holds the device token,
  saved with an explicit Save like the Handy key, and the online-mode
  instructions. It also shows the round trip, any firmware notice, whether the
  device's buttons are being listened to, and that Stop needs Autoblow's cloud.
  The VacuGlide adds:
  - **Tempo**: the Tempo range, and the motor speed last sent
    ([ADR 0071](decisions/0071-vacuglide-native-tempo.md));
  - **Stroke**: Shorter and Longer steps, and whether chat and Autopilot may
    adjust the stroke (off by default).
- **Device panel.** The VacuGlide's row has a Stroke level whose − and + are
  shorter and longer, and Test. Its readout is the commanded motor speed; the
  Ultra's is its commanded position.
- **Visualizer.** With no Handy in playback, it draws the generic track in
  percent instead of a Handy in millimetres.
- **Now playing.** Chat's first card has one shape for every device mix:
  - what plays and who chose it (chat, Autopilot, you or the video);
  - one Tempo or Pace bar, with the next eight seconds while tempo leads;
  - the device drawing with its commanded position while positions lead;
  - with more than one device, the devices in this run and what each was
    sent.

  The details sit behind a disclosure. Every value is a commanded estimate.
  The status bar shows the same readout as one pill and no longer repeats
  the title or carries a separate timer.

  When the engine ends a run on its own, the card and the pill say "Stopped
  on its own" with the reason and time, in the warning colour, never Stop's
  red ([ADR 0077](decisions/0077-cloud-starvation-recovery-and-visible-faults.md)).
  A run that starts afterwards notes the restart for three minutes, and the
  notification center records each fault once.
- **Play.** While tempo leads, a separate Play card holds the routines, the
  Tempo slider, the Stroke stepper and Pause the motor, so status never holds
  controls.
- **Device panel.** Rows group into "In this run" and "Not in this run".
  Only devices in the run raise a warning on the panel's chip. While tempo
  leads, Limits holds the Tempo range and the stroke permission.
- **Limits.** The Stroke limits and Reverse direction show while a Handy or
  the Ultra plays, since both use the stroke window. With only a VacuGlide,
  the device panel shows Speed alone.

## Autopilot planning status (2026-10-26)

Autopilot's Chat panel shows a compact caution notice after two consecutive
motion-planning failures, with a Diagnostics link. The backend counter drives
it; it clears on a valid planning response or a new run. A spoken check-in
does not clear motion-planning failure. No raw provider error or generated
prompt is shown in this notice. Deliberate and user-requested holds retain
their existing labels.

## Motion pace readout (2026-10-26)

Motion status shows the backend's effective/requested pace for Layered,
Creative v2 and original Creative when available. The label is **Estimated
pace**; the tooltip identifies both numbers and explains that they describe
commands, not measured device speed. Range, pace and source occupy aligned
label/value rows below the device drawing so a narrow sidebar does not crop
the requested value or overlap the labels. Fixed patterns without a backend
pace estimate retain their selected Speed readout.

Layered also exposes its planned mean pace before physical fitting. When that
differs from the selected base pace, the existing tooltip explains the planned
average; deliberate variation is not described as device limiting. The row
still shows effective/selected values when they differ, without adding a third
number or another status row. This remains a backend-supplied command estimate.

## Voice status (2026-10-26)

Each Voice settings card leads with its worker status, a compact dot and word,
one explanatory sentence and the actions that state allows. Provider settings
follow below a separator. Loading comes from a tracked backend model operation
or this tab's pending request and gives way to a newer reported failure.
Loading is amber; only Ready is green. Start/test/Try again use saved settings;
Stop/Cancel remain available with unsaved edits. A changed draft provider labels
the still-running saved provider until the change is saved.

Try again starts or restarts a failed worker. Long errors, output, versions,
model state, request timings and Unload are in collapsed Technical details.
An initial status-poll failure says Unavailable; a later failure retains the
last-good snapshot with its time and disables stale runtime actions until a
successful refresh. Operation epochs prevent an old Start or Test response
from changing a newer action or queuing speech after Stop. See the
[voice review](voice-reliability-review-2026-10-26.md).


## Host ChatGPT sign-in recovery (2026-11-12)

Reconnect stays available to the authenticated controlling administrator at
the configured public address. The UI explains that sign-in must complete in
a browser on the computer running MagicHandy. OAuth retains its host-loopback
callback; initiation does not prove browser locality. The configured origin,
TLS, authentication and controller gates remain; no socket-IP link or alternate
certificate is needed. Account controls remain usable during catalog discovery
and model checks, whose stale results cannot update a reconnected account.
See [ADR 0070](decisions/0070-chatgpt-reconnect-through-public-origin.md).

Autoblow device choices are labeled **Experimental**; their pages state that
validation is simulated. The VacuGlide's **Tempo range** is a range of motor
commands; nothing measures the stroke rate. Both valve buttons require the
controlling administrator and the current Stop sequence.
