# export-db.ps1 — 把 migrations/ 合并导出到 db/
# 用法: powershell -ExecutionPolicy Bypass -File scripts\export-db.ps1
# 产物:
#   db\schema.sql   按编号顺序合并的完整建库脚本(001_xxx.sql ~ 0NN_xxx.sql)
#
# 说明: migrations/ 是权威来源(程序启动时按目录自动执行);
#       db\schema.sql 仅作为发布/审阅用合并快照, 每次新增迁移后重新运行本脚本即可。

$ErrorActionPreference = 'Stop'

$root  = Split-Path -Parent $PSScriptRoot
$mig   = Join-Path $root 'migrations'
$out   = Join-Path $root 'db'

if (-not (Test-Path $mig)) { throw "找不到 migrations 目录: $mig" }
New-Item -ItemType Directory -Force -Path $out | Out-Null

$files = Get-ChildItem -Path $mig -Filter '*.sql' | Sort-Object Name
if ($files.Count -eq 0) { throw "migrations 目录下没有 SQL 文件" }

$header = @"
-- ============================================================
-- MawtEmail 数据库结构(合并导出)
-- 由 scripts\export-db.ps1 自动生成, 请勿手工编辑;
-- 权威来源: migrations\ 目录(编号递增, 程序启动自动执行)。
-- 生成时间: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')
-- 包含迁移: $($files.Count) 个文件($($files[0].Name) ~ $($files[-1].Name))
--
-- 全新部署时无需手工执行本文件, 服务启动会自动迁移;
-- 仅用于审阅 schema 或离线建库场景:
--   psql -U <user> -d mawtemail -f db\schema.sql
-- ============================================================

BEGIN;

"@

$body = New-Object System.Text.StringBuilder
[void]$body.AppendLine($header)

foreach ($f in $files) {
    [void]$body.AppendLine("-- -------------------------")
    [void]$body.AppendLine("-- $($f.Name)")
    [void]$body.AppendLine("-- -------------------------")
    $content = Get-Content $f.FullName -Raw
    $content = $content.TrimEnd()
    [void]$body.AppendLine($content)
    [void]$body.AppendLine("")
}

[void]$body.AppendLine("COMMIT;")

$target = Join-Path $out 'schema.sql'
[System.IO.File]::WriteAllText($target, $body.ToString(), (New-Object System.Text.UTF8Encoding $false))
Write-Host "已导出: $target"
Write-Host "文件大小: $([math]::Round((Get-Item $target).Length / 1KB, 1)) KB"
