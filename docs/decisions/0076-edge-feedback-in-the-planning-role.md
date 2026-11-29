# Edge feedback belongs to the selected planning role

Accepted for the Windows Edge control update, November 27, 2026.

A button press has two separate effects. The shared engine immediately prepares
a moving or still hold. Autopilot can then ask its selected planner how long
a moving hold should last and how it should return. A person may describe
the previous hold, give an exact preference for the next one, or talk about
another subject while the device is running.

Record the two latest moving holds and the latest still hold per chat in SQLite. Each
observation references the sequence of the last committed message at the press.
Store the type and requested pace after the engine accepts the action. An
accepted automatic plan adds its duration, return pace and style. Its duration
describes a plan. A manual Return can end the hold sooner.

The planner may read bounded, verbatim human remarks between moving presses
when its resolved capability is Advanced (with reasoning) and
its context policy allows the conversation. Initial reactions, recent references
to Edge or a hold, and the latest corrections can bring at most seven complete
user messages of up to 384 bytes each into the request. A still pause preserves
the feedback window. If a still pause is the only earlier observation, it can
provide the initial reference. Chat read-back always uses the most recent
press. The model decides their
relevance. Message deletion and retention apply at read time. Deleting the chat
cascades to its button observations. Separate chats have separate evidence.

The capability applies to any model the user assigns to Advanced (with reasoning),
including a local model or a named connection. Signed-in GPT-6.1 Terra was
the default representative in the live evaluation. An Advanced conversation
role can describe the last button event even with a different planner. Its
prompt says whether that planner can use feedback on the next press. An Advanced
conversation-aware planner can use human remarks even with a lower-tier
conversation model. Technical-only planners, the Decisions service, Simple,
Intermediate and Advanced without reasoning keep their established planning
contracts. Storage contention can cost an observation. The mechanical action
and Stop remain available.

The Advanced planner receives its configured output budget and, on managed
llama.cpp builds that support it, its thinking budget. Other capability levels
use the compact 192-token contract. The engine uses the validated duration and return submitted by the planner.
A previous duration can recur. The duration window is 8–180 seconds and the
existing speed bounds apply. Planner errors, a second Edge press and newer
user control continue to revoke automatic return. Other models assigned to
Advanced can be evaluated using the same multi-turn and distractor cases.
[Evaluation](../edge-feedback-review.md)

### Live conversation during a hold (November 28)

The Advanced conversation role decides whether the current message should
change the hold. The backend binds that decision to the active control
generation, saved target and chat activity. An explicit new Edge or still
request during ordinary playback uses an additional response choice in the
existing model call. During a hold, the model supplies the live decision and
its conversational answer together. The host checks both against the current
state. A delayed answer cannot resume a stopped stream or overwrite a newer
button press. The engine still owns all targets and motor commands.

A question or a live holding-pace edit pauses the automatic countdown during
inference, then restores the remaining time. Ambiguous feedback can leave the
timer suspended while the model asks what the person meant. A failed answer
leaves a manual hold. Returning from stillness over a moving hold restores
that hold with manual Return. A second explicit Return restores the saved
pre-press motion. Diagnostics record the elapsed hold time and distinguish an
automatic return from a requested return.

When both roles qualify, next-press feedback uses one private, verbatim
excerpt from the current user turn, scoped to the chat. An explicit next
entry pace is fitted to the new press's current motion and limits. Other
feedback goes to the planner with the new mechanical state. Clear removes
the displayed revision, an accepted moving press consumes it once, and Stop
discards it. If only
the planner qualifies, its existing bounded feedback window still applies.

### Gentler and Faster buttons

The selected motion model chooses both hypothetical paces in one bounded
request. When the planning role supports advance preparation, the app requests
them upon entering a hold and again after an applied change. Otherwise the
first press requests the pair on demand. The Decisions route delegates these
interactive controls to the conversation model and uses that model's capability
to determine whether it can preload them. With model motion switched off, the
manual control uses a five-point step.

Each model-selected nudge can span up to a quarter of the current pace,
rounded up with a minimum available step range of two points, within the
hold's existing bounds. Only the pressed direction can take effect. A new
press, Pause, Return, Stop, a changed model or a different plan invalidates
older authority. Preparation by itself issues no motion. A rejected answer
leaves the current hold available.

If a pace edit interrupts the first return proposal, its replacement uses
the accepted holding pace and the current chat's applied button feedback.
Saving new stroke-speed limits also updates the two button bounds and the
displayed Return destination. Widening the limits can make the original
pre-hold pace available again.

SQLite retains the four most recent **applied** button adjustments per chat
and output family. Stop and restart preserve this feedback. Deleting the chat
removes it. The next entry starts with the usual fit to the movement now
playing. A recency-weighted fraction of the earlier relative changes nudges
that fresh entry, which still passes the entry fit and saved limits. An
explicit next-press pace takes precedence. The motion planner also receives
bounded numerical evidence when its context policy permits it.

### Optional autonomous button use

By default the Advanced conversation model can invoke Edge now or Pause
while answering a typed or spoken message. A plain Pause during eligible
running motion takes the reversible path. Explicit Emergency Stop requests
keep the immediate stop path.

A separate saved opt-in lets the Advanced-with-reasoning **motion planner**
choose either button between messages. It gets an exclusive alternative in
the ordinary planning request. Prepared choices wait for the existing
segment boundary. At dispatch the host verifies the saved authority, model
capability, mode generation and engine plan. A moving hold uses the usual
entry and return planning. A still pause suspends that run until a person
resumes. Autonomous presses neither consume an explicit next-human-press
note nor add a human button observation.
