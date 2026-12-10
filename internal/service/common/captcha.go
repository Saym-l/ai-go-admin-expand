package common

import (
	"github.com/ai-go-hub/ai-go-admin/internal/infra/captcha"
)

// CaptchaService 验证码服务
type CaptchaService struct {
}

// NewCaptchaService 创建验证码服务实例
func NewCaptchaService() *CaptchaService {
	return &CaptchaService{}
}

// Create 创建点选验证码
func (s *CaptchaService) Create() (*captcha.Result, error) {
	return captcha.Create()
}

// Verify 校验点选验证码
func (s *CaptchaService) Verify(req captcha.Request) (bool, error) {
	return captcha.Check(req, false)
}
