# Wave 1 (U1 Foundation and access): close-out evidence

Status: **APPROVED 9 Dec 2026 (four sign-offs in section 7). Wave 1 is closed.** Wave 2 starts when its gates are answered, see wave2-questions.md.
Scope: `tasks.md` Wave 1, Groups A and B, with the laptop-phase changes in `tasks.md` v1.1 (A-156).

## 1. U1 acceptance criteria

| Criterion (from `tasks.md`) | Evidence | Result |
|---|---|---|
| A user signs in with a local account and sees only granted Projects and Environments | Manual TC-02, 07, 08, 10; Go test `TestSignInShowsOnlyGrantedProjectsAndEnvironments`; E2E "admin manages an account and its access" | Met |
| Disabling an account ends its session on the next request | Manual TC-11, 12, 13; Go session tests; E2E (open page returns to sign-in, sign-in refused, re-enable works) | Met |
| Every grant, revocation and sign-in failure is in the Audit_Log | Manual TC-19 (60 contiguous rows); Go test `TestGrantAndRevokeAreAuditedAndTakeEffectImmediately`; E2E "audit log shows the actions without gaps" | Met |
| The audit verification command passes on a clean chain and reports the first broken row after a test edit | Manual TC-21, TC-22 (`smoke.ps1 -Tamper`); Go hash-chain tests | Met |
| `docker compose up` starts finder, PostgreSQL and the proxy | Compose starts finder and PostgreSQL. **No proxy in this phase** (v1.1) | Met for the laptop phase; proxy deferred |
| A merge to main is built, tested and deployed to the internal server | GitHub Actions builds and tests on every push. **No deploy** (v1.1) | Met for the laptop phase; deploy deferred |

## 2. Definition of Done (TD-12)

| # | Item | Status | Evidence |
|---|---|---|---|
| 1 | Unit acceptance criteria pass | Done | Section 1 |
| 2 | Unit tests, properties and Pact provider verification green in CI | Done (CI run #11, all 6 jobs green) | 57 Go tests; 17 Pact interactions verified by `provider-verify`; result published to PactFlow and `can-i-deploy` passed in run #8 |
| 3 | E2E tests for the unit's flows green | Done: 6 of 6 locally and the `e2e` job is green in CI run #11 | `frontend/e2e/u1.e2e.ts` |
| 4 | Deployed and smoke-tested | Laptop version: started with `docker compose up`, smoke script passes | `deploy/smoke.ps1 -Tamper` (TC-22) |
| 5 | Log-hygiene test passes | Done for all routes registered today | `TestNoRequestContentReachesTheLog` (544 calls; failure check done). Limit: the finder's own log only |
| 6 | Audit entries for the unit's actions are checked | Done | TC-19, TC-21, E2E audit test |
| 7 | Unit owner and QA reviewed the result | **Open** | See section 5 |
| 8 | `design.md` amended if a verification changed an assumption | Done | `design.md` 1.0b (laptop phase). Session response gained an `admin` field (A-178): record in the next design amendment |

## 3. Test summary

| Layer | Count | Result |
|---|---|---|
| Go unit and API tests (incl. properties and log hygiene) | 57 | Pass |
| Pact consumer tests / provider verification | 17 / 17 | Pass |
| Browser E2E (Playwright) | 6 | Pass locally |
| Manual cases (guide section 5) | 33 | 32 recorded Pass by the team in `Wave1-Test-Cases.xlsx` after the TC-27 fix; TC-33 new, not yet run |

Defects found by testing: TC-27 (Access page showed its form to a non-admin; screen only, server already refused). Fixed. Menu links for non-admins (N-037). Fixed.

## 4. Deviations from the approved plan (all from `tasks.md` v1.1 unless stated)

| Item | Approved | What was done | Needs before pilot |
|---|---|---|---|
| Reverse proxy and TLS | In B.2 | Not built | Yes (pilot-start gate) |
| Deploy to internal server, auto-deploy on main | In B.2, TD-11 | Not built | Yes |
| Runbooks | Start, roll back, rotate secrets, verify audit, back up and restore | Start, stop, health, verify audit, back up, restore (rehearsed) written (`runbook.md`). **Roll back and rotate secrets deferred to the proxy and deploy work (user agreed 2026-12-09)** | Yes |
| DevOps outbound-rules request | In B.2 | Not sent | Yes, before Wave 2 needs it |
| CLI helpers (`project add`, `role add`, bootstrap admin) | Not in design | Built (A-162) | Decide: keep or replace (N-035) |
| Pact verification | Pact provider verification | In-process Go test instead of the Pact library or CLI (A-169) | Revisit if the team wants stateful provider verification |

### Pre-pilot tasks from decisions
- Review the setup commands `finder project add`, `finder role add` and the first-admin bootstrap (A-162).
- Upgrade vitest and `@pact-foundation/pact`; add `npm audit --omit=dev` to CI (A-174).

## 5. Open items before approval

| # | Item | Owner | Parallel on another laptop? |
|---|---|---|---|
| 1 | ~~Confirm CI `e2e` job is green on GitHub~~ Confirmed: run #11, all 6 jobs green | Yosia | Done |
| 2 | ~~Restore rehearsal on a throwaway stack~~ Done 2026-12-09 on one Windows laptop (runbook 7a). Optional: repeat on macOS or Linux | Anyone with Docker | Optional |
| 3 | Run TC-33 and the E2E tests on a second laptop and a different OS | QA or a developer | Optional. Not required for sign-off |
| 4 | Unit owner and QA review (DoD 7) | Albert Rafer (backend), Michael Christian (frontend), QA | Yes |
| 5 | ~~Confirm decisions A-162, A-174, A-176~~ Decided (see audit.md) | Yosia | Done |
| 6 | ~~Roll back and rotate secrets runbooks~~ Deferred with the proxy and deploy work (user agreed) | DevOps | n/a |

## 6. Gates for Wave 2 (not part of Wave 1)

V-01 Loki access path and read-only access approval. V-10 masked log sample is for Wave 3.

## 7. Sign-off

| Role | Name | Decision | Date |
|---|---|---|---|
| Backend lead | Albert Rafer | Approved | 9 Dec 2026 |
| Frontend lead | Michael Christian | Approved | 9 Dec 2026 |
| QA | Bimas Nugraha | Approved | 9 Dec 2026 |
| Approver | Yosia Alvin | Approved | 9 Dec 2026 |
