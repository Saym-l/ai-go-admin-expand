// Package mail 邮件发送基础设施，SMTP 连接参数读取自系统配置（数据库 mail 分组）
package mail

import (
	"context"
	"errors"
	"strconv"

	"gopkg.in/gomail.v2"
	"gorm.io/gorm"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"
)

// Send 发送邮件，html=false 时 body 按纯文本发送
//
// SMTP 参数实时读取系统配置 mail 分组（后台「系统配置」页可编辑），未配置时返回错误。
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

	port, err := strconv.Atoi(vals["smtp_port"])
	if err != nil || vals["smtp_server"] == "" {
		return errors.New("mail: SMTP 服务器/端口未正确配置")
	}

	m := gomail.NewMessage()
	m.SetHeader("From", vals["smtp_sender_mail"])
	m.SetHeader("To", to)
	m.SetHeader("Subject", subject)
	if html {
		m.SetBody("text/html", body)
	} else {
		m.SetBody("text/plain", body)
	}

	d := gomail.NewDialer(vals["smtp_server"], port, vals["smtp_user"], vals["smtp_pass"])
	if vals["smtp_verification"] == "SSL" {
		d.SSL = true
	}
	return d.DialAndSend(m)
}
