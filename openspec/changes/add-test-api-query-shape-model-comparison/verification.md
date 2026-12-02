# Query-shape model comparison verification

## Scope and data boundary

The comparison runs only through the loopback-only test API while its existing
controlled DEBUG state is enabled. Each run selects one approved model through
the DEBUG request and exercises the real application-owned provider; it does
not read, print, or persist the runtime model key.

The acceptance extractor retains only the selected model, JSON transport
shape, provider HTTP status, token counts, query-shape route, correction
outcome, terminal status, and elapsed time. It deliberately discards user
wording, prompts, provider response bodies, JD content, SQL, formal values,
credentials, and user-visible answer text.

## Fixed comparison set

| Scenario ID | Semantic class | Expected safe outcome |
| --- | --- | --- |
| `ordinary-single-dimension` | One trend dimension without a filter | `ordinary`; no correction; existing ordinary planner may run |
| `confirmed-filter-group-cross` | A confirmed filter dimension with a different grouping dimension | `ai_cross` or the established safe application fallback; no global ranking substitute |
| `correction-path` | A high-confidence cross request whose initial model decision does not apply | At most one correction; bounded correction outcome; application retains the confirmed scope |

Each scenario runs once with `qwen-plus` and once with `qwen3.7-flash` under
the same test API revision and Serving snapshot.

## Results

Pending controlled deployment and live comparison. The final table records no
raw question or model text.

| Model | Scenario ID | Schema / tool profile | HTTP status | Input / output tokens | Route | Correction | Terminal | Elapsed |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
