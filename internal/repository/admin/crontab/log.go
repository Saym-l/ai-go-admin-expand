package crontab

import (
	"context"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"

	"gorm.io/gorm"
)

// CrontabLogRepository 定时任务执行日志仓储，嵌入通用仓储并扩展日志专属查询
type CrontabLogRepository struct {
	*repository.Repository[model.CrontabLog]
}

// NewCrontabLogRepository 创建定时任务执行日志仓储实例
func NewCrontabLogRepository(opts ...repository.Option) *CrontabLogRepository {
	return &CrontabLogRepository{
		Repository: repository.NewRepository[model.CrontabLog](opts...),
	}
}

// Save 入库执行日志
func (r *CrontabLogRepository) Save(ctx context.Context, record *model.CrontabLog) error {
	return gorm.G[model.CrontabLog](r.DB()).Create(ctx, record)
}

// DeleteBefore 删除指定时间之前的执行日志，返回删除行数
func (r *CrontabLogRepository) DeleteBefore(ctx context.Context, before time.Time) (int, error) {
	return gorm.G[model.CrontabLog](r.DB()).Where("created_at < ?", before).Delete(ctx)
}

// DeleteByCrontabID 删除指定任务的全部执行日志（任务删除时联动清理）
func (r *CrontabLogRepository) DeleteByCrontabID(ctx context.Context, crontabID uint) error {
	_, err := gorm.G[model.CrontabLog](r.DB()).Where("crontab_id = ?", crontabID).Delete(ctx)
	return err
}
