# Builds Linux binaries, packages the app, uploads to S3 and installs it on the
# instance through SSM Run Command. Prereqs: terraform apply done, push-secrets.ps1 run.
param(
    [string]$Region = 'us-east-1',
    [switch]$NoWait
)
$ErrorActionPreference = 'Stop'
# aws cli on Windows crashes printing non-cp1252 characters from remote output.
$env:PYTHONUTF8 = '1'; $env:PYTHONIOENCODING = 'utf-8'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$root = Split-Path -Parent $PSScriptRoot
$revision = git -C $root rev-parse --short HEAD
if ($LASTEXITCODE -ne 0) { throw 'Cannot resolve the release commit.' }
$changes = git -C $root status --porcelain
if ($LASTEXITCODE -ne 0 -or $changes) { throw 'Release requires a clean Git checkout.' }
$stamp = Get-Date -Format 'yyyyMMddHHmmss'
$out = Join-Path $root "release\$stamp-$revision"
$stage = Join-Path $out 'stage'
$env:AWS_REGION = $Region

Push-Location (Join-Path $root 'infra')
try {
    $bucket = terraform output -raw release_bucket
    if ($LASTEXITCODE -ne 0) { throw 'Cannot read the Terraform release bucket.' }
    $instance = terraform output -raw instance_id
    if ($LASTEXITCODE -ne 0) { throw 'Cannot read the Terraform instance ID.' }
} finally { Pop-Location }
if (-not $bucket -or -not $instance) { throw 'Run terraform apply first.' }

New-Item -ItemType Directory -Force "$stage\bin", "$stage\scripts\opencode", "$stage\deploy" | Out-Null

Write-Host '== building Linux binaries'
Push-Location $root
try {
    $env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
    go build -trimpath -o "$stage\bin\shipyard-api" ./src/cmd/shipyard-api
    if ($LASTEXITCODE -ne 0) { throw 'API build failed' }
    go build -trimpath -o "$stage\bin\shipyard-daemon" ./src/cmd/shipyard-daemon
    if ($LASTEXITCODE -ne 0) { throw 'Daemon build failed' }
} finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Pop-Location
}

Write-Host "== staging committed sources from $revision"
$sources = Join-Path $out 'sources.tar'
git -C $root archive --format=tar -o $sources $revision -- templates deploy/prod deploy/agent scripts/opencode/package.json scripts/opencode/package-lock.json
if ($LASTEXITCODE -ne 0) { throw 'Source archive failed.' }
tar.exe -xf $sources -C $stage
if ($LASTEXITCODE -ne 0) { throw 'Source extraction failed.' }
Remove-Item -LiteralPath $sources

& (Join-Path $PSScriptRoot 'import-cento.ps1') -TemplatesDir (Join-Path $stage 'templates')
node (Join-Path $PSScriptRoot 'build-starter-previews.mjs') (Join-Path $stage 'templates')
if ($LASTEXITCODE -ne 0) { throw 'Starter previews could not be built.' }

# Shell scripts and units must be LF for Linux.
Get-ChildItem "$stage\deploy" -Recurse -File | ForEach-Object {
    $t = [IO.File]::ReadAllText($_.FullName) -replace "`r`n", "`n"
    [IO.File]::WriteAllText($_.FullName, $t, (New-Object Text.UTF8Encoding($false)))
}

$tgz = Join-Path $out 'release.tgz'
tar.exe -czf $tgz -C $stage .
if ($LASTEXITCODE -ne 0) { throw 'tar failed' }
$key = "releases/$stamp-$revision.tgz"
Write-Host "== uploading $key ($([math]::Round((Get-Item $tgz).Length/1MB,1)) MB)"
aws s3 cp $tgz "s3://$bucket/$key" --region $Region | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'upload failed' }

Write-Host '== installing on instance (build takes several minutes)'
$cmds = @(
    "aws s3 cp s3://$bucket/$key /tmp/boot.tgz --region $Region",
    "tar -xzf /tmp/boot.tgz -C /tmp ./deploy/prod/bin/install-release.sh",
    "bash /tmp/deploy/prod/bin/install-release.sh $bucket $key"
)
$params = @{ commands = $cmds; executionTimeout = @('3000') } | ConvertTo-Json -Compress
$pf = Join-Path $out 'ssm-params.json'
[IO.File]::WriteAllText($pf, $params, (New-Object Text.UTF8Encoding($false)))
$cmdId = aws ssm send-command --region $Region --instance-ids $instance --document-name AWS-RunShellScript `
    --comment "shipyard release $stamp-$revision" --parameters "file://$($pf -replace '\\','/')" --query Command.CommandId --output text
if ($LASTEXITCODE -ne 0) { throw 'send-command failed (is the SSM agent online yet?)' }
Write-Host "Command $cmdId. Log on host: /var/log/shipyard-release.log"
if ($NoWait) { return }

do {
    Start-Sleep -Seconds 15
    $status = aws ssm get-command-invocation --region $Region --command-id $cmdId --instance-id $instance --query Status --output text 2>$null
    Write-Host "  status: $status"
} while ($status -in 'Pending', 'InProgress', 'Delayed')

aws ssm get-command-invocation --region $Region --command-id $cmdId --instance-id $instance --query '{out:StandardOutputContent,err:StandardErrorContent}' --output json
if ($status -ne 'Success') { throw "Release failed: $status" }
Write-Host 'Release installed.'
