package routine

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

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

// Create 覆写通用创建方法：先校验任务配置，入库后热注册到调度器
func (s *CrontabService) Create(ctx context.Context, tri *bindx.Tri[model.Crontab], opts service.Options) error {
	if task.IsCodeJob(tri.Model.Name) {
		return fmt.Errorf("任务标识 %q 为代码定义任务，请在代码中维护", tri.Model.Name)
	}
	// 任务来源不允许通过接口指定，后台创建的一律为 manual
	tri.Model.Source = "manual"
	if err := s.validate(ctx, tri.Model.Handler, tri.Model.CronExpr, tri.Model.Params, tri.Model.Name, 0); err != nil {
		return err
	}
	if err := s.IService.Create(ctx, tri, opts); err != nil {
		return err
	}
	return task.Manager().SyncTask(&tri.Model)
}

// Update 覆写通用更新方法：仅校验有变更的字段，入库后按最新记录热更新调度器
func (s *CrontabService) Update(ctx context.Context, tri *bindx.Tri[model.Crontab], opts service.Options) error {
	id, err := strconv.ParseUint(opts.PrimaryKeyValue, 10, 64)
	if err != nil {
		return fmt.Errorf("主键错误: %w", err)
	}

	// 任务来源不允许通过接口变更
	delete(tri.Map, "source")

	row, err := s.repo.FindByID(ctx, uint(id))
	if err != nil {
		return err
	}
	if row == nil {
		return fmt.Errorf("任务不存在")
	}
	if row.Source == "code" {
		// 代码定义任务仅启停状态可在后台维护，定义字段静默剔除：
		// 前端开关切换时整行提交（含定义字段原值），剔除后语义等价于仅更新 status；
		// 即便被恶意篡改定义字段也不会生效——每次启动 upsert 本就以其代码为准覆盖
		for _, field := range []string{"name", "title", "handler", "cron_expr", "params", "remark"} {
			delete(tri.Map, field)
		}
		if len(tri.Map) == 0 {
			return nil
		}
	} else if v, ok := tri.Map["name"]; ok {
		// 手动任务禁止改名为代码定义任务标识，避免启动 upsert 将其接管
		if name, _ := v.(string); task.IsCodeJob(name) {
			return fmt.Errorf("任务标识 %q 为代码定义任务，请在代码中维护", name)
		}
	}

	var handler, cronExpr, name string
	var params *string
	if v, ok := tri.Map["handler"]; ok {
		handler, _ = v.(string)
	}
	if v, ok := tri.Map["cron_expr"]; ok {
		cronExpr, _ = v.(string)
	}
	if v, ok := tri.Map["params"]; ok {
		if s, ok := v.(string); ok {
			params = &s
		}
	}
	if v, ok := tri.Map["name"]; ok {
		name, _ = v.(string)
	}
	if err := s.validate(ctx, handler, cronExpr, params, name, uint(id)); err != nil {
		return err
	}

	if err := s.IService.Update(ctx, tri, opts); err != nil {
		return err
	}

	// 更新为局部字段（map 所见即所得），需回读完整记录后再同步调度器
	latest, err := s.repo.FindByID(ctx, uint(id))
	if err != nil || latest == nil {
		return err
	}
	return task.Manager().SyncTask(latest)
}

// Delete 覆写通用删除方法：删除记录后移除调度条目并联动清理执行日志
func (s *CrontabService) Delete(ctx context.Context, opts service.Options) error {
	// 代码定义任务禁止在后台删除（删除后下次启动 upsert 会复活且日志关联断裂），请在代码中移除定义
	for _, pk := range opts.PrimaryKeyValues {
		id, err := strconv.ParseUint(pk, 10, 64)
		if err != nil {
			continue
		}
		row, err := s.repo.FindByID(ctx, uint(id))
		if err != nil {
			return err
		}
		if row != nil && row.Source == "code" {
			return fmt.Errorf("任务 %q 为代码定义任务，不允许在后台删除，请在代码中移除定义", row.Name)
		}
	}

	if err := s.IService.Delete(ctx, opts); err != nil {
		return err
	}

	logRepo := repoCrontab.NewCrontabLogRepository()
	for _, pk := range opts.PrimaryKeyValues {
		id, err := strconv.ParseUint(pk, 10, 64)
		if err != nil {
			continue
		}
		task.Manager().RemoveEntry(uint(id))
		_ = logRepo.DeleteByCrontabID(ctx, uint(id))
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
	return out
}

// validate 校验任务配置，空值字段跳过（更新场景只校验有变更的字段）
func (s *CrontabService) validate(ctx context.Context, handler, cronExpr string, params *string, name string, excludeID uint) error {
	if handler != "" {
		if _, ok := task.Handlers()[handler]; !ok {
			return fmt.Errorf("任务处理器 %q 未注册", handler)
		}
	}
	if cronExpr != "" {
		if err := task.ValidateExpr(cronExpr); err != nil {
			return fmt.Errorf("cron 表达式错误: %w", err)
		}
	}
	if params != nil && *params != "" {
		var v any
		if err := json.Unmarshal([]byte(*params), &v); err != nil {
			return fmt.Errorf("任务参数不是合法 JSON: %w", err)
		}
	}
	if name != "" {
		exists, err := s.repo.ExistsByName(ctx, name, excludeID)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("任务标识 %q 已存在", name)
		}
	}
	return nil
}
