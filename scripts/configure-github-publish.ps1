# Update only GitHub Publish settings; keep current production secrets and flags.
param(
    [Parameter(Mandatory = $true)][string]$PublishKeyFile,
    [string]$ConfigurationFile = '',
    [string]$Region = 'us-east-1',
    [string]$ExpectedAccount = '966338433037'
)
$ErrorActionPreference = 'Stop'
if (-not $ConfigurationFile) { $ConfigurationFile = Join-Path (Split-Path -Parent $PSScriptRoot) '.env' }
$env:PYTHONUTF8 = '1'
$env:PYTHONIOENCODING = 'utf-8'
$account = aws sts get-caller-identity --query Account --output text
if ($LASTEXITCODE -ne 0 -or $account.Trim() -ne $ExpectedAccount) { throw 'Unexpected AWS account; no settings changed.' }
$key = (Resolve-Path -LiteralPath $PublishKeyFile).ProviderPath
if (-not ([IO.File]::ReadAllText($key) -match '^-----BEGIN (RSA )?PRIVATE KEY-----')) { throw 'Expected a PEM private key.' }
$values = @{}
foreach ($line in Get-Content -LiteralPath $ConfigurationFile) {
    $text = $line.Trim()
    if ($text -eq '' -or $text.StartsWith('#')) { continue }
    $name, $value = $text -split '=', 2
    if ($null -ne $value) { $values[$name.Trim()] = $value.Trim().Trim('"').Trim("'") }
}
$names = @('APP_ID', 'CLIENT_ID', 'CLIENT_SECRET', 'SLUG')
foreach ($name in $names) {
    $value = $values["GITHUB_PUBLISH_$name"]
    if ([string]::IsNullOrWhiteSpace($value) -or $value -match '[\r\n]') { throw "Missing or invalid GITHUB_PUBLISH_$name." }
}
$previous = aws ssm get-parameter --region $Region --with-decryption --name /shipyard/api.env --query Parameter.Value --output text
if ($LASTEXITCODE -ne 0 -or -not $previous) { throw 'Could not load existing production settings.' }
$previous = $previous -join "`n"
$next = [regex]::Replace($previous, '(?m)^GITHUB_PUBLISH_[A-Z_]+=.*\r?\n?', '').TrimEnd()
foreach ($name in $names) { $next += "`nGITHUB_PUBLISH_$name=$($values["GITHUB_PUBLISH_$name"])" }
$next += "`nGITHUB_PUBLISH_PRIVATE_KEY_FILE=/etc/shipyard/keys/github-publish.pem`n"
if ([Text.Encoding]::UTF8.GetByteCount($next) -gt 4096) { throw 'Merged settings exceed the SSM Standard parameter limit.' }
$temporary = Join-Path ([IO.Path]::GetTempPath()) ('shipyard-publish-' + [guid]::NewGuid().ToString('N') + '.json')
try {
    aws ssm put-parameter --region $Region --name /shipyard/github-publish.pem --type SecureString --overwrite --value "file://$($key -replace '\\','/')" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Could not save the Publish App key.' }
    $payload = @{ Name = '/shipyard/api.env'; Type = 'SecureString'; Overwrite = $true; Value = $next } | ConvertTo-Json -Compress
    [IO.File]::WriteAllText($temporary, $payload, (New-Object Text.UTF8Encoding($false)))
    aws ssm put-parameter --region $Region --cli-input-json "file://$($temporary -replace '\\','/')" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Could not save Publish settings; the API settings remain unchanged.' }
    Write-Host 'Publish App credentials saved. Existing non-Publish settings were preserved. Render the API env and restart it to apply.'
} finally {
    Remove-Item -LiteralPath $temporary -Force -ErrorAction SilentlyContinue
}
