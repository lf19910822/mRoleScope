# Query-shape model comparison verification

## Scope and data boundary

The comparison runs only through the loopback-only test API while its existing
controlled DEBUG state is enabled. Each run selects one approved model through
the DEBUG request and exercises the real application-owned provider; it does
not read, print, or persist the runtime model key.

The acceptance extractor retains only the selected model, JSON transport
shape, provider HTTP status, token counts, query-shape route, correction
outcome, terminal status, elapsed time, and—when validation fails—the safe
error code and field name. It deliberately discards user wording, prompts,
provider response bodies, JD content, SQL, formal values, credentials, and
user-visible answer text.

## Fixed comparison set

| Scenario ID | Semantic class | Expected safe outcome |
| --- | --- | --- |
| `ordinary-single-dimension` | One trend dimension without a filter | `ordinary`; no correction; existing ordinary planner may run |
| `confirmed-filter-group-cross` | A confirmed filter dimension with a different grouping dimension | `ai_cross` or the established safe application fallback; no global ranking substitute |
| `correction-path` | A high-confidence cross request whose initial model decision does not apply | At most one correction; bounded correction outcome; application retains the confirmed scope |

Each scenario runs once with `qwen-plus` and once with `qwen3.7-flash` under
the same test API revision and Serving snapshot.

## Results

The controlled test API was deployed at revision `54bd9f75d13200c53d28c55676854d8107904402`.
Both model selections completed each fixed scenario and the test API was
healthy after DEBUG was disabled. The table records no raw question or model
text. Token counts are the query-shape turn only; a semicolon separates the
initial and the single permitted correction turn.

| Model | Scenario ID | Schema / tool profile | HTTP status | Input / output tokens | Route | Correction | Terminal | Elapsed |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `qwen-plus` | `ordinary-single-dimension` | JSON Object; no tools; no `max_tokens` | 200 | 436 / 65 | `ordinary` | `not_needed` | `success` | 13,018 ms |
| `qwen3.7-flash` | `ordinary-single-dimension` | strict JSON Schema; no tools; no `max_tokens` | 200 | 433 / 132 | `ordinary` | `not_needed` | `success` | 11,813 ms |
| `qwen-plus` | `confirmed-filter-group-cross` | JSON Object; no tools; no `max_tokens` | 200 | 437 / 136 | `ai_cross` | `not_needed` | `success` | 8,582 ms |
| `qwen3.7-flash` | `confirmed-filter-group-cross` | strict JSON Schema; no tools; no `max_tokens` | 200; 200 | 433 / 154; 475 / 154 | `application_fallback` | `invalid` (`invalid_enum`, `statistic`) | `success` | 7,591 ms |
| `qwen-plus` | `correction-path` | JSON Object; no tools; no `max_tokens` | 200; 200 | 436 / 136; 477 / 78 | `rechecked_ai_cross` | `accepted` | `success` | 10,758 ms |
| `qwen3.7-flash` | `correction-path` | strict JSON Schema; no tools; no `max_tokens` | 200; 200 | 432 / 155; 473 / 153 | `application_fallback` | `invalid` (`invalid_enum`, `statistic`) | `success` | 7,776 ms |

An additional one-run, field-only diagnostic reproduced Flash's cross-query
failure as `invalid_enum` on `statistic` for both initial and correction
turns. Therefore Qwen accepted the strict-schema transport, but the current
Flash response did not reliably satisfy the conditional cross-branch constant
required by the local contract. The local validator and confirmed-scope
application fallback kept all three user requests successful; Flash did not
reduce compatibility or recheck work for the cross cases in this sample.
