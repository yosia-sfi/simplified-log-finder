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
