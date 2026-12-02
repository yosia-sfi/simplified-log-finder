# Smoke test for the laptop stack (U1). Run from the deploy folder after `docker compose --env-file finder.env up -d`.
#   ./smoke.ps1            checks sign-in, access, disable, audit chain
#   ./smoke.ps1 -Tamper    also edits an audit row, expects verification to fail, then restores it
# Works on Windows PowerShell 5.1 and PowerShell 7 (Windows, macOS, Linux).
param([switch]$Tamper)
$ErrorActionPreference = 'Continue'
$envFile = Join-Path $PSScriptRoot 'finder.env'
$cfg = @{}
Get-Content $envFile | Where-Object { $_ -match '^[A-Z_]+=' } | ForEach-Object { $k, $v = $_ -split '=', 2; $cfg[$k] = $v }
$port = if ($cfg.FINDER_PORT) { $cfg.FINDER_PORT } else { '8090' }
$base = "http://127.0.0.1:$port"
$compose = @('compose', '--env-file', $envFile, '-f', (Join-Path $PSScriptRoot 'docker-compose.yml'))
$fails = 0
function Check($name, $ok) { if ($ok) { Write-Host "PASS  $name" } else { Write-Host "FAIL  $name" -ForegroundColor Red; $script:fails++ } }

function Call($method, $path, $body, $session, $csrf) {
  $h = @{}; if ($csrf) { $h['X-CSRF-Token'] = $csrf }
  $p = @{ Uri = "$base$path"; Method = $method; Headers = $h; WebSession = $session; SkipHttpErrorCheck = $true; ContentType = 'application/json' }
  if ($body) { $p.Body = ($body | ConvertTo-Json) }
  if ($PSVersionTable.PSVersion.Major -lt 7) {
    $p.Remove('SkipHttpErrorCheck')
    try { $r = Invoke-WebRequest @p -UseBasicParsing } catch { $resp = $_.Exception.Response; $j = $null; try { $j = $_.ErrorDetails.Message | ConvertFrom-Json } catch {}; return [pscustomobject]@{ Status = [int]$resp.StatusCode; Json = $j } }
  } else { $r = Invoke-WebRequest @p }
  $j = $null; if ($r.Content) { try { $j = $r.Content | ConvertFrom-Json } catch {} }
  [pscustomobject]@{ Status = [int]$r.StatusCode; Json = $j }
}

$r = Call GET '/readyz'; Check 'readyz is ready' ($r.Status -eq 200)
try { $page = Invoke-WebRequest "$base/admin/users" -UseBasicParsing; Check 'the web app is served (client route falls back to index.html)' ($page.Content -match 'id="root"') } catch { Check 'the web app is served' $false }

# project, admin role (CLI, as owner)
& docker @compose exec -T finder /finder project add smoke 'Smoke Project' uat 2>&1 | Out-Null
& docker @compose exec -T finder /finder role add $cfg.FINDER_BOOTSTRAP_ADMIN_USER smoke access_admin 2>&1 | Out-Null
& docker @compose exec -T finder /finder role add $cfg.FINDER_BOOTSTRAP_ADMIN_USER - pm 2>&1 | Out-Null

$adm = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$r = Call POST '/api/v1/session' @{ username = $cfg.FINDER_BOOTSTRAP_ADMIN_USER; password = $cfg.FINDER_BOOTSTRAP_ADMIN_PASSWORD } $adm
Check 'admin signs in' ($r.Status -eq 200)
$acsrf = $r.Json.csrf_token

$bad = Call POST '/api/v1/session' @{ username = 'nobody'; password = 'wrong-password-xx' } (New-Object Microsoft.PowerShell.Commands.WebRequestSession)
Check 'wrong credentials give a generic 401' ($bad.Status -eq 401 -and $bad.Json.error.code -eq 'invalid_credentials')

$name = 'smoke' + (Get-Random -Maximum 99999)
$pw = 'smoke-password-' + (Get-Random -Maximum 99999)
$r = Call POST '/api/v1/admin/users' @{ username = $name; password = $pw } $adm $acsrf
Check 'admin creates an account' ($r.Status -eq 201)
$uid = $r.Json.id

$usr = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$r = Call POST '/api/v1/session' @{ username = $name; password = $pw } $usr
Check 'new user signs in with no projects' ($r.Status -eq 200 -and @($r.Json.projects).Count -eq 0)
$r = Call GET '/api/v1/projects/smoke/environments' $null $usr
Check 'user without grant is denied with no content' ($r.Status -eq 403)

$r = Call PUT '/api/v1/admin/projects/smoke/grants' @{ user = $uid; environment = 'uat'; kind = 'membership' } $adm $acsrf
Check 'admin grants UAT' ($r.Status -eq 204)
$r = Call GET '/api/v1/projects/smoke/environments' $null $usr
Check 'user sees UAT on the next request' ($r.Status -eq 200 -and $r.Json[0].name -eq 'uat')

$r = Call PATCH "/api/v1/admin/users/$uid" @{ disabled = $true } $adm $acsrf
Check 'admin disables the account' ($r.Status -eq 204)
$r = Call GET '/api/v1/session' $null $usr
Check 'disabled account is signed out on the next request' ($r.Status -eq 401)

# Source_Binding: stays disabled until DevOps and a lead approve (Req 5.6)
$r = Call POST '/api/v1/admin/projects/smoke/bindings' @{ environment = 'uat'; kind = 'loki'; endpoint = 'http://loki.invalid:3100'; auth_type = 'bearer'; secret_ref = 'FINDER_LOKI_SMOKE_TOKEN'; selectors = @{ namespace = 'smoke' }; limits = @{} } $adm $acsrf
Check 'admin adds a disabled binding' ($r.Status -eq 201 -and -not $r.Json.enabled)
$bid = $r.Json.id
$r = Call PATCH "/api/v1/admin/projects/smoke/bindings/$bid" @{ enabled = $true } $adm $acsrf
Check 'binding cannot be enabled without approval' ($r.Status -eq 422)
$r = Call POST '/api/v1/admin/projects/smoke/bindings' @{ environment = 'uat'; kind = 'loki'; endpoint = 'http://loki.invalid:3100'; auth_type = 'bearer'; secret_ref = 'Bearer abc.def.ghi' } $adm $acsrf
Check 'a secret value in secret_ref is refused' ($r.Status -eq 422)
$r = Call PATCH "/api/v1/admin/projects/smoke/bindings/$bid" @{ approved_by_devops = $uid; approved_by_lead = 'Albert Rafer'; enabled = $true } $adm $acsrf
Check 'approved binding can be enabled' ($r.Status -eq 200 -and $r.Json.enabled)
$r = Call PATCH "/api/v1/admin/projects/smoke/bindings/$bid" @{ enabled = $false } $adm $acsrf
Check 'binding can be disabled again' ($r.Status -eq 200 -and -not $r.Json.enabled)

$r = Call GET '/api/v1/audit' $null $adm
$acts = @($r.Json | ForEach-Object { $_.action })
Check 'audit holds sign-in failure, grant and disable' (($acts -contains 'signin.failure') -and ($acts -contains 'grant.add') -and ($acts -contains 'user.set_disabled'))

$out = & docker @compose exec -T finder /finder audit verify 2>&1 | Out-String
Check "audit verify passes on a clean chain ($($out.Trim()))" ($out -match 'chain OK')

if ($Tamper) {
  $db = $cfg.POSTGRES_DB; if (-not $db) { $db = 'finder' }; $dbu = $cfg.POSTGRES_USER; if (-not $dbu) { $dbu = 'finder' }
  $sql = { param($q) & docker @compose exec -T postgres psql -U $dbu -d $db -v ON_ERROR_STOP=1 -c $q 2>&1 | Out-Null }
  & $sql 'ALTER TABLE audit_event DISABLE TRIGGER audit_event_no_update_delete; UPDATE audit_event SET action = ''tampered'' WHERE seq = 1; ALTER TABLE audit_event ENABLE TRIGGER audit_event_no_update_delete;'
  $out = & docker @compose exec -T finder /finder audit verify 2>&1 | Out-String
  Check "audit verify reports the first broken row after an edit ($($out.Trim()))" ($out -match 'BROKEN at seq 1')
  # restore the original action so the chain verifies again
  $orig = 'user.bootstrap'
  & $sql "ALTER TABLE audit_event DISABLE TRIGGER audit_event_no_update_delete; UPDATE audit_event SET action = '$orig' WHERE seq = 1; ALTER TABLE audit_event ENABLE TRIGGER audit_event_no_update_delete;"
  $out = & docker @compose exec -T finder /finder audit verify 2>&1 | Out-String
  Check 'audit chain verifies again after the edit is reverted' ($out -match 'chain OK')
}

if ($fails -gt 0) { Write-Host "$fails check(s) failed" -ForegroundColor Red; exit 1 }
Write-Host 'Smoke test passed'
