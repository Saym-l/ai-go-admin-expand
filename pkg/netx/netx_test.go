package netx

import (
	"errors"
	"net/netip"
	"testing"
)

func TestForbiddenIP(t *testing.T) {
	tests := []struct {
		ip           string
		allowPrivate bool
		want         bool
	}{
		{"127.0.0.1", false, true},
		{"127.0.0.1", true, false},
		{"10.0.0.8", false, true},
		{"10.0.0.8", true, false},
		{"192.168.1.1", false, true},
		{"192.168.1.1", true, false},
		{"169.254.169.254", true, true},
		{"::1", false, true},
		{"::1", true, false},
		{"0.0.0.0", true, true},
		{"8.8.8.8", false, false},
		{"8.8.8.8", true, false},
	}
	for _, tt := range tests {
		ip := netip.MustParseAddr(tt.ip)
		if got := ForbiddenIP(ip, tt.allowPrivate); got != tt.want {
			t.Errorf("ForbiddenIP(%s, %v) = %v, want %v", tt.ip, tt.allowPrivate, got, tt.want)
		}
	}
}

func TestCheckAddress(t *testing.T) {
	if err := CheckAddress("8.8.8.8:443", false); err != nil {
		t.Fatalf("公网地址应放行: %v", err)
	}
	if err := CheckAddress("127.0.0.1:25", false); !errors.Is(err, ErrForbiddenAddress) {
		t.Fatalf("回环地址默认应拒绝: %v", err)
	}
	if err := CheckAddress("127.0.0.1:25", true); err != nil {
		t.Fatalf("显式允许私网后回环地址应放行: %v", err)
	}
	if err := CheckAddress("[::1]:25", false); !errors.Is(err, ErrForbiddenAddress) {
		t.Fatalf("IPv6 回环地址默认应拒绝: %v", err)
	}
	if err := CheckAddress("example.com:443", false); !errors.Is(err, ErrForbiddenAddress) {
		t.Fatalf("非 IP 地址应 fail-closed: %v", err)
	}
}
