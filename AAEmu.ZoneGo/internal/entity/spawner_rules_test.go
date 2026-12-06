package entity

import "testing"

func TestSpawnerScheduleRulesNeverDefaultMissingSourceFields(t *testing.T) {
	c := syntheticContent(t)
	if _, err := c.SpawnerRules(9075); err == nil {
		t.Fatal("missing delay/minimum fields became zero defaults")
	}
	if _, err := c.SpawnerRules(0xffffffff); err == nil {
		t.Fatal("missing spawner accepted")
	}
}
