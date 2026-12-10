package app

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"

	"cnal/internal/netstack"
)

// L2 出口策略观察（Python probe_l2_restricted 同源）：校园 DNS 绑源解析
// 大众站（CDN 多线，必须实时解析），钉 IP 走物理栈 TLS 握手——被 RST =
// 出口 DPI 受限窗口（认证会话正常，只观察不"修复"）。
//
// 2026-12-10 修正：原来的对照是「系统 DNS」，但系统 DNS 在校园网上同样可能
// 是校园 DNS 的过滤结果（WiFi DHCP 主 DNS 10.129.17.10 对 douyin/github
// 直接无 A 记录），两路一起死 → 恒判 restricted，把 DNS 问题误报成出口限制。
// 现在优先用 **DoH 独立解析**做对照（阿里 223.5.5.5，加密、绕开校园 DNS）；
// DoH 不可得时才回退旧系统解析对照。正常期零额外开销（仅 campus 路死才查）。
const (
	l2Host      = "www.baidu.com"
	l2DohURL    = "https://dns.alidns.com/resolve"
	l2DohPin    = "223.5.5.5:443"
	l2DohAccept = "application/dns-json"
)

func (p *plumbing) probeL2(cfg daemonConfig) string {
	bound, berr := netstack.ResolveBoundWithBindMode(p.currentV4(), cfg.CampusDNS, l2Host, cfg.ProbeTimeout, p.bindMode)
	// 目标是 v4 绑源客户端，必须是 v4 地址：绑源解析可能先回 v6（校园 DNS
	// 对百度的 A/AAAA 双记录，2026-11-20 实测先给 240e:...），v4 源拨 v6
	// 报 "no suitable address found" → 恒判「出口受限」假警告。
	campusTargeted := berr == nil && bound != nil && bound.To4() != nil
	if campusTargeted {
		// ipPin 必须 host:port（pinnedDialer 直接 Dial 它）；裸 IP 会报
		// missing port 让 L2 恒报 restricted（2026-11-08 发布截图实证）。
		if _, err := p.tlsProbe.Get("https://"+l2Host+"/", nil,
			net.JoinHostPort(bound.String(), "443")); err == nil {
			return "ok"
		}
		// campus 路死 → DoH 独立解析对照：DoH 路活 = 校园 DNS 给了不可用
		// 结果（dns_broken）；DoH 也死 = 出口真受限（restricted）。
		if verdict, ok := l2DoHCheck(p.tlsProbe); ok {
			return verdict
		}
		// DoH 不可得（被出口限制/证书/绑定拦截）→ 回退旧系统解析对照。
		sysT, sysOK := l2ProbeSystem(p.tlsProbe, l2Host)
		return l2Verdict(true, false, sysT, sysOK)
	}
	// campus 解析失败（不是「先回了 v6」）：DoH 对照能区分「校园 DNS 不给
	// A 记录」与「出口真受限」；DoH 不可得再回退系统解析。
	if berr != nil {
		if verdict, ok := l2DoHCheck(p.tlsProbe); ok {
			return verdict
		}
	}
	// campus 目标不可得（解析失败/只有 v6）：现状回退路——系统解析拿 v4
	// 钉 IP 直测（与浏览器回落同路）；都拿不到就放弃观察——解析失败不是
	// 出口受限。
	ip, ok := l2Target(bound, berr, func() (net.IP, error) {
		return netstack.ResolveSystem(l2Host)
	})
	if !ok {
		return "ok"
	}
	sysOK := false
	if _, err := p.tlsProbe.Get("https://"+l2Host+"/", nil,
		net.JoinHostPort(ip.String(), "443")); err == nil {
		sysOK = true
	}
	return l2Verdict(false, false, true, sysOK)
}

// l2DoHCheck DoH 独立解析对照。handled=false = DoH 不可得（调用方回退
// 系统解析对照，不引入新误报）。
func l2DoHCheck(tlsProbe *netstack.Client) (string, bool) {
	dohT, dohOK := l2ProbeDoH(tlsProbe, l2Host)
	return l2DoHVerdict(dohT, dohOK)
}

// l2DoHVerdict DoH 对照判定：
//   - DoH 不可得 → 不处理（回退旧系统解析对照）；
//   - DoH 解析出 A 且物理栈 TLS 活 → dns_broken（校园 DNS 结果不可用）；
//   - DoH 解析出 A 但 TLS 死 → restricted（真·出口受限）。
func l2DoHVerdict(dohTargeted, dohOK bool) (string, bool) {
	if !dohTargeted {
		return "", false
	}
	if dohOK {
		return "dns_broken", true
	}
	return "restricted", true
}

// l2ProbeDoH 用绑源物理栈请求阿里 DoH（JSON API），拿 A 记录后钉 IP 测 TLS。
// 返回 (targeted, tlsOK)：targeted=false = DoH 请求失败/无 A 记录（对照缺失）。
func l2ProbeDoH(tlsProbe *netstack.Client, host string) (bool, bool) {
	rawURL := l2DohURL + "?name=" + url.QueryEscape(host) + "&type=A"
	body, err := tlsProbe.Get(rawURL, map[string]string{"Accept": l2DohAccept}, l2DohPin)
	if err != nil {
		return false, false
	}
	ip, err := parseDoHFirstA(body)
	if err != nil {
		return false, false
	}
	if _, err := tlsProbe.Get("https://"+host+"/", nil,
		net.JoinHostPort(ip.String(), "443")); err == nil {
		return true, true
	}
	return true, false
}

// dohResponse 阿里 DoH JSON 响应（只取 Status 与 Answer）。
type dohResponse struct {
	Status int `json:"Status"`
	Answer []struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

// parseDoHFirstA 从 DoH JSON 取第一条 A 记录（type=1）。解析失败/无 A 记录/
// Status!=0 一律报错——对照缺失时调用方回退，绝不猜。
func parseDoHFirstA(body string) (net.IP, error) {
	var r dohResponse
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		return nil, err
	}
	if r.Status != 0 {
		return nil, errDoHStatus
	}
	for _, a := range r.Answer {
		if a.Type != 1 {
			continue
		}
		if ip := net.ParseIP(a.Data); ip != nil && ip.To4() != nil {
			return ip, nil
		}
	}
	return nil, errDoHNoA
}

// errDoHStatus / errDoHNoA 对照解析的两种缺失原因（调用方一律回退，不猜）。
var (
	errDoHStatus = errors.New("DoH Status != 0")
	errDoHNoA    = errors.New("DoH 无 A 记录")
)

// l2Verdict 旧系统解析对照判定表（DoH 不可得时回退；语义保持不变）：
//   - campus 路活 → ok；
//   - campus 路死 + 对照路活 → dns_broken；
//   - campus 路死 + 对照路死/不可测 → restricted。
//
// campus 目标不可得：对照路活 → ok；对照路死 → restricted；都不可得 → ok。
func l2Verdict(campusTargeted, campusOK, sysTargeted, sysOK bool) string {
	if !campusTargeted {
		if !sysTargeted {
			return "ok"
		}
		if sysOK {
			return "ok"
		}
		return "restricted"
	}
	if campusOK {
		return "ok"
	}
	if !sysTargeted {
		return "restricted"
	}
	if sysOK {
		return "dns_broken"
	}
	return "restricted"
}

// l2ProbeSystem 旧对照路：系统解析拿 v4，物理栈钉该 IP 测 TLS。
// DoH 不可得时才用；保留旧语义与测试。
func l2ProbeSystem(tlsProbe *netstack.Client, host string) (bool, bool) {
	ip, err := netstack.ResolveSystem(host)
	if err != nil || ip == nil || ip.To4() == nil {
		return false, false
	}
	if _, err := tlsProbe.Get("https://"+host+"/", nil,
		net.JoinHostPort(ip.String(), "443")); err == nil {
		return true, true
	}
	return true, false
}

// l2Target 旧回退选目标（v4 绑源客户端需要 v4 地址）。
func l2Target(bound net.IP, boundErr error, sysV4 func() (net.IP, error)) (net.IP, bool) {
	if boundErr == nil && bound != nil && bound.To4() != nil {
		return bound, true
	}
	if sysV4 == nil {
		return nil, false
	}
	if ip, err := sysV4(); err == nil && ip != nil && ip.To4() != nil {
		return ip, true
	}
	return nil, false
}
