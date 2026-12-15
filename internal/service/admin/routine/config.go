package routine

import (
	"context"
	"errors"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/pkg/xss"

	"gorm.io/gorm"
)

// ConfigService 系统配置服务
type ConfigService struct {
	service.IService[model.Config]
	repo *repoCommon.ConfigRepository
}

// NewConfigService 创建系统配置服务实例
func NewConfigService(repo *repoCommon.ConfigRepository) *ConfigService {
	return &ConfigService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}

// Delete 覆写通用删除方法：禁止删除 allow_del=0 的系统核心配置
func (s *ConfigService) Delete(ctx context.Context, opts service.Options) error {
	for _, pk := range opts.PrimaryKeyValues {
		row, err := s.repo.Get(ctx, repository.Options{PrimaryKeyValue: pk})
		if err != nil {
			return err
		}
		if row.AllowDel != 1 {
			return errors.New("系统核心配置不允许删除")
		}
	}
	return s.IService.Delete(ctx, opts)
}

// BatchSave 批量保存配置值: 根据 group 和 name 定位行，更新 value
func (s *ConfigService) BatchSave(ctx context.Context, group string, data map[string]string) error {
	// 预加载该分组配置的 name -> type 映射，对 editor 类型值做反 XSS 清洗
	list, err := gorm.G[model.Config](s.repo.DB()).
		Where(`"group" = ?`, group).
		Find(ctx)
	if err != nil {
		return err
	}
	types := make(map[string]string, len(list))
	for _, cfg := range list {
		types[cfg.Name] = cfg.Type
	}

	sch, schemaErr := s.repo.Schema()
	if schemaErr != nil {
		return schemaErr
	}
	return s.repo.DB().Transaction(func(tx *gorm.DB) error {
		for name, value := range data {
			if types[name] == "editor" {
				value = xss.HTMLPolicySanitize(value)
			}
			_, err := gorm.G[map[string]any](tx).
				Table(sch.Table).
				Where(`name = ? AND "group" = ?`, name, group).
				Updates(ctx, map[string]any{"value": value})
			if err != nil {
				return err
			}
		}
		return nil
	})
}
