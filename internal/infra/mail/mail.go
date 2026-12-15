// Package mail 邮件发送基础设施，SMTP 连接参数读取自系统配置（数据库 mail 分组）
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/pkg/netx"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"
)

const (
	defaultDialTimeout = 10 * time.Second
	defaultSendTimeout = 30 * time.Second
)

var (
	// ErrInvalidConfig SMTP 服务器/端口/发件人等系统配置不合法
	ErrInvalidConfig = errors.New("mail: SMTP 配置无效")
	// ErrInvalidAddress 收件人邮箱地址不合法
	ErrInvalidAddress = errors.New("mail: 收件人邮箱地址无效")
)

// SMTPConfig SMTP 服务器连接配置
type SMTPConfig struct {
	Host                string
	Port                int
	User                string
	Pass                string
	Sender              string
	Verification        string // SSL / TLS / 空
	AllowPrivateNetwork bool   // 是否允许连接 回环/RFC1918 私网 SMTP（默认禁止，降低 SSRF 风险）
}

// Message 邮件内容
type Message struct {
	To      string
	Subject string
	Body    string
	HTML    bool
}

// Send 发送邮件，html=false 时 body 按纯文本发送
//
// SMTP 参数实时读取系统配置 mail 分组（后台「系统配置」页可编辑），未配置时返回 ErrInvalidConfig。
func Send(ctx context.Context, to, subject, body string, html bool) error {
	rows, err := gorm.G[model.Config](database.DB()).
		Where(`"group" = ?`, "mail").
		Find(ctx)
	if err != nil {
		return err
	}

	vals := make(map[string]string, len(rows))
	for _, row := range rows {
		vals[row.Name] = util.FromPtr(row.Value)
	}

	port, err := strconv.Atoi(strings.TrimSpace(vals["smtp_port"]))
	if err != nil {
		return fmt.Errorf("%w: 端口格式错误", ErrInvalidConfig)
	}

	cfg := SMTPConfig{
		Host:                vals["smtp_server"],
		Port:                port,
		User:                vals["smtp_user"],
		Pass:                vals["smtp_pass"],
		Sender:              vals["smtp_sender_mail"],
		Verification:        vals["smtp_verification"],
		AllowPrivateNetwork: config.Get().Security.AllowPrivateNetwork,
	}
	return SendWithConfig(ctx, cfg, Message{
		To:      to,
		Subject: subject,
		Body:    body,
		HTML:    html,
	})
}

// SendWithConfig 使用指定 SMTP 配置发送邮件，全程响应 ctx 取消并强制读写超时与 TLS 1.2+
func SendWithConfig(ctx context.Context, cfg SMTPConfig, msg Message) error {
	host := strings.TrimSpace(cfg.Host)
	if host == "" || cfg.Port < 1 || cfg.Port > 65535 {
		return fmt.Errorf("%w: 服务器或端口未正确配置", ErrInvalidConfig)
	}

	senderAddr, err := parseAddress(cfg.Sender)
	if err != nil {
		return fmt.Errorf("%w: 发件人邮箱无效: %v", ErrInvalidConfig, err)
	}

	toAddr, err := parseAddress(msg.To)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidAddress, err)
	}

	sendCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		sendCtx, cancel = context.WithTimeout(ctx, defaultSendTimeout)
		defer cancel()
	}

	deadline, _ := sendCtx.Deadline()
	addr := net.JoinHostPort(host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: defaultDialTimeout, Control: netx.Control(cfg.AllowPrivateNetwork)}
	tlsCfg := &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	}

	verify := strings.ToUpper(strings.TrimSpace(cfg.Verification))
	var conn net.Conn
	if verify == "SSL" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsCfg}).DialContext(sendCtx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(sendCtx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("mail: 连接 SMTP 服务器: %w", err)
	}
	defer conn.Close()

	_ = conn.SetDeadline(deadline)
	stopCancel := context.AfterFunc(sendCtx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopCancel()

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("mail: 创建 SMTP 客户端: %w", err)
	}
	defer client.Close()

	if verify != "SSL" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("mail: STARTTLS 握手失败: %w", err)
			}
		} else if verify == "TLS" {
			return fmt.Errorf("mail: SMTP 服务器不支持 STARTTLS")
		}
	}

	if cfg.User != "" || cfg.Pass != "" {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(smtp.PlainAuth("", cfg.User, cfg.Pass, host)); err != nil {
				return fmt.Errorf("mail: SMTP 认证失败: %w", err)
			}
		}
	}

	if err := client.Mail(senderAddr.Address); err != nil {
		return fmt.Errorf("mail: MAIL FROM 失败: %w", err)
	}
	if err := client.Rcpt(toAddr.Address); err != nil {
		return fmt.Errorf("mail: RCPT TO 失败: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("mail: DATA 阶段失败: %w", err)
	}
	if _, err := w.Write(buildMIME(senderAddr, toAddr, msg)); err != nil {
		_ = w.Close()
		return fmt.Errorf("mail: 写入邮件正文失败: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: 提交邮件正文失败: %w", err)
	}

	if err := client.Quit(); err != nil {
		// 邮件正文已成功提交，QUIT 阶段对端提前断连不影响投递结果，但仍上报取消错误
		if sendCtx.Err() != nil {
			return sendCtx.Err()
		}
	}
	return nil
}

func parseAddress(raw string) (*netmail.Address, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return nil, errors.New("地址不能为空或包含换行符")
	}
	addr, err := netmail.ParseAddress(trimmed)
	if err != nil || addr.Address == "" {
		return nil, errors.New("邮箱格式不正确")
	}
	return addr, nil
}

func buildMIME(from, to *netmail.Address, msg Message) []byte {
	subject := strings.NewReplacer("\r", "", "\n", "").Replace(msg.Subject)
	contentType := "text/plain; charset=UTF-8"
	if msg.HTML {
		contentType = "text/html; charset=UTF-8"
	}

	var buf bytes.Buffer
	buf.WriteString("From: " + from.String() + "\r\n")
	buf.WriteString("To: " + to.String() + "\r\n")
	buf.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	buf.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	buf.WriteString("MIME-Version: 1.0\r\n")
	buf.WriteString("Content-Type: " + contentType + "\r\n")
	buf.WriteString("Content-Transfer-Encoding: base64\r\n")
	buf.WriteString("\r\n")

	encoded := base64.StdEncoding.EncodeToString([]byte(msg.Body))
	for i := 0; i < len(encoded); i += 76 {
		end := min(i+76, len(encoded))
		buf.WriteString(encoded[i:end])
		buf.WriteString("\r\n")
	}
	return buf.Bytes()
}
