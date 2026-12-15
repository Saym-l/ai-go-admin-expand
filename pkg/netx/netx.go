// Package netx 提供出站网络访问的安全校验工具
package netx

import (
	"errors"
	"net"
	"net/netip"
	"strings"
	"syscall"
)

// ErrForbiddenAddress 目标 IP 属于禁止访问的内网/保留地址段
var ErrForbiddenAddress = errors.New("目标地址不允许访问")

// ForbiddenIP 判断 IP 是否为应禁止的出站目标
// 默认禁止回环、链路本地、未指定、组播与 RFC1918 私网；allowPrivate=true 时放行回环和 RFC1918 私网（链路本地/云元数据仍禁止）
func ForbiddenIP(ip netip.Addr, allowPrivate bool) bool {
	if !ip.IsValid() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if (ip.IsLoopback() || ip.IsPrivate()) && !allowPrivate {
		return true
	}
	return false
}

// CheckAddress 校验 host:port 形式的目标地址；无法解析为安全 IP 时拒绝（fail-closed）
func CheckAddress(address string, allowPrivate bool) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	host = strings.Trim(host, "[]")
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return ErrForbiddenAddress
	}
	if ForbiddenIP(ip, allowPrivate) {
		return ErrForbiddenAddress
	}
	return nil
}

// Control 返回 net.Dialer.Control 用的校验函数，在实际连接前校验解析后的目标 IP，降低 DNS Rebinding 风险
func Control(allowPrivate bool) func(network, address string, c syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		return CheckAddress(address, allowPrivate)
	}
}
