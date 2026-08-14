package api

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"math/big"
	"strings"
	"sync"
	"time"
)

// 人机验证(登录/注册机器人防护):纯标准库生成 4 位数字 PNG 验证码。
// 答案仅存内存(单二进制部署),5 分钟过期,校验后立即消费。

const (
	captchaLen    = 4
	captchaTTL    = 5 * time.Minute
	captchaWidth  = 132
	captchaHeight = 44
	// maxCaptchaEntries 内存验证码条数上限,防恶意刷接口导致内存无限增长
	maxCaptchaEntries = 10000
)

type captchaEntry struct {
	answer string
	exp    time.Time
}

var (
	captchaMu    sync.Mutex
	captchaStore = map[string]captchaEntry{}
)

// randIntn 返回 [0,n) 的加密安全随机数。
func randIntn(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

// newCaptchaID 生成 16 字节随机 ID。
func newCaptchaID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// IssueCaptcha 生成一张验证码,返回 ID 与 data URL(PNG base64)。
func IssueCaptcha() (string, string) {
	answer := make([]byte, captchaLen)
	for i := range answer {
		answer[i] = byte('0' + randIntn(10))
	}
	id := newCaptchaID()
	img := drawCaptcha(string(answer))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())

	captchaMu.Lock()
	defer captchaMu.Unlock()
	now := time.Now()
	// 顺带清理过期项(每 64 次触发一次全表扫描,平衡内存与 CPU)
	if randIntn(64) == 0 {
		for k, v := range captchaStore {
			if now.After(v.exp) {
				delete(captchaStore, k)
			}
		}
	}
	// 容量上限:达到上限时淘汰最早过期的一条,防脚本刷接口撑爆内存
	if len(captchaStore) >= maxCaptchaEntries {
		var oldestKey string
		var oldestExp time.Time
		for k, v := range captchaStore {
			if oldestKey == "" || v.exp.Before(oldestExp) {
				oldestKey, oldestExp = k, v.exp
			}
		}
		if oldestKey != "" {
			delete(captchaStore, oldestKey)
		}
	}
	captchaStore[id] = captchaEntry{answer: string(answer), exp: now.Add(captchaTTL)}
	return id, dataURL
}

// VerifyCaptcha 校验并消费验证码(大小写不敏感);失败/过期返回 false。
func VerifyCaptcha(id, code string) bool {
	if id == "" || code == "" {
		return false
	}
	captchaMu.Lock()
	defer captchaMu.Unlock()
	e, ok := captchaStore[id]
	delete(captchaStore, id) // 一次性
	if !ok || time.Now().After(e.exp) {
		return false
	}
	return strings.TrimSpace(strings.ToLower(code)) == strings.ToLower(e.answer)
}

// ---------------------------------------------------------------------------
// 七段数码管风格绘制
// ---------------------------------------------------------------------------

// 七段编码:top, topLeft, topRight, middle, bottomLeft, bottomRight, bottom
var sevenSeg = [10][7]bool{
	{true, true, true, false, true, true, true},     // 0
	{false, false, true, false, false, true, false}, // 1
	{true, false, true, true, true, false, true},    // 2
	{true, false, true, true, false, true, true},    // 3
	{false, true, true, true, false, true, false},   // 4
	{true, true, false, true, false, true, true},    // 5
	{true, true, false, true, true, true, true},     // 6
	{true, false, true, false, false, true, false},  // 7
	{true, true, true, true, true, true, true},      // 8
	{true, true, true, true, false, true, true},     // 9
}

func drawCaptcha(code string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, captchaWidth, captchaHeight))
	bg := color.RGBA{245, 246, 248, 255}
	for y := 0; y < captchaHeight; y++ {
		for x := 0; x < captchaWidth; x++ {
			img.SetRGBA(x, y, bg)
		}
	}
	// 噪声点
	for i := 0; i < 160; i++ {
		c := color.RGBA{byte(120 + randIntn(100)), byte(120 + randIntn(100)), byte(120 + randIntn(100)), 255}
		img.SetRGBA(randIntn(captchaWidth), randIntn(captchaHeight), c)
	}
	// 干扰线
	for i := 0; i < 3; i++ {
		drawLine(img, randIntn(captchaWidth/4), randIntn(captchaHeight),
			captchaWidth-randIntn(captchaWidth/4), randIntn(captchaHeight),
			color.RGBA{byte(140 + randIntn(80)), byte(140 + randIntn(80)), byte(140 + randIntn(80)), 255})
	}
	// 数字
	ink := color.RGBA{35, 40, 48, 255}
	cellW := captchaWidth / captchaLen
	for i, ch := range code {
		d := int(ch - '0')
		if d < 0 || d > 9 {
			continue
		}
		x0 := i*cellW + 8
		y0 := 8
		w := cellW - 16
		h := captchaHeight - 16
		jx := randIntn(3) - 1 // 轻微抖动防模板匹配
		jy := randIntn(3) - 1
		seg := sevenSeg[d]
		midY := y0 + h/2
		if seg[0] {
			drawLine(img, x0+jx, y0+jy, x0+w+jx, y0+jy, ink)
		}
		if seg[1] {
			drawLine(img, x0+jx, y0+jy, x0+jx, midY+jy, ink)
		}
		if seg[2] {
			drawLine(img, x0+w+jx, y0+jy, x0+w+jx, midY+jy, ink)
		}
		if seg[3] {
			drawLine(img, x0+jx, midY+jy, x0+w+jx, midY+jy, ink)
		}
		if seg[4] {
			drawLine(img, x0+jx, midY+jy, x0+jx, y0+h+jy, ink)
		}
		if seg[5] {
			drawLine(img, x0+w+jx, midY+jy, x0+w+jx, y0+h+jy, ink)
		}
		if seg[6] {
			drawLine(img, x0+jx, y0+h+jy, x0+w+jx, y0+h+jy, ink)
		}
	}
	return img
}

// drawLine 粗线(2px)Bresenham 画线。
func drawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx, dy := x1-x0, y1-y0
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	sx, sy := 1, 1
	if x0 >= x1 {
		sx = -1
	}
	if y0 >= y1 {
		sy = -1
	}
	err := dx - dy
	for {
		setThick(img, x0, y0, c)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func setThick(img *image.RGBA, x, y int, c color.RGBA) {
	for dy := 0; dy < 2; dy++ {
		for dx := 0; dx < 2; dx++ {
			px, py := x+dx, y+dy
			if px >= 0 && px < captchaWidth && py >= 0 && py < captchaHeight {
				img.SetRGBA(px, py, c)
			}
		}
	}
}
