package app

import (
	"strings"
	"testing"

	"cnal/internal/protocol"
)

// 指纹脱敏是「样本可公开」的前提：Location 的 query 里常有本机内网 IP、
// AC 地址、MAC、学号。下面按真实门户见过的形态逐项钉住：账号/IP/MAC
// 一律不得原样出现在输出里。

func TestRedactFingerprintHidesAddressesAndAccounts(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantHas []string
		forbid  []string
	}{
		{
			name: "Location query 的八个现场参数键",
			in: "https://10.1.2.3/ac_portal/login.php?wlanuserip=10.1.2.3&wlanacip=10.1.2.1" +
				"&ss5=00:11:22:33:44:55&v4serip=10.0.0.1&nasip=10.0.0.2&userip=10.0.0.3" +
				"&mac=aa-bb-cc-dd-ee-ff&ip=10.0.0.4&wlan_user_ip=10.9.9.9&wlanacname=AC",
			wantHas: []string{
				"https://x.x.x.x/ac_portal/login.php",
				"wlanuserip=redacted", "wlanacip=redacted", "ss5=redacted",
				"v4serip=redacted", "nasip=redacted", "userip=redacted",
				"mac=redacted", "ip=redacted", "wlan_user_ip=redacted",
				"wlanacname=AC", // 非敏感参数保持原样，指纹仍有比对价值
			},
			forbid: []string{"10.1.2.3", "10.1.2.1", "10.0.0.1", "10.0.0.2", "10.0.0.3",
				"10.0.0.4", "10.9.9.9", "00:11:22:33:44:55", "aa-bb-cc-dd-ee-ff"},
		},
		{
			name:    "IPv6 字面量与 IPv6 query 值",
			in:      "http://[2001:db8::1]:8080/ac_portal/login.php?wlanuserip=2001:db8::2&ip=::1&wlanacname=AC",
			wantHas: []string{"[x:x:x:x:x:x:x:x]:8080", "wlanuserip=redacted", "ip=redacted"},
			forbid:  []string{"2001:db8::1", "2001:db8::2", "::1"},
		},
		{
			name: "锐捷 queryString 内嵌整段查询串",
			in: "http://10.1.2.3/eportal/InterFace.do?method=login" +
				"&queryString=wlanuserip%3D10.1.2.3%26wlanacname%3DAC%26nasip%3D10.0.0.2" +
				"%26mac%3D00%3A11%3A22%3A33%3A44%3A55",
			wantHas: []string{"method=login", "wlanuserip%3Dredacted", "wlanacname%3DAC",
				"nasip%3Dredacted", "mac%3Dredacted"},
			forbid: []string{"10.1.2.3", "10.0.0.2", "00:11:22:33:44:55", "00%3A11"},
		},
		{
			name: "账号类键（学号/用户名）",
			in: "https://portal.example/ac_portal/login.php?user=20231234&username=alice" +
				"&user_id=bob&account=20231234&acct=carol&stu_id=20230001&uid=dave&wlanacname=AC",
			wantHas: []string{"user=redacted", "username=redacted", "user_id=redacted",
				"account=redacted", "acct=redacted", "stu_id=redacted", "uid=redacted"},
			forbid: []string{"20231234", "alice", "bob", "carol", "20230001", "dave"},
		},
		{
			name:    "URL userinfo 里的账号密码",
			in:      "https://alice:secretpass@10.1.2.3/ac_portal/login.php",
			wantHas: []string{"redacted@x.x.x.x"},
			forbid:  []string{"alice", "secretpass", "10.1.2.3"},
		},
		{
			name:    "Server 头里的 MAC（冒号/短横/点分）",
			in:      "Server: 00:11:22:33:44:55, 66-77-88-99-AA-BB, 0011.2233.4455",
			wantHas: []string{"xx:xx:xx:xx:xx:xx", "xxxx.xxxx.xxxx"},
			forbid:  []string{"00:11:22:33:44:55", "66-77-88-99-AA-BB", "0011.2233.4455"},
		},
		{
			name:    "IPv4 映射的 IPv6 与普通文本里的地址",
			in:      "v6 ::ffff:10.1.2.3 mapped, dns 223.5.5.5, portal 10.0.0.1",
			wantHas: []string{"x:x:x:x:x:x:x:x", "x.x.x.x"},
			forbid:  []string{"10.1.2.3", "223.5.5.5", "10.0.0.1"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RedactFingerprint(tc.in)
			for _, want := range tc.wantHas {
				if !strings.Contains(got, want) {
					t.Errorf("脱敏结果应含 %q，实际:\n%s", want, got)
				}
			}
			for _, bad := range tc.forbid {
				if strings.Contains(got, bad) {
					t.Errorf("脱敏结果不得含 %q，实际:\n%s", bad, got)
				}
			}
			if again := RedactFingerprint(got); again != got {
				t.Errorf("脱敏应幂等，二次结果:\n%s\n首次:\n%s", again, got)
			}
		})
	}
}

// 脱敏不能误伤指纹本身：时间、端口、版本号、域名都要原样保留，否则样本
// 失去比对价值。
func TestRedactFingerprintKeepsNonSensitiveText(t *testing.T) {
	const in = "Server: nginx/1.24.0, port :8080, time 12:34:56, host a.stu.edu.cn"
	if got := RedactFingerprint(in); got != in {
		t.Errorf("非敏感文本不应被改写\n期望: %s\n实际: %s", in, got)
	}
	if got := RedactFingerprint(""); got != "" {
		t.Errorf("空串应返回空串，实际 %q", got)
	}
}

// 登录页 <title> 是异校最稳定的厂商线索（本校表单由 JS 渲染，只有标题稳定），
// 提取要能跨行、大小写不敏感，并压平空白。
func TestHTMLTitle(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"本校形态", `<html><head><title>上网认证系统</title></head></html>`, "上网认证系统"},
		{"大写与属性", `<TITLE lang="zh"> Portal Login </TITLE>`, "Portal Login"},
		{"跨行压平", "<title>\n  Dr.COM  登录页 \n</title>", "Dr.COM 登录页"},
		{"无标题", `<html><body>no title</body></html>`, ""},
		{"空标题", `<title>   </title>`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := htmlTitle(tc.body); got != tc.want {
				t.Errorf("htmlTitle = %q，期望 %q", got, tc.want)
			}
		})
	}
}

// 配置草稿只给三行；端点缺省回落协议默认（首跑还没有 ini 时）。
func TestConfigDraftUsesDefaultsAndConfiguredValues(t *testing.T) {
	got := ConfigDraft("https://a.stu.edu.cn", "", "")
	want := []string{
		"server = https://a.stu.edu.cn",
		"login_path = " + protocol.DefaultLoginPath,
		"login_page = " + protocol.DefaultLoginPage,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("缺省草稿错误\n期望: %#v\n实际: %#v", want, got)
	}
	got = ConfigDraft("https://b.example", "/custom/login.php", "/custom/page.html")
	want = []string{"server = https://b.example", "login_path = /custom/login.php", "login_page = /custom/page.html"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("既有配置应原样进草稿\n期望: %#v\n实际: %#v", want, got)
	}
}

// 草稿是给人抄进 config.ini 的：绝不能出现凭据键，避免用户把密码写进
// 明文配置（凭据只进 Windows 凭据管理器）。
func TestConfigDraftHasNoCredentialKeys(t *testing.T) {
	joined := strings.ToLower(strings.Join(ConfigDraft("https://a.example", "", ""), "\n"))
	for _, bad := range []string{"password", "pass =", "passwd", "username =", "user =", "account =", "keyring"} {
		if strings.Contains(joined, bad) {
			t.Errorf("配置草稿不得含凭据键 %q，实际:\n%s", bad, joined)
		}
	}
	if n := len(ConfigDraft("https://a.example", "", "")); n != 3 {
		t.Errorf("草稿应恰好三行，实际 %d 行", n)
	}
}
