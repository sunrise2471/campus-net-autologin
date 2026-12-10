package app

import (
	"strings"
	"testing"
	"time"

	"cnal/internal/keeper"
)

// 2026-12-10 事故的第四环：自动纠正（切回配置账号）是**破坏性**动作——
// 它会注销旧会话再重登。而「门户在线账号 ≠ 配置账号」这个前提在多设备
// 场景下不一定意味着本机挂错了：另一台设备用别的账号登录同一出口时，
// 读数会变。自动纠正在那种场景下会去注销别人正在用的会话。
//
// 所以它必须**可控**：默认关（用户显式开），关掉时归属不符只报状态。
//
// 行为契约：
//   - ini 键 auto_account_correct，缺省 false；
//   - 关闭时：归属不符 → 报状态，**不**触发任何切号/注销动作；
//   - 开启时：维持 12-09 的自动纠正行为（但受 Slice 1/2 的闸门约束）。
//
// 用户诉求原文（2026-12-10）：「哪怕完全不用电脑端和手机端的守护产品，
// 都可以正常使用校园网不会出现这种恶心人的情况」——守护不能成为断网的原因。

// 行为：键缺省 → auto_account_correct 默认 false（不自动动网络）。
func TestConfigAutoAccountCorrectDefaultOff(t *testing.T) {
	c, err := loadDaemonConfig(writeTmpIni(t,
		"[keeper]\nserver = https://x\ncampus_dns = 10.0.0.1\nlogin_path = /a\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.AutoAccountCorrect {
		t.Error("auto_account_correct 缺省必须为 false（自动纠正会注销会话，默认不该动网络）")
	}
}

// 行为：显式 true/false 如实读取；非法值在启动时报错（静默回落会让用户
// 以为开关生效了）。
func TestConfigAutoAccountCorrectOverride(t *testing.T) {
	base := "[keeper]\nserver = https://x\nlogin_path = /a\n"
	c, err := loadDaemonConfig(writeTmpIni(t, base+"auto_account_correct = true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !c.AutoAccountCorrect {
		t.Error("auto_account_correct = true 应如实生效")
	}
	c, err = loadDaemonConfig(writeTmpIni(t, base+"auto_account_correct = false\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.AutoAccountCorrect {
		t.Error("auto_account_correct = false 应如实生效")
	}
	c, err = loadDaemonConfig(writeTmpIni(t, base+"auto_account_correct = maybe\n"))
	if err == nil {
		t.Error("非法值必须在启动时报错——静默回落会让用户以为开关生效了")
	}
}

// 行为（核心）：关闭自动纠正时，归属不符**只报状态**，不触发切号回调
// （回调会注销会话再重登 = 破坏性动作）。
func TestAutoAccountCorrectOffOnlyReportsMismatch(t *testing.T) {
	clk := time.Unix(0, 0)
	owner := "user3"
	mismatchCalls := 0
	d := keeper.NewDaemon("")
	d.Now = func() time.Time { return clk }
	d.ProbeOnline = func() bool { return true }
	d.PortalAlive = func() bool { return true }
	d.ConfiguredAccount = func() string { return "user1" }
	d.SessionAlive = func() (keeper.SessionState, error) {
		return keeper.SessionState{Alive: true, Owner: owner}, nil
	}
	d.OnAccountMismatch = func(string) { mismatchCalls++ }

	// 关闭自动纠正：内核只报状态。
	d.SetAutoAccountCorrect(false)
	d.Tick()

	if mismatchCalls != 0 {
		t.Errorf("关闭自动纠正时不得触发切号回调（它会注销会话），实际 %d 次", mismatchCalls)
	}
	if h := d.Health(); h.Reason != "account_mismatch" {
		t.Errorf("仍应报 account_mismatch 让用户知道归属不对，实际 %q", h.Reason)
	}
	if !strings.Contains(d.Detail, "user3") || !strings.Contains(d.Detail, "user1") {
		t.Errorf("详情必须点名两个账号，实际 %q", d.Detail)
	}

	// 开启自动纠正：恢复 12-09 行为。
	d.SetAutoAccountCorrect(true)
	clk = clk.Add(61 * time.Second)
	d.Tick()
	if mismatchCalls != 1 {
		t.Errorf("开启后应触发一次自动纠正，实际 %d 次", mismatchCalls)
	}
}

// 行为：关闭时详情必须提示可手动切换（用户得有出路）。
func TestAutoAccountCorrectOffTellsUserHowToAct(t *testing.T) {
	clk := time.Unix(0, 0)
	owner := "user3"
	d := keeper.NewDaemon("")
	d.Now = func() time.Time { return clk }
	d.ProbeOnline = func() bool { return true }
	d.PortalAlive = func() bool { return true }
	d.ConfiguredAccount = func() string { return "user1" }
	d.SessionAlive = func() (keeper.SessionState, error) {
		return keeper.SessionState{Alive: true, Owner: owner}, nil
	}
	d.SetAutoAccountCorrect(false)
	d.Tick()

	if !strings.Contains(d.Detail, "手动") {
		t.Errorf("关闭自动纠正时详情必须告诉用户可手动切换账号，实际 %q", d.Detail)
	}
}
