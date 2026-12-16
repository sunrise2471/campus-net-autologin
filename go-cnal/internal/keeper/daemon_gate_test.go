package keeper

import "testing"

func TestLocalThrottleStructured(t *testing.T) {
	d := NewDaemon("")
	d.setState(StateRejected, "登录被拒")
	d.localThrottle.Store(true)
	h := d.Health()
	if h.Reason != "local_throttle" {
		t.Fatalf("期望 local_throttle，得 %q", h.Reason)
	}
	if h.Auth != AuthUnknown {
		t.Fatalf("本地节流应标 unknown，得 %q", h.Auth)
	}
}
