package routine

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoAdmin "github.com/ai-go-hub/ai-go-admin/internal/repository/admin"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// LoginLogService 登录日志服务
type LoginLogService struct {
	service.IService[model.LoginLog]
	repo *repoAdmin.LoginLogRepository
}

// NewLoginLogService 创建登录日志服务实例
func NewLoginLogService(repo *repoAdmin.LoginLogRepository) *LoginLogService {
	return &LoginLogService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}
