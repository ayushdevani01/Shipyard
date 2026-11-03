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
$out = Join-Path $root 'release'
$stage = Join-Path $out 'stage'
$env:AWS_REGION = $Region

Push-Location (Join-Path $root 'infra')
try {
    $bucket = (terraform output -raw release_bucket).Trim()
    $instance = (terraform output -raw instance_id).Trim()
} finally { Pop-Location }
if (-not $bucket -or -not $instance) { throw 'Run terraform apply first.' }

Remove-Item -Recurse -Force $out -ErrorAction SilentlyContinue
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

Write-Host '== staging sources'
$skip = '/XD', 'node_modules', '.next', '.shipyard', '.git', '/XF', '.env', '.env.local', '*.log', '/NFL', '/NDL', '/NJH', '/NJS', '/NP'
robocopy "$root\frontend" "$stage\frontend" /E @skip | Out-Null
robocopy "$root\templates" "$stage\templates" /E @skip | Out-Null
robocopy "$root\deploy\prod" "$stage\deploy\prod" /E /NFL /NDL /NJH /NJS /NP | Out-Null
Copy-Item "$root\scripts\opencode\package.json", "$root\scripts\opencode\package-lock.json" "$stage\scripts\opencode\"

# Shell scripts and units must be LF for Linux.
Get-ChildItem "$stage\deploy" -Recurse -File | ForEach-Object {
    $t = [IO.File]::ReadAllText($_.FullName) -replace "`r`n", "`n"
    [IO.File]::WriteAllText($_.FullName, $t, (New-Object Text.UTF8Encoding($false)))
}

$stamp = Get-Date -Format 'yyyyMMddHHmmss'
$tgz = Join-Path $out 'release.tgz'
tar.exe -czf $tgz -C $stage .
if ($LASTEXITCODE -ne 0) { throw 'tar failed' }
$key = "releases/$stamp.tgz"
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
    --comment "shipyard release $stamp" --parameters "file://$($pf -replace '\\','/')" --query Command.CommandId --output text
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
