package model

import (
	"time"
)

// Crontab 定时任务模型
type Crontab struct {
	ID        uint       `gorm:"comment:ID;primarykey;autoIncrement" json:"id"`
	Name      string     `gorm:"comment:任务标识;type:varchar(64);uniqueIndex;not null;default:''" json:"name"`
	Title     string     `gorm:"comment:任务标题;type:varchar(64);not null;default:''" json:"title"`
	Handler   string     `gorm:"comment:任务处理器（代码注册键）;type:varchar(64);not null;default:''" json:"handler"`
	CronExpr  string     `gorm:"comment:cron 表达式（支持秒级可选）;type:varchar(64);not null;default:''" json:"cron_expr"`
	Params    *string    `gorm:"comment:任务参数（JSON）;type:text" json:"params"`
	Status    string     `gorm:"comment:状态:enable=启用,disable=禁用;type:varchar(64);not null;default:'enable'" json:"status"`
	Timeout   int        `gorm:"comment:执行超时时间（秒，0=继承全局默认）;not null;default:0" json:"timeout"`
	Source    string     `gorm:"comment:任务来源:code=代码定义,manual=后台创建;type:varchar(16);not null;default:'manual'" json:"source"`
	LastRunAt *time.Time `gorm:"comment:上次执行时间" json:"last_run_at"`
	Remark    *string    `gorm:"comment:备注;type:varchar(255)" json:"remark"`
	UpdatedAt *time.Time `gorm:"comment:更新时间" json:"updated_at"`
	CreatedAt *time.Time `gorm:"comment:创建时间" json:"created_at"`
}

// TableName 指定 Crontab 模型表名
func (Crontab) TableName() string {
	return "crontabs"
}

// CrontabLog 定时任务执行日志模型
type CrontabLog struct {
	ID          uint       `gorm:"comment:ID;primarykey;autoIncrement" json:"id"`
	CrontabID   uint       `gorm:"comment:任务ID;not null;default:0;index" json:"crontab_id"`
	CrontabName string     `gorm:"comment:任务标识（冗余，任务删除后仍可展示）;type:varchar(64);not null;default:''" json:"crontab_name"`
	Status      string     `gorm:"comment:执行状态:success=成功,fail=失败;type:varchar(32);not null;default:''" json:"status"`
	Message     *string    `gorm:"comment:执行输出或错误信息;type:text" json:"message"`
	Duration    int64      `gorm:"comment:执行耗时（毫秒）;not null;default:0" json:"duration"`
	StartedAt   *time.Time `gorm:"comment:开始执行时间" json:"started_at"`
	CreatedAt   *time.Time `gorm:"comment:创建时间" json:"created_at"`
}

// TableName 指定 CrontabLog 模型表名
func (CrontabLog) TableName() string {
	return "crontab_logs"
}
