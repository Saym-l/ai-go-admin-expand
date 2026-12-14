package crontab

import (
	"context"
	"errors"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/plugin/dbresolver"
)

// CrontabRepository 定时任务仓储，嵌入通用仓储并扩展任务专属查询
type CrontabRepository struct {
	*repository.Repository[model.Crontab]
}

// NewCrontabRepository 创建定时任务仓储实例
func NewCrontabRepository(opts ...repository.Option) *CrontabRepository {
	return &CrontabRepository{
		Repository: repository.NewRepository[model.Crontab](opts...),
	}
}

// FindByID 按 ID 查询任务，未找到返回 nil
func (r *CrontabRepository) FindByID(ctx context.Context, id uint) (*model.Crontab, error) {
	record, err := gorm.G[model.Crontab](r.DB()).Where("id = ?", id).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &record, nil
}

// FindByIDWrite 强制走主库按 ID 查询任务（写后读等强一致场景使用，规避读写分离延迟）
func (r *CrontabRepository) FindByIDWrite(ctx context.Context, id uint) (*model.Crontab, error) {
	record, err := gorm.G[model.Crontab](r.DB(), dbresolver.Write).Where("id = ?", id).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &record, nil
}

// FindByIDs 批量按 ID 查询任务
func (r *CrontabRepository) FindByIDs(ctx context.Context, ids []uint) ([]model.Crontab, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return gorm.G[model.Crontab](r.DB(), dbresolver.Write).Where("id IN ?", ids).Find(ctx)
}

// ListEnabled 走主库查询全部启用状态的任务（调度器启动与重同步需强一致读取）
func (r *CrontabRepository) ListEnabled(ctx context.Context) ([]model.Crontab, error) {
	return gorm.G[model.Crontab](r.DB(), dbresolver.Write).Where("status = ?", "enable").Find(ctx)
}

// UpdateLastRunAt 更新任务上次执行时间
func (r *CrontabRepository) UpdateLastRunAt(ctx context.Context, id uint, at time.Time) error {
	_, err := gorm.G[model.Crontab](r.DB()).Where("id = ?", id).Update(ctx, "last_run_at", at)
	return err
}

// ExistsByName 判断指定任务标识是否已存在（可排除指定 ID，用于更新场景）
func (r *CrontabRepository) ExistsByName(ctx context.Context, name string, excludeID uint) (bool, error) {
	q := gorm.G[model.Crontab](r.DB()).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id != ?", excludeID)
	}
	n, err := q.Count(ctx, "id")
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// UpsertCodeJob 按任务标识 upsert 代码定义的任务：定义字段（title/handler/cron_expr/params/remark/source）
// 以代码为准覆盖；status 仅首次插入时取代码默认值，此后以数据库为准（后台开关持久有效）
func (r *CrontabRepository) UpsertCodeJob(ctx context.Context, job *model.Crontab) error {
	return gorm.G[model.Crontab](r.DB(), clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"title", "handler", "cron_expr", "params", "remark", "source", "updated_at"}),
	}).Create(ctx, job)
}

// ListBySource 走主库查询指定来源的全部任务（启动同步需紧跟 upsert 强一致读取）
func (r *CrontabRepository) ListBySource(ctx context.Context, source string) ([]model.Crontab, error) {
	return gorm.G[model.Crontab](r.DB(), dbresolver.Write).Where("source = ?", source).Find(ctx)
}

// DisableByIDs 批量将任务置为禁用状态
func (r *CrontabRepository) DisableByIDs(ctx context.Context, ids []uint) error {
	_, err := gorm.G[model.Crontab](r.DB()).Where("id IN ?", ids).Update(ctx, "status", "disable")
	return err
}
