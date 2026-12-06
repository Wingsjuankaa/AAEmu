package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
)

func TestOfflineReplayRejectsInvalidRowsAndOversizedInput(t *testing.T) {
	const path = "../../internal/entity/testdata/birth.zgpack"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sha := sha256.Sum256(raw)
	pack, err := catalog.Load(path, hex.EncodeToString(sha[:]))
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(pack)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, input string
		valid       bool
		lines       int
	}{
		{"valid stream", "{\"SpawnerType\":1,\"PreviousHour\":23.9,\"Hour\":0}\n{\"SpawnerType\":5,\"PreviousHour\":0,\"Hour\":12}", true, 2},
		{"empty", "", true, 0},
		{"unknown field", "{\"SpawnerType\":1,\"Activate\":true}", false, 0},
		{"unknown descriptor", "{\"SpawnerType\":999}", false, 0},
		{"invalid hour", "{\"SpawnerType\":1,\"Hour\":25}", false, 0},
		{"overflow", "{\"SpawnerType\":1,\"Hour\":1e999}", false, 0},
		{"truncated", "{\"SpawnerType\":1", false, 0},
		{"trailing garbage", "{\"SpawnerType\":1} garbage", false, 1},
		{"input budget", strings.Repeat(" ", 4*1024*1024+1), false, 0},
		{"exact input budget", strings.Repeat(" ", 4*1024*1024), true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := evaluate(content, strings.NewReader(tc.input), &out)
			if (err == nil) != tc.valid || bytes.Count(out.Bytes(), []byte{'\n'}) != tc.lines {
				t.Fatal(err, out.Len())
			}
		})
	}
}
