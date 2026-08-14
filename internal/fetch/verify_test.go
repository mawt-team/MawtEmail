package fetch

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestVerifyAccountPOP3(t *testing.T) {
	tests := []struct {
		name      string
		passReply string
		wantErr   bool
	}{
		{name: "valid credentials", passReply: "+OK authenticated"},
		{name: "invalid credentials", passReply: "-ERR invalid credentials", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()

			serverDone := make(chan error, 1)
			go serveTestPOP3(listener, tt.passReply, serverDone)

			port := listener.Addr().(*net.TCPAddr).Port
			err = VerifyAccount(context.Background(), &Account{
				Provider: "pop3", Host: "127.0.0.1", Port: port,
				Username: "user@example.com", Password: "AliceTest@9x2",
				AllowPrivateEndpoint: true,
			})
			if (err != nil) != tt.wantErr {
				t.Fatalf("VerifyAccount() error = %v, wantErr %v", err, tt.wantErr)
			}

			select {
			case serverErr := <-serverDone:
				if serverErr != nil {
					t.Fatal(serverErr)
				}
			case <-time.After(time.Second):
				t.Fatal("test POP3 server did not finish")
			}
		})
	}
}

func serveTestPOP3(listener net.Listener, passReply string, done chan<- error) {
	conn, err := listener.Accept()
	if err != nil {
		done <- err
		return
	}
	defer conn.Close()
	reader := bufio.NewReader(conn)
	if _, err = fmt.Fprint(conn, "+OK test server\r\n"); err != nil {
		done <- err
		return
	}
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			done <- nil
			return
		}
		switch {
		case strings.HasPrefix(line, "USER "):
			_, err = fmt.Fprint(conn, "+OK user accepted\r\n")
		case strings.HasPrefix(line, "PASS "):
			_, err = fmt.Fprintf(conn, "%s\r\n", passReply)
		case strings.HasPrefix(line, "QUIT"):
			_, err = fmt.Fprint(conn, "+OK bye\r\n")
			done <- err
			return
		default:
			done <- fmt.Errorf("unexpected command: %q", line)
			return
		}
		if err != nil {
			done <- err
			return
		}
	}
}

func TestVerifyAccountRejectsUnknownProvider(t *testing.T) {
	err := VerifyAccount(context.Background(), &Account{Provider: "smtp"})
	if err == nil || !strings.Contains(err.Error(), "不支持的协议") {
		t.Fatalf("VerifyAccount() error = %v", err)
	}
}
