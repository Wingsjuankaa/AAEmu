package worlddef

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const localXML = `<World name="instance_hadir_farm" isInstance="0"><ZoneList><Zone id="241"><cellList><cell x="0"><Zone id="999"/></cell></cellList></Zone></ZoneList></World>`
const mainXML = `<World name="main_world" isInstance="1"><ZoneList><Zone id="179"/><Zone id="178"/></ZoneList></World>`

func TestNativeDedicatedModesIgnoreXMLFlagAndBindOnlyDirectZoneKeys(t *testing.T) {
	for _, test := range []struct {
		xml, name string
		mode      Mode
		zones     []uint32
		flag      uint32
	}{
		{localXML, "instance_hadir_farm", DedicatedLocal, []uint32{241}, 0},
		{mainXML, "main_world", DedicatedMain, []uint32{178, 179}, 1},
		{strings.ReplaceAll(mainXML, "main_world", "main_world_extra"), "main_world_extra", DedicatedLocal, []uint32{178, 179}, 1},
	} {
		d, err := Decode([]byte(test.xml))
		if err != nil {
			t.Fatal(err)
		}
		if got := d.Summary(true); got.Name != test.name || got.Mode != test.mode || got.XMLInstance != test.flag || got.Zones != len(test.zones) {
			t.Fatal(got)
		}
		if d.Mode(false) != NonDedicated {
			t.Fatal("non-dedicated mode guessed from world name")
		}
		for _, id := range test.zones {
			if !d.ContainsZone(id) {
				t.Fatal("lost zone", id)
			}
		}
		if d.ContainsZone(0) || d.ContainsZone(999) {
			t.Fatal("unrelated/nested Zone accepted")
		}
	}
}

func TestMalformedOrAmbiguousWorldCannotPublishDefinition(t *testing.T) {
	bad := []string{"", `<Other/>`, `<World name="main_world"/>`, localXML + localXML, localXML + "x",
		strings.Replace(localXML, `id="241"`, `id="0"`, 1), strings.Replace(localXML, `id="241"`, `id="4294967296"`, 1),
		strings.Replace(localXML, `id="241"`, `id="241" id="242"`, 1), strings.Replace(localXML, `isInstance="0"`, `isInstance="0" isInstance="1"`, 1),
		strings.Replace(localXML, `<ZoneList>`, `<ZoneList><Zone id="241"/>`, 1),
		strings.Replace(localXML, `</World>`, `<ZoneList><Zone id="242"/></ZoneList></World>`, 1),
		strings.Replace(localXML, `name="instance_hadir_farm"`, `name="../main_world"`, 1),
		strings.Replace(localXML, `name="instance_hadir_farm"`, `name="MAIN_WORLD"`, 1),
		`<!DOCTYPE World [<!ENTITY x "hello">]>` + localXML,
		`<World xmlns="other" name="main_world"><ZoneList><Zone id="1"/></ZoneList></World>`,
		`<World name="main_world"><Nested><ZoneList><Zone id="1"/></ZoneList></Nested></World>`,
		`<World name="main_world"><ZoneList>` + strings.Repeat(`<a>`, 33) + strings.Repeat(`</a>`, 33) + `<Zone id="1"/></ZoneList></World>`,
	}
	for _, raw := range bad {
		if d, err := Decode([]byte(raw)); err == nil || d != nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	for n := 0; n < len(localXML); n++ {
		if d, err := Decode([]byte(localXML[:n])); err == nil || d != nil {
			t.Fatal("accepted truncated source", n)
		}
	}
	if d, err := Decode(bytes.Repeat([]byte{'x'}, MaxBytes+1)); err == nil || d != nil {
		t.Fatal("size bound")
	}
	var body strings.Builder
	body.WriteString(`<World name="local"><ZoneList>`)
	for i := 1; i <= MaxZones+1; i++ {
		fmt.Fprintf(&body, `<Zone id="%d"/>`, i)
	}
	body.WriteString(`</ZoneList></World>`)
	if d, err := Decode([]byte(body.String())); err == nil || d != nil {
		t.Fatal("zone count bound")
	}
}

func TestLoadIdentityAndImmutableProjection(t *testing.T) {
	raw := []byte(localXML)
	path := filepath.Join(t.TempDir(), "world.xml")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(raw))
	d, err := Load(path, hash)
	if err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		raw[i] = 'x'
	}
	copy := d.Summary(true)
	copy.Name = "changed"
	if d.Summary(true).Name != "instance_hadir_farm" || !d.ContainsZone(241) {
		t.Fatal("projection borrowed writable input")
	}
	if _, err := Load(path, strings.Repeat("0", 64)); err == nil {
		t.Fatal("wrong hash accepted")
	}
}

func FuzzWorldDefinition(f *testing.F) {
	f.Add([]byte(localXML))
	f.Add([]byte(mainXML))
	f.Add([]byte(`<World/>`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		d, err := Decode(raw)
		if err != nil {
			if d != nil {
				t.Fatal("partial definition escaped")
			}
			return
		}
		if !canonicalName(d.Summary(true).Name) || d.Summary(true).Zones < 1 || d.Summary(true).Zones > MaxZones || d.Mode(false) != NonDedicated {
			t.Fatal("invalid published summary")
		}
		for i, id := range d.zones {
			if id == 0 || !d.ContainsZone(id) || i > 0 && id <= d.zones[i-1] {
				t.Fatal("invalid published Zone index")
			}
		}
	})
}
