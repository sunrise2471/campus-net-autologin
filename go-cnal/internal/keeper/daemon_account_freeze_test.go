package keeper

import (
	"errors"

	"testing"
	"time"
)

// 2026-12-10 事故的第二环：门户对**账号**限频冻结后，自动纠正路径
// 仍在按 15 分钟周期重试切号——而冻结是账号级的：
//
//	14:24:06 切换账号 user1: 登录未受理: 用户user1被冻结，冻结剩余60s
//	14:24:18 门户在线账号又变成 user2（另一台设备又登了一次）
//	14:24:25 自动登录尝试 → 冻结剩余42s（又深了一层）
//
// 冻结期间反复重试只会让冻结窗口越来越长、且让同账号的其它设备一起失效。
//
// 行为契约：
//   - 门户报冻结时，守护进入**账号级冻结闸门**（与主链路同一份）；
//   - 冻结期内不得再触发自动纠正回调（不切号、不注销任何会话）；
//   - 冻结闸门到期后才允许重试。
//
// 漏洞在哪：主链路的冻结闸（frozenUntil）在 loginFailed 里设置，但
// OnAccountMismatch 回调是**独立路径**——它不看冻结闸门。这就是凌晨 27 次
// 无效切号把账号打进冻结、并在冻结期继续重试的通路。

// frozenAccountDaemon 造一台冻结场景的守护：会话活着但归属不符；
// 自动纠正回调里模拟「切号认证报冻结」并把冻结喂给内核（真机 14:24:06
// 的形态：冻结是纠正路径报的，不是主链路报的）；登录请求单独计数。
func frozenAccountDaemon(clk *time.Time, want string, owner *string,
	loginCalls, mismatchCalls *int) *Daemon {
	d := NewDaemon("")
	d.Now = func() time.Time { return *clk }
	d.ProbeOnline = func() bool { return true }
	d.PortalAlive = func() bool { return true }
	d.ConfiguredAccount = func() string { return want }
	d.SessionAlive = func() (SessionState, error) {
		return SessionState{Alive: true, Owner: *owner}, nil
	}
	d.Login = func() (string, error) {
		*loginCalls++
		return "", errors.New(frozenMsg)
	}
	d.OnAccountMismatch = func(string) {
		*mismatchCalls++
		d.NoteAccountRejection(frozenMsg)
	}
	// 自动纠正显式打开：本文件测的是**冻结闸门**对纠正路径的约束，
	// 开关本身的默认与否是另一件事（默认关，见 app 层 auto_account_correct）。
	d.SetAutoAccountCorrect(true)
	return d
}

// frozenMsg 门户的账号级冻结文案（真机原文形态）。
const frozenMsg = "登录未受理: 用户user1被冻结，冻结剩余60s"

// 行为：门户报账号冻结后，守护必须进入冻结闸门；冻结期内不得再触发
// 自动纠正回调，也不得再发登录请求。
func TestAccountFreezeStopsAutoCorrectionUntilExpiry(t *testing.T) {
	clk := time.Unix(0, 0)
	owner := "user3"
	var loginCalls, mismatchCalls int
	d := frozenAccountDaemon(&clk, "user1", &owner, &loginCalls, &mismatchCalls)

	// 第一拍：归属不符 → 触发一次自动纠正。纠正路径内的认证报冻结。
	d.Tick()
	if mismatchCalls != 1 {
		t.Fatalf("归属不符应触发一次自动纠正，实际 %d 次", mismatchCalls)
	}

	// 冻结闸门此刻应已建立。
	if !d.AccountFrozen() {
		t.Error("门户报账号冻结后，守护必须进入冻结闸门（冻结是账号级的）")
	}

	// 冻结期内：不得再触发纠正，也不得再发登录请求。
	// 注意闸门时长：freezeWait 取 max(reject_backoff=600s, 剩余秒数+15s)
	// ——门户只冻结 60s，本地闸门按 600s 走（保守：宁可多等，不可再撞）。
	clk = clk.Add(61 * time.Second)
	owner = "user2" // 归属又变了——正是会诱发重试的典型场景
	d.Tick()
	if mismatchCalls != 1 {
		t.Errorf("冻结期内不得再触发自动纠正，实际 %d 次（重试只会加深冻结）", mismatchCalls)
	}
	if loginCalls > 1 {
		t.Errorf("冻结期内不得再向门户发登录请求，实际 %d 次", loginCalls)
	}

	// 冻结到期后：允许重试一次（冻结不能永远卡住）。
	clk = clk.Add(time.Hour)
	d.Tick()
	if mismatchCalls != 2 {
		t.Errorf("冻结到期后应允许重试一次，实际 %d 次", mismatchCalls)
	}
}

// 行为：冻结闸门的建立不依赖主链路登录失败——归属纠正路径里的认证失败
// 同样要能建立冻结闸门（真机 14:24:06 正是纠正路径报的冻结）。
func TestAccountFreezeRecordedFromCorrectionPath(t *testing.T) {
	clk := time.Unix(0, 0)
	owner := "user3"
	var loginCalls, mismatchCalls int
	d := frozenAccountDaemon(&clk, "user1", &owner, &loginCalls, &mismatchCalls)

	// 纠正回调里模拟「切号认证报冻结」：回调把冻结文案喂给守护。
	d.OnAccountMismatch = func(string) {
		mismatchCalls++
		d.NoteAccountRejection(frozenMsg)
	}
	d.Tick()

	if !d.AccountFrozen() {
		t.Error("纠正路径报的冻结必须建立账号级冻结闸门")
	}
	if d.Health().Reason != "account_frozen" {
		t.Errorf("Reason 应为 account_frozen，实际 %q", d.Health().Reason)
	}
}
