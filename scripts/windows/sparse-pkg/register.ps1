param(
    [string]$ExternalLocation = "",
    [switch]$Force,
    [switch]$Quiet
)

$ErrorActionPreference = "Stop"
$pkgDir = $PSScriptRoot
$manifest = Join-Path $pkgDir "AppxManifest.xml"
$srcAssets = Join-Path $pkgDir "Assets"

if (-not $ExternalLocation) {
    $repoRoot = (Resolve-Path (Join-Path $pkgDir "..\..\..")).Path
    $ExternalLocation = (Get-ChildItem -LiteralPath $repoRoot -Directory | Where-Object { Test-Path (Join-Path $_.FullName "qing.exe") } | Select-Object -First 1 -ExpandProperty FullName)
}
$ExternalLocation = (Resolve-Path -LiteralPath $ExternalLocation).Path

$dev = Get-ItemProperty -Path "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock" -ErrorAction SilentlyContinue
if (-not $dev -or $dev.AllowDevelopmentWithoutDevLicense -ne 1) {
    if (-not $Quiet) {
        Write-Warning "Windows Developer Mode is disabled; skipping unsigned Sparse Package registration."
    }
    exit 0
}

# Windows resolves VisualElements Assets and resources.pri relative to ExternalLocation for sparse packages.
$dstAssets = Join-Path $ExternalLocation "Assets"
$srcPri = Join-Path $pkgDir "resources.pri"
$dstPri = Join-Path $ExternalLocation "resources.pri"
$assetsChanged = $false
$sha = [System.Security.Cryptography.SHA256]::Create()
try {
    if (Test-Path -LiteralPath $srcAssets) {
        if (-not (Test-Path -LiteralPath $dstAssets)) {
            New-Item -ItemType Directory -Path $dstAssets -Force | Out-Null
            $assetsChanged = $true
        }
        Get-ChildItem -LiteralPath $srcAssets -File | ForEach-Object {
            $target = Join-Path $dstAssets $_.Name
            $needCopy = $true
            if (Test-Path -LiteralPath $target) {
                $h1 = [BitConverter]::ToString($sha.ComputeHash([System.IO.File]::ReadAllBytes($_.FullName)))
                $h2 = [BitConverter]::ToString($sha.ComputeHash([System.IO.File]::ReadAllBytes($target)))
                $needCopy = ($h1 -ne $h2)
            }
            if ($needCopy) {
                Copy-Item -LiteralPath $_.FullName -Destination $target -Force
                $assetsChanged = $true
            }
        }
    }
    if (Test-Path -LiteralPath $srcPri) {
        $needPri = $true
        if (Test-Path -LiteralPath $dstPri) {
            $h1 = [BitConverter]::ToString($sha.ComputeHash([System.IO.File]::ReadAllBytes($srcPri)))
            $h2 = [BitConverter]::ToString($sha.ComputeHash([System.IO.File]::ReadAllBytes($dstPri)))
            $needPri = ($h1 -ne $h2)
        }
        if ($needPri) {
            Copy-Item -LiteralPath $srcPri -Destination $dstPri -Force
            $assetsChanged = $true
        }
    }
} finally {
    $sha.Dispose()
}

$existing = Get-AppxPackage -Name "qing.Desktop" -ErrorAction SilentlyContinue
if ($existing -and -not $Force -and -not $assetsChanged -and ($existing.InstallLocation -eq $pkgDir)) {
    if (-not $Quiet) {
        Write-Output "qing.Desktop already registered ($($existing.PackageFamilyName))"
    }
    exit 0
}

if ($existing) {
    $existing | Remove-AppxPackage -ErrorAction SilentlyContinue
}

Add-AppxPackage -Register $manifest -ExternalLocation $ExternalLocation
$pkg = Get-AppxPackage -Name "qing.Desktop"
if (-not $Quiet) {
    Write-Output "Registered qing.Desktop ($($pkg.PackageFamilyName)) -> $ExternalLocation"
}
