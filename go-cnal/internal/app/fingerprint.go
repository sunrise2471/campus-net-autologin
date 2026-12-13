package app

import (
	"net/url"
	"regexp"
	"strings"

	"cnal/internal/protocol"
)

// 异校指纹输出（cnal detect --fingerprint）的两样产物：可贴 issue 的脱敏
// 指纹，和可落成 config.ini 的三行草稿。
//
// 为什么必须脱敏：指纹样本的用途是众包比对（调研文档 §3），而 Location 的
// query 常带本机内网 IP、AC 地址、MAC、学号——这些能定位到「哪台设备、哪个
// 账号」。Server/<title> 通常不含凭据，但异校页面可能把账号回显在标题里，
// 所以也一律过同一道脱敏。

// redactedMark 敏感值的统一占位。不带长度/前缀信息，避免从占位反推原值。
const redactedMark = "redacted"

var (
	// MAC 的冒号/短横形态与 Cisco 点分形态（0011.2233.4455）。
	reMAC       = regexp.MustCompile(`(?i)\b[0-9a-f]{2}(?:[:-][0-9a-f]{2}){5}\b`)
	reMACDotted = regexp.MustCompile(`(?i)\b[0-9a-f]{4}(?:\.[0-9a-f]{4}){2}\b`)

	// IPv6：按「完整 8 组 → 各类压缩形态 → 纯 ::」排列，保证整体优先于
	// 前缀匹配（否则 2001:db8::1 只被打掉 2001:db8::，尾巴 1 留下）。
	// 第一行单独处理 IPv4 映射/兼容形态：若让普通分支先吃掉前缀，剩下的
	// 点分四段不再满足 IPv4 的「四段」形状，会漏掉内嵌的 v4 地址。
	reIPv6 = regexp.MustCompile(`(?i)` +
		`(?:(?:[0-9a-f]{1,4}:){1,6}:?|::(?:[0-9a-f]{1,4}:){0,6})(?:\d{1,3}\.){3}\d{1,3}` +
		`|(?:[0-9a-f]{1,4}:){7}[0-9a-f]{1,4}` +
		`|(?:[0-9a-f]{1,4}:){1,6}:[0-9a-f]{1,4}` +
		`|(?:[0-9a-f]{1,4}:){1,5}(?::[0-9a-f]{1,4}){1,2}` +
		`|(?:[0-9a-f]{1,4}:){1,4}(?::[0-9a-f]{1,4}){1,3}` +
		`|(?:[0-9a-f]{1,4}:){1,3}(?::[0-9a-f]{1,4}){1,4}` +
		`|(?:[0-9a-f]{1,4}:){1,2}(?::[0-9a-f]{1,4}){1,5}` +
		`|::[0-9a-f]{1,4}(?::[0-9a-f]{1,4}){0,6}` +
		`|(?:[0-9a-f]{1,4}:){1,7}:` +
		`|::`)

	// IPv4 必须四段；`\b` 避免把长数字串（如版本号 1.2.3.4.5）只打掉一部分
	// 造成半个地址残留。
	reIPv4 = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
)

// sensitiveQueryKey 归一化（去 _/-/空格、转小写）后的敏感 query 键：
// 现场参数（客户端/AC 地址、MAC）与账号类键。账号类超出调研文档列举的
// 八个键，是因为同一份文档要求「账号打码」——门户常把学号回显在
// user/account 里，漏掉它等于脱敏失败。
var sensitiveQueryKey = map[string]bool{
	"wlanuserip": true, "wlanacip": true, "ss5": true, "v4serip": true,
	"nasip": true, "userip": true, "mac": true, "ip": true,
	"user": true, "username": true, "userid": true, "account": true,
	"acct": true, "stuid": true, "uid": true,
}

// RedactFingerprint 对一段指纹原文脱敏：IPv4/IPv6/MAC 全部打码，query 中
// 敏感键的值整体替换为 redacted（嵌套查询串递归处理）。纯函数：不联网、
// 不改入参；url.Parse 失败时仍返回地址脱敏后的原文。
//
// 先按原始 URL 解析再打地址：若先把 host 里的 IPv6 换成占位符，带方括号的
// 非 IPv6 主机名会让 net/url 拒绝解析，query 脱敏就被跳过了。
func RedactFingerprint(s string) string {
	if s == "" {
		return ""
	}
	if u, err := url.Parse(s); err == nil {
		changed := false
		if u.RawQuery != "" {
			if q := redactRawQuery(u.RawQuery, 0); q != u.RawQuery {
				u.RawQuery = q
				changed = true
			}
		}
		if u.User != nil {
			// user:pass@host 里的账号同样不能出现在指纹样本里。
			u.User = url.User(redactedMark)
			changed = true
		}
		if changed {
			s = u.String()
		}
	}
	return redactAddresses(s)
}

// redactAddresses 把字符串里的 MAC/IPv4/IPv6 换成固定占位。顺序：MAC →
// IPv6 → IPv4。MAC 的冒号形态不是合法 IPv6，IPv6 正则不会误吃；反过来若
// 先打 IPv4，IPv4 映射的 IPv6（::ffff:1.2.3.4）会只剩半截前缀。
func redactAddresses(s string) string {
	s = reMAC.ReplaceAllString(s, "xx:xx:xx:xx:xx:xx")
	s = reMACDotted.ReplaceAllString(s, "xxxx.xxxx.xxxx")
	s = reIPv6.ReplaceAllString(s, "x:x:x:x:x:x:x:x")
	return reIPv4.ReplaceAllString(s, "x.x.x.x")
}

// redactRawQuery 按 & 分段重写 query：保留原顺序与未命中参数的原文，只把
// 敏感键的值替换为 redacted。锐捷的 queryString 值本身是一整段查询串，
// 这里递归处理；depth 上限防构造炸弹（超过即整段打码，宁可多删）。
func redactRawQuery(raw string, depth int) string {
	if depth > 3 {
		return redactedMark
	}
	parts := strings.Split(raw, "&")
	changed := false
	for i, part := range parts {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key, err := url.QueryUnescape(k)
		if err != nil {
			key = k
		}
		if isSensitiveQueryKey(key) {
			parts[i] = k + "=" + redactedMark
			changed = true
			continue
		}
		val, err := url.QueryUnescape(v)
		if err != nil {
			continue
		}
		red := redactQueryValue(val, depth+1)
		if red != val {
			parts[i] = k + "=" + url.QueryEscape(red)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	return strings.Join(parts, "&")
}

// redactQueryValue 对单个参数值做地址脱敏；值本身像查询串时递归脱敏。
func redactQueryValue(v string, depth int) string {
	out := redactAddresses(v)
	if depth <= 3 && looksLikeQuery(out) {
		out = redactRawQuery(out, depth)
	}
	return out
}

// looksLikeQuery 判断值是否是「k=v(&k=v)*」形态（锐捷把整段 query 塞进一个
// 参数值）。要求每段都有非空键，避免把普通含 = 的文本当查询串改写。
func looksLikeQuery(v string) bool {
	if !strings.Contains(v, "=") {
		return false
	}
	for _, part := range strings.Split(v, "&") {
		k, _, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return false
		}
	}
	return true
}

// isSensitiveQueryKey 归一化后比对：wlan_user_ip / WLANUSERIP 同样命中。
func isSensitiveQueryKey(k string) bool {
	norm := strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(k)))
	return sensitiveQueryKey[norm]
}

// ConfigDraft 生成 --fingerprint 的配置草稿：只有 server/login_path/
// login_page 三行。端点空值回落协议默认（首跑还没有配置时用）；**绝不包含
// 账号密码**——凭据只进 Windows 凭据管理器，草稿里连凭据键名都不出现，
// 避免用户误以为 ini 该填密码。
func ConfigDraft(server, loginPath, loginPage string) []string {
	if loginPath == "" {
		loginPath = protocol.DefaultLoginPath
	}
	if loginPage == "" {
		loginPage = protocol.DefaultLoginPage
	}
	return []string{
		"server = " + server,
		"login_path = " + loginPath,
		"login_page = " + loginPage,
	}
}
