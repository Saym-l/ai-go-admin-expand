// Package redisx 提供 Redis 连接的公共构造工具
package redisx

import (
	"crypto/tls"
	"net"
	"strconv"
)

// Addr 拼接 Redis 地址，正确处理 IPv6 主机名
func Addr(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// TLSConfig 按开关构建 Redis TLS 配置；启用时使用系统 CA 校验服务端证书
func TLSConfig(host string, enabled bool) *tls.Config {
	if !enabled {
		return nil
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: host,
	}
}
