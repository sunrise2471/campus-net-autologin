package app

import "testing"

// 2026-12-10：L2 对照优先用 DoH 独立解析。校园 DNS（WiFi DHCP 主 DNS
// 10.129.17.10）可能对公共域名不给 A 记录；旧系统对照可能拿到同一批过滤
// 结果，双死 → 误报 restricted。DoH 能解析且物理栈可达 = dns_broken；
// DoH 解析出的 IP 也 TLS 死 = restricted；DoH 不可得 = 回退旧对照。

func TestL2DoHVerdictTable(t *testing.T) {
	for _, tc := range []struct {
		name               string
		dohTargeted, dohOK bool
		want               string
		handled            bool
	}{
		{"DoH 不可得→回退", false, false, "", false},
		{"DoH 活→dns_broken", true, true, "dns_broken", true},
		{"DoH 死→restricted", true, false, "restricted", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, handled := l2DoHVerdict(tc.dohTargeted, tc.dohOK)
			if got != tc.want || handled != tc.handled {
				t.Errorf("l2DoHVerdict(%v,%v)=(%q,%v)，应 (%q,%v)",
					tc.dohTargeted, tc.dohOK, got, handled, tc.want, tc.handled)
			}
		})
	}
}

func TestParseDoHFirstA(t *testing.T) {
	// 真实阿里 DoH 响应形态（CNAME 在前、A 在后）
	real := `{"Status":0,"TC":false,"RD":true,"RA":true,"AD":false,"CD":false,"Question":{"name":"www.baidu.com.","type":1},"Answer":[{"name":"www.baidu.com.","TTL":1136,"type":5,"data":"www.a.shifen.com."},{"name":"www.a.shifen.com.","TTL":33,"type":1,"data":"183.2.172.177"}]}`
	ip, err := parseDoHFirstA(real)
	if err != nil || ip == nil || ip.String() != "183.2.172.177" {
		t.Fatalf("应取第一条 A 记录 183.2.172.177，实际 %v/%v", ip, err)
	}

	for _, tc := range []struct {
		name string
		body string
	}{
		{"无 A 记录", `{"Status":0,"Answer":[{"type":28,"data":"240e:ff::1"}]}`},
		{"Status!=0", `{"Status":2,"Answer":[]}`},
		{"空响应", ``},
		{"畸形 JSON", `{oops`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if ip, err := parseDoHFirstA(tc.body); err == nil || ip != nil {
				t.Errorf("应报错且无 IP，实际 %v/%v", ip, err)
			}
		})
	}
}
