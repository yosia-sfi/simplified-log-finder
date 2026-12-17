# Wave 2 log: Group D (frontend), branch `wave2-frontend`

Format as `audit.md`. Copied into `audit.md` and `manual-test-guide.md` on `main` after merge (plan section 1.2).

---

## Group D setup: pre-checks
**Timestamp**: 2026-12-17
**User Input**: "i'm in group that will be doing wave2-frontend. please give me pre-checking items before starting wave2-backend. or if no pre-checking needed, start wave2-frontend."
**AI Response**: Read `wave2-parallel-plan.md` section 1 and section 5. Created branch `wave2-frontend` from `main` (`00152a2`, in sync with origin, clean tree). Ran `npm ci`, `npm run typecheck` (clean), `npm run test:pact` (17 of 17 pass), `npx playwright install chromium`.
**Decision**: Pact consumer tests and D.1 are NOT started. Step 0 (Wave 2 contract) is not done: no Wave 2 endpoint is in `backend/openapi/finder.yaml`, `frontend/src` or the pact file, and `design.md` has only one-line summaries (no field types, optional fields or provider state names). Per plan 1.4 the shapes are agreed with Albert first.

### Open items for Group D
| Item | Status |
|---|---|
| Step 0: contract draft from Albert, review by Michael | Waiting |
| `deploy/finder.env` missing on this laptop | Needed only for the Docker stack and Wave 1 browser tests (`manual-test-guide.md` section 2) |
| Draft pull request | Open on the first push, so CI runs |
| RQ-05 E2E data source (Pact-mocked or fixture connector) | Decide in Step 0, record in both logs |

---

## W2-15 answered; feature-filter gap
**Timestamp**: 2026-12-17
**User Input**: "now already answered. any open items?"
**AI Response**: Read the user's W2-15 answer in `wave2-questions.md` section G: "Transfer H2H, ces-middleware". Copied it to the section J row. Checked against `tasks.md`: U2 acceptance includes a feature, `features[]` holds dictionary entry IDs, but the dictionary is built in Wave 3 (E.1, F.1). Added section K with W2-25 (how Wave 2 handles the feature filter, recommendation: one seeded unconfirmed entry) and W2-26 (meaning of H2H and synonyms; whether `ces-middleware` is a label or a payload field).
**Decision**: None yet. W2-25 is needed before Step 0 fixes the `features[]` shape in the contract.

| Item | Status |
|---|---|
| W2-25 feature filter in Wave 2 | Open (Yosia, Albert, Michael) |
| W2-26 H2H synonyms, label or payload | Open, low priority |
| W2-15 date, time and CIF | On the day of the acceptance run |

---

## Step 0 review of Albert's contract draft (frontend side)
**Timestamp**: 2026-12-17
**User Input**: "i'm in group that will be doing wave2-frontend. please give me pre-checking items before starting wave2-frontend. or if no pre-checking needed, start wave2-frontend"
**AI Response**: Found `origin/main` had moved (PR #1 from `wave2-backend`). Fast-forwarded `wave2-frontend` to `7e89df7` (no conflicts; only two new files under `aidlc-docs/construction/`). Read `wave2-contract-step0.md` (status PROPOSED, sign-off empty) and `wave2-log-group-c.md`. Compared the draft with `design.md` (API Contract around line 359, Error Handling around line 535, Filter_Set around line 196), `requirements.md` Req 7, 9, 12 and the existing Pact provider-state names in `frontend/src/pact/u1.pact.test.ts`. No code written, because the contract is not agreed.
**Decision**: Do not start Pact consumer tests or D.1 until the frontend gaps below are agreed with Albert and the sign-off table is filled.

### Frontend review: gaps in the Step 0 draft
| # | Gap | Why it blocks the UI | Proposed fix |
|---|---|---|---|
| F-1 | `409 confirmation_required` has no body shape. Req 9.1 says the Finder proposes a concrete window and the Searcher confirms or edits it | D.1 cannot show the "confirm window" step without the proposed window | `409` carries `details: { window_wib: { from, to }, assumed_date: bool }` |
| F-2 | No way to send a confirmed or edited window. `time` only has `kind` and `at`; design.md says `{start, end}` or `{anchor, kind}`. Req 9 example is a range "11:22 to 11:23" | A range, and an edited window after the 409, cannot be expressed | Add `time.from` and `time.to` (WIB, ISO-8601 +07:00). `confirmed: true` is valid only with a resolved window |
| F-3 | `feature` is a free string ("ganti rek sumber"). design.md and `tasks.md` say `features[]` holds dictionary entry IDs. W2-25 (seeded "Transfer H2H" entry, unconfirmed state) is still open | The chip shape and the "unconfirmed mapping" badge (Req 14.3) depend on it | Wait for W2-25. Until then keep `feature` out of the Pact tests, or agree `features: [{ id, label, state }]` |
| F-4 | `environment` appears in the request and inside `filter_set` | Two sources of truth in the form | Keep it only in the request body, drop it from `filter_set`, or state that they must match |
| F-5 | `422 window_required` and `422 missing_filters` overlap ("no identifier and no time") | The UI must choose one message | `window_required`: no time. `missing_filters`: has time but no identifier, or neither (history offer). Write the rule in the contract |
| F-6 | `missing_filters` says details "offer the user's history" but gives no shape | Needed for the guidance screen (Req 13) | `details: { history: [{ search_id, filter_set_masked, at }] }`, or the UI calls `GET .../history` |
| F-7 | No provider states for the identifier admin endpoints, the 403 cases, `invalid_filter`, `window_required`, `missing_filters`, `source_busy`, duplicate identifier type | Pact interactions need a state each | Add: `a business admin is signed in` (same role style as `an access admin is signed in`), `an identifier cif exists in Project bcas`, `alice has no membership for uat in bcas` |
| F-8 | Existing states are single-role ("alice is signed in"). Draft state 1 is `alice is signed in with uat membership in bcas` | Naming style differs from Wave 1 | Fine to keep, but confirm that state 1 includes everything "alice is signed in" gives |
| F-9 | `lines[].source` is a string, `sources[].name` is a string | Minor | Say that `lines[].source` equals `sources[].name` |
| F-10 | Which role may call `/admin/projects/{p}/identifiers` is not named (P5a business configuration) | The Identifier_Mapping screen and the hidden-link rule (N-037) need a permission name in the session | Name the permission, for example `admin.identifiers`, and add it to the session payload |
| E | Open decision E (RQ-05 E2E data source) | | Michael agrees with Option A (Pact-mocked backend), as the plan and `tasks.md` say. **Pending Michael's confirmation** |

### Pre-checks still open for Group D
| Item | Status |
|---|---|
| Branch `wave2-frontend` at `7e89df7`, tree clean, `npm ci`, typecheck, `test:pact` (17 of 17), Chromium installed | Done earlier today. No frontend file has changed since, so not re-run |
| Step 0 sign-off by Michael (F-1 to F-10 answered by Albert) | Open |
| W2-25 feature filter | Open |
| `deploy/finder.env` | Missing on this laptop. Needed only for the Docker stack and the Wave 1 browser tests (`manual-test-guide.md` section 2) |
| Draft pull request | Open on the first push of real work |
| Local `wave2-frontend` is 3 commits ahead of `origin/wave2-frontend` (the commits that are already on `main`: Albert's Step 0 files and two merges) | Not pushed. Push at the end of the day (plan 1.3.5) |

---

## D.1 built on the agreed-with-amendments contract
**Timestamp**: 2026-12-17
**User Input**: "i'm with Albert here and already approved with amendments. please continue wave 2 for frontend"
**AI Response**: Albert's amended `wave2-contract-step0.md` is not on GitHub yet (`origin/main` and `origin/wave2-backend` have no new commit). I built against my proposed amendments F-1, F-2, F-4, F-5, F-7 and F-10 exactly as written above, and kept `feature` out of the pact (F-3, W2-25 open). If Albert's final text differs, the places to change are `frontend/src/lib/api.ts` (types), `frontend/src/pact/u2.pact.test.ts` and `frontend/e2e/rq05.mocked.ts`.

### What was written (all under `frontend/`, plus one CI step)
| File | Content |
|---|---|
| `src/lib/api.ts` | Types and calls for validate, search and Identifier_Mapping; `ApiError.details`; optional `admin.identifiers` in the session type |
| `src/lib/time.ts` | WIB helpers (today in WIB, `+07:00` ISO, display in WIB whatever the browser zone, widen a window) |
| `src/lib/useSession.ts` | `useSelection()`: the search page follows the Project and Environment chosen in the top bar |
| `src/pages/Search.tsx` | Filter chips (time, Environment, identifiers with several values, feature, error code), validate then search, confirmation of vague windows, results with TanStack Virtual, nothing found, partial, over the cap, refused-search messages, widen window |
| `src/pages/Identifiers.tsx`, `router.tsx`, `Layout.tsx` | Identifier_Mapping screen at `/admin/identifiers`, link only when `admin.identifiers` is true |
| `src/pages/Home.tsx` | Home is the search screen. Users with no Project still see "no Project access yet" |
| `src/pact/u2.pact.test.ts` | 19 consumer interactions (validate 3, search 11, Identifier_Mapping 5). `vitest.config.ts`: `fileParallelism: false`, because both Pact files write one pact file |
| `e2e/rq05.mocked.ts`, `e2e/support/pactStub.ts`, `playwright.mocked.config.ts` | 10 browser tests. The backend answers come from the generated pact. Browser runs in New York time to prove every time shown is WIB |
| `package.json`, `tsconfig.json`, `.gitignore`, `.github/workflows/ci.yml` | `npm run test:e2e:mocked`; the `frontend` CI job now runs the mocked browser tests |

### Assumed contract (what the code sends and expects)
- Request body of `POST .../searches`: `{ environment, mode: "manual", filter_set, confirmed }`. `filter_set` has no `environment` (F-4).
- `filter_set.time`: `{ kind, at?, from?, to?, expression? }`. When `from` and `to` are present they are the window (F-2). "From and to" in the UI is sent as `kind: "approximate"` with `from` and `to` and no `at`.
- A vague time is first sent with `confirmed: false`. The `409 confirmation_required` carries `details: { window_wib: { from, to }, assumed_date }` (F-1). The confirmed call sends the same `kind: "vague"` plus `from`, `to` and `confirmed: true`.
- `window_required` means a time is missing and there is an identifier. `missing_filters` means there is no identifier and no time (F-5).
- The UI calls `filters/validate` before every user-started search and shows its warnings. `invalid_filter` details: `{ field, expected }`.
- Every time in a response must be WIB with `+07:00`. The pact pins this with a regex on `window_wib` and `lines[].ts`.

### New provider state names for Albert (F-7), on top of the seven in the draft
`an identifier cif exists in Project bcas`, `a business admin is signed in`, `two searches are already running`. Existing `alice is signed in` is also used for the 403 cases. The pact uses the example id `7a2d9e11-0000-4000-8000-0000000000c1` for an identifier in a PATCH path, which the provider swaps for the real id, as for `6f5b1c0e-...` in Source_Binding.

### New open points
| # | Point | Owner |
|---|---|---|
| F-11 | Searchers have no way to list the Project's identifier types: `GET .../admin/.../identifiers` is admin only. The search form has a free-text "Identifier type" field that the server validates. Proposal: a read endpoint for searchers (or types inside the Environments response) so the form can offer a list | Albert, Michael |
| F-12 | Req 6.2 says each line is labelled with the value it matched. The UI shows `lines[].matched_value` when present. It is not in the pact. Add it to the contract or drop the requirement for Wave 2 | Albert, Michael |
| F-10 | The UI hides the Identifiers link unless `session.admin.identifiers === true`. Not in the pact, so the existing session interaction is unchanged. Albert adds the flag to the session response | Albert |
| W2-25 | The `feature` field is sent as a plain string and has no "unconfirmed mapping" badge (Req 14.3) until the dictionary shape is decided | Yosia, Albert, Michael |
| Req 14.2 | "Ask an engineer" is not offered. It belongs to Wave 4 (escalation) | Group J |
| Provider verification | The backend test replays the pact. Check that its replay supports `regex` and `min` matching rules, which the new interactions use | Albert |

### Verification on this laptop
This laptop has no Node.js, so `npm` could not run. I used Bun 1.4.3 (`bun install`, then `bun x tsc`, `vitest`, `playwright`, `vite`) and removed the `bun.lock` it created. `package-lock.json` is unchanged. CI uses Node 22 and has not run these changes.

| Check | Result |
|---|---|
| `tsc -b --noEmit` | Clean |
| `vitest run src/pact` | 36 of 36 pass (17 from Wave 1, 19 new). The pact file has 36 interactions |
| `playwright test -c playwright.mocked.config.ts` | 10 of 10 pass |
| `vite build` | Passes |
| Wave 1 browser tests on the real stack | NOT run (needs the Docker stack and `deploy/finder.env`). The home page changed, so run them before merge |
| `provider-verify` | Will be red until Albert's Step 1 is on `main` (expected, plan 1.3.4) |
| `tasks.md` D.1 | Not ticked. Open: Wave 1 browser tests, `provider-verify`, F-11, F-12, W2-25 |

### Manual test cases (for `manual-test-guide.md` after merge, once the backend has the endpoints)
| ID | Steps | Expected |
|---|---|---|
| W2-FE-01 | Sign in, choose UAT, enter exact time, add a CIF, Search | Chips show the date and "WIB". Results show the line count, the window in WIB, UAT and the sources |
| W2-FE-02 | Choose "Not sure", enter a time, add a CIF, Search | A confirmation panel proposes a window. No result is shown. Edit the start, Confirm and search: results appear |
| W2-FE-03 | Search with a window nobody logged in | "Nothing found" with the window, Environment and sources. "Widen the window" doubles it and searches again |
| W2-FE-04 | Add three values of one type | Three chips. Remove one, edit one. The search sends the remaining values |
| W2-FE-05 | Switch the browser or computer to another time zone and repeat W2-FE-01 | Every time on screen is still WIB |
| W2-FE-06 | As the business-configuration role, open Identifiers, change a label, Save | The change shows after reload. A plain account has no Identifiers link |

---
