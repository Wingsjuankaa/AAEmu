package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"

// SpawnerRules is a checked value view, shared with the offline scheduling
// replay and future live population controller. Missing fields are not defaults.
func (c *Content) SpawnerRules(templateID uint32) (spawn.Rules, error) {
	row, ok := c.spawners.FindID(int64(templateID))
	if !ok {
		return spawn.Rules{}, spawn.ErrSchedule
	}
	min, err := integer(c.spawners, row, "min_population")
	if err != nil {
		return spawn.Rules{}, err
	}
	max, err := integer(c.spawners, row, "maxPopulation")
	if err != nil {
		return spawn.Rules{}, err
	}
	lo, err := number(c.spawners, row, "spawn_delay_min")
	if err != nil {
		return spawn.Rules{}, err
	}
	hi, err := number(c.spawners, row, "spawn_delay_max")
	if err != nil {
		return spawn.Rules{}, err
	}
	r := spawn.Rules{Min: int(min), Max: int(max), DelayMin: lo, DelayMax: hi}
	return r, r.Validate()
}
