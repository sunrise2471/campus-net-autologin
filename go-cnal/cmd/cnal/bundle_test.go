package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnal/internal/app"
)

// CLI 层只验命令接线：flag 解析、默认输出路径、--force、--dry-run 不落盘。
// 配置/凭据的真实往返由 internal/app 的 bundle 测试覆盖。

type cliBundleCreds struct{ data map[string]string }

func (c *cliBundleCreds) Load(u string) (string, error) {
	if p, ok := c.data[u]; ok {
		return p, nil
	}
	return "", os.ErrNotExist
}
func (c *cliBundleCreds) LoadLegacy() (string, string, error) { return "", "", os.ErrNotExist }
func (c *cliBundleCreds) Save(u, p string) error {
	if c.data == nil {
		c.data = map[string]string{}
	}
	c.data[u] = p
	return nil
}

func cliBundleSetup(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.ini")
	ini := strings.Join([]string{
		"[keeper]",
		"server = https://portal.example.edu",
		"login_path = /ac_portal/login.jsp",
		"username = user1",
		"[accounts]",
		"1 = user1|https://portal.example.edu",
	}, "\n") + "\n"
	if err := os.WriteFile(cfg, []byte(ini), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &cliBundleCreds{data: map[string]string{"user1": "CliSecret!"}}
	app.SetCredentialSource(c)
	t.Cleanup(func() { app.SetCredentialSource(nil) })
	return dir, cfg
}

func TestBundleExportCmdDefaultsAndForce(t *testing.T) {
	dir, cfg := cliBundleSetup(t)
	out := filepath.Join(dir, "cnal-config.json")
	if code := runExportCmd([]string{"--config", cfg}); code != exitOK {
		t.Fatalf("导出失败: %d", code)
	}
	data, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(data), "cnal-config") ||
		!strings.Contains(string(data), "CliSecret!") {
		t.Fatalf("默认输出异常: %s err=%v", data, err)
	}
	// 已存在且无 --force：报错，不覆盖。
	if code := runExportCmd([]string{"--config", cfg}); code != exitCfg {
		t.Fatalf("重复导出应报错，实际 %d", code)
	}
	if code := runExportCmd([]string{"--config", cfg, "--force"}); code != exitOK {
		t.Fatalf("--force 应成功，实际 %d", code)
	}
}

func TestBundleImportCmdDryRun(t *testing.T) {
	dir, cfg := cliBundleSetup(t)
	// flags 后置也要能识别（flagsFirst 对 import 的 --dry-run/--from 生效）。
	from := filepath.Join(dir, "cnal-config.json")
	pack := `{"schema":1,"kind":"cnal-config","config":{"server":"https://new.example.edu","login_path":"/login","unknown_key":"x"},` +
		`"current":"user1","accounts":[{"user":"user1","pass":"CliSecret!","server":"https://new.example.edu"}]}`
	if err := os.WriteFile(from, []byte(pack), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if code := runImportCmd([]string{"--config", cfg, "--from", from, "--dry-run"}); code != exitOK {
		t.Fatalf("dry-run 失败: %d", code)
	}
	after, err := os.ReadFile(cfg)
	if err != nil || string(before) != string(after) {
		t.Fatal("dry-run 不应改配置")
	}
	// dry-run 也不存凭据：换一个记录 Save 调用的源，dry-run 后再跑一次
	// 真导入，Save 计数必须为 1（说明第一次没有落凭据）。
	spy := &cliBundleCreds{}
	app.SetCredentialSource(spy)
	if code := runImportCmd([]string{"--config", cfg, "--from", from, "--dry-run"}); code != exitOK {
		t.Fatalf("第二次 dry-run 失败: %d", code)
	}
	if len(spy.data) != 0 {
		t.Fatalf("dry-run 不应存凭据: %+v", spy.data)
	}
	if code := runImportCmd([]string{"--config", cfg, "--from", from}); code != exitOK {
		t.Fatalf("真导入失败: %d", code)
	}
	if _, ok := spy.data["user1"]; !ok {
		t.Fatalf("真导入应存凭据: %+v", spy.data)
	}
}

func TestBundleDispatch(t *testing.T) {
	if code := dispatch([]string{"export"}); code != exitCfg {
		t.Fatalf("export 缺 --config 应配置错误，实际 %d", code)
	}
	if code := dispatch([]string{"import", "--from", "x"}); code != exitCfg {
		t.Fatalf("import 缺 --config 应配置错误，实际 %d", code)
	}
}
