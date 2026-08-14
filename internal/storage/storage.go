// Package storage 实现 Maildir 风格的邮件存储。
// 目录结构:<root>/<domain>/<user>/{cur,new,tmp}
package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// ErrMessageNotFound 表示邮件不存在。
var ErrMessageNotFound = errors.New("邮件不存在")

// Storage 是 Maildir 存储,root 为存储根目录。
type Storage struct {
	root string
}

// New 创建 Maildir 存储,root 不存在时自动创建。
func New(root string) (*Storage, error) {
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("创建存储目录 %s: %w", root, err)
	}
	return &Storage{root: root}, nil
}

// Root 返回存储根目录。
func (s *Storage) Root() string { return s.root }

// CloudDir 返回云附件目录并确保存在。
func (s *Storage) CloudDir() (string, error) {
	dir := filepath.Join(s.root, "cloud")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("创建云附件目录: %w", err)
	}
	return dir, nil
}

// SaveCloudFile 保存云附件,返回相对路径 cloud/<name>。
// 相对路径统一用 "/" 分隔(不用 filepath.Join),否则 Windows 下会存成 cloud\<name>,
// 与读取时的 "cloud/" 前缀校验不匹配,导致下载一律失败。
func (s *Storage) SaveCloudFile(name string, data []byte) (string, error) {
	dir, err := s.CloudDir()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		return "", err
	}
	return "cloud/" + name, nil
}

// cloudPath 校验云附件相对路径并转成本地绝对路径。
// 兼容历史数据中以 "\\" 分隔的记录(旧版本在 Windows 上写入的形式)。
func (s *Storage) cloudPath(rel string) (string, error) {
	clean := filepath.ToSlash(rel)
	if !strings.HasPrefix(clean, "cloud/") || strings.Contains(clean, "..") {
		return "", fmt.Errorf("非法的云附件路径: %q", rel)
	}
	return filepath.Join(s.root, filepath.FromSlash(clean)), nil
}

// ReadCloudFile 读取云附件(校验路径防穿越)。
func (s *Storage) ReadCloudFile(rel string) ([]byte, error) {
	p, err := s.cloudPath(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

// OpenCloudFile 打开云附件文件(校验路径防穿越),供流式下载
// (避免大文件全量读入内存;调用方负责 Close)。
func (s *Storage) OpenCloudFile(rel string) (*os.File, error) {
	p, err := s.cloudPath(rel)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

// DeleteCloudFile 删除云附件文件(不存在视为成功)。
func (s *Storage) DeleteCloudFile(rel string) error {
	p, err := s.cloudPath(rel)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// userDir 返回某用户(domain/local)的 Maildir 路径并确保目录存在。
func (s *Storage) userDir(domain, local string) (string, error) {
	dir := filepath.Join(s.root, domain, local)
	for _, sub := range []string{"cur", "new", "tmp"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o750); err != nil {
			return "", fmt.Errorf("创建目录 %s: %w", sub, err)
		}
	}
	return dir, nil
}

// SaveMessage 把一封邮件的原始内容写入用户收件箱(new/),返回消息文件名。
func (s *Storage) SaveMessage(domain, local string, data []byte) (string, error) {
	dir, err := s.userDir(domain, local)
	if err != nil {
		return "", err
	}

	name := uniqueName()
	tmpPath := filepath.Join(dir, "tmp", name)
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return "", fmt.Errorf("写入临时文件: %w", err)
	}
	// tmp → new 原子移动,避免半写入消息被读到
	dest := filepath.Join(dir, "new", name)
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("移动消息到 new: %w", err)
	}
	return name, nil
}

// ListMessages 列出用户 new/cur 中的消息文件名(按修改时间倒序)。
func (s *Storage) ListMessages(domain, local string) ([]string, error) {
	dir, err := s.userDir(domain, local)
	if err != nil {
		return nil, err
	}

	var names []string
	for _, sub := range []string{"new", "cur"} {
		entries, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() {
				// 存储路径统一使用正斜杠,保证跨平台一致
				names = append(names, sub+"/"+e.Name())
			}
		}
	}

	// 按修改时间倒序
	sortEntriesByModTime(names, dir)
	return names, nil
}

// messageRelRe 限定消息相对路径格式,防目录穿越:
// <文件夹>/<文件名>,文件夹与文件名均为白名单字符。
var messageRelRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}/[A-Za-z0-9._-]+$`)

// folderRe 限定自定义文件夹名(如 Sent),防目录穿越。
var folderRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// SaveToFolder 保存邮件到自定义文件夹(如 Sent),返回消息文件名。
func (s *Storage) SaveToFolder(domain, local, folder string, data []byte) (string, error) {
	if !folderRe.MatchString(folder) {
		return "", fmt.Errorf("非法的文件夹名: %q", folder)
	}
	dir, err := s.userDir(domain, local)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(dir, folder), 0o750); err != nil {
		return "", fmt.Errorf("创建文件夹 %s: %w", folder, err)
	}

	name := uniqueName()
	if err := os.WriteFile(filepath.Join(dir, folder, name), data, 0o600); err != nil {
		return "", fmt.Errorf("写入文件夹 %s: %w", folder, err)
	}
	// 返回带文件夹前缀的相对路径,与 ListFolder 保持一致
	return folder + "/" + name, nil
}

// ListFolder 列出自定义文件夹中的消息文件名(按修改时间倒序)。
func (s *Storage) ListFolder(domain, local, folder string) ([]string, error) {
	if !folderRe.MatchString(folder) {
		return nil, fmt.Errorf("非法的文件夹名: %q", folder)
	}
	dir, err := s.userDir(domain, local)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, folder)
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, folder+"/"+e.Name())
		}
	}
	sortEntriesByModTime(names, dir)
	return names, nil
}

// GetMessage 读取一封邮件内容(rel 形如 "new/<name>" 或 "cur/<name>")。
func (s *Storage) GetMessage(domain, local, rel string) ([]byte, error) {
	if !messageRelRe.MatchString(rel) {
		return nil, fmt.Errorf("非法的消息路径: %q", rel)
	}
	dir, err := s.userDir(domain, local)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, rel)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrMessageNotFound
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// DeleteMessage 删除一封邮件。
func (s *Storage) DeleteMessage(domain, local, rel string) error {
	if !messageRelRe.MatchString(rel) {
		return fmt.Errorf("非法的消息路径: %q", rel)
	}
	dir, err := s.userDir(domain, local)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// MoveToCur 把邮件从 new 移到 cur(标记为已读)。
func (s *Storage) MoveToCur(domain, local, name string) error {
	dir, err := s.userDir(domain, local)
	if err != nil {
		return err
	}
	from := filepath.Join(dir, "new", name)
	to := filepath.Join(dir, "cur", name)
	if _, err := os.Stat(from); errors.Is(err, fs.ErrNotExist) {
		return nil // 已在 cur
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	return nil
}

// MoveMessage 在文件夹间移动邮件(如收件箱→垃圾箱),返回新相对路径。
// 源路径形如 new/<name> 或 cur/<name>,目标文件夹名需通过 folderRe 校验。
func (s *Storage) MoveMessage(domain, local, fromRel, toFolder string) (string, error) {
	if !messageRelRe.MatchString(fromRel) {
		return "", fmt.Errorf("非法的消息路径: %q", fromRel)
	}
	if !folderRe.MatchString(toFolder) {
		return "", fmt.Errorf("非法的文件夹名: %q", toFolder)
	}
	dir, err := s.userDir(domain, local)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(dir, toFolder), 0o750); err != nil {
		return "", fmt.Errorf("创建文件夹 %s: %w", toFolder, err)
	}
	from := filepath.Join(dir, fromRel)
	name := filepath.Base(fromRel)
	to := filepath.Join(dir, toFolder, name)
	if err := os.Rename(from, to); errors.Is(err, fs.ErrNotExist) {
		return "", ErrMessageNotFound
	} else if err != nil {
		return "", err
	}
	return toFolder + "/" + name, nil
}

// uniqueName 生成 Maildir 消息文件名:<秒>.<M<序号>P<pid>.<主机名>.R<随机>
// 随机后缀为进程内原子递增计数,防同纳秒并发写入覆盖。
var uniqueCounter uint64

func uniqueName() string {
	n := atomic.AddUint64(&uniqueCounter, 1)
	return fmt.Sprintf("%d.M%dP%d.%s.R%d",
		time.Now().Unix(), time.Now().UnixNano()%1000000, os.Getpid(), hostname(), n)
}

var cachedHostname string

func hostname() string {
	if cachedHostname == "" {
		h, err := os.Hostname()
		if err != nil || h == "" {
			h = "localhost"
		}
		cachedHostname = h
	}
	return cachedHostname
}

// sortEntriesByModTime 按文件修改时间倒序排列(列表返回相对 userDir 的路径)。
func sortEntriesByModTime(names []string, dir string) {
	info := make(map[string]time.Time, len(names))
	for _, n := range names {
		if fi, err := os.Stat(filepath.Join(dir, n)); err == nil {
			info[n] = fi.ModTime()
		}
	}
	less := func(i, j int) bool { return info[names[i]].After(info[names[j]]) }
	// 简单插入排序,列表通常很小
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && less(j, j-1); j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}
