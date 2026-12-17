# AI-DLC Workflow State

## Project Info
- **Project Type**: Greenfield
- **Repo Model**: Single-repo with separate top-level directories per part (e.g. backend, frontend), so it can be split later (R-01, decided 2026-11-25)
- **Spec Placement**: `.kiro/specs/simplified-log-finder/` (config exists; requirements-first, feature)
- **Existing Stack**: Not applicable (greenfield). Existing log sources the finder will read: self-hosted Grafana / Loki, a database (engine TBD), Kubernetes pod logs. Environments UAT and RC only.
- **Target Architecture**: `design.md` drafted 2026-11-26: Go modular monolith + separate inference VM, PostgreSQL, Docker Compose on the internal server, REST/JSON + OpenAPI + Pact. Decided in Stage 2: hybrid thin layer over existing sources, input/output-agnostic, approach decided per source (G-01); hosted on an internal Soluix server/VM on the UAT/RC network (H-01); internal/local LLM producing structured filters only (L-01, L-03); deterministic simplified view (L-04); local accounts (H-03).
- **Tech Stack (H-04, confirmed by Developers, A-150)**: Backend Go + Echo. Frontend TypeScript, React, Vite, TanStack Router, TanStack Query, TanStack Virtual, Tailwind, shadcn/ui, lucide-react. Contract testing with PactFlow in backend, frontend and CI/CD.
- **Active Spec**: simplified-log-finder
- **Deck**: template `Simplified_Log_Finder_Inception_Update_Nov_2026.pptx` (unchanged); working deck `Simplified_Log_Finder_Inception_Update_Nov_2026_filled_v3.pptx` (edited by the user; tech stack slide added 2026-11-26, A-142); inputs in `aidlc-docs/inception/deck-update-inputs.md`
- **Session handoff**: `aidlc-docs/session-handoff.md` (verbatim prompts/responses and "Resume here"; commit and push before switching laptops)

## Reference Documents (available since 2026-11-25, commit `ac124f7`)
- `Ideation - Simple Log Finder.pdf` (19 pages; idea sheet, 24 chat requests, log screenshot)
- `Presenter's Deck - Investor's Team - Simplified Log Finder.pdf` (11 pages; whether it is the "AIDLC deck": `SRC-02`)
- `Reference AI DLC Workshop v3.pptx` (32 slides)
- Review and remaining gaps: `aidlc-docs/inception/reference-docs-review.md`
- Risk RK-001: PDFs appear to contain real identifiers; decided 2026-11-25 (`SEC-06` option 3): keep as is, repository stays private to the team (risk accepted); severity lowered 2026-11-25 because UAT/RC data is synthetic (`C-04`)
- Risk RK-002 (2026-11-25): Loki reachable without authentication (`G-04`); not verified (`C-08` = 2), working assumption until the Loki spike; open

## Inception Stage Mapping (brief §0.1 → AI-DLC workflow)

| Brief stage | Workflow equivalent | Status |
|---|---|---|
| 1 Context | Context building | Approved with corrections 2026-11-25 |
| 2 Discover | Requirements clarification (`stage2-questions.md` = requirements decision file) | **Approved 2026-11-25** (A-078) |
| 3 Specify | Phase 1 Requirements → `.kiro/specs/simplified-log-finder/requirements.md` | **Approved 2026-11-25** (A-085; A-084 behaviors accepted by approval, A-086) |
| 4 Design | Phase 2 Design → `_decisions-design.md`, then `design.md` | **Approved 2026-11-26** (A-116) |
| 5 Plan | Phase 3 Tasks / units of work | **Approved 2026-11-26** (A-136) |
| Human Review Gate | Full package approval before Construction | **Approved 2026-11-26** (A-144) |

## Phase Progress
- [x] Phase 0: Reverse Engineering (skipped: greenfield)
- [x] Stage 1: Context (approved with corrections 2026-11-25)
- [x] Stage 2: Discover (approved 2026-11-25, A-078)
  - [x] 2a. Actors, constraints, assumptions drafted (`inception/stage2-actors-constraints-assumptions.md`)
  - [x] 2b. Question file drafted (`inception/stage2-questions.md`)
  - [x] 2b+. Reference docs reviewed; questions added in section 11 (2026-11-25)
  - [x] 2c. Blocker questions answered by owners (2026-11-25: PM/BA in commit `5806546`, System Architect after it)
    - Fixed 2026-11-25: S-02 = BCAS; G-06 approver named; SEC-04 leftover text removed; due dates apply only to unanswered Blockers (A-058, user to confirm at approval)
    - Section 12 (C-01 to C-04) and all 14 Can-defer questions answered 2026-11-25 (audit A-059 to A-076). BCAS approver = Yosia Alvin (A-060); UAT/RC data synthetic (A-062)
    - Section 13 answered 2026-11-25: C-05 = 1 (X-004 resolved, A-079), C-07 = 1 (X-006 resolved, A-080), C-08 = 2 (G-04 is an unverified working assumption until the Loki spike; RK-002 open, A-081)
  - [x] 2d. Stage 2 approved (2026-11-25, A-078; A-058 due-date rule confirmed, A-082)
- [x] Phase 1 / Stage 3: Requirements (Specify)
  - [x] 1a. Decision input = answered `stage2-questions.md`
  - [x] 1b. requirements.md generated (2026-11-25: 31 requirements, 31 stories, 28 traced to real chats; validator: no format issues) and approved 2026-11-25 (A-085)
- [x] Phase 2 / Stage 4: Design (approved 2026-11-26, A-116)
  - [x] 2a. _decisions-design.md created (2026-11-25: DD-01..DD-26, 17 Blockers, 9 Can-defer; verification checklist V-01..V-11)
  - [x] 2b. _decisions-design.md completed by user (26 of 26 answered: A-088 to A-107, and A-108 to A-113 for DD-14, DD-20..DD-24 on 2026-11-26)
    - Answered: DD-01..DD-09 (commit `ec616d7`); DD-10..DD-13, DD-15..DD-19, DD-25, DD-26 (System Architect, 2026-11-25). All System Architect decisions are answered
    - Still blocking design.md: DD-20 secrets and Source_Binding storage (DevOps), DD-21 runtime/TLS/network (DevOps), DD-24 test layers (QA, Developers)
    - Can-defer open (recommended option used as an open working assumption if left empty): DD-14 (PM, BA), DD-22 (DevOps, Developers), DD-23 (PM, Developers)
    - Follow-ups carried into design.md: N-013 (DD-11 rules registry constraints and editor role), N-014 (DD-18 idle timeout 30 min is a proposal)
  - [x] 2c. design.md generated (2026-11-26, A-114) and approved (A-116; D4-01..D4-07 accepted, A-117)
  - [ ] 2d. Stage 4 technical verifications done: checklist V-01..V-11 in `_decisions-design.md` section 1 (Loki access path, Loki version/API, identifiers in lines, env-to-label mapping, X-Request-Id/traceparent, pod logs in Loki, Loki retention, DB engine/tables, FE/Mobile Grafana access, masked raw-log sample, Grafana MCP/Assistant). DB read-replica already confirmed absent (D-02); timing per DD-01
- [x] Phase 3 / Stage 5: Tasks (Plan) (approved 2026-11-26, A-136)
  - [x] 3a. _decisions-tasks.md created (2026-11-26: TD-01..TD-13, 7 Blockers; units U1–U6 proposed)
  - [x] 3b. _decisions-tasks.md completed by user (13 of 13, A-121 to A-133)
  - [x] 3c. tasks.md generated (2026-11-26, A-134; 6 waves, 15 tasks) and approved (A-136; D5-01..D5-06 accepted, A-137)
- [x] Human Review Gate (approved 2026-11-26, A-144; package: `aidlc-docs/inception/human-review-gate.md`)
- [ ] Construction (not started; unblocked by the gate; Wave 1 (U1) starts when the Developers confirm the stack, H-04; no application code written during Inception)

## Current Status
**Phase**: Construction. Wave 1 (U1) closed 9 Dec 2026; Wave 2 (U2) OPEN since 2026-12-17
**Status**: Human Review Gate approved 2026-11-26 (A-144). All five stages approved. Next: confirm the stack with the Developers (H-04), then run Wave 1 (U1) per `tasks.md`. Open gates: V-01 Loki access (before Wave 2), V-10 masked log sample (before Wave 3), D-03, retention values; human effort and confidence not yet recorded (N-028)
**Last Updated**: 2026-11-26 (gate approved)

### Checkpoint 2026-11-26 (before Construction)
- Construction is scheduled by the user for a few days later; nothing running. Resume at: confirm stack with Developers (H-04), then Wave 1 (U1).
- Draft deck for the future Construction progress update: `output-docs/Simplified_Log_Finder_Construction_Progress_DRAFT.pptx` (placeholders in [brackets]); decks v3 and v4 are in `output-docs/`.
- Open: N-028 (human-effort hours, confidence score), N-029 (draft deck not opened in PowerPoint).

### Rule (2026-11-26, A-149): side quests
- Files in `output-docs/` (Construction progress draft deck, UI mockup and flows, earlier decks) are side quests. They do not change the AI-DLC specs, decisions, gates or tasks. Resume Construction from `tasks.md` and `design.md` only.

### Update (A-150): H-04 closed
- The Developers confirmed the stack. Construction still NOT started (user instruction). Wave 1 (U1) can start once the items in N-031 are settled (D5-02 controls, CI system, proxy product, server and CA, outbound rules, PactFlow token, run method).

### Update (A-151): H-04 confirmed by William Tanardi, 12:35 PM on the day reported; spec wording updated. Construction not started. A message with the Wave 1 open items is drafted for the Developers (N-032); wait for their replies, then log them.

### Update (A-152 to A-155): Wave 1 answers
- Leads: BE Albert Rafer, FE Michael Christian. Repository: Yosia's GitHub repo (this repo); CI probably GitHub Actions (to confirm). PactFlow: Yosia Alvin's account for now. MVP runs on local laptops first (no proxy, no internal server).
- Needs a user decision (N-033): how "local first" changes B.2, TD-11 auto-deploy, D5-02 and Definition of Done item 4; spec not changed. Setup guide: `aidlc-docs/construction/local-setup-guide.md`. Construction not started.

### Update (A-156 to A-159): Construction STARTED (Wave 1, U1), laptop dev/test phase
- N-033 decided by the user: laptops only for this phase; spec amended (tasks.md v1.1 addendum, design.md 1.0b). Server information is re-verified after testing. Active: Wave 1, Group A (backend) first.

### Update (A-160 to A-164, N-035): Wave 1 first build iteration
- Group A (A.1, A.2) built and tested. Group B built in part (frontend shell, sign-in, accounts, access, audit screens; Compose; CI file). Smoke test with audit tamper detection passes on the laptop stack. Open: Source_Binding API and screens, Pact provider verification and publish, CI never run on GitHub. Wave 1 not complete; do not start Wave 2.

### Rule (A-165): keep manual setup and test steps current
- Each wave updates aidlc-docs/construction/manual-test-guide.md (setup, test cases with expected results, problems and fixes). Multi-laptop testing relies on it.

### Update (A-166, N-037): Wave 1 team test run
- QA ran the Wave 1 cases (22 from the guide plus 10 added): 32 passed after fixing TC-27 (Access page showed its form to a non-admin; UI only, server already returned 403). Guide now has TC-23 to TC-32 and problem P2. Wave 1 is still not complete (open items in N-035); do not start Wave 2. Open: N-037 (TC-03 and TC-13 evidence, hide admin links from non-admins).

### Update (A-167): CI first green run
- GitHub Actions run #3 passed on main. Remaining Wave 1 items: Pact provider verification and publish (needs PactFlow token), runbooks, N-037, Wave 1 close-out.

### Update (A-168): Runbook
- `construction/runbook.md` written; backup and scratch restore tested. Remaining Wave 1: Pact provider verification and publish (PactFlow token), N-037, rehearse restore over live data, Wave 1 close-out.

### Update (A-169, N-038): Pact provider verification
- Backend test replays the frontend pact (8 of 8 pass); CI job provider-verify added, not yet run on GitHub. Open: contract coverage for the remaining endpoints, publishing verification results to PactFlow, E2E tests, log-hygiene test, N-037, close-out.

### Update (A-172, N-039): Contract covers all Wave 1 endpoints
- 17 of 17 Pact interactions verified on the backend. Open: CI result for pact-verification job (A-171), npm audit findings (N-039), log-hygiene test, E2E tests, N-037, restore rehearsal, close-out.

### Update (A-173): Log-hygiene test
- CI run #8 green incl. PactFlow can-i-deploy. Log-hygiene test now covers all routes. Open for Wave 1: E2E tests, N-037, N-039, restore rehearsal, close-out.

### Update (A-174 to A-176): npm audit, cadence, parallel heads-up
- N-039: all 12 findings are dev tools only; accepted for laptop phase, upgrade before pilot. Standing rule A-175: each step ends with a Parallel heads-up. Cadence A-176 proposed.

### Update (A-177): E2E tests
- Playwright E2E (6 tests) pass locally; CI job e2e added, not yet run on GitHub. Open for Wave 1: confirm e2e CI, N-037, restore rehearsal, close-out.

### Update (A-178): N-037 closed
- Admin links are hidden from non-admins (session carries admin.access and admin.audit). Open for Wave 1: confirm CI e2e job, restore rehearsal, close-out.

### Update (A-179): Wave 1 close-out draft
- `construction/wave1-closeout.md` drafted. Open: CI e2e confirmation, restore rehearsal, owner and QA review, decisions in section 5. Do not start Wave 2.

### Update (A-162, A-174, A-176 decided)
- Setup commands kept (review before pilot). npm audit accepted (upgrade before pilot). Rule A-176: commit and push is flagged only when it is needed; otherwise optional for the user(s).

### Update (A-180, A-181): Restore rehearsal done
- Restore rehearsed on a throwaway stack (runbook 7a). Roll back and rotate secrets deferred. Wave 1 now waits only for review and sign-off by Albert, Michael and QA, then the user's approval (wave1-closeout.md section 7).

### Update (A-182): Wave 1 CLOSED 2026-12-09
- Four sign-offs in wave1-closeout.md (Albert Rafer, Michael Christian, Bimas Nugraha, Yosia Alvin). tasks A.1, A.2, B.1, B.2 marked done (laptop scope, v1.1). Next: Wave 2 (Loki spike and manual filters). Questions to answer first: aidlc-docs/construction/wave2-questions.md (W2-01 to W2-12). Do not start Wave 2 work before W2-01 to W2-03 are answered.

### Update (A-184 to A-188, N-040): Wave 2 questions answered (2026-12-16)
- V-01 and read-only approval answered. Four follow-ups in wave2-questions.md section E. Wave 2 can open once W2-13 (Loki address) is answered; Group D (frontend) does not depend on it. Due date 17 Dec 2026.

### Update (A-189, N-041): Wave 2 follow-ups reviewed (2026-12-16)
- Loki is reached through Grafana's data source proxy (needs decision W2-17 and design.md amendment). Group D can start; Group C spike waits on W2-17 and W2-18. See wave2-questions.md section F.

### Update (A-190, A-191, N-042): Wave 2 transport decided (2026-12-16)
- design.md 1.0c: Loki through Grafana's data source proxy with a Viewer service-account token per Environment. Wave 2 can open. Spike C.1 needs the UAT token from DevOps (W2-20).

### Update (A-192 to A-194): Wave 2 OPEN (2026-12-17)
- Gates closed: V-01, read-only access approval, V-07. Transport: Grafana data source proxy with a Viewer token per Environment for UAT and RC (design 1.0d). RK-002 accepted for the laptop phase. Group C lead Albert Rafer (backend/), Group D lead Michael Christian (frontend/), DevOps Hadi Septian, QA Bimas Nugraha. Open, not blocking the start: W2-20 UAT token (blocks only live Loki calls), W2-19 RC uid and token, W2-15 acceptance request.

### Update (A-195, A-196): Wave 2 parallel plan approved (2026-12-17)
- Plan: aidlc-docs/construction/wave2-parallel-plan.md (two laptops, or one laptop with worktrees, section 8). On branches, logs go to wave2-log-group-c.md and wave2-log-group-d.md; audit.md and aidlc-state.md are updated on main only.

### Update (N-047): Wave 2 status (2026-12-17)
- Backend steps 0 to 2 and frontend D.1 merged. Contract replay 25 of 36. Spike C.1 and the real connector wait for the UAT token (W2-20). Full list: aidlc-docs/construction/wave2-remaining.md.

### Update (A-197, A-198, N-048): Wave 2 close-out prepared (2026-12-18)
- PR #3 (wave2-backend) merged; CI run #24 on main green on all six jobs. Contract replay 36 of 36. C.2 and D.1 ticked in `tasks.md`; C.1 stays open: its live part moved to Wave 3 gates G3-1 and G3-2 (token W2-20 not delivered). Close-out draft: `construction/wave2-closeout.md`. Waiting for Bimas to run TC-34 to TC-39 and for the four sign-offs. Wave 2 is not yet marked closed.

### Update (A-199): Wave 2 CLOSED 2026-12-18
- Four sign-offs in wave2-closeout.md (Albert Rafer, Michael Christian, Bimas Nugraha, Yosia Alvin). TC-34 to TC-39 run by the team. Carried into Wave 3: G3-1 live Loki spike and UAT Source_Binding (needs W2-20 token), G3-2 QA acceptance on real Loki, G3-3 V-10 masked sample, G3-4 seeded "Transfer H2H" entry and W2-26. C.1 stays open in `tasks.md` until G3-1. Next: Wave 3 (U3 Simplified and raw view); do G3-1 before Group E starts the parser.
