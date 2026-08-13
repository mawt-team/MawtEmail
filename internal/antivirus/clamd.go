// Package antivirus 提供 ClamAV clamd 病毒扫描客户端(零依赖,TCP 直连)。
// 扫描协议:zINSTREAM\0 + [4字节大端长度][数据]... + [0长度终止块] → stream: OK / <病毒> FOUND。
package antivirus

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// ErrVirusFound 表示邮件命中病毒(投递管道据此拒收)。
var ErrVirusFound = errors.New("邮件包含病毒")

// Client 是 clamd 扫描客户端。
type Client struct {
	addr    string        // 如 "127.0.0.1:3310"
	timeout time.Duration // 单次扫描超时
}

// New 创建客户端。addr 为 clamd 地址(host:port)。
func New(addr string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &Client{addr: addr, timeout: timeout}
}

// Scan 把邮件全文发给 clamd 扫描。
// 返回 (病毒名, error):命中病毒时返回 ErrVirusFound 且病毒名非空;
// clamd 不可达等错误原样返回(调用方可决定放行或拒收)。
func (c *Client) Scan(ctx context.Context, data []byte) (string, error) {
	conn, err := net.DialTimeout("tcp", c.addr, 5*time.Second)
	if err != nil {
		return "", fmt.Errorf("连接 clamd(%s): %w", c.addr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(c.timeout))

	// zINSTREAM 命令 + 分块数据(每块 4 字节大端长度 + 内容,空块结束)
	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return "", fmt.Errorf("发送 INSTREAM 命令: %w", err)
	}
	const chunkSize = 1024 * 1024 // 1MiB 分块
	for len(data) > 0 {
		n := min(len(data), chunkSize)
		var hdr [4]byte
		binary.BigEndian.PutUint32(hdr[:], uint32(n))
		if _, err := conn.Write(hdr[:]); err != nil {
			return "", fmt.Errorf("写分块头: %w", err)
		}
		if _, err := conn.Write(data[:n]); err != nil {
			return "", fmt.Errorf("写分块数据: %w", err)
		}
		data = data[n:]
	}
	if _, err := conn.Write([]byte{0, 0, 0, 0}); err != nil {
		return "", fmt.Errorf("写终止块: %w", err)
	}

	// 读取响应:stream: OK 或 stream: <病毒> FOUND
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("读取 clamd 响应: %w", err)
	}
	resp := strings.TrimSpace(line)
	if strings.HasSuffix(resp, "OK") {
		return "", nil
	}
	if strings.Contains(resp, "FOUND") {
		virus := strings.TrimSpace(strings.TrimSuffix(resp, "FOUND"))
		virus = strings.TrimPrefix(virus, "stream:")
		virus = strings.TrimSpace(virus)
		return virus, ErrVirusFound
	}
	return "", fmt.Errorf("clamd 响应异常: %q", resp)
}

// Ping 检查 clamd 是否可用(供启动时探测与日志)。
func (c *Client) Ping() error {
	conn, err := net.DialTimeout("tcp", c.addr, 3*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	return nil
}
