package entity

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestProductionFullItemNPCSlots(t *testing.T) {
	count := 0
	for name, body := range fixtures(t) {
		if !strings.HasPrefix(name, "npc-full-") {
			continue
		}
		count++
		n, err := DecodeNPC(body)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		parts := strings.Split(name, "-")
		slot, _ := strconv.Atoi(parts[len(parts)-1])
		if len(n.Equipment) != 1 || n.Equipment[0].Slot != byte(slot) || n.Equipment[0].Full == nil {
			t.Fatalf("%s lost full item", name)
		}
		item := n.Equipment[0].Full
		if strings.Contains(name, "-empty-") {
			if item.TemplateID != 0 || item.ID != 0 || item.Equipment != nil {
				t.Fatal("empty item consumed additional fields")
			}
			continue
		}
		if item.TemplateID != 0x55667788 || item.ID != 0xfedcba9876543210 || item.Grade != 13 || item.Count != 3 || item.LifespanMinutes != -17 || item.MadeUnitID != 0xf0e1d2c3 || item.WorldID != 7 {
			t.Fatalf("%s: %+v", name, item)
		}
		if item.Created != time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC).Unix() || item.ChargeUseSkill != time.Date(2024, 1, 3, 3, 4, 5, 0, time.UTC).Unix() {
			t.Fatal("item timestamp tail shifted")
		}
		if strings.Contains(name, "-equipment-") {
			e := item.Equipment
			if item.DetailType != 1 || e == nil || e.Durability != 127 || e.ChargeCount != 0xbeef || e.ScaledA != 0x1234 || e.EvolveChance != 0xabcd || e.MappingFailBonus != 201 || e.ElementLevel != 202 || len(e.Values) != 18 {
				t.Fatalf("equipment detail %+v", e)
			}
			if e.ChargeStart != time.Date(2023, 1, 2, 3, 4, 5, 0, time.UTC).Unix() || e.ChargeProc != time.Date(2023, 2, 2, 3, 4, 5, 0, time.UTC).Unix() {
				t.Fatal("detail timestamps shifted")
			}
			for i, value := range e.Values {
				want := []uint32{0x11, 0x2233, 0x445566, 0x89abcdef}[i%4]
				if i == 0 {
					want = 0x10203040
				}
				if value != want {
					t.Fatal("PISC value lost", i, value)
				}
			}
		} else if item.DetailType != 0 || item.Equipment != nil {
			t.Fatal("base detail changed")
		}
		if n.Appearance.Type != 3 || n.GroupID != 0xabcdef12 || n.HP != 1234500 || n.SpawnEffect != .75 {
			t.Fatal("full item shifted following NPC fields")
		}
	}
	if count != 12 {
		t.Fatal("missing production fixtures", count)
	}
}
func TestFullItemTruncationAndUnknownDetailsFail(t *testing.T) {
	body := fixtures(t)["npc-full-equipment-27"]
	for size := 0; size < len(body); size++ {
		if _, err := DecodeNPC(body[:size]); err == nil {
			t.Fatal("truncation accepted", size)
		}
	}
	at := bytes.Index(body, []byte{0x88, 0x77, 0x66, 0x55})
	if at < 0 {
		t.Fatal("fixture item marker")
	}
	bad := append([]byte(nil), body...)
	bad[at+18] = 15
	if _, err := DecodeNPC(bad); err == nil {
		t.Fatal("unknown full-item detail silently skipped")
	}
	a, err := DecodeNPC(body)
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeNPC(body)
	if err != nil {
		t.Fatal(err)
	}
	a.Equipment[0].Full.Equipment.Values[0] = 999
	if b.Equipment[0].Full.Equipment.Values[0] == 999 {
		t.Fatal("mutable detail shared across actors")
	}
}
