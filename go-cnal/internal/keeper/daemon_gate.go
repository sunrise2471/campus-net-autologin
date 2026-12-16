package keeper

import "time"

// 登录风暴三闸（Python tick 同序：退避先于全局节流）。
//
// 拆出独立文件（2026-12-10 事故修复时 daemon.go 触到 2 万字节提交闸）——
// 语义归属见 daemon.go 尾注。三闸各自的作用：
//
//	退避闸（rejectUntil）  上次登录没修好问题 → 暂停重连；
//	冻结闸（frozenUntil）  门户限频冻结 → 账号级状态，暂停得更久；
//	节流闸（lastLogin）    30 秒最小间隔 → 防两拍连续发凭据。
//
// 顺序不变：退避先于节流（门户说不行时，本地节流没有意义）。
func (d *Daemon) loginGateClosed(now time.Time) bool {
	if now.Before(d.rejectUntil) || now.Before(d.frozenUntil) {
		d.setState(StateRejected, "退避中：上次登录未修好问题，暂停重连")
		return true
	}
	if d.lastLogin.Add(loginMinInterval).After(now) {
		d.localThrottle.Store(true) // 结构化标记，health.go 不再反推 detail 文本
		d.setState(StateRejected, "自动登录已暂停（本地节流，30 秒后重试）")
		return true
	}
	d.localThrottle.Store(false)
	return false
}
