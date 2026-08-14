package smtp

import (
	"bufio"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// deadlineConn 是 readData 所需的最小连接实现(仅 SetReadDeadline)。
type deadlineConn struct {
	net.Conn
}

func (c *deadlineConn) SetReadDeadline(t time.Time) error { return nil }

func newDataSession(input string) *session {
	return &session{
		conn:    &deadlineConn{},
		reader:  bufio.NewReader(strings.NewReader(input)),
		timeout: time.Minute,
	}
}

func TestReadData(t *testing.T) {
	t.Run("终止符结束的邮件正常接收", func(t *testing.T) {
		s := newDataSession("Subject: hi\r\n\r\nbody line\r\n.\r\n")
		data, err := s.readData()
		if err != nil {
			t.Fatalf("readData() 意外错误: %v", err)
		}
		if !strings.Contains(string(data), "body line") {
			t.Fatalf("正文丢失: %q", data)
		}
	})
	t.Run("未收到终止符即 EOF 必须放弃事务", func(t *testing.T) {
		s := newDataSession("Subject: hi\r\n\r\ntruncated body")
		data, err := s.readData()
		if !errors.Is(err, io.EOF) {
			t.Fatalf("截断数据应返回 EOF 放弃事务, got err=%v data=%q", err, data)
		}
		if data != nil {
			t.Fatalf("放弃事务时不得返回任何数据, got %q", data)
		}
	})
	t.Run("空输入 EOF 同样放弃", func(t *testing.T) {
		s := newDataSession("")
		data, err := s.readData()
		if !errors.Is(err, io.EOF) || data != nil {
			t.Fatalf("空输入应返回 EOF 且无数据, got err=%v data=%q", err, data)
		}
	})
	t.Run("行首点转义正常", func(t *testing.T) {
		s := newDataSession("..leading dot\r\nplain\r\n.\r\n")
		data, err := s.readData()
		if err != nil {
			t.Fatalf("readData() 意外错误: %v", err)
		}
		if !strings.Contains(string(data), ".leading dot") {
			t.Fatalf("点转义解码失败: %q", data)
		}
	})
}

func TestReadDataTimeout(t *testing.T) {
	// 对端保持连接但迟迟不写数据:必须按超时放弃,不得投递部分内容
	c1, c2 := net.Pipe()
	defer c2.Close()
	s := &session{
		conn:    c1,
		reader:  bufio.NewReader(c1),
		timeout: 50 * time.Millisecond,
	}
	data, err := s.readData()
	if data != nil {
		t.Fatalf("读超时应放弃事务且无数据, got %q", data)
	}
	if !isReadTimeout(err) {
		t.Fatalf("应返回超时错误, got %v", err)
	}
}
