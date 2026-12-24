# Builds the Windows app into dist\windows\app\: the WPF tray app
# (self-contained .NET, no runtime to install) plus todo.exe (CLI and agent
# bridge), todow.exe (the same program without a console window, run by
# the scheduled task) and postgres\ (the local database todo runs). Needs
# Go, Node (for the web viewer) and the .NET 10 SDK. See
# docs/WINDOWS-APP-PLAN.md.
#
#   pwsh scripts/build-windows-app.ps1             # x64
#   pwsh scripts/build-windows-app.ps1 -SkipWeb    # reuse the last viewer build
#   $env:VERSION = '0.2.0'; pwsh scripts/build-windows-app.ps1
#   pwsh scripts/build-windows-app.ps1 -Out dist\windows\test   # another folder
param(
    [switch]$SkipWeb,
    [string]$Out,
    [ValidateSet('x64', 'arm64')][string]$Arch = 'x64'
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Find-Tool($name, $fallback) {
    $cmd = Get-Command $name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    if (Test-Path $fallback) { return $fallback }
    throw "$name not found; install it (see docs/WINDOWS-APP-PLAN.md W7)"
}
$go = Find-Tool go "$env:ProgramFiles\Go\bin\go.exe"
$dotnet = Find-Tool dotnet "$env:ProgramFiles\dotnet\dotnet.exe"

$sha = (git rev-parse --short HEAD 2>$null) ?? 'unknown'
$dirty = if (git status --porcelain --untracked-files=no 2>$null) { ".dirty.$([DateTimeOffset]::UtcNow.ToUnixTimeSeconds())" } else { '' }
$version = if ($env:VERSION) { $env:VERSION } else { "0.1.0-dev+$sha$dirty" }
$numeric = ($version -split '[-+]')[0]                 # file and assembly version: digits only

$dist = Join-Path $root 'dist\windows'
$app = if ($Out) { [IO.Path]::GetFullPath($Out, $root) } else { Join-Path $dist 'app' }
if (Test-Path $app) { Remove-Item -Recurse -Force $app }
New-Item -ItemType Directory -Force $app | Out-Null

Write-Host '==> web viewer'
if (-not $SkipWeb) {
    Push-Location apps/viewer
    try { npm ci --no-audit --no-fund; npm run build } finally { Pop-Location }
}
if (-not (Test-Path internal/webui/static/app/index.html)) {
    throw 'the web viewer isn''t built (internal/webui/static/app); run without -SkipWeb'
}

Write-Host "==> todo $version ($Arch)"
$goarch = @{ x64 = 'amd64'; arm64 = 'arm64' }[$Arch]
$env:CGO_ENABLED = '0'; $env:GOOS = 'windows'; $env:GOARCH = $goarch
try {
    & $go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$app\todo.exe" ./cmd/todo
    & $go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$version" -o "$app\todow.exe" ./cmd/todo
} finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
}

Write-Host '==> postgres'
# todo.exe finds it in the postgres folder beside itself (localpg.Binaries).
# fetchpg downloads it once and does nothing when it is already there.
if ($Arch -ne 'x64') { throw 'there is no bundled Postgres for Windows on ARM yet; build x64' }
& $go run ./internal/tools/fetchpg -platform windows-amd64
Copy-Item -Recurse build\postgres\windows-amd64 "$app\postgres"
Remove-Item "$app\postgres\VERSION"

Write-Host '==> app'
& $dotnet publish apps/windows/TodoForAI/TodoForAI.csproj -nologo -v q `
    -c Release -r "win-$Arch" --self-contained true `
    -p:Version=$numeric -p:InformationalVersion=$version `
    -o $app

Write-Host '==> licenses'
# Shown by Settings > General. Fails when something in the app has no license
# listed (internal/tools/notices).
Copy-Item LICENSE "$app\LICENSE.txt"
& $go run ./internal/tools/notices -platform windows -app $app -o "$app\THIRD-PARTY-NOTICES.txt"

$size = (Get-ChildItem $app -Recurse -File | Measure-Object Length -Sum).Sum
Write-Host ("==> {0} ({1:N0} MB)" -f "$app\TodoForAI.exe", ($size / 1MB))
