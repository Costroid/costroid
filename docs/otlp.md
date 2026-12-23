# Send spans over OTLP

`costroid emit-otlp` sends a rows file to an OpenTelemetry Collector or a tracing backend as traces over OTLP/HTTP. Each model request becomes one span.

```sh
costroid emit-otlp --rows rows.jsonl
```

The rows file is the one `costroid run --out` or `costroid ingest-run --out` wrote. The command reads it and changes nothing in it. Rows written with `--focus-profile strict` send the spans their default rows send, because a span states `ListCost` ([Which profile to write](focus-profile.md#which-profile-to-write)).

## What a span holds

A span is named `chat <model>`, of kind client, and runs from the request's `ChargePeriodStart` to its `ChargePeriodEnd`, in whole seconds. The rows of one request, one per token class and one for its web searches, make one span.

| Attribute | Value |
| --------- | ----- |
| `gen_ai.operation.name` | `chat` |
| `gen_ai.provider.name` | The row's provider. A Google row reads `gcp.gen_ai`, because the row does not say which Google endpoint served it |
| `gen_ai.request.model` | The row's model |
| `gen_ai.usage.input_tokens` | Every input token: uncached, cache read and cache write |
| `gen_ai.usage.output_tokens` | Output tokens |
| `gen_ai.usage.cache_read.input_tokens`, `gen_ai.usage.cache_write.input_tokens`, `gen_ai.usage.reasoning.output_tokens` | Set when not zero. The cache write count sums every lifetime |
| `costroid.web_searches` | The web searches the provider ran for the request, set when not zero. Their cost is in `costroid.cost.amount`. In no release yet: this is on `main`, after 1.0.0-alpha.51. |
| `gen_ai.conversation.id`, `gen_ai.agent.name`, `gen_ai.agent.version` | The rows' session, agent and agent version |
| `vcs.repository.url.full`, `vcs.change.id`, `vcs.ref.head.revision`, `cicd.pipeline.run.id` | The repository, pull request, head commit and CI run the rows name |
| `focus.workload.id` | The workload the rows name in `costroid/workload`, else their agent. |
| `focus.task.id` | The pull request, as its repository, `#` and its number, such as `github.com/example/widgets#1423`. Left out when the rows do not name both. |
| `costroid.cost.amount`, `costroid.cost.currency`, `costroid.cost.basis` | The request's cost: the exact sum of its rows' `ListCost`, their currency and their cost basis |
| `costroid.enforcement_grade` | What held the run to its cap |
| `x_CostroidServiceTier`, `x_CostroidCatalogVersion` | The rows' service tier and the catalog release that priced them |
| `x_CostroidRowId` | The ids of the request's rows, to join a span back to them |

Token counts are integers. The GenAI names follow `open-telemetry/semantic-conventions-genai` at commit `e6658f14c9d9ea0760825f029cb82e7673f48fab`, `model/gen-ai/registry.yaml`, which had no release on 2026-11-08 ([repository](https://github.com/open-telemetry/semantic-conventions-genai), retrieved 2026-11-08). The `vcs.*` and `cicd.*` names follow [semantic conventions](https://github.com/open-telemetry/semantic-conventions) v1.45.0, a release candidate when read on 2026-11-08.

The two `focus.*` names follow [the FOCUS semantic conventions for OpenTelemetry](#the-focus-keys), version 0.3 of 2026-12-10.

Every span of one CI run shares a trace id, made from the repository and the run. Outside CI, each request is its own trace. A span's id is made from its first row's id, so sending the same file twice repeats the same ids.

The resource names `service.name` `costroid` and `service.version` the release. `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES` are not read, so a backend never files these spans as the agent's own.

## The FOCUS keys

The [FOCUS semantic conventions for OpenTelemetry](https://www.tokeneconomics.com/projects/focus-otel-semconv/) name the keys that join telemetry to a FOCUS bill and to the work it paid for. Costroid sends two of them, read on 2026-12-15 in version 0.3 of 2026-12-10, a draft. Both are marked "Define, pending SIG review" there, so a later version may rename them, and a release of Costroid that follows a rename says so.

`focus.task.id` is "the unit of work that cost is allocated to". For Costroid that is the pull request. A pull request number repeats across repositories, so the value names the repository too: `costroid/repo`, `#`, then `costroid/pr`. Neither tag can hold a `#`, so the value splits at its one `#` into both tags as the rows wrote them. A run with no pull request, such as a scheduled job, sends no task id. A run whose repository's name was not kept sends none either. The draft has a reader roll such spans up under the reserved value `UNLINKED`; Costroid never writes that value.

`focus.workload.id` "names a persistent business capability, such as a support bot or a coding agent". Unless someone names one, the workload is the agent, the same value as `gen_ai.agent.name`. A repository names its workload as `workload` in [`costroid.yml`](configuration.md), and a run names one with `--tag workload=NAME`, which takes the file's place. The rows carry it as `costroid/workload`. [`docs/tags.md`](tags.md#the-keys) gives the rule a value follows.

Costroid's own tags stay the record. The `focus.*` keys are made from them each time a span is sent, and no tag holds a task id.

Definitions quoted from "FOCUS Semantic Conventions for OpenTelemetry", Tokenomics Foundation, [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), https://www.tokeneconomics.com/projects/focus-otel-semconv/. The attribute registry is [FinOps-Open-Cost-and-Usage-Spec/focus-otel-semconv](https://github.com/FinOps-Open-Cost-and-Usage-Spec/focus-otel-semconv), under the Community Specification License 1.0.

### Where Costroid departs from the draft

- **The cost travels on the span.** The draft leaves costs off telemetry, because a request's cost is often unknown while it runs, and has a reader take the cost from the bill after the join. `emit-otlp` sends after the run, from rows already priced at the catalog release they name, so the figure is known. It is Costroid's figure at list price with its basis, as the next section says, never the bill. A reader that joins these spans to a FOCUS bill takes the cost from the bill, or from the rows.
- **The task is the pull request.** The draft's own coding-agent example makes a ticket the task and the merged pull request its outcome. Costroid has no ticket unless the run names one in `costroid/work_item`, and it has the pull request on every run in CI.
- **No `focus.outcome.id`.** Whether a pull request merged, and stayed merged, is not known when its spans are sent.
- **The workload is the agent by default.** The draft's example workload is the capability, such as `coding_agent`. Name the capability in `costroid.yml` to send it instead.
- **No baggage.** The draft has the service where a request starts put both keys in baggage. Costroid's spans are written after the run, so nothing propagates. `costroid run` does put the pull request into the agent's `OTEL_RESOURCE_ATTRIBUTES`, as `vcs.change.id` and `vcs.repository.url.full` among the [join attributes](adapters.md#join-attributes), so the pull request reaches the agent's metrics as well as its spans. Only `focus.task.id` stays out of them: a resource attribute lands on the agent's metrics too, and the draft keeps task ids off metrics.
- **No billing keys.** `focus.service_provider.name`, `focus.billing_account.id`, `focus.service.name` and `focus.sub_account.id` are not sent. The rows carry the same facts in their FOCUS columns, and the draft has not settled `focus.sub_account.id`.
- **Pinned to a draft.** The keys follow version 0.3 of 2026-12-10, as the GenAI names follow one commit of their registry.

## The cost is a string

The amount, its currency and its basis travel as three strings. No cost goes out as a number, so no backend rounds it to a float, and no amount is added to one in another currency. `gen_ai.usage.cost` is not sent. Read `costroid.cost.basis` beside every amount: `measured` is an API key's usage, and `list_equivalent` is a subscription run priced at list, which nobody billed.

## Where the spans go

`emit-otlp` reads the variables an OpenTelemetry SDK's OTLP exporter reads ([OTLP exporter specification](https://opentelemetry.io/docs/specs/otel/protocol/exporter/), retrieved 2026-11-08). Each has an `OTEL_EXPORTER_OTLP_TRACES_` form, which takes precedence.

| Variable | Meaning |
| -------- | ------- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | A base URL. `v1/traces` is appended to it. Without it, spans go to `http://localhost:4318/v1/traces` |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | The full URL, used as it is |
| `OTEL_EXPORTER_OTLP_HEADERS` | `key=value` pairs separated by commas, such as an API key's header |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf`, the default, or `http/json`. `grpc` is refused |
| `OTEL_EXPORTER_OTLP_TIMEOUT` | In milliseconds, 10000 by default |
| `OTEL_EXPORTER_OTLP_COMPRESSION` | `gzip` or `none` |
| `OTEL_EXPORTER_OTLP_CERTIFICATE`, `OTEL_EXPORTER_OTLP_CLIENT_CERTIFICATE`, `OTEL_EXPORTER_OTLP_CLIENT_KEY` | PEM files for the server's certificate and a client certificate |

A protocol, timeout or compression the specification does not define draws a warning and reads as unset. At most 512 spans go in one request. An answer of 429, 502, 503 or 504 is tried again, three tries in all. The wait starts near 1 second and doubles, or is the answer's `Retry-After`, and a wait past 30 seconds ends the tries ([OTLP 1.11.1](https://opentelemetry.io/docs/specs/otlp/), retrieved 2026-11-08). A redirect is never followed, so a header never reaches another host. A printed endpoint shows its scheme, host and path only.

## Count each request once

An agent that sends its own telemetry to the same backend states the same tokens there. Filter on `service.name` before adding token counts up.

`costroid serve` reads these spans at `/otlp/v1/traces`: their token counts, `costroid.web_searches`, `costroid.cost.basis`, `costroid.enforcement_grade` and the two [FOCUS keys](#the-focus-keys). It reprices every request from its own catalog and never reads the amount. A span carries no provider request id, so a request whose rows the same ledger already took counts twice. Send a run to a ledger one way, its rows or its spans. [`docs/serve.md`](serve.md) says how `serve` reads OTLP.

`serve` reads a span from a sender it has no dialect for as the GenAI convention asks: the cache reads and writes "SHOULD be included in `gen_ai.usage.input_tokens`" ([attribute registry](https://opentelemetry.io/docs/specs/semconv/registry/attributes/gen-ai/), semantic conventions v1.41.0, retrieved 2026-11-12). A span whose cache counts pass its input can only come from a sender that leaves them out, as Anthropic's API reports input. `serve` reads that input as uncached and keeps the cache counts, and each of the request's rows says so. Such a sender whose input is above its cache counts cannot be told apart from one that follows the convention, and its figure reads low.

## Exit codes

| Code | Meaning |
| ---- | ------- |
| 0 | The endpoint took every span, or the rows file holds no rows |
| 1 | The endpoint refused spans, and the line says how many |
| 2 | The command line is wrong |
| 125 | Costroid could not read the rows or the variables, or reach the endpoint |

[`docs/troubleshooting.md`](troubleshooting.md#sending-spans-over-otlp) explains every line `emit-otlp` prints.
