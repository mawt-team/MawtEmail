// Package geoip 提供 IP 地理位置查询能力,基于 MaxMind GeoLite2-City.mmdb。
// 支持启动时加载、运行时热重载(管理端上传新 .mmdb 后无需重启)。
package geoip

import (
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/geoip2-golang"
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

// Lookup 查询 IP 的地理位置,返回 "国家, 省份, 城市" 格式(中文优先)。
// 查询失败或数据库未加载时返回空字符串。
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
	// 跳过本地/私有地址
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return ""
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
