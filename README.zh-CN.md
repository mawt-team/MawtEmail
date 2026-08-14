<div align="center">

# MawtEmail

**自托管邮件服务器：SMTP + IMAP + POP3 + 现代 Webmail，一个 Go 二进制全部搞定。**

<p>
  <a href="https://github.com/mawt-dev/MawtEmail/releases"><img src="https://img.shields.io/github/v/release/mawt-dev/MawtEmail?style=for-the-badge" alt="最新版本" /></a>
  <a href="https://github.com/mawt-dev/MawtEmail/releases"><img src="https://img.shields.io/github/downloads/mawt-dev/MawtEmail/total?style=for-the-badge" alt="下载量" /></a>
  <a href="https://github.com/mawt-dev/MawtEmail/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/mawt-dev/MawtEmail/ci.yml?style=for-the-badge" alt="CI" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-blue?style=for-the-badge" alt="许可证" /></a>
</p>

<p>
  <a href="https://mawt.cc"><strong>官网</strong></a>
  ·
  <a href="https://mail.mawt.cc"><strong>Webmail 客户端</strong></a>
  ·
  <a href="README.md">English</a>
</p>

</div>

## MawtEmail 是什么？

MawtEmail 是一套部署在自己服务器上的完整邮件系统：直接通过 SMTP 与互联网收发邮件，邮件以文件形式存在自己磁盘上，用户用内置 Webmail 或任意桌面客户端（Outlook / Foxmail / Thunderbird）收发。不需要中转服务，没有按用户的授权费——把 MX 记录指过来，它就开始收信。

<table>
  <tr>
    <td width="50%">
      <h3>协议栈完整</h3>
      <p>25 端口收信（MX），587（STARTTLS）与 465（隐式 TLS）提交发信，993 提供 IMAP4rev1 供桌面客户端同步，POP3 一并支持。</p>
    </td>
    <td width="50%">
      <h3>Webmail 内置</h3>
      <p>React 客户端直接编译进二进制：登录、收件箱、读信、写信、搜索、日历、通讯录、云附件。前端不用单独部署。</p>
    </td>
  </tr>
  <tr>
    <td>
      <h3>送达率开箱即用</h3>
      <p>出站 DKIM 签名，入站 SPF / DKIM 校验，DMARC 策略处置，灰名单、DNSBL 与可选 ClamAV 扫描。Let's Encrypt 或自签证书均可。</p>
    </td>
    <td>
      <h3>单二进制、两个容器</h3>
      <p>服务端是单个 Go 二进制（前端已嵌入）。部署就是一条 <code>docker compose up</code>（应用 + PostgreSQL），1Panel 应用商店更是一键安装。</p>
    </td>
  </tr>
</table>

## 功能特性

- **SMTP 服务器** — MX 收信（25）+ 客户端提交（587 STARTTLS / 465 隐式 TLS），STARTTLS 遵循 RFC 3207
- **IMAP / POP3** — IMAP4rev1（993，支持 UIDPLUS / MOVE / IDLE 与文件夹管理）、POP3（STLS）
- **Webmail** — React 19 + Tailwind CSS 4 三栏界面：会话视图、回复 / 全部回复 / 转发、批量操作、.eml 导出、定时发送与撤回
- **管理端控制台** — 同二进制独立端口：域名 / 用户 / 别名 / 邮件组 / 外发队列 / DMARC 报告
- **安全** — DKIM（RFC 6376）、SPF（RFC 7208）、DMARC、TOTP 双因素、argon2id 密码哈希、登录审计与设备管理
- **反垃圾与防病毒** — 灰名单、DNSBL、垃圾文件夹、可选 ClamAV 病毒扫描
- **存储** — Maildir 邮件文件 + PostgreSQL 元数据，异步外发队列自动重试
- **运维** — Prometheus `/metrics`、一键备份、健康检查接口、非 root 容器镜像

## 快速开始

### Docker Compose（任意 Linux 服务器）

```bash
git clone https://github.com/mawt-dev/MawtEmail.git
cd MawtEmail
cp .env.example .env
# 编辑 .env：设置 POSTGRES_PASSWORD 与 MAWT_JWT_SECRET
docker compose up -d --build
```

首次启动会自动创建 `admin@<你的域名>` 管理员账户，随机密码打印在容器日志里：

```bash
docker compose logs mawtemail | grep 默认管理员
```

然后把域名 DNS 指到服务器（MX / SPF / DKIM / DMARC 记录），浏览器打开 `http://<服务器>:52100` 即可登录。完整的部署手册（端口、DNS、密钥、反向代理、1Panel）见 [deploy/README.md](deploy/README.md)。

### 1Panel 应用商店（一键安装）

`deploy/1panel/` 是现成的 1Panel 应用包：上传到服务器的 `/opt/1panel/resource/apps/local`，应用商店点「更新应用列表」，安装时填域名 / SMTP 主机名 / 公网地址即可。初始化脚本自动生成 DKIM 密钥并打印 DNS 记录。详见 [deploy/1panel/README.md](deploy/1panel/README.md)。

### 源码运行（本地开发）

前置：Go 1.26+、Node 22+、PostgreSQL 16。

```bash
createdb mawtemail
cp config.example.yaml config.yaml   # 修改 database.dsn 与 auth.jwt_secret
go run ./cmd/mawtemail -config config.yaml   # 自动执行迁移，监听 :52100

cd web && npm install && npm run dev         # 前端开发服务器，/api 代理到 :52100
```

创建第一个域名与用户：

```bash
go run ./cmd/mawtctl -config config.yaml domain-add --name example.com --primary
go run ./cmd/mawtctl -config config.yaml user-add --domain example.com --local alice --password '强密码' --admin
```

## 桌面端与安卓端

- **Webmail** — 随服务内置，任何浏览器可用；线上服务运行在 <https://mail.mawt.cc>
- **Windows 安装包** — `MawtEmail-windows-amd64.zip`（服务端二进制 + mawtctl + 示例配置），在 [Releases](https://github.com/mawt-dev/MawtEmail/releases) 下载
- **安卓安装包** — `MawtEmail-android.apk`（Webmail 原生封装），在 [Releases](https://github.com/mawt-dev/MawtEmail/releases) 下载

## 数据库结构

表结构以 [`migrations/`](migrations/) 目录下编号递增的 SQL 迁移为准，服务启动时自动执行。[`db/schema.sql`](db/schema.sql) 是全部迁移的合并快照，重新生成：

```powershell
powershell -ExecutionPolicy Bypass -File scripts\export-db.ps1
```

## REST API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/auth/login` | 登录，返回 JWT |
| POST | `/api/v1/auth/refresh` | 刷新令牌 |
| GET | `/api/v1/me` | 当前用户信息 |
| GET | `/api/v1/mailboxes` | 文件夹列表 |
| GET | `/api/v1/mails` | 邮件列表（分页 / 文件夹过滤 / 会话） |
| GET | `/api/v1/mails/{id}` | 邮件详情（正文 / 附件） |
| GET | `/api/v1/mails/{id}/raw` | 下载原始 .eml |
| PATCH / DELETE | `/api/v1/mails/{id}` | 标记 / 移动 / 删除 |
| POST | `/api/v1/mails/batch` | 批量删除 / 移动 / 标记 |
| GET | `/api/v1/search` | 全文搜索 |
| POST | `/api/v1/send` | 发送（回复 / 转发 / 定时） |
| GET | `/api/v1/outbox` | 外发队列（定时 / 撤回） |
| GET/POST/PUT/DELETE | `/api/v1/contacts` | 通讯录 |
| GET/POST/PUT/DELETE | `/api/v1/calendar/events` | 日历事件 |

除登录 / 刷新 / 重置外，均需请求头 `Authorization: Bearer <token>`。

## 技术栈

| 层 | 技术 |
| --- | --- |
| 后端 | Go 1.26（自研 SMTP / IMAP / POP3 / JWT，零框架依赖） |
| 前端 | React 19 + TypeScript + Vite 6 + Tailwind CSS 4 |
| 数据库 | PostgreSQL 16（pgx v5，SQL 迁移） |
| 存储 | Maildir |
| 部署 | 多阶段 Docker 镜像 + Docker Compose + 1Panel 应用包 |

## 项目结构

```
cmd/mawtemail       服务主程序（HTTP + SMTP + 投递队列）
cmd/mawtctl         管理 CLI（域名 / 用户 / 密钥 / 备份）
internal/api        REST API + JWT 认证
internal/smtp       SMTP 服务器（STARTTLS / SMTPS / AUTH / 收信）
internal/imap       IMAP4rev1 服务器
internal/pop3       POP3 服务器
internal/dkim       DKIM 签名与验证
internal/queue      外发投递队列
internal/storage    Maildir 存储
internal/store      PostgreSQL 访问
web/                Webmail 客户端（React）
admin/              管理端控制台（React）
migrations/         编号 SQL 迁移（启动自动执行）
db/                 合并 schema 快照（自动生成）
deploy/             生产部署指南 + 1Panel 应用包
```

## 常见问题

<details>
<summary><strong>能直接给 Gmail / Outlook 发信吗？</strong></summary>

可以，前提是服务器可达且配置正确：放行 25 端口出入站（多数云厂商默认封禁 25 出站，需在控制台申请解封），配好 MX / SPF / DKIM / DMARC 记录，最好再给邮件主机名做 PTR 反解。[deploy/README.md](deploy/README.md) 里有全流程。
</details>

<details>
<summary><strong>需要邮件中继服务吗？</strong></summary>

不需要。MawtEmail 直接投递到收件方的 MX 服务器。只有当云厂商拒绝解封 25 端口时，才考虑用中继。
</details>

<details>
<summary><strong>邮件存在哪里？</strong></summary>

邮件正文以 Maildir 文件形式存放在 `maildata` 卷；信封、标记与索引在 PostgreSQL。邮件内容不进数据库。
</details>

<details>
<summary><strong>怎么备份？</strong></summary>

`mawtctl backup` 会导出数据库并拷贝邮件存储。Docker 下：`docker compose exec mawtemail mawtctl backup`。另外记得备份 `keys/` 目录（DKIM 私钥、TLS 证书）。
</details>

<details>
<summary><strong>默认开放注册吗？</strong></summary>

不开放。自助注册默认关闭，由管理员用 `mawtctl user-add` 创建用户。也可以在管理端控制台开启注册，支持信任邮箱验证、注册审核与域名白名单。
</details>

<details>
<summary><strong>怎么反馈 Bug 或提需求？</strong></summary>

在 <a href="https://github.com/mawt-dev/MawtEmail/issues">GitHub Issues</a> 提交。
</details>

## Star 历史

<a href="https://www.star-history.com/#mawt-dev/MawtEmail&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=mawt-dev/MawtEmail&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=mawt-dev/MawtEmail&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=mawt-dev/MawtEmail&type=Date" />
  </picture>
</a>

## 开源协议

[Apache License 2.0](LICENSE)

© 2026 MawtEmail Contributors
