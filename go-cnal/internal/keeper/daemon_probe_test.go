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
