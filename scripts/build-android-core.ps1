param(
    [string[]]$Abis = @("x86_64", "arm64-v8a"),
    [string]$GoExe = "",
    [string]$AndroidSdk = "",
    [string]$NdkVersion = ""
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$CoreDir = Join-Path $RepoRoot "src\core"
$OutRoot = Join-Path $RepoRoot "mobile\android\app\src\main\jniLibs"

# 1. Resolve Go executable from parameter, PATH, or GOROOT
if (-not $GoExe) {
    $cmd = Get-Command go -ErrorAction SilentlyContinue
    if ($cmd) {
        $GoExe = $cmd.Source
    } elseif ($env:GOROOT -and (Test-Path (Join-Path $env:GOROOT "bin\go.exe"))) {
        $GoExe = Join-Path $env:GOROOT "bin\go.exe"
    } else {
        throw "Go executable not found. Add Go to PATH, set GOROOT, or pass -GoExe."
    }
}

# 2. Resolve Android NDK LLVM bin directory from ANDROID_NDK_HOME / ANDROID_HOME / ANDROID_SDK_ROOT
$NdkRoot = ""
if ($env:ANDROID_NDK_HOME -and (Test-Path $env:ANDROID_NDK_HOME)) {
    $NdkRoot = $env:ANDROID_NDK_HOME
} else {
    $sdk = $AndroidSdk
    if (-not $sdk) { $sdk = $env:ANDROID_HOME }
    if (-not $sdk) { $sdk = $env:ANDROID_SDK_ROOT }
    if (-not $sdk) {
        throw "Android SDK/NDK not found. Set ANDROID_NDK_HOME or ANDROID_HOME, or pass -AndroidSdk."
    }
    $ndkParent = Join-Path $sdk "ndk"
    if (-not (Test-Path $ndkParent)) {
        throw "Android NDK directory not found under $ndkParent"
    }
    if ($NdkVersion) {
        $NdkRoot = Join-Path $ndkParent $NdkVersion
    } else {
        $latest = Get-ChildItem $ndkParent -Directory | Sort-Object Name -Descending | Select-Object -First 1
        if (-not $latest) {
            throw "No NDK versions installed under $ndkParent"
        }
        $NdkRoot = $latest.FullName
    }
}

$NdkBin = Join-Path $NdkRoot "toolchains\llvm\prebuilt\windows-x86_64\bin"
if (-not (Test-Path $NdkBin)) {
    throw "Android NDK LLVM bin directory not found: $NdkBin"
}

$TmpRoot = Join-Path $env:TEMP "qing-android-core-tmp"
New-Item -ItemType Directory -Force -Path $TmpRoot | Out-Null

$env:CGO_ENABLED = "1"
$env:GOOS = "android"
$env:TMP = $TmpRoot
$env:TEMP = $TmpRoot
$env:TMPDIR = $TmpRoot

$AbiMap = @{
    "x86_64"    = @{ Arch = "amd64"; CC = (Join-Path $NdkBin "x86_64-linux-android26-clang.cmd") }
    "arm64-v8a" = @{ Arch = "arm64"; CC = (Join-Path $NdkBin "aarch64-linux-android26-clang.cmd") }
}

Push-Location $CoreDir
try {
    foreach ($abi in $Abis) {
        if (-not $AbiMap.ContainsKey($abi)) {
            throw "Unsupported ABI: $abi"
        }
        $cfg = $AbiMap[$abi]
        if (-not (Test-Path $cfg.CC)) {
            throw "NDK clang compiler not found: $($cfg.CC)"
        }
        $outDir = Join-Path $OutRoot $abi
        New-Item -ItemType Directory -Force -Path $outDir | Out-Null
        $outFile = Join-Path $outDir "libqingcore.so"

        $env:GOARCH = $cfg.Arch
        $env:CC = $cfg.CC

        Write-Host "[build-android-core] Building $abi (GOARCH=$($cfg.Arch)) -> $outFile"
        & $GoExe build -tags http2legacy -trimpath -buildmode=c-shared -ldflags "-s -w -extldflags '-Wl,-z,max-page-size=16384'" -o $outFile ./cmd/androidlib
        if ($LASTEXITCODE -ne 0) {
            throw "go build failed for $abi with exit code $LASTEXITCODE"
        }
        # Clean generated C header so jniLibs only contains .so binaries
        $hdrFile = Join-Path $outDir "libqingcore.h"
        if (Test-Path $hdrFile) { Remove-Item -Force $hdrFile }

        $hash = (Get-FileHash -Algorithm SHA256 $outFile).Hash.Substring(0, 16).ToLower()
        $size = (Get-Item $outFile).Length
        Write-Host "[build-android-core] OK $abi : $size bytes, sha256=$hash"
    }
}
finally {
    Pop-Location
}
