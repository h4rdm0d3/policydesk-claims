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
