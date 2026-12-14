package database

import (
	"fmt"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	aglog "github.com/ai-go-hub/ai-go-admin/internal/infra/log"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"gorm.io/plugin/dbresolver"
)

var db *gorm.DB

// 初始化数据库连接
func Init() error {
	cfg := config.Get().Database

	// GORM 日志接入结构化日志体系：SQL 日志经 slog 输出并自动携带 request_id，
	// 语句级日志在 debug 级别输出（log.level=debug 开启），慢 SQL/执行错误不受级别限制
	gormCfg := &gorm.Config{Logger: aglog.NewGormLogger(200 * time.Millisecond)}
	if cfg.Prefix != "" {
		gormCfg.NamingStrategy = schema.NamingStrategy{
			TablePrefix: cfg.Prefix,
		}
	}

	var err error
	db, err = gorm.Open(postgres.Open(buildDSN(cfg.Write)), gormCfg)
	if err != nil {
		return fmt.Errorf("connect write database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get sql.DB: %w", err)
	}

	// 连接池配置
	sqlDB.SetMaxOpenConns(cfg.Write.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Write.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.Write.ConnMaxLifetime) * time.Second)

	// 配置读写分离
	if cfg.Read.Enabled {
		resolver := dbresolver.Register(dbresolver.Config{
			Replicas: []gorm.Dialector{postgres.Open(buildDSN(cfg.Read.DatabaseSource))},
		})
		resolver.SetMaxOpenConns(cfg.Read.MaxOpenConns)
		resolver.SetMaxIdleConns(cfg.Read.MaxIdleConns)
		resolver.SetConnMaxLifetime(time.Duration(cfg.Read.ConnMaxLifetime) * time.Second)

		if err := db.Use(resolver); err != nil {
			return fmt.Errorf("configure read database: %w", err)
		}
	}

	return nil
}

// 返回全局数据库实例
func DB() *gorm.DB {
	return db
}

// Close 关闭底层数据库连接池
func Close() error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// 将 *gorm.DB 注入 gin.Context，绑定当前请求的 context
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("db", DB().WithContext(c.Request.Context()))
		c.Next()
	}
}

// 从 gin.Context 中获取带请求上下文的 *gorm.DB
func FromContext(c *gin.Context) *gorm.DB {
	return c.MustGet("db").(*gorm.DB)
}

// 根据配置构建 PostgreSQL DSN
func buildDSN(src config.DatabaseSource) string {
	// 密码为空时省略 password 键
	// 非空时按 libpq 规则转义并单引号包裹，兼容密码含空格、引号等特殊字符
	password := ""
	if src.Password != "" {
		escaped := strings.ReplaceAll(src.Password, "\\", "\\\\")
		escaped = strings.ReplaceAll(escaped, "'", "\\'")
		password = fmt.Sprintf(" password='%s'", escaped)
	}

	return fmt.Sprintf("host=%s user=%s%s dbname=%s port=%d sslmode=%s TimeZone=%s",
		src.Host, src.User, password, src.DBName, src.Port, src.SSLMode, config.Get().App.Timezone,
	)
}
