package keeper

import (
	"testing"
	"time"
)

// 行为（2026-12-10 事故）：守护必须定期跟上内核路由偏好源——新插网线/切网后
// Windows 默认路由已换卡，守护不能继续捆在旧卡上（状态全绿但用户走另一条
// 链路）。回调 60s 节流，且必须同步快速返回（探测由组合根异步做）。
func TestSourceAuditThrottled(t *testing.T) {
	clk := time.Unix(0, 0)
	d := NewDaemon("")
	d.Now = func() time.Time { return clk }
	d.ProbeOnline = func() bool { return true }
	d.PortalAlive = func() bool { return true }
	calls := 0
	d.OnSourceAudit = func() { calls++ }

	d.Tick()
	if calls != 1 {
		t.Fatalf("首拍应触发一次源核对，实际 %d", calls)
	}
	clk = clk.Add(30 * time.Second)
	d.Tick()
	if calls != 1 {
		t.Fatalf("60s 窗口内不得重复核对，实际 %d", calls)
	}
	clk = clk.Add(31 * time.Second)
	d.Tick()
	if calls != 2 {
		t.Fatalf("窗口过后应再核对一次，实际 %d", calls)
	}
}

// 行为：未接线（nil）时核对是纯 no-op，不得影响 Tick 其它分支。
func TestSourceAuditNilIsNoOp(t *testing.T) {
	d := NewDaemon("")
	d.ProbeOnline = func() bool { return true }
	d.PortalAlive = func() bool { return true }
	d.Tick()
	if d.State != StateOnline {
		t.Errorf("nil 源核对不应改变正常在线判定，实际 %v/%v", d.State, d.Detail)
	}
}