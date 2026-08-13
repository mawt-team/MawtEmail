# 更新日志 (Changelog)

本项目所有重要变更都会记录在此文件。

格式基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### 规划中
- SMTP 中继支持:解决云服务器出站 25 端口被封后的外发问题(经 465 隐式 TLS 认证提交第三方中继,如阿里云邮件推送)
- 邮件入站方案:云服务器入站 25 被封,待评估更换支持 25 端口的服务器或接入邮件网关

## [0.0.6] - 2026-08-14

### 变更
- 服务版本号提升至 0.0.6(管理端系统状态页与客户端「关于我们」页展示)

## [0.0.5] - 2026-08-14

### 变更
- 统一项目品牌 Logo(以 `deploy/1panel/logo.png` 为准):官网 favicon 与导航栏品牌标识、Webmail 与管理端默认站点图标(browser 标签页)全部改用同一 Logo;未在「站点品牌」中配置自定义图标时,客户端与管理端默认显示该 Logo
- 客户端登录/注册/重置密码页与管理端登录页/顶栏的品牌图标改用品牌 Logo(未配置品牌图标时显示默认 Logo),替代原先的通用信封占位图标
- 服务版本号提升至 0.0.5(管理端系统状态页与客户端「关于我们」页展示)

## [0.0.4] - 2026-08-14

### 新增
- 管理端「登录爆破限制」设置:按 IP 限流参数(统计窗口/窗口内最大尝试次数/连续失败锁定阈值/锁定时长)可配置,保存后实时生效、重启后持久化;客户端与管理端登录共用,支持总开关(默认开启),越界数值自动回落默认值
- 管理端「站点品牌」设置:站点标题与图标(favicon)可配置,作用于浏览器标签页、登录/注册页品牌名、Webmail 未读角标标题、桌面通知名称与管理端顶栏;客户端/管理端共用
- 公开品牌接口 `GET /api/v1/public/brand` 与 `/favicon.ico` 兑底端点(未配置图标时返回 204)

### 修复
- 登录爆破保护未配置过时默认处于关闭状态的问题(设置项读取使用零值结构体导致 `enabled` 默认 false,现已默认开启)

### 安全
- 登录爆破保护参数化并补单测(动态配置实时生效/关闭后重开不受历史失败影响/阈值钳制)

## [0.0.3] - 2026-08-13

### 新增
- 首次部署自动创建默认管理员:主域下没有任何用户时,自动创建 `admin@主域` 管理员账户,随机生成强密码并打印到容器日志(`已创建默认管理员账户` 一行,含 email 与 password);已有用户时跳过,不覆盖任何已有账号
- `internal/auth` 新增加密安全随机密码生成器 `GeneratePassword`(默认 16 位,至少含大写/小写字母、数字、特殊字符各 1,`crypto/rand` + Fisher-Yates 洗牌)

### 变更
- 用户名长度限制由 6-18 字符放宽为 **3-18 字符**(`admin` 等短用户名可用)
- 服务版本号提升至 0.0.3(管理端系统状态页与客户端「关于我们」页展示)

### 文档
- 部署教程(中英)更新:明确「首次启动自动创建默认管理员、密码见容器日志」及账户创建方法

## [0.0.2] - 2026-08-13

### 新增
- 1Panel 应用商店应用包(`deploy/1panel`):安装表单(14 项参数,含 SMTP/IMAPS/管理端端口与自动生成密码)、Docker Compose 编排、init.sh(自动生成 DKIM 私钥与带 SAN 的 TLS 证书,并打印 DKIM DNS TXT 记录)、双语 README 与根部署指南
- 配置支持 `http.trusted_proxies`(仅信任的反向代理可提供 `X-Forwarded-For`)

### 修复
- Dockerfile 新增 `adminfrontend` 构建阶段(构建 admin/ 管理端前端),修复 `go:embed` 因 `internal/web/admindist` 缺失导致的镜像构建失败
- `.dockerignore` 不再排除 `config.docker.yaml`,修复 Dockerfile `COPY config.docker.yaml` 构建失败
- 管理端监听地址默认改为仅本机(`127.0.0.1:52102`),避免直接暴露公网

### 变更
- Dockerfile `EXPOSE` 补齐 993 / 52102
- `.gitignore`:解除 `deploy/` 忽略并入库;`scripts/` 限定根目录(避免误伤 `deploy/1panel/.../scripts/init.sh`)

### 安全
- 管理端 GeoIP 查询、登录限流与安全校验增强(含单元测试)

## [0.0.1] - 2026-08-13

首个可运行版本(280 文件 / 7.6 万行初始提交),包含:

### 核心能力
- **SMTP 服务器**:MX 收信(25)+ 客户端提交(587 STARTTLS / 465 SMTPS),入站 SPF/DKIM 验证与 DMARC 策略处置(reject 拒收 / quarantine 进 Spam)
- **IMAP / POP3 兼容**:IMAP4rev1(52143 STARTTLS + 993 IMAPS,支持 UIDPLUS / MOVE / IDLE / 文件夹管理)与 POP3(52110 STLS),可接入 Outlook / Foxmail / Thunderbird 等客户端
- **Webmail**:三栏式邮件界面(登录 / 收件箱 / 详情 / 写信 / 搜索),React 19 + Tailwind CSS 4;支持回复引用 / 全部回复 / 转发 / 会话视图 / 批量操作 / .eml 导出 / 打印
- **REST API**:JWT 认证,邮件 CRUD、全文搜索、发送、批量操作、定时发送与撤回、通讯录、日历,可对接任意客户端
- **管理端控制台**:独立监听(52102),域 / 用户 / 别名 / 外发队列 / DMARC 报告管理

### 安全
- DKIM 出站签名(RFC 6376)+ 入站验证、SPF 校验(RFC 7208)、DMARC 处置
- TOTP 双因素认证、登录审计与异常提醒、argon2id 密码哈希
- TLS:STARTTLS(RFC 3207)与隐式 TLS,自签 / Let's Encrypt 证书,ACME 自动续期;外发按 MTA-STS 强制 TLS + DANE TLSA 校验

### 反垃圾与防病毒
- 灰名单(greylisting)、DNSBL 查询、Spam 文件夹、ClamAV clamd 扫描(可选,默认关闭)

### 存储与运维
- Maildir 邮件文件 + PostgreSQL 元数据,队列化异步投递(outbox,支持定时发送与退信)
- Prometheus `/metrics`、外发队列监控、`mawtctl backup` 一键备份
- Docker 多阶段镜像、非 root 运行、`cap_net_bind_service` 特权端口绑定
