package upload

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/upload/driver"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/pkg/filesystem"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"
)

// Driver 上传存储驱动接口
type Driver interface {
	// Save 保存文件，storedFilename 为 / 分隔的相对路径
	Save(reader io.Reader, storedFilename string) error
	// Delete 删除文件
	Delete(storedFilename string) error
	// Url 返回文件的访问地址
	Url(storedFilename string) string
	// Exists 判断文件是否存在
	Exists(storedFilename string) bool
	// FullPath 返回文件在磁盘上的完整存储路径
	FullPath(storedFilename string) (string, error)
}

// Result 上传结果
type Result struct {
	Url     string `json:"url"`      // 资源访问地址
	Size    int64  `json:"size"`     // 文件大小（字节）
	Suffix  string `json:"suffix"`   // 文件后缀
	IsImage bool   `json:"is_image"` // 是否为图片
}

// Service 上传服务
type Service struct {
	repo *repoCommon.AttachmentRepository
}

// NewService 创建上传服务
func NewService(repo *repoCommon.AttachmentRepository) *Service {
	return &Service{repo: repo}
}

// Upload 上传文件，校验大小与后缀白名单，按「topic + sha1」去重（命中则引用计数 +1 并复用已存文件），入库附件记录
// driverName 指定上传驱动名称（如 local），topic 为业务分类（如 avatar、article），userID/userType 标识上传者。
// 去重范围限于同一 topic：不同 topic 的相同文件各自入库、各自落盘（与上传路径模板中的 {topic} 一致）。
func (s *Service) Upload(ctx context.Context, header *multipart.FileHeader, driverName string, topic string, userID uint, userType string) (*Result, error) {
	cfg := config.Get().Upload

	// 校验文件大小
	if cfg.MaxSize > 0 && header.Size > int64(cfg.MaxSize) {
		return nil, fmt.Errorf("文件大小 %s 超过最大上传限制 %s", filesystem.FormatBytes(header.Size), filesystem.FormatBytes(int64(cfg.MaxSize)))
	}

	// 校验后缀白名单
	ext := filesystem.Extension(header.Filename)
	if !s.AllowSuffix(ext, cfg.AllowSuffix) {
		return nil, fmt.Errorf("不允许的文件后缀: %s", ext)
	}

	// 读取文件内容（计算 SHA1 需要完整内容）；即使 header.Size 被伪造也限制最大读取字节
	src, err := header.Open()
	if err != nil {
		return nil, fmt.Errorf("打开上传文件: %w", err)
	}
	defer src.Close()
	readLimit := int64(cfg.MaxSize)
	if readLimit <= 0 {
		readLimit = 100 << 20
	}
	data, err := io.ReadAll(io.LimitReader(src, readLimit+1))
	if err != nil {
		return nil, fmt.Errorf("读取上传文件: %w", err)
	}
	if cfg.MaxSize > 0 && int64(len(data)) > int64(cfg.MaxSize) {
		return nil, fmt.Errorf("文件大小超过最大上传限制 %s", filesystem.FormatBytes(int64(cfg.MaxSize)))
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("不允许上传空文件")
	}

	// 图片后缀至少校验真实内容魔数，避免把 HTML/脚本伪装成图片上传
	if filesystem.IsImageExtension(ext) {
		detected := http.DetectContentType(data[:min(len(data), 512)])
		if ext == "svg" {
			trimmed := strings.TrimSpace(string(data[:min(len(data), 512)]))
			if !strings.HasPrefix(detected, "image/") && !strings.Contains(strings.ToLower(trimmed), "<svg") {
				return nil, fmt.Errorf("文件内容与图片后缀不匹配")
			}
		} else if !strings.HasPrefix(detected, "image/") {
			return nil, fmt.Errorf("文件内容与图片后缀不匹配")
		}
	}

	// 按「topic + sha1」查询是否已存在（同 topic 内秒传去重）
	now := time.Now()
	sha1Hex := sha1HexOf(data)
	att, err := s.repo.FindByTopicSha1(ctx, topic, sha1Hex)
	if err != nil {
		return nil, fmt.Errorf("查询附件: %w", err)
	}
	if att != nil {
		// 已存在: 引用计数 +1，更新最后上传时间与上传者，复用已存文件
		if err := s.repo.IncrementQuote(ctx, att.ID, now, userID, userType); err != nil {
			return nil, fmt.Errorf("更新附件引用: %w", err)
		}
		return s.buildResult(att.URL, att.Size, ext), nil
	}

	// 新文件: 实例化驱动并保存
	d, err := NewDriver(driverName)
	if err != nil {
		return nil, err
	}
	storedFilename := s.FormatFilename(cfg.Filename, header.Filename, topic, data)
	if err := d.Save(bytes.NewReader(data), storedFilename); err != nil {
		return nil, err
	}

	// 入库
	att = &model.Attachment{
		Topic:        topic,
		UserID:       userID,
		UserType:     userType,
		URL:          d.Url(storedFilename),
		Name:         header.Filename,
		Size:         int64(len(data)),
		Mimetype:     util.TruncateStr(header.Header.Get("Content-Type"), 64),
		Quote:        1,
		Driver:       driverName,
		Sha1:         sha1Hex,
		CreatedAt:    &now,
		LastUploadAt: &now,
	}
	if err := s.repo.Save(ctx, att); err != nil {
		_ = d.Delete(storedFilename)
		// 并发上传同一文件：另一请求可能已插入同一 (topic, sha1) 记录，回查后按秒传处理，避免撞唯一索引报错
		existing, findErr := s.repo.FindByTopicSha1(ctx, topic, sha1Hex)
		if findErr == nil && existing != nil {
			if incErr := s.repo.IncrementQuote(ctx, existing.ID, now, userID, userType); incErr != nil {
				return nil, fmt.Errorf("更新附件引用: %w", incErr)
			}
			return s.buildResult(existing.URL, existing.Size, ext), nil
		}
		return nil, fmt.Errorf("入库附件: %w", err)
	}

	return s.buildResult(att.URL, int64(len(data)), ext), nil
}

// buildResult 构造上传结果
func (s *Service) buildResult(url string, size int64, ext string) *Result {
	return &Result{
		Url:     url,
		Size:    size,
		Suffix:  "." + ext,
		IsImage: filesystem.IsImageExtension(ext),
	}
}

// sha1HexOf 返回数据的 SHA1 十六进制字符串
func sha1HexOf(data []byte) string {
	sum := sha1.Sum(data)
	return hex.EncodeToString(sum[:])
}

// AllowSuffix 判断扩展名是否在白名单内，白名单为空时禁止任何类型上传
func (s *Service) AllowSuffix(ext string, allow []string) bool {
	if len(allow) == 0 {
		return false
	}
	for _, a := range allow {
		if strings.ToLower(a) == ext {
			return true
		}
	}
	return false
}

// FormatFilename 按配置模板生成存储文件名
func (s *Service) FormatFilename(tpl, filename, topic string, data []byte) string {
	now := time.Now()
	repl := map[string]string{
		// 业务的主题或分类
		"{topic}": sanitize(topic),
		"{year}":  fmt.Sprintf("%04d", now.Year()),
		"{mon}":   fmt.Sprintf("%02d", int(now.Month())),
		"{day}":   fmt.Sprintf("%02d", now.Day()),
		// 文件名称最多保留前 15 个字符（按 rune 截断，兼容中文）
		"{fileName}": util.TruncateStr(sanitize(filesystem.TrimExt(filename)), 15),
		"{fileSha1}": sha1HexOf(data),
		"{.suffix}":  "." + filesystem.Extension(filename),
	}
	out := tpl
	for k, v := range repl {
		out = strings.ReplaceAll(out, k, v)
	}
	return path.Clean(out)
}

// unsafeRe 匹配文件名中不利于路径安全与 URL 传输的字符
var unsafeRe = regexp.MustCompile(`[/\\:@#?&=()\s]|\.\.`)

// sanitize 清理文件名片段，避免路径穿越并保证 URL 安全
func sanitize(s string) string {
	return unsafeRe.ReplaceAllString(s, "_")
}

// ==================== 全局单例 ====================

var (
	instance *Service
	once     sync.Once
)

// Manager 返回全局上传服务实例
func Manager() *Service {
	once.Do(func() {
		instance = NewService(repoCommon.NewAttachmentRepository())
	})
	return instance
}

// NewDriver 根据驱动名称创建上传驱动
func NewDriver(name string) (Driver, error) {
	switch name {
	case "local":
		cfg := config.Get().Upload
		return driver.NewLocal(cfg.Dir, cfg.URLPrefix), nil
	default:
		return nil, fmt.Errorf("不支持的上传驱动: %s", name)
	}
}
