$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

Write-Host "1/3 Building Go core for android/arm64 (zero CGo)..."
$env:CGO_ENABLED = "0"
$env:GOOS = "android"
$env:GOARCH = "arm64"
New-Item -ItemType Directory -Force -Path dist | Out-Null
go build -trimpath -ldflags="-s -w" -o dist\localmcp-android-arm64 ./cmd/localmcp
Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue

Write-Host "2/3 Copying Go core binary & launcher icon into Android project..."
$jniDir = Join-Path $repoRoot "android\app\src\main\jniLibs\arm64-v8a"
$iconDir = Join-Path $repoRoot "android\app\src\main\res\mipmap-xxhdpi"
New-Item -ItemType Directory -Force -Path $jniDir, $iconDir | Out-Null
Copy-Item -Force (Join-Path $repoRoot "dist\localmcp-android-arm64") (Join-Path $jniDir "liblocalmcp.so")
if (Test-Path (Join-Path $repoRoot "internal\ui\public\favicon.png")) {
    Copy-Item -Force (Join-Path $repoRoot "internal\ui\public\favicon.png") (Join-Path $iconDir "ic_launcher.png")
}

Write-Host "3/3 Building Android APK with Gradle..."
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
