# Visual motion review

Use this process when changing a motion recipe, generator, timing fit, sampler,
or model contract whose output needs assessment. Render the final motion that
the shared engine actually compiles. A graph of source control points alone
can hide timing distortion, additional reversals and quantization artifacts.

## Stroker timing and transfers

Run the offline matrix from the repository root. It exercises steady loops,
arbitrary edit phases and queued appends using the actual sampler. It never
connects hardware. Use a fresh output directory for each comparison.

```powershell
$env:MAGICHANDY_STROKER_REVIEW_DIR = Join-Path (Get-Location) '.scratch/stroker-study'
go test -tags magichandy_labs ./internal/motion -run '^TestStrokerMatrix$' -count=1
python scripts/render-motion-atlas.py .scratch/stroker-study/atlas.json .scratch/stroker-study/plots
```

Compare `plans.json` for fitted turns, segment jerk and period. In `joins.json`
the analytic `Samples` rows contain seconds from edit, position and velocity.
Each `Wire` entry uses its own actual append boundary `At` in milliseconds.
`Path` and `Points` are relative to it in milliseconds. Retain errors, including
failures before the edit. The [December review](stroker-flow-review-2026-12-12.md)
explains the scenarios, units and interpretation.

## Multi-turn interactive requests

Run `python scripts/evaluate-default-motion.py` for the setup-selected models.
Set `MAGICHANDY_QUALITY_MODEL_DIR` to the data directory containing the two
catalog models, `MAGICHANDY_QUALITY_RUNNER` to the managed llama-server
executable and `MAGICHANDY_HOSTED_DATA_DIR` to the signed-in ChatGPT profile.
The managed fixture uses the CUDA profile when the current manifest selects
the same runner path. For a separate copy of that pinned CUDA runner set
`MAGICHANDY_QUALITY_BACKEND=cuda`. Setting this variable to `cpu` exercises
the conservative startup options. It does not force a CUDA binary to run
on the CPU. See the [paired Gemma review](managed-gemma-performance.md).
The driver writes separate A/B captures under `.scratch` and continues after
semantic misses. Its per-profile summary counts unexpected motion on holds and
retried turns. The capture records capability, reasoning, context allocation
and the catalog digest or hosted model as applicable. Use `--profiles` or
`--cases` to select a subset. [Default profile measurements](default-model-motion-review-2026-11-18.md)

For direct Ollama runs of `TestLiveMotionRequestSequence`, set
`MAGICHANDY_LIVE_MODEL` and optionally `MAGICHANDY_QUALITY_CAPABILITY`.
The latter selects the requested tier and its minimum output and context
budgets when the scenario does not specify a larger context. Leave the
hosted data directory and quality profile unset for direct Ollama testing.
The runner does not dump the full prompt.

To compare a local candidate, start its server on loopback and select
`--profiles external-local`. Set `MAGICHANDY_LIVE_LLAMA_URL` to the HTTP origin,
`MAGICHANDY_LIVE_MODEL` to its served model ID and `MAGICHANDY_QUALITY_CAPABILITY`
to the capability being evaluated. The capture records both MagicHandy's history
budget and the runtime's per-slot context from `/props`. The `conversation`
scenario retains plain-English explanations and checks recall after a correction
while playback stays idle. Use `MAGICHANDY_QUALITY_REASONING` and
`MAGICHANDY_QUALITY_MAX_OUTPUT` to compare other supported local settings.
Select `--profiles compatible-local` to test the app's named OpenAI-compatible
connection at the same loopback origin, using **Prompt contract and strict
parser** and declaring support for max tokens, temperature and top-p. This
exercises the connection's own prompt and history policy.

The driver reports first-pass model decisions, exact outcomes after any retry,
unexpected motion on holds and direct Stop acknowledgements. Its latency
distribution covers delivered model replies and includes time spent on
repairs. First-content timing uses the first text delta the provider adapter
delivers to the app. The named compatible adapter checks the complete stream
before publishing that delta. Inspect failure rows alongside timings when a
server rejects a schema or exhausts its output budget.

`TestLiveMotionRequestSequence` drives the normal streaming chat handler with a
local Ollama or signed-in ChatGPT model and a fake transport. Its capture
records the original requests, admitted history counts, raw proposals, applied
actions, commanded paths, transport appends and acknowledged Stops. It retains
failed edits, read-backs and holds. Pass the capture to the atlas with `-llm`
and to the renderer with `--captured`. Each independent session has its own
transport timeline. Compare both the shape and the overall speed when checking
a delayed correction. [Matched runs and reproduction commands](motion-request-quality-2026-11-17.md)

## Reproduce an atlas

For retained chat, run the installed-history replay against a database snapshot
or the live database opened read-only. Select a Gemma profile for local
inference. Selecting `terra` sends the original user turns and retained
Autopilot remarks to the signed-in ChatGPT provider. The replay starts each
conversation in a fresh simulator and records numerical targets, timing and
transport commands. Use the same model environment variables as the default
profile matrix.

```powershell
python scripts/evaluate-chat-history.py --database "$env:APPDATA/MagicHandy/magichandy.db" --profile gemma-12b --output .scratch/replay.jsonl
go run -tags magichandy_labs ./cmd/motion-atlas -catalog=false -llm .scratch/replay.jsonl -output .scratch/replay-atlas.json
python scripts/render-motion-atlas.py .scratch/replay-atlas.json .scratch/replay-atlas --captured .scratch/replay.jsonl
```

The v2 header records the effective motion settings, provider, model, capability,
context allocation, dialogue row and byte limits, and replay binary SHA-256. Local runs record the GGUF digest,
template fix and output limit. Hosted runs record the reasoning effort.
Each generated turn records the first call's requested sampling parameters.
The provider chooses the seed and may apply its own sampling policy.
Calibration uses the current saved
stroke window, reversal, style and participating Handy models. Every session
checks those settings against its own simulator. The atlas also reads v1
captures using the calibration in their headers.

Each turn records whether a reply was emitted and whether the request
completed on the first call, after a retry or repair, through fallback, or
failed. Generated turns also record the input byte allowance, measured input,
retained dialogue rows, and omissions before and after provider admission.
These are conservative byte counts, distinct from the provider's token counters.
Deterministic Stop expects zero provider calls. A later start proposal
can suggest an intervening Stop. The capture marks the inference and whether
the replay actually inserted one. Use `--no-infer-stops` to replay the same
wording without those boundaries. The selected inference profile supplies
the language, persona and generation settings.

Score a replay with local annotations. Each annotation gives the session,
step and kind. For example, `{"session":1,"step":2,"kind":"adjust","value":4}`
checks a four-point increase inside the saved limits. `up` and `down`
check direction, `set` checks a number, `max` checks the saved ceiling, and
`hold` requires the same plan. Each requires a first-pass response and checks
every other flow field. `set` requires a target inside the saved speed limits.
The target for `adjust` is the previous speed plus the specified number of
points, clamped to the limits. `restore`
compares against the speed before the preceding turn and reports cases with
no distinct prior speed as unscorable. `end_group` takes `end` (`base` or
`tip`) and `count`. It requires that many strokes at the named end plus a
distinct full-span group. `full_reach` and `full_pass` use the compiled
trajectory. A full reach spans the logical 0â€“100 range inside the saved device
window, including a reversed window. Review sampled reversals alongside the
counted groups.

```powershell
python scripts/score-chat-history.py .scratch/replay.jsonl --against .scratch/baseline.jsonl --labels .scratch/local-labels.json
```

The scorer reports matched gains and losses, early and late pace results, and
median timing and token counters for pace and other requests. Keep private
annotations as `{"source_id":"<capture source_id>","labels":[...]}` to catch
reordered sessions or changed message membership. The opaque ID derives from
the selected session and message identities. It excludes conversation text.
Single-capture scoring also accepts a bare array and reports
`labels_bound: false`. A paired comparison using such annotations requires
the same explicit override as missing legacy provenance.

Paired scoring checks the selected source, model settings, calibration, stop
inference and sampling. A different replay binary is expected in a code
comparison. For an intentional comparison across profiles or an older v1
capture with missing provenance, pass `--allow-profile-differences`. The
report names each differing or unverified field. Two known, unequal source
IDs always fail the comparison.
A zero counter in an older capture can mean that the provider omitted it.

Production captures from `scripts/evaluate-app-autopilot.py` use
`-sessions .scratch/autopilot.json` (comma-separated paths supported). The
exporter recompiles every captured semantic target under its captured limits
and retains failed decisions from that trace run. It does not infer geometry
from chat. Interactive reports from `scripts/evaluate-app-controls.py` use
`-llm`. See the [full-build review](llama-autopilot-review-2026-09-05.md).

The exporter is development tooling, compiled only with `magichandy_labs`. It
creates no transport and starts no playback goroutine. Run from the repository
root after building the development UI when package embedding requires it:

```powershell
go run -tags magichandy_labs ./cmd/motion-atlas `
  -output .scratch/motion-atlas.json -speeds 10,25,43 -legacy=true `
  -llm '.scratch/library-naming-v5.json,.scratch/llm-lab-interfaces-strict.json,.scratch/library-lab-live-final.json,.scratch/library-live-app-path.json'

python -m pip install --target .scratch/atlas-python -r scripts/requirements-motion-atlas.txt
$env:PYTHONPATH = Join-Path (Get-Location) '.scratch/atlas-python'
$env:MPLCONFIGDIR = Join-Path (Get-Location) '.scratch/atlas-matplotlib'
python scripts/render-motion-atlas.py .scratch/motion-atlas.json .scratch/motion-atlas `
  --captured .scratch/library-live-app-path.json
```

Omit `-llm` and `--captured` when those optional reports do not exist. Change
the speed list to the scenario being investigated; the current exporter uses
Original Handy limits 10â€“43 and rejects speeds outside that comparison range.
Engine tests separately cover all supported Handy models. Dependencies are
optional review tools only; no Python, plotting library or generated atlas is
embedded in either app build. Keep generated JSON/PNG/HTML and logs ignored.

Use `-catalog=false -experiments` for the guided continuous-flow experiments:
reference, drift, softness, cadence hold, combined, and maximum softness.
`-speeds 10,25,43` renders each at all three rates. LLM trials use captured
limits when available. The filter includes Flow experiments and opens on the
first available group. `motion_ideas_live_test.go` supplies tuning/continuation
reports; `MAGICHANDY_EXPERIMENT_CAPTURE` optionally exports the five-round
shared-engine/fake-transport test from `lab_experiments_test.go`.

The output contains `index.html`, `manifest.json`, distinct plot PNGs and
overview sheets covering all distinct outputs, including every evaluated speed
and LLM result. Every input has a manifest record. Identical sampled output
shares an image while each request, model, raw response and result keeps its
own card. Invalid responses and Stop have explicit records without a moving
plot. The page filters the new catalog, legacy catalog and LLM output, with
text search including failure labels. It can be opened locally or served from
the atlas directory on loopback; it has no app/device API access.

## What to examine

For video filters, export with `-catalog=false -media-filters`. This covers six
authored shapes, four filter combinations, three playback rates and all three
Handy profiles. Check velocity jumps as well as acceleration: straight segments
have zero finite-segment acceleration even when their joins are abrupt. Use a
fresh output directory after changing renderer captions, since existing plot
files are reused. See the [filter review](funscript-filter-review-2026-09-06.md).

1. **Whole-loop position:** inspect both endpoints, range trends, resetting
   behavior, repetition and the seam. Confirm fixed-region, anchored-return,
   changing width, traveling center and pace variation are actually distinct.
2. **Planned versus quantized output:** the first 12 seconds overlay the shared
   plan and the buffered fitter's whole-percent points. Look for flattened
   reversals, extra pauses, chatter, large gaps and directional concentration.
3. **Phase portrait and velocity:** symmetric travel should have a balanced
   loop. Check spikes and concentrated travel in one direction rather than
   inferring smoothness from a rounded position plot alone.
4. **Acceleration and seams:** inspect exact polynomial acceleration and the
   reported largest acceleration jump across every knot, including the loop.
   Finite-segment jerk alone does not measure a discontinuity at a C1 seam.
5. **Requests versus selected output:** read the raw response and actual
   resulting geometry. A valid schema or plausible reply is not an intent pass.
   Include failures; do not render only successful selections.
6. **Startup, retarget and Stop:** steady-loop charts do not cover transitions.
   Add the app-to-captured-transport timeline and retain the raw commands/trace.
   Its points are actual semantic floats sent to the fake interface, separately
   labeled from quantized steady output. The timeline shades queued samples
   beyond the test's Stop time; those were canceled, not executed.

After inspecting all overview sheets, inspect detailed figures for every new
or changed recipe at representative low/middle/high speeds, plus outliers and
failed model selections. Record the artifact paths, parameters, findings,
resulting changes and limitations in the review document. Numerical kinematic,
wire fidelity and Stop tests remain required. For physical evaluation, record
the device, transport, limits, latency, trace and the user's actual feedback;
neither planned derivatives nor captured commands are carriage telemetry.

## Live report generators

`internal/chat/continuous_catalog_live_test.go` compares three naming variants
and validates parsed commands against compiled geometry. `llm_lab_live_test.go`
scores bounded controls/sections/layers, including preservation of every
unrequested field. `library_lab_live_test.go` tests selection and continuation
through the separate compact recipe contract. All use the opt-in `liveeval`
tag and `MAGICHANDY_LAB_MODELS` (installed model names separated by `|`).
`MAGICHANDY_LAB_REPORT` chooses the ignored JSON output.

`internal/httpapi/continuous_library_live_test.go` requires `liveeval` and
`MAGICHANDY_LIVE_MODEL`; its fixture explicitly enables Labs. It sends real model responses
through the HTTP chat path into a fake transport, verifies actual engine
targets, one-call generation, append/play continuity and Stop, then exports
commands, trace rows and steady plans for the atlas. No physical device is
used by any of these harnesses.


For live Lab session evaluation, run `scripts/evaluate-lab-conversation.py` with
`--base-url` pointing to a fresh isolated review app, one or more `--model`
arguments, and `--output` under `.scratch`. It takes controller ownership,
tests catalog naming and multi-turn edits, and runs preview-only Autopilot.
The report retains wrong choices as `expected_recipe`/`intent_pass`, alongside
raw output. The atlas reads these fields and labels actual compiled motion
separately from the expected selection. Capture the shared live-retarget path
with `MAGICHANDY_EXPERIMENT_CAPTURE` and
`TestLabConversationRetargetsOneSharedRun`; pass it to the renderer's
`--captured` option. See the September 5 evaluation document for an example.

For the production Layered contract, use `scripts/evaluate-layered.py` with the
same arguments. Its 23 cases per model include the user's four-turn sequence,
eight scheduled continuations, a question, exact-repetition continuation and
eight independent formulations/refinements. It renews the controller lease
while waiting. Use a separate isolated app: the harness takes ownership, resets
the Lab score and issues Stop, although every session is preview-only.

`TestLayeredLiveProductionConversationAndAutopilot` in
`internal/httpapi/layered_live_test.go` requires both `liveeval` and
`magichandy_labs`, plus `MAGICHANDY_LIVE_MODEL`. Set
`MAGICHANDY_EXPERIMENT_CAPTURE` to an ignored output path. Four real production
chat replies retarget one shared-engine/fake-transport run; one production
Autopilot decision is generated and compiled, then a plain-text Stop is tested.
The Autopilot decision is not dispatched by this particular fixture. Include
the report with `-llm` and `--captured`, and keep rejected prompt iterations as
well. See [the Layered review](layered-motion-review-2026-09-05.md).

For Creative v2, `-catalog=false -creative-v2` exports 135 cases: twelve native
gesture combinations, including roaming, at 10/45/85 on all three device profiles, plus
three original Creative realizations at the same speeds/profiles. These are
review fixtures, not runtime presets. This matrix sets its own 1â€“100 test
limits; the ordinary catalog comparison remains 10â€“43. For example:

```powershell
go run -tags magichandy_labs ./cmd/motion-atlas -catalog=false -creative-v2 `
  -output .scratch/creative-v2-atlas.json
python scripts/render-motion-atlas.py .scratch/creative-v2-atlas.json .scratch/creative-v2-atlas
```

`TestCreativeV2LiveMapping` in `internal/chat/creative_v2_live_test.go` requires
`liveeval` and `MAGICHANDY_LAB_MODELS`. It records 16 sequential/independent
requests per model, with actual intent checks and raw failed selections; its
test status alone is not the score. Inspect each report's `intent_pass`.
`MAGICHANDY_EXPERIMENT_CAPTURE` chooses the ignored JSON destination.

`TestCreativeV2LiveProductionConversation` in
`internal/httpapi/creative_v2_live_test.go` requires `liveeval,magichandy_labs`
and `MAGICHANDY_LIVE_MODEL`. It tests five real production chat turns through
one shared-engine/fake-transport stream, one generated (unscheduled) Autopilot
decision and plain-text Stop. Accepted targets are captured before checking
intent, so a failed selection still has a plot. Rejected responses have an
explicit non-moving record. Pass reports to `-llm` and `--captured`; retain
failed runs as well as successful ones. See the
[Creative v2 review](creative-v2-motion-review-2026-09-05.md).

For hosted motion comparisons, the development-only `cmd/cloud-motion-review`
supports `-phase screen`, `suite` and `steering`, and retains raw output,
compiled summaries and `intent_pass`. It has no transport. Use `-data-dir` with
an existing signed-in profile and `-models gpt-6-sol/low`; credentials stay in
the protected host store. `-local-model` instead uses an installed Ollama model
and the original local prompt. Reports belong under `.scratch`.

The production Creative v2 fixture also accepts `MAGICHANDY_HOSTED_DATA_DIR`.
Set it to the existing signed-in profile and `MAGICHANDY_LIVE_MODEL` to a catalog
model, then run the single test with `-tags liveeval,magichandy_labs -count=1`.
It uses Low reasoning, the actual action schema and a fake transport. Set
`MAGICHANDY_EXPERIMENT_CAPTURE` for output; pass that JSON to the atlas with
`-llm` and to the renderer with `--captured`. No real device is needed. Retain
schema rejections and wrong motion selections alongside passing runs. See the
[hosted latency review](cloud-motion-latency-review-2026-10-08.md) for the
247-case evaluation and the geometry failures that prevented prototype promotion.

## Continuous Autopilot sessions

`TestLiveContinuousAutopilotSession` in
`internal/httpapi/continuous_session_live_test.go` requires
`liveeval,magichandy_labs`. It drives consecutive Creative v2 or Layered
Autopilot decisions through the production `AutopilotService`, parser,
validator and shared compiler. Between turns it carries the score, compiled
feel, recent position bands, spoken check-ins and human lines, as the scheduler
and chat log do. A human line gets a real interactive chat turn. A standing
`stay_unchanged` wish then holds later decisions without a model call, as the
server does. Motion-turn replies are recorded but, as in the app, never spoken.
The harness builds no engine or transport, so it cannot move a device.

Set `MAGICHANDY_LIVE_LLAMA_URL` to a loopback llama.cpp server,
`MAGICHANDY_SESSION_MODE` to `creative_v2` or `layered`, and optionally
`MAGICHANDY_SESSION_TURNS`, `MAGICHANDY_SESSION_RUNS` and
`MAGICHANDY_SESSION_REQUESTS` (`turn:text|turn:text`).
`MAGICHANDY_EXPERIMENT_CAPTURE` names the ignored report. Each report records
its limits, every raw response, accepted scores with seeds, failures, and
20 Hz shared-plan samples of each 14-second stretch.

`TestReplayContinuousSession` recompiles a report's exact scores and seeds
with the current engine, reading `MAGICHANDY_REPLAY_INPUT` and writing
`MAGICHANDY_EXPERIMENT_CAPTURE`. A generator change can then be compared on
identical model decisions. Export reports with `-continuous` to render every
accepted score and failed decision:

```powershell
go run -tags magichandy_labs ./cmd/motion-atlas -catalog=false `
  -continuous .scratch/session.json -output .scratch/session-atlas.json
python scripts/render-motion-atlas.py .scratch/session-atlas.json .scratch/session-atlas
```

The atlas shows each score's steady loop. The report's samples show each
stretch as it was played, including where a phrase resumed. See the
[naturalness review](motion-naturalness-review-2026-09-24.md).

## Counted Layered review

`TestHostedLayeredRangeComparison` and `TestHostedLayeredPhraseContinuation`
under `liveeval` exercise real hosted coverage/count/pace proposals. Configure
`MAGICHANDY_HOSTED_DATA_DIR` to an existing signed-in profile,
`MAGICHANDY_LIVE_MODEL`, `MAGICHANDY_LIVE_REASONING` (`none` or `low`),
`MAGICHANDY_LIVE_CONTEXT` and `MAGICHANDY_RANGE_SUMMARY=1`. Use an absolute
ignored `MAGICHANDY_EXPERIMENT_CAPTURE` path. The range fixture fails on intent
as well as generation errors. Each report retains raw proposals and failures.
`TestHostedLayeredPhraseLiveHTTP` requires `liveeval,magichandy_labs` and uses
None reasoning with a fake transport; its capture can be passed to the renderer
with `--captured`.

`TestPhraseHandoffVisualReview` under `magichandy_labs` exports inert shared
transition paths when `MAGICHANDY_PHRASE_HANDOFF_OUTPUT` is an absolute ignored
path. It covers severe narrowing at low/middle/high speeds on all three Handy
profiles. Inspect selected-pace preservation, delayed joins and transient
shoulders as well as endpoint/count accuracy. See the
[October 23 evaluation](layered-range-review-2026-10-23.md).
