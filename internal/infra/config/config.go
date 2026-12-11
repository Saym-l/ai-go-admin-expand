package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"

	assets "github.com/ai-go-hub/ai-go-admin"
	"github.com/spf13/viper"
)

// 应用配置
type App struct {
	Name     string
	Timezone string
}

// 服务配置
type Server struct {
	Port               int
	TrustedProxies     []string `mapstructure:"trusted_proxies"`
	AdminBaseRoutePath string   `mapstructure:"admin_base_route_path"`
}

// 单个数据库连接配置
type DatabaseSource struct {
	Host            string
	Port            int
	User            string
	Password        string
	DBName          string `mapstructure:"dbname"`
	SSLMode         string `mapstructure:"sslmode"`
	MaxOpenConns    int    `mapstructure:"max_open_conns"`
	MaxIdleConns    int    `mapstructure:"max_idle_conns"`
	ConnMaxLifetime int    `mapstructure:"conn_max_lifetime"`
}

// 读库配置，额外包含 enabled 字段控制是否启用读库
type ReadConfig struct {
	Enabled        bool
	DatabaseSource `mapstructure:",squash"`
}

// 令牌过期时间配置
type TokenExpireConfig struct {
	Admin         int `mapstructure:"admin"`
	AdminRemember int `mapstructure:"admin_remember"`
}

// 令牌配置
type TokenConfig struct {
	Driver string            `mapstructure:"driver"`
	Expire TokenExpireConfig `mapstructure:"expire"`
	Redis  RedisConfig       `mapstructure:"redis"`
}

// 图标元数据配置
type IconConfig struct {
	EnName string `mapstructure:"en_name"`
	CnName string `mapstructure:"cn_name"`
}

// 验证码开关配置，按接口控制是否启用人机验证
type CaptchaSwitches struct {
	AdminLogin bool `mapstructure:"admin_login"`
}

// 验证码配置
type CaptchaConfig struct {
	Switches        CaptchaSwitches `mapstructure:"switches"`
	Elements        []string        `mapstructure:"elements"`
	Length          int             `mapstructure:"length"`
	ConfusionLength int             `mapstructure:"confusion_length"`
	Expire          int             `mapstructure:"expire"`
	FontPath        string          `mapstructure:"font_path"`
	BackgroundDir   string          `mapstructure:"background_dir"`
	IconDir         string          `mapstructure:"icon_dir"`
	Icons           []IconConfig    `mapstructure:"icons"`
}

// 跨域配置
type CORSConfig struct {
	Origins []string
	Methods []string
	Headers []string
	MaxAge  int `mapstructure:"max_age"`
}

// CDN 配置
type CDNConfig struct {
	URL       string `mapstructure:"url"`
	URLParams string `mapstructure:"url_params"`
}

// 上传配置
type UploadConfig struct {
	Dir         string   `mapstructure:"dir"`
	URLPrefix   string   `mapstructure:"url_prefix"`
	MaxSize     int      `mapstructure:"max_size"`
	Filename    string   `mapstructure:"filename"`
	AllowSuffix []string `mapstructure:"allow_suffix"`
}

// 数据库配置
type DatabaseConfig struct {
	Type   string
	Prefix string
	Write  DatabaseSource
	Read   ReadConfig
}

// 内存缓存驱动配置
type MemoryCacheConfig struct {
	CleanupInterval int `mapstructure:"cleanup_interval"`
	MaxEntries      int `mapstructure:"max_entries"`
}

// Redis 连接配置（顶层 redis 段与 cache/queue/token 各自 redis 段共用；
// 各组件段的零值字段继承顶层 redis 段，非零字段视为显式覆盖）
type RedisConfig struct {
	Host       string
	Port       int
	Username   string
	Password   string
	DB         int
	PoolSize   int  `mapstructure:"pool_size"`
	TLSEnabled bool `mapstructure:"tls_enabled"`
}

// 缓存配置
type CacheConfig struct {
	Driver string            `mapstructure:"driver"`
	Prefix string            `mapstructure:"prefix"`
	Memory MemoryCacheConfig `mapstructure:"memory"`
	Redis  RedisConfig       `mapstructure:"redis"`
}

// 队列消费者配置
type QueueWorkerConfig struct {
	Enabled     bool           `mapstructure:"enabled"`
	Concurrency int            `mapstructure:"concurrency"`
	Queues      map[string]int `mapstructure:"queues"`
}

// 队列配置
type QueueConfig struct {
	Redis  RedisConfig       `mapstructure:"redis"`
	Worker QueueWorkerConfig `mapstructure:"worker"`
	Retry  int               `mapstructure:"retry"`
}

// 定时任务配置
type CronConfig struct {
	// 默认执行超时时间（秒），0 表示不限制；任务记录可配置 timeout 覆盖
	Timeout int `mapstructure:"timeout"`
}

// 接口节流配置
type ThrottleConfig struct {
	Enabled            bool                `mapstructure:"enabled"`
	Max                float64             `mapstructure:"max"`
	Burst              int                 `mapstructure:"burst"`
	ExpirationTTL      int                 `mapstructure:"expiration_ttl"`
	IgnoreURL          bool                `mapstructure:"ignore_url"`
	Methods            []string            `mapstructure:"methods"`
	Headers            map[string][]string `mapstructure:"headers"`
	StatusCode         int                 `mapstructure:"status_code"`
	Message            string              `mapstructure:"message"`
	MessageContentType string              `mapstructure:"message_content_type"`
}

// 聚合配置
type Config struct {
	App      App
	Server   Server
	Token    TokenConfig
	CORS     CORSConfig
	Captcha  CaptchaConfig
	Database DatabaseConfig
	Upload   UploadConfig
	CDN      CDNConfig
	Throttle ThrottleConfig
	Redis    RedisConfig
	Cache    CacheConfig
	Queue    QueueConfig
	Cron     CronConfig
}

var (
	vip    *viper.Viper
	config = new(Config)
	mu     sync.RWMutex
)

// 初始化配置系统
func Init() error {
	if vip == nil {
		vip = viper.New()
		vip.SetConfigType("yaml")

		// 从嵌入资源读取 config 目录下所有 yaml 文件
		names, err := fs.Glob(assets.FS, "config/*.yaml")
		if err != nil {
			return fmt.Errorf("get embedded config files: %w", err)
		}
		for _, name := range names {
			data, err := fs.ReadFile(assets.FS, name)
			if err != nil {
				return fmt.Errorf("read embedded config file %s: %w", name, err)
			}
			if err := vip.MergeConfig(bytes.NewReader(data)); err != nil {
				return fmt.Errorf("merge embedded config file %s: %w", name, err)
			}
		}

		// 加载外置环境配置文件（读取外置文件覆盖，并非嵌入了二进制的文件）：
		// 默认根目录 .env.yaml（不存在不报错）；CONFIG_FILE 环境变量指定时替代之（显式指定必须存在）
		// docker 部署经 CONFIG_FILE 加载 deploy/config.docker.yaml，与本地 .env.yaml 互不干扰
		configFile := ".env.yaml"
		explicit := false
		if cf := os.Getenv("CONFIG_FILE"); cf != "" {
			configFile = cf
			explicit = true
		}
		if f, err := os.Open(configFile); err == nil {
			defer f.Close()
			if err := vip.MergeConfig(f); err != nil {
				return fmt.Errorf("merge config file %s: %w", configFile, err)
			}
		} else if explicit {
			return fmt.Errorf("open config file %s: %w", configFile, err)
		}

		// 支持环境变量覆盖
		vip.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
		vip.AutomaticEnv()

		// 解析到结构体
		if err := vip.Unmarshal(config); err != nil {
			return fmt.Errorf("unmarshal config: %w", err)
		}

		mergeRedisFallback()

		if err := validateLoadedConfig(); err != nil {
			return fmt.Errorf("validate config: %w", err)
		}
	}
	return nil
}

// mergeRedisFallback 各组件（cache/queue/token）redis 段的零值字段继承顶层 redis 段
//
// 零值即视为未配置：故无法显式覆盖为「空密码/db 0」等零值本身，
// 如需完全独立的连接（如另一实例），字段自然非零不受影响。
func mergeRedisFallback() {
	base := config.Redis
	merge := func(target *RedisConfig) {
		if target.Host == "" {
			target.Host = base.Host
		}
		if target.Port == 0 {
			target.Port = base.Port
		}
		if target.Username == "" {
			target.Username = base.Username
		}
		if target.Password == "" {
			target.Password = base.Password
		}
		if target.DB == 0 {
			target.DB = base.DB
		}
		if target.PoolSize == 0 {
			target.PoolSize = base.PoolSize
		}
		if !target.TLSEnabled {
			target.TLSEnabled = base.TLSEnabled
		}
	}
	merge(&config.Cache.Redis)
	merge(&config.Queue.Redis)
	merge(&config.Token.Redis)
}

// validateLoadedConfig 校验已合并的配置，避免拼写错误或明显非法值在运行期静默降级
func validateLoadedConfig() error {
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}

	if config.Cache.Driver != "memory" && config.Cache.Driver != "redis" {
		add(fmt.Errorf("cache.driver 仅支持 memory|redis，当前为 %q", config.Cache.Driver))
	}
	if config.Cache.Memory.CleanupInterval < 0 {
		add(fmt.Errorf("cache.memory.cleanup_interval 不能为负数"))
	}
	if config.Cache.Memory.MaxEntries < 0 {
		add(fmt.Errorf("cache.memory.max_entries 不能为负数"))
	}
	if config.Cache.Driver == "redis" {
		add(validateRedisConfig("cache.redis", config.Cache.Redis))
	}

	if config.Token.Driver != "redis" && config.Token.Driver != "database" {
		add(fmt.Errorf("token.driver 仅支持 redis|database，当前为 %q", config.Token.Driver))
	}
	if config.Token.Driver == "redis" {
		add(validateRedisConfig("token.redis", config.Token.Redis))
	}

	if config.Queue.Retry < 0 {
		add(fmt.Errorf("queue.retry 不能为负数"))
	}
	if config.Queue.Worker.Concurrency < 0 {
		add(fmt.Errorf("queue.worker.concurrency 不能为负数"))
	}
	for name, weight := range config.Queue.Worker.Queues {
		if strings.TrimSpace(name) == "" {
			add(fmt.Errorf("queue.worker.queues 存在空队列名"))
		}
		if weight <= 0 {
			add(fmt.Errorf("queue.worker.queues[%q] 权重必须大于 0", name))
		}
	}
	if config.Queue.Worker.Enabled {
		add(validateRedisConfig("queue.redis", config.Queue.Redis))
	}

	if config.Cron.Timeout < 0 {
		add(fmt.Errorf("cron.timeout 不能为负数"))
	}

	return errors.Join(errs...)
}

// validateRedisConfig 校验 Redis 连接配置
func validateRedisConfig(name string, cfg RedisConfig) error {
	if strings.TrimSpace(cfg.Host) == "" {
		return fmt.Errorf("%s.host 不能为空", name)
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return fmt.Errorf("%s.port 必须在 1-65535 之间", name)
	}
	if cfg.DB < 0 {
		return fmt.Errorf("%s.db 不能为负数", name)
	}
	if cfg.PoolSize < 0 {
		return fmt.Errorf("%s.pool_size 不能为负数", name)
	}
	return nil
}

// GetSection 将指定的顶级配置键解码为泛型结构体
//
// 配置已由 Init 从配置文件、.env.yaml 与环境变量合并，这里直接读取已加载的数据。
// section 对应的键必须在配置文件中存在，否则 panic。
func GetSection[T any](key string) *T {
	v := Viper()
	if v == nil {
		panic("config: 配置尚未初始化")
	}

	sub := v.Sub(key)
	if sub == nil {
		panic(fmt.Sprintf("config: 配置段 %q 不存在", key))
	}

	target := new(T)
	if err := sub.Unmarshal(target); err != nil {
		panic(fmt.Sprintf("config: 解析配置段 %q 失败: %v", key, err))
	}
	return target
}

// 返回全局配置副本
func Get() Config {
	mu.RLock()
	defer mu.RUnlock()
	return *config
}

// 获取 Viper 全局单例
func Viper() *viper.Viper {
	return vip
}

// 是否已经初始化
func Initialized() bool {
	return vip != nil
}
