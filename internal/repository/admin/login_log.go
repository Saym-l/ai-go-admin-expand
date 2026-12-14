package admin

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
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
