# Manual setup and test guide (laptop phase)

For anyone trying the Simplified Log Finder from the beginning on their own laptop. Follow it top to bottom. It covers setup, first-run, a manual test script with expected results, reset, and fixes for problems already seen.

- Scope: Wave 1 (U1: sign-in, accounts, access, Source_Binding, audit). Each later wave adds its own section at the end. Keep this file current: whoever finishes a wave adds the new steps and test cases (AI-DLC rule A-165).
- Everything runs on your laptop. No server, no VPN, no TLS (tasks.md v1.1).
- Tool installs: `local-setup-guide.md` sections 1 to 5 (Git, Docker Desktop, Go, Node are optional except Docker and Git).
- Test data (accounts, `bcas`, placeholder Loki address) is local and disposable. Never use real passwords or tokens.

## 1. Get the code

```powershell
git clone https://github.com/yosia-sfi/simplified-log-finder.git
cd simplified-log-finder
git checkout <branch>        # the branch your lead names, for example wave1-u1-foundation
```

## 2. Create your private config file (once per laptop)

`deploy/finder.env` holds local passwords. It is git-ignored. Never commit it or paste it into chat.

**Windows (PowerShell)**, from the `deploy` folder:
```powershell
function rnd($n){ -join ((48..57)+(97..122) | Get-Random -Count $n | % {[char]$_}) }
@"
POSTGRES_DB=finder
POSTGRES_USER=finder
POSTGRES_PASSWORD=$(rnd 24)
APP_DB_PASSWORD=$(rnd 24)
FINDER_PORT=8090
FINDER_BOOTSTRAP_ADMIN_USER=admin
FINDER_BOOTSTRAP_ADMIN_PASSWORD=$(rnd 16)
FINDER_COOKIE_SECURE=false
"@ | Out-File -Encoding ascii finder.env
```

**macOS or Linux (bash)**, from the `deploy` folder:
```bash
cat > finder.env <<EOF
POSTGRES_DB=finder
POSTGRES_USER=finder
POSTGRES_PASSWORD=$(openssl rand -hex 12)
APP_DB_PASSWORD=$(openssl rand -hex 12)
FINDER_PORT=8090
FINDER_BOOTSTRAP_ADMIN_USER=admin
FINDER_BOOTSTRAP_ADMIN_PASSWORD=$(openssl rand -hex 8)
FINDER_COOKIE_SECURE=false
EOF
```

Check it. Every line needs a value after `=`, with no spaces around `=`:
- `POSTGRES_PASSWORD` and `APP_DB_PASSWORD`: not empty.
- `FINDER_BOOTSTRAP_ADMIN_PASSWORD`: at least 12 characters (16 from the snippets above).
- Your sign-in is `FINDER_BOOTSTRAP_ADMIN_USER` and `FINDER_BOOTSTRAP_ADMIN_PASSWORD`.

Do not edit the two database passwords after the first start. Postgres keeps the passwords it was created with (see Problems, P1).

## 3. Start the stack

Docker Desktop must be running. From `deploy`:
```powershell
docker compose --env-file finder.env up -d --build
docker compose --env-file finder.env ps
docker compose --env-file finder.env logs finder --tail 5
```
The first build takes several minutes. Expected: `finder` and `postgres` show `Up`; the log shows `first admin account created` and `listening`.

## 4. First-run setup (once per database)

Replace `admin` if you changed `FINDER_BOOTSTRAP_ADMIN_USER`:
```powershell
docker compose --env-file finder.env exec finder /finder project add bcas "BCAS" uat rc
docker compose --env-file finder.env exec finder /finder role add admin bcas access_admin
docker compose --env-file finder.env exec finder /finder role add admin - pm
docker compose --env-file finder.env exec finder /finder role add admin bcas business_admin
```
The last line (Wave 2) lets `admin` open the Identifier_Mapping screen. Search needs a source; until the real Loki is set up (Wave 3) the finder must be started with `FINDER_FAKE_SOURCE=1` to get dummy lines, and `deploy/docker-compose.yml` does not pass it yet.
Then open `http://127.0.0.1:8090` (or your `FINDER_PORT`) and sign in.

## 5. Manual test script (Wave 1)

Record the result of each case in section 7. "Private window" means a second browser profile or a private window, so two sessions are open at once.

| ID | Steps | Expected result |
|---|---|---|
| TC-01 | Open `http://127.0.0.1:8090/readyz` | `{"status":"ready"}` |
| TC-02 | Sign in with a wrong password | "Username or password is incorrect." The same message for an unknown username |
| TC-03 | Sign in as the admin on a **new** database (right after section 4, before TC-04). If the admin already has a grant, use `down -v` and redo sections 3 and 4 first | Page "Your access" says you have no Project access yet. The top bar has no Project switcher. The menu shows Search, Accounts, Access, Sources and Audit |
| TC-04 | Access: Project `bcas`, Environment `uat`, Account `admin`, Right "Search this Environment", Grant. Reload | "Access granted." The page lists BCAS: UAT. The top bar shows BCAS and UAT switchers |
| TC-05 | Accounts: add `tester1` with a short password, for example `short` | Refused (12 characters or more required) |
| TC-06 | Accounts: add `tester1` with a password of 12+ characters | `tester1` is listed as Active. Adding the same name again shows "That username is already taken." |
| TC-07 | Private window: sign in as `tester1` | Signs in. "No Project access yet" |
| TC-08 | As admin, Access: grant `tester1` bcas / `uat`. In the private window reload | `tester1` now sees only BCAS and UAT. No RC |
| TC-09 | As `tester1`, open Accounts | An error message (access denied). No list of accounts is shown |
| TC-10 | As admin, Access: revoke `tester1` bcas / `uat` (Revoke button). In the private window, reload | `tester1` is back to no access, on the next request |
| TC-11 | As admin, Accounts: Disable `tester1`. In the private window, reload any page | The window returns to the sign-in page |
| TC-12 | Sign in again as `tester1` | Refused: "This account is disabled." |
| TC-13 | Accounts: Enable `tester1`. In the private window sign in as `tester1` again | Status Active. Sign-in works again. Write down that you really signed in (the first test run only recorded the status change) |
| TC-14 | Sources: add a binding. Environment `uat`, Kind Loki, Endpoint `http://loki.example:3100`, Authentication Bearer token, Secret name `FINDER_LOKI_UAT_TOKEN`, Selectors `{}` | Binding listed as Disabled. Enable is greyed out |
| TC-15 | Sources: add another binding with Secret name `Bearer abc123` | Refused (a secret name must be a name, not the secret) |
| TC-16 | Sources: try an Endpoint with a password in it, `https://user:pw@loki.example` | Refused |
| TC-17 | Sources: enter the approver's account id and a lead name, Record approval, then Enable. Reload | Binding shows Enabled. The top bar shows `UAT` without "(not available)" |
| TC-18 | Sources: Disable the binding. Reload | Binding Disabled. Top bar shows "UAT (not available)" again |
| TC-19 | Audit page | Rows for sign-in success and failure, grant add and remove, user create and disable, binding create and update. Rows are numbered without gaps |
| TC-20 | Sign out, then press the browser Back button | You cannot see data. The sign-in page appears |
| TC-21 | From `deploy`: `docker compose --env-file finder.env exec finder /finder audit verify` | `audit chain OK (N rows)` |
| TC-22 | From `deploy`: `./smoke.ps1 -Tamper` (`pwsh ./smoke.ps1 -Tamper` on macOS or Linux) | Every line PASS, ending with "Smoke test passed" |
| TC-23 | Sign in with an empty username, then with an empty password | Refused cleanly (validation message or 401), no 500 error |
| TC-24 | Accounts: create a user with an 11-character password, then with exactly 12 | 11 refused; 12 accepted |
| TC-25 | As `tester1` (no admin role) call `GET /api/v1/admin/users` directly (see below) | HTTP 403 `access_denied`, no user data |
| TC-26 | Access: grant project `unknown_proj` / `uat`, then `bcas` / `prod` | Both refused with a clear error. No partial grant is created |
| TC-27 | As `tester1` open Access (`/admin/grants`), Sources (`/admin/bindings`) and Audit (`/audit`). Then send a grant change directly (script below) | All three pages show "You do not have access to this." and no form or data. The direct call returns HTTP 403 `access_denied` and no grant is created. Admin's Audit page shows an `access.denied` row for `tester1` |
| TC-28 | Sources: Selectors `{bad`, then Endpoint `ftp://loki.example` | "Selectors must be valid JSON." and "endpoint must be an http or https URL". Nothing saved |
| TC-29 | Sources: record approval with a non-existent approver id | Refused: "approver account does not exist". Binding stays unapproved |
| TC-30 | With admin holding uat and rc grants, uat binding enabled and no rc binding, look at the top bar | `UAT` available, `RC (not available)` |
| TC-31 | Run `DELETE FROM audit_event` as the `finder_app` database role | `permission denied for table audit_event` |
| TC-32 | Call `GET /api/v1/projects` and `GET /api/v1/audit` without a session cookie | HTTP 401 |
| TC-33 | Sign in as `tester1` (not an admin) with a grant. Look at the menu. Then type `/admin/grants` in the address bar | The menu shows only Search. No Accounts, Access, Sources or Audit links. The typed address still shows "You do not have access to this." (the server checks the role, the menu is only a convenience) |

### 5b. Manual test script (Wave 2, no real Loki needed)

Written from the contract and the browser tests. Bimas may adjust the exact wording. Cases that need a real source (lines found for a real transaction) wait for the Wave 3 gate G3-2.

| ID | Steps | Expected result |
|---|---|---|
| TC-34 | Sign in as `admin` (has `business_admin` on `bcas`). Look at the menu | An Identifiers link is shown |
| TC-35 | Sign in as `tester1` (no `business_admin`). Look at the menu, then type `/admin/identifiers` in the address bar | No Identifiers link. The typed address shows "You do not have access to this." |
| TC-36 | As `admin`, open Identifiers. Add an identifier type with an invalid pattern, for example `(` | The form refuses it and says the pattern is not valid. Nothing is saved |
| TC-37 | On the search screen, choose Environment `uat`, identifier type CIF, value `abc`, a time, then Search | The value is refused before any search runs, and the message names the expected format |
| TC-38 | Same screen, valid CIF `0000000001`, a vague time (only a time of day, no window), then Search | A confirmation shows the proposed window in WIB. No search runs until you confirm. Cancel runs nothing |
| TC-39 | Start the finder **without** `FINDER_FAKE_SOURCE=1` and with no enabled Source_Binding. Run a valid search with an exact time | The result names the Source that is not available or not set up. It is never shown as "nothing found" |

Direct API call for TC-25 and TC-27. Run in PowerShell on the laptop. Replace the password:

```powershell
$base = "http://127.0.0.1:8090"
$body = @{ username = "tester1"; password = "PUT-TESTER1-PASSWORD-HERE" } | ConvertTo-Json
$me = Invoke-RestMethod -Method Post -Uri "$base/api/v1/session" -Body $body -ContentType "application/json" -SessionVariable s
$grant = @{ user = $me.user.id; environment = "uat"; kind = "membership" } | ConvertTo-Json
try {
  Invoke-WebRequest -Method Put -Uri "$base/api/v1/admin/projects/bcas/grants" -Body $grant -ContentType "application/json" `
    -WebSession $s -Headers @{ "X-CSRF-Token" = $me.csrf_token } -UseBasicParsing | Out-Null
  "UNEXPECTED: grant succeeded. Security bug."
} catch { "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)" }
```
Expected: `HTTP 403` with `access_denied`. If the message says `csrf`, run it again. For TC-25 replace the request with `Invoke-WebRequest -Uri "$base/api/v1/admin/users" -WebSession $s`.

How to find an account id for TC-17 (a form field that asks for a name is planned): while signed in as admin, open `http://127.0.0.1:8090/api/v1/admin/users` in the browser and copy the `id` of the DevOps person's account. For this local test the admin's own id is fine. In real use the approver must be the DevOps person with their own account.

## 6. Reset, stop, clean up

```powershell
docker compose --env-file finder.env down        # stop, keep data
docker compose --env-file finder.env down -v     # stop and delete the local database (start again from section 3)
```
After `down -v` repeat section 4. Change the database passwords in `finder.env` only together with `down -v`.

## 7. Record your results

Copy this table into a message or an issue. One line per case. Add screenshots for any failure.

| Tester | Laptop OS | Branch and commit | Date | Cases passed | Cases failed (ID, what you saw) |
|---|---|---|---|---|---|
| | | | | | |

Known gaps (not failures): the Sources approval form asks for an account id; the Access form is plain text; the Audit table does not show who acted. Search arrives in Wave 2.

## Problems already seen and their fixes

| ID | What you see | Cause | Fix |
|---|---|---|---|
| P2 | A non-admin sees the empty Grant/Revoke form on Access (TC-27, found 2026-11) | The page ignored the 403 from the account list. The server already refused the change itself | Fixed in `frontend/src/pages/Grants.tsx`: shows "You do not have access to this." Rebuild with `up -d --build` |
| P1 | `password authentication failed for user "finder"` in `logs finder` | The database was first created with other (or empty) passwords | `down -v`, check `finder.env`, then `up -d --build` |
| P2 | `required variable APP_DB_PASSWORD is missing a value` or the same for `POSTGRES_PASSWORD` | `finder.env` missing or copied from the empty example | Create `finder.env` as in section 2 |
| P3 | `error: FINDER_BOOTSTRAP_ADMIN_PASSWORD needs at least 12 characters` | Admin password too short | Set 12+ characters in `finder.env`, then `up -d` (no `-v` needed if no account exists yet) |
| P4 | `service "finder" is not running` when running `exec` | The finder container stopped at start | `logs finder --tail 30`, match the error with this table |
| P5 | `port is already allocated` or the page does not open | Another app uses 8090 or 5432 | Change `FINDER_PORT` or `POSTGRES_PORT` in `finder.env`, `up -d`; open that port |
| P6 | `project add` says the project exists | Already created | Ignore; continue |
| P7 | Sign-in always fails after you changed the admin password in `finder.env` | The admin account already exists; the file value is ignored | Use the old password, or `down -v` and start clean |
| P8 | Sources page says "Choose a Project first" | The admin has no grant, so no Project is selected | Do TC-04 |
| P9 | Top bar still shows "(not available)" after Enable | Page cache | Reload. (Fixed in code after the first Wave 1 build: rebuild with `up -d --build`) |

If you see something not listed, send the last 30 lines of `docker compose --env-file finder.env logs finder` (remove passwords) and a screenshot to the team chat.

Day-to-day start, stop, backup and restore commands: see `runbook.md` in this folder.

## 8. Automated browser tests (optional, needs Node 22)
They click through the real site the way a person would (sign-in, accounts, access, Sources, audit, Back button after sign-out). They create their own accounts with unique names, so you can run them on your stack as often as you like.
```powershell
cd frontend
npm ci                                  # once
npx playwright install chromium         # once, downloads about 150 MB
$env:E2E_ADMIN_USER = "admin"           # FINDER_BOOTSTRAP_ADMIN_USER from deploy/finder.env
$env:E2E_ADMIN_PASSWORD = "<your admin password>"   # never commit or paste it into chat
npm run test:e2e
```
The stack must be running with first-run setup done (section 4, including `role add admin - pm`). Expected: `6 passed`. After a failure, open the report with `npx playwright show-report`. CI runs the same tests on every push (job `e2e`).

Each run leaves one account named `e2e-<number>` (password in `frontend/e2e/u1.e2e.ts`, test data only) and a few Source_Binding rows for `uat` that stay disabled. Disable the accounts on Accounts when you are done. Do not run these tests against a stack that real users share.
