# IMAP 端到端测试脚本:用原始 TCP 会话模拟邮件客户端完整流程。
# 覆盖:登录 → 列文件夹 → 选信箱 → FETCH → STORE → SEARCH → APPEND → COPY/MOVE → UID 命令 → EXPUNGE。
# 用法: .\scripts\imap-test.ps1 [-Port 52143] [-User alice@example.com] [-Pass AliceTest@9x2]
param(
    [int]$Port = 52143,
    [string]$User = "alice@example.com",
    [string]$Pass = "AliceTest@9x2"
)

$ErrorActionPreference = "Stop"
$client = [System.Net.Sockets.TcpClient]::new("127.0.0.1", $Port)
$stream = $client.GetStream()
$reader = [System.IO.StreamReader]::new($stream)
$writer = [System.IO.StreamWriter]::new($stream)
$writer.AutoFlush = $true
$tagCount = 0

function Read-Reply {
    $lines = @()
    while ($true) {
        $line = $reader.ReadLine()
        if ($null -eq $line) { break }
        $lines += $line
        # 多行响应:以 * 或 + 开头,直到出现 "tag OK/NO/BAD" 结束
        if ($line -match '^[A-Z0-9]+ (OK|NO|BAD) ') { break }
        if ($line -match '^\+ ') { break }  # 中间响应(如 IDLE 的 + idling)
    }
    Write-Host ($lines -join "`n") -ForegroundColor DarkGray
    $last = $lines[-1]
    if ($null -eq $last -or $last -notmatch '^[A-Z0-9]+ (OK|NO|BAD)') { throw "IMAP 响应异常: $($lines -join ' | ')" }
    if ($last -notmatch ' OK ') { throw "IMAP 命令失败: $last" }
}

function Send-Cmd([string]$line) {
    $tagCount++
    $tag = "A{0:D3}" -f $tagCount
    $writer.WriteLine("$tag $line")
    Read-Reply
}

try {
    Write-Host "== 1. 连接与登录 ==" -ForegroundColor Cyan
    $greet = $reader.ReadLine()
    Write-Host $greet -ForegroundColor DarkGray
    if ($greet -notmatch '^\* OK') { throw "问候异常: $greet" }
    Send-Cmd "CAPABILITY"
    Send-Cmd "LOGIN $User $Pass"

    Write-Host "== 2. 列文件夹 ==" -ForegroundColor Cyan
    Send-Cmd 'LIST "" "*"'
    Send-Cmd 'LSUB "" "*"'

    Write-Host "== 3. 选择收件箱 ==" -ForegroundColor Cyan
    Send-Cmd "SELECT INBOX"

    Write-Host "== 4. FETCH 元数据 ==" -ForegroundColor Cyan
    Send-Cmd "FETCH 1:* (FLAGS UID RFC822.SIZE INTERNALDATE ENVELOPE)"
    Send-Cmd "FETCH 1 (BODY.PEEK[HEADER.FIELDS (FROM SUBJECT DATE)])"

    Write-Host "== 5. STORE 标记已读/星标 ==" -ForegroundColor Cyan
    Send-Cmd "STORE 1 +FLAGS (\Seen \Flagged)"
    Send-Cmd "FETCH 1 (FLAGS)"

    Write-Host "== 6. SEARCH ==" -ForegroundColor Cyan
    Send-Cmd "SEARCH ALL"
    Send-Cmd "SEARCH UNSEEN"
    Send-Cmd 'SEARCH SUBJECT "test"'
    Send-Cmd 'SEARCH OR FROM alice@example.com SUBJECT hello'
    Send-Cmd "UID SEARCH ALL"

    Write-Host "== 7. APPEND 到发件箱 ==" -ForegroundColor Cyan
    $mail = "From: bob@example.com`r`nTo: alice@example.com`r`nSubject: IMAP append test`r`nDate: Sat, 08 Aug 2026 10:00:00 +0800`r`n`r`nAppended by IMAP test.`r`n"
    $bytes = [Text.Encoding]::UTF8.GetBytes($mail)
    $tagCount++
    $tag = "A{0:D3}" -f $tagCount
    $writer.WriteLine("$tag APPEND Sent (\Seen) {$($bytes.Length)}")
    # 等待继续响应
    $cont = $reader.ReadLine()
    Write-Host $cont -ForegroundColor DarkGray
    if ($cont -notmatch '^\+') { throw "APPEND 未收到继续响应: $cont" }
    $stream.Write($bytes, 0, $bytes.Length)
    $stream.Write([Text.Encoding]::ASCII.GetBytes("`r`n"), 0, 2)
    $stream.Flush()
    Read-Reply

    Write-Host "== 8. COPY / MOVE ==" -ForegroundColor Cyan
    Send-Cmd "COPY 1 Trash"
    Send-Cmd "SELECT Trash"
    Send-Cmd "UID FETCH 1:* (FLAGS UID)"
    Send-Cmd "SELECT INBOX"
    Send-Cmd "MOVE 1 Trash"

    Write-Host "== 9. UID EXPUNGE ==" -ForegroundColor Cyan
    Send-Cmd "SELECT Trash"
    Send-Cmd "STORE 1 +FLAGS (\Deleted)"
    Send-Cmd "UID EXPUNGE 1:*"
    Send-Cmd "EXPUNGE"
    Send-Cmd "STATUS INBOX (MESSAGES UNSEEN UIDNEXT UIDVALIDITY)"

    Write-Host "== 10. 自定义文件夹 ==" -ForegroundColor Cyan
    # 注:Archive 已是内置文件夹,改用临时名验证 CREATE/DELETE(Archive 为 V4 内置文件夹)
    Send-Cmd "CREATE ZTestFolder"
    Send-Cmd 'LIST "" "*"'
    Send-Cmd "DELETE ZTestFolder"
    Send-Cmd 'LIST "" "*"'

    Write-Host "== 11. 登出 ==" -ForegroundColor Cyan
    Send-Cmd "LOGOUT"
    $client.Close()
    Write-Host "IMAP 全流程测试通过" -ForegroundColor Green
}
catch {
    Write-Host "IMAP 测试失败: $_" -ForegroundColor Red
    $client.Close()
    exit 1
}
