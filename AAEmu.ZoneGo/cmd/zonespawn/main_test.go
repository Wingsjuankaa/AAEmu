package main

import (
	"io"
	"strings"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
)

func TestReplayRejectsUnknownActionsAndInvalidTransitions(t *testing.T) {
	r := spawn.Rules{Max: 1, DelayMin: 10, DelayMax: 10}
	for _, actions := range [][]action{{{Op: "unknown"}}, {{Op: "release"}}, {{Op: "activate"}, {Op: "attempt", WindowOpen: true, Result: 99}}} {
		if _, err := replay(r, actions); err == nil {
			t.Fatal("invalid replay accepted")
		}
	}
}
func TestInputRejectsUnknownOrMalformedOrUnboundedSamplesBeforeCatalogAccess(t *testing.T) {
	for _, input := range []string{`{"Unknown":1}`, `{"SpawnerType":1}`, `{"Uniforms":[0],"Actions":[{"Unknown":1}]}`, `{"Uniforms":[NaN]}`, strings.Repeat(" ", 16*1024*1024+1)} {
		if err := evaluate(nil, strings.NewReader(input), io.Discard); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
