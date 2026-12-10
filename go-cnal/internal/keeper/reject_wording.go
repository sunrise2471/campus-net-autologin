package keeper

import (
	"fmt"
	"strings"
	"time"
)

// 拒绝文案的解读层（2026-12-10 事故第三环）。
//
// 门户的拒绝原文常常**含糊**：真机同一账号 user1 在 14:06:37 登录成功、
// 14:23:17 回「用户名或密码错误」、14:24:06 回「用户user1被冻结，冻结剩余60s」。
// 同一凭据 17 分钟内从「被接受」变成「密码错」——密码没变，所以那句
// 「密码错」不可能是在说密码。
//
// 项目自己的实测记录早就钉死了这一点（android-a1-a5-result-2026-11-22 §D6）：
// 「用户名或密码错误」在多次失败场景下成因不可辨，同一密码 15:07 又登录成功；
// 候选成因含门户瞬时限制、会话表抖动——都不是密码。
//
// 所以：**不得**把门户的含糊文案原样断言成「密码错」甩给用户。用户据此去
// 改密码，改完还是不通——这是 2026-12-10 用户原话「根本就没错」的由来。
//
// 本模块的职责：把门户原文翻译成「发生了什么 + 接下来怎么办」。
// 判定纪律：
//   - 只在**有证据**时才排除密码（同一凭据刚成功过）；
//   - 门户明说冻结 → 点明冻结，并说明是**账号级**的（同账号其它设备一起失效）；
//   - 证据不足 → 如实说「门户未说明具体原因」，列出可能项，不替门户下结论。

// credentialErrorMarks 门户含糊的凭据错误措辞（真机原文形态）。
// 门户在多种成因下都回这一句：密码确实错、账号被限频、账号在别处已登录、
// 会话表抖动——**同一句话覆盖多种成因**。
var credentialErrorMarks = []string{
	"用户名或密码错误",
	"密码错误",
	"密码不正确",
	"用户名或密码不正确",
}

// credentialRejectHit 该原文是否是门户的含糊凭据错误。
func credentialRejectHit(msg string) bool {
	for _, m := range credentialErrorMarks {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

// recentAuthWindow 「同一凭据刚成功过」的判定窗口。
//
// 取 30 分钟：覆盖真机形态（17 分钟内从成功到失败），又不至于把
// 一天前的一次成功当成「现在密码肯定没错」。
const recentAuthWindow = 30 * time.Minute

// rejectDetail 解读一次登录拒绝，给出用户能行动的一句话。
//
// 参数：
//   - msg    门户原文（含判定器前缀，如「登录未受理: 用户名或密码错误」）；
//   - frozen 门户是否明说冻结；
//   - lastOK 上次登录被门户接受的时刻（零值 = 从没有过）；
//   - now   当前时刻。
//
// 返回给用户看的文案。**不**替门户断言「密码错」。
func rejectDetail(msg string, frozen bool, lastOK, now time.Time) string {
	// 冻结：门户明说了，且这是账号级状态——同账号的其它设备也会一起失效。
	// 不说清楚，用户只会以为是这台电脑坏了（真机：电脑断、手机也断，两边都困惑）。
	if frozen {
		return fmt.Sprintf("账号被门户限频冻结：%s；冻结是账号级的，同账号的其它设备（手机等）会一起失效"+
			"——请等待冻结自动解除，别反复重登，也别去改密码", msg)
	}
	// 含糊的凭据错误：先看有没有证据排除密码。
	if credentialRejectHit(msg) {
		if !lastOK.IsZero() && now.Sub(lastOK) <= recentAuthWindow {
			return fmt.Sprintf("账号被门户拒绝（原文：%s）；但同一凭据 %s 前刚被门户接受过，"+
				"所以这不是密码问题——更可能是账号被限频、账号在别处已登录，或门户会话表抖动"+
				"；先别改密码，等一会儿自动重试", msg, roundDur(now.Sub(lastOK)))
		}
		return fmt.Sprintf("账号被门户拒绝（原文：%s）；门户对多种原因都回这一句（密码错、"+
			"账号被限频、账号在别处已登录都会这样说），不能据此断定是密码——"+
			"若密码确实没改过，优先怀疑限频或别处登录", msg)
	}
	// 其余拒绝：原文透传（冻结类已在上面单独处理）。
	return msg
}

// roundDur 把时长说成「约 N 分钟」这种能读的说法。
func roundDur(d time.Duration) string {
	if d < time.Minute {
		return "不到 1 分钟"
	}
	m := int(d.Round(time.Minute).Minutes())
	if m <= 1 {
		return "约 1 分钟"
	}
	return fmt.Sprintf("约 %d 分钟", m)
}

// AccountFrozen 账号级冻结闸门是否仍在生效（门户限频冻结期间）。
//
// 冻结是**账号**级的：门户拒的是账号，不是某台设备、某条通道。所以冻结
// 期间连同账号的其它设备一起失效——2026-12-10 事故里电脑被冻结，手机
// 跟着断网，两边都以为是「密码错了」。
//
// 谁来读：① 自动纠正路径（observeSession）——冻结期内不得再切号，重试
// 只会把冻结窗口撞得越来越深；② 面板/托盘——把「账号被冻结」与「密码错」
// 区分开，别误导用户去改密码。
func (d *Daemon) AccountFrozen() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.Now().Before(d.frozenUntil)
}

// NoteAccountRejection 记一次**非主链路**的账号级拒绝（归属纠正路径的
// 认证失败走这里），并据此建立账号级冻结闸门。
//
// 为什么需要它：主链路的冻结闸在 loginFailed 里建立，但归属纠正路径
// （切号）是**独立通路**——它的失败原先不通知内核，于是冻结期内守护
// 仍按 15 分钟周期重试切号（真机 2026-12-10：14:24:06 报冻结，
// 14:24:25 又撞一次，冻结从 60s 变成 42s 越来越深）。
//
// 只认冻结类文案：普通拒绝（密码错、限频）不建冻结闸——它们的退避
// 由各自的路径负责。
func (d *Daemon) NoteAccountRejection(msg string) {
	frozen, wait := freezeWait(msg, d.marks, d.rejectBackoff)
	if !frozen {
		return
	}
	now := d.Now()
	d.mu.Lock()
	d.frozenUntil = now.Add(wait)
	d.rejectUntil = now.Add(wait)
	d.mu.Unlock()
	d.setState(StateRejected, "账号被门户限频冻结："+msg)
}
