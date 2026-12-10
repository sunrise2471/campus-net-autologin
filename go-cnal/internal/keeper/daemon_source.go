package keeper

import "time"

// sourceAuditInterval 定期源核对节流（2026-12-10）：60s 够快跟上插线/切网，
// 又不会每分钟反复探测门户（探测本身有秒级成本，组合根异步执行）。
const sourceAuditInterval = 60 * time.Second

// auditSource 按期触发源核对回调；回调必须立即返回，组合根自己异步重选。
func (d *Daemon) auditSource(now time.Time) {
	if d.OnSourceAudit == nil {
		return
	}
	if !d.srcAuditAt.IsZero() && now.Sub(d.srcAuditAt) < sourceAuditInterval {
		return
	}
	d.srcAuditAt = now
	d.OnSourceAudit()
}