package routine

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoCrontab "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/crontab"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// CrontabLogService 定时任务执行日志服务
type CrontabLogService struct {
	service.IService[model.CrontabLog]
}

// NewCrontabLogService 创建定时任务执行日志服务实例
func NewCrontabLogService(repo *repoCrontab.CrontabLogRepository) *CrontabLogService {
	return &CrontabLogService{
		IService: service.NewService(repo),
	}
}
