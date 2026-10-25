<#
.SYNOPSIS
  End-to-end smoke test for the Shipyard local stack (Windows PowerShell 5.1+ / pwsh).

.DESCRIPTION
  Two modes:

  **Infra-only (default)** — use when only Docker Compose is expected to be running.
    - Optionally runs `docker compose up -d` (unless -SkipCompose).
    - Verifies TCP connectivity to compose-backed services:
        mongo :27017, redis :6379, postgres :5432, minio :9000
    - Probes API GET /health at :8088; warns if down (does not fail).
    - Prints a checklist for starting daemon, API, and frontend manually.

  **Full (-Full)** — use when binaries/processes should already be up.
    - Everything in infra-only, plus required checks:
        API GET http://127.0.0.1:8088/health
        Daemon hooks GET http://127.0.0.1:9100/health
        Daemon gRPC TCP :50051
    - If SHIPYARD_DEV_AUTH=1, also GET /v1/templates with Bearer dev
      (token from $env:SHIPYARD_DEV_TOKEN, default literal "dev" — not a secret).

.PARAMETER SkipCompose
  Skip `docker compose up -d` (assume infra is already running).

.PARAMETER Full
  Require API, hooks, and gRPC in addition to compose infra.

.PARAMETER RetrySeconds
  Max seconds to retry each check (default 60).

.EXAMPLE
  .\scripts\smoke.ps1

.EXAMPLE
  .\scripts\smoke.ps1 -SkipCompose -Full
#>
[CmdletBinding()]
param(
    [switch]$SkipCompose,
    [switch]$Full,
    [int]$RetrySeconds = 60
)

$ErrorActionPreference = 'Stop'

# --- repo root (scripts/ is one level below root) ---
$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path

# --- result tracking ---
$script:Checks = [System.Collections.Generic.List[object]]::new()

function Add-Check {
    param(
        [Parameter(Mandatory)][string]$Name,
        [Parameter(Mandatory)][string]$Target,
        [Parameter(Mandatory)][bool]$Passed,
        [Parameter(Mandatory)][bool]$Required,
        [string]$Detail = ''
    )
    $script:Checks.Add([pscustomobject]@{
            Name     = $Name
            Target   = $Target
            Passed   = $Passed
            Required = $Required
            Detail   = $Detail
        })
}

function Write-Step([string]$Message) {
    Write-Host "==> $Message" -ForegroundColor Cyan
}

function Test-TcpPort {
    param(
        [string]$HostName = '127.0.0.1',
        [Parameter(Mandatory)][int]$Port,
        [int]$TimeoutMs = 2000
    )
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $connect = $client.BeginConnect($HostName, $Port, $null, $null)
        $waited = $connect.AsyncWaitHandle.WaitOne($TimeoutMs, $false)
        if (-not $waited) {
            return $false
        }
        $client.EndConnect($connect)
        return $client.Connected
    }
    catch {
        return $false
    }
    finally {
        if ($client) { $client.Close() }
    }
}

function Wait-TcpPort {
    param(
        [Parameter(Mandatory)][string]$Name,
        [Parameter(Mandatory)][int]$Port,
        [Parameter(Mandatory)][bool]$Required,
        [string]$HostName = '127.0.0.1'
    )
    $deadline = (Get-Date).AddSeconds($RetrySeconds)
    $ok = $false
    while ((Get-Date) -lt $deadline) {
        if (Test-TcpPort -HostName $HostName -Port $Port) {
            $ok = $true
            break
        }
        Start-Sleep -Seconds 2
    }
    $target = "${HostName}:$Port"
    Add-Check -Name $Name -Target $target -Passed $ok -Required $Required -Detail $(if ($ok) { 'TCP open' } else { 'TCP closed / timeout' })
    return $ok
}

function Wait-HttpOk {
    param(
        [Parameter(Mandatory)][string]$Name,
        [Parameter(Mandatory)][string]$Url,
        [Parameter(Mandatory)][bool]$Required,
        [hashtable]$Headers = @{}
    )
    $deadline = (Get-Date).AddSeconds($RetrySeconds)
    $ok = $false
    $detail = 'no response'
    while ((Get-Date) -lt $deadline) {
        try {
            $params = @{
                Uri             = $Url
                Method          = 'GET'
                UseBasicParsing = $true
                TimeoutSec      = 5
            }
            if ($Headers.Count -gt 0) {
                $params['Headers'] = $Headers
            }
            $resp = Invoke-WebRequest @params
            if ($resp.StatusCode -ge 200 -and $resp.StatusCode -lt 300) {
                $ok = $true
                $detail = "HTTP $($resp.StatusCode)"
                break
            }
            $detail = "HTTP $($resp.StatusCode)"
        }
        catch {
            $detail = $_.Exception.Message
        }
        Start-Sleep -Seconds 2
    }
    Add-Check -Name $Name -Target $Url -Passed $ok -Required $Required -Detail $detail
    return $ok
}

function Print-StartupChecklist {
    Write-Host ''
    Write-Host '--- Manual stack checklist (infra-only mode) ---' -ForegroundColor Yellow
    Write-Host @"
  From repo root ($RepoRoot):

  1. Build binaries (src/cmd layout; or: make build):
       go build -o bin\shipyard-api.exe .\src\cmd\shipyard-api
       go build -o bin\shipyard-daemon.exe .\src\cmd\shipyard-daemon

  2. Daemon (gRPC :50051, hooks :9100):
       `$env:SHIPYARD_MOCK_AGENTS = '1'
       `$env:SHIPYARD_DAEMON_GRPC = '127.0.0.1:50051'
       `$env:SHIPYARD_PREVIEW_URL = 'http://127.0.0.1:3000'
       `$env:SHIPYARD_WORK_DIR = '`$PWD\workspace'
       .\bin\shipyard-daemon.exe

  3. API (:8088):
       `$env:SHIPYARD_DEV_AUTH = '1'
       `$env:SHIPYARD_MEMORY_STORE = '1'
       `$env:SHIPYARD_DAEMON_ADDR = '127.0.0.1:50051'
       `$env:SHIPYARD_HOOKS_ADDR = 'http://127.0.0.1:9100'
       .\bin\shipyard-api.exe

  4. Dashboard (:3100):
       cd frontend; npm install; npm run dev

  5. Optional preview app (:3000):
       cd templates\nextjs-postgres; npm install; npm run dev

  Re-run with -Full after processes are up:
       .\scripts\smoke.ps1 -SkipCompose -Full
"@
    Write-Host ''
}

# --- main ---
Write-Step "Shipyard smoke test (mode: $(if ($Full) { 'Full' } else { 'Infra-only' }))"
Write-Step "Repo root: $RepoRoot"

if (-not $SkipCompose) {
    Write-Step 'Starting Docker Compose infra (docker compose up -d)'
    Push-Location $RepoRoot
    try {
        & docker compose up -d
        if ($LASTEXITCODE -ne 0) {
            throw "docker compose up -d failed with exit code $LASTEXITCODE"
        }
    }
    finally {
        Pop-Location
    }
}
else {
    Write-Step 'Skipping docker compose (-SkipCompose)'
}

Write-Step 'Checking compose TCP ports'
Wait-TcpPort -Name 'MongoDB' -Port 27017 -Required $true | Out-Null
Wait-TcpPort -Name 'Redis' -Port 6379 -Required $true | Out-Null
Wait-TcpPort -Name 'Postgres' -Port 5432 -Required $true | Out-Null
Wait-TcpPort -Name 'MinIO' -Port 9000 -Required $true | Out-Null

if ($Full) {
    # Full mode expects processes already up (built from src/cmd → bin/).
    $apiBin = Join-Path $RepoRoot 'bin\shipyard-api.exe'
    $daemonBin = Join-Path $RepoRoot 'bin\shipyard-daemon.exe'
    $apiBinOk = Test-Path -LiteralPath $apiBin
    $daemonBinOk = Test-Path -LiteralPath $daemonBin
    Add-Check -Name 'API binary' -Target $apiBin -Passed $apiBinOk -Required $false `
        -Detail $(if ($apiBinOk) { 'present' } else { 'missing — go build -o bin\shipyard-api.exe .\src\cmd\shipyard-api' })
    Add-Check -Name 'Daemon binary' -Target $daemonBin -Passed $daemonBinOk -Required $false `
        -Detail $(if ($daemonBinOk) { 'present' } else { 'missing — go build -o bin\shipyard-daemon.exe .\src\cmd\shipyard-daemon' })

    Write-Step 'Full mode: checking API, hooks, and daemon gRPC'
    Wait-HttpOk -Name 'API health' -Url 'http://127.0.0.1:8088/health' -Required $true | Out-Null
    Wait-HttpOk -Name 'Daemon hooks health' -Url 'http://127.0.0.1:9100/health' -Required $true | Out-Null
    Wait-TcpPort -Name 'Daemon gRPC' -Port 50051 -Required $true | Out-Null

    if ($env:SHIPYARD_DEV_AUTH -eq '1') {
        $devToken = if ($env:SHIPYARD_DEV_TOKEN) { $env:SHIPYARD_DEV_TOKEN } else { 'dev' }
        Write-Step 'SHIPYARD_DEV_AUTH=1: checking GET /v1/templates'
        Wait-HttpOk `
            -Name 'API templates (dev auth)' `
            -Url 'http://127.0.0.1:8088/v1/templates' `
            -Required $false `
            -Headers @{ Authorization = "Bearer $devToken" } | Out-Null
    }
    else {
        Write-Host '    (skip /v1/templates - set SHIPYARD_DEV_AUTH=1 to probe authenticated endpoint)' -ForegroundColor DarkGray
    }
}
else {
    Write-Step 'Infra-only: probing API health (warn only)'
    $apiOk = Wait-HttpOk -Name 'API health (optional)' -Url 'http://127.0.0.1:8088/health' -Required $false
    if (-not $apiOk) {
        Write-Host '    WARN: API not reachable on :8088 - expected until shipyard-api is started' -ForegroundColor Yellow
    }
    Print-StartupChecklist
}

# --- summary ---
Write-Host ''
Write-Host '=== SMOKE SUMMARY ===' -ForegroundColor Cyan
$failRequired = 0
foreach ($c in $script:Checks) {
    $status = if ($c.Passed) { 'PASS' } else { 'FAIL' }
    $req = if ($c.Required) { 'required' } else { 'optional' }
    $color = if ($c.Passed) { 'Green' } elseif ($c.Required) { 'Red' } else { 'Yellow' }
    Write-Host ("  [{0}] {1} ({2}) - {3}" -f $status, $c.Name, $c.Target, $c.Detail) -ForegroundColor $color
    Write-Host ("         [{0}]" -f $req) -ForegroundColor DarkGray
    if (-not $c.Passed -and $c.Required) {
        $failRequired++
    }
}

$passed = @($script:Checks | Where-Object { $_.Passed }).Count
$total = $script:Checks.Count
Write-Host ''
if ($failRequired -eq 0) {
    Write-Host ("RESULT: PASS ({0}/{1} checks OK)" -f $passed, $total) -ForegroundColor Green
    exit 0
}

Write-Host ("RESULT: FAIL ({0} required check(s) failed; {1}/{2} OK)" -f $failRequired, $passed, $total) -ForegroundColor Red
exit 1
