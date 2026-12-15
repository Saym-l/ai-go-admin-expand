package mail

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSendWithConfigValidation(t *testing.T) {
	baseCfg := SMTPConfig{
		Host:   "127.0.0.1",
		Port:   25,
		Sender: "noreply@example.com",
	}
	baseMsg := Message{
		To:      "user@example.com",
		Subject: "hi",
		Body:    "hello",
	}

	cases := []struct {
		name string
		cfg  SMTPConfig
		msg  Message
		want error
	}{
		{"empty host", SMTPConfig{Port: 25, Sender: "a@b.com"}, baseMsg, ErrInvalidConfig},
		{"bad port", SMTPConfig{Host: "127.0.0.1", Port: 70000, Sender: "a@b.com"}, baseMsg, ErrInvalidConfig},
		{"empty sender", SMTPConfig{Host: "127.0.0.1", Port: 25, Sender: ""}, baseMsg, ErrInvalidConfig},
		{"crlf sender", SMTPConfig{Host: "127.0.0.1", Port: 25, Sender: "a@b.com\r\nBcc: x@y.com"}, baseMsg, ErrInvalidConfig},
		{"bad to", baseCfg, Message{To: "not-an-email", Subject: "s"}, ErrInvalidAddress},
		{"crlf to", baseCfg, Message{To: "u@e.com\r\nX: 1", Subject: "s"}, ErrInvalidAddress},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := SendWithConfig(context.Background(), tc.cfg, tc.msg)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, 期望匹配 %v", err, tc.want)
			}
		})
	}
}

// TestSendWithConfigRespectsContextCancel 验证对端 SMTP 假死时，ctx 取消可立即打断阻塞 I/O
func TestSendWithConfigRespectsContextCancel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	// 模拟假死服务器：accept 后既不发 banner 也不关闭连接
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			accepted <- conn
		}
	}()
	t.Cleanup(func() {
		select {
		case c := <-accepted:
			_ = c.Close()
		default:
		}
	})

	addr := ln.Addr().(*net.TCPAddr)
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	start := time.Now()
	err = SendWithConfig(ctx, SMTPConfig{
		Host:                "127.0.0.1",
		Port:                addr.Port,
		AllowPrivateNetwork: true,
		Sender:              "noreply@example.com",
	}, Message{
		To:      "user@example.com",
		Subject: "超时测试",
		Body:    "body",
	})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("假死服务器应返回超时错误")
	}
	if elapsed > time.Second {
		t.Fatalf("ctx 取消响应过慢: %s", elapsed)
	}
}

// TestSendWithConfigMockSMTP 验证完整 SMTP 交互及 UTF-8 主题/正文编码
func TestSendWithConfigMockSMTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	gotData := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		write := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		write("220 mock-smtp ready")

		inData := false
		var body strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					gotData <- body.String()
					write("250 OK")
					continue
				}
				body.WriteString(line)
				continue
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				write("250-mock-smtp")
				write("250 OK")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				write("250 OK")
			case strings.HasPrefix(upper, "RCPT TO:"):
				write("250 OK")
			case upper == "DATA":
				inData = true
				write("354 Start mail input")
			case upper == "QUIT":
				write("221 Bye")
				return
			default:
				write("250 OK")
			}
		}
	}()

	addr := ln.Addr().(*net.TCPAddr)
	err = SendWithConfig(context.Background(), SMTPConfig{
		Host:                "127.0.0.1",
		Port:                addr.Port,
		AllowPrivateNetwork: true,
		Sender:              "noreply@example.com",
	}, Message{
		To:      "user@example.com",
		Subject: "测试中文主题",
		Body:    "<p>你好</p>",
		HTML:    true,
	})
	if err != nil {
		t.Fatalf("SendWithConfig: %v", err)
	}

	raw := <-gotData
	if !strings.Contains(raw, "Content-Type: text/html; charset=UTF-8") {
		t.Fatalf("缺少 HTML Content-Type: %s", raw)
	}
	if !strings.Contains(raw, "=?utf-8?q?") {
		t.Fatalf("中文主题未做 RFC2047 编码: %s", raw)
	}
}
