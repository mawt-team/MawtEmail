package antivirus

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

// mockClamd 起一个模拟 clamd 服务:读取 INSTREAM 数据后按配置响应。
func mockClamd(t *testing.T, response string) (addr string, closeFn func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				// 读取 zINSTREAM\0(10 字节)
				buf := make([]byte, 10)
				if _, err := io.ReadFull(c, buf); err != nil {
					return
				}
				// 读数据块直到终止块
				var hdr [4]byte
				for {
					if _, err := io.ReadFull(c, hdr[:]); err != nil {
						return
					}
					n := binary.BigEndian.Uint32(hdr[:])
					if n == 0 {
						break
					}
					if _, err := io.CopyN(io.Discard, c, int64(n)); err != nil {
						return
					}
				}
				_, _ = c.Write([]byte(response + "\n"))
			}(conn)
		}
	}()
	return ln.Addr().String(), func() { ln.Close() }
}

func TestScanClean(t *testing.T) {
	addr, closeFn := mockClamd(t, "stream: OK")
	defer closeFn()
	c := New(addr, 5*time.Second)
	virus, err := c.Scan(context.Background(), []byte("clean mail body"))
	if err != nil || virus != "" {
		t.Fatalf("干净邮件应无病毒, virus=%q err=%v", virus, err)
	}
}

func TestScanVirus(t *testing.T) {
	addr, closeFn := mockClamd(t, "stream: Eicar-Test-Signature FOUND")
	defer closeFn()
	c := New(addr, 5*time.Second)
	virus, err := c.Scan(context.Background(), []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR"))
	if !errorsIsVirus(err) {
		t.Fatalf("应返回 ErrVirusFound, got %v", err)
	}
	if virus != "Eicar-Test-Signature" {
		t.Fatalf("病毒名解析错误: %q", virus)
	}
}

func TestScanUnreachable(t *testing.T) {
	// 端口未监听 → 连接错误(调用方决定放行)
	c := New("127.0.0.1:1", time.Second)
	if _, err := c.Scan(context.Background(), []byte("x")); err == nil {
		t.Fatal("不可达应返回错误")
	}
}

func TestPingUsesClamdProtocol(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		cmd := make([]byte, 6)
		if _, err := io.ReadFull(conn, cmd); err == nil && string(cmd) == "zPING\x00" {
			_, _ = conn.Write([]byte("PONG\x00"))
		}
	}()
	if err := New(ln.Addr().String(), time.Second).Ping(); err != nil {
		t.Fatalf("PING should receive PONG: %v", err)
	}
}

func errorsIsVirus(err error) bool {
	return err == ErrVirusFound
}
