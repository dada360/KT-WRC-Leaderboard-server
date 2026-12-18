package app

import (
	"fmt"
	"net"
	"strings"
)

// adminAccessList 是管理面板额外放行的来源（ADMIN_ALLOW）。
// 语义与 WRC9 的 -admin-allow 一致：留空 = 仅本机；支持逗号分隔的 IP 或 CIDR；
// 裸 IP 按 /32（IPv4）或 /128（IPv6）处理；本机回环始终放行。
type adminAccessList struct {
	nets []*net.IPNet
	raw  []string
}

func parseAdminAccess(spec string) (adminAccessList, error) {
	var list adminAccessList
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			ip := net.ParseIP(part)
			if ip == nil {
				return adminAccessList{}, fmt.Errorf("无法解析 IP: %q", part)
			}
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			part = fmt.Sprintf("%s/%d", ip.String(), bits)
		}
		_, network, err := net.ParseCIDR(part)
		if err != nil {
			return adminAccessList{}, fmt.Errorf("无法解析网段: %q", part)
		}
		list.nets = append(list.nets, network)
		list.raw = append(list.raw, network.String())
	}
	return list, nil
}

func (l adminAccessList) empty() bool {
	return len(l.nets) == 0
}

func (l adminAccessList) allowed(ip net.IP) bool {
	if ip == nil {
		return false
	}
	// 回环地址永远放行：本机始终能进面板。
	if ip.IsLoopback() {
		return true
	}
	for _, network := range l.nets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func (l adminAccessList) describe() string {
	if l.empty() {
		return "仅本机（127.0.0.1/::1）"
	}
	return "仅本机 + " + strings.Join(l.raw, ", ")
}
