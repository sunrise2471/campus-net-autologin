package keeper

import (
	"fmt"
	"strings"
)

// 账号归属的展示读（2026-12-09 事故）：observeSession 在 daemon_probe.go，
// 这里只放 Health/Snapshot 侧的两条只读辅助——单文件守 2 万字节提交闸。

// accountMismatchOn 账号不符结构化标记（Health Reason 判定用，加锁读）。
func (d *Daemon) accountMismatchOn() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.acctMismatch
}

// accountMismatchDetail 账号不符的状态主句（唯一出处于此）：必须点名
// 「在线账号 A / 当前配置 B」，并给出可操作的出口（自动纠正/手动切换）。
// 不在 mismatch 中返回空串。
func (d *Daemon) accountMismatchDetail() string {
	if !d.accountMismatchOn() {
		return ""
	}
	d.mu.RLock()
	online, tried := d.onlineUser, d.mismatchTried
	d.mu.RUnlock()
	want := ""
	if d.ConfiguredAccount != nil {
		want = strings.TrimSpace(d.ConfiguredAccount())
	}
	base := fmt.Sprintf("在线账号 %s / 当前配置 %s——会话归错账号", online, want)
	if d.OnAccountMismatch == nil {
		return base + "；请手动切换账号（或等待门户会话释放后重连）"
	}
	if !d.AutoAccountCorrectOn() {
		// 自动纠正已关（2026-12-10 事故后的默认）：纠正会注销旧会话再重登，
		// 多设备场景下那会踢掉别人正在用的会话——所以默认不动网络，
		// 由用户显式决定。状态必须说清出路。
		return base + "；自动纠正已关闭（不自动切账号，避免影响其它设备）——可手动切换账号"
	}
	if tried > 0 {
		return base + "；已触发自动切回（失败按 15 分钟退避重试，也可手动切换账号）"
	}
	return base + "；准备自动切回（也可手动切换账号）"
}