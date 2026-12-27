# claims

PolicyDesk's claims service: brokers send claims, and it decides each one from the brokers' policy wikis, with a language model and a vector search. One binary, three roles:

| Role | Does |
|---|---|
| `api` | `POST /claims` (with an `Idempotency-Key`: the claim's id) answers `202`; `GET /claims/{id}` answers `202` until it's decided, then `200` with the decision, payout and cites |
| `ingest` | reads the wiki at start, cuts it into chunks, embeds them through the model gateway and stores them in Postgres (pgvector) |
| `decide` | takes pending claims one at a time, finds the nearest chunks, asks the model, stores its answer |

The API's contract is [`docs/api.md`](docs/api.md).

## Layout

```
cmd/claims/              main: reads the config, wires the parts, runs a role
cmd/fakegateway/         a stand-in for the model gateway, for running without a GPU
cmd/policyadmin/         the brokers' policy administration system, as the lab runs it
cmd/wikifeed/            the brokers' wiki change feed, as the lab will run it (coming)
internal/claims/         claims as brokers send them, their answers, taking them in
internal/decide/         deciding a claim: retrieve passages, ask the model, read its answer
internal/ingest/         cutting and embedding the wiki
internal/search/         retrieval: embed the query, search the index
internal/gateway/        the model gateway's API (OpenAI-compatible)
internal/policies/       the policy administration system's API
internal/wiki/           the wiki on disk (folders, or ConfigMaps with "__" for "/")
internal/store/postgres  claims, the queue and the chunks, in SQL
internal/httpapi/        HTTP
internal/config/         settings from the environment
migrations/              the schema
chart/                   the Helm chart: the three roles and the app Service
docs/api.md              what brokers send, the answer they expect, and the policy system's API
testdata/claims_dev.jsonl claims with their right answers, for trying changes before you deploy
```

The rules live in `claims`, `decide` and `ingest`, behind interfaces; Postgres, the gateway and HTTP are adapters. Tests run on fakes: `go test ./...`. The store's tests need a Postgres with pgvector: `go test -tags integration ./internal/store/postgres` (the file says how).

## Running it locally

A Postgres with pgvector (`create extension vector` in its database), then:

```sh
go run ./cmd/fakegateway -addr :8081 &
go run ./cmd/policyadmin -addr :8082 -data testdata/policies.jsonl.gz &
export PGHOST=... PGDATABASE=... GATEWAY_URL=http://localhost:8081/v1 GATEWAY_KEY=dev \
  CHAT_MODEL=chat EMBED_MODEL=embed GATEWAY_TIMEOUT=30s WIKI_DIR=path/to/wiki \
  POLICIES_URL=http://localhost:8082 POLICIES_TIMEOUT=5s \
  CHUNK_SIZE=800 EMBED_BATCH=64 TOP_K=4 IDLE=500ms SHUTDOWN_TIMEOUT=5s
LISTEN_ADDR=:8090 go run ./cmd/claims ingest &
LISTEN_ADDR=:8080 go run ./cmd/claims api &
LISTEN_ADDR=:8091 go run ./cmd/claims decide &
```
