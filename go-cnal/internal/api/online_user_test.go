package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// 2026-12-09 账号不符事故：门户 online_check 的 username 必须透到回路快照
// （online_user），面板才能看到「在线的是谁」。omitempty 保证空值/旧装配
// 读到的 JSON 形状不变——旧客户端零影响。

func TestStateSnapshotCarriesOnlineUser(t *testing.T) {
	s := New()
	s.Snapshot = func() Snapshot {
		return Snapshot{State: "online", OnlineUser: "23jszeng", Reason: "account_mismatch"}
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	st, m := getJSON(t, ts.URL+"/state", s.Token)
	if st != http.StatusOK {
		t.Fatalf("带 token 应 200，实际 %d", st)
	}
	if m["online_user"] != "23jszeng" {
		t.Errorf("online_user 应透出门户读数，实际 %v", m)
	}
	if m["reason"] != "account_mismatch" {
		t.Errorf("reason 应保留 account_mismatch，实际 %v", m)
	}
	// 主状态词覆盖由装配层按 ReasonLabel 完成；词表本身必须给出「账号不符」
	//（否则「在线」会掩盖错账号——2026-12-09 的误导形态）。
	if lbl, ok := ReasonLabel("account_mismatch"); !ok || lbl != "账号不符" {
		t.Errorf("account_mismatch 的显示词应为「账号不符」，实际 %q/%v", lbl, ok)
	}
	if ReasonText("account_mismatch") == "" {
		t.Error("account_mismatch 缺一句话说明（面板双读数行用）")
	}
}

func TestStateSnapshotOmitsEmptyOnlineUser(t *testing.T) {
	s := New()
	s.Snapshot = func() Snapshot { return Snapshot{State: "online"} }
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	_, m := getJSON(t, ts.URL+"/state", s.Token)
	if _, ok := m["online_user"]; ok {
		t.Errorf("空 online_user 必须被 omitempty 省略（旧客户端零影响），实际 %v", m)
	}
}
