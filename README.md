# MawtEmail

现代化、可自托管的开源邮件服务器与 Webmail,Go + React 全栈实现。

MawtEmail 自带完整的 SMTP 服务器(MX 收信 / 客户端发信提交)、REST API 与
开箱即用的 Webmail 界面,支持 DKIM 签名与 TLS 加密,一条 `docker compose up`
即可在自有域名上运行完整邮件系统。

## 特性

- **SMTP 服务器**:MX 收信(25)+ 客户端提交(587 STARTTLS / 465 SMTPS),入站 SPF/DKIM 验证与 DMARC 策略处置(reject 拒收 / quarantine 进 Spam)
- **IMAP / POP3 兼容**:IMAP4rev1(52143 STARTTLS + IMAPS 993 隐式 TLS,支持 UIDPLUS/MOVE/IDLE/文件夹管理)与 POP3(52110 STLS),
  可接入 Outlook / Foxmail / Thunderbird 等桌面客户端
- **Webmail**:三栏式邮件界面(登录 / 收件箱 / 详情 / 写信 / 搜索),React 19 + Tailwind CSS 4;支持回复引用 / 全部回复 / 转发 / 会话视图 / 批量操作 / .eml 导出 / 打印
- **REST API**:JWT 认证,邮件 CRUD、全文搜索、发送、批量操作、定时发送与撤回、通讯录、日历,可对接任意客户端
- **安全**:DKIM 出站签名(RFC 6376)+ 入站验证、SPF 校验(RFC 7208)、DMARC 处置、TOTP 双因素、登录审计与异常提醒、argon2id 密码哈希
- **反垃圾与防病毒**:灰名单(greylisting)、DNSBL 查询、Spam 文件夹、ClamAV clamd 扫描(可选,默认关闭)
- **TLS**:STARTTLS(RFC 3207)与隐式 TLS,自签 / Let's Encrypt 证书均可;支持 ACME 自动续期;外发按 MTA-STS 强制 TLS + DANE TLSA 校验
- **存储**:Maildir 邮件文件 + PostgreSQL 元数据,队列化异步投递(outbox,支持定时发送)
- **运维**:Prometheus /metrics、外发队列监控、mawtctl backup 一键备份、Docker 多阶段镜像非 root 运行
- **部署**:多阶段 Docker 镜像,非 root 运行,1Panel / Docker Compose 一键部署

## 技术栈

| 层 | 技术 |
| --- | --- |
| 后端 | Go 1.26(自研 SMTP/JWT/Maildir,零框架依赖) |
| 前端 | React 19 + TypeScript + Vite + Tailwind CSS 4 |
| 数据库 | PostgreSQL 16(pgx v5,SQL 迁移) |
| 部署 | Docker 多阶段构建 + Docker Compose |

## 快速开始

### 方式一:Docker Compose(推荐生产)

详见 [deploy/README.md](deploy/README.md),包含端口开放、DNS(MX/SPF/DKIM/DMARC)
配置、密钥生成与 1Panel 反向代理的完整指南。

### 方式二:本地开发

前置:Go 1.26+、Node 22+、PostgreSQL 16。

```bash
# 1. 初始化数据库
createdb mawtemail

# 2. 配置
cp config.example.yaml config.yaml
# 编辑 config.yaml:database.dsn / auth.jwt_secret

# 3. 启动后端(自动执行迁移,监听 52100/52101/25/587)
go run ./cmd/mawtemail -config config.yaml

# 4. 启动前端(开发服务器,代理到 52100)
cd web
npm install
npm run dev
```

创建域名与用户:

```bash
go run ./cmd/mawtctl -config config.yaml domain-add --name example.com --primary
go run ./cmd/mawtctl -config config.yaml user-add --domain example.com --local alice --password 'strong-password' --admin
```

生成 DKIM 密钥与 TLS 证书:

```bash
go run ./cmd/mawtctl dkim-gen --domain example.com --selector mawtemail --out keys/dkim.pem
go run ./cmd/mawtctl tls-gen --hosts mail.example.com,localhost --out keys
go run ./cmd/mawtctl -config config.yaml backup --out backups   # 完整备份(pg_dump + maildir)
```

### 一键构建(Windows)

```powershell
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

产物:前端内嵌进后端二进制,`bin/mawtemail.exe` 单文件即可运行。

## 测试

```bash
# 后端单测(API 处理器)
go test ./...

# 前端单测/组件测试(Vitest + Testing Library)
cd web && npm test

# 前端端到端冒烟(Playwright,需先启动服务)
# 登录 → 收件箱 → 写信发送 → 主题切换
npx playwright install chromium   # 首次
npm run test:e2e
```

GitHub Actions CI 见 `.github/workflows/ci.yml`(Go vet/test + 前端构建 + Vitest)。

## REST API 概览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/auth/login` | 登录,返回 JWT |
| POST | `/api/v1/auth/refresh` | 刷新令牌 |
| POST | `/api/v1/auth/forgot-password` | 忘记密码(邮件发送重置链接) |
| POST | `/api/v1/auth/reset-password` | 用一次性令牌重置密码 |
| GET | `/api/v1/me` | 当前用户信息 |
| GET | `/api/v1/mailboxes` | 邮箱文件夹列表 |
| GET | `/api/v1/mails` | 邮件列表(分页/文件夹过滤,含会话线程) |
| GET | `/api/v1/mails/{id}` | 邮件详情(含正文/附件) |
| GET | `/api/v1/mails/{id}/raw` | 下载原始 .eml |
| PATCH | `/api/v1/mails/{id}` | 标记已读/未读、移动文件夹 |
| DELETE | `/api/v1/mails/{id}` | 删除邮件 |
| POST | `/api/v1/mails/batch` | 批量删除/移动/标记 |
| GET | `/api/v1/search` | 全文搜索(发件人/主题/正文) |
| POST | `/api/v1/send` | 发送邮件(支持回复/转发/定时发送) |
| GET | `/api/v1/outbox` | 待发队列(定时发送/可撤回) |
| DELETE | `/api/v1/outbox/{id}` | 撤回未投递邮件 |
| GET/POST/PUT/DELETE | `/api/v1/contacts` | 通讯录(写信自动补全) |
| GET/POST/PUT/DELETE | `/api/v1/calendar/events` | 日历事件 |

除登录/刷新/重置外均需请求头 `Authorization: Bearer <token>`。

## 项目结构

```
cmd/mawtemail       服务主程序(HTTP + SMTP + 投递队列)
cmd/mawtctl         管理 CLI(域名/用户/密钥)
internal/api        REST API + JWT 认证
internal/smtp       SMTP 服务器(STARTTLS / SMTPS / AUTH / 收信)
internal/dkim       DKIM 签名与验证(RFC 6376)
internal/queue      投递队列(outbox,异步重试)
internal/storage    Maildir 存储
internal/store      PostgreSQL 访问
internal/mailparse  邮件解析(MIME)
web/                React Webmail 前端
migrations/         SQL 迁移
deploy/             生产部署文档(Docker Compose / 1Panel)
```

## 安全

- 密码 argon2id 哈希存储(OWASP 推荐参数),JWT 签名认证
- SMTP 支持 STARTTLS 与隐式 TLS,证书可自定义
- 入站(MX)邮件自动做 SPF 校验,结果写入 Received-SPF 头
- 容器以非 root 用户运行,密钥目录只读挂载
- DKIM 密钥仅存于服务器,DNS 只发布公钥

## 许可证

[Apache License 2.0](LICENSE)

© 2026 MawtEmail Contributors
