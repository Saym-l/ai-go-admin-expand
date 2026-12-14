package crontab

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"

	"gorm.io/gorm"
	"gorm.io/plugin/dbresolver"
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

// DeleteBefore 分批删除指定时间之前的执行日志，返回删除行数；
// 单句主库 CTE 删除避免大事务压力，同时彻底规避读写分离延迟导致的循环提前终止
func (r *CrontabLogRepository) DeleteBefore(ctx context.Context, before time.Time) (int, error) {
	sch, err := r.Schema()
	if err != nil {
		return 0, err
	}

	const batchSize = 1000
	query := fmt.Sprintf(`WITH batch AS (
		SELECT id FROM "%s" WHERE created_at < ? LIMIT ?
	)
	DELETE FROM "%s" WHERE id IN (SELECT id FROM batch)`, sch.Table, sch.Table)

	total := 0
	for {
		tx := r.DB().WithContext(ctx).Clauses(dbresolver.Write).Exec(query, before, batchSize)
		if tx.Error != nil {
			return total, tx.Error
		}
		affected := int(tx.RowsAffected)
		total += affected
		if affected < batchSize {
			return total, nil
		}
	}
}

// DeleteByCrontabID 分批删除指定任务的全部执行日志（任务删除时联动清理）
func (r *CrontabLogRepository) DeleteByCrontabID(ctx context.Context, crontabID uint) error {
	return r.DeleteByCrontabIDs(ctx, []uint{crontabID})
}

// DeleteByCrontabIDs 分批删除多个任务的全部执行日志，避免单事务删除海量日志阻塞请求
func (r *CrontabLogRepository) DeleteByCrontabIDs(ctx context.Context, crontabIDs []uint) error {
	if len(crontabIDs) == 0 {
		return nil
	}
	sch, err := r.Schema()
	if err != nil {
		return err
	}

	const batchSize = 1000
	query := fmt.Sprintf(`WITH batch AS (
		SELECT id FROM "%s" WHERE crontab_id IN ? LIMIT ?
	)
	DELETE FROM "%s" WHERE id IN (SELECT id FROM batch)`, sch.Table, sch.Table)

	for {
		tx := r.DB().WithContext(ctx).Clauses(dbresolver.Write).Exec(query, crontabIDs, batchSize)
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected < batchSize {
			return nil
		}
	}
}
