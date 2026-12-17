# Wave 2 — Group C (backend) log

> Branch `wave2-backend`. Same format as `audit.md` (user input, what the AI did, decisions).
> New manual test cases go here too. After each merge the content is copied into `audit.md` and
> `manual-test-guide.md` on `main` (per wave2-parallel-plan.md section 1.2).

---

## C-0001 — Wave 2 Group C started
**Timestamp**: 2026-12-17
**User Input**: "saya akan menjalankan wave 2 Backend ... oke bisa arahkan langkah2 nya ... oke lanjut"
**AI action**:
- Created branch `wave2-backend` from `main` (clean, in sync with origin/main).
- Verified baseline: `go test ./...` in `/backend` is green (access, api, audit, binding, config, logging all `ok`; exit 0). Prerequisite in wave2-parallel-plan.md section 4 met.
- Note: first run downloaded Go toolchain `go1.27.1` (go.mod pins `go 1.27.1`) and the module cache. One-time only.
**Decision**: Baseline green, cleared to start Step 0 (agree the Wave 2 contract).

---

## C-0002 — Step 0 contract draft (PROPOSED, pending Michael/Group D review)
**Timestamp**: 2026-12-17
**AI action**: Drafted the Wave 2 API contract from `design.md` API Contract and Error Handling
tables (design 1.0d) and the existing Wave 1 handler patterns (`internal/api/auth.go`,
`bindings.go`, `pact_test.go`). This is a proposal for Albert (Group C) and Michael (Group D) to
agree before either writes code. Recorded here; to be confirmed in both group logs.

### Endpoints (Wave 2 scope)
| Method and path | Request | Success 200 | Errors |
|---|---|---|---|
| `POST /api/v1/projects/{p}/filters/validate` | `{filter_set}` | `{filter_set, warnings[]}` | 403 `access_denied`; 422 `invalid_filter` (details: field, expected) |
| `POST /api/v1/projects/{p}/searches` | `{environment, mode, filter_set, confirmed}` | `{search_id, window_wib:{from,to}, sources[], lines[], more_available, partial, nothing_found}` | 403; 409 `confirmation_required`; 422 `window_required` / `window_too_large` / `missing_filters`; 429 `source_busy` |
| `GET /api/v1/projects/{p}/searches/history` | — | `[{search_id, filter_set_masked, at}]` | 403 |
| `GET /api/v1/admin/projects/{p}/identifiers` | — | `[{type, label, loki_label, value_format}]` | 403 |
| `POST /api/v1/admin/projects/{p}/identifiers` | identifier fields | 201 identifier | 403; 422 `invalid_input` |
| `PATCH /api/v1/admin/projects/{p}/identifiers/{id}` | identifier fields | 200 identifier | 403; 422 `invalid_input`; 404 `not_found` |

Error envelope unchanged: `{ "error": { "code, message, details? } }`. State-changing calls need the
session cookie and `X-CSRF-Token` (existing `requireSession`).

### `filter_set` shape (proposed)
```json
{
  "time": { "kind": "exact|approximate|vague|none", "at": "2026-11-20T15:00:33+07:00", "expression": "jam 3 sore" },
  "environment": "uat",
  "identifiers": [ { "type": "cif", "value": "<CIF>" } ],
  "feature": "ganti rek sumber",
  "error_code": null
}
```
- `identifiers` is a list so one search can carry several values (Req 12, multi-value).
- `window_wib` in the search response is the resolved window in WIB (`from`, `to` as ISO-8601 +07:00).
- `lines[]` for Wave 2 come from the fake connector (Step 1) / real Loki (Step 3): `{ ts, source, line }`.
  Parsing and masking are Wave 3 (U3); Wave 2 returns lines as retrieved, subject to log hygiene.

### Provider state names (for Pact; implemented in `pact_test.go` with a fake connector)
Composable with the existing states (`alice is signed in`, `a Source_Binding exists in Project bcas`):
1. `alice is signed in with uat membership in bcas` — signed in + membership + an enabled Loki binding for uat.
2. `the loki source returns 3 lines` — fake connector returns 3 lines → `nothing_found=false`.
3. `the loki source returns nothing` — fake connector returns 0 lines → `nothing_found=true`.
4. `the loki source returns more than the cap` — returns cap+1 → `more_available=true`, `partial` per rule.
5. `the loki source times out` — fake connector errors with timeout → `429 source_busy` or partial per design.
6. `the search window is vague and not confirmed` — `409 confirmation_required`.
7. `the search window is larger than Max_Range` — `422 window_too_large` with the limit in details.

### Open point for Albert + Michael (record the choice in both logs)
- How the RQ-05 E2E gets data: `tasks.md` says "against a Pact-mocked backend". Confirm that, or add a
  fixture connector to the stack. Proposal: keep Pact-mocked for the E2E; use the fake connector only
  inside Go provider tests. **Needs Michael's agreement.**

**Decision**: PROPOSED only. Not agreed yet. No code written. Waiting for Group D (Michael) review
and the user's go-ahead before Step 1.

---

## C-0003 — Step 0 contract document created
**Timestamp**: 2026-12-17
**User Input**: "oke, review sekali lagi contractnya, jika oke maka buatkan contract nya"
**AI action**: Reviewed the draft against `design.md` 1.0d (API Contract + Error Handling). Refinements:
- Loki single-source timeout → `200 partial=true` with the source named (not 429). `429 source_busy`
  is for exceeding the concurrent-search limit (2).
- Split `409 confirmation_required` (vague time not confirmed) from `422 window_required` (no window at all).
- Gave `sources[]` a shape `{name, ok, message?}` so a failed source can be named.
Wrote the contract to `aidlc-docs/construction/wave2-contract-step0.md` with a sign-off section.
**Decision**: Contract document is ready for sign-off. Still PROPOSED until Albert + Michael agree and
decision E (E2E data source) is chosen. No application code written yet.

---
