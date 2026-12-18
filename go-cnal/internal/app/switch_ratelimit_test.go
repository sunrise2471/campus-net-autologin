package app

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cnal/internal/keeper"
	"cnal/internal/netstack"
)

// 2026-12-10 事故回归：账号不符自动纠正这条路径**绕过**了账号级速率闸门。
//
// 证据链（真机日志 2026-12-10）：
//   - 00:02–06:29 每 15 分钟一次「切号」循环，共 27 次（accountMismatchBackoff）；
//   - 14:24:06 门户回「用户user1被冻结，冻结剩余60s」——账号级冻结；
//   - 冻结是账号级的 → 同账号的手机一起断网。
//
// 速率闸门（keeper.RateLimit，8 次/小时）只在两处接线：主链路登录
// （compose_daemon.go）与通道级登录（channel_login.go）。切号路径的
// authenticate 直接调 p.action.Do()，**完全不过闸**——于是「错账号自动纠正」
// 可以无限次打门户，专撞校园反暴力冻结线（实测 12 次/小时）。
//
// 行为：切号（含自动纠正触发的切号）必须与主链路共用同一份账号级预算。
// 预算耗尽后，切号不得再向门户发登录请求。

// rateLimitSwitchFixture 造一套走真实门户路径（httptest）的切换装配：
// 登录落到 fake 门户上并记账，闸门容量由调用方指定。
func rateLimitSwitchFixture(t *testing.T, cap int) (*plumbing, daemonConfig, *int) {
	t.Helper()
	logins := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("opr") == "pwdLogin" {
			logins++
			_, _ = w.Write([]byte(`{"success":true,"msg":"logon success"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"online":0}`))
	}))
	t.Cleanup(srv.Close)

	cfg := daemonConfig{
		Server:    srv.URL,
		LoginPath: "/ac_portal/login.php",
		UserAgent: "test-agent",
	}
	p := &plumbing{
		pt: newPortalTarget(func() (net.IP, error) {
			return nil, errors.New("DNS 解析失败（测试走系统栈）")
		}, time.Minute),
		portalPort:   "443",
		netMode:      NetModeAuto,
		login:        netstack.New(net.IPv4(127, 0, 0, 1), 2*time.Second),
		systemLogin:  netstack.NewSystem(2*time.Second),
		portal:       netstack.New(net.IPv4(127, 0, 0, 1), 2*time.Second),
		systemPortal: netstack.NewSystem(2 * time.Second),
	}
	p.action = &keeper.LoginAction{
		User: "old", Pass: "oldpw",
		Deliver: func(form map[string]string) (string, error) {
			return deliverPinned(cfg, p, form)
		},
	}
	p.rl = keeper.NewRateLimit(cap, time.Hour, 15*time.Minute, time.Now)
	return p, cfg, &logins
}

// 行为：切号路径的认证必须先过账号级速率闸门——预算耗尽后不再打门户。
func TestSwitchAccountRespectsAccountRateLimit(t *testing.T) {
	const cap = 2
	p, cfg, logins := rateLimitSwitchFixture(t, cap)
	ops := p.sessionOps(cfg)

	// 连续切号 cap+2 次：前 cap 次应当放行，之后必须被闸门挡住。
	for i := 0; i < cap+2; i++ {
		_, _ = switchAccount("acct",
			func(string) (string, error) { return "pw", nil },
			func(string, string) error { return nil },
			ops)
	}
	if *logins > cap {
		t.Errorf("切号路径发了 %d 次登录，账号级闸门上限 %d——切号必须与主链路共用同一份预算",
			*logins, cap)
	}
}

// 行为：闸门关闭时切号**不得**发登录请求，且必须如实回报「预算用尽」，
// 而不是伪装成「认证成功」或「门户拒绝」。
func TestSwitchAccountReportsRateLimitInsteadOfHittingPortal(t *testing.T) {
	const cap = 1
	p, cfg, logins := rateLimitSwitchFixture(t, cap)
	ops := p.sessionOps(cfg)

	// 第一次：放行，登录一次。
	if _, err := switchAccount("acct",
		func(string) (string, error) { return "pw", nil },
		func(string, string) error { return nil },
		ops); err != nil {
		t.Fatalf("首次切换应成功: %v", err)
	}
	afterFirst := *logins
	if afterFirst != 1 {
		t.Fatalf("首次切换应恰好登录一次，实际 %d 次", afterFirst)
	}

	// 后续两次：预算已尽，闸门必须挡住。
	var lastMsg string
	for i := 0; i < 2; i++ {
		msg, err := switchAccount("acct",
			func(string) (string, error) { return "pw", nil },
			func(string, string) error { return nil },
			ops)
		if err != nil {
			t.Fatalf("闸门拦截不算切换失败（凭据已落地），应返回文案: %v", err)
		}
		lastMsg = msg
	}
	if *logins != afterFirst {
		t.Errorf("预算耗尽后仍向门户发了 %d 次登录——切号路径必须过闸", *logins-afterFirst)
	}
	if lastMsg == "" {
		t.Error("闸门拦截必须给出可读回报，不得静默")
	}
}

// 行为：闸门拦截时**不得注销任何会话**——「不打门户却把用户的网踢了」比不做更糟。
// 真机事故形态（2026-12-10）：自动纠正先注销旧会话、认证又被拒 → 电脑断网。
func TestSwitchAccountRateLimitDoesNotReleaseSessions(t *testing.T) {
	const cap = 1
	logouts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("opr") == "logout" {
			logouts++
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(srv.Close)

	cfg := daemonConfig{Server: srv.URL, LoginPath: "/ac_portal/login.php", UserAgent: "ua"}
	p := &plumbing{
		pt: newPortalTarget(func() (net.IP, error) {
			return nil, errors.New("DNS 解析失败（测试走系统栈）")
		}, time.Minute),
		portalPort:   "443",
		netMode:      NetModeAuto,
		login:        netstack.New(net.IPv4(127, 0, 0, 1), 2*time.Second),
		systemLogin:  netstack.NewSystem(2*time.Second),
		portal:       netstack.New(net.IPv4(127, 0, 0, 1), 2*time.Second),
		systemPortal: netstack.NewSystem(2 * time.Second),
	}
	p.action = &keeper.LoginAction{
		User: "old", Pass: "oldpw",
		Deliver: func(form map[string]string) (string, error) {
			return deliverPinned(cfg, p, form)
		},
	}
	p.rl = keeper.NewRateLimit(cap, time.Hour, 15*time.Minute, time.Now)
	ops := p.sessionOps(cfg)

	// 耗尽预算：第一次放行，之后全部拦截。
	for i := 0; i < cap+1; i++ {
		_, _ = switchAccount("acct",
			func(string) (string, error) { return "pw", nil },
			func(string, string) error { return nil },
			ops)
	}
	afterFirst := logouts
	_, _ = switchAccount("acct",
		func(string) (string, error) { return "pw", nil },
		func(string, string) error { return nil },
		ops)
	if logouts != afterFirst {
		t.Errorf("闸门拦截后仍注销了会话（注销 %d → %d）——拦截必须发生在注销之前，"+
			"否则就是「不打门户却把用户的网踢了」", afterFirst, logouts)
	}
}

// 2026-12-17 残余闸门缺口：切号主认证过闸后，额外 v6 地址补绑（DoBind）
// 也是携带完整凭据的登录请求，却绕过账号级闸门。双栈 + 同接口多个公网 v6
// 地址时，一次切号 = 1 次主认证 + N 次补绑，全打门户却只扣 1 次预算——这是
// 12-10 账号级冻结事故的同源残留。补绑必须与主认证共用同一份额度。
func TestBindV6RespectsRateLimit(t *testing.T) {
	const cap = 1
	p, cfg, logins := rateLimitSwitchFixture(t, cap)
	p.action.DualStack = true
	ops := p.sessionOps(cfg)

	// 主认证消费掉唯一额度（模拟切号的 authenticate 已过闸）。
	if err := ops.admit(); err != nil {
		t.Fatalf("首次过闸应放行: %v", err)
	}

	// 预算耗尽：额外 v6 补绑必须被闸门挡住，不得再向门户发登录请求。
	err := ops.bindV6(net.ParseIP("2001:db8::1"))
	if err == nil || !strings.Contains(err.Error(), "额度") {
		t.Errorf("预算耗尽时 bindV6 应返回额度错误，实际: %v", err)
	}
	if *logins != 0 {
		t.Errorf("预算耗尽后 bindV6 仍发了 %d 次登录——补绑必须与主认证共用同一份额度", *logins)
	}
}
