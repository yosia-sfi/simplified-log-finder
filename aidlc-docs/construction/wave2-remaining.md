# Wave 2 status and what is left to close it

Checked 2026-12-17, 21:55, on `main` at `711ce25` (PR #2 merged), after a pull. Everything below was run on one laptop with the real code. GitHub's CI result was not visible from here: please look at the Actions page for the latest run on `main`.

## 1. Where Wave 2 stands

| Piece | State |
|---|---|
| **Group D (frontend, D.1)** | Built and merged: search screen, identifier mapping screen, time helpers, 19 new contract interactions, 10 mocked browser tests. Typecheck, build, 36 of 36 contract tests, 10 of 10 mocked browser tests all pass. The 6 Wave 1 browser tests pass on the rebuilt stack. |
| **Group C step 0 (contract draft)** | Done, merged (PR #1). The sign-off table in `wave2-contract-step0.md` is still empty |
| **Group C step 1 (endpoints, fake Loki)** | Done, merged (PR #2): validate, search, history, identifier mapping, migration 0003 |
| **Group C step 2 / C.2 (search logic)** | Done, merged: window rules, WIB and UTC conversion, query templates, binding guard, search history. The four property tests (P-a, P-d, P-e, P-f) pass at 1,000 runs each. `go vet` is clean |
| **Group C step 3 / C.1 (Loki spike)** | **Not started.** Needs the UAT Grafana token (W2-20) |
| **Group C step 4 (real Loki connector)** | **Not started.** Follows the spike |
| **Contract check on the backend** | **25 of 36 pass, 11 fail** (was 17 of 36). See section 2 |
| `tasks.md` boxes C.1, C.2, D.1 | All still unticked |

## 2. The 11 contract interactions that still fail (Group C, small)

| # | Problem | Interactions | Fix |
|---|---|---|---|
| 1 | The verifier does not understand the **regex** rule, so the changing line times (`15:00:34`, `15:00:35`) are compared as exact values | 3 (search finds lines, over the cap, confirmed window) | Add `regex` to `matchBody` in `pact_test.go` |
| 2 | Three provider states have no setup: `a business admin is signed in`, `an identifier cif exists in Project bcas`, `two searches are already running` | 7 (4 identifier admin, 2 validate, 1 busy) | Add them to `givenState` (see `wave2-step1-todo.md` section 2) |
| 3 | The `409 confirmation_required` answer has no `details` with the proposed window (F-1) | 1 (vague time) | Return `details: {window_wib: {from, to}, assumed_date}` |

## 3. A real bug the contract check will reveal after #2 is fixed (Albert and Michael decide)

**Validate has no environment.** The frontend sends `{filter_set}` only, and the filter set has no environment (agreed F-4). The backend's validate handler authorizes on `filter_set.environment`, which is empty, so it answers **403 access_denied for everyone**. I reproduced this on the running stack: the search call worked and the validate call returned 403. The screen calls validate before every search, so on the real backend the search screen would fail. The mocked browser tests cannot see this.
Options: (a) add `environment` to the validate request body, as search already has it (recommended, small change on both sides, agree it in the contract first); (b) authorize validate on membership of any Environment of the Project (validate does not touch Loki).

## 4. Smaller items found

| Item | Owner | Detail |
|---|---|---|
| Session lacks `admin.identifiers` (F-10) | Albert | The real session returns only `access` and `audit`, so the Identifiers link is hidden for everyone |
| Role for identifier mapping | Yosia, docs | The endpoints need the `business_admin` role. The first-run setup (`manual-test-guide.md` section 4) only grants `access_admin` and `pm`. Add `finder role add admin bcas business_admin`. The identifier screen cannot be tried on a fresh stack without it |
| Fake source is not passed to the container | Michael (`deploy/`) | `FINDER_FAKE_SOURCE=1` is read by the backend, but `docker-compose.yml` does not pass it, so the real app answers "the log source is not available". One line fixes it, and makes manual testing of the search screen possible |
| F-11 searchers cannot list identifier types; F-12 matched value per line | Albert, Michael | Open since the frontend log |
| W2-25 feature filter shape; W2-26 meaning of "H2H" | Yosia, Albert, Michael | W2-25 decides the `features[]` shape. Unanswered in `wave2-questions.md` section K |

## 5. What is still needed to close Wave 2

| # | Item | Who | Depends on |
|---|---|---|---|
| 1 | Fix the 11 contract failures (section 2), push, CI `provider-verify` green | Albert | nothing |
| 2 | Decide and fix "validate has no environment" (section 3) | Albert and Michael | #1 |
| 3 | Sign the contract (sign-off table in `wave2-contract-step0.md`) | Albert, Michael | agreement on #2 |
| 4 | **UAT Grafana token (W2-20)**, sent privately to Albert | Hadi | nothing, **blocks 5 and 6** |
| 5 | **C.1 Loki spike** from a laptop through the Grafana proxy: labels, label values, `query_range`, line filters for CIF, multi-value query form, V-04 label list; record results; amend `design.md` (1.0e) | Albert | #4 |
| 6 | Real Loki connector (read-only, bearer token from the environment variable, 30 s timeout, at most 2 at once, retention message) and an enabled UAT Source_Binding | Albert | #5 |
| 7 | Acceptance values (W2-15): date and time in WIB within the last 7 days, a CIF that appears in UAT logs, the term for "Transfer H2H", the expected service (`ces-middleware`) | Bimas and the BA | a UAT transfer made shortly before |
| 8 | **Acceptance run by Bimas** on UAT: chips, bounded window in WIB, results or "nothing found"; no query without a confirmed window; oversized window refused; query without binding selectors refused and audited. Manual cases W2-FE-01 to W2-FE-06 | Bimas | #6, #7 |
| 9 | Tick C.1, C.2, D.1 in `tasks.md`; copy the group logs into `audit.md` and the new manual cases into `manual-test-guide.md` | AI on `main` | after each merge |
| 10 | Close-out sheet `wave2-closeout.md` in the Wave 1 format, then sign-offs from Albert, Michael, Bimas and Yosia | AI drafts, four people sign | #8 |
| 11 | W2-19 RC data source uid and RC token; not needed for the UAT acceptance | Hadi | RC enablement only |

## 6. Suggested order
1. Today: Albert does #1 and #2 (about half a day), Hadi sends the token (#4), the BA and Bimas prepare #7.
2. Then Albert does #5 and #6. Michael can add the compose line, F-11 and F-12 in the meantime.
3. Then Bimas runs the acceptance (#8), and the AI drafts the close-out (#10).
