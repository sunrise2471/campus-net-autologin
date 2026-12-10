package keeper

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// 真机验收（2026-12-10 事故修复后）：把用户实际看到的三种拒绝场景的文案
// 打出来，人工核对是否说人话。这个测试的价值在于**打印**——它锁不住文案
// 措辞，但能把真实输出固化下来供复盘比对。
func TestAcceptanceShowRealRejectWordings(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		recentOK bool
	}{
		{"门户含糊的凭据错误（无近期成功证据）",
			errors.New("登录未受理: 用户名或密码错误"), false},
		{"同一凭据 17 分钟前刚成功过 → 排除密码",
			errors.New("登录未受理: 用户名或密码错误"), true},
		{"门户明说冻结",
			errors.New("登录未受理: 用户user1被冻结，冻结剩余60s"), false},
	}
	for _, tc := range cases {
		clk := time.Unix(0, 0)
		d := NewDaemon("")
		d.Now = func() time.Time { return clk }
		d.ProbeOnline = func() bool { return true }
		d.PortalAlive = func() bool { return true }
		d.FetchFlux = func() (map[string]string, error) { return map[string]string{}, nil }
		fail := !tc.recentOK
		d.Login = func() (string, error) {
			if fail {
				return "", tc.err
			}
			return `{"success":true}`, nil
		}
		d.Tick()
		clk = clk.Add(61 * time.Second)
		d.Tick() // 一次登录
		if tc.recentOK {
			clk = clk.Add(17 * time.Minute)
			fail = true
			d.Tick() // 失败
		}
		fmt.Printf("\n--- %s ---\n%s\n", tc.name, d.Detail)
	}
}
