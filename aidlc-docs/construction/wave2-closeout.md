# Wave 2 (U2 Manual filters and Loki connector): close-out evidence

Status: **APPROVED (four sign-offs in section 8). Wave 2 is closed.** The live Loki check and the real-source acceptance run continue in Wave 3 (section 7).
Scope: `tasks.md` Wave 2, Groups C and D, with the laptop-phase changes in `tasks.md` v1.1.
Format follows `wave1-closeout.md`. Numbers come from a full local test run and CI run #24 on 18 Dec 2026.

## 0. Scope change: live Loki check moves to Wave 3

The UAT Grafana token (W2-20) has not arrived (Hadi Septian is away). The user decided to close Wave 2 with everything that does not need a live Loki, and to run the live check at the start of Wave 3.

| What | Status in Wave 2 | New home |
|---|---|---|
| C.1 live spike: V-02 version, V-03 label values, V-04 label list, V-07 | **Not run** | Wave 3 gate G3-1 |
| Decide multi-value query form (`\|~` or one query per value) and `loki_direction` | Open. Defaults in code (`backward`, to be confirmed) | Wave 3 gate G3-1 |
| `design.md` change entry 1.0e from the spike, and audit row | Not written | Wave 3 gate G3-1 |
| Enabled and approved UAT Source_Binding | Not created | Wave 3 gate G3-1 |
| Acceptance run by QA (W2-15: "Transfer H2H, ces-middleware") against real Loki | Not run | Wave 3 gate G3-2 |
| RC Grafana (W2-19: uid and token) | Not needed yet | Wave 3 or later |

What this means: the Loki connector is built and unit-tested against a fake Loki server, but **has never talked to the real Loki**. Wave 2 is therefore closed as "built and tested against the contract and a fake source", not as "verified on real logs". Sign-off 8 is on that basis.

## 1. U2 acceptance criteria

| Criterion | Evidence | Result |
|---|---|---|
| A user can search by time, Environment and identifier and get lines from the Source | Contract replay, API tests with the fake source; frontend E2E against a Pact-mocked backend | Met against the fake source only |
| Vague times need confirmation and show the proposed window (WIB) | 409 `confirmation_required` with `details.window_wib`; 422 `window_required` without a full RFC3339 time; property P-e | Met |
| Window and cap rules (exact ±5 min, approximate ±30 min, Max_Range 24 h, cap 500) | Property tests P-a, P-d, P-e, P-f at 1000 runs | Met |
| "Nothing found", partial and busy results are distinct states | Query service tests; 429 `source_busy` via provider state `two searches are already running` | Met. A failed Source is never shown as "nothing found" |
| Business admin can manage Identifier_Mapping | Provider state `an identifier cif exists in Project bcas`; session `admin.identifiers` | Met against the contract |
| Real Loki returns the lines for a known transaction | Needs token | **Not met. Moved to Wave 3 (G3-1, G3-2)** |

## 2. Definition of Done

| # | Item | Status | Evidence |
|---|---|---|---|
| 1 | Unit acceptance criteria pass | Partly (live Loki part moved to Wave 3). See section 1 | Section 1 |
| 2 | Unit tests, properties and Pact provider verification green in CI | Contract replay 36 of 36 and all Go packages pass. CI run #24 on `main` (merge of PR #3): all 6 jobs green (backend, frontend, e2e, provider-verify, pact-publish, pact-verification) | GitHub Actions run #24, PR #3 |
| 3 | E2E tests for the unit's flows green | Done. 10 mocked browser tests (RQ-05 path against the generated pact) and 6 Wave 1 tests on the real stack; the `e2e` job is green in run #24 | `frontend/e2e/rq05.mocked.ts`, `frontend/e2e/u1.e2e.ts` |
| 4 | Deployed and smoke-tested | Laptop version only. Compose needs `FINDER_FAKE_SOURCE` for a fake-source run (Michael's file) | `deploy/smoke.ps1` (not re-run for Wave 2) |
| 5 | Log-hygiene test passes with the new routes | Done. It runs inside the full Go test run, which has 0 failures | `backend/internal/api/hygiene_test.go` |
| 6 | Audit entries for the unit's actions are checked | Denied validate is audited as `access.denied` | `search_validate_env_test.go` |
| 7 | Unit owner and QA reviewed | Done | Section 8 |
| 8 | `design.md` amended if verification changed an assumption | **Partly.** Amendments for the validate `environment` field, the 409 details and `admin.identifiers` go in the next entry together with the spike result (1.0e, Wave 3) | See section 4 |

## 3. Test summary

| Layer | Count | Result |
|---|---|---|
| Go tests, all packages (including properties P-a, P-d, P-e, P-f and connector tests) | 185 passing (128 top-level tests plus subtests), 0 failing | Pass |
| Contract replay (frontend pact against the backend) | 36 / 36 | Pass |
| Connector tests (fake Loki through `httptest`), part of the Go total | 16 | Pass |
| Frontend Pact consumer tests | 36 (17 from Wave 1, 19 new) | Pass |
| Browser E2E: mocked (RQ-05) / real stack (Wave 1) | 10 / 6 | Pass in CI run #24 |
| Manual cases (new, `manual-test-guide.md` section 5b) | 6 (TC-34 to TC-39) | Run by the team; reported as all passing by the user on 18 Dec 2026. Per-case results are in the test workbook (not re-checked by the AI). Cases that need a real source are not in this list (Wave 3, G3-2)|

Defects found by testing: 11 failing contract interactions in CI run #18, plus the validate-without-environment bug. All fixed. The verifier gained the `regex` matcher.

## 4. Decisions and contract changes made in Wave 2

| Item | Decision | Needs |
|---|---|---|
| Loki access | Through Grafana data source proxy, read-only service-account token per Environment (W2-17, design 1.0c and 1.0d) | Token (Wave 3) |
| UAT access | Grafana proxy with token (W2-24) | Token (Wave 3) |
| Risk RK-002 | Accepted for the laptop phase (W2-23) | Revisit at pilot |
| Parameters W2-P1 to P6 | Proposed defaults apply: ±5 min exact, ±30 min approximate, Max_Range 24 h, cap 500, timeout 30 s, concurrency 2, WIB shown and UTC sent | Confirm at G3-1 |
| `POST filters/validate` | Optional top-level `environment`; if absent, membership of any Environment of the Project is enough | **Michael confirms** no frontend change |
| 409 `confirmation_required` | Adds `details.window_wib` and `assumed_date` | Michael confirms |
| Session | Adds `admin.identifiers` (business admin of any Project) | Michael confirms |

## 5. Deviations from the approved plan

| Item | Approved | What was done | Needs before pilot |
|---|---|---|---|
| C.1 Loki spike | Wave 2 | Helper `backend/cmd/lokispike` written; **not run** (no token) | Run in Wave 3 (G3-1) |
| Real-source acceptance (W2-15) | Wave 2 | Not run | Wave 3 (G3-2) |
| Roll back and rotate secrets runbooks | Deferred in Wave 1 | Still deferred | Yes, with proxy and deploy |
| Proxy, TLS, deploy | v1.1 laptop phase | Not built | Yes (pilot-start gate) |
| `finder.yaml` | Valid OpenAPI | Edited by eye, no parser run | Check in CI or with a validator |

## 6. Open items before approval

| # | Item | Owner | Can run in parallel? |
|---|---|---|---|
| 1 | ~~Commit, push, PR, CI green~~ Done: PR #3 merged, run #24 all green | Albert | Done |
| 2 | ~~Confirm validate, 409 details and `admin.identifiers` need no frontend change~~ Confirmed by Michael. Still open: add `FINDER_FAKE_SOURCE` to compose (his file; only needed for a fake-source run) | Michael | Yes |
| 3 | ~~Fill the numbers~~ Done from a full test run and CI run #24. TC-34 to TC-39 run by the team | Bimas | Done |
| 4 | Fill the contract sign-off table in `wave2-contract-step0.md` | Albert, Michael | Done |
| 5 | ~~W2-25 and W2-26~~ W2-25 = option 1 (seeded "Transfer H2H" entry), build moved to Wave 3 (A-198). W2-26 has no recommendation (needs the BA) and stays open, check it in the spike | Yosia, Bimas | W2-25 done; W2-26 open |
| 6 | ~~Unit owner and QA review (DoD 7)~~ Done, see section 8 | Albert, Michael, Bimas | Done |
| 7 | ~~After merge on `main`: tick tasks, copy logs, copy manual cases~~ Done 18 Dec 2026 (A-197 and A-198 in `audit.md`) | AI | Done |

## 7. Gates carried into Wave 3

| Gate | What | Owner | Needs |
|---|---|---|---|
| G3-1 | Run the spike, decide multi-value form and `loki_direction`, amend `design.md` 1.0e, enable and approve the UAT Source_Binding | Albert | W2-20 token (Hadi) |
| G3-2 | QA acceptance run against real Loki: "Transfer H2H, ces-middleware", with date, time and CIF from W2-15 (last 7 days) | Bimas, with the BA | G3-1 and the W2-15 values |
| G3-4 | Seeded read-only BCAS dictionary entry "Transfer H2H" to `ces-middleware`, state "unconfirmed", with the feature chip (W2-25 = 1, A-198). Also answer W2-26 | Albert (seed), Michael (chip), Bimas (W2-26) | Needs G3-1 to choose label or line filter |
| G3-3 | V-10 masked raw-log sample | DevOps or a developer | Already a Wave 3 gate |

G3-1 should be done before Group E starts the parser, because the real log shape affects it.

## 8. Sign-off

| Role | Name | Decision | Date |
|---|---|---|---|
| Backend lead | Albert Rafer |Closed |17 Dec |
| Frontend lead | Michael Christian |Closed |17 Dec |
| QA | Bimas Nugraha |Closed |17 Dec |
| Approver | Yosia Alvin |Closed |17 Dec |
