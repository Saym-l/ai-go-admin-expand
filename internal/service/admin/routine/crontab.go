package routine

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ai-go-hub/ai-go-admin/internal/kit/bindx"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoCrontab "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/crontab"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/internal/task"
)

// CrontabService 定时任务服务
type CrontabService struct {
	service.IService[model.Crontab]
	repo *repoCrontab.CrontabRepository
}

// NewCrontabService 创建定时任务服务实例
func NewCrontabService(repo *repoCrontab.CrontabRepository) *CrontabService {
	return &CrontabService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}

// Create 覆写通用创建方法：先规范化并校验任务配置，入库后热注册到调度器
func (s *CrontabService) Create(ctx context.Context, tri *bindx.Tri[model.Crontab], opts service.Options) error {
	normalizeCrontabModel(&tri.Model)
	if task.IsCodeJob(tri.Model.Name) {
		return fmt.Errorf("任务标识 %q 为代码定义任务，请在代码中维护", tri.Model.Name)
	}
	// 任务来源不允许通过接口指定，后台创建的一律为 manual
	tri.Model.Source = "manual"
	if err := s.validateModel(ctx, &tri.Model, 0); err != nil {
		return err
	}
	if err := s.IService.Create(ctx, tri, opts); err != nil {
		return err
	}
	return task.Manager().SyncTask(&tri.Model)
}

// Update 覆写通用更新方法：按更新后的完整模型校验，入库后按最新记录热更新调度器
func (s *CrontabService) Update(ctx context.Context, tri *bindx.Tri[model.Crontab], opts service.Options) error {
	id, err := strconv.ParseUint(opts.PrimaryKeyValue, 10, 64)
	if err != nil {
		return fmt.Errorf("主键错误: %w", err)
	}

	// 任务来源不允许通过接口变更
	delete(tri.Map, "source")

	row, err := s.repo.FindByIDWrite(ctx, uint(id))
	if err != nil {
		return err
	}
	if row == nil {
		return fmt.Errorf("任务不存在")
	}
	if row.Source == "code" {
		// 代码定义任务仅启停状态与超时时间可在后台维护，使用严格白名单过滤，
		// 避免残留 id/created_at 等只读字段破坏空更新短路或未来新增字段被篡改
		allowed := make(map[string]any, 2)
		for _, field := range []string{"status", "timeout"} {
			if v, ok := tri.Map[field]; ok {
				allowed[field] = v
			}
		}
		tri.Map = allowed
		if len(tri.Map) == 0 {
			return nil
		}
	} else {
		normalizeCrontabPatch(tri.Map)
		if v, ok := tri.Map["name"]; ok {
			// 手动任务禁止改名为代码定义任务标识，避免启动 upsert 将其接管
			if name := patchString(v); task.IsCodeJob(name) {
				return fmt.Errorf("任务标识 %q 为代码定义任务，请在代码中维护", name)
			}
		}
	}

	// map 中的值是模型字段类型（例如 params 为 *string），先合成更新后的完整模型再统一校验；
	// 这样也能区分“字段未传”和“字段被显式置空”，空字符串不会再被误认为未传而跳过必填校验
	merged := *row
	applyCrontabPatch(&merged, tri.Map)
	normalizeCrontabModel(&merged)
	if err := s.validateModel(ctx, &merged, uint(id)); err != nil {
		return err
	}

	if err := s.IService.Update(ctx, tri, opts); err != nil {
		return err
	}

	// 写后强一致读取主库，避免读写分离复制延迟把旧配置刷回调度器
	latest, err := s.repo.FindByIDWrite(ctx, uint(id))
	if err != nil {
		return err
	}
	if latest == nil {
		return fmt.Errorf("任务不存在")
	}
	return task.Manager().SyncTask(latest)
}

// Delete 覆写通用删除方法：删除记录后移除调度条目并联动分批清理执行日志
func (s *CrontabService) Delete(ctx context.Context, opts service.Options) error {
	ids := make([]uint, 0, len(opts.PrimaryKeyValues))
	for _, pk := range opts.PrimaryKeyValues {
		id, err := strconv.ParseUint(strings.TrimSpace(pk), 10, 64)
		if err != nil || id == 0 {
			return fmt.Errorf("主键格式错误: %q", pk)
		}
		ids = append(ids, uint(id))
	}
	if len(ids) == 0 {
		return nil
	}

	// 批量查询，消除 N+1；仅禁止删除仍在当前代码注册表中的 code 任务，已从代码移除的孤儿任务允许删除
	rows, err := s.repo.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Source == "code" && task.IsCodeJob(row.Name) {
			return fmt.Errorf("任务 %q 为代码定义任务，不允许在后台删除，请在代码中移除定义", row.Name)
		}
	}

	if err := s.IService.Delete(ctx, opts); err != nil {
		return err
	}

	for _, id := range ids {
		task.Manager().RemoveEntry(id)
	}
	logRepo := repoCrontab.NewCrontabLogRepository()
	if err := logRepo.DeleteByCrontabIDs(ctx, ids); err != nil {
		slog.Error("删除任务执行日志失败", "component", "task", "ids", ids, "error", err)
	}
	return nil
}

// Run 立即执行一次任务（异步执行，即时返回）
func (s *CrontabService) Run(ctx context.Context, id uint) error {
	record, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if record == nil {
		return fmt.Errorf("任务不存在")
	}
	task.Manager().RunNow(id)
	return nil
}

// Handlers 返回全部已注册的任务处理器（供后台界面渲染可选列表）
func (s *CrontabService) Handlers() []map[string]string {
	out := make([]map[string]string, 0)
	for name, meta := range task.Handlers() {
		out = append(out, map[string]string{"name": name, "desc": meta.Desc})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"] < out[j]["name"] })
	return out
}

// validateModel 校验更新后的完整任务模型
func (s *CrontabService) validateModel(ctx context.Context, m *model.Crontab, excludeID uint) error {
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("任务标识不能为空")
	}
	if utf8.RuneCountInString(m.Name) > 64 {
		return fmt.Errorf("任务标识长度不能超过 64 个字符")
	}
	if strings.TrimSpace(m.Title) == "" {
		return fmt.Errorf("任务标题不能为空")
	}
	if utf8.RuneCountInString(m.Title) > 64 {
		return fmt.Errorf("任务标题长度不能超过 64 个字符")
	}
	if strings.TrimSpace(m.Handler) == "" {
		return fmt.Errorf("任务处理器不能为空")
	}
	if utf8.RuneCountInString(m.Handler) > 64 {
		return fmt.Errorf("任务处理器长度不能超过 64 个字符")
	}
	if _, ok := task.Handlers()[m.Handler]; !ok {
		return fmt.Errorf("任务处理器 %q 未注册", m.Handler)
	}
	if strings.TrimSpace(m.CronExpr) == "" {
		return fmt.Errorf("cron 表达式不能为空")
	}
	if utf8.RuneCountInString(m.CronExpr) > 64 {
		return fmt.Errorf("cron 表达式长度不能超过 64 个字符")
	}
	if err := task.ValidateExpr(m.CronExpr); err != nil {
		return fmt.Errorf("cron 表达式错误: %w", err)
	}
	if m.Status != "enable" && m.Status != "disable" {
		return fmt.Errorf("任务状态仅支持 enable/disable")
	}
	if m.Timeout < 0 || m.Timeout > math.MaxInt32 {
		return fmt.Errorf("执行超时时间必须在 0-%d 秒之间", math.MaxInt32)
	}
	if m.Remark != nil && utf8.RuneCountInString(*m.Remark) > 255 {
		return fmt.Errorf("备注长度不能超过 255 个字符")
	}
	if m.Params != nil && strings.TrimSpace(*m.Params) != "" {
		var raw any
		if err := json.Unmarshal([]byte(*m.Params), &raw); err != nil {
			return fmt.Errorf("任务参数不是合法 JSON: %w", err)
		}
		if obj, ok := raw.(map[string]any); !ok || obj == nil {
			return fmt.Errorf("任务参数必须是 JSON 对象")
		}
	}

	exists, err := s.repo.ExistsByName(ctx, m.Name, excludeID)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("任务标识 %q 已存在", m.Name)
	}
	return nil
}

// normalizeCrontabModel 规范化定时任务模型字符串字段（去除首尾空白、纯空白 params 归一为 nil）
func normalizeCrontabModel(m *model.Crontab) {
	m.Name = strings.TrimSpace(m.Name)
	m.Title = strings.TrimSpace(m.Title)
	m.Handler = strings.TrimSpace(m.Handler)
	m.CronExpr = strings.TrimSpace(m.CronExpr)
	if m.Params != nil {
		trimmed := strings.TrimSpace(*m.Params)
		if trimmed == "" {
			m.Params = nil
		} else {
			m.Params = &trimmed
		}
	}
}

// normalizeCrontabPatch 规范化局部更新 map 中的字符串字段
func normalizeCrontabPatch(patch map[string]any) {
	for _, key := range []string{"name", "title", "handler", "cron_expr"} {
		if v, ok := patch[key]; ok {
			patch[key] = strings.TrimSpace(patchString(v))
		}
	}
	if v, ok := patch["params"]; ok {
		ptr := patchStringPtr(v)
		if ptr == nil || strings.TrimSpace(*ptr) == "" {
			patch["params"] = (*string)(nil)
		} else {
			trimmed := strings.TrimSpace(*ptr)
			patch["params"] = &trimmed
		}
	}
}

// applyCrontabPatch 将 bindx 的类型化更新 map 合并到完整模型上
func applyCrontabPatch(dst *model.Crontab, patch map[string]any) {
	for key, value := range patch {
		switch key {
		case "name":
			dst.Name = patchString(value)
		case "title":
			dst.Title = patchString(value)
		case "handler":
			dst.Handler = patchString(value)
		case "cron_expr":
			dst.CronExpr = patchString(value)
		case "params":
			dst.Params = patchStringPtr(value)
		case "status":
			dst.Status = patchString(value)
		case "timeout":
			dst.Timeout = patchInt(value)
		case "remark":
			dst.Remark = patchStringPtr(value)
		}
	}
}

func patchString(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case *string:
		if value != nil {
			return *value
		}
	}
	return ""
}

func patchStringPtr(v any) *string {
	switch value := v.(type) {
	case *string:
		return value
	case string:
		return &value
	case nil:
		return nil
	}
	return nil
}

func patchInt(v any) int {
	switch value := v.(type) {
	case int:
		return value
	case int32:
		return int(value)
	case int64:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}
