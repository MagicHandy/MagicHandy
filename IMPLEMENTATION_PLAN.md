# MagicHandy Go Implementation Plan

The [December 26 natural motion review](docs/natural-motion-review-2026-12-26.md)
covers pace that reaches mixed strokes, centered breathing, Autopilot changes
that return by themselves, pages that keep their session while hidden, and live
runs that keep their devices (ADRs 0080 to 0083). Physical assessment of the
motion changes and a real vibrator drop remain open.

Advanced Autopilot uses the numbered change rate as a reference for a
2–300 second decision. Advanced Layered planning receives recent fitted
pace alongside the chosen settings. See the [December 19 timing and pace
evaluation](docs/autopilot-timing-pace-2026-12-19.md) and [ADR 0072
amendment](docs/decisions/0072-autopilot-timing-without-switches.md).

Local speech recognition now supports curated `speech.cpp v0.18.0` models with
bundled Silero VAD (`cohere_transcribe_2_q4` across all 5 app languages and
`parakeet_v3_q8` for lightweight European setups) alongside the preserved legacy
`parakeet_managed` path, hardware- and locale-aware Setup auto-selection, an
updating-user performance/specification budget check with 1-click upgrade/update
actions in Settings > Voice and NotificationCenter, pure-Go resumable SHA-256
downloads, and browser microphone DSP bypass with active-sample RMS
normalization for virtual denoisers such as NVIDIA Broadcast. See
[ADR 0079](docs/decisions/0079-local-stt-speech-cpp-and-audio-dsp.md).

The [Autopilot optimization and test plan](docs/autopilot-optimization-plan.md)
tracks the next experiments on effective pace, motor output, planner
reliability and latency across devices. It includes the current control
measurements and the criteria for adopting or rejecting a change.
The [execution report](docs/autopilot-execution-2026-12-13.md) records
the repeatable fixtures, shipped-path corrections, simulated Stop trials
and the remaining constraints on local and ChatGPT / Terra planning.
The [follow-up](docs/autopilot-follow-up-2026-12-13.md) covers the
vibration schema fix, linked startup tests, bounded hosted drafts, settled
motor feedback and the same-weight runner comparison.

ElevenLabs speech works again with current accounts and restricted keys. The
default voice and model are now Jessica and Eleven v4 Turbo. Settings checks
the key, shows the plan and credits, and only offers the delivery controls the
model honors. It can also browse the account's voices and the Voice Library,
with companion-oriented suggested searches. Short replies stream as PCM, and
transient failures are retried. See [the ElevenLabs guide](docs/voice-elevenlabs.md)
and [ADR 0075](docs/decisions/0075-elevenlabs-catalog-in-core.md).

Advanced local chat now carries the configured conversation window from SQLite to
the final model request. In two delayed-cue scenarios Granite 8B recovered the
corrected endpoints and overall speed, and answered a separate read-back without
changing motion. The opt-in multi-turn fixture checks both the reply and the
commanded trajectory. [Local and ChatGPT evaluation](docs/motion-request-quality-2026-11-17.md)

The default-model matrix now runs the catalog Gemma 4 E4B at Simple, the
recommended Gemma 4 12B at Intermediate and signed-in Terra at Advanced.
English local Layered chat uses paired endpoint edits on both Gemmas. The
matrix tests definitions inside and outside each profile’s own history window,
including a correction restated after 228 earlier messages.
[Default-model results](docs/default-model-motion-review-2026-11-18.md)

Device admission, settings refresh, Resume, Stop and owner retirement now share the `internal/deviceapp` lifecycle coordinator. A paused run reads the latest saved limits before sending its first command. Interactive edits coalesce at the first uncommitted handoff. Backend observation ordering and the dirty-field settings patch protect updates from delayed clients. The [November 17 architecture review](docs/architecture-review-implementation-2026-11-17.md) records all 19 changes, their regressions and measured costs.

Model roles gain **Answer roleplay cues with motion**, on by default, for
Advanced Chat models in Layered or Creative v2. Turning it off trades alpha.84's
scene motion for quicker replies. On the same requests no release since
alpha.77 was measurably slower, but in roleplay the scene guidance makes more
replies change motion, and those take longer. In the same Terra scenes, off was
about 0.7 s quicker on average (3.55 s against 4.21 s), and scene coherence
fell from 4.10 to 2.87 of 5. See [ADR 0068](docs/decisions/0068-quicker-replies-without-scene-motion.md)
and the [latency review](docs/reply-latency-review-2026-11-10.md).

MagicHandy now drives Autoblow's Autoblow Ultra and VacuGlide through
Autoblow's cloud, the only path the devices offer. Each has its own device
token.

- **The Ultra** plays positions: one go-to per stroke leg, timed for the
  cloud's round trip, with the stroke window applied host-side.
- **The VacuGlide** plays a tempo through the engine's tempo channel
  ([ADR 0071](docs/decisions/0071-vacuglide-native-tempo.md)).
  - When it is the only stroker, chat, Autopilot and six routines choose its
    tempo, across the person's Tempo range.
  - Beside a Handy or an Ultra, it follows their pace.
  - Its stroke length and tightness come from the air in its sleeve. The person
    sets them with Stroke steps; chat and Autopilot may step them only when
    allowed.
- **Stop.** The Ultra's pause button and the VacuGlide's mode button stop
  everything. Stop crosses Autoblow's cloud, which the owner accepted as
  intended (R41).

Both are tested in simulation only, and hardware acceptance is open. See
[ADR 0069](docs/decisions/0069-autoblow-cloud-devices.md) and the
[review](docs/autoblow-devices-review-2026-11-11.md).

Advanced chat now keeps a roleplay's reply and motion in step. Reactions such
as an invitation, asking for more, getting close or winding down are motion
feedback, any change a reply describes is made in the same turn, and finishing
eases the motion off. On all 24 voice and style presets and six roleplay
types, without explicit motion requests, GPT-6.1 Terra's scene coherence rose
from 2.83 to about 4 of 5 and DeepSeek V4.1 Flash's from 3.03 to 3.97. Both now
start on an invitation and ease off at the end. Cold, specific requests are
unchanged within run-to-run variation. Reaction styles still never mention
motion. Release review also adds a bare Advanced live Stop action through the
shared engine, corrects evaluation failure reporting, and verifies post-Stop
reactions versus fresh invitations. Simple/Intermediate and autonomous
contracts retain their behavior. See [ADR 0067](docs/decisions/0067-advanced-chat-keeps-scene-reply-and-motion-in-step.md)
and the [review](docs/roleplay-flow-review-2026-11-09.md).

Hosted Layered Autopilot now sees the scores it played just before the current
one, as observations without recall, and keeps moving toward a destination the
person named. Hosted chat acts now on the immediate part of a request that
also names a later cue, and counts an ordered progression step by step. In
replays of an alpha.82 session, GPT-6.1 Terra built the requested pace in 8 of
8 chat turns instead of 4, stopped alternating two templates when asked to
invent, and counted a widening progression in 5 of 5. Seventeen default hosted
suites went from 230 to 235 of 265 checks. Timing and local prompts are
unchanged. See [ADR 0066](docs/decisions/0066-hosted-planning-direction-and-recent-scores.md)
and the [review](docs/autopilot-followthrough-review-2026-11-08.md).

A fourth capability level, Advanced (no reasoning), gives capable models
answering without reasoning a private planning note before chat edits. It
raised DeepSeek V4.1 Flash with reasoning Off from 80-82% to 89% of the hosted
suites, against GPT 6.1 Terra's 94-95%, with replies in about 0.9 s instead of
about 5 s. Full parity is not claimed.

- **Output limits.** Connection requests now apply their level's output floor.
- **Reasoning reserve.** OpenRouter's reserve follows the reasoning effort.
- **Routing.** New OpenRouter connections ask for the fastest hosts.

See [ADR 0065](docs/decisions/0065-advanced-no-reasoning-and-openrouter-limits.md)
and the [parity review](docs/openrouter-deepseek-parity-review-2026-10-29.md).

Broad strokes gain additional speed above 75%: the turn envelope widens above
that knee and velocity-limited cruise strokes may shorten their ramps, so 100%
reaches 86.6% effective for full strokes instead of stopping near 79%. The
whole-path review preserves sparse output at ordinary speeds and retains older
filters only where their removal regressed patterning/fidelity. Very short
strokes still meet timing limits. The first Original Handy Cloud comparison
accepted the faster full, short and compound patterns at 100%; intermediate
speeds and live transitions still need physical coverage. See the
[hardware report](docs/top-speed-cloud-audition-2026-10-29.md).
See [ADR 0064](docs/decisions/0064-top-speed-reversals.md) and the
[comparison evidence](docs/motion-path-review-2026-10-29.md).

The chat model sets the vibrator's level under a saved user Max: Simple
(Layered) and Intermediate through one `vibration_level`, Advanced through its
envelope in % of Max. Stop pauses the vibrator until a fresh manual motion request,
Resume now or reselection; autonomous decisions cannot lift it. See
[ADR 0061](docs/decisions/0061-model-controlled-vibration-level.md) for
authority, UI behavior, model evidence and limitations.

Following speed reads each stroke and spans the saved Handy speed band on one
scale shared by the vibrator and the Coyote. Models are told a playing
Coyote's facts without gaining a control, and the Coyote reports why it is
silent. See [ADR 0063](docs/decisions/0063-perceptible-following-and-coyote-facts.md)
and the [review](docs/follow-speed-coyote-review-2026-10-29.md).

The [response-boundary review](docs/vibrator-level-review-2026-10-28.md#response-boundary-follow-up)
accepts equivalent compound edit grouping, geometry-compatible control echoes
and null vibration no-ops. Model prompts/schemas and output authority stay
unchanged; conflicting edits still fail through the shared validator.

## Core Direction

The October 28 [installed-session repair](docs/layered-session-repair-review-2026-10-28.md)
removes implicit Creative v2 rests and Edge's inherited turn-softness cap, fixes
phrase recall and ambiguous validation feedback, and adds bounded regional
cycles plus direction-specific pace to Layered. All content uses the shared
compiler and Stop path. Model capability exposure is based on separate tier
trials; physical validation remains separate from compiled/transport evidence.

The October 26 [Layered review follow-up](docs/layered-review-followup-2026-10-26.md)
separates planned pace from physical limiting, preserves feasible slow legs
beside fast strokes, bounds gentle joins relative to the two plans, and lets
completed buffered transitions splice again without losing playback history.
Comparisons retain the rejected stricter envelope. Simulated Stop/timing tests
and rendered matrices pass; new transition feel awaits physical comparison.

The October 26 [Layered speed integration](docs/alpha75-release-review-2026-10-26.md)
adopts the physically accepted Creative-envelope/cruise candidate in the shared
compiler. Exact kinematic fitting replaces a duplicated conservative clock;
large pace edits can join inside the same next stroke without dropping a turn.
Softness, authored pace variation, device velocity limits and sparse Cloud
sampling remain intact. The UI exposes effective/requested pace as a command
estimate. Physical feedback covers Original Handy Cloud full, short and counted
patterns; the installed-versus-controlled-run discrepancy remains unresolved.

The October 26 [Autopilot follow-up](docs/autopilot-admission-review-2026-10-26.md)
removes the typed-message gate from generated planning context while retaining
whole-request budgeting. Repeated planning failures are visible separately
from intentional holds, and spoken check-ins carry their generating model's
identity. Live hosted replays cover autonomous variation, counted motifs and
explicit holds through the existing compiler; no motion rules are added.

The October 26 [voice reliability review](docs/voice-reliability-review-2026-10-26.md)
adds supervisor-owned model loading, stale-result fencing, managed speech
failure recovery, bounded browser read retries and private voice timing
diagnostics. Claude's Graphite Voice settings redesign distinguishes startup,
readiness and failure. Controlled CUDA/CPU pressure, real synthesis/transcription
and an old/new llama.cpp comparison inform the changes; a poisoned CUDA process
requires explicit replacement, while the existing short warm-up is retained.

The [Edge holding control](docs/edge-hold-review-2026-10-23.md) uses a backend
semantic override and the existing mode scheduler. Button activation performs
no inference; Autopilot may subsequently choose a bounded duration and return.
Stop, plan-ID guards, current limits and one shared motion stream remain
authoritative. The review includes real ChatGPT/local wording trials and inert
motion comparisons; hardware confirmation remains outstanding.

The October 23 [installed-session smoothness review](docs/motion-smoothness-review-2026-10-23.md)
adds bounded, single-stroke joins for changed Layered phrase layouts and
application-owned explanations for interrupted chat. Cancellation causes survive
in diagnostics; Stop, model parsing and local prompts retain their boundaries.
Real GPT comparisons show Creative v2 cannot replace Layered for exact counted
or regional-timing requests. A broader Advanced planner remains an evaluated
design direction, not another execution path or an enabled mode.

The October 23 hosted response follow-up adds one bounded correction request
for rejected interactive hosted JSON, with exact validator feedback and the
unchanged original contract. It defaults on for external chat; when disabled,
the latest error offers a single-use Repair response action. Canonical
session/control/Stop/target guards reject stale corrections, and the existing
diagnostic log retains rejected and repaired outputs. Autopilot policies remain
unchanged. A separate
interactive lifecycle clarification treats a fresh motion request as permission
to start stopped motion when LLM motion is enabled; hosted legacy starts use
model intent plus backend state/ownership checks, without word-based start
filters. Paused/off/script-owned motion and Stop cancellation remain strict. See
[ADR 0053](docs/decisions/0053-hosted-chat-response-repair.md) and the
[evaluation](docs/hosted-response-repair-review-2026-10-23.md).

The tested local adaptation extends the existing one-correction local policy
to interactive Layered and Creative v2. It regenerates from the original
request/contract plus validator feedback, without replaying the invalid draft
that anchored Gemma to its mistake. Normal successful replies still use one
call; an over-budget correction makes no extra call. Local paused Creative uses
a reply-only schema, and local Pattern chat uses state-specific action branches.
Broader prompt and start-authorization changes were rejected after live tests
introduced false starts or lost correct motion choices. Local planning prompts,
start filters and the shared motion implementation remain intact.

The October 23 [Layered range review](docs/layered-range-review-2026-10-23.md)
adds hosted counted phrases to the shared Layered fitter, model-chosen regional
widths, compiled turn coverage and bounded phrase handoffs. Ordinary local
contracts and field timing remain intact. See [ADR 0052](docs/decisions/0052-counted-layered-phrases.md).
The candidate remains under review; physical Cloud acceptance is outstanding.

The alpha.66 release integrates PR #329's responsive cloud authentication and
Windows credential protection with PR #332's local startup recovery. Startup
history is part of the standard diagnostic report. Explicit fixed ports and
hosted policies remain strict; system network services are never reset.
It requires Go 1.26.10 to fix GO-2026-6809. Alpha.65's binary scan blocked
publication; its tag is retained without public artifacts. See
[the security release review](docs/alpha66-release-review-2026-10-20.md) and
[the feature review](docs/alpha65-release-review-2026-10-20.md).

The October 20 startup recovery pass adds bounded local port fallback, a
profile lock and verified existing-instance discovery before datastore/worker
startup, actual-URL source launcher readiness, and retained startup diagnostics.
Explicit fixed addresses and hosted network deployments remain strict. HNS and
system port reservations are untouched. See
[ADR 0051](docs/decisions/0051-local-startup-recovery.md).

The October 18 Layered fix gives hosted models exclusive set/adjust controls,
named-versus-manual composition and per-axis edit/removal operations. Chat,
Autopilot and hosted second opinions translate these into the existing atomic
validator. Hosted continuous Autopilot resolves active human constraints before
choosing variation; no language classifier or inferred motion lock is added.
Local contracts and the motion engine are unchanged. The
[review](docs/hosted-layered-operations-review-2026-10-18.md) records the final
44/44 live ChatGPT checks, failed intermediate proposals, visual review and
the limits of that evaluation.

The October 18 [cloud authentication follow-up](docs/cloud-auth-hardening-review-2026-10-18.md)
addresses stalled status during OAuth I/O and Windows credential encryption.
Network operations release local state locks; account revisions reject stale
refresh results while per-registration locks preserve cross-process rotation.
Windows DPAPI migrates legacy credentials and explicit Settings/setup recovery
handles unreadable stores. Other platforms retain owner-only files. No new
dependency, local prompt, model request or motion path is introduced; ADR 0039
remains proposed pending independent review.

The alpha.63 release integrates PR #326's external Autopilot auto timing and
prepared decisions. The packaging amendment admits only that exact alpha
version, preserves all release gates and carries forward the device limitations
from alpha.62. See [the release review](docs/alpha63-release-review-2026-10-16.md).

The [alpha.62 release candidate](docs/alpha62-release-review-2026-10-15.md)
combines the reviewed device, UI, motion and dependency branches. The final
Intiface full-sweep and Creative v2 hardware comparisons were accepted.
Manual test choices now use current continuous patterns and saved speed limits.
The upstream Stop limitation stays open and visible under ADR 0049; release
quality, packaging and publication verification remain mandatory.

The October 15 [release motion review](docs/release-motion-review-2026-10-15.md)
fixes floating-point endpoint rejection, adds explicit Layered full-slider and
full-band edits, and aligns live examples with decoder order and Autopilot hold
state. Local/hosted production fixtures and minimum-context checks cover the
changes. Matched 20%/35% hardware runs now confirm that Intiface is less smooth
than Cloud despite equivalent planned travel. The source audit also found that
the installed Intiface release's linear Stop path can acknowledge without a
hardware write or queue barrier. Release acceptance remains open for downstream
timing and physical Stop; the speculative sampler change is parked.

The October 11 [diagnostic download review](docs/diagnostic-report-review-2026-10-11.md)
replaces the trace-export card with one backend-built report and a compact
inclusion menu. History, failed output and personalization are explicit choices;
the archive boundary redacts credentials and enforces bounded, administrator-only
export. See [ADR 0043](docs/decisions/0043-selectable-diagnostic-reports.md).

The October 11 [Creative v2 speed review](docs/creative-v2-speed-review-2026-10-11.md)
corrects premature speed saturation with bounded whole-phrase cruise fitting
and fixes high-speed wire rounding at unsent batch boundaries. Existing device
velocity, acceleration, jerk, reversal and wire-fidelity limits remain in force.
Cloud timestamps already preserved the planned timing. Regression, visual and
simulated-latency tests pass; matched physical feel remains an R1 acceptance item.

The October 11 [long-context review](docs/long-context-review-2026-10-11.md)
adds per-provider Recent/Long/Extended conversation windows for chat and
conversation-aware Autopilot. Storage, bounded database reads, composition and
provider admission now agree. Local prompt limits and motion authority are
unchanged. See [ADR 0042](docs/decisions/0042-provider-conversation-windows.md).

The October 11 [user-report follow-up](docs/user-report-review-2026-10-11.md)
aligns live prompt examples with explicit action admission, adds bounded private
failure evidence and a production-context preview, and clarifies prompt editing
versus assignment. Independent speech can choose a quiet check-in itself; no
wording filter is used. Gemma repetition improves in the measured fixture;
Vanessa and the unavailable reporter-specific Qwen configuration remain qualified
limitations. See [ADR 0041](docs/decisions/0041-inspectable-chat-failures-and-model-chosen-checkins.md).

The October 11 [asynchronous motion review](docs/motion-second-opinion-review-2026-10-11.md)
adds an optional second opinion for local Chat and Autopilot. Local choices apply
immediately; a named hosted model may correct a confident material mismatch while
the exact intent and plan remain current. Alpha.61 integrates this review work.
See [ADR 0040](docs/decisions/0040-asynchronous-motion-second-opinion.md).

The October 8 hosted-model review adds named ChatGPT/API connections alongside
the existing local models, with independent Chat and Autopilot assignments and
explicit conversation or technical context sharing. Easy setup keeps advanced
providers behind API / Cloud and asks about combining models separately.
Hosted failures hold without local fallback; accepted targets use the existing
shared engine. The implementation is on the review branch, with the final
independent implementation pass still pending Claude's session-limit reset.
See [ADR 0039](docs/decisions/0039-hosted-model-connections.md) and the
[test and review evidence](docs/cloud-model-review-2026-10-08.md).

The [latency and motion follow-up](docs/cloud-motion-latency-review-2026-10-08.md)
keeps existing modes after comparing steering, adaptive streaming, numeric
stroke vocabularies and phrase composition. Creative v2 gets explicit reach
guidance, first for hosted models and since October 9 for local models too,
which it raised from 18/24 to 24/24 on the same steering fixture
([evidence](docs/creative-v2-shared-reach-guide-2026-10-09.md)), except an
external llama.cpp server, which may drop the response schema. GPT-6 Sol / Low is
the measured setup recommendation. Account-supported reasoning and timed
readiness appear in setup/settings. Strict hosted action schemas now work in
the real production chat path, and lazy credential initialization removes the
observed local-only Windows memory overhead. New modes remain experimental
where compiled geometry failed intent checks.

The [October 9 provider settings review](docs/provider-settings-review-2026-10-09.md)
gives OpenRouter, ChatGPT, OpenAI API and compatible endpoints their own Chat
model selections and editors. Saved routing now comes from the backend role
resolver. Separate hosted Autopilot defaults to technical context; incomplete
assigned connections cannot be saved, and missing IDs cannot fall back locally.
Opus 5.5 completed a source consultation for this module. Controlled live
ChatGPT/Gemma language checks and deterministic routing/refusal tests passed;
explicit roleplay support and live OpenRouter acceptance remain unestablished.
The same-day follow-up adds a default-off toggle to retry an explicit hosted
chat refusal once with the saved local model. It uses the ordinary local prompt,
existing local request lane and shared motion guards, reports the retry, and
does not affect Autopilot. A simulated hosted refusal followed by real Gemma
generation passed, as did cancellation tests for both stages and their boundary.
Hosted setup now follows the primary connection with an explicit optional local
backup step in both Easy and Custom flows. The existing install plan can add a
managed backup without replacing hosted Chat; an existing Ollama or llama.cpp
server can also be used. Finish checks a real local response, with Stop and
controller takeover cancellation. Local-only setup and inference stay unchanged.

The October 9 follow-ups route technical-context Autopilot in Creative v2 and
Layered through the shared continuous planner, shown motion state only, so it can
develop pace and outer reach within saved limits instead of holding every
session at its starting pace; a pace set through chat is kept while it is recent
([review](docs/technical-autopilot-review-2026-10-09.md)). Compatible endpoints
on this computer with nothing declared, such as LM Studio or an MLX server, get
the standard `json_schema` form and the app's sampling, so local models are
constrained to the contract.

The September 25 [motion naturalness review](docs/motion-naturalness-review-2026-09-24.md)
removes Autopilot's word-based continuation limits. Creative v2 and Layered
Autopilot judge the latest human lines, and live chat declares a standing wish
to keep the motion unchanged. Unrequested accents fade. Creative v2 strokes
gain seeded breathing, flurries, rare rests and varied landings. Layered scores
compile from turning-point legs. Pace follows the person across the saved
range: continuous planning sees how long ago each line was said, drops to near
the minimum to draw a session out and rebuilds later, and live chat can bring
back an earlier score. The motion path, saved limits and Stop are unchanged.
See [ADR 0031](docs/decisions/0031-model-judged-autopilot-continuity.md).

The September 20 [guided HTTPS setup](docs/decisions/0030-guided-https-certificates.md)
integrates Local only, LAN + local, and Public into the initial Access decision.
Initial setup and Access settings share address selection, exact port/firewall
instructions, explicit CA consent, automatic public IP/domain certificates and
renewal, and local CA creation with a public trust download. Changes remain
password-confirmed and restart-bound. Public discovery is bounded and opt-in;
the app never automatically changes a router, firewall, or client trust store.

The September 19 control-permission follow-up adds an explicit **Permanent**
choice for existing operator accounts. Schema 26 preserves timed grants and
represents new permanent grants with a null expiry. Replacement and revocation
still rotate grant authority, and login/session/heartbeat lifetimes still fence
control. Permission records and access history clearly distinguish permanence;
the default duration remains one hour.

The September 19 [informational-notice system](docs/informational-notices.md)
adds one shared catalog and SQLite preference domain for account and browser
dismissals. Users choose a temporary dismissal or a saved choice and can restore
notices from Access. Explanations use neutral outlines without left accent lines;
operational alerts and the permanent Stop remain independent. Schema 25 keeps
preferences in the existing app database with bounded anonymous storage.

The September 19 [settings review](docs/settings-review-2026-09-19.md) combines
Conversation, Model and Prompts & memory under Chat. Access and Chat share the
responsive secondary navigation; the remaining five settings pages retain a
single level. Legacy bookmarks, the common draft and backend permission checks
are preserved. Shared flat sections and compact actions reduce visual weight;
General's theme chooser opens on demand. No dependency or periodic work is added.

The September 19 [Access settings navigation](docs/ui-design.md) groups personal
Profile/Security/Sessions and administrator Accounts/Remote access/History into
bookmarkable pages. Only visible panels load; grants and account creation open
on demand. Directory/permission reads are bounded and canceled on exit, and
security drafts cannot cross views or logins. The referenced account/session
management patterns improve navigation without changing backend authority.
Desktop navigation and account/session rows use explicit dividers and compact
actions. Narrow layouts use two single-line scrolling navigation levels with
neutral selection, overflow controls and automatic visibility of the selected
route. These share one navigation component and add no dependency or data poll.

The September 13 [saved account recovery checkpoint](docs/lan-wan-account-recovery.md)
adds private offline codes and atomic password/session retirement. Login and
queued password mutations recheck credentials inside their write transaction.
Recovery closes active streams and retires control through shared Stop without
automatically signing in or restarting motion. Enrollment, stronger WAN access
policy, lost-all-credentials recovery and full network/device acceptance remain.

The September 13 [LAN/WAN request-pressure work](docs/lan-wan-request-pressure.md)
reserves controller/gateway capacity before session lookup, bounds overlapping
HTTP Stop waiters and media/content writes, and preserves login cookies during
temporary storage failure. Regression tests cover unfinished uploads, stalled
HTTP/1 and HTTP/2 receivers, delayed Stop and 20 concurrent spectators. Full
network/device acceptance remains open.

The September 13 [LAN/WAN audit history](docs/lan-wan-audit-history.md) adds
transactional access-change records, bounded runtime history and an
administrator page/download. Stop remains independent of audit storage, and
stopped-run trace persistence no longer delays its response. Full network and
physical-device acceptance remains open.

The September 13 [LAN/WAN observer response contract](docs/lan-wan-observer-privacy.md)
keeps host configuration/diagnostics out of shared responses while retaining
granted semantic playback and chat. Login changes retire browser snapshots,
drafts, notifications and queued quick edits. The full network implementation
and acceptance scope remains in the [21-item checklist](docs/lan-wan-control-checklist.md).

The September 6 funscript-filter review applies the continuous LLM motion
lessons to media: conservative chatter removal, opt-in local C2 interpolation
inside the shared curve, and backend measurements of actual filter effects.
Source timing, independent controls, dense-script bounds and Stop/restart
ownership remain explicit. See [ADR 0027](docs/decisions/0027-media-filter-interpolation.md)
and the [evaluation](docs/funscript-filter-review-2026-09-06.md).

The September 6 continuous-chat review replaces word-based request permissions
in Creative v2 and Layered with a model-declared action and a backend-state
output grammar. A no-change action permits no edits; paused state, saved limits
and the shared Stop path remain enforced independently of wording. The live
matrix includes Gemma 12B, the newly installed E4B Heretic, and Granite 3B,
including accepted interpretation errors. See
[ADR 0025](docs/decisions/0025-continuous-chat-intent.md) and the
[evaluation](docs/continuous-request-review-2026-09-06.md).

The September 5 Creative v2 flow refactor replaces local/full blocks with
correlated reach and timing, shared reversal acceleration and nearby-stroke
handoffs. It remains semantic content inside the single shared engine. See
[the evaluation](docs/creative-v2-flow-review-2026-09-05.md).
The follow-up removes the default tip anchor and specific example recipes.
Independent focus roaming moves both endpoints without a prescribed region
sequence; explicit saved anchors remain valid. See
[the roaming review](docs/creative-v2-roaming-review-2026-09-05.md).

MagicHandy is a Go-first ground-up rewrite of StrokeGPT-ReVibed.

The rewrite is justified by maintainability, cleaner architecture, future binary releases, lower non-ML baseline overhead, simpler long-running concurrency, and fewer Python environment failures in the core install path. Go alone will not fix Handy cloud latency, local LLM memory, CUDA memory, or all motion smoothness bugs. Motion quality must come from a better motion model, transport scheduler, retargeting algorithm, diagnostics, and real-device validation.

The measured evidence still supports the rewrite's lower core overhead: the
StrokeGPT-ReVibed Python core idles at ~525 MB with no model loaded, while the
MagicHandy Go core idled at ~9 MB before SQLite and ~54 MB after the pure-Go
SQLite datastore landed (see `docs/perf-baseline.md`). The SQLite result is a
Phase 11B waiver against the original <40 MB idle budget, not a budget change.

Voice remains optional. Parakeet ASR and ElevenLabs cloud TTS use bundled Go
adapters; local cloning uses a generic OpenAI-compatible Go adapter with
explicitly installed Faster Qwen3-TTS or Chatterbox server modules. Their
Python/PyTorch environments stay outside the pure-Go core and are not part of
the normal install path. See ADRs 0003, 0007, and 0012.

Local LLM support is quality-first. The primary MagicHandy LLM path is a managed llama.cpp runtime for Windows/NVIDIA systems, using curated GGUF models and explicit model management. Ollama remains supported as the secondary pathway. See `docs/decisions/0005-local-llm-runtime.md` and `docs/model-management.md`.

## Status

### 2026-10-24 Hidden desktop acts for its phone

A hidden desktop slept even while its phone kept the session alive: it closed
the stream that carries phone commands, went read-only (pausing a paired video
and its motion), cancelled chat replies and had no command tickets. Now the
phone's renewals issue the tickets, and a hidden tab that holds control keeps
observing without renewing; while its phone holds the session it stays awake
and carries out video and chat, and the phone says the desktop is in the
background. See [ADR 0056](docs/decisions/0056-hidden-desktop-acts-for-its-phone.md)
and [the review](docs/hidden-desktop-remote-review-2026-10-24.md).

### 2026-10-24 Phone remote keepalive and Edge

The remote lost its desktop the moment the desktop tab was hidden, and a
protected session then stopped as abandoned after its 15-second lease. The
phone remote now renews its desktop's lease while its page is in front, sees
the session after the hidden desktop withdraws presence, and offers Edge and
Return beside Stop through admitted server routes. See [ADR 0055](docs/decisions/0055-phone-remote-keepalive-and-edge.md)
and [the review](docs/remote-keepalive-edge-review-2026-10-24.md).

### 2026-10-22 Layered steady motion and pace handoffs

Layered compiles actual combined-field extrema and keeps its place in the
phrase across edits. Identical-destination pace changes use a bounded monotone
splice when feasible. Buffered quantization aligns crossings without artificial
append-boundary pins, and normal fitting resumes at the actual end of a blend.
All changes stay within the shared engine and existing motion envelope.
Claude Opus 5.5 Max consultation, full-loop/profile measurements, live GPT chat,
rendered comparisons and remaining physical-validation limits are recorded in
[the review](docs/layered-smoothness-review-2026-10-22.md).

### 2026-10-22 Hosted pace descriptions and compound timing

Hosted continuous prompts distinguish a low saved ceiling from a fast pace.
Layered gains an explicit pace-follow operation and optional rate floor/exact
envelope inversion in the existing Flow compiler, allowing stronger, correctly
aligned tempo contrast without another motion loop or fixed speed targets.
Local contracts and historical scores retain their behavior. Real ChatGPT,
fake-transport application flow, continuation and visual checks are recorded in
[the evaluation](docs/hosted-pace-review-2026-10-22.md).

### 2026-10-22 WAN session continuity and configurable idle sign-out

Review of the installed alpha.67 session separates login idle expiry, controller
heartbeat loss, upstream model wait, and Cloud startup preparation. Login idle
expiry now defaults to eight hours with an administrator selector including Off;
absolute expiry and lost-controller Stop remain independent. Active controllers
retry heartbeat failures on the regular two-second cadence, and pending protected
chat no longer aborts merely because an independent status observation is late.
See [the review and validation](docs/wan-session-review-2026-10-22.md) and
[ADR 0029](docs/decisions/0029-session-bound-network-control.md).

### 2026-10-16 Auto timing and prepared decisions for external planners

Creative v2 and Layered Autopilot ignored the planner's timing: every stretch
was a uniform draw from the Motion change rate window. An Auto timing switch,
off by default and honored only for a hosted planning route, lets the model
return `next_check_seconds` (8–300), which the scheduler varies by ±12% and
bounds. The prompt offers the change-rate window as the reference for an
ordinary stretch; GPT-6 Sol then varied 29–47 seconds in open sessions and held
180–300 seconds when asked to keep the motion, while local Gemma 12B settled on
one value, so local planning stays sampled. Prepared decisions, on by default
for any external planner, plan each decision as its stretch begins with facts
projected to its end, so call latency no longer delays the change; chat
discards them. See [ADR 0050](docs/decisions/0050-hosted-autopilot-auto-timing.md)
and [the review](docs/autopilot-auto-timing-review-2026-10-16.md).

### 2026-10-09 Creative v2 edits written without the response schema

External OpenAI-compatible servers dropped the response schema that the
llama.cpp provider sent in llama-server's own extension form, and the
unconstrained model combined controls in one edit item, which the parser
rejected. The provider now sends the standard `json_schema` form, which
llama-server constrains identically, and the Creative v2 parser accepts the two
shapes with one reading (several controls in one item, or an object of
controls). Every other validation, the single generation and the absence of
repair or fallback are unchanged. See
[the investigation](docs/creative-v2-unconstrained-edits-review-2026-10-09.md).

### 2026-10-09 Creative v2 reach guide

The Creative v2 contract and its Lab prompt open with a short guide to resolve
the requested reach before texture: a request that confines all motion to a
region needs the outer range to bound it, since focus alone leaves broad strokes
enabled. Local Gemma 12B passed the eight-turn steering fixture 24/24 with it
and 18/24 without, and the Creative v2 live request suite was not worse. See
[the review](docs/creative-v2-reach-guide-review-2026-10-09.md).

An external llama.cpp server may ignore the response schema. Without it, the
guide made Gemma 12B write malformed replies (31/42 against 40/42 unconstrained),
so an external server keeps the earlier contract; Ollama and the managed runtime
enforce the schema and keep the guide. Requests with reasoning off also send
`reasoning_effort: "none"`, which Ollama's OpenAI-compatible endpoint needs to
stop a thinking model from spending its output budget (11/28 valid before,
28/28 after).

### 2026-10-03 Creative v2 response rejection investigation

A reported greeting failure led to field-specific Creative v2 validation
errors and a non-empty reply requirement in its guided output schema. Invalid
transactions remain rejected before motion or assistant-history persistence,
with one generation and no inferred fallback. Repeated greetings succeed on
both local review models; the reporting user's prompt/status and raw output
are still needed to identify their cause. See
[the investigation](docs/creative-v2-rejection-review-2026-10-03.md).

### 2026-09-27 video curation, chat beside the video and phone remote

Catalog videos carry a title, rating, notes and tags (schema v28), edited per
video or in bulk and filtered in the grid. The player page opens the active
conversation beside the picture. A phone remote at `#/remote` asks the desktop
tab that holds control to drive its video or send to its chat; the desktop runs
each command through its own player and composer, so no motion path is added.
The player was first split into session, element and control owners. The
watch page puts the picture first, as livestream sites do, and a Script, Chat
or Off switch decides what moves the device while a video plays. See
[ADR 0032](docs/decisions/0032-video-curation-and-remote.md).

### 2026-09-26 LLM Lab stroke vocabularies

Three LLM Lab modes test possible replacements for Layered: Stroke ends,
Groove and accents, and Plain words. They edit one Lab-only stroke score whose
turns are absolute slider positions, compiled through the Creative v2 joint
leg fit and the shared engine. The Lab page selects modes with buttons, starts
tests from immediate Live motion and Autopilot switches, offers one-tap quick
requests, and compares one message across the five main modes without
recording or playing. In a Gemma 12B depth suite, Plain words met the
requested depth in 27 of 27 turns. Main chat is unchanged. See
[the review](docs/lab-stroke-modes-review-2026-09-26.md).

### 2026-09-19 motion transport quality corrections

The shared sampler now preserves representable reversals under immediate
transport timing limits, with a 50 ms minimum Intiface command budget. Buffered
continuous sampling reduces rounding-related velocity jumps while preserving
append boundaries and enforcing the rounded velocity ceiling. Browser Bluetooth
uses full bridge latency, explicit prebuffer/starvation policy and passive HSP
feedback tied to the current gateway, stream and command. Stop remains independent
of feedback. The 204-case comparison improves 137 maximum wire-velocity jumps,
leaves 67 unchanged and increases none; physical acceptance remains open. See
the [implementation and visual review](docs/motion-transport-review-2026-09-19.md).

### 2026-09-06 video playback and live seeking review

Paired playback now fences pending seeks against Stop/controller loss, ignores
obsolete heartbeat results, retains Stop barriers across replacement seeks and
buffering, and keeps live sessions intact when metadata changes. Timeline keys
coalesce into one gesture; decoder `seeked` can immediately admit a ready arm.
Shared smoothing uses incremental reversal indexes with identical point
selection, replacing quadratic rescanning. Canonical media normalization avoids
duplicate copies while retaining validation. The 100,000-action chatter fixture
falls from 9.99 s to about 14 ms; full Go/race/frontend gates pass. See the
[review and limits](docs/video-playback-review-2026-09-06.md).

### 2026-09-06 datastore admission and observation efficiency

Audit follow-ups 3–5 are implemented: cancellable admission to the one SQLite
writer, request-context reads for conversation state and prompt preparation,
separate live-motion React subscriptions, and compact model-manager status
queries. A second bug pass fixes shutdown during pre-registration chat reads
and preserves model-inventory cancellation errors. Existing mode/Stop, browser
lifecycle, persistence and import-boundary tests accompany the combined work.
See the [review and measurements](docs/data-observation-review-2026-09-06.md).

### 2026-09-06 chat application and mode state boundaries

The first two audit follow-ups now have focused implementations. Conversation
session policy, turn admission/cancellation and status/history use cases live in
`internal/chatapp` behind a persistence port (see
[ADR 0026](docs/decisions/0026-conversation-application-boundary.md)). The mode
manager names lifecycle, control, chat, schedule, history and event state owners,
and separates pure scheduling decisions from transitions. Chat activity IDs fix
late completion of an old request releasing Autopilot during its replacement.
The [implementation review](docs/chat-mode-boundaries-2026-09-06.md) records
tests, simulator/LLM acceptance, measurements and remaining extraction scope.

### 2026-09-06 architecture and lifecycle audit

The cross-domain review fixes canceled mode startup and LLM admission,
subscription-scoped browser refresh/SSE handling, and unnecessary full memory
reads in status polling. Mode initialization is separated from admission.
Negative regressions document the previously passing suite's gaps; the
[audit](docs/architecture-review-2026-09-06.md) records coverage, measurements,
and prioritized follow-ups for HTTP orchestration, mode state, cancellable
datastore admission, and narrower browser subscriptions. The shared engine,
transport boundaries, and mandatory gates remain intact.

### 2026-09-05 Autopilot mode-switch crash correction

Active continuous scores retain their own schema while the selected control
mode changes. This prevents a Layered-to-Creative-v2 prompt panic without
altering motion compilation or Stop. API regressions and a live llama.cpp
switching run cover both directions. See the
[incident review](docs/autopilot-mode-switch-crash-2026-09-05.md).

### 2026-09-05 llama.cpp session and Autopilot follow-up

Continuous-mode history and final guards now match their edit formats.
Bounded history retains up to 64 messages / 24,000 bytes. Autopilot distinguishes
exploration without human motion directions from continuation of a requested
character, forwards session/sampling context and grounds speech in the active
mode. Full-build simulator harnesses cover conversation, controls, direct
vocabulary, autonomous output and shared-engine atlases. See the
[llama.cpp review](docs/llama-autopilot-review-2026-09-05.md) for evidence,
remaining model errors and update preparation.

### 2026-09-05 Creative v2 native stroke generation

Creative v2 adds native asymmetric sweeps, localized strokes mixed with broad
travel, shrinking rebounds and a late velocity crest to main chat and LLM Lab.
It compiles semantic controls through the shared engine. The model edits
independent parameter groups, with fresh realizations and character-preserving
Autopilot; it does not author a preset playback sequence. Original Creative
also refreshes intentionally authored texture realizations. All six prompt
iterations were compared on Gemma and Granite. Repeated Granite production
omissions remain visible and explicit focus mismatches are rejected. See
[ADR 0024](docs/decisions/0024-native-creative-strokes.md) and
[the review](docs/creative-v2-motion-review-2026-09-05.md). Physical feel remains
subject to user testing; no release or merge is authorized.

### 2026-09-04 additional Lab experiments

Correlated drift, symmetric turn softness and cadence hold are optional
continuous-score axes, with a five-round guided comparison and shared-engine
atlas roster. LLM Lab adds relative numeric edits and per-axis layer
upserts/removal. Exact-score live checks retain incorrect selections and a
separate continuation scenario; the 3B model improves but remains unreliable,
and both models missed one multi-control continuation. Production recipe
defaults are unchanged. See [the experiment review](docs/motion-ideas-review-2026-09-04.md)
for research, rejected ideas, motion tradeoffs and current evidence.

### 2026-09-04 natural motion review

The active public library now uses ten continuous recipes; the 81 prior
built-ins are deprecated for model selection and hidden by default, with manual
compatibility and saved preferences preserved. Default semantic motion and
fallback pools use the new catalog. Its geometry and pace compile independently
of Creative/PCHIP authoring. LLM Lab also compares three recipe naming contracts.
Every evaluated output is rendered through the shared engine for visual review.
See [the library review](docs/motion-library-review-2026-09-04.md),
[the visual process](docs/motion-visual-review.md), and ADR 0020.

The optional Labs sidebar workspace has LLM Lab, Motion Lab, Guided tests and
Observations tabs; the former Settings bookmarks redirect to these pages.
Chat is the primary LLM interface, with a persistent composer and secondary
experiment setup. Observations save locally with exact source context and are
only sent to an LLM through an explicit editable chat draft. See
[the workspace guide](docs/labs-workspace.md).

Guided tests adds persisted, bounded sequences with frozen engine previews and
LLM trials, per-round ratings, comments, skips and a completion summary.
Motion and reply shortcuts create method comparisons or before/after tests;
the API also accepts authored sequences. Progress is backend-authoritative,
duplicate saves are rejected, and no round starts motion automatically.
Feedback remains local review evidence with explicit export and database path.

Motion Lab now compares Creative, anchored range
and an independent continuous carrier with spectral modulation and blended
sections. It retains the shared engine, sampler and Stop path. A separate LLM
Lab tests editable prompts, simple controls, sequences and modulation layers
with preview-only replies and explicit auditions. Every release includes Labs,
enabled through Settings > General and disabled by default. The backend gates
lab requests and auditions against the saved setting; disabling cancels lab
work and stops lab motion. The workspace loads on demand from the canonical UI.
See ADR 0021. Production Creative remains available; the shared
quantized sampler preserves easing after duplicate removal. See
[the redesign review](docs/motion-lab-redesign-2026-09-04.md) and ADR 0019 for
conversation/physical evidence, model failures and open physical acceptance.

Updated 2026-08-28. MagicHandy is a source-runnable and packaged Windows alpha,
not a finished application. Phases 0 through 14, 14B, and 14C are merged to
`main`: persisted patterns/programs, Intiface dispatch, the route-independent
connection manager, and the current React shell are implemented. The LLM model
manager (#55) and managed llama.cpp source-build lifecycle (#56) landed ahead
of Phase 16 and anchor its packaging story. The future Windows install binary
remains a thin shell around the app's own first-run setup wizard (decision and
design in `docs/gui-installer.md`). Phase 20 now provides an opt-in authenticated
LAN HTTPS, backend accounts, and the account GUI while preserving loopback HTTP
defaults; automatic certificate trust, linked-account invitations/control
grants, and real mobile acceptance remain open. Of the two often-cited
StrokeGPT-ReVibed parity milestones, LLM-driven
Chat Autopilot now has its initial implementation (conversation-aware LLM
curation over the shared autonomous loop, with a visible deterministic planner
fallback). Interactive chat motion now has live-provider evidence on the
primary managed llama.cpp/Gemma path and the secondary Ollama/Granite path;
long-session Autopilot, cadence, and richer-autonomy acceptance remain open.
The migration importer (Phase 15) is
now **undecided — it may not be built at all** (rationale in
`docs/parity-with-stgpt-rv.md`). The UI/behavior parity baseline is complete;
the largest genuine remaining parity gap is LLM control depth (program
selection and soft anchors; named stroke regions are now shipped), catalogued
in `docs/llm-control-surface.md`.

Recent work (PRs #63-#83) hardens connection and live-limit controls, bounds
LLM output with honest provider-native reasoning control, makes source updates
survive merged/deleted feature upstreams and avoid reopening stale UI, recovers
malformed small-model structured responses, and replaces the Intiface
queue-admission loop with deadline-driven asynchronous-ACK pacing. The latest
optional-voice slice retires NeuTTS after repeated listening failed
release-quality acceptance. One bounded OpenAI-compatible TTS worker now serves
Faster Qwen3-TTS, Chatterbox Turbo, and user-managed compatible endpoints.
Dedicated scripts install pinned local modules only after consent, persist
their settings through the app, and preserve auto-launch choices during
updates. Voice stays optional and disabled by default; local-module quality,
latency, VRAM coexistence, and browser playback remain release acceptance
evidence under R17 rather than inferred completion claims.

In this table, **Complete** means the scoped implementation and automated tests
landed. It does not imply that every real-hardware acceptance check, provider
provisioning path, or release gate has passed. Qualifications are shown in the
status column and in "Known Gaps Carried Forward" below.

| Phase | Scope | Status | PRs |
| --- | --- | --- | --- |
| 0 | Planning specs, ADRs, risk register | Complete | direct commits, #5 (voice ADR 0007) |
| 1 | Scaffold, CI, app shell, perf baseline | Complete | #1 |
| 2 | Settings, app state, migrations | Complete | #2 |
| 3 | Transport interface, fake Handy, traces | Complete | #3 |
| 4 | HSP v4 invariant tests, command shaping | Complete | #4 |
| 5 | Real Handy Cloud REST transport | Complete | #6 |
| 5B | Browser Bluetooth dispatch owner | Complete | #8 |
| 6 | Motion engine MVP | Complete | #7 |
| 7 | Retargeting + real-device validation runner | Complete | #9 |
| 8 | Motion UI and live visualizer | Complete | #10 |
| 9 | Local LLM chat driving motion | Complete | #11, #12 |
| 9B | App-path device validation, controller ownership | Implemented; reverse HW recheck open | #15, #16, #17, #22 |
| 10 | Memory, editable prompt sets, settings reset | **Complete** | #24 |
| 11 | Modes as motion clients (Freestyle, chat keepalive) | **Implemented; HW acceptance open** | #26 |
| 11B | SQLite persistence foundation (ADR 0008) | **Complete** | #32, #33 |
| 12 | Voice worker boundary (protocol, lifecycle, stubs, status UI) | **Complete** | #41 |
| 13.0 | Delivery-ordering foundation (shared chat log, cursors, lockstep TTS, audio lease) | **Complete** | #42 |
| 13.1 | Historical NeuTTS Air spike — later retired by ADR 0012 | **Complete; retired** | #43 |
| 13.2 | ElevenLabs cloud TTS worker | **Complete** | #44 |
| 13.3 | Parakeet ASR worker (OpenAI-compatible proxy) | **Complete** | #45 |
| 13.4 | Managed Parakeet runner and interactive installer | **Complete** | #46 |
| 13.5 | Settings compaction: voice input/output split, provider-scoped fields | **Complete** | #49 |
| 13.6 | Historical NeuTTS Air offline stream adapter | **Complete; retired** | #49 |
| 13.7 | Push-to-talk microphone input and Chat voice controls | **Implemented; managed-provider E2E open** | #49 |
| 13.8 | Voice UX hardening: stacked chat layout, control gating, load/feedback loop | **Complete** | #51 |
| 13.9 | Persistent TTS playback and shared voice queue; retired NeuTTS reference encoder | **Complete; playback/queue retained** | #79 |
| 13.10 | Historical persistent GPU NeuTTS runtime and startup autoload | **Complete; retired** | #80 |
| 13.11 | Voice protocol, queue, provider, and process-lifecycle reliability audit | **Complete** | #89 |
| 13.12 | OpenAI-compatible local TTS worker, scripted Faster Qwen3-TTS/Chatterbox modules, NeuTTS retirement | **Implemented; release listening/latency acceptance open** | — |
| 14 | Pattern library, programs, authoring, and LLM curation | **Implemented; UI reliability audit complete; HW feel check open** | #52, #91 |
| 14B | Intiface/Buttplug dispatch owner, transport-neutral frame contract (ADR 0010) | **Implemented; pre-async-pacer HW run passed, revised pacer HW run open** | #59, #67 |
| 14C | Floating connection manager, live limits, connection animation | **Implemented; full-route rendered QA refreshed 2026-07-18** | #60, #63 |
| 16-pre | Model manager, managed llama.cpp, source installer/updater foundations | **Complete** | #55, #56, #61, #62, #64, #65 |
| Localization | Five-locale browser UI, installer/update/recovery flow, and hybrid built-in chat prompts | **Complete; release language review remains part of final parity** | #137, #138 |
| Chat Autopilot | Chat-native, LLM-curated autonomy over the shared segment loop: bounded recent-conversation context, enabled pattern/speed curation, browser-playable chat/TTS delivery, and visible planner fallback | **Initial implementation complete; interactive managed llama.cpp + Ollama model matrix passed; long-session, cadence, and richer-arrangement acceptance open** | #101, #106 |
| 9/13 hardening | Small-model structured-output recovery | **Complete** | #66 |
| 15 | Migration importer and compatibility report | **Undecided — may not be built** | — |
| 18 | Video library and synced funscript playback (design: `docs/video-playback.md`) | **M0-M2 implemented; M3 hardware acceptance in progress** | #104 |
| 19 | Personas — named presets over the personalization axes (design: `docs/persona-page.md`) | **Slices 1-7 and release-hardening review implemented; model-specific lore baselines, TTS voice, and preferred pattern tags remain open** | — |
| 20 | Authenticated LAN HTTPS, backend user accounts, and account GUI (ADRs 0017–0018) | **Implemented; certificate automation, linked remote-control grants, formal review, and real mobile acceptance open** | — |
| 16 | Windows packaging, first-run setup, release pipeline | **First unsigned alpha implemented; optional-runtime acceptance continues** | #55, #56, #61, #62, #64, #65 |
| 17 | Final parity/default-app readiness review | Not started | — |

Phase 13.0 note: the ADR 0003 delivery-ordering trio landed as its own PR
before any provider — the SQLite `messages`/`client_cursors` tables (schema
v2) are the canonical chat history (closing parity row 9: history survives
reload and reaches every tab), chat-emit and TTS-enqueue are lockstep (the
enqueued text is byte-identical to the logged reply; error/malformed paths
never reach either), and retained speak audio is served only to the active
controller (the single-owner audio lease), bounded per request and count.

Chat-workspace hardening (2026-07-20) extends that foundation in schema v12:
SQLite now owns stable session tabs, one active-session record, per-session
browser cursors, manual-save state, and bounded assistant-run provenance. The
Chat route fills its available workspace beside the existing control sidebar.
New/switch actions serialize against streaming and Autopilot; an unsaved working
tab must be saved or discarded, and Settings controls whether startup creates a
new draft or restores the previous one and whether that draft survives the next
launch. Starting clean disables unsaved-draft retention; saved sessions are
always retained. Graceful shutdown applies the policy immediately, while the
next startup reconciles the same state after a crash or forced exit.

Chat reply commit hardening (2026-07-23) extends the workspace to schema v13:
generated assistant rows are staged outside canonical reads and cap pruning,
then accepted only if the Stop epoch still matches. Stop advances that epoch
without waiting on SQLite; an accepted row commits transactionally while motion
and TTS remain fenced by any later Stop. Rejected or process-interrupted rows
cannot evict history or change the session mood. Autonomous announcements use
the same staged-row rule.

Phase 11 note: Freestyle boundary behavior is proven on the real engine over
the fake transport (one continuous stream across many segment retargets, one
HSP play, zero stops). Real-hardware freestyle validation rides the next
manual device session, alongside the Bluetooth-endurance watch item.

Phase 9B closed with PR #22: the visible Edge Web Bluetooth flow selected the
real device, checked the connection, started motion at 28%, and stopped it via
deterministic chat — full app-path evidence for both dispatch owners lives in
`docs/perf-baseline.md`.

Phase 10 decision (2026-07-02): **chat history stays client-side for now.**
Server-side history was deliberately deferred so ADR 0003's shared message
log with per-client cursors could introduce it as the single canonical
history; building a separate Phase 10 history store would have created a
second source of truth. Resolved by Phase 13.0 (parity row 9 closed).

### What Exists On Main

- Motion engine with retargeting, latency-aware lead, phase preservation, and
  goroutine-lifecycle safety tests, bound at runtime to the **selected dispatch
  owner** (Cloud REST, Browser Bluetooth, or Intiface) from settings; a fake
  transport is used only for tests and the diagnostics placeholder.
- Cloud REST and Browser Bluetooth transports with diagnostics parity, SSE
  event endpoints, no-fallback behavior, and diagnostics-owned manual test
  endpoints. A manual start stops the active run and drains its mode owner
  before claiming the shared engine, then reports `manual_ui` as its target
  source.
- Motion-first UI: persistent navigation rail, status-only top bar, floating
  connection/limit manager, routed controls, single engine-state visualizer,
  always-visible Stop (plus Escape), diagnostics panel, and trace export.
- Streaming LLM chat (managed llama.cpp primary, external llama.cpp, Ollama
  secondary) with a strict JSON contract, one repair pass, malformed-response
  indication, bounded output, explicit automatic/off reasoning policy, and
  chat-driven motion through the engine only. A persisted sidebar list selects
  **Dynamic**, **Pattern Library**, or **Off**. Pattern Library exposes enabled
  opaque pattern handles and named focus; Dynamic exposes bounded center/span
  or named-anchor geometry, an optional long stroke-length envelope, independent
  center/rhythm variation, pace, and a decision horizon, with no catalog in its
  prompt. Both compile through the same target, plan,
  retarget, limit, transport, trace, and Stop path. New installs start on
  Creative v2; settings from before the selector keep Creative, and Creative,
  Layered, Pattern Library and Off remain persisted alternatives, while matched real-
  device A/B acceptance stays open (ADR 0015). Each turn receives the authoritative mode-specific engine snapshot and
  user speed bands. Provider-native
  controls carry visible latency/quality warnings; no hardware tuning knob is
  promoted without measurement. Managed loading is an explicit startup versus
  on-demand memory choice; one request coordinator gives interactive Chat
  priority over Autopilot and records preparation, queue, first-token,
  generation, and repair phases. Managed Windows children use kill-on-close
  containment, and an exact-path duplicate opens a user-confirmed recovery
  dialog instead of launching a second model copy.
- SQLite-backed LLM model manager with managed GGUF copies, standalone GGUF
  import, read-only Ollama library discovery/import, daemon model listing,
  external llama.cpp model listing, SHA-256 verification,
  progress/cancellation, and guarded ID-based selection/removal. Managed mode
  installs the pinned llama.cpp `b11149` release into app-owned runtime storage
  through the installer or controller-gated Model UI; no runner/model path
  settings. A release that moves the pin updates an installed runtime at startup
  unless the user chose manual runtime updates (ADR 0036). Curated downloads of
  three tested Gemma 4 builds (12B default, lighter 12B QAT, E4B QAT for 6 to
  8 GB cards) are pinned by size and SHA-256, resumable, rated against the
  detected GPU, and offered in guided setup and Settings > Chat > Model
  (ADR 0034). Known chat template defects are fixed at launch, and a
  user-started model test checks any model for common problems (ADR 0035).
- Optional voice remains disabled until the user enables it. Once configured,
  enabled speech input and enabled chat speech autoload their respective workers
  and models on app startup; failures stay isolated and visible.
  Source-installed Parakeet, Faster Qwen3-TTS, and Chatterbox assets are
  discovered as app-managed modules with visible complete/incomplete state,
  while custom paths and user-managed OpenAI-compatible endpoints remain
  separate selections.
- SQLite-backed pattern and finite-program library with generated built-ins,
  share-file/funscript import and export, shared-engine playback, backend-sampled
  previews, sparse freehand authoring, and visible reversible preference
  training. The catalog now has 81 built-ins: 25 model-visible without the
  experimental permission and 56 clearly labeled experimental. The LLM can select only enabled opaque
  pattern handles, with shape metadata separate from `speed_percent`, and falls
  back to the semantic speed-only contract when no library entry applies.
- CI: gofmt, `go vet`, `golangci-lint`, tests, race tests, `CGO_ENABLED=0`
  build, import-boundary tests.

### Known Gaps Carried Forward

These are tracked so they cannot silently become permanent. Goal and budget
status now lives in `docs/goal-scorecard.md`; this list is the open remainder.
(Closed by Phase 9B PRs #15-#17 and the follow-up close-out branch: app-path
Cloud REST hardware validation, owner-switch semantics, controller
enforcement, motion SSE, active RSS and soak measurements, parity rows
1-4/6/8, BLE-session extraction from `web/app.js`, and automated source file
line-budget checks.)

(Also closed since: Browser Bluetooth full app-path validation — PR #22;
editable prompt sets, memory, and reset-to-defaults — Phase 10.)

1. **Open parity rows**: none — the last one (server-side chat continuity,
   row 9) closed with Phase 13.0; pause/resume shipped early in the
   post-Phase-10 shell pass. See `docs/ui-design.md`, "Functional Parity
   Baseline".
2. **Browser Bluetooth endurance** is unproven beyond short sessions; the
   one-hour soak ran on Cloud REST only (scorecard watch list).
3. **Second parity sweep (2026-07-09)**: the Phase 14 motion/library items and
   latency-aware mode dwell floor are now implemented and tested. The remaining
   work is the routine-cycle feel check on real hardware, the Handy 2 scope
   review on R16, and the explicitly deferred diagnostics/UI follow-ups. See
   `docs/legacy-parity-sweep-2026-07.md` for row-level dispositions.
4. **Third legacy sweep (2026-07-11)**: the full StrokeGPT-ReVibed PR history
   (#21–#333) mined for lessons the earlier sweeps missed, dispositioned
   skeptically in `docs/legacy-lessons-sweep-2026-07-11.md`. Near-term items:
   verify mic→parakeet.cpp audio-format compatibility end to end, prune
   abandoned `client_cursors` rows, and stop blocked chat sends from eating
   the draft. The autospeak contract shapes feed the Autopilot slice; the
   motion items still prefer contract shapes over copied constants.
   State-aware chat context, the semantic no-op repair/fallback guard, and
   single-envelope speed behavior now have automated and live managed
   llama.cpp/Ollama evidence; differentiated retarget lead remains open.
5. **Emergency Stop delivery**: active, paused, repeated-idle, and no-engine
   requests now attempt the selected dispatch owner's Stop while preserving
   local stopped state and reporting transport failure honestly. An unreachable
   backend still cannot deliver Browser Bluetooth Stop, and current Cloud REST /
   Browser Bluetooth retry evidence remains open. No document may claim physical
   delivery after communication fails. Tracked as risk R23.
6. **Voice end-to-end acceptance** covers the [shared PCM capture and
   transcription path](docs/speech-input-review-2026-12-13.md). Hold-to-talk
   keeps a MediaRecorder fallback. Hands-free capture remains active until
   the user stops it and uses browser VAD to submit each phrase as PCM WAV
   to managed parakeet.cpp. The [detector evaluation](docs/speech-detectors-2026-12-13.md)
   covers local Silero, the energy fallback, bounded short-phrase priority,
   playback overlap review and accelerated replay. Acoustic echo-rejection
   testing remains planned. Compressed or invalid WAVs fail at admission.
   Provider adapters, source-installer asset discovery, app-managed/custom
   separation, explicit enable/save/Start UI, and guarded Windows host-path
   browsing are implemented. A real Chrome/Edge transcription run remains R24
   exit evidence. Optional local TTS now uses a generic OpenAI-compatible
   adapter plus independently installed, pinned Faster Qwen3-TTS or Chatterbox
   modules. Their installer, cancellation, ownership, quality, warm latency,
   browser playback, and GPU/LLM coexistence acceptance remain R17.
7. **Current-build performance evidence**: the post-SQLite build has current
   idle/API-read measurements, but active motion and the one-hour soak were last
   measured before SQLite. Those rows remain unmeasured for the current build.
8. **Release provisioning**: `install.ps1` now builds every first-party Go voice
   adapter and can provision a clean Windows source machine. Plain installs and
   core-only updates now delegate interactive choices to `#/setup`; explicit
   flags retain unattended provisioning. Managed llama.cpp installs as a
   verified external runner outside the core. Local TTS is independent:
   dedicated scripts
   install or update the optional Python/model module and write its settings
   explicitly. Phase 16 now provides checksum-pinned official CPU/CUDA runtime
   bundles without Git, CMake, Visual Studio, MSYS2, or CUDA Toolkit.
9. **Motion/transport concurrency audit (2026-07-16)**: engine commands are
   serialized per run, request-originated calls inherit run cancellation, and
   Stop is a final wire barrier that blocks new starts until every overlapping
   Stop completes. Uncertain append/setup failures force recovery Stop instead
   of skipping timeline data. Cloud REST and Browser Bluetooth now reject stale
   transport admissions, malformed Cloud state cannot pass connection checks,
   SSE errors cannot echo credential-bearing URLs, and saved settings report a
   failed live refresh rather than returning false success.
10. **Pattern-library frontend audit (2026-07-18)**: storage failures are a
   retryable error rather than a false empty catalog; semantic operation keys
   deduplicate conflicting mutations without hiding unrelated work; all four
   tab panels preserve local drafts and implement roving keyboard focus; imports
   apply their authoritative response without a second read; authoring previews
   reject stale generations; and canvas pointer sampling no longer rebuilds the
   component tree for every point. Program progress and rendered curves clamp
   malformed snapshots defensively. Focused tests cover failures, concurrency,
   preview ordering, focus retention, and out-of-range values. Hardware motion
   behavior is unchanged.
11. **Frontend route/state/accessibility audit (2026-07-18)**: Settings keeps
   unsaved drafts across its subsection routes; pending quick-control writes
   flush on teardown; chat history and cross-tab synchronization failures are
   explicit and retryable; and settings, memory, prompt, model, and voice reads
   distinguish unavailable data from valid empty state. Ref-level guards
   serialize persistence and mode mutations before disabled controls rerender.
   Mobile navigation, manual Speed, and speech provider names are explicit;
   document titles and library heading progression follow the active route.
   Every top-level route, settings subsection, and library view passed desktop
   and mobile DOM/overflow inspection. Hardware behavior is unchanged.

### UI Shell Redesign (Sidebar Navigation)

The UI has moved to React and from the former status-bar +
single-control-sidebar + settings-window shell to a **permanent left navigation
sidebar that switches pages** (Chat / Preset Modes / Pattern Library / Videos /
Settings), with Stop pinned to the sidebar footer on every page. Framework
decision and historical handoff:
[docs/decisions/0009-react-frontend.md](docs/decisions/0009-react-frontend.md)
and [docs/react-ui-implementation-handoff.md](docs/react-ui-implementation-handoff.md).
Full shell spec: [docs/ui-navigation-redesign.md](docs/ui-navigation-redesign.md).
It ships in steps that never drop a safety control mid-migration:

1. **React migration scaffold**: Vite + React + TypeScript static build embedded
   by Go; preserve current visible safety behavior before changing the shell.
2. **Shell refactor** (front-end only): nav sidebar + top-level router, Stop to
   the pinned footer, current controls move into the Chat page, settings window
   becomes the Settings page.
3. **Preset Modes + Chat Autopilot**: relocate deterministic Freestyle to
   Preset Modes; place the explicit **Autopilot** session control in the Chat
   control sidebar beside the conversation. Its execution loop remains in
   `internal/modes` so it shares Freestyle's lifecycle and emits only semantic
   targets through the engine. Decisions use bounded recent conversation plus enabled library
   content, stay traced and Stop/Pause-interruptible, and remain clamped by the
   quick-settings envelope.
4. **Pattern Library**: the browse/import/player/authoring/curation workspace —
   implemented in Phase 14.
5. **Videos**: a first-class media catalog and native-player workspace;
   library locations remain under Settings and media stays independent from
   Pattern Library and motion until the reviewed sync slices.

Status: steps 1 and 2 have landed together — the UI is now a Vite + React +
TypeScript app (`web/`, built to `web/dist`, embedded by Go; no runtime Node)
implementing the permanent nav rail, compact status-led top bar, pinned Stop, and the
Chat / Preset Modes / Pattern Library / Videos / Settings routes with the safety
invariants (Stop outside routes, backend-loss lock, read-only lock) under
Vitest. Preset Modes owns deterministic Freestyle; the initial Chat-native
Autopilot control and curation loop landed in #101 (step 3), with richer
arrangements still planned. Independent motion/speech cadence, bounded adaptive
timing, scheduler-only holds, playback-aware autospeech, and persisted autonomy
controls are specified in
[docs/autopilot-cadence.md](docs/autopilot-cadence.md).
The follow-up in #106 adds named area focus, explicit capability gates,
state-aware continuity, bounded recent-pattern variation, and twelve opt-in
experimental built-ins. Interactive chat passed live managed llama.cpp/Gemma
and Ollama/Granite matrices; long-running autonomous acceptance remains open.
Pattern Library is merged to `main` (step 4). The legacy vanilla UI remains under `web/legacy/`
as unshipped reference only; `web/dist` is the single embedded frontend.

## Rewrite Guardrails

- Do not start by porting every feature.
- Build a better motion and transport foundation first.
- Preserve hard-won StrokeGPT-ReVibed HSP constraints as tests.
- Keep semantic motion intent separate from physical transport output.
- Keep modes as clients of the motion engine, not alternate motion engines.
- Make real-device validation a first-class milestone.
- Define parity and kill milestones so the parallel rewrite does not run forever.
- Track the rewrite goals as measurable targets, not claims: memory, binary
  size, and startup are budgeted and checked (see `docs/goals-and-guardrails.md`).
- Keep the core pure-Go (`CGO_ENABLED=0`); native-only needs such as BLE or
  native audio stay behind the browser bridge or a worker, never in the core.
- Enforce maintainability in CI (lint, import boundaries, size norms) so Go
  does not grow its own god-modules. The same norms apply to `web/`.
- Treat the motion goroutine lifecycle as a safety gate (leak and stop-teardown
  tests), because a goroutine that commands the device after stop is unsafe.
- Prefer adjusting the active plan over replacing the active stream for routine
  changes; reserve stream replacement for genuine pattern changes (see
  `docs/motion-retargeting.md`, "Route Policy Learned On Hardware").
- Keep new-feature settings surfaces minimal until defaults are proven in real
  use; expose tuning knobs in diagnostics first, promote them to settings only
  with evidence (the StrokeGPT voice tab grew 12 knobs before defaults were
  validated).

## Goal-Ready Phase Workflow

Each phase below is written so a future `/goal` can complete it end-to-end. A phase should end with:

- code committed and pushed to a scoped branch
- tests passing for the phase
- documentation updated when behavior or architecture changes
- `docs/goal-scorecard.md` updated: affected rows re-scored, budgets
  re-measured when the phase touches size/memory/startup, and a History entry
  appended
- a PR opened unless the phase is explicitly local-only planning
- clear notes about what was intentionally not implemented

Use branch prefix `codex/` when Codex submits and `claude/` when Claude submits;
other contributors and tools use their own clear branch names. Every branch —
whoever or whatever authored it — meets the shared floor in
[AGENTS.md](AGENTS.md) and passes green CI before it merges to `main`.

The project is being combined with LSO (Local Stroke Orchestrator) on this Go
core. Integration is planned in
[docs/lso-merge-integration.md](docs/lso-merge-integration.md), with the open
architectural decisions and their trade-offs in
[docs/lso-merge-alternatives.md](docs/lso-merge-alternatives.md). Merge work
lands on feature branches and reaches `main` by PR under the same standards and
gates as the rest of the project.

When a phase changes visible UI, verify against the live rendered DOM (run the
app headless and inspect/screenshot), not source-only reasoning; source-only
review of UI bugs produced confident wrong fixes in StrokeGPT-ReVibed.

## Target Architecture

```text
MagicHandy/
  cmd/magichandy/          app entrypoint                          [exists]
  cmd/retarget-validate/   Phase 7 real-device validation runner   [exists]
  internal/config/         settings, migrations, defaults          [exists]
  internal/httpapi/        REST and SSE routes                     [exists]
  internal/chat/           chat contract, prompt sets, service     [exists]
  internal/llm/            providers, model inventory/imports      [exists]
  internal/motion/         targets, plans, sampler, retargeting    [exists]
  internal/transport/      Cloud, browser Bluetooth, Intiface owners [exists]
  internal/diagnostics/    trace ring, export                      [exists]
  internal/validation/     retarget validation checklist           [exists]
  internal/modes/          freestyle, continuous-chat planners     [exists]
  internal/patterns/       patterns, programs, import, feedback    [exists]
  internal/memory/         long-term memory store                  [exists]
  internal/store/          SQLite datastore, schema, migrations    [exists]
  internal/voice/          queue, worker protocol, ASR/TTS clients [exists]
  web/                     frontend assets                         [exists]
  docs/
```

# Phase 9B: App-Path Device Validation And Controller Ownership

## Suggested `/goal`

`/goal Complete MagicHandy Phase 9B: define and test dispatch-owner switching semantics, enforce a single active controller with read-only extra clients, push motion state over SSE, validate the full app path (UI and chat driving the engine) on real hardware for both dispatch owners, and record the active-RSS and soak measurements.`

## Objective

Close the gap between "the engine was validated by a dedicated runner" and
"the shipped app is validated." After this phase, the app that users run has
commanded a real device through both dispatch owners, ownership rules are
enforced rather than advisory, and the remaining goal measurements exist.

## Scope

Implement:

- explicit dispatch-owner switching semantics: changing
  `hsp_dispatch_owner` while motion is active stops motion first (traced,
  user-visible), never silently rebinds or dual-commands; tests cover the
  switch-while-running path
- single-active-controller enforcement: one client owns command routes; other
  clients get read-only state plus Stop (design in `docs/ui-design.md`,
  "Connection And Single-Controller"); explicit takeover is stop-first,
  temporarily locks both clients, and reports unconfirmed physical Stop
- motion state pushed over SSE (reuse the cloud/bluetooth event pattern) with
  the polling loop kept as fallback; the visualizer shows an explicit stale
  state when the stream drops
- BLE session handling is split out of `web/app.js`; `web/app.js` is back under
  the size norms and browser-owned BLE now lives in `web/bluetooth-ui.js`
- automated file-length checks live in `internal/architecture` with a
  grandfathered ceiling for existing oversized files, so size norms no longer
  depend on manual review
- restore the proven StrokeGPT-ReVibed failure-handling behaviors
  (`docs/ui-design.md`, "Functional Parity Baseline"): persistent
  connection-lost banner plus backend-required control lock, a visible cloud
  connection-check action with transport status in the persistent bar,
  commanded-estimate labeling on the visualizer, a documented visible Stop
  shortcut, and chat scrollback stickiness with a jump-to-latest affordance
- add a copyable diagnostics summary (one-click bug-report text) — required
  by this phase's own real-device validation runs
- record Go active-motion RSS and the one-hour sustained-motion soak per
  `docs/goals-and-guardrails.md` (fake transport injection is acceptable for
  the soak; real transport for a shorter active sample)

## Validation

```powershell
go test ./...
go test -race ./...
```

Manual real-device checklist (both Cloud REST and Browser Bluetooth):

- connect through the normal settings UI
- start/stop motion from the control bar
- quick settings apply to active motion immediately
- chat-driven start/adjust/stop moves the device
- kill the backend process: the UI shows the connection-lost banner, locks
  backend-required controls, and recovers when the backend returns
- dispatch-owner switch during active motion stops first and reports why
- second browser tab is read-only but can trigger Stop
- emergency stop works from both tabs
- trace export captures the session

## Done Criteria

- The full app path has moved a real device through both dispatch owners.
- Owner switching and controller ownership are enforced by tests, not advice.
- Motion state reaches the UI by push with a visible stale state.
- The Phase 9B rows of the Functional Parity Baseline
  (`docs/ui-design.md`) are closed: connection-lost banner and control lock,
  visible connection check, estimate labeling, documented Stop shortcut,
  scrollback stickiness, copyable diagnostics.
- `docs/perf-baseline.md` gains active RSS and soak rows.
- Known unresolved motion limitations are re-documented after hardware runs.

## Out Of Scope

- modes, memory, voice
- native Go Bluetooth
- multi-user/remote sessions (post-parity backlog)

# Phase 10: Memory And Prompt Management

## Suggested `/goal`

`/goal Complete MagicHandy Phase 10: implement long-term memory with individual removal and enable/disable, editable prompt sets with protected defaults, the model/prompt/memory settings UI, and tests. Chat continues to work with memory disabled.`

## Objective

Add model personalization and prompt management in a maintainable way. The
current prompt layer is a single hardcoded set (`internal/chat/prompts.go`);
this phase makes prompt sets and memory user-owned data.

## Scope

Implement:

- memory store (add, enable/disable, individual removal, clear all)
- memory injection into the prompt with a visible on/off switch
- prompt sets: create/edit/delete/select, persisted; bundled defaults are
  read-only templates that users copy, not editable in place
- dedicated bounded persona and user-anatomy fields, composed as quoted
  non-utility prompt context independently of prompt sets (**done 2026-07-23**)
- backend-authoritative reply continuity: strict model-reported mood and three
  canonical recent assistant lines, with no motion representation (**done
  2026-07-23**)
- UI for model/prompt/memory settings as routed views per `docs/ui-design.md`
- explicit reset-to-defaults for settings (parity baseline item; today only
  corrupt-file auto-recovery exists)
- decide chat-history persistence: server-side history that survives reload
  is groundwork for the Phase 12 shared message log (ADR 0003), so at minimum
  record the decision here rather than letting client-only history calcify

Rules carried from StrokeGPT-ReVibed:

- memory is inspectable and resettable; nothing is buried in opaque
  natural-language state the user cannot see or edit
- any model-visible preference the app derives (styles, weights, feedback)
  must appear in the UI immediately when it changes and be reversible
- prompt-set changes never alter the JSON motion contract; the contract is
  code, not prompt text

## Validation

```powershell
go test ./...
go test -race ./...
```

Manual checks: add/remove/disable memories and verify the prompt excludes
disabled ones; prompt-set selection persists across restart; defaults cannot be
destroyed.

## Done Criteria

- Memory is transparent and manageable; chat works with memory off.
- Prompt sets are editable without modifying code; defaults are protected.
- Persona/anatomy settings are visible, resettable, and cannot alter motion
  permissions; current model mood is visible backend state scoped to one chat.

## Out Of Scope

- voice
- memory import from StrokeGPT-ReVibed (Phase 15)

# Phase 11: Modes As Motion Clients

## Suggested `/goal`

`/goal Complete MagicHandy Phase 11: implement Freestyle and continuous-chat motion as clients of the motion engine with a bounded motion-arrangement contract, traceable planner decisions, deterministic style scoring, and no separate motion pathway.`

## Objective

Introduce autonomous motion behavior without recreating the old split motion
architecture or the old failure cluster: regular Freestyle stops,
end-of-sequence stalls, and batch-boundary starvation.

## Scope

Implement:

- Freestyle MVP and normal-chat keep-moving behavior in `internal/modes`
- a bounded **motion arrangement** contract: a planner emits named segments
  (pattern/style, focus region, duration or cycle count, speed drift) and
  deterministic code compiles them into continuous plans with explicit
  transition rules — the LLM/planner never triggers low-level stream
  replacement per turn (see `docs/motion-retargeting.md`, "Route Policy
  Learned On Hardware")
- planner decision type and planner trace rows (choice, score/weights, sleep
  cadence) so a stopped device is diagnosable as planner-wait vs transport
  failure
- mode start/stop API and UI controls; Stop and settings changes interrupt and
  apply during modes
- engine-level **pause/resume** shipped early (post-Phase-10 shell pass):
  Phase 11 planners must stay interruptible by it — a paused mode resumes its
  plan with preserved phase, and chat/planner keepalives never restart motion
  that the user paused; Stop stays the safety path and is never replaced by
  pause

Rules:

- modes produce semantic targets/plans only; the import boundary keeps them
  off `transport`
- each segment runs long enough to establish a feel (multiple cycles or a
  timed window), not one chat turn
- variation comes from changing targets over time within the safety envelope,
  not from rapid oscillation around one target
- if a saved motion-style preference exists, deterministic planner scoring
  consumes it directly; it is not only prompt bias
- planner cadence must outpace buffer consumption: generation is continuous
  ahead of the lead-time window, and a starvation test proves no stall at
  segment boundaries

## Validation

```powershell
go test ./...
go test -race ./...
```

Manual checks: Freestyle keeps moving across many segment boundaries without
regular stops; chat mode keeps moving between turns; planner decisions visible
in diagnostics; stop interrupts instantly; settings apply during modes.

## Done Criteria

- Modes use only the motion engine API.
- Continuous mode does not stop between chat turns; Freestyle survives segment
  boundaries without stalls on real hardware.
- Planner decisions are visible in diagnostics.

## Out Of Scope

- Edge/Milk legacy parity unless explicitly requested
- pattern library authoring (Phase 14)
- voice

# Phase 11B: SQLite Persistence Foundation

## Suggested `/goal`

`/goal Complete MagicHandy Phase 11B: introduce a single pure-Go SQLite datastore (modernc.org/sqlite) behind the existing settings, memory, and prompt-set store interfaces, with schema migrations, a non-destructive one-time JSON import, and re-measured budgets.`

## Objective

Replace the three independent JSON stores with one embedded, transactional
SQLite datastore (ADR 0008) so the Phase 13.0 chat log and Phase 14 pattern
library have a store shaped for them, without regressing the pure-Go,
single-binary, low-memory guarantees.

## Scope

Implement:

- `internal/store`: a `modernc.org/sqlite` connection (WAL, `foreign_keys` on,
  bounded cache, `busy_timeout`, serialized single writer) and a forward-only
  migration runner keyed on `PRAGMA user_version`
- move settings, memory, and prompt sets onto DB tables behind their current
  interfaces (`config.Store`, `memory.Store`, `chat.PromptLibrary` keep their
  method signatures and contracts): settings as a versioned document row,
  memory and prompt sets as relational rows
- a non-destructive one-time import: when legacy JSON files exist, each legacy
  store imports its domain in one SQLite transaction and renames the JSON file
  `*.migrated` only after the DB commit; settings import is reported in load
  status
- preserve every existing contract: corrupt-store recovery to safe defaults,
  the redacted settings view (connection key never returned), and "reset
  settings does not touch memory or prompt sets"
- re-measure binary size and idle/active RSS; record in `docs/goal-scorecard.md`

Rules:

- pure-Go only; the `CGO_ENABLED=0` build and depguard `C` denial stay green
- no behavior visible to the API or UI changes beyond load status reporting the
  import; the store swap is substrate-only
- do not normalize settings into columns (ADR 0008): keep the document plus the
  existing migration/redaction machinery

## Validation

```powershell
go test ./...
go test -race ./...
$env:CGO_ENABLED = "0"; go build ./cmd/magichandy
```

Fixtures cover import from present, absent, and corrupt JSON stores; a migration
test covers forward migration and the newer-than-binary error; redaction tests
still pass; budgets are re-measured.

## Completion Evidence

- `modernc.org/sqlite v1.53.0` is pinned with Go 1.25-compatible transitive
  packages and validated locally with Go 1.26.4; `CGO_ENABLED=0` build remains
  required.
- Settings, memories, and user prompt sets round-trip through `magichandy.db`;
  legacy `settings.json`, `memories.json`, and `prompt_sets.json` fixtures
  import and archive to `*.migrated`.
- Binary size: 17.92 MB plain / 12.32 MB stripped, under the 30 MB stripped
  budget.
- RSS waiver: stripped SQLite build idles at 54.13 MB after `/healthz` and
  54.36 MB after `/api/state`, `/api/settings`, `/api/memory`, and
  `/api/prompt-sets`; this exceeds the original <40 MB idle budget and is
  recorded in `docs/goal-scorecard.md`.
- The 2026-07-18 persistence audit establishes one process-owned database pool
  shared by every logical domain, connection-local pragmas, one serialized
  writer, panic-safe transaction rollback, and current-schema/foreign-key
  validation. It rejects invalid schema versions without modifying the file.
- Schema v10 preserves invalid or oversized settings documents in a bounded
  recovery history. Physical SQLite corruption quarantines the exact DB/WAL/SHM
  files before creating a fresh schema and reports the backup path without its
  contents; logical schema damage remains a clear startup error.
- Current audit measurements are 20,597,248 bytes plain / 14,461,440 bytes
  stripped. The shared-pool build idles at 53.89 MiB (56,512,512 bytes) and
  settles at 54.36 MiB (56,999,936 bytes) after all six DB-backed read surfaces,
  retaining the existing SQLite RSS waiver. Three repeated exact-final launches
  later held 13.16-13.24 MiB idle working set but 47.27-47.58 MiB private bytes;
  the Windows residency variance is not treated as a budget improvement.

## Done Criteria

- Settings, memory, and prompt sets persist through one SQLite datastore with no
  API/UI contract change; the one-time JSON import is non-destructive and
  tested.
- The `CGO_ENABLED=0` build stays green; binary and RSS budgets are re-measured
  and recorded (or a waiver is recorded).

## Out Of Scope

- the chat message log and per-client cursors (Phase 13.0, ADR 0003)
- the pattern/program library tables (Phase 14)
- StrokeGPT-ReVibed import (Phase 15) — same schema target, separate phase
- at-rest encryption (the trust model stays a single local operator)

# Phase 12: Voice Worker Boundary

Status: **implemented.** The protocol spec lives in
[docs/voice-worker-protocol.md](docs/voice-worker-protocol.md); the wire
format is `internal/voice/protocol`, lifecycle and the core-owned queue are
`internal/voice`, and the model-free stub is `cmd/voice-stub-worker` +
`internal/voice/stubworker`.

## Suggested `/goal`

`/goal Complete MagicHandy Phase 12: implement the optional voice worker protocol, worker lifecycle management, voice status UI, and stub workers; do not bundle heavy ML models yet.`

## Objective

Add voice architecture without pulling ML dependency instability into the Go
core.

## Scope

Implemented:

- versioned worker protocol (v1): NDJSON request/response envelopes over
  stdio, hello negotiation, health/status with model state and queue depth,
  cancellation by request ID, per-request timeouts, structured error codes,
  no-speech rejection (never an empty transcript into chat)
- worker process lifecycle: settings-driven configure (Phase 12 originally
  never autostarted; Slice 13.10 adds explicit settings-driven startup load),
  start/stop/restart, handshake teardown on version mismatch, crash detection
  with stderr tail, deliberate-stop vs crash distinction, goleak-gated
  goroutine teardown; missing/disabled/unconfigured are visible states
- core-owned serialized request queue (bounded; rejects when full) with a
  tracked recent-request log
- stub TTS and ASR workers (one binary, `-role`) used by protocol tests,
  process-lifecycle tests, and manual checks; supports delay, crash, and
  fail-start injection — no ML models
- voice settings section + worker status UI (dot+text states, provider
  identity, queue depth, last error, start/stop/restart/load/test/cancel)

Delivery-ordering rules (ADR 0003, risk R15) — the parts that need audio
playback and a real provider (lockstep chat-emit/TTS-enqueue, per-client
cursors over one shared message log, the single-owner audio lease) are the
**first work item of Phase 13**, before any provider is wired to chat. Model
errors already stay out of history, TTS, and motion: worker failures terminate
in the voice request log.

## Validation

```powershell
go test ./...
go test -race ./...
```

Manual checks (all verified live against the stub): app runs without workers;
stub worker starts/stops; startup crash and mid-request crash are visible with
stderr; cancellation interrupts an active request; model load/unload; settings
save reconfigures without an immediate process launch (startup autoload is
evaluated on the next app launch).

## Done Criteria

- Voice is optional; the protocol is versioned and tested; the core app
  remains usable without Python. Met: the stub stack is pure Go, workers are
  separate processes, and every voice state is a readout, never a blocker.

## Out Of Scope

- real providers, audio playback, and the delivery-ordering trio above
  (Phase 13)
- CUDA setup scripts

# Phase 13: Voice Feature Implementations

The NeuTTS-specific slices below are retained only as implementation history.
ADR 0012 and Slice 13.12 supersede that runtime, installer coupling, reference
encoder, and settings surface. The shared queue, playback, protocol, and
lifecycle hardening remain current.

## Suggested `/goal`

`/goal Complete MagicHandy voice release acceptance: validate Parakeet ASR,
ElevenLabs, Faster Qwen3-TTS, Chatterbox, and external OpenAI-compatible TTS
through the shared worker boundary while keeping voice optional and the core
pure Go.`

## Objective

Add and validate selected voice providers incrementally behind the worker
boundary (ADRs 0003, 0007, and 0012).

## Scope

One provider per PR/subphase, in this order:

0. **Delivery-ordering foundation first** (carried from Phase 12, ADR 0003,
   risk R15): the shared chat message log with per-client cursors (the ADR
   0008 `messages`/`client_cursors` tables), lockstep chat-emit/TTS-enqueue,
   and the single-owner audio lease — landed before any provider speaks a
   chat reply, so spoken-equals-shown is guaranteed from the first provider.
   **Done** (schema v2; `speak_replies` setting; lease-gated audio endpoint;
   spoken-equals-shown, cursor-isolation, and model-error tests).
1. **NeuTTS Air spike first** (risk R17): prove the non-Python NeuCodec
   decode path and cloning quality/latency before the full integration; if the
   spike fails, document the fallback (F5-TTS ONNX or optional Python worker)
   and continue with the other providers
2. ElevenLabs cloud TTS (HTTP; expressive + high-fidelity cloning premium)
3. Parakeet-TDT ASR through an external OpenAI-compatible proxy; external
   server choices remain interchangeable, with Whisper an optional alternate
   later
4. **Managed Parakeet runner + installer**: use the existing parakeet.cpp
   `parakeet-server` as a worker-owned, loopback-only process with a local GGUF
   model; add an explicit, checksum-verified installer path. Do not introduce a
   second inference loop, CGo into the core, automatic downloads, or a new
   motion path.

### Slice 13.4: Managed Parakeet Runner And Installer

Status: **complete** in PR #46.

- Select parakeet.cpp over a direct sherpa-onnx binding for the first Windows
  path: its release already contains `parakeet-server`, local GGUF support,
  `/health`, and an OpenAI-compatible transcription endpoint.
- Extend `voice-parakeet-worker` with an external mode and a mutually exclusive
  managed mode (`-server-path`, `-server-model`, optional `-server-port`). The
  worker owns only the process it starts; unload, shutdown, and EOF cancel work
  and stop that child.
- Extend `install.ps1` with an opt-in CPU runner/model download showing size,
  license, and checksum. Install under the local data directory, build the Go
  worker, and leave voice disabled until the user explicitly saves and starts it.
- The app-managed runtime source resolves those canonical assets without path
  inputs and reports complete/incomplete/missing module state. Custom local
  server/model paths remain a separate source. Installation never implies
  enablement or autostart; Save then Start is explicit, and Start includes load.
- Keep the ordinary Voice settings surface minimal. Worker arguments are
  structured one-per-line values so Windows paths with spaces survive without a
  homemade shell parser. Lifecycle actions are state-specific rather than a row
  of disabled controls.
- Validate the external `/v1/models` fallback, parakeet.cpp `/health` readiness,
  managed startup-once behavior, port conflict, unload, EOF cleanup, and the
  valid-WAV test request. A production-boundary run now starts the installed
  CPU runner and pinned model, transcribes a canonical 16 kHz Dave fixture, and
  proves worker/process cleanup. A real managed-Parakeet browser-microphone run
  remains required before closing R24 or claiming microphone-path release
  readiness. The user-started hands-free UI is implemented with bounded VAD and
  manual Stop; its real-microphone segmentation and latency remain release
  evidence rather than a runner-format blocker.

### Slice 13.5: Settings Compaction (Voice Provider Model)

Status: **complete**. Design and implementation notes:
[docs/settings-compaction.md](docs/settings-compaction.md).

- Selection-scoped disclosure across Settings: fields render only when the
  selected provider/mode makes them meaningful; switching selections never
  destroys hidden values; status readouts are never hidden.
- The Voice tab splits into **Speech input (ASR)** and **Speech output
  (TTS)** sections on one page, each with a provider dropdown (ASR: none /
  managed Parakeet / OpenAI-compatible server / custom worker; TTS: none /
  ElevenLabs / NeuTTS Air placeholder / custom worker) and its own worker
  status row; speak-replies renders only when a TTS provider is set.
- Backend-authoritative provider model: `VoiceSettings` gains per-role
  provider discriminators + provider fields (additive, settings version
  unchanged); Go composes worker command/args (templates tested in Go, not
  frontend string-pasting); known worker binaries resolve by documented
  order (override → beside the app executable → data-dir tools) so path
  fields disappear from the common case; legacy path/args settings load as
  `custom` with identical launch behavior.
- Model and Device tabs get the same disclosure rule (llama.cpp vs Ollama
  fields; managed vs external mode; developer app-ID only on override).

### Slice 13.6: NeuTTS Air Stream Adapter

Status: **complete**.

- `voice-neutts-worker` adapts the non-Python `neutts-rs` `stream_pcm`
  runner to ADR 0003 and forwards live signed 16-bit 24 kHz PCM chunks.
  The core wraps retained PCM as WAV only at the playback boundary, preserving
  the final samples without delaying worker-side streaming or cancellation.
- The child requests Hugging Face offline mode. Because the pinned client does
  not enforce that flag, the default Air Q4 path requires an exact local cache
  entry before the worker starts. Worker load probes the pinned runner's CLI
  contract without loading the model or synthesizing audio. The Windows source
  installer now builds and checksum-verifies the runtime assets with managed
  llama.cpp. Slice 13.10 adds the persistent model host and accelerated build;
  a network-denied test and prebuilt packaging remain R17/Phase 16.
- The current `neutts-rs` 0.1.1 encoder export is a stub despite example text
  suggesting otherwise. Slice 13.9 adds a separate native ONNX encoder behind a
  controller-gated WAV-plus-transcript window. The original bounded Torch/NPY
  normalizer remains available for manual pre-encoded input and never executes
  pickle.
- Historical timing and capability evidence remains in
  `docs/goal-scorecard.md` and Git history.

### Slice 13.7: Browser Voice Input

Status: **complete** for the supported localhost browser path.

- The Chat microphone defaults to user-started hands-free capture that remains
  active until manually stopped. An AudioWorklet supplies mono PCM to a bounded
  VAD segmenter; speech phrases are queued serially for transcription while the
  microphone continues listening. The adjacent disclosure also offers
  hold-to-talk, browser audio-input selection, sensitivity, end-of-speech delay,
  noise suppression, input level, and queue status. These preferences persist
  through the backend settings store.
- Browser recording captures the best available format, then decodes,
  downmixes, resamples, and encodes it into 16 kHz PCM WAV in one output-rate
  pass. The browser uploads raw WAV; the pure-Go HTTP edge validates it and
  hands the worker a private, short-lived `audio_ref` instead of a multi-megabyte
  base64 NDJSON frame. The accepted transcript calls the
  same chat send function as typed text, preserving every motion limit,
  smoothing rule, controller lease, and Stop behavior.
- Individual hands-free phrases and the pending queue are bounded; hold-to-talk
  remains capped at 30 seconds. Transcription has a visible busy/queue state and
  timeout cancels the worker request without stranding later queued phrases.
  Emergency Stop discards capture and pending transcription immediately; a
  backend stop sequence carries the same cancellation signal to other clients,
  invalidates ASR/TTS results and playback, cancels in-flight LLM work, and
  combines request stamps with an engine Stop-admission generation so stale
  voice, typed-chat, manual, library, and mode starts cannot dispatch afterward.
- `http://localhost` remains the zero-configuration microphone origin. Phase 20
  adds explicit-IP authenticated HTTPS for an operator-provided trusted
  certificate; phone/tablet microphone support is not claimed until the R18
  real-mobile acceptance matrix passes.
- Background auto-start and capture that continues without a visible user-owned
  session remain out of scope. Real-microphone calibration and first-word
  accuracy remain R24 release evidence.

### Slice 13.8: Voice UX Hardening

Status: **complete**. Source: the 2026-07-10 live UI/UX pass over merged
13.5-13.7 ([docs/ui-ux-review.md](docs/ui-ux-review.md)); fix order and
file/line anchors live there. The slice also replaced the sidebar's active
link treatment: the inset accent bar (clipped into a hook by the corner
radius) became a soft azure fill (`--accent-tint`), with hover staying
neutral graphite.

- Stacked-layout (≤900px) chat fix: the log's `min-height` overflows its
  collapsed shell and paints over the composer; bound the log height at the
  single-column breakpoint so the textarea, mic, and Send stay visible
  (review H1).
- Gate the Chat voice controls on usability, not just provider selection:
  mic hidden without a configured ASR provider and disabled-with-hint when
  the worker is not running; speak-replies quick toggle requires
  `voice.enabled` too. This slice retained manual startup; Slice 13.10 later
  replaced that rule with settings-driven startup autoload (M1, M2).
- Close the speak-replies loop: auto-send `load` after a user-initiated
  Start of a first-party provider (or on first speak), so replies do not
  fail silently with `model_not_loaded` (M4).
- Make outcomes visible: per-role last-result readout from the request log,
  play the "Send test" clip through the lease-gated audio endpoint, and a
  selection-scoped status-bar voice dot only when voice is enabled and
  unhealthy (M3, M5).
- Polish: worker controls disabled while the section has unsaved changes,
  labeled controller readout at narrow widths, visible 30s recording cap
  (M6, L1, L3).

### Slice 13.9: Voice Playback And Reference Generation

Status: **complete**.

- A shell-owned TTS player follows backend request state until the worker's
  terminal timeout, survives route changes, serializes clips, reports media
  failures, and stops immediately with Emergency Stop. Browser-side 15/30-second
  deadlines no longer discard valid NeuTTS cold inference.
- Settings owns one coherent voice-status snapshot and presents active ASR and
  TTS work in one labeled queue with per-request cancellation. Role panels no
  longer duplicate the same request rows.
- A first-party Rust worker runs the pinned DistillNeuCodec ONNX encoder outside
  the pure-Go core. The source installer builds it, verifies both model files,
  and publishes it atomically with the NeuTTS runtime. The controller-only
  reference dialog now generates validated codes from a source WAV and exact
  transcript; manual pre-encoded NPY input remains under Advanced.
- Compatibility evidence: the encoder produced 373 valid codes from the 7.45 s
  Dave WAV in about 1.3 s, and the installed NeuTTS runner accepted those codes
  and emitted 106,560 PCM bytes.

### Slice 13.10: Persistent Accelerated NeuTTS And Startup Autoload

Status: **complete**.

- A first-party GPL-3.0-only Rust runner built against exact pinned
  `neutts-rs` keeps the backbone, codec, reference codes, and transcript loaded
  across requests. A bounded binary protocol carries readiness, PCM, completion,
  error, and cancellation frames; unload, shutdown, and Emergency Stop tear down
  the child. Legacy custom `stream_pcm` overrides retain one-shot compatibility.
- The source installer builds CPU or CUDA/WGPU according to the selected
  managed llama.cpp backend. The pinned CUDA patch explicitly sets
  all llama.cpp layers for offload. It provisions eSpeak NG 1.52 for the IPA
  NeuTTS expects; the inaccurate pure-Rust phonemizer is excluded. Schema-5
  manifests record protocol, acceleration, phonemizer identity, deterministic
  sampler seed, incremental overlap assembly, bounded cache limits, and
  checksums for the five CUDA llama/ggml DLLs, so the updater rebuilds older
  installs and refuses incomplete GPU packages.
- Measured on the RTX 5070 Ti development host, the old CPU one-shot path took
  127.27 s wall time and 90.86 s to first audio. The persistent GPU path loaded
  in 1.87 s, reached first audio in 1.01 s on its first request and 0.47 s warm,
  and preserved cancellation/recovery without model reload.
- At backend startup, enabled ASR autoloads when an input provider is selected;
  enabled TTS autoloads only when **Speak chat replies** is also on. Failures are
  logged and reflected in worker state without blocking the HTTP/UI startup.
  Runtime settings changes still require the visible Start action or an app
  restart, avoiding hidden process launches during a save.
- A clean `update.ps1 -Yes` run migrated the installed schema-2 CPU runtime to
  schema 3 CUDA/WGPU in 11 minutes 40 seconds, including an 8 minute 44 second
  native runner build. The installed voice tree is 2.007 GiB and records five
  checksum-verified CUDA llama/ggml DLLs. A follow-up update reused that runtime
  and rebuilt/relaunched the full app in 11.2 seconds.
- The production app autoloaded both configured roles to `running` / model
  `ready`. Two HTTP-bound TTS requests completed in 2.018 and 0.874 seconds,
  returned valid retained WAVs, and reused the same runner process. A visible
  Edge test then completed a 59,520-byte clip, returned the shared queue to zero,
  and logged no browser warnings or errors. The shell unlocks one persistent Web
  Audio context during a real pointer or keyboard gesture so asynchronous speech
  completion is not rejected by autoplay policy.
- Quality hardening compared the official Dave reference, direct codec
  reconstruction, generated speech, and Parakeet round trips. The reference and
  codec were valid; the old phonemizer dropped/mispronounced words and isolated
  codec chunks introduced discontinuities. System eSpeak plus Neuphonic's
  overlap-aware stream retained every substantive target word across four random
  controlled clips, with two exact sentence transcriptions. Subjective voice
  similarity still requires wider listener/reference acceptance under R17.
- Consistency/performance hardening found that upstream sampling selected a new
  random seed per request. A mixed corpus rejected seeds that truncated or
  garbled output and selected seed 3, which retained all target words. The
  runner now performs sample-identical incremental overlap-add and keeps an
  8-entry/8 MiB process-local exact-text PCM cache. A repeated 4.70 second clip
  fell from 1.91 seconds warm synthesis to a 0 ms byte-identical replay. Browser
  completion polling fell from 1000 to 250 ms; true incremental playback remains
  a separately tested contract change. A clean full-feature schema-4-to-5 update
  preserved the saved install choices and rebuilt in 10 minutes 56 seconds. In
  the relaunched production app, an uncached request reached `done` in 2.799
  seconds and its exact repeat in 34 ms with byte-identical retained WAVs and an
  empty terminal queue. A follow-up promotes the now user-proven sampling need
  to one collapsed Advanced control: fixed seed 3 remains the default, any
  unsigned 32-bit seed can be retained for a reference voice, **New seed** picks
  a different repeatable value, and **Varied** explicitly restores per-request
  randomness with the repeat cache disabled. These controls and the runtime
  were later removed by Slice 13.12.

### Slice 13.11: Voice Reliability Audit

Status: **complete** (#89).

- The core treats malformed worker output, missing/out-of-order audio frames,
  changing formats, invalid transcripts, and oversized retained audio as
  terminal protocol failures. Audio frames apply backpressure instead of being
  silently dropped, which prevents corrupted or slurred playback under bursty
  output.
- Cancellation is bound to the worker session that actually received a
  request. Queued cancellation no longer leaks unknown IDs into a worker, late
  persistent-runner cancellation cannot poison the next NeuTTS request, and
  every provider clears terminal cancellation state.
- Worker reconfiguration and start/stop/restart are serialized; crashes clear
  stale readiness and terminate the owned process tree. Provider URLs, response
  sizes, staged audio, reference WAVs, and encoder diagnostics are bounded and
  validated before crossing their trust boundaries.
- Managed Python server children use the same platform process-tree ownership
  as first-party workers, including a kill-on-close Windows job. Stopping the
  Qwen or Parakeet worker therefore cannot leave a real interpreter behind a
  terminated launcher. Faster Qwen's installer probe and runtime share an
  app-owned Numba cache instead of probing packaged dependency directories.
- Retained TTS audio covers the accepted core workload and is unaffected by ASR
  history, while per-clip and recent-request limits keep memory bounded.
- Automated coverage includes burst audio delivery, malformed protocol frames,
  lifecycle races, URL validation, persistent-runner cancellation, strict WAV
  framing, and provider response bounds. Real-device motion is unchanged.

### Slice 13.12: OpenAI-Compatible Local TTS Modules

Status: **implemented; release listening and performance acceptance open**.

- Remove the NeuTTS worker, Rust runner, reference-code generator, assets,
  installer coupling, provider fields, and UI. Legacy `neutts_air` settings
  migrate to voice output off rather than silently selecting a replacement.
- Add one pure-Go ADR 0003 adapter for OpenAI-compatible
  `POST /v1/audio/speech` services. It bounds text, errors, and retained audio;
  repairs streamed WAV length sentinels; redacts bearer keys; supports
  cancellation; and owns only direct child processes it starts.
- Offer Faster Qwen3-TTS as the NVIDIA/CUDA managed path, Chatterbox Turbo as
  the broader CPU/GPU fallback, and an external compatible endpoint. Provider,
  module root, model, voice, reference, health, port, device, and auto-launch
  settings remain backend-authoritative.
- Keep Faster Qwen sampling explicit and provider-scoped: fixed seed `1337` is
  the repeatable default, the GUI can save another unsigned seed or select
  per-request variation, and generic compatible endpoints never receive the
  extension. The app-owned launcher reseeds Python, NumPy, and Torch only while
  holding the pinned server's serialized inference lock, and consumes one short
  hidden warm-up before readiness so the first visible clip starts from the same
  initialized state as later requests. A text-proportional generation ceiling
  prevents a failed end-token sample from occupying the queue for minutes.
- Keep Python/PyTorch/model code out of the core. The main `install.ps1`
  decision tree and dedicated `install-tts-module.ps1` /
  `update-tts-module.ps1` entry points use isolated managed-Python `uv`
  environments, pinned upstream revisions, loopback-only configuration,
  explicit consent, plan-only operation, and the app CLI to persist settings.
  A selected path bootstraps every non-OS dependency; ordinary app updates
  validate and reuse the installed multi-gigabyte module. Faster Qwen reference
  WAV and transcript selection belongs to Settings > Voice: command-line
  installation leaves both empty, reports the installed runtime as needing
  configuration, and later updates preserve the GUI-owned values. Windows
  model downloads serialize Hugging Face cache finalization, retry transient
  failures, and retain completed files so standard accounts can resume without
  symlink privileges. Managed Faster Qwen startup resolves the installed cache
  revision to a verified local snapshot before launching under Hugging Face and
  Transformers offline modes, avoiding network metadata calls after install.
  Retries before module state is committed reuse the
  managed checkout, environment, installed packages, and model cache while
  preserving the checkout integrity gate for real source or unknown-file
  changes. Main-installer calls execute the TTS module scripts in a child
  Windows PowerShell process so their module initialization cannot mutate the
  active parent provisioner. Ordinary app updates refresh the small app-owned
  server launcher without reinstalling Python, packages, or model files.
- Release evidence must record cold/warm time to playable audio, listening
  quality across representative references, cancellation/recovery, browser
  playback in Firefox and Chromium, clean child teardown, and VRAM coexistence
  with the selected local LLM.

Each provider must include: setup documentation, load/unload behavior, status
diagnostics, queue/cancellation behavior, sentence-level streaming, and
failure messages that do not crash the core app. Keep TTS off the LLM's GPU
where practical.

UI rules learned from StrokeGPT-ReVibed:

- the routine voice settings surface stays minimal: provider, mode,
  transcript handling, model choice, one calibration/sensitivity path;
  recognition/tuning internals (beam size, VAD thresholds, noise floors) live
  in diagnostics until real-microphone testing proves users need them
- large model downloads are explicit UI actions with visible progress; no
  startup or status check downloads models
- recognized speech routes through the same chat/motion path as typed chat;
  voice never bypasses limits, smoothing, or stop
- hands-free or typed-chat mode-action permissions are off by default and
  per-mode
- physical Stop stays independent of recording/transcription/TTS latency

Secure-context constraint: browser microphone capture (and Web Bluetooth)
require HTTPS on non-localhost origins. Localhost use needs nothing. Phase 20
implements the HTTPS/account boundary with exact-IP SAN validation and an
operator-trusted CA, but automatic CA/Android trust support and real mobile
evidence remain open; backend support alone does not prove mobile voice (see
risk R18 and ADR 0017).

## Validation

Provider-specific tests plus the standard suite. The managed path still requires
manual checks with a real microphone: missing dependency reported clearly,
provider loads, cancellation works, queue depth is visible, the app survives
  provider failure, continuous segmented hands-free capture and hold-to-talk
  both work with default settings, and sensitivity/end-of-speech controls remain
  usable without exposing provider internals.

## Done Criteria

- ElevenLabs, Parakeet, managed Faster Qwen3-TTS/Chatterbox modules, and an
  external OpenAI-compatible TTS endpoint work behind the protocol. Optional
  Python runtimes remain isolated from the pure-Go core and normal install.
- Sentence streaming works; spoken text always matches displayed text.
- The default voice settings surface stays small.

## Out Of Scope

- embedding Python, Torch, or a native model runtime in the Go core
- background or unattended microphone auto-start without a visible user-owned
  capture session

# Phase 14: Pattern Library, Programs, And Authoring

Status: **complete** — merged 2026-07-11 (#52).

## Suggested `/goal`

`/goal Complete MagicHandy Phase 14: implement the motion pattern library, program/funscript import, pattern playback through the motion engine, an LLM curation contract, and a simplified authoring UI with sane simplification/interpolation.`

## Objective

Bring authored content into the new motion architecture without recreating the
old pattern playback pitfalls, and give the LLM a curation surface instead of
raw motion authoring.

## Scope

Implement:

- built-in pattern format, user pattern registry, program/funscript registry,
  import/export
- playback through the shared motion engine only (risk R14)
- **LLM curation contract**: the model selects
  `{pattern_id,speed_percent}` from enabled library entries. `pattern_id` is an
  opaque prompt handle resolved to a stable internal ID; names and tags describe
  shape/relative rhythm rather than absolute pace. The semantic speed-only path
  remains available when no pattern matches; disabled patterns are never
  selectable (tested)
- authoring canvas: freehand drawing with simplification and interpolation
  controls, preview from the backend sampler (never a client-side guess)
- import hygiene: strip long inactive gaps from video-synced funscripts when
  used as pattern examples — those gaps are media timing, not motion intent
- feedback (thumbs) that adjusts weights/enablement only visibly and
  reversibly; auto-disable is opt-in
- **training module**: the device auditions enabled patterns (including
  generated ones) and the user rates them; ratings feed the same visible
  weights; user patterns live as individual shareable files with
  import/export (browse-to-file)

Motion-feel requirements carried from StrokeGPT-ReVibed's June 2026
hardware iteration (`docs/legacy-parity-sweep-2026-07.md` §A — these were
paid for on a real device; do not rediscover them):

- patterns are authored on a 0–100 **relative span** and projected into the
  stroke window exactly once at dispatch (double projection collapses
  amplitude into twitches)
- generated catalog entries are **generated parametrically** with wall-clock
  acceleration and reversal-gap budgets enforced by the generator, not hand
  keyframes; user-tested stored-curve exceptions are explicitly tagged
  `curated` and still use normal runtime speed retiming plus the shared
  engine/envelope
- sampling is **time-parameterized monotone cubic** (PCHIP-style): C1 in
  wall time, no overshoot, zero-velocity reversals
- stored routine pattern cycles get a **~6.6 s authoring floor** (burst shapes
  exempt). Runtime playback preserves the curve's relative rhythm while
  normalizing total travel to requested speed and applying curve-specific
  acceleration/reversal safety floors
- mode planners (Freestyle, Autopilot) hold each applied target for at
  least the recent measured command latency plus padding (**latency-aware
  dwell floor**) so latency spikes never cause replace-thrash

Deeper editing (undo/redo history, mirror/repeat/variation transforms,
multi-pattern sequencing) is a stretch goal; sequencing belongs to the Phase
11 arrangement contract rather than a second mechanism.

## Validation

Standard suite plus manual: import, play, draw, simplify without flattening,
preview matches playback, LLM picks only enabled patterns.

Implementation evidence: unit/API/UI tests cover generated catalogs,
PCHIP sampling, acceleration/reversal budgets, relative projection, funscript
normalization, long-gap stripping, finite-program completion, controller
ownership, disabled-pattern rejection, curation fallback, feedback undo, and
backend previews. An early content slice expanded the catalog with 24 generated
patterns. Live device curation then retired six disabled loops whose
fixed-endpoint shallow strokes or repeated same-span strokes produced jittery
motion. Six complete-cycle replacements from distinct source fingerprints add
minimum-travel, amplitude-band, endpoint-diversity, and repetition checks on top
of the existing acceleration/reversal budgets. At that stage only those
replacements were experimental; later generated imports are accounted for
below. `Hard and Regular` and `playful jerk` user curves are promoted as
curated built-ins, while runtime speed retiming still applies. `playful jerk`
preserves its intentional imported holds; `Hard and Regular` preserves its
turning positions with velocity-balanced accent timing after normalized pace
made the original short return feel stationary. Idempotent seed reconciliation
removes the retired IDs, deduplicates only exact promoted curves, and preserves
user-renamed names, enablement, and weights without a schema migration.
Untouched legacy default names migrate to
the current shape-based labels. Inline rename updates any
pattern's display name while stable IDs and built-in curve content remain
immutable. Source filenames did not influence or enter pattern metadata. Only
transformed sparse curves are committed. Long imported loop cycles remain valid
above the 6.6-second
minimum; compact curves combine backend samples with saved knots, and the Import
tab reports the 255 essential-knot shape limit instead of imposing a duration
cap. The rendered React workspace was exercised at 1280 px and
390 px across Browse, Programs, Author, and Training with no horizontal
overflow; a mobile flex-shrink defect found during that pass was fixed. The
later Import tab has focused UI coverage for strict file validation,
action-snapped trimming, selection-length accuracy, zoom/pan independence, and
submitted payloads. Its integrated timeline was rendered at 1280x800 and
390x844 with fixed 44 px trim targets, no horizontal overflow, cursor-anchored
wheel zoom, horizontal timeline panning, a proportional draggable viewport
scrollbar, and an exact 4:15 / 16-knot end-to-end program import. A refreshed
complete five-tab rendered pass remains useful after future shared-shell changes.
The remaining manual evidence is the replacement-pattern feel check on the
real device, capped below 40% speed; synthetic tests cannot establish
physical feel. The six retired rows and two promoted user curves reflect prior
live curation, not a new automated hardware run.

A later 171-pattern generated import exposed a catalog-policy defect. A
35%-maximum trace selected a dense curve with 40 ms reversals even though the
semantic target itself was correctly clamped. The quality pass retained 59 and
dropped 112; nine retained curves clear the fitted-feel gate and 50 remain
experimental. No generated ID receives a timing or speed-limit exemption, and
all retained curves pass the ordinary catalog fitter. Stable filenames and IDs
remain for persistence, while model-facing names/tags describe geometry and
relative rhythm and prompts use opaque handles. Only the two canonical
hardware-promoted user patterns bypass authoring fit; only `playful jerk`
preserves exact imported timing, while `Hard and Regular` uses the shared
runtime-continuity gate. Normal runtime speed retiming still applies. Offline
generation has no live-app posting path, and the Go bulk-import utility requires
`-allow-experimental`.
Explicit user imports remain user data and continue through the shared engine.
Capped physical-feel checks for the retained generated catalog and the
accepted-calibration-offset startup acquisition remain open.

An alpha.32 installed-session trace later captured 15 identical Autopilot
startup failures with no dropped trace rows: the stationary Original Handy
reported 111.33 mm against a 5.00-102.83 mm full-stroke response, so the old 3%
calibration-excursion check rejected it at 108.7% and issued a fail-safe Stop on
every retry. The shared startup path now accepts only a bounded 10% initial
excursion, retains the raw position for a speed-bounded acquisition lead-in,
and still requires strict stationary 1% arrival before main playback. Larger
geometry opens a generation-bound autonomous circuit instead of retrying, while
transient failures remain retryable. The exact trace geometry is retained as a
two-Play startup/main regression; no post-change hardware motion was issued.

The current 81-pattern catalog uses normalized runtime speed semantics. The
planner measures loop travel and maps 1–100 through the selected Handy model's
published full travel and normal 32–400/450 mm/s range, with exact rendered-
curve acceleration and reversal floors. The resulting supported semantic
endpoints are 25.6–363.6 percentage-points per second.
This aligns the control with the familiar minimum-to-maximum manual velocity
envelope instead of treating the moderate authored `Stroke` pace as 100%.
Catalog authoring retains its quieter 3000%/s² and 450 ms quality gates; runtime
uses a separate bounded 7500%/s² and 100 ms envelope. Tests establish cross-
pattern equality at a shared speed, per-model 1/20/50/73/100 calibration,
and per-plan runtime bounds. Programs use direct clock scaling; media funscripts
remain media-clock-locked, while their optional rate limiter uses the same
calibrated percentage. The model contract advertises only `speed_percent`; the
retired `intensity` alias is accepted for old responses and immediately
normalized. Creative motion now separates outer geometry, a model-selected span
floor/profile, center/rhythm variation, pace, and decision horizon. Explicit
breathe/wander/contrast span envelopes are deterministic, loop-closed phrases
of at least about 30 seconds at maximum reference speed, but their local span
choices now change at roughly two-cycle cadence so that the long carrier does
not become a long same-length plateau. Seeded category blocks cover tight,
medium, and broad portions of the allowed band; center and leg timing use
separate correlated texture with a perceptual square-root response. Creative
true reversals now use monotone C2 quintic-Hermite easing with shared velocity
and acceleration at every knot, while stored patterns retain short
acceleration-budgeted guides. Creative adds an exact polynomial jerk-quality
envelope on top of the shared runtime acceleration limiter. A compact model
phrase may contain 2–4 semantic sections with 2–12 cycles each; the backend
expands them into one long loop with deterministic occurrence novelty rather
than queuing several commands. Whole-percent Creative wire fitting preserves
both position-at-time and time-at-position, so quantization cannot turn a short
eased stroke back into a linear chord. Legacy implicit span swell remains
compatible. Engine phase samples retain fractional authored time, and long-
curve retarget search scales with authored complexity. See
`docs/motion-calibration.md`.
The device-profile boundary is recorded in
`docs/decisions/0016-handy-model-speed-calibration.md`.

Interactive Creative validation now distinguishes a terse unsatisfied-result
correction from a refusal, carries the preceding user position request into
semantic validation, and checks claimed tip/base/full-length reach against the
effective outer geometry. Position-only corrections preserve pace, range
texture, variation, and horizon; unrelated model-emitted fields are treated as
unauthorized noise rather than expanding the prompt with edge-case scripts.
The reproduced recent correction sequence passed 9/9 managed-model decisions,
and the broader range/intent matrix passed 25/25 without constructing an engine
or transport.

The Motion change rate control is now a backend-owned numbered 1–8 scale. It
retains the existing level 1–7 windows, adds a tighter 8–16 second window at
level 8, defaults to the former Natural 20–60 second window at level 4, and
migrates legacy presets or a custom window to the nearest level. Creative
Autopilot clamps its model horizon
against that effective window rather than dormant custom fields. A focused
four-case local Ollama section/pace/correction matrix passes without an engine
or transport; matched real-device feel remains open.

The alpha.29 scheduler follow-up makes semantic phrase age observable without
making change deterministic. Autopilot now tracks elapsed time, autonomous
reconsiderations, and explicit consecutive holds against semantic geometry and
texture; speed, decision horizon, and backend phrase seeds do not reset that
clock. The model also sees its current horizon and the full existing envelope/
section contract. On the active Gemma llama.cpp model, short-age starts still
held 3/3 while otherwise identical long-age/six-hold starts updated 3/3. A
12-turn transport-free run yielded one hold, 11 semantic phrase changes, 11
range envelopes, four horizons, and no repair/fallback. No threshold forces a
change, and no new motion or transport path exists.

The alpha.30 output-fidelity follow-up corrects the compiled curve rather than
adding another model-facing motion rule set. Creative locally retimes each C2
interval to the selected Handy carriage-velocity calibration and exact shared
velocity/acceleration/jerk/reversal envelope, so one hard interval cannot
flatten the whole speed control. The final plan exposes a compact perceptual
summary; Autopilot uses that summary for accumulated phrase freshness and model
context, while pace remains independent. Breathe retains local stroke-length
movement, and autonomous semantically new single phrases advance a
deterministic texture seed. The existing `sections` schema is now the explicit
macro vocabulary for an ongoing multi-sequence direction, not a required
response to elapsed time.

Transport-free runs against the installed Gemma llama.cpp model produced 15/15
valid three-section decisions over three repeated sessions, compiled local
12-second CV/range floors remained above 9.5%/15.9 points, and an explicit hold
still won at max rate with a 180-second phrase age. Mode status now publishes
absolute backend deadlines and observation time; the UI interpolates and
reconciles those clocks without increasing global polling or owning scheduler
state. A 20-minute buildup advances 1% per 12 active seconds and remains frozen
during pause. All work remains inside the shared engine and existing transport
owners; matched real-device feel remains open.

The alpha.31 follow-up addresses the remaining autonomy and host-responsiveness
regressions observed in the installed Hei session. An enabled Autopilot is now
described as continuing bounded authorization rather than waiting for another
chat message, and the eight-level rate is a whole-phrase continuity bias. High
rate favors meaningful contrast in outer band, stroke envelope, texture, or
sections without forcing a change on any particular decision; explicit holds
still win. Perceptual comparison stays anchored to the last materially distinct
phrase so multiple smooth steps can accumulate into a real change without an
abrupt range jump. Recent autonomous speech is summarized as anti-repetition
context rather than a list of persona-specific lines.

The strict chat boundary now losslessly promotes a lone `sections` entry to the
equivalent single phrase, avoiding an otherwise deterministic repair call while
still rejecting conflicting or genuinely incomplete geometry. Managed
llama.cpp launches at low priority so CUDA prompt prefill yields to Stop, the app
shell, and displayed backend clocks. These changes add no motion path, sampler,
or transport authority. The active Gemma model passed the max-rate material-
change, explicit-hold, Hei speech-novelty, and full interactive matrices without
an engine or transport; matched real-device feel remains open.

The alpha.34 follow-up makes the same autonomy contract system-authoritative:
enabling Autopilot and choosing its bounded controls is the ongoing user request,
so a hidden motion turn is not misread as unauthorized escalation merely because
chat is quiet. Creative decisions receive the compiled current band plus four
recent compiled bands as observations, name a short destination intent before
geometry, and sample more broadly as Motion change rate rises. Cosmetic geometry
updates become honest holds (or retain a simultaneous pace change without the
cosmetic geometry); levels 6–8 receive one non-prescriptive quality retry that
may still choose `none`. The aggregate admission gate still rejects nearby
scalar nudges but no longer suppresses a compiled near-full expansion. Wander's
smooth broad phase now approaches the selected outer span more often without
endpoint pinning or sample noise. Spoken check-ins use an independent moderate
sampling temperature so their language can vary without inheriting the motion
rate.

The same follow-up closes the live Pause/recovery race. The mode manager latches
user pause intent before the transport Stop round-trip and cancels in-flight
autonomous work, so the transient `running=false, paused=false` snapshot cannot
enter recovery Start. Deadlines, phase, and the remaining sway schedule stay
preserved until a successful explicit Resume. Stop remains the independent
safety path. Repeated transport-free runs on the active installed Gemma model
cover localized-to-near-full range evolution without a fixed broad-range target;
matched-device feel and capped Pause/Resume/Stop confirmation remain open.

The alpha.35 fluidity follow-up keeps that semantic phrase and the 750 ms C2
handoff unchanged while correcting its whole-percent wire representation.
Generated transition windows now receive the same stationary-edge cleanup as
steady Creative frames, and each append removes replaceable leading points that
repeat the immutable previous wire tail. Authored transition boundaries and the
fitted coverage endpoint remain protected. The reported Wander seed and speed
handoff reproduce both regressions without a transport; a subsequent
user-driven current-source Cloud trace contained no rounded duplicate edge.
Subjective matched-device feel remains open.

The 2026-08-23 effective-pace follow-up corrects another compiler-level
mismatch without adding model instructions. Creative percentages now request
calibrated mean travel rather than using the same number as an eased curve's
instantaneous crest. A geometry-stable C2 reversal profile stays quiet on short
strokes and gains a smooth cruise-like body on long strokes. The retimer derives
one device/safety floor per phrase, distributes the requested clock above those
floors, and removes only Creative's inherited 500 ms catalog floor; absolute
device velocity, acceleration, jerk, reversal spacing, shared sampling, and Stop
remain unchanged. Backend snapshots and the Chat status show effective versus
requested pace and active limiter reasons. Stop also persists only that run's
sanitized trace, bounded to 128 rows/1 MiB, so Diagnostics can export the last
stopped run after restart without making trace I/O part of the safety result.

Creative is now the default for fresh and pre-selector settings documents;
explicit Pattern Library and Off choices persist. The six canonical built-ins
disabled in the user's installed alpha.28 profile are retired from the active
catalog. Startup reconciliation deletes only `origin = 'builtin'` rows for
those IDs, so user-authored content remains untouched.

Alpha.25 closes the reproduced Creative-plan crash: final center/span projection
clamps floating-point endpoint overshoot before strict validation, compilation
errors remain attached to the plan, and the engine rejects them before sampling
or transport dispatch on Start, Resume, retarget, and settings refresh. A
zero-value curve is a stationary diagnostic fallback rather than a process
panic. The 96% full-span regression and all 101 variation values run through
the same shared planner for all three Handy profiles.

A 2026-07-20 motion-path audit closed additional engine-level jitter sources:
buffered frames now preserve authored knots through a bounded adaptive sampler,
loop PCHIP carries velocity through non-reversing seams, rapid <=2% reversal
chatter is removed without flattening slow subtle motion, and active retargets
use a 750 ms C1 continuity blend. Pattern imports require 5% source span before
relative normalization; finite programs remain exact. Cloud keeps its required
whole-percent API encoding but declares that resolution so the engine can
remove bounded rounded plateaus. That audit's claim that Bluetooth had a
0..1000 field was incorrect; the September 20 review corrects its encoding and
advertised sampling resolution to integer percent. Unused raw Cloud/Bluetooth
stroke/add/play HTTP routes were removed to enforce the single motion path. See
`docs/motion-pathway-review-2026-07-20.md`. Matched below-40% physical-feel and
buffered-envelope refresh checks remain manual evidence.

A 2026-07-21 trace follow-up identified transport starvation beyond curve
quality: Cloud acknowledgements sometimes arrived after the previously emitted
tail, while API v3 HTTP 200 error envelopes were counted as successful adds.
Cloud now declares a 1.5-second minimum accepted lead; startup reaches it before
Play, active checks include one dispatch interval and use the actual emitted
tail, and rejected envelopes do not advance stream indexes. The current Handy
was offline for the post-fix check, so the below-40% physical-feel gate remains
open rather than inferred from automated tests.

## Done Criteria

- Authored content routes through the shared motion engine.
- Drawn patterns are sparse, editable, and interpolated.
- Programs are not confused with short loop patterns.
- The curation contract works with a visible fallback.

## Out Of Scope

- mirroring complete source libraries or retaining source paths and filenames
  in built-in metadata

# Phase 14B: Intiface Dispatch Owner

Status: implemented with automated contract, API, lifecycle, and UI coverage.
Matched Handy paths passed before the deadline-driven asynchronous-ACK pacer;
the revised pacer still needs a `motion_trace.v3` matched hardware run and
subjective feel confirmation.
Decision and schema evaluation recorded in
[ADR 0010](docs/decisions/0010-transport-neutral-frames-intiface.md), which
revises ADR 0006's HSP-only dispatch-owner scope and resolves
`docs/lso-merge-alternatives.md` Decision 2 as a first-class owner.

## Suggested `/goal`

`/goal Complete MagicHandy Phase 14B: neutralize the transport frame contract per ADR 0010, then implement the Intiface/Buttplug dispatch owner with the same safety, diagnostics, and consistency obligations as the Handy owners.`

## Objective

Drive Intiface Central-managed devices from the same motion engine, with
output that feels the same as the Handy paths because every owner consumes
the identical timed-point frame under tested, owner-agnostic obligations.

## Schema Verdict (from ADR 0010)

The motion handling schema needs **no structural change**: the engine's
absolute-time, absolute-position (0–100 relative span) timed-point stream is
already the right common denominator for browser Bluetooth, Intiface, and
the Handy v3 API. Two modest modifications ship with this phase:

- rename the `transport` contract's HSP-flavored names to transport-neutral
  ones (`AppendPoints`/`Play`, kinds `points_add`/`points_play`); HSP stays
  the name of the Handy *encoding*, not of the frame
- widen sample/point positions from `int` to `float64` (content and PCHIP
  sampling are already float); owners quantize at encode time — the Handy to
  whole percent, Buttplug to 0..1 floats

## Slices

- **14B.0 — contract neutralization.** The renames and float positions,
  plus the owner-agnostic contract suite: the HSP invariant tests
  generalize so every dispatch owner is tested for exactly-once window
  projection, exactly-once reverse mapping, stop preemption, honest health
  reporting, and no resampling/reshaping of the frame.
- **14B.1 — Buttplug client and owner.** Pure-Go websocket client
  (`github.com/coder/websocket`) speaking Buttplug spec v3 against a
  user-run Intiface Central (default `ws://127.0.0.1:12345`, configurable):
  handshake, ping keepalive (a safety feature — the server stops devices
  when the client dies), device list and single linear-actuator selection,
  the immediate-mode pacer that converts point pairs into absolute-deadline
  `LinearCmd`s with host-side window projection, asynchronous bounded ACK
  correlation, startup anchoring, stale-frame suppression, `StopDeviceCmd` on
  Stop with pacer flush, underrun detection reported as honest playback state,
  and paced-wire diagnostics. Settings gain the `intiface` dispatch owner
  and server address; owner-switch stops the old owner first, like today.
- **14B.2 — validation and docs.** A fake Buttplug server drives the unit
  and lifecycle suites (goleak-gated, Stop/owner-switch gates extended);
  live validation runs the same Handy through all three paths — Cloud REST,
  browser Bluetooth, and Intiface — as a direct like-for-like consistency
  measurement, plus one non-Handy Buttplug device if available. Setup and
  the capability boundary are documented (`docs/intiface.md`).

Phase 14B landed independently. Future LSO integration must reuse this contract
and owner instead of adding a parallel Buttplug implementation (R20).

## Out Of Scope

- vibration/rotation devices (`ScalarCmd`/`RotateCmd` mapping) — a later
  slice once linear output is proven
- multiple simultaneous devices
- running or bundling Intiface Central itself; the user operates it

## Done Criteria

- The owner-agnostic contract suite passes for all three owners.
- Stop, pause/resume, quick-settings refresh, and owner-switch behave
  identically over Intiface (same invariants, same traces).
- The same pattern played over Cloud REST and Intiface on the same Handy is
  indistinguishable in feel at matched latency (manual evidence, like the
  Phase 14 feel check).

## Implementation Evidence

- The neutral `AppendPoints`/`Play` contract and float positions are used by
  the engine and all owners; Handy quantization occurs only at its encoding
  boundaries.
- `TestTransportOwnersPreserveNeutralFrameContract` runs one fractional frame
  through Cloud REST, browser Bluetooth, and Intiface and checks exactly-once
  window/reverse mapping plus unchanged point timing/count.
- `TestTransportOwnersStopPreemptionContract` runs the same Stop-ordering
  invariant against all three owners and rejects motion emitted after Stop.
- The fake Buttplug v3 server covers handshake, ping failure, discovery,
  selection, startup anchoring, delayed/missing/rejected ACKs, stop/close
  preemption, queue/ACK bounds, late/expired coalescing, timing capabilities,
  underrun, and paced-wire diagnostics. HTTP integration covers
  connect/select/dispatch/export/disconnect.
- The React route covers saved-address gating, connect/disconnect, scanning,
  and one linear-actuator selection without constructing transport payloads.
- A 2026-07-12 Intiface Central session discovered `The Handy (FW4+)` and ran
  the shared stroke pattern at 20% through Start, Pause, phase-preserving
  Resume, a live 30–70% reverse refresh, and Stop. Nineteen trace rows had no
  failed result or starvation. Repeated idle Stop produced distinct successful
  commands, and disconnect recorded its close-time Stop. See `docs/intiface.md`.
- A matched Cloud REST run used the same 20% cap, pattern, Pause/Resume, and
  live 30–70% reverse refresh. Its 23 trace rows contained 19 successful
  transport results and no starvation. Pause, active Stop, and repeated-idle
  Stop were distinct successful deliveries at 317, 311, and 310 ms.
- The old live run predates the deadline-driven asynchronous-ACK pacer and only
  measured queue admission. A new `motion_trace.v3` matched run and subjective
  feel confirmation are required. No non-Handy linear device was available, so
  that conditional run remains unperformed.

# Phase 14C: Floating Connection Manager

Status: implemented with provider-state, interaction, responsive, and rendered
coverage.

The shell owns one connection manager on every route. Its compact trigger lives
at the far right of the top bar and opens a floating panel directly below it.
The panel renders only the saved dispatch owner's live actions (Cloud
Check/Connect/Disconnect, browser Bluetooth, or Intiface
connect/discover/select); credentials and addresses remain in routed Settings
except for a compact, write-only Cloud connection-key row. Cloud Check remains
non-motion and diagnostic-only. Disconnect closes runtime command admission
before stopping active work, while Connect reopens it only after a successful
HSP probe. Emergency Stop remains able to reach Cloud after release. The Cloud
surface also identifies the active bundled or developer API v3 ID source. Speed
and stroke limits moved from Chat into this
manager and still use the semantic immediate-apply API. Reverse direction and
motion style remain in Chat as motion behavior.

The connection state is a flat vector status strip: three signal arcs above
the Handy-inspired capsule, shorter domed body, LED, and square marker. The arcs
stagger in the accent hue while connecting and turn green when connected.
Disconnected shows no signal and a red square; only a failed connection attempt
adds a briefly shaking red X. The 2026-10-09 Graphite refactor removed the
earlier generated conductor-hand bitmap (about 444 KB) from the shipped UI.
`docs/connection-artwork.md` preserves the construction, state, and refactor
details.
Reduced-motion users get static state feedback. The non-modal disclosure
restores focus on close, leaves Escape to Stop, and clears the reserved mobile
Stop/footer region.

The shared motion visualizer now uses a compact vertical Handy 2-inspired body
and sleeve in both top-bar and Chat forms. It displays the configured stroke
envelope and moves from the backend's commanded position estimate; the detailed
form also exposes state, target speed, and active target without becoming a
control.

Validation: the current source has 52 React test cases plus typecheck/build. The
recorded 1280×800 and 390×844 rendered checks cover the initial Phase 14C state;
PR #63 changed visible controls and the visualizer afterward, so a current-build
rendered QA refresh remains open.

# Phase 15: Migration From StrokeGPT-ReVibed

## Status: Undecided — may not be built

Whether MagicHandy ships an STGPT-RV importer at all is an **open decision**, not
just pending work. It is a one-time convenience (settings are few and
patterns/programs already import through the normal library path), STGPT-RV is a
live upstream with evolving formats, and the LSO merge may change what
"migration" means. Rationale and the decision framing live in
[docs/parity-with-stgpt-rv.md](docs/parity-with-stgpt-rv.md) ("Migration
importer — Undecided"). The scope below is kept ready so that *if* the decision
is "build it" the work is executable; if the decision is "won't build", close
this phase and the parity row as Rejected with that reason. The dependent Phase
16.3 in-wizard porting step inherits this undecided status.

## Suggested `/goal`

`/goal Complete MagicHandy Phase 15: implement import tools for StrokeGPT-ReVibed settings, memories, prompt sets, motion patterns, and programs, with dry-run mode, a compatibility report, and tests.`

## Objective

Let users migrate without manually copying files or guessing what carried over.

## Scope

Import for `my_settings.json`, memories, prompt sets, motion patterns,
programs/funscripts, and selected safe assets. Include dry-run mode, a
compatibility report, an unsupported-field report, and non-destructive
behavior. Secrets (connection key, API keys) are imported into the redacted
settings store, never echoed in the report.

Personalization carried from the legacy notes
(`docs/legacy-parity-sweep-2026-07.md` §G):

- legacy personas map onto prompt sets; the GLaDOS persona ships as an
  importable example, not a bundled default
- an optional user identity/interest selector (self-ID, interests, custom
  entries) feeds the prompt/memory system — off by default, stored locally
  like all personal data, editable and removable like any memory

## Validation

Standard suite plus manual import of a real settings file; representative
fixtures cover old and current StrokeGPT-ReVibed formats.

## Done Criteria

- Migration is non-destructive with a clear report and tested fixtures.

## Out Of Scope

- exact behavioral parity for every legacy setting

# Phase 16: Packaging And Release Pipeline

## Suggested `/goal`

`/goal Complete MagicHandy Phase 16: create Windows release packaging — portable zip plus a setup binary that launches the in-app first-run wizard — with version metadata, file logging, release docs, and decision records for signing, auto-update, and LAN/HTTPS exposure.`

## Objective

Make MagicHandy distributable as a core binary app that a non-developer can
install and configure through one embedded GUI. The setup EXE and portable ZIP
must run the core without a source toolchain. Optional managed runtimes may add
their own explicit dependencies; existing Ollama/external providers and skip
paths must remain available.

Status 2026-08-02: **corrective alpha implemented; broader acceptance in progress**.
The unsigned portable/setup artifacts, read-only PR packaging, tag-gated release
publication, fresh-store detection, eight-step `#/setup` route with account
access opt-in, one optional
llama.cpp/Parakeet/TTS install-plan endpoint, and GUI-delegating source
install/update scripts are implemented. Versioned builds also implement
cached latest-stable GitHub release discovery, an automatic/manual preference,
and a notification plus explicit release-page handoff; this is not an artifact
download or auto-update path. A local packaged acceptance run verified manifest
and outer hashes, custom and Program Files installs, destination/shortcut/ARP
metadata, active-process over-install, explicit retention, bounded clean purge,
and fresh reinstall state. The first unsigned Windows prerelease is
`v0.1.0-alpha.1`; `v0.1.0-alpha.2` replaces its managed llama.cpp source-build
failure surface with verified upstream CPU/CUDA bundles. Broader clean-machine
acceptance of voice components, signing, and final budget evidence remain open.
Curated model downloads passed a live registry download with cancel and resume
(ADR 0034).

Delivered ahead of this phase (#55, #56, #61, #62, #64, #65): the
model-manager foundation now
owns schema v9 inventory, managed GGUF storage, standalone/Ollama import,
ID-based selection, and the Model UI. The app also owns a pinned verified-release
lifecycle for llama.cpp on Windows/amd64, including CPU/CUDA choice, install
status, cancellation, manifest validation, and installer opt-out for existing
Ollama users. Managed llama.cpp remains the Recommended fresh-setup default;
Ollama is never selected implicitly and is presented as the existing-runtime,
lower-disk alternative. Compatible Ollama-library GGUF files can be scanned and
explicitly copied into the managed store from the setup model picker. CPU uses
an approximately 18 MiB official archive. CUDA uses checksum-pinned CUDA 12.4
runner/runtime archives, approximately 615 MiB compressed and 1.1 GiB installed,
with only a compatible NVIDIA driver. The source installer can bootstrap
WinGet/Go/Git, build all first-party workers, persist non-secret choices, and reuse them from a
fast-forward-only updater. The installer/update reliability pass additionally
enforces typed closed-schema choices, coherent rollback-capable binary builds,
inner-hash verification for the pinned Parakeet runner, stable delegated state
paths, and generated-launcher ownership. The source flow can still apply
app/chat locales and explicit unattended choices, migrates saved installer
state, and provides `change-language.ps1` as a native-name recovery path. Its
plain path now builds only the core and opens the GUI instead of asking the
same product questions in PowerShell. Managed Faster Qwen3-TTS and Chatterbox
bootstrap uv and module-compatible Python/PyTorch environments behind explicit
GUI or unattended actions. A PowerShell-only bootstrap installs Git before
cloning on an otherwise clean Windows host.
The command-line flow installs Faster Qwen without reference prompts; the GUI
owns its reference WAV and exact transcript. Managed TTS setup clears obsolete
worker overrides and verifies its Python, upstream server, adapter, and model or
voice files against the runtime readiness contract before reporting success.
Phase 16 still owns broader clean-machine voice acceptance. Curated
checksum-pinned model downloads and GPU-fit recommendations shipped with the
setup streamlining work: a seven-step wizard whose Chat AI step merges engine
and model, keeps the engine when the model is added later, asks for the Handy
model on the Device step, folds remote access away, and can turn a ready voice
on after installation (ADR 0034, [setup-wizard-design.md](docs/setup-wizard-design.md)).
The 2026-09-30 evaluation added a measured E4B QAT build, so 6 to 8 GB cards now
get a recommendation. It also added the model test and known template fixes
(ADR 0035), release-pinned runtime updates with notifications (ADR 0036), and
Easy setup (ADR 0037). Easy setup assesses the computer and asks only for
explicitness, voice output and voice input.
The 2026-10-05 amendment prefers Qwen3-TTS when the combined chat/voice VRAM
allowance fits, exposes both modules with tradeoffs, and allows a manual Qwen
choice with an insufficient/unknown-memory warning. Backend estimates describe
the model actually selected, and Chatterbox can fall back to CPU (ADR 0037).
Both setup paths offer an inline Qwen WAV/transcript guide with explicit defer,
bounded backend validation and a server-side speech-enablement gate. A consultation
with Claude Opus 5.5 kept this within the existing four-step Easy flow.

**GUI installer decision** (ADR 0011; evaluation in
[docs/gui-installer.md](docs/gui-installer.md)): the heavily interactive
setup surface is the app itself — a first-run onboarding wizard (`#/setup`)
in the embedded React UI orchestrating the existing build/import/provision
APIs — delivered by a thin Inno Setup binary that handles only install
directory, shortcuts, the uninstall entry, explicit default-data retain/purge,
and launching the app into setup. Native installer
frameworks and dedicated Electron/Tauri installer apps were evaluated and
rejected for the interactive surface; the portable zip stays as the second
artifact.

## Scope

Implement, as slices:

- **16.0 — release plumbing (implemented; first alpha published)**: versioned pure-Go
  Windows core and worker builds, one staged payload, portable ZIP, exact-source
  notice, GPL license, per-file manifest, outer SHA-256 sums, and an
  read-only PR artifacts and SemVer-tag publication after release-owned quality
  gates. Checksum-pinned official CPU/CUDA llama.cpp bundles are implemented and
  remain separate explicit downloads rather than inflating the core artifact.
- **16.1 — Windows setup binary (implemented and lifecycle-tested)**: Inno Setup script compiled in CI
  (build-time-only dependency), Start Menu/desktop shortcuts, Add/Remove
  Programs uninstall with explicit default-data retention/purge, silent-install
  flags, over-install upgrades, finish page launching first-run setup
- **16.2 — first-run onboarding wizard (implemented, acceptance open)**
  (`#/setup`, re-runnable from Settings): UI/chat language → device → LLM
  runtime (Recommended verified managed release, explicit existing Ollama,
  external URL, or skip) → LLM model (GGUF import, explicit copy from an
  existing Ollama library, Ollama daemon model, external ID, or skip) →
  optional voice selection (Parakeet runner+model, Faster Qwen3-TTS or
  Chatterbox module installation, or an external compatible endpoint) → one
  backend-owned installation/progress/terminal page → finish. ElevenLabs and
  detailed reference/tuning remain in Settings > Voice; all large runtime and
  model work remains size/license-visible before the plan starts.
  Every optional feature is skippable before installation; each decision uses
  the existing settings/API surface, never a second implementation. The user
  decision tree, screen design, and branding slots are specified in
  `docs/setup-wizard-design.md` (wireframe: `docs/setup-wizard-sketch.svg`);
  the app icon and Inno banner slots there are inputs to slice 16.1
- **16.2B — update discovery (implemented, acceptance open)**: versioned builds
  query the canonical GitHub Release list through a bounded backend client,
  select the highest semantic version compatible with the stable or progressive
  alpha/beta/RC channel, cache and conditionally revalidate the result, and
  create one notification per release. General settings owns the
  automatic/manual preference and explicit check. Downloading or applying an
  artifact remains outside this slice; see `docs/update-checks.md` and ADR 0013
- **16.3 — StrokeGPT-ReVibed porting step** *(undecided; gated on Phase 15)*:
  the wizard surfaces the Phase 15 importer — install-location detection,
  dry-run preview with the compatibility report, per-category opt-in,
  non-destructive import. Exists only if the undecided Phase 15 importer is
  built (see its status note above)
- preserve current structured file logging and print the local URL prominently
- keep binding to localhost by default; Phase 20's separate opt-in LAN mode
  requires exact-address HTTPS and accounts and still must not be port-forwarded
- decision docs: ADR 0013 records unsigned artifact labeling, explicit
  over-install updates, optional worker/runtime separation, deferred WebView2,
  and explicit bounded uninstall cleanup. ADR 0017 supersedes its loopback-only
  exposure deferral with a fail-closed, opt-in LAN HTTPS/account policy
- check the binary-size (<30 MB) and cold-start (<500 ms) budgets from
  `docs/goals-and-guardrails.md` (the setup binary is a separate artifact
  with its own small overhead; the core binary budget is unchanged)

## Validation

Standard suite plus: verify every manifest and outer checksum; unzip and run the
portable payload; silently install/version-check/uninstall the setup EXE;
confirm config/data placement, explicit retention, purge, and fresh reinstall;
exercise an over-install
while the old core is running and confirm settings survive; exercise fresh/existing
setup entry, cancellation, and optional module retry. A machine without
Go/Git/CMake/Visual Studio must run the packaged core. Managed llama.cpp must
install and probe CPU/CUDA bundles without those tools or the CUDA Toolkit.

## Done Criteria

- A user can install and run the core without Go, Node, Python, or a compiler.
- Setup and portable artifacts share one payload, license, source notice, and
  verified manifest; the PR workflow cannot publish, while a validated tag on
  `main` can publish only after release gates pass.
- GUI and unattended paths can provision optional ASR/TTS modules, while
  skipped or failed modules leave the core usable.
- Source install/update and Windows package builds remain functional.
- Clean-machine, visual, budget, and optional-module acceptance is recorded.

## Out Of Scope

- production code signing unless credentials/process already exist
- automatic update download/application unless explicitly approved (read-only
  release discovery is implemented in 16.2B)

# Phase 17: Parity Review And Default-App Decision

## Suggested `/goal`

`/goal Complete MagicHandy Phase 17: compare MagicHandy against StrokeGPT-ReVibed, document remaining gaps, run real-device and packaging checks, and recommend whether MagicHandy becomes the default app.`

## Objective

Make an explicit product decision instead of allowing the rewrite to drift
indefinitely.

## Scope

Review motion reliability, transport diagnostics, chat, modes, voice status,
settings coverage, migration coverage, packaging quality, and known gaps.
Walk the Functional Parity Baseline in `docs/ui-design.md` row by row; any
still-open row is either closed, explicitly accepted, or becomes an issue.
Also decide on deferred product questions: device profiles (Handy 1 vs
Handy 2 speed behavior; Handy 2 Pro overclock only with documented limits),
and which post-parity backlog items are worth scheduling.

Produce `docs/parity-review.md`, `docs/default-app-readiness.md`, GitHub
issues for remaining gaps, and a recommendation: default, continue parallel,
freeze, or backport/abandon.

## Done Criteria

- Gaps are explicit; the recommendation is concrete.
- If ready, criteria for freezing StrokeGPT-ReVibed are documented.

## Out Of Scope

- fixing every gap discovered during review

# Phase 18: Video Library And Synced Funscript Playback

## Suggested `/goal`

`/goal Complete MagicHandy Phase 18 M3 from docs/video-playback.md: measure paired-video alignment on the real Handy at a capped speed, tune only from trace evidence, and finish the accepted playback polish.`

Status: **M0-M2 implemented; M3 hardware acceptance in progress (2026-07-22).**

## Objective

A first-class Videos page with a searchable local catalog; a funscript with the exact
same base name as a video plays in time with it through the one motion
engine; the OSD carries a hideable compact position trace with a separate
single-hue activity rail; library locations and scan policy are consolidated in
Settings; ongoing scans and media jobs remain visible in the shell notification
center.

## Scope

Designed in full in [docs/video-playback.md](docs/video-playback.md),
including the architecture (`internal/media`, media never imports transport,
the shared engine's finite linear media target), the schema v11 catalog, the
bounded manual/opt-in-startup scanner with complete-root cleanup safety, the
video-clock-master sync session with calibrated
and confirmed-drift detection, the design-system intensity ramp, and safety
inheritance (authored media timing and position by default, optional semantic
speed cap with active-run Stop/re-arm, bounded startup acquisition,
waiting/decode-failure Stop, monotonic per-player session fencing, Stop
unconditional, controller lease, read-only spectators). Implementation is
sliced M0 (catalog foundation, implemented) → M1 (paired-script timeline,
implemented) → M2 (synchronized motion, implemented) → M3 (hardware
acceptance + polish). Buffered queues are stopped and re-armed at every media
discontinuity; no phase jump or second motion path was added. M0 also reuses
the plain video player in an optional funscript import modal, directly above
the existing shared trim timeline; that preview remains motion-free.

This phase supersedes the feature-ideas "video sync player" non-goal by
explicit direction (2026-07-19); the non-goal's concerns are carried as
guardrails (no transcoding, no media management, no new motion pathway).
ADR 0032 later allowed hand curation in the catalog and a phone remote that
drives the desktop's own player. ADR 0033 moves that remote to a separate port
with a restricted API, phone/desktop layouts, and schema v29 account/session
interface scopes. Remote-only operators require explicit delegation to the
granting administrator's desktop. See the
[capability and account review](docs/remote-access-review-2026-09-29.md).

## Done Criteria

- M2's integration gate is green: the real engine over the fake transport
  covers play/heartbeat/seek/pause/resume/stall/end/timeout/Stop fencing and
  closed-session request reordering with one transport Play per explicit arm
  and no heartbeat restart.
- M3 has objective Cloud evidence for startup, deep buffering, sixteen stable
  heartbeats with 1 ms calibrated drift, and seek/re-arm. Subjective continuity
  after removing center-amplitude scaling, plus equivalent supported-owner
  evidence, remains required before the phase is complete.

## Out Of Scope

- transcoding or codec bundling (`.mkv` excluded), external players, media
  management beyond ADR 0032's hand curation, multi-axis funscript variants,
  network exposure

# Phase 20: Authenticated LAN HTTPS, Accounts, And Account GUI

## Goals

`/goal Design and implement HTTPS support plus the backend foundation for user accounts in MagicHandy, without adding account GUI; update the architecture and security docs, preserve Stop/controller invariants, validate the pure-Go build, and leave a reviewable app.`

Foundation status: **implemented 2026-08-28.**

`/goal Design and implement MagicHandy's user-account GUI and installer account setup flow on top of the published HTTPS/account backend: let installers opt into password-protected access and create the initial administrator safely; add backend-authoritative login, session, account-management, and logout UI without exposing secrets or blocking Emergency Stop; match the existing steel-azure visual system, update plans/docs/risks/localization, validate Go/frontend/installer gates, and leave a reviewable running app with a verified working LLM.`

GUI status: **implemented 2026-08-28; automatic certificate
lifecycle, link invitation/control grants, formal security review, and real
mobile acceptance remain open.** Design and operator workflow:
[docs/https-and-accounts.md](docs/https-and-accounts.md) and
[docs/account-gui-design.md](docs/account-gui-design.md). Decisions:
[ADR 0017](docs/decisions/0017-authenticated-lan-https.md) and
[ADR 0018](docs/decisions/0018-account-gui-and-control-context.md).

## Objective

Permit deliberate LAN secure-context use without weakening the trusted
loopback default, and establish one backend-authoritative identity/session
domain consumed by the permanent GUI. Accounts gate entry to the app; the
controller lease continues to gate which authenticated browser can command the
device. Existing installation data remains shared rather than silently becoming
multi-tenant.

## Implemented Scope

- unchanged default `http://127.0.0.1`; optional `-require-auth` on loopback
- `-tls-cert` + `-tls-key` HTTPS startup with TLS 1.2 minimum, pre-serve
  certificate/key/time/SAN validation, and no insecure verification bypass
- LAN binds only to one exact private/link-local IP; wildcard, hostname,
  public-address, HTTP, missing-account, expired-cert, and SAN-mismatch cases
  fail before serving
- schema v18 `user_accounts` and `user_sessions` tables in the process-owned
  SQLite database, including unique normalized usernames, `admin`/`operator`
  roles, disabled state, token-digest sessions, indexes, and foreign keys
- Argon2id password hashes with bounded PHC parsing, unique salts, generic
  credential errors, an eight-Unicode-character minimum plus 1024-byte maximum,
  independent bounded IP/username login throttles, and no credential logging or
  readback
- one-time loopback bootstrap; JSON login/logout/status; administrator-only
  create/list/password/disable endpoints; password/disable session revocation;
  last-enabled-admin protection
- creating the first account durably enables authentication on loopback and
  flips the running middleware immediately; the public SPA shell renders JSON
  login while private APIs stay protected, and the Basic bridge is retired
- host-only HttpOnly SameSite-Strict sessions, `Secure`/`__Host-` on HTTPS,
  absolute and idle expiry, bounded per-user session count, and non-cacheable
  API/auth responses
- schema v19 profile-image metadata, directional pending/active/revoked account
  links, and optional per-session control context; Self is the new-session
  default and no current motion API consumes a linked context
- browser-resized and server-validated private JPEG profile images with atomic
  app-data files, cache stamps, visibility checks, reconciliation, and monogram
  fallback
- React login/logout and `401` expiry recovery; Settings > Access for own
  profile/password plus administrator account create/reset/enable/disable;
  every new-password surface shares live accessible match/mismatch feedback
- an eight-step installer-owned app wizard whose Access step defaults to local
  no-login or creates the first administrator directly; Inno Setup never
  receives credentials, protected completion revokes its temporary bootstrap
  session and requires an ordinary password login, and account setup never
  enables LAN by itself
- compact shell control-profile disclosure showing Self and backend-authorized
  active linked accounts while remaining separate from login role and the
  stop-first single-controller lease
- exact same-origin/allowed-Host browser checks in LAN mode; the native server
  path picker remains loopback-only
- authentication-independent `POST /api/motion/stop`, while all start,
  retarget, configuration, private reads, and controller takeover stay behind
  authentication and the existing lease

## Validation

- migration and schema-shape tests from v17 through v19
- password hash/salt/parameter-bound, account lifecycle, role, session
  digest/expiry/revocation, and last-admin tests
- HTTP bootstrap locality, cookie flags, JSON login, generic login failure,
  throttling, role authorization, exact-origin, profile visibility, linked
  control-context rejection, and expired-login Stop tests
- frontend localization/type checks and focused tests for setup bootstrap,
  login, `401` recovery, profile rendering, account management, and per-session
  control selection
- startup matrix for loopback/LAN, wildcard/private/public addresses, missing
  account, incomplete TLS pair, expiration, and exact SAN
- standard Go/frontend/pure-Go build gates and binary-size remeasurement

## Follow-up / Out Of Scope

The [robust LAN/WAN control checklist](docs/lan-wan-control-checklist.md) turns
these follow-ups into a prioritized engineering backlog with acceptance criteria.
The user selected self-hosted HTTPS with direct access or a trusted reverse
proxy. Implementation is active under [ADR 0029](docs/decisions/0029-session-bound-network-control.md).
The branch adds session-bound ownership, heartbeats/watchdogs, process epochs,
expiring operator control permissions, explicit direct/proxy network modes and
an Access settings UI. The [implementation log](docs/lan-wan-implementation.md)
records verification and remaining acceptance; full LAN/WAN support is not yet
complete. Legacy startup remains local/LAN-only unless a new mode is selected.

The 2026-09-13 checkpoint adds [protected command delivery](docs/lan-wan-command-delivery.md):
short-lived tickets, sequence ordering, bounded receipts, response-loss
reconciliation, synchronous ownership cancellation and context-bound settings
transactions. Deferred chat/Lab motion rechecks newer control intentions at
application while inference leaves immediate controls responsive.

The [observation checkpoint](docs/lan-wan-observations.md) adds backend capture
revisions and independent controller liveness, rejecting delayed motion and
controller responses. Stream recovery and visibility return require a fresh
snapshot without automatic takeover or resume. Measured telemetry/load behavior
and real phone/network acceptance remain open.

The [Bluetooth gateway checkpoint](docs/lan-wan-bluetooth-gateway.md) binds the
device browser to its authenticated session and connection generation while a
separate remote controller drives the shared engine. It rejects copied gateway
IDs and obsolete polls/ACKs, retains the Stop channel across controller handoff,
and retires a lost gateway before replacement. Passive POST bookkeeping does
not extend login idle time; validated playback intentions still count as
activity. Real browser/GATT and WAN acceptance remain required.

The [chat recovery checkpoint](docs/lan-wan-chat-recovery.md) adds schema v21
committed revisions, coherent read pages and login-scoped read cursors. Pending
replies committed below a newer display sequence are recovered without gaps;
SSE placeholders reconcile with durable rows without duplicate messages or
speech replay. Cursor writes honor cancellation, stay outside control delivery,
and retain at most 4,096 markers. Browser reads, acknowledgements and retries are
bounded. Migration preserves conversation content and compatible legacy read
positions. History now uses 256 KiB JSON pages, resumable reset windows and
explicit 16 KiB previews with exact-content downloads. Publication waiters honor
cancellation and downloads release database connections before bounded writes.
The broader request/stream budgets and network acceptance matrix remain open.

The [login management checkpoint](docs/lan-wan-session-management.md) adds
schema v22 independent session IDs, account-scoped list/name/revoke controls,
apply-time actor validation and immediate active-work/gateway/controller
retirement after revocation. A maintained 207-route admission matrix includes
roles, revoked logins and implicit HEAD. Setup visibility and operator control
permission mismatches are corrected; feedback writes honor cancellation.
Audit history, invitations and the broader handler/UI acceptance remain open.

- account-link invitation/acceptance/revocation UI and any linked context that
  can affect motion or controller ownership
- automatic local CA creation/trust, leaf renewal, Android/iOS trust helpers,
  DNS names, wildcard listening, reverse proxies, and internet exposure
- password recovery, MFA/passkeys, email identity, account deletion, role
  mutation, audit-log UI, and
  per-user settings/history/library partitioning
- claims of mobile voice or Bluetooth support before R18's real-device/browser
  acceptance matrix is recorded

# Cross-Phase Testing Requirements

Every implementation phase runs:

```powershell
go test ./...
go test -race ./...
```

plus `go vet`, `golangci-lint`, and a `CGO_ENABLED=0` build (see
`docs/goals-and-guardrails.md`).

When motion or transport behavior is touched, also run the goroutine-leak and
emergency-stop-teardown tests (the motion safety gate), and update
trace/golden tests.

When frontend is touched, verify against the live rendered DOM (headless run
plus inspection/screenshot), and run browser/UI tests once they exist.

When real-device behavior is touched, capture: exact scenario, transport mode,
firmware/API mode, command latency summary, trace export, observed behavior,
and what was intentionally not changed.

# Parity And Kill Milestones

## Motion Core Milestone

MagicHandy motion becomes eligible to replace StrokeGPT-ReVibed motion when:

- manual motion works on real hardware **through the shipped app path**
  (Phase 9B), not only the validation runner
- area focus works while already moving
- settings changes apply immediately while moving
- no regular stop/go behavior occurs during retargets
- trace diagnostics explain failures

## App Default Milestone

MagicHandy becomes eligible as the recommended app when:

- chat plus motion works end-to-end
- settings import works
- emergency stop is reliable
- basic diagnostics are present
- packaging produces a usable Windows binary

## Freeze Decision

Once MagicHandy reaches the app default milestone, decide whether to freeze
StrokeGPT-ReVibed except for critical fixes, continue both temporarily, or
backport the motion core idea and abandon the full rewrite.

# Post-Parity Backlog

Ideas preserved from StrokeGPT-ReVibed planning that are deliberately not
phases. They wait until after the Phase 17 decision:

- **Story mode**: scripted/model-guided scene sequences using the same
  arrangement contract and curated library; needs voice and sequencing first.
- **Internet-exposed remote control / multi-user sessions**: changes the
  threat model entirely (auth, roles, per-user sessions, global stop
  authority); the current product is one trusted local operator.
- **Device profiles and Handy 2 Pro overclock**: only with documented limits,
  warnings, and a fallback path.
- **Native Go Bluetooth**: only if a prototype shows clear wins over the
  browser bridge.
- **Bounded speed-test button**: move the device at a chosen speed over the
  safe range for a short fixed duration from the settings sliders.
- **Live device-position polling** for a confirmed-position visualizer layer,
  if the API exposes it without excessive traffic.
- **Optional Python voice workers** (Chatterbox, CosyVoice) behind the same
  worker protocol.

# Implementation Rule

Do not start by porting every feature. Start with a better motion and
transport foundation, preserve the hard-won HSP constraints as tests, validate
on real hardware early — through the app users actually run — then make chat
and modes call into the new core.


## September 5 Lab conversation follow-up

Implemented for PR review, without merging or publishing a release: a title-bar
LLM test-mode selector, backend-owned live conversation and Autopilot sessions,
conditional shared-engine retargeting, a separate Help tab, seven additional
continuous recipes, and upgrade retirement of all legacy built-ins. See
[ADR 0022](docs/decisions/0022-lab-conversation-sessions.md),
[workflow](docs/labs-workspace.md), and
[model/motion evidence](docs/lab-conversation-review-2026-09-05.md).

## September 5 Layered motion follow-up

Implemented for review: production Layered mode and the matching Lab contract,
a six-slot mode selector, persistent partial layer edits, explicit coupled
geometry operations, relative period changes and separate human-request
context. Fresh runtime seeds and smooth irregular envelopes develop variation;
Autopilot refreshes the realization without resetting requested geometry or
pace. Every accepted score remains reproducible from its captured seed and
travels through the shared engine. Prompt changes are compared on Gemma and
Granite, retaining failed iterations and requiring no observed Gemma regression.
See [ADR 0023](docs/decisions/0023-persistent-layered-motion.md) and
[evaluation and limits](docs/layered-motion-review-2026-09-05.md).

## September 8 AI runtime follow-up

Implemented for PR review: permanent managed-provider retirement and coordinated
model transitions; conservative combined-prompt and memory budgets; provider
phase diagnostics; cancellation-safe voice terminal states and pipe deadlines;
shared bounded adapter jobs; Parakeet readiness and multipart forwarding;
private asynchronous Qwen/Chatterbox adapters; progressive PCM delivery through
the existing controller-owned playback queue; short-noise VAD reset; scoped
ElevenLabs key handling; and versioned TTS install candidates.

The pure-Go core, shared motion engine and existing delivery authority remain.
GPU/KV tuning, actual local-model listening and full multi-GiB update acceptance
remain explicit follow-up work. See [ADR 0028](docs/decisions/0028-ai-runtime-lifetimes.md),
[implementation and validation](docs/ai-runtime-improvements-2026-09-08.md), and
[budget measurements](docs/perf-baseline.md#2026-09-08--ai-runtime-improvements).

## September 20 transport reference review

Corrected Handy Bluetooth HSP/stroke units against manufacturer sources and
reported actual 1% resolution to the existing shared engine. Extracted bounded
GATT session delivery from React and Intiface session I/O from pacing. Fixed
Intiface watchdog/discovery ordering, shared zero-based HSP indices and timestamp
bounds, and Cloud validation/response/Stop edge cases. CI exposed a pending HTTPS
cleanup race; preparation now releases its validation listener before reporting
success or failure. No additional transport,
motion generator, native dependency or hardware auto-connect was introduced.
See [review and validation](docs/bluetooth-intiface-review-2026-09-20.md).


## October 1 Freestyle continuation

Implemented for PR review: replace Freestyle's repeated catalog segments with
a seeded continuous stroke stream through the existing shared engine. Separate
backend preferences provide feel presets, pace, length, focus, roaming, variety,
direction accent and explicit session shapes. Exact overlapping windows and
context-preserving keyframe compaction protect queued motion; pause freezes the
arc and Stop cancels planning. Existing motion style initializes older installs'
Freestyle feel. Autopilot's existing segment fallback remains.

The 81-case shared-plan atlas and live fake-transport captures cover all feels,
control changes, all shapes and final Stop. Physical feel and real-transport
acceptance remain open. See [ADR 0038](docs/decisions/0038-freestyle-stroke-stream.md),
[review evidence](docs/freestyle-stream-review-2026-10-01.md), and
[budgets](docs/goal-scorecard.md#2026-10-01--freestyle-stroke-stream).


## October 14 DG-LAB Coyote 3.0 output

Implemented for PR review: a Coyote 3.0 as a second output, alone or alongside
the Handy, through the existing shared engine. A per-connection Bluetooth
worker (`cmd/bluetooth-worker`, no cgo) owns the radio while the core composes
every packet (`internal/estim`). `transport.Coyote` converts the neutral frame
with a user-chosen profile, and `transport.FanOut` drives both devices from one
engine transport. Strength stays user-owned with device-enforced ceilings; the
global Stop zeroes both channels. The model receives no new control. Simulated
end-to-end tests pass; physical acceptance on a Coyote 3.0 is open. Native
stimulation patterns and model composition remain follow-ups. See
[ADR 0044](docs/decisions/0044-coyote-estim-output.md) and [estim.md](docs/estim.md).

The pre-hardware review's five reproduced safety issues are corrected with
permanent regressions: non-supersedable emergency zero and shared Stop failure
reporting; failed-ceiling disconnection/reapplication; dropped queued increases
after missing confirmation; evidence-ordered zero state; and explicit host-only
reference testing instead of automatic pulses on strength changes. Worker
protocol v2 bounds outstanding native writes and terminates timed-out work.
Physical COYOTE connection and output acceptance remain explicitly deferred.

The connection manager now uses an additive device list, per-device protocol
titles, stronger section dividers, and an outlined Coyote prerequisite notice.
Handy protocol selection stays beside its title; simulation is identified once
in the top bar. Full automated checks and an isolated working-LLM review build
are recorded in [the implementation review](docs/coyote-review-2026-10-14.md).


### Device inventory and linked sessions (2026-10-14)

ADR 0045 separates saved connections from playback inclusion and live transport
state. The title-row + adds without connecting or starting. Empty inventory is
valid. Linked failures stop all by default, with an explicit continue-healthy
setting; both policies prevent hot-join after reconnect. Session-bound Coyote
and browser BLE dispatch preserve the single engine. Hardware validation remains
pending; simulated integration and full gates are recorded in the review report.

### Native Handy Bluetooth (2026-10-14)

Implemented on a follow-up branch to the COYOTE/device-session work. The shared
`bluetooth-worker` now serves allowlisted Handy firmware-4 and COYOTE 3.0 profiles
over version-4 IPC, with one process per device connection. `internal/ble` owns
the reusable byte link; `internal/handyble` handles bounded RPC framing and
correlation. Browser and native Handy connections share the existing HSP
transport mapping and engine. Native selection appears in Setup, Settings and
the title-row protocol menu; choosing it never connects. The UI distinguishes
the host radio from the browser's Bluetooth. APK-informed COYOTE discovery now
offers an explicit RSSI-ranked picker for private/unnamed advertisements, with
remembered, advertised-name and possible-match labels. Scan workers do not
connect. Host-only opaque selections expire, and GATT verification precedes
commands. Write Without Response cannot establish a confirmed strength baseline.

All current sampling, motion planning, prompts, model routing and conservative
HSP buffer budgets remain in place. Software validation includes process
isolation, small-MTU chunking, stale-session fencing, linked failure policies,
normal/race/leak checks and Windows/Linux pure-Go builds. The authorized original
Handy firmware-4.3 check verified connection, clock sync and mode-independent
Stop. Windows connection workers now refresh only the selected advertisement
and wait for connected state before GATT discovery. COYOTE testing verified
battery and actual zero reports, including global Stop while already at zero;
that initial run used no positive strength or pulse output. The follow-up pins
the upstream Windows service-disposal fix, retains lost links for teardown and
uses a twelve-second connection budget. Repeated COYOTE reconnect, bounded
channel tests and shared-engine playback at strength 5 passed with no output
leads connected. Packaging acceptance now checks both listeners and retains
startup failures. The October 15 hardware follow-up adds ten immediate Handy
reconnects, user-observed playback, concurrent output and both linked-failure
policies. It fixes Handy's stale connection deadline, retained failure snapshots,
and false COYOTE Stop confirmation after link loss. Recovery of a crashed worker
with a live companion and loaded electrical behavior remain acceptance items.
See the [linked review](docs/native-linked-hardware-review-2026-10-15.md),
[follow-up](docs/native-ble-reconnect-review.md),
[hardware findings](docs/native-handy-hardware-review-2026-10-14.md),
[plan](docs/native-handy-bluetooth-plan-2026-10-14.md),
[ADR 0046](docs/decisions/0046-shared-native-bluetooth-worker.md) and
[review](docs/native-handy-bluetooth-review-2026-10-14.md).

### Independent vibration and startup fixes (2026-10-25)

[ADR 0057](docs/decisions/0057-independent-vibration-envelope.md) adds a bounded
relative-drive envelope inside the existing engine for external Layered/Creative
v2 chat and Autopilot. Local prompts/schemas remain unchanged after live Gemma
comparison. Scalar-only edits preserve Handy motion; an idle Handy starts only
through the normal prepared linear path. The startup-history false starvation,
writer-limit races, stale acknowledgements and Test watchdog gaps are corrected.
UI and bounded diagnostic events now expose silence, arming and motor commands.
The external minimum is 64K with unchanged compact history retention. See
[the model/format evaluation and physical follow-up](docs/intiface-vibrator-review-2026-10-25.md).

### Intiface vibrator output (2026-10-15)

Implemented and tested in simulation; physical acceptance is open. A Buttplug
vibrator through Intiface Central plays with the stroker, the Coyote, both, or
alone ([ADR 0047](docs/decisions/0047-intiface-vibrator-output.md)):

- Participation is the `device.playback_devices` set. Linked sessions take any
  set of devices, with the run clock on the first included one.
- The Coyote's frame timeline, clock and coverage helpers moved to
  `internal/companion`.
- One Intiface session is shared by the linear owner and the vibrator owner,
  with a lease per connected device.
- The vibrator follows the shared frame through a speed, depth or steady
  profile (`internal/vibration`). Following speed spans the saved speed band,
  and the model chooses the level under the user's Max (ADR 0061).
- `-simulate-motion` builds include an in-process Intiface server with a
  simulated stroker and vibrator (`internal/buttplugsim`).

Model replies still assume a linear stroker. Device-aware prompts and their
per-configuration test matrix are later work. See the
[vibrator plan](docs/intiface-vibrator-plan-2026-10-15.md) and the
[device-aware model responses plan](docs/device-aware-prompts-plan-2026-10-15.md).

### Device panel and Settings > Devices (2026-10-15)

Implemented and tested in simulation
([ADR 0048](docs/decisions/0048-device-kit-and-settings-devices.md)). The
connection manager is replaced by a live device panel (status, one action, In
playback, levels and limits) and Settings > Devices, with a page per device for
setup:

- Each device is a descriptor in `web/src/devices/`; the panel row, the
  top-bar chip, the Settings list and the device pages render from it.
- Device options save as they change through `PATCH /api/settings/device`;
  the Handy key keeps its explicit Save. The server port moved to Settings >
  Access (`PUT /api/settings/server`).
- The manual motion test, model and direction moved to the Handy's page. The
  connection artwork is retired.

See [UI design](docs/ui-design.md#devices-2026-10-15) and the
[guidelines](docs/ui-design-guidelines.md#device-chip-and-device-panel).

Release integration is tracked on `codex/release-device-ui`: Claude's current
device kit and its shared-Intiface/vibrator dependencies are combined with the
motion/model review. The final release must retain these UI changes, including
the small title-row + shortcut. See the [combined validation and remaining
acceptance work](docs/release-device-integration-2026-10-15.md).

### Handy Intiface smoothness (2026-10-15)

Observed A/B tests favored fewer position updates. An optional sampling
preference now lets the shared engine fit generated Handy-over-Intiface curves
with wider interior spacing while retaining the advertised hard limit, exact
reversal timing and the shared velocity ceiling. The tested denser and guarded
alternatives are rejected. Cloud/native buffered output, imported media and
other linear devices are unchanged. See the
[physical feedback, 144-case matrix and precision trade-off](docs/intiface-smoothness-review-2026-10-15.md).
The independent upstream Stop issue remains with Buttplug.


## Named Handy connections (2026-10-23)

Implemented bounded multi-Handy inventory, generation-bound dispatch owners,
shared Intiface output leases, per-slider engine-owned startup, concurrent linked
I/O and conservative shared calibration. Claude implemented the device-kit UI;
Codex completed and reviewed integration/tests. The existing primary adapter
keeps compatibility; additional Cloud/native/Intiface connections follow the
same engine. See [ADR 0054](docs/decisions/0054-named-handy-connections.md) and
[validation / physical follow-up](docs/multi-handy-review-2026-10-23.md).

## Local model capability levels (2026-10-25)

Implemented explicit Simple / Intermediate / Advanced local contracts, with
backend-owned feature projection for chat and Autopilot. Simple preserves the
compact default; Intermediate uses a tested 32K grouped interactive contract
and task-specific Autopilot guidance; Advanced uses the external tools with a
64K minimum, Auto timing, preparation, independent vibration and response repair.
Provider routing and human output arming are unchanged. Matched live 12B tests
favor Intermediate; that model is not recommended for Advanced independent
control. See [ADR 0058](docs/decisions/0058-model-capability-levels.md) and the
[model evaluation, graphs and remaining limitations](docs/model-capability-review-2026-10-25.md).
Setup defaults known Gemma 12B models to Intermediate and E4B to Simple using
backend catalog metadata, while preserving saved and manual capability choices.

Simple follow-up: E4B received tested sparse-edit/reach guidance where language
set comparisons supported it, a compact stopped-state cue, and correction-budget
headroom without shortening the full contract. Simple and Intermediate Autopilot
use a bounded decision note. The deliberately accepted background latency cost
is recorded with measurements and revisit criteria in
[ADR 0060](docs/decisions/0060-local-autopilot-decision-notes.md); see the
[E4B and transfer review](docs/e4b-simple-review-2026-10-25.md). Interactive
Intermediate and Advanced prompts retain their existing contracts.
Intermediate's additional planning is now optional through Chat > Autopilot >
Extra planning, enabled by default. Off restores its previous shorter request;
Simple's E4B improvement remains active. The saved planning role determines
availability, including Intermediate models on compatible API connections.

## Capability for every model and one-home model settings (2026-10-25)

External connections choose Simple / Intermediate / Advanced too, so a server
such as LM Studio running a small model gets the compact contract and a 16K or
32K budget. New compatible servers start Simple; hosted providers and earlier
connections keep Advanced. The second opinion reviews any role below Advanced.
Settings > Chat > Model is two cards: Model roles, and one Models list holding
the local model and each provider with the same Capability and Context rows.
Reply length moved to Prompts & memory; the LLM motion mode and Pattern library
options live only on the Chat page. See the [ADR 0058 amendment](docs/decisions/0058-model-capability-levels.md#amendment-every-model-has-a-level-2026-10-25)
and the [settings review](docs/chat-model-settings-review-2026-10-25.md).

## Stop during a signed-in reply (2026-10-25)

Emergency Stop pressed while a signed-in reply streamed showed the browser's
“network error”, and that bubble resurfaced under every later reply. Stop now
cancels admitted work with its own cause and a bounded two-second socket grace,
so the stream closes with “Chat canceled by Emergency Stop.”. Takeover and
revocation still cut off at once. The chat panel cancels on its own Stop as
soon as the reply names its request, explains dropped connections in the app's
words and anchors live failures to their requests. See the
[ADR 0029 amendment](docs/decisions/0029-session-bound-network-control.md) and
the [review](docs/stop-network-error-review-2026-10-25.md).


### Alpha.85 independent integration review — 2026-11-12

Integrated the scene-motion toggle and experimental Autoblow devices after
correcting redirect/token handling, valve cleanup and Stop admission, reconnect
timeline retirement, delayed cleanup generations and repeated health failures.
Fixed host ChatGPT reconnect via backend socket eligibility and a public-to-local
sign-in link, including stale account/catalog results. Shared-engine motion
review retained 36 cases. See `docs/alpha85-release-review-2026-11-12.md` for
regression, visual, simulator and live local-model evidence and hardware limits.


### VacuGlide completion and Autopilot review — 2026-11-12

Native tempo and Graphite UI were reviewed against production model responses,
simulated app playback and shared-engine plots. Session buildup remains the
optional visible finish target; elapsed-session facts are distinct. Native
request ages/timing bounds, buildup decision invalidation and participant
status were corrected. See `docs/vacuglide-completion-review-2026-11-12.md`.
Physical calibration and independent tempo prompting in position-led mixed
sessions remain explicitly outstanding.
