# SMTP 端到端测试脚本:用原始 TCP 会话模拟邮件客户端发信。
# 用法: .\scripts\smtp-test.ps1 -Port 2525 -From alice@example.com -To bob@example.com [-AuthUser user -AuthPass pass]
param(
    [Parameter(Mandatory=$true)][string]$Port,
    [Parameter(Mandatory=$true)][string]$From,
    [Parameter(Mandatory=$true)][string]$To,
    [string]$Subject = "MawtEmail test",
    [string]$AuthUser = "",
    [string]$AuthPass = ""
)

$ErrorActionPreference = "Stop"
$client = [System.Net.Sockets.TcpClient]::new("127.0.0.1", [int]$Port)
$stream = $client.GetStream()
$reader = [System.IO.StreamReader]::new($stream)
$writer = [System.IO.StreamWriter]::new($stream)
$writer.AutoFlush = $true

function Read-Reply {
    $lines = @()
    while ($true) {
        $line = $reader.ReadLine()
        if ($null -eq $line) { break }
        $lines += $line
        if ($line.Length -lt 4 -or $line[3] -ne '-') { break }
    }
    Write-Host ($lines -join "`n") -ForegroundColor DarkGray
    # 2xx 成功,3xx 中间响应(如 DATA 的 354)均视为正常
    if ($lines.Count -eq 0 -or $lines[-1][0] -notin '2','3') { throw "SMTP 响应异常: $($lines -join ' | ')" }
}

Read-Reply  # 220
$writer.WriteLine("EHLO test.local"); Read-Reply  # 250 列表

if ($AuthUser) {
    $plain = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes("`0$AuthUser`0$AuthPass"))
    $writer.WriteLine("AUTH PLAIN $plain"); Read-Reply  # 235
}

$writer.WriteLine("MAIL FROM:<$From>"); Read-Reply
$writer.WriteLine("RCPT TO:<$To>"); Read-Reply
$writer.WriteLine("DATA"); Read-Reply  # 354
$body = "From: $From`r`nTo: $To`r`nSubject: $Subject`r`nDate: $(Get-Date -Format 'r')`r`n`r`nHello from MawtEmail SMTP test.`r`n.`r`n"
$writer.Write($body)
$writer.Flush()
Read-Reply  # 250 queued
$writer.WriteLine("QUIT"); Read-Reply  # 221

$client.Close()
Write-Host "SMTP 发送成功: $From -> $To" -ForegroundColor Green
