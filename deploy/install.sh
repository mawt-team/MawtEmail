#!/usr/bin/env bash
# install.sh — MawtEmail 服务器一键部署
#
# 在全新 Ubuntu/Debian 服务器上以 root 执行:
#   curl -fsSL https://github.com/mawt-dev/MawtEmail/raw/main/deploy/install.sh | bash -s -- -d example.com
#
# 或先 clone 仓库再执行:
#   git clone https://github.com/mawt-dev/MawtEmail.git && cd MawtEmail
#   sudo bash deploy/install.sh -d example.com
#
# 脚本会: 安装 Docker → 生成 JWT 密钥与 DKIM/TLS 密钥 → 写 .env → docker compose 启动
# 完成后打印: 管理员初始密码(容器日志)、DKIM DNS 记录、剩余 DNS 配置清单。

set -euo pipefail

DOMAIN=""
SMTP_HOSTNAME=""
PUBLIC_URL=""
SKIP_DOCKER_INSTALL=false

usage() {
  cat <<EOF
用法: sudo bash deploy/install.sh -d <域名> [选项]

  -d <域名>          邮件主域名(必填), 如 example.com
  -s <主机名>        SMTP/HELO 主机名(默认 mail.<域名>)
  -p <公网地址>      Webmail 公网地址(默认 https://mail.<域名>)
  --skip-docker      跳过 Docker 安装(已装好 Docker 时使用)

示例:
  sudo bash deploy/install.sh -d example.com
  sudo bash deploy/install.sh -d example.com -s mx.example.com -p https://webmail.example.com
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -d) DOMAIN="$2"; shift 2 ;;
    -s) SMTP_HOSTNAME="$2"; shift 2 ;;
    -p) PUBLIC_URL="$2"; shift 2 ;;
    --skip-docker) SKIP_DOCKER_INSTALL=true; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "未知参数: $1"; usage; exit 1 ;;
  esac
done

if [[ -z "$DOMAIN" ]]; then
  echo "错误: 必须用 -d 指定邮件主域名" >&2
  usage
  exit 1
fi

SMTP_HOSTNAME="${SMTP_HOSTNAME:-mail.$DOMAIN}"
PUBLIC_URL="${PUBLIC_URL:-https://mail.$DOMAIN}"

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"

echo "==> MawtEmail 一键部署"
echo "    主域名:       $DOMAIN"
echo "    SMTP 主机名:  $SMTP_HOSTNAME"
echo "    Webmail 地址: $PUBLIC_URL"
echo

# 1. 安装 Docker(未安装时)
if ! command -v docker >/dev/null 2>&1; then
  if [[ "$SKIP_DOCKER_INSTALL" == "true" ]]; then
    echo "错误: --skip-docker 但未检测到 docker, 请先安装" >&2
    exit 1
  fi
  echo "==> [1/6] 安装 Docker..."
  curl -fsSL https://get.docker.com | sh
  systemctl enable --now docker
else
  echo "==> [1/6] Docker 已安装, 跳过"
fi
if ! docker compose version >/dev/null 2>&1; then
  echo "错误: 需要 docker compose 插件 (docker compose version)" >&2
  exit 1
fi

# 2. 密钥与证书
echo "==> [2/6] 生成 JWT 密钥 / DKIM 私钥 / TLS 自签证书..."
mkdir -p keys
touch .env

grep -q '^MAWT_JWT_SECRET=' .env 2>/dev/null || \
  echo "MAWT_JWT_SECRET=$(openssl rand -hex 32)" >> .env
grep -q '^POSTGRES_PASSWORD=' .env 2>/dev/null || \
  echo "POSTGRES_PASSWORD=$(openssl rand -hex 16)" >> .env

# 用一次性容器生成密钥, 避免在服务器上装 Go
if [[ ! -f keys/dkim.pem ]]; then
  echo "==> [3/6] 构建 MawtEmail 镜像(首次约 5-15 分钟)..."
  docker build -t mawtemail:latest . 
  echo "==> [4/6] 生成 DKIM 密钥与 TLS 证书..."
  chown 10001:10001 keys 2>/dev/null || true
  docker run --rm --entrypoint sh -u root -v "$(pwd)/keys:/keys" mawtemail:latest \
    -c "mawtctl tls-gen --hosts $SMTP_HOSTNAME,localhost --out /keys && mawtctl dkim-gen --domain $DOMAIN --selector mawtemail --out /keys/dkim.pem"
  chown -R 10001:10001 keys
else
  echo "==> [3/6] keys/ 已存在, 跳过生成(重新生成请先删除 keys/ 目录)"
  echo "==> [4/6] 构建镜像..."
  docker build -t mawtemail:latest . 
fi

# 5. 写 .env
echo "==> [5/6] 写入 .env 配置..."
{
  echo "MAWT_DOMAIN=$DOMAIN"
  echo "MAWT_SMTP_HOSTNAME=$SMTP_HOSTNAME"
  echo "MAWT_PUBLIC_URL=$PUBLIC_URL"
} >> .env

# 6. 启动
echo "==> [6/6] 启动服务..."
docker compose up -d --build

echo
echo "==> 部署完成。等待服务就绪..."
for i in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:52101/health >/dev/null 2>&1; then
    echo "    服务已就绪 (http://127.0.0.1:52101/health)"
    break
  fi
  sleep 2
done

echo
echo "==> 管理员账户(首次启动自动创建, 密码打印在容器日志):"
docker compose logs mawtemail 2>/dev/null | grep -E "默认管理员|admin@" | tail -3 || \
  echo "    稍后执行: docker compose logs mawtemail | grep 默认管理员"

echo
echo "==> 接下来的 DNS 配置(在域名服务商处完成):"
echo "    A    mail          -> 本服务器公网 IP"
echo "    MX   @             -> $SMTP_HOSTNAME. (优先级 10, 结尾带点)"
echo "    TXT  @             -> v=spf1 mx ~all"
echo "    TXT  _dmarc        -> v=DMARC1; p=none; rua=mailto:postmaster@$DOMAIN"
echo "    DKIM TXT 记录值(名称 mawtemail._domainkey):"
docker run --rm --entrypoint sh -v "$(pwd)/keys:/keys:ro" mawtemail:latest \
  -c "mawtctl dkim-gen --domain $DOMAIN --selector mawtemail --out /dev/null --print" 2>/dev/null \
  || docker run --rm --entrypoint sh -v "$(pwd)/keys:/keys:ro" mawtemail:latest \
       -c "cat /keys/dkim.pem | head -c 0; echo '见 deploy/README.md 第 5 节(用 mawtctl dkim-gen 查看)'"

echo
echo "==> 反向代理(HTTPS): 把 $PUBLIC_URL 反代到 http://127.0.0.1:52100"
echo "    详细运维手册: https://github.com/mawt-dev/MawtEmail/blob/main/deploy/README.md"
echo
echo "完成。"
