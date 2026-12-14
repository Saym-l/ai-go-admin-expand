package routine

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/task"
)

func init() {
	task.RegisterHandler("test_crontab_handler", "测试处理器", func(ctx context.Context, params map[string]any) error { return nil })
}

func validCrontabForTest() model.Crontab {
	return model.Crontab{
		Name:     "unit_test_task",
		Title:    "单元测试任务",
		Handler:  "test_crontab_handler",
		CronExpr: "0 3 * * *",
		Status:   "enable",
	}
}

// TestValidateModelRejectsInvalidDefinition 校验非法任务定义在进入数据库前被拒绝
func TestValidateModelRejectsInvalidDefinition(t *testing.T) {
	svc := &CrontabService{}
	arrayParams := `[]`
	tests := []struct {
		name   string
		mutate func(*model.Crontab)
		want   string
	}{
		{"empty handler", func(m *model.Crontab) { m.Handler = "" }, "任务处理器不能为空"},
		{"empty cron", func(m *model.Crontab) { m.CronExpr = "" }, "cron 表达式不能为空"},
		{"invalid status", func(m *model.Crontab) { m.Status = "bad" }, "任务状态仅支持"},
		{"negative timeout", func(m *model.Crontab) { m.Timeout = -1 }, "必须在 0-"},
		{"overflow timeout", func(m *model.Crontab) { m.Timeout = math.MaxInt32 + 1 }, "必须在 0-"},
		{"array params", func(m *model.Crontab) { m.Params = &arrayParams }, "JSON 对象"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validCrontabForTest()
			tt.mutate(&m)
			err := svc.validateModel(context.Background(), &m, 0)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("validateModel err = %v, 期望包含 %q", err, tt.want)
			}
		})
	}
}

// TestApplyCrontabPatchParamsPointer 校验 bindx 中 *string 类型的 params 能正确合并
func TestApplyCrontabPatchParamsPointer(t *testing.T) {
	params := `{"keep_days":30}`
	row := model.Crontab{}
	applyCrontabPatch(&row, map[string]any{
		"params":  &params,
		"timeout": 120,
		"status":  "disable",
	})
	if row.Params == nil || *row.Params != params {
		t.Fatalf("params 合并结果 = %v, 期望 %q", row.Params, params)
	}
	if row.Timeout != 120 || row.Status != "disable" {
		t.Fatalf("合并结果 timeout/status = %d/%s", row.Timeout, row.Status)
	}
}

// TestNormalizeCrontabModel 校验首尾空白裁剪与纯空白 params 归一为 nil
func TestNormalizeCrontabModel(t *testing.T) {
	blank := "   \n\t "
	m := model.Crontab{
		Name:     " token_clean ",
		Title:    " 标题 ",
		Handler:  " test_crontab_handler ",
		CronExpr: " 0 3 * * * ",
		Params:   &blank,
	}
	normalizeCrontabModel(&m)
	if m.Name != "token_clean" || m.Title != "标题" || m.Handler != "test_crontab_handler" || m.CronExpr != "0 3 * * *" {
		t.Fatalf("字段未裁剪空白: %+v", m)
	}
	if m.Params != nil {
		t.Fatalf("纯空白 params 应归一为 nil，实际 = %q", *m.Params)
	}
}
