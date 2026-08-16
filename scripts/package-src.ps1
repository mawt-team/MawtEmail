#requires -Version 5.1
# ============================================================
# MawtEmail 源码一键打包(1Panel 线上部署用)
#   用法:
#     powershell -ExecutionPolicy Bypass -File scripts\package-src.ps1
#       # 自动从 CHANGELOG.md 读取最新版本号(如 0.0.26 -> mawt-src-v0026.zip)
#     powershell -ExecutionPolicy Bypass -File scripts\package-src.ps1 -Version v0027
#       # 手动指定版本号
#     powershell -ExecutionPolicy Bypass -File scripts\package-src.ps1 -OutDir D:\out
#       # 自定义输出目录(默认 仓库根\certificate)
#   输出: mawt-src-<版本>.zip,内容直接位于 zip 根(Dockerfile 同级)
# ============================================================
param(
    [string]$Version = "",
    [string]$OutDir = ""
)

$ErrorActionPreference = "Stop"
# 统一 UTF-8 输出,避免中文在 GBK 控制台/重定向时乱码
$OutputEncoding = [System.Text.UTF8Encoding]::new($false)
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$src = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path

# ---------- 1. 解析版本号 ----------
if (-not $Version) {
    $head = Get-Content (Join-Path $src "CHANGELOG.md") -TotalCount 40 -Encoding UTF8 |
        Select-String -Pattern "^\s*##\s*\[([0-9]+\.[0-9]+\.[0-9]+)\]" | Select-Object -First 1
    if (-not $head) { throw "无法从 CHANGELOG.md 解析版本号,请用 -Version 手动指定(如 -Version v0027)" }
    $ver = $head.Matches[0].Groups[1].Value
    $Version = "v{0:0000}" -f [int]($ver.Split(".")[2])
}
if ($Version -notmatch "^v\d+$") { throw "版本号格式应为 vXXXX(如 v0027),实际: $Version" }

if (-not $OutDir) { $OutDir = Join-Path $src "certificate" }
if (-not (Test-Path $OutDir)) { New-Item -ItemType Directory -Path $OutDir -Force | Out-Null }
$outZip = Join-Path $OutDir "mawt-src-$Version.zip"
$stage = Join-Path $src ".cache\pkg-$Version"
$tmpZip = "$stage.zip"

Write-Host "==> 打包版本: $Version" -ForegroundColor Cyan
Write-Host "==> 输出文件: $outZip"

# ---------- 2. 暂存复制(排除顶层目录) ----------
$excludeTop = @(
    ".git", ".cache", ".idea", ".qoder", ".qoderignore",
    "node_modules", "dist", "bin", "data", "keys", "logs", "db",
    "certificate", "mobile", "website", "docs"
)
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Path $stage | Out-Null

Get-ChildItem $src -Force | Where-Object { $_.Name -notin $excludeTop } | ForEach-Object {
    if ($_.PSIsContainer) { Copy-Item $_.FullName $stage -Recurse -Force }
    else { Copy-Item $_.FullName $stage -Force }
}

# ---------- 3. 清理嵌套产物/敏感文件 ----------
Get-ChildItem $stage -Recurse -Directory -Force |
    Where-Object { $_.Name -in @("node_modules", "dist", "admindist", "test-results", "playwright-report", ".turbo", "coverage") } |
    Remove-Item -Recurse -Force

Get-ChildItem $stage -Recurse -File -Force | Where-Object {
    $_.Name -in @("config.local.yaml", "config.yaml", "config.local.yml") -or
    ($_.Name -match "^\.env(\.|$)" -and $_.Name -ne ".env.example") -or
    $_.Extension -eq ".exe" -or
    $_.Extension -eq ".tsbuildinfo" -or
    $_.Name -eq "DEV_CREDENTIALS.md"
} | Remove-Item -Force

# ---------- 4. 打包(.NET ZipFile:正斜杠路径,1Panel 解压兼容) ----------
Add-Type -AssemblyName System.IO.Compression.FileSystem
if (Test-Path $tmpZip) { Remove-Item $tmpZip -Force }
[System.IO.Compression.ZipFile]::CreateFromDirectory($stage, $tmpZip, [System.IO.Compression.CompressionLevel]::Optimal, $false)
if (Test-Path $outZip) { Remove-Item $outZip -Force }
Move-Item $tmpZip $outZip -Force

# ---------- 5. 完整性自检 ----------
$z = [System.IO.Compression.ZipFile]::OpenRead($outZip)
# 统一为正斜杠路径再做匹配
$names = $z.Entries.FullName | ForEach-Object { $_ -replace "\\", "/" }
$sizeMB = [math]::Round(($z.Entries | Measure-Object Length -Sum).Sum / 1MB, 2)
$z.Dispose()

$required = @("Dockerfile", "go.mod", "config.docker.yaml", "web/package.json", "admin/package.json", "cmd/mawtemail/main.go", "internal/web/embed.go")
$missing = $required | Where-Object { $_ -notin $names }
if ($missing) { throw "打包自检失败,缺少关键文件: $($missing -join ', ')" }

# 正斜杠路径中包含反斜杠视为异常(1Panel 解压会损坏)
$backslash = $names | Where-Object { $_ -match "\\" }
if ($backslash) { throw "打包自检失败,zip 内存在反斜杠路径(1Panel 无法解压): $($backslash | Select-Object -First 3)" }

$forbidden = $names | Where-Object {
    $_ -like "*/node_modules/*" -or $_ -like "*/dist/*" -or
    $_ -match "config\.local\.yaml$|config\.yaml$|\.env(local)?$|DEV_CREDENTIALS" -or
    $_ -like "*/keys/*" -or $_ -like "*/data/*" -or $_ -like "*/logs/*"
}
if ($forbidden) { throw "打包自检失败,包含敏感/冗余文件: $($forbidden -join ', ')" }

Write-Host "==> 完成: $outZip ($sizeMB MB, $($names.Count) 个文件)" -ForegroundColor Green
Write-Host "==> 上传到 1Panel 后: 解压覆盖 -> docker build -t mawtemail:$Version . -> 重建容器"
