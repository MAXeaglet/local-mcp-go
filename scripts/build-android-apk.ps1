$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

Write-Host "1/4 Building Go core for android/arm64 (zero CGo)..."
$env:CGO_ENABLED = "0"
$env:GOOS = "android"
$env:GOARCH = "arm64"
New-Item -ItemType Directory -Force -Path dist | Out-Null
go build -trimpath -ldflags="-s -w" -o dist\localmcp-android-arm64 ./cmd/localmcp
Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue

Write-Host "2/4 Preparing bundled cloudflared (linux-arm64) for Android W^X..."
$cfCache = Join-Path $repoRoot "dist\cloudflared-linux-arm64"
if (-not (Test-Path $cfCache) -or ((Get-Item $cfCache).Length -lt 1048576)) {
    $cfUrl = "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-arm64"
    $cfTmp = "$cfCache.tmp"
    & curl.exe -fL --retry 3 --connect-timeout 20 -o $cfTmp $cfUrl
    if ($LASTEXITCODE -ne 0) { throw "Failed to download cloudflared-linux-arm64 from $cfUrl" }
    Move-Item -Force $cfTmp $cfCache
}

Write-Host "3/4 Copying Go core, cloudflared & launcher icon into Android project..."
$jniDir = Join-Path $repoRoot "android\app\src\main\jniLibs\arm64-v8a"
$iconDir = Join-Path $repoRoot "android\app\src\main\res\mipmap-xxhdpi"
New-Item -ItemType Directory -Force -Path $jniDir, $iconDir | Out-Null
Copy-Item -Force (Join-Path $repoRoot "dist\localmcp-android-arm64") (Join-Path $jniDir "liblocalmcp.so")
Copy-Item -Force $cfCache (Join-Path $jniDir "libcloudflared.so")
if (Test-Path (Join-Path $repoRoot "internal\ui\public\favicon.png")) {
    Copy-Item -Force (Join-Path $repoRoot "internal\ui\public\favicon.png") (Join-Path $iconDir "ic_launcher.png")
}

Write-Host "4/4 Building Android APK with Gradle..."
$gradleBat = Get-ChildItem "$env:USERPROFILE\.gradle\wrapper\dists\gradle-8.14.5-bin" -Recurse -Filter "gradle.bat" -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty FullName
if (-not $gradleBat) {
    $gradleCmd = Get-Command gradle -ErrorAction SilentlyContinue
    if ($gradleCmd) { $gradleBat = $gradleCmd.Source }
}
if (-not $gradleBat) {
    throw "Gradle 8.14.5 not found. Please install Gradle or open android/ in Android Studio."
}

Push-Location (Join-Path $repoRoot "android")
try {
    & $gradleBat assembleDebug --no-daemon
    if ($LASTEXITCODE -ne 0) { throw "Gradle build failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}

$apkSrc = Join-Path $repoRoot "android\app\build\outputs\apk\debug\app-debug.apk"
$apkDst = Join-Path $repoRoot "dist\localmcp-android-arm64.apk"
Copy-Item -Force $apkSrc $apkDst
Get-Item $apkDst | Select-Object Name, Length, LastWriteTime
