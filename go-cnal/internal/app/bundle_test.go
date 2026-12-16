package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// 配置包的往返测试：ini 用临时文件，凭据走注入的假源，绝不碰真实凭据管理器。

type bundleCreds struct {
	mu    sync.Mutex
	saved map[string]string
}

func (c *bundleCreds) Load(user string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if p, ok := c.saved[user]; ok {
		return p, nil
	}
	return "", errors.New("无此账号")
}

func (c *bundleCreds) LoadLegacy() (string, string, error) { return "", "", errors.New("无") }

func (c *bundleCreds) Save(user, pass string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.saved == nil {
		c.saved = map[string]string{}
	}
	c.saved[user] = pass
	return nil
}

func bundleTestIni(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.ini")
	ini := strings.Join([]string{
		"[keeper]",
		"server = https://portal.example.edu",
		"login_path = /ac_portal/login.jsp",
		"campus_dns = 10.0.0.2",
		"username = user1",
		"interval = 5",
		"v6_peer = 2001:db8::1",
		"peer_opr = get_ip",
		"[response]",
		"success_marks = ok,success",
		"[accounts]",
		"1 = user1|https://portal.example.edu",
	}, "\n") + "\n"
	if err := os.WriteFile(p, []byte(ini), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func injectBundleCreds(t *testing.T, c CredentialSource) {
	t.Helper()
	SetCredentialSource(c)
	t.Cleanup(func() { SetCredentialSource(nil) })
	old := cfgPathCached
	t.Cleanup(func() { cfgPathCached = old })
	oldUser := iniUsername()
	t.Cleanup(func() { setIniUsername(oldUser) })
}

func TestBundleRoundTrip(t *testing.T) {
	src := &bundleCreds{saved: map[string]string{"user1": "SuperSecret!"}}
	injectBundleCreds(t, src)
	path := bundleTestIni(t)

	b, missing, err := ExportBundle(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 || b.Current != "user1" || len(b.Accounts) != 1 {
		t.Fatalf("导出异常: missing=%v current=%q accounts=%d", missing, b.Current, len(b.Accounts))
	}
	if b.Schema != 1 || b.Kind != "cnal-config" || b.ExportedAt == "" {
		t.Fatalf("顶层字段异常: %+v", b)
	}
	if b.Config["server"] != "https://portal.example.edu" || b.Config["v6_peer"] != "2001:db8::1" ||
		b.Config["success_marks"] != "ok,success" || b.Config["interval"] != "5" {
		t.Fatalf("配置键映射异常: %+v", b.Config)
	}

	data, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	// 导入到另一台机器（另一份配置 ini），凭据源换成空的新机器。
	dst := filepath.Join(t.TempDir(), "config.ini")
	if err := os.WriteFile(dst, []byte("[keeper]\nserver = https://old.example\nlogin_path = /old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dstCreds := &bundleCreds{}
	injectBundleCreds(t, dstCreds)
	summary, err := ImportBundle(dst, data)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ConfigKeys != len(b.Config) || summary.Accounts != 1 || summary.Current != "user1" {
		t.Fatalf("摘要异常: %+v", summary)
	}
	if got, _ := dstCreds.Load("user1"); got != "SuperSecret!" {
		t.Fatalf("密码未导入: %q", got)
	}
	if iniUsername() != "user1" {
		t.Fatalf("current 未生效: %q", iniUsername())
	}
	cfg, err := loadDaemonConfig(dst)
	if err != nil || cfg.V6Peer != "2001:db8::1" || cfg.Interval.Seconds() != 5 ||
		strings.Join(cfg.Response.Success, ",") != "ok,success" {
		t.Fatalf("导入后配置不完整: cfg=%+v err=%v", cfg, err)
	}
	accounts := ListAccounts(dst)
	if len(accounts) == 0 || accounts[0].Username != "user1" {
		t.Fatalf("历史账号未写入: %+v", accounts)
	}
}

func TestBundleUnknownKeysIgnored(t *testing.T) {
	injectBundleCreds(t, &bundleCreds{})
	path := bundleTestIni(t)
	data := []byte(`{"schema":1,"kind":"cnal-config","current":"user1",` +
		`"config":{"server":"https://portal.example.edu","future_key":"x","another":"y"},"accounts":[]}`)
	summary, err := ImportBundle(path, data)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ConfigKeys != 1 || summary.Accounts != 0 {
		t.Fatalf("摘要计数错: %+v", summary)
	}
	if strings.Join(summary.Ignored, ",") != "another,future_key" {
		t.Fatalf("未知键未计入: %+v", summary.Ignored)
	}
}

func TestBundleRejectsInvalidValues(t *testing.T) {
	injectBundleCreds(t, &bundleCreds{})
	path := bundleTestIni(t)
	cases := map[string]string{
		"非法 server":     `"server":"ftp://portal.example.edu"`,
		"非法 login_form": `"login_form":"a=1&b={user}"`,
		"非法 interval":   `"interval":"abc"`,
		"越界 interval":   `"interval":"999"`,
		"换行注入":          `"server":"https://x\n[accounts]\n1 = evil|https://x"`,
	}
	for name, field := range cases {
		t.Run(name, func(t *testing.T) {
			data := []byte(`{"schema":1,"kind":"cnal-config","config":{` + field + `},"accounts":[]}`)
			if _, err := ImportBundle(path, data); err == nil {
				t.Fatal("非法配置包应被拒绝")
			}
		})
	}
}

func TestBundleOldAccountsOnly(t *testing.T) {
	dstCreds := &bundleCreds{}
	injectBundleCreds(t, dstCreds)
	path := bundleTestIni(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// 旧 import-credentials.json：没有 kind/schema，只有 accounts。
	data := []byte(`{"accounts":[{"user":"olduser","pass":"OldSecret!","server":"https://portal.example.edu"}]}`)
	summary, err := ImportBundle(path, data)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ConfigKeys != 0 || summary.Accounts != 1 {
		t.Fatalf("旧格式摘要异常: %+v", summary)
	}
	if got, _ := dstCreds.Load("olduser"); got != "OldSecret!" {
		t.Fatalf("旧格式密码未导入: %q", got)
	}
	after, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(after), "server = https://portal.example.edu") {
		t.Fatalf("旧格式不应覆盖配置: after=%s err=%v", after, err)
	}
	if string(before) == string(after) {
		t.Fatal("历史账号段应被追加，ini 不应完全不变")
	}
}

func TestBundleErrorNeverLeaksPassword(t *testing.T) {
	injectBundleCreds(t, &bundleCreds{})
	path := bundleTestIni(t)
	data := []byte(`{"schema":1,"kind":"cnal-config","config":{"server":"https://x"},` +
		`"accounts":[{"user":"u","pass":"TopSecret123","server":"https://x"}]}`)
	// 让 Save 失败，错误文案必须可读且不含密码。
	SetCredentialSource(&bundleFailSave{})
	t.Cleanup(func() { SetCredentialSource(nil) })
	_, err := ImportBundle(path, data)
	if err == nil {
		t.Fatal("保存失败应报错")
	}
	if strings.Contains(err.Error(), "TopSecret123") {
		t.Fatalf("错误泄露密码: %v", err)
	}
	if !strings.Contains(err.Error(), "配置已写入") || !strings.Contains(err.Error(), "u") {
		t.Fatalf("错误未说明半写状态: %v", err)
	}
}

type bundleFailSave struct{}

func (*bundleFailSave) Load(string) (string, error)         { return "", errors.New("无") }
func (*bundleFailSave) LoadLegacy() (string, string, error) { return "", "", errors.New("无") }
func (*bundleFailSave) Save(string, string) error           { return errors.New("keystore 写入失败") }

func TestStripPhysicalConfig(t *testing.T) {
	dir := t.TempDir()
	ini := filepath.Join(dir, "config.ini")
	content := "[keeper]\nusername = user1\nserver = https://portal.example\ncampus_dns = 10.129.17.10\n" +
		"v6_peer = 1::2\nnet_mode = auto\nbind_ip = 10.0.0.5\nfree_windows = 23:00-06:00\n\n[response]\nsuccess_marks = 成功\n"
	if err := os.WriteFile(ini, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := StripPhysicalConfig(ini); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(ini)
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	// 物理参数被清空。
	for _, k := range []string{"campus_dns", "v6_peer", "net_mode", "bind_ip"} {
		if strings.Contains(s, k+" = 10") || strings.Contains(s, k+" = 1::") ||
			strings.Contains(s, k+" = auto") {
			t.Fatalf("物理参数 %s 未清空:\n%s", k, s)
		}
	}
	// 账号/门户/时段/词表保留。
	for _, keep := range []string{"username = user1", "server = https://portal.example",
		"free_windows = 23:00-06:00", "success_marks = 成功"} {
		if !strings.Contains(s, keep) {
			t.Fatalf("迁移应保留 %q，却丢了:\n%s", keep, s)
		}
	}
}
