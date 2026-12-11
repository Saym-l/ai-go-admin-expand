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

// DeleteBefore 分批删除指定时间之前的执行日志，返回删除行数；避免日志量大时单事务删除造成长事务压力
func (r *CrontabLogRepository) DeleteBefore(ctx context.Context, before time.Time) (int, error) {
	const batchSize = 1000
	total := 0
	for {
		rows, err := gorm.G[model.CrontabLog](r.DB()).
			Select("id").
			Where("created_at < ?", before).
			Order("id").
			Limit(batchSize).
			Find(ctx)
		if err != nil {
			return total, err
		}
		if len(rows) == 0 {
			return total, nil
		}

		ids := make([]uint, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		affected, err := gorm.G[model.CrontabLog](r.DB()).Where("id IN ?", ids).Delete(ctx)
		if err != nil {
			return total, err
		}
		total += affected
		if len(rows) < batchSize || affected == 0 {
			return total, nil
		}
	}
}

// DeleteByCrontabID 删除指定任务的全部执行日志（任务删除时联动清理）
func (r *CrontabLogRepository) DeleteByCrontabID(ctx context.Context, crontabID uint) error {
	_, err := gorm.G[model.CrontabLog](r.DB()).Where("crontab_id = ?", crontabID).Delete(ctx)
	return err
}
