# Performance Baseline

## 2026-12-14 — Linked vibrator disconnection

Three interleaved launches per stripped Windows amd64 build used separate
fresh data folders, simulated motion, no model load, and loopback health
polling. Go tests ran concurrently. The candidate working set was above 40 MB. An earlier
comparison measured both builds near 28 MB. Private bytes and startup
were much less variable. Repeat under quiet conditions before attributing
the working set difference to the change.

| Median | v1.3.1 | Linked disconnect fix |
| --- | ---: | ---: |
| Ready | 516.1 ms | 516.6 ms |
| Initial working set | 28,200,960 B | 45,780,992 B |
| Later working set | 28,200,960 B | 45,780,992 B |
| Later private bytes | 59,432,960 B | 59,727,872 B |

See the [scorecard](goal-scorecard.md) for binary and browser size.

## 2026-12-13 — Linked Autopilot follow-up

Three interleaved launches per stripped Windows amd64 binary repeated
the fresh simulated-state procedure below while Go tests were running.

| Median | Earlier Autopilot | Linked follow-up |
| --- | ---: | ---: |
| Ready | 522.2 ms | 517.5 ms |
| Initial working set | 44,896,256 B | 28,585,984 B |
| Later working set | 44,896,256 B | 28,585,984 B |
| Later private bytes | 59,461,632 B | 60,047,360 B |

Working set varied sharply across comparison builds despite similar
private memory. Repeat without concurrent test load for a release score.
See [the scorecard](goal-scorecard.md) for binary size.

## 2026-12-13 — Autopilot

Three interleaved launches per stripped Windows amd64 build used fresh
simulation data on loopback and health polling without loaded workers.
The first working set averages three samples after four state requests.
The later reading follows a further 4.5 seconds of idle time.

| Median | Previous detector build | Autopilot build |
| --- | ---: | ---: |
| Ready | 521.6 ms | 518.7 ms |
| Initial working set | 44,900,352 B | 44,601,344 B |
| Later working set | 44,900,352 B | 44,601,344 B |
| Later private bytes | 59,518,976 B | 58,675,200 B |

The small startup difference is within the spread of trial times.
See the [scorecard](goal-scorecard.md) for binary weight.

## 2026-12-13 — Hands-free detector

The [neural detector](speech-detectors-2026-12-13.md) comparison used
three interleaved fresh launches per build on the same Windows host,
simulated motion, loopback health polling and no loaded workers. The
previous build had a 564.7 ms high reading. Use medians for this small sample.

| Median | Previous speech build | Silero build |
| --- | ---: | ---: |
| Ready | 521.3 ms | 522.2 ms |
| Initial working set | 44,711,936 B | 45,256,704 B |
| Later working set | 44,711,936 B | 45,256,704 B |
| Private bytes | 59,334,656 B | 60,162,048 B |

The 500 ms and 40 MB targets remain open. These launches measure the
embedded server. The browser loads the 643,854-byte model only when
starting hands-free input. The separate replay records browser detector
compute and Node heap without a live microphone.

## 2026-12-13 — Speech input

Six interleaved launches compared the compact Autopilot build with
the [speech input build](speech-input-review-2026-12-13.md) on Windows
amd64. Both were stripped and path-trimmed with CGO disabled, fresh
data, simulated motion and no model or speech worker in the measured
process. Other tests ran concurrently.

| Median of three launches | Compact Autopilot | Speech input |
| --- | ---: | ---: |
| Ready (ms) | 523.3 | 520.1 |
| Initial working set (bytes) | 27,742,208 | 44,158,976 |
| Working set after 4.5 s more (bytes) | 27,742,208 | 44,158,976 |
| Private bytes | 59,498,496 | 60,112,896 |

After the test suites finished, a second pass in reverse order measured
518.1 versus 521.3 ms to ready and 28,004,352 versus 44,478,464 bytes
resident. A simultaneous pair using Windows process counters measured
28,475,392 versus 44,634,112 bytes resident, of which 12,795,904 versus
12,550,144 were private. The difference was in shareable pages. The
cause of the extra residency is unresolved. Both builds still miss the
startup target and the speech build exceeds 40 MB total working set.

The ASR buffer benchmark for a 960,044-byte upload measured 2,146,109
bytes and 25 allocations per read with the former generic reader versus
966,705 bytes and two allocations with the known-length reader. That
benchmark excludes staging, inference and browser memory.

## 2026-12-13 — Compact Autopilot planning

The [planner review](autopilot-compact-review.md) used the preceding
managed Gemma build as the comparison. Six interleaved launches on
Windows amd64 used fresh data directories, simulated motion, no loaded
model and stripped, path-trimmed executables built with CGO disabled.
Other tests ran concurrently.

| Median of three launches | Managed Gemma | Compact Autopilot |
| --- | ---: | ---: |
| Ready (ms) | 521.5 | 513.6 |
| Initial working set (bytes) | 44,318,720 | 27,496,448 |
| Working set after 4.5 s more (bytes) | 44,318,720 | 27,496,448 |
| Private bytes | 59,260,928 | 59,023,360 |

Neither build met the 500 ms target. Working sets varied substantially
between runs of the same executable. The private bytes were similar,
so the working set difference should not be taken as a memory saving.

## 2026-12-12 — Managed Gemma inference

Interleaved three launches each of the preceding stroker build and the
[managed Gemma build](managed-gemma-performance.md). Windows amd64, CGO
disabled, stripped, path-trimmed and simulated, with new data directories
and no model loaded into the measured process. Other tests were running.

| Median | Stroker follow-up | Managed Gemma |
| --- | ---: | ---: |
| Ready (ms) | 525.2 | 520.3 |
| Initial working set (bytes) | 29,532,160 | 28,663,808 |
| Working set after 4.5 s more (bytes) | 29,532,160 | 28,663,808 |
| Private bytes | 60,010,496 | 59,678,720 |

Neither met the 500 ms target. The small timing difference is within
launch noise. Both working sets were below 40 MB in this run. Model-load
VRAM and first-request latency are separate from these idle measurements.

## 2026-12-12 — Stroker timing and planner follow-up

Windows amd64, CGO disabled, stripped and path-trimmed, using the same
simulated launch procedure as the preceding vibration comparison.
Six interleaved launches used new local data directories, no hardware,
and no model requests. Other tests were running during the measurement.

| Median of three launches | Independent vibration | Stroker follow-up |
| --- | ---: | ---: |
| Ready (ms) | 522.6 | 516.7 |
| Initial working set (bytes) | 35,094,528 | 45,060,096 |
| Working set after 4.5 s more (bytes) | 35,094,528 | 44,421,120 |
| Private bytes | 60,395,520 | 59,547,648 |

The new executable missed the 500 ms and 40 MB targets. Private bytes
were slightly lower. Observed initial working sets ranged from 35.04
to 45.75 MB for the comparison build and 44.42 to 45.14 MB for the
updated build. These short observations do not isolate a cause.

## 2026-12-11 — Independent vibration phrases

Retested against the preceding readiness build using the launch procedure
below. Each probe used a fresh simulator directory and an unused port.
Tests were running concurrently. The first table uses three interleaved
launches per build and no model generations. The working set was
unchanged at a second reading 4.5 seconds later.

| Metric | Readiness | With phrases |
| --- | --- | --- |
| First healthy response, ms | 585.4 / 539.5 / 530.5 | 545.1 / 537.2 / 543.7 |
| Working set, bytes | 33,615,872 / 32,792,576 / 32,645,120 | 31,232,000 / 45,764,608 / 44,867,584 |

Median private bytes were 59,867,136 and 59,985,920 respectively.
Earlier trials also showed higher working set on the candidate. These
tests do not identify the cause. Neither build invoked the phrase
search in these idle launches.

A repeat using separate copies of the binaries in the same directory
measured 77.25, 29.04 and 29.02 MB for the control and 76.73, 28.65
and 29.19 MB for the candidate. Both first launches were outliers.
The candidate met the 40 MB goal in this comparison and missed it in
the original one. Median startup remained over 500 ms in both. The
stripped binary remains below 30 MB.

Run `go test ./internal/motion -run '^$' -bench BenchmarkVibrationRetarget -benchmem`
to measure the phase search. One run on a Ryzen 9 9950X3D measured
62,728 ns/op with no heap allocation for the 30-second candidate.

## 2026-12-11 — Vibrator-only readiness and planning

Windows amd64, Go 1.26.11, v1.0.0 (`5e188fc6`) and the working changes on
`codex/vibrator-autopilot-readiness`. Both builds used `CGO_ENABLED=0`,
`-buildvcs=false -trimpath -ldflags "-s -w"`. Each invocation used
`-console plain -simulate-motion -port-policy fixed -addr 127.0.0.1:<port>`
and a fresh isolated `-data-dir`. No browser or model was opened for those
six launches. Child processes were excluded. Each working set is the mean
of three samples 400 ms apart after four state requests 500 ms apart.

| Metric | v1.0.0 | Candidate |
| --- | --- | --- |
| Launch to first healthy response, ms | 598.2 / 510.9 / 511.1 | 513.9 / 510.3 / 513.1 |
| Idle working set, bytes | 77,266,944 / 28,233,728 / 27,885,568 | 30,076,928 / 29,458,432 / 30,060,544 |

The six tests ran interleaved on a host also running verification jobs.
The first baseline launch was an outlier. Median cold start was 511.1 ms
versus 513.1 ms. Both exceeded the 500 ms target. These data do not
establish an active-session or long-duration memory result.

## 2026-09-08 — AI runtime improvements

Baseline `c1f7b7cb`, branch `codex/ai-runtime-improvements`; Windows/amd64,
Go 1.26.4, Ryzen 9 9950X3D, `CGO_ENABLED=0`, `-trimpath -ldflags '-s -w'`.
No new Go/browser dependency. See [implementation and limits](ai-runtime-improvements-2026-09-08.md).

| Measurement | Baseline | Candidate |
| --- | ---: | ---: |
| Stripped app | 19,116,032 B | 19,183,104 B (+67,072) |
| Main JS raw / gzip level 9 | 755,229 / 208,618 B | 763,057 / 211,013 B |
| Labs JS raw / gzip level 9 | 52,019 / 14,585 B | 52,019 / 14,586 B |
| All `dist` files, raw | 2,011,769 B | 2,020,773 B (+9,004) |
| Lazy locale growth, each | — | 310–367 B raw / 142–161 B gzip |
| Fresh `/healthz` observations | 603.9 / 588.1 ms | 610.2 / 595.6 / 592.6 / 585.7 ms |
| Stopped working set across launches | 22,491,136–68,653,056 B | 25,305,088–67,874,816 B |
| Private commitment across launches | 57,131,008–58,507,264 B | 57,106,432–57,663,488 B |

Each launch uses a fresh isolated simulator directory, no browser or model,
four state warmups 500 ms apart and three RSS samples 400 ms apart. All three
samples per process were equal, but Windows working-set variation between
processes is large. The last adjacent pair measured 588.1/592.6 ms and
22,491,136/25,583,616 B RSS. Do not infer an idle-memory reduction or close the
SQLite waiver from these observations. The 500 ms startup target remains unmet.
Only the owned measurement processes were stopped; the actual review app uses
separate data and stays open with a working LLM. The final tooltip correction
adds 512 bytes to the earlier candidate binary. Its final launch observed
585.7 ms, 34,082,816 B working set and 57,262,080 B private commitment; earlier
candidate launches establish the Windows working-set variation above.

`BenchmarkMultipartAudio32MiB` constructs and drains a multipart reader over
already-present audio. An ignored overlay recreates the baseline buffered
builder on the same toolchain, excluding file reads/network/recognition:

| Method | ns/op, three runs | B/op | allocs/op |
| --- | --- | --- | --- |
| Buffered multipart | 1,861,566 / 2,167,814 / 2,069,791 | 33,566,577–33,566,661 | 44–45 |
| Multipart reader | 387,226 / 386,415 / 403,463 | 35,881–35,884 | 54 |

The reader avoids the large copy (about 99.9% fewer allocated bytes) despite
ten more small allocations. It is not an end-to-end ASR throughput claim. The
core's upload validation/staging remains bounded and still reads incoming audio.

The original 200 × 1,998-byte synthetic saved-memory fixture produces a
401,604-byte system prompt at the baseline and 7,604 bytes with bounded memory
selection. Stored entries are untouched. Tokenizer-specific capacity and
inference latency were not measured with that fixture.

Real review chat with Ollama Granite 3B: 53 ms first visible token, 44 ms
provider-reported prefill and 122 ms generation, one call with no repair or
fallback. Streaming speech tests establish first PCM scheduling before response
completion; actual model first-audible latency and listening remain unmeasured.

Local evidence: `.scratch/ai-module-review/{asr-benchmark.txt,bundle-final.json,
measure-*-final.json,measure-final-candidate.json,measure-paired-*.json,measure-visual-final.json,
implementation-chat-check.json}`. Runtime evidence stays ignored.

## 2026-09-06 — funscript filter quality

Parent `72f8a9be`, candidate continuous media filters; Go 1.26.4,
Windows/amd64, Ryzen 9 9950X3D, `CGO_ENABLED=0`, `-trimpath -ldflags '-s -w'`.
No new runtime dependencies. See the [review](funscript-filter-review-2026-09-06.md).

| Measurement | Parent | Candidate |
| --- | ---: | ---: |
| Stripped binary | 19,123,200 B | 19,113,472 B (−9,728) |
| Main JS, raw / gzip level 9 | 752,331 / 207,653 B | 754,420 / 208,240 B (+2,089 / +587) |
| Labs JS, raw / gzip level 9 | 52,019 / 14,545 B | unchanged |
| Lazy locale JS growth (four non-English locales) | — | 592–696 B raw / 201–214 B gzip each |
| Fresh launch through `/healthz` | 593.9 ms | 582.2 ms |
| Stopped working set (three equal samples each) | 33,841,152 B | 34,000,896 B |
| Stopped private commitment | 58,294,272 B | 58,437,632 B |

RSS follows four state warmups spaced 500 ms apart and three samples spaced
400 ms apart; separate fresh isolated simulator processes, no browser or model
loaded. Both samples exceed the 500 ms startup target; no startup or SQLite
RSS waiver is closed. These single-launch observations do not measure active
hardware or a distribution. They are approximately 32.27/32.43 MiB working sets.

The existing 100k-action `BenchmarkMediaSeek` includes slicing, filters and shared
plan compilation, excluding video decoder and transport. Ordinary candidate
seeks retain eight allocations: start 1.58–1.80 ms / 6.42 MB, middle 0.99–1.27 ms
/ 3.21 MB, near end 0.17–0.21 ms / 0.66 MB. The 100k chatter smoothing case
takes 15.31–16.10 ms / 18.85 MB (prior observation approximately 14 ms), retaining
O(n log n) bookkeeping with a more conservative media predicate.

Rounding 50k remaining actions now takes **3.272 / 3.281 / 3.335 ms**,
**9,216,207–9,216,222 B / 10 allocations**. The parent approximately 1.1 ms /
4.39 MB result silently skipped rounding because inserted points exceeded its
point budget. The new result performs rounding for every eligible corner; it
is an explicit cost of actually applying the filter. A 100k-point regression
checks that no eligible corner is silently dropped. Exact preallocation and a
closed-form apex solve reduced the first continuous implementation's 27.5–32.3
ms / 29.54 MB / 40 allocations to the numbers above. This optimization is not
claimed as a speedup against the parent no-op result.

Evidence: `.scratch/funscript-filter-quality/{bundle-size.json,measure-parent.json,
measure-candidate.json,benchmarks.txt,benchmarks-rounded-optimized.txt}`. Runtime
evidence stays ignored; only canonical `web/dist` is embedded and committed.

## 2026-09-06 — architecture and lifecycle audit

Baseline `df3d4a73` and the architecture-audit candidate use Go 1.26.4 on
Windows/amd64 (Ryzen 9 9950X3D). Both binaries were built with
`CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' ./cmd/magichandy`.
The [audit](architecture-review-2026-09-06.md) describes behavior and remaining
maintenance work.

| Measurement | Baseline | Candidate |
| --- | --- | --- |
| Stripped binary | 19,076,608 bytes | 19,080,192 bytes (+3,584) |
| Main JS, raw UTF-8 | 751,270 bytes | 751,511 bytes (+241) |
| Main JS, gzip | 207,642 bytes | 207,744 bytes (+102) |
| Fresh-data launch through successful `/healthz` | 596.2 ms | 555.5 ms |
| Stopped simulator working set, three samples | 67,424,256 / 67,424,256 / 67,424,256 bytes | 67,969,024 / 67,969,024 / 67,969,024 bytes |

Each startup is one local observation including process spawn and HTTP polling,
not a distribution or proof of uncached performance. Both exceed the 500 ms
target on this host. Working sets are 64.30 and 64.82 MiB; the existing SQLite
idle-memory waiver remains. There is no new memory-budget exception. RSS samples
follow four `/api/state` warmup reads spaced 500 ms apart and are 400 ms apart.
They measure only the Go process, exclude the browser and model/voice workers,
and use fresh isolated data with no motion or installed managed model. No
browser was opened on these measurement processes. Their own temporary
processes were stopped afterward; existing user sessions were preserved.

The actual handoff app uses separate isolated review data with a working local
Ollama model and an open browser. It is not the fresh-data RSS fixture.

`go test ./internal/memory -run '^$' -bench BenchmarkMemoryStateRead -benchmem
-count=3` compares 200 records of 2,000 ASCII characters each:

| Method | ns/op, three runs | B/op | allocs/op |
| --- | --- | --- | --- |
| Full snapshot | 477,604 / 467,474 / 504,978 | 475,992 / 475,987 / 475,988 | 1,463 |
| Aggregate summary | 33,247 / 34,448 / 34,382 | 1,232 | 36 |

The result is specific to the memory status read: about 14 times faster and
99.7% less allocation, with the same public counts. It does not imply that the
whole app or empty-memory polling becomes 14 times faster. No dependency,
schema migration, motion-sampling change, or extra embedded UI is introduced.
Machine-local logs and measurement fixtures stay in the ignored
`.scratch/architecture-audit/` directory.

This file records the baseline evidence required by
`docs/goals-and-guardrails.md`. Measurements must exclude browser, test runner,
Ollama, llama.cpp, CUDA, TTS, ASR, and other worker/model processes from the Go
core number.

## Environment

- Date: 2026-06-30 (Go idle), 2026-07-01 (Python baseline),
  2026-07-02 (Go active Cloud REST short run and one-hour soak; Browser
  Bluetooth UI/chat hardware run), 2026-07-06 (Phase 11B SQLite persistence),
  2026-07-11 (Phase 14 pattern library, LLM model manager, managed llama.cpp),
  2026-07-12 (Phase 14B hardware and Phase 14C UI evidence), 2026-07-13
  (Intiface deadline/ACK pacing follow-up), 2026-07-15 (startup, continuous
  voice, and managed NeuTTS follow-up), and 2026-07-18 (SQLite persistence
  reliability audit), and 2026-08-01 (managed context control, generated
  pattern quarantine, and model-owned chat motion), and 2026-08-02 (Windows
  package/update acceptance), 2026-08-22 (Creative compiled-output fidelity and
  reconciled countdown presentation), 2026-08-23 (Creative whole-percent
  fluidity and effective-pace review), and 2026-08-28 (authenticated HTTPS,
  account access GUI, profiles, and per-session control context)
- OS and architecture: Windows / amd64
- Go toolchain: Go 1.26.3 for earlier Go rows; Go 1.26.4 for Phase 11B and
  later measurements
- Python runtime: CPython 3.11 in the StrokeGPT-ReVibed `.venv`

## Measurements

| App | Commit | Command | Browser UI Opened | Child Worker/Model Processes Excluded | Steady RSS After Warmup | Peak RSS | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| StrokeGPT-ReVibed core idle | `6c56985` (2026-06-29) | `.venv\Scripts\python.exe app.py` with `STROKEGPT_OPEN_BROWSER=0`, `STROKEGPT_PORT=5017` | No, `Invoke-WebRequest` loaded `/` once (HTTP 200) | Yes — the 4.3 MB `.venv` shim process was excluded; the spawned real interpreter was measured; no LLM/TTS/ASR model loaded, no motion, no voice | 524.75-524.81 MB across 3 samples | Not measured separately | The idle number includes ML libraries imported at startup (Torch et al.), which is precisely the core-install-path overhead the rewrite removes. |
| MagicHandy Go core idle | Phase 1 commit `8ef14fe0` | `CGO_ENABLED=0 go build -o $env:TEMP\magichandy-phase1.exe ./cmd/magichandy`, then run built binary with `-addr 127.0.0.1:49718` | No, `Invoke-WebRequest` loaded `/` once | Yes | 8.96 MB (9,392,128 bytes) across 3 samples | Not measured separately | `/healthz` returned `ok`; `/` returned HTTP 200. |
| MagicHandy Go core active, Cloud REST short run | Phase 9B controller/SSE working tree | temp `CGO_ENABLED=0` binary, Cloud REST configured with real Handy, `POST /api/motion/start` at 25%, `GET /api/motion/events` held open, deterministic chat `stop` | No browser window; HTTP API exercised the app endpoints and SSE stream | Yes; no Ollama/llama.cpp/voice worker loaded | 16.75-16.76 MB (17,563,648-17,571,840 bytes) across 3 samples | Not measured separately | Real Cloud REST check returned OK/HSP available; motion SSE showed running `stroke` at 25%; chat `stop` returned `Stopping motion.` and cleanup Stop was sent. This is a short safety run, not the one-hour soak. |
| MagicHandy Go core active, Cloud REST one-hour soak | Phase 9B soak-evidence working tree | temp `CGO_ENABLED=0` binary under `.tmp-phase9b-soak`, Cloud REST configured with real Handy, `POST /api/motion/start` at 25%, `GET /api/motion/events` held open, one sample per minute, deterministic chat `stop` cleanup | No browser window; HTTP API exercised the app endpoints and SSE stream | Yes; measured only the `magichandy` PID, excluding the PowerShell supervisor/SSE reader and direct-stop cleanup helper | 18.41-20.16 MB (19,300,352-21,139,456 bytes) across 56 warmed samples from 302s through 3600s | 20.16 MB (21,139,456 bytes) | 61 total samples from 2s through 3600s; all samples reported `running=true` at 25%; SSE log recorded 28,800 lines with 14,392 running events; warmed RSS range grew 9.53%, within the +20% Phase 9B gate; chat `stop`, motion stop, Cloud stop, and direct cleanup Stop all completed. |
| MagicHandy Go core active, Browser Bluetooth UI/chat short run | Phase 9B Browser Bluetooth readiness/play patch working tree | temp binary under `.tmp-phase9b-manual`, running on `127.0.0.1:49736` with dispatch owner `browser_bluetooth`; Edge Web Bluetooth selected `OHD_hw0_29b3243120f4`; visible UI Start at 28%, deterministic chat `stop`, then a repeat UI Start/Stop for RSS samples | Yes; the user's running Edge profile owned the BLE GATT link | Yes; measured only the `magichandy` PID, excluding Edge, Codex, and automation helpers | First run active sample 17.23 MB (18,063,360 bytes; post-chat-stop 18,071,552 bytes). Repeat active RSS 17.52-17.53 MB (18,374,656-18,378,752 bytes) across 3 samples | Not measured separately | Visible Check connection returned `Connected: HSP ready / Unknown / 0 ms` without queuing `hsp/state`. First run: UI Start sent `stroke_window` 97 ms, `hsp_add` 236 ms, `hsp_play` 176 ms, all `browser_ack`; chat `stop` returned `Stopping motion.` and Stop ACKed in 163 ms. Repeat run: `stroke_window` 80 ms, `hsp_add` 235 ms, `hsp_play` 116 ms, UI Stop 71 ms. Speed remained 28%, below the 40% automated-test cap. |
| MagicHandy Go core idle/API-read, SQLite persistence | Phase 11B SQLite working tree | `CGO_ENABLED=0 go build` under `%TEMP%\magichandy-phase11b-budget-*`; stripped binary run with `-addr 127.0.0.1:49750 -data-dir %TEMP%\magichandy-phase11b-budget-*\data-stripped`; `/healthz` for idle, then `/api/state`, `/api/settings`, `/api/memory`, `/api/prompt-sets` for DB-backed reads | No browser window; HTTP API exercised by `Invoke-WebRequest` | Yes; measured only the `magichandy-stripped` PID | Idle after `/healthz`: 54.13 MB (54,132,736 bytes) across 3 warmed samples. After DB-backed API reads: 54.36 MB (54,362,112 bytes) across 3 samples | Not measured separately | Binary size re-measured separately: 17.92 MB plain (17,916,928 bytes) / 12.32 MB stripped (12,319,744 bytes). Stripped binary remains under the <30 MB size budget; RSS exceeds the original <40 MB idle target and is recorded as the Phase 11B SQLite waiver in `docs/goal-scorecard.md`. |
| MagicHandy Go core idle/library reads, Phase 14 | Phase 14 review working tree | plain and `-ldflags "-s -w"` builds under `%TEMP%\MagicHandy-phase14-budget`; fresh stripped binary with isolated data dir; `/healthz` for idle, then five `GET /api/library` reads | No browser window; HTTP API exercised by `Invoke-WebRequest` | Yes; measured only the stripped MagicHandy PID | Idle after `/healthz`: 52.49 MiB (55,042,048 bytes) across 3 equal samples. After library reads: 52.99 MiB (55,562,240 bytes) across 3 equal samples | Not measured separately | Plain binary 18,464,256 bytes; stripped binary 12,766,208 bytes. Embedded JS is 250,740 bytes / 74,321 gzip; CSS 26,797 / 6,212 gzip; combined gzip 80,533 bytes (+8,174, +11.3% from Phase 13). No model or voice worker loaded. |
| MagicHandy Go core idle/model-manager reads | Managed llama.cpp runtime working tree | plain and `-ldflags "-s -w"` `CGO_ENABLED=0` builds; fresh stripped binary on `127.0.0.1:49735` with isolated data; `/healthz` for idle, then twenty `GET /api/llm/models` reads | No browser window for RSS; rendered UI measured separately | Yes; no Ollama/llama.cpp/voice worker included | Idle after `/healthz`: 52.73 MiB (55,296,000 bytes) across 3 equal samples. After model-manager reads: 53.40 MiB (55,992,320 bytes) across 3 equal samples | Not measured separately | Plain binary 18,822,656 bytes; stripped binary 13,031,936 bytes. Embedded JS is 266,268 bytes / 78,339 gzip; CSS 31,934 / 7,091 gzip; HTML 454 / 288 gzip; combined gzip 85,718 bytes (+5,185 / 6.4% from Phase 14). Cold starts measured 556/534/533 ms with the client-side PowerShell probe. No model bytes or runner process were loaded. |

| MagicHandy Go core idle, Phase 14B Intiface owner | Final Phase 14B working tree | plain and `-ldflags "-s -w"` `CGO_ENABLED=0` builds; fresh stripped binary on `127.0.0.1:49764` with isolated data; `/healthz`, two-second warmup, then three one-second samples | No browser window for RSS | Yes; no Intiface Central, device, model, or voice worker included | 53.20 MiB (55,779,328 bytes) across 3 equal samples | Not measured separately | Plain binary 19,205,632 bytes; stripped binary 13,309,952 bytes. Embedded JS is 270,506 bytes / 79,435 gzip; CSS 32,443 / 7,177 gzip; HTML 454 / 281 gzip; combined gzip 86,893 bytes (+1,175 / 1.4%). The pure-Go websocket owner and unconditional Stop hardening add 278,016 stripped bytes (+2.1%) over the managed-runtime baseline. |
| MagicHandy Go core idle, Phase 14C compacted connection manager | Final Phase 14C working tree | plain and `-ldflags "-s -w"` `CGO_ENABLED=0` builds under `%TEMP%\MagicHandy-connection-final`; fresh stripped binary on `127.0.0.1:49781` with isolated data; `/healthz`, two-second warmup, then three one-second samples | No browser window for RSS; rendered UI checked separately | Yes; no device, model, or voice worker included | 53.47 MiB (56,066,048 bytes) across 3 equal samples | Not measured separately | Final artwork/visualizer refinement: plain binary 19,675,648 bytes; stripped binary 13,779,968 bytes. JS 281,698 / 82,637 gzip; CSS 41,123 / 8,653 gzip; HTML 454 / 286 gzip; isolated PNG 444,236 / 437,427 gzip; total embedded browser payload 767,511 raw / 529,003 gzip. RSS is retained from the preceding Phase 14C sample because only embedded browser assets changed. |
| MagicHandy source-installer/compiler bootstrap | Source-installer follow-up working tree | plain and `-ldflags "-s -w"` `CGO_ENABLED=0` builds under `%TEMP%`; clean pinned llama.cpp CPU build in ignored scratch data, followed by manifest and `--version` probes | No browser window; no app process needed for script-only runtime change | Yes; the external CPU runner was built/probed, then scratch data was removed | Retained 53.47 MiB Phase 14C idle sample; the changed embedded script runs only during an explicit managed-runtime build | Not measured separately | Plain binary 19,677,696 bytes; stripped binary 13,782,016 bytes (+2,048 each). Browser payload is unchanged. CMake selected Visual Studio 18/MSVC 19.51 plus Windows SDK 10.0.28000.0; the clean build completed in 70.8 s and the runner reported pinned commit `c749cb0`. |
| MagicHandy Intiface deadline/ACK pacing | Intiface smoothness follow-up working tree | plain and `-ldflags "-s -w"` `CGO_ENABLED=0` builds under `%TEMP%`; canonical frontend production build and level-9 gzip measurement | No browser window; no app process or physical device used | Yes; no Intiface Central, device, model, or voice worker included | Retained 53.47 MiB Phase 14C idle sample; RSS not re-measured for this transport-only follow-up | Not measured separately | Plain binary 19,793,920 bytes; stripped binary 13,870,080 bytes. Embedded UI is 777,057 raw / 531,309 gzip bytes; HTML/CSS/JS excluding unchanged artwork is 332,821 raw / 93,912 gzip bytes. Automated timing evidence is recorded below; a live matched run remains required. |
| MagicHandy startup with managed NeuTTS configured | Startup/continuous-voice hardening working tree on `22f61110` | plain and `-ldflags "-s -w"` `CGO_ENABLED=0` builds under `.scratch`; copied SQLite data with NeuTTS selected and a junction to the installed managed runtime; three isolated launches on ports 49894-49896, polling `/healthz` every 10 ms with one pre-created `HttpClient` | No browser window for timing; rendered UI checked separately | Yes; no model or voice worker process was started | RSS not re-measured | Not measured separately | Client-side cold-start samples were 679 / 282 / 287 ms, including process-spawn and request overhead. `/api/state` confirmed `neutts_air`, voice enabled, and codes/transcript configured. Startup traversed that configuration without hashing roughly 1.1 GiB before listening. Plain binary 20,226,560 bytes; stripped binary 14,183,936 bytes. Embedded UI is 814,809 raw / 542,571 gzip bytes; HTML/CSS/JS excluding unchanged artwork is 370,573 raw / 105,144 gzip bytes. |
| MagicHandy Go core idle/shared SQLite reads | Persistence reliability audit working tree, merged with installer and pattern-library audits | plain and `-ldflags "-s -w"` `CGO_ENABLED=0` builds under `.scratch`; fresh stripped binary with isolated data directory; `/healthz`, two-second warmup, then `/api/state`, `/api/settings`, `/api/memory`, `/api/prompt-sets`, `/api/llm/models`, and `/api/library` | No browser window; HTTP API exercised by `Invoke-WebRequest` | Yes; no device, model, or voice worker process started | Conservative run: 53.89 MiB (56,512,512 bytes) idle and 54.36 MiB (56,999,936 bytes) after reads, each across 3 equal samples. Three repeated exact-final launches: 13.16-13.24 MiB idle and 14.13-14.25 MiB after reads; private bytes remained 47.27-47.58 MiB idle and 47.94-48.04 MiB after reads. | Not measured separately | Final merge-tree plain binary 20,602,368 bytes; stripped binary 14,466,560 bytes. Production now has one process-owned pool with four maximum connections and one warm idle connection instead of six logical pools with no idle retention. Windows working-set residency varied too much to claim the lower repeat as a budget improvement, so the conservative SQLite waiver remains. |
| MagicHandy chat-motion and generated-catalog restoration | Current model-owned chat-motion working tree | plain and `-ldflags "-s -w"` `CGO_ENABLED=0` builds under `.scratch`; fresh stripped binary with isolated data; process launch to TCP listen and `/healthz`; read-only `/api/library` classification check | No browser for measurement; rendered review is separate | Yes; no device, model, or voice worker started | RSS not re-measured; catalog restoration changes embedded data and startup reconciliation | Not measured separately | Plain binary 23,496,192 bytes; stripped binary 16,949,248 bytes, +545,792 / +534,528 from the quarantine tree and still below 30 MB. Cold start listened in 107.0 ms and returned `/healthz` in 139.1 ms. `/api/library` reported 199 total patterns, all 171 generated entries active, 170 generated entries experimental, and `Easy Drive 4` as the sole normally labeled generated entry. The 165 unsafe source curves are resampled through normal catalog controls; no generated ID has an exact-timing exemption. |
| MagicHandy Windows package and release discovery | Phase 16 packaging working tree | plain and stripped `CGO_ENABLED=0` builds; canonical Vite build with per-file level-9 gzip; dirty-marked local release build; manifest/outer-hash verification; silent setup, version probe, isolated-data launch, live GitHub release check, active-process over-install, restart, and silent uninstall | Browser not opened for measurement; HTTP API exercised directly | Yes; no device, model, or voice worker started | RSS not re-measured | Not measured separately | Plain/stripped core is 23,509,504 / 16,907,264 bytes. Complete embedded UI is 1,646,533 raw / 788,728 gzip; HTML/CSS/JS is 1,202,297 / 351,331; English startup is 781,869 / 206,975. The shared payload includes 68 offline documentation files and produced a 15,581,904-byte portable ZIP and 9,235,653-byte unsigned setup EXE. All 88 manifest files and both outer hashes passed. Live `/api/update?refresh=1` returned `no_release`, matching the canonical repository; over-install closed the old app, retained Japanese/setup settings, restarted, and uninstall retained the database. |
| MagicHandy Creative compiled-output fidelity | Alpha.30 candidate working tree | plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical Vite build with per-file zlib level-9 measurement | No browser for measurement; rendered review is separate | Yes; no device, model, or voice worker included in core measurements | RSS not re-measured; the plan summary is computed only when a Creative target is compiled and is excluded from the 8 Hz motion SSE payload | Not measured separately | Plain/stripped core is 24,109,568 / 17,368,064 bytes, +41,984 / +46,592 from alpha.29 and below 30 MB. Complete embedded UI is 1,696,068 raw / 803,095 gzip; HTML/CSS/JS is 1,251,832 / 365,698; English startup is 810,662 / 214,068. The deadline UI adds 875 raw / 280 gzip bytes; compiled timing and perceptual evaluation are backend-only. |
| MagicHandy Hei Autopilot responsiveness | Alpha.31 candidate working tree | plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical production browser output retained after a test-only frontend change | No browser for measurement; rendered review is separate | Yes; no device, model, or voice worker included in core measurements | RSS not re-measured; prompt composition, parser normalization, and managed-runner priority add no persistent motion loop or SSE field | Not measured separately | Plain/stripped core is 24,137,728 / 17,370,112 bytes, +28,160 / +2,048 from alpha.30 and below 30 MB. Complete embedded UI remains 1,696,068 raw / 803,095 gzip; HTML/CSS/JS remains 1,251,832 / 365,698; English startup remains 810,662 / 214,068. The only frontend change is regression coverage, so the shipping bundle is byte-identical. |
| MagicHandy default-persona settings route | Alpha.32 candidate working tree | plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical Vite build with per-file zlib level-9 measurement | Rendered click-through checked separately in an isolated current-source browser app | Yes; fake transport remained at zero commands and no device credential was copied | RSS not re-measured; the production change replaces one static hash route and adds no runtime state, process, or backend field | Not measured separately | Plain/stripped core remains 24,137,728 / 17,370,112 bytes and below 30 MB. Complete embedded UI is 1,696,070 raw / 803,096 gzip; HTML/CSS/JS is 1,251,834 / 365,699; English startup is 810,664 / 214,069. The corrected `model` to `prompts` route adds 2 raw / 1 gzip byte to each code-bearing measure. |
| MagicHandy bounded startup recovery | Alpha.33 candidate working tree | plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical frontend rebuilt and compared to alpha.32 | Isolated rendered Chat handoff checked separately with a real text-only app response | Yes; installed failure was inspected read-only, while the review app used fake transport with zero commands and no device credential | RSS not re-measured; one startup tolerance, one typed error, and generation-bound mode teardown add no persistent loop, process, or SSE field | Not measured separately | Plain/stripped core is 24,116,224 / 17,374,720 bytes, -21,504 / +4,608 from alpha.32 and below 30 MB. Complete embedded UI remains 1,696,070 raw / 803,096 gzip; HTML/CSS/JS remains 1,251,834 / 365,699; English startup remains 810,664 / 214,069. The backend-only fix leaves the shipping browser bundle byte-identical. |
| MagicHandy Creative whole-percent fluidity | Alpha.35 candidate working tree | plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical frontend rebuilt and compared to alpha.34 | Credential-free isolated Chat handoff checked separately with direct provider generation and one real text-only app response | Yes; the review app used fake transport with zero commands and no device credential. A separate user-driven Cloud trace was evaluated for wire timing but excluded from binary measurement. | RSS not re-measured; generated-frame cleanup changes no persistent state, loop, process, or SSE field | Not measured separately | Plain/stripped core is 24,157,696 / 17,404,928 bytes, -10,240 / +10,752 from alpha.34 and below 30 MB. The production frontend is byte-identical to alpha.34. The current-source Cloud trace emitted 195 active points over 10.395 seconds with no rounded duplicate edge. |
| MagicHandy effective Creative pace and review-safe Autopilot | Alpha.36 candidate working tree | plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical Vite build with per-file zlib level-9 measurement; exact-source app launched with `-simulate-motion` | Yes; the Chat sidebar, requested/effective pace presentation, concise Stop control, and running Autopilot state were checked in the isolated browser app | Yes; the final review database had no device connection key, the injected `fake_handy` transport owned every engine command, and Cloud command count remained zero. Ollama was excluded from core size. | RSS not re-measured; pace summaries are compiled with plans and the bounded stopped-trace archive writes only after Stop. The simulator is opt-in and adds no production process. | Not measured separately | Plain/stripped core is 24,205,824 / 17,445,888 bytes, +48,128 / +40,960 from alpha.35 and below 30 MB. Complete embedded UI is 1,699,951 raw / 804,516 gzip; HTML/CSS/JS is 1,255,715 / 367,119; English startup is 812,618 / 214,675. The 8B Granite review model authored a valid first Creative target and crossed multiple segment boundaries over the complete shared engine while all transport results remained `fake_handy`. |
| MagicHandy persona-addressed chat composer | Alpha.37 candidate working tree | plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical Vite build with per-file zlib level-9 measurement; exact-source app launched with `-simulate-motion` | Yes; reciprocal selections between the Settings-backed MagicHandy default and Hei immediately changed the visible composer placeholder to the matching name, and browser error logs remained empty | Yes; the isolated app contained no device credential, the engine remained idle, and one real text-only Hei chat response used one Ollama provider call with no repair, semantic fallback, or motion action. Ollama was excluded from core size. | RSS not re-measured; the backend adds one display field to the existing chat-session response and the frontend derives no parallel persona state, loop, process, or dependency | Not measured separately | Plain/stripped core is 24,209,408 / 17,448,448 bytes, +3,584 / +2,560 from alpha.36 and below 30 MB. Complete embedded UI is 1,700,091 raw / 804,603 gzip; HTML/CSS/JS is 1,255,855 / 367,206; English startup is 812,788 / 214,756. The localized placeholder adds 140 raw / 87 gzip bytes overall and 170 raw / 81 gzip bytes to startup. |

| MagicHandy account access GUI and control context | Account-GUI branch working tree over published foundation `b6537f0d` | Plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical Vite build with per-file zlib level-9 measurement; five fresh-data launches of the exact stripped binary; isolated review process on `127.0.0.1:49902` with `-simulate-motion` | Yes; the exact review app was rendered at the setup **Access** step, with the loopback-only choice selected and Emergency Stop visible | Yes; browser and external Ollama were excluded, and no llama.cpp, voice, device, or model worker ran inside the core process | Fresh `/healthz` idle: 21.58 MiB working set / 54.16 MiB private bytes (22,626,304 / 56,786,944) across three equal samples. UI-loaded review after settings and LLM-status traffic: 25.61 MiB / 55.54 MiB (26,849,280 / 58,236,928) across five equal samples. | Not measured separately | Plain/stripped core is 25,175,552 / 18,162,176 bytes, leaving 11,837,824 bytes below the stripped budget. Complete UI is 1,774,857 raw / 823,883 level-9 gzip; HTML/CSS/JS is 1,330,621 / 386,486; English startup is 854,268 / 223,825. A controlled five-launch repeat listened in 73.6-123.8 ms and completed `/healthz` in 77.8-124.9 ms. The immediately preceding first launch after rebuild was a 600.0 ms host outlier; its next four were 84.9-131.5 ms. The exact review app used fake transport, held no device credential, and its configured `huihui_ai/granite4.1-abliterated:3b` Ollama model returned a non-empty readiness completion. No motion command was issued. |
| MagicHandy eight-character password feedback and protected-setup sign-in | Account-GUI password/session follow-up working tree | Plain and release-style stripped `CGO_ENABLED=0` builds with `-trimpath`; canonical Vite build with per-file zlib level-9 measurement | No browser opened for this size sample; rendered review is recorded separately | Yes; no app or worker process was required for size measurement | RSS not re-measured; the frontend adds one shared presentational component and the backend changes bounded validation plus first-completion session revocation | Not measured separately | Plain/stripped core is 25,180,672 / 18,167,296 bytes (+5,120 each) and remains below 30 MB. Complete UI is 1,777,902 raw / 824,834 gzip (+3,045 / +951); HTML/CSS/JS is 1,333,666 / 387,437; English startup is 855,507 / 224,270. The artwork and dependency set are unchanged. |

Core idle result: the pre-SQLite Go core idled at roughly **1/58th** of the
Python core (8.96 MB vs ~525 MB) on the same machine. After the Phase 11B
pure-Go SQLite dependency, the stripped Go core idles around **54 MB**, still
about **1/10th** of the Python core but above the original <40 MB idle target.

Still required for current-build evidence:

- repeat active motion + transport + SSE + chat RSS and the one-hour soak on the
  post-SQLite build; the 2026-07-02 measurements remain historical baselines
- recheck Browser Bluetooth reverse/Stop behavior and endurance
- repeat the matched Intiface run with the deadline-driven pacer and
  `motion_trace.v3`, including subjective feel

## Voice Startup and Local TTS Evidence

- 2026-08-01 managed Faster Qwen3-TTS lifecycle/latency check on an RTX 5070
  Ti: a full discarded-utterance warm-up reached ready in 14.82 seconds. The
  replacement one-frame full-path warm-up reached ready in 13.06 seconds while
  preserving about 0.40 seconds to first audio and 0.86 seconds total for the
  same 3.6-second WAV. A seed/tone settings save completed in 7 ms without
  changing the worker start timestamp. The next request through the current Go
  core, adapter, and managed server returned a valid 172,844-byte 24 kHz mono
  WAV in 1.52 seconds; managed Parakeet recognized the sentence, differing only
  on the phonetic spelling of "Qwen." No hardware motion was issued.

- The installed schema-2 CPU-only `stream_pcm.exe` exposed the latency defect.
  A direct instrumented run took 127.27 s wall time: 10.91 s model load, 90.86 s
  to first audio, 116.10 s synthesis, and 66.72x real-time factor. Source review
  found both llama.cpp `n_gpu_layers=0` and the CPU ndarray codec, followed by a
  fresh process/model load for every request.
- The exact pinned source built with all-layer CUDA backbone offload and WGPU
  NeuCodec completed its one-shot probe in 5.28 s wall time: 1.90 s model load,
  2.06 s to first audio, 2.45 s synthesis, and 1.39x real-time factor. The build
  used Rust 1.94.0, CUDA 13.3, and an RTX 5070 Ti.
- Through MagicHandy's persistent framed runner and real Go voice worker, model
  load took 1.87 s. The first request produced audio at 1.01 s and completed in
  2.18 s; a warm second request produced audio at 0.47 s and completed in 1.17
  s. Cancellation after the first chunk reached terminal `canceled`; the same
  process then completed a recovery request with 96,960 PCM bytes and exited
  cleanly. CPU fallback retains the five-minute request timeout.
- A quality investigation used the official 7.45 s Dave WAV/transcript and its
  372 official codes. Managed Parakeet transcribed the source and a direct Rust
  NeuCodec reconstruction essentially exactly, but recovered only fragments
  from the old generated output. The old pure-Rust phonemizer emitted incorrect
  IPA for common words and dropped one word. With eSpeak NG 1.52 plus the
  upstream 50-token lookback, 5-token lookahead, and overlap-add decode, four
  random controlled requests retained every substantive target word in ASR;
  two transcriptions were exact. TTFA was 1.06-2.05 s, synthesis was
  2.06-3.89 s, and generated clip duration was 3.10-6.08 s on the same RTX 5070
  Ti. Subjective speaker similarity remains separate acceptance evidence.
- A consistency sweep then found 4.60-9.10 s output durations across 12 warm
  random generations of identical text. In a four-sentence fixed-seed corpus,
  seed 5 truncated one 17-word request to 0.14 s/silence and seed 10 garbled a
  time/name phrase; seed 3 retained every target word. The schema-5 runner fixes
  seed 3 by default, replaces repeated full-history overlap-add with a
  sample-identical incremental accumulator, and keeps an 8-entry/8 MiB
  process-local exact-text PCM cache. Its four corpus WAVs matched the prior
  seed-3 SHA-256 hashes exactly. A 4.70 s repeat measured 1.91 s on cache miss
  and 0 ms on hit with identical WAV bytes. Unique corpus synthesis was
  1.37-2.73 s with 0.52-0.63 s runner TTFA. Browser completion polling was also
  reduced from 1000 to 250 ms; playback still begins only after full synthesis.
- A clean full-feature `update.ps1 -Yes` run rebuilt schema 4 to schema 5 in
  10 minutes 56 seconds, including 8 minutes 45 seconds for the pinned runner,
  and preserved the saved managed llama.cpp, Ollama, Parakeet, and NeuTTS
  choices. The activated manifest records seed 3, incremental overlap-add, and
  the 8-entry/8 MiB cache; its runner checksum matched disk. Both voice workers
  relaunched `running` / model `ready`. Through the production HTTP boundary,
  an uncached request reached `done` in 2.799 seconds and an exact repeat in
  34 ms. Both returned the same 277,484-byte WAV with SHA-256
  `f8ef77eee28a70ba649c5e0ee2811a4beccf15af3d7755c5399a04235f4b6eec`;
  the shared queue returned to zero and the runner process remained resident.
- The optional NeuTTS sampling settings add 2,038 raw / 535 gzip browser bytes:
  the complete embedded UI is 820,158 raw / 543,823 gzip bytes, and HTML/CSS/JS
  is 375,922 raw / 106,396 gzip bytes. Plain/stripped `CGO_ENABLED=0` binaries
  are 20,272,128 / 14,220,288 bytes. The runtime model and cache budgets are
  unchanged; random mode explicitly disables the existing PCM cache.
- The frontend reliability pass adds 7,734 raw / 2,325 gzip browser bytes for
  Bluetooth Stop invalidation, concurrent ordered TTS retrieval, serialized
  quick settings, lifecycle guards, and robust SSE parsing. The complete
  embedded UI is 827,892 raw / 546,148 gzip bytes; HTML/CSS/JS is 383,656 raw /
  108,721 gzip. Plain/stripped `CGO_ENABLED=0` binaries are 20,498,944 /
  14,386,176 bytes. No frontend or Go runtime dependency was added.
- A clean full-feature Windows PowerShell 5.1 update migrated the installed
  schema-3 CUDA/WGPU runtime to schema 4 in 11 minutes; the pinned native runner
  build took 8 minutes 32 seconds. An initial quality-probe failure left the old
  runtime active and removed all partial directories. After making the Unicode
  IPA comparison ASCII-safe for PowerShell 5.1, the retry activated a manifest
  whose runner hash matched disk, relaunched both voice workers, and completed a
  browser-triggered 141,120-byte NeuTTS request with an empty terminal queue.
- A clean full-feature `update.ps1 -Yes` run migrated the installed schema-2
  runtime to schema 3 CUDA/WGPU in 11 minutes 40 seconds; the pinned native
  runner build accounted for 8 minutes 44 seconds. The active NeuTTS tree is
  2,154,884,823 bytes (2.007 GiB) and its manifest records CUDA all-layer
  backbone offload, WGPU codec acceleration, the persistent protocol, and five
  checksum-verified CUDA llama/ggml DLLs. A second update reused the verified
  runtime and rebuilt/relaunched the app in 11.2 seconds.
- In the relaunched production app, configured Parakeet and NeuTTS roles both
  autoloaded to `running` with models `ready`. Two TTS requests through the real
  HTTP boundary reached `done` in 2.018 and 0.874 seconds, returned 164,160 and
  112,320 PCM bytes as valid WAVs, and retained the same `stream_pcm` process.
  A visible Edge test produced another 59,520-byte clip and returned the shared
  voice queue to zero. The first rendered pass exposed an asynchronous
  `HTMLAudioElement.play()` autoplay rejection; the shell now unlocks a
  persistent Web Audio context on a real pointer or keyboard gesture. The
  rebuilt pass completed with no playback toast and no browser warnings/errors.
- The production embedded UI was exercised at 1280×720 and 390×844. The
  continuous voice menu, reference preparation dialog, audio preview,
  transcription guide, and fixed Stop control remained reachable without
  horizontal overflow. The official Dave WAV reached browser media
  `readyState=4`; the dialog prepared 372 codes and restored focus on Escape.
  Browser warning/error logs were empty. Real microphone segmentation and
  latency remain unmeasured on hardware.
- The final stripped app also exercised the installed managed-Parakeet CPU
  module through its production HTTP boundary. The official 7.45 s Dave WAV was
  normalized to canonical 16 kHz mono PCM16, the worker started, the upload was
  accepted, and the request reached `done` with a recognizable transcript in
  under one second after submission. The worker was stopped and all app,
  adapter, and model-server processes were gone afterward. This isolates the
  real model/runner integration from the still-unmeasured browser microphone,
  DSP, and VAD path.

## Full App Path Evidence

- 2026-07-02 Cloud REST browser UI/chat path: launched the embedded UI in the
  in-app browser against a real Handy with the motion envelope capped at 10-35%.
  The visible connection-check button reported `Connected: HSP ready / 540 ms`;
  the visible Start motion button started `Stroke` at 23%; the SSE-driven
  visualizer reported `Running` with `Stroke - speed 23%`; the chat form sent
  `stop`, received the deterministic `Stopping motion.` reply, and the motion
  UI returned to `Idle`. An explicit Cloud stop cleanup succeeded afterward.
- 2026-07-02 Browser Bluetooth browser UI attempt: switched the visible UI to
  `browser_bluetooth`, saved the dispatch owner, observed the Bluetooth panel,
  `Browser: Available`, and an enabled Connect button. Automated browser clicks
  could not complete `requestDevice`; Chromium returned `Must be handling a user
  gesture to show a permission request.` Browser Bluetooth full motion/chat
  validation remains open until a human selects the device in the chooser.
- 2026-07-02 Browser Bluetooth Edge/Windows attempt with the device in
  Bluetooth mode: launched an isolated Edge profile against a local
  `browser_bluetooth` MagicHandy server with speed capped at 35%. Edge exposed
  Web Bluetooth and DevTools `DeviceAccess` on the page target, but the chooser
  event returned an empty device list. Additional `requestDevice` probes using
  the reported `OHD` device name and `OHD` prefix also returned empty device
  lists. After disabling DevTools chooser interception, a visible manual Edge
  page remained `Bluetooth disconnected` for four minutes. Windows PnP did not
  list an `OHD` Bluetooth device, and a Windows BLE advertisement watcher saw
  zero advertisements while running. The UI discovery filter was widened to
  include `OHD`/Handy name prefixes, but hardware app-path validation remains
  open until the OS/browser can see and select the device.
- 2026-07-02 Browser Bluetooth connected Edge follow-up: launched a local
  `browser_bluetooth` server with motion capped at 20-35%, opened it in the
  user's running Edge profile, and selected `OHD_hw0_29b3243120f4` in the real
  chooser. The bridge reported `connected=true`, `ready=true`, protocol
  `hsp_ble`, and `motion.available=true`. A non-moving Stop command ACKed via
  the browser bridge in 102 ms with no pending or inflight commands afterward.
  The first capped `23%` app-path start found a transport bug: motion engine
  stream ID `motion-000001` was rejected by the Browser Bluetooth BLE path,
  which required a numeric stream ID. That is fixed by mapping semantic stream
  IDs to numeric BLE stream IDs while retaining semantic diagnostics. Further
  retests found two UI/bridge recovery bugs, also fixed: command long-poll now
  survives backend restarts, and Bluetooth command consumers now use per-tab IDs
  so stale tabs cannot consume commands for the connected tab. The remaining
  blocker was live link stability: after reconnect, `hsp/state` timed out
  and/or the GATT server disconnected before the capped start sequence could
  complete. That failure led to treating the Browser Bluetooth connection check
  as bridge readiness instead of a state probe, and treating `hsp/play` as a
  write-ack command.
- 2026-07-02 Browser Bluetooth patched Edge validation: rebuilt the embedded
  app, reloaded the user's running Edge profile, reconnected the paired
  `OHD_hw0_29b3243120f4` device, and verified that the visible Check connection
  control reported `Connected: HSP ready / Unknown / 0 ms` with `/api/traces`
  still empty. A visible Start motion at 28% produced `stroke_window`,
  `hsp_add`, and `hsp_play` traces with `browser_ack`; `/api/motion/state`
  reported `running=true`, source `manual_ui`, pattern `stroke`, speed 28, and
  `last_result.kind=hsp_play`. The chat form then sent `stop`, received the
  deterministic `Stopping motion.` reply, returned the UI to `Idle`, and traced
  Stop as `browser_ack`. A repeat visible Start/Stop captured the three-sample
  active RSS range above. Logs were written under `.tmp-phase9b-manual/` for
  the local validation session; they are not committed because they are run
  artifacts.

## Phase 14B Intiface Rendered UI Evidence

- The production embedded build rendered Settings > Device with `intiface`
  selected at 1280×720 and 390×844. Both viewports had equal body/client and
  workspace/client widths, no horizontal overflow, and all server, connection,
  status, and Save controls remained reachable above the fixed Stop bar.
- The first desktop pass exposed a `devices: null` startup crash before any
  Intiface session existed. The backend now emits a non-nil empty device list
  and the React panel also tolerates older null snapshots; a regression test
  covers the API shape.
- Unsaved owner/address edits visibly disable Connect. After Save, Connect is
  enabled; with no listener on port 12345 the app remains disconnected and
  reports an actionable availability error without enabling motion.

## Phase 14B Intiface Hardware Evidence

- On 2026-07-12, Intiface Central at `127.0.0.1:12345` exposed
  `The Handy (FW4+)` as one 100-step position actuator. An isolated Phase 14B
  binary selected it without using a Handy connection key.
- Settings capped the run to 10–20% speed. The shared stroke pattern ran at
  20% in a 20–80% window for two seconds, paused with a successful
  `StopDeviceCmd`, resumed with phase preserved, then applied a 30–70% reverse
  refresh while running before a successful final Stop.
- The historical exported `motion_trace.v2` envelope had 19 rows. All transport results
  were successful, command kinds were neutral `points_add`/`points_play`, no
  starvation occurred, final playback was idle, and queue depth was zero.
  Local queue-admission latency rounded to 0 ms at the current millisecond
  resolution; this did not measure paced wire writes or acknowledgements.
- A rebuilt final binary then ran the pattern at 20% for one second. Active Stop
  `intiface-000005` and repeated idle Stop `intiface-000006` were distinct,
  successful commands. Disconnect recorded another successful close-time Stop.
- The same Handy then ran the matched workflow over Cloud REST: 20% cap,
  20–80% initial window, Pause/Resume, live 30–70% reverse refresh, active Stop,
  and repeated-idle Stop. The 23-row trace contained 19 successful transport
  results and no starvation. Pause, active Stop, and idle Stop latency measured
  317, 311, and 310 ms; a non-moving HSP check and preflight Stop succeeded at
  676 and 105 ms.
- The test process was stopped and runtime trace/log files stayed under `%TEMP%`;
  no generated evidence or credential entered the repository. No non-Handy
  linear device was available. Subjective matched feel remains open.

Follow-up implementation evidence from 2026-07-13:

- The host pacer no longer serializes its 125 ms deadlines on each Buttplug
  response. Fake-server tests hold the first movement ACK while proving the next
  movement is written on its independent absolute deadline.
- `motion_trace.v3` adds bounded paced-wire records: scheduled stream time,
  actual UTC write completion, effective duration, lateness, ACK RTT/status,
  device/actuator, startup-anchor marker, and explicit truncation/total counts.
- Missing/rejected ACKs and unsafe live lateness stop and report
  deterministically. Fully expired segments are counted and skipped when a
  later segment is still safely live; they are never replayed as a burst. This
  is automated evidence only; the revised pacer still needs the matched Handy
  run listed in `docs/intiface.md`.

## Phase 14C Floating Connection Manager Evidence

- The embedded production build was rendered at 1280×800 and 390×844. The
  trigger sits at the far right of the 48px top bar and the 360×646px panel
  opens at y=56 with no document, panel, or internal overflow; all four
  immediate limits remain visible.
- At 390×844 the complete panel ends at y=702 while the always-mounted Stop bar
  begins at y=748, preserving a 46px safety gap and clear bottom navigation.
- The artwork uses one 444,236-byte transparent hand isolation generated from
  the reviewed reference. It renders directly at a fixed square source ratio,
  with no SVG mask, filter, or clip. The scaled frame contains the hand, exactly
  three signal paths in the lower half, and the reference's tall capsule,
  shorter domed body, LED, and square marker. Disconnected hides both signal
  and X while keeping the square red; connected makes the square green; only a
  failed connection attempt shows the two-stroke red X, which shakes once for
  420 ms. Reduced-motion leaves the X static.
- React tests cover route persistence, provider-scoped Cloud/Bluetooth/Intiface
  controls, the scoped redacted connection-key save, active API v3 ID source,
  immediate semantic limit updates, focus restoration, three signal paths, and
  connected/disconnected/error artwork states. The one shared motion visualizer
  now renders a Handy chassis, physical rail, configured stroke envelope, and
  backend-positioned carriage in both top-bar and detailed forms; the detailed
  390px rendering remained inside its 314.4px container with all telemetry
  visible. Reduced-motion disables both position transitions and connection
  animations in CSS.

## Phase 14 Rendered UI Evidence

- A temporary isolated-data server exercised the real embedded React build with
  fake transport at 1280 px and 390×844. Browse enablement/weights, Program
  import/player layout, freehand Author drawing/edit/save, backend preview, and
  Training rate/undo/auto-disable interactions were all operated in the DOM.
- Freehand drawing produced 13 source points, 14 saved knots including closure,
  and 246 backend preview samples. The rendered curve was nonblank and the saved
  pattern appeared in Browse/Training.
- Training changed a weight by +0.15 and exact undo restored 1.00 with the ledger
  visibly marked undone. Auto-disable was switched on and back off.
- The first 390 px pass found that `.library-shell` could flex-shrink inside the
  route and clip the Training preference column. Making the route panel content-
  sized fixed it; all tabs then had no horizontal overflow, their final controls
  were reachable above the fixed footer, and the browser console was clean.
- This pass proves UI behavior and backend-sampler agreement over fake transport.
  It does not replace the capped real-device feel check for the generated
  routine floor or imported content.
- 2026-07-11 hardware follow-up: the final embedded build was opened in the
  user's Edge window with an isolated schema-v8 data directory, Browser
  Bluetooth selected, and `speed_max_percent` capped at 35. Edge's chooser
  scanned for five seconds but reported no compatible device advertisement, so
  it was cancelled and **no motion command was sent**. The same build's Browse
  view rendered cleanly at 1027×702; accessibility exposed a named tab list,
  four selectable tabs, a Browse tab panel, labeled toggles, and backend-sampled
  curve graphics. Real-device Phase 14 feel evidence remains open until the
  device advertises again.

## Model Manager Rendered UI Evidence

- The embedded production build rendered Settings > Model at 1280×800 and
  390×844. App-owned runtime version/backend/build controls, provider-scoped
  fields, managed model actions, and both import disclosures remained reachable
  with no horizontal overflow or browser console warnings.
- Desktop and mobile DOM checks exposed labeled Provider/Model controls,
  controller-gated Load/Unload and runtime build/cancel actions, an accessible
  Import from Ollama button, path input, scan action, filter, compatibility
  rows, and stable model actions. Managed mode exposes no executable or model
  path fields. Pending settings now replace stale provider health with an honest
  save-to-check state.
- A real Windows Ollama library at the platform default path contained 16
  manifests. The bounded filesystem scanner marked all 16 compatible, while
  the live daemon `/api/tags` list independently reported 16 models. Selecting
  and saving one of those daemon models reported ready without starting a model
  copy or managed llama.cpp process.
- The pinned helper performed a clean Windows/amd64 CPU source build in 54.2
  seconds, installed 18,432,916 bytes of runner/DLL/license/manifest files, and
  reported commit `c749cb0`. A second helper run and an in-app build request
  reused the validated install without changing its original build timestamp.
- Fixture-backed backend/API tests cover the destructive side of the flow:
  manifest/config/license parsing, unsupported projector rejection, atomic
  SHA-256-verified copy, deduplication, selected-model deletion protection,
  standalone GGUF import, concurrency limits, and controller enforcement.

## LLM Latency Controls

- Source inspection found no output-token cap in the mainline provider request,
  implicit provider/model reasoning behavior, and redundant managed llama.cpp
  health/model-list probes before every warm initial and repair call.
- Requests now default to 256 maximum output tokens, expose reviewed
  128/256/512/1024 choices, and map explicit `auto`/`off` reasoning behavior to
  llama.cpp and Ollama native fields. A zero-temperature repair is now sent as
  zero rather than omitted.
- Managed llama.cpp still performs readiness/model checks during cold load and
  explicit status actions, but reuses successful readiness for warm calls.
- Go request-shape tests prove exact provider payloads; frontend tests prove the
  controls, tradeoff warnings, and persisted values.
- A 2026-07-13 regression probe reused the exact latest failed conversation and
  prompt against the loaded managed llama.cpp `b9966` CUDA runtime with a Gemma
  4 12B Q4 model. Automatic reasoning with `max_tokens=256` ended `length` after
  4.14 seconds with 897 reasoning characters and zero visible content; raising
  the cap to 512 repeated the failure after 6.33 seconds with 1,943 reasoning
  characters. `enable_thinking=false` at 256 produced valid 112-character JSON
  in 1.05 seconds. Keeping automatic reasoning but setting
  `thinking_budget_tokens=128` produced valid 112-character JSON in 2.35
  seconds. These are diagnostic single-request observations, not a general
  model-speed benchmark.
- The resulting policy defaults reasoning off, bounds the current pinned managed
  automatic path to half the selected total budget, recognizes provider length
  finishes, and makes repair retain context while requesting reasoning off. Broader
  malformed/repair-rate and quality A/B runs across fixed small models remain
  required before claiming a general speedup.
- A 2026-08-01 single-request Windows probe found that the managed server had
  inherited the installed Gemma 4 model's 262,144-token context and auto-created
  four slots. With the exact 24,680-byte MagicHandy system prompt, the request
  contained 6,842 prompt tokens and generated 47 tokens. Model defaults took
  19.512 seconds wall time: 18,230.558 ms prompt evaluation and 1,266.735 ms
  generation. Explicit `--ctx-size 32768 --parallel 1` took 2.204 seconds:
  1,650.000 ms prompt evaluation and 544.610 ms generation. This isolated probe
  changed both allocation controls together and used the same pinned b9966 CUDA
  runner and model, but did not run TTS, record process memory, repeat trials, or
  measure a representative corpus. It supports testing the bounded launch policy
  rather than attributing the delta to either flag or making a general model-speed
  claim.
- Managed mode now exposes backend-reviewed 16,384/32,768/65,536/131,072-token
  allocations while retaining 32,768 as the default measured above. The value is
  process configuration, participates in managed-provider cache identity, and is
  passed as `--ctx-size` on the next load. The larger allocations are deliberately
  labelled as RAM/VRAM tradeoffs; they have not been benchmarked and carry no
  performance claim. External llama.cpp and Ollama remain owner-configured.
- The rebuilt embedded browser payload is 1,535,394 raw / 756,144 level-9 gzip
  bytes, up 2,749 / 874 bytes from the preceding checked-in bundle. HTML/CSS/JS
  totals 1,091,158 / 318,747 gzip bytes. The English startup path is 726,450 /
  193,763 gzip bytes, up 1,246 / 284 bytes. The artwork is unchanged; the delta
  is the managed-only selector and warning across five localized catalogs.
- The alpha.3 setup containment pass adds 1,719 raw / 256 level-9 gzip bytes
  against its checked-in alpha.2 base. The complete embedded browser payload is
  1,676,301 / 797,485, all HTML/CSS/JS is 1,232,065 / 360,088, and the English
  startup path is 795,608 / 210,346 raw/gzip bytes. Artwork and localized chunks
  are unchanged. The delta is the bounded wizard layout and labeled model import
  regions; process memory was not remeasured for this UI-only change.
- The alpha.11 update-channel wording produces a complete embedded browser
  payload of 1,676,852 raw / 797,558 level-9 gzip bytes. HTML/CSS/JS totals
  1,232,616 / 360,161 and the English startup path is 796,097 / 210,419. Against
  alpha.10 this is +86 / -2 bytes overall and for HTML/CSS/JS, and +24 / -2 on
  the startup path. The artwork is unchanged. Local Go 1.26.4 on Windows/amd64
  produces a 23,660,032-byte plain candidate and a 17,031,168-byte release-style
  stripped candidate with `CGO_ENABLED=0`, `-trimpath`, `-ldflags "-s -w"`, and
  injected alpha.11/40-character commit metadata. Tag CI uses the `go.mod` 1.25
  toolchain and remains authoritative for the published artifact.

## Procedure

For Windows local measurements:

```powershell
$env:CGO_ENABLED = "0"
go version
$commit = (git rev-parse HEAD).Trim()
go build -trimpath -o $env:TEMP\magichandy-plain.exe ./cmd/magichandy
go build -trimpath `
  -ldflags "-s -w -X main.version=0.1.0-alpha.11 -X main.commit=$commit" `
  -o $env:TEMP\magichandy.exe ./cmd/magichandy
$proc = Start-Process -FilePath $env:TEMP\magichandy.exe -ArgumentList "-addr", "127.0.0.1:49718" -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 2
1..3 | ForEach-Object {
  Get-Process -Id $proc.Id | Select-Object Id, ProcessName, WorkingSet64
  Start-Sleep -Seconds 1
}
Stop-Process -Id $proc.Id
```


## 2026-09-06 — continuous chat intent grammar

Windows amd64, Go 1.26.4, `CGO_ENABLED=0`, `go build -trimpath -ldflags '-s -w'`.
The baseline source is alpha.40/main `2eaee13`; the candidate removes continuous
word guards and adds state-constrained action branches (ADR 0025). Both use
fresh isolated data and localhost HTTP. Worker/model and browser processes are
excluded from core figures.

| Measurement | Baseline | Candidate |
| --- | ---: | ---: |
| Release binary bytes | 19,076,096 | 19,076,608 |
| Cold process-to-health, single observation | 521 ms | 539 ms |
| Isolated server RSS after HTML retrieval, browser JS not opened | 32.98 MiB | 33.01 MiB |
| Isolated server private committed memory | 55.17 MiB | 55.14 MiB |
| Warm stopped simulator after 16-turn app evaluation, RSS | 66.00 MiB | 66.37 MiB |
| Same warm simulator, private committed memory | 56.64 MiB | 56.63 MiB |

The binary increased 512 bytes (0.003%). No Go dependency, browser asset, or
extra production model call was added. The existing review browser's polling
made its own RSS unsuitable for a cold comparison, so a second candidate
process with no opened browser was measured. The isolated-server result is
not a claim to meet the full UI idle budget. Warm stopped figures remain above the original <40 MB idle target, as in
the baseline. This measurement does not revise that target or claim a new
memory waiver.
Cold-start figures are observations, not a statistically significant speed
comparison. Commands, process identities and measurements are retained in
`.scratch/continuous-request-validation/*performance*.json` and build logs.

## 2026-09-06 — chat and mode state boundaries

Windows/amd64, Go 1.26.4, `CGO_ENABLED=0`, release flags `-trimpath -ldflags
'-s -w'`. Parent `a44281be` is the architecture/lifecycle audit build; candidate
adds the conversation application service and mode-state boundaries. Each
observation starts a separate process with fresh isolated data, simulator
transport, no browser, and no model/voice worker. Startup includes spawn and
the first successful `/healthz` response. Four `/api/state` requests, 500 ms
apart, precede three working-set samples, 400 ms apart. Only processes owned
by the measurement script are stopped.

| Measurement | Parent | Candidate |
| --- | ---: | ---: |
| Stripped binary bytes | 19,080,192 | 19,097,600 |
| Process-to-health ms, three launches | 554.1 / 544.5 / 519.6 | 545.2 / 520.2 / 524.2 |
| Working-set MiB, launch 1 (all three samples) | 25.16 | 65.59 |
| Working-set MiB, launch 2 (all three samples) | 24.45 | 32.94 |
| Working-set MiB, launch 3 (all three samples) | 25.08 | 33.42 |
| Private committed MiB, launches 2 / 3 | 54.04 / 55.22 | 55.18 / 54.91 |

The binary grows 17,408 bytes (0.091%), with no new dependency or browser
payload. An import-group cleanup after measurement produces the same final
binary size. Working-set variability prompted two additional interleaved pairs
and private-memory readings; the first pair did not record private memory.
The candidate's working set is higher in these observations, while paired
private commitments overlap. This limited fixture does not establish a retained
allocation regression or an efficiency gain, and it is not the full active
motion/transport/SSE/chat workload. The existing SQLite idle-memory waiver
remains. All six startup observations exceed 500 ms; the cold-start risk also
remains. Budgets are unchanged.

Local reproducible script and all samples:
`.scratch/chat-mode-boundaries/measure.ps1` and `perf-*.json`. The final review
process uses the same source at port 49935 and is excluded from these fixture
measurements. See [validation and limits](chat-mode-boundaries-2026-09-06.md).

## 2026-09-06 — datastore and observation efficiency

Windows/amd64, Go 1.26.4, `CGO_ENABLED=0`, `-trimpath -ldflags '-s -w'`.
Parent `56c49ec9` is PR #254; candidate includes cancellable admission/reads,
isolated motion subscriptions and compact inventory status. Two interleaved
parent/candidate pairs use fresh isolated data, the in-process simulator,
no browser, and no model or voice inference. Startup includes spawn and the
first `/healthz` result. Four `/api/state` polls 500 ms apart precede three
working-set samples 400 ms apart, as in the previous follow-up's fixture.

| Measurement | Parent | Candidate |
| --- | ---: | ---: |
| Stripped binary bytes | 19,097,600 | 19,107,328 |
| Main JS bytes / gzip level 9 | 751,511 / 207,331 | 751,811 / 207,414 |
| Lazy Labs JS bytes / gzip level 9 | 52,019 / 14,541 | 52,019 / 14,545 |
| Startup ms, two launches | 568.6 / 519.8 | 517.4 / 520.7 |
| Working-set MiB, launches 1 / 2 | 32.79 / 32.78 | 32.98 / 32.60 |
| Private committed MiB, launches 1 / 2 | 54.45 / 54.20 | 55.44 / 53.84 |

All three working-set samples within each launch were identical. The final
binary grows 9,728 bytes (0.051%), and browser JS grows 300 raw / 87 gzip bytes
in total. No dependency or duplicated asset is added. Main/Labs hash changes
replace their predecessors in the single canonical embed. Source byte lengths
and compressed sizes were measured with Node buffers, not JavaScript character
counts. Raw evidence is under `.scratch/data-observation/perf-final-*.json` and
`bundle-size.json`; earlier candidate samples are retained separately.
Stopped-server samples precede the final browser-title-only bundle cleanup,
which keeps the stripped binary size unchanged.

These stopped-server observations do not measure the full active workload or
close the existing SQLite RSS waiver. All startup samples exceed the 500 ms
target; no startup improvement is claimed from these few host observations.
Budgets are unchanged. The separate 128-model query benchmark and 500-row-view
React profile in [the review](data-observation-review-2026-09-06.md) establish
the specific reductions in filesystem/SQL work and render propagation.

## 2026-09-06 — video playback and live seeking

Windows/amd64, Go 1.26.4, `CGO_ENABLED=0`, `-trimpath -ldflags '-s -w'`.
Parent `e16ee9f9` is PR #255. Two interleaved pairs use the same fresh-data,
stopped-simulator fixture as above, without a browser or inference attached to
the measured process. Four state polls precede three working-set samples per
launch. Existing review processes remain running. These pairs were taken after
the test suites completed; an earlier pair during concurrent test activity is
retained separately and excluded from this comparison.

| Measurement | Parent | Candidate |
| --- | ---: | ---: |
| Stripped binary bytes | 19,107,328 | 19,123,200 |
| Main JS bytes / gzip level 9 | 751,811 / 207,414 | 752,331 / 207,653 |
| Lazy Labs JS bytes / gzip level 9 | 52,019 / 14,545 | 52,019 / 14,545 |
| Startup ms, two launches | 559.5 / 521.7 | 516.5 / 524.9 |
| Working-set MiB, launches 1 / 2 | 33.01 / 32.71 | 24.35 / 25.00 |
| Private committed MiB, launches 1 / 2 | 54.94 / 53.85 | 54.30 / 55.21 |

All three working-set samples within each tabulated launch were identical.
The binary grows 15,872 bytes (0.083%), and the browser adds 520 raw / 239 gzip
bytes. No dependency or duplicated asset is added. The lower observed working
sets do not establish a retained-memory improvement: private commitments still
overlap, and the excluded concurrent-test candidate fluctuated from 23.08 to
65.80 MiB. These are stopped-server samples, not the full active workload.
The SQLite memory waiver and 500 ms startup risk remain; budgets are unchanged.
The final frontend-only guard for unpaired playback retains the same binary
size; process observations precede that small guard and byte counts include it.

The [video review](video-playback-review-2026-09-06.md) records the specific
seek/filter improvements. Maximum-size dense smoothing fell from 9.99 seconds
to 14–15 ms, while ordinary start/middle/end seek processing allocates half as
many bytes. Those are bounded CPU/allocation benchmarks, not wire, decoder,
display-presentation or physical-device latency measurements. Raw process
measurements are `.scratch/video-seek-review/perf-{parent,candidate}{2,3}.json`;
byte-accurate browser measurements are in `bundle-size.json` in that directory.
