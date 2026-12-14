package util

import (
	"strings"

	"github.com/mileusna/useragent"
)

// ParseUserAgent 解析 User-Agent 为浏览器/操作系统/设备类型
// 浏览器与操作系统含版本号（最多保留两段）；设备类型:desktop=桌面,mobile=手机,tablet=平板,bot=爬虫,unknown=未知
func ParseUserAgent(ua string) (browser, os, device string) {
	device = "unknown"
	if ua == "" {
		return "", "", device
	}

	parsed := useragent.Parse(ua)
	browser = joinVersion(parsed.Name, parsed.Version)
	os = joinVersion(parsed.OS, parsed.OSVersion)
	switch {
	case parsed.Bot:
		device = "bot"
	case parsed.Mobile:
		device = "mobile"
	case parsed.Tablet:
		device = "tablet"
	case parsed.Desktop:
		device = "desktop"
	}
	return browser, os, device
}

// joinVersion 拼接名称与版本号，版本号最多保留两段，避免出现过长字符串
func joinVersion(name, version string) string {
	if version != "" {
		parts := strings.Split(version, ".")
		if len(parts) > 2 {
			parts = parts[:2]
		}
		version = strings.Join(parts, ".")
	}
	if name == "" {
		return version
	}
	if version == "" {
		return name
	}
	return name + " " + version
}
