package keeper

import (
	"strings"
	"testing"
	"time"
)

// 2026-12-09 事故：配置 username=user3，但电脑 v4 会话在门户 online_check
// 返回 {"online":1,"username":"user1"}。SessionAlive 只回 bool 把 username
// 丢了，守护认定「在线」就永不切账号，电脑静默挂在错误账号上直到流量超额。
//
// 行为契约：会话真值必须带归属；在线账号非空且 != 配置账号 → account_mismatch
// 状态 + 至多每个退避窗口一次自动纠正回调；owner 未知/为空绝不误判。

// accountDaemon 造一台账号归属场景的守护：L1 绿、门户可达，会话读数由
// alive 闭包给出，配置账号固定 want。
//
// 自动纠正开关**显式打开**：本文件测的是纠正机制本身（退避窗口、哨兵
// 复核、归属判定），机制要不要默认启用是另一件事（默认关，见
// daemon_account_freeze_test.go 与 app 层的 auto_account_correct 开关）。
func accountDaemon(clk *time.Time, want string, alive func() SessionState) *Daemon {
	d := NewDaemon("")
	d.Now = func() time.Time { return *clk }
	d.ProbeOnline = func() bool { return true }
	d.PortalAlive = func() bool { return true }
	d.ConfiguredAccount = func() string { return want }
	d.SessionAlive = func() (SessionState, error) { return alive(), nil }
	d.SetAutoAccountCorrect(true)
	return d
}

// 行为：owner 不匹配 → Reason=account_mismatch，Detail 点名两个账号，
// 回调恰好一次；持续不符按 15 分钟退避重试；owner 变正确后状态清除。
func TestAccountMismatchFiresOnceAndClearsWhenOwnerCorrected(t *testing.T) {
	clk := time.Unix(0, 0)
	owner := "user1"
	calls := 0
	d := accountDaemon(&clk, "user3", func() SessionState {
		return SessionState{Alive: true, Owner: owner}
	})
	var got []string
	d.OnAccountMismatch = func(onlineUser string) {
		calls++
		got = append(got, onlineUser)
	}

	d.Tick()
	if calls != 1 {
		t.Fatalf("账号不符应立即触发一次自动纠正，实际 %d 次", calls)
	}
	if len(got) != 1 || got[0] != "user1" {
		t.Fatalf("回调必须带门户在线账号，实际 %v", got)
	}
	if d.State != StateOnline {
		t.Fatalf("会话活着应报在线态（问题在归属），实际 %v/%v", d.State, d.Detail)
	}
	if h := d.Health(); h.Reason != "account_mismatch" {
		t.Errorf("Reason 应为 account_mismatch，实际 %q", h.Reason)
	}
	if !strings.Contains(d.Detail, "在线账号 user1 / 当前配置 user3") {
		t.Errorf("Detail 必须点名两个账号，实际 %q", d.Detail)
	}
	if d.OnlineUser() != "user1" {
		t.Errorf("OnlineUser 应透出门户读数，实际 %q", d.OnlineUser())
	}

	// 60s 后同一 mismatch 再核实：退避窗口内不得重复触发（不能每拍切账号）。
	clk = clk.Add(61 * time.Second)
	d.Tick()
	if calls != 1 {
		t.Fatalf("退避窗口内不得重复触发自动纠正，实际 %d 次", calls)
	}
	// 15 分钟退避到期后允许重试一次（失败不能永远不试）。
	clk = clk.Add(accountMismatchBackoff + time.Second)
	d.Tick()
	if calls != 2 {
		t.Fatalf("退避到期应重试一次，实际 %d 次", calls)
	}

	// owner 变正确：下一拍必须清 mismatch 状态（自动纠正成功的收敛判据）。
	owner = "user3"
	clk = clk.Add(61 * time.Second)
	d.Tick()
	if h := d.Health(); h.Reason == "account_mismatch" {
		t.Errorf("owner 已正确仍报 account_mismatch，实际 %v/%q", h.Reason, d.Detail)
	}
	if strings.Contains(d.Detail, "在线账号") {
		t.Errorf("mismatch 清除后 Detail 不得残留旧账，实际 %q", d.Detail)
	}
	if calls != 2 {
		t.Errorf("owner 变正确不得再触发纠正，实际 %d 次", calls)
	}
	if d.OnlineUser() != "user3" {
		t.Errorf("OnlineUser 应更新为当前账号，实际 %q", d.OnlineUser())
	}
}

// 行为（2026-12-10 凌晨事故）：免认证窗口内门户不维护真实会话，online_check
// 可能把 username 填成 IP 或残留旧账号。窗口内登录也不被受理
//（Task 'NOAUTH:*' not taken）——此时绝不能报账号不符，更不能触发自动切账号
//（旧实现因此误报 6 小时，并在窗口内踢出一次无效切账号）。
func TestAccountMismatchSuppressedInFreeWindow(t *testing.T) {
	clk := time.Unix(0, 0)
	calls := 0
	d := accountDaemon(&clk, "user3", func() SessionState {
		return SessionState{Alive: true, Owner: "user1"}
	})
	d.FreeWindows = ParseFreeWindows("00:00-24:00") // 测试窗口覆盖整拍
	d.OnAccountMismatch = func(string) { calls++ }

	d.Tick()
	if calls != 0 {
		t.Fatalf("免认证窗口内不得触发自动纠正，实际 %d 次", calls)
	}
	if h := d.Health(); h.Reason == "account_mismatch" {
		t.Errorf("免认证窗口内不得报 account_mismatch，实际 %v/%q", h.Reason, d.Detail)
	}
	if d.OnlineUser() != "" {
		t.Errorf("窗口内归属读数不可信，OnlineUser 应为空，实际 %q", d.OnlineUser())
	}
	// 窗口结束后的判定不受影响：同一读数应恢复报不符并触发一次纠正。
	d.FreeWindows = nil
	clk = clk.Add(61 * time.Second)
	d.Tick()
	if calls != 1 {
		t.Fatalf("窗口结束后应恢复账号归属判定，实际 %d 次", calls)
	}
	if h := d.Health(); h.Reason != "account_mismatch" {
		t.Errorf("窗口结束后应报 account_mismatch，实际 %q", h.Reason)
	}
}

// 行为：owner 与配置账号一致 → 不产生 mismatch 状态、不触发回调。
func TestAccountMatchNoMismatchStateOrCallback(t *testing.T) {
	clk := time.Unix(0, 0)
	calls := 0
	d := accountDaemon(&clk, "user3", func() SessionState {
		return SessionState{Alive: true, Owner: "user3"}
	})
	d.OnAccountMismatch = func(string) { calls++ }

	d.Tick()
	if calls != 0 {
		t.Fatalf("账号一致不得触发回调，实际 %d 次", calls)
	}
	if h := d.Health(); h.Reason == "account_mismatch" {
		t.Errorf("账号一致不得报 account_mismatch，实际 %q", h.Reason)
	}
	if strings.Contains(d.Detail, "在线账号") {
		t.Errorf("账号一致时 Detail 不应出现归属告警，实际 %q", d.Detail)
	}
	if d.OnlineUser() != "user3" {
		t.Errorf("OnlineUser 应记录门户读数，实际 %q", d.OnlineUser())
	}
}

// 行为：owner 为空（未知）→ 保持现有在线行为，绝不误判账号不符。
func TestAccountOwnerEmptyKeepsExistingBehavior(t *testing.T) {
	clk := time.Unix(0, 0)
	calls := 0
	d := accountDaemon(&clk, "user3", func() SessionState {
		return SessionState{Alive: true} // 旧门户/异常响应：没有 username
	})
	d.OnAccountMismatch = func(string) { calls++ }

	d.Tick()
	if calls != 0 {
		t.Fatalf("owner 未知不得触发自动纠正（绝不误判），实际 %d 次", calls)
	}
	if h := d.Health(); h.Reason == "account_mismatch" {
		t.Errorf("owner 未知不得报 account_mismatch，实际 %q", h.Reason)
	}
	if d.State != StateOnline {
		t.Errorf("会话在线应保持在线态，实际 %v/%v", d.State, d.Detail)
	}
	if d.OnlineUser() != "" {
		t.Errorf("owner 未知时 OnlineUser 应为空，实际 %q", d.OnlineUser())
	}
}

// 行为：配置账号为空（未知）→ 不判 mismatch，不触发回调（旧装配零影响）。
func TestAccountConfigUnknownNoMismatch(t *testing.T) {
	clk := time.Unix(0, 0)
	calls := 0
	d := accountDaemon(&clk, "", func() SessionState {
		return SessionState{Alive: true, Owner: "user1"}
	})
	d.OnAccountMismatch = func(string) { calls++ }

	d.Tick()
	if calls != 0 {
		t.Fatalf("配置账号未知不得触发回调，实际 %d 次", calls)
	}
	if h := d.Health(); h.Reason == "account_mismatch" {
		t.Errorf("配置账号未知不得报 account_mismatch，实际 %q", h.Reason)
	}
}

// 行为：没有自动纠正回调（旧接线/用户关闭动作缝）→ 状态仍必须点名两个账号
// 并给出可操作提示（手动切换账号），且不得反复产生动作。
func TestAccountMismatchWithoutCallbackReportsManualHint(t *testing.T) {
	clk := time.Unix(0, 0)
	d := accountDaemon(&clk, "user3", func() SessionState {
		return SessionState{Alive: true, Owner: "user1"}
	})
	// 回调 nil：只报状态。

	d.Tick()
	h := d.Health()
	if h.Reason != "account_mismatch" {
		t.Fatalf("Reason 应为 account_mismatch，实际 %q", h.Reason)
	}
	if !strings.Contains(d.Detail, "在线账号 user1 / 当前配置 user3") {
		t.Errorf("Detail 必须点名两个账号，实际 %q", d.Detail)
	}
	if !strings.Contains(d.Detail, "手动切换账号") {
		t.Errorf("缺少回调时必须提示手动切换账号，实际 %q", d.Detail)
	}
	// 反复核实只更新状态，不得改变判定（没有可循环的动作）。
	for i := 0; i < 3; i++ {
		clk = clk.Add(61 * time.Second)
		d.Tick()
		if d.State != StateOnline || d.Health().Reason != "account_mismatch" {
			t.Fatalf("第 %d 拍状态漂移：%v/%v", i+2, d.State, d.Detail)
		}
	}
}

// 行为：mismatch 清除后再次不符 = 新事件，退避窗口重新起算（不能因为上一轮
// 失败过就压住新账号的纠正）。
func TestAccountMismatchNewEpisodeResetsBackoff(t *testing.T) {
	clk := time.Unix(0, 0)
	owner := "user1"
	calls := 0
	d := accountDaemon(&clk, "user3", func() SessionState {
		return SessionState{Alive: true, Owner: owner}
	})
	d.OnAccountMismatch = func(string) { calls++ }

	d.Tick() // 事件 1 → 1 次
	owner = "user3"
	clk = clk.Add(61 * time.Second)
	d.Tick() // 纠正成功，清状态
	owner = "user1"
	clk = clk.Add(61 * time.Second) // 远未到 15 分钟退避
	d.Tick()                        // 新事件应立即纠正
	if calls != 2 {
		t.Fatalf("新 mismatch 事件应重新起算退避并立即触发，实际 %d 次", calls)
	}
}

// 行为（事故当晚的 t37 形态）：判死→重登→门户答「已在线」→哨兵复核发现
// 会话活着但归旧账号。必须报 account_mismatch（点名两个账号）并触发一次
// 自动纠正，不能像旧实现那样只说「复核本 IP 会话在线」。
func TestAlreadyOnlineSentinelDetectsWrongOwner(t *testing.T) {
	clk := time.Unix(0, 0)
	probeCalls := 0
	calls := 0
	d := NewDaemon("")
	d.Now = func() time.Time { return clk }
	d.ProbeOnline = func() bool { return true }
	d.PortalAlive = func() bool { return true }
	d.ConfiguredAccount = func() string { return "user3" }
	// 第 1 次（会话探针）答死判死；第 2 次（哨兵复核）答活但归旧账号。
	d.SessionAlive = func() (SessionState, error) {
		probeCalls++
		if probeCalls == 1 {
			return SessionState{}, nil
		}
		return SessionState{Alive: true, Owner: "user1"}, nil
	}
	d.Login = func() (string, error) { return "您已在线，请勿再次认证", nil }
	d.OnAccountMismatch = func(string) { calls++ }
	d.SetAutoAccountCorrect(true) // 本测试测哨兵复核发现错账号的纠正路径

	d.Tick()
	if calls != 1 {
		t.Fatalf("哨兵发现错误账号应触发一次自动纠正，实际 %d 次", calls)
	}
	if h := d.Health(); h.Reason != "account_mismatch" {
		t.Fatalf("Reason 应为 account_mismatch，实际 %q（%v/%v）", h.Reason, d.State, d.Detail)
	}
	if !strings.Contains(d.Detail, "在线账号 user1 / 当前配置 user3") {
		t.Errorf("Detail 必须点名两个账号，实际 %q", d.Detail)
	}
	if strings.Contains(d.Detail, "复核本 IP 会话在线") {
		t.Errorf("归错账号时不得复用「复核在线」的健康文案，实际 %q", d.Detail)
	}
}

// 行为：RequestSessionCheck 作废 60s 节流——源变化/切账号后必须立即重核
// 归属，不能拿旧源的读数继续报 60 秒。
func TestRequestSessionCheckBypassesThrottle(t *testing.T) {
	clk := time.Unix(0, 0)
	probes := 0
	d := accountDaemon(&clk, "user3", func() SessionState {
		probes++
		return SessionState{Alive: true, Owner: "user3"}
	})

	d.Tick() // probe #1
	clk = clk.Add(time.Second)
	d.Tick() // 节流内
	if probes != 1 {
		t.Fatalf("60s 节流内不应重复探测，实际 %d 次", probes)
	}
	d.RequestSessionCheck()
	clk = clk.Add(time.Second)
	d.Tick() // 请求后立即探测
	if probes != 2 {
		t.Fatalf("RequestSessionCheck 后应作废节流立即重核，实际 %d 次", probes)
	}
	// 请求是一次性的：消费后恢复正常节流。
	clk = clk.Add(time.Second)
	d.Tick()
	if probes != 2 {
		t.Fatalf("请求应只生效一次，实际 %d 次", probes)
	}
}

// 行为：account_mismatch 优先于 fake_online——两个问题并存时先报更该纠正
// 的账号归属（在线是谁 vs 出口被谁控）。
func TestAccountMismatchReasonOutranksFakeOnline(t *testing.T) {
	clk := time.Unix(0, 0)
	d := NewDaemon("")
	d.Now = func() time.Time { return clk }
	d.ProbeOnline = func() bool { return false } // 锚点红
	d.PortalAlive = func() bool { return true }
	d.ConfiguredAccount = func() string { return "user3" }
	d.SessionAlive = func() (SessionState, error) {
		return SessionState{Alive: true, Owner: "user1"}, nil
	}
	d.UserPath = func() PathReading {
		return PathReading{OK: false, Known: true}
	}
	d.OnAccountMismatch = func(string) {}

	// L1 红拍持续 10 分钟：fake_online 的组合条件成立，但账号不符更优先。
	for i := 0; i < 11; i++ {
		d.Tick()
		clk = clk.Add(time.Minute)
	}
	if h := d.Health(); h.Reason != "account_mismatch" {
		t.Errorf("account_mismatch 应优先于 fake_online，实际 %q", h.Reason)
	}
}

func TestOwnerTrimSpaceMismatch(t *testing.T) {
	d := NewDaemon("")
	d.ConfiguredAccount = func() string { return "user3" }
	d.observeSession(d.Now(), SessionState{Alive: true, Owner: " user3 "})
	if d.OnlineUser() != "user3" {
		t.Fatalf("owner 未 trim：期望 user3，得 %q", d.OnlineUser())
	}
}
