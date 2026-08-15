// Package geoip 提供 IP 地理位置查询能力,基于 MaxMind GeoLite2-City.mmdb。
// 支持启动时加载、运行时热重载(管理端上传/自动更新新 .mmdb 后无需重启)。
package geoip

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/geoip2-golang"
	"github.com/ulikunitz/xz"
)

// Reader 封装 GeoIP2 数据库读取器,支持并发安全的热重载。
type Reader struct {
	mu   sync.RWMutex
	db   *geoip2.Reader
	path string // .mmdb 文件路径
}

// Open 加载指定路径的 .mmdb 文件。文件不存在时返回 nil, nil(不视为错误)。
func Open(path string) (*Reader, error) {
	if path == "" {
		path = "data/GeoLite2-City.mmdb"
	}
	r := &Reader{path: path}
	if err := r.load(); err != nil {
		if os.IsNotExist(err) {
			return r, nil // 文件不存在,GeoIP 不启用
		}
		return r, err
	}
	return r, nil
}

// load 从文件加载 .mmdb。
func (r *Reader) load() error {
	if _, err := os.Stat(r.path); err != nil {
		return err
	}
	db, err := geoip2.Open(r.path)
	if err != nil {
		return fmt.Errorf("打开 GeoIP 数据库 %s: %w", r.path, err)
	}
	// 关闭旧连接(如有)
	if r.db != nil {
		r.db.Close()
	}
	r.db = db
	return nil
}

// Reload 重新加载 .mmdb 文件(管理端上传后调用)。
func (r *Reader) Reload() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.load()
}

// LANLabel 私有/内网地址的统一位置标识(公网库无此类地址记录,直接归类内网)。
const LANLabel = "内网地址"

// Lookup 查询 IP 的地理位置,返回 "国家, 省份, 城市" 格式(中文优先)。
// 私有/回环/链路本地地址直接返回内网标识;查询失败或数据库未加载时返回空字符串。
func (r *Reader) Lookup(ipStr string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.db == nil {
		return ""
	}

	ip := net.ParseIP(ipStr)
	if ip == nil {
		return ""
	}
	// 本地/私有地址:数据库无记录,统一标识为内网(便于登录设备/日志区分外网位置)
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return LANLabel
	}

	record, err := r.db.City(ip)
	if err != nil {
		return ""
	}

	// 优先中文,回退英文;缺失时回退空串(避免把 "city" 等占位符当结果显示)
	country := nameZH(record.Country.Names, "")
	region := ""
	if len(record.Subdivisions) > 0 {
		region = nameZH(record.Subdivisions[0].Names, "")
	}
	city := nameZH(record.City.Names, "")

	return buildLocation(country, region, city)
}

// Status 返回数据库状态信息。
func (r *Reader) Status() (loaded bool, buildDate string, dbType string) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.db == nil {
		return false, "", ""
	}
	meta := r.db.Metadata()
	buildTime := time.Unix(int64(meta.BuildEpoch), 0)
	return true, buildTime.Format("2006-01-02"), meta.DatabaseType
}

// Path 返回当前 .mmdb 文件路径。
func (r *Reader) Path() string {
	return r.path
}

// ---------------------------------------------------------------------------
// 在线更新(管理端「手动更新 / 定时更新」)
// ---------------------------------------------------------------------------

// xzMagic xz 压缩格式魔数(xz -l 输出与官方 GeoLite2 发布格式)。
var xzMagic = []byte{0xFD, '7', 'z', 'X', 'Z', 0x00}

// maxDownloadBytes 下载大小上限(GeoLite2-City.xz 约 60MB,留余量到 200MB)。
const maxDownloadBytes = 200 << 20

// UpdateFromURL 从 URL 下载 GeoLite2 数据库并热更新(支持 .mmdb 直链与 .xz 压缩包)。
// 流程:下载 →(按魔数解压)→ 写入临时文件 → 打开校验 → 原子替换 → 热重载。
// 任一步失败都不会破坏现有数据库(临时文件会被清理)。
func (r *Reader) UpdateFromURL(ctx context.Context, url string) (written int64, buildDate, dbType string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", "", fmt.Errorf("构造下载请求: %w", err)
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", "", fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, "", "", fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}

	// 预读头部判断是否为 xz 压缩包(解压后才是 .mmdb)
	head, err := io.ReadAll(io.LimitReader(resp.Body, int64(len(xzMagic))))
	if err != nil {
		return 0, "", "", fmt.Errorf("读取响应头失败: %w", err)
	}
	var src io.Reader = io.MultiReader(bytes.NewReader(head), io.LimitReader(resp.Body, maxDownloadBytes))
	if bytes.HasPrefix(head, xzMagic) {
		xzr, err := xz.NewReader(src)
		if err != nil {
			return 0, "", "", fmt.Errorf("解压 xz 失败: %w", err)
		}
		src = xzr
	}

	// 目标路径:相对路径解析为绝对(与上传接口一致)
	destPath, err := filepath.Abs(r.path)
	if err != nil {
		return 0, "", "", fmt.Errorf("路径解析失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return 0, "", "", fmt.Errorf("创建目录失败: %w", err)
	}

	// 写入临时文件后打开校验(防止损坏文件覆盖现有数据库)
	tmpPath := destPath + ".update.tmp"
	dst, err := os.Create(tmpPath)
	if err != nil {
		return 0, "", "", fmt.Errorf("创建临时文件失败: %w", err)
	}
	written, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(tmpPath)
		if copyErr != nil {
			return 0, "", "", fmt.Errorf("保存文件失败: %w", copyErr)
		}
		return 0, "", "", fmt.Errorf("关闭临时文件失败: %w", closeErr)
	}
	if written == 0 {
		os.Remove(tmpPath)
		return 0, "", "", fmt.Errorf("下载内容为空")
	}

	// 打开校验:确认是合法的 MaxMind 数据库(能读到元数据)
	probe, err := geoip2.Open(tmpPath)
	if err != nil {
		os.Remove(tmpPath)
		return 0, "", "", fmt.Errorf("下载文件不是有效的 mmdb 数据库: %w", err)
	}
	meta := probe.Metadata()
	bt := time.Unix(int64(meta.BuildEpoch), 0).Format("2006-01-02")
	probe.Close()

	// 原子替换 + 热重载(锁内完成,查询期间一致)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := os.Rename(tmpPath, destPath); err != nil {
		os.Remove(tmpPath)
		return 0, "", "", fmt.Errorf("替换文件失败: %w", err)
	}
	if err := r.load(); err != nil {
		return 0, "", "", fmt.Errorf("新数据库加载失败(已替换文件): %w", err)
	}
	return written, bt, meta.DatabaseType, nil
}

// nameZH 从 MaxMind Names map 中优先取中文,回退英文。
func nameZH(names map[string]string, fallback string) string {
	if v, ok := names["zh-CN"]; ok && v != "" {
		return v
	}
	if v, ok := names["en"]; ok && v != "" {
		return v
	}
	return fallback
}

// buildLocation 拼接地理位置字符串,跳过空值。
func buildLocation(parts ...string) string {
	var nonEmpty []string
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, ", ")
}
