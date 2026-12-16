package main

import (
	"strings"
	"testing"
)

func TestPanelDiagnosisRendered(t *testing.T) {
	page := panelPage()
	for _, want := range []string{
		"renderDiagnosis", "s.diagnosis", "layer-link", "layer-local",
		"layer-auth", "layer-egress", "layer-service", "home-core", "home-tools",
		"acct-current",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("面板缺 %q", want)
		}
	}
}
