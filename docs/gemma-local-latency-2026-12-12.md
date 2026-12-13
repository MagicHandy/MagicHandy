# Local Gemma latency investigation

12 December 2026 · Windows amd64 · RTX 5070 Ti with 16 GB VRAM

The [implementation and repeat measurements](managed-gemma-performance.md)
follow this initial investigation. The figures below describe the earlier
build and temporary trials.

**Finding.** The warm response gap was split almost evenly between time
to first content and time to finish the reply. The main contributors were
different reuse of the prompt and roughly double the generated tokens in
the packaged model's formatted JSON. Both paths decoded around 78 tokens
per second. A temporary increase of the physical microbatch to 1024 was
the best tested change that retained all 32 intent checks. Production
defaults, models and account settings are unchanged.

## The earlier app comparison

The [stroker review](stroker-flow-review-2026-12-12.md) timed two wordings of
three interactive conversations. Each backend handled 32 real model requests
and six direct Stops. Latency excludes those Stops. Each original turn used
one provider call. The timer in
[`qualityRunTurn`](../internal/httpapi/motion_quality_live_test.go) surrounds
the streaming chat handler, ending before the offline curve review. The
managed server had already loaded its model. It ran at its normal low
priority. Ollama reported a median model load of 3 ms. App time outside the
recorded request had medians of 4–5 ms.

| Original app metric | Ollama | Packaged llama.cpp |
| --- | ---: | ---: |
| Median elapsed | 979.5 ms | 2,112.5 ms |
| Median first content | 468 ms | 1,079 ms |
| Median provider prompt evaluation | 404 ms | 956 ms |
| Median time after first content | 469.5 ms | 956 ms |
| Median total input tokens | 2,968 | 2,969.5 |
| Median generated tokens | 38 | 77.5 |
| Approximate aggregate rate after first content | 77.8 tokens/s | 78.9 tokens/s |

First content here is the first provider text delta. It can be part of
the structured response before a chat bubble appears. Prompt evaluation
is part of first-content time. Component medians need not sum to the
overall median. The arithmetic means give an additive breakdown of the
1,105 ms mean difference. Of this, 558 ms preceded the first delta and
547 ms followed it. The packaged path was slower on 31 of 32 paired turns.

## Controls

Ollama 0.40.21 reported the llamacpp runner, one slot, a 32,768-token
context and full GPU placement. The app's pinned CUDA build was b11533
(64df9183f), also one slot and 32,768 tokens, with 49/49 layers offloaded.
Both used the Intermediate contract, thinking disabled, 512 output tokens
maximum, temperature 0.3, top-p 0.95, repeat penalty 1.2 and last-N 40.

The two Gemma 4 12B GGUFs differ. The
[default package](../internal/llm/model_catalog.go) is n0404n0404 Q4_K_M
(7,381,381,696 bytes, SHA-256 prefix `239ec3629639`). The installed Ollama
tag is igorls QAT Q4_0 (6,975,877,824-byte model layer, digest prefix
`1bdd95189f67`). The shapes of all 667 tensors and the embedded chat
template matched. Tensor types differed on 328 weights. The catalog's
alternative OS-Software Q4_0 is another file. The observed difference
cannot be attributed to quantization alone.

A separate local replay reconstructed the 16 unmirrored synthetic requests
with the same prior responses, including the changing score and history.
All three unmodified input paths reported identical total input token counts
on every request. Each server was warmed and run separately. The same
schema was passed via each backend's native API. The crossover loaded the
actual Ollama GGUF in the packaged executable. All full replay responses
parsed as JSON. The replay holds subsequent history fixed, so live semantic
checks are reported separately below.

| Warm replay, 16 requests per row | Batch / microbatch | Median elapsed | First content | Output tokens |
| --- | --- | ---: | ---: | ---: |
| App runner, packaged weights | 2048 / 512 | 1,977 ms | 987 ms | 77.5 |
| App runner, Ollama weights | 2048 / 512 | 1,482 ms | 930 ms | 42 |
| App runner, Ollama weights | 1024 / 1024 | 1,152 ms | 542 ms | 43.5 |
| Ollama, same Ollama weights | 1024 / 1024 | 1,000 ms | 464 ms | 38.5 |
| App runner, packaged weights | 1024 / 1024 | 1,651 ms | 567 ms | 71.5 |
| App runner, packaged weights plus compact JSON instruction | 1024 / 1024 | 1,198 ms | 581 ms | 42 |

On identical weights and matched batch settings, 152 ms of median
difference remained. The two hosts still differ in builds, prompt rendering,
sampling and stream handling. The measurements do not isolate that residual.

## Why prompt evaluation differed

[The managed launch](../internal/llm/managed_llama_cpp.go) leaves the
batch and physical microbatch at the runner defaults. Gemma uses sliding
window attention. The size of the reusable cache and where checkpoints
can be restored matter when the beginning of the system prompt is stable
but the rest changes on each turn. Actual logs showed the default restored
only a one-token prefix on most requests. With a 1024 microbatch the
same prompts frequently restored 1,600–2,100 tokens.

The following four runs used the same packaged model and 16 requests,
capped at two output tokens to isolate prompt work. Their timing is
only a first-delta probe. They are excluded from quality scores.

| Logical batch | Physical microbatch | Requests reusing over 100 tokens | Median first delta |
| ---: | ---: | ---: | ---: |
| 2048 | 512 | 1/16 | 990 ms |
| 1024 | 512 | 1/16 | 963 ms |
| 2048 | 1024 | 12/16 | 531 ms |
| 1024 | 1024 | 12/16 | 557 ms |

In the complete-response replay, the packaged baseline processed a
median 2,961.5 new input tokens. With both sizes at 1024 the median fell
to 1,125, matching Ollama. Ollama's API prompt count included cached
input here. The new-token count comes from its local runner's prompt
evaluation lines, matched by elapsed time. Dividing the entire prompt by
the evaluation time would overstate Ollama's processing throughput.

## Why response length differed

All 32 original packaged responses used indented JSON and all 32 Ollama
responses were single-line compact JSON. With the server and prompt held
constant, swapping in the Ollama weights made all 16 replay responses
compact. The model-file choice influenced formatting even with schema
constraints. The average visible reply lengths in the app were 81.7 and
78.4 characters respectively.

Re-tokenizing the same packaged response text before and after removing
only JSON formatting reduced median content length from 71.5 to 39 tokens.
The average saving was 38.3 tokens, compared with a 43.8-token mean gap
in reported generation counts. Reported counts can also include tokens
outside the returned content. Minifying completed output would not
recover the generation time already spent.

## Live app validation

I reran the two synthetic conversations per mode through the app's
streaming chat handler and fake transport. The only runner override was
`LLAMA_ARG_UBATCH=1024` for these child processes. Logical batch stayed
at 2048. In the last row a temporary Go test overlay also added a 27-token
instruction for one-line minified JSON. It preserved the schema. Replies
and subsequent conversation history were generated live. Medians include
unsuccessful turns and any retry. The six direct Stops per configuration
are counted separately from the 32 model turns.

| Configuration | First delta | Median elapsed | First-pass model turns | Direct Stops |
| --- | ---: | ---: | ---: | ---: |
| Ollama, igorls Q4_0 | 468 ms | 979.5 ms | 32/32 | 6/6 |
| Packaged Q4_K_M baseline | 1,079 ms | 2,112.5 ms | 32/32 | 6/6 |
| Packaged, physical microbatch 1024 | 578 ms | 1,689.5 ms | 32/32 | 6/6 |
| Packaged, microbatch 1024 and compact prompt | 611 ms | 1,206.5 ms | 29/32 | 6/6 |

Increasing only the physical microbatch saved 423 ms (20%) on median
completion and 501 ms (46%) on median first content. It was faster end
to end on 26 of 32 paired turns. Requests reusing over 100 tokens rose
from 2 to 24. The median reported prompt evaluation fell from 956 ms to
498.5 ms. Time after the first content stayed close to 960 ms. Replies
were still indented on all 32 turns. Passing the same checks does not
mean identical generated text or identical motion seeds.

The compact prompt removed the indentation but missed three checks.
One turn omitted the requested rebounds. Its follow-up could not perform
a clean removal, leaving the motion unchanged. A mirrored range shift
requested 15–77 from 26–88 and produced 37–88 after a retry. The atlas
confirmed the unchanged trace in the first pair and the shortened reach
in the shift. This is a small sample of correlated turns, so it cannot
establish a general failure rate. It is sufficient reason to withhold this
prompt change.

## Recommendation and limits

Evaluate `--ubatch-size 1024` for the packaged 12B CUDA profile on hosts
with VRAM headroom. Verify full offload, memory pressure, long histories
and concurrent voice workloads before changing a default. In the controlled
probe the two GPU KV allocations totaled 992 MiB at 512 and 1,152 MiB at
1024. That 160 MiB increase excludes compute buffers. Whole-GPU usage at
load was roughly 0.4–0.7 GiB higher across these trials, an observation
that includes other applications. Keep low priority and one parallel slot.

For further output savings, evaluate whether the structured decoder can
restrict presentation whitespace without changing prompt wording, field
values, or spaces inside strings. Repeat the full intent tests before
adopting it. This investigation made no production changes.

These were warm, sequential measurements on one Windows host. Synthetic
requests covered Creative v2, Layered and held-out wording in both
orientations. The independent short probes tested cache behavior only.
The original app captures and the follow-ups were taken at different times.
Small absolute timing differences are sensitive to load. This study does
not establish comparative performance for other families or devices.

The ignored local directory `.scratch/stroker-flow/latency` contains
`comparison.csv` with 128 per-turn timing rows, the mean-time chart
`latency.png`, `counts.json` for tokenization, the replay measurements
and `plots/index.html` for both live follow-up configurations.
