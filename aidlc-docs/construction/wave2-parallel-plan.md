# Wave 2 parallel plan: backend and frontend on two laptops

Status: **APPROVED by Yosia Alvin, 2026-12-17 (A-195).** Includes a single-laptop contingency (section 8).
For: Albert Rafer (Group C, backend) and Michael Christian (Group D, frontend), and the AI session each of them runs on their own laptop.
Source: `tasks.md` Wave 2 (C.1, C.2, D.1) and its "Rule for files"; `design.md` 1.0d (API Contract table around line 350, Error Handling table around line 530); `wave2-questions.md`.

**How to start an AI session on your laptop:** open the repository in Kiro on your branch and say: *"Read `aidlc-docs/construction/wave2-parallel-plan.md`. I am Group C"* (or *Group D*) *"Follow section 1 and my section."* If one person does both groups on one laptop, say instead: *"I am doing both groups on one laptop. Follow section 1 and section 8."*

---

## 1. Rules for both groups

### 1.1 Who owns which files
| Owner | Files | The other group may |
|---|---|---|
| Group C (Albert) | `backend/` including `backend/openapi/finder.yaml` and `backend/internal/api/pact_test.go` (provider states); `design.md` amendments from the spike | Read only. Ask Albert for any API change |
| Group D (Michael) | `frontend/`, `deploy/`, `fixtures/`, `.github/workflows/ci.yml` | Read only. Ask Michael for any CI or Compose change |
| Nobody on a branch | `aidlc-docs/aidlc-state.md`, `aidlc-docs/audit.md`, `aidlc-docs/construction/manual-test-guide.md` | These are updated on `main` after each merge, so two branches never edit them at once |
| Each group, own lines only | `tasks.md`: Albert ticks C.1 and C.2, Michael ticks D.1 | |

### 1.2 Logs during the wave
Each group's AI writes its log to its own file instead of `audit.md`, so the two branches never conflict:
- Group C: `aidlc-docs/construction/wave2-log-group-c.md`
- Group D: `aidlc-docs/construction/wave2-log-group-d.md`

Same format as `audit.md` (user input, what the AI did, decisions). New manual test cases go into the same log file. After each merge, the content is copied into `audit.md` and `manual-test-guide.md` on `main`.

### 1.3 Branches, CI and merging
1. Each person works on a branch: `wave2-backend` (Albert), `wave2-frontend` (Michael).
2. **Open a draft pull request on the first day.** CI runs on pull requests, not on plain branch pushes. A draft PR gives you CI on every push.
3. A PR merges only when CI is green. To merge the second branch after the first: `git fetch origin`, `git rebase origin/main`, run the tests again, push, wait for green, merge.
4. **Merge order.** After step 0 and step 1 below, **either branch can merge first**. Before step 1 is merged, the frontend PR cannot be green, because `provider-verify` replays the frontend's new contract against a backend that does not have the endpoints yet. That red result is expected, not a bug.
5. Pushing and merging is the user's choice (rule A-176), except: push when the other person needs your change, **and push your branch at the end of every working day.** If a laptop becomes unavailable, the other person (or the single-laptop mode in section 8) can then take the work over from GitHub.

### 1.4 The contract is the meeting point
The frontend and backend agree through two files: the Pact contract written by the frontend tests, and `backend/openapi/finder.yaml`. Any new request, field, error code or provider state is agreed between Albert and Michael **before** either writes code for it. CI's `provider-verify` job catches anything that was not agreed.

---

## 2. Step 0 (both, about half a day, before coding): agree the Wave 2 contract
Albert drafts, Michael reviews. Use `design.md` API Contract and Error Handling tables as the starting point.

| Endpoint | Purpose |
|---|---|
| `POST /api/v1/projects/{p}/filters/validate` | Validate manual filters, return warnings or `422 invalid_filter` |
| `POST /api/v1/projects/{p}/searches` | Run a confirmed search: lines, window in WIB, sources, `more_available`, `nothing_found`, `partial` |
| `GET/POST/PATCH /api/v1/admin/projects/{p}/identifiers` | Identifier_Mapping screen |
| Error codes | `409 confirmation_required`, `422 window_required`, `422 window_too_large`, `422 invalid_filter`, `403 access_denied` |

Write down together:
1. Request and response shapes for each endpoint (names, types, which fields are optional).
2. **Provider state names** the frontend tests will use, for example `"alice is signed in with uat granted"`, `"Loki returns 3 lines for the search"`, `"Loki returns nothing"`, `"Loki times out"`. Albert implements each one in `pact_test.go` with a fake connector, so the contract never needs a real Loki.
3. How the RQ-05 E2E test gets data. `tasks.md` says "against a Pact-mocked backend". **Open point for the two of you:** confirm that, or propose a fixture connector in the stack. Record the choice in both logs.

## 3. Step 1 (Albert, first small PR, aim for 1 to 2 days)
- OpenAPI entries for the agreed endpoints.
- Handlers that return the agreed shapes using a **fake connector** (no Loki), plus the provider states from step 0.
- Merge to `main` as soon as CI is green. From then on Michael's contract can be verified, and either branch can merge first.

---

## 4. Group C brief: Albert Rafer, backend (`wave2-backend`)

### Set up your laptop
```powershell
git checkout main
git pull
git switch -c wave2-backend
cd backend
go test ./...            # must be green before you start
```
Docker Desktop running. `deploy/finder.env` exists (see `manual-test-guide.md` section 2).

### The Grafana token (W2-20)
When Hadi sends it privately, put it **only** in your git-ignored `deploy/finder.env` as `BCAS_UAT_GRAFANA_TOKEN=...`. Never in code, chat, logs or a commit. Check with `git status` that `finder.env` never appears.
For the stack to see it, `deploy/docker-compose.yml` must pass the variable to the finder container. That file belongs to Group D: ask Michael to add one line, or agree that you add it in your PR.

### Work, in this order
| Order | Work | Needs the token? |
|---|---|---|
| 1 | Step 0 and step 1 above | No |
| 2 | C.2 without Loki: Filter_Set model and validator, WIB and UTC conversion, window rules (exact ±5 min, approximate ±30 min, vague needs confirmation, maximum 24 h, never beyond 7 days retention), template registry with binding injection and escaped values, binding guard, search API with confirmation, result cap 500, nothing found, partial, Identifier_Mapping API. **Test first:** properties P-a, P-d, P-e, P-f (see `design.md` Correctness Properties) | No |
| 3 | C.1 spike: from your laptop, call UAT Loki through the Grafana proxy (`design.md` 1.0c): labels, label values, `query_range` with `limit` and `direction`, line filters for CIF. Decide the multi-value query form. Record results and amend `design.md` with a versioned change entry. Collect the V-04 label list | **Yes** |
| 4 | Loki connector: read-only, bearer token from the env var named in the Source_Binding, 30 s timeout, at most 2 concurrent searches, retention message, Grafana proxy path | Yes, for the live check |

### Done for Group C
`go test ./...` green including the new properties; `provider-verify` green against Michael's contract; log-hygiene test still green (it covers new routes automatically); spike results recorded and `design.md` amended; your log file complete.

---

## 5. Group D brief: Michael Christian, frontend (`wave2-frontend`)

### Set up your laptop
```powershell
git checkout main
git pull
git switch -c wave2-frontend
cd frontend
npm ci
npx playwright install chromium
npm run typecheck
npm run test:pact        # must be green before you start
```
Docker Desktop running, for the existing screens and the Wave 1 browser tests. You do **not** need the Grafana token.

### Work, in this order
| Order | Work |
|---|---|
| 1 | Step 0 with Albert |
| 2 | Pact consumer tests for the agreed search endpoints, using the agreed provider state names. Your contract will be red in `provider-verify` until Albert's step 1 is on `main` (expected) |
| 3 | D.1: filter chips (time, Environment, identifier type and one or more values, feature, error code); confirmation of vague windows; window shown in WIB; results list with TanStack Virtual; "nothing found", partial and over-limit states; Identifier_Mapping screen for the business-configuration role |
| 4 | E2E for the RQ-05 path, using the data source agreed in step 0 |

### Done for Group D
`npm run typecheck`, `npm run test:pact`, `npm run build` green; the Wave 1 browser tests still pass; the RQ-05 E2E passes; `provider-verify` green once Albert's endpoints are on `main`; your log file complete.

---

## 6. People outside the two groups
| Who | What | Link |
|---|---|---|
| Hadi Septian | W2-20 UAT token to Albert (private channel), then W2-19 RC uid and token | `wave2-questions.md` section J |
| Bimas Nugraha and the BA | W2-15: term for "Transfer", expected service, one UAT transfer within 7 days before the acceptance run | `wave2-questions.md` section J |
| Yosia Alvin | Approve or change this plan; after each merge, copy the group log into `audit.md` and new test cases into `manual-test-guide.md` (or ask the AI on `main` to do it) | This file |

## 7. Wave 2 close-out
When both branches are merged and W2-15 is answered: Bimas runs the RQ-05 acceptance against BCAS UAT, then the AI on `main` writes `wave2-closeout.md` in the Wave 1 format for sign-off by Albert, Michael, Bimas and Yosia.

---

## 8. Contingency: everything on one laptop
Use this if only one laptop (or one person) is available, from the start or in the middle of the wave. Nothing in sections 1 to 7 changes: the same two branches, the same ownership, the same two log files. That way the work can be split back onto two laptops at any time.

### 8.1 Two branches side by side with git worktrees
A worktree is a second folder from the same clone, with its own branch checked out. You never have to switch branches or stash work. Tested on this repository with git 2.56 on Windows.
```powershell
cd C:\Project\simplified-log-finder
git switch main
git pull
# Branches do not exist yet:
git worktree add -b wave2-backend  ..\slf-wave2-backend  main
git worktree add -b wave2-frontend ..\slf-wave2-frontend main
# Branches already pushed by someone else (taking over their work):
#   git fetch origin
#   git worktree add ..\slf-wave2-backend  wave2-backend
#   git worktree add ..\slf-wave2-frontend wave2-frontend
```
Then, once per folder:
| Folder | Do this once |
|---|---|
| `..\slf-wave2-backend` | Copy `deploy\finder.env` from the main folder (it is git-ignored, so the worktree has none). Put the Grafana token only here. `cd backend; go test ./...` |
| `..\slf-wave2-frontend` | Copy `deploy\finder.env`. `cd frontend; npm ci; npx playwright install chromium; npm run test:pact` |

Open each folder as its own workspace in Kiro when you work on that group. Remove the folders after both branches are merged: `git worktree remove ..\slf-wave2-backend` (and the same for frontend).

### 8.2 Running the stack from two folders
Both folders use the same Compose project name, so two stacks would overwrite each other. Run the stack **from one folder at a time**, or give the second one its own name and ports, as in the restore rehearsal (`runbook.md` section 7a):
- In that folder's `deploy\finder.env`: `FINDER_PORT=8092` and `POSTGRES_PORT=5434`.
- Use `-p wave2fe` in every Compose command there, for example `docker compose -p wave2fe --env-file finder.env up -d --build`.
- Never run `down -v` without the `-p` you meant.

### 8.3 Checking the contract across the two folders
The backend test reads the contract from its own folder's `frontend\pacts`, which is the old one. To verify the frontend's new contract before either branch is merged:
```powershell
cd ..\slf-wave2-frontend\frontend;  npm run test:pact
cd ..\..\slf-wave2-backend\backend
$env:FINDER_PACT_FILE = (Resolve-Path ..\..\slf-wave2-frontend\frontend\pacts\finder-frontend-finder-backend.json)
go test ./internal/api -run TestProviderVerifiesFrontendPact -v
Remove-Item Env:FINDER_PACT_FILE
```

### 8.4 Order of work for one person
| Order | Folder | Work |
|---|---|---|
| 1 | backend | Step 0: write the agreed contract into `finder.yaml` (no second person to review, so read it once more against `design.md`) |
| 2 | backend | Step 1: endpoints with the fake connector and provider states. PR, CI green, merge |
| 3 | frontend | Rebase on `main`. Pact consumer tests, then D.1 screens |
| 4 | backend | C.2 search logic and properties (rebase first if step 3 changed the contract) |
| 5 | backend | C.1 spike and the Loki connector, when the token has arrived |
| 6 | frontend | RQ-05 E2E. Each branch: PR, CI green, merge, in either order |
Steps 3 and 4 can swap. Before each step, run 8.3 so the two sides never drift apart.

### 8.5 Simpler fallback: one branch
If splitting back to two laptops will never be needed, one branch `wave2` with both groups' work and one pull request is also fine. Keep the two log files anyway, so the close-out can show which work belongs to C.1, C.2 and D.1.

### 8.6 Switching modes in the middle of the wave
| From | To | How |
|---|---|---|
| Two laptops | One laptop | The leaving person pushes their branch (rule 1.3.5). The remaining person runs the "already pushed" commands in 8.1 and continues |
| One laptop | Two laptops | Push both branches. The new person clones and runs `git switch wave2-frontend` (or backend), copies their own `finder.env`, and follows section 4 or 5 |
