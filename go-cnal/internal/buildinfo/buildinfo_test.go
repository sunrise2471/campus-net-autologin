package buildinfo

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestKernelMatchesBuildScript 防版本漂移：build.ps1 的 $Version 默认值决定
// 发布 zip 名与 exe 版本，buildinfo.Kernel 决定面板/AAR 显示。两者不一致时
// 用户会拿到「包名 2.4.8、面板说 2.4.9」这类自相矛盾的发布物，所以测试直接
// 读脚本源码比对（不执行 PowerShell，测试可在任何平台跑）。
func TestKernelMatchesBuildScript(t *testing.T) {
	path := filepath.Join("..", "..", "scripts", "build.ps1")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读不到 %s: %v", path, err)
	}
	// 只认 param 块里的 $Version 默认值（"2.4.9-go" 形如 x.y.z-go）。
	re := regexp.MustCompile(`\$Version\s*=\s*"([0-9]+\.[0-9]+\.[0-9]+-go)"`)
	m := re.FindSubmatch(data)
	if m == nil {
		t.Fatalf("build.ps1 里找不到 $Version 默认值（x.y.z-go）")
	}
	if got := string(m[1]); got != Kernel {
		t.Errorf("版本漂移：build.ps1 $Version=%q，buildinfo.Kernel=%q——两处必须同步", got, Kernel)
	}
}
