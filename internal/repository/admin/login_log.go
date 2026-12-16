package admin

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"

	"gorm.io/plugin/dbresolver"
)

// LoginLogRepository 登录日志仓储
type LoginLogRepository struct {
	*repository.Repository[model.LoginLog]
}

// NewLoginLogRepository 创建登录日志仓储实例
func NewLoginLogRepository(opts ...repository.Option) *LoginLogRepository {
	return &LoginLogRepository{
		Repository: repository.NewRepository[model.LoginLog](opts...),
	}
}

// DeleteBefore 分批删除指定时间之前的登录日志，返回删除行数；
// 单句主库 CTE 删除避免大事务压力，同时彻底规避读写分离延迟导致的循环提前终止
func (r *LoginLogRepository) DeleteBefore(ctx context.Context, before time.Time) (int, error) {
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
