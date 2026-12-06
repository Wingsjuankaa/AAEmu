package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
)

func TestOfflineSignalDecodeAndPlanStaySeparateFromExecution(t *testing.T) {
	body := make([]byte, 33)
	body[0], body[4] = 1, 7
	s := sample{ID: 0, BodyHex: hex.EncodeToString(body), Policy: spawn.SignalPolicy{Enabled: true}}
	in, _ := json.Marshal(s)
	var out bytes.Buffer
	if err := evaluate(bytes.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var got output
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Invalid || got.Decoded == nil || got.Decoded.SpawnerID != 1 || got.Plan == nil || got.Plan.Count != 3 {
		t.Fatal(got, err)
	}
}

func TestOfflineSignalRejectsUntrustedReplayEnvelope(t *testing.T) {
	for _, input := range []string{
		`{"ID":1,"BodyHex":"","Policy":{}}`,
		`{"ID":0,"BodyHex":"0","Policy":{}}`,
		`{"ID":0,"BodyHex":"gg","Policy":{}}`,
		`{"ID":0,"BodyHex":"","Policy":{},"unknown":true}`,
		`{"ID":0,"BodyHex":"` + strings.Repeat("0", 130) + `","Policy":{}}`,
	} {
		if err := evaluate(strings.NewReader(input), &bytes.Buffer{}); err == nil {
			t.Fatal("accepted invalid corpus envelope", input)
		}
	}
	var out bytes.Buffer
	if err := evaluate(strings.NewReader(`{"ID":0,"BodyHex":"00","Policy":{}}`), &out); err != nil || strings.Contains(out.String(), "Decoded") || !strings.Contains(out.String(), `"Invalid":true`) {
		t.Fatal("bad signal body exposed a partial plan", out.String(), err)
	}
}
