package dto

import "time"

// SessionItem 在线会话（登录设备）信息
type SessionItem struct {
	// ID 令牌哈希（SHA256），无法逆推原始令牌，可安全暴露并作为下线操作标识
	ID        string    `json:"id"`
	AdminID   uint      `json:"admin_id"`
	Username  string    `json:"username"` // 所属管理员用户名
	Nickname  string    `json:"nickname"` // 所属管理员昵称
	IP        string    `json:"ip"`
	UserAgent string    `json:"user_agent"`
	Browser   string    `json:"browser"` // 浏览器（含版本），如 "Chrome 120.0"
	OS        string    `json:"os"`      // 操作系统（含版本），如 "macOS 14.2"
	Device    string    `json:"device"`  // 设备类型:desktop=桌面,mobile=手机,tablet=平板,bot=爬虫,unknown=未知
	Current   bool      `json:"current"` // 是否为当前请求所在会话
	CreatedAt time.Time `json:"created_at"`
	ExpiredAt time.Time `json:"expired_at"`
}

// SessionDeleteRequest 下线指定会话请求参数
type SessionDeleteRequest struct {
	ID string `json:"id" form:"id" binding:"required,len=64,hexadecimal"`
}

// SessionDeleteUserRequest 下线指定管理员全部会话请求参数
type SessionDeleteUserRequest struct {
	AdminID uint `json:"admin_id" form:"admin_id" binding:"required,min=1"`
}
