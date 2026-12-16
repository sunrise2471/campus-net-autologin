package app

import (
	"encoding/json"
	"testing"

	"cnal/internal/api"
	"cnal/internal/keeper"
)

func TestSnapshotExposesDiagnosisAndCapabilities(t *testing.T) {
	snap := api.Snapshot{
		Capabilities: CapabilitiesFor(&daemonConfig{}),
		Diagnosis:    keeper.Diagnosis{Layers: []keeper.Layer{{ID: keeper.LayerLink, Name: "链路", Status: keeper.LayerOK}}},
	}
	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["capabilities"]; !ok {
		t.Fatal("快照缺 capabilities 字段")
	}
	if _, ok := m["diagnosis"]; !ok {
		t.Fatal("快照缺 diagnosis 字段")
	}
	d, ok := m["diagnosis"].(map[string]any)
	if !ok {
		t.Fatal("diagnosis 不是对象")
	}
	if _, ok := d["layers"]; !ok {
		t.Fatal("diagnosis 缺 layers")
	}
}
