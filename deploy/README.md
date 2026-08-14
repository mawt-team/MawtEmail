# MawtEmail 生产部署指南(1Panel / Docker Compose)

本文档指导把 MawtEmail 部署到 Linux 服务器(以 1Panel 面板环境为例)。
目标拓扑:

```
Internet
  │ 25/465/587(邮件协议)→ 服务器 → mawtemail 容器
  │ 80/443(HTTPS)→ 1Panel 反向代理 → mawtemail 容器 52100(客户端 Webmail)
  │ 80/443(HTTPS)→ 1Panel 反向代理 → mawtemail 容器 52102(管理端控制台,建议限内网/白名单)
  └ example.com DNS: MX / SPF / DKIM / DMARC / A 记录
```

---

## 1. 准备:服务器与端口

| 端口 | 协议 | 用途 | 安全组/防火墙 |
| --- | --- | --- | --- |
| 25 | SMTP | MX 收信 | **必须开放**(入站+出站) |
| 465 | SMTPS | 客户端提交(隐式 TLS) | 开放 |
| 587 | SMTP | 客户端提交(STARTTLS) | 开放 |
| 80/443 | HTTP/HTTPS | Webmail 入口(反代) | 开放 |
| 52100/52101 | HTTP | 容器内部使用,不要直接暴露公网 | 1Panel 反代 |
| 52102 | HTTP | 管理端控制台(独立域名),不要直接暴露公网 | 1Panel 反代 + 内网/白名单 |

> 注意:多数云厂商(阿里云/腾讯云)默认封禁 25 出站,需在控制台申请解封,
> 否则无法向 Gmail/Outlook 等外部邮箱发信。收信(入站 25)一般可直接开放。

## 2. DNS 记录(在域名服务商处配置)

以 `example.com` 为例(替换成你的域名):

| 类型 | 名称 | 值 | 说明 |
| --- | --- | --- | --- |
| A | `mail` | `<服务器公网 IP>` | Webmail 与 SMTP 都走这台服务器 |
| MX | `@` | `mail.example.com.` 优先级 10 | 收信入口(结尾必须有 `.`) |
| TXT | `@` | `v=spf1 mx ~all` | SPF:只有本服务器 MX 可以代发 |
| TXT | `mawtemail._domainkey` | `v=DKIM1; k=rsa; p=<公钥>` | DKIM,值由第 4 步生成 |
| TXT | `_dmarc` | `v=DMARC1; p=none; rua=mailto:postmaster@example.com` | DMARC(稳定后可改 p=quarantine) |
| TXT | `_mta-sts` | `v=STSv1; id=20260101; mode=enforce` | MTA-STS:外发时强制 TLS(本服务器投递到你的域名时生效) |
| TXT | `_smtp._tls` | `v=TLSRPTv1; rua=mailto:postmaster@example.com` | TLS-RPT:接收方 TLS 连接失败报告 |
| CNAME/TXT | `mta-sts` | 需托管策略文件 `https://mta-sts.example.com/.well-known/mta-sts.txt` | MTA-STS 策略文件(内容:`version: STSv1\nmode: enforce\nmx: mail.example.com\nmax_age: 86400`) |

> 建议同时为 `mail.example.com` 设置 PTR 反向解析(需在云厂商处申请),
> 能显著提升发往 Gmail 等大厂的成功率。

## 3. 部署方式选择

### 方式 0: 一键脚本(全新服务器最快)

```bash
# 先拉仓库
apt-get update && apt-get install -y git curl
git clone https://github.com/mawt-dev/MawtEmail.git && cd MawtEmail

# 一条命令: 装 Docker → 生成密钥 → 启动 → 打印 DKIM 记录
sudo bash deploy/install.sh -d example.com
```

脚本会依次完成: 安装 Docker → 生成 JWT 密钥 / DKIM 私钥 / TLS 自签证书 →
写入 `.env` → `docker compose up` → 打印管理员初始密码与 DNS 配置清单。
可选参数: `-s <SMTP主机名>`、`-p <公网地址>`、`--skip-docker`(已装 Docker 时)。

### 方式 A:1Panel 应用商店一键安装(推荐)

1. 在服务器构建镜像:仓库根目录执行 `docker build -t mawtemail:0.1.0 .`
2. 把 `deploy/1panel` 目录上传到 1Panel 服务器的 `/opt/1panel/resource/apps/local`
   (保持 `local/mawtemail/{logo.png, data.yml, README.md, 0.1.0/}` 结构)
3. 1Panel → 应用商店 →「更新应用列表」→ 安装 MawtEmail:
   填写邮件域名/SMTP 主机名/Webmail 公网地址,数据库密码与 JWT 密钥自动生成
4. 安装时初始化脚本自动生成 DKIM 私钥与自签 TLS 证书,并**打印 DKIM 的 DNS TXT 记录**
   (名称 `mawtemail._domainkey`,填入第 2 步 DNS 表;自签证书可后续替换为 Let's Encrypt)
5. 安装完成 → 创建管理员(见第 6 节)→ 配置反代(见第 7 节)

> 详细步骤见 [1panel/README.md](1panel/README.md)。

### 方式 B:手动 Docker Compose(仓库根目录 compose)

## 4. 在 1Panel 中准备目录

1. 打开 1Panel → 文件,创建部署目录,如 `/opt/mawtemail`
2. 把本仓库 `docker-compose.yml`、`.env.example`、`config.docker.yaml` 上传到该目录
3. 创建 `keys` 子目录:`mkdir -p keys`

## 5. 生成证书与 DKIM 密钥

在服务器(或本机)执行(使用容器内 mawtctl,无需安装 Go):

```bash
cd /opt/mawtemail
# 先用临时容器生成密钥(生成后拷贝到 keys/)
# 注意:镜像 ENTRYPOINT 是 mawtemail,需 --entrypoint sh;容器默认非 root,需 -u root 才能写 /keys
mkdir -p keys
chown 10001:10001 keys
docker run --rm --entrypoint sh -u root -v $(pwd)/keys:/keys mawtemail:latest \
  -c "mawtctl tls-gen --hosts mail.example.com,localhost --out /keys && mawtctl dkim-gen --domain example.com --selector mawtemail --out /keys/dkim.pem"
```

> 生产建议:Webmail 的 HTTPS 证书由 1Panel 网站 → 反向代理 → 申请 Let's Encrypt 自动签发;
> SMTP 的 `cert.pem/key.pem` 可先使用自签(多数客户端接受)或同样使用 Let's Encrypt 证书
> (`certbot certonly --standalone -d mail.example.com` 后把 fullchain/privkey 复制为 keys/cert.pem、keys/key.pem)。

`dkim-gen` 会打印 DNS TXT 记录,把 `名称` 与 `值` 填到第 2 步的 DNS 表中。

> 生成后需让容器内非 root 用户(mawt,uid 10001)可读密钥:
>
> ```bash
> chown -R 10001:10001 keys
> ```

## 6. 配置并启动

```bash
cd /opt/mawtemail
cp .env.example .env
# 编辑 .env:设置 POSTGRES_PASSWORD、MAWT_JWT_SECRET(openssl rand -hex 32)
docker compose up -d --build
docker compose ps        # 两个服务都应为 running/healthy
```

## 7. 初始化域名与用户

> ⚠️ **首次启动自动创建默认管理员**:主域无任何用户时,系统会自动创建
> `admin@主域` 管理员账户,随机生成强密码并**打印到容器日志**
> (`docker compose logs mawtemail` 中可见 `已创建默认管理员账户` 一行,
> 含 `email` 与 `password` 字段,请立即保存并登录后修改密码)。
> 已有用户时跳过,不会重复创建、不覆盖任何已有账号。
> 注册功能默认关闭,新用户由管理员用 mawtctl 创建(用户名须 3-18 字符)。

```bash
cd /opt/mawtemail
# 创建更多用户(普通用户去掉 --admin 即可)
docker compose exec mawtemail mawtctl -config config.yaml user-add --domain example.com --local alice --password '你的强密码'
# 邮箱别名(如 info@example.com → admin@example.com):
docker compose exec mawtemail mawtctl -config config.yaml alias-add --domain example.com --local info --target admin@example.com
docker compose exec mawtemail mawtctl -config config.yaml alias-list --domain example.com
```

> 如需开放自助注册:管理端控制台 → 设置 → 注册设置(默认关闭),可配合信任邮箱验证/注册审核/域名白名单。

## 8. 配置 1Panel 反向代理(Webmail HTTPS)

> 方式 A(商店安装)已自动完成网络配置,只需按本节建反代即可。

1. 1Panel → 网站 → 创建网站 → 反向代理
2. 主域名: `mail.example.com`,代理地址: `http://127.0.0.1:52100`
3. 开启 HTTPS:申请 Let's Encrypt 证书并开启强制 HTTPS
4. 访问 `https://mail.example.com` 登录验证

### 8.1 管理端控制台(独立域名,可选但推荐)

管理端与客户端分离部署、独立域名访问(单二进制双监听):

1. DNS 增加 A 记录:`admin` → `<服务器公网 IP>`(或仅内网解析)
2. 1Panel → 网站 → 反向代理:域名 `admin.example.com`,代理地址 `http://127.0.0.1:52102`,开启 HTTPS
3. **访问限制**:1Panel 网站 → 访问限制 → IP 白名单(仅运维 IP),或仅做内网解析不暴露公网
4. 访问 `https://admin.example.com` 用管理员账号登录(域/用户/别名/邮件组/队列/DMARC 报告)

> 不需要管理端域名时,设置 `MAWT_HTTP_ADMIN_ADDR=`(空) 并去掉 compose 的 52102 映射即可禁用该监听。

## 9. 验证

```bash
# 本地端口连通
curl -s http://127.0.0.1:52101/health        # {"status":"ok"}

# 登录 Webmail 发一封邮件到外部邮箱(如 Gmail),并查看原始邮件:
# Gmail → 显示原始内容,确认存在 DKIM-Signature 头,SPF/DKIM 通过
```

也可以从本机直接测 SMTP(需先开放端口):

```bash
# 测试 587 STARTTLS
openssl s_client -starttls smtp -connect mail.example.com:587 -servername mail.example.com
```

## 10. 运维

| 操作 | 命令 |
| --- | --- |
| 查看日志 | `docker compose logs -f mawtemail` |
| 重启 | `docker compose restart mawtemail` |
| 升级 | `git pull && docker compose up -d --build` |
| 备份 | `docker compose exec postgres pg_dump -U mawt mawtemail > backup.sql` + 备份 `maildata`、`logs` 卷与 `keys/` |
| 排错 | 队列失败原因:进入容器 `mawtctl` 或查 `outbox` 表 `last_error` |

## 11. 常见问题

- **发信失败 "解析 MX 记录超时"**:检查 53 端口出站、DNS 配置;查看 `outbox.last_error`。
- **Gmail 拒收(550)**:确认 SPF/DKIM 记录已生效(`dig TXT mawtemail._domainkey.example.com`),PTR 建议配置。
- **端口 25 无法监听**:云厂商封禁或已有服务占用,先 `ss -lntp | grep :25` 排查。
- **邮件进垃圾箱**:DMARC 从 `p=none` 起步观察,同时确认 HELO 主机名 `mail.example.com` 与 PTR 一致。
