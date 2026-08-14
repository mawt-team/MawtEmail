package smtp

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
)

func TestAuthRequiresTLS(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	called := false
	s := &session{
		server: &Server{
			Hostname: "mail.example.com",
			Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
			Auth: func(context.Context, string, string) (bool, error) {
				called = true
				return true, nil
			},
		},
		conn:   serverConn,
		writer: bufio.NewWriter(serverConn),
	}
	done := make(chan struct{})
	go func() {
		_ = s.handleAuth("PLAIN ignored")
		close(done)
	}()
	line, err := bufio.NewReader(clientConn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	<-done
	if !strings.HasPrefix(line, "538 ") {
		t.Fatalf("pre-TLS AUTH response = %q", line)
	}
	if called {
		t.Fatal("authenticator must not receive credentials before TLS")
	}
}
