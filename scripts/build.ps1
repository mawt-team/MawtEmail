# MawtEmail build script: frontend -> embed -> Go binaries
# Usage: .\scripts\build.ps1
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

# 1. Build frontend
Write-Host "==> Building frontend (web/)" -ForegroundColor Cyan
Push-Location web
npm.cmd run build
if ($LASTEXITCODE -ne 0) { throw "Frontend build failed" }
Pop-Location

# 2. Copy dist into internal/web/dist for go:embed
Write-Host "==> Copying frontend dist to internal/web/dist" -ForegroundColor Cyan
$dist = Join-Path $root "internal\web\dist"
if (Test-Path $dist) { Remove-Item $dist -Recurse -Force }
Copy-Item (Join-Path $root "web\dist") $dist -Recurse

# 2b. Build admin console and copy for go:embed
Write-Host "==> Building admin console (admin/)" -ForegroundColor Cyan
Push-Location admin
npm.cmd run build
if ($LASTEXITCODE -ne 0) { throw "Admin build failed" }
Pop-Location
Write-Host "==> Copying admin dist to internal/web/admindist" -ForegroundColor Cyan
$adist = Join-Path $root "internal\web\admindist"
if (Test-Path $adist) { Remove-Item $adist -Recurse -Force }
Copy-Item (Join-Path $root "admin\dist") $adist -Recurse

# 3. Build Go binaries
Write-Host "==> Building Go binaries" -ForegroundColor Cyan
$go = "C:\Program Files\Go\bin\go.exe"
# 版本号:优先取仓库 tag(如 v0.1.0),否则用最近一次提交短哈希(开发构建)
$ver = "dev"
try {
    $tag = git describe --tags --abbrev=0 2>$null
    if ($LASTEXITCODE -eq 0 -and $tag) { $ver = $tag.TrimStart('v') }
    else {
        $rev = git rev-parse --short HEAD 2>$null
        if ($LASTEXITCODE -eq 0 -and $rev) { $ver = "dev-$rev" }
    }
} catch { }
$ldflags = "-X github.com/mawtemail/mawtemail/internal/api.Version=$ver"
& $go build -ldflags $ldflags -o (Join-Path $root "bin\mawtemail.exe") .\cmd\mawtemail
if ($LASTEXITCODE -ne 0) { throw "Go build failed" }
& $go build -ldflags $ldflags -o (Join-Path $root "bin\mawtctl.exe") .\cmd\mawtctl
if ($LASTEXITCODE -ne 0) { throw "mawtctl build failed" }

Write-Host "Build complete: bin\mawtemail.exe" -ForegroundColor Green
