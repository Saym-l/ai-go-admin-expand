// Package jobs 队列任务实现，init 机制经包级变量注册，由 serve/worker 空白导入触发
package jobs

import (
	"context"
	"fmt"

	"github.com/hibiken/asynq"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/mail"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue"
)

// MailPayload 邮件发送任务载荷
type MailPayload struct {
	To      string `json:"to"`      // 收件人邮箱
	Subject string `json:"subject"` // 主题
	Body    string `json:"body"`    // 正文
	HTML    bool   `json:"html"`    // 是否 HTML 格式正文
}

// MailSend 邮件发送任务入队句柄
//
// 用法：jobs.MailSend.Enqueue(ctx, jobs.MailPayload{To: "...", Subject: "...", Body: "..."})
var MailSend = queue.Register("mail:send", func(ctx context.Context, p MailPayload) error {
	if p.To == "" || p.Subject == "" {
		// 参数错误重试无意义，包装 SkipRetry 直接入 archive
		return fmt.Errorf("mail: 收件人与主题不能为空: %w", asynq.SkipRetry)
	}
	return mail.Send(ctx, p.To, p.Subject, p.Body, p.HTML)
})
