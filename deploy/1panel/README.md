# MawtEmail

现代化开源邮箱服务器:自研 SMTP(MX 收信 + 587/465 提交 + 993 IMAPS)、Maildir 存储、REST API、React Webmail(富文本/附件/深浅色主题),支持多域、DKIM/SPF/TLS、JWT 认证与退信,内置独立管理端控制台(52102)。

## 一、部署前准备

### 1. 构建镜像(首次使用,需在服务器上执行)

将仓库根目录上传到服务器后,在仓库根目录执行:

```bash
docker build -t mawtemail:0.1.0 .
```

### 2. 开放端口

| 端口 | 用途 |
| --- | --- |
| 25 | SMTP 收信(MX,入站+出站,多数云厂商默认封禁出站需申请解封) |
| 465 / 587 | SMTPS / SMTP 提交(STARTTLS) |
| 993 | IMAPS 收信(隐式 TLS) |
| 52100 | Webmail / API(建议 1Panel 反向代理 80/443,勿直接暴露公网) |
| 52102 | 管理端控制台(建议仅内网/白名单访问) |

### 3. DNS 记录(以 `example.com` 为例,替换为你的域名)

| 类型 | 名称 | 值 |
| --- | --- | --- |
| A | `mail` | 服务器公网 IP |
| MX | `@` | `mail.example.com.`(优先级 10) |
| TXT | `@` | `v=spf1 mx ~all` |
| TXT | `mawtemail._domainkey` | 安装时初始化脚本自动生成并打印,见下方说明 |
| TXT | `_dmarc` | `v=DMARC1; p=none; rua=mailto:postmaster@example.com` |

## 二、安装(1Panel 本地商店)

1. 将本目录(1panel 应用包)上传到服务器的 `/opt/1panel/resource/apps/local` 下,
   目录结构保持为 `local/mawtemail/{logo.png, data.yml, README.md, 0.1.0/}`。
2. 1Panel → 应用商店 → 右上角「更新应用列表」,即可看到 MawtEmail。
3. 点击安装:填写邮件域名、SMTP 主机名、Webmail 公网地址;数据库密码与 JWT 密钥已自动随机生成,可保持默认。
4. 安装完成后,初始化脚本的输出中有 DKIM 的 DNS TXT 记录
   (名称 `mawtemail._domainkey`,值 `v=DKIM1; k=rsa; p=...`),
   复制填入域名服务商;若当时未记录,可重新生成并查看:

   ```bash
   docker compose exec mawtemail mawtctl dkim-gen --domain example.com --selector mawtemail --out /app/keys/dkim.pem
   ```

   > 重新生成会覆盖私钥,若 DNS 已配置过旧记录,记得同步更新。

## 三、安装后初始化

> ⚠️ **系统没有默认账户**:安装完成后数据库仅自动创建主域(MAWT_DOMAIN),
> **不会创建任何用户**;注册功能默认关闭(管理端可开启),登录 Webmail 前
> 必须先由管理员用 mawtctl 创建账户。

1. **创建管理员用户**(主域已自动创建,无需建域;用户名须 6-18 个字符,如 `admin` 太短会被拒):

   ```bash
   cd /opt/1panel/apps/mawtemail/<实例名>
   docker compose exec mawtemail mawtctl -config config.yaml user-add --domain example.com --local admin1 --password '你的强密码' --admin
   ```

   > 密码建议 ≥12 位、含大小写字母与数字;创建成功后即可登录 Webmail 与管理端。

2. **创建普通用户**(去掉 `--admin` 即为普通用户,同域互发/收信均可用):

   ```bash
   docker compose exec mawtemail mawtctl -config config.yaml user-add --domain example.com --local alice --password '你的强密码'
   ```

3. **(可选)开放自助注册**:管理端控制台 → 设置 → 注册设置(默认关闭)。
   开启后新用户可在登录页自助注册,可配合信任邮箱验证/注册审核/域名白名单使用。

2. **Webmail**:1Panel → 网站 → 创建网站 → 反向代理,
   域名 `mail.example.com`,代理地址 `http://127.0.0.1:52100`,开启 HTTPS 后访问登录。

3. **管理端控制台**(可选但推荐):DNS 增加 A 记录 `admin` → 服务器 IP;
   再建一个反向代理,域名 `admin.example.com` → `http://127.0.0.1:52102`;
   在网站设置中开启 IP 白名单限制访问。

## 数据目录

- `./data/postgres` PostgreSQL 数据
- `./data/maildir` 邮件存储
- `./data/keys` DKIM 私钥与 TLS 证书(init.sh 自动生成;生产建议换 Let's Encrypt 正式证书)
- `./data/logs` 日志

## 运维

```bash
docker compose logs -f mawtemail    # 查看日志
docker compose exec postgres pg_dump -U mawt mawtemail > backup.sql   # 备份数据库
docker compose exec mawtemail mawtctl -config config.yaml alias-add --domain example.com --local info --target admin@example.com   # 邮箱别名
```

> 注意:25 出站在多数云厂商默认封禁,需在控制台申请解封,否则无法向 Gmail/Outlook 等外部邮箱发信。
