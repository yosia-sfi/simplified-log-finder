# Local laptop setup guide (MVP runs on laptops first)

Status: DRAFT for Wave 1 (U1). Based on the user decision A-155 (run on local laptops until fine-tuned; no reverse proxy or internal server for now). Windows 10/11 steps. If a laptop is macOS or Linux, tell the AI and a separate section will be added.

What this guide does and does not cover:
- It prepares each laptop with the tools the approved stack needs (Go, Node, Docker, Git, GitHub CLI).
- The project folders (`/backend`, `/frontend`, `/deploy`, `/fixtures`) are created by Wave 1 tasks A.1, B.1 and B.2. Until those tasks are done, section 6 cannot be run. The exact commands will be confirmed by the runbook in `/deploy` when it exists.
- Use only synthetic or masked data on laptops (fixtures). Do not copy real client logs to a laptop.

## 1. Before you start (each laptop)

| Check | How |
|---|---|
| Windows 10 (64-bit, 2004 or later) or Windows 11 | `winver` |
| Administrator rights on the laptop | Needed to install Docker Desktop and WSL |
| Hardware virtualization is on | Task Manager, Performance, CPU: "Virtualization: Enabled". If disabled, enable it in the BIOS |
| Free disk | At least 20 GB free (Docker images and PostgreSQL data) |
| Memory | 16 GB RAM recommended (Docker Desktop plus the Go and Node tools); 8 GB may work but will be slow |
| Network | Internet access for downloads. For Wave 2 the laptop also needs a route to the BCAS UAT Loki (VPN or office network); not needed now |

## 2. Install the tools

Open **PowerShell as Administrator** and run the lines one at a time. Accept the licence prompts.

```powershell
winget install --id Git.Git -e
winget install --id GitHub.cli -e
winget install --id GoLang.Go -e
winget install --id OpenJS.NodeJS.LTS -e
winget install --id Docker.DockerDesktop -e
winget install --id Microsoft.VisualStudioCode -e   # optional editor
```

If `winget` is not found, install "App Installer" from the Microsoft Store, then repeat.

Install the Windows Subsystem for Linux (needed by Docker Desktop):

```powershell
wsl --install
```

Restart the laptop when asked.

## 3. Start Docker Desktop

1. Start **Docker Desktop** from the Start menu and accept the terms.
2. Open Settings, General: make sure **Use the WSL 2 based engine** is ticked.
3. Wait until the whale icon says Docker is running.

## 4. Verify the tools

Open a **new** PowerShell window (so the new PATH is loaded) and run:

```powershell
git --version
gh --version
go version
node --version
npm --version
docker --version
docker compose version
docker run --rm hello-world
```

Every command must print a version or a "Hello from Docker!" message. If one fails, see section 8.

## 5. Get the code

```powershell
git config --global user.name  "Your Name"
git config --global user.email "your.name@company.example"
git config --global core.autocrlf input
gh auth login          # choose GitHub.com, HTTPS, log in with the browser
cd C:\Projects          # or any folder without spaces in its path
gh repo clone <OWNER>/<REPO>      # the repository Yosia Alvin owns; ask Yosia for the exact name
cd <REPO>
git checkout -b <your-name>/wave1-setup-check
```

Rules for everyone:
- Work on a branch; do not push directly to `main`.
- Never commit secrets (tokens, passwords, `finder.env`). The repository will ignore `finder.env`; check with `git status` before every commit.

## 6. Run the project (confirmed on a Windows laptop in Wave 1)

**The full step-by-step setup, the manual test script and the fixes for problems already seen are in `manual-test-guide.md` (same folder). Use that file first.** The commands below are a short reference.

The backend, PostgreSQL and the smoke test were run this way. The frontend is built inside Docker, so Node.js on the laptop is optional.

Start the stack (Docker Desktop must be running):
```powershell
cd deploy
copy finder.env.example finder.env
# Edit finder.env: set POSTGRES_PASSWORD, APP_DB_PASSWORD (two different values),
# FINDER_BOOTSTRAP_ADMIN_USER and FINDER_BOOTSTRAP_ADMIN_PASSWORD (12 characters or more).
# Local values only. finder.env is git-ignored. Never commit it.
docker compose --env-file finder.env up -d --build
docker compose --env-file finder.env ps        # finder and postgres should be running
docker compose --env-file finder.env logs -f finder   # Ctrl+C to stop following
```
The finder listens on `http://127.0.0.1:8090` (change `FINDER_PORT` if that port is taken). Check `http://127.0.0.1:8090/readyz`.

Create the first Project and give the first admin its roles (once per database):
```powershell
docker compose --env-file finder.env exec finder /finder project add bcas "BCAS" uat rc
docker compose --env-file finder.env exec finder /finder role add <admin-username> bcas access_admin
docker compose --env-file finder.env exec finder /finder role add <admin-username> - pm
```

Smoke test (any OS with PowerShell; on macOS or Linux use `pwsh`):
```powershell
./smoke.ps1            # sign-in, access, disable, audit chain
./smoke.ps1 -Tamper    # also edits an audit row, expects the check to fail, then restores it
```

Backend tests without Docker (needs Go):
```powershell
cd backend
go vet ./...
go test ./...
```

Frontend checks without installing Node (uses Docker):
```powershell
docker run --rm -v "${PWD}/frontend:/app" -w /app node:22-alpine sh -c "npm install && npm run typecheck && npm run test:pact"
```

Stop and clean up:
```powershell
docker compose --env-file finder.env down        # stop, keep data
docker compose --env-file finder.env down -v     # stop and delete the local database
```
TLS and a reverse proxy are not used on laptops, so the session cookie is not marked Secure (`FINDER_COOKIE_SECURE=false`).

Verify the audit chain at any time: `docker compose --env-file finder.env exec finder /finder audit verify`.
## 7. Shared accounts and secrets

| Item | Decision so far | Rule |
|---|---|---|
| Repository | The repository of Yosia Alvin on GitHub (A-153) | Add each developer as a collaborator or member; ask Yosia |
| PactFlow | Yosia Alvin's account and workspace for now (A-154) | The PactFlow token goes into GitHub repository secrets and your local environment only; never into files in the repository. Move to a shared team workspace later so the work does not depend on one person |
| CI | GitHub Actions on the same repository (inferred from A-153; to confirm) | Build and test on every pull request; no auto-deploy while the app only runs on laptops (see N-033) |

Suggested secret names (to confirm in task B.2): `PACT_BROKER_BASE_URL`, `PACT_BROKER_TOKEN`.

## 8. Troubleshooting

| Symptom | Likely cause and fix |
|---|---|
| `winget` not recognized | Install "App Installer" from the Microsoft Store |
| Docker Desktop says "WSL 2 installation is incomplete" | Run `wsl --install` again, restart, then start Docker Desktop |
| "Virtualization is disabled" | Enable virtualization (Intel VT-x / AMD-V) in the BIOS |
| `go` or `node` not recognized after install | Close PowerShell and open a new window; if still missing, restart the laptop |
| Port already in use when starting Compose | Stop the other program or change the port in `finder.env` |
| Shell scripts fail with strange characters | Line endings: run `git config --global core.autocrlf input`, then re-clone |
| `docker compose` very slow or out of memory | Docker Desktop, Settings, Resources: raise memory to 4 GB or more; close other heavy programs |

## 9. Per-laptop checklist

| Laptop / person | Tools installed | Versions verified | `hello-world` OK | Repo cloned | Access to repo and PactFlow | Notes |
|---|---|---|---|---|---|---|
| [name] | [ ] | [ ] | [ ] | [ ] | [ ] | |

## 10. Not needed yet

Reverse proxy and TLS (A-155), container registry, the internal server, the inference VM (Wave 5), and the route to the BCAS Loki (Wave 2).
