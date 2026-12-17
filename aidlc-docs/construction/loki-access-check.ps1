# Loki access check (read-only). Run from a team laptop, in PowerShell:
#   .\loki-access-check.ps1 -BaseUrl "http://<loki-gateway-address>"
# It adds no token, no cookie and no password. It reads label names and sends ONE empty push, which writes nothing.
# Paste the whole output into aidlc-docs/construction/wave2-questions.md (W2-21 and W2-22). Never paste a token.
param(
  [Parameter(Mandatory = $true)][string]$BaseUrl,
  [string]$Name = "Loki"
)
$base = $BaseUrl.TrimEnd("/")
$u = [Uri]$base
Write-Host "== $Name check, $((Get-Date).ToString('yyyy-MM-dd HH:mm')) =="
try {
  $ips = [System.Net.Dns]::GetHostAddresses($u.Host) | ForEach-Object { $_.IPAddressToString }
  Write-Host "DNS $($u.Host): $($ips -join ', ')"
} catch { Write-Host "DNS $($u.Host): does NOT resolve from this machine"; return }

function Probe($label, [string[]]$curlArgs, [switch]$ShowBody) {
  $tmp = Join-Path $env:TEMP "loki_probe_body.txt"
  Remove-Item $tmp -ErrorAction SilentlyContinue
  $code = & curl.exe -s -m 20 -o $tmp -w "%{http_code}" @curlArgs 2>$null
  $note = ""
  if ($ShowBody -and (Test-Path $tmp)) {
    $b = (Get-Content $tmp -Raw -ErrorAction SilentlyContinue)
    if ($b) { $note = " " + ($b -replace "\s+", " ").Trim(); if ($note.Length -gt 300) { $note = $note.Substring(0, 300) + "..." } }
  }
  Write-Host ("{0,-42} HTTP {1}{2}" -f $label, $code, $note)
}

Probe "GET /ready"                          @("$base/ready")
Probe "GET /loki/api/v1/labels"             @("$base/loki/api/v1/labels") -ShowBody
Probe "GET /loki/api/v1/status/buildinfo"   @("$base/loki/api/v1/status/buildinfo") -ShowBody
Probe "POST empty push (writes nothing)"    @("-X", "POST", "-H", "Content-Type: application/json", "-d", '{"streams":[]}', "$base/loki/api/v1/push")
Probe "GET /loki/api/v1/delete (list only)" @("$base/loki/api/v1/delete")
Write-Host ""
Write-Host "How to read it:"
Write-Host " labels 200 with names        -> reading works with no login"
Write-Host " labels 401 or 403            -> a login or token is needed"
Write-Host " push 204                     -> ANYONE reaching this address can write fake log lines (tell DevOps)"
Write-Host " push 401, 403, 404, 405      -> writing is blocked"
Write-Host " delete 200 with a list       -> the delete API is reachable (tell DevOps)"
Write-Host " HTTP 000                     -> no route from this machine (timeout), not a Loki answer"
