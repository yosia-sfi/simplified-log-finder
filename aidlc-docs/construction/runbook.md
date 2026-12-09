# Runbook (laptop phase)
Day-to-day commands for the Simplified Log Finder stack on a laptop. Setup from zero is in `manual-test-guide.md`. Tool installs are in `local-setup-guide.md`.

Run every command from the `deploy` folder in PowerShell, with Docker Desktop running. Examples use Windows paths. On macOS or Linux, use `/` in paths.

## 1. Start
```powershell
docker compose --env-file finder.env up -d --build
docker compose --env-file finder.env ps
```
Expected: `finder` and `postgres` show `Up`, and `postgres` shows `(healthy)`. Open `http://127.0.0.1:8090/readyz`. It returns `{"status":"ready"}`.
Use `--build` after you pull new code. Without new code you can leave it out.

## 2. Stop
```powershell
docker compose --env-file finder.env down
```
This stops the stack and keeps all data (the `pgdata` volume). Start again with section 1.
**Never add `-v` unless you want to delete the database.** `down -v` removes every account, grant, binding and audit row.

## 3. Check it is healthy
```powershell
docker compose --env-file finder.env ps
docker compose --env-file finder.env logs finder --tail 20
```
Expected: no `error` lines. Passwords and tokens must never appear in the logs. If you see one, stop and tell the lead.

## 4. Verify the audit chain
```powershell
docker compose --env-file finder.env exec finder /finder audit verify
```
Expected: `audit chain OK (N rows)`. If it prints a broken row number, the audit log was changed or damaged. Stop, keep the database as it is, and report the row number. Do not run `down -v`.

## 5. Back up the database
```powershell
New-Item -ItemType Directory -Force ..\backups | Out-Null
docker compose --env-file finder.env exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --format=custom -f /tmp/finder.dump'
docker compose --env-file finder.env cp postgres:/tmp/finder.dump ..\backups\finder-$(Get-Date -Format yyyyMMdd-HHmm).dump
docker compose --env-file finder.env exec -T postgres rm /tmp/finder.dump
```
Expected: a new `.dump` file in the `backups` folder at the repo root (about 50 KB on a small test database). The folder is git-ignored. A backup holds password hashes and audit rows, so do not email it or commit it. Test data only in this phase.
Do not use `pg_dump ... > file` in PowerShell. Windows PowerShell re-encodes the output and damages the file.

## 6. Check that a backup can be restored (safe, uses a scratch database)
This does not touch your real data. It restores the live database into a temporary database `scratch`, counts the audit rows in both, then deletes `scratch`.
```powershell
docker compose --env-file finder.env exec -T postgres sh -c 'createdb -U "$POSTGRES_USER" scratch && pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --format=custom -f /tmp/f.dump && pg_restore -U "$POSTGRES_USER" -d scratch --no-owner /tmp/f.dump; echo restore-exit=$?; psql -U "$POSTGRES_USER" -d scratch -Atc "select count(*) from audit_event"; psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Atc "select count(*) from audit_event"; dropdb -U "$POSTGRES_USER" scratch; rm -f /tmp/f.dump'
```
Expected: `restore-exit=0`, then the same number twice. If `createdb` says `scratch` already exists, run `dropdb` for it first (see Problems R1).

## 7. Restore a backup over the real database (replaces all current data)
Rehearsed end to end on a throwaway stack on 2026-12-09 (section 7a). Practise it there first and never on data you care about. The restore stops the app, so people are signed out of searches in progress.
1. Stop the app, keep Postgres: `docker compose --env-file finder.env stop finder`
2. Copy the dump in: `docker compose --env-file finder.env cp ..\backups\<file>.dump postgres:/tmp/restore.dump`
3. Replace the database: `docker compose --env-file finder.env exec -T postgres sh -c 'dropdb -U "$POSTGRES_USER" "$POSTGRES_DB" && createdb -U "$POSTGRES_USER" "$POSTGRES_DB" && pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner /tmp/restore.dump'`
4. Start the app: `docker compose --env-file finder.env start finder`
5. Check: section 4 (`audit chain OK`), then sign in and run TC-04 and TC-19 from the manual test guide.
If step 5 fails because the app cannot write the audit log, the grants for the restricted `finder_app` role were not restored. Report it: the fix belongs in the migration, not in a hand edit. In the rehearsal the restricted role stayed restricted after the restore (`permission denied for table audit_event`), so this was not needed.

## 7a. Rehearse the restore on a throwaway stack (about 15 minutes)
This starts a second, separate stack next to your real one. It has its own project name (`rehearsal`), ports (8091 and 5433) and database volume, so your real data is not touched. Everything is deleted at the end. Run it from the `deploy` folder.

1. Make a private file `rehearsal.env` (git-ignored because it ends in `.env`). Use your own random values:
```powershell
function rnd($n){ -join ((48..57)+(97..122) | Get-Random -Count $n | % {[char]$_}) }
@"
POSTGRES_DB=finder
POSTGRES_USER=finder
POSTGRES_PASSWORD=$(rnd 24)
APP_DB_PASSWORD=$(rnd 24)
POSTGRES_PORT=5433
FINDER_PORT=8091
FINDER_BOOTSTRAP_ADMIN_USER=admin
FINDER_BOOTSTRAP_ADMIN_PASSWORD=$(rnd 16)
FINDER_COOKIE_SECURE=false
"@ | Out-File -Encoding ascii rehearsal.env
```
2. Start it and do the first-run setup. Use `-p rehearsal` in every command:
```powershell
docker compose -p rehearsal --env-file rehearsal.env up -d --build
docker compose -p rehearsal --env-file rehearsal.env exec -T finder /finder project add bcas "BCAS" uat rc
docker compose -p rehearsal --env-file rehearsal.env exec -T finder /finder role add admin bcas access_admin
docker compose -p rehearsal --env-file rehearsal.env exec -T finder /finder role add admin - pm
```
3. Open `http://127.0.0.1:8091`, sign in with the admin name and password from `rehearsal.env`, and create an account `before-backup` (any 12+ character password). Note the row count: `docker compose -p rehearsal --env-file rehearsal.env exec finder /finder audit verify` prints `audit chain OK (N rows)`.
4. Back up (section 5, adding `-p rehearsal`), saving into `..\backups\`.
5. Create a second account `after-backup` in the browser. This is the change the restore must undo.
6. Restore with the commands from section 7, each with `-p rehearsal --env-file rehearsal.env`.
7. Check all of these:
   - `audit verify` prints `audit chain OK` with the same N as in step 3.
   - Accounts shows `before-backup` and no `after-backup`.
   - You can sign in again and create a new account (this writes an audit row).
   - `audit verify` still says OK, now with N+1 rows or more.
8. Delete everything:
```powershell
docker compose -p rehearsal --env-file rehearsal.env down -v
Remove-Item rehearsal.env
```
Never run `down -v` without `-p rehearsal` in this section. Without it you would delete your real stack.

Result on 2026-12-09 (run by the AI on a Windows laptop): 24 audit rows at backup, 26 after the extra changes, 24 after the restore, `audit chain OK` before and after a new write, restricted role still refused, admin sign-in worked.

## 8. Reset to empty (deletes everything)
```powershell
docker compose --env-file finder.env down -v
```
Then repeat sections 3 and 4 of `manual-test-guide.md`.

## Problems
| ID | What you see | Cause | Fix |
|---|---|---|---|
| R1 | `database "scratch" already exists` | An earlier check was interrupted | `docker compose --env-file finder.env exec -T postgres sh -c 'dropdb -U "$POSTGRES_USER" scratch'` |
| R2 | PowerShell shows a red `NativeCommandError` for a harmless `NOTICE` | PowerShell treats text on the error stream as an error | Ignore it if the command still printed its result |
