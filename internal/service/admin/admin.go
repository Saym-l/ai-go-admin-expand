package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/captcha"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoAdmin "github.com/ai-go-hub/ai-go-admin/internal/repository/admin"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/pkg/tree"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"golang.org/x/crypto/bcrypt"
)

// AdminService 管理员服务，嵌入通用服务接口并扩展自定义方法
type AdminService struct {
	service.IService[model.Admin]
	repo       *repoAdmin.AdminRepository
	configRepo *repoCommon.ConfigRepository
}

// NewAdminService 创建管理员服务实例
func NewAdminService(repo *repoAdmin.AdminRepository, configRepo *repoCommon.ConfigRepository) *AdminService {
	return &AdminService{
		IService:   service.NewService(repo),
		repo:       repo,
		configRepo: configRepo,
	}
}

// errWrongCredentials 统一的登录失败文案: 用户名不存在、密码错误均返回同一错误，避免用户名枚举
var errWrongCredentials = errors.New("用户名或密码错误")

// 管理员登录安全参数
const (
	// maxLoginFailures 连续登录失败次数阈值，达到后锁定账号
	maxLoginFailures = 10
	// loginLockDuration 连续登录失败的累计窗口，同时也是账号锁定时长
	loginLockDuration = 24 * time.Hour
)

// Login 管理员登录
// writeLoginLog 写入登录日志，尽最大努力记录，失败不影响登录主流程
func (s *AdminService) writeLoginLog(ctx context.Context, username string, adminID uint, clientIP string, userAgent string, status string, message string) {
	browser, os, device := util.ParseUserAgent(userAgent)
	entry := &model.LoginLog{
		Username:  username,
		AdminID:   adminID,
		IP:        clientIP,
		UserAgent: util.TruncateStr(userAgent, 255),
		Browser:   browser,
		OS:        os,
		Device:    device,
		Status:    status,
		Message:   message,
	}
	_ = repoAdmin.NewLoginLogRepository().Create(ctx, entry, repository.Options{})
}

func (s *AdminService) Login(ctx context.Context, req *dto.LoginRequest, clientIP string, userAgent string) (*dto.LoginResponse, error) {
	if config.Get().Captcha.Switches.AdminLogin {
		if ok, err := captcha.Check(ctx, req.Captcha, true); !ok {
			return nil, fmt.Errorf("验证码错误：%w", err)
		}
	}

	// 根据用户名查询管理员
	admin, err := s.repo.FindByUsername(ctx, req.Username)
	if err != nil {
		// 用户名不存在时也执行一次等价开销的 bcrypt 运算，抹平与真实密码比对的响应时间差异。
		// cost 与创建密码时一致；bcrypt 仅处理前 72 字节，超长部分截断，
		// 否则 GenerateFromPassword 对超长密码会直接报错跳过运算，时间差异重现
		password := []byte(req.Password)
		if len(password) > 72 {
			password = password[:72]
		}
		_, _ = bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
		s.writeLoginLog(ctx, req.Username, 0, clientIP, userAgent, "fail", errWrongCredentials.Error())
		return nil, errWrongCredentials
	}

	// 失败窗口过期判断：距上次登录尝试超过锁定时长则清零失败计数重新累计
	if admin.LoginFailure > 0 && admin.LastLoginAt != nil && time.Since(*admin.LastLoginAt) > loginLockDuration {
		_ = s.repo.ResetLoginFailure(ctx, admin.ID)
		admin.LoginFailure = 0
	}

	// 锁定中直接拒绝：不校验密码、不写库，时间锚点保持冻结，锁定时长固定为 loginLockDuration；
	// 窗口过期后上方已清零计数，自然放行。
	if admin.LoginFailure >= maxLoginFailures {
		s.writeLoginLog(ctx, req.Username, admin.ID, clientIP, userAgent, "fail", "账号已锁定")
		return nil, errors.New("请求频繁，请改天再试")
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.Password)); err != nil {
		// 记录失败次数并刷新时间锚点，达到阈值后锚点冻结，账号进入锁定
		_ = s.repo.RecordLoginFailure(ctx, admin.ID, clientIP, maxLoginFailures)
		s.writeLoginLog(ctx, req.Username, admin.ID, clientIP, userAgent, "fail", errWrongCredentials.Error())
		return nil, errWrongCredentials
	}

	// 检查账号状态
	if admin.Status == "disable" {
		s.writeLoginLog(ctx, req.Username, admin.ID, clientIP, userAgent, "fail", "账号已被禁用")
		return nil, errors.New("账号已被禁用")
	}

	// 更新登录信息
	_ = s.repo.UpdateLoginInfo(ctx, admin.ID, clientIP)

	// 使用 crypto/rand 生成 256 bit 高熵令牌
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, errors.New("生成令牌失败")
	}
	tokenStr := hex.EncodeToString(tokenBytes)

	// 计算过期时间
	expireCfg := config.Get().Token.Expire
	expiredAt := time.Now().Add(time.Duration(expireCfg.Admin) * time.Hour)
	if req.Remember {
		expiredAt = time.Now().Add(time.Duration(expireCfg.AdminRemember) * time.Hour)
	}

	// 创建令牌（记录登录会话元数据，服务于在线会话管理）
	tk := &model.Token{
		Token:     tokenStr,
		Type:      token.TypeAdminLogin,
		UserID:    admin.ID,
		IP:        clientIP,
		UserAgent: util.TruncateStr(userAgent, 255),
		CreatedAt: time.Now(),
		ExpiredAt: expiredAt,
	}
	if err := token.Manager().Create(ctx, tk); err != nil {
		return nil, errors.New("保存令牌失败")
	}
	s.writeLoginLog(ctx, req.Username, admin.ID, clientIP, userAgent, "success", "登录成功")

	adminDTO, err := dto.NewAdmin(admin)
	if err != nil {
		return nil, errors.New("数据转 DTO 失败")
	}
	return &dto.LoginResponse{Admin: adminDTO, Token: tokenStr}, nil
}

// Logout 注销当前管理员令牌
func (s *AdminService) Logout(ctx context.Context, tokenStr string) error {
	return token.Manager().Delete(ctx, tokenStr)
}

// Init 后台初始化数据聚合
func (s *AdminService) Init(ctx context.Context, adminSession *dto.AdminSession) (*dto.InitResponse, error) {
	// 1. 站点配置
	configSiteNames := []string{"name", "record_number", "ps_record_number", "version"}
	siteConfig, err := s.configRepo.GetConfigs(ctx, configSiteNames)
	if err != nil {
		return nil, err
	}
	siteConfig["timezone"] = config.Get().App.Timezone
	siteConfig["cdn_url"] = config.Get().CDN.URL
	siteConfig["cdn_url_params"] = config.Get().CDN.URLParams

	// 2. 当前管理员拥有的权限规则（菜单）列表
	perm := permission.New()
	rules, err := perm.GetRules(ctx, adminSession.ID, new(permission.RuleStatusEnabled))
	if err != nil {
		return nil, err
	}

	// 将菜单规则列表转为树状结构
	ruleData := make([]map[string]any, len(rules))
	for i := range rules {
		ruleData[i] = rules[i].ToMap()
	}
	ruleTree := tree.Build(ruleData, "id", "pid", "children")

	// 3. 是否为超级管理员
	super, err := perm.IsSuperAdmin(ctx, adminSession.ID)
	if err != nil {
		return nil, err
	}

	// 4. 将 AdminSession 内的 *model.Admin 转换为 DTO，转换期间会格式化时间
	adminDTO, err := dto.NewAdmin(adminSession.Admin)
	if err != nil {
		return nil, errors.New("数据转 DTO 失败")
	}

	return &dto.InitResponse{
		Admin:      adminDTO,
		Super:      super,
		SiteConfig: siteConfig,
		Rules:      ruleTree,
	}, nil
}
