# Build, sign and package SimpleRemind for its desktop targets.
#
# Usage:
#   scripts\build.ps1                      # all configured targets, auto-signed
#   scripts\build.ps1 windows_x64          # one target
#   scripts\build.ps1 win, mac             # shorthand names
#   scripts\build.ps1 -Fast                # skip tests and checks
#   scripts\build.ps1 -NoInstallers        # bare packages only
#   scripts\build.ps1 -Clean               # remove dist\ first
#   scripts\build.ps1 -Output dist\diag-win # custom output directory
#
# Signing (Windows) happens automatically after the build:
#   1. -Certificate <file>, $env:SIGN_CERTIFICATE, or certs\signing.pfx
#      -> Authenticode signing with NSGo's built-in signer (pure Go, RFC 3161
#         timestamped by default). Password: $env:SIGN_CERTIFICATE_PASSWORD
#         (or $env:NSGO_CERTIFICATE_PASSWORD).
#   2. -SignCommand or $env:SIGN_COMMAND
#      -> external signer, %1 standing for the file path (Azure Trusted
#         Signing, signtool with a hardware token, etc.).
#   3. No certificate configured
#      -> local self-signed dev certificate via tools\devsign (certs\dev-selfsigned.pfx),
#         so every build is genuinely signed; it is NOT trusted by SmartScreen.
#   -NoSign skips signing; -RequireSign fails without a real certificate.
#
# macOS packages are signed by Xcode's codesign on a Mac; Linux is unsigned.

param(
    [string[]]$Targets,
    [switch]$Fast,
    [switch]$NoInstallers,
    [switch]$Clean,
    [string]$Output,
    [string]$Certificate,
    [string]$SignCommand,
    [string]$TimestampURL,
    [switch]$NoSign,
    [switch]$RequireSign,
    [switch]$Help
)

# NSGo writes its progress bar to stderr; with "Stop", PowerShell 5.1
# treats that as a terminating error when output is piped. Every external
# command below is checked via $LASTEXITCODE instead.
$ErrorActionPreference = "Continue"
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

function Get-ConfiguredTargets {
    $match = Select-String -Path nsgo.yaml -Pattern '^\s*targets:\s*\[(.*)\]' | Select-Object -First 1
    if (-not $match) { return @() }
    return @($match.Matches[0].Groups[1].Value -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })
}

if ($Help) {
    Get-Content $PSCommandPath | Select-Object -First 30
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

# Resolve the targets before deciding how to sign: NSGo rejects signing
# options when no Windows target is being built.
$resolved = @()
if ($Targets -and $Targets.Count -gt 0) {
    $resolved = @($Targets | ForEach-Object { Convert-Target $_ })
}
$effectiveTargets = if ($resolved.Count -gt 0) { $resolved } else { @(Get-ConfiguredTargets) }
$hasWindows = @($effectiveTargets | Where-Object { $_ -eq "all" -or $_ -like "windows*" }).Count -gt 0

$signArgs = @()
$signMode = "none"
$certPath = $Certificate
if (-not $certPath) { $certPath = $env:SIGN_CERTIFICATE }
if (-not $certPath -and (Test-Path "certs\signing.pfx")) { $certPath = "certs\signing.pfx" }
$command = $SignCommand
if (-not $command) { $command = $env:SIGN_COMMAND }
$stamp = $TimestampURL
if (-not $stamp) { $stamp = $env:SIGN_TIMESTAMP_URL }

if ($hasWindows -and -not $NoSign) {
    if ($command) {
        if ($certPath) { Write-Error "Set either a certificate or SIGN_COMMAND, not both."; exit 1 }
        $signArgs = @("-sign-command", $command)
        $signMode = "custom command"
    } elseif ($certPath) {
        if (-not (Test-Path $certPath)) { Write-Error "Certificate not found: $certPath"; exit 1 }
        if ($env:SIGN_CERTIFICATE_PASSWORD -and -not $env:NSGO_CERTIFICATE_PASSWORD) {
            $env:NSGO_CERTIFICATE_PASSWORD = $env:SIGN_CERTIFICATE_PASSWORD
        }
        $signArgs = @("-certificate", (Resolve-Path $certPath).Path)
        if ($stamp) { $signArgs += @("-timestamp-url", $stamp) }
        $signMode = "certificate $certPath"
    } elseif ($RequireSign) {
        Write-Error "No signing certificate: set SIGN_CERTIFICATE (or place certs\signing.pfx), or set SIGN_COMMAND."
        exit 1
    } else {
        $devCert = "certs\dev-selfsigned.pfx"
        & go run ./tools/devsign -init $devCert
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        $env:NSGO_CERTIFICATE_PASSWORD = "simpleremind-dev"
        $signArgs = @("-certificate", (Resolve-Path $devCert).Path, "-timestamp-url", "none")
        $signMode = "local self-signed dev certificate ($devCert; NOT trusted by SmartScreen)"
    }
}

$buildArgs = @()
if ($NoInstallers) { $buildArgs += "-installers=false" }
if ($resolved.Count -gt 0) {
    $buildArgs += @("-target", ($resolved -join ","))
}
if ($Output) { $buildArgs += @("-output", $Output) }
$buildArgs += $signArgs

Write-Host "==> Building $(if ($resolved.Count -gt 0) { $resolved -join ', ' } else { 'all configured targets' })"
Write-Host "==> Windows signing: $signMode"
& go tool nsgo build @buildArgs
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

if ($signMode -ne "none") {
    $outDir = if ($Output) { $Output } else { "dist" }
    $version = (Select-String -Path nsgo.yaml -Pattern '^version:\s*(.+)$' | Select-Object -First 1).Matches[0].Groups[1].Value.Trim()
    $exe = Join-Path $outDir "SimpleRemind-$version-windows_x64\SimpleRemind.exe"
    if (Test-Path $exe) {
        & go run ./tools/devsign -verify $exe
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        $sig = Get-AuthenticodeSignature -FilePath $exe
        Write-Host ("==> Signature: {0} ({1})" -f $sig.Status, $sig.SignerCertificate.Subject)
        Write-Host ""
    }
}

Write-Host ""
Write-Host "==> Artifacts:"
if (Test-Path dist\releases) {
    Get-ChildItem dist\releases | Format-Table Name, Length -AutoSize
} else {
    Write-Host "    (none - see dist\)"
}
Write-Host "Done. Installers are in dist\releases\, unpacked apps in dist\."
