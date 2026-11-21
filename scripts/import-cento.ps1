param(
    [string]$TemplatesDir = (Join-Path (Split-Path -Parent $PSScriptRoot) 'templates'),
    [string]$Archive
)

$ErrorActionPreference = 'Stop'
$revision = '39d323b88118e542a572928bec72a6f7f07718cf'
$templatesRoot = [IO.Path]::GetFullPath($TemplatesDir)
$destination = Join-Path $templatesRoot 'cento'
$marker = Join-Path $destination '.upstream-revision'
if (Test-Path -LiteralPath $destination) {
    if ((Test-Path -LiteralPath $marker) -and (Get-Content -LiteralPath $marker -Raw).Trim() -eq $revision) { return }
    throw "The Cento destination already exists at $destination. Move it aside before importing $revision."
}

New-Item -ItemType Directory -Path $templatesRoot -Force | Out-Null
$stage = Join-Path $templatesRoot ('.cento-import-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $stage | Out-Null
try {
    if (!$Archive) {
        $Archive = Join-Path $stage 'cento.zip'
        Write-Host "Downloading Cento $revision"
        $curl = (Get-Command curl -CommandType Application | Select-Object -First 1).Source
        & $curl --fail --silent --show-error --location --retry 2 --output $Archive "https://codeload.github.com/koative/cento/zip/$revision"
        if ($LASTEXITCODE -ne 0) { throw 'Cento download failed.' }
    }
    $expanded = Join-Path $stage 'upstream'
    Expand-Archive -LiteralPath $Archive -DestinationPath $expanded
    $upstream = Join-Path $expanded "cento-$revision"
    $themes = Join-Path $upstream 'themes'
    $items = @(Get-ChildItem -LiteralPath $themes -Directory)
    if ($items.Count -ne 100) { throw "Expected 100 Cento sites and found $($items.Count)." }

    $previews = Join-Path $themes 'previews'
    New-Item -ItemType Directory -Path $previews | Out-Null
    $lock = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'cento-package-lock.json') -Raw
    $agents = (Get-Content -LiteralPath (Join-Path $templatesRoot 'react-vite/AGENTS.md') -Raw).Replace('src/App.jsx', 'src/App.tsx')
    foreach ($item in $items) {
        $slug = $item.Name
        if ($slug -notmatch '^[a-z0-9]+(?:-[a-z0-9]+)*$') { throw "Invalid Cento slug: $slug" }
        $theme = $item.FullName
        $package = Get-Content -LiteralPath (Join-Path $theme 'package.json') -Raw | ConvertFrom-Json
        [IO.File]::WriteAllText((Join-Path $theme 'package-lock.json'), $lock.Replace('"@koative/roast"', ('"' + $package.name + '"')))
        [IO.File]::WriteAllText((Join-Path $theme 'AGENTS.md'), $agents)

        $viteConfig = Join-Path $theme 'vite.config.ts'
        $source = [IO.File]::ReadAllText($viteConfig)
        $original = 'defineConfig({ plugins: [react()], base: "./" })'
        if (!$source.Contains($original)) { throw "Unexpected Vite configuration in $slug." }
        $replacement = @'
defineConfig(({ command }) => ({
  plugins: [react()],
  base: command === "serve" ? process.env.SHIPYARD_PREVIEW_BASE_PATH || "/" : "./",
}))
'@
        [IO.File]::WriteAllText($viteConfig, $source.Replace($original, $replacement))
        Copy-Item -LiteralPath (Join-Path $upstream "public/previews/$slug.webp") -Destination (Join-Path $previews "react-cento-$slug.webp")
    }
    [IO.File]::WriteAllText((Join-Path $themes '.upstream-revision'), $revision)
    [IO.Directory]::Move($themes, $destination)
    Write-Host 'Imported 100 Cento starters.'
} finally {
    $resolvedStage = (Resolve-Path -LiteralPath $stage).ProviderPath
    if ([IO.Path]::GetDirectoryName($resolvedStage) -eq $templatesRoot -and (Split-Path -Leaf $resolvedStage) -like '.cento-import-*') {
        Remove-Item -LiteralPath $resolvedStage -Recurse -Force
    }
}
