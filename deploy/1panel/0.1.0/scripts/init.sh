#!/bin/bash
# MawtEmail 初始化脚本(1Panel 安装前执行,主机侧)
# 生成缺失的 DKIM 私钥与自签 TLS 证书,保证服务首次启动可用。
set -e

APP_DIR="$(cd "$(dirname "$0")/.." && pwd)"
KEYS_DIR="$APP_DIR/data/keys"
# 容器内 mawt 用户(uid 10001)需要可写的目录:keys/maildir/logs
# (postgres 目录由 postgres 容器管理,不可改属主)
mkdir -p "$KEYS_DIR" "$APP_DIR/data/maildir" "$APP_DIR/data/logs"

# 1Panel 安装时会注入表单环境变量;未注入时回退到占位值
HOSTNAME="${MAWT_SMTP_HOSTNAME:-mail}"
SELECTOR="${MAWT_DKIM_SELECTOR:-mawtemail}"

if command -v openssl >/dev/null 2>&1; then
    if [ ! -f "$KEYS_DIR/dkim.pem" ]; then
        openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$KEYS_DIR/dkim.pem" 2>/dev/null
        echo "[mawtemail] 已生成 DKIM 私钥: $KEYS_DIR/dkim.pem"
        # 打印 DNS TXT 记录,供填入域名服务商
        if command -v base64 >/dev/null 2>&1; then
            PUB=$(openssl pkey -in "$KEYS_DIR/dkim.pem" -pubout -outform DER 2>/dev/null | base64 -w0)
            if [ -n "$PUB" ]; then
                echo "[mawtemail] DNS TXT 记录:"
                echo "  名称: $SELECTOR._domainkey"
                echo "  值: v=DKIM1; k=rsa; p=$PUB"
            fi
        fi
    fi
    if [ ! -f "$KEYS_DIR/cert.pem" ] || [ ! -f "$KEYS_DIR/key.pem" ]; then
        openssl req -x509 -newkey rsa:2048 -nodes \
            -keyout "$KEYS_DIR/key.pem" -out "$KEYS_DIR/cert.pem" \
            -days 825 -subj "/CN=$HOSTNAME" \
            -addext "subjectAltName=DNS:$HOSTNAME,DNS:localhost,IP:127.0.0.1" >/dev/null 2>&1
        echo "[mawtemail] 已生成自签 TLS 证书(SAN=$HOSTNAME): $KEYS_DIR/cert.pem"
        echo "[mawtemail] 生产环境建议改用 Let's Encrypt 正式证书并替换 cert.pem/key.pem"
    fi
else
    echo "[mawtemail] 警告:未找到 openssl,跳过密钥生成;请安装后手动执行 mawtctl dkim-gen / tls-gen"
fi

# 容器内以非 root 用户(mawt, uid 10001)运行,数据目录需可读写
for d in keys maildir logs; do
    chown -R 10001:10001 "$APP_DIR/data/$d" 2>/dev/null || chmod -R 777 "$APP_DIR/data/$d"
done
echo "[mawtemail] 初始化完成"
