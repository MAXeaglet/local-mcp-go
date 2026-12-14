$ErrorActionPreference = "Stop"
$env:CGO_ENABLED = "0"
New-Item -ItemType Directory -Force -Path dist | Out-Null

$targets = @(
  @{ goos="windows"; goarch="amd64"; out="dist\localmcp-windows-amd64.exe" },
  @{ goos="windows"; goarch="arm64"; out="dist\localmcp-windows-arm64.exe" },
  @{ goos="linux";   goarch="amd64"; out="dist\localmcp-linux-amd64" },
  @{ goos="linux";   goarch="arm64"; out="dist\localmcp-linux-arm64" },
  @{ goos="darwin";  goarch="amd64"; out="dist\localmcp-darwin-amd64" },
  @{ goos="darwin";  goarch="arm64"; out="dist\localmcp-darwin-arm64" }
)

foreach ($t in $targets) {
  Write-Host "Building $($t.goos)/$($t.goarch) -> $($t.out)"
  $env:GOOS = $t.goos
  $env:GOARCH = $t.goarch
  go build -ldflags="-s -w" -o $t.out ./cmd/localmcp
}
Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
Copy-Item -Force dist\localmcp-windows-amd64.exe localmcp.exe
Get-ChildItem dist\ | Format-Table Name, Length, LastWriteTime -AutoSize
