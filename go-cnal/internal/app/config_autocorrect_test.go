package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// auto_account_correct 配置面（2026-12-10 事故修复）：默认**关**，面板可开可关、
// 落 ini 即生效。
//
// 为什么默认关：这个开关决定守护会不会**主动注销会话再重登**。触发它的
// 前提（门户在线账号 ≠ 配置账号）在多设备场景下不成立——另一台设备用别的
// 账号登录同一出口时读数会变，守护就会去注销别人正在用的会话。
// 真机事故：自动纠正连续切号 27 次把账号打进门户反暴力冻结；冻结是账号级
// 的 → 电脑与手机一起断网。

// 行为：面板保存 auto_account_correct 能落进 ini（白名单含该键，否则面板
// 显示保存成功、ini 却没变化——用户重启后发现开关回退）。
func TestAutoAccountCorrectSavesToIni(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cnal.ini")
	orig := "[keeper]\r\nserver = https://portal.example\r\n"
	if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPathCached = p
	if err := updateIniFields(map[string]string{"auto_account_correct": "true"}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "auto_account_correct = true") {
		t.Errorf("auto_account_correct 应被写入 ini:\n%s", string(b))
	}
}

// 行为：落盘后重启读回一致（保存→重载闭环：面板改了不等于生效了）。
func TestAutoAccountCorrectSurvivesReload(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cnal.ini")
	orig := "[keeper]\r\nserver = https://portal.example\r\nlogin_path = /ac_portal/login.php\r\n"
	if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPathCached = p
	if err := updateIniFields(map[string]string{"auto_account_correct": "true"}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	cfg, err := loadDaemonConfig(p)
	if err != nil {
		t.Fatalf("重载配置失败: %v", err)
	}
	if !cfg.AutoAccountCorrect {
		t.Error("落盘后重载必须仍是 true（否则用户重启后开关回退）")
	}
}
