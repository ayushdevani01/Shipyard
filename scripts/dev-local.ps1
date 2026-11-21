param([switch]$GitHubAuth)
$ErrorActionPreference = 'Stop'
$shipyardRoot = Split-Path -Parent $PSScriptRoot
$shipyardLogDir = Join-Path $shipyardRoot '.shipyard\logs'
$shipyardGitHubValues = @{}
if ($GitHubAuth) {
    $shipyardGitHubEnv = Join-Path $shipyardRoot '.shipyard\github.env'
    if (-not (Test-Path -LiteralPath $shipyardGitHubEnv)) { throw 'Run node scripts/setup-github.mjs to register the GitHub Apps first.' }
    foreach ($shipyardEnvLine in (Get-Content -LiteralPath $shipyardGitHubEnv)) {
        if ($shipyardEnvLine -match '^((?:GITHUB_(?:OAUTH|IMPORT|PUBLISH)_[A-Z_]+)|SHIPYARD_(?:SESSION_SECRET|AES_KEY))=(.*)$') { $shipyardGitHubValues[$Matches[1]] = $Matches[2] }
    }
}
New-Item -ItemType Directory -Path $shipyardLogDir -Force | Out-Null
New-Item -ItemType Directory -Path (Join-Path $shipyardRoot 'bin') -Force | Out-Null

foreach ($shipyardPort in @(3100,8088,8089,50051)) {
    if (Get-NetTCPConnection -LocalPort $shipyardPort -State Listen -ErrorAction SilentlyContinue) {
        throw "Port $shipyardPort is already in use. Stop the existing local Shipyard services before starting another stack."
    }
}
Push-Location $shipyardRoot
try {
    & (Join-Path $PSScriptRoot 'import-cento.ps1')
    node (Join-Path $PSScriptRoot 'build-starter-previews.mjs') (Join-Path $shipyardRoot 'templates') --if-missing
    if ($LASTEXITCODE -ne 0) { throw 'Starter previews could not be built.' }
    $shipyardToolDir = Join-Path $PSScriptRoot 'opencode'
    $shipyardBinary = Join-Path $shipyardToolDir 'node_modules\@opencode\cli\bin\opencode.exe'
    $shipyardVersion = if (Test-Path -LiteralPath $shipyardBinary) { (& $shipyardBinary --version).Trim() } else { '' }
    if ($shipyardVersion -ne '2.1.4') {
        Push-Location $shipyardToolDir
        try { npm install --no-audit --no-fund; if ($LASTEXITCODE -ne 0) { throw 'OpenCode install failed' } } finally { Pop-Location }
    }
    go build -o bin/shipyard-api-local.exe ./src/cmd/shipyard-api
    if ($LASTEXITCODE -ne 0) { throw 'API build failed' }
    go build -o bin/shipyard-daemon-local.exe ./src/cmd/shipyard-daemon
    if ($LASTEXITCODE -ne 0) { throw 'Daemon build failed' }
    $env:SHIPYARD_MEMORY_STORE = '1'
    $env:SHIPYARD_LOCAL_STATE = Join-Path $shipyardRoot '.shipyard\local-state.json'
    if ($GitHubAuth) { $env:SHIPYARD_LOCAL_STATE = Join-Path $shipyardRoot '.shipyard\github-local-state.json' }
    $env:SHIPYARD_MICROVM_BACKEND = 'fake'
    $env:SHIPYARD_DEPLOY_MODE = 'fake'
    $env:SHIPYARD_DEV_AUTH = '1'
    $env:SHIPYARD_LOCAL_DEMO = '1' # Loopback-only app login bypass, NOT a simulated agent.
    if ($GitHubAuth) { $env:SHIPYARD_DEV_AUTH = '0'; $env:SHIPYARD_LOCAL_DEMO = '0' }
    $env:SHIPYARD_MOCK_AGENTS = '0'
    $env:SHIPYARD_FREE_MODELS_ONLY = '1'
    $env:SHIPYARD_OPENCODE_REQUIRE_V2 = '1'
    $env:SHIPYARD_VALIDATE_SELECTION = '1'
    $env:SHIPYARD_APP_URL = 'http://127.0.0.1:3100'
    $env:SHIPYARD_API_ADDR = '127.0.0.1:8088'
    $env:SHIPYARD_DAEMON_ADDR = '127.0.0.1:50051'
    $env:SHIPYARD_DAEMON_GRPC = '127.0.0.1:50051'
    $env:SHIPYARD_HOOKS_LISTEN = '127.0.0.1:9100'
    $env:SHIPYARD_HOOKS_ADDR = 'http://127.0.0.1:9100'
    $env:SHIPYARD_PREVIEW_ADDR = '127.0.0.1:8089'
    $env:SHIPYARD_PREVIEW_PUBLIC_URL = 'http://127.0.0.1:8089'
    $env:OPENCODE_SERVE_URL = ''
    $env:OPENCODE_SERVE_PORT = ''
    $env:SHIPYARD_OPENCODE_BIN = $shipyardBinary
    $env:SHIPYARD_LOCAL_WORKSPACES = '1'
    $env:SHIPYARD_WORK_DIR = Join-Path $shipyardRoot 'workspace'
    $env:SHIPYARD_WORKSPACE_ROOT = $env:SHIPYARD_WORK_DIR
    $env:SHIPYARD_API_INTERNAL_URL = 'http://127.0.0.1:8088'
    $env:NEXT_PUBLIC_API_URL = '/api'
    $shipyardOriginalControlEnv = @{}
    foreach ($shipyardVariable in (Get-ChildItem Env: | Where-Object { $_.Name -match '^(GITHUB_|GH_)|^SHIPYARD_(SESSION_SECRET|AES_KEY)$' })) {
        $shipyardOriginalControlEnv[$shipyardVariable.Name] = $shipyardVariable.Value
        [Environment]::SetEnvironmentVariable($shipyardVariable.Name, $null, 'Process')
    }
    try {
        $shipyardDaemon = Start-Process -FilePath (Join-Path $shipyardRoot 'bin\shipyard-daemon-local.exe') -WorkingDirectory $shipyardRoot -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $shipyardLogDir 'daemon.out.log') -RedirectStandardError (Join-Path $shipyardLogDir 'daemon.err.log')
        $shipyardNode = (Get-Command node.exe).Source
        $shipyardUI = Start-Process -FilePath $shipyardNode -ArgumentList @('node_modules\next\dist\bin\next','dev','--hostname','127.0.0.1','--port','3100') -WorkingDirectory (Join-Path $shipyardRoot 'frontend') -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $shipyardLogDir 'ui.out.log') -RedirectStandardError (Join-Path $shipyardLogDir 'ui.err.log')
        foreach ($shipyardKey in $shipyardOriginalControlEnv.Keys) { [Environment]::SetEnvironmentVariable($shipyardKey, $shipyardOriginalControlEnv[$shipyardKey], 'Process') }
        foreach ($shipyardKey in $shipyardGitHubValues.Keys) { [Environment]::SetEnvironmentVariable($shipyardKey, $shipyardGitHubValues[$shipyardKey], 'Process') }
        $shipyardAPI = Start-Process -FilePath (Join-Path $shipyardRoot 'bin\shipyard-api-local.exe') -WorkingDirectory $shipyardRoot -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $shipyardLogDir 'api.out.log') -RedirectStandardError (Join-Path $shipyardLogDir 'api.err.log')
    } finally {
        foreach ($shipyardKey in $shipyardGitHubValues.Keys) { [Environment]::SetEnvironmentVariable($shipyardKey, $null, 'Process') }
        foreach ($shipyardKey in $shipyardOriginalControlEnv.Keys) { [Environment]::SetEnvironmentVariable($shipyardKey, $shipyardOriginalControlEnv[$shipyardKey], 'Process') }
    }
    Write-Host "Local Shipyard: http://127.0.0.1:3100 (GitHub sign-in: $GitHubAuth, real OpenCode, free-only)"
    Write-Host "PIDs: API $($shipyardAPI.Id), daemon $($shipyardDaemon.Id), UI $($shipyardUI.Id). Logs: $shipyardLogDir"
} finally { Pop-Location }
