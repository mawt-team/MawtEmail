package api

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
)

// qrDataURL 将文本内容编码为 QR 码 PNG,返回 data URL(前端可直接作 <img> 展示)。
// 用于 2FA 绑定二维码;otpauth URI 含密钥,必须本地生成,绝不外发第三方服务。
func qrDataURL(content string) (string, error) {
	code, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		return "", fmt.Errorf("生成二维码失败: %w", err)
	}
	scaled, err := barcode.Scale(code, 240, 240)
	if err != nil {
		return "", fmt.Errorf("缩放二维码失败: %w", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		return "", fmt.Errorf("编码二维码 PNG 失败: %w", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
