package keeper

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// 2026-12-10 事故的第三环：门户回「用户名或密码错误」，用户以为密码错了。
//
// 但门户在同一时段也回过「用户user1被冻结，冻结剩余60s」——同一账号、
// 同一凭据，17 分钟前（14:06:37）还登录成功过（门户确认 v4 已归 user1）。
// 项目自己的实测记录也早就钉死了这一点（android-a1-a5-result-2026-11-22
// §D6）：「用户名或密码错误」在多次失败场景下成因不可辨，同一密码 15:07
// 又登录成功；候选成因含门户瞬时限制、会话表抖动——**都不是密码**。
//
// 行为契约：
//   - 门户回含糊的凭据错误时，状态文案必须说「账号被门户拒绝」，
//     **不得**断言是密码错（否则用户去改密码，改完还是不通）；
//   - 同一凭据刚刚成功过又失败 → 文案必须点明「不是密码问题」；
//   - 门户明确说冻结 → 文案必须点明冻结及其余设备也会受影响。
//
// 判据归属：文案在 keeper 层产出（daemon_login 的拒绝分支），因为
// 「刚成功过」这个事实只有内核知道（app 层看不到登录成功历史）。

// credentialRejectHarness 造一台守护：登录可切换成功/失败。
func credentialRejectHarness(clk *time.Time, loginErr error,
	attempts *int) *Daemon {
	d := NewDaemon("")
	d.Now = func() time.Time { return *clk }
	d.ProbeOnline = func() bool { return true }
	d.PortalAlive = func() bool { return true }
	d.FetchFlux = func() (map[string]string, error) { return map[string]string{}, nil }
	d.Login = func() (string, error) {
		*attempts++
		if loginErr != nil {
			return "", loginErr
		}
		return `{"success":true}`, nil
	}
	return d
}

// 行为：门户回「用户名或密码错误」时，状态文案不得断言是密码错——
// 必须说「账号被门户拒绝」并给出可执行的下一步。
func TestCredentialRejectionDoesNotBlamePassword(t *testing.T) {
	clk := time.Unix(0, 0)
	var attempts int
	d := credentialRejectHarness(&clk, errors.New("登录未受理: 用户名或密码错误"), &attempts)

	d.Tick()                        // flux miss=1（防抖）
	clk = clk.Add(61 * time.Second) // 越过 60s 会话探针节流
	d.Tick()                        // miss=2 → 判死 → 登录被拒

	if d.State != StateRejected {
		t.Fatalf("登录被拒应显示 rejected，实际 %v/%v", d.State, d.Detail)
	}
	// 判据是「是否断言是密码错」，不是「是否提到密码二字」——文案应当
	// 提到密码（好让人排除它），但必须说「不能据此断定」。
	if strings.Contains(d.Detail, "密码错") && !strings.Contains(d.Detail, "不能据此断定") &&
		!strings.Contains(d.Detail, "不是密码") {
		t.Errorf("门户的含糊文案不得被断言成密码错——用户会据此去改密码（实际是账号被拒）：%q", d.Detail)
	}
	if !strings.Contains(d.Detail, "账号") {
		t.Errorf("文案必须点明是账号被门户拒绝，实际 %q", d.Detail)
	}
	if !strings.Contains(d.Detail, "不能据此断定") && !strings.Contains(d.Detail, "不是密码") {
		t.Errorf("文案必须明说「不能据此断定是密码」，实际 %q", d.Detail)
	}
}

// 行为：同一凭据刚成功过又失败 → 状态文案必须点明「不是密码问题」。
// 依据：同一凭据 17 分钟前刚被门户接受过（真机 14:06:37 → 14:23:17），
// 密码没变 → 失败原因不可能是密码。
func TestRecentSuccessRulesOutPasswordError(t *testing.T) {
	clk := time.Unix(0, 0)
	var attempts int
	loginErr := error(nil)
	d := credentialRejectHarness(&clk, nil, &attempts)
	d.Login = func() (string, error) {
		attempts++
		if loginErr != nil {
			return "", loginErr
		}
		return `{"success":true}`, nil
	}

	// 第一段：登录成功一次（凭据被门户接受）。
	d.Tick()
	clk = clk.Add(61 * time.Second)
	d.Tick()
	if attempts != 1 {
		t.Fatalf("前置：应成功登录 1 次，实际 %d", attempts)
	}

	// 第二段：同一凭据再登录，门户回含糊的凭据错误。
	loginErr = errors.New("登录未受理: 用户名或密码错误")
	clk = clk.Add(61 * time.Second)
	d.Tick() // 判死 → 登录失败

	if !strings.Contains(d.Detail, "密码") {
		t.Errorf("文案必须提到密码这一可能性（好让人排除它），实际 %q", d.Detail)
	}
	if !strings.Contains(d.Detail, "不是密码") && !strings.Contains(d.Detail, "非密码") {
		t.Errorf("同一凭据刚成功过，文案必须点明「不是密码问题」，实际 %q", d.Detail)
	}
}

// 行为：门户明确说冻结时，文案必须点明冻结，并说明这是**账号级**的
// （同账号的其它设备也会一起失效）——用户据此才知道手机为什么也没网。
func TestFrozenRejectionExplainsAccountScope(t *testing.T) {
	clk := time.Unix(0, 0)
	var attempts int
	d := credentialRejectHarness(&clk,
		errors.New("登录未受理: 用户user1被冻结，冻结剩余60s"), &attempts)

	d.Tick()
	clk = clk.Add(61 * time.Second)
	d.Tick()

	if !strings.Contains(d.Detail, "冻结") {
		t.Errorf("文案必须点明冻结，实际 %q", d.Detail)
	}
	if !strings.Contains(d.Detail, "设备") && !strings.Contains(d.Detail, "其它") {
		t.Errorf("文案必须说明冻结是账号级的（其它设备也会受影响），实际 %q", d.Detail)
	}
}
