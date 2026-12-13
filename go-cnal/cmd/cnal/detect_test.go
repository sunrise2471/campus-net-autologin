package main

import (
	"strings"
	"testing"

	"cnal/internal/app"
	"cnal/internal/protocol"
)

// cnal detect --fingerprint：只验证可测的纯函数缝（互斥决策、报告渲染），
// 不触网、不写配置。

func TestResolveDetectModesWriteWins(t *testing.T) {
	fp, warn := resolveDetectModes(true, true)
	if fp {
		t.Error("--write 优先时不应再输出指纹")
	}
	if !strings.Contains(warn, "--write") || !strings.Contains(warn, "--fingerprint") {
		t.Errorf("互斥提示应点明两个 flag，实际 %q", warn)
	}
	if fp, warn := resolveDetectModes(false, true); !fp || warn != "" {
		t.Errorf("单独 --fingerprint 应生效且无提示，实际 (%v,%q)", fp, warn)
	}
	if fp, warn := resolveDetectModes(false, false); fp || warn != "" {
		t.Errorf("无 flag 应保持默认，实际 (%v,%q)", fp, warn)
	}
}

func TestDetectFingerprintReportRedactsLocation(t *testing.T) {
	r := app.DetectResult{
		Base:         "https://a.stu.edu.cn",
		ServerHeader: "DrcomServer1.0",
		LoginTitle:   "上网认证系统",
		LocationRaw:  "https://a.stu.edu.cn/ac_portal/login.php?wlanuserip=10.1.2.3&user=20210001&mac=00:11:22:33:44:55",
	}
	out := detectFingerprintReport(r, config{})
	for _, want := range []string{
		"门户: https://a.stu.edu.cn",
		"Server: DrcomServer1.0",
		"登录页标题: 上网认证系统",
		"Location: ",
		"协议族: ",
		"配置草稿（核对后写入 config.ini）:",
		"  server = https://a.stu.edu.cn",
		"  login_path = " + protocol.DefaultLoginPath,
		"  login_page = " + protocol.DefaultLoginPage,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("报告应含 %q，实际:\n%s", want, out)
		}
	}
	// 内网 IP、学号、MAC 都不能出现在报告里——指纹样本要能安全贴 issue。
	for _, leak := range []string{"10.1.2.3", "20210001", "00:11:22:33:44:55"} {
		if strings.Contains(out, leak) {
			t.Errorf("报告泄漏了 %q:\n%s", leak, out)
		}
	}
}

func TestDetectFingerprintReportNoCredentials(t *testing.T) {
	// 草稿只有 server/login_path/login_page 三行：连凭据键名都不出现，
	// 避免用户误以为 ini 该填密码（密码只进 Windows 凭据管理器）。
	out := detectFingerprintReport(app.DetectResult{Base: "https://a.stu.edu.cn"}, config{})
	for _, leak := range []string{"password", "密码", "username", "user =", "pass"} {
		if strings.Contains(strings.ToLower(out), leak) {
			t.Errorf("草稿不应含凭据字段 %q:\n%s", leak, out)
		}
	}
}

func TestDetectFingerprintReportUsesConfiguredPaths(t *testing.T) {
	cfg := config{LoginPath: "/custom/login.php", LoginPage: "/custom/page.html"}
	out := detectFingerprintReport(app.DetectResult{Base: "https://x"}, cfg)
	for _, want := range []string{
		"  login_path = /custom/login.php",
		"  login_page = /custom/page.html",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("配置里有 login_path/login_page 时应原样用，缺 %q:\n%s", want, out)
		}
	}
}

func TestDetectFingerprintReportOmitsAbsentFields(t *testing.T) {
	out := detectFingerprintReport(app.DetectResult{Base: "https://x"}, config{})
	for _, absent := range []string{"Server:", "登录页标题:", "Location:"} {
		if strings.Contains(out, absent) {
			t.Errorf("无观测值时不应输出 %q 行:\n%s", absent, out)
		}
	}
	if !strings.Contains(out, "协议族: 未知") {
		t.Errorf("样本不可判时应输出「未知」，实际:\n%s", out)
	}
}
