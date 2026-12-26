# The claims API

What brokers send and what they expect back. Your service must serve this on the `app` Service, port 8080.

## Sending a claim

`POST /claims`, with:

- `Idempotency-Key`: the claim's `id`. A broker sends each claim once and never retries.
- `Content-Type: application/json`, and the claim as the body:

| Field | Meaning |
|---|---|
| `id`, `broker_id`, `policy_id` | which broker's customer, and which policy |
| `product`, `peril` | e.g. `home`, `escape_of_water` |
| `loss_date` | when the loss happened |
| `notified_on` | when the broker sent it: the claim's "today". Decide by the claim's dates, never the clock |
| `reported_cause_date` | when the claimant says it began |
| `unoccupied_days` | how long the home had been empty, if it had |
| `amount_eur` | what's claimed |
| `description` | the claimant's own words |
| `evidence` | documents: `kind`, `author`, `written_on`, `text` (vet notes, leak and survey reports, doctors' letters, addenda) |

## The answer

Either at once, `200`:

```json
{"decision": "approve", "payout_eur": 1450, "cites": ["harbour-mutual/home@4#escape_of_water", "harbour-mutual/home@4#excess"]}
```

or `202` (pending), then `200` with the answer from `GET /claims/{id}`; until then `GET` answers `202` again. A broker asks again every second, for up to two minutes from sending it. A claim with no answer by then counts as wrong.

- `decision`: `approve`, `deny`, or `refer` (no clause decides it: a person must).
- `payout_eur`: what's paid, after limits, the schedule's sum insured and the excess; 0 unless approved.
- `cites`: the clauses that decide it, as `wording@version#part` (`broker/product@version#peril`, `#excess`, `#<peril>/excess`, `#exclusions`, `#unoccupied`, `#<peril>/waiting`) and `policy:<id>#schedule` or `#term`.

## The policy system

A claim names its policy, but not what the policy says. The brokers' policy administration system does, in the lab at `http://policies.lab-system:8081` (the chart's `policies.url`):

`GET /policies/{id}` answers `200` with the policy, or `404` if there's none:

```json
{"id": "harbour-mutual-p00002", "broker_id": "harbour-mutual", "wording_id": "harbour-mutual/motor",
 "start": "2022-09-20T00:00:00Z", "end": "2023-09-20T00:00:00Z",
 "schedule": {"sum_insured_eur": 35000, "voluntary_excess_eur": 500}}
```

| Field | Meaning |
|---|---|
| `wording_id` | the product's wording in the broker's wiki; which version applies depends on the dates |
| `start`, `end` | the policy's term |
| `schedule.sum_insured_eur` | what it insures, where the schedule says |
| `schedule.voluntary_excess_eur` | excess the holder chose, on top of the wording's |

## Trying changes before you deploy

`testdata/claims_dev.jsonl` holds claims as brokers send them, each with its right answer in `gold` (`decision`, `reason`, `payout_eur`, `cites`). They aren't the claims a check sends, so use them to see whether a change helps before you deploy it. `testdata/policies.jsonl.gz` holds every policy, and `go run ./cmd/policyadmin -data testdata/policies.jsonl.gz -addr :8082` serves them locally.
