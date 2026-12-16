package app

import (
	"testing"

	"cnal/internal/keeper"
)

func TestCapabilitiesAssembly(t *testing.T) {
	cfg := daemonConfig{
		FluxPath:     "/ac_portal/userflux",
		DualStack:    true,
		V6Peer:       "1::2",
		MultiChannel: false,
		FreeWindows:  "",
	}
	caps := CapabilitiesFor(&cfg)
	if got := caps.Get(keeper.CapFlux).State; got != keeper.CapSupported {
		t.Fatalf("flux_path 非空应支持，得 %q", got)
	}
	if got := caps.Get(keeper.CapDualStack).State; got != keeper.CapSupported {
		t.Fatalf("dual_stack+v6_peer 应支持，得 %q", got)
	}
	if got := caps.Get(keeper.CapMultiChannel).State; got != keeper.CapUnsupported {
		t.Fatalf("未启用多通道应不支持，得 %q", got)
	}
	if got := caps.Get(keeper.CapFreeWindow).State; got != keeper.CapUnsupported {
		t.Fatalf("无免认证配置应不支持，得 %q", got)
	}
}
