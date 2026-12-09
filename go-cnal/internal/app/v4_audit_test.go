package app

import (
	"errors"
	"net"
	"strings"
	"testing"

	"cnal/internal/protocol"
)

// 2026-11-23 双网卡切账号会话分裂复盘：切账号只搬当前绑定源，另一张物理卡
// 上的旧账号会话没人碰——浏览器按系统默认路由出去看到的仍是旧账号。
// auditV4Sources 是「按源核对/释放」的纯逻辑：只动 owner 非空且 != 目标
// 账号的在线会话，owner 未知绝不误判，已是目标账号不重复登录。

func TestAuditV4SourcesReleasesOnlyOldAccountSessions(t *testing.T) {
	oldSrc := net.ParseIP("10.141.53.34")
	mine := net.ParseIP("172.29.153.208")
	unknown := net.ParseIP("192.168.1.20")
	offline := net.ParseIP("10.0.0.9")
	state := map[string]protocol.OnlineState{
		oldSrc.String():  {Online: true, Username: "23jszeng"},
		mine.String():    {Online: true, Username: "23ykyang"},
		unknown.String(): {Online: true}, // 旧门户/异常应答：没有 username
	}
	var logouts []string
	probe := func(src net.IP) (protocol.OnlineState, error) {
		return state[src.String()], nil
	}
	logout := func(src net.IP) error {
		logouts = append(logouts, src.String())
		delete(state, src.String()) // 门户注销成功：该源不再在线
		return nil
	}

	got := auditV4Sources([]net.IP{oldSrc, mine, unknown, offline}, "23ykyang", probe, logout)

	if len(logouts) != 1 || logouts[0] != oldSrc.String() {
		t.Fatalf("只应注销「在线且归旧账号」的源，实际 %v", logouts)
	}
	bySrc := map[string]v4Session{}
	for _, s := range got {
		bySrc[s.Src.String()] = s
	}
	if s := bySrc[oldSrc.String()]; !s.Released || !s.WasOnline || s.Owner != "23jszeng" {
		t.Errorf("旧账号源应记为已释放，实际 %+v", s)
	}
	if s := bySrc[mine.String()]; s.Released || s.Owner != "23ykyang" {
		t.Errorf("已归目标账号的会话不得动，实际 %+v", s)
	}
	if s := bySrc[unknown.String()]; s.Released || s.Owner != "" {
		t.Errorf("owner 未知不得注销（绝不误判），实际 %+v", s)
	}
	if _, ok := bySrc[offline.String()]; ok {
		t.Errorf("不在线的源无需动作，不应出现在回报里：%+v", bySrc[offline.String()])
	}
}

// 行为：注销请求成功但门户仍报旧账号 → 必须记为失败（不能假装清理完成）。
func TestAuditV4SourcesReportsSessionStillOnlineAfterLogout(t *testing.T) {
	src := net.ParseIP("10.141.53.34")
	probe := func(net.IP) (protocol.OnlineState, error) {
		return protocol.OnlineState{Online: true, Username: "old"}, nil
	}
	logout := func(net.IP) error { return nil } // 注销接口返回成功
	got := auditV4Sources([]net.IP{src}, "new", probe, logout)
	if len(got) != 1 || got[0].Released || got[0].Err == nil {
		t.Fatalf("注销后仍在线必须报失败，实际 %+v", got)
	}
	if !strings.Contains(got[0].Err.Error(), "仍显示") {
		t.Errorf("失败原因应说清门户仍归旧账号，实际 %v", got[0].Err)
	}
}

// 行为：探测失败只记录错误、绝不注销（未知归属不得动手）；注销失败如实透传。
func TestAuditV4SourcesSkipsLogoutWhenProbeFails(t *testing.T) {
	src := net.ParseIP("10.141.53.34")
	logouts := 0
	got := auditV4Sources([]net.IP{src}, "new",
		func(net.IP) (protocol.OnlineState, error) {
			return protocol.OnlineState{}, errors.New("绑源解析门户失败")
		},
		func(net.IP) error { logouts++; return nil })
	if logouts != 0 {
		t.Fatal("归属未知时不得注销（不能误删别的会话）")
	}
	if len(got) != 1 || got[0].Err == nil || got[0].WasOnline {
		t.Fatalf("探测失败应记为未核对错误，实际 %+v", got)
	}
}

func TestAuditV4SourcesReportsLogoutFailure(t *testing.T) {
	src := net.ParseIP("10.141.53.34")
	got := auditV4Sources([]net.IP{src}, "new",
		func(net.IP) (protocol.OnlineState, error) {
			return protocol.OnlineState{Online: true, Username: "old"}, nil
		},
		func(net.IP) error { return errors.New("logout 超时") })
	if len(got) != 1 || got[0].Released || got[0].Err == nil {
		t.Fatalf("注销失败必须如实回报，实际 %+v", got)
	}
	if !strings.Contains(got[0].Err.Error(), "logout 超时") {
		t.Errorf("应透传注销失败原因，实际 %v", got[0].Err)
	}
}
