# Autopilot optimization run

13 December 2026 · Windows amd64 · simulated devices only

## Decisions

- Preserve explicitly restated Creative v2 sweep, inertia and rebounds across an autonomous edit. Recall preserves the selected score. Previously, comparing values alone could fade an explicitly repeated accent. Omitted accents can still relax. Exact holds and changes to the realization seed retain their existing behavior.
- For local running Autopilot, an explicit positive rebound group that produces exactly the same seeded travel as zero rebounds is eligible for a single corrected proposal. Reuse the shared gesture field to detect the no-op. Do not widen the score, raise the speed or silently drop an accent. A partly realized group can still lose its shortest returns at the ten-point floor.
- Correct local Layered conflicts where an axis is both updated and removed. Width correction now explains that named geometry supplies its own layers. Retain the single shared retry allowance, previous plan on failure, and the restrictions on speech, cancellation, startup, unavailable and paused outputs.
- Project accent order at four nominal tick offsets on the coarsest selected motor. An applied envelope can have many distinct levels while several beat peaks tie. Report that risk to the independent vibration planner, including Terra. Keep the authored count, floor and peak authoritative. This preview never dispatches commands.
- Retire pending zero writes after a confirmed Intiface emergency stop. An unconfirmed Stop still follows the existing failure path. Confirmation from an older binding cannot silence a resumed run.
- Keep the pace prompts, preference grid and low-memory cache experiments in the opt-in evaluation. No inference-driven release, user-setting change or promotion occurs during a trial.

## Installed session review

The local, read-only review covered three recent conversation windows,
115 visible messages in total. It used the assistant action metadata and
the motion fields in one retained pre-interruption context. No transcript,
stored prompt, persona, account information or captured user score was
included in a provider test. Dates here are local to the review host.

| Window | What was recorded | Interpretation |
| --- | --- | --- |
| Dec 7 evening | Terra returned 11 interactive updates at a median 4,177 ms. Two successive faster requests drew inconsistent explanations about the limit. They were followed by feedback about straighter travel and the effect of shape on speed. | Track the live setting, fitted mean and intentional contrast separately. A reply about the cap does not prove the cap changed. |
| Dec 13 early morning | Three interactive vibration requests, one Terra and two Sol, were recorded with the main action set to none. | An independent envelope can travel beside that action. The old fields cannot prove either successful delivery or a missing edit. |
| Dec 13 later session | Sol returned 27 interactive replies outside the connection incident, median 3,279 ms. The two smoothness-only requests received assurances without a new main motion command. There were repeated requests to increase pace and a later instruction to retain tip reach. | A smooth existing score may warrant a hold. Without the score or dispatch trace, do not treat an assurance as evidence of improvement. Check every upper turn, not only the highest point. |

The reported retry sequence and adjacent interrupted turn are categorized
as a Handy connection incident. They are excluded from model scoring and
latency. The 41 interactive replies outside that interval had no recorded
repair or semantic fallback. The 25 visible Autopilot lines are speech,
not a complete record of autonomous motion decisions.

One pre-interruption snapshot did retain a fitted estimate of 34.96% at
a setting of 55%. A 70% return rate and a substantial pace wave were both
active. This is evidence about the preceding compiled score, independent
of the later connection fault. It cannot establish actual movement or
explain every request for more speed. A separate synthetic fixture tests
compound slowdowns, fixed settings, deliberate direction timing, every-tip
versus within-band reach, a counted phrase, a hold and an isolated slowdown.

Interactive history now distinguishes independent vibration envelopes and
level edits, tempo, air steps and the proposed speed setting in
`proposed_outputs`. An empty object records no such proposal. Older entries
without this block are unknown. The snapshot precedes dispatch and never
indicates that a device acknowledged the proposal.

### Session-inspired interactive comparison

The opt-in continuity suite uses the production interactive Layered service
while Autopilot is active. Every turn starts from synthetic state with an
allowed 5–95% band, a centered 42-point width, asymmetrical sweep and
pace wave. The score's upper turns are initially at 71%. The calibration
and speed limits are test settings. These cases are distinct from the
autonomous release tests below.

An initial reference to an upper endpoint was ambiguous. Both arms
went to the top of the allowed band. Explicitly naming the device tip
brought every upper turn to 100%. A separate instruction to use the top
of the current range exposed another interpretation. Both arms copied
the previously realized 29–71% travel into the allowed band. The next
experiment explained the distinction between compiled travel and the
band, and added two numeric controls before testing again.

| Terra trial | Strict successes | Median / p95 | Top of current range | Device tip |
| --- | ---: | ---: | ---: | ---: |
| Current hosted prompt | 12/13 | 3,560 / 6,117 ms | 71% | 100% |
| Band and pace guidance | 13/13 | 3,695 / 5,050 ms | 95% | 100% |

Both arms respected the explicitly numbered 95% boundary, maintained
the band when only speed changed, and preserved the counted phrase and
hold requirements. With an explicit request for a higher mean but no
increase in the 48% setting, the fitted mean rose from 29.32% to 42.41%
in the control and 46.88% in the candidate. This is a requested change
to rhythm. It is not permission to compensate for a limit automatically.
In the separate capped case both reached 54.85% mean from 33.67% at the
same 55% setting. The added cue cost 122 prompt tokens per case. A single
pair is insufficient to promote it. Retest with paraphrases, holds and
other ranges before changing the default.

## Provider comparison

The matrix used 11 synthetic six-turn histories, four free choices, exact hold and explicit release. The local trials shared a 32K context, 512 output budget, 30% initial speed, 10–55% limits, seed 399, balanced style, extra planning and change level 8. Each interval is 17 seconds with a 10–36 second planning window. This is the historical service-level experiment. The real-time sessions below use the scheduler. The Gemma paths use different quantizations. The hosted profile uses its own Advanced schema, saved account capabilities, low reasoning where supported, independent vibration and automatic timing.

| Trial | Decisions passed | First pass | Holds / releases | Free changes | Median / p95 successful decision |
| --- | ---: | ---: | ---: | ---: | ---: |
| Managed Gemma 4 12B Q4_K_M, b11533, 512 microbatch | 66/66 | 63 | 11 / 11 | 33/44 | 2,368 / 3,382 ms |
| Ollama Gemma 4 12B Q4_0 | 66/66 | 65 | 11 / 11 | 41/44 | 1,889 / 2,483 ms |
| Managed 512, cache experiment, first run | 65/66 | 63 | 11 / 10 | 34/44 | 1,969 / 3,126 ms |
| Managed 512, same flags after layer fix | 66/66 | 63 | 11 / 11 | 40/44 | 2,000 / 3,271 ms |
| ChatGPT / GPT-6.1 Terra | 65/66 | 65 | 11 / 11 | 42/43 accepted | 2,934 / 6,927 ms |

The managed path used the installed catalog digest beginning `239ec3629639` and its embedded template. About 8.2 GiB was free at the first GPU check, below the 9,680 MiB threshold. The observed 512 fallback used no speculative decoding. The cache experiment set `LLAMA_ARG_CACHE_RAM=0` and `LLAMA_ARG_CTX_CHECKPOINTS=0` in the test process. The 1,500 / 2,500 ms latency target and parity with Ollama were not demonstrated. This is a screening run, with compiler and other test work on the same host and variable provider load. No claim of identical weights, independent causal attribution, small-card performance or a new default follows.

The corrective fixture injected one malformed first output per mode and context. Managed passed 10/10 twice. Ollama initially passed 9/10 twice. A replacement removed or rebuilt a layer required by named geometry. With the revised guidance it passed 10/10 twice. A separate cache trial failed on linked Layered release with a layer edit and removal. The new same-axis replay passed 5/5 and the next cache matrix passed all 66. Provider text, private planning notes, account material and connection details are excluded from the captures. The first draft of the fixture accidentally left local mix at 40%, making its rebound instruction legal. Those false failures are excluded. The corrected setup uses zero mix and requires a two-rebound replacement with mixed travel and speed 30.

## Fitted pace and request following

The three frozen scores reproduce the prior fitted averages to 0.01 points on Handy Original calibration. These are output contexts, not physical calibrations of the Autoblow device. The variants below change one factor at a time. Limits, speed and seed stay fixed.

| Score | Setting | Original | Even sweep | Moderate contrast | Wider local reach | Remove rebounds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Handy | 48 | 25.76 | 39.90 | 37.23 | 26.05 | 25.76 |
| Autoblow | 45 | 15.64 | 22.44 | 22.79 | 26.71 | — |
| Linked | 50 | 25.90 | 28.78 | 28.57 | 26.35 | 25.90 |

The Handy and linked examples used 25 points of width, 40% retained per rebound and positive variation. Even the first decay fell below ten points. Removing the rebound count produced an identical curve. Contrast dominated the Handy gap, while short reach accounted for much of the Autoblow gap. A free change of rhythm alone never promises a fixed average.

A separate test compares four requests and a paraphrase of each across Handy, Autoblow and linked. A changed seed or speed alone earns no rhythm credit. Score the setting, entire fitted loop, wire preview and first 17 seconds separately. The last estimate samples the real plan at 1 ms from phase zero for a new score, or the appropriate carried phase for a hold. It is a simulated interval, excluding physical lag and queued transfers. The three-point pace gate applies to the fitted and initial interval differences from the preceding held stretch. There must be no compensating speed increase. Generate a valid variation-only reference before reading the provider answer. Unresolved references stay in the denominator and block promotion.

| Trial | Free rhythm | Fixed number | Same mean | Explicit sweep | Distinct successful free choices |
| --- | ---: | ---: | ---: | ---: | ---: |
| Local control, original seeds | 1/6 | 2/6 | 2/6 | 6/6 | 1 |
| Local with four prior stretches | 2/6 | 1/6 | 1/6 | 6/6 | 2 |
| Local control, new seeds | 1/6 | 4/6 | 0/6 | 6/6 | 1 |
| Local axis guidance, new seeds | 4/6 | 6/6 | 1/6 | 6/6 | 4 |
| Terra control | 5/6 | 6/6 | 2/6 | 5/6 | 5 |
| Terra single fit example | 6/6 | 5/6 | 6/6 | 4/6 | 3 |
| Terra conditional fit example | 6/6 | 6/6 | 6/6 | 4/6 | 6 |

The new-seed local comparison had only four demonstrated same-pace references out of six. Adding four stretches did not justify its cost. The control can preserve the number while merely refreshing the seed. The additional guidance improves delivered rhythm on some requests, but the linked pace misses prevent automatic promotion.

### Terra

The first example reduced median interval error on the six constant-pace requests from 3.46 to 1.93 points, but dominated unrelated free choices. Restricting it in the prompt to explicit requests for the same felt pace restored six distinct free choices and brought median interval error to 1.48 points and fitted-loop error to 1.66. The conditional run met 22/24 strict criteria. One linked direction request retained the already tip-faster score instead of changing after release. The other reached the 45-second test deadline. The provider sent HTTP headers and stream activity at 759 ms but never delivered a confirmed completion. Since the Responses adapter buffers output until terminal success, first delivered text cannot identify the first generated token. No partial result entered the decision path.

The 66-turn Terra run returned all 65 admitted horizons, with one timeout on the first linked Layered choice. In the paired 48-turn release comparison there were three deadline failures, also on linked requests. The subsequent conditional run was separate, so its faster successful median of 2,640 ms versus the control's 2,754 ms is descriptive. Preserve these failures. Do not level up the retry budget or attribute them to a particular network or decoder stage without evidence. Follow up with sparse linked commands and a direction that already matches. Keep the provider schema and authority checks intact.

A subsequent interleaved U/A comparison used offset 2309, chosen from
offline feasibility alone. U met 22/24 strict checks versus 19/24 control,
including 6/6 versus 3/6 for same pace. Median fitted error fell from
2.70 to 0.63 points and worst interval error from 7.95 to 2.46. Median
interval error rose from 1.85 to 2.31, so the no-worsening rule failed.
Each arm had a linked deadline. U also lost one successful free choice.
Retain the current prompt. A completed response before the deadline remains
necessary even when the first stream event arrives within a second.

### Change rate and variety

Terra completed all 30 decisions for two continuous modes, three change
levels and five preference combinations on the same starting score per
mode. It made 14 distinct choices per mode after removing the seed. Median
next-check times at levels 1, 4 and 8 were 28, 24 and 22 seconds in
Layered, and 30, 24 and 20 seconds in Creative v2. Each mode had six
low-variety and six high-variety instructions, crossing loose and tight
pace guidance. Median stroke-length coefficient of variation increased
from 0.272 to 0.376 in Layered but moved from 0.264 to 0.256 in Creative
v2. Similar shapes recurred in the Creative overview. These are single
decisions from a common starting point. A longer sequence is needed to
assess between-phrase variety. No new user preference is enabled.

## Motor output and Stop

Each run used an isolated simulated Intiface connection and a 40% maximum. Scalar events were copied out of the diagnostic ring every 50 ms and checked for consecutive command numbers. Activation and shutdown were separate from positive-level plateau measurements. The rate is a property of the trial, not a new pacer cadence.

| 60-second trial | Numbered writes | Peak | Longest unchanged positive interval | Stop |
| --- | ---: | ---: | ---: | --- |
| Managed Layered | 266 | 25% | 600 ms | zero, no late writes |
| Managed Creative v2 | 270 | 30% | 1,399 ms | zero, no late writes |
| After controller loss and explicit Resume | 220 | 25% | 2,300 ms | zero, no late writes |
| Terra independent vibration | 179 | 30% | 1,200 ms | zero, no late writes |

Earlier Layered and Creative runs emitted an extra scalar write after Stop. Reproduction with a scripted provider showed both motors at zero in that write. Concurrent engine Stop and StopAllDevices had invalidated the last quantized level. Recording both successful acknowledgements and retiring stale prepared output eliminated the extra tick. Direct transport tests also verify that an older acknowledgement cannot affect fresh playback. Failure, watchdog, suspension, and explicit Resume policies still apply. The final runs retained zero levels during the 300 ms observation after Stop. The hosted Stop canceled an in-flight generation. These checks cannot establish physical delivery.

The accelerated resolution study used actual shared vibration frames, smoothing and quantization. It ran 2,080 combinations, including 32 ten-minute synthetic repetitions. The 20-step profile merged ordered accents in 144/520 trials at Max 20% and 96/520 at Max 40%. The 100-step profile had no such failures. The advisory preview flagged all 240 ties in this fixture. No new commands are emitted to compensate for resolution. Four cases crossed two seconds at a single positive step during an authored eight-second swell at Max 20%. The longest was 3.1 seconds. The 2.3-second interval after Resume coincided with a slower, low-amplitude group. Neither approached the old 11.6-second collapse. The earlier local [vibration script study](vibration-phrase-review-2026-12-11.md) remains the aggregate comparison for short motifs. No private scripts went to any model.

## Engine and visual checks

The offline fixture reproduced 132 loops, 864 joins and 3,456 queued paths. There were zero failed wire paths, extra turns below two points or flagged shoulders. Peak speed ratio stayed at or below 1.00 within floating-point tolerance. Median / p95 analytic delay was 0 / 408 ms. The 1,361 ms maximum involved a slow wide-to-local transition. The high-jerk review showed short upper strokes flowing into longer strokes, with visibly coarser corners in the minimum-spacing Intiface output. The delayed joins retained destination order. Control and candidate overviews showed the repeated single-example choices, particularly on the two detached position profiles. The post-Resume scalar plot shows the longer positive shelf. These are commanded estimates.

Eight pairs of position curves and wire points from the second Terra run
were inspected without arm labels over the first 6.5 seconds. Some differed
in the return spacing while the last pair nearly overlapped. The first
pair looked varied even though one trial timed out and reused the old
score. The review key confirms why visual variation cannot replace the
admission and hold checks. The interactive charts show unchanged width
with faster timing, and wider travel for the counted groups.

Runtime reports, rejection categories, motor writes, tempo curves, atlas cards, overview sheets, and join plots are in the ignored `.scratch/autopilot-execution/` and `.scratch/autopilot/` directories on the review host. The review used simulated data. No hardware trial or clinical or physical comfort claim is implied.

## Reproduction and remaining gates

Run from the repository root with the Go and frontend toolchains and the Python dependencies used by [the atlas renderer](motion-visual-review.md). Every invocation creates a fresh ignored directory. Without a live profile the runner makes no provider request.

```powershell
python scripts/test_autopilot_plan.py
python scripts/evaluate-autopilot-plan.py --suite offline
python scripts/evaluate-autopilot-plan.py --suite matrix --profile gemma-12b
python scripts/evaluate-autopilot-plan.py --suite matrix --profile gemma-12b --prefix-only
python scripts/evaluate-autopilot-plan.py --suite matrix --profile ollama
python scripts/evaluate-autopilot-plan.py --suite release --profile chatgpt
python scripts/evaluate-autopilot-plan.py --suite preferences --profile chatgpt
python scripts/evaluate-autopilot-plan.py --suite continuity --profile chatgpt
python scripts/evaluate-autopilot-plan.py --suite motors --profile chatgpt
```

For managed inference set `MAGICHANDY_QUALITY_MODEL_DIR`, `MAGICHANDY_QUALITY_RUNNER` and `MAGICHANDY_QUALITY_BACKEND` to a test model store, pinned executable and backend. Use `MAGICHANDY_LIVE_MODEL` for the installed Ollama model. For Terra set only `MAGICHANDY_HOSTED_DATA_DIR` to the existing signed-in profile. The app's token source is used in place. Never copy the credential store. The hosted release suite explicitly requests three 24-case arms. Add `--confirm-terra` to the hosted release command for a separate counterbalanced U/A comparison, up to five 48-decision pairs. Each confirmation block searches up to ten seed offsets per device for the first feasible reference before querying either arm. Every skipped offset is recorded. An exhausted search stops the comparison. Fixed replays keep every unresolved case. Hosted matrix skips local malformed-draft injection. The optional long flag runs each live motor scenario for ten minutes. The optional linked motor scenario uses `MAGICHANDY_AUTOPILOT_LINKED=1`. Local tests honor generated or fixed order and seed settings as documented in the plan. The CLI also accepts `--summarize PATH` for a saved trial. The continuity suite makes 26 interactive test decisions and stores only the synthetic requests, scores, redacted metrics and plots. Its `continuity.png` compares time and reach on a shared vertical scale. For two-arm release captures, `scripts/render-autopilot-study.py` also exports a blinded comparison and a separate key.

A single screen cannot qualify a new default. Additional work includes independent paired confirmation on feasible seeds, identical-weight runner comparisons, alternative JSON grammars, extended live sessions, a wider transport-loss and multi-provider matrix, and resolving hosted stream stalls. Do not promote a prompt by counting an invalid draft, stalled response, unresolved reference, seed-only refresh or lost hold as a win. The default lint, vet, unit, race, pure-Go build and web checks passed. An additional opt-in lint pass with both evaluation tags reports existing findings in older evaluation fixtures. The new evaluation files have been checked separately.
