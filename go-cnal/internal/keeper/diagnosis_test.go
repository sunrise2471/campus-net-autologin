package keeper

import "testing"

func TestDiagnosisLayers(t *testing.T) {
	d := NewDaemon("")
	d.State = StateOnline
	d.setSessionDead(false)
	d.V6State = "online"
	dg := d.Diagnosis(nil)
	if len(dg.Layers) != 5 {
		t.Fatalf("期望 5 层，得 %d", len(dg.Layers))
	}
	for _, id := range []LayerID{LayerLink, LayerLocal, LayerAuth, LayerEgress, LayerService} {
		if _, ok := dg.Layer(id); !ok {
			t.Fatalf("缺层 %s", id)
		}
	}
}

func TestDiagnosisServiceProbe(t *testing.T) {
	d := NewDaemon("")
	d.State = StateOnline
	dg := d.Diagnosis(func() ServiceReading { return ServiceReading{OK: true, Detail: "目标可达"} })
	l, ok := dg.Layer(LayerService)
	if !ok || l.Status != LayerOK {
		t.Fatalf("服务层应正常，得 %+v", l)
	}
}
