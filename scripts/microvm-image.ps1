# Builds the Shipyard agent MicroVM image: cross-compiles the daemon for ARM64,
# zips it with the Dockerfile, uploads to S3 and asks Lambda to build a snapshot.
# Needs AWS CLI >= 2.39 (the `lambda-microvms` service). Pass it via -Aws if the
# `aws` on PATH is older.
param(
    [string]$Name = 'shipyard-agent',
    [int]$MemoryMiB = 4096,
    [string]$Region = 'us-east-1',
    [string]$Aws = 'aws',
    [switch]$NoWait
)
$ErrorActionPreference = 'Stop'
$env:PYTHONUTF8 = '1'; $env:PYTHONIOENCODING = 'utf-8'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$env:AWS_REGION = $Region
$root = Split-Path -Parent $PSScriptRoot
$out = Join-Path $root 'release\microvm'

Push-Location (Join-Path $root 'infra')
try {
    $bucket = (terraform output -raw release_bucket).Trim()
    $buildRole = (terraform output -raw microvm_build_role_arn).Trim()
} finally { Pop-Location }
if (-not $bucket -or -not $buildRole) { throw 'Run terraform apply first.' }

Remove-Item -Recurse -Force $out -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force "$out\stage\opencode" | Out-Null

Write-Host '== building ARM64 daemon'
Push-Location $root
try {
    $env:GOOS = 'linux'; $env:GOARCH = 'arm64'; $env:CGO_ENABLED = '0'
    go build -trimpath -o "$out\stage\shipyard-daemon" ./src/cmd/shipyard-daemon
    if ($LASTEXITCODE -ne 0) { throw 'daemon build failed' }
} finally { Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue; Pop-Location }

Copy-Item "$root\deploy\microvm\Dockerfile", "$root\deploy\microvm\start.sh" "$out\stage\"
Copy-Item "$root\scripts\opencode\package.json", "$root\scripts\opencode\package-lock.json" "$out\stage\opencode\"

$stamp = Get-Date -Format 'yyyyMMddHHmmss'
$zip = Join-Path $out 'image.zip'
# bsdtar writes forward-slash zip entries; Windows PowerShell 5.1's Compress-Archive does not.
tar.exe -a -c -f $zip -C "$out\stage" Dockerfile start.sh shipyard-daemon opencode
if ($LASTEXITCODE -ne 0) { throw 'zip failed' }
$key = "microvm/$Name-$stamp.zip"
Write-Host "== uploading $key ($([math]::Round((Get-Item $zip).Length/1MB,1)) MB)"
& $Aws s3 cp $zip "s3://$bucket/$key" --region $Region | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'upload failed' }

$account = (& $Aws sts get-caller-identity --query Account --output text).Trim()
# The lambda-microvms CLI needs the full ARN here; a bare image name is rejected.
$imageArn = "arn:aws:lambda:${Region}:${account}:microvm-image:${Name}"
$base = "arn:aws:lambda:${Region}:aws:microvm-image:al2023-1"
$egress = "arn:aws:lambda:${Region}:aws:network-connector:aws-network-connector:INTERNET_EGRESS"
$spec = [ordered]@{
    baseImageArn            = $base
    buildRoleArn            = $buildRole
    codeArtifact            = @{ uri = "s3://$bucket/$key" }
    cpuConfigurations       = @(@{ architecture = 'ARM_64' })
    resources               = @(@{ minimumMemoryInMiB = $MemoryMiB })
    egressNetworkConnectors = @($egress)
    hooks                   = [ordered]@{
        port              = 9100
        microvmHooks      = [ordered]@{
            run = 'ENABLED'; runTimeoutInSeconds = 30
            resume = 'ENABLED'; resumeTimeoutInSeconds = 30
            suspend = 'ENABLED'; suspendTimeoutInSeconds = 60
            terminate = 'ENABLED'; terminateTimeoutInSeconds = 60
        }
        microvmImageHooks = [ordered]@{
            ready = 'ENABLED'; readyTimeoutInSeconds = 900
            validate = 'DISABLED'
        }
    }
}

# Update when the image already exists, otherwise create.
$exists = $false
$prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
& $Aws lambda-microvms get-microvm-image --image-identifier $imageArn --region $Region 2>$null | Out-Null
if ($LASTEXITCODE -eq 0) { $exists = $true }
$ErrorActionPreference = $prev

$spec.Remove('egressNetworkConnectors') | Out-Null
$pf = Join-Path $out 'spec.json'
if ($exists) {
    $spec['imageIdentifier'] = $imageArn
    $spec.Remove('cpuConfigurations') | Out-Null
    $spec.Remove('resources') | Out-Null
    [IO.File]::WriteAllText($pf, ($spec | ConvertTo-Json -Depth 8), (New-Object Text.UTF8Encoding($false)))
    Write-Host "== updating image $Name"
    & $Aws lambda-microvms update-microvm-image --cli-input-json "file://$($pf -replace '\\','/')" --region $Region
} else {
    $spec['name'] = $Name
    $spec['egressNetworkConnectors'] = @($egress)
    [IO.File]::WriteAllText($pf, ($spec | ConvertTo-Json -Depth 8), (New-Object Text.UTF8Encoding($false)))
    Write-Host "== creating image $Name ($MemoryMiB MiB, ARM64)"
    & $Aws lambda-microvms create-microvm-image --cli-input-json "file://$($pf -replace '\\','/')" --region $Region
}
if ($LASTEXITCODE -ne 0) { throw 'image request failed' }
if ($NoWait) { return }

Write-Host '== waiting for the snapshot build (several minutes)'
# Native stderr becomes a terminating error under Stop in PowerShell 5.1.
$ErrorActionPreference = 'Continue'
do {
    Start-Sleep -Seconds 20
    $state = (& $Aws lambda-microvms get-microvm-image --image-identifier $imageArn --region $Region --query state --output text 2>$null)
    Write-Host "  state: $state"
} while ($state -in 'CREATING', 'UPDATING' -or [string]::IsNullOrWhiteSpace($state))
if ($state -notin 'CREATED', 'UPDATED') {
    Write-Host "Build failed. Logs: CloudWatch /aws/lambda-microvms/$Name"
    & $Aws lambda-microvms get-microvm-image --image-identifier $imageArn --region $Region --output json
    throw "image state $state"
}
Write-Host "Image ready: $Name"
