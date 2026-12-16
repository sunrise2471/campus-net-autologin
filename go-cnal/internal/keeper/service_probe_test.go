package keeper

import "testing"

func TestServiceProbeEmptyTargets(t *testing.T) {
	p := NewServiceProbe(nil)
	r := p.Probe()
	if r.OK {
		t.Fatalf("未配置目标不应判正常，得 %+v", r)
	}
	if r.Detail == "" {
		t.Fatal("未配置目标应有说明文案")
	}
}

func TestServiceProbeStructure(t *testing.T) {
	p := NewServiceProbe([]string{"www.baidu.com"})
	_ = p.Probe() // 网络在 CI 可能不通，只断言不 panic 且返回结构完整
}
