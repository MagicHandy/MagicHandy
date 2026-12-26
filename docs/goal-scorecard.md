# Goal Scorecard

## 2026-12-26 — Natural motion, brief changes and kept sessions

Compared with v1.4.0, the Windows amd64 executable grew by 121,344 B
(27,387,904 to 27,509,248 B with CGO disabled, trimpath and stripped symbols),
or 40,913 B at gzip level 9 (10,601,787 to 10,642,700 B). Shipped JavaScript
across all locales grew by 7,765 B (2,962,602 to 2,970,367 B), or 2,232 B gzipped
per file. CSS and dependencies are unchanged.

Five interleaved launches of each build on isolated simulator data gave median
readiness of 525.4 ms before and 518.3 ms now, and median idle working sets of
27,529,216 and 26,759,168 B. The first launch of each was an outlier near 79 MB.
Readiness still exceeds target. Compiling a score takes 6.7 ms instead of 6.2.

A page that keeps its session while hidden costs what it costs in front: one
heartbeat and one state request every two seconds and one motion stream. Such a
page used to go quiet. Brief changes make no extra model call. The two-second
floor cannot raise the request rate above one decision per answer. See the
[natural motion review](natural-motion-review-2026-12-26.md).

## 2026-12-19 — Advanced Autopilot timing and fitted pace

Relative to v1.3.2 the stripped Windows amd64 binary grew by 9,728 B
(27,378,176 to 27,387,904 B), or 8,712 B at gzip level 9. Before the final
hold-history, diagnostics and HTTP corrections (2,048 B combined), three
interleaved launches per build on isolated simulator data gave median readiness of
519.4 and 523.3 ms, respectively, and median idle working sets of 28,651,520
and 28,049,408 B. These are small samples on a host also running tests.
The readiness target remains exceeded. Shipped UI bytes and dependencies
are unchanged. The [timing and pace review](autopilot-timing-pace-2026-12-19.md)
reports live decision latency and the increased potential request frequency.

## 2026-12-14 — Linked vibrator disconnection

Relative to v1.3.1 the stripped Windows amd64 binary increased by 6,656 B
(27,371,520 to 27,378,176 B), or 2,675 B at gzip level 9 (10,590,400 to
10,593,075 B). Shipped JavaScript increased by 1,393 B across all locales
(2,961,209 to 2,962,602 B), or 422 B gzipped per file (894,727 to 895,149 B).
CSS increased by 69 B (233,284 to 233,353 B) for the accent link in the fault
note. No new dependency. [Launch measurements](perf-baseline.md)
put readiness at 516.6 ms and working set at 45,780,992 B, both above
target on the final pair. Earlier working set readings differed substantially.

## 2026-12-14 — v1.3.0 release build (managed speech.cpp local STT and browser mic DSP)

On Go 1.26.12, with `CGO_ENABLED=0`, `-buildvcs=false -trimpath` and
`-ldflags "-s -w"`, v1.3.0 builds a 27,340,288-byte Windows amd64
executable (+269,824 bytes over v1.2.0), 10,595,032 bytes at gzip level 9
(+99,992 bytes). The stripped `voice-parakeet-worker.exe` adapter is
6,666,240 bytes (2,743,599 bytes at gzip level 9). All shipped JavaScript
grew from 2,880,192 to 2,959,019 bytes (+78,827 bytes, including 5-locale
catalog strings and Setup/Settings upgrade UI), or 873,207 to 894,037 bytes
(+20,830 bytes) gzipped per file at level 9. All shipped CSS grew from
233,161 to 233,284 bytes (+123 bytes; +16 bytes gzipped at level 9). No new
Go module or CGo dependency is added; `speech.cpp v0.18.0`, Silero VAD v6.2,
and the curated GGUF speech models remain optional SHA-256-verified
downloads managed behind `voice-parakeet-worker` ([ADR 0079](decisions/0079-local-stt-speech-cpp-and-audio-dsp.md)).
No startup or memory change is claimed.

## 2026-12-13 — v1.2.0 release build

On Go 1.26.12, with `CGO_ENABLED=0`, `-buildvcs=false -trimpath` and
`-ldflags "-s -w"`, v1.2.0 builds a 27,070,464-byte Windows amd64
executable, 10,495,040 bytes at gzip level 9. That is 732,672 bytes above
the v1.1.0 release build on the same toolchain, including the
643,854-byte speech model. The [motion smoothness fixes](motion-smoothness-review-2026-12-13.md)
account for 23,552 bytes of it and add no browser code. The [review fixes](autopilot-follow-up-2026-12-13.md#continuation-after-an-independent-review)
add 2,168 bytes of shipped JavaScript (2,880,192 in all) and 864 bytes
gzipped per file (873,207), measured against the same sources without them. The detector chunk is now 4,587 bytes. No
dependency is added. No startup or memory change is claimed.

## 2026-12-13 — Linked Autopilot follow-up

The [follow-up](autopilot-follow-up-2026-12-13.md) increases the Windows
amd64 stripped binary by 20,480 bytes (26,985,984 to 27,006,464) and gzip
level 9 by 8,698 bytes (10,460,501 to 10,469,199). There is no additional
runtime dependency or web payload. [Paired launches](perf-baseline.md)
gave 517.5 ms and 28,585,984 bytes of initial working set. Private memory
was about 60 MB. Do not interpret the smaller resident sample under
concurrent testing as a durable memory improvement. Startup remains above
the 500 ms target.

## 2026-12-13 — Autopilot

The [Autopilot changes](autopilot-execution-2026-12-13.md) added 7,168
bytes to the stripped Windows amd64 binary (26,978,816 to 26,985,984).
Gzip level 9 grew by 2,828 bytes (10,457,673 to 10,460,501). The web
bundle and runtime dependencies were unchanged. [Paired launches](perf-baseline.md)
gave 518.7 ms and 44,601,344 bytes of initial working set. Startup and
memory remain above the 500 ms and 40 MB targets.

## 2026-12-13 — Hands-free detector

The stripped Windows amd64 binary with the [Silero evaluator](speech-detectors-2026-12-13.md)
grew from 26,322,944 to 26,978,816 bytes (+655,872), including one
643,854-byte model. Gzip level 9 grew from 9,941,656 to 10,457,673 bytes.
All shipped JavaScript grew from 2,868,542 to 2,878,010 bytes (+9,468),
or 868,430 to 872,334 bytes (+3,904) gzipped per file. The neural
evaluator is a lazy 3,338-byte JS chunk. No new runtime dependency ships.
[Paired launches](perf-baseline.md) measured 522.2 ms and 45,256,704 bytes
initial working set. Both budgets remain above target.

## 2026-12-13 — Speech input

The [speech input revision](speech-input-review-2026-12-13.md) adds
6,656 bytes to the stripped Windows amd64 executable, taking it from
26,316,288 to 26,322,944 bytes. Gzip level 9 grew from 9,938,596 to
9,941,656 bytes. All shipped JavaScript grew from 2,864,878 to
2,868,542 bytes (+3,664), or 867,106 to 868,430 bytes (+1,324) when
gzipped per asset. No new runtime, model or package was added.
The [paired launch test](perf-baseline.md) measured 520.1 ms to ready
and 44,158,976 bytes initial working set. Both exceed the 500 ms and
40 MB targets. A repeat after tests finished measured 521.3 ms and
44,478,464 bytes. A separate Windows process counter check localized
the increase to shareable resident pages. The cause remains open.

## 2026-12-13 — Go 1.26.12 security update

Both columns were built here with `CGO_ENABLED=0`, `-buildvcs=false -trimpath`
and `-ldflags "-s -w"` from the v1.1.0 release source. Only the toolchain and
the `golang.org/x` modules differ: Go 1.26.11 with `golang.org/x/net` v0.61.0,
against Go 1.26.12 with v0.64.0 (and its `crypto`, `sys` and `text` updates).
These fix GO-2026-7049, GO-2026-7051 and GO-2026-7052, which `govulncheck`
reported as reachable. Gzip is level 9.

| Measurement | Go 1.26.11 | Go 1.26.12 |
| --- | ---: | ---: |
| Stripped executable | 26,316,288 | 26,337,792 (+21,504, 0.08%) |
| Gzip | 9,938,596 | 9,949,509 (+10,913) |

No dependency is added and the browser bundle is unchanged. No startup or
RSS change is claimed.

## 2026-12-13 — Compact Autopilot planning

The [Autopilot follow-up](autopilot-compact-review.md) takes the stripped
Windows amd64 executable from 26,284,032 to 26,316,288 bytes (+32,256).
Gzip level 9 goes from 9,928,107 to 9,938,596 bytes. This pass adds no
dependency, bundled runtime or browser asset. In the [interleaved
check](perf-baseline.md) the median startup of 513.6 ms missed the
500 ms target. The median initial working set of 27,496,448 bytes was
below 40 MB. These measurements exclude a loaded model.

## 2026-12-12 — Managed Gemma inference

The [managed runner and prompt changes](managed-gemma-performance.md)
bring the stripped, path-trimmed Windows amd64 executable from 26,267,648
to 26,284,032 bytes (+16,384). Gzip level 9 changes from 9,923,653 to
9,928,107 bytes. No new dependency, browser asset, model or runtime is
bundled. The [paired launch check](perf-baseline.md) measured 520.3 ms to
ready and a 28,663,808-byte initial working set. The memory target passed
in this run and startup remains over 500 ms. The managed CUDA 1024 path
adds 160 MiB of KV buffers on the default 12B model at 32K context. Total
GPU usage rose by about 0.4–0.7 GiB in controlled probes. The app reserves
1,280 MiB over the catalog estimate before selecting this path.

## 2026-12-12 — Stroker timing and planner follow-up

The [motion review](stroker-flow-review-2026-12-12.md) covers the compiler,
sampler, validation and planning changes. The stripped Windows amd64
executable grew from 26,235,904 to 26,267,648 bytes (+31,744) compared
with the independent vibration build. Gzip level 9 grew from 9,913,485 to
9,923,653 bytes. No new dependencies or browser assets were added in the
stroker pass. The [paired launch test](perf-baseline.md) measured 516.7 ms
and 45,060,096 bytes median initial resident memory for this build.
Both remain over the 500 ms and 40 MB targets.

## 2026-12-11 — Independent vibration phrases

Compared with the readiness build below, the stripped Windows amd64
executable increased from 26,204,160 to 26,235,904 bytes (+31,744).
The type-only browser change left all 25 bundled files unchanged in
size and name. There are no new dependencies. A 30-second wave entry
search measured about 63 microseconds and zero heap allocations on
the development host. The engine performs this search only on eligible
pattern replacements.

[Paired launch measurements](perf-baseline.md) recorded a 543.7 ms
median cold start and 44,867,584 bytes median working set for the new
build. Both exceed the 500 ms and 40 MB goals. The comparison build
also missed cold start. Private bytes were similar. A comparison with
both executables copied side by side measured 29.04 and 29.19 MB median
resident. The measurements do not establish a consistent regression.

## 2026-12-11 — Vibrator-only playback and Autopilot

Windows amd64, Go 1.26.11, `CGO_ENABLED=0`, `-buildvcs=false -trimpath`,
`-ldflags "-s -w"`, gzip level 9. Both binaries were built on the same host.

| Measurement in bytes | v1.0.0 (5e188fc6) | Readiness and planning changes |
| --- | ---: | ---: |
| Stripped executable | 26,162,688 | 26,204,160 (+41,472) |
| Canonical UI, 25 files | 3,092,750 | 3,100,812 (+8,062) |
| Main JavaScript, raw / gzip | 860,843 / 233,550 | 862,959 / 234,108 |
| Main CSS, raw / gzip | 200,118 / 34,560 | 200,118 / 34,560 |

[Six isolated launches](perf-baseline.md) measured median working sets
of 28,233,728 and 30,060,544 bytes. The candidate stayed below the 40 MB
idle target. Both builds exceeded the 500 ms startup target.

The last planning failure uses one bounded asynchronous archive writer.
Its payload is limited to a small typed record. No dependency, extra model
generation per turn, or motion scheduler was added. The context tests still
exercise the 16K and 32K admission limits. See the
[vibration review](vibrator-autopilot-review-2026-12-11.md).

## 2026-12-08 — Pre-release review fixes for v1.0.0

Both columns were built here with Go 1.26.11, `CGO_ENABLED=0`,
`-buildvcs=false -trimpath` and `-ldflags "-s -w"`, the review bug fixes from a
clean checkout of `2bc65a07`. Gzip is level 9 for both columns.

| Measurement | Review bug fixes | Pre-release review fixes |
| --- | ---: | ---: |
| Stripped executable | 26,160,640 | 26,162,688 (+2,048, 0.01%) |
| Canonical UI, 25 files | 3,092,693 | 3,092,750 (+57, <0.01%) |
| Main JavaScript, raw / gzip | 860,786 / 233,534 | 860,843 / 233,550 |
| Main CSS, raw / gzip | 200,118 / 34,560 | 200,118 / 34,560 |

An independent review before the first stable release found five issues, all
fixed here:
- the Decisions planner's Autopilot Pause depended on the chat model's level;
- a recovery fault archived after an Emergency Stop could arrive active;
- Now playing hid an unsettled fault while motion was unavailable;
- a restored fault's notification took the time the app reopened;
- some docs kept alpha wording or an old Go minimum.

No string, dependency or goroutine is added. No idle-RSS or cold-start change is
claimed.

## 2026-12-07 — Review bug fixes after alpha.94

Both columns were built here with Go 1.26.11, `CGO_ENABLED=0`,
`-buildvcs=false -trimpath` and `-ldflags "-s -w"`, alpha.94 from a clean
`git archive` of `d8b484be`. Gzip is level 9 for both columns.

| Measurement | Windows alpha.94 | Review bug fixes |
| --- | ---: | ---: |
| Stripped executable | 26,151,424 | 26,160,640 (+9,216, 0.04%) |
| Canonical UI, 25 files | 3,091,943 | 3,092,693 (+750, 0.02%) |
| Main JavaScript, raw / gzip | 860,630 / 233,480 | 860,786 / 233,534 |
| Main CSS, raw / gzip | 199,878 / 34,522 | 200,118 / 34,560 |

The weight is the persisted fault record, the chat fault note and the shared
Autopilot Edge gate. No string, dependency or worker is added. The fault record
adds one background writer goroutine for the server's lifetime and one app_kv
document of at most 1 KiB. An idle motion stream now sends about one frame a
second instead of eight. No idle-RSS or cold-start change is claimed.

## 2026-11-30 — Cloud starvation recovery and visible faults

Both columns were built here with Go 1.26.11, `CGO_ENABLED=0`,
`-buildvcs=false -trimpath` and `-ldflags "-s -w"`, alpha.93 from a clean
`git archive` of `8d07b806`. Gzip uses the default level for both columns.

| Measurement | Windows alpha.93 | Starvation recovery |
| --- | ---: | ---: |
| Stripped executable | 26,075,136 | 26,122,240 (+47,104, 0.18%) |
| Canonical UI, 25 files | 3,083,227 | 3,091,943 (+8,716, 0.28%) |
| Main JavaScript, raw / gzip | 857,422 / 232,052 | 860,630 / 232,930 |
| Main CSS, raw / gzip | 199,835 / 34,550 | 199,878 / 34,558 |

The weight is the starvation recovery, the fault record and archive route, the
fault view in Now playing and notifications, and 15 strings in each of five
locales. No dependency, worker or goroutine is added. The fault archive is one
more bounded app_kv document of at most 1 MiB, written only when the engine
ends a run itself. No idle-RSS or cold-start change is claimed.
[ADR 0077](decisions/0077-cloud-starvation-recovery-and-visible-faults.md)

## 2026-11-28 — Live Edge controls and desktop shortcuts

Matched Windows amd64 builds used Go 1.26.11, `CGO_ENABLED=0`,
`-buildvcs=false -trimpath` and `-ldflags "-s -w"`. Sizes in bytes include the
embedded frontend. The keyboard diagram loads with setup or Settings.

| Measurement | Windows alpha.92 | Live Edge controls |
| --- | ---: | ---: |
| Stripped executable | 25,814,016 | 26,075,136 |
| Main JavaScript, raw / gzip | 838,381 / 226,286 | 857,422 / 232,607 |
| Main CSS, raw / gzip | 196,888 / 33,993 | 199,835 / 34,511 |

The current column includes the Now Playing clock and the peer-review fixes.
[Edge controls and Now Playing review](edge-and-now-playing-review-2026-11-28.md)

Signed-in GPT-6.1 Terra at Advanced with reasoning passed all eighteen steps
in each of Dynamic, Pattern Library, Layered and Creative v2 on a simulated
Handy in three runs. A conversational request for stillness used one completion.
Direct Pause and Stop each used zero. A
separate replay restored 64 earlier messages from the same chat. A current
pace adjustment increased the hold from 20% to 25%, a partial correction
kept it at 25%, and an explicit Return eventually restored 80%. The selected
planner also honored a next-only instruction of 76 seconds and a 24% return.
The setup-selected local Gemma 4 E4B (Simple) and 12B (Intermediate) each
passed three ordinary-chat and Stop checks through the pinned b11533 runner.

Separate button trials used Faster, Faster, then Gentler on the same moving
hold. Times measure the HTTP response after the press on the simulator.

| Setup model | Commanded paces | Three press latencies |
| --- | --- | --- |
| Gemma 4 E4B, Simple | 20 → 22 → 25 → 23% | 270–411 ms on demand |
| Gemma 4 12B, Intermediate | 20 → 21 → 22 → 21% | 327–427 ms on demand |
| GPT-6.1 Terra, Advanced with reasoning | 20 → 23 → 26 → 23% | 1–2 ms with both alternatives ready |

An earlier E4B trial chose 45% from 20% in one tap. The button contract now
exposes a relative nudge range and validates the direction and magnitude before
dispatch. After three consecutive Gentler presses and Stop, the next new
entry was 19% on both local models and 18% with Terra. A separate application
restart test used a single requested change from 20% to 15%. The same saved
chat then entered at 17% and a different chat entered at 20%. Speculative
choices and interrupted requests produced no stored feedback.

The live Advanced chat suite exercised the exact messages “Edge now” and
“Pause”. Pause kept the Emergency Stop sequence and its resume destination.
With the optional Autopilot permission enabled, Terra separately chose both
buttons on an already running simulator and correctly attributed each hold to
Autopilot on readback. With permission off, the choices are absent from the
model request. Browser and component checks cover automatic hotkeys, text
entry, shortcut recording, native Stop activation and hands-free listening.

The curves compiled by the shared engine retained their 25–75% travel during
the 20%, 25% and 42% hold tests. Their four-stroke periods measured 4.456,
3.752 and 2.392 seconds respectively. An earlier build acknowledged the
42% request and commanded 21%. The entry fit now applies at entry and an
explicit adjustment uses the shared engine's normal pace limits. A desktop
browser replay exercised both keyboard presets and both setup paths. Stop
remained visible at 1200 × 680, 1024 × 490, 390 × 700 and 320 × 568. These
measurements describe simulated commands. Physical activation and comfort
still require device feedback.
[Control behavior](ui-design.md#holding-control) · [Model contract](decisions/0076-edge-feedback-in-the-planning-role.md)

## 2026-11-27 — Saved-chat recall and worker lifecycle review

With Go 1.26.11 on Windows amd64, the stripped core grew from 25,788,416
bytes on the reviewed Edge branch (`a0f6005b`) to 25,812,480 bytes. Both
builds used `CGO_ENABLED=0`, `-buildvcs=false -trimpath -ldflags "-s -w"`.
The main browser entry grew from 838,321 to 838,381 bytes, or 226,270 to
226,286 bytes with gzip. The stylesheet measured 196,888 bytes raw and
33,993 bytes with gzip on both builds. The model and simulator results are
in the [peer review](app-peer-review-2026-11-27.md).

The release candidate's check for stale motion-loop errors brought the
stripped core to 25,814,016 bytes using the same build settings.

## 2026-11-27 — Edge admission, responsiveness and feedback

Matched Windows amd64 builds used Go 1.26.11, `CGO_ENABLED=0`,
`-buildvcs=false -trimpath` and `-ldflags "-s -w"`. Asset sizes refer to the
main entry loaded by the embedded release UI.

| Measurement | Alpha.91 | Edge update |
| --- | ---: | ---: |
| Stripped Go core | 25,712,128 bytes | 25,786,880 bytes |
| Main JavaScript, raw / gzip | 836,187 / 225,705 bytes | 838,321 / 226,270 bytes |
| Main CSS, raw / gzip | 196,634 / 33,953 bytes | 196,888 / 33,993 bytes |
| Prepare a 35% full sweep's holding target | 2.12 ms | 0.13 ms |
| Allocated per hold preparation | 331,683 bytes | 26,976 bytes |

The recipe benchmark used five runs of 250 presses. Its median includes
validation of the fitted hold. The optional feedback table retains two moving
observations and the latest still pause per qualifying chat. In a 1,000-message
SQLite fixture, checking the planner's conversation revision with a 48 KiB
last message cost 10.7 µs and 1,160 bytes per check, down from 126.4 µs and
51,206 bytes. These are medians from five runs of 500 checks on one CPU.
[Motion, transport and model trials](edge-feedback-review.md)

## 2026-11-27 — Cloud refill timing and saved chat evidence

On Windows amd64 with Go 1.26.11, the stripped pure-Go core measured
25,710,592 bytes, up 68,608 bytes from alpha.90 (25,641,984). Both builds used
`CGO_ENABLED=0`, `-trimpath`, the same embedded version and commit, and
`-ldflags "-s -w"`.
The Cloud delay replay and chat evidence limits are described in the
[HSP invariants](hsp-v4-invariants.md) and [LLM control surface](llm-control-surface.md).

## 2026-11-27 — Inkling action schema and Gemma history

On Windows AMD64, the stripped Go core measured 25,641,472 bytes on alpha.90
(`4286ae43`) and 25,643,008 bytes with the Inkling PR and its scoped schema
fix (+1,536 bytes). Both builds used Go 1.26.11, `CGO_ENABLED=0`,
`-buildvcs=false -trimpath` and `-ldflags "-s -w"`. The schema fix restores
16 bytes of input budget on each default Gemma profile. In a conversation at
the admission limit this kept the oldest user message available for recall.
[Regression review](inkling-local-evaluation-2026-11-21.md#gemma-and-gpt-regression-review)

## 2026-11-27 — Optional Xet downloads for managed voice modules

On Windows AMD64, both the Faster Qwen Python 3.11 and Chatterbox Python 3.10
test environments resolved Hub 0.36.2 with `hf-xet` 1.8.0. Its wheel download
was 3,911,559 bytes. The installed package accounted for 9,822,762 bytes per
environment, excluding model data and transfer caches. The module installer
fetches this wheel on demand. It adds no dependency to the Go core or browser
bundle. [Wheel and license](https://pypi.org/project/hf-xet/1.8.0/) ·
[Managed voice download behavior](voice-tts-modules.md)

## 2026-11-25 — ElevenLabs refactor and voice browser

The comparison base is the stylesheet fix at `8d5d9efe`. Binaries used Go
1.26.11, `CGO_ENABLED=0`, `-trimpath` and `-ldflags "-s -w"`. Sizes are bytes,
and gzip uses Python with `mtime=0`.

| Measurement | Base | ElevenLabs refactor |
| --- | ---: | ---: |
| Stripped core | 25,436,672 | 25,641,984 (+205,312) |
| Stripped `voice-elevenlabs-worker` | 6,439,936 | 6,799,872 (+359,936) |
| Main JS, raw / gzip | 827,620 / 223,592 | 836,187 / 225,705 |
| Main CSS, raw / gzip | 196,634 / 33,953 | unchanged |
| Settings chunk JS, raw / gzip | 184,038 / 49,005 | 206,342 / 55,342 |
| Settings chunk CSS, raw / gzip | none | 3,574 / 1,037 |
| Four lazy locale bundles, raw | 1,313,123 | 1,348,715 (+35,592) |
| Entire canonical `web/dist` tree | 2,959,141 | 3,029,951 (+70,810) |

The core grows by the shared ElevenLabs client, its routes and the larger
embedded UI. No dependency was added. Nothing new runs at startup, and the core
calls ElevenLabs only while Voice settings shows the ElevenLabs provider. The
voice browser and delivery controls load with the Settings chunk. Chat's
status line and the English strings account for the main-script growth. The
stripped core remains below the 30 MB target.

## 2026-11-25 — Shared stylesheets load with the app shell again

Alpha.89 moved nine feature stylesheets into route chunks. Seven of them
style components that also render on other routes. Chat's Autopilot card, the
persona switcher, the device connection choices and several settings panels
therefore rendered unstyled until their owning route had loaded. Those seven
sheets load with the app shell again, in their earlier cascade order. Modes and
Videos keep their route-only sheets. Sizes are bytes, and gzip uses Python with
`mtime=0`.

| Measurement | alpha.89 (`1b80d72e`) | This change |
| --- | ---: | ---: |
| Main CSS, raw / gzip | 122,700 / 22,178 | 196,634 / 33,953 |
| All CSS, raw | 226,006 in 8 files | 226,002 in 4 files |
| Main JS, raw / gzip | 827,779 / 223,651 | 827,620 / 223,592 |
| Entire canonical `web/dist` tree | 2,959,304 | 2,959,141 |
| Stripped core, Go 1.26.11, `CGO_ENABLED=0`, `-trimpath -ldflags "-s -w"` | 25,437,184 | 25,436,672 |

A first visit now fetches 11,775 more compressed bytes of CSS. Settings,
Setup, Personas and Pattern library no longer fetch a separate stylesheet. The
main stylesheet stays below the 207,527 / 35,619 B it was before alpha.89. No
dependency was added. The ownership check runs only in `npm test`.

## 2026-11-21 — Inkling local model evaluation

The stripped Windows amd64 core measured **25,437,184 bytes** on the release
baseline `1b80d72e` and on the local action-schema change. Selecting the
local motion guidance for Inkling brought the total to **25,438,208 bytes**
(+1,024 bytes). The builds used Go 1.26.11, `CGO_ENABLED=0`,
`-buildvcs=false`, `-trimpath` and
`-ldflags "-s -w"`. The runner and model weights used in the evaluation are
external to the binary. The simulator comparison reports first-pass motion,
readbacks, unexpected motion on holds and end-to-end latency separately.
[Model evaluation](inkling-local-evaluation-2026-11-21.md)

## 2026-11-18 — Review of prompt admission and retained-history replay

The stripped Windows amd64 core grew from 25,425,920 bytes on `9a4c36cf` to
25,437,184 bytes (+11,264). Both used Go 1.26.11, `CGO_ENABLED=0`, `-trimpath`
and `-ldflags "-s -w"`. The review added no dependencies or shipped browser assets.
Managed Simple and Intermediate Layered chat at 32K or above now retains
96 messages within 24,000 bytes. Both models applied the corrected cue
72 messages back on 2/2 wordings, up from 0/2 at 64 rows.

| Final 339-turn replay | First pass / completed | Pace intent and preservation /136 | Median / p95 |
| --- | ---: | ---: | ---: |
| E4B Simple | 324 / 336 | 122 | 968 / 1,763 ms |
| 12B Intermediate | 332 / 338 | 132 | 2,019 / 3,131 ms |
| Signed-in Terra Advanced Low | 337 / 338 | 136 | 3,574 / 7,360 ms |

The final local captures admitted up to 96 history messages and recorded
zero essential-input overflows. At the 16K Simple minimum, a compact
reference recovered the six cold starts that previously failed admission.
[Per-profile latency, paired E4B repeats and calibration checks](opus-motion-review-2026-11-18.md)

## 2026-11-18 — Replay of installed conversations

Seven retained conversations supplied 339 requests for each full replay. The
baseline was `bcbd7358`. Both local builds used CUDA b11533 on the same
RTX 5070 Ti. The hosted runs used the same signed-in Terra Low connection.
Times include inference, any repair, and admission by the shared engine.

| Measurement | Before | Selected |
| --- | ---: | ---: |
| Signed-in Terra, median / p95 (339 requests) | 4,900 / 7,739 ms | 3,435 / 7,010 ms |
| Terra, pace intent with the rest of the score preserved | 107/136 | 136/136 |
| Terra, median generated tokens on those pace requests | 126.5 | 51 |
| Gemma E4B Simple, median / p95 (339 requests) | 908 / 2,214 ms | 903 / 1,674 ms |
| E4B, pace intent with the rest of the score preserved | 122/136 | 128/136 |
| Gemma 12B Intermediate, median / p95 (339 requests) | 2,058 / 3,235 ms | 2,089 / 3,389 ms |
| 12B, pace intent with the rest of the score preserved | 131/136 | 131/136 |
| Interactive schema and prompt preparation, Intermediate | 283 µs, 297,190 B/op | 211 µs, 230,502 B/op |
| Interactive schema and prompt preparation, Advanced | 1.114 ms, 493,096 B/op | 0.844 ms, 317,145 B/op |
| Stripped Windows amd64 pure-Go core | 25,409,536 B | 25,425,920 B (+16,384 B) |

The preparation benchmark compared identical schema and prompt bytes. It
measures CPU work outside inference. The binary comparison used Go 1.26.11,
`CGO_ENABLED=0`, `-trimpath` and `-ldflags "-s -w"`. The chat-history
replay and trajectory exporter run as development tools. [Per-profile
outcomes, conversation lengths and runner comparisons](installed-chat-replay-2026-11-18.md)

## 2026-11-18 — Setup-selected model motion

Windows amd64, Go 1.26.11, RTX 5070 Ti. Both stripped cores used
`CGO_ENABLED=0`, `-trimpath` and `-ldflags "-s -w"`. The baseline runtime
was `72faf347`. Browser assets and dependency manifests have no changes in
this follow-up.

| Measurement | Baseline | Selected |
| --- | ---: | ---: |
| Pure-Go core | 25,401,344 B | 25,409,536 B (+8,192 B) |
| Gemma E4B Simple, median model-backed turn | 970 ms | 1,030 ms |
| Gemma 12B Intermediate, median model-backed turn | 1,869 ms | 2,166 ms |
| Terra Advanced Low, median model-backed turn | 3,623 ms | 3,652 ms |
| E4B calls for 112 model-backed requests | 142 | 116 |
| 12B calls for 112 model-backed requests | 119 | 112 |
| Terra calls for 122 model-backed requests | 122 | 122 |

The medians cover model generation, retries and backend admission in the
simulator. The two local configurations used 32,768 context tokens. The
signed-in Terra connection used 131,072. Timing includes provider load
variation and concurrent host activity. [First-pass scores and failed cases](default-model-motion-review-2026-11-18.md)

## 2026-11-17 — Multi-turn motion and conversation history

The comparison uses the architecture branch at `d8188233` plus the evaluation
fixture at `16397a58`. The Windows amd64 core used Go 1.26.11,
`CGO_ENABLED=0`, `-trimpath` and `-ldflags "-s -w"`.

| Measurement | Baseline | Final |
| --- | ---: | ---: |
| Stripped core | 25,393,152 B | 25,401,344 B (+8,192 B) |
| Granite 3B median model-backed turn, local Ollama | 400 ms | 421 ms |
| ChatGPT Terra Low median model-backed turn | 3,793 ms | 3,786 ms |
| Granite 3B input on the 230-message read-back | 7,196 tokens | 14,612 tokens |
| ChatGPT input on the same read-back | 18,422 tokens | 18,444 tokens |

The latency samples include retries and exclude deterministic Stop. Each
provider and build ran 110 matched turns against a simulated transport. The
selected local Advanced long window was 131,072 tokens. The implementation
adds no dependencies or embedded browser assets.
[Request-level results and conditions](motion-request-quality-2026-11-17.md)

## 2026-11-17 — Architecture review

The comparison uses the fresh release base `bafc7ec4`, Windows amd64, Go 1.26.11 and a Ryzen 9 9950X3D. Sizes are bytes. Memory is decimal MB for the Go process alone. [Implementation and regression coverage for all 19 items](architecture-review-implementation-2026-11-17.md)

| Measurement | Release base | Architecture branch |
| --- | ---: | ---: |
| Pure-Go core, `-trimpath -ldflags "-s -w"` | 25,294,336 B | 25,393,152 B |
| Entire canonical `web/dist` tree | 2,958,849 B | 2,959,304 B |
| Main JS, uncompressed | 1,358,102 B | 827,779 B |
| Main JS, HTTP body with gzip accepted | 1,358,102 B | 224,237 B |
| First Diagnostics visit, all JS and CSS response bodies | 1,565,629 B across 2 files | 324,350 B across 7 files |
| Process start to first healthy HTTP response, five fresh profiles | 93.3 ms median (82.0–120.9) | 84.4 ms median (77.6–99.8) |
| Interactive target HTTP latency, 50 requests, median / p95 | 0.63 / 1.02 ms | 0.51 / 0.76 ms |
| Tenth edit’s selected handoff lead, median of five bursts | 9,993 ms | 1,995 ms |
| Interactive accepted tail after those bursts, median | 10,988 ms | 1,990 ms |
| Creative v2 preparation, speed 75 | 10.24 ms, 6,801,363 B, 150,096 allocations | 8.56 ms, 3,425,232 B, 9,872 allocations |
| Full state, 4,096 catalog rows, one tab | 0.687 ms, 69,300 B, 560 allocations | 0.207 ms, 63,247 B, 396 allocations |
| Full state, same database, eight sequential tab requests | 7.682 ms, 554,373 B, 4,480 allocations | 2.109 ms, 505,974 B, 3,168 allocations |

The browser transfer figures count actual first-request HTTP bodies for the English Diagnostics route. The entry alone is 83.5% smaller on the wire. The whole embedded tree grew 455 B and the stripped core grew 98,816 B. New npm dependencies run only during development and CI.

The HTTP trials alternated builds, created a fresh data directory for each start and used a persistent loopback connection for ten speed edits. The latency interval ends when the response is read. A separate fixed-playback-clock regression compares accepted geometric points and measures the tenth edit’s first difference at 2,000 ms. CPU figures are medians of three single-CPU benchmark executions. On the same 4,096-point program the full internal snapshot takes 4.90 µs and 65,728 B, and the browser projection takes 0.30 µs and 128 B.

### One hour with a Diagnostics tab

Each isolated simulator played `flow-full-sweeps` at 25% for 3,600 seconds. One headless Chrome Diagnostics tab retained its state poll and motion stream. A supervising client renewed its controller lease and sampled the core every 30 seconds. There were 120 samples per build. Warm and final columns below use medians of the 5–10 and 55–60 minute windows. The command counter includes setup and Stop.

| Core and transport observations | Release base | Bounded-history candidate |
| --- | ---: | ---: |
| Warm / final working set | 83.54 / 70.82 MB | 81.98 / 54.19 MB |
| Warm / final private bytes | 66.68 / 72.53 MB | 64.39 / 66.24 MB |
| Accepted tail lead, p5 / median / p95 | 415 / 832 / 1,312 ms | 466 / 883 / 1,340 ms |
| Accepted tail lead, min–max | 396–1,381 ms | 398–1,393 ms |
| Last Stop, elapsed client request | 3.37 ms | 4.81 ms |
| Successful commands / additional commands during 2 s after Stop | 3,604 / 0 | 3,604 / 0 |

Both owners acknowledged a Stop and both engines finished idle. The candidate also returned explicit transport confirmation. Steady and stopped trace exports were captured in each isolated profile. The candidate soak used the bounded 64-entry recorder and the same steady playback code as the final build. Final work on conflict handling, snapshot ordering, route loading and simulator lifecycle was checked separately on the completed branch. The soak covered one active stream with a browser and no model generation. Windows working-set trimming and concurrent background work limit what this single pair can establish about RSS.

The stripped core and cold-start results meet the 30 MB and 500 ms targets. The candidate’s final active working set is below 80 MB, while its 5–10 minute median was 81.98 MB. Final working set growth was within the +20% one-hour threshold. The idle review process after a text-only model turn and with one Diagnostics tab measured 79.92–80.12 MB across ten samples over 27 seconds. The **40 MB idle target remains open**. Browser and model processes are excluded from all RSS figures.

## 2026-11-14 — Windows branding integration review

- Independently reproduced the preceding icon measurement with Go 1.26.11 and
  the same flags: **26,790,912 -> 26,966,528 B** (+175,616 B). No browser or
  dependency change. All seven artwork files preserve Claude's bytes.
- The local test-only `0.0.0-pr88` setup is 23,709,454 B. Windows loaded all
  ten icon sizes from both the core and setup; the unbranded baseline has no
  icon group. See the [integration review](windows-branding-integration-review-2026-11-14.md).
- No new idle-memory or cold-start benchmark is claimed by this measurement.

## 2026-11-13 — Windows icon and installer artwork

- No new dependency. The icon resource is written by a standard-library
  generator and committed beside the core command
  ([ADR 0074](decisions/0074-windows-icon-and-installer-artwork.md)).
- Same-toolchain Windows amd64 core (`CGO_ENABLED=0`, `-trimpath`, `-w`,
  symbols retained): **26,790,912 -> 26,966,528 B** (+175,616 B), all of it
  the ten-size icon. The browser payload is unchanged.
- Local unsigned setup built with the release script: 23,707,528 B. Idle
  memory and cold start were not re-measured: no code that runs changed.

## 2026-11-13 — Brand mark and palette catalog

- No new dependency. The mark's geometry is bundled in the main script and the
  19 retired palettes leave the stylesheet
  ([ADR 0073](decisions/0073-brand-mark-and-palettes.md)).
- Main JS **1,354,048 -> 1,358,102 B** (+4,054 B), gzip **364,155 -> 366,522 B**
  (+2,367 B). CSS **212,901 -> 207,527 B** (-5,374 B), gzip **37,116 ->
  35,619 B** (-1,497 B). `index.html` **2,491 -> 2,874 B** (+383 B) for the
  static tab icon. Gzip uses Python `gzip`, level 9, `mtime=0`.
- Same-toolchain Windows amd64 core (`CGO_ENABLED=0`, `-trimpath`, `-w`,
  symbols retained): **26,792,448 -> 26,790,912 B** (-1,536 B). No motion,
  transport or model code changed. Runtime checks and limits are recorded in
  [the release review](alpha87-release-review-2026-11-13.md).
- Isolated review app after real local generation and theme saves: **32.64 MiB**
  working set, one idle sample. This is not a soak or browser-memory benchmark;
  no new dependency or startup request was introduced.
- Process start to the server-start announcement: **95.77 ms**, one
  sample. This excludes model readiness and browser first paint.

## 2026-11-12 — Native tempo / Graphite review follow-up

- No new shipping dependency or parallel frontend. Canonical main JS:
  1,354,048 bytes (364,155 gzip), versus base 1,343,882 bytes (360,156 gzip):
  +10,166 raw / +3,999 gzip bytes for the combined native/UI work.
- Windows amd64, `CGO_ENABLED=0`, `-trimpath -ldflags='-s -w'`:
  25,120,256 bytes. The earlier native review build with those flags was
  25,089,024 bytes; this follow-up adds 31,232 bytes. Unstripped debug builds
  are not compared with that shipping measurement.
- Isolated review process: 27.90 MiB idle working set after startup; 37.77 MiB
  observed during simulated Autopilot/Edge, with 198 trace rows. This is an
  observation, not a long-duration memory-soak result. Model workers are separate.
- Full evidence and remaining physical checks:
  [completion review](vacuglide-completion-review-2026-11-12.md).

## 2026-11-12 — VacuGlide tempo channel

Against alpha.85 `f4e67ef6`, both built on this host with Go **1.26.11**,
Windows amd64, `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`:

- **Core, including the canonical embedded UI:** **24,877,056 -> 25,111,040 B**
  (+233,984 B, 0.94%). Re-measured after Codex's completion and the Graphite
  realignment. The new code:
  - the engine's tempo channel, its follower and engine-owned air steps;
  - six seeded routines;
  - the tempo chat and Autopilot contracts;
  - the HTTP routes.

  The VacuGlide's averaging renderer is removed.
- **Canonical UI:** **2,938,259 -> 2,957,555 B** (+19,296 B, 0.66%), nine files
  before and after.
  - Main JS: **1,343,882 -> 1,353,081 B** (+9,199 B); gzip -9 **360,156 ->
    362,831 B** (+2,675 B). The added weight is the Now playing card and the
    Play card. The old tempo, vibration and live visualizer readouts are
    removed, along with the five Autopilot timing switches (ADR 0072).
  - CSS: **210,443 -> 212,819 B** (+2,376 B).
- **Runtime:** no new dependency, worker or goroutine. Tempo frames ride the
  existing engine dispatch only while a tempo device plays. Handy-only runs
  carry no tempo.

No idle-RSS, cold-start or physical-pace improvement is claimed. See
[ADR 0071](decisions/0071-vacuglide-native-tempo.md).

## 2026-11-12 — Alpha.85 reviewed integration

Updates' final integration uses Go **1.26.11** for GO-2026-6859 and includes
the public-origin reconnect correction plus stale-pacer/client-bound-clock
guards. Matched Windows amd64 builds with `CGO_ENABLED=0 -trimpath
-buildvcs=false -ldflags '-s -w'` measure alpha.84 at **24,494,080 B** and
the final candidate at **24,877,056 B** (+382,976 B, 1.56%). The separate
Go 1.26.10 source measurements below remain historical.

The final canonical UI is **2,938,259 B** across nine files (+52,726 B,
1.83% against alpha.84). Main JS is **1,343,882 B**, gzip **360,156 B**
(+20,241 / +4,510 B). CSS remains **210,443 / 36,663 B**. Gzip uses Python
with `mtime=0`. No new dependency or worker, and no idle-RSS, cold-start or
physical-pace improvement is claimed.

### Original source handoff measurement

Same-host alpha.84 baseline and final source, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`:

- Core including the canonical UI: **24,495,104 -> 24,881,152 B**
  (+386,048 B, 1.58%). The symbol-retaining `-w` review builds, with identical
  version flags, measured 26,119,168 -> 26,541,056 B (+421,888 B).
- Canonical UI: **2,885,533 -> 2,938,413 B** (+52,880 B, 1.83%).
  This includes both Claude features, corrected device wording and ChatGPT
  host-sign-in guidance in all five locales.
- No dependency or worker added. No idle RSS/cold-start improvement is claimed.
  The new device pacers run only for connected devices; default Handy-only
  operation keeps the existing motion path.

See [the integration review](alpha85-release-review-2026-11-12.md). The
November 11 figures below describe Claude's earlier device-only snapshot.

## 2026-11-11 — Autoblow Ultra and VacuGlide

Against alpha.84 `0af9655d`, Windows amd64 Go 1.26.10, `CGO_ENABLED=0
-trimpath -buildvcs=false -ldflags '-s -w'`, both built on this host:

- Core including the canonical embedded UI: **24,495,104 -> 24,836,608 B**
  (+341,504 B). By unstripped symbol size, the new code is:
  - the two transport owners, about 70 KB;
  - the in-process Autoblow simulator, about 26 KB (compiled in for
    `-simulate-motion`, like the Intiface one);
  - HTTP handlers, about 22 KB;
  - the cloud client, about 13 KB.

  The rest is the runtime's function tables, which grow with code, and the UI.
- Canonical UI: **2,885,533 -> 2,932,203 B** (+46,670 B), nine files before
  and after, including 60 new strings in each of five locales. Main JS
  **1,323,641 -> 1,341,577 B** (+17,936 B), gzip **355,646 -> 359,551 B**
  (+3,905 B; Python gzip, `mtime=0`). CSS unchanged at **210,443 / 36,663 B**.
- No new third-party dependency or worker process. Each connected device
  holds one HTTP keep-alive connection and one event stream. It also runs a
  pacer goroutine and a health read every five seconds. Nothing runs for a
  device that is not connected.

No idle RSS or cold-start change is claimed. See
[ADR 0069](decisions/0069-autoblow-cloud-devices.md).

## 2026-11-09 — Alpha.84 scene feedback and explicit Advanced Stop

Same Windows amd64 Go 1.26.10, `CGO_ENABLED=0 -trimpath -buildvcs=false
-ldflags '-s -w'` measurement as alpha.83: **24,490,496 -> 24,495,104 B**
(+4,608 B), including the unchanged canonical UI (**2,885,533 B**, nine files).
No dependency, worker, timer, frontend asset or successful-request inference
round is added. The scene guide applies only to Advanced live chat; local
Simple/Intermediate prompts retain their existing behavior. Observed trial
latency increased about 0.7–0.8 seconds at the median; the
[review](roleplay-flow-review-2026-11-09.md#independent-release-review-and-corrections)
records that tradeoff and the uncontrolled comparison limits. No idle RSS or
cold-start improvement is claimed.

## 2026-11-09 — Alpha.83 Edge explanations and Advanced follow-through

Against alpha.82 `98f2ea83`, reviewed source `f2819daf`, Windows amd64
Go 1.26.10, `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`:

- Core including canonical embedded UI: **24,478,720 -> 24,490,496 B**
  (+11,776 B). The baseline was rebuilt with the same flags on this host.
- Canonical UI: **2,884,094 -> 2,885,533 B** (+1,439 B), nine files before
  and after. Main JS **1,323,379 -> 1,323,641 B** (+262 B), gzip
  **355,603 -> 355,646 B** (+43 B). CSS remains **210,443 B**, gzip **36,663 B**.
- No dependency, worker, model inference round or timing-floor change. Recent
  planning observations are bounded to three distinct scores finished within
  three minutes. Simple/Intermediate prompts retain their bytes.
- Remeasured after the CI-discovered diagnostic-retention correction: core
  remains **24,490,496 B** and UI is unchanged. Completed correction attempts
  use the existing two-second diagnostic persistence bound, with no new
  retry, worker or model call. Controlled writer-contention regressions cover
  retained failure evidence and a writer that remains blocked.

Source review's unstripped dev build was 33,246,208 B. Its post-test idle
working set/private bytes were 90,804,224/65,572,864 B; that is a dev-session
observation, not a comparable release idle/active RSS or cold-start benchmark.
No new performance improvement is claimed. Release packaging continues to
retain symbols for exact-binary vulnerability scans. See the
[integration review](alpha83-release-review-2026-11-09.md) and
[source evaluation](autopilot-followthrough-review-2026-11-08.md).

## 2026-10-31 — Position reset and recheck

Same Windows amd64 Go 1.26.10 stripped pure-Go flags as the pace review:
**24,438,272 -> 24,478,720 B** (+40,448 B), including the embedded UI and all
five locale catalogs. Main JS **1,319,862 -> 1,323,379 B** (+3,517 B), gzip
**354,752 -> 355,603 B** (+851 B). Main CSS **210,037 -> 210,443 B** (+406 B),
gzip **36,604 -> 36,663 B** (+59 B). One small conditional recovery notice is
shared between Chat and the device panel; no dependency or persistent worker
was added. The reset's read has a 15-second bound and runs only on explicit
request. Directional fitting retains its 16-pass local bound and uses the
existing bounded common-clock solver if those passes are exhausted. No new idle
RSS or cold-start performance claim is made. Updates remeasured after the
arrival-telemetry classification correction: **24,478,720 B**, unchanged with
the same stripped flags; no UI source changed in that follow-up. See the
[position-reset follow-up](session-pace-recovery-2026-10-31.md#position-reset-follow-up).

## 2026-10-31 — Directional field fitting and startup arrival failures

Windows amd64 Go 1.26.10, `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`:
core plus embedded UI **24,434,688 -> 24,438,272 B** (+3,584 B). The canonical
UI remains unchanged. No dependency, worker, timer or model inference step was
added. Curve compilation remains bounded to 16 joint/contrast fitting passes;
unchanged symmetric motion retains the existing path. No new RSS or cold-start
performance claim is made. See the [session review](session-pace-recovery-2026-10-31.md).

## 2026-10-30 — Alpha.81 repair-persistence follow-up

With the same Windows amd64 Go 1.26.10 and stripped pure-Go measurement flags
below, core plus UI is **24,434,688 B** (+1,024 B over the combined review;
+20,480 B versus alpha.80). UI remains **2,871,754 B**. No dependency or worker
is added. Repairable failed responses receive up to two seconds to persist their
diagnostic record instead of 500 ms; successful responses and motion timing are
unchanged. The bounded writer-contention and rollback tests accompany
[ADR 0053](decisions/0053-hosted-chat-response-repair.md).

## 2026-10-29 — Alpha.81 combined release review

Includes PR #358 and OpenRouter planning/routing against alpha.80 `1f89a3b9`,
Windows amd64 Go 1.26.10, `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`:
core including UI **24,414,208 -> 24,433,664 B** (+19,456 B); canonical UI
**2,862,704 -> 2,871,754 B** (+9,050 B). No dependency, worker or inference round
added. Companion dispatch retains its existing cadence; changes affect renderer
constants and backend facts. No new RSS, startup or physical-acceptance claim.
See the [combined review](alpha81-release-review-2026-10-29.md).

## 2026-10-29 — Advanced (no reasoning) and OpenRouter limits

Against `1f89a3b9` (alpha.80), Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`:

- Core including embedded UI: **24,414,208 -> 24,420,352 B** (+6,144 B).
- Canonical UI: **2,862,704 -> 2,869,517 B** (+6,813 B), from one capability
  option, one host-order select and translations.

No dependency, worker, timer or inference step is added. The no-reasoning
level's private note is part of the same generation. On DeepSeek V4.1 Flash it
added about 0.1 s to the median, with completions of about 200 tokens. The
level is opt-in; Advanced prompts are byte-identical.

Connection requests now apply their level's output floor: 512 tokens for
Intermediate and 1,024 for both Advanced levels. The previous inherited global
default of 256 cut off about 40% of DeepSeek's Advanced replies. OpenRouter's
reasoning reserve now follows the effort, from 2,048 to 8,192 tokens, capped at
a quarter of the context. These are ceilings, not instructions to lengthen answers. New
OpenRouter connections ask for the fastest hosts. No RSS or startup claim is
made. See the [parity review](openrouter-deepseek-parity-review-2026-10-29.md).

## 2026-10-29 — OpenRouter regression review follow-up

Against `31898408`, canonical UI **2,861,586 -> 2,862,704 B** (+1,118 B).
Windows amd64 pure-Go core including UI **24,410,112 -> 24,414,208 B**
(+4,096 B), with the same `-trimpath -buildvcs=false -ldflags '-s -w'`
flags. The selector preserves explicit Off, distinguishes loading metadata
from unsupported settings, and displays the advertised default effort.

OpenRouter's 2,048-token reasoning allowance now applies to every generation
path before input admission, not just Check model. Larger requested budgets
are retained; explicit Off, ChatGPT/OpenAI and local budgets are unchanged.
The ceiling does not force a longer answer, but a reasoning model can now use
more tokens instead of truncating. No latency/cost improvement is claimed.
Advanced Layered Autopilot/reviewer facts use the same length names as their
schema (+8 bytes per score); error feedback follows that vocabulary too.
Simple/Intermediate prompts and motion values/validation remain unchanged.
No dependency, worker, timer or extra inference step is added. No RSS/startup
claim is made. See the [review disposition](openrouter-reasoning-review-2026-10-29.md#independent-regression-review-follow-up).

## 2026-10-29 — OpenRouter reasoning and Advanced Layered vocabulary

Against `9247dc54` (application code `a97ddbe0`), Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core including
embedded UI **24,390,656 -> 24,410,112 B** (+19,456 B; section-aligned).
Canonical UI **2,856,207 -> 2,861,586 B** (+5,379 B). No dependency, worker,
motion loop or inference step is added. OpenRouter reuses its existing
fifteen-minute catalogue cache for reasoning capabilities. Check model permits
a 2,048-token total completion budget when reasoning may be enabled, instead
of prematurely exhausting a 64-token check; it remains one explicit call.

The Advanced Layered response schema grows by about 3.8 KB in the evaluated
fixtures, within the existing 64K context floor; Simple/Intermediate stay
unchanged. Seven matched Terra calls per version measured median **3.672 ->
3.812 s**; final DeepSeek trials measured **1.278 s** median. Small sequential
samples with mixed cache warmth are not evidence of a fixed latency delta.
No RSS or startup claim is made. See the
[model and implementation review](openrouter-reasoning-review-2026-10-29.md).

## 2026-10-29 — Top-speed reversals

Against alpha.79 `f21853ab`, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core including
embedded UI **24,376,832 -> 24,390,656 B** (+13,824 B; section-aligned). The
canonical UI is unchanged. No dependency, worker, timer or model call is added;
fitting tries at most thirteen extra cruise candidates, and only for requests
above 75%. Two 300 ms benchmark repetitions (Ryzen 9950X3D, GOMAXPROCS=3)
measure full/compound/default-field compilation at 100% at approximately
**0.81/0.95/11.18 -> 3.05/3.72/42.87 ms**, with transient allocations
**0.52/0.65/6.75 -> 2.02/2.48/27.90 MB**. This is bounded compile-time work,
not another sampling loop. At 25%, the same fixtures remain about
**0.135/0.047/1.58 -> 0.135/0.047/1.59 ms**. The ordinary sparse-frame
benchmark measures **69.4–69.7 -> 71.7–71.8 µs**, with the same 26 allocations
and 92,928 B per frame. These local microbenchmarks are not a latency or RSS
guarantee. No RSS/cold-start claim is made. See
[ADR 0064](decisions/0064-top-speed-reversals.md) and the
[whole-path review](motion-path-review-2026-10-29.md).
## 2026-10-29 — Perceptible speed following and Coyote facts

Against alpha.79 `f21853ab`, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core including
embedded UI **24,376,832 -> 24,388,608 B** (+11,776 B). Canonical UI
**2,856,207 -> 2,858,444 B** (+2,237 B); main JS
**1,313,547 -> 1,314,293 B raw** (+746 B), **353,078 -> 353,284 B gzip**
(+206 B). CSS stays **210,037 / 36,604 B** raw/gzip. No dependency, worker,
timer or model call is added; the vibrator still sends at most one command per
100 ms tick. No RSS/cold-start claim is made. See
[ADR 0063](decisions/0063-perceptible-following-and-coyote-facts.md).

## 2026-10-28 — Layered session repair and directional capability

Against alpha.78 `69a33dc0`, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core including
embedded UI **24,337,408 -> 24,376,832 B** (+39,424 B). Canonical UI
**2,856,409 -> 2,856,207 B** (-202 B); main JS
**1,313,581 -> 1,313,547 B raw** (-34 B), **353,088 -> 353,078 B gzip**
(-10 B). CSS stays **210,037 / 36,604 B** raw/gzip. No new production
dependency, worker, timer or model call is added. Local capability trials ran
in CPU-only development workers, which are not part of the product. Simple and
Intermediate direction schemas/prompts remain unchanged after their failed
trials. No RSS/cold-start claim is made. See the
[session repair and capability evaluation](layered-session-repair-review-2026-10-28.md).

## 2026-10-28 — Chat/Autopilot upload continuity

Against alpha.77 `892d555b`, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: final core including
embedded UI **24,336,896 -> 24,337,408 B** (+512 B). Canonical UI remains
**2,856,409 B**, the Terra-default measurement below. The continuity fix adds
a bounded context to existing dispatch, with no dependency, embedded asset,
background loop or sampler change. No RSS/cold-start improvement is claimed.
See the [alpha.78 review](alpha78-release-review-2026-10-28.md).

## 2026-10-28 — ChatGPT Terra default

Against alpha.77 `892d555b`, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core including
embedded UI **24,336,896 -> 24,336,384 B** (-512 B). Main JS
**1,313,724 -> 1,313,581 B raw** (-143 B), **353,128 -> 353,088 B gzip**
(-40 B); CSS remains **210,037 / 36,604 B** raw/gzip. Canonical UI
**2,857,145 -> 2,856,409 B** (-736 B), including the lazy locale bundles;
gzip uses Python with `mtime=0`. This changes the preferred catalog entry and
recommendation copy only. No new dependency, inference call, background work,
or local model behavior is added. No RSS/cold-start improvement is claimed.
See the [Terra evaluation](chatgpt-terra-evaluation-2026-10-28.md).

## 2026-10-28 — Model-controlled vibration level

Windows amd64 Go 1.26.10, `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags
'-s -w'`: **24,292,864 -> 24,336,896 B** (+44,032 B) against `43ac5d58`,
including the embedded UI, continuation fixes, response-boundary review and
the final zero-glide status correction (re-measured, same byte size). Main JS
**1,307,460 -> 1,313,724 B raw** (+6,264 B) and
**351,669 -> 353,128 B gzip** (+1,459 B); CSS is unchanged at
**210,037 B / 36,604 B gzip**. Canonical UI **2,841,582 -> 2,857,145 B**
(+15,563 B, including the four lazy locale bundles); gzip uses Python with
`mtime=0`. No dependency, goroutine, worker, timer or request is added; the
level glide is computed on the existing 100 ms pacer tick. No RSS or
cold-start change is claimed. See
[ADR 0061](decisions/0061-model-controlled-vibration-level.md).

## 2026-10-26 — Layered independent-review follow-up

Against alpha.75 `37775586`, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core
**24,288,256 → 24,292,864 B** (+4,608 B). Main JS **1,307,156 → 1,307,460 B**
raw (+304 B), **351,557 → 351,669 B** gzip (+112 B). CSS is unchanged at
**210,037 / 36,604 B** raw/gzip. Canonical UI **2,840,848 → 2,841,582 B**
(+734 B), including locales; gzip uses `mtime=0`.

The compiled curve gains one int64 authored duration and pace snapshots gain
two optional float64 fields; no dependency, timer, background task, model call
or persistent cache is added. Compilation allocations remain effectively
unchanged (about 46/46/44 kB at selected 5 and 525/68/649 kB at selected 100
for full/short/compound). Paired median compilation times differ by -0.012 to
+0.030 ms; these are not an end-to-end latency claim. A demanding Edge join
measured 9.85 ms median and 2.05 MB transient allocation. A deliberately
contended Stop completed in 11.26 ms on a zero-latency fake transport; this is
not a physical Stop latency or universal worst-case guarantee. No idle RSS or
cold-start improvement is claimed. See [the follow-up evidence](layered-review-followup-2026-10-26.md).

## 2026-10-26 — Accepted Layered timing and readable pace estimates

Against the Autopilot build below, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core **24,279,040 ->
24,288,256 B** (+9,216 B). Main JS **1,306,865 -> 1,307,156 B raw**
(+291 B), **351,495 -> 351,557 B gzip** (+62 B); CSS **210,176 ->
210,037 B raw** (-139 B), **36,636 -> 36,604 B gzip** (-32 B). Canonical UI
**2,840,073 -> 2,840,848 B** (+775 B), including locales. Gzip uses `mtime=0`.
No dependency, worker, persistent timer, inference request or motion loop added.

Three 300 ms benchmark repetitions on the review Ryzen 9950X3D, GOMAXPROCS=8,
compare `FlowTarget` against the pre-integration Flow compiler via an ignored
overlay. Six-cycle selected-100 full/short/compound medians are **0.162/0.164/
0.048 -> 0.853/0.166/1.118 ms**. Their transient allocations are approximately
**46/46/44 -> 524/68/648 kB per compilation**, reflecting the bounded optional
cruise search. Selected-5 medians are **0.163/0.163/0.050 -> 0.135/0.133/
0.048 ms**, with allocations approximately unchanged (44–46 kB). These are
compilation costs on one host, not end-to-end chat latency or a low-end CPU
guarantee. No idle RSS or cold-start improvement is claimed. Reports, fixture
and baseline overlay remain under `.scratch/alpha75/`.

See the [release review](alpha75-release-review-2026-10-26.md) for the rendered
matrix, physical feedback and the unresolved installed-app speed distinction.

## 2026-10-26 — Autopilot admission and failure visibility

Against the voice-review build below, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: **24,268,800 ->
24,279,040 B** (+10,240 B). Main JS **1,306,490 -> 1,306,865 B raw**
(+375 B), **351,380 -> 351,495 B gzip** (+115 B); CSS **210,025 ->
210,176 B raw** (+151 B), **36,606 -> 36,636 B gzip** (+30 B). Canonical
UI **2,839,017 -> 2,840,073 B** (+1,056 B), including locale updates.
No dependency, timer or goroutine added; status adds one bounded counter and
speech carries two provenance strings. Context allocations are unchanged.
Previously rejected generated prompts now reach the provider; this restores
the intended model calls without adding an inference step. Twelve GPT-6 Sol
decisions had median **5.17 s**, maximum **9.13 s** latency. No RSS or startup
improvement is claimed. See the [Autopilot review](autopilot-admission-review-2026-10-26.md).

## 2026-10-26 — Voice lifecycle, streaming recovery and Graphite settings

Against the inherited local Stop-fix build below, Windows amd64 Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: **24,224,256 ->
24,268,800 B** (+44,544 B). Main JS **1,293,472 -> 1,306,490 B raw**
(+13,018 B), **347,598 -> 351,380 B gzip** (+3,782 B); CSS **208,113 ->
210,025 B raw** (+1,912 B), **36,328 -> 36,606 B gzip** (+278 B). Canonical
UI **2,806,183 -> 2,839,017 B** (+32,834 B), including five locale bundles.
Gzip measured with Python `mtime=0`. No Go/npm/runtime dependency added.

The existing worker connection monitor gains a ten-second health ticker with
a bounded three-second probe; inactive voice has none. A model operation has
one bounded owned goroutine, coalesced across callers, canceled by Stop/exit
and capped at fifteen minutes for load or five seconds for unload. Browser
read failures have at most three backoff timers (200/400/800 ms), canceled with
the request. No extra synthesis request or persistent polling goroutine.

After live text generation, speech playback and loading/cancel/restart checks,
the review core sampled **81,100,800 B working set / 64,524,288 B private**;
this is not an idle before/after benchmark or a memory-improvement claim.
Optional Qwen alone reserved about **2776 MiB GPU memory**. Cold load and
GPU/CPU contention measurements, recovery evidence and remaining hardware
limits are in the [voice review](voice-reliability-review-2026-10-26.md).

## 2026-10-25 — Stop closes signed-in chat replies cleanly

Windows amd64 Go 1.26.10, `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags
'-s -w'`: **24,220,160 -> 24,224,256 B** (+4,096 B) against `ad5450c2`. Main JS
**1,292,736 -> 1,293,472 B raw** (+736 B) and **347,451 -> 347,598 B gzip**
(+147 B); CSS is unchanged at **208,113 B / 36,328 B gzip**. Canonical UI
**2,805,447 -> 2,806,183 B** (+736 B); gzip uses Python with `mtime=0`. No
dependency, goroutine, worker or request is added. The only new timer is the
chat panel's two-second fallback for a Stop pressed before a reply begins, and
a Stop-canceled response may keep its socket for at most two seconds. No RSS
or cold-start change is claimed. See the
[review](stop-network-error-review-2026-10-25.md).

## 2026-10-25 — README donation QR codes

The Ethereum and Bitcoin QR SVGs add **7,614 B** of documentation assets
(3,408 B and 4,206 B). Each has one canonical copy under
`docs/assets/donations/`; neither is embedded in the app or browser bundle.
They add that uncompressed size to the packaged documentation. The original
StrokeGPT-ReVibed codes exposed the correct addresses but failed independent
QR checksum validation; regenerated codes for the identical addresses decode
at both the README's 135 px display size and 450 px. No runtime dependency,
core source, canonical UI bundle, timer, or model request changes.

## 2026-10-25 — Combined model settings, planning toggle and llama.cpp b11533

Windows amd64 Go 1.26.10, `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags
'-s -w'`: **24,197,120 -> 24,220,160 B** (+23,040 B) against `cd9aef7e`.
The combined canonical UI is **2805447 B**. Main JS and CSS sizes are recorded in the alpha.74
release review. No Go/npm dependency, worker, timer or model round trip is
added by this integration. The Intermediate switch restores the tested shorter
request when off; its allocation remains 32K and Simple remains 16K.

The optional upstream llama.cpp downloads are 19,513,403 B CPU and
656,667,874 B CUDA including its runtime archive. They are installed only on
request and are not embedded in the core or included in the app installer.
Existing model files are reused. No RSS or cold-start improvement is claimed.


## 2026-10-25 — E4B optimization and local Autopilot planning

Same Windows amd64 Go 1.26.10 pure-Go stripped build, compared with `06f934da`:
**24,183,808 → 24,197,120 B** (+13,312 B). No frontend files or dependencies
changed: canonical UI remains **2,800,753 B**, main JS **1,290,230 B raw /
345,912 B gzip**. No new timer, worker, inference round trip or motion loop.
Context allocations remain 16K for Simple and 32K for Intermediate.

The deliberate cost is local **Autopilot motion generation latency**, not idle
core memory: E4B median +67–101.5 ms; Intermediate 12B +425–645 ms in the paired
two-seed comparisons. Simple planning reserves at least 384 output tokens;
Intermediate's existing 512 minimum is sufficient. Interactive response budgets
are unchanged. Quality gains, exact captures, rollback locations and revisit
criteria are recorded in [ADR 0060](decisions/0060-local-autopilot-decision-notes.md).
No RSS or cold-start improvement is claimed. See the
[response and prompt-set evaluation](e4b-simple-review-2026-10-25.md).

## 2026-10-25 — Capability for every model and one-home model settings

Against `06f934da`, the same Windows amd64 Go 1.26.10 pure-Go stripped build
(`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`) measures
**24,183,808 -> 24,199,680 B** (+15,872 B). Main JS **1,290,230 -> 1,291,585 B
raw**, **345,912 -> 347,158 B gzip**; CSS **207,363 -> 208,113 B raw**,
**36,240 -> 36,328 B gzip**. Locale chunks change by -99 to +46 B raw (23
strings added, 30 retired). Canonical UI total **2,800,753 -> 2,802,838 B**
(+2,085 B); gzip uses Python with `mtime=0`. No dependency, goroutine or
background request is added: the local model row reads the existing status
only while its editor is mounted. A Simple connection sends the compact contract
within a 16K budget (9,956 prompt bytes in the review chat); no RSS or
cold-start change is claimed.

## 2026-10-25 — Manual chat resume after Stop

Same Windows amd64 pure-Go stripped build: **24,162,304 -> 24,183,808 B**
(+21,504 B). Main JS **1,288,968 -> 1,290,230 B raw** and
**345,641 -> 345,912 B gzip**; canonical UI **2,800,753 B** (+4,697 B,
including localized notes). No dependency, timer, worker or motion loop is added.
The one-use permission is per selected vibrator, in memory only. Simple and
normal running request budgets are unchanged. Eligible stopped Intermediate
requests add a short backend-state cue. Live timing and the bounded-repair
limitation are recorded in [ADR 0059](decisions/0059-manual-chat-resume-after-stop.md).
No RSS or cold-start improvement is claimed.

## 2026-10-25 — Setup capability recommendation

Against `72de995a`, the same Windows amd64 Go 1.26.10 pure-Go stripped build
measures **24,160,768 -> 24,162,304 B** (+1,536 B). Main JS grows
**1,287,718 -> 1,288,968 B raw**, **345,266 -> 345,641 B gzip**; CSS is
unchanged. Canonical UI total is **2,796,056 B** (+1,250 B). No dependency or
background work is added. Setup uses the backend catalog to choose Intermediate
for known Gemma 12B models and Simple for E4B; the explicit 32K allocation cost
is already covered by the capability measurements below.

## 2026-10-25 — Local model capability levels

Matched Windows amd64 Go 1.26.10 builds against `c3d37aad`, using
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core
**24,114,176 -> 24,160,768 B** (+46,592 B). No new dependency or goroutine.
Main JS: **1,282,961 -> 1,287,718 B raw**, **344,083 -> 345,266 B gzip**.
CSS: **207,215 -> 207,363 B raw**, **36,215 -> 36,240 B gzip**.
Canonical UI total: **2,783,962 -> 2,794,806 B** (+10,844 B). Gzip uses
Python with `mtime=0`; only the current canonical chunks are retained.

Simple keeps the existing local request/resource behavior. Explicit Intermediate
and Advanced choices raise allocation floors to 32K and 64K; this costs local
runtime memory, not idle core memory. Ollama reported 7,954,224,905 B allocated
VRAM for the tested 12B at 32K. In the matched 22-turn set, Simple/Intermediate
medians were 914/899 ms; Autopilot medians were 1,385/1,520 ms. These small sets
show no material chat latency penalty on this host and do not establish memory
or performance guarantees elsewhere. No RSS or cold-start improvement is claimed.
See the [model evidence and opt-in limitations](model-capability-review-2026-10-25.md).

## 2026-10-25 — Independent vibration and Intiface startup

Matched Windows amd64 Go 1.26.10 builds against `25b0e193`, using
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`: core
**23,965,184 -> 24,114,176 B** (+148,992 B).
No new runtime dependency or motion goroutine is added. The envelope runs on
the existing engine loop; scalar frames are bounded to 64 points and diagnostic
events to 128. The first implementation uses at most 31 sampled levels per
refill. Local prompt/schema identity is covered across five modes and two states.

Main JS: **1,278,438 -> 1,282,961 B raw**, **343,501 -> 344,083 B gzip**.
CSS: **206,484 -> 207,215 B raw**, **36,066 -> 36,215 B gzip**.
Canonical UI total: **2,772,339 -> 2,783,962 B**. Gzip uses Python
with `mtime=0`. No RSS/cold-start improvement is claimed. External context now
has a 64K minimum, retaining the previous compact history cap (64 messages /
24 KB). The budget does not pad requests; full versus compact guidance showed
no consistent timing advantage across the matched quality/preservation sets.
See [the evaluation and physical follow-up](intiface-vibrator-review-2026-10-25.md).

## 2026-10-24 — Remote release review corrections

The final review binds phone Edge/Return to controller cancellation and makes
the expiry notice follow a backend flag. Independent Windows amd64 Go 1.26.10
builds with `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'` measure
**23,930,368 -> 23,965,184 B** (+34,816 B) against `4d41718b`; the base build
reproduces the size below. This is +4,096 B beyond Claude's combined changes.
The stripped binaries here measure change size only; shipping releases retain
their symbol tables for exact-binary vulnerability scanning.

Final main JS is **1,278,438 B raw / 343,501 B gzip**, versus the base
**1,273,294 / 342,082 B** (+5,144 / +1,419 B). CSS is **206,484 / 36,066 B**,
versus **206,203 / 36,020 B** (+281 / +46 B). The complete canonical UI is
**2,772,339 B**, versus **2,760,892 B** (+11,447 B). Gzip uses Python with
`mtime=0`; the rebuilt dist contains one set of current chunks. The additions
include five-locale notices. No dependency or worker is added; no RSS or
cold-start improvement is claimed.

## 2026-10-24 — Hidden desktop acts for its phone

[ADR 0056](decisions/0056-hidden-desktop-acts-for-its-phone.md) adds a
snapshot flag, a ticket per phone renewal and a background header. No route,
dependency, model call or worker is added. A hidden tab its phone holds keeps
the requests of a tab in front (state poll, controller observation instead of
heartbeat, motion stream, presence); a tab that hides without a phone observes
its lease for at most 15 seconds, one request every two seconds.

Same build settings as the entry below, measured on top of it: core
**23,953,408 -> 23,961,088 B** (+7,680 B), still **14 modules**. Main UI JS:
**1,276,098 -> 1,277,860 B raw** (+1,762 B), **342,897 -> 343,391 B gzip**
(+494 B). CSS is unchanged. Each locale chunk grows about 400–550 B raw for two
strings and one reworded one. The complete embedded UI grows
**2,766,551 -> 2,770,190 B** (+3,639 B). No new RSS or cold-start claim.

## 2026-10-24 — Phone remote keepalive and Edge

[ADR 0055](decisions/0055-phone-remote-keepalive-and-edge.md) adds three
remote routes, one phone keepalive every three seconds while the remote page is
in front, a session block on the existing remote stream (re-read every two
seconds instead of five) and the shared Edge control on the phone. No
dependency, model call, worker or desktop request is added.

Windows amd64, Go 1.26.10, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`, against `4d41718b`: core
**23,930,368 -> 23,953,408 B** (+23,040 B), still **14 modules**.

Main UI JS: **1,273,294 -> 1,276,098 B raw** (+2,804 B), **342,082 ->
342,897 B gzip** (+815 B). CSS: **206,203 -> 206,484 B raw** (+281 B),
**36,020 -> 36,066 B gzip** (+46 B). Each locale chunk grows 568–744 B raw
(180–232 B gzip) for three strings. The complete embedded UI grows
**2,760,892 -> 2,766,551 B** (+5,659 B). Measurements use Python gzip with
`mtime=0`; the canonical dist is rebuilt with stale hashes removed. No new
RSS or cold-start claim.

## 2026-10-24 — Physically accepted Cloud sampling

The [accepted D policy](cloud-sampling-review-2026-10-24.md) replaces the
unaccepted extra velocity refinement below. Matched Windows amd64 pure-Go
`-trimpath` builds measure **32,480,768 → 32,468,992 B** (−11,776 B) before the
subsequent mode-order/default change. No dependency, task, ordinary model call
or prompt expansion. The three-run shared-frame benchmark compares the detailed
fit without extra velocity refinement against the sparse policy: median
**93.880 → 69.586 µs/frame**, **100,512 → 92,928 B/frame**, **35 → 26 allocations**.
This is bounded sampler work, not an end-to-end latency or RSS claim. After the
mode-order/default change, the same build is **32,468,992 B**. Canonical UI
remains **2,760,892 B**, main JavaScript gzip **342,081 → 342,082 B**. Existing
labels are reordered; no parallel frontend assets are retained.

## 2026-10-23 — Model-response depth follow-up

Matched Windows amd64 `CGO_ENABLED=0 go build -trimpath` binaries for the
pre-follow-up source and final source both measure **32,480,768 B**. This uses
identical build options and source overlays; compare within this pair rather
than against the differently built earlier review binary. Canonical UI remains
**2,760,892 B**, with main JavaScript gzip **342,081 B**. No dependency,
background task or extra normal-success generation is added.

Active local prompts and the motion sampler are unchanged by this follow-up.
The small local intent guide applies only to stopped Layered chat. Its 40-case
comparison has median **809.5 → 800.5 ms**, not evidence of a throughput gain,
and improves requested behavior from 31/40 to 32/40 while retaining known
limitations. The final focused cloud confirmation passes **106/106** checks.
See [model-response evidence and visual review](model-response-depth-review-2026-10-23.md).

## 2026-10-23 — Slow Layered sampling candidate and scoped hosted timing

The complete candidate, including interruption feedback below, measures
**32,576,000 B** in the same Windows amd64 pure-Go build: **+17,408 B** versus
alpha.71, or +16,384 B beyond the feedback-only build. UI sizes remain those
of the feedback change. No dependency, goroutine or extra ordinary model call.
Local-model prompts and immediate-transport command spacing are unchanged.

Three matched shared-frame benchmark runs measured median **110.7 → 143.5 µs**
and **111,249 → 135,680 B/frame**, 37 → 44 allocations. This is about 33 µs
additional work per generated buffered frame; it is not an end-to-end latency
or RSS improvement claim. The bounded refinement runs after the original
frame cutoff and is skipped for transitions and immediate transports.
The experimental turn profiles are test-only and do not enter the release
binary. See the [evaluation and mandatory physical acceptance checklist](layered-slow-turn-review-2026-10-23.md).

## 2026-10-23 — Chat interruption and timeout feedback

Matched Windows amd64 `CGO_ENABLED=0 go build` binaries measure
**32,558,592 → 32,559,616 B** (+1,024 B). Complete canonical UI:
**2,760,234 → 2,760,892 B** (+658 B); main JavaScript gzip:
**341,879 → 342,081 B** (+202 B). No dependency, background task, extra
generation, prompt change, or motion-path change is added. RSS/cold-start
improvements are not claimed. See the
[investigation and validation](chat-response-investigation-2026-10-23.md).

## 2026-10-23 — Named Handy connections

Matched Windows amd64 `CGO_ENABLED=0 go build` binaries measure
**32,303,104 → 32,558,592 B** (+255,488 B, 0.79%). Complete canonical UI:
**2,731,986 → 2,760,234 B** (+28,248 B, 1.03%); main JavaScript gzip:
**338,685 → 341,879 B** (+3,194 B, 0.94%). No dependency or extra LLM call.
Additional connected native Handys each own a worker; Intiface outputs share
one socket and use their existing transport pacers. No worker starts merely
because an instance is saved. Post-test three-connection review working set
was 90.1 MB, private memory 66.4 MB; no matched idle/soak or cold-start claim.
See [review and limitations](multi-handy-review-2026-10-23.md).


## 2026-10-23 — Immediate holding control

Matched Windows amd64 `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`
builds grow from **23,644,672 B** to **23,709,184 B** (+64,512 B, 0.273%). The
canonical five-locale UI grows from **2,724,562 B** to **2,731,986 B** (+7,424 B,
0.272%). No dependency, worker, ordinary-chat
inference or second motion scheduler is added. One compact request runs only
after Edge during Autopilot; manual holds use no model. Extra join search runs
only during an explicit hold transition. RSS/cold-start improvements are not
claimed. See the [evaluation](edge-hold-review-2026-10-23.md).

## 2026-10-23 — Layered handoffs and chat interruptions

Matching alpha.70/current Windows amd64 builds with Go 1.26.10,
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags '-s -w'`, measure
**23,618,560 → 23,644,672 B** (+26,112 B, 0.111%). The canonical UI is
**2,718,244 → 2,724,562 B** (+6,318 B) for five-locale interruption explanations.
No dependency, worker, normal model call or periodic background task is added. Canceled request
evidence reuses the bounded failure log and a 500 ms detached persistence budget.
The new search runs only during a Layered retarget; steady generation is intact.
RSS/cold-start improvements are not claimed. See the
[evaluation](motion-smoothness-review-2026-10-23.md) for live model intent scores,
rejected steady-shaping variants and remaining physical validation.

## 2026-10-23 — Bounded hosted response repair

Matching Windows amd64 builds from alpha.69 and this candidate, Go 1.26.10,
`CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`, measure
**23,505,408 → 23,618,560 B** (+113,152 B, 0.481%). The complete canonical UI
is **2,708,695 → 2,718,244 B** (+9,549 B, 0.353%). No dependency, worker or
polling channel is added. One bounded process-local continuation is retained
for an eligible failed hosted turn; normal replies keep one generation.
Local continuous chat gains one correction only after a structural rejection;
its original prompt is unchanged. Correction preflights the full context and
skips the extra call if essential input cannot fit. The tested local strategy
regenerates the original request plus validator feedback without replaying the
invalid draft. The 256-output-token live run passes 14/14 structural/control
checks, median 1.064 seconds added generation; visual review identifies one
remaining endpoint-variation intent miss, so this is not 14/14 motion fidelity.
The separate fresh-start clarification replaces the shared continuous
interactive guide with **681 → 656 bytes**; local legacy instruction text stays
unchanged. It introduces no extra inference call. Local Pattern adopts the
state-specific action branches (stopped schema 658 → 866 B, paused 658 → 349 B)
and paused local Creative adds a 108 B reply-only schema. All four voice budget
checks for these schemas pass at 16K and 32K. Autopilot retains its original
schema. The 40-case local comparison takes 41 → 40 provider calls, with
30/40 → 31/40 intent checks; medians 818 → 803.5 ms are roughly unchanged.
All 24 additional non-motion holdouts stay inert with one call each.

The combined hosted phrase/composition guides shrink **2,282 → 2,257 bytes**,
including the new join and regional-turn guidance. Final real ChatGPT trials
pass 10/10 normal selections and 10/10 injected-error corrections, including
checks of compiled turns. Correction adds one model call: median **5.005 s**,
range **4.234–7.462 s**. Normal-success generation-count tests pass;
no RSS/cold-start or local-throughput improvement is claimed. See the
[evaluation and visual review](hosted-response-repair-review-2026-10-23.md).

## 2026-10-23 — Counted Layered phrases and reach preservation

Matching Windows amd64 builds from alpha.68 and the candidate, Go 1.26.10,
`CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`, measure
**23,524,352 → 23,505,408 B** (−18,944 B). The direct hosted contract replaces
older duplicated text while adding optional counted phrases. The canonical UI
remains **2,708,695 B**; no dependency, worker, polling channel or extra model
pass is added. No RSS/cold-start improvement is claimed.

Five idle repeats of the unchanged ordinary Layered compile benchmark give
median **3.504 → 3.495 ms**, about 861 kB/op in both builds. All 47 ordinary
Layered probe outputs match alpha.68 exactly. Turn coverage adds bounded
once-per-plan summary work; these measurements do not claim zero overhead for
every workload. Local contract/schema and ordinary local context are unchanged.
Final hosted 12-case runs each pass without repair: None reasoning median
**5.284 s**, Low **5.235 s**. This small sample does not establish a latency
winner. The exact review app's local text-only chat took **320 ms**, first token
**123 ms**, with motion idle. See [the evaluation](layered-range-review-2026-10-23.md).

## 2026-10-22 — Layered smoothness and buffered timing

Matching Windows amd64 builds with Go 1.26.10, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'` measure **23,487,488 → 23,524,352 B**
(+36,864 B, 0.157%) over the hosted-pace head. The UI remains **2,708,695 B**;
no dependency, polling loop, model invocation or prompt growth is added.

Three one-second benchmark repetitions on Ryzen 9 9950X3D give median Layered
compile time **2.187 → 3.420 ms**, **790,339 → 861,086 B/op**. The richer
combined-field extrema and additional real strokes have a measured once-per-
proposal cost of about 1.23 ms. Shared buffered-frame fitting measures
**140.5 → 150.6 microseconds**, **111,104 → 111,248 B/op**. These are small
increases, not a claim of zero overhead; frame work remains below 0.2 ms per
roughly one-second append. Local inference contracts/context and immediate
transport pacing are unchanged. No RSS/cold-start claim is made. See
[the motion review](layered-smoothness-review-2026-10-22.md) for full-loop and
physical-validation limits; raw benchmark logs remain ignored under `.scratch`.
The current-source isolated app completed its local Gemma text-only chat in
**303 ms** (125 ms to first token), with motion idle and no repair/fallback.

## 2026-10-22 — Hosted pace and compound motion follow-up

Using the same build flags and baseline as the WAN entry below, the combined
change measures **23,487,488 B**: +40,448 B (0.17%) against alpha.67, or +16,896 B
on top of the WAN changes. The canonical UI remains **2,708,695 B**, main JS
**1,248,124 B raw / 336,123 B gzip**. The only additional frontend change is a
TypeScript score type. No runtime dependency, worker, polling channel or model
pass is added. Hosted instructions/schema grow; local contracts and legacy
motion clocks are unchanged and covered by regression checks. Local text-only
chat on the rebuilt review app completed in 295 ms. No new RSS/cold-start claim
is made. See [the pace evaluation](hosted-pace-review-2026-10-22.md).

## 2026-10-22 — WAN continuity and idle sign-out controls

Against alpha.67 `25353690`, matching Windows amd64 builds with Go 1.26.10,
`CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'` measure
**23,447,040 → 23,470,592 B** (+23,552 B, 0.10%). Complete canonical embedded
UI is **2,699,919 → 2,708,695 B** (+8,776 B). Main JavaScript is
**1,243,824 → 1,248,124 B raw** (+4,300 B) and **335,149 → 336,123 B gzip**
(+974 B). Both gzip samples use the same Python 3.14 runtime, level 9, `mtime=0`;
they are not compared with older Node compressor samples. Stale hashed bundles
are removed by the canonical frontend build.

No dependency, worker, steady-state polling channel or model-prompt expansion is
added. Active-controller failure retries use the existing two-second cadence
instead of extending beyond the lease; observer retries still back off. Session
policy uses the existing database and one scalar lookup alongside session reads.
No new RSS/cold-start claim is made. See [the review](wan-session-review-2026-10-22.md).

## 2026-10-21 — Browser page navigation

The browser boundary admits linked top-level GET/HEAD pages on an allowed
hostname while retaining same-origin API, mutation, fetch and frame checks.
Responses vary on Origin and Fetch Metadata headers to preserve those checks
through caches. Matching Windows amd64 builds with Go 1.26.10,
`CGO_ENABLED=0`, `-trimpath -ldflags '-s -w'` measure **23,447,040 ->
23,447,552 B** (+512 B), within the existing core binary budget. Frontend
assets are unchanged from the sign-in measurement below. No dependency,
background worker or RSS/cold-start claim is added.

## 2026-10-21 — Browser-managed sign-in values

Sign-in reads submitted browser fields and uses native required-field validation,
so a password-manager fill does not depend on React change events. No dependency,
background polling, motion behavior, or account policy is added. Comparing the
parent and candidate with the same Node 24.15.0 gzip implementation, level 9 and
`mtime=0`, main JavaScript is **1,243,507 -> 1,243,824 B raw** (+317 B),
**334,591 -> 334,695 B gzip** (+104 B). Complete canonical embedded UI is
**2,699,602 -> 2,699,919 B** (+317 B); stale hashed assets are removed. These
gzip values remeasure both sides with the same current runtime rather than
mixing the previous release's compressor sample. The Windows amd64 candidate
core, built with Go 1.26.10, `CGO_ENABLED=0`, `-trimpath -ldflags '-s -w'`, is
**23,447,040 B**, within the existing binary budget. No new RSS or cold-start
claim is made.

## 2026-10-20 — Alpha.66 security toolchain

Alpha.65's public Windows core scan was blocked by GO-2026-6809 before
publication. The same application source now requires Go 1.26.10. Matching
Windows amd64, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`
core-budget samples: **23,443,968 -> 23,446,016 B** (+2,048 B, 0.009%).
The symbol-bearing patched core (`-w`, without `-s`) is 25,013,248 B and its
actual-binary `govulncheck@v1.8.0` scan reports zero reachable vulnerabilities.
No Go module, external runtime, payload executable or application behavior is
added. The canonical embedded UI remains **2,699,602 B**, with the same
**335,056 B gzip** main JavaScript measured below. No new RSS or cold-start
performance claim is made. See [the security release review](alpha66-release-review-2026-10-20.md).

## 2026-10-20 — Alpha.65 combined release candidate (unpublished)

PR #329's cloud authentication/Windows DPAPI changes and PR #332's startup
recovery are integrated above alpha.64 `4a46c0ff`. Windows amd64, Go 1.26.9,
`CGO_ENABLED=0`, identical `-trimpath -buildvcs=false -ldflags '-s -w'`:
**23,332,352 -> 23,443,968 B** (+111,616 B, 0.48%). The baseline is rebuilt from
an isolated alpha.64 source archive. No Go module or external runtime dependency
is added. Release packaging retains symbol tables for vulnerability checks;
these stripped builds are comparable core-budget samples.

Complete canonical embedded UI: **2,692,105 -> 2,699,602 B** (+7,497 B).
Main JavaScript: **1,240,414 -> 1,243,507 B raw** (+3,093 B), **334,294 ->
335,056 B gzip** (+762 B, gzip level 9 with `mtime=0`). The UI addition is
localized credential recovery; startup adds no panel, download or frontend
request. Stale hashed assets were removed. Existing bundle-size advisories
remain; no threshold was changed. The feature entries below record the startup
RSS/readiness samples and authentication limitations; no new combined cold-start
or steady-state RSS claim is made. See [the release review](alpha65-release-review-2026-10-20.md).

## 2026-10-20 — Local startup recovery

Bounded local port fallback, per-profile OS ownership, verified endpoint
discovery and retained startup reports are implemented in
[ADR 0051](decisions/0051-local-startup-recovery.md). The standard diagnostic
report includes current startup, last failure and last recovery under
`status.json` → `startup`, including exports with all optional sections off.
No separate startup panel, download, endpoint or frontend asset is shipped.
No dependency is added; the canonical embedded UI is identical to `main`.

Final comparison after integration with `main` at `4a46c0ff`: Windows amd64,
Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`,
built from `./cmd/magichandy`. The baseline is a source archive of that commit;
the candidate is this branch's integrated application source.

| Measure | Baseline | Candidate | Change |
| --- | ---: | ---: | ---: |
| Stripped binary | 23,332,352 B | 23,399,424 B | +67,072 B |
| Complete canonical embedded UI | 2,692,105 B | 2,692,105 B | unchanged |
| Main JavaScript, gzip level 9 | 334,294 B | 334,294 B | unchanged |
| Idle working set, median of 3 | 23,908,352 B | 25,690,112 B | +1,781,760 B |
| Idle private bytes, median of 3 | 57,475,072 B | 58,699,776 B | +1,224,704 B |
| Process launch to HTTP health, median of 3 | 519 ms | 519 ms | within sample noise |

Startup/idle samples use equivalent initialized isolated profiles, external
Ollama, voice disabled, `-simulate-motion`, a fixed loopback address and
`-remote-port -1`. Working set is sampled two seconds after readiness with no
browser connected. Process launches include PowerShell/Windows launch and HTTP
polling overhead and use a warm filesystem; these are not OS-cold-start or
active-motion measurements. Startup ranges were 508–520 ms baseline and
506–520 ms candidate. Three samples do not establish a performance improvement
or a steady-state RSS guarantee. The external model process and browser RSS
are excluded. The core remains below the 30 MB binary budget; existing frontend
bundle-size advisories remain in effect.

Acceptance includes real occupied app/remote ports, injected native Windows
10013 denial, strict fixed-port refusal, duplicate executable/launcher reuse,
stale/foreign endpoint rejection, held sockets and failure cleanup, report
retention/redaction/temporary storage, standard diagnostic archive inclusion,
Windows PowerShell 5.1 and PowerShell 7 installer suites, full Go/race/vet/lint/
architecture/lifecycle checks, and frontend localization/typecheck/tests/build.

The integrated isolated simulator deliberately failed a fixed bind on 48717
(native 10048), retained that failure and recovered automatically to app 14395
and remote 14396. The ordinary diagnostic ZIP includes both startup records;
there is no separate startup UI. The exact app passed `check-review-llm.ps1`
with real text generation from the configured Ollama model. No hardware was
connected and no motion or system network reset was requested. Original-user
HNS state was not reproduced; the 10013 regression uses an injected native error.

[The Opus 5.5 review and dispositions](startup-recovery-review-2026-10-20.md)
cover saved hosted-policy compatibility, explicit simulation, recovered-profile
installer consumers, bounded Windows replacement retries, fixed remote-port
reuse and startup messages. The review records its pre-integration scope and
the subsequent diagnostic-report consolidation.

## 2026-10-18 — Constraint lifetimes and independent external history

Hosted planning distinguishes temporary settings from lasting directions.
External connections can use shorter history inside a larger request budget;
local limits and prompt branches are unchanged. The structured centered/anchor
operation fits inherited widths into an explicitly narrowed band. No dependency,
background task or additional inference call is added.

Matching Go 1.26.9 Windows amd64 builds, `CGO_ENABLED=0`, `-trimpath
-buildvcs=false -ldflags '-s -w'`, against parent `7f1f0752`: core
**23,321,600 -> 23,332,352 B** (+10,752 B, 0.046%). The parent was rebuilt from
an isolated source archive with the same flags. Main UI JS is
**1,238,130 -> 1,240,414 B raw** (+2,284 B), **333,863 -> 334,294 B gzip**
(+431 B). Complete canonical embedded UI: **2,683,548 -> 2,692,105 B**
(+8,557 B), including five locale catalogs. No new RSS/cold-start claim.

The final isolated app passed real local generation and a text-only app chat
in 1,082 ms (one call, no repair/fallback/motion). This is readiness evidence,
not a controlled local-performance comparison. Final matched ChatGPT evaluation
has 54 valid checked responses, plus seven standing-hold checks and eighteen
final regressions. The full 389-record atlas retains failed and preliminary
runs; 311 distinct plots and 20 overview sheets were reviewed. See the
[review and limitations](constraint-lifetime-review-2026-10-18.md).

## 2026-10-18 — Exclusive hosted Layered operations

Hosted Layered replies choose exclusive set/adjust, composition and per-axis
edit/removal operations. Hosted continuous Autopilot resolves active human
directions before developing open dimensions. This changes provider contracts
and translation into existing domain edits; no dependency, background task,
retry or motion path is added.
Local Layered and Creative v2 interactive/autonomous prompts and response
schemas have identical SHA-256 hashes across ten before/after state fixtures.
The canonical UI bundle and dependency files are unchanged.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, identical `-trimpath
-buildvcs=false -ldflags '-s -w'` and version metadata against alpha.63
`5e02daa0`: **23,264,768 -> 23,321,600 B** (+56,832 B, 0.24%). No new RSS or
cold-start claim. The isolated review app completed a local text-only chat in
1,048 ms including 3 ms model loading, one provider call and no repair or
fallback; that is a readiness check, not a latency comparison.

The final live `gpt-6-sol` checks took 2,698–6,581 ms (median 4,279 ms, n=44),
with all 44 parsing and satisfying their intent checks. They cover interactive,
Autopilot and reviewer paths, retained/released pace, named/custom shapes and
recall. All failed iterations are retained in a 233-record shared-engine atlas.
This is a small evaluation, not a general intent guarantee or latency benchmark.
See the [review and limitations](hosted-layered-operations-review-2026-10-18.md).

## 2026-10-18 — Cloud authentication locking and Windows encryption

[Evidence](cloud-auth-hardening-review-2026-10-18.md). Against alpha.63 `5e02daa0`,
Windows amd64 Go 1.26.9, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`: core **23,264,768 -> 23,309,312 B**
(+44,544 B). No module/dependency added. Local-only absent credential stores
remain lazy; no new model request, motion loop or idle polling is introduced.

Main UI JS **1,238,130 -> 1,241,223 B raw** (+3,093 B), **333,863 -> 334,612 B
gzip** (+749 B, Python gzip `mtime=0`). CSS stays **204,527 B**. Complete embedded
UI **2,683,548 -> 2,691,045 B** (+7,497 B), including localized recovery text.
The one canonical dist was rebuilt with stale hashes removed. No new RSS or
cold-start claim; the recovery UI mounts only for a backend-reported failure.

## 2026-10-16 — Auto timing and prepared decisions for external planners

[ADR 0050](decisions/0050-hosted-autopilot-auto-timing.md) adds two Autopilot
settings, prompt text for hosted auto-timing turns and the Autopilot card's two
switches. No dependency, background task or local-model request is added.
Prepared decisions move an external planner's existing call earlier and add
none unless chat discards one; Auto timing lets the model set the request rate
inside an 8-second floor (measured 0.25–1.7 calls per minute, fixed level 4
about 1.5).

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`, against alpha.62 `0e3187e5`: core
**23,236,608 -> 23,264,768 B** (+28,160 B), still **14 modules**.

Main UI JS: **1,236,149 -> 1,238,130 B raw** (+1,981 B), **333,368 ->
333,863 B gzip** (+495 B). CSS: **204,393 -> 204,527 B raw** (+134 B),
**35,740 -> 35,768 B gzip** (+28 B). Each locale chunk grows 547–685 B raw
(221–285 B gzip) for five strings. The complete embedded UI grows
**2,679,035 -> 2,683,548 B** (+4,513 B). Measurements use Python gzip with
`mtime=0`; the canonical dist is rebuilt with stale hashes removed. No new
RSS or cold-start claim.

## 2026-10-15 — Alpha.62 combined release candidate

The [release record](alpha62-release-review-2026-10-15.md) combines the reviewed
device/UI/motion stack and network/crypto update. Final Windows amd64 budgets
with Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
core **23,236,608 B**, native Bluetooth worker **3,093,504 B**, embedded UI
**2,679,035 B**. Relative to the `79a95898` combined UI baseline, core +6,144 B
and UI +3,333 B; worker unchanged. No new RSS/cold-start claim. Public release
binaries retain symbols for exact-binary vulnerability scans.

## 2026-10-15 — Observed Handy Intiface smoothing

The [sampling preference](intiface-smoothness-review-2026-10-15.md) adds no
dependency, prompt text, model call, background task or UI payload. Matching
Windows amd64 builds on Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false
-ldflags '-s -w'`: **23,230,464 -> 23,231,488 B** (+1,024 B). The embedded UI
remains **2,675,702 B**. Local-model behavior and buffered output are unchanged;
this is not a new controlled RSS or cold-start measurement.

## 2026-10-15 — Combined device UI and motion review

The [release integration](release-device-integration-2026-10-15.md) preserves
Claude's device UI and shared Intiface/vibrator work with the motion/model fixes.
Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags
'-s -w'`: core **23,230,464 B**; complete rebuilt embedded UI **2,675,702 B**.
Relative to the separately recorded UI snapshot this is +4,608 B in the core
and +208 B in the embedded UI. The title-row shortcut adds no dependency,
request, timer or model call. No new RSS/cold-start or hardware-latency claim
is made; the existing budget caveats remain.

Manual-test follow-up: supported pattern labels and backend-bounded speed add
**822 B** to the complete embedded UI (**2,676,524 B**). With the same toolchain
and flags, the core is **23,231,488 B** (+1,024 B). No dependency, polling loop,
model call or new runtime service was added. Installer changes affect only the
test harness. These measurements precede the separate Intiface sampling change.

## 2026-10-15 — Device panel and Settings > Devices

[ADR 0048](decisions/0048-device-kit-and-settings-devices.md) replaces the
connection manager with a live device panel and Settings > Devices. No
dependency, model call or prompt text is added; the backend adds two settings
routes.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`, against base `654c37a5`: core
**23,187,456 -> 23,225,856 B** (+38,400 B), still **14 modules**. The worker is
unchanged.

Main UI JS: **1,221,482 -> 1,234,880 B raw** (+13,398 B), **327,284 ->
333,011 B gzip** (+5,727 B). CSS: **205,124 -> 204,115 B raw** (−1,009 B),
**35,753 -> 35,679 B gzip** (−74 B): the device kit's styles replace the
connection manager's, the Coyote and vibrator style sheets and the connection
artwork. Each locale chunk grows 2.9–3.9 KB raw (1.1–1.3 KB gzip), with 157
strings added and 125 removed. The complete embedded UI grows 2,650,311 ->
2,675,494 B (+25,183 B). Measurements use Python gzip with `mtime=0`. The
canonical dist is rebuilt with stale hashes removed; the existing large-chunk
advisory remains.

After a real text-only generation (Ollama, Gemma 12B) and simulated Coyote and
vibrator connections, the isolated review process sampled **30,121,984 B
working set / 61,968,384 B private**. Windows working sets can be trimmed, so
this is not a controlled RSS comparison; the existing waiver remains. No
cold-start, active-hardware RSS or radio latency is claimed.

## 2026-10-15 — Intiface vibrator output

[ADR 0047](decisions/0047-intiface-vibrator-output.md) adds a Buttplug vibrator
through Intiface Central. No dependency, model call or prompt text is added.
While an Intiface session is open, the vibrator owner runs a 100 ms pacer tick
and a 250 ms watchdog tick; they write nothing unless a level changes, and
nothing runs without a session. The in-process simulated Intiface server
starts only in `-simulate-motion` builds.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`, against base `5938a0cb`: core
**22,928,384 -> 23,187,456 B** (+259,072 B), still **14 modules**. The worker is
unchanged.

Main UI JS: **1,204,409 -> 1,221,482 B raw** (+17,073 B), **323,892 ->
327,284 B gzip** (+3,392 B). CSS: **204,247 -> 205,124 B raw** (+877 B),
**35,639 -> 35,753 B gzip** (+114 B). Each locale chunk grows 4.7–6.1 KB raw
(1.3–1.5 KB gzip) for 52 new strings. The complete embedded UI grows
2,611,231 -> 2,650,311 B (+39,080 B). Measurements use Python gzip with
`mtime=0`. The canonical dist is rebuilt with stale hashes removed; the
existing large-chunk advisory remains.

After a real text-only generation (Ollama, Gemma 12B) and a simulated vibrator
connection, the isolated review process sampled **29,155,328 B working set /
61,288,448 B private**. The build before the final pacer fixes sampled
74,162,176 B working set / 60,493,824 B private. Windows working sets can
be trimmed, so these are not a controlled RSS comparison; the existing waiver
remains. No cold-start, active-hardware RSS or radio latency is claimed.

## 2026-10-15 — Release motion and model review

The [model/transport review](release-motion-review-2026-10-15.md) adds a bounded
floating-point endpoint correction and explicit Layered full-travel operations.
Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags
'-s -w'`: core **22,933,504 B**, **+5,120 B** from `5938a0cb`.
The worker, dependencies and canonical UI bundle are unchanged. There is no new
process, poller, model call or runtime plotting dependency.

The all-capabilities base prompt fixture shrinks from 10,819 to **10,495 B** for
Layered and 10,749 to **10,573 B** for Creative v2. The new live-envelope fixture
also fits a 16,384 context with its explicit 256 output reserve. Richer personas,
larger output reserves and Autopilot context still consume the existing budget;
this is not an unlimited-context claim. Five-mode generation medians were
**977 ms local / 2,878.5 ms hosted** in a small host-specific sample. No controlled
RSS/cold-start comparison is claimed; the existing waiver remains.

## 2026-10-15 — Native linked-device hardware checks

Ten consecutive Handy disconnect/reconnect cycles pass with the shared
twelve-second deadline. Original Handy playback and Stop were observed by the
user; simultaneous Handy/COYOTE playback and both linked-failure policies were
exercised through the actual native workers. Stopped failures stay visible and
lost COYOTE links cannot falsely confirm Stop. Reconnection after worker
termination with a live companion remains an open limitation; see the
[hardware report](native-linked-hardware-review-2026-10-15.md).

The same Windows amd64 CGO-disabled stripped build measures **22,928,384 B core**
(+1,024 B) and **3,093,504 B worker** (unchanged). No dependency, frontend asset,
model work, motion algorithm or idle process changes. The existing uncontrolled
RSS/cold-start waiver remains; no new memory benchmark is claimed.

## Native BLE reconnect follow-up

Windows now explicitly disposes native GATT services using pinned upstream
Bluetooth commit `9df563b9dd49`, with once-only close ownership and retained
lost-link cleanup. The default connection deadline is twelve seconds; this adds
no delay on success, idle polling, model calls or motion-path changes. No new
module dependency is introduced; the existing Bluetooth dependency and its
indirect macOS/embedded version requirements are updated. Native code stays in
the worker, and the core does not import the Bluetooth/WinRT/COM packages.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`: core remains **22,927,360 B**;
worker is **3,093,504 B**, up **15,360 B** from the readiness fix. UI assets are
unchanged. Repeated hardware connections and unloaded playback evidence,
including the limited meaning of Stop/report timings, is in the
[reconnect review](native-ble-reconnect-review.md). The existing uncontrolled
idle-RSS/cold-start waiver remains; this is not a new controlled memory benchmark.

Packaging validation still checks both native executables and all voice workers.
The lifecycle harness now checks both listener ports and retains startup logs;
the regression and full installer suites pass in PowerShell 5.1 and 7.

## 2026-10-14 — Native Handy Bluetooth

Hardware follow-up: connection/Stop was measured on an original Handy with
firmware 4.3. The final five Stop writes completed in 79–155 ms (median 102 ms);
this is dispatch completion, not physical braking. Windows rapid reconnect is
still unreliable. See [hardware findings](native-handy-hardware-review-2026-10-14.md).
After APK-informed COYOTE discovery and acknowledgment corrections, follow-up
binaries measured **22,925,824 B core / 3,070,464 B worker**. The subsequent
Windows readiness fix and revised setup hint measure **22,927,360 B core /
3,078,144 B worker** (+1,536 / +7,680 B). No dependency or
background model call was added. A separate scan worker exists only during an
explicit scan, bounded to 15 seconds and 64 candidate records. Windows also
refreshes the selected advertisement in its connection worker and checks
connected state every 25 ms only during the bounded connection attempt; it adds
no idle poller. COYOTE connection, battery and device-reported zero/Stop-at-zero
now pass on hardware; immediate reconnect remains open.

Relative to the initial native-Handy build below, main JS is **1,204,409 B raw /
323,413 B gzip** (+2,962 / +280 B), and CSS **204,247 B raw / 35,602 B gzip**
(+210 / +3 B). Compression uses gzip level 9. One disconnected Windows sample
after real local-model generation was **36,823,040 B working set / 55,128,064 B
private memory**. This is not a controlled RSS or cold-start comparison; the
existing waiver remains. Full frontend tests pass (901 in 117 files).

[ADR 0046](decisions/0046-shared-native-bluetooth-worker.md) extracts the shared
native byte-link infrastructure and adds Handy firmware-4 RPC/HSP. No dependency,
motion sampler, LLM prompt, model call or idle polling loop is added. A worker
starts only for an explicit connection. A process is isolated per device rather
than keeping a shared radio process alive at idle.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`, relative to the device-inventory
baseline below: core **22,764,544 -> 22,881,792 B** (+117,248 B); worker
**2,999,808 -> 3,031,040 B** (+31,232 B). The core has **14 external modules**
(15 including the application), unchanged, and no native radio dependency.
Both core and worker also build for Linux amd64 with CGO disabled.

Main UI JS: **1,198,340 -> 1,201,447 B raw** (+3,107 B), **322,354 ->
323,133 B gzip** (+779 B). Main CSS remains **204,037 B raw / 35,599 B gzip**.
Compression uses Python gzip with `mtime=0`. The canonical embedded dist is
rebuilt with stale hashes removed; the existing large-chunk advisory remains.

Two isolated Windows startups reached `/healthz` in **984 ms** and **1,043 ms**.
These were warm filesystem-cache samples after building, not a controlled
cold-start comparison.
After a real local-model generation and browser review, the disconnected app
sampled **29,962,240 B working set / 57,860,096 B private memory**. Windows working
set can be trimmed; this does not close the existing RSS waiver. Active native
radio/dual-worker RSS and physical transport latency await hardware validation.
The [review](native-handy-bluetooth-review-2026-10-14.md) records software evidence
and the remaining physical checks.

## 2026-10-14 — Device inventory and linked-session failure policy

[ADR 0045](decisions/0045-device-inventory-and-linked-sessions.md) separates
saved connections, live links and playback participation. Linked failure
handling uses the existing engine health loop; it adds no polling loop,
dependency, model call or prompt text. Settings keeps the stop-all default and
offers an explicit continue-on-healthy-device policy. Full validation and the
simulation-only limits are in the [review](device-state-review-2026-10-14.md).

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`, compared with the review corrections
below: core 22,666,240 -> **22,764,544 B** (+98,304 B); native worker remains
**2,999,808 B**. The core still lists **14 modules**. Main UI JS:
1,192,079 -> **1,198,340 B raw** (+6,261 B), 320,921 -> **322,354 B gzip**
(+1,433 B). CSS: 203,699 -> **204,037 B raw** (+338 B), 35,539 ->
**35,599 B gzip** (+60 B). Measurements use Python gzip with `mtime=0`;
there is one canonical embedded dist. The existing bundle advisory remains.

After the final browser checks and real text-only generation, the isolated
simulation process measured **77,860,864 B working set / 64,090,112 B private**.
This is one Windows process sample, not a controlled RSS comparison; the
existing idle-RSS waiver remains open. The warmed local model replied in
304 ms, first token 126 ms, with one provider call and no repair/fallback or
motion. Physical transport latency and active hardware RSS were not measured.

## 2026-10-14 — Coyote review corrections and compact connection manager

The five safety reproductions and their corrections are recorded in the
[implementation review](coyote-review-2026-10-14.md). No dependency, model call,
motion prompt, or additional dispatch ticker is introduced. Native writes now
wait for a worker completion receipt; a timed-out write retires that worker.
The connection manager adds a compact protocol menu and an additive device list
using existing APIs. Simulation remains visible in the top-bar readout without
a repeated panel banner.

Compared with the initial Coyote implementation below, Windows amd64, Go 1.26.9,
`CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
core 22,631,936 -> 22,666,240 B (+34,304 B); native worker remains 2,999,808 B.
Main UI JS: 1,184,042 -> 1,192,079 B raw (+8,037 B), 319,061 -> 320,921 B gzip
(+1,860 B). CSS: 199,012 -> 203,699 B raw (+4,687 B), 34,898 -> 35,539 B gzip
(+641 B). Both asset measurements use Python gzip with `mtime=0`; there is one
canonical embedded dist. The existing Vite main-chunk advisory remains.

After a real text-only review chat, the isolated simulation process measured
73,707,520 B working set / 59,604,992 B private. This is one Windows process
sample, not a controlled RSS comparison; the existing idle-RSS waiver remains
open. The local Gemma response took 397 ms with first token at 159 ms, one
provider call, no repair/fallback, and no motion. No real radio latency or
physical output was measured.

## 2026-10-14 — DG-LAB Coyote 3.0 output

Adds a Coyote 3.0 as a second output ([ADR 0044](decisions/0044-coyote-estim-output.md)).
The core binary links no radio stack: `go version -m` lists the same 14 modules
as `main`. A connected Coyote runs one 100 ms ticker that sends nothing while
idle; nothing runs while it is disconnected. No model request or prompt text is
added.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
22,348,288 -> 22,631,936 B (+283,648 B), of which about 55 KB is the
larger embedded UI. The new `estim-ble-worker.exe` is 2,999,808 B with the same
flags (3,303,424 B with the release build's `-w`); it carries
`tinygo.org/x/bluetooth`, `saltosystems/winrt-go` and `go-ole` on Windows.

Main UI JS: 1,162,110 -> 1,184,042 B raw (+21,932 B), 313,858 -> 319,061 B gzip
(+5,203 B). CSS: 197,511 -> 199,012 B raw, 34,668 -> 34,898 B gzip (+230 B).
Locale chunks grow 7.0–9.0 KB raw (2.6–2.8 KB gzip) each for 84 new strings.
Both builds use the same Python gzip method; there is one canonical dist.
## 2026-10-14 — golang.org/x network and crypto updates

`govulncheck@v1.8.0 -show verbose ./...` listed eight advisories in required
modules that MagicHandy never calls: five in `golang.org/x/net` v0.57.0 and three
in `golang.org/x/crypto` v0.55.0. Updating to x/net v0.61.0 and x/crypto v0.58.0
also brings x/sys v0.49.0 and x/text v0.43.0 through their requirements. Only
GO-2026-5932 remains; `x/crypto/openpgp` has no fixed version, and MagicHandy
does not import it. Release-flag executables pass `Test-GoSecurity.ps1` with
the same single module finding. No code, UI asset or gate changes.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
22,348,288 -> 22,349,312 B (+1,024 B). No runtime memory or latency claim is made.

## 2026-10-11 — Alpha.61 release-review corrections

Independent review found a superseded handoff retaining Autopilot's pending
flag and a display window skipping retained catch-up revisions. Ownership-based
cleanup and complete bounded delta paging fix those cases. Continuous speech
instructions now match their non-empty contract; default report failure metadata
also excludes persona identifiers. See the [release review](alpha61-release-review-2026-10-11.md).

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
22,345,728 -> 22,348,288 B (+2,560 B). No UI assets, dependency, worker or model
call are added. The default independent speech prompt and local context budgets
are unchanged. Catch-up may need more bounded pages after a long hidden-tab
backlog; it no longer acknowledges messages it did not deliver.

## 2026-10-11 — Selectable diagnostic report download

No dependency, model request, motion change or background worker. Export is
on demand: one admitted download, 30-second generation deadline, 64 MiB
uncompressed ceiling and 25-message history pages. The completed ZIP uses a
temporary file removed after serving; the browser receives a Blob without
constructing the report's JSON object graph. See the
[review](diagnostic-report-review-2026-10-11.md) and ADR 0043.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
22,280,704 -> 22,345,728 B (+65,024 B). Main UI JS: 1,156,298 -> 1,161,966 B raw
(+5,668 B), 312,816 -> 314,190 B gzip (+1,374 B). CSS: 196,834 -> 197,713 B raw,
34,572 -> 34,699 B gzip (+127 B). Both builds use the same Python gzip method;
existing Vite bundle advisories remain unchanged. Translations use the existing
locale chunks; there is one canonical dist.

Three loopback samples after readiness: default ZIP 16.00–33.80 ms; all options
with three committed chat messages 31.74–32.65 ms. These are small fixtures, not
a maximum-history latency guarantee. After browser downloads, the process
measured 80,437,248 B working set / 67,543,040 B private. This is one observational
Windows sample, not a controlled RSS comparison; the existing idle-RSS waiver
remains open. Default failure export never queries successful chat messages.

## 2026-10-11 — Creative v2 speed fitting

No new dependency, model request, motion loop or browser asset. The bounded
compiler search applies only when the initial Creative v2 phrase is physically
slower than requested. Shared sampling preserves the same physical ceilings
and tightens the between-probe error allowance. See the
[speed and Cloud review](creative-v2-speed-review-2026-10-11.md).

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
22,270,464 -> 22,280,704 B (+10,240 B). Rebuilding the canonical frontend makes
no asset changes. There is no tokenizer or change to local inference context.

On this host's Ryzen 9950X3D, three compilation benchmark samples at 25% are
0.886–0.913 ms before and 1.000–1.006 ms after, with the same 672,210 B / 14,903
allocations. The constrained full-range 75% case is 1.318–1.517 ms before versus
13.819–15.311 ms after, with cumulative allocation 871,892 -> about 6,772,000 B
and 20,792 -> 150,095 allocations. This is an explicit phrase-preparation cost,
not per-sample overhead or an inference benchmark. The runtime test sustains
playback and retargeting with simulated 350 ms Cloud append latency.

After readiness generation, the review process measured 71,806,976 B working
set / 57,757,696 B private. This is one observational process sample, not a
controlled comparison across lifetimes; the existing idle-RSS waiver remains
open. Logs, traces, binaries and atlas images are ignored, not embedded.

## 2026-10-11 — External conversation windows

No dependency, extra model call, motion loop or tokenizer is added. Local prompt
limits remain 64 messages / 24 KB. External windows are 24/96/192 KB with
64/256/512-message caps; database materialization is byte-bounded, while session
storage retains 1,000 messages and browser reads fetch only the newest 200.
See [live evaluation](long-context-review-2026-10-11.md) and ADR 0042.

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
22,240,256 -> 22,270,464 B (+30,208 B). Main UI chunk: 1,151,474 -> 1,156,298 B
raw (+4,824 B), 311,544 -> 312,816 B gzip (+1,272 B, same gzip method). Main CSS:
196,596 -> 196,834 B raw, 34,528 -> 34,572 B gzip (+44 B). Localized
help remains in the existing locale chunks; there is still one canonical dist.

Local composition with 200 versus 1,000 input rows allocates the same 6,048 B in
four allocations after applying the existing 64-row cap before unwrapping.
Three samples per size: 1.549–1.615 versus 1.745–1.814 microseconds. Normal local
app requests still fetch only 64 rows. This does not measure model inference;
the added retained storage is not presented as zero disk cost.

After readiness generation and displaying expanded provider settings, the final
review process measured 77,541,376 B working set / 63,598,592 B private. This is
an observational Windows sample, not a controlled attribution against earlier
process lifetimes; the existing idle-RSS waiver remains open.

77 synthetic live hosted calls include all failures and the rejected cache
prototype. The final full HTTP chat path retained 222 messages and completed in
3.360 s without repair/fallback or motion. Review builds use separate data and
an available local model; account credentials are not copied.

## 2026-10-11 — User-report diagnostics, prompt assignment and check-ins

No dependency, motion loop, hidden cloud request, or extra interactive generation
is added. Failure storage is separate from dialogue, capped at 24 records across
chats, and written only on failure. The new views fetch on demand. See the
[evaluation and limitations](user-report-review-2026-10-11.md).

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
the prior review binary is 22,155,264 B; this build is 22,240,256 B (+84,992 B).
The main UI chunk changes from 1,138,935 to 1,151,474 B raw and from 308,358 to
311,544 B gzip (+3,186 B). One canonical dist is rebuilt; bundle advisories and
all safety gates remain in force.

Small live Gemma 12B samples retain 16/16 valid, 15/16 intent-correct interactive
results with reasoning Off. Idle check-in mean falls from 664 to 499 ms; invited
conversation is 677 versus 679 ms. All 108 final speech opportunities across Gemma
and Vanessa use one request without repair. Vanessa does not show a repetition
benefit and its idle scenario rises from 321 to 437 ms; do not generalize the
default-model result to every local model.

After local text generation and rendering prompt settings, an isolated previous
build measured 40,591,360 B working set / 60,911,616 B private; the current review
app measured 76,447,744 B / 63,463,424 B. These are single-process observations
with different lifetimes and UI interaction, not a controlled attribution of the
35.9 MB residency difference. Private allocation differs by 2.55 MB and remains
below the existing active budget. The existing Windows idle-RSS waiver remains
open; this change does not claim it resolved or claim zero resident-memory cost.

## 2026-10-11 — Optional asynchronous motion review

No new dependency, local prompt suffix, extra local generation, or motion loop.
Disabled review creates no worker or cloud request; enabled review has one worker
and one replaceable pending choice. The blocked-provider tests verify the local
reply and motion finish first. The live app kept immediate local generation and
completed cloud review in the background; see [the experiment](motion-second-opinion-review-2026-10-11.md).

Windows amd64, Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
an archive of `03062e8a` builds to 22,061,056 B; the review branch builds to
22,155,264 B (+94,208 B). The main UI chunk increases from 1,132,798 to
1,138,935 B raw and 306,738 to 308,358 B gzip (+1,620 B gzip). Existing bundle
size advisories remain; no threshold was changed. An idle simulator review app
after local readiness/text chat and opening settings measured 33,120,256 B
working set. This is one host observation, not an isolated causal RSS comparison.

## 2026-10-10 — Reach guide only where the schema is enforced

An external llama.cpp server's Creative v2 contract omits the 713-byte reach
guide again; reasoning-off requests to OpenAI-compatible servers add one field.
No dependency, UI asset, model call or resident state is added. Windows amd64,
Go 1.26.9, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`:
21,789,184 B before and 21,798,400 B after (+9,216 B). Local Gemma 12B warm
medians: 755 ms through Ollama's OpenAI-compatible endpoint, against about 14 s
of reasoning before, and 1,037 ms on the managed llama.cpp runtime. See
[the amendment](creative-v2-reach-guide-review-2026-10-09.md#october-10-amendment-servers-that-drop-the-schema).

## 2026-10-10 — Go 1.26.9 security toolchain

With Go 1.26.8, the unchanged `govulncheck@v1.8.0 ./...` gate reported 11
reachable Go standard-library vulnerabilities, and the packaged-executable scan
reported 10. Raising `go.mod`, the source installer and the documented minimum
to Go 1.26.9 makes both scans report zero reachable vulnerabilities. No
dependency or gate was changed.

Windows amd64, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`,
built from `./cmd/magichandy`: `main` (`eb7f7c50`) measures 21,769,728 B with
Go 1.26.8 and 21,785,088 B with this change on Go 1.26.9 (+15,360 B). Embedded
assets are unchanged. This is a toolchain comparison; the Go 1.26.8
measurements below remain valid for their checkpoints. No new runtime memory or
latency claim is made, and the core remains below the 30 MB budget.

## 2026-10-09 — Creative v2 edits written without the response schema

The llama.cpp provider sends its response schema in the standard `json_schema`
form, and the Creative v2 parser accepts edit items that combine controls. No
dependency, resident state, motion source or UI asset is added. See
[the investigation](creative-v2-unconstrained-edits-review-2026-10-09.md).

Windows amd64, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -buildvcs=false
-ldflags -w`: a clean archive of alpha.57 (`eb7f7c50`) measures 23,214,080 B
and this change 23,217,664 B (+3,584 B). The embedded UI is unchanged. The core
remains below the 30 MB budget; existing RSS and UI-bundle advisories remain in
effect.

## 2026-10-09 — Creative v2 reach guide

The Creative v2 contract and its Lab prompt gain a 713-byte reach guide. No
dependency, UI asset, model call or resident state is added. Windows amd64, Go
1.26.8, `CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags -w`: a clean
archive of alpha.57 (`eb7f7c50`) measures 23,214,080 B and this change
23,215,616 B (+1,536 B). Local Gemma 12B steering-fixture warm median was 1,319
ms with the guide and 1,158 ms without; the request suite was unchanged at
742 ms. See [the review](creative-v2-reach-guide-review-2026-10-09.md).

## 2026-10-09 — Local compatible defaults

Compatible endpoints on this computer with nothing declared get the standard
`json_schema` form and the app's sampling. No dependency, UI asset or resident
state is added. Same build: 22,437,888 B before and 22,439,424 B after
(+1,536 B). The three October 9 follow-ups together measure +1,024 B against
`eb3c29c2`. See the
[provider settings amendment](provider-settings-review-2026-10-09.md).

## 2026-10-09 — Technical-context Autopilot

Technical-context Autopilot in Creative v2 and Layered uses the shared continuous
planner. No dependency, UI asset or resident state is added; the scheduler's
speed history gains one flag per entry. Windows amd64, Go 1.26.9,
`CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`: 22,437,376 B with
the shared reach guide and 22,437,888 B with this change (+512 B). A technical
planning turn now carries the full continuous Autopilot contract: local Gemma 12B
median 1.3 s per decision, against about 0.9 s for the earlier refinement prompt,
which could not change pace or reach. See
[the Autopilot review](technical-autopilot-review-2026-10-09.md).

## 2026-10-09 — Shared Creative v2 reach guide

The hosted reach guide now leads the local Creative v2 contract too. Compared
with `eb3c29c2` on Windows amd64 Go 1.26.9, `CGO_ENABLED=0`, `-trimpath
-buildvcs=false -ldflags '-s -w'`, the core binary measures 22,438,400 B before
and 22,437,376 B after (−1,024 B, from removing the hosted-only prompt variant).
The local Creative v2 contract grows by 713 bytes; the Lab prompt measures 7,608
bytes instead of 6,895. Local Gemma 12B warm median Lab latency was 1,267 ms with
the guide and 1,103 ms without on the same steering fixture. No dependency, UI
asset, model call or resident state is added. See the
[shared-guide review](creative-v2-shared-reach-guide-2026-10-09.md).

## 2026-10-09 — Graphite UI refactor

Compared with `eb3c29c2`, on Windows amd64 Go 1.26.9, `CGO_ENABLED=0`,
`-trimpath -buildvcs=false -ldflags '-s -w'`, Node gzip level 9:

| Artifact | Previous checkpoint | Graphite | Change |
| --- | ---: | ---: | ---: |
| Core binary | 22,438,400 B | 22,011,904 B | -426,496 B |
| Main JS, raw / gzip-9 | 1,110,785 / 299,476 B | 1,117,990 / 301,502 B | +7,205 / +2,026 B |
| Main CSS, raw / gzip-9 | 183,365 / 32,520 B | 190,557 / 33,334 B | +7,192 / +814 B |
| Labs CSS chunk, raw | 15,855 B | 18,473 B | +2,618 B |
| Complete embedded UI including index | 2,827,166 B | 2,401,030 B | -426,136 B |

No dependency was added. Removing the generated connection-artwork bitmap
(444,236 B) in favor of a flat vector strip outweighs the restyle. The in-app
confirmation dialog that replaces `window.confirm`, the switch rows that
replace stray checkboxes, and app-wide touch sizing account for most of the
small JS and CSS growth. The motion visualizer rules moved from
`components.css` to `visualizer.css` to stay under the stylesheet size
ceiling. The review follow-ups (the shared `useMenu` keyboard primitive, one
slider recipe through `RangeInput`, the docked playback rail, the compact Labs
mode select, pattern plot scales and the compact phone controller readout)
account for +3,437 / +1,297 B of the JS and +2,454 / +477 B of the CSS; all
slider paint now lives in `setpoint-controls.css`. Moving the Labs chart scales
into the same HTML axes adds +93 / +16 B of main JS, leaves the main CSS
unchanged and trims 11 B from the Labs CSS chunk. No new RSS, cold-start or
inference-latency claim is made. See
[UI design guidelines](ui-design-guidelines.md).

## 2026-10-09 — Compact settings and setup visual system

Compared with published `7a17bb45`, on Windows amd64 Go 1.26.9,
`CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`, Node gzip level 9:

| Artifact | Previous checkpoint | Visual pass | Change |
| --- | ---: | ---: | ---: |
| Core binary | 22,429,696 B | 22,438,400 B | +8,704 B |
| Main JS, raw / gzip-9 | 1,109,832 / 299,243 B | 1,110,785 / 299,476 B | +953 / +233 B |
| Main CSS, raw / gzip-9 | 176,604 / 31,485 B | 183,365 / 32,520 B | +6,761 / +1,035 B |
| Complete embedded UI including index | 2,818,566 B | 2,827,166 B | +8,600 B |

No dependency was added. The small payload increase implements shared form
hierarchy, rectangular navigation and responsive controls. Unopened Diagnostics
no longer composes a prompt. Local inference prompts, adapters, model routing and
call counts are unchanged. No new RSS, cold-start or comparative inference-latency
claim is made. See the [design review](settings-design-review-2026-10-09.md).

## 2026-10-09 — Guided local backup setup

Compared with published `98ff285a`, on Windows amd64 Go 1.26.9,
`CGO_ENABLED=0`, `-trimpath -buildvcs=false -ldflags '-s -w'`, with Node gzip
level 9 and the single canonical embedded UI:

| Artifact | Previous checkpoint | Guided backup setup | Change |
| --- | ---: | ---: | ---: |
| Core binary | 22,405,632 B | 22,429,696 B | +24,064 B |
| Main JS, raw / gzip-9 | 1,102,208 / 297,394 B | 1,109,832 / 299,243 B | +7,624 / +1,849 B |
| Main CSS, raw / gzip-9 | 176,544 / 31,473 B | 176,604 / 31,485 B | +60 / +12 B |
| Complete embedded UI including index | 2,801,457 B | 2,818,566 B | +17,109 B |

No dependency is added. The extra code implements the optional setup question,
localized guidance, existing local editor reuse, and one explicit fixed-prompt
local generation check. Normal local chat prompts and inference call counts
are unchanged; the check runs only on user action. Stop cancels the existing
local scheduler lane as well as hosted work. No new RSS, cold-start, or
steady-state latency measurement is claimed. See the
[setup and consultation review](setup-backup-review-2026-10-09.md).

## 2026-10-09 — Go security patch for the provider branch

The published provider checkpoint's CI vulnerability gate reported 11 reachable
Go standard-library vulnerabilities with Go 1.26.8. Raising `go.mod` to Go
1.26.9 makes the unchanged `govulncheck@v1.8.0 ./...` gate report zero reachable
vulnerabilities. No dependency or gate was removed.

The same Windows amd64 pure-Go shipping build (`-trimpath -buildvcs=false
-ldflags '-s -w'`) is 22,405,632 B, up 14,848 B from the 22,390,784 B provider
checkpoint below. Frontend assets are unchanged. This is a toolchain comparison;
the matched Go 1.26.8 feature measurements below remain intact. No new runtime
memory or latency budget claim is made.

## 2026-10-09 — Provider settings separation and visible routing

Compared with the published `c5e5240e` branch checkpoint below, using the same
Windows amd64 Go toolchain, `CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false`,
`-ldflags '-s -w'`, and Node gzip level 9. The canonical embedded UI is rebuilt;
no Go or browser dependency is added.

| Artifact | Previous checkpoint | Provider settings follow-up | Change |
| --- | ---: | ---: | ---: |
| Core binary | 22,315,520 B | 22,390,784 B | +75,264 B |
| Main JS, raw / gzip-9 | 1,084,581 / 293,587 B | 1,102,208 / 297,394 B | +17,627 / +3,807 B |
| Main CSS, raw / gzip-9 | 175,773 / 31,333 B | 176,544 / 31,473 B | +771 / +140 B |
| Complete embedded UI including index | 2,757,260 B | 2,801,457 B | +44,197 B |

The added payload supports provider-specific editors, a backend-resolved saved
routing summary, translated dismissible guidance, and an opt-in local retry after
a typed hosted refusal. Local-only prompts, inference adapters, call counts and
motion planning are unchanged. When explicitly enabled, a hosted refusal may add
one local generation; the ordinary successful hosted path still uses one call. The backend adds
two small route projections to public settings; it does not initialize cloud
credentials or call an external service to produce them. A local-only settings
view without hosted connections does not fetch cloud status or catalog data.

The optional fresh-process memory comparison was blocked by automatic approval
review (`blocked by policy`); no new Windows working-set, cold-start, Linux RSS
or soak measurement is claimed. The previous matched local runtime measurements
remain the available evidence, not a substitute for a new run. The binary stays
below 30 MB; existing SQLite and main-bundle advisories are unchanged. Functional,
race, live text and UI evidence is in the
[provider settings review](provider-settings-review-2026-10-09.md).

## 2026-10-08 — Latency-first motion follow-up and local isolation

This supersedes the unresolved local working-set observation in the earlier
same-day checkpoint below, while preserving that measurement. Same Windows
amd64 toolchain and flags: Go 1.26.8, `CGO_ENABLED=0`, `-trimpath`,
`-buildvcs=false`, `-ldflags '-s -w'`; gzip uses Node level 9. No dependencies
were added. The comparison baseline remains alpha.57.

| Artifact | Alpha.57 | Final follow-up | Change |
| --- | ---: | ---: | ---: |
| Core binary | 21,769,728 B | 22,315,520 B | +545,792 B |
| Main JS, raw / gzip-9 | 1,028,321 / 280,263 B | 1,084,581 / 293,587 B | +56,260 / +13,324 B |
| Main CSS, raw / gzip-9 | 174,553 / 31,039 B | 175,773 / 31,333 B | +1,220 / +294 B |
| Complete embedded UI including index | 2,633,135 B | 2,757,260 B | +124,125 B |

The module comparison identified Windows ACL support loaded by eager cloud
credential-store initialization as the local-only working-set increase. Lazy
initialization avoids that load when no credential store exists, while preserving
protection on first use. The original matched probe was 24,592,384 B baseline
versus 39,849,984 B eager candidate. With lazy storage, two subsequent matched
startup probes measured:

| Probe | Baseline WS / private bytes | Lazy candidate WS / private bytes |
| --- | ---: | ---: |
| Repeat 1 | 23,416,832 / 57,573,376 B | 23,343,104 / 57,208,832 B |
| Repeat 2 | 22,986,752 / 56,832,000 B | 23,207,936 / 57,249,792 B |

Those repetitions differed only in executable module identity; eager ACL DLLs
were absent. An earlier first-launch lazy candidate was a retained outlier:
72,085,504 B WS / 57,937,920 B private versus baseline 23,793,664 / 58,060,800 B.
It loaded `apphelp.dll`; the full cause of the working-set spike is unestablished.
Repeated steady probes do not establish p95 startup, Linux RSS or a soak result.
These runtime probes used the final Go application code before the final
setup-only disclosure change; artifact sizes above include that UI change.

The local planning prompt is unchanged at 6,895 bytes. Real Gemma 12B warm
median generation was 1,146 ms initially and 1,041 ms with final local isolation,
with equal 75% fixture intent accuracy (6/8 and 12/16). These small samples
support no observed regression, not a guaranteed speedup. Hosted guidance
adds no local model call, extra planner loop or cloud request. The binary remains
below 30 MB; existing SQLite and main-bundle advisories remain unchanged.
See the [latency/visual review](cloud-motion-latency-review-2026-10-08.md).

## 2026-10-08 — Hosted model connections and Easy setup

Matched Windows amd64 builds use Go 1.26.8, `CGO_ENABLED=0`, `-trimpath`,
`-buildvcs=false` and `-ldflags '-s -w'`. The baseline is alpha.57
(`eb7f7c504e2b224866c9976271dcef932c90225d`), including its original embedded
assets; the candidate is the final provider-review build. No Go or browser
dependency is added. Raw/gzip sizes use file bytes and Node gzip level 9.

| Artifact | Alpha.57 | Candidate | Change |
| --- | ---: | ---: | ---: |
| Core binary | 21,769,728 B | 22,299,648 B | +529,920 B |
| Main JS, raw / gzip-9 | 1,028,321 / 280,263 B | 1,080,110 / 292,343 B | +51,789 / +12,080 B |
| Main CSS, raw / gzip-9 | 174,553 / 31,039 B | 175,773 / 31,333 B | +1,220 / +294 B |
| All embedded UI assets | 2,633,135 B | 2,746,757 B | +113,622 B |

Three fresh processes per final build used separate benchmark data, simulation,
remote off and no browser/voice. Idle/cold measurements do not invoke the LLM.
The runtime cohort used the same Go core before the final frontend-only catalog-readiness guard; binary/UI weights
above include that guard.
The external local test endpoint had gone offline before this final cohort;
the final handoff app uses its verified ChatGPT connection. Medians follow;
readiness timing includes PowerShell HTTP polling overhead.

| Runtime measurement | Alpha.57 median | Candidate median |
| --- | ---: | ---: |
| Start to healthy | 512.9 ms | 515.0 ms |
| Idle Windows working set | 23,580,672 B | 38,842,368 B |
| Idle private bytes | 57,217,024 B | 57,929,728 B |

The idle working set increased by 15,261,696 B (14.55 MiB); private bytes
increased by 712,704 B. The cause has not been profiled. An earlier matched
cohort, before the final saved-key lookup addition, completed local app chat
without repair, fallback or motion: after-chat working-set medians were
24,883,200 B baseline and 39,505,920 B candidate. That is supplementary evidence,
not a final-build active-memory measurement. Windows working set and private
bytes are distinct measures and do not establish Linux RSS, a soak result or
p95 cold start. The core remains below 30 MB. The existing SQLite memory waiver
and main-bundle advisory remain; no gate or exemption was changed. This
checkpoint does not claim that the memory growth is resolved.
See the [review](cloud-model-review-2026-10-08.md) and
[ADR 0039](decisions/0039-hosted-model-connections.md).

## 2026-10-07 — Handy Cloud connection-key validation

Cloud prerequisite validation now follows the current API v3 connection-key
schema (5–64 ASCII letters or digits), accepting five-character keys that
alpha.56 incorrectly rejected. See the [reference review](handy-cloud-api-review-2026-10-07.md).
No dependency, resident state, motion source or UI asset is added.

Windows amd64, Go 1.26.8, `CGO_ENABLED=0`, `-ldflags '-s -w'`: the alpha.56
source baseline (`3498269f`) and candidate each measure 21,838,848 B (0 B
change), with identical build flags. Both measurements include the same dev
version and VCS state. The embedded UI is unchanged. The core remains below
the 30 MB budget; existing RSS and UI-bundle advisories remain in effect.

## 2026-10-05 — Easy Setup voice selection and Qwen reference guide

Easy Setup prefers Qwen3-TTS when its combined LLM/voice planning allowance
fits, offers both voice modules with tradeoffs, and guides a local sample and
exact transcript in the existing step. The backend owns memory verdicts and
validates the reference before enabling speech. No dependency, transport or
motion source is added. See the [review](easy-setup-voice-review-2026-10-05.md)
and [ADR 0037 amendment](decisions/0037-easy-setup.md).

Windows amd64, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -buildvcs=false
-ldflags -w`. The baseline is a clean archive of `d54fe017`; identical flags
omit VCS build metadata from both binaries. Gzip uses Node level 9.

| Artifact | Alpha.55 baseline | This change | Change |
| --- | ---: | ---: | ---: |
| Core binary | 23,153,664 B | 23,214,080 B | +60,416 B |
| Main JS, raw / gzip-9 | 1,015,603 / 277,128 B | 1,028,321 / 280,263 B | +12,718 / +3,135 B |
| Main CSS, raw / gzip-9 | 174,553 / 31,039 B | 174,553 / 31,039 B | unchanged |
| All embedded assets | 2,593,960 B | 2,633,135 B | +39,175 B |

The UI uses existing controls/styles and 33 new strings in five locales. WAV
checks retain at most 16 MiB plus one byte temporarily and retain no audio in
the app, logs or reports. The review app's warm working set was 77,230,080 B
(73.7 MiB), with 62,238,720 B private memory after the browser/setup/LLM probe;
this is not a controlled baseline RSS comparison or a synthesis benchmark.
The existing SQLite RSS waiver and main-bundle advisory remain unchanged; the
core remains below the 30 MB budget.

## 2026-10-03 — Creative v2 rejection diagnostics

The model schema now requires a non-empty reply and invalid transactions report
their specific field. No dependency, runtime owner, stored data or UI asset is
added. Windows amd64 binaries built with Go 1.26.8, `CGO_ENABLED=0`,
`-trimpath -ldflags -w` measure 23,152,640 B at alpha.54 (`0e4102df`) and
23,154,176 B with this change (+1,536 B). Embedded assets are unchanged. The
existing SQLite RSS waiver remains; this is a validation/prompt change without
new resident state. See [the investigation](creative-v2-rejection-review-2026-10-03.md).

## 2026-10-01 — Freestyle stroke stream

Freestyle now supplies seeded overlapping stroke windows to the shared engine,
with separate backend preferences and explicit session shapes. No dependency,
transport, playback loop or embedded binary asset is added. See
[ADR 0038](decisions/0038-freestyle-stroke-stream.md) and
[the review](freestyle-stream-review-2026-10-01.md).

Both binaries were measured from source on Windows amd64 with Go 1.26.8,
`CGO_ENABLED=0`, `-trimpath -ldflags -w`; the baseline is `21087d5c`.
Gzip figures use Node gzip level 9, matching the preceding checkpoint.

| Artifact | Baseline | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Core binary | 23,022,080 B | 23,152,640 B | +130,560 B |
| Main JS, raw / gzip-9 | 1,011,353 / 275,500 B | 1,015,603 / 277,128 B | +4,250 / +1,628 B |
| Main CSS, raw / gzip-9 | 173,735 / 30,901 B | 174,553 / 31,039 B | +818 / +138 B |
| All embedded assets | 2,581,775 B | 2,593,960 B | +12,185 B |

The core remains below 30 MB. The existing main-bundle advisory remains enabled.
The 81-case shared-plan matrix compiled windows in 1.499–11.113 ms (median
3.004 ms); controls and finite curve/keyframe counts bound each window. Plotting
scripts and their generated reports are optional development tooling and do not
ship in the app.

Warm process working set was 78.6 MiB while running the simulator, and 79.0 MiB
idle after chat/UI review. A baseline simulator with an API client measured
69.7 MiB active. These are different warm workloads (the review includes a live
browser stream and chat), so the difference is not attributed to Freestyle.
The existing SQLite RSS waiver remains; these are not fresh-process cold-start
or physical-device budget measurements. No additional RSS exemption is introduced.

The full local Windows race run passes with `internal/httpapi` at 306.833 s.
Its stalled-reader fixture carries the already-reviewed #290 twenty-second
outer wait; no production deadline, race coverage or gate is weakened.

## 2026-09-30 — httpapi race test time

`internal/httpapi` tests now copy one migrated datastore per test binary instead
of migrating a fresh one for every server. In CI's full `go test -race ./...`
step the package took 586 s on main (run 36653072900) and 491.7 s on
run 36801914758; with this change it took 197.6 s (run 36802851199), and 168.2 s
when run alone. The whole race step finished in 4 min 15 s. Without `-race` the
package fell from 75.9 s to 56.5 s in CI, and opening one store from about 25 ms
to 4 ms locally. Coverage is unchanged: every test still gets a private database
through the normal `config.OpenStore` path, and `internal/store` tests still
cover the migrations. The race steps keep `-timeout 20m` as headroom. About 37 s
of the remaining time is fixed deadline waits in a few tests.

## 2026-09-30 — Remote link and template file fixes

The main app's Remote link opens the Remote again; see the
[ADR 0033](decisions/0033-remote-listener-and-account-scope.md) amendment.
Concurrent loads no longer fail when they install the Gemma 4 template fix on
Windows. No dependency, asset or UI change. The Windows amd64 binary (Go 1.26.8,
`CGO_ENABLED=0`, `-trimpath -ldflags -w`) grows from 23,020,032 B to
23,022,080 B (+2,048 B).

## 2026-09-30 — Model test, template fixes, runtime updates and Easy setup

This checkpoint adds the user-started model test and known Gemma 4 chat
template fixes ([ADR 0035](decisions/0035-model-test-and-template-fixes.md)),
reply length with a persona override, release-pinned llama.cpp updates on
`b11149` ([ADR 0036](decisions/0036-managed-runtime-updates.md)), Easy setup
([ADR 0037](decisions/0037-easy-setup.md)) and a three-entry model catalog. No
dependency was added. The one embedded template is 18,842 B, and the GGUF
scan that finds template digests reuses the existing bounded metadata read.

| Artifact | Prior checkpoint (2026-09-29) | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,800,896 B | 23,020,032 B | +219,136 B |
| Main JS, raw / Node gzip-9 | 971,398 / 265,817 B | 1,011,353 / 275,500 B | +39,955 / +9,683 B |
| Main CSS, raw / Node gzip-9 | 171,423 / 30,603 B | 173,735 / 30,901 B | +2,312 / +298 B |
| All embedded assets | 2,476,835 B | 2,581,775 B | +104,940 B |

About a third of the JS growth is the 152 new English strings in the entry
catalog; each lazy locale chunk grows by its translations. The rest is the
model test window, Easy setup and runtime update panels. The core stays below
the 30 MB binary budget; the main bundle was already over the 900 kB advisory
and the advisory stays enabled. The model test holds no state beyond one
report of five turns. The runtime line watcher keeps at most 4 KiB of partial
output, and resident memory is otherwise unchanged. The existing SQLite memory
waiver remains.

CI race time is the one limit this checkpoint crossed. On main,
`internal/httpapi` already took 586 s of the default 10-minute `go test -race`
timeout (run 36653072900). The 15 new tests pushed it past 600 s on a contended
runner. The three race steps now pass `-timeout 20m`: coverage is unchanged, and
a hung test still fails.

## 2026-09-29 — Setup streamlining and curated model downloads

Guided setup gains a Chat AI step with curated, checksum-pinned model downloads
([ADR 0034](decisions/0034-curated-model-downloads.md)), a Handy model choice,
folded remote access and an opt-in voice turn-on. Settings gains the same
download list and folds generation tuning away. No dependency was added; the
catalog is two Go structs, and the downloader reuses the standard library.

| Artifact | Prior checkpoint (`f3739bf0`) | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,700,032 B | 22,800,896 B | +100,864 B |
| Main JS, raw / Node gzip-9 | 956,088 / 261,456 B | 971,398 / 265,817 B | +15,310 / +4,361 B |
| Main CSS, raw / Node gzip-9 | 169,873 / 30,352 B | 171,423 / 30,603 B | +1,550 / +251 B |
| All embedded assets | 2,436,921 B | 2,476,835 B | +39,914 B |

Most of the JS growth is the new English strings in the entry catalog and the
merged setup step; each lazy locale chunk grows by its translations. The core
stays below the 30 MB binary budget and the main bundle's existing 900 kB
advisory stays enabled. Downloading adds no resident memory; loading the
selected model follows the existing Model loading policy. The existing SQLite
memory waiver remains.

## 2026-09-29 — Terminal activity retention

The [terminal fix](console-activity-review-2026-09-29.md) separates visible
activity from hidden polling and uses two 400-entry rings. Full-history insertion
allocates zero times in the regression test, replacing the previous allocation
and copy on each overflow. Entry strings are shared; both histories remain bounded.
The Windows amd64 pure-Go binary, Go 1.26.8 with `-trimpath -ldflags -w`, is
**22,700,032 B**, up **3,072 B** from `94c5f346`. There are no new dependencies or
UI assets. The existing idle/soak memory waiver is unchanged.

## 2026-09-29 — Capability-aware chat prompts

The [prompt regression review](prompt-regression-review-2026-09-29.md) adds no
dependency or UI payload. The Windows amd64 pure-Go binary, built with Go 1.26.8
and `-trimpath -ldflags -w`, is **22,696,960 B**, up **5,120 B** from `9e36b2be`
(22,691,840 B). Embedded assets remain **2,436,921 B**. Motion-enabled prompt
content is byte-identical across 240 compared compositions. Chat-only history
removes obsolete command envelopes and keeps the existing 24,000-byte bound.
This does not remeasure the existing idle/soak memory waiver or claim physical
latency improvements.

## 2026-09-29 — Dedicated remote and account scope

A second listener shares the existing backend/engine. Remote accounts receive a
reduced API and bounded display queries. The new remote shell is part of the
canonical entry bundle so its Stop control mounts immediately; the former lazy
remote chunk is folded into that bundle. Password/account self-service is reused
through a focused shared component. No dependency or generated image was shipped.

| Artifact | Prior reviewed checkpoint (`b7f13b40`) | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,565,888 B | 22,691,840 B | +125,952 B |
| Main JS, raw / Node gzip-9 | 928,746 / 254,524 B | 956,088 / 261,456 B | +27,342 / +6,932 B |
| Main CSS, raw / Node gzip-9 | 158,156 / 28,406 B | 169,873 / 30,352 B | +11,717 / +1,946 B |
| Separate remote JS/CSS chunk, raw | 18,268 B | folded into entry | — |
| All embedded assets | 2,399,315 B | 2,436,921 B | +37,606 B |

The earlier review process with two authenticated interfaces, two synthetic videos
and completed account/LLM requests used 97,427,456 B working set and 84,127,744 B
private memory at the sampled point. Authentication's bounded Argon2 work is part
of this workload. This is not an idle or soak comparison; the existing SQLite
memory waiver remains. The core remains below the 30 MB binary budget. The main
bundle's 900 kB advisory stays enabled. Video catalog responses cap at 60 rows;
chat responses cap at 40 committed messages and 2048 characters per message.
See [the standards and capability review](remote-access-review-2026-09-29.md).
The current artifact sizes include the flat-control visual refinement and saved
sidebar preference. Its extra CSS costs 725 B gzip over the first remote design;
no dependency or image asset was added.

## 2026-09-29 — Video and remote completion review

The review adds one-shot remote admission, awaited source handoffs, fullscreen
Stop, transactional curation admission and indexed Unicode tag keys. Bulk edit
readback uses two queries instead of up to 1,000. No dependency was added.
See [the review and validation](claude-progress-review-2026-09-29.md).

| Artifact | Claude checkpoint (`453ff2da`) | Reviewed checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,521,856 B | 22,565,888 B | +44,032 B |
| Main JS, raw / Node gzip-9 | 925,158 / 253,608 B | 928,746 / 254,524 B | +3,588 / +916 B |
| Main CSS, raw / Node gzip-9 | 157,587 / 28,275 B | 158,156 / 28,406 B | +569 / +131 B |
| Remote JS + CSS, raw / Node gzip-9 | 17,421 / 5,820 B | 18,268 / 6,071 B | +847 / +251 B |
| All embedded assets | 2,394,311 B | 2,399,315 B | +5,004 B |

The simulator review process with browser clients and two synthetic catalog rows
used 72,519,680 B working set and 57,741,312 B private memory at the measured
checkpoint. This is an interactive review measurement, not an idle-baseline or
soak comparison. The existing SQLite memory waiver remains applicable. A warm
restart reached the server-starting log 73 ms after process creation; this is
not a cold-start benchmark. Migration tests cover v26 and v27 data. The main
bundle's existing 900 kB advisory warning remains enabled.

## 2026-09-27 — Video curation, a watch page, a motion source and a phone remote

Catalog videos carry a title, rating, notes and tags. The watch page puts the
picture first, as livestream sites do: at 1280×800 with the chat closed the
picture grows from 966×368 to 994×591. A Script, Chat or Off switch decides
what moves the device while a video plays. A phone remote at `#/remote` asks
the desktop tab that holds control to drive its video, switch that source or
send to its chat; the desktop runs each command through its own player and
composer. The remote page loads only when it is opened, so desktops never
download it. No dependency was added.

| Artifact | Previous checkpoint (`c29b5600`) | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,297,088 B | 22,521,856 B | +224,768 B |
| Main JS, raw / Node gzip-9 | 876,809 / 240,881 B | 925,158 / 253,608 B | +48,349 / +12,727 B |
| Main CSS, raw / Node gzip-9 | 149,743 / 27,029 B | 157,587 / 28,275 B | +7,844 / +1,246 B |
| Remote page chunk, JS + CSS, raw / Node gzip-9 | — | 17,421 / 5,820 B | new, on demand |
| All embedded assets | 2,289,587 B | 2,394,311 B | +104,724 B |

The main JS grows by the curation dialogs and filters, the tag manager, the
watch page and its motion source switch, the split player, the remote executor
and their English strings. Lazy locale chunks grow 6,945–9,013 raw and
2,410–2,615 gzip bytes each. The binary grows by those assets and the catalog,
remote, chat and route code, and remains under the 30 MB target. Startup and
memory were not re-measured: the one-time schema step is the only new startup
work, and the remote hub starts no goroutines and holds at most 32 commands and
16 outcomes.

## 2026-09-26 — Returning to the page keeps the view

Returning to a hidden page no longer remounts every route. The page keeps its
last view, stale and read-only, while it rediscovers state, and Chat catches up
from its delivered revision. Unsent drafts survive a tab switch. A page that
turns visible repeatedly no longer loops and settles once it stays visible.
Emulating one return every two seconds, the previous build flashed the startup
screen four times in twelve seconds and ended on "Loading conversation…"; this
build kept the conversation and made one state, controller, notice and chat
read per return. No dependency was added.

| Artifact | Previous checkpoint (`0e012547`) | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,297,088 B | 22,297,088 B | 0 |
| Main JS, raw / Node gzip-9 | 876,759 / 240,883 B | 876,809 / 240,881 B | +50 / −2 B |
| All embedded assets | 2,289,537 B | 2,289,587 B | +50 B |

## 2026-09-26 — LLM Lab stroke vocabularies

The LLM Lab gains three stroke-score modes, a one-message comparison across
modes and a streamlined page. In a Gemma 12B depth suite run through the Lab,
Plain words met the requested depth in 27 of 27 turns, Creative v2 in 23,
Stroke ends and Groove and accents in 18, and Layered in 9 with 9 rejections.
No stroke mode moved the wrong way. See
[the review](lab-stroke-modes-review-2026-09-26.md). No dependency was added.

| Artifact | Previous checkpoint (`b188a954`) | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,199,808 B | 22,297,088 B | +97,280 B |
| Main JS, raw / Node gzip-9 | 873,369 / 240,066 B | 876,759 / 240,883 B | +3,390 / +817 B |
| Main CSS, raw / Node gzip-9 | 149,743 / 27,029 B | 149,743 / 27,029 B | 0 |
| All embedded assets | 2,261,363 B | 2,289,537 B | +28,174 B |

The main JS grows by the new English strings. The Labs chunk grows 5,790 raw
and 1,737 gzip bytes, and its CSS 3,773 and 649, for the comparison panel,
switches and quick requests. Lazy locale chunks grow 3,420–4,308 raw and
1,439–1,669 gzip bytes each. The binary remains under the 30 MB target.
Startup and memory were not re-measured: the change adds no startup work, and
the new code runs only when the Lab is used.

## 2026-09-25 — Branded launch console

The console window that opens with MagicHandy on Windows is now an interactive
launch console. It shows a wand-and-wordmark header, the app address as a
clickable link, plain-language activity and keys for open, copy link, Stop,
details and quit. It adds the `internal/console` package and no dependency; the
Windows console calls come from the `golang.org/x/sys` module the core already
uses. The frontend and embedded assets are unchanged. See
[the launch console design](ui-design.md#launch-console).

| Artifact | Previous checkpoint (`fd3d22e9`) | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,081,024 B | 22,195,712 B | +114,688 B |

New code and data account for 58,568 B; the rest is Go's per-function tables.
The binary remains under the 30 MB target.

## 2026-09-25 — Autopilot continuity and motion phrasing

In simulated Gemma 12B Creative v2 sessions, fast-upswipe stroke pairs fall
from 70% to 15%, and rejected Autopilot decisions from 17 of 40 to 0. Live chat
now declares standing holds: all eight scripted hold scenarios were read
correctly. Layered's alternating geometry gains up to 39% effective pace. In the
pace and variety follow-up, the eight-scenario suite rose from 12/14 to 14/14
in Creative v2 and from 7/14 to 14/14 in Layered. "Don't let me finish yet" now
reaches near the saved minimum at once in 14 of 16 runs, against 0 of 16. See
[the review](motion-naturalness-review-2026-09-24.md) and
[ADR 0031](decisions/0031-model-judged-autopilot-continuity.md). No dependency
was added.

| Artifact | Previous checkpoint (`970ccee3`) | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,004,736 B | 22,080,000 B | +75,264 B |
| Main JS, raw / Node gzip-9 | 872,616 / 239,864 B | 873,369 / 240,066 B | +753 / +202 B |
| Main CSS, raw / Node gzip-9 | 149,743 / 27,029 B | 149,743 / 27,029 B | 0 |
| All embedded assets | 2,257,163 B | 2,261,363 B | +4,200 B |

Lazy locale chunks grow 703–903 raw and 354–412 gzip bytes each, and the Labs
chunk 318 / 152 bytes. Two paired fresh simulator starts reached health in
665/528 ms for `main` and 560/528 ms for this build, with private memory of
57.7/57.6 and 58.4/57.2 MB. The first-start working sets were 71.6 and 72.4 MB;
second starts were 24.0 and 23.7 MB. These overlap, so they neither close nor
widen the startup or RSS waivers.

Go test/vet/lint (including the Labs and live-evaluation tags), the pure-Go
build, the frontend typecheck, localization and 659 tests, the bundle build and
the PowerShell 5.1 installer tests pass. There is no local C toolchain, so the
race detector and PowerShell 7 runs are left to CI. A current-source isolated
simulator passes the review-LLM probe and a text-only chat with no repair,
fallback or motion.

## 2026-09-20 — Mobile Chat spacing and connection alignment

The message log at 390 × 844 grows from 240px to 521px while keeping the
composer above Stop. Header actions remain fully in view at 320px, including
for a read-only client. Nine viewport checks include a short 390 × 450 view,
the stacked-layout boundary and desktop. No dependency was added.

| Artifact | Previous checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 22,003,712 B | 22,004,736 B | +1,024 B |
| Main JS, raw / Node gzip-9 | 872,603 / 239,857 B | 872,616 / 239,864 B | +13 / +7 B |
| Main CSS, raw / Node gzip-9 | 148,552 / 26,809 B | 149,743 / 27,029 B | +1,191 / +220 B |
| All embedded assets | 2,255,959 B | 2,257,163 B | +1,204 B |

One fresh simulated review process reached health in 584ms with a 28,631,040 B
working set and 57,245,696 private bytes using warm OS caches. External Ollama
memory is separate. All 658 frontend tests, TypeScript, localization, the UI
build, embedded-asset/import-boundary checks and pure-Go build pass. A real
configured-model generation and text-only app chat verify review readiness.
See [mobile Chat evidence](chat-mobile-review-2026-09-20.md).

## 2026-09-20 — Bluetooth, Intiface and shared Handy contracts

No runtime dependency was added. The GATT session owns bounded writes and
waiters; Intiface session I/O is separate from pacing. Correct 1% Bluetooth
resolution allows the existing sampler to remove redundant points. In a
12-second synthetic Full sweeps prebuffer at 10/25/43, point counts change from
112/189/287 to 84/141/228 (25.0%, 25.4%, 20.6% fewer). These compare the old
advertised 0.1% capability with the corrected 1% capability; the old actual wire
values were wrong and saturated firmware. This is not a radio benchmark.

| Artifact | HTTPS checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 21,996,544 B | 22,003,712 B | +7,168 B |
| Main JS, raw | 870,949 B | 872,603 B | +1,654 B |
| Main JS, Node gzip-9 | 239,147 B | 239,857 B | +710 B |
| Main CSS, raw / Node gzip-9 | 148,552 / 26,809 B | 148,552 / 26,809 B | 0 B |
| All embedded assets | 2,254,305 B | 2,255,959 B | +1,654 B |

One fresh simulated review process reached health in 587 ms with a 29,618,176 B
working set and 57,528,320 private bytes, using warm OS file caches. External
Ollama memory is separate. Full Go/race, vet, Windows/Linux lint, all 658 frontend
tests, TypeScript and canonical UI build pass; final Cloud changes also receive
focused transport/HTTP and race checks. The final binary vulnerability scan
reports no reachable or imported-package vulnerabilities (three advisories are
in unused dependency modules). The exact review app completes a real local
Ollama text generation. CI also exposed a ready-before-listener-cleanup race in
the pending HTTPS base; preparation now completes teardown before publishing
its terminal status, with repeated race coverage of success and failure paths.
See [review and evidence](bluetooth-intiface-review-2026-09-20.md).

## 2026-09-20 — Guided HTTPS and automatic certificates

The pure-Go ACMEz v3.1.6 client adds public IP/profile support; its Apache-2.0
license is compatible with the project's GPL-3.0-only distribution. The app
implements a bounded, request-independent certificate lifecycle. Local-only
startup creates no certificate files, discovery requests, or renewal goroutine.
Public discovery is explicitly selected, cached for one minute and bounded by
timeouts/response sizes. No browser runtime dependency is added.

| Artifact | Previous checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Windows amd64 core, Go 1.26.8, `CGO_ENABLED=0`, `-trimpath -ldflags -w` | 21,439,488 B | 21,996,544 B | +557,056 B |
| Main JS, raw | 856,232 B | 870,949 B | +14,717 B |
| Main JS, gzip-9 | 235,273 B | 239,147 B | +3,874 B |
| Main CSS, raw | 146,898 B | 148,552 B | +1,654 B |
| Main CSS, gzip-9 | 26,543 B | 26,809 B | +266 B |
| All embedded assets | 2,211,636 B | 2,254,305 B | +42,669 B |

The core remains 8,003,456 bytes below the 30 MB budget. A fresh review process
on the Windows host reached `/healthz` in 599 ms with a 28,024,832-byte working
set and 56,508,416 private bytes. This is one startup observation with warm OS
file caches, not a cold-disk percentile. External Ollama model memory is separate.

Full Go and race suites, lint/vet, source vulnerability scan, frontend build,
649 frontend tests, and all five locale catalogs pass. Additional race tests
cover expired-cache renewal and failed renewal retaining the valid certificate.
The public ACME flow is exercised against a local test authority with a real
TLS-ALPN handshake; live CA issuance, firewall rules and trust-store changes
are left to deployment. Desktop/390 px browser inspection preserves visible Stop.
See [ADR 0030](decisions/0030-guided-https-certificates.md).

## 2026-09-19 — LAN/WAN revocation and Go security update

Go 1.26.8 replaces the release pipeline's Go 1.25.0. Security-sensitive account,
permission and network writes now validate current authority in their existing
database transaction; no new runtime dependency, poll or database is added.

| Windows amd64 core | Bytes |
| --- | ---: |
| Previous checkpoint, Go 1.26.4, `-s -w` | 20,077,056 |
| Current source, Go 1.26.8, `-s -w` | 20,089,856 |
| Current release flags, Go 1.26.8, `-w` | 21,439,488 |

All builds use `CGO_ENABLED=0` and `-trimpath`. Retaining the compact symbol
table costs 1,349,632 bytes versus fully stripping this candidate, and permits
precise vulnerability scans of the actual Windows payload. DWARF debug data
remains removed. The 21.44 MB core stays 8,560,512 bytes below the 30 MB budget.
The browser bundle is unchanged. Source and this exact executable both pass
`govulncheck` v1.8.0 with zero reachable/linked vulnerable symbols; unused
packages in dependency modules are not represented as application exploits.

See the [release readiness evidence](lan-wan-release-readiness-2026-09-19.md).

## 2026-09-19 — Full-page startup prompt backdrops

Viewport scrims are exempt from the workspace content-width rule. The setup
prompt previously covered only 980 px of a 1,440 px viewport; the corrected
scrim covers all 1,440 px while its dialog remains 480 px wide. Browser review
also verifies 390 px mobile coverage and pointer/keyboard access to Emergency
Stop above the scrim. The duplicate-model startup prompt shares this layout.

| Artifact | Previous checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 20,077,056 B | 20,077,056 B | 0 B |
| Main CSS, raw | 146,885 B | 146,898 B | +13 B |
| Main CSS, gzip-9 | 26,535 B | 26,543 B | +8 B |
| All embedded assets | 2,211,623 B | 2,211,636 B | +13 B |

Measured with the same Go 1.26.4, Node 24.15.0 and gzip-9 toolchain as the
previous checkpoint. This is a CSS selector correction with no dependency,
JavaScript logic, motion behavior or periodic work added. Existing frontend
tests (645), typecheck, localization and production build pass. The isolated
simulator at `http://127.0.0.1:50019/#/chat` retains the setup prompt for review
and passes real local-provider generation; motion and voice remain off.

## 2026-09-19 — Motion timing and Bluetooth feedback

The [transport quality corrections](motion-transport-review-2026-09-19.md)
retain the single engine and add no dependency. Intiface uses a minimum 50 ms
command interval; Browser Bluetooth requests 1.5 seconds of interactive lead
and 5 seconds of media lead. Passive progress reporting is bounded to four
updates per second, with immediate state changes; no active device poll is added.

| Artifact | Notice/permission checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 20,047,872 B | 20,077,056 B | +29,184 B |
| Main JS, raw | 855,396 B | 856,232 B | +836 B |
| Main JS, gzip-9 | 235,040 B | 235,273 B | +233 B |
| All embedded assets | 2,210,787 B | 2,211,623 B | +836 B |

Measured with Go 1.26.4, `CGO_ENABLED=0`, `-trimpath`, `-ldflags '-s -w'`,
Node 24.15.0 and zlib 1.3.1-e00f703 gzip level 9. The canonical main JS SHA-256
is `3abd7952c681f783714f1211c9f074ae12b52d511e9629762a14e3cfea88e5ce`.
The review app serves the same hash. Full Go/race, vet, lint, the CGO-free
build, and 645 frontend tests pass; generated plots remain outside the bundle.

`BenchmarkQuantizedMotionFrame` measures 146,787 ns/op, 110,913 B/op and
34 allocations/op on this Windows Ryzen 9 9950X3D host. It includes dense probes
and quantized fitting for the initial Full sweeps 43% frame; this is a bounded
cost measurement, not an asserted speedup against a baseline benchmark.
All 204 atlas cases compile; 137 reduce their maximum adjacent command-speed
jump and 67 are unchanged. No sampled case increases that metric.

After real provider and app-chat generation, the isolated simulator sampled
115,322,880 B working set and 104,275,968 B private memory. Different process
lifetimes and workloads prevent using this single sample as a controlled RSS
or startup improvement. Physical motion and radio latency remain unmeasured;
the detailed review records the inert traces and remaining acceptance work.

## 2026-09-19 — Shared notice preferences and permanent control permission

The [notice contract](informational-notices.md) adds a shared catalog and
account/browser preferences in the existing SQLite database. Both dismissal
choices leave no marker outside Settings. The [permission amendment](self-hosted-https.md)
adds explicitly permanent, revocable operator grants without extending login or
controller leases. Neither change adds a dependency, periodic poll or motion path.

| Artifact | Previous recovery/menu checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 19,996,672 B | 20,047,872 B | +51,200 B |
| Main JS, raw | 845,134 B | 855,396 B | +10,262 B |
| Main JS, gzip-9 | 232,535 B | 235,040 B | +2,505 B |
| All embedded assets | 2,188,303 B | 2,210,787 B | +22,484 B |

Measured with Go 1.26.4, `CGO_ENABLED=0`, `-trimpath`, `-ldflags '-s -w'`,
Node 24.15.0 and zlib 1.3.1-e00f703 gzip level 9. The canonical dist contains
only current hashes. The running app's main JS matches SHA-256
`3332571719249e67c3b696e22d95985f1174da32038e19bc41f2b37edc53224b`.

Notice reads create no database rows. Anonymous preferences have a 2,048-record
cap, one-year expiry and 2 KiB/16-ID documents. Uploads are limited to 1 KiB/three
seconds and operations to five seconds. The eight-entry catalog is shared at
build time; preferences load on audience entry and visibility return only.

Full Go/race suites, vet, zero-issue golangci-lint, architecture and embedded
checks pass. The frontend passes 642 tests in 86 files, TypeScript and 2,229
localized keys. The final copy follow-up also passes the focused account/grant
tests and production rebuild. Migration and permission tests cover explicit
consent, preserved timed deadlines, permanence, replacement/revocation, disabled
accounts, login expiry, heartbeat loss and unchanged host-operation restrictions.

The current isolated simulator at `http://127.0.0.10:50007` passes real provider
generation. Final text-only app chat returns “The app is ready.” in 87 ms, one
provider call, no repair/fallback and no motion action. Voice/LLM motion are off
and Bluetooth is disconnected. One post-review sample records 120,049,664 B
working set and 109,060,096 B private memory; this differs in workload/lifetime
from earlier samples and establishes no controlled RSS/startup improvement.
The redacted connection report is 1,189 B.

Mobile review at 390px verifies both notice-dismissal choices, reload behavior,
settings-only restoration and the compact Permanent choice. Saved account
preferences are visible to an independent client after restart. The normal
viewport is restored. Permission grants are exercised with disposable unit/API
fixtures; visual review selects the option without granting live access.
Physical motion, external WAN and the full acceptance matrix remain unverified.

## 2026-09-19 — Account recovery and settings organization

The [saved recovery contract](lan-wan-account-recovery.md) adds atomic password,
login and code retirement. The [Access navigation](ui-design.md) separates
personal Profile/Security/Sessions from administrator Accounts/Remote access/
History, mounting only the selected area. The [settings review](settings-review-2026-09-19.md)
also consolidates Conversation/Model/Prompts under Chat and shares compact
navigation and action styling. No dependency, periodic browser poll or motion
path is added.

| Artifact | Previous pressure checkpoint | Recovery and menus | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 19,901,952 B | 19,996,672 B | +94,720 B |
| Main JS, raw | 827,019 B | 845,134 B | +18,115 B |
| Main JS, gzip-9 | 228,094 B | 232,535 B | +4,441 B |
| All embedded assets | 2,146,356 B | 2,188,303 B | +41,947 B |

Measured with Go 1.26.4, `CGO_ENABLED=0`, `-trimpath`, `-ldflags '-s -w'`,
Node 24.15.0 and zlib 1.3.1-e00f703 gzip level 9. The menu follow-up accounts
for 2,233 B of compressed main JS relative to the first recovery build. The
canonical dist replaces earlier hashes, and the running app's served main
bundle matches SHA-256 `83b0799dd6105565fa78f346e03e99b1987f99d98d6f29fb597cf755e2200e5f`.

Opening Profile makes no page-specific account-directory, grant, session,
network-status or audit requests. Grant inspection is limited to the selected
operator; directory/grant reads time out in ten seconds and abort on exit.
Normal shell state/heartbeat traffic is unchanged. These are tested request
lifetimes/counts, not a measured WAN latency improvement.

Storage retains at most eight 128-bit recovery codes per account as digests.
Credential uploads are capped at 8 KiB/five seconds; operation and response
budgets reuse the bounded authentication/session infrastructure. Concurrent
redemption, rollback and real HTTP/1/2 stream retirement are regression-tested.

After desktop/390px browser review, one final process sample recorded
98,037,760 B working set and 86,978,560 B private memory. Its workload/lifetime
differs from earlier samples, so this is not a controlled memory improvement.
The exact final build passes a real LLM generation probe. Its
text-only app chat completed in 110 ms with one provider call, no repair or
fallback, and no motion; the recovery core's disposable-account round trip also passed.
The two mobile navigation rows each measure 32px. At 390px all three Chat
section labels fit together; the Access fixture fits four full labels before scrolling.
Desktop session rows measure 62px in the reviewed fixture. The full WAN/load/soak and physical-client/device matrix
remain open.

## 2026-09-13 — Request admission and bounded content/Stop replies

The [request-pressure contract](lan-wan-request-pressure.md) adds bounded
admission before session lookup, reserved control/gateway capacity, overlapping
HTTP Stop sharing and cancelable content writes. It adds no dependency, periodic
browser poll or background motion worker. Five status strings are translated.

| Artifact | Previous audit checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 19,863,040 B | 19,901,952 B | +38,912 B |
| Main JS, raw | 826,509 B | 827,019 B | +510 B |
| Main JS, gzip-9 | 227,986 B | 228,094 B | +108 B |
| All embedded assets | 2,143,397 B | 2,146,356 B | +2,959 B |

Measured with Go 1.26.4, `CGO_ENABLED=0`, `-trimpath`, `-ldflags '-s -w'`,
Node 24.15.0 and zlib 1.3.1-e00f703 gzip level 9. The canonical dist replaces
the earlier hashed assets. The running app serves the same main JS SHA-256 as
the worktree.

Independent global request budgets are ordinary 128, login 8, shell 16,
liveness 16 and immediate control 16, with smaller per-peer/session bounds and
no waiting queue. Public Stop bypasses ordinary admission; at most 16 followers
wait for its in-flight dispatch. A blocked-fake-transport fixture issues 65
overlapping Stops, verifies all 65 invalidations and only one transport attempt,
and checks explicit pending replies for overflow. This is not a TCP/TLS or
physical device capacity measurement.

The 20-spectator loopback HTTP/2 fixture transferred 142,864 B across 20 state
reads, measured Stop p95 1.006 ms / max 1.016 ms and revoked a stream in
946.907 ms. Three 1 MiB sink benchmarks measured bounded content at
23.783–24.185 microseconds / 42,584 B / 175 allocations, compared with
13.509–14.680 microseconds / 33,296 B / 9 allocations for `ServeContent`.
This records about 10 microseconds and 9,288 B of added per-MiB bookkeeping,
not network throughput. Protocol tests separately verify stalled receiver
release and healthy transfers beyond five seconds.

The isolated review's redacted connection report is 1,185 B. After real LLM
generation, text-only app chat and browser review, one process sample recorded
134,193,152 B working set and 122,060,800 B private memory. Workload and process
lifetime differ from prior samples; no controlled RSS, CPU or startup change
is claimed. Full RTT/loss/outage/load/soak and real WAN/device measurements remain.

## 2026-09-13 — Bounded access history and asynchronous trace persistence

The [audit contract](lan-wan-audit-history.md) adds transactional access-change
history, one bounded runtime-event writer and an administrator page/export.
Another bounded worker saves the latest stopped trace without delaying Stop's
response. Neither worker commands motion. There is no new dependency or
periodic browser poll; the history panel loads only while expanded.

| Artifact | Previous observer checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 19,759,616 B | 19,863,040 B | +103,424 B |
| Main JS, raw | 815,823 B | 826,509 B | +10,686 B |
| Main JS, gzip-9 | 225,213 B | 227,986 B | +2,773 B |
| All embedded assets | 2,119,298 B | 2,143,397 B | +24,099 B |

Measurements use Go 1.26.4, `CGO_ENABLED=0`, `-trimpath`, `-ldflags '-s -w'`,
Node 24.15.0 and zlib 1.3.1-e00f703 gzip level 9. Relative to the same-toolchain
alpha.45 baseline, the binary adds **554,496 B (2.87%)**, main JS adds
**15,390 B** gzip, and embedded assets add **109,742 B**. The canonical dist
replaces prior hashed bundles.

History is bounded to 10,000 retained rows / 30 days; individual events are at
most 2,048 encoded bytes. Runtime admission holds at most 256 waiting events
plus a 64-event batch, with explicit drop reporting. Reads/export contain at
most 100 events / 256 KiB and release their read transaction before writes.
The trace worker keeps at most one pending and one in-flight 128-row / 1 MiB
document. A test holding SQLite's writer verifies that Stop responds within
its one-second test deadline; this is a regression threshold, not a measured
physical latency percentile.

The running isolated fixture's authenticated export contained **12 events /
3,525 B**; an operator's export attempt returned 403. After real LLM generation
and browser review, one process sample measured **116,064,256 B** working set
and **104,005,632 B** private memory. Its lifetime and workload differ from
earlier samples; no controlled RSS/CPU/startup or WAN performance comparison
is claimed. Full load, telemetry and soak measurements remain open.

## 2026-09-13 — Observer response privacy and browser login lifetime

The [observer contract](lan-wan-observer-privacy.md) selects operational response
fields, restricts raw host diagnostics and retires private UI state and queued
quick edits across logins. It adds no dependency, periodic poll or motion path.
Observer voice snapshots skip host module-path inspection.

| Artifact | Previous session checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 19,713,536 B | 19,759,616 B | +46,080 B |
| Main JS, raw | 812,586 B | 815,823 B | +3,237 B |
| Main JS, gzip-9 | 224,220 B | 225,213 B | +993 B |
| All embedded assets | 2,114,496 B | 2,119,298 B | +4,802 B |

The comparison uses Go 1.26.4, `CGO_ENABLED=0`, `-trimpath`, `-ldflags '-s -w'`,
Node 24.15.0 and zlib 1.3.1-e00f703 gzip level 9. Relative to the same-toolchain
alpha.45 baseline, the binary adds **451,072 B (2.34%)**, main JS adds **12,617 B**
gzip, and all assets add **85,643 B**. Only the canonical dist is shipped.

In the isolated running fixture, administrator/operator responses respectively
measured **10,049 / 7,052 B** for `/api/state` and **5,464 / 3,347 B** for
`/api/settings`. This compares audiences in one fixture, not a controlled
before/after performance run or a WAN bandwidth envelope. One process sample
after LLM/chat and desktop browser review measured **93,175,808 B** working set
and **81,985,536 B** private memory. The fixture and workload differ from prior
samples; no RSS, CPU, startup or latency improvement is claimed. Controlled
multi-client telemetry/load/soak measurements remain required work.

## 2026-09-13 — Account-owned login management and route admission

The [session checkpoint](lan-wan-session-management.md) adds a bounded Access
panel, independent session-management IDs and revocation through the existing
shared lifetime/Stop paths. It adds no dependency, motion path or periodic UI
poll. Lists retain the 20-login cap, 80-code-point names, a 32 KiB encoded
response limit, ten-second operation budget and cancelable socket writes.

| Artifact | Previous history checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 19,649,536 B | 19,713,536 B | +64,000 B |
| Main JS, raw | 803,280 B | 812,586 B | +9,306 B |
| Main JS, gzip-9 | 221,680 B | 224,220 B | +2,540 B |
| All embedded assets | 2,092,335 B | 2,114,496 B | +22,161 B |

Measurements use Go 1.26.4, `CGO_ENABLED=0`, `-trimpath`, `-ldflags '-s -w'`,
and Node 24.15.0 / zlib 1.3.1-e00f703 gzip level 9 for all compared artifacts.
Compared with the same-toolchain alpha.45 baseline, the binary adds
**404,992 B (2.10%)**, main JS adds **11,624 B** gzip, and total embedded assets
add **80,841 B**. The canonical dist replaces the old hashed bundles.

After real LLM/app-chat, login-management and browser review, one process
sample measured **78,094,336 B** working set and **65,380,352 B** private memory.
Its fixture and workload differ from the preceding checkpoint: this is not a
controlled idle comparison or an RSS improvement claim. Multi-client CPU/RSS,
state-age, connection/work saturation and long-running soak measurements remain
part of the full LAN/WAN goal.

## 2026-09-13 — Bounded history recovery and full-message downloads

The [chat recovery contract](lan-wan-chat-recovery.md) now limits each encoded
history response to **256 KiB**, previews long messages at **16 KiB**, and serves
explicit full-text downloads in **64 KiB** chunks. Resets continue across pages;
publication waiters cancel without a helper goroutine. No dependency was added.

| Artifact | Previous chat checkpoint | This checkpoint | Change |
| --- | ---: | ---: | ---: |
| Stripped CGO-free binary | 19,625,472 B | 19,649,536 B | +24,064 B |
| Main JS, raw | 801,759 B | 803,280 B | +1,521 B |
| Main JS, gzip-9 | 221,292 B | 221,680 B | +388 B |
| All embedded assets | 2,089,930 B | 2,092,335 B | +2,405 B |

Binary measurements use Go 1.26.4, `CGO_ENABLED=0`, `-trimpath` and
`-ldflags '-s -w'`. Gzip uses Node 24.15.0 / zlib 1.3.1-e00f703, level 9,
consistently with the preceding comparison. Relative to the same-toolchain
alpha.45 baseline, the binary adds **340,992 B (1.77%)**, main JS adds
**9,084 B** gzip, and total embedded assets add **58,680 B**.

A synthetic fixture with twenty 128 KiB messages containing JSON-escaped text
reproduced a **15,731,179 B** single response before the change. Complete preview
recovery now takes ten pages totaling approximately **1.97 MB**, each under the
256 KiB limit. Stored messages remain intact; requesting their complete text
transfers the original content separately. This comparison does not claim WAN
latency or full-download bandwidth improvement.

Three local first-page microbenchmark samples measured **1.08–1.57 ms/op**,
**950,398–1,007,343 B/op**, **243–245 allocations/op**, and approximately
**197,161 response bytes**. These shared-host synthetic measurements are not a
controlled before/after CPU comparison, a percentile, or a supported LAN/WAN
load envelope. The benchmark is `BenchmarkChatHistoryBoundedPage` in
`internal/chat/log_page_budget_test.go`.

The final app's 76,574-byte native browser download matched the synthetic source
SHA-256 exactly. After LLM/chat, authenticated history, browser and download
review, one process sample measured **115,433,472 B** working set and
**104,210,432 B** private memory. This is not a controlled idle comparison or an
RSS/startup improvement claim. Live chat SSE, downloads under load, telemetry,
multi-client CPU/RSS measurements and soak acceptance remain open.

## 2026-09-13 — Durable conversation recovery

The [chat recovery checkpoint](lan-wan-chat-recovery.md) adds committed
revisions, coherent database read pages, login-scoped read markers and bounded
browser recovery. It adds no dependency or motion path. With Go 1.26.4,
`CGO_ENABLED=0`, `-trimpath` and `-ldflags '-s -w'`, the candidate is
**19,625,472 B**: **26,624 B** above the gateway checkpoint and **316,928 B
(1.64%)** above the same-toolchain alpha.45 source baseline.

Gzip in this comparison uses Node **24.15.0**, zlib **1.3.1-e00f703**, level 9
for all three inputs. These compressed totals differ slightly from the prior
Python-based entries, so the baseline and preceding bundle are recompressed
with the same implementation here.

| Artifact | Alpha.45 baseline | Gateway checkpoint | Chat recovery |
| --- | ---: | ---: | ---: |
| Main JS, raw bytes | 769,915 | 795,413 | 801,759 |
| Main JS, gzip-9 bytes | 212,596 | 219,347 | 221,292 |
| All embedded assets, bytes | 2,033,655 | 2,081,028 | 2,089,930 |

The checkpoint adds **6,346 B** raw / **1,945 B** gzip-9 main JS and **8,902 B**
total assets over the preceding gateway checkpoint. Compared with alpha.45,
gzip-9 main JS adds **8,696 B** and embedded assets add **56,275 B**. The single
canonical dist replaces prior hashed assets; heavy features/locales remain lazy.

After real authenticated LLM/chat, two-login cursor checks and browser reload,
one simulator sample measured **96,591,872 B** working set / **85,307,392 B**
private memory. This is not a controlled idle comparison and establishes no
RSS or startup improvement. Cursor writes avoid rewriting unchanged positions,
but their CPU/IO benefit has not been benchmarked. Response-byte budgets,
controlled telemetry/CPU/allocation measurements and load/soak acceptance remain
open; the 200-row history limit is not a byte bound.

## 2026-09-13 — Authenticated Bluetooth gateway and passive activity

The [gateway checkpoint](lan-wan-bluetooth-gateway.md) binds the device browser
to its login and connection generation, separates gateway maintenance from
remote controller delivery, and retires lost connections. No dependency or
parallel motion path is added. There is one gateway lease, with teardown using
the existing access watchdog and tracked Stop lifecycle.

Using Go 1.26.4, `CGO_ENABLED=0`, `-trimpath` and `-ldflags '-s -w'`, the
candidate is **19,598,848 B**: **36,352 B** above the observation checkpoint
and **290,304 B (1.50%)** above the same-toolchain alpha.45 source baseline.
Main JS is **795,413 B** raw / **219,525 B** gzip-9, and total embedded assets
are **2,081,028 B**. Compared with the preceding checkpoint, main JS adds
**2,331 B** raw / **823 B** gzip-9 and total assets add **2,616 B**. Compared
with alpha.45, gzip-9 main JS adds **6,745 B** and assets add **47,373 B**.
The canonical dist retains one main bundle and the existing lazy bundles.

One sample after authenticated readiness, text-only chat and gateway panel
review measured **73,949,184 B** working set / **62,484,480 B** private memory.
This is not a controlled idle comparison; GC, authentication and page history
differ across checkpoints. It establishes no RSS or startup improvement.
Controlled telemetry, CPU/allocation, bytes/client/minute and load/soak
measurements remain open in LAN-13 and LAN-19.

## 2026-09-13 — Ordered observations and independent heartbeat

The [observation checkpoint](lan-wan-observations.md) adds backend capture
revisions, an independent controller channel and bounded browser recovery. It
adds no dependency or motion path. With Go 1.26.4, `CGO_ENABLED=0`, `-trimpath`
and `-ldflags '-s -w'`, the candidate is **19,562,496 B**. This is **11,264 B**
above the preceding command/shutdown checkpoint and **253,952 B (1.32%)** above
the alpha.45 source rebuilt with the same toolchain.

The canonical main JS is **793,082 B** raw / **218,702 B** gzip-9; total embedded
assets are **2,078,412 B**. The change adds **5,229 B** raw assets and **1,382 B**
gzip-9 main JS over the preceding checkpoint. There is still one main bundle,
one lazy Labs bundle and the existing lazy locale assets; stale bundles are
replaced in the canonical dist.

After authenticated readiness, text-only app chat and Access UI review, one
simulator sample measured **116,695,040 B** working set / **104,210,432 B** private
memory. This is not a controlled idle comparison; authentication allocation,
garbage collection and browser history differ across samples. LAN-13 still
requires controlled CPU/allocation/RSS and bytes/client/minute measurements,
including the wire cost of revision fields and lightweight controller reads.
No telemetry speedup or WAN support limit is inferred from these artifact sizes.

## 2026-09-13 — Protected command delivery checkpoint

The in-progress LAN/WAN branch adds bounded receipts, command expiry/order,
response-loss recovery and deferred-motion checks. No dependency or parallel
motion path is added. Against the same Go 1.26.4 / `CGO_ENABLED=0` /
`-trimpath -ldflags '-s -w'` alpha.45 source baseline, the current binary is
**19,551,232 B**, up **242,688 B (1.26%)**. Main JS is **787,853 B** raw and
**217,320 B** gzip-9; total embedded assets are **2,073,183 B**. This is
**58,880 B** more binary and **599 B** more gzip-9 main JS than the previous
LAN/WAN checkpoint below. The canonical dist has one main bundle and the same
lazy-loaded features/locales.

The receipt store retains at most 256 entries, each with at most 16 KiB of JSON
response (4 MiB total response payload), a URL capped at 2048 bytes and bounded
identity metadata. Completed receipts expire after five minutes. Request bodies
and uploads are hashed in place rather than copied. Inference releases the
immediate-control lane; no performance claim depends on a short LLM timeout.

One observation after real authenticated review, LLM generation and browser
loading measured **113,664,000 B** working set and **100,974,592 B** private memory
in the fresh simulator containing the shutdown correction.
Authentication allocation/GC and page history differ from the previous sample;
this is not a controlled idle comparison or an RSS improvement/regression claim.
The remaining telemetry, CPU/allocation, state-age, sustained load and soak
measurements remain required by the [implementation log](lan-wan-implementation.md).

## 2026-09-12 — LAN/WAN implementation checkpoint

The in-progress network implementation adds session/control lifetimes,
expiring permissions, direct HTTPS and trusted proxy policy, and localized
Access settings/reporting. It adds no dependencies or second motion path.
Full LAN/WAN acceptance remains open in the
[implementation log](lan-wan-implementation.md).

Using Go 1.26.4, `CGO_ENABLED=0`, `-trimpath` and `-ldflags '-s -w'` for both
the alpha.45 source archive and candidate, the binary grows **183,808 B**
(19,308,544 → 19,492,352; **0.95%**). Main JS grows **15,985 B** raw and
**3,941 B** gzip-9 (212,780 → 216,721). Total embedded assets grow **37,575 B**
(2,033,655 → 2,071,230), including the four lazy-loaded translation catalogs.
The published alpha.45 executable was built in a different build environment;
it is not used as the same-toolchain size baseline.

After login and the real LLM readiness probe, three one-second observations of
the current isolated review process measured **46,522,368 B** working set and
**80,433,152 B** private memory. This includes recent authentication work and is
not a controlled idle comparison; no startup or RSS improvement is claimed.
The existing startup/RSS waivers remain. Telemetry bytes/client, CPU,
allocations, state-age percentiles and the fault/load/soak matrix are still
required; these size measurements establish no network performance claim.

## 2026-09-12 — Downloadable installer failure reports

Guided setup, TTS updates and Parakeet repair now offer a one-click JSON failure
report and encourage sharing it with the developer. The latest failure's
redacted diagnostics survive retries/restarts within the existing 64 KiB private
setup-result limit. No settings/chat/audio/environment dump is included, and
the report is fetched only on demand. See the
[report review](installer-failure-report-review-2026-09-12.md).

Against the preceding TTS reliability changes, the same-toolchain stripped
CGO-free binary grows **83,968 B** (19,224,576 → 19,308,544), main JS gzip-9
grows **683 B** (212,097 → 212,780), and total raw embedded assets grow
**3,556 B** (2,030,099 → 2,033,655). No dependencies are added. An isolated
final-build simulator observation measured 597.9 ms startup, 25,366,528 B idle
working set (three samples) and 56,983,552 B private memory. Working-set variation
is substantial on this host; existing startup/RSS waivers remain and no memory
or startup improvement is claimed.

## 2026-09-12 — TTS installation and playback reliability

The [TTS reliability pass](tts-reliability-review-2026-09-12.md) preserves the
installer's failing operation, checks explicitly selected CUDA earlier, and
adds bounded adaptive speech buffering with cancellation during pending reads.
It also removes redundant PCM packet copies and uses bulk mono-channel writes.
No dependencies are added. The reported Chatterbox failure remains unconfirmed;
a fresh CPU environment and the real native import probe pass on the review host.

Against alpha.44, the stripped CGO-free app grows 6,144 bytes
(19,218,432 → 19,224,576). Main JS grows 1,173 raw bytes and 207 gzip-9 bytes
(211,890 → 212,097); all embedded assets total 2,030,099 bytes.
An alternating baseline/candidate Node 24.15.0 decoder microbenchmark over an
8 MiB PCM payload drops from 7.97 ms to 5.80 ms median, eliminating one redundant
8 MiB packet-copy allocation over that input. This is not an inference speedup.

An isolated simulator cold-start observation is 599.1 ms; three idle working-set
samples are 33,918,976 bytes and private memory is 57,327,616 bytes. Existing
startup/RSS waivers remain; the observations do not establish a whole-app memory
or startup improvement. The review app completes a real text-only local-model
chat in 118 ms without repair or fallback. Speech listening and shared-GPU
throughput on the reporter's hardware remain unmeasured.

## 2026-09-08 — alpha.44 release preparation

The user requested an update after the AI implementation review. PR #261 is
merged with all thirteen checks green. The alpha.44 release preparation records
the single-version reviewed-unsigned amendment, current download references and
concise changelog. It requires the new shared speech helper in the payload and
adds the Python 3.10/3.11 adapter suites to the tag's publication dependencies.
The x64 packaging format, Defender, manifest/checksum, exact-main provenance and
installer lifecycle gates remain in place. The release also adds a bounded local
managed-TTS update check, deduplicated notification, and explicit update/cancel
actions in Voice settings. Updates retain voice choices and use the staged
installer. Actual speech listening, GPU coexistence and full optional-module
download acceptance remain alpha limitations; fixture activation is tested.

Compared with the merged AI implementation, the stripped CGO-free app grows
35,328 bytes (19,183,104 → 19,218,432; 0.18%). Main JS gzip grows 877 bytes
(211,013 → 211,890); all raw embedded assets grow 8,153 bytes. No dependency is
added. An isolated cold-start observation is 583.4 ms, with three idle working
set samples at 34,283,520 bytes and private memory 57,245,696 bytes. This remains
within the prior host variation and does not close the existing cold-start/RSS
waivers. See [release review](tts-module-update-review-2026-09-08.md).

## 2026-09-08 — AI runtime correctness and streaming

The [AI runtime implementation](ai-runtime-improvements-2026-09-08.md) addresses
the audit's twelve findings and four optimization areas, preserving the pure-Go
core and shared motion path. GPU placement/KV tuning remains measurement-gated.

Same-toolchain stripped app: 19,116,032 → 19,183,104 bytes (+67,072; 0.35%).
Main JS gzip grows 2,395 bytes; total raw `dist` grows 9,004 bytes. No Go/browser
dependency is added. ASR multipart assembly allocation drops from about 33.6 MB
to 35.9 KB per 32 MiB request; the memory-flood system prompt falls from 401,604
to 7,604 bytes. These are bounded component measurements, not whole-app speedups.

Full Go/race/vet/lint, architecture/goleak, frontend typecheck/localization/502
tests/build, installer fixtures and lightweight Python adapter tests pass.
A current-source isolated simulator completes an unrepaired, text-only app chat
using a real local Ollama model. Speech model listening/full-install/shared-GPU
acceptance remains open. Startup observations still exceed 500 ms and Windows
working-set variation prevents an RSS improvement claim; existing waivers stay.
See [measurement conditions](perf-baseline.md#2026-09-08--ai-runtime-improvements).

## 2026-09-06 — alpha.43 release preparation

PR #259's encoded startup-arrival correction is merged with all nine PR checks
green. The user explicitly approved the single alpha.43 reviewed-unsigned
publication exception and an update/restart of the installed instance with
existing data retained. Release preparation changes only notes, current version
references and that version's allowlist entry; packaging and all release gates
remain unchanged. The fix's 512-byte binary increase and captured-state
validation are recorded below. Post-update physical confirmation remains open.

## 2026-09-06 — encoded startup arrival

The installed alpha.42 Cloud REST trace exposed verification against an
unencoded fractional seek target. Startup now compares with the endpoint the
owner can encode, retaining the 1% arrival bound and all stationary/Stop gates.
Captured-state regressions and full Go/race/vet/lint checks pass. The stripped
candidate is 19,116,032 B (+512); dependencies and browser assets are unchanged.
See the [diagnosis and physical-review limits](startup-arrival-review-2026-09-06.md).

## 2026-09-06 — alpha.42 release preparation

PRs #253–#257 are merged. Investigation of the subsequent main Go failure
found a real unsafe-startup cancellation race: Autopilot could make a second
decision before asynchronous teardown ran. Synchronous cancellation and closed
admission for canceled contexts now prevent that window. The original test and
a deterministic blocked-teardown regression each pass 100 repetitions normally
and under the race detector. See the [investigation](alpha42-release-validation-2026-09-06.md).

The stripped candidate is 19,115,520 B (+1,024 versus the toolbar build), with
no dependency or browser-bundle changes. The user explicitly approved only
alpha.42 under the existing reviewed-unsigned Windows policy; all scan,
installer, provenance and CI gates remain required before publication.

## 2026-09-06 — funscript filter quality

Toolbar follow-up: the funscript header uses two 30 px icon buttons at its right
edge, with a gear for sync/filter settings. Compared with `2977a2c9`, main JS
adds 809 raw / 230 gzip bytes and CSS adds 274 raw / 37 gzip bytes; the stripped
binary is 19,114,496 B (+1,024). No dependency changes. Frontend typecheck,
497 tests, localization and production build pass; the simulator browser
confirms timeline collapse/expand and gear-panel behavior, with a real LLM
readiness generation passing at `http://127.0.0.1:49951`.

Video filters now use conservative chatter selection, continuous local shared-
engine rounding and backend measurements/readback. Full Go/race/vet/lint,
pure-Go, architecture/goleak, frontend typecheck/build and 497 frontend tests
pass. The 216-case atlas and simulator filter/seek/Stop review pass, with local
rounding limits and physical acceptance explicitly retained. See the
[review](funscript-filter-review-2026-09-06.md).

Stripped binary is 19,113,472 B (−9,728); main JS adds 2,089 raw / 587 gzip
bytes plus 201–214 gzip bytes per lazy locale. Dense rounding now remains active
at the source limit, costing about 3.3 ms / 9.22 MB for 50k remaining actions.
Stopped working sets are 32.27/32.43 MiB parent/candidate; private commitments
remain near 56 MiB. Startup 593.9/582.2 ms retains the 500 ms risk; the SQLite
RSS waiver and R25/M3 hardware acceptance remain open. See the
[budget measurements](perf-baseline.md#2026-09-06--funscript-filter-quality).

## 2026-09-06 — video playback and live seeking

Pending seek/Stop, controller-loss, heartbeat ordering, metadata and canceled-arm
regressions are fixed. Shared smoothing preserves the original point selection
while replacing quadratic rescanning with O(n log n) work; the 100,000-action
chatter fixture falls from 9.99 s to about 14 ms. Ordinary seeks cut allocated
bytes in half, and decoder readiness can resume directly on `seeked`. Full Go
test/race/vet/lint, pure-Go, import/goleak and frontend gates (492 tests) pass.
The isolated simulator browser and real local LLM readiness probe pass. See the
[review, benchmarks and remaining limits](video-playback-review-2026-09-06.md).

The stripped binary is 19,123,200 bytes (+15,872, 0.083%); browser JS adds 520
raw / 239 gzip bytes, without a dependency change. Stopped working sets were
33.01/32.71 MiB parent versus 24.35/25.00 MiB candidate, with overlapping private
commitments near 54–55 MiB. This does not close the SQLite RSS waiver. Startup
observations of 517–560 ms retain the 500 ms risk. Budgets and R25's remaining
real-device validation requirements are unchanged. See the
[measurement details](perf-baseline.md#2026-09-06--video-playback-and-live-seeking).

## 2026-09-06 — datastore and observation efficiency

Audit follow-ups 3–5 are implemented: cancellation-aware single-writer admission,
request-scoped conversation/prompt reads, separate motion subscriptions and
compact model status. A second review adds shutdown-before-registration and
inventory cancellation-classification regressions, plus browser-title cleanup
after navigation. Full Go test/race/vet/lint,
import/goleak gates, pure-Go build, 479 frontend tests/typecheck/build and installer
checks pass. The simulator and real local LLM chat pass; see
[the implementation review](data-observation-review-2026-09-06.md).

The 128-file model fixture reduces selected status from 2.46–4.87 ms to
41.5–41.9 microseconds; the two 500-row React fixtures avoid all 80 motion-only
rerenders while live observers retain the stream. These are scoped performance
results, not a whole-app throughput or frame-rate claim. The stripped binary
is 19,107,328 bytes (+9,728); browser JS adds 300 raw / 87 gzip bytes, with no
dependency change. Stopped working sets are 32.79/32.78 MiB parent versus
32.98/32.60 MiB candidate; private committed memory overlaps around 54–55 MiB.
The existing SQLite waiver remains. Startup observations are 517–569 ms across
both builds, so the 500 ms target remains at risk. See the
[measurement details](perf-baseline.md#2026-09-06--datastore-and-observation-efficiency).

## 2026-09-06 — chat and mode state boundaries

Conversation lifecycle now has a tested application boundary above persistence;
mode state has explicit owners and pure work selection. The mode manager file
falls from 1,297 to 766 lines, and HTTP chat from 1,375 to 1,272. Additional HTTP
orchestration remains maintainability debt. Full Go test/race/vet/lint, import
and goleak gates, pure-Go build, frontend checks (478 tests), and installer
checks pass. A current simulator and real local text-only LLM chat pass; see
[the implementation evidence](chat-mode-boundaries-2026-09-06.md).

Stripped size is 19,097,600 bytes (+17,408, 0.091%) against the same-toolchain
parent, within the 30 MB budget. No dependency or browser payload change.
Stopped-server working sets vary (parent 24.45–25.16 MiB; candidate
32.94–65.59 MiB); paired private-memory observations overlap at approximately
54–55 MiB. These fixtures do not close the existing SQLite RSS waiver or measure
the active workload. Startup samples, parent 519.6–554.1 ms / candidate
520.2–545.2 ms, exceed 500 ms and retain the existing startup risk. See the
[performance details](perf-baseline.md#2026-09-06--chat-and-mode-state-boundaries).

## 2026-09-06 — architecture and lifecycle audit

The [cross-domain audit](architecture-review-2026-09-06.md) fixes canceled mode
and LLM admission, stale browser refresh/SSE callbacks, and memory status
materialization. Mode-state initialization is separated from admission; broader
coordination debt remains explicitly tracked. No dependency or safety-gate
change is introduced.

With 200 maximum-length memory entries, aggregate status reads allocate 1,232
bytes instead of about 475,990 bytes and take 33–34 microseconds instead of
467–505 microseconds. The same-toolchain stripped binary grows 3,584 bytes
(19,076,608 to 19,080,192). Main JS grows 241 raw / 102 gzip bytes. Comparable
stopped-simulator RSS is 64.30 / 64.82 MiB; startup observations are 596.2 /
555.5 ms. The SQLite RSS waiver remains and these startup samples exceed the
500 ms target. See the [measurement details](perf-baseline.md#2026-09-06--architecture-and-lifecycle-audit).

Go test/race/vet/lint, import/goleak checks, pure-Go build, frontend checks
(478 tests), and Windows installer checks pass locally. The isolated simulator
also passes real local LLM generation and text-only app chat without repair,
fallback, or motion. Hardware acceptance and the architectural follow-ups
remain open.

## 2026-09-06 — continuous request validation

The action/state grammar replaces Creative v2 and Layered keyword gates while
preserving the single engine and Stop path. Repeated core request checks pass
74/74 on Gemma 12B, 72/74 on E4B Heretic and 51/74 on Granite; structural and
semantic failures are reported separately. See the [review](continuous-request-review-2026-09-06.md).

Same-toolchain release size changes from 19,076,096 to 19,076,608 bytes (+512).
No dependency or frontend payload changes; the bundle rebuild is identical.
The isolated cold HTTP observations were 521/539 ms. Comparable stopped
simulator RSS was 66.00/66.37 MiB; the existing SQLite memory waiver remains.
These measurements do not redefine the idle budget. Details are in
[the performance baseline](perf-baseline.md#2026-09-06--continuous-chat-intent-grammar).
Full Go test/race/vet/lint and frontend checks pass. All evaluated model outputs
and failed experiments are retained for shared-engine visual review.

## Purpose

The rewrite has three stated goals — maintainability, lower core memory, and
shippable binary releases — plus a safety gate and a real-device milestone.
`docs/goals-and-guardrails.md` defines the targets; this scorecard tracks
whether the project is actually meeting them, in one place, with evidence.
Evidence lives in `docs/perf-baseline.md`, `docs/risk-register.md`, and the
Functional Parity Baseline in `docs/ui-design.md`; this file only summarizes
and links.

Update rule: every phase-completion PR updates the affected rows and appends a
dated History entry. A budget miss is recorded here in the same PR that
misses it — never silently relaxed (see `docs/goals-and-guardrails.md`).
The Phase 17 parity review audits this file row by row.

Scoring key:

- **Met** — target satisfied with recorded evidence.
- **At Risk** — trending toward a miss or sitting at the boundary.
- **Violated** — currently out of budget; needs a fix or a recorded waiver.
- **Unmeasured** — required evidence not yet captured.
- **Pending** — owned by a future phase; not yet expected.

## Snapshot — 2026-08-28, account access GUI, profiles, and control context

### Goal 1: Maintainability

| Item | Target | Status | Evidence / Notes |
| --- | --- | --- | --- |
| CI gates | gofmt, vet, golangci-lint (staticcheck, funlen, gocyclo, depguard), test, race, `CGO_ENABLED=0` build on every PR | **Met** | `.github/workflows/test.yml`; `.golangci.yml` (funlen 100/60, gocyclo 20). Windows PowerShell 5.1 additionally gates installer syntax, localized catalog parity, state hygiene, plans, launcher quoting, and updater Git safety. Frontend tests gate catalog/placeholder/encoding parity, typed and static rendered strings, literal toasts/confirms, and adjacent-fragment hazards. |
| Import boundaries | chat/llm/media/modes/persona never touch transport; persona never owns motion; nothing depends on httpapi; no CGo | **Met** | depguard rules + `internal/architecture` boundary tests |
| Size norms — Go core | no core file over ~600-800 lines | **At Risk** | Current advisory findings include `internal/config/settings.go` 1,434 lines, `internal/config/settings_test.go` 1,476, `internal/httpapi/chat.go` 1,395, `internal/httpapi/voice.go` 1,377, `internal/chat/service.go` 1,260, `internal/modes/manager.go` 1,036, `internal/motion/content.go` 1,087, `internal/motion/engine.go` 1,009, `internal/motion/dynamic.go` 849, `internal/transport/intiface.go` 1,209, and `internal/transport/intiface_test.go` 1,377. Dynamic HTTP compilation was extracted into focused `dynamic_motion.go`, and correction/coverage policy remains in `dynamic_intent.go`; every enforced path remains below the 1,500-line emergency ceiling. |
| Size norms — web | same norms for `web/` | **At Risk** | Current advisory findings include `web/src/api/types.ts` 1,358 lines, `web/src/App.test.tsx` 1,499, `web/src/components/SyncedVideoPlayer.tsx` 1,144, `web/src/styles/components.css` 1,463, `web/src/styles/shell.css` 1,089, and retired reference-only `web/legacy/app.css` 846. Setup and update UI use the canonical app and lazy locale chunks; `web/dist` remains the single shipped build. `App.test.tsx` is at the 1,500-line emergency boundary and must be split before more broad shell coverage lands there. |
| Size norms — installer scripts | focused modules; review exceptions | **At Risk** | `scripts/installer/InstallerSupport.psm1` is 2,374 physical lines and remains outside the Go/web architecture size test as a manually reviewed guideline exception. Optional Python/PyTorch speech setup lives in dedicated install/update scripts; the shared module owns bootstrap/state/process helpers used by source and GUI provisioning. |
| Size-norm enforcement | norms surface as findings, not manual review | **Met** | `internal/architecture.TestSourceFileLineBudgets` reports advisory findings above 800 lines and enforces the 1,500-line emergency ceiling for `cmd`, `internal`, and `web`; PowerShell remains manually reviewed. |
| God-object avoidance | no single struct owning unrelated state | **Met** | Packages match the target architecture; pattern persistence/import/feedback live in `internal/patterns`, the explicit video catalog lives in `internal/media`, and the engine remains the sole owner of motion playback. |
| Phase discipline | scoped PRs, tests, docs per phase | **Met** | The Phase 20 account GUI builds on the separately published HTTPS/account foundation: setup owns the initial administrator choice, the backend remains authoritative for login/session/account/control identity, and remote grants plus concurrent multi-session control remain explicit follow-up work. |

### Goal 2: Core Memory

All numbers exclude Ollama/llama.cpp/CUDA/TTS/ASR per the measurement rules.
Full rows in `docs/perf-baseline.md`.

| Item | Target | Status | Evidence |
| --- | --- | --- | --- |
| Python baseline | measured before claims | **Met** | StrokeGPT-ReVibed core idle 524.75-524.81 MB (2026-07-01, commit `6c56985`) |
| Go core idle RSS | < 40 MB | **Violated (waived)** | The exact account-GUI stripped build held 21.58 MiB working set / 54.16 MiB private bytes across three fresh-data samples after `/healthz`. The rendered review process held 25.61 MiB working set / 55.54 MiB private across five samples after serving the UI plus settings and LLM-status traffic. One earlier Argon2id account bootstrap settled at 40.22 MiB / 72.83 MiB; concurrent password work remains serialized to one 19 MiB area. Windows residency remains too variable to close the SQLite waiver, but current private samples stay below the ~80 MiB active budget. |
| Go core active RSS | < 80 MB | **Unmeasured** | Model-manager reads settle at 53.40 MiB, but that is not the required active-motion + transport + SSE + chat scenario. Earlier real-device samples (16.75-16.76 MB Cloud REST; 17.52-17.53 MB Browser Bluetooth) predate SQLite and remain historical baselines only. |
| Sustained soak | 1 h RSS within +20% of active baseline | **Unmeasured** | The 2026-07-02 run measured 18.41-20.16 MB over 56 warmed samples (+9.53%), but it predates SQLite. Re-run the full scenario on the current build. |

Risk R11 (goals unmeasured) is substantially closed for memory, with the Phase
11B SQLite idle-RSS waiver now explicit.

### Goal 3: Binary Releases

| Item | Target | Status | Evidence / Notes |
| --- | --- | --- | --- |
| Pure-Go core | `CGO_ENABLED=0` build always works | **Met** | CI gate; depguard denies `C` |
| Binary size | < 30 MB | **Met** | Current local Go 1.26.4 account-GUI candidate: 25,180,672 bytes plain and 18,167,296 bytes release-style stripped with `CGO_ENABLED=0` and `-trimpath` (+5,120 each for the shared eight-character policy, feedback, and protected-setup session closeout; +971,264 / +718,848 from alpha.37). The increase covers accounts, profiles, control context, pure-Go `x/crypto/argon2`, and the shared password/session contract; the core remains 11,832,704 bytes below the 30,000,000-byte stripped budget. Tag CI uses the `go.mod` 1.25 toolchain and remains authoritative for published artifacts. |
| Cold start to serving UI | < 500 ms | **Met** | Five fresh isolated-data launches of the exact account-GUI stripped binary listened in 73.6-123.8 ms and completed `/healthz` in 77.8-124.9 ms total, including process spawn and loopback request. An immediately preceding first launch after rebuild was a 600.0 ms host outlier; the following four were 84.9-131.5 ms, so controlled release telemetry still owns the uncached boundary. Managed preload was asynchronous; these fixtures had no installed model, account hash operation, or voice worker. |
| Release pipeline | setup exe, portable zip, versioning, release workflow | **Met** | `v0.1.0-alpha.43` uses `ReviewedUnsignedPublic`: the tag workflow Defender-scans the exact public directory, verifies setup/ZIP manifests and two-entry checksums, exercises custom and Program Files lifecycle, and publishes three explicit assets. The policy is limited to alpha.8 through alpha.11 and alpha.13 through alpha.43 with Microsoft case `15c1e36d-fb35-4c5d-85de-83707169818a`; withdrawn alpha.12 remains rejected. Pull requests remain short-lived `UnsignedCI`, and `SignedPublic` remains the long-term publisher-identity gate. |

### Safety Gate: Motion Goroutine Lifecycle

| Item | Status | Evidence |
| --- | --- | --- |
| goleak in motion and transport `TestMain` | **Met** | `internal/motion/goleak_test.go`, `internal/transport/goleak_test.go` |
| Stop-teardown coverage | **At Risk** | Active, paused, idle-engine, no-engine, concurrency, owner-switch, and server shutdown attempts are covered. Intiface hardware confirmed distinct active/repeated-idle commands and close-time Stop. Backend-loss delivery for browser-owned Bluetooth remains inherently unavailable and current Cloud/Browser retry evidence is still open. |
| Race tests in CI | **Met** | `go test -race` gate (CI runs it with CGO on Ubuntu) |

### Real-Device Milestone (Motion Core)

| Item | Status | Evidence / Notes |
| --- | --- | --- |
| Engine retarget checklist on hardware | **Met** | Phase 7 via `cmd/retarget-validate` |
| Full app path — Cloud REST | **Met** | A 2026-07-12 isolated Phase 14B app build at 20% passed the connection check, preflight Stop, Start, Pause/Resume, live reverse refresh, active Stop, and repeated-idle Stop. Its 19 transport results all succeeded without starvation. The latest installed-session trace added 439 points/85 legs, ordinary 330–341 ms append acknowledgements, one network error, and a successful 330 ms user Stop; it exposed a long 31–35% Creative span plateau and abrupt endpoint shape. That trace predates alpha.27's correction, so matched post-change feel remains open (`docs/motion-calibration.md`). |
| Full app path — Browser Bluetooth | **At Risk** | The 2026-07-02 visible Edge Web Bluetooth run moved and stopped the real device, but it predates the reverse-direction fix and was a short session. Revalidate reverse, unconditional Stop, and endurance on hardware. |
| Full app path — Intiface | **At Risk** | The 2026-07-12 Handy workflow passed safety and lifecycle checks, but it predates the deadline-driven asynchronous-ACK pacer and measured queue admission rather than wire timing. Repeat the matched run with `motion_trace.v3` and record subjective feel (`docs/intiface.md`). |
| Full app path — Coyote 3.0 | **At Risk** | Simulated end to end: DG-LAB's example packets, the worker as a real process in `-simulate`, the owner, the Handy + Coyote fan-out and the HTTP routes. Physical acceptance on a Coyote 3.0 is open: pairing and remembered reconnection, ceilings against the device's switches, Stop to silence and to zero, silence on link loss and the feel of each profile (`docs/estim.md`). |
| Controller ownership + owner-switch semantics | **Met** | Phase 9B controller lease, read-only clients, stop-first owner switch, motion SSE, and explicit stop-first takeover with a globally locked handoff (`docs/controller-dispatch-semantics.md`) |

### Functional Parity (UI/UX vs StrokeGPT-ReVibed)

Tracked row by row in `docs/ui-design.md`, "Functional Parity Baseline".
Summary: original regression rows 1-9 are closed. Phase 14 also restores the
reference app's functional pattern browser, finite program/funscript player,
freehand authoring, and visible/reversible training feedback while keeping one
backend-authoritative preview and motion path. Interactive LLM motion now also
reads authoritative current state, preserves steady/pacing-only continuity,
supports named area focus, and bounds explicit pattern variation.
The user-facing Creative mode adds bounded model-authored center/span or named-
anchor geometry without a second motion path and is now the default; Pattern
Library and Off remain explicit persisted alternatives. Supported-provider and
capped real-device A/B acceptance remains open. Its
outer geometry can now carry an independent model-selected floor/profile, so
stroke length changes across a long deterministic phrase while center/rhythm
variation and pace remain separate. Wander/contrast now explore that envelope
within short perceptual windows. Creative true reversals use monotone C2
quintic easing instead of a C1 acceleration corner, and compact 2–4-section
phrases add long-horizon route, stroke-length, and timing diversity without a
second motion path. The whole-percent Creative fitter preserves time-at-
position as well as position-at-time so device quantization cannot silently
linearize a short eased stroke. Generated transition and append frames now also
remove replaceable repeated wire positions without dropping transition
boundaries or buffer coverage.
The installed managed 12B Gemma model passed 25/25 broader first-response
Creative decisions and 9/9 repetitions of the reproduced position-correction
sequence without an engine or transport. The alpha.29 phrase-age matrix kept
3/3 short-age holds, changed 3/3 long-age/six-hold cases, and completed a
12-decision run with one hold, 11 semantic changes, 11 range envelopes, four
horizons, and no repair/fallback. Alpha.30 then passed three repeated exact-
Autopilot five-decision sessions: 15/15 responses used three sections and every
mapped trajectory compiled with least-varied 12-second stroke CV/range of at
least 9.5%/15.9 points. A max-rate, 180-second phrase-age probe still obeyed an
explicit hold. The retained 42–72 Creative fixture now raises compiled mean
travel from 103.8 to 167.5%/s while its peak follows the selected calibration,
instead of alpha.29's flat 109.8%/s at every setting. The active catalog contains 81 built-ins: 25
non-experimental and 56 experimental, after retiring the six canonical entries
disabled in the installed alpha.28 profile. The shared 1–100 loop-speed scale is calibrated through the selected Original /
Handy 2 Standard / Handy 2 Pro published travel and normal speed envelope, with
a separate exact-curve runtime envelope.
Opted-in chat voice now also receives bounded persona/anatomy context, strict
per-session model mood, and three canonical recent assistant lines while
utility remains byte-identical and all motion gates remain unchanged.
Direct embodied chat wording grants bounded current-turn permission, but the
model now owns the action/no-action choice; deterministic code no longer
synthesizes an omitted start.

## Watch List

Ranked by threat to the stated goals:

1. **Emergency Stop delivery gaps.** Active, paused, repeated-idle, and
   no-engine paths attempt the selected owner and report failed delivery while
   preserving local teardown. An already-connected Browser Bluetooth owner now
   also invalidates fetched work and writes Stop directly during backend loss;
   current Cloud/Browser retry and teardown hardware evidence remains open.
2. **Cold start at the boundary.** The current five-launch fresh schema-v19
   sample is below budget with asynchronous managed-model preload. Host caching
   was not separated, so Phase 16 still owns controlled release telemetry.
3. **Browser Bluetooth endurance.** The full short UI/chat path now passes, but
   Web Bluetooth still depends on an active Edge tab, user-driven pairing, and
   browser GATT stability. Do not treat the short run as a one-hour BLE soak.
4. **Feature growth vs binary/memory/browser budgets.** The complete embedded
   browser payload is 1,777,902 raw / 824,834 level-9 gzip bytes. The password
   policy, shared confirmation feedback, and explicit protected-setup sign-in
   follow-up add 3,045 raw / 951 gzip bytes. The account
   GUI adds 74,766 raw / 19,280 gzip bytes over alpha.37 and the Phase 20
   backend-only foundation. Backend account/session code plus pure-Go Argon2id
   and the profile/control-context follow-up increase the release-style core by
   713,216 bytes from alpha.37; one
   password operation leaves a measured 19.44 MiB working-set / 19.13 MiB
   private-byte increase in the sampled process, while a single admission slot
   prevents concurrent requests from multiplying that work area. Lazy locale
   loading keeps the account-GUI English startup path at 855,507 raw / 224,270
   gzip bytes (+1,239 / +445 for this follow-up), while all HTML/CSS/JS is
   1,333,666 raw / 387,437 gzip bytes. Alpha.37's localized,
   persona-addressed composer adds 140 raw / 87 gzip bytes overall and 170 raw
   / 81 gzip bytes to the English startup path against alpha.36, with no new
   dependency, asset, or browser-owned persona state. Alpha.36's requested/
   effective pace readout, stopped-trace export, and compact Stop treatment add
   3,881 raw / 1,420 gzip bytes overall against alpha.35; the startup path adds
   1,954 raw / 606 gzip bytes. Alpha.30's reconciled
   countdown adds 875 raw / 280 gzip bytes to each code-bearing measure; the
   compiled-motion changes are backend-only. Creative C2 phrases,
   section-aware status, and the eight-level Motion change rate control add 71
   raw bytes and 227 gzip bytes to the checked-in alpha.27 bundle;
   the English startup path is 146 raw bytes smaller and 142 gzip bytes larger.
   Creative envelope status
   adds 933 raw / 417 gzip bytes overall and 452 raw / 149 gzip bytes to the
   English startup path against alpha.25. Motion calibration,
   the merged Handy model control, and aligned visible set-point controls add
   6,502 raw / 1,427 gzip bytes overall and 6,307 raw / 1,342 gzip bytes to
   startup against checked-in `main`. Selectable Dynamic motion,
   mode-specific status, and the Chat control-sidebar list add 3,718 raw / 1,199
   gzip bytes overall and 2,696 raw / 780 gzip bytes to the English startup
   path against branch base `0d0a8348`; the artwork is unchanged. The localized Ollama
   compatibility state and stable repair-draft presentation add 448 raw / 212
   gzip bytes overall and 245 raw / 121 gzip bytes to the English startup path.
   The updater's
   channel-neutral status wording adds 86 raw bytes and removes 2 gzip bytes
   overall; the English startup path adds 24 raw and removes 2 gzip bytes. The managed llama.cpp
   loading-state UI adds 465 raw / 75 gzip bytes to each measure. The Phase 16
   setup and update UI add 84,371 raw / 25,014 gzip bytes overall and 43,171 raw
   / 10,356 gzip bytes to the English startup path against the preceding
   snapshot. LLM loading controls,
   phase diagnostics, speech policy, and duplicate-process recovery add 21,116
   raw / 6,163 gzip bytes overall and 9,696 raw / 2,180 gzip bytes to startup
   against the checked-in predecessor. The local-TTS transition
   removes 14,798 raw / 5,341 gzip bytes overall and 4,402 raw / 1,764 gzip bytes
   from startup relative to its checked-in predecessor. Independent Autopilot clocks,
   preferences, localization, and playback acknowledgement add 12,158 raw /
   3,315 gzip bytes against their preceding checked-in bundle; browser-session
   notification persistence adds another 1,424 raw / 481 gzip bytes. The
   synchronized-video transport, embedded auto-hide overlay, vertical volume
   control, and explicit seek lifecycle add 18,411 raw / 4,693 gzip bytes total
   (14,247 / 3,434 on the
   English startup path) against
   their checked-in predecessor; the bitmap is unchanged. These remain within
   budget, but future locales, personas, and bitmap additions must keep startup
   and total payload growth explicit.
5. **GPU voice/LLM coexistence.** Faster Qwen3-TTS and Chatterbox are isolated
   optional servers, but each can still compete with a managed LLM for VRAM.
   Chat can now interrupt queued/active speech, and Faster Qwen stops an
   abandoned stream after the current generator yield. Live simultaneous-LLM
   cancellation acceptance remains R17 evidence; Chatterbox CPU is the
   documented fallback.

## History

- **2026-09-05 — Autopilot mode-switch crash:** active-score formatting now
  follows the retained score's schema while the selected grammar changes.
  Regression, full Go/race, vet and lint checks pass. No motion or frontend
  implementation changes and no new dependencies. The local Go 1.26.4
  CGO-free stripped binary remains 19,076,096 bytes; the plain build is
  26,264,576 bytes. Existing launch/memory measurements and their limitations
  remain applicable; this does not close the idle waiver or active/soak gaps.
  See the [incident review](autopilot-mode-switch-crash-2026-09-05.md).

- **2026-09-05 — Creative v2 roaming focus:** removes the default tip bias and
  adds independent, bounded location drift through the shared compiler. No
  new runtime or frontend dependencies. The local `CGO_ENABLED=0 -trimpath`
  build is 26,265,088 bytes; release-style `-s -w` is 19,076,096 (+4,608 from
  the continuous-flow refactor). Initial JS is 750.86 / 207.64 kB gzip and
  lazy Labs JS 51.96 / 14.58. Three fresh-data launches reached the listener
  in 133.3–176.3 ms and health in 138.4–205.9 ms. One-second launch snapshots
  were 21.99–65.68 MiB working set / 54.32–55.31 MiB private, excluding browser
  and model workers. Variable Windows residency does not close the idle
  waiver; active hardware and soak budgets remain unmeasured. See the
  [roaming review](creative-v2-roaming-review-2026-09-05.md).

- **2026-09-05 — Creative v2 continuous flow:** replaces local/full groups with
  correlated reach and timing, integrates rebound recovery, and fits shared
  reversal acceleration. Gesture retargets keep nearby stroke context. No new
  dependencies or motion path. Local `CGO_ENABLED=0 -trimpath` binary is
  26,259,456 bytes; stripped `-s -w` is 19,071,488 (+10,752 from the llama.cpp
  integration build). Initial JS is 750.83 / 207.64 kB gzip; lazy Labs JS is
  51.95 / 14.58. Three fresh-data stripped launches reached the listener in
  136.4–167.9 ms and health in 138.3–208.3 ms. One-second launch snapshots were
  22.09–65.20 MiB working set / 54.07–54.98 MiB private, excluding model and
  browser. Windows residency varies; these do not close the idle waiver or
  measure active hardware/soak budgets. Only help text/localizations changed in
  the UI. Detailed engine,
  model and visual evidence: [flow review](creative-v2-flow-review-2026-09-05.md).

- **2026-09-05 — llama.cpp session and Autopilot integration:** fixes continuous
  response/history formats, retains bounded longer context, enables autonomous
  score authoring and supplies active semantic speech facts. No new Go or UI
  dependencies. Current local stripped `-trimpath -s -w` binary is 19,060,736
  bytes (+27,648 against the Creative v2 baseline); unstripped `-trimpath` binary
  is 26,246,144. The canonical UI remains 750.72 / 207.61 kB gzip with lazy Labs
  51.89 / 14.54. Three isolated native-probe launches reached the listener in
  126.8–138.6 ms and health in 148.7–163.8 ms. Launch snapshots were 29.70–32.06
  MiB working set / 54.85–54.91 MiB private, excluding the model and browser.
  Initial PowerShell HTTP attempts included failed-connect retry delays of
  roughly half a second; the native probe separates that from listener startup.
  These measurements do not close the existing idle waiver, active hardware
  or soak budgets. See [the review](llama-autopilot-review-2026-09-05.md).

- **2026-09-05 — Creative v2 native strokes:** adds an independent semantic
  travel vocabulary through the shared engine, paired atomic model edits,
  production/Lab Autopilot and original Creative realization refreshes. No new
  runtime/frontend dependencies. Final ordinary `CGO_ENABLED=0` binary:
  26,241,024 bytes (+110,080 from the Layered build); stripped `-trimpath -s -w`:
  19,033,088 (+93,184). Initial JS is 750.72 / 207.61 kB gzip (+1.57 / +0.33);
  lazy Labs JS is 51.89 / 14.54 (+1.03 / +0.34). CSS remains 137.02 / 25.03
  and 12.08 / 2.86. Three fresh-data launches of the final stripped binary:
  listener 132.6–183.0 ms, health 134.7–212.5 ms, working set 21.91–22.46 MiB,
  private memory 53.87–55.39 MiB. These are Windows launch snapshots excluding
  browser/model memory; they do not close the idle-memory waiver or measure an
  active hardware session/soak. The development atlas, Python tooling, live
  reports and traces are ignored and unembedded. See the
  [Creative v2 review](creative-v2-motion-review-2026-09-05.md).

- **2026-09-05 — Persistent Layered motion:** adds a production mode, the same
  Lab contract, cloned Flow targets, explicit geometry/delta edits and fresh
  runtime variation. No new runtime/frontend dependencies. The final ordinary
  `CGO_ENABLED=0` binary is 26,130,944 bytes (+155,648); stripped
  `-trimpath -s -w` is 18,939,904 (+129,536). Initial JS is 749.15 / 207.28 kB
  gzip (+1.46 / +0.36); lazy Labs JS is 50.86 / 14.20 (+0.57 / +0.22).
  Initial CSS is 137.02 / 25.03 (+0.29 / +0.03); Labs CSS stays 12.08 / 2.86.
  Three fresh-data launches of this final stripped build: listener
  126.7–171.1 ms, health 128.6–186.0 ms, working set 21.82–22.43 MiB and private
  memory 54.02–55.11 MiB. These Windows launch snapshots exclude model memory
  and do not close the idle-memory waiver, active-hardware or soak measurements.
  Generated atlas/report files remain ignored and unembedded. See the
  [Layered review](layered-motion-review-2026-09-05.md) for live model results,
  the rejected Gemma-regressing prompt and the effective-pace limitations.

- **2026-09-05 — Conversation Lab and catalog retirement:** title-bar test
  modes, shared-engine live sessions, backend Autopilot scheduling, and a Help
  tab; 17 continuous recipes and an idempotent migration disabling 81 legacy
  built-ins. No new runtime/frontend dependencies. The ordinary `CGO_ENABLED=0`
  binary is 25,975,296 bytes (+95,232); release-style `-trimpath -s -w` is
  18,810,368 bytes (+81,408). Initial JS is 747.69 / 206.92 kB gzip
  (+4.00 / +0.79); lazy Labs JS is 50.29 / 13.98 kB (+3.58 / +1.22).
  Initial CSS remains 136.73 / 25.00 kB; Labs CSS is 12.08 / 2.86 kB
  (+1.72 / +0.33). Three fresh-data launches of the final stripped binary:
  listener 121.8–179.0 ms, health 126.9–210.4 ms, working set 21.92–22.40 MiB,
  private memory 54.25–55.05 MiB. These are Windows launch snapshots, excluding
  model memory; they do not close the idle-memory waiver, active-motion or
  soak measurements. Atlas/report outputs remain ignored and unembedded.
  Current model context uses refreshed numeric limits instead of hardware
  names. All failures and physical-review limits are recorded in the
  [conversation review](lab-conversation-review-2026-09-05.md).

- **2026-09-04 — Additional motion experiments:** optional correlated drift,
  symmetric turn softness, cadence hold and relative/layer LLM edits, with a
  five-round guided comparison. No new runtime/frontend dependencies. Ordinary
  CGO-disabled binary: 25,880,064 bytes plain (+65,536); trimpath stripped:
  18,728,960 bytes (+56,320). Initial JS: 743.69 kB / 206.13 kB gzip
  (+2.58 / +0.60 kB, primarily English copy). Lazy Labs JS: 46.71 kB /
  12.76 kB gzip (+1.89 / +0.51 kB). Initial CSS remains 136.73 / 25.00 kB;
  Labs CSS remains 10.36 / 2.53 kB. Three fresh-data stripped launches:
  listener 85.4–119.9 ms, health 88.9–158.1 ms, working set 21.36–22.55 MiB,
  private memory 53.62–54.89 MiB. Host launch snapshots, not steady-state or
  physical-playback measurements. Model memory is external. Review-only
  matplotlib/atlas artifacts are ignored and not embedded. Evidence uses
  `.scratch/motion-ideas-`; detailed model failures, numeric bounds and visual
  findings are in [the experiment review](motion-ideas-review-2026-09-04.md).

- **2026-09-04 — Guided Lab tests:** one round at a time with saved progress,
  ratings, comments, skips and a completion summary. Presets capture motion
  method comparisons or LLM before/after results; authored sequences use the
  same validated API. Frozen previews and feedback use the existing SQLite
  store, bounded to 20 sequences / 12 steps each / 16 MiB total. No new
  dependencies or motion loop. Initial JS is 741.11 kB / 205.53 kB gzip
  (+5.37 kB raw, mainly localized copy); initial CSS stays 136.73 kB / 25.00 kB
  gzip. The optional Labs chunk is 44.82 kB JS / 12.25 kB gzip and 10.36 kB
  CSS / 2.53 kB gzip (+12.16 / +2.06 kB raw). Pure-Go Windows binary is
  25,814,528 bytes plain / 18,672,640 stripped, increases of 104,448 / 68,608
  bytes; the stripped binary remains below 30 MB. Three fresh-data stripped
  launches on a warm host listened in 90.5–125.4 ms and completed health checks
  in 91.9–163.8 ms using bounded asynchronous TCP probes. Post-health working
  set was 21.90–22.25 MiB, private memory 54.39–54.97 MiB. This does not close
  the existing SQLite memory waiver or establish hardware/soak performance.
  Full Go tests and race suite passed, with the changed packages checked again
  after final refinements; vet, lint, frontend type/localization checks and
  468 frontend tests passed. Live UI review covered all three generator
  previews, saved comments, a retained skip, completion, and a live LLM
  before/after comparison (596 ms, one call, only `anchor_percent` changed).
  Its captured run and partial progress survived a real app restart unchanged.
  Final provider readiness and text-only production chat passed (375 ms, one
  call, no repair/fallback/motion). No hardware audition was issued. Evidence
  is retained under `.scratch/guided-tests-`; see the
  [workspace guide](labs-workspace.md).

- **2026-09-04 — Optional Labs in every release:** replaces the earlier
  build-time exclusion with a saved, default-off setting in General Settings
  (ADR 0021). One canonical release UI includes the workspace as an on-demand
  chunk; no new dependencies. Initial JS is 735.74 kB / 204.33 kB gzip,
  about 15.95 kB raw above the preceding public build. Initial CSS remains
  136.73 kB / 25.00 kB gzip. Opening Labs adds 32.66 kB JS / 9.30 kB gzip and
  8.30 kB CSS / 2.17 kB gzip. Pure-Go Windows binary is 25,710,080 bytes plain
  and 18,604,032 stripped, increases of 307,200 / 268,288 bytes respectively;
  the stripped binary remains below 30 MB. Three fresh-data launches of the
  stripped build on a warm host listened in 89.2–107.4 ms and completed
  `/healthz` in 90.6–109.3 ms, measured with bounded asynchronous TCP probes.
  Post-health idle samples were 21.14–24.25 MiB working set and 53.77–57.00 MiB
  private memory. This does not close the existing SQLite memory waiver or
  establish active-hardware/soak performance. An earlier synchronous TCP
  measurement included Windows connection-refusal wait time; it is retained
  separately and is not the reported cold-start result. Full Go tests, race,
  vet and lint passed; frontend type/localization checks and 459 tests passed.
  The ordinary review build persisted the UI toggle through a real restart,
  passed provider readiness, and completed production text-only chat (343 ms,
  one call, no repair/fallback/motion) and LLM Lab chat (3,195 ms, one call,
  valid, no score changes). No hardware audition was issued. Ignored evidence
  uses `.scratch/labs-release-` and `.scratch/labs-setting-`; see the
  [workspace guide](labs-workspace.md) for behavior and verification.

- **2026-09-04 — Labs workspace refactor:** development-only sidebar page with
  chat, motion and observation tabs; no new dependencies. Release JS is
  719.79 kB / CSS 136.73 kB; the development JS is 765.61 kB / CSS 145.03 kB
  (212.10 / 26.60 kB gzip). Compared with the preceding continuous-library
  review, release JS grows about 0.15 kB and CSS is unchanged; lab UI, styles,
  translations and endpoints remain excluded. Pure-Go public binary is
  25,402,880 bytes plain / 18,335,744 stripped; development binary is
  25,676,800 bytes. Public linker/byte inspection finds no observation API,
  storage key, handler, lab prompt or Labs route. The isolated review process
  after live chat, previews and two saved observations sampled 74.03 MiB
  working set / 57.42 MiB private; this is a review-workload sample, not a fresh
  idle baseline or active-hardware soak, and does not close the SQLite waiver.
  Observation storage uses the existing database, capped at 200 records and
  4 MiB with no automatic eviction. Full Go tests, race suites, vet and lint
  passed for both build modes; frontend localization/type checks and 455 tests
  passed. Final app-path text reply completed in 291 ms without repair or
  fallback; the LLM Lab request completed in 539 ms, one call, changing only
  the anchor. No hardware audition was issued. See [Labs workspace](labs-workspace.md).

- **2026-09-04 — Continuous library and visual review:** the public binary now
  includes ten continuous recipes and the shared compiler, while both labs and
  their callable handlers are excluded. Pure-Go Windows builds are 25,375,744
  bytes plain and 18,313,216 bytes stripped (Met: <30 MB); the development build
  is approximately 25.57 MB. Relative to the earlier continuous-labs candidate,
  the public plain/stripped increases are 83,456 / 66,048 bytes. Public initial
  JS is 719.64 kB (200.07 kB gzip), CSS 136.73 kB (25.00 kB gzip); development JS
  is approximately 742.9 kB and CSS 140.45 kB. The atlas and matplotlib/numpy are
  ignored, optional tooling with no app payload or runtime dependency.
  Five fresh-data stripped launches on a warm host listened in 91.4–131.7 ms
  and completed health in 93.6–145.5 ms (Met: <500 ms). An earlier HTTP-polling
  measurement gave 512.6–588.0 ms because failed connection retries delayed the
  probe; separate socket readiness distinguishes that harness delay. Fresh
  samples span 21.61–64.64 MiB working set / 53.87–54.33 MiB private. The rendered
  development review after previews and text chat measured 79.67 MiB working
  set / 59.08 MiB private. These variable Windows residency samples do not close
  the existing idle-memory waiver or establish active-device/soak acceptance.
  No device motion was issued; current Cloud readiness reports disconnected.
  Artifacts: `.scratch/library-final-performance.json`,
  `.scratch/library-final-cold-start-tcp.json`, build/test logs and the
  [library review](motion-library-review-2026-09-04.md).

- **2026-09-04 — Motion Lab:** no new runtime or frontend dependencies. Against
  the alpha.39 baseline, all shipped JS/CSS grew from 1,332,492 to 1,366,272 bytes
  (+33,780 raw; +11,112 gzip including four lazy locale bundles). The initial
  JS/CSS pair grew by 18,013 raw / 4,742 gzip bytes. The panel uses ordinary SVG
  and existing React. The stripped pure-Go Windows binary measures 18,295,296
  bytes (17.45 MiB), below the binary budget; the exact unstripped review app is
  25,348,608 bytes. One observed localhost launch took 556 ms including process
  creation and readiness polling; this is not a controlled cold-start pass and
  does not establish the <500 ms target. Initial review working set was
  24.59 MiB; after preview generation, UI traffic and a text-only LLM request it
  was 74.06 MiB working set / 57.00 MiB private. These are local simulator
  observations, not the required real-motion/transport/soak workload. Existing
  idle waiver and unmeasured active/soak statuses remain. Full Go/race checks
  and frontend tests pass; see the
  [review](motion-lab-review-2026-09-04.md) for separate live-model limitations.

  Simulator-disclosure follow-up: the persistent runtime readout, notices,
  start label and five locale updates add 2,377 raw / 626 gzip bytes to the
  shipped JS/CSS, now 1,368,649 raw / 398,038 gzip bytes. The initial JS/CSS
  pair adds 1,099 raw / 209 gzip bytes. CSS and dependencies are unchanged.
  The final pure-Go binary is 18,317,312 bytes stripped (17.47 MiB) and
  25,377,280 bytes unstripped. The review now uses the user's saved Cloud
  connection with simulation disabled and motion stopped; its 612 ms HSP
  readiness probe is not a physical-motion latency measurement.

- **2026-08-28** - Reduced the account password floor from 12 UTF-8 bytes to
  eight Unicode characters while retaining the 1024-byte hashing cap, Argon2id,
  generic login failures, throttling, and the recommendation for a longer unique
  passphrase. Setup, first-account bootstrap, own-password changes,
  administrator resets, and account creation now share live confirmation text,
  icon, input border, `aria-live`, and `aria-invalid` behavior. Match uses the
  existing accent; mismatch uses amber, so neither consumes running green or
  Emergency Stop red. Protected first-run completion now also revokes its
  temporary bootstrap session and presents the ordinary password screen; the
  backend derives this from saved setup state so a page reload cannot bypass it,
  while later reconfiguration preserves its ordinary login session. The complete
  UI is 1,777,902 raw / 824,834 gzip bytes (+3,045 / +951), and plain/stripped
  binaries are 25,180,672 / 18,167,296 bytes (+5,120 each), all within budget.

- **2026-08-28** - Completed the account access GUI on its own branch over the
  published Phase 20 foundation. The eight-step installer now asks whether to
  keep loopback access open or create the initial administrator and require
  sign-in; the native Inno layer never receives or persists a password, and
  the screen states explicitly that LAN access still needs a private bind and
  trusted HTTPS certificate. Startup, login, logout, expired-session recovery,
  self-service password/profile image management, and administrator account
  management render backend snapshots while Emergency Stop stays mounted and
  public. Account images reuse the bounded persona crop/resize path and fall
  back to a Unicode monogram. The top bar selects a per-session control context:
  **Self** is first and default, and only active directional links to enabled
  accounts are exposed; selection changes neither account role nor controller
  lease. Schema v19 stores profile revisions, directional link lifecycle, and
  the nullable session selection in preparation for later invitations,
  concurrent sessions, and remote-control grants. All Go tests, vet, lint,
  `CGO_ENABLED=0` builds, 422 frontend tests, typecheck, localization, production
  build, and the complete Windows installer suite pass. The Windows race build
  remains unavailable because this host has no `gcc`; Ubuntu CI is
  authoritative. Candidate binaries are 25,175,552 / 18,162,176 bytes. The UI
  is 1,774,857 raw / 823,883 gzip; five cold starts completed `/healthz` in
  77.8-124.9 ms. An isolated `-simulate-motion` review app rendered the Access
  step without visible errors and its configured Ollama model completed
  a real non-empty readiness generation; no hardware motion was issued.

- **2026-08-28** - Implemented Phase 20's backend-only authenticated LAN HTTPS
  foundation under ADR 0017. Loopback HTTP remains unchanged; a LAN listener
  now requires one exact private/link-local IP, a valid matching certificate
  and key, TLS 1.2+, and an enabled account, while wildcard, public, plaintext,
  expired, mismatched, and uninitialized configurations fail before serving.
  Schema v18 stores Argon2id account hashes and digests of opaque sessions in
  the one SQLite pool. Loopback-only bootstrap, JSON auth/account APIs,
  admin/operator roles, independent login throttles, a bounded hash slot,
  secure host-only cookies, exact browser origins, and password/disable
  revocation are covered without adding React state. Emergency Stop remains
  callable after authentication expires; controller ownership and every motion
  path are unchanged. The full Go suite, vet, pure-Go builds, frontend
  typecheck, 412 tests, localization audit, and production build pass. The
  Windows race gate could not compile because this host has no `gcc`; Linux CI
  remains authoritative. Candidate binaries are 25,047,040 / 18,025,984 bytes.
  Five cold starts completed `/healthz` in 99.9-132.5 ms. Pre-auth idle held
  21.21 MiB working set / 54.08 MiB private; after one Argon2id bootstrap it
  settled at 40.22 / 72.83 MiB. Account GUI, certificate automation, formal
  security review, and real mobile acceptance remain R18/R29.

- **2026-08-27** - Prepared alpha.37 so the Chat composer addresses the
  effective persona selected for the active conversation instead of always
  saying MagicHandy. Session summaries now project the authoritative persona
  name from the backend, follow renames, and fall back to the Settings-backed
  default when an ID is empty or deleted. Switching personas refreshes that
  summary immediately, and all five locales interpolate the resolved name.
  The isolated exact-source app showed `Message MagicHandy…` and `Message
  Hei…` after reciprocal UI selections with no browser errors. Its configured
  8B Granite Ollama model also completed a one-call, unrepaired, text-only Hei
  chat response with no semantic fallback or motion while `-simulate-motion`
  kept the engine idle. Candidate binaries are 24,209,408 / 17,448,448 bytes;
  the complete UI is 1,700,091 raw / 804,603 gzip bytes.

- **2026-08-23** - Prepared alpha.36 around felt Creative pace rather than a
  misleading curve ceiling. Each requested percentage now targets calibrated
  mean travel, per-interval timing retains authored rhythm, and the published
  effective pace names device velocity, acceleration, jerk, reversal-spacing,
  or curve-geometry saturation. Geometry-stable C2 reversals retain rounded
  short strokes while long legs gain a cruise-like body. The last stopped run
  is persisted as a bounded redacted trace, and the UI can export it after a
  restart. Autopilot now rejects and repairs continuity before any first target
  exists while preserving holds during an active phrase or engine recovery.
  An explicit `-simulate-motion` process flag routes the full shared engine to
  `fake_handy` for credential-free review. The exact review app used the 8B
  Granite Ollama model, crossed multiple Creative segment boundaries, reported
  `fake_handy` for every engine command, and retained zero Cloud commands with
  no saved device key. Candidate binaries are 24,205,824 / 17,445,888 bytes;
  the complete UI is 1,699,951 raw / 804,516 gzip bytes.

- **2026-08-23** - Prepared alpha.35 after the installed alpha.34 Cloud trace
  reproduced Creative stop-and-shudder behavior as 36-80 ms whole-percent
  reversal plateaus. Generated transition windows had skipped the existing
  stationary-edge cleanup, and append boundaries could repeat the immutable
  previous wire endpoint. Cleanup now covers transitions and cross-append
  boundaries while preserving exact transition endpoints and fitted buffer
  coverage. Regressions replay the reported 95/40 Wander envelope, phrase seed,
  and 38-to-32 speed handoff and passed 100 consecutive repetitions. A
  user-driven current-source Cloud run then emitted 195 active points over
  10.395 seconds with strictly increasing time and zero rounded duplicate edges;
  ten successful appends measured 328-379 ms, one append hit a network error,
  and user Stop completed in 328 ms. Subjective feel remains unreported. A
  separate credential-free review app completed real provider generation and a
  one-call text-only app chat with no motion, repair, or semantic fallback.
  Local release gates pass except the unavailable Windows
  race toolchain; Linux CI is authoritative. Candidate binaries are 24,157,696
  / 17,404,928 bytes and the frontend is unchanged from alpha.34.

- **2026-08-22** - Prepared alpha.34 after the installed alpha.33 Cloud trace
  showed 4,824 points over 403.5 seconds but only 1.46% of commanded time below
  position 10 and 0.45% above 90. Its first 15 Creative phrases clustered at
  center 48–52 / span 40–45 until explicit chat requested the base. Motion-only
  system authority, bounded compiled-band history, intent-first planning,
  rate-scaled sampling, aggregate perceptual admission, and one
  non-prescriptive high-rate retry now let the active Gemma move from localized
  to authored 45/68/82/92-span phrases without a numeric broad target or forced
  schedule. Wander approaches its selected outer span more often through the
  smooth correlated envelope. Two live Pauses had also restarted Autopilot
  about 2.2 seconds into their Stop round-trips; a pre-I/O mode latch now covers
  the exact idle/unpublished-paused gap and preserves the stream until explicit
  Resume. The final ten-turn hands-off run, five-turn explicit three-section
  run plus long-age hold, and three repeated Hei speech-novelty runs passed
  transport-free on the installed 12B Gemma. A fresh isolated review app then
  passed real provider generation and one no-repair/no-fallback text-only app
  chat; fake transport stayed idle with zero commands and an empty trace.
  Full local release gates pass except the unavailable Windows race toolchain;
  Linux CI is authoritative. A capped device feel confirmation remains tracked
  separately. Candidate binaries are 24,167,936 / 17,394,176 bytes; the
  frontend is unchanged from alpha.33. No post-change physical motion was
  commanded.

- **2026-08-22** - Prepared alpha.33 after a read-only inspection of the
  installed alpha.32 Autopilot failure. The 97-row trace had no drops and
  recorded 15 valid Creative targets followed by 15 startup Stops, 15
  position-read failures, and 15 failed starts. The stationary Original Handy
  reported 111.33 mm against a 5.00-102.83 mm full-stroke response, placing it
  at 108.7% of inferred calibrated travel and beyond the old 3% recovery
  allowance. Startup now admits at most a 10% initial excursion to the shared
  speed-bounded lead-in while retaining the raw distance and strict stationary
  1% arrival gate. Larger geometry ends only the failed mode generation instead
  of retrying, and transient failures keep their backoff. Exact-geometry,
  boundary, circuit, stale-generation, transient, and lifecycle regressions
  pass with the full Go, vet, zero-issue lint, zero-CGo, PowerShell 5.1
  installer, localization/typecheck/build, and 408-test frontend gates. A fresh
  isolated alpha.33 app passed real llama.cpp generation and one no-repair,
  no-fallback text-only app chat in 544 ms; fake transport stayed idle at zero
  commands with motion unavailable and Autopilot off. Candidate binaries are
  24,116,224 / 17,374,720 bytes, and the frontend is byte-identical to alpha.32.
  No post-change physical motion was commanded.

- **2026-08-22** - Prepared alpha.32 after reproducing the Settings-backed
  default persona card opening `#/settings/model`. The card now deep-links to
  `#/settings/prompts`, where the default prompt set, reply register, persona
  description, anatomy context, prompt editor, and memory manager are actually
  owned. The focused 25-test persona suite and full 408-test frontend suite,
  localization, typecheck, and production build pass. A fresh isolated rendered
  build confirmed the card href, clicked through to the Prompts & memory h2,
  and found the Persona description control. The same build used fake transport
  with zero commands, passed real llama.cpp generation readiness, and completed
  a text-only chat turn with “The chat is working correctly.” Candidate binaries
  remain 24,137,728 / 17,370,112 bytes; the corrected two-character route adds
  2 raw / 1 level-9 gzip byte to the complete, code-only, and English-startup
  browser measures. No physical motion was commanded.

- **2026-08-22** - Prepared alpha.31 after inspecting the installed Hei session.
  Its initial Creative phrase survived nine autonomous decisions for roughly
  two minutes at motion-change rate 8, and subsequent updates stayed inside one
  narrow range character. Autopilot now treats its enabled state as continuing
  bounded authorization, renders rate as a whole-phrase continuity bias, and
  distinguishes meaningful outer-band/section contrast from nearby scalar
  churn while preserving explicit holds. The retained perceptual baseline
  recognizes smooth cumulative change without requiring abrupt jumps. Speech
  prompts use recent lines to avoid recycling sentence shape, action, image, or
  salient nouns, and managed llama.cpp runs at low priority so CUDA prefill
  yields to Stop, the app shell, and backend-owned countdown presentation. A
  redundant one-section model response is losslessly promoted to one ordinary
  phrase instead of spending a second inference on repair. The active Gemma
  model passed the max-rate material/range-change scorecard repeatedly, the
  explicit-hold and four-line Hei speech-novelty cases, the full 9/9 interactive
  matrix, and five repeated one-section first-pass regressions. Full Go tests,
  vet, zero-issue lint, 408 frontend tests, localization, typecheck/build, and
  pure-Go builds pass; local race remains unavailable without a C compiler and
  CI is authoritative. A final isolated app completed a real chat turn in one
  976 ms generation on the exact model with fake transport and zero commands.
  Candidate size is 24,137,728 / 17,370,112 binary bytes; production browser
  output is unchanged. No post-change physical motion was commanded.

- **2026-08-22** - Prepared alpha.30 after reproducing two independent Creative
  regressions in compiled output: selected speeds 42–72 collapsed to the same
  109.8%/s mean travel, and effective stroke lengths remained too regular in
  short windows. Dynamic plans now fit each interval locally to the selected
  Handy calibration while retaining exact quintic velocity, acceleration,
  jerk, and reversal-gap checks. The retained fixture rises monotonically from
  103.8 to 167.5%/s mean travel and follows its requested peaks. Correlated
  `Breathe` drift, deterministic replacement seeds, and compact compiled-feel
  context add stroke diversity without random jitter or a forced-change timer.
  Three repeated exact-Autopilot Gemma sessions produced valid three-section
  phrases in 15/15 decisions; the least-varied compiled 12-second window still
  measured 9.5% stroke CV and 15.9 points of range, while a max-rate 180-second
  explicit hold remained a hold. Countdown presentation now reconciles to
  absolute backend deadlines, and session buildup is proven to exclude paused
  time. Full Go tests, vet, zero-issue lint, 407 frontend tests, localization,
  typecheck/build, the PowerShell 5.1 installer suite, and plain/stripped
  `CGO_ENABLED=0` builds pass locally. The isolated current-source app also
  completed one real Gemma chat turn in one call with `motion.action: none`, no
  repair/fallback, and no device credential. Candidate size is 24,109,568 /
  17,368,064 binary bytes; browser totals are 1,696,068 raw / 803,095 gzip
  overall and 810,662 / 214,068 for English startup. No post-change physical
  motion was commanded; matched hardware feel remains open.

- **2026-08-22** - Prepared alpha.29 after diagnosing the installed level-8
  Creative session. The scheduler made decisions about every 12 seconds inside
  its 8–16 second window, but six explicit model holds preserved one semantic
  phrase for roughly 92 seconds. Autopilot now exposes/traces phrase age,
  reconsiderations, hold streak, and current horizon; speed, horizon, and
  backend phrase seeds do not reset semantic freshness. The full envelope and
  section contract is available, but no threshold or section requirement forces
  change. The active Gemma model kept 3/3 short-age holds, changed 3/3 otherwise
  identical long-age/six-hold cases, and completed a 12-decision run with one
  hold, 11 semantic changes, 11 range envelopes, four horizons, and no repair or
  fallback. All probes were transport-free.
  Creative is now the fresh/pre-selector default while explicit Pattern Library
  and Off choices persist. Read-only catalog inspection found 87 built-ins, 81
  enabled and six disabled, with no disabled user content. Those six are retired;
  reconciliation deletes canonical built-in rows only, yielding 81 active
  patterns (25 non-experimental, 56 experimental). Full Go tests, vet, lint,
  405 frontend tests, localization, typecheck/build, the catalog designer, the
  PowerShell 5.1 installer suite, and plain/stripped `CGO_ENABLED=0` builds pass.
  Local Windows race remains unavailable because no C compiler is installed;
  mandatory Ubuntu CI remains authoritative. The candidate measures 24,067,584
  / 17,321,472 binary bytes. Browser totals remain byte-identical at 1,695,193
  raw / 802,815 gzip overall and 809,787 / 213,788 for English startup. No
  post-change device motion was commanded; matched physical feel remains open.

- **2026-08-22** - Prepared alpha.28 with an eighth Motion change rate stop.
  Levels 1–7 retain their exact windows and level 8 tightens only the upper
  bound to 8–16 seconds; the old fewer/more explanation is removed. The
  backend validator, scheduler window, Creative decision context, visible
  set-point scale, five locales, migrations, and tests all use the same 1–8
  contract. The session-buildup safety explanation now uses compact helper
  typography beside a standard accessible reset icon, reducing that action row
  from five lines to three at the shipped sidebar width. Review handoff now
  requires an available, loaded configured LLM and
  a real provider generation; LLM-related changes additionally require one
  text-only MagicHandy turn without repair, fallback, or motion. Full Go tests,
  vet, lint, 404 frontend tests, localization, typecheck/build, the PowerShell
  5.1 installer suite, and plain/stripped `CGO_ENABLED=0` builds pass. Local
  Windows race remains unavailable because no C compiler is installed; the
  mandatory Ubuntu CI gate remains authoritative. The candidate measures
  24,028,672 / 17,311,744 binary bytes and 1,695,193 raw / 802,815 level-9 gzip
  browser bytes. No device was connected or commanded.

- **2026-08-22** - Replaced Creative's C1 whole-leg reversal profile with a
  monotone C2 quintic-Hermite curve that shares velocity and acceleration at
  every knot. Exact polynomial acceleration and Creative-only perceptual jerk
  extrema lengthen abrupt plans through the existing runtime fitter; stored
  catalog and imported curves are unchanged. Added compact model-authored
  phrases of 2–4 complete semantic sections, expanded into one loop-closed
  engine curve with at least 60 seconds of maximum-reference travel,
  deterministic occurrence novelty, and a bounded current-seed refresh on
  replacement. Automated acceptance checks C2 knot/seam continuity,
  monotonicity, all Handy profiles, at least six whole-percent reversal lengths
  with coefficient of variation above 0.15, and Creative-only inverse-timing
  preservation through Cloud's 1% quantization. Pace-only copied fields can no
  longer collapse a section phrase; failed position replies must change
  geometry, and explicit pace requests must change speed in the requested
  direction. The local Ollama model passed the focused four-case section matrix
  without an engine or transport. Motion changes is now a backend-owned 1–7
  scale (90–240s through 8–24s, default level 4); legacy presets/custom windows
  migrate, and Creative Autopilot clamps against the effective scale window.
  Full Go tests, vet, lint, 404 frontend tests, localization, typecheck/build,
  the PowerShell 5.1 installer suite, and plain/stripped `CGO_ENABLED=0` builds
  pass. Local Windows race remains unavailable because no C compiler is
  installed; the mandatory Ubuntu CI gate remains authoritative.
  The candidate measures 24,013,312 bytes plain / 17,311,744 stripped, and the
  canonical browser build measures 1,695,258 raw / 802,914 level-9 gzip bytes.
  No post-change hardware command was issued, so matched physical-feel and Stop
  evidence remains open.

- **2026-08-20** - Separated Creative's remaining physical-feel defects into
  local stroke-length regularity and endpoint velocity shape. Wander and
  contrast now select correlated tight/middle/broad range levels at roughly
  two-cycle cadence; tests require every circular six-cycle window to explore
  at least 18% of the available band and prevent four-cycle plateaus below 8%.
  Center and grouped leg timing add independent seeded texture with a
  perceptual square-root response. Creative true reversals now use whole-leg
  shape-preserving PCHIP easing; stored patterns retain their shorter
  acceleration-budgeted guides, and both pass through the same exact runtime
  limiter, engine, sampler, transport, and Stop path. A buffered 1%-resolution
  regression retains gradual braking at the wire boundary. The latest
  installed trace contained 439 points/85 legs and exposed the old 31–35% span
  plateau across more than 30 reversals; no post-fix device command was issued.
  Position-correction validation now checks effective tip/base/full coverage,
  retains preceding context for terse follow-ups, and prevents a geometry-only
  request from rewriting unrelated axes. The installed managed model passed
  9/9 reproduced correction decisions and the broader 25/25 matrix without an
  engine or transport. Full Go tests, vet, lint, 402 frontend tests,
  localization, typecheck/build, PowerShell 5.1 installer tests, and plain/
  stripped `CGO_ENABLED=0` builds pass. Local Windows race remains unavailable
  because no C compiler is installed and remains a mandatory Linux CI gate.
  The binary is 23,933,952 / 17,241,088 bytes. No frontend source changed, and
  the canonical rebuilt browser payload remains 1,695,122 raw / 802,588 gzip
  bytes. Alpha.27 extends the version-bound reviewed unsigned policy without
  changing installer behavior or payload composition.

- **2026-08-20** - Added explicit Creative stroke-length envelopes without a
  second motion or transport path. The model selects outer geometry, a bounded
  span floor, and steady/breathe/wander/contrast; center/rhythm variation,
  speed, and decision horizon remain independent. Variable profiles compile to
  deterministic loop-closed phrases lasting at least about 30 seconds at the
  fastest supported normal Handy profile. Adaptive long-curve phase search and
  forward handoff scoring preserve position/direction continuity when profiles
  change. Parser/state validation prevents a claimed variable profile from
  silently normalizing steady. The installed managed 12B Gemma model passed
  16/16 repeated envelope cases and the broader 9/9 Creative matrix on the
  first response, with zero repairs/fallbacks and no engine or transport. Full
  Go tests, vet, lint, 402 frontend tests, localization, typecheck/build, and
  `CGO_ENABLED=0` plain/stripped builds pass. The PowerShell 5.1 installer suite
  and a complete local setup/portable/checksum build plus
  `ReviewedUnsignedPublic` payload verification also pass; exact clean-runner
  lifecycle, race (local Windows has no `gcc`), and Defender scanning remain CI
  gates. The binary is
  23,894,528 / 17,212,416 bytes, and the
  embedded browser payload is 1,695,122 raw / 802,588 gzip bytes (+933 / +417
  against alpha.25); English startup is 809,933 / 213,646 (+452 / +149). No
  hardware connection or motion command was issued, so physical feel and the
  Ollama schema matrix remain open.

- **2026-08-20** - Reproduced the installed alpha.24 exit as a Creative-plan
  panic: full-span geometry at 96% variation rounded one endpoint to
  `100.00000000000001`; strict validation rejected it, the plan constructor
  discarded that error, and sampling indexed an empty curve. Alpha.25 clamps
  the final projection, retains compilation errors, rejects them across every
  engine admission/retarget path before transport work, and makes empty-curve
  sampling stationary rather than process-fatal. All 101 variation values now
  compile and sample across all three Handy profiles. Full Go tests, vet, lint,
  402 frontend tests, typecheck/build, the Windows PowerShell 5.1 installer
  suite, and plain/stripped `CGO_ENABLED=0` builds pass. The binary changed from
  23,847,936 / 17,176,064 bytes to 23,859,712 / 17,184,256 bytes, remaining
  below budget. No hardware connection or motion command was issued.

- **2026-08-20** - Recalibrated shared loop and optional media-limit speed
  semantics after qualitative hardware feedback found Dynamic robotic and 73%
  materially slow. The former 100%=180% travel/s reference made 73% only
  131.4%/s. The new affine 1–100 control uses a Connection-menu Original /
  Handy 2 Standard / Handy 2 Pro calibration based on the published 110/125 mm
  travel and 32–400/450 mm/s normal envelopes; 73% on Original now requests
  272.4%/s (299.6 mm/s). Catalog authoring retains its 3000%/s² and 450 ms quality gates while
  runtime playback evaluates an exact rendered-curve 7500%/s² and 100 ms
  envelope. Reversal ramps are bounded in played time, fractional phase removes
  authored-millisecond plateaus, and Dynamic variation combines a route-sized
  eight-second-or-longer harmonic wander with bounded timing breathing. Chat's
  ordered cadence/style controls are visible set-point sliders; categorical
  motion/authority modes are segmented radio choices, with queued saves
  preserving the last rapid edit. Handy publishes no per-model acceleration
  limits, so the shared runtime ceiling remains conservative and the Pro's
  optional 800 mm/s overclock is excluded. The full Go suite, vet, lint, 402
  frontend tests, typecheck/build, and plain/stripped `CGO_ENABLED=0` builds
  pass. Local `go test -race` remains unavailable because `gcc` is absent; CI
  retains that mandatory gate. Browser and binary measurements are recorded in
  the current snapshot. The initiating report had no transport/latency/trace evidence and no
  post-change hardware command was issued, so R1 and Dynamic default acceptance
  remain open. See `docs/motion-calibration.md`.

- **2026-08-20** - Added selectable Dynamic / Pattern Library / Off LLM motion
  modes. Dynamic emits bounded semantic geometry and slow loop-closed variation
  into the existing engine; tests cover strict prompt separation, parser bounds,
  model-owned no-op decisions, interior-anchor pass-through velocity, reversal
  dwell, velocity-aware retargeting, one shared transport Play, Autopilot
  mapping, persistence, immediate Chat-sidebar selection, and status rendering.
  Follow-up review removed the selector from global navigation and made buildup
  duration authoritative: model planning turns can react to elapsed progress but
  can no longer accelerate or rewind the bar.
  Pattern remains the default until live-provider and capped hardware A/B
  acceptance. Full Go and 398-test frontend suites, vet, lint, localization,
  typecheck, production build, and pure-Go build pass. The local Windows race
  run remains unavailable because the installed LLVM toolchain lacks a MinGW
  UCRT sysroot; the Ubuntu CI race gate remains authoritative.

- **2026-08-20** - Ran the first retained transport-free Dynamic live matrix
  through packaged b9966 CUDA llama.cpp and the installed 26B Gemma GGUF. All
  nine start/hold/update/Stop cases passed without repair after bounded anchor
  precedence normalized the model's redundant anchor-plus-window output. Moving
  the volatile motion snapshot near the final output guard increased reusable
  prompt prefix coverage to roughly 74-97%; after the initial turn, first deltas
  arrived in 109-286 ms and complete responses in 366 ms-1.161 s. GPU graph
  warm-up also contributed to the end-to-end gain. The harness instantiated no
  engine or transport and issued no device command. Real-device Dynamic A/B
  acceptance remains open.

- **2026-08-20** - Moved managed llama.cpp's first-generation GPU setup into
  asynchronous startup preload. A bounded 16-token non-thinking warmup uses
  autonomous scheduler priority, so interactive Chat cancels it rather than
  waiting behind it. On packaged b9966 CUDA with the installed 26B Gemma and a
  32K context, the pre-change first UI turn was 37,372 ms to first token /
  37,526 ms total; after preload warmup the first fresh turn was 4,961 /
  5,087 ms and the next was 183 / 309 ms. The HTTP UI remained available during
  the 73,747 ms background load-plus-warmup. Both isolated turns selected no
  motion and the review data contained no connection key.

- **2026-08-14** - Closed the normalized-pattern dwell regression found in a
  retained Cloud trace. `Hard and Regular` had no HSP timestamp gap, but its
  short 100 -> 74 accent inherited nearly a full-stroke duration and remained
  below perceptible velocity for 950 ms at 40%; `Deep-Partial Sequence` exposed
  the same defect for 2.86 seconds, and a cyclic check found 360 ms split across
  the `Tease` seam. Velocity-balanced leg timing reduces all three planner
  intervals to 50 ms or less without changing turning positions, total travel,
  controller ownership, or the transport contract. A
  default-catalog 40% continuity gate and a separate 1%-resolution Cloud frame
  regression test cover the planner and emitted path. The observed Cloud run
  used 35-40%, 322-379 ms request latency, continuous accepted coverage until a
  later network error, and a successful explicit Stop; post-fix physical feel
  remains open.

- **2026-08-13** - Separated pattern identity from playback pace. Before this
  correction, built-in authored rates ranged from 57.6 to 436.4% travel/s and
  the complete 1–100 control changed any selected loop by less than 2x, so the
  chosen pattern dominated the requested speed. The shared planner now measures
  total loop travel and targets `180 * speed_percent / 100` semantic
  percentage-points/s, with curve-specific acceleration and reversal floors.
  This was the 2026-08-13 intermediate calibration and was superseded by the
  2026-08-20 minimum-to-maximum reference curve above.
  Tests cover equal requested rate across unlike patterns, proportional
  20/40/80 pacing, focus compression/expansion, soft anchors, loop-seam
  reversals, retained knots, and every built-in at 100%.
  Programs use direct clock scaling; video remains media-clock-locked.
  The 87 built-ins now carry geometry/relative-rhythm metadata: 31 are visible
  to the model by default and 56 are experimental. Stable database IDs remain
  for persistence, while deterministic opaque handles prevent historical
  pace-biased IDs from entering prompts. Untouched legacy names migrate to the
  new labels without overwriting user renames. The model contract and Pattern
  Library UI use `speed_percent`; old `intensity` input remains compatibility-only
  and is normalized immediately.
  Installed Gemma/llama.cpp live evaluation returned strict JSON on 10/10 Chat
  turns with no schema/range violations, then completed 12/12 full-catalog
  Autopilot decisions with zero errors, nine distinct speeds (65–85), and six
  resolved patterns. Neither run entered the engine or transport.
  Full Go tests, vet, zero-issue lint, localization, typecheck, production build,
  all 395 frontend tests, catalog tooling, and plain/stripped zero-CGo builds
  pass. Local race remains unavailable because MSYS2 has no compiler; CI retains
  the mandatory race gate. The core is 23,768,576 / 17,088,000 bytes
  plain/stripped. Rebuilding the canonical UI changes the checked-in payload by
  -16 raw / +1 gzip byte to 1,684,034 / 799,562. No hardware command was issued.

- **2026-08-03** - Rejected GGUFs that a text-only managed llama.cpp runner
  cannot load even when Ollama stores them as one model layer. Import and
  inventory parse at most 64 MiB of GGUF metadata, reject split shards and
  embedded audio, vision, or projector components, cache unchanged inventory
  results, and expose existing incompatible copies as `unsupported` instead of
  `ready`. The parser accepted the installed text-only 12B Gemma and rejected
  the reported fused Gemma 4 in 40 ms total. During malformed-output repair,
  Chat now keeps an already-visible first-pass reply stable until the final
  backend message instead of visibly starting the reply again. Plain/stripped
  `CGO_ENABLED=0` binaries are 23,712,768 / 17,049,600 bytes. The complete
  browser payload is 1,677,300 raw / 797,770 level-9 gzip; HTML/CSS/JS is
  1,233,064 / 360,373 and English startup is 796,342 / 210,540 (+448 / +212
  overall and +245 / +121 at startup). Alpha.12's portable-only Release was
  withdrawn without moving its tag; alpha.13 restores the explicit reviewed
  setup/ZIP/checksum path and normal over-install guidance. A local alpha.13
  setup/ZIP/checksum build passed `ReviewedUnsignedPublic` provenance, PE,
  unsigned-status, manifest, and outer-hash verification; Microsoft Defender
  scanned that exact directory with no threats.
  Full Go tests, vet, zero-issue lint, 387 frontend tests, localization,
  typecheck/build, installer policy tests, and plain/stripped zero-CGo builds
  pass. No hardware connection or motion command was used.

- **2026-08-03** - Restored update discovery for prerelease builds and corrected
  clean-machine Faster Qwen model finalization. The backend now scans a bounded
  GitHub release list, ignores drafts and invalid or mismatched tags, and chooses
  the highest release allowed by stable/alpha/beta/RC progression instead of
  calling the stable-only `/releases/latest` endpoint. A current core built with
  alpha.9 metadata queried the live public API and returned alpha.10 as
  available. Faster Qwen now materializes ordinary app-owned model files while
  retaining completed files and resumable local metadata; complete alpha.10 snapshots remain
  compatible. Focused Go tests and the full PowerShell installer suite pass. The
  local Go 1.26.4 candidate core is 23,660,032 bytes plain / 17,031,168
  release-style stripped. The complete
  browser payload is 1,676,852 raw / 797,558 gzip; HTML/CSS/JS is 1,232,616 /
  360,161 and English startup is 796,097 / 210,419. No hardware connection or
  motion command was used.

- **2026-08-03** - Corrected managed-runtime readiness after fresh packaged
  installs. Official and former source-built llama.cpp paths use the same
  pinned `b9966` / `c749cb0` source and launch flags; the packaged runner was
  healthy but exposed its structured HTTP 503 `Loading model` state while a
  cold GGUF was still loading. The provider now distinguishes that bounded
  state from other 503 failures, managed readiness allows 90 seconds, and the
  Model screen polls instead of reporting a dead health endpoint. Current
  provider code reached the installed verified CUDA runner and received a
  valid Gemma response in 468 ms. The full current-app chat SSE path then
  returned `PACKAGED LLAMA READY` in 867 ms with a 714 ms first token and no
  motion selection. Fresh Faster Qwen setup now validates the
  exact Python/server/adapter/model contract and clears stale worker paths,
  while installer probes and runtime launches share an app-owned Numba cache.
  Managed Python servers use kill-on-close process-tree containment so stopping
  the worker also stops launcher descendants. A current-branch CUDA run became
  ready in under 30 seconds, completed the app queue with a finalized 99,884-byte
  WAV, then left zero Qwen Python processes and no port 8991 listener after
  Stop. Full Go tests, vet, zero-issue lint, 383 frontend tests, typecheck/build,
  zero-CGo builds, and the installer suite pass. Local race remains unavailable
  because MSYS2 has no compiler package; CI retains the mandatory race gate.
  The complete browser payload is 1,676,766 raw / 797,560 gzip; HTML/CSS/JS is
  1,232,530 / 360,163 and English startup is 796,073 / 210,421 (+465 / +75 for
  all three). No hardware connection or motion command was used.

- **2026-08-03** - Microsoft completed false-positive submission
  `15c1e36d-fb35-4c5d-85de-83707169818a` with final determination
  `Not malware` and removed the alpha.6 Defender detection. Alpha.8 restores
  setup publication through a new `ReviewedUnsignedPublic` policy bound to that
  case. The tag workflow builds one public setup/ZIP/checksum set and exercises
  the exact setup through custom and Program Files install, over-install,
  retention, purge, uninstall, and clean reinstall before publishing three
  explicit paths. Pull-request artifacts remain CI-only, and trusted signing
  remains open R28 exit evidence. No app, motion, transport, model, or voice
  behavior changed.

- **2026-08-02** - Hardened the CI-only Inno setup after a controlled
  same-payload comparison identified a 32-bit bootstrap around the amd64 app and
  a solid `lzma2/ultra64` overlay as avoidable matches for alpha.6's structural
  heuristic tags. The replacement uses a native x64 loader and non-solid
  `zip/9`, and release acceptance now reads every EXE's PE machine field. The
  approximately 17.9 MB local candidate passed the isolated install lifecycle
  and a current Defender custom scan with no threats. It remains unsigned and
  cannot enter a public release without valid timestamped Authenticode.

- **2026-08-02** - Withdrew the `v0.1.0-alpha.6` GitHub Release after Microsoft
  Defender classified its unsigned Inno Setup executable as
  `Behavior:Win32/DefenseEvasion.A!ml` and blocked launch with ShellExecuteEx
  error 225. The reported file matched the published SHA-256 and passed the
  tagged release gates; that provenance did not justify bypassing a severe
  endpoint-security result. The exact file was submitted to Microsoft under
  case `15c1e36d-fb35-4c5d-85de-83707169818a`. ADR 0014 now blocks unsigned
  setup files from public releases, isolates them as seven-day CI lifecycle
  evidence, publishes an independently verified portable-only artifact set,
  and reserves setup publication for valid timestamped Authenticode on every
  executable. No core, device, motion, model, or voice behavior changed.

- **2026-08-02** - Corrected the remaining managed-Python launcher boundary for
  `v0.1.0-alpha.6`. Alpha.5 recovered the patch-specific interpreter after
  Windows rejected uv's optional minor-version junction, but `uv venv` then
  wrote that missing minor alias into `pyvenv.cfg` and installed a 46 KiB uv
  trampoline. The first launch therefore failed with `uv trampoline failed to
  spawn Python child process`. Setup now runs the validated interpreter's
  standard-library `venv --without-pip`, which writes the exact patch path and
  standard 256 KiB Windows launcher; uv remains the package installer. Retry
  probes now safely replace alpha.5's broken environment. Native dependency
  commands also treat exit status as authoritative even when a successful tool
  writes diagnostics to stderr. Real Python 3.11.15 and 3.10.20 acceptance
  produced 262,144-byte and 260,608-byte standard launchers, exact patch homes,
  clean uv package checks, and successful reinstall reuse. Current dependency
  dry runs resolve 97 Faster Qwen packages, 125 base Chatterbox packages, and
  the three pinned Chatterbox engine repairs without changing either
  environment. No frontend, core, hardware, or motion behavior changed.

- **2026-08-02** - Corrected the managed-Python boundary for
  `v0.1.0-alpha.5` after a fresh Windows profile rejected uv's internal
  minor-version junction with `ERROR_UNTRUSTED_MOUNT_POINT`. Python and uv's
  cache now live inside the selected TTS provider, with global executable links
  and registry registration disabled. Setup locates and version-probes the
  patch-specific interpreter directly, so a junction-only failure after a
  complete extraction can continue while incomplete extraction remains fatal.
  uv credential lock files are app-owned too, avoiding a second restricted
  `%APPDATA%\uv` boundary, and Faster Qwen now probes the NVIDIA driver before
  large downloads. Recovery fixtures cover the nonzero uv exit, unrelated-error
  refusal, interrupted venv replacement, exact interpreter handoff,
  process-scoped ownership settings, driver probing, and compatible venv reuse.
  Real isolated Python 3.11 and 3.10 installs, venv creation, and current pinned
  dependency resolution also passed. No frontend bundle, core behavior,
  hardware connection, or motion changed.

- **2026-08-02** - Audited every executable and native boundary used by managed
  voice setup for `v0.1.0-alpha.4`. The installer now probes `uv.exe`, bypasses
  an unusable WinGet portable alias through the real package directory, probes
  Git and exposes it to `uv` child processes, and packages validated dependency
  constraints with the Windows payload. Clean Python 3.11 and 3.10 resolutions
  covered 97 Faster Qwen packages and 125 Chatterbox packages respectively.
  The exact pinned Qwen, Chatterbox server, and Chatterbox engine sources were
  reviewed for external executables and native builds: managed WAV paths need
  neither FFmpeg nor native SoX, and Chatterbox's one source distribution is a
  pure-Python antlr runtime. Chatterbox now mirrors its upstream ONNX/protobuf
  repair, constrains engine-sensitive NumPy/safetensors versions, and verifies
  its actual Turbo/audio/native imports. Faster Qwen retains `pip check`; both
  providers verify the Hugging Face launcher and selected PyTorch backend before
  model download. No frontend bundle, core memory path, hardware connection, or
  motion behavior changed.

- **2026-08-02** - Corrected the managed TTS fresh-install and retry path for
  `v0.1.0-alpha.3`. A new source clone is staged atomically and its expected
  no-checkout deleted-file status is no longer mistaken for a user edit. Older
  empty alpha.2 worktrees recover in place, while populated dirty worktrees,
  untracked files, and wrong remotes remain protected. Local Git fixtures cover
  fresh clone, exact alpha.2 residue, clean completion, and tracked-edit
  preservation. The setup Model Library now fits the routed viewport, keeps its
  header and action footer fixed, scrolls one bounded body, and separates model
  selection, GGUF import, and Ollama import into labeled tool regions. A live
  scan of 16 local Ollama models stayed within a 300 px candidate list with no
  document-level overflow. This UI pass adds 1,719 raw / 256 level-9 gzip bytes:
  the complete browser payload is 1,676,301 / 797,485, HTML/CSS/JS is 1,232,065 /
  360,088, and the English startup path is 795,608 / 210,346. Installer and 382
  frontend tests, typecheck, build, all non-race Go tests, vet, lint, and the
  zero-CGo build pass. Local race execution remains unavailable because MSYS2
  has no MinGW compiler package; CI and the tag workflow retain the race gate.
  No hardware connection or motion command was used.

- **2026-08-02** - Replaced managed llama.cpp source compilation with official
  `b9966` Windows CPU and CUDA 12.4 archives pinned by exact size and SHA-256.
  The installer resumes partial HTTPS downloads, rejects unsafe ZIP paths,
  stages atomically, records provenance and the upstream MIT license, probes
  commit `c749cb0`, and requires CUDA device detection before activation. It
  accepts valid legacy source-built manifests but no longer provisions Git,
  CMake, MSYS2, Visual Studio, or CUDA Toolkit for this path. Real-network CPU
  and CUDA installs passed; the CUDA runner detected an RTX 5070 Ti. No model
  was loaded and no hardware motion was issued.

- **2026-08-02** - Added the unsigned Windows x64 distribution path and
  read-only update discovery. One clean-source-enforcing builder produces a
  manifest-verified portable ZIP and Inno setup EXE from the same pure-Go core,
  workers, GPL/source notices, and optional provisioning helpers. The PR
  workflow has read-only permissions; a separate tag workflow publishes only
  an exact current `main` commit after repeating quality and install-lifecycle
  gates. In-app
  setup now owns normal device, LLM, model, ASR, and TTS choices while the plain
  source installer builds the core and opens that wizard. Versioned builds use
  a bounded backend client to query the canonical latest stable GitHub Release,
  cache for six hours, throttle failed automatic retries for 15 minutes,
  revalidate with ETags, compare semantic versions, and produce a deduplicated
  opt-out notification without downloading or executing anything. Local
  first-alpha acceptance verifies every manifest entry and both outer hashes,
  custom and Program Files installs, destination and shortcut choices, ARP
  metadata, active-process over-install, Japanese settings retention, graceful
  shutdown, explicit data retention, bounded default-data purge, and clean
  reinstall. The candidate artifacts are approximately 15.6 MB portable and
  9.3 MB setup. The core measures 23,602,688 / 16,984,576 bytes
  plain/stripped; the embedded UI is 1,646,533
  raw / 788,728 level-9 gzip bytes. Full Go and 376-test frontend suites, vet,
  lint (zero issues), zero-CGo build, PowerShell integration/recovery tests,
  production frontend build, and production-only npm audit pass. The local
  race run remains unavailable because this MSYS2 installation has `gcc-libs`
  but no GCC/Clang compiler package; CI and the tag workflow retain the race
  gate. No hardware command was issued.

- **2026-08-01** - Fixed managed Faster Qwen stopping after ordinary seed or
  tone saves. Those controls now travel with each speech request, preserving
  the resident model and reference cache; actual provider, model, device, port,
  or reference changes reconfigure and asynchronously restore persisted
  auto-launch roles. Health checks invalidate stale readiness when an owned
  Python server exits, and explicit Start retries the child launch and model
  load. A one-frame full streaming warm-up reduced local RTX 5070 Ti cold
  readiness from 14.82 to 13.06 seconds while preserving about 0.40 seconds to
  first audio. A live settings save completed in 7 ms without changing the
  worker start timestamp; the next full-path request returned 3.6 seconds of
  valid audio in 1.52 seconds and passed a Parakeet intelligibility check.
  A managed-child failure now renders as Not ready with a bounded diagnostic
  and the existing Load model recovery action instead of a green Running
  readout. The complete embedded browser payload is 1,562,162 raw / 763,714
  level-9 gzip bytes (+126 / -649).
  Plain/stripped `CGO_ENABLED=0` binaries are 23,296,000 / 16,720,896 bytes
  (+10,240 / +8,704), still below budget. No hardware command was issued.

- **2026-08-01** - Removed four independent sources of local-model tail
  latency without changing prompts, sampling, parsing, or motion semantics.
  Managed llama.cpp now preloads asynchronously by default, with an explicit
  on-demand memory-saving option. One coordinator serializes generation,
  prioritizes Chat over queued Autopilot work, and cancels an in-flight
  autonomous inference before admitting an interactive turn. A new speech
  policy either interrupts pending TTS (default) or lets it finish, and Faster
  Qwen now bounds abandoned audio buffering and closes its model generator.
  Windows managed runners use kill-on-close Job Object containment. An exact
  executable-path duplicate blocks another launch and opens a confirmation
  dialog; the controller-gated termination endpoint revalidates the PID's path
  immediately before stopping it. Eight isolated complete Chat-route turns
  against the installed Gemma/llama.cpp endpoint had one cache-fill turn at
  1,836 ms total / 1,537 ms first token, followed by seven turns at 379-614 ms
  total / 164-441 ms first token (416 / 175 ms medians), all with one provider
  call and no repair. Current browser payload is 1,562,036 raw / 764,363 gzip
  bytes (+21,116 / +6,163); plain/stripped binaries are 23,285,760 /
  16,712,192 bytes. Three fresh stripped launches reached health in
  92.9-136.7 ms. Go, frontend, localization, installer, Python syntax, lint,
  vet, and zero-CGo gates pass; local race remains unavailable without GCC and
  the CI race gate remains authoritative. No hardware command was issued.

- **2026-08-01** - Curated the imported funscript clips against the same speed
  envelope the designed catalog already answers to, after a hardware report that
  nearly all of them stuttered. Measured, 95 of 171 (56%) held a contiguous span
  under 30%/s longer than 200ms, against 0 of 28 for the designed set. The
  failures tracked the intensity band the earlier relabelling had assigned,
  monotonically: 100% of Gentle contained a dead stroke against 23% of Intense,
  because that pass had labelled by *mean* stroke speed, which averages motion
  together with stillness -- a clip that was mostly stopped scored a low mean and
  came out labelled in the band that reads as most inviting. Excision now removes
  stillness without touching geometry (strokes too small to feel are merged,
  strokes slower than the floor are shortened to it, bounded by the reversal gap
  and the acceleration budget), and whatever still fails is dropped. Chord speed
  proved an insufficient proxy -- monotone-Hermite smoothing drives velocity
  toward zero at every turning point, so 62 of 153 clips that passed on chords
  still stalled once rendered -- so the decision is made in Go against the real
  curve and the runtime's own `exceedsCatalogSafetyBudgets`.
  A first pass kept 90 and was still wrong, reported from hardware as
  micro-stalling: it gated at 30%/s, which is "has it stopped" rather than the
  45%/s speed floor, so a clip crawling at 35%/s passed -- one spent 76% of its
  cycle there. Two further corrections came out of that. The gate now uses the
  floor itself, and it measures the **longest contiguous dip** rather than total
  time below it: total time does not discriminate at all (median 8% for designed
  patterns against 7% for imports) because every reversal dips, while the longest
  dip separates them completely, 45-50ms for every designed pattern against 420ms
  for the reported clip and 3,490ms for the worst. And what is authored is not
  what loads -- `NormalizePatternDefinition` resampled one clip from 9,109ms and
  32 clean points to 10,470ms and 21 fractional ones, a 1.15x stretch that turned
  a 42%/s floor into 36.6%/s -- so validation reads `BuiltinPatternDefinitions()`
  rather than its own arithmetic. 59 of 171 survive; the catalog is 87 patterns
  and the composed prompt falls to **17,589 B (~4,397 tokens)**, against ~15,949
  before this line of work began.
  `docs/pattern-quality.md` is the plain-language guideline for both failure
  modes, the geometry that constrains them, and which script to reach for. Three
  tests that pinned curated ids or a fixed built-in count now resolve them, so a
  future re-curation cannot fail unrelated tests. gofmt, go vet, golangci-lint
  (0 issues), full Go tests and the CGO_ENABLED=0 build pass.

- **2026-08-01** - Restored model ownership of embodied chat motion and closed
  two follow-on defects in the bulk pattern import. Read-only inspection of the
  active session showed `Fuck me` produced a model-authored start, while `Suck
  me` and `kiss it` produced no motion and never entered the engine. The prompt
  and positive permission matcher now understand those embodied requests, but
  the stopped-state omitted-motion fallback was removed: the model chooses
  `start`, `target`, or no action, while negation/meta-conversation, capability,
  state, speed/range, engine, Stop-epoch, and transport gates remain
  deterministic. Ordinary chat retains nonzero-temperature/top-p sampling, so
  the choice can vary without introducing a backend coin flip. Two isolated
  live runs against the installed Gemma/llama.cpp model selected starts for all
  three inputs without an engine or transport.
  The live evaluator accepts the managed runner's backend-reported fallback
  port instead of assuming 8080. Separately, all 171 Rockfire files remain
  active through a synchronized, test-enforced v3 manifest and ordinary catalog
  controls: 165 unsafe source curves are resampled, low-prominence reversals are
  removed, and 170 are visibly experimental while `Easy Drive 4` remains
  normally labeled. No `curated-*` filename receives an exact-timing exemption.
  The relabel tool is repository-relative, Python generation is offline-only,
  and the Go bulk import requires explicit experimental acknowledgment.
  Plain/stripped zero-CGo binaries are 23,496,192 / 16,949,248 bytes
  (+545,792 / +534,528 from the quarantine tree). A fresh isolated launch
  listened in 107.0 ms and returned `/healthz` in 139.1 ms. The Pattern Library
  again exposes `experimental` as a visible/filterable review status instead of
  hiding it with implementation-only tags; the canonical web
  build is 1,535,379 raw / 756,133 gzip bytes (-15 / -11). Full Go tests, vet,
  golangci-lint, all 357 frontend tests,
  typecheck, production build, script checks, and live Gemma evaluation pass.
  Local race execution remains unavailable because `gcc` is absent; CI retains
  the mandatory race gate. No hardware command was issued.
- **2026-08-01** - Made managed llama.cpp context allocation explicit and
  quarantined a pattern-catalog safety regression. Settings > Model now offers
  backend-reviewed 16,384/32,768/65,536/131,072-token values only for the
  app-owned runner, persists 32,768 by default, invalidates a stale managed
  provider when changed, and passes the value as `--ctx-size`; external
  llama.cpp and Ollama keep ownership of their context. The UI and docs state
  the RAM/VRAM and prompt-fit tradeoff without claiming the unmeasured larger
  values are faster. A read-only `motion_trace.v3` investigation of a reported
  35% speed-limit failure found the semantic target correctly clamped at 35%,
  while selected `curated-fast-drive-20` contained 40 ms reversals that a broad
  imported-curve test exemption had allowed into the enabled catalog. All 171
  bulk generated clips are removed from active built-ins and prior builtin rows
  are purged on reconciliation; their source remains available for review, and
  user-owned imports are preserved. Exact timing exemptions now require either
  `hard-and-regular` or `playful-jerk` plus the `curated` tag. Accepted startup
  calibration excursions retain the raw observed position for the skip test, so
  clamping cannot bypass verified acquisition. No hardware command was issued;
  capped post-fix Cloud validation remains open under R1. The canonical browser
  build is 1,535,394 raw / 756,144 gzip bytes (+2,749 / +874), with the startup
  path +1,246 / +284 bytes. Full Go tests, vet, golangci-lint, the zero-CGo
  build, live-tag compilation, all 357 frontend tests, typecheck, localization,
  and production build pass. Local race testing remains unavailable because the
  Windows host has no C compiler; CI retains the mandatory race gate.
- **2026-08-01** - Recovered a real-device startup failure and removed a managed
  LLM allocation mismatch. The Handy reported slide 0-100% as absolute
  5.00-102.83 while parked at 4.00, placing it 1.02% below its own calibrated
  minimum and just outside the shared 1% tolerance. Calibration sanity now has
  a separate 3% bound while commanded lead-in arrival remains at 1%. A Cloud
  REST check started Stroke at 5%, remained running 3.153 seconds later, then
  stopped successfully. The `motion_trace.v3` export contained 18 rows with no
  drops; relevant Cloud calls were 302-317 ms and preflight Stop through Play
  spanned 1.95 seconds. Sampling, sanitization, arrival verification, dispatch,
  and Stop semantics were intentionally unchanged. Separately, two dead-parent
  llama-server processes left by force-killed app instances were removed before
  an isolated same-model benchmark. The model-default 262k/four-slot server took
  19.512 seconds for a 6,842-token prompt and 47-token response; a 32k/single-slot
  server took 2.204 seconds in the same single-request probe. Managed mode now
  pins that bounded launch shape, while GPU offload, Flash Attention, batching,
  and prompt caching stay automatic; repeated and simultaneous-TTS trials remain
  open.
- **2026-07-31** - Cut chat latency and made personas actually change the voice.
  A report that replies had slowed traced to the curated funscript import: it
  added 171 built-ins, all seeded enabled, taking the composed system prompt from
  roughly 1,738 tokens to **15,949**, of which the pattern catalog was **93.8%**.
  Neither suspected cause contributed - the replacement pattern names average
  12.9 B, and the persona sections are absent entirely when no lore is set. The
  imported labels were also unusable for selection: every part of a source script
  shared one name, description and tag set ("... Part 1/7" through "Part 7/7")
  while the parts differ in measured intensity by 2.04x at the median and up to
  12.45x, so the model saw seven indistinguishable options that feel nothing
  alike. Span is 100% of range at every percentile, so the relabelling carries
  pace and rhythm rather than depth: five intensity bands measured across the
  whole catalog (Gentle/Easy/Steady/Fast/Intense, 10-800 %/s) crossed with a
  rhythm word from stroke-speed variance, ordered by intensity within each band.
  That removed 26,385 B of catalog payload. The catalog encoding then changed from
  an array of JSON objects to one delimited line per pattern, because five
  repeated keys cost about 62 B per entry against roughly 65 B of actual label --
  at two hundred patterns the punctuation cost as much as the content. Weight is
  emitted only once feedback has moved it off the default, since the preference
  rule cannot apply while every entry is equal. Two remaining duplicates went
  after that: the fifteen velocity-authored descriptions were carrying padding
  around their shape and their "when to reach for it" signal (1,689 -> 992 B
  authored), and only the leading two tags per pattern now reach the model, since
  tags were the largest single item left at 5.8 KB and the tail of each list
  earns none of it -- an imported clip carries its source's role rather than
  anything about its motion, repeated identically across every part of a script,
  so it cannot separate the entries the model must choose between. The library
  keeps the full tag list, so UI filtering is unchanged. Catalog 32,144 ->
  **16,118 B**; live composed prompt **40,706 -> 24,680 B (~6,170 tokens)**,
  against ~15,949 tokens before any of this work, verified through
  `/api/diagnostics/prompt-composition`. Escaping that `json.Marshal` used to
  provide is now this package's own job, so `promptTableField` collapses
  whitespace and strips the delimiter and
  `TestCatalogRowsCannotBeForgedByPatternLabels` asserts a hostile pattern name
  cannot forge a row. A weight-ranked cap on catalog size was prototyped and
  backed out: with every weight at the default it pruned by name, dropping
  hand-designed patterns in favour of bulk imports.
  Personas changed on three prompt seams. The description arrived as a bare
  labelled fact under a profile that said to use it "only for identity and reply
  wording", so a character sheet read as trivia; it now states what it is and asks
  the model to play it, with the injection guard kept as a separate, unweakened
  sentence. Lore now says it is background fact rather than a manner to imitate,
  naming the description as the source of manner. Repetition of one pet name
  traced to the anti-repetition rule listing sentence structure, key nouns and
  sensation focus - a term of address is none of those, so nothing discouraged it
  while three recent lines containing it read as an established habit; terms of
  address are now named. All five prompt locales match, and the editor states that
  the model reads the description every reply and that lore is separate. gofmt,
  vet, golangci-lint (0 issues), full Go tests, typecheck, 354 frontend tests, and
  the 1,330-key x 5-locale audit pass.

- **2026-07-31** - Stabilized managed Faster Qwen output after a real 2 MiB
  retained-audio rejection and highly variable speech. The core now retains up
  to 8 MiB per playable clip and nine clips (72 MiB worst case), while the
  managed server defaults to fixed seed `1337`, performs one short hidden
  streaming warm-up, and applies a text-proportional generation ceiling.
  Fixed-seed first and second visible requests produced identical 334,124-byte
  WAVs after a 12.3-second cold model start. Before the ceiling, a four-word
  varied-seed request ran to 6,858,284 bytes (about 143 seconds); two equivalent
  final varied requests completed in 1.07/1.24 seconds as 103,724/134,444-byte
  WAVs (2.16/2.80 seconds). The reported reference is valid 48 kHz mono PCM but
  lasts 19.702 seconds with 6.668 seconds of detected silence across 15 gaps;
  the GUI and docs now recommend a clean exact-transcript 3-to-10-second
  excerpt. Go vet, changed-package tests, Python compilation, all 352 frontend
  tests, localization/typecheck/build, and pure-Go app/worker builds pass. The
  full local Go run passes outside four sandbox-blocked Ollama symlink tests;
  local race remains unavailable without `gcc`, and CI is authoritative for
  both. Plain/stripped binaries are 22,945,792 / 16,410,112 bytes (+9,728 /
  +6,144). English startup is 722,734 / 192,425 raw/gzip (+2,266 / +385); all
  HTML/CSS/JS and complete output are 1,083,326 / 314,668 and 1,527,562 /
  752,095 (+4,996 / +559 and +4,996 / +589).

- **2026-07-31** - Made Faster Qwen reference setup GUI-owned. The command-line
  installer no longer prompts for or rejects an empty reference WAV/transcript,
  its completion output directs users to Settings > Voice, and module-state v2
  excludes those app settings while remaining compatible with v1. Backend
  status distinguishes installed runtime files from reference readiness, and a
  same-provider module update cannot erase GUI-saved reference values. Full Go
  tests, vet, lint (zero issues), the pure-Go build, all 351 frontend tests,
  localization/typecheck/build, and the Windows installer integration suite
  pass. Local race execution remains unavailable because `gcc` is absent; the
  Ubuntu CI gate remains authoritative. Plain/stripped binaries are
  22,936,064 / 16,403,968 bytes (-512 / unchanged). English startup is
  720,468 / 192,040 raw/gzip (+216 / +46); all HTML/CSS/JS and complete output
  are 1,078,330 / 314,109 and 1,522,566 / 751,506 (+1,174 / +363).

- **2026-07-31** - Integrated managed Faster Qwen3-TTS and Chatterbox choices
  into the localized source-installer decision tree. A PowerShell-only
  bootstrap now repairs WinGet and installs Git before cloning, while selected
  TTS setup provisions uv, managed Python 3.11 (Faster Qwen) or 3.10
  (Chatterbox), PyTorch, and the model without a preinstalled compiler.
  Installer-state schema 3 persists the module, CPU/CUDA, and auto-launch
  choices; ordinary updates validate and reuse installed multi-gigabyte assets.
  The Windows installer integration suite passes. These script and
  documentation changes do not alter the embedded browser payload or Go
  binary.

- **2026-07-31** - Retired NeuTTS after repeated quality acceptance failures
  and replaced it with one bounded OpenAI-compatible TTS adapter, scripted
  Faster Qwen3-TTS and Chatterbox modules, and a generic external-server
  provider. Settings schema v2 disables the removed provider safely, preserves
  private bearer credentials, and exposes explicit auto-launch ownership.
  Managed Chatterbox readiness requires `/api/model-info` to report
  `loaded=true`; worker tests cover cancellation, response bounds, WAV repair,
  credential redaction, and owned-child teardown. Its installer selects the
  pinned CUDA 12.1 or 12.8 dependency set from NVIDIA compute capability.
  Go tests, lint, installer
  integration, frontend typecheck/tests/build, and `CGO_ENABLED=0` builds pass;
  the local Windows host lacks the C compiler required for `go test -race`, so
  the mandatory Ubuntu CI gate remains authoritative. Browser and binary
  measurements are recorded in the current snapshot.

- **2026-07-30** - Replaced paired-video native controls and the 400 ms scrub
  inference window with an explicit app-owned transport and seek lifecycle.
  Play now holds the exact media anchor until the backend reports active
  script motion; scrubbing freezes immediately, issues one Stop, commits one
  timestamp, and re-arms once only when playback was intended at scrub start.
  Script filter and rate changes use the same freeze/stop/re-anchor path. The
  video speed cap now limits each authored segment delta instead of chasing a
  stale absolute target, preserving reversals and never increasing a segment's
  speed; peak-rounding diagnostics report the emitted apex reduction. Full Go
  tests, vet, lint (zero issues), the `CGO_ENABLED=0` build, all 355 frontend
  tests, typecheck, localization audit, and the production build pass. The
  transport is embedded over a transparent bottom fade and auto-hides only
  during active playback; pause, arm, seek, errors, and keyboard focus keep it
  visible. Hovering or focusing mute reveals a compact vertical volume slider.
  A current isolated browser build was checked with the paired
  `Kishiri106 By Mouth` media: a rejected arm kept the video at `00:00`, the
  transport had no horizontal overflow at 390 px or 320 px, and the console
  remained clean. Windows race execution still cannot start because no C
  compiler is installed; the mandatory Ubuntu CI race job remains
  authoritative. No real-device motion was authorized for this pass, so R25
  remains High. The complete embedded output is 1,536,190 raw / 756,484
  level-9 gzip bytes; the English startup path is 724,654 / 193,758.

- **2026-07-30** - Chat composition now follows conventional messaging
  behavior: Enter sends, Shift+Enter preserves multiline input, and an Enter
  key event during IME composition is ignored. A focused component regression
  test covers all three paths. Below 560 px, the stacked conversation no longer
  inherits the 520 px tablet minimum; its scrollback is bounded to 170-240 px.
  At the checked 320 x 700 viewport, empty scrollback falls from 315 px to
  210 px, the conversation is 329 px high, and horizontal overflow remains zero.

- **2026-07-30** - Retired the 15 built-ins the user had disabled by hand and
  replaced them with 15 velocity-authored ones. Measuring the disabled set found
  two failure modes: five stalled, spending a contiguous span under 30%/s
  (`Cascade` 2.46 s of a 6.6 s loop, `Descending Ladder` 2.04 s, `Deep, Medium,
  Short` 1.68 s, `Pendulum` 1.04 s, `Surge` 0.68 s) against 0.15 s worst for any
  retained pattern; the other ten never held a pace, averaging a 33%/s slowest
  stroke against 62%/s retained. The cause was that `Positions` and
  `TravelMillis` were independent lists, so stroke velocity was never designed --
  `Cascade` put a 14-unit and an 84-unit stroke on nearly the same duration.
  Replacements derive travel time from an intended stroke velocity and reach the
  cycle floor by repeating their phrase instead of letting `mustFitCatalog`
  stretch every timestamp, which had slowed `Descending Ladder` 1.22x. Cycles run
  6.7-12.4 s and no two replacements are near-duplicates by shape. The former
  screening rule rewarded reach *variety*, which measurement contradicts -- the
  disabled set was the more varied one -- so it is replaced by a speed envelope
  taken from the retained patterns, admitting all 13 and rejecting 12 of the 15
  retired (`Sway`, `Rolling`, and `Double Tap` sit inside the retained range).
  `TestAdaptiveCatalogFramesReduceSubtleStairSteps...` was restated: its
  "adaptive beats fixed by 10%" margin came from the stalling patterns
  manufacturing the fixed-frame baseline, not from the framer. Live catalog worst
  stall is now 172 ms, down from 2,475 ms. Retirement reuses the existing
  `seedBuiltins` delete, so feedback rows cascade away. gofmt, go vet,
  golangci-lint (0 issues), and full Go tests pass.

- **2026-07-30** - Replaced passive read-only controller status with an
  explicit **Take control** action. Handoff marks every browser read-only,
  invokes global Emergency Stop on a detached bounded context, and transfers
  ownership only after the Stop attempt completes; concurrent takeover is
  rejected and an unconfirmed physical Stop remains a visible warning. Browser
  controller IDs are now tab-scoped instead of shared through `localStorage`;
  reloads retain their ID while new and duplicated tabs replace copied session
  state. Backend concurrency/failure tests, eight focused frontend tests, all
  337 frontend tests, the 1,318-key localization audit, full Go tests/vet,
  TypeScript, production build, and golangci-lint pass. English startup is
  706,223 / 189,486 raw/gzip (+3,224 / +729); all HTML/CSS/JS is
  1,066,034 / 312,220 (+6,629 / +1,778); complete embedded output is
  1,510,270 / 749,617. Pure-Go binaries are
  23,008,256 plain / 16,441,344 stripped bytes. Windows race testing cannot
  start without `gcc`; the unchanged Ubuntu CI race gate remains authoritative.

- **2026-07-30** - Added versioned local persona portability. The leading
  persona utility tile now has equal New and Import halves, while the editor
  exports the persisted persona and blocks export during unsaved/in-flight text
  or lore edits. Bounded `.mhpersona` ZIPs carry a strict JSON manifest,
  optional validated JPEG, lore, and a selected behavior profile; imports mint
  fresh persona/lore/profile IDs, trust local built-in profiles by ID, and
  exclude sessions, timestamps, settings, memories, anatomy, capability gates,
  and motion limits. Unknown paths/fields/schema versions, asset mismatches,
  oversized compressed or decompressed entries, malformed portraits, and
  non-controller imports are rejected. Full `go test ./...`, vet, lint (zero
  issues), all 328 frontend tests, the 1,311-key localization audit, typecheck,
  and production build pass. Windows cannot run `go test -race` without a C
  compiler; the unchanged Ubuntu race gate remains authoritative. English
  startup is 702,999 / 188,757 raw/gzip; all HTML/CSS/JS is 1,059,405 /
  310,442; complete embedded output is 1,503,641 / 747,839. Pure-Go binaries
  are 22,987,776 plain / 16,424,448 stripped bytes.

- **2026-07-30** - Separated notification event consumption from visible
  history. A cleared backend completion can no longer be recreated by the next
  `/api/state` snapshot, and current-session history, read state, and a bounded
  consumed-source ledger survive reloads in `sessionStorage` without adding
  database state. New scan/job completion timestamps still produce new events;
  malformed or unavailable browser storage falls back to in-memory behavior.
  Full `go test ./...`, vet, lint (zero issues), focused
  clear/remount/read regressions, all 324 frontend tests, the 1,307-key
  localization audit, typecheck, and the production build pass. English
  startup is 699,807 / 187,885 raw/gzip; all HTML/CSS/JS is 1,055,388 /
  309,352; complete embedded output is 1,499,624 / 746,749.

- **2026-07-30** - Replaced Autopilot's coupled segment/speech loop with
  independent backend-owned clocks. Motion planning runs ahead of its deadline
  while the current pattern continues; a model hold only reschedules and never
  retargets the engine. Motion and speech use separate strict JSON contracts,
  categorical `soon` / `normal` / `later` timing inside user bounds, and
  independent random streams so speech preferences cannot perturb pattern
  selection. Interactive chat cancels and blocks stale autonomous inference.
  Speech waits for TTS capacity and, when audio is enabled, starts its next
  interval after browser playback acknowledgement with a bounded fallback.
  The Chat sidebar exposes separate motion and speech presets, a hard-off
  speech choice, custom bounds, adaptive timing, and speech-motion authority;
  its 1280x720 review keeps the complete motion status visible and removes an
  empty voice-section divider. Full `go test ./...`, vet, lint (zero issues),
  322 frontend tests, the 1,307-key localization audit, typecheck, production
  build, and `CGO_ENABLED=0` plain/stripped builds pass. Local race execution
  remains unavailable because `gcc` is absent; CI retains the mandatory race
  gate. Plain/stripped binaries are 22,873,600 / 16,339,968 bytes. English
  startup is 698,383 / 187,404 raw/gzip; all HTML/CSS/JS is 1,053,964 /
  308,871; complete embedded output is 1,498,200 / 746,268. No hardware motion
  was issued.

- **2026-07-29** - Hardened Phase 19 after an independent implementation
  review. Current-schema validation now requires every v16/v17 persona column,
  index, and lore cascade; clearing to the Settings-backed persona persists as
  an explicit new-chat choice; datastore failures no longer silently change
  reply identity. Persona selection and editing serialize with chat generation
  and Autopilot lifecycle, while committed persona/lore mutations no longer
  depend on a second response-assembly read. Portrait validation decodes the
  complete JPEG, erasure failures remain retryable, and startup reconciles
  missing, interrupted, and orphaned files. Relevant lore supports Han, kana,
  and Hangul phrases while retaining Latin whole-word matching. The browser
  consumes server-owned lore modes and keyword limits, counts Unicode code
  points like Go, and rejects incomplete persona contracts instead of inventing
  enums or bounds. Non-loopback HTTP binds now fail until authenticated HTTPS
  LAN support exists, and persona joins the enforced motion/transport import
  boundary. Full `go test ./...`, vet, lint (zero issues), 321 frontend tests,
  localization audit, typecheck, production build, and a `CGO_ENABLED=0` build
  pass. Local race compilation remains unavailable because `gcc` is absent; CI
  retains the mandatory race gate. Plain/stripped binaries are 22,768,640 /
  16,255,488 bytes. English startup is 691,182 / 185,815 raw/gzip;
  HTML/CSS/JS is 1,041,806 / 305,556; complete embedded output is 1,486,042 /
  742,953 (+821 / +237 against the checked-in bundle). The Pattern Library
  navigation icon was also replaced with a complete stacked-gallery symbol. No
  hardware motion was issued.

- **2026-07-29** - The engine snapshot now separates a clock-sampled
  `current_sample` from `last_sample`, which remains the accepted buffer tail.
  Motion SSE publishes at the engine's 125ms sampling cadence; the shared Handy
  visualizer projects the current semantic point through the active stroke
  window and reverse direction, then uses a matching 130ms linear transition.
  Pause freezes the current estimate, and deterministic engine tests guard both
  live advancement and buffer-tail separation. Reverse direction moved from
  Chat to a right-aligned row in the connection manager; two horizontal range
  rows keep that control block at 107px, below the former limits-only layout.
  The notification panel is 360px wide with 30px commands, a separated
  management group, and the standard trash icon. The persona editor desktop cap
  is 960px while the mobile window still leaves 10px above global Stop. At
  1280x720 and 390x844, all reviewed surfaces had zero horizontal overflow.
  `CGO_ENABLED=0` binaries are 22,710,784 / 16,212,480 bytes plain/stripped;
  startup UI is 689,355 / 185,173 raw/gzip and complete embedded output is
  1,484,215 / 742,311.


- **2026-07-29** - Replaced the Personas editor drawer with one centered modal
  window over the unchanged, dimmed grid. The window locks page scroll, moves
  focus to Close, traps Tab while retaining the global emergency Stop in the
  focus cycle, restores focus on close, and keeps its header and action row
  fixed around one bounded scroll body. Editor sections use dividers instead of
  nested cards. The Personas heading and grid now share the 1,180px wide
  workspace container, and grid tracks explicitly start-align, fixing the
  Firefox-only 100px tile offset. Its desktop width now reaches 1,180px rather
  than leaving the paired form fields constrained to 760px, and it centers in
  the routed workspace so that width cannot overlap the rail Stop control. The
  design doc and SVG layout sketch now describe the shipped overlay. A
  390x844 Firefox pass also caught and fixed
  the global Stop bar covering the modal actions; the dialog now reserves the
  mobile footer while the backdrop continues to cover the viewport. All 315
  frontend tests, the 1,279-key localization audit, typecheck, production
  build, `go test ./...`,
  `go vet ./...`, and lint (zero issues) pass. The English startup payload is
  686,751 raw / 184,757 gzip bytes (+872 / +181); all HTML/CSS/JS and complete
  embedded output are 1,037,375 / 304,498 and 1,481,611 / 741,895
  (+872 / +181 each). Plain/stripped binaries are 22,704,640 / 16,206,848
  bytes (+1,024 / +1,536), both within budget. No hardware motion was issued.
- **2026-07-29** - Stabilized the persona editor and aligned its chat selector.
  Lore loading now follows the persona ID instead of parent callback identity,
  preventing app-state polling from clearing and rebuilding the lore section.
  The drawer keeps its header and action bar fixed around one bounded scroll
  body; the page reserves desktop space for the drawer and uses consistent
  portrait tracks. Chat now presents the persona selector as a box-shaped
  dropdown aligned with the session tabs. The generic MagicHandy profile is now
  listed in both surfaces as a backend-provided view of global model settings;
  selecting it leaves the session persona ID empty and does not create a second
  editable database row. Regression tests cover settings synchronization,
  callback-identity rerenders, one lore request, and persistent content. All 314
  frontend tests, 1,279-key localization validation, typecheck, production
  build, `go test ./...`, `go vet ./...`, and lint (zero issues) pass. An
  isolated 1280x986 browser run held the drawer at the same 806px scroll offset
  across repeated backend polls; logs showed one lore request after opening
  instead of the prior repeated requests. No hardware motion was issued.
  Against the preceding build, the English startup payload is 685,879 raw /
  184,576 gzip bytes (+3,329 / +674); all HTML/CSS/JS and complete embedded
  output are 1,036,503 / 304,317 (+3,660 / +736) and 1,480,739 / 741,714
  (+3,660 / +736). Plain/stripped binaries are 22,703,616 / 16,205,312 bytes
  (+8,192 / +5,632), both within budget.
- **2026-07-29** - Completed the bounded persona-lore slice and corrected the
  preceding persona foundation after review. Persona prompt sets now select the
  actual interactive and Autopilot prompt, default focus applies only to an
  unscoped start when area focus is enabled, and assistant provenance drives
  portraits, speaker names, and mid-session persona dividers. Schema v17 stores
  at most 8 enabled-or-disabled lore entries, 500 characters each and 2,000 in
  aggregate, with Off, Relevant only, and Full prompt modes; relevant matching
  uses normalized whole-word or phrase boundaries and unknown persisted modes
  fail closed. Lore is JSON-quoted as data before the code-owned response and
  motion contracts. A backend-exact diagnostics inspector reports prompt
  sections, character counts, model, prompt set, persona, and included lore,
  while an opt-in `liveeval` harness measures 0/500/1,000/2,000-character model
  budgets without reaching the motion engine or a transport. The v16 migration
  now preserves an incompatible legacy Rockfire `personas` table instead of
  failing or overwriting it. Full `go test ./...`, vet, lint (zero issues), the
  live-evaluation compile check, localization audit, all 312 frontend tests,
  typecheck, production build, and plain/stripped `CGO_ENABLED=0` builds pass.
  Local race execution remains unavailable because MinGW `gcc` is absent; CI
  retains the mandatory Ubuntu race gate. The configured llama.cpp model was
  not loaded, so model-specific lore baselines remain explicitly unmeasured.
  Isolated fake-transport browser checks covered the persona grid/editor and
  prompt inspector at 1280x720, plus 390x844 overflow metrics, with no console
  errors or horizontal overflow. No hardware motion was issued. Against the
  preceding build, the English startup payload is 682,550 raw / 183,902 gzip
  bytes (+35,796 / +8,060); all HTML/CSS/JS and complete embedded output are
  1,032,843 / 303,581 (+57,633 / +16,788) and 1,477,079 / 740,978
  (+57,633 / +16,788). Plain/stripped binaries are 22,695,424 / 16,199,680
  bytes (+359,936 / +276,480), both within the 30 MB budget.
- **2026-07-29** - Added 21 opt-in appearance palettes from the surviving
  scratch mockups while preserving Steel Azure as the default. The backend
  owns the closed theme catalog, validates and persists selection in SQLite,
  publishes supported choices with the settings snapshot, preserves selection
  across updates from older clients, and falls back safely when a retired value
  is loaded. Settings presents concise names and color swatches in a compact,
  accessible radio list; all palettes change neutral and interactive tokens
  only. Canonical green, amber, and red safety semantics remain unchanged, and
  the emergency Stop button has no shadow or glow in any theme. A static
  contrast audit passed WCAG AA text pairs and 3:1 interactive boundaries for
  every palette. The localization audit covers 1,197 keys in all five locales.
  All 291 frontend tests, typecheck, production build, `go test ./...`, vet,
  lint, and the `CGO_ENABLED=0` build pass. An isolated fake-transport browser
  run covered Steel Azure, Deep Violet, Warm Titanium, and High Contrast at
  1280x720 plus the one-column picker and fixed Stop clearance at 390x844.
  Saving changed the backend snapshot and survived reload; all views remained
  free of horizontal overflow and console errors, and computed Stop shadow was
  `none`. The first desktop pass exposed an incomplete tinted half-row, so the
  final picker uses container-aware one/two/four-column tracks and balances its
  two-item final row. No hardware motion was issued. Against the preceding
  2026-07-29 build, the English startup payload is 646,754 raw / 175,842 gzip
  bytes (+13,264 / +3,877); all HTML/CSS/JS is 975,210 / 286,793
  (+14,307 / +4,121), and complete embedded output is 1,419,446 / 724,190
  (+14,307 / +4,121). Plain/stripped binaries are 22,335,488 / 15,923,200
  bytes (+19,456 / +19,456), both within the 30 MB budget.
- **2026-07-29** - Recovered the interrupted post-PR #146 media and settings
  follow-up. Converting the open video now follows only the new output from the
  matching successful job, ignores older same-name rows and late stale job
  snapshots, and returns to the catalog with an explicit fallback instead of
  flashing or stranding the user on "Video unavailable." Device and Model
  settings use one top-level card layer; Model permissions are no longer a
  framed fieldset nested inside the Local LLM card. The AAC target is adjustable
  from 96 through 576 kbps in 16 kbps steps, with existing AAC copied and the UI
  identifying the value as a target that FFmpeg may clamp for the source format.
  The localization audit covers 1,194 keys in all five locales. All 286 frontend
  tests, typecheck, production build, `go test ./...`, vet, lint, and
  plain/stripped `CGO_ENABLED=0` builds pass. Local race execution remains
  unavailable because MinGW `gcc` is absent; CI retains the mandatory Ubuntu
  race gate. Responsive browser capture was attempted against an isolated
  fake-transport server but the Windows browser-automation sandbox failed during
  ACL setup before it could connect; DOM hierarchy regressions and the
  production render path are covered, but no new visual viewport claim is made.
  No hardware motion was issued. Against the 2026-07-28 measurement, the English
  startup payload is 633,490 raw / 171,965 gzip bytes (+3,573 / +824);
  all HTML/CSS/JS is 960,903 / 282,672 (+6,959 / +2,098), and complete embedded
  output is 1,405,139 / 720,069 (+6,959 / +2,098). Plain/stripped binaries are
  22,316,032 / 15,903,744 bytes (+8,704 / +8,192), both within the 30 MB budget.
- **2026-07-28** - Consolidated media library management and shell feedback.
  Settings > Media now keeps locations, startup behavior, missing-entry cleanup,
  thumbnail generation, and compatibility conversion in one scan-options group.
  Manual and explicitly opted-in startup scans use the same bounded scanner,
  cancellation state, structured summary, and follow-up path. Cleanup defaults
  on but deletes only catalog rows and owned thumbnails after a root is read
  completely; source media and unseen entries under unavailable or partial
  roots are always preserved. A shell notification center adapts Stash's
  visible task model into backend-derived Activity, current Attention, and
  bounded session Recent sections, with toasts retained in the same history and
  only one top-bar disclosure open at a time. Desktop 1440x900 and mobile
  390x844 rendered checks found no overflow, clipping, fixed-Stop overlap, or
  blank state card; testing used the fake transport and issued no hardware
  motion. All 281 frontend tests, the 1,190-key localization audit, typecheck,
  production build, `go test ./...`, vet, lint, and plain/stripped
  `CGO_ENABLED=0` builds pass. Local race execution remains unavailable because
  MinGW `gcc` is absent; CI retains the mandatory Ubuntu race gate. Against the
  prior checked-in build, the English startup payload is 629,917 raw / 171,141
  gzip bytes (+19,019 / +4,066); all HTML/CSS/JS is 953,944 / 280,574
  (+35,446 / +8,636), and complete embedded output is 1,398,180 / 717,971.
  Plain/stripped binaries are 22,307,328 / 15,895,552 bytes (+48,128 /
  +46,592), both within the 30 MB budget.

- **2026-07-26** - Multilingual UI, installer, and chat prompts. English,
  Spanish, Brazilian Portuguese, Simplified Chinese, and Japanese now share
  1,028-key browser catalogs with strict key, placeholder, encoding, static
  string, toast/confirmation, and sentence-fragment audits. UI and built-in chat
  reply languages persist independently; non-English catalogs lazy-load, the
  localized installer changes language before its remaining decision tree,
  updates preserve both choices, and `change-language.ps1` provides a native-name
  recovery flow. Localized code-owned prompts preserve English JSON keys/enums,
  final output guards, capability limits, repair language, and custom-prompt
  ownership. The final local Gemma 4 12B llama.cpp matrix passed 12/12 chat-only,
  motion-intent, and malformed-repair cases across the four non-English locales
  in 15.78 seconds without constructing a motion engine or transport. All 264
  frontend tests, localization audit, typecheck/build, the PowerShell 5.1
  installer suite, `go test ./...`, vet, lint, and plain/stripped
  `CGO_ENABLED=0` builds pass. Local race execution remains unavailable because
  MinGW `gcc` is absent; CI retains the mandatory Ubuntu race gate. The English
  startup bundle is 574,771 raw / 157,870 gzip bytes; all HTML/CSS/JS is 831,834
  / 246,210 and complete embedded output is 1,276,070 / 683,607. Plain/stripped
  binaries are 21,971,968 / 15,614,976 bytes.

- **2026-07-26** - Video initiation and Firefox seek-status pass. Paired media
  now mounts immediately so browser preloading can begin while its bounded script is fetched;
  controls remain withheld until validation. The timeline response prepares one
  server-side document for promotion on first arm, deep seeks binary-search past
  old actions, and Cloud's independent physical slider/stroke reads overlap
  under the existing Stop admission. Seek feedback names the target timestamp
  while stopping, resynchronizing, and resuming, then clears only on `playing`.
  Focused coverage reproduces Firefox's pause-before-seek event order. All 253
  frontend tests, typecheck/build, the full Go suite, vet, lint, and plain plus
  stripped `CGO_ENABLED=0` builds pass. The local race suite remains unavailable:
  installed Clang targets MSVC and rejects Go's MinGW flags, while MinGW GCC is
  absent; CI retains the mandatory race gate. Against the checked-in bundle,
  Node 22 zlib level-9 measurement is +1,035 raw / +346 gzip bytes: 510,053 /
  141,425 HTML/CSS/JS and 954,289 / 578,822 complete. Plain/stripped binaries
  are 21,610,496 / 15,260,160 bytes. Physical alignment was not re-measured; the
  M3 hardware gate remains open.

- **2026-07-23** - Chat voice continuity parity: non-utility interactive chat
  adds bounded, quoted persona and user-anatomy settings, the reviewed strict
  17-value model mood persisted in existing per-message diagnostics, and three
  canonical recent assistant lines for anti-repetition. Mood is visible from
  backend active-session state and has no motion representation. Current-turn
  authorization strips model motion from chat-only requests and rejects
  negation/conversation wording. Chat Stop invalidates overlapping generations,
  publishes its sequence before transport latency, and has deterministic
  phrases/replies for every built-in language. Schema v13 keeps generated
  assistant rows outside history, mood, and cap pruning until the Stop barrier
  commits them. Prompt-only settings no longer refresh active motion, and
  utility prompt composition remains byte-identical. A follow-up review pass
  closed the issues its own audits raised: physical Emergency Stop no longer
  queues behind settings or voice-worker lifecycle locks (the shared chat
  delivery mutex is gone; speech submission is ordered by the Stop epoch and
  cancels itself if it raced one, and voice submission no longer holds the
  manager lock across a worker spawn), a Stop that lands after the reply
  commits reports only canceled motion/speech instead of contradicting
  canonical history, non-Emergency stop failures use neutral wording, and the
  current-turn gate no longer treats safety/permission questions ("is it safe
  to start moving?") or contracted negatives ("I didn't want you to start
  moving") as authorization to start the device. The rebuilt four-file browser
  payload is 943,204 bytes raw / 576,236 gzip; HTML/CSS/JS is 498,968 raw /
  138,809 gzip. `CGO_ENABLED=0` binaries measure 21,502,976 bytes plain and
  15,173,632 bytes stripped, both within budget.

- **2026-07-25** - Floating playback panel. The paired-script calibration moved
  to where it is used: a compact overlay on the Videos workspace (288x321 px)
  holding a per-video sync offset and three script filters, reachable without
  leaving the picture. The offset is now per video added to a setup-wide value,
  stored in schema v14 on `media_videos`, and applied by shifting the sync
  runtime's anchor rather than the slice point — so adjusting it during playback
  moves the video without stopping the device. Filters are smoothing (reusing
  the existing reversal stabilizer) and peak rounding (a bounded quadratic
  fillet that moves a hand-authored triangle toward a sine); both re-arm the run
  because they change accepted points, both report their measured effect, and
  the zero value is authored-exact. Peak rounding is pinned by tests that it
  never raises peak velocity, that its reduction is bounded and grows with the
  window, that each corner is capped by its own leg, and that a script too dense
  for the fillets plays unrounded rather than thinned. Payload is 953,185 raw /
  577,833 gzip; HTML/CSS/JS 508,949 / 140,812; binaries 21,577,728 plain and
  15,235,584 stripped. Filter feel is not verified on hardware.

- **2026-07-24** - Paired-script timing pass. A report that motion ran slightly
  ahead of the video resolved into three causes: the HSP play timestamp was
  captured before a network round trip that refreshes the Handy clock offset and
  returned stale (worst at the first play of a session and at every 5-minute TTL
  expiry, which explains the intermittency); that timestamp described a
  different instant than the origin the engine clock is built on; and resuming
  aligned the video a moment before the seek and decoder restart it then paid
  for, leaving a one-directional offset inside the tolerated band. A simulated
  two-leg network measures the timestamp/origin distance at 361 ms before and
  1 ms after. Settings > Media gains a bounded script offset for authoring bias,
  display latency, and device lag, which code cannot remove. A defect found in
  live verification and not by the unit tests is pinned separately: the public
  settings projection built MediaSettings field by field, so the new value saved
  and every read returned zero. Payload is 945,025 raw / 575,933 gzip;
  HTML/CSS/JS 500,789 / 138,912; binaries 21,530,112 plain and 15,197,184
  stripped. Hardware timing is not verified here.

- **2026-07-28** - Retired the manual pattern Focus range. The authored-span
  correction already expands a focused loop pattern into its requested named
  area automatically; the separate persisted range was a niche outer envelope,
  not part of that fix, and its placement beside global connection limits
  implied that video obeyed it when video deliberately does not. The slider,
  quick API fields, and persisted settings fields are removed; legacy values
  are ignored so they cannot survive invisibly. Named area focus, the automatic
  20-point minimum, and clock-locked media exclusion remain unchanged. All 276
  frontend tests, localization audit, typecheck/build, the full Go suite, and
  vet pass. The English startup payload is 610,898 raw / 167,075 gzip bytes;
  all HTML/CSS/JS is 918,498 / 271,938 and complete embedded output is
  1,362,734 / 709,335. Plain/stripped `CGO_ENABLED=0` binaries are 22,259,200 /
  15,848,960 bytes.

- **2026-07-24** - Motion focus and reversal follow-up. Two reports shared one
  cause: the reversal ramp was a fixed 75 ms of authored curve time, so it did
  not shrink when playback slowed or a focus window compressed the stroke, and a
  focused pattern shrank twice because the window scaled the whole semantic
  range rather than the pattern's own span. The ramp is now an acceleration
  budget, a confined loop pattern fills its window, focus windows below 20
  points are refused rather than delivered as a hold, and the user has a live
  **Focus** range that chat zones subdivide instead of escaping. Measured over
  the catalog at 20% speed with whole-percent output, rounded stationary time
  fell from 11,910 ms to 1,048 ms with fewer wire points, at a cost of 0.05
  percentage points of peak wire error. The rebuilt browser payload is 943,580
  bytes raw / 575,567 gzip; HTML/CSS/JS is 499,344 raw / 138,546 gzip.
  `CGO_ENABLED=0` binaries measure 21,522,944 bytes plain and 15,190,528
  stripped, both within budget. Hardware feel is not verified here.

- **2026-07-22** - Video and pattern continuity follow-up: the retained failing
  trace proved parsing and slicing were source-exact, but exposed two later
  defects. Cloud accepted only about 2.1 seconds ahead, and media sampling then
  contracted every position around 50% by the configured maximum. At 30%,
  `81 -> 41 -> 66` became about `59.3 -> 47.3 -> 54.8`, turning subtle authored
  strokes into near-resolution movement with a perceived dwell at reversals.
  Clock-locked Cloud media now maintains a batched 10-second lead under the
  100-point owner cap, emits exact authored knots without synthetic one-second
  chunk points, and preserves authored video timing and position by default.
  Settings > Media adds an opt-in causal speed cap; changing its effective value
  Stops and re-arms media without stopping unrelated patterns. Startup remains
  independently speed-bounded. A capped Cloud run kept sixteen 750 ms
  heartbeats `following` with 1 ms calibrated drift and 327-364 ms successful
  append latency; a 01:16 to 01:30 seek re-armed once and stayed healthy.
  Pattern/program speed remains timeline-based, and a capped pattern trace had
  no duplicate positions or explicit holds. The full Go suite, 228 frontend
  tests, typecheck, build, vet, lint, and `CGO_ENABLED=0` build pass. Embedded UI
  is 937,161 raw / 574,432 gzip bytes; stripped binary is 15,059,968 bytes.
  Subjective continuity and matched Browser Bluetooth/Intiface evidence remain
  the acceptance gate.

- **2026-07-22** - Position-aware Cloud startup: the first capped continuity
  run exposed an unbounded first action because HSP's `t=0` point was treated
  as if its later segment timing also constrained acquisition from an unknown
  physical position. Start/Resume now Stop stale HSP, read slider/stroke state,
  widen rather than narrow around the current position, play a speed-bounded
  engine-owned HSP lead-in, verify arrival, then apply the requested window and
  begin the main/media clock. Live firmware then proved its relative position
  field is scoped to the active stroke window; an absolute-coordinate repeat
  measured 29.33 mm, led to the 24.57 mm target, verified 24.67 mm at zero
  speed inside the final 20-80% window, and only then played the main stream.
  The full capped validation ended with a successful Stop. Automated coverage
  pins a 90%-to-20% move at a 20% cap to 3.5 seconds and proves Emergency Stop
  prevents main playback; subjective confirmation of first-action feel remains
  open.

- **2026-07-22** - Cloud startup arrival sequencing: a failed video trace showed
  the physical slider still catching up after the scheduled lead-in duration.
  The engine had issued Stop before observing arrival, freezing motion short of
  the target and making repeated starts inch forward. Startup now leaves the
  final lead-in target active for up to six cancelable physical reads, Stops
  only after stationary in-window arrival, and verifies once more after Stop.
  Automated coverage pins delayed convergence, bounded fail-stop, post-Stop
  drift rejection, and Emergency Stop during polling. A capped 10% Cloud run
  then moved from 92.00 mm (88.93%) to the 5.00 mm endpoint, observed and
  post-Stop verified 4.67 mm at zero reported speed, started the main stream,
  and ended with Stop HTTP 200. All 128 concurrent `/api/state` probes
  succeeded in 1-5 ms, ruling out a startup-held core-state lock.

- **2026-07-22** - Paired-video timeline clarity follow-up: corrected extrema
  bucketing that attached both ends of every sparse segment to the later
  endpoint's screen column, creating false vertical bars. The 88 px
  multi-color plot is now a 60 px high-contrast azure position trace with
  same-pixel dense extrema, sparse guides, a smoothed three-pixel activity
  rail, and an outlined playhead. Rendered fake-transport QA at 1280x720 and
  390x844 covered a 3,536-action script, measured the timeline at 60 px on both
  viewports, found no horizontal overflow, and produced a clean browser
  console. All 223 frontend tests, typecheck/build, `go test ./...`,
  `go vet ./...`, `golangci-lint`, and the `CGO_ENABLED=0` build pass.
  HTML/CSS/JS is
  490,439 raw / 136,606 gzip bytes; complete embedded output is 934,675 /
  574,033 (+799 / +270 from M1-M2). No dependency or runtime-memory budget
  moved.

- **2026-07-22** - Phase 18 M1-M2 paired-video playback: exact-basename
  funscripts now load through one jailed 16 MiB / 100,000-action parser, render
  in a hideable intensity timeline below the native video, and run as finite
  linear targets through the shared motion engine. Play holds the video until
  admission; pause, seek, rate change, media stall/error, end, close, drift,
  timeout, and Emergency Stop use explicit Stop/re-arm semantics. Per-player
  session/sequence fences reject reordered close and arm requests. Rendered
  fake-transport QA at 1280x720 and 390x844 exercised a 3,536-action script,
  play/pause/live seek/end, timeline hide/show, responsive layout, and a clean
  browser console; no real-device alignment claim is made before M3. All 222
  frontend tests, typecheck/build, `go test ./...`, `go vet ./...`, pinned
  `golangci-lint` v2.12.2, and the `CGO_ENABLED=0` build pass. The local race
  build remains unavailable because `gcc` is absent; CI retains the mandatory
  Ubuntu race gate. HTML/CSS/JS is 489,640 raw / 136,336 gzip bytes; complete
  embedded output is 933,876 / 573,763 (+17,789 / +5,311 from `main`).
  Plain/stripped binaries are 21,275,648 / 14,995,456 bytes.

- **2026-07-22** - Browser-style Chat tab compaction: session tabs now prefer
  236px, share available width evenly, and stop at 112px desktop / 104px narrow
  before horizontal overflow. The native scrollbar is hidden; wheel input,
  keyboard focus, active-session changes, and strip resizes reveal overflowed
  tabs while New Chat retains its protected hit area. Rendered 1600x900,
  1280x720, and live-resized 390x844 checks measured 236 / 193 / 104px tab
  widths, kept the active tab fully visible, and found no page overflow or New
  Chat overlap. All 209 frontend tests, typecheck/build, `go test ./...`,
  `go vet ./...`, `golangci-lint`, and plain/stripped `CGO_ENABLED=0` builds
  pass. HTML/CSS/JS is 471,851 raw / 131,025 gzip bytes; complete embedded
  output is 916,087 / 568,452 (+783 / +296). Plain/stripped binaries are
  21,155,328 / 14,898,176 bytes. The local race build remains unavailable
  because `gcc` is absent; CI retains the mandatory gate.

- **2026-07-22** - Chat tab visual correction: the protected New Chat slot now
  uses a 32 px borderless-at-rest icon aligned to the tab-label baseline. Active
  tabs use one symmetric top-corner surface and bottom accent without the former
  three-sided outline. Focus moves to the complete compound tab shape instead
  of stopping between its label and menu segments. Rendered 1280x720 and
  overflowing 390x844 checks confirmed that New Chat remains the center-point
  hit owner with no overlap. HTML/CSS/JS is 471,068 raw / 130,729 gzip bytes;
  complete embedded output is 915,304 / 568,156 (+524 / +90). Plain/stripped
  `CGO_ENABLED=0` binaries are 21,154,816 / 14,897,664 bytes.

- **2026-07-21** - Cloud buffer continuity and Chat tab hit targets: a 194-row
  live trace showed ordinary HSP adds acknowledged with only 80-125 ms left in
  the preceding buffer and three responses after its tail, including -540 ms
  on a 958 ms request. Cloud now declares a 1.5-second accepted-buffer floor,
  the engine reaches it before Play, lead selection reserves the dispatch tick,
  and checks use the actual emitted tail. API v3 HTTP 200 `error` envelopes now
  fail without advancing the HSP index. The current device check returned
  `DeviceNotConnected`, so no automated motion was attempted and the capped
  physical rerun remains open. Chat gives New Chat a separate 46 px trailing
  slot and omits actionless menu triggers; 1280x720 and overflowing 390x844
  checks found no blocked or overlapping hit area. All 208 frontend tests,
  typecheck/build, `go test ./...`, `go vet ./...`, `golangci-lint`, and plain
  plus stripped `CGO_ENABLED=0` builds pass. HTML/CSS/JS is 470,544 raw /
  130,639 gzip bytes; complete embedded output is 914,780 / 568,066 (+330 /
  +73). Plain/stripped binaries are 21,154,304 / 14,897,152 bytes. The local
  race build remains unavailable because `gcc` is absent; CI retains the gate.

- **2026-07-21** - Managed LLM endpoint and Chat workspace hardening: managed
  llama.cpp keeps its preferred port when free and selects another loopback
  port immediately before process start when occupied, so it cannot mistake an
  unrelated local service for its runner. Early child exits now return bounded
  stderr without waiting for the full load timeout. With NVIDIA Broadcast still
  listening on 8080, the installed CUDA Gemma model loaded on the selected
  fallback in 3.82 seconds and completed a structured request in 0.38 seconds.
  The live Cloud connection check reported HSP available/stopped without a
  motion command. Chat now attaches its compact title to the 43px session strip
  and places New Chat directly after the rightmost tab; 1280x720 and 390x844
  rendered checks found no clipping or fixed-control overlap. All 207 frontend
  tests, typecheck/build, `go test ./...`, `go vet ./...`, `golangci-lint`, and
  plain/stripped `CGO_ENABLED=0` builds pass. HTML/CSS/JS is 470,214 raw /
  130,566 gzip bytes; complete embedded output is 914,450 / 567,993 (+402 /
  +84, measured like-for-like against the checked-in bundle). Plain/stripped
  binaries are 21,143,040 / 14,890,496 bytes. The local
  race build remains unavailable without `gcc`; CI retains that mandatory gate.

- **2026-07-21** - Motion boundary follow-up: live API v3 state returned numeric
  `play_state`, which the string-only readiness parser rejected, and Cloud's
  engine clock included all setup/prebuffer latency. Numeric states now map to
  named health states; established stopped/not-initialized playback forces
  recovery Stop; and buffered owners align to the accepted Play midpoint. A
  capped 20% clock run reduced engine/device skew from about 1.4-1.5 s to
  120-160 ms including a state-read round trip. A 30%-maximum retarget checklist
  completed 15 commands with zero failures, 307-355 ms Cloud latency, 668-1,141
  ms retarget lead, and confirmed Emergency Stop. Correct clocking reduced
  prebuffer output from 13 batches / 125 points to 10 / 90. Intiface now feeds
  selected `StepCount`, scaled through the active stroke window, into the shared
  bounded sampler. Cloud enforces its 100-point add limit, and Handy reverse
  mapping mirrors native quantized steps exactly. No dependency or browser
  payload changed; full gate results are recorded by the PR.

- **2026-07-20** - Motion pathway and subtle-jitter audit: all production
  sources now converge on the shared engine; unused raw Cloud/Bluetooth
  stroke/add/play HTTP routes were removed. Across the 29-pattern catalog over
  two cycles at 10% focus, fixed 125 ms Cloud-rounded sampling produced 3,385
  points, 915 duplicate edges, and 113,001 ms of stationary segments.
  Authored-knot plus 25 ms adaptive sampling reduced that to 2,294 / 528 /
  71,232 ms. A Cloud-resolution-aware engine pass reduced it again to 1,420 /
  151 / 29,717 ms (74% less stationary time than the old grid), with 0.843%
  worst measured wire error versus a 3.125% missed `Hard and Regular` peak on
  the old grid. Semantic output remains bounded to 0.35%. Loop seams now retain
  cyclic velocity unless they truly reverse,
  retargets use a 750 ms C1 blend whose final frame removes generated <=2%
  chatter, Browser Bluetooth was then believed to have 0.1% native point
  resolution (corrected to 1% on September 20, 2026), and loop
  import rejects <5% source spans plus rapid <=2% chatter.
  Slow subtle reversals and stored finite programs remain source-exact. Focused
  Go, frontend, typecheck, and lint gates pass. The rebuilt embedded UI is
  914,048 raw / 567,909 gzip bytes total (+475 / +172), with HTML/CSS/JS at
  469,812 / 130,482 bytes. Matched below-40% hardware feel remains open.

- **2026-07-20** - Hardware-feedback pattern curation and rename:
  live inspection found 6 disabled rows among 29 patterns. `Deep Bookends`,
  `Lower Midrange Mix`, `Midrange with Full Finish`, `Mid-to-Top Switch`,
  `One Deep, Three Shallow`, and `Top-Anchored Depths` shared fixed-endpoint
  micro-strokes or repeated same-span runs that produced limited variation and
  jittery motion. They are explicitly retired and replaced by six complete
  source cycles from distinct source fingerprints. Tests require each new
  experimental replacement to keep at least 30% travel, four amplitude bands,
  bounded endpoint reuse, and no long equal-amplitude run before the existing
  acceleration/reversal fit. All retained patterns lose the experimental tag.
  Exact `Hard and Regular` and `playful jerk` timing is promoted under a
  `curated` tag; seed reconciliation preserves names, enablement, and weights
  while removing only exact duplicates. Inline rename now works for every
  pattern while IDs and built-in curves stay immutable. Fresh-data API QA found
  29 total / 6 experimental / 2 curated / 0 retired rows. Desktop 1280x800 and
  mobile 390x844 rendered checks found no body overflow; the mobile rename form
  remained within the viewport. All 205 frontend tests, typecheck/build,
  `go test ./...`, `go vet ./...`, `golangci-lint`, and plain/stripped
  `CGO_ENABLED=0` builds pass. HTML/CSS/JS is 469,337 raw / 130,310 gzip bytes;
  complete embedded output is 913,573 / 567,737. Plain/stripped binaries are
  21,082,624 / 14,827,520 bytes. Local race testing remains unavailable because
  `gcc` is absent from `PATH`; CI retains that gate. No automated hardware
  motion was run, and physical feel for the six replacements remains open.

- **2026-07-20** - Motion-semantic sampled loops and attached Chat status:
  899 user-provided funscripts across three local collections were reduced to
  reversal extrema and screened for complete, closed, meaningfully ranged
  phrases with bounded reversal spacing. Twelve transformed loops expand the
  experimental catalog from 12 to 24. Names, descriptions, tags, and selection
  use only curve behavior; source filenames, paths, and payloads are not retained
  or committed. Existing databases receive the additions through the idempotent
  built-in seed with no schema migration and keep user enablement and weights.
  Engine snapshots now publish the backend-resolved active pattern name. Chat's
  detailed visualizer is a compact bottom-attached status band showing state,
  commanded estimate, active pattern, range, speed, and source; stopped state
  suppresses retained active metadata. All 204 frontend tests, typecheck/build,
  `go test ./...`, `go vet ./...`, `golangci-lint`, and plain/stripped
  `CGO_ENABLED=0` builds pass. Rendered 1280x720 and 390x844 checks found no
  horizontal overflow, clipping, or collision with fixed Stop controls; a fresh
  database exposed all 27 built-ins and the isolated sampled preview matched its
  motion-semantic label. HTML/CSS/JS is 467,421 raw / 129,676 gzip bytes;
  complete embedded output is 911,657 / 567,073. Plain/stripped binaries are
  21,063,680 / 14,832,128 bytes. Local race testing remains unavailable because
  `gcc` is absent from `PATH`; CI retains that gate. No hardware motion was run.

- **2026-07-20** - Retained chat sessions and full-space Chat workspace:
  schema v12 migrates the former global log into backend-owned sessions with
  session-scoped messages, cursors, and redacted response diagnostics. Saved
  tabs persist, while the backend enforces at most one active unsaved working
  tab and rejects unresolved save/discard transitions. Startup settings choose
  previous versus new chat and whether the current unsaved tab survives a
  restart; starting clean disables draft retention, while clean shutdown and
  the next crash-recovery startup both enforce the policy. Saved tabs are
  always retained. Chat now fills the routed workspace
  beside its control sidebar, exposes stable keyboard-operable tabs with a
  visible and right-click menu, confirms every New action, and binds streaming
  and Autopilot output to the selected session. Assistant avatars expose the
  useful diagnostic provenance from StrokeGPT-ReVibed without persisting
  prompts, request bodies, memories, or credentials. All 202 frontend tests,
  typecheck/build, `go test ./...`, `go vet ./...`, `golangci-lint`, and
  plain/stripped `CGO_ENABLED=0` builds pass. Desktop 1440x900 and mobile
  390x844 rendered checks found no horizontal overflow or browser warnings;
  save/new/discard, settings persistence, and diagnostics focus visibility
  passed against a fresh fake-transport app. HTML/CSS/JS is 466,075 raw /
  129,414 gzip bytes; complete embedded output is 910,311 / 566,811.
  Plain/stripped binaries are 21,052,416 / 14,820,864 bytes. The local race
  build remains unavailable without a C compiler; CI retains that gate. No
  hardware motion was run.

- **2026-07-20** - State-aware interactive LLM motion and expanded built-ins:
  each chat turn now receives the authoritative engine state, user speed bands,
  current area/content, and a four-transition runtime trace tail. Steady,
  ordinary, and pacing-only requests preserve unspecified state; explicit
  variation rejects semantic no-ops and recent-pattern loops, with one repair
  and a deterministic fresh-pattern fallback that preserves separately
  requested speed/area changes. Idle `target` cannot start motion. Four
  persisted model permissions hide disabled methods server-side; they reuse the
  existing settings JSON document, so no SQLite schema migration is needed.
  The built-in catalog now has three established plus twelve complete-cycle,
  opt-in experimental patterns. Managed llama.cpp b9966/CUDA with the installed
  Gemma 4 11.9B Q4_0 model completed all 13 live cases first-pass; the Ollama
  Granite 4.1 3B matrix completed with bounded repairs. Both used a 20–40%
  envelope and no transport dispatch. The model screen collapses a large Ollama
  inventory and keeps its compact permission grid in the primary viewport.
  All 194 frontend tests, typecheck/build, `go test ./...`, `go vet ./...`,
  `golangci-lint`, and plain/stripped `CGO_ENABLED=0` builds pass. Desktop and
  390x844 checks found no overflow or browser warnings. HTML/CSS/JS is 447,616
  raw / 125,034 gzip bytes; complete embedded output is 891,852 / 562,461.
  Plain/stripped binaries are 20,953,600 / 14,744,576 bytes. The local race
  build remains unavailable without `gcc`; CI retains that gate. No hardware
  motion was run.

- **2026-07-20** - Video workspace and handling review: Videos is now a
  first-class wide workspace and sidebar destination instead of a Pattern
  Library tab. Pattern browsing, authoring, import, and training keep their own
  route, while leaving Videos unmounts the native player. The catalog preserves
  loaded rows across refresh/scan failures, distinguishes reload from an
  explicit cancellable filesystem scan, retries transient scan-status reads,
  exposes missing locations without making them unreachable to assistive
  technology, and searches both names and saved locations. Playback now avoids
  noisy duration writes, offers a real media reload, clears recovered errors,
  and serves stable MIME types for every accepted extension. All 191 frontend
  tests, typecheck/build, `go test ./...`, `go vet ./...`, `golangci-lint`, and
  plain/stripped `CGO_ENABLED=0` builds pass. Desktop 1440x900 and mobile
  390x844 rendered checks found no horizontal overflow or browser warnings;
  the eight-second sample reached ready state 4, and route teardown removed the
  media element. HTML/CSS/JS is 445,192 raw / 124,549 gzip bytes; complete
  embedded output is 889,428 / 561,976. Plain/stripped binaries are 20,872,192
  / 14,680,064 bytes. The local race build remains unavailable without `gcc`;
  CI retains that gate. No hardware motion was run.

- **2026-07-19** - Phase 18 M0 media foundation: schema v11 adds a nullable,
  indexed video catalog fed only by saved absolute locations and explicit
  depth/file-bounded scans. Opaque IDs, rooted file handles, component-level
  symlink rejection, file-identity validation, and `http.ServeContent` provide
  jailed constant-memory Range streaming. The
  Videos grid/search and native player share one motion-free component with the
  optional funscript import preview; exact-basename script presence is metadata
  only. Hidden library tabs unmount their player so playback cannot continue
  invisibly. Startup reconciles catalog rows to saved locations, and the Videos
  tab remains available when the independent pattern catalog fails. Modal
  layering and focus preserve global Emergency Stop. The Autopilot regression was an
  ownership/provenance defect, not a second schema: Chat retains the Autopilot
  sidebar control, Diagnostics retains Manual Motion, both key active state to
  `target.source`, and the API rejects manual retargets of autonomous or idle
  engines. All 186 frontend tests, typecheck/build, `go test ./...`, `go vet
  ./...`, `golangci-lint`, and plain/stripped `CGO_ENABLED=0` builds pass.
  Desktop 1440x900 and mobile 390x844 rendered checks had no horizontal
  overflow; a 640x360 eight-second sample reached browser ready state 4. Final
  HTML/CSS/JS is 441,374 raw / 123,497 gzip bytes; complete embedded output is
  885,610 / 560,924. Plain/stripped binaries are 20,867,072 / 14,654,976 bytes.
  The local race build remains unavailable without `gcc`; CI retains that gate.
  No hardware motion was run. Resumed manual acceptance scanned two roots with
  four encountered files into three videos and one exact-basename pair without
  issues. A full 2 GiB sparse stream returned 200 and 2,147,483,648 bytes in
  0.829 s; peak server RSS rose 1,495,040 bytes (63,774,720 to 65,269,760), and
  a 648-byte tail Range returned 206. M0's multi-root and constant-memory checks
  are closed before M1.

- **2026-07-19** - Manual-test ownership and control placement: Chat's compact
  control sidebar now owns Autopilot, while the explicitly badged Manual Motion
  surface lives under Settings > Diagnostics. Manual test state reads the
  backend target's `manual_ui` provenance instead of treating every running
  engine as a test; starting a test stops the active run and drains its
  autonomous owner before claiming the shared engine. No database migration is
  needed.
  All 169 frontend tests, typecheck/build, `go test ./...`, `go vet ./...`,
  `golangci-lint`, and plain plus stripped `CGO_ENABLED=0` builds pass. Desktop
  1440x900 and mobile 390x844 rendered checks had no horizontal overflow or
  browser warnings and reproduced the Autopilot-to-diagnostics handoff. The
  final HTML/CSS/JS payload is 420,401 raw / 118,635 gzip bytes; the complete
  embedded payload is 864,637 / 556,052. Plain/stripped binaries are 20,685,312
  / 14,537,216 bytes. No real-device motion was run and transports are unchanged.

- **2026-07-19** - Chat Autopilot review and Chat integration: the assistant
  session now lives directly above the canonical conversation instead of
  competing with deterministic Freestyle in Preset Modes. The model receives a
  bounded canonical history tail; custom library definitions survive hold and
  drift; Stop/mode cancellation invalidates raced announcements; and successful
  autonomous lines enter the shared log before optional browser-playable TTS.
  Busy TTS remains text-only rather than deepening the speech queue. The Chat
  strip exposes Start/Stop, Pause/Resume, and honest model/hold/planner-fallback
  provenance without duplicating assistant text. All 166 frontend tests,
  typecheck/build, `go test ./...`, `go vet ./...`, `golangci-lint`, and plain
  plus stripped `CGO_ENABLED=0` builds pass. Relative to the merged funscript
  baseline, HTML/CSS/JS grew 2,336 raw / 572 gzip bytes to 420,436 / 118,597;
  the complete embedded payload is 864,672 / 556,014 using per-file gzip level
  9 with a zero timestamp and unchanged artwork. Plain/stripped binaries are
  20,682,240 / 14,535,168 bytes. Live-model, long-session, and real-device
  Autopilot acceptance remain open; no transport implementation changed.

- **2026-07-19** - Funscript import hardening and timeline repair: the Import
  tab now has compact keyboard-operable zoom/pan/fit controls, viewport-aware
  downsampling, fixed-size draggable action-snapped trim handles, precise
  subsecond/hour readouts, and a persistent selection-length value. Waveform,
  selection, and pointer mapping use one coordinate system; vertical wheel input
  zooms around the cursor, horizontal or Shift-wheel input pans, and a
  proportional pointer/keyboard scrollbar moves the viewport directly. Outward
  wheel input is released at zoom limits. Zoom state cannot alter trim state or
  submitted actions. Longer loop selections remain valid above the 6.6-second
  minimum; compact pattern curves insert saved knots into backend samples so
  uniform preview sampling cannot hide imported reversals. Selections above the
  255 essential-knot storage bound fail before upload. Browser and backend
  validation reject unknown schemas,
  malformed metadata, missing/out-of-range actions, oversized files, and
  mismatched names instead of silently repairing them; sources up to 20,480
  actions remain inspectable when trimmed to the 4,096-action backend limit.
  Finite program imports preserve all selected knots. All 159 frontend tests,
  typecheck/build, and `go test ./...` pass. Relative to the merged Import-tab
  baseline, HTML/CSS/JS grew 9,330 raw / 2,708 gzip bytes to 418,100 / 118,025;
  the complete embedded payload is 862,336 / 555,442 using the established
  per-file level-9 method and unchanged artwork. Plain/stripped pure-Go binaries
  are 20,634,112 / 14,497,792 bytes. No transport path changed; real-device feel
  for preserved imported knots remains R21 exit evidence. The local race build
  remains unavailable because this host has no `gcc`; CI retains the race gate.

- **2026-07-18** - Frontend route, state, and accessibility audit: settings
  drafts survive subsection navigation; quick controls flush pending teardown
  writes; chat history failures are retryable and cross-tab tail reads retry on
  the next backend poll; settings, memory, prompt, model, and voice failures no
  longer masquerade as valid empty/disabled state; and rapid persistence/mode
  mutations are serialized before rerender. Mobile navigation, manual Speed,
  and ASR/TTS provider controls have distinct accessible names; route titles
  and library heading levels are explicit. All top-level routes, five settings
  subsections, and four library views passed 1440x900 and 390x844 rendered DOM
  checks with zero horizontal overflow, duplicate IDs, unnamed controls, or
  nested interactive elements. Typecheck/build and all 141 frontend tests pass.
  Relative to checked-in `main`, HTML/CSS/JS grew 6,940 raw / 1,462 gzip bytes
  to 395,332 / 111,650; the complete embedded payload is 839,568 / 549,067
  using per-file gzip level 9 with a zero timestamp. Hardware behavior is
  unchanged. Go tests, vet, lint, and the pure-Go build pass; the local race
  build remains unavailable because this host has no `gcc`, while CI retains
  the race gate.

- **2026-07-18** - SQLite persistence reliability audit: production now owns one
  bounded database pool instead of six independently churned pools, and every
  logical store shares one transaction lock. Schema v10 preserves malformed or
  oversized settings in bounded history; physical corruption quarantines exact
  DB/WAL/SHM files before a fresh schema is created, while logical schema damage
  fails non-destructively. Settings migrations are durably rewritten and legacy
  reads/app writes share a 256 KiB bound. Version bounds, current-schema/
  foreign-key checks, panic rollback, POSIX modes, redacted recovery status,
  and shared lifecycle ownership have focused tests. Plain/stripped binaries
  are 20,602,368 / 14,466,560 bytes after the installer and library merges. A
  conservative RSS sample was 53.89 MiB
  idle and 54.36 MiB after all six DB-backed reads; three repeated final-binary
  launches held 13.16-13.24 MiB idle but 47.27-47.58 MiB private bytes, so the
  existing SQLite waiver remains. The local race build is
  unavailable because this host has no C compiler; CI retains that gate.

- **2026-07-18** - Installer/update reliability audit: persisted choices now
  use a closed, strongly typed schema with cross-field checks; updater-relative
  state paths resolve once before script delegation; dependency PATH refresh
  preserves session tools; all Go executables stage and promote as one
  rollback-capable Windows/pure-Go set; pinned Parakeet runner contents are
  verified before activation; and generated launchers have a guarded removal
  path. Windows PowerShell 5.1 tests cover malformed state, hostile caller
  directory and Go environment, failed later-worker builds, tampered pinned
  files, launcher ownership, and relative-path delegation. A clean-machine
  dependency bootstrap and Phase 16 release artifacts remain acceptance work;
  the 2,479-line support module remains an explicit maintainability risk to
  split in the next installer slice.

- **2026-07-18** - Pattern-library frontend reliability pass: failed catalog
  reads now show Retry instead of a false empty state; conflicting mutations are
  deduplicated by semantic key while independent work remains visible; unsaved
  authoring survives tab changes; stale previews cannot overwrite newer edits;
  imports avoid a redundant catalog fetch; and canvas drawing commits React
  state once per gesture. Roving tab focus, failed-weight rollback, stable knot
  focus, and defensive progress/curve clamping have focused coverage. The
  frontend suite is 121 tests and typecheck/build pass. Relative to the
  checked-in `main` bundle, HTML/CSS/JS grew 4,736 raw / 1,328 gzip bytes to
  388,392 / 109,947; the complete embedded payload is 832,628 / 547,344 using
  per-file gzip level 9. Hardware motion behavior is unchanged.

- **2026-07-16** - Frontend reliability pass: Browser Bluetooth now preserves
  semantic percentage units, invalidates stale command batches, and delivers a
  direct Stop while an existing GATT session outlives the backend. TTS audio is
  retrieved concurrently but played in order; capture Stop epochs, quick-setting
  writes, settings reset/save, completion-driven polling, and chat SSE framing
  have focused regression coverage. All 109 frontend tests, typecheck, build,
  Go tests, vet, lint, and the pure-Go build pass. Desktop 1440x900 and mobile
  390x844 checks found no horizontal overflow on chat, voice/model settings, or
  the connection manager. HTML/CSS/JS grew 7,734 raw / 2,325 gzip bytes to
  383,656 / 108,721; the complete embedded payload is 827,892 / 546,148. Plain
  and stripped binaries are 20,498,944 / 14,386,176 bytes. The local race build
  remains unavailable because this host has no C compiler; CI retains that gate.
- **2026-07-15** - NeuTTS sampling controls: the validated fixed seed 3 remains
  the default, while one collapsed Advanced section offers another reproducible
  unsigned 32-bit seed, a New seed command, or explicit per-request Varied mode.
  Varied is labeled as repeat-cache-off and documented as capable of restoring
  the measured quality variance; it is not presented as an enhancement. Missing
  settings default additively without a schema bump, and old API clients preserve
  saved values. Plain/stripped core binaries are 20,272,128 / 14,220,288 bytes.
  Embedded UI is 820,158 raw / 543,823 gzip bytes; HTML/CSS/JS is 375,922 raw /
  106,396 gzip bytes, a 2,038 raw / 535 gzip increase.

- **2026-07-15** - NeuTTS consistency and repeat latency: pinned `neutts-rs`
  selected a new random seed for every request; 12 identical warm requests
  varied from 4.60-9.10 s of audio. A mixed corpus rejected one seed that
  produced 0.14 s/silence and selected deterministic seed 3, which retained all
  target words. Incremental overlap-add produced SHA-256-identical corpus WAVs
  while removing repeated full-history mixing. An 8-entry/8 MiB memory-only PCM
  LRU reduced a repeated 4.70 s clip from 1.91 s synthesis to a 0 ms identical
  replay. Browser completion polling is 250 ms instead of 1000 ms. Schema-5
  manifests force managed runtimes onto this behavior; representative listening
  and live incremental browser PCM remain open R17 work. Plain/stripped core
  binaries are 20,263,936 / 14,212,608 bytes. Embedded UI remains 818,120 raw
  bytes and is 543,288 gzip bytes; HTML/CSS/JS is 373,884 raw / 105,861 gzip
  bytes, a one-byte gzip increase. A clean full-feature schema-4-to-5 update
  completed in 10 minutes 56 seconds and preserved all saved feature choices.
  In the relaunched production app, one uncached request completed in 2.799
  seconds and its exact repeat in 34 ms; both returned the same 277,484-byte WAV
  and SHA-256, with the shared queue returning to zero.

- **2026-07-15** - NeuTTS intelligibility correction: direct reconstruction of
  the official Dave codes transcribed correctly, isolating the defect from the
  reference encoder and codec. The pinned pure-Rust phonemizer mispronounced
  common words and dropped one reference word; isolated 25-token codec decodes
  also created discontinuities. The runner now invokes eSpeak NG 1.52 and uses
  Neuphonic's lookback/lookahead overlap-add stream. Four random controlled
  clips reached first audio in 1.06-2.05 s and synthesis completion in
  2.06-3.89 s; managed Parakeet recovered every substantive target word and
  exactly transcribed two clips. Clip duration was 3.10-6.08 s and overlaps
  synthesis during streaming playback, so synthesis timing is not presented as
  end-to-end audible completion. Schema-4 manifests force older runtimes to
  rebuild onto the verified phonemizer path. A clean full-feature schema-3-to-4
  update completed in 11 minutes, left no partial directories, verified the
  activated runner hash, relaunched both voice workers, and completed a
  141,120-byte browser request with an empty terminal queue.

- **2026-07-15** - Persistent accelerated NeuTTS and voice startup: source
  inspection found the installed runner was CPU-only (`n_gpu_layers=0` plus CPU
  codec) and started a fresh model process per request. The old path measured
  127.27 s wall time and 90.86 s to first audio. The pinned CUDA/WGPU build
  loaded in 1.90 s; through the new persistent framed worker, first request
  TTFA/total were 1.01/2.18 s and warm request TTFA/total were 0.47/1.17 s.
  Cancellation and same-process recovery passed. A clean updater run migrated
  the installed runtime to schema 3 CUDA/WGPU in 11 minutes 40 seconds; its
  2,154,884,823-byte (2.007 GiB) voice tree records five CUDA DLL hashes. A
  follow-up update reused it and rebuilt/relaunched in 11.2 seconds. Enabled ASR
  and chat-speech roles autoloaded to `running` / model `ready`; production HTTP
  requests completed in 2.018 and 0.874 seconds with same-process reuse. A
  visible Edge request produced 59,520 bytes, cleared the shared queue, and
  completed without browser warnings after the player moved to a gesture-
  unlocked Web Audio context. Plain/stripped core binaries are 20,262,912 /
  14,211,584 bytes. Embedded UI is 818,120 raw / 543,287 gzip bytes; HTML/CSS/JS
  is 373,884 raw / 105,860 gzip bytes. Against the preceding build, the playback
  fix adds 512 bytes to each binary and 548 raw / 312 gzip UI bytes.

- **2026-07-15** - NeuTTS playback and native reference generation: a
  shell-owned browser player now follows backend TTS requests through the
  five-minute worker deadline, while Settings renders ASR/TTS requests once in
  a shared voice queue. A short-lived Rust/ONNX worker generates NeuCodec
  reference codes from WAV without Python. Its executable, DirectML runtime,
  ONNX graph, and external weights total 558,141,816 bytes (532.3 MiB) of
  optional installed assets; the 7.45 s Dave reference encoded in about
  1.0-1.3 s and observed approximately 1.3 GiB peak worker working set. The
  installed NeuTTS runner accepted its 373 codes and emitted 106,560 PCM bytes.
  Plain/stripped core binaries are 20,249,600 / 14,202,368 bytes; embedded UI is
  817,572 raw / 542,975 gzip bytes. Against the preceding entry this is a
  23,040 / 18,432-byte core increase and a 2,763 raw / 404 gzip UI increase.
  The optional worker/model process remains excluded from core RSS by the
  scorecard measurement rules.

- **2026-07-15** — Startup, continuous voice, and NeuTTS hardening: optional
  voice staging is lazy, state polling is serialized and abortable, the static
  shell and React startup/error states remain responsive, and app startup no
  longer rehashes the managed NeuTTS runtime. User-started hands-free capture
  now segments and serially transcribes phrases until manually stopped, with
  persisted microphone, sensitivity, end-of-speech, and noise-suppression
  controls. A bounded pure-Go parser prepares compatible Torch ZIP/NPY reference
  codes without executing pickle; the focused dialog requires an audio preview
  and exact transcript before applying app-managed paths. The installed runner
  passed its CLI probe in about 10 ms; a real Dave synthesis took 122.576 s,
  produced its first audio at 87.98 s, and yielded 101,760 PCM bytes after the
  known diagnostic was removed. The installed managed-Parakeet CPU module also
  completed an API transcription of the official 7.45 s Dave sample after it
  was normalized to the browser's canonical 16 kHz WAV contract; worker stop
  left no app, adapter, or model-server process running. Plain/stripped binaries
  are 20,226,560 / 14,183,936 bytes; embedded UI is 814,809 raw / 542,571 gzip
  bytes (105,144 gzip excluding unchanged artwork). This is a 308,224 /
  221,184-byte binary increase and a 25,044 raw / 7,073 gzip UI increase. RSS
  and browser-microphone
  segmentation/latency were not remeasured; desktop/mobile rendered checks were
  console-clean.

- **2026-07-14** — Browser voice startup/latency hardening: the Chat microphone
  now keeps a visibly releasable warm stream, supports bounded click-on
  hands-free and hold modes plus input selection, performs filtered browser WAV
  conversion without the old JavaScript copy, uploads raw audio, and hands ASR a
  private session-scoped `audio_ref`. Emergency Stop now invalidates voice and
  in-flight chat generations before motion dispatch. Plain/stripped binaries
  are 19,918,336 / 13,962,752 bytes; embedded UI is 789,765 raw / 535,498 gzip
  bytes (98,101 gzip excluding unchanged artwork). This is a 65,024 / 48,640-byte
  binary increase and a 10,224 raw / 2,793 gzip UI increase from the preceding
  managed-NeuTTS measurement, all within budget; RSS and real-microphone latency
  were not remeasured.

- **2026-07-14** — Managed NeuTTS source installation: selecting managed
  llama.cpp now also provisions LLVM/libclang and pinned Rust 1.94.0, builds
  `neutts-rs` v0.1.1 with its CPU llama.cpp binding, converts a verified
  NeuCodec checkpoint, and atomically installs the verified Air Q4 cache.
  Skipping managed llama.cpp explicitly skips NeuTTS. Installer and app checks
  pin revisions and rehash runtime/model bytes; reference codes remain user
  supplied. Plain/stripped binaries are 19,853,312 / 13,914,112 bytes; embedded
  UI is 779,541 raw / 532,705 gzip bytes (95,308 gzip excluding unchanged
  artwork). This is a 15,872 / 11,776-byte Go binary increase and a 227-byte
  gzip UI increase from the preceding voice audit, all within budget; RSS and a
  full external NeuTTS build were not measured on this host.

- **2026-07-14** — Voice installation/runtime audit: browser microphone data is
  converted to 16 kHz PCM WAV before managed Parakeet submission; NeuTTS now
  preflights adapter, runner, decoder, exact backbone cache, reference codes,
  transcript, and a bounded synthesis before reporting ready; and local path
  fields use a controller-gated Windows host picker. Source-install completion
  now distinguishes built adapters from configured external runtimes. Plain /
  stripped binaries are 19,837,440 / 13,902,336 bytes; embedded UI is 779,484
  raw / 532,478 gzip bytes (95,081 gzip excluding unchanged artwork). This is a
  1,169-byte gzip UI increase and remains within budget; RSS was not remeasured.

- **2026-07-14** — Audited implementation progress after PRs #63-#67. Updated
  phase status, Stop behavior, transport scope, voice acceptance, source-size
  evidence, and the distinction between pre-asynchronous-ACK hardware evidence
  and the current Intiface validation gap. No budget target was changed.

- **2026-07-13** — Intiface pacing no longer waits for each Buttplug ACK before
  the next absolute deadline. A bounded asynchronous ledger, response deadlines,
  stale-frame suppression, startup anchoring, append-time reverse mapping,
  device timing capabilities, generation-safe Stop/Close barriers, and
  `motion_trace.v3` wire telemetry close the static smoothness deficiencies.
  Plain/stripped binaries are 19,793,920 / 13,870,080 bytes; embedded UI is
  777,057 raw / 531,309 gzip bytes (93,912 gzip excluding unchanged artwork).
  The revised path still needs a matched live Handy feel/timing run.

- **2026-07-13** — A live managed Gemma 4 12B Q4 reproduction confirmed that
  automatic reasoning consumed the complete 256-token JSON budget and returned
  no visible content; 512 tokens failed the same way. Reasoning-off and a
  128-token managed reasoning budget both produced valid JSON for the exact
  request. Reasoning now defaults off, the current pinned managed automatic path
  is bounded, provider truncation is explicit, repair retains original context
  and requests reasoning off, and parser-valid examples end with an STGPT-style immutable guard.
  Plain/stripped binaries are 19,710,464 / 13,807,616 bytes; embedded UI is
  776,443 raw / 531,099 gzip bytes (93,702 gzip excluding unchanged artwork).

- **2026-07-13** — Source rebuilds no longer replace an executable while its old
  process still owns the HTTP port. The updater sends Emergency Stop, tears down
  only the checkout-owned process tree, stages Go outputs before replacement,
  removes legacy `*.exe~` backups, and waits for the rebuilt process to own the
  port and answer `/api/state` before opening the browser. Temporary-app tests
  cover quoted data paths, Stop/teardown, foreign and multiple-instance refusal,
  and backup cleanup; staging/readiness paths retain syntax and source coverage.
  Core/UI bytes are unchanged, so the immediately preceding measurements remain
  current.

- **2026-07-13** — Model settings now bound compact LLM output (default 256),
  expose provider-native automatic/off reasoning with latency/quality/support
  warnings, serialize zero-temperature repair, and skip redundant warm managed
  readiness probes. Cloud firmware/API requirements render as a notice rather
  than a disabled-looking field. Voice settings distinguish the detected
  MagicHandy Parakeet module from custom local paths and explain Enable > Save >
  Start; Start now means model-ready. The source updater safely handles live and
  merged/deleted feature upstreams with ancestry-checked fast-forwards. Plain /
  stripped binaries are 19,704,320 / 13,802,496 bytes; embedded UI is 776,296
  raw / 531,060 gzip bytes (93,663 gzip excluding unchanged artwork). LLM runtime
  latency remains unmeasured; these figures are size evidence only.

- **2026-07-13** — Chat's heading now aligns with its wide workspace and the
  position visualizer uses a compact vertical Handy body/sleeve form. Speed and
  Stroke use dual-thumb controls with track-sized pointer input, native
  keyboard/AT semantics, independent backend patches, and strict Stroke bound
  separation. Cloud REST remains a stateless backend-authoritative connection
  check rather than presenting a frontend-only session. The initial connection
  phase is neutral until the first snapshot arrives. Plain/stripped binaries are
  19,682,304 / 13,786,624 bytes; embedded UI is 771,643 raw / 530,031 gzip bytes
  (92,634 gzip excluding the unchanged connection artwork).

- **2026-07-13** — source installation can now begin on 64-bit Windows without
  preinstalled Go, Git, CMake, MSVC, CUDA, or Ollama. Missing selected packages
  are consented, installed through WinGet (with Microsoft's repair path), and
  verified in-process. The installer builds the core plus all three first-party
  voice adapters and atomically stores only non-secret choices. `update.ps1`
  displays those choices, asks whether to revise them, refuses dirty trees, and
  fast-forwards before rebuilding. Both entry points add operation branding and
  honest ready/plan-only completion art. Windows PowerShell 5.1 tests cover
  state hygiene, dependency graphs, launcher quoting, clean fast-forward, and
  dirty-tree refusal. A clean pinned CPU llama.cpp build completed in 70.8 s and
  reported `c749cb0`; broad Go/frontend gates passed. Plain/stripped binaries
  are 19,677,696 / 13,782,016 bytes; UI bytes and the 53.47 MiB idle sample are
  retained because only the explicit-build helper changed at runtime.

- **2026-07-12** — Phase 14C adds the route-independent connection manager with
  provider-scoped live actions and immediate speed/stroke limits. Its trigger
  now lives in the top bar; a 444,236-byte transparent, reference-guided hand
  isolation replaces the distorting SVG luminance mask. The final target
  recreates the reference's tall capsule, domed body, LED, and square marker;
  three intense-blue arcs appear only for connecting/connected states. The
  square is red while disconnected and green when connected; only a failed
  attempt shows a briefly shaking red X. The shared position estimate is now a
  Handy rail/carriage visualizer instead of an abstract track. Cloud REST adds
  a scoped write-only connection key control and visible API v3 ID source,
  while empty developer overrides fall back to the bundled StrokeGPT-ReVibed
  ID. Plain/stripped binaries are
  19,675,648 / 13,779,968 bytes, idle RSS is 53.47 MiB, and the full embedded
  browser payload is 529,003 bytes gzip (91,576 excluding the artwork).

- **2026-07-12** — Phase 14B live safety close-out on `The Handy (FW4+)` through
  Intiface Central: a 20% stroke passed Pause/Resume and an immediate reverse
  window refresh with 19 successful trace rows and no starvation. Active and
  repeated-idle Stop produced distinct successful commands; disconnect recorded
  its close-time Stop. The same change makes idle/no-engine Stop attempt the
  selected owner and report unreachable transports honestly. Final plain and
  stripped binaries measure 19,205,632 / 13,309,952 bytes; idle RSS is 53.20
  MiB; embedded UI is 86,893 bytes gzip. A matched Cloud run also passed with
  19 successful results and no starvation; subjective feel remains open, and
  no non-Handy device was available.

- **2026-07-11** — Phase 14B implementation: the transport contract now uses
  neutral point/play names and float positions, with Handy quantization only at
  encode time. A pure-Go Buttplug v3 owner adds persistent Intiface Central
  sessions, keepalive, discovery, one linear-actuator selection, scheduled
  `LinearCmd`, queue/underrun health, and stop-first teardown. Fake-server,
  shared owner-contract, HTTP, lifecycle, and React tests are green. Plain and
  stripped binaries initially measured 19,197,440 / 13,303,808 bytes; idle RSS
  was 52.88 MiB; embedded HTML/CSS/JS was 86,864 bytes gzip. Final measurements
  after unconditional Stop hardening are recorded in the newer row above.

- **2026-07-11** — Managed llama.cpp source build and model-selection parity:
  the app and installer share a pinned `b9966` / `c749cb0` builder, validate an
  app-owned runtime manifest, support CPU/CUDA/auto plus cancellation, and
  resolve managed selections by SQLite model ID. The installer explains direct
  runner-control benefits and supports `-SkipLlamaBuild` for existing Ollama
  users who want to avoid duplicate runtime/model storage. A clean CPU build
  completed in 54.2 seconds and installed 18,432,916 bytes; rerun was
  idempotent. The embedded UI passed 1280×800 and 390×844 checks with no
  horizontal overflow or console warnings; a real 16-model Ollama daemon
  accepted a saved model selection and reported ready without a llama.cpp
  build or model load. Budget evidence: 18,822,656 bytes plain / 13,031,936
  stripped; 52.73 MiB idle / 53.40 MiB after model-manager reads; UI 85,718
  bytes gzip.

- **2026-07-11** — LLM model-manager foundation: schema v9 adds managed-model
  metadata; explicit GGUF and configurable Ollama-library imports copy into a
  private store with SHA-256 verification, cancellation, deduplication, and
  selected-model removal protection. The provider list no longer depends on a
  valid selected Ollama model. The rendered Model screen was checked at 1280px
  and 390px widths; a real Windows Ollama library and daemon each reported the
  same 16 models without starting a model copy.

- **2026-07-11** — Phase 14 complete on the review branch: generated built-in
  patterns, user patterns, finite programs, MagicHandy share files and bounded
  funscript import now persist in schema v8 and play only through the shared
  motion engine. The LLM receives enabled IDs/weights as a curation catalog;
  disabled IDs are rejected and an all-disabled library keeps the deterministic
  fallback. Authoring uses reversal-preserving simplification and backend PCHIP
  previews; training feedback is visible, exact-undo, and auto-disable remains
  opt-in. The divergent GitHub `Rockfire` lineage was audited rather than
  merged: six runtime DB files, duplicate UI/datastore trees, stale bundles,
  and its direct manual-queue transport path were excluded; schema v8 preserves
  its core rows and uninterpreted LSO tables for Phase 15. Rendered 1280 px and
  390 px checks covered all library tabs and fixed one mobile clipping defect.
  Budget evidence: binary 18,464,256 bytes plain / 12,766,208 stripped; RSS
  52.49 MiB idle / 52.99 MiB after library reads; UI 80,533 bytes gzip
  (+8,174, +11.3%). The capped real-device routine-cycle feel check remains.

- **2026-07-06** — Phase 11B complete on the current branch: settings,
  memories, and user prompt sets now round-trip through one pure-Go SQLite
  datastore (`magichandy.db`, `modernc.org/sqlite v1.53.0`) with forward
  `PRAGMA user_version` migrations, WAL/busy-timeout pragmas, serialized write
  transactions, and legacy JSON import fixtures. Legacy `settings.json`,
  `memories.json`, and `prompt_sets.json` are archived as `*.migrated` after
  import. Redaction still holds: the imported Handy connection key remains in
  the private settings snapshot and does not appear in public settings.
  Binary re-measured: 17.92 MB plain / 12.32 MB stripped, under the <30 MB
  stripped budget. RSS waiver: stripped build idles at 54.13 MB after
  `/healthz` and 54.36 MB after DB-backed API reads, exceeding the original
  <40 MB idle target; this is accepted for Phase 11B as the cost of pure-Go
  SQLite, not a silent target change.
- **2026-07-06** — Decision recorded (ADR 0008): persistence moves to a single
  pure-Go SQLite datastore (`modernc.org/sqlite`, `CGO_ENABLED=0`) in Phase
  11B, replacing the three JSON stores (settings, memory, prompt sets).
  Planning only — no code or measurement yet. Binary/RSS impact is Watch-List
  item 3 and must be re-measured when 11B lands (current headroom: 7.70 MB
  stripped against the 30 MB budget; idle 8.96 MB against 40 MB). The redaction
  contract and "reset keeps memory and prompt sets" are preserved by the ADR.
- **2026-07-05** — Motion-safety review fixes (external review pass). Three
  confirmed defects fixed with regression tests: (1) reverse direction
  double-inverted — the engine pre-reversed HSP points and the Cloud/Bluetooth
  transports reversed again from the same setting, so `reverse=true` was a
  silent no-op on the shipped path; the engine now emits semantic positions and
  the transport boundary owns reverse (Invariant 3). **Consequence for prior
  rows:** the Cloud REST / Browser Bluetooth "full app path validated" runs did
  not actually exercise working reverse direction; re-verify reverse on the next
  hardware session. (2) A concurrent Stop/Pause during Start's transport setup
  could call a nil cancel func and panic; the loop cancel is now installed
  atomically with `running=true`. (3) The recovery stop reused the just-cancelled
  loop context, so the safety stop could be dropped on a real transport; it now
  sends on a detached context. (A self-deadlocking `waitForLoop` in
  `stopForRecovery` was proposed on a separate open branch; a regression test
  here guards against it.)
- **2026-07-03** — Phase 11 complete: `internal/modes` implements Freestyle
  and chat keepalive as motion-engine clients behind a bounded
  motion-arrangement contract (1-8 segments, 4-120s each, optional focus and
  one mid-segment drift). Deterministic style scoring (gentle/balanced/
  intense, a persisted quick setting) with seeded, fully-traced planner
  decisions (`planner` rows: seed, score table, segment). The no-stall gate
  passes on the real engine over the fake transport: many segment boundaries,
  exactly one HSP play, zero stops. Keepalive restarts only after transport
  recovery — never after user stop or pause (tested). Import boundaries hold
  (modes never import transport). Binary re-measured: 10.84 MB plain /
  7.70 MB stripped (+0.10 MB).
- **2026-07-02** — Phase 10 complete: user-managed long-term memory
  (`internal/memory`, `/api/memory`, immediate-apply UI with individual and
  global switches), editable prompt sets with protected built-ins
  (`internal/chat` library, `/api/prompt-sets`), the code-owned chat contract
  (`ComposeSystem` appends the motion JSON contract so prompt edits cannot
  weaken it), and the settings factory reset (parity row 7 closed). Chat
  verified to work with memory disabled at the service and API levels.
  Binary size re-measured: 10.74 MB plain / 7.62 MB stripped (+0.12 MB).
- **2026-07-02** - Patched Browser Bluetooth app-path validation passed in the
  user's running Edge profile with the real `OHD_hw0_29b3243120f4` device:
  visible Check connection used bridge readiness and did not queue `hsp/state`;
  visible Start motion at 28% traced `stroke_window`, `hsp_add`, and
  `hsp_play` as `browser_ack`; deterministic chat `stop` returned
  `Stopping motion.` and traced Stop as `browser_ack`. A repeat visible
  Start/Stop captured Browser Bluetooth active RSS at 17.52-17.53 MB across
  three samples. The earlier `hsp/state`/`hsp_play` failures are retained in
  `docs/perf-baseline.md` as debugging history.
- **2026-07-02** — Live Browser Bluetooth follow-up with the device online:
  Edge selected `OHD_hw0_29b3243120f4`, the bridge became ready, and a
  non-moving Stop command ACKed in 102 ms. The run found and fixed three
  app-path defects before motion could complete: Browser Bluetooth now maps
  semantic motion stream IDs to numeric BLE stream IDs, the command long-poll
  recovers after backend restarts, and Bluetooth command consumers use
  per-tab IDs so stale tabs cannot steal commands. The follow-up also split
  the Browser Bluetooth Go transport out of the bridge file, removing the last
  file-size override. Full Bluetooth motion/chat remains unmeasured because the
  live GATT link then disconnected or reported `hsp/state` timeout before a
  capped start could run.
- **2026-07-02** — Phase 9B close-out follow-up extracted browser-owned BLE
  session handling from `web/app.js` into `web/bluetooth-ui.js`, brought web
  files back under the size norm, and added `TestSourceFileLineBudgets` so file
  growth is enforced automatically. Browser Bluetooth app-path validation
  remains blocked on Windows/Chromium seeing the `OHD`/Handy BLE advertisement.
- **2026-07-02** — Initial scorecard @ `f5441ba`. Memory goal fully measured
  and met (idle 8.96 MB, active 16.76 MB, soak +9.53%, Python baseline
  525 MB). Binary 10.59 MB / cold start 411-522 ms measured ad hoc. Cloud
  REST app path validated on hardware; Bluetooth later refined from "manual
  gesture needed" to "BLE visibility needed" after Edge/Windows saw no
  selectable `OHD`/Handy advertisement. Size norms violated by `web/app.js`
  (1120); no automated size enforcement yet.
