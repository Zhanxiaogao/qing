param(
    [switch]$SkipCore,
    [switch]$Release,
    [switch]$SplitPerAbi = $true,
    [switch]$UseAliyunMirror,
    [string]$TargetPlatform = "android-arm64,android-x64",
    [string]$AsciiLinkPath = ""
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot

# 校验根目录 VERSION 与 mobile/pubspec.yaml 一致，并自动同步 local.properties 中的版本缓存，
# 避免跳过 flutter CLI 直接调 gradlew 时沿用历史版本号。
function Sync-AndroidLocalVersion {
    param(
        [string]$RootDir,
        [string]$LocalPropsPath
    )
    $verFile = Join-Path $RootDir "VERSION"
    $pubFile = Join-Path $RootDir "mobile\pubspec.yaml"
    if (-not (Test-Path $pubFile)) { return }

    $pubText = Get-Content -Path $pubFile -Raw -Encoding UTF8
    $pubMatch = [regex]::Match($pubText, '(?m)^\s*version:\s*([^\s+#]+)(?:\+(\d+))?')
    if (-not $pubMatch.Success) {
        throw "Failed to parse version from $pubFile"
    }
    $pubVerName = $pubMatch.Groups[1].Value.Trim()
    $pubVerCode = $pubMatch.Groups[2].Value.Trim()

    if (Test-Path $verFile) {
        $rootTag = (Get-Content -Path $verFile -Encoding UTF8 | Where-Object { $_.Trim() -and -not $_.Trim().StartsWith('#') } | Select-Object -First 1).Trim()
        $rootPlain = $rootTag -replace '^[vV]', ''
        $pubBase = ($pubVerName -split '-')[0]
        if ($rootPlain -and $pubBase -ne $rootPlain) {
            throw "Version mismatch: VERSION=$rootTag vs mobile/pubspec.yaml=$pubVerName"
        }
    }

    if (-not (Test-Path $LocalPropsPath)) { return }
    $lines = [System.Collections.Generic.List[string]](Get-Content -Path $LocalPropsPath -Encoding UTF8)
    $foundName = $false
    $foundCode = $false
    for ($i = 0; $i -lt $lines.Count; $i++) {
        if ($lines[$i] -match '^\s*flutter\.versionName=') {
            $lines[$i] = "flutter.versionName=$pubVerName"
            $foundName = $true
        } elseif ($pubVerCode -and ($lines[$i] -match '^\s*flutter\.versionCode=')) {
            $lines[$i] = "flutter.versionCode=$pubVerCode"
            $foundCode = $true
        }
    }
    if (-not $foundName) { $lines.Add("flutter.versionName=$pubVerName") }
    if ($pubVerCode -and -not $foundCode) { $lines.Add("flutter.versionCode=$pubVerCode") }
    [System.IO.File]::WriteAllLines($LocalPropsPath, $lines, [System.Text.UTF8Encoding]::new($false))
    Write-Host "[build-android-apk] Synced local.properties version -> $pubVerName+$pubVerCode"
}

Sync-AndroidLocalVersion -RootDir $RepoRoot -LocalPropsPath (Join-Path $RepoRoot "mobile\android\local.properties")

if (-not $SkipCore) {
    & pwsh -NoProfile -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot "build-android-core.ps1")
    if ($LASTEXITCODE -ne 0) {
        throw "build-android-core.ps1 failed with exit code $LASTEXITCODE"
    }
}

# Flutter Release AOT (gen_snapshot) fails on non-ASCII Windows workspace paths.
# Create a temporary ASCII NTFS directory junction under %TEMP% when needed.
$AsciiLink = if ($AsciiLinkPath) { $AsciiLinkPath } else { Join-Path $env:TEMP "qing_ws_ascii" }
$CreatedLink = $false
$WorkRoot = $RepoRoot
if ($RepoRoot -match '[^\x00-\x7F]') {
    if (Test-Path $AsciiLink) {
        cmd /c rmdir "$AsciiLink" | Out-Null
    }
    cmd /c mklink /J "$AsciiLink" "$RepoRoot" | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to create ASCII directory junction at $AsciiLink"
    }
    $CreatedLink = $true
    $WorkRoot = $AsciiLink
}

$MobileDir = Join-Path $WorkRoot "mobile"
$MobileAndroid = Join-Path $WorkRoot "mobile\android"
$GradlewBat = Join-Path $MobileAndroid "gradlew.bat"
$LocalProps = Join-Path $MobileAndroid "local.properties"
$WorkMirror = Join-Path $WorkRoot "scripts\gradle-aliyun-mirror.gradle"

$argsList = @()
if ($UseAliyunMirror -and (Test-Path $WorkMirror)) {
    $argsList += @("--init-script", $WorkMirror)
}

if ($Release) {
    $argsList += @(
        "-Ptarget-platform=$TargetPlatform",
        "-Ptree-shake-icons=true"
    )
    if ($SplitPerAbi) {
        $argsList += "-Psplit-per-abi=true"
    }
    $argsList += "assembleRelease"
} else {
    $argsList += "assembleDebug"
}

try {
    # Fresh clones do not track generated Gradle wrapper scripts or local.properties.
    # Bootstrap them via Flutter only when absent so local incremental builds stay unchanged.
    if ((-not (Test-Path $GradlewBat)) -or (-not (Test-Path $LocalProps))) {
        Write-Host "[build-android-apk] Missing gradlew.bat or local.properties; bootstrapping via Flutter..."
        Push-Location $MobileDir
        try {
            & flutter pub get
            if ($LASTEXITCODE -ne 0) {
                throw "flutter pub get failed with exit code $LASTEXITCODE"
            }
            $cfgArgs = @("build", "apk", "--config-only")
            if ($Release) { $cfgArgs += "--release" }
            & flutter @cfgArgs
            if ($LASTEXITCODE -ne 0) {
                throw "flutter $($cfgArgs -join ' ') failed with exit code $LASTEXITCODE"
            }
        }
        finally {
            Pop-Location
        }
        if (-not (Test-Path $GradlewBat)) {
            throw "gradlew.bat is still missing under $MobileAndroid after Flutter bootstrap"
        }
    }

    Push-Location $MobileAndroid
    try {
        Write-Host "[build-android-apk] Running in $MobileAndroid : .\gradlew.bat $($argsList -join ' ')"
        & .\gradlew.bat @argsList
        if ($LASTEXITCODE -ne 0) {
            throw "Gradle build failed with exit code $LASTEXITCODE"
        }
    }
    finally {
        Pop-Location
    }
}
finally {
    if ($CreatedLink -and (Test-Path $AsciiLink)) {
        cmd /c rmdir "$AsciiLink" | Out-Null
    }
}

$outDir = Join-Path $RepoRoot "mobile\build\app\outputs\flutter-apk"
$pattern = if ($Release) { "*release*.apk" } else { "app-debug.apk" }
Get-ChildItem $outDir -Filter $pattern -ErrorAction SilentlyContinue | ForEach-Object {
    $mb = [math]::Round($_.Length / 1MB, 2)
    Write-Host "[build-android-apk] OK: $($_.FullName) ($mb MB / $($_.Length) bytes)"
}
