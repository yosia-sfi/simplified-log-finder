# Wave 2 — Step 0 Contract (backend ↔ frontend)

Status: **PROPOSED — awaiting agreement by Albert Rafer (Group C, backend) and Michael Christian (Group D, frontend).**
Source: `design.md` 1.0d (API Contract and Error Handling tables); `tasks.md` Wave 2 (C.2, D.1); `wave2-parallel-plan.md` Step 0.

## Purpose and goal

Backend and frontend build Wave 2 in parallel on two branches. This contract is the single meeting
point between them: the exact request/response shapes, error codes and test scenarios. Once agreed:

- Michael can build the UI and Pact consumer tests without waiting for the backend.
- Albert can build handlers that are guaranteed to match what the frontend expects.
- CI's `provider-verify` job fails the moment either side drifts from what is written here.

**What is general vs per-Project:** the *shapes* below (field names, error codes, endpoints) are
general — identical for every Project. The *contents* (which identifier types exist, which Loki
labels they map to, parameter values like Max_Range) are per-Project configuration managed through
the admin endpoints, not part of this contract.

The contract covers the HTTP boundary only. Internal backend logic (window maths, WIB conversion,
Loki query construction) and frontend internals are each group's own concern. Parsing and masking of
log content are Wave 3, not here.

---

## A. Endpoints (Wave 2 scope)

All under `/api/v1`. Responses are `application/json`. State-changing calls carry the session cookie
and `X-CSRF-Token` (unchanged from Wave 1). Error envelope (unchanged):

```json
{ "error": { "code": "window_too_large", "message": "human text", "details": { "max_hours": 24 } } }
```

### A1. Validate manual filters
`POST /api/v1/projects/{p}/filters/validate`
- Request: `{ "filter_set": <FilterSet> }`
- 200: `{ "filter_set": <FilterSet>, "warnings": [ { "field": "time", "message": "..." } ] }`
- Errors: `403 access_denied`; `422 invalid_filter` with `details: { field, expected }` (Req 6.5)
- No Loki call. Validation only.

### A2. Run a confirmed search
`POST /api/v1/projects/{p}/searches`
- Request: `{ "environment": "uat", "mode": "manual", "filter_set": <FilterSet>, "confirmed": true }`
- 200:
```json
{
  "search_id": "uuid",
  "window_wib": { "from": "2026-11-20T14:55:33+07:00", "to": "2026-11-20T15:05:33+07:00" },
  "sources":   [ { "name": "loki", "ok": true, "message": null } ],
  "lines":     [ <Line>, ... ],
  "more_available": false,
  "partial":        false,
  "nothing_found":  false
}
```
- Errors:
  - `403 access_denied` — no membership for the Environment
  - `409 confirmation_required` — vague time not yet confirmed (Req 9.3)
  - `422 window_required` — no Time_Window at all (Req 7.1)
  - `422 window_too_large` — window beyond Max_Range; `details: { max_hours }` (Req 7.4)
  - `422 missing_filters` — no identifier and no time; `details` offers the user's history (Req 13)
  - `429 source_busy` — more than the allowed concurrent searches (Req 23.5; Loki connector limit = 2)

### A3. Own search history
`GET /api/v1/projects/{p}/searches/history`
- 200: `[ { "search_id": "uuid", "filter_set_masked": <FilterSet>, "at": "RFC3339" } ]`
- Errors: `403 access_denied`

### A4. Identifier_Mapping (per-Project configuration)
`GET /api/v1/admin/projects/{p}/identifiers`
- 200: `[ { "id": "uuid", "type": "cif", "label": "CIF", "loki_label": "customer_id", "value_format": "^\\d{10}$" } ]`

`POST /api/v1/admin/projects/{p}/identifiers`
- Request: `{ "type", "label", "loki_label", "value_format" }`
- 201: the created identifier
- Errors: `403 access_denied`; `422 invalid_input` with `details: { field }`

`PATCH /api/v1/admin/projects/{p}/identifiers/{id}`
- Request: any subset of `{ "label", "loki_label", "value_format" }`
- 200: the updated identifier
- Errors: `403 access_denied`; `422 invalid_input`; `404 not_found`

---

## B. FilterSet shape (shared object)

```json
{
  "time": {
    "kind": "exact | approximate | vague | none",
    "at": "2026-11-20T15:00:33+07:00",
    "expression": "jam 3 sore"
  },
  "environment": "uat",
  "identifiers": [ { "type": "cif", "value": "<CIF>" } ],
  "feature": "ganti rek sumber",
  "error_code": null
}
```

Rules in the contract:
- Field names are exactly as above.
- `time.kind` has these four values. `at` is present for `exact`/`approximate`; `expression` is the
  raw user phrase, optional. `kind: "vague"` means the window needs confirmation (→ `409`).
- `identifiers` is a **list**, so one search can carry several values (Req 12, multi-value).
- `feature` and `error_code` are optional (nullable).
- Which `type` values are valid is per-Project (from Identifier_Mapping), not fixed in this contract.

---

## C. Line shape (one entry in `lines[]`)

```json
{ "ts": "2026-11-20T15:00:33+07:00", "source": "loki", "line": "<raw log text>" }
```

Wave 2 returns lines as retrieved (subject to log hygiene). Parsing into a Simplified_View and
masking are Wave 3 (U3) and are **not** in this contract.

---

## D. Provider state names (Pact)

The frontend names these states in its consumer tests; the backend sets up the same state in Go with
a **fake connector** (no real Loki). The text must match exactly on both sides. These compose with the
existing Wave 1 states (`alice is signed in`, `a Source_Binding exists in Project bcas`).

| # | Provider state | Backend sets up | Expected result |
|---|---|---|---|
| 1 | `alice is signed in with uat membership in bcas` | signed-in alice + uat membership + enabled Loki binding | baseline for search calls |
| 2 | `the loki source returns 3 lines` | fake connector → 3 lines | 200, `nothing_found=false`, 3 lines |
| 3 | `the loki source returns nothing` | fake connector → 0 lines | 200, `nothing_found=true`, `lines=[]` |
| 4 | `the loki source returns more than the cap` | fake connector → cap+1 lines | 200, `more_available=true` |
| 5 | `the loki source times out` | fake connector → timeout error | 200, `partial=true`, source `ok=false` named |
| 6 | `the search window is vague and not confirmed` | `time.kind=vague`, `confirmed` absent/false | `409 confirmation_required` |
| 7 | `the search window is larger than Max_Range` | window beyond Max_Range | `422 window_too_large` |

---

## E. Open decision (agree and record in both group logs)

**E2E data source for the RQ-05 path.** `tasks.md` says "against a Pact-mocked backend".
- **Option A (recommended):** keep the RQ-05 E2E against a Pact-mocked backend; the fake connector is
  used only inside Go provider tests. Lighter; needs no Loki token for E2E.
- **Option B:** add a fixture connector into the running stack so the E2E hits a real-ish backend.

Decision: __________________  (Albert + Michael)

---

## Sign-off

| Role | Name | Agreed | Date |
|---|---|---|---|
| Group C (backend) | Albert Rafer | agreed | 16 Dec|
| Group D (frontend) | Michael Christian | agreed | 16 Dec|

Once both agree, Albert writes Step 1 (OpenAPI + handlers with the fake connector + provider states)
and merges to `main`; the frontend contract can then be verified. Any later change to this contract is
agreed between both before code changes, per `wave2-parallel-plan.md` section 1.4.
