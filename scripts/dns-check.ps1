# dns-check.ps1 - MawtEmail 域名 DNS 投递健康核查
# 用法: .\scripts\dns-check.ps1 [-Domain mawt.cc] [-MailHost mail.mawt.cc] [-DKIMSelector mawtemail]
# 功能: 通过 DNS-over-HTTPS(dns.google)解析 MX / A / SPF(含 mx 机制展开) / DKIM / DMARC / PTR,
#       输出每项状态与投递健康结论(对标阿里云/Gmail 拒收排查)。
# 说明: 使用 DoH 查询可避免本地 DNS 劫持/污染导致的误判;需本机可访问 https://dns.google。
param(
    [string]$Domain = "mawt.cc",
    [string]$MailHost = "mail.mawt.cc",
    [string]$DKIMSelector = "mawtemail",
    [string]$DoH = "https://dns.google/resolve"
)

$ErrorActionPreference = "Stop"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch {}
$sep = "=" * 64

function Invoke-DohQuery([string]$name, [string]$type) {
    # 注意:变量名后可含 '?'(如 $DoH?name 会被解析为变量 DoH?name),必须用 + 拼接避免歧义
    $u = $DoH + "?name=" + [uri]::EscapeDataString($name) + "&type=" + $type
    $resp = Invoke-RestMethod -Uri $u -TimeoutSec 15
    if ($resp.Status -ne 0) { return @() }   # NXDOMAIN 等
    return @($resp.Answer | ForEach-Object { $_.data })
}

function Write-Section([string]$title) {
    Write-Host ""
    Write-Host $sep -ForegroundColor DarkGray
    Write-Host "[$title]" -ForegroundColor Cyan
    Write-Host $sep -ForegroundColor DarkGray
}

# ---------- 1. MX 记录 ----------
Write-Section "1. MX 记录"
$mxRaw = @(Invoke-DohQuery $Domain "MX")
$mx = @()
foreach ($m in $mxRaw) {
    $parts = $m -split '\s+'
    $mx += [pscustomobject]@{ Preference = [int]$parts[0]; Host = $parts[1].TrimEnd('.') }
}
if ($mx.Count -eq 0) {
    Write-Host "  [FAIL] 无 MX 记录,无法收信" -ForegroundColor Red
} else {
    foreach ($m in ($mx | Sort-Object Preference)) {
        Write-Host ("  MX pref={0} host={1}" -f $m.Preference, $m.Host) -ForegroundColor Green
    }
}

# ---------- 2. mail 主机 A 记录 ----------
Write-Section "2. mail 主机 A 记录"
$ips = @(Invoke-DohQuery $MailHost "A")
if ($ips.Count -eq 0) {
    Write-Host "  [FAIL] $MailHost 无 A 记录" -ForegroundColor Red
} else {
    foreach ($ip in $ips) {
        Write-Host "  $MailHost -> $ip" -ForegroundColor Green
    }
}

# ---------- 3. SPF 展开 ----------
Write-Section "3. SPF 记录(展开 mx 机制)"
$spf = @(Invoke-DohQuery $Domain "TXT") | Where-Object { $_ -like "v=spf1*" }
if (-not $spf) {
    Write-Host "  [FAIL] 无 SPF 记录" -ForegroundColor Red
} else {
    Write-Host "  TXT: $spf"
    if ($spf -match "mx") {
        $spfIps = @()
        foreach ($m in $mx) {
            $spfIps += @(Invoke-DohQuery $m.Host "A")
        }
        $spfIps = @($spfIps | Sort-Object -Unique)
        Write-Host "  mx 展开 => $($spfIps -join ', ')"
        foreach ($ip in $ips) {
            if ($spfIps -contains $ip) {
                Write-Host "  [OK] 服务器 IP $ip 在 SPF 授权集合内" -ForegroundColor Green
            } else {
                Write-Host "  [FAIL] 服务器 IP $ip 不在 SPF 授权集合内(mx 机制不匹配)" -ForegroundColor Red
            }
        }
    } elseif ($spf -match "ip4:\S+") {
        Write-Host "  [INFO] SPF 含显式 ip4 机制,需人工核对服务器 IP"
    }
}

# ---------- 4. DKIM ----------
Write-Section "4. DKIM(选择器 $DKIMSelector)"
$dkimName = "$DKIMSelector._domainkey.$Domain"
$dkim = @(Invoke-DohQuery $dkimName "TXT")
if (-not $dkim) {
    Write-Host "  [FAIL] 无 DKIM 记录($dkimName)" -ForegroundColor Red
} else {
    $dkimVal = $dkim -join ""
    Write-Host "  TXT: $($dkimVal.Substring(0, [Math]::Min(80, $dkimVal.Length)))..."
    if ($dkimVal -like "v=DKIM1*" -and $dkimVal -match "p=") {
        Write-Host "  [OK] DKIM 记录格式正确" -ForegroundColor Green
    } else {
        Write-Host "  [WARN] DKIM 记录格式异常" -ForegroundColor Yellow
    }
}

# ---------- 5. DMARC ----------
Write-Section "5. DMARC"
$dmarc = @(Invoke-DohQuery "_dmarc.$Domain" "TXT")
if (-not $dmarc) {
    Write-Host "  [WARN] 无 DMARC 记录(建议配置 p=none 起步)" -ForegroundColor Yellow
} else {
    Write-Host "  TXT: $dmarc"
    $dmarcTxt = ($dmarc | Out-String).Trim()
    if ($dmarcTxt -match "p=(none|quarantine|reject)") {
        Write-Host "  [OK] DMARC 策略: $($Matches[1])" -ForegroundColor Green
    }
}

# ---------- 6. PTR 反解 ----------
Write-Section "6. PTR 反向解析(云厂商处配置,阿里云/Gmail 拒收关键项)"
if ($ips.Count -gt 0) {
    foreach ($ip in $ips) {
        $octets = $ip -split '\.'
        $rev = "$($octets[3]).$($octets[2]).$($octets[1]).$($octets[0]).in-addr.arpa"
        $ptr = @(Invoke-DohQuery $rev "PTR")
        if ($ptr.Count -eq 0) {
            Write-Host "  [FAIL] $ip 无 PTR 记录(需在云厂商控制台配置反向解析)" -ForegroundColor Red
        } else {
            foreach ($p in $ptr) {
                Write-Host "  $ip -> $p"
                if ($p.TrimEnd('.') -ieq $MailHost) {
                    Write-Host "  [OK] PTR 与 HELO 主机名 $MailHost 一致" -ForegroundColor Green
                } else {
                    Write-Host "  [WARN] PTR($p) 与 HELO 主机名($MailHost)不一致,部分服务商可能拒收" -ForegroundColor Yellow
                }
            }
        }
    }
}

# ---------- 结论 ----------
Write-Section "结论"
$failCount = 0
if ($mx.Count -eq 0) { $failCount++ }
if ($ips.Count -eq 0) { $failCount++ }
if (-not $spf) { $failCount++ }
if (-not $dkim) { $failCount++ }
if ($failCount -eq 0) {
    Write-Host "  DNS 基础记录齐备。" -ForegroundColor Green
    if ($ptr.Count -eq 0 -and $ips.Count -gt 0) {
        Write-Host "  仍缺 PTR 反解:请到云厂商控制台将 $($ips -join ',') 的反向解析指向 $MailHost," -ForegroundColor Yellow
        Write-Host "  配置后阿里云/Gmail 拒收概率显著下降。454 为临时拒收,队列会自动重试。" -ForegroundColor Yellow
    } else {
        Write-Host "  各记录健康,若仍有拒收,重点排查 IP 信誉(新机房 IP 有观察期)。" -ForegroundColor Yellow
    }
} else {
    Write-Host "  发现 $failCount 项缺失,先补齐再排查投递问题。" -ForegroundColor Red
}
