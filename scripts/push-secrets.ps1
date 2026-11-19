# Builds the production env files from the local .env and stores them in AWS SSM
# Parameter Store (SecureString). Nothing secret is printed.
#
# Generated once and then reused (so sessions and encrypted data survive re-runs):
# session secret, AES master key, Mongo and Postgres passwords -> /shipyard/gen
param(
    [string]$Domain = 'ship-yard.page',
    [string]$Region = 'us-east-1',
    # Override the key paths from .env (they often point at another machine).
    [string]$ImportKeyFile,
    [string]$PublishKeyFile,
    # Keep the local daemon instead of per-project Fargate tasks.
    [switch]$NoFargate
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$env:AWS_REGION = $Region

# --- read local .env ---------------------------------------------------------
$local = @{}
foreach ($line in Get-Content (Join-Path $root '.env')) {
    $t = $line.Trim()
    if ($t -eq '' -or $t.StartsWith('#')) { continue }
    $k, $v = $t -split '=', 2
    if ($null -ne $v) { $local[$k.Trim()] = $v.Trim().Trim('"').Trim("'") }
}
$required = 'GITHUB_OAUTH_CLIENT_ID', 'GITHUB_OAUTH_CLIENT_SECRET'
$missing = $required | Where-Object { [string]::IsNullOrWhiteSpace($local[$_]) }
if ($missing) { throw "Missing in .env: $($missing -join ', ')" }

# Returns the resolved path, or $null when the file is not on this machine.
function Resolve-KeyFile([string]$p) {
    if ([string]::IsNullOrWhiteSpace($p)) { return $null }
    if (Test-Path -LiteralPath $p) { return (Resolve-Path -LiteralPath $p).Path }
    $rel = Join-Path $root $p
    if (Test-Path -LiteralPath $rel) { return (Resolve-Path -LiteralPath $rel).Path }
    return $null
}

# A repository App is enabled only when all of its values and its key are present.
function Get-AppBlock([string]$prefix, [string]$overrideKey, [string]$keyPath) {
    $names = 'APP_ID', 'CLIENT_ID', 'CLIENT_SECRET', 'SLUG'
    $incomplete = $names | Where-Object { [string]::IsNullOrWhiteSpace($local["${prefix}_$_"]) }
    $keyFile = Resolve-KeyFile $(if ($overrideKey) { $overrideKey } else { $local["${prefix}_PRIVATE_KEY_FILE"] })
    if ($incomplete -or -not $keyFile) {
        Write-Warning "$prefix disabled: $(if ($incomplete) { "missing $($incomplete -join ', ')" } else { 'private key file not found (pass -' + $(if ($prefix -eq 'GITHUB_IMPORT') { 'ImportKeyFile' } else { 'PublishKeyFile' }) + ')' })"
        return @{ Env = ''; Key = $null }
    }
    $kind = $prefix.Split('_')[1].ToLower()
    $text = "${prefix}_APP_ID=$($local["${prefix}_APP_ID"])`n" +
            "${prefix}_CLIENT_ID=$($local["${prefix}_CLIENT_ID"])`n" +
            "${prefix}_CLIENT_SECRET=$($local["${prefix}_CLIENT_SECRET"])`n" +
            "${prefix}_SLUG=$($local["${prefix}_SLUG"])`n" +
            "${prefix}_PRIVATE_KEY_FILE=/etc/shipyard/keys/github-$kind.pem"
    return @{ Env = $text; Key = $keyFile }
}
$importApp  = Get-AppBlock 'GITHUB_IMPORT'  $ImportKeyFile  $null
$publishApp = Get-AppBlock 'GITHUB_PUBLISH' $PublishKeyFile $null

# --- SSM helpers -------------------------------------------------------------
function Put-Param([string]$name, [string]$value) {
    if ([Text.Encoding]::UTF8.GetByteCount($value) -gt 4000) { throw "$name exceeds 4 KB SSM standard limit" }
    $tmp = Join-Path $env:TEMP ("ssm-" + [guid]::NewGuid().ToString('N'))
    try {
        [IO.File]::WriteAllText($tmp, $value, (New-Object Text.UTF8Encoding($false)))
        aws ssm put-parameter --region $Region --name $name --type SecureString --overwrite --value "file://$($tmp -replace '\\','/')" | Out-Null
        if ($LASTEXITCODE -ne 0) { throw "put-parameter failed for $name" }
    } finally { Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue }
}
function Get-Param([string]$name) {
    # PowerShell 5.1 turns native stderr into a terminating error under Stop.
    $prev = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $out = aws ssm get-parameter --region $Region --with-decryption --name $name --query Parameter.Value --output text 2>$null
        if ($LASTEXITCODE -ne 0) { return $null }
        return $out
    } finally { $ErrorActionPreference = $prev }
}
function New-Hex([int]$bytes) {
    $b = New-Object byte[] $bytes
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b)
    return ($b | ForEach-Object { $_.ToString('x2') }) -join ''
}

# --- generated secrets (once) -----------------------------------------------
$genRaw = Get-Param '/shipyard/gen'
if ($genRaw) {
    $gen = $genRaw | ConvertFrom-Json
    Write-Host 'Reusing existing generated secrets.'
} else {
    $aes = New-Object byte[] 32
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($aes)
    $gen = [ordered]@{
        session  = New-Hex 32
        aes      = [Convert]::ToBase64String($aes)
        mongo    = New-Hex 16
        postgres = New-Hex 16
    }
    Put-Param '/shipyard/gen' ($gen | ConvertTo-Json -Compress)
    Write-Host 'Generated new session/AES/database secrets.'
}

$app = "https://$Domain"
$preview = "https://preview.$Domain"

$api = @"
SHIPYARD_APP_URL=$app
GITHUB_OAUTH_CLIENT_ID=$($local['GITHUB_OAUTH_CLIENT_ID'])
GITHUB_OAUTH_CLIENT_SECRET=$($local['GITHUB_OAUTH_CLIENT_SECRET'])
GITHUB_OAUTH_CALLBACK_URL=$app/auth/github/callback
SHIPYARD_SESSION_SECRET=$($gen.session)
SHIPYARD_AES_KEY=$($gen.aes)
$($importApp.Env)
$($publishApp.Env)
SHIPYARD_DEV_AUTH=0
SHIPYARD_LOCAL_DEMO=0
SHIPYARD_MOCK_AGENTS=0
SHIPYARD_FREE_MODELS_ONLY=1
SHIPYARD_OPENCODE_REQUIRE_V2=1
SHIPYARD_VALIDATE_SELECTION=1
SHIPYARD_API_ADDR=127.0.0.1:8088
SHIPYARD_DAEMON_ADDR=127.0.0.1:50051
SHIPYARD_HOOKS_ADDR=http://127.0.0.1:9100
SHIPYARD_PREVIEW_ADDR=127.0.0.1:8089
SHIPYARD_PREVIEW_PUBLIC_URL=$preview
SHIPYARD_BASE_DOMAIN=$Domain
SHIPYARD_WORKSPACE_ROOT=/var/lib/shipyard/workspace
SHIPYARD_TEMPLATES_DIR=/opt/shipyard/current/templates
SHIPYARD_MICROVM_BACKEND=fake
SHIPYARD_DEPLOY_MODE=docker
SHIPYARD_CADDY_ADMIN_URL=http://127.0.0.1:2019
MONGO_URI=mongodb://shipyard:$($gen.mongo)@127.0.0.1:27017/?authSource=admin
MONGO_DB=shipyard
POSTGRES_ADMIN_URL=postgres://shipyard:$($gen.postgres)@127.0.0.1:5432/shipyard?sslmode=disable
"@

$daemon = @"
SHIPYARD_DAEMON_GRPC=127.0.0.1:50051
SHIPYARD_HOOKS_LISTEN=127.0.0.1:9100
SHIPYARD_WORK_DIR=/var/lib/shipyard/workspace
SHIPYARD_LOCAL_WORKSPACES=1
SHIPYARD_MOCK_AGENTS=0
SHIPYARD_FREE_MODELS_ONLY=1
SHIPYARD_OPENCODE_REQUIRE_V2=1
SHIPYARD_VALIDATE_SELECTION=1
SHIPYARD_PREVIEW_ALLOWED_ORIGINS=preview.$Domain
HOME=/var/lib/shipyard-agent
"@

$ui = @"
NODE_ENV=production
SHIPYARD_API_INTERNAL_URL=http://127.0.0.1:8088
NEXT_PUBLIC_API_URL=/api
"@

$compose = @"
MONGO_PASSWORD=$($gen.mongo)
POSTGRES_PASSWORD=$($gen.postgres)
"@

# Normalise to LF for systemd EnvironmentFile.
function Lf([string]$s) { ($s -replace "`r`n", "`n").TrimEnd() + "`n" }
# Preserve integration configuration on ordinary releases. Explicit local values
# override only these keys; GitHub/session/database/encryption values keep their
# existing generation and delivery paths above.
$previousApi = Get-Param '/shipyard/api.env'
foreach ($name in @('SHIPYARD_LAUNCHPAD_API_URL', 'SHIPYARD_LAUNCHPAD_SECRET', 'SHIPYARD_LAUNCHPAD_PROJECT_IDS', 'SHIPYARD_LAUNCHPAD_STATE_DIR')) {
    $value = $null
    if ($local.ContainsKey($name)) { $value = $local[$name] }
    elseif ($previousApi -match "(?m)^$name=([^`r`n]*)") { $value = $Matches[1] }
    if ($null -ne $value) {
        if ($value -match '[\r\n]') { throw "Invalid multiline integration setting: $name" }
        if ($name -eq 'SHIPYARD_LAUNCHPAD_SECRET' -and $value -and $value -notmatch '^[a-f0-9]{64}$') { throw 'Invalid LaunchPad integration secret format.' }
        $api += "`n$name=$value"
    }
}
Put-Param '/shipyard/api.env'     (Lf $api)
Put-Param '/shipyard/daemon.env'  (Lf $daemon)
Put-Param '/shipyard/ui.env'      (Lf $ui)
Put-Param '/shipyard/compose.env' (Lf $compose)
if ($importApp.Key)  { Put-Param '/shipyard/github-import.pem'  (Get-Content -Raw -LiteralPath $importApp.Key) }
if ($publishApp.Key) { Put-Param '/shipyard/github-publish.pem' (Get-Content -Raw -LiteralPath $publishApp.Key) }
# Fargate agent compute: identifiers from Terraform (not secret). Without this
# parameter the instance keeps using its local daemon.
if ($NoFargate) {
    $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    aws ssm delete-parameter --region $Region --name /shipyard/agent.env 2>$null | Out-Null
    $ErrorActionPreference = $prev
    Write-Host 'Fargate disabled: removed /shipyard/agent.env.'
} else {
    Push-Location (Join-Path $root 'infra')
    try { $tf = terraform output -json | ConvertFrom-Json } finally { Pop-Location }
    if (-not $tf.efs_id) { throw 'Terraform has no efs_id output; run terraform apply in infra/ first.' }
    $agent = @"
SHIPYARD_MICROVM_BACKEND=fargate
SHIPYARD_FARGATE_CLUSTER=$($tf.agent_cluster.value)
SHIPYARD_FARGATE_SUBNETS=$(($tf.agent_subnets.value) -join ',')
SHIPYARD_FARGATE_SECURITY_GROUPS=$($tf.agent_security_group.value)
SHIPYARD_FARGATE_EXECUTION_ROLE_ARN=$($tf.agent_execution_role_arn.value)
SHIPYARD_FARGATE_LOG_GROUP=$($tf.agent_log_group.value)
SHIPYARD_EFS_ID=$($tf.efs_id.value)
SHIPYARD_FARGATE_ECR_REPO=$($tf.agent_ecr_repository.value)
AWS_REGION=$Region
"@
    Put-Param '/shipyard/agent.env' (Lf $agent)
    Write-Host 'Stored /shipyard/agent.env (Fargate agent compute).'
}
Write-Host "Stored env files under /shipyard/ in SSM. GitHub import: $([bool]$importApp.Key), publish: $([bool]$publishApp.Key)."
Write-Host 'Sign-in uses the identity App only (client id/secret).'
