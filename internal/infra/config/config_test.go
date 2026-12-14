package config

import (
	"math"
	"strings"
	"testing"
)

func TestMergeRedisFallbackIndependentHost(t *testing.T) {
	cfg := &Config{
		Redis: RedisConfig{
			Host:       "shared-redis",
			Port:       6380,
			Username:   "root",
			Password:   "secret",
			DB:         2,
			PoolSize:   10,
			TLSEnabled: true,
		},
		Cache: CacheConfig{
			Redis: RedisConfig{
				Host: "cache-redis", // 独立主机，期望不继承顶层凭据/DB/TLS
			},
		},
		Queue: QueueConfig{
			Redis: RedisConfig{}, // 未指定 host，期望继承顶层但不继承 pool_size
		},
		Token: TokenConfig{
			Redis: RedisConfig{}, // 未指定 host，期望完整继承顶层含 pool_size
		},
	}

	mergeRedisFallback(cfg)

	if cfg.Cache.Redis.Host != "cache-redis" || cfg.Cache.Redis.Port != 6379 {
		t.Fatalf("独立主机 cache.redis host/port = %s:%d, 期望 cache-redis:6379", cfg.Cache.Redis.Host, cfg.Cache.Redis.Port)
	}
	if cfg.Cache.Redis.Password != "" || cfg.Cache.Redis.Username != "" || cfg.Cache.Redis.DB != 0 || cfg.Cache.Redis.TLSEnabled {
		t.Fatalf("独立主机不应继承顶层凭据/DB/TLS: %+v", cfg.Cache.Redis)
	}

	if cfg.Queue.Redis.Host != "shared-redis" || cfg.Queue.Redis.Port != 6380 || cfg.Queue.Redis.Password != "secret" || !cfg.Queue.Redis.TLSEnabled {
		t.Fatalf("queue.redis 未正确继承顶层连接参数: %+v", cfg.Queue.Redis)
	}
	if cfg.Queue.Redis.PoolSize != 0 {
		t.Fatalf("queue.redis.pool_size = %d, 期望保留 0 让 asynq 自适应", cfg.Queue.Redis.PoolSize)
	}

	if cfg.Token.Redis.PoolSize != 10 || cfg.Token.Redis.DB != 2 {
		t.Fatalf("token.redis 未正确继承顶层参数: %+v", cfg.Token.Redis)
	}
}

func validTestConfig() *Config {
	return &Config{
		Cache: CacheConfig{Driver: "memory"},
		Token: TokenConfig{
			Driver: "database",
			Expire: TokenExpireConfig{Admin: 72, AdminRemember: 720},
		},
		Captcha: CaptchaConfig{Expire: 180},
		Throttle: ThrottleConfig{
			Enabled:       true,
			ExpirationTTL: 600,
		},
		Queue: QueueConfig{
			Redis:  RedisConfig{Host: "127.0.0.1", Port: 6379},
			Worker: QueueWorkerConfig{Enabled: false, Concurrency: 10, ShutdownTimeout: 10, Queues: map[string]int{"default": 1}},
			Retry:  3,
		},
		Cron: CronConfig{Timeout: 1800},
	}
}

func TestValidateLoadedConfigBoundaries(t *testing.T) {
	if err := validateLoadedConfig(validTestConfig()); err != nil {
		t.Fatalf("合法配置不应报错: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"captcha expire zero", func(c *Config) { c.Captcha.Expire = 0 }, "captcha.expire"},
		{"token admin expire zero", func(c *Config) { c.Token.Expire.Admin = 0 }, "token.expire.admin"},
		{"token remember expire zero", func(c *Config) { c.Token.Expire.AdminRemember = -1 }, "token.expire.admin_remember"},
		{"throttle ttl zero when enabled", func(c *Config) { c.Throttle.Enabled = true; c.Throttle.ExpirationTTL = 0 }, "throttle.expiration_ttl"},
		{"queue redis validated even worker disabled", func(c *Config) { c.Queue.Worker.Enabled = false; c.Queue.Redis.Host = "" }, "queue.redis.host"},
		{"cron timeout overflow", func(c *Config) { c.Cron.Timeout = math.MaxInt32 + 1 }, "cron.timeout"},
		{"shutdown timeout negative", func(c *Config) { c.Queue.Worker.ShutdownTimeout = -1 }, "shutdown_timeout"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validTestConfig()
			tc.mutate(cfg)
			err := validateLoadedConfig(cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validateLoadedConfig err = %v, 期望包含 %q", err, tc.want)
			}
		})
	}
}

func TestInitFailureDoesNotPoisonState(t *testing.T) {
	mu.Lock()
	origVip := vip
	origCfg := config
	vip = nil
	config = new(Config)
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		vip = origVip
		config = origCfg
		mu.Unlock()
	})

	t.Setenv("CONFIG_FILE", "/nonexistent/path/aigo_missing_config.yaml")
	if err := Init(); err == nil {
		t.Fatal("指向不存在的 CONFIG_FILE 时 Init 应返回错误")
	}
	if Initialized() {
		t.Fatal("Init 失败后 Initialized() 不应为 true")
	}

	t.Setenv("CONFIG_FILE", "")
	if err := Init(); err != nil {
		t.Fatalf("修正 CONFIG_FILE 后再次 Init 应成功: %v", err)
	}
	if !Initialized() {
		t.Fatal("Init 成功后 Initialized() 应为 true")
	}
}
