package keeper

import (
	"testing"
	"time"
)

func TestSessNowConsumedDuringFluxCircuit(t *testing.T) {
	d := NewDaemon("")
	d.SessionAlive = nil
	d.FetchFlux = func() (map[string]string, error) { return map[string]string{}, nil }
	d.fluxOffUntil = d.Now().Add(time.Hour)
	d.RequestSessionCheck()
	d.probeSession()
	if d.sessNow.Load() {
		t.Fatalf("sessNow 在熔断窗口内未被消费")
	}
}

func TestUserPathBrokenTriggersSourceAuditOnce(t *testing.T) {
	d := NewDaemon("")
	fired := 0
	d.OnUserPathBroken = func() { fired++ }
	d.UserPath = func() PathReading { return PathReading{Known: true, OK: false} }
	// 三次探测（节流 5s 内只有第一次真跑）：设不同时刻绕过节流。
	for i := 0; i < 3; i++ {
		d.userPathAt = d.Now().Add(-time.Duration(i+1) * time.Hour)
		d.probeUserPath()
	}
	if fired != 1 {
		t.Fatalf("用户路径首次转红应触发一次源审计，实际 %d", fired)
	}
	// 转绿后再次转红应重新触发。
	d.UserPath = func() PathReading { return PathReading{Known: true, OK: true} }
	d.userPathAt = d.Now().Add(-time.Hour)
	d.probeUserPath()
	d.UserPath = func() PathReading { return PathReading{Known: true, OK: false} }
	d.userPathAt = d.Now().Add(-time.Hour)
	d.probeUserPath()
	if fired != 2 {
		t.Fatalf("转绿后再转红应再触发一次，实际 %d", fired)
	}
}
