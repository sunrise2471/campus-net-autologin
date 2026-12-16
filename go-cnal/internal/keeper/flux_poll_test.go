package keeper

import "testing"

func TestStoreFluxViewRejectsStaleAfterInvalidate(t *testing.T) {
	d := NewDaemon("")
	// 作废前在途的旧快照，携带旧代次。
	d.StoreFluxView(map[string]string{"当天流量": "1G"})
	oldGen := d.fluxGen.Load()
	d.InvalidateFlux() // 切账号/作废：代次递增，旧快照过期
	if d.fluxGen.Load() <= oldGen {
		t.Fatal("作废未推进代次")
	}
	snap := d.fluxPending.Swap(nil)
	if snap == nil {
		t.Fatal("快照丢失")
	}
	// 模拟 pollFlux 消费处的代次校验：作废前的在途快照不得落账。
	if snap.gen == d.fluxGen.Load() {
		t.Fatal("作废前的在途快照代次未过期，会被接受并污染新账号读数")
	}
}

func TestPollFluxNoDuplicateFetchInTick(t *testing.T) {
	d := NewDaemon("")
	calls := 0
	d.FetchFlux = func() (map[string]string, error) {
		calls++
		return map[string]string{"当天流量": "1G"}, nil
	}
	d.ProbeOnline = func() bool { return true }
	d.InvalidateFlux()
	d.Tick()
	if calls > 1 {
		t.Fatalf("单 tick 多次 fetch：%d", calls)
	}
}
