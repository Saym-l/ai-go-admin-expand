package redisx

import (
	"crypto/tls"
	"testing"
)

func TestAddrIPv6(t *testing.T) {
	if got := Addr("::1", 6379); got != "[::1]:6379" {
		t.Fatalf("Addr = %q, 期望 [::1]:6379", got)
	}
}

func TestTLSConfig(t *testing.T) {
	if got := TLSConfig("example.com", false); got != nil {
		t.Fatalf("未启用 TLS 应返回 nil, got %#v", got)
	}
	got := TLSConfig("example.com", true)
	if got == nil {
		t.Fatal("启用 TLS 应返回配置")
	}
	if got.MinVersion != tls.VersionTLS12 {
		t.Fatalf("MinVersion = %d, 期望 TLS1.2", got.MinVersion)
	}
	if got.ServerName != "example.com" {
		t.Fatalf("ServerName = %q, 期望 example.com", got.ServerName)
	}
}
