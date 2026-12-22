# Build and package SimpleRemind for its desktop targets.
#
# Usage:
#   scripts\build.ps1                      # all configured targets
#   scripts\build.ps1 windows_x64          # one target
#   scripts\build.ps1 win, mac             # shorthand names
#   scripts\build.ps1 -Fast                # skip tests and checks
#   scripts\build.ps1 -NoInstallers        # bare packages only
#   scripts\build.ps1 -Clean               # remove dist\ first
#
# Windows and Linux packages build on any host; macOS needs a Mac
# (codesign comes from Xcode).

param(
    [string[]]$Targets,
    [switch]$Fast,
    [switch]$NoInstallers,
    [switch]$Clean,
    [switch]$Help
)

$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

function Convert-Target([string]$Name) {
    switch ($Name) {
        "win"        { "windows_x64" }
        "windows"    { "windows_x64" }
        "mac"        { "macos_arm64" }
        "darwin"     { "macos_arm64" }
        "macos"      { "macos_arm64" }
        "mac-intel"  { "macos_x64" }
        "universal"  { "macos_universal" }
        "linux"      { "linux_x64" }
        "lin"        { "linux_x64" }
        "linux-arm"  { "linux_arm64" }
        "all"        { "all" }
        default      { $Name }
    }
}

if ($Help) {
    Get-Content $PSCommandPath | Select-Object -First 14
    exit 0
}

if ($Clean -and (Test-Path dist)) {
    Write-Host "==> Removing dist/"
    Remove-Item -Recurse -Force dist
}

if (-not $Fast) {
    Write-Host "==> go test ./..."
    go test ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "==> go vet ./..."
    go vet ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "==> go tool nsgo check"
    go tool nsgo check
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

$buildArgs = @()
if ($NoInstallers) { $buildArgs += "-installers=false" }
if ($Targets -and $Targets.Count -gt 0) {
    $resolved = $Targets | ForEach-Object { Convert-Target $_ }
    $buildArgs += "-target"
    $buildArgs += ($resolved -join ",")
}

Write-Host "==> Building $($resolved -join ', ')"
if ($buildArgs.Count -gt 0) {
    go tool nsgo build @buildArgs
} else {
    go tool nsgo build
}
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host ""
Write-Host "==> Artifacts:"
if (Test-Path dist\releases) {
    Get-ChildItem dist\releases | Format-Table Name, Length -AutoSize
} else {
    Write-Host "    (none - see dist\)"
}
Write-Host "Done. Installers are in dist\releases\, unpacked apps in dist\."
