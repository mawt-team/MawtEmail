# 安卓 App 图标生成脚本
# 目标:App 图标与 Webmail 登录页图标(web/public/logo.png)保持一致。
# 用法(Windows PowerShell):
#   .\mobile\scripts\generate-icons.ps1
# 流程:
#   1. 把 web/public/logo.png 无损放大重采样为 1024x1024(电容器 assets 工具要求的源图尺寸)
#   2. 若 mobile/android 工程已生成(npx cap add android),调用 @capacitor/assets 生成全套 mipmap 图标
# 注意:android/ 工程不入库(.gitignore),CI 与本机构建时都应在 cap sync 前执行本脚本。

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)  # 仓库根
$logo = Join-Path $root "web\public\logo.png"
$assetsDir = Join-Path $root "mobile\assets"
$outIcon = Join-Path $assetsDir "icon.png"
$androidDir = Join-Path $root "mobile\android"

if (-not (Test-Path $logo)) {
    Write-Error "未找到源图标: $logo"
    exit 1
}

Add-Type -AssemblyName System.Drawing

# 1) 重采样为 1024x1024(高质量双三次插值,保持与登录页一致的图案)
New-Item -ItemType Directory -Force -Path $assetsDir | Out-Null
$src = [System.Drawing.Image]::FromFile($logo)
try {
    $bmp = New-Object System.Drawing.Bitmap 1024, 1024
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    try {
        $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
        $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
        $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
        $g.CompositingQuality = [System.Drawing.Drawing2D.CompositingQuality]::HighQuality
        $g.DrawImage($src, 0, 0, 1024, 1024)
    }
    finally { $g.Dispose() }
    $bmp.Save($outIcon, [System.Drawing.Imaging.ImageFormat]::Png)
    $bmp.Dispose()
}
finally { $src.Dispose() }
Write-Host "已生成 1024x1024 源图: $outIcon"

# 2) 若 android 工程存在,生成全套图标资源
if (Test-Path $androidDir) {
    Write-Host "检测到 android 工程,调用 @capacitor/assets 生成图标资源..."
    Push-Location (Join-Path $root "mobile")
    try {
        npx --yes @capacitor/assets generate --android --iconBackgroundColor "#0b0e14" --iconBackgroundColorDark "#0b0e14" --splashBackgroundColor "#0b0e14" --splashBackgroundColorDark "#0b0e14"
        if ($LASTEXITCODE -ne 0) {
            Write-Error "@capacitor/assets 执行失败,请检查网络(npx 需下载该工具)"
            exit 1
        }
    }
    finally { Pop-Location }
    Write-Host "图标资源已生成,重新构建 APK 即可生效(npx cap sync android; gradlew assembleDebug)"
}
else {
    Write-Host "未找到 mobile/android 工程(未执行过 npx cap add android)。"
    Write-Host "首次构建时按 README 顺序执行:npx cap add android 后重新运行本脚本。"
}
