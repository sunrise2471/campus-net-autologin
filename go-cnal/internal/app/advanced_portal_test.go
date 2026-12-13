package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnal/internal/protocol"
)

// 异校 ac_portal 族差异键（登录/流量端点、探测锚点、选路模式、登录页指纹）：
// 不改 ini 也能在面板配齐。测试描述三条行为：回显有默认（不留空表单）、
// 非法值保存前拒绝、保存后守护按同一口径读回。

func writeIni(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "c.ini")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// 缺 login_path 时 loadDaemonConfig 报错（部分配置），视图必须整体回落默认，
// 而不是把空表单交给面板。
func TestAdvancedConfigViewPortalDefaultsOnBrokenConfig(t *testing.T) {
	p := writeIni(t, "[keeper]\nserver = https://x\n")
	v := advancedConfigView(p)
	want := map[string]string{
		"login_path":       protocol.DefaultLoginPath,
		"flux_path":        defaultFluxPath,
		"probe_host":       defaultProbeHost,
		"probe_path":       defaultProbePath,
		"net_mode":         NetModeAuto,
		"login_page_marks": "", // 空 = ac_portal/pwdLogin（由探测侧兜底）
	}
	for k, exp := range want {
		if got := v[k]; got != exp {
			t.Errorf("缺配置时视图 %s 应回落 %q，实际 %q", k, exp, got)
		}
	}
}

// 配置可读但省略了可选键：守护加载时的缺省与面板回显必须是同一份值
// （不另抄字面量），否则用户看到的值和实际生效的值会不一致。
func TestAdvancedConfigViewPortalDefaultsFromLoader(t *testing.T) {
	p := writeIni(t, "[keeper]\nserver = https://x\nlogin_path = /custom/login.php\n")
	v := advancedConfigView(p)
	want := map[string]string{
		"login_path":       "/custom/login.php",
		"flux_path":        defaultFluxPath,
		"probe_host":       defaultProbeHost,
		"probe_path":       defaultProbePath,
		"net_mode":         NetModeAuto,
		"login_page_marks": "",
	}
	for k, exp := range want {
		if got := v[k]; got != exp {
			t.Errorf("视图 %s 应 %q，实际 %q", k, exp, got)
		}
	}
}

// 面板回落值与 loadDaemonConfig 的缺省同源：改了一处忘了另一处会在这里红。
func TestPortalDefaultsMatchLoadDaemonConfig(t *testing.T) {
	p := writeIni(t, "[keeper]\nserver = https://x\nlogin_path = /a\n")
	cfg, err := loadDaemonConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	def := defaultAdvancedConfig()
	if cfg.FluxPath != def.FluxPath {
		t.Errorf("flux_path 默认值漂移: 加载 %q，面板 %q", cfg.FluxPath, def.FluxPath)
	}
	if cfg.ProbeHost != def.ProbeHost {
		t.Errorf("probe_host 默认值漂移: 加载 %q，面板 %q", cfg.ProbeHost, def.ProbeHost)
	}
	if cfg.ProbePath != def.ProbePath {
		t.Errorf("probe_path 默认值漂移: 加载 %q，面板 %q", cfg.ProbePath, def.ProbePath)
	}
	if cfg.NetMode != def.NetMode {
		t.Errorf("net_mode 默认值漂移: 加载 %q，面板 %q", cfg.NetMode, def.NetMode)
	}
}

// 6 个键的校验：合法值放行，非法值在写入前拒绝（与 updateIniFields 的
// 换行闸同向，但路径/枚举有更严的口径）。
func TestValidateAdvancedConfigPortalKeys(t *testing.T) {
	valid := map[string]string{
		"login_path":       "/ac_portal/login.php",
		"flux_path":        "/ac_portal/userflux",
		"probe_host":       "connect.rom.miui.com",
		"probe_path":       "/generate_204",
		"net_mode":         NetModeBound,
		"login_page_marks": "上网认证系统,password_name",
	}
	if err := validateAdvancedConfig(valid); err != nil {
		t.Errorf("合法异校配置不应被拒: %v", err)
	}
	// 空 probe_host / 空 login_page_marks 表示回落默认，属于合法输入。
	for k, v := range map[string]string{"probe_host": "", "login_page_marks": ""} {
		if err := validateAdvancedConfig(map[string]string{k: v}); err != nil {
			t.Errorf("%s 为空应回落默认、不应被拒: %v", k, err)
		}
	}

	bad := []struct{ key, val, why string }{
		{"login_path", "ac_portal/login.php", "缺前导 /"},
		{"login_path", "/ac portal/login.php", "含空格"},
		{"login_path", "/ac\tportal/login.php", "含制表符"},
		{"login_path", "/ac\nportal", "含换行（防注入）"},
		{"flux_path", "", "空路径"},
		{"flux_path", "ac_portal/userflux", "缺前导 /"},
		{"probe_path", "generate_204", "缺前导 /"},
		{"probe_path", "/gen erate_204", "含空格"},
		{"probe_host", "connect rom.miui.com", "含空格"},
		{"probe_host", "connect.rom.miui.com\nx", "含换行（防注入）"},
		{"net_mode", "bridge", "枚举外"},
		{"net_mode", "", "空枚举"},
		{"login_page_marks", "上网认证系统\npassword_name", "含换行（防注入）"},
	}
	for _, tc := range bad {
		if err := validateAdvancedConfig(map[string]string{tc.key: tc.val}); err == nil {
			t.Errorf("%s=%q 应被拒绝（%s）", tc.key, tc.val, tc.why)
		}
	}
}

// 保存后回读一致：6 个键走常用键路径写进 [keeper] 段，守护加载后拿到同值。
func TestSavePortalKeysRoundTrip(t *testing.T) {
	p := writeIni(t, "[keeper]\nserver = https://x\nlogin_path = /old\n")
	old := cfgPathCached
	cfgPathCached = p
	defer func() { cfgPathCached = old }()

	vals := map[string]string{
		"login_path":       "/custom/login.php",
		"flux_path":        "/custom/userflux",
		"probe_host":       "probe.example.edu",
		"probe_path":       "/probe",
		"net_mode":         NetModeSystem,
		"login_page_marks": "上网认证系统, password_name",
	}
	if err := saveConfigValues(vals); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadDaemonConfig(p)
	if err != nil {
		t.Fatalf("改写后配置应可解析: %v", err)
	}
	if cfg.LoginPath != vals["login_path"] || cfg.FluxPath != vals["flux_path"] {
		t.Errorf("端点未生效: login_path=%q flux_path=%q", cfg.LoginPath, cfg.FluxPath)
	}
	if cfg.ProbeHost != vals["probe_host"] || cfg.ProbePath != vals["probe_path"] {
		t.Errorf("探测锚点未生效: probe_host=%q probe_path=%q", cfg.ProbeHost, cfg.ProbePath)
	}
	if cfg.NetMode != NetModeSystem {
		t.Errorf("net_mode 未生效，实际 %q", cfg.NetMode)
	}
	if len(cfg.LoginPageMarks) != 2 || cfg.LoginPageMarks[0] != "上网认证系统" || cfg.LoginPageMarks[1] != "password_name" {
		t.Errorf("login_page_marks 未按逗号切分，实际 %v", cfg.LoginPageMarks)
	}
	// 这些是 [keeper] 键，不得被写进 [response]（词表段的唯一职责是判定词）。
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "[response]") {
		t.Errorf("端点/选路键不得落 [response] 段:\n%s", string(b))
	}
	// 面板回读 = 刚保存的值（不是 ini 旧值）。
	v := advancedConfigView(p)
	for k, exp := range vals {
		if k == "login_page_marks" {
			exp = "上网认证系统,password_name" // SplitMarks 去空白后回显
		}
		if got := v[k]; got != exp {
			t.Errorf("保存后回显 %s 应 %q，实际 %q", k, exp, got)
		}
	}
}

// 非法异校键必须在任何写入之前拒绝：server 与 net_mode 同批提交时，
// server 不得先落盘（半写）。
func TestSaveConfigValuesRejectsInvalidPortalBeforeWrite(t *testing.T) {
	orig := "[keeper]\nserver = https://x\nlogin_path = /a\n"
	p := writeIni(t, orig)
	old := cfgPathCached
	cfgPathCached = p
	defer func() { cfgPathCached = old }()

	if err := saveConfigValues(map[string]string{
		"server":   "https://y",
		"net_mode": "bridge",
	}); err == nil {
		t.Error("非法 net_mode 必须拒绝")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != orig {
		t.Errorf("校验失败时不得有任何写入:\n%s", string(b))
	}
}
