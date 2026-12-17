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

## C-0004 — Step 1 endpoints with a fake connector and provider states
**Timestamp**: 2026-12-18
**User Input**: "oke buat" (build Step 1 of Wave 2 Group C per the agreed Step 0 contract and decisions D1–D5)
**AI action**: Implemented the Wave 2 HTTP boundary as thin handlers backed by a fake log-source
connector (no real Loki yet) so the frontend contract can be verified. Real search logic (window
maths, WIB conversion, Loki templates, binding guard) stays in Step 2.
- New package `internal/identifier` (D1): Store + MemStore + PGStore + Service, per-row CRUD, mirrors
  `internal/binding`. Admin CRUD endpoints `GET/POST/PATCH /api/v1/admin/projects/{p}/identifiers`
  (contract A4). Gated by `business_admin` (`access.ActAdminBusiness`), per `internal/access/authorize.go`
  which lists identifiers under business_admin (dictionary/identifiers/view fields) — not access_admin.
- New package `internal/query` (D2): FilterSet types, `Resolve` window logic, a thin `Service` that
  reads from a `connector.Connector`, plus the Search_History store (`MemHistory` + `PGHistory`, D5).
- New fake connector `internal/connector/fake.go` (D3) returning dummy lines; `ErrBusy`→429,
  `ErrTimeout`→200 partial. Wired in `cmd/finder/main.go` only when `FINDER_FAKE_SOURCE=1`; otherwise
  the search reports the Source as not available (clear error, no crash).
- Handlers `internal/api/search.go` + `internal/api/identifiers.go`: `POST .../filters/validate` (A1),
  `POST .../searches` (A2), `GET .../searches/history` (A3). Mode accepts `manual` and
  `natural_language` (D4, provenance label only); other values → 422 invalid_filter. Every run is
  recorded to history; history returns the caller's own searches newest-first (D5).
- Error mapping to the contract: 403 access_denied, 409 confirmation_required (vague+unconfirmed),
  422 window_required / window_too_large (details.max_hours) / missing_filters / invalid_filter,
  429 source_busy. Over-large windows are detected from an optional explicit `time.from`/`time.to`
  range (documented backend-tolerated superset of contract B; a single `at` becomes a ±5-min window).
- New migration `migrations/0003_wave2_identifiers_search_history.sql`: `identifier_mapping` and a
  dedicated `search_history` table. (0001 already has a richer SEARCH table for the full result model;
  consolidating is deferred to Step 2 when RESULT_REF / result_count recording lands.)
- `openapi/finder.yaml` extended with the five new paths and their schemas.
- `pact_test.go`: added provider states `alice is signed in with uat membership in bcas`,
  `the loki source returns 3 lines` / `returns nothing` / `returns more than the cap` / `times out`,
  `the search window is vague and not confirmed`, `the search window is larger than Max_Range`.
  They compose with the existing Wave 1 states; the provider test still skips when no pact file exists.
- Unit tests added for the new packages and handlers (table-style, in-memory world); log hygiene kept
  (no filter values or log content in the finder's own logs).

### Manual test cases (Step 1, fake source)
- Run finder with `FINDER_FAKE_SOURCE=1`; sign in as a user with membership on an Environment.
- `POST /api/v1/projects/<p>/searches` with `{environment, mode:"manual", filter_set:{time:{kind:"exact",at:"...+07:00"}}, confirmed:true}` → 200 with `lines` from the fake source, `window_wib`, and a `search_id`.
- `GET /api/v1/projects/<p>/searches/history` → the search just run appears, newest first.
- Without `FINDER_FAKE_SOURCE=1` the same search returns 200 with the Source reported `ok:false` and `partial:true` (not a crash).
- Admin with `business_admin`: `POST .../admin/projects/<p>/identifiers` → 201; missing `type` → 422 invalid_input; PATCH unknown id → 404.

**Verification**: `go vet ./...` clean; `go build ./...` ok; `go test -count=1 ./...` all green
(access, api, audit, binding, config, identifier, logging, query). `-race` could not run in this
environment (CGO disabled, no C compiler); the mem stores use a mutex and are race-ready for CI.
`gofmt` is clean on LF (this Windows checkout is CRLF via autocrlf=true, which flags every file
including untouched ones; git stores LF). Details in `.agents/tasks/wave2-step1-verification.md`.
**Decision**: Step 1 complete. Committed to `wave2-backend`. Real Loki connector + window maths are
Step 2 (C.2). Push/merge (PR #1) stays with the user.

---

## C-0005 — Step 2 (C.2) real manual-search logic, window rules, query builder, properties
**Timestamp**: 2026-12-17
**User Input**: "oke jalankan" (run Step 2 of Wave 2 Group C per the approved design and decisions)
**AI action**: Replaced the Step 1 thin handlers with the real C.2 search internals, test-first, with
properties P-a/P-d/P-e/P-f. Still no real Loki: the fake connector stays injected (gated by
`FINDER_FAKE_SOURCE` in main.go). The HTTP contract, response shapes and all seven Pact provider
states are unchanged — Step 2 changed internals only.
- **Filter_Set validator (real)** — `query.Vocabulary` + `query.ValidateIdentifiers` check each
  identifier value against its type's `value_format` (from Identifier_Mapping) and the Project
  vocabulary. The same function serves manual and the future NL path, so both get an identical
  verdict (P-d). Wired into `filters/validate` and `searches`; a Project with no mappings yet skips
  identifier-value checks so onboarding order does not change the contract.
- **WIB<->UTC (P-a)** — `query.ToUTC`/`ToWIB`, pure, fixed +07:00 zone, no `time.Local`.
- **Time_Window rules** — `query.Resolve` now reads per-Project params: exact → ±exact_window (5m),
  approximate/vague-confirmed → ±approx_window (30m), vague-unconfirmed → 409, none/absent → 422
  window_required/missing_filters, any computed window > max_range (never beyond loki_retention) →
  422 window_too_large with `details.max_hours`. No source call without a resolved window (P-e).
- **Query template registry + renderer (P-f)** — `query.Registry` + `lokiTemplate` inject the active
  Source_Binding selectors into every query and escape every user value (single value → `|=`
  escaped; several → escaped regex alternation per Req 6.2). The exact multi-value form is marked in
  code as TO BE CONFIRMED in the C.1 Loki spike (Step 3) and is swappable via the registry.
- **Binding guard** — `query.GuardSelectors` runs inside `Registry.Render`, so a query missing the
  binding selectors is refused and audited (`search.binding_guard_refused`) and never runs (Req 4.3).
- **Search orchestration** — `Service.Search` renders+guards, calls the (fake) connector with
  `limit = result_cap + 1`, maps to lines/window_wib/sources/more_available/partial/nothing_found,
  surfaces 429 source_busy on the concurrency signal, and keeps D5 history recording.
- **Parameters (decision 3)** — `query.Params`/`DefaultParams`/`ParseParams` plus `api.NewConfigParams`
  read per-Project params from `config.KindParams` (duration strings), falling back to the design
  proposals. Wired in main.go.
- **Finding #1 reconciled (decision 1)** — the search handler now requires
  `request.environment == filter_set.environment` (else 422 invalid_filter naming the mismatch) and
  authorizes membership on that single, queried Environment; the authorize-before-fallback ordering
  (finding #3) is fixed too — an entitled user whose Environment is only inside `filter_set` is no
  longer wrongly denied.

### Property tests (test-first, `pgregory.net/rapid`, 1000 iterations each)
P-a `TestPropertyWIBConversionRoundTripsAndShifts7h`; P-d `TestPropertyValidatorVerdictMatchesVocabulary`;
P-e `TestPropertyNoWindowWithoutConfirmationAndWithinMaxRange`; P-f
`TestPropertyRenderInjectsSelectorsAndEscapesValues`. P-b/P-c are Wave 3, out of scope.

**Verification**: `go build ./...` ok; `go vet ./...` clean; `go test -count=1 ./...` all green
including the seven Pact provider states; `go test ./internal/query -rapid.checks=1000` green with
each property passing 1000 iterations; `gofmt` clean on the changed files (the repo-wide CRLF noise
is an environment artifact). `-race` could not run (CGO disabled, no C compiler); deferred to CI.
Details in `.agents/tasks/wave2-step2-verification.md`.
**Decision**: Step 2 (C.2) complete. Committed to `wave2-backend` (single Step 2 commit). Real Loki
connector + the C.1 spike are Steps 3-4; parsing/masking (P-b, P-c) are Wave 3.

---

## C-0006 — Contract fixes: provider-verify green (36/36)
**Timestamp**: 2026-12-18
**User Input**: "this is now albert taking over. please fix the issue and continue the rest of wave 2."
**AI action**: On local branch `wave2-backend` (from `origin/main` 711ce25) fixed the 11 failing contract
interactions plus the validate-environment bug.
- Verifier (`pact_test.go`): supports the `regex` matcher; new provider states `a business admin is signed in`,
  `an identifier cif exists in Project bcas`, `two searches are already running`.
- `POST filters/validate`: optional top-level `environment`. If named, membership of it is required; with
  `filter_set.environment` the two must agree (else 422 `invalid_filter`). If absent, membership of any
  Environment of the Project is enough (denial audited `access.denied`). **No frontend change needed.**
- `409 confirmation_required` now carries `details.window_wib {from,to}` and `assumed_date` (false in manual
  mode). A vague time without a full RFC3339 `at` returns 422 `window_required`.
- Session `admin.identifiers` = business_admin of any Project (F-10).
- `openapi/finder.yaml` updated by hand (no YAML parser available; to be checked in CI).
**Verification**: build, vet, `go test ./... -count=1` green; contract replay pass=36 fail=0.
**Decision**: Validate behaviour needs Michael's confirmation (contract unchanged for the frontend).

---

## C-0007 — Real Loki connector and wiring (C.1 code part)
**Timestamp**: 2026-12-18
**AI action**: `internal/connector/loki.go`, `secret.go`: read-only GET `query_range`, keeps the Grafana proxy
path prefix, bearer or basic auth, secret read per call from the env var or file named by `secret_ref`,
timeout, concurrency limit (`ErrBusy` when full), no redirects (mapped to `ErrSourceAuth`), fixed error text
(never the query, address or secret), lines returned oldest first, `LokiPool` shares one connector per binding.
`query.NewServiceWithFactory` builds the connector from the enabled Source_Binding (`Endpoint`, `AuthType`,
`SecretRef`). Failures become a partial result naming the failed Source, never "nothing found".
`main.go` uses the fake when `FINDER_FAKE_SOURCE=1`, otherwise `LokiPool`.
**Still TO BE CONFIRMED in the spike**: multi-value query form (`|~` vs one query per value), `loki_direction`.
**Verification**: connector unit tests against `httptest`; full backend tests green.

---

## C-0008 — Spike helper `cmd/lokispike` (C.1 live part, waiting for the token)
**Timestamp**: 2026-12-18
**AI action**: Added `backend/cmd/lokispike`: read-only; checks build info (V-02), label names and label values
(V-03/V-04) and optionally a line COUNT for a CIF in a window. Never prints the token, log lines or the full
address. Token comes from the env var named by `-token-env`.
**Blocked**: UAT Grafana token (W2-20, Hadi). RC needs W2-19 as well.
**Run (Albert, after the token arrives)**:
`$env:BCAS_UAT_GRAFANA_TOKEN='<token>'; go run ./cmd/lokispike -base https://grafana-bcas-dev.soluix.ai/api/datasources/proxy/uid/cf0lz11739b7ke -token-env BCAS_UAT_GRAFANA_TOKEN -label app`

---

## C-0009 — Scope change: live Loki check moves to Wave 3
**Timestamp**: 2026-12-18
**User Input**: "i want to be able to close Wave 2 with the most possible info that we got. the token currently not available because Hadi is away. can we put that to wave 3 and continue any other things to close wave 2?"
**AI action**: Drafted `aidlc-docs/construction/wave2-closeout.md`. The live spike, the multi-value and `loki_direction` decision, `design.md` 1.0e, the UAT Source_Binding and the QA acceptance run become Wave 3 gates G3-1 and G3-2. Wave 2 closes as "built and tested against the contract and a fake Loki", not "verified on real logs".
**Decision**: Approved by the user. `tasks.md` change (C.1 code part ticked, live part open) is made on `main` after the merge.

---
