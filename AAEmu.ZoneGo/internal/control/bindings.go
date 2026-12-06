// Package control shares source spawner-control associations between logical
// Zones. It classifies cold-load flags, not live events, calendar authority or AI.
package control

import (
	"errors"
	"fmt"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
)

var ErrControl = errors.New("invalid source spawner control bindings")

const MaxPackBytes = 1 << 20

type ref struct{ parent, row uint32 }

type Coverage struct {
	Schedules, ScheduleLinks, Towers, Programs, Targets                 int
	IgnoredScheduleParents, IgnoredProgramParents, IgnoredTargetParents int
	NpcTargets, DoodadTargets, UnknownTargets                           int
	PackBytes, IndexLogicalBytes                                        int
	MemberPresenceBytes, IgnoredMemberParents                           int
}

// Bindings owns one projection and shared eight-byte association indexes. It
// borrows the ambient spawner table without copying its descriptors or strings.
type Bindings struct {
	pack                                                  *catalog.Catalog
	spawners, schedules, links, towers, programs, targets *catalog.Table
	scheduleIndex, programIndex, targetIndex              []ref
	coverage                                              Coverage
	membersPresent                                        []byte
}

var schema = []struct {
	name    string
	columns []string
}{
	{"game_schedules", []string{"id"}},
	{"game_schedule_spawners", []string{"id", "game_schedule_id", "spawner_id"}},
	{"tower_defs", []string{"id", "target_npc_spawner_id"}},
	{"tower_def_progs", []string{"id", "tower_def_id"}},
	{"tower_def_prog_spawn_targets", []string{"id", "tower_def_prog_id", "spawn_target_type", "spawn_target_id", "despawn_on_next_step"}},
}

func id(t *catalog.Table, row int, field string, nullable bool) (uint32, error) {
	v, err := t.Get(row, field)
	if err != nil || (!v.Valid && !nullable) || (v.Valid && (v.Kind != catalog.Integer || v.Integer < 0 || v.Integer > 0xffffffff)) {
		return 0, ErrControl
	}
	if !v.Valid {
		return 0, nil
	}
	return uint32(v.Integer), nil
}

// sourceBool matches the loader's sqlite3_column_text first-character test for
// observed text/null storage. Other storage is unsupported, never guessed.
func sourceBool(t *catalog.Table, row int, field string) (bool, error) {
	v, err := t.Get(row, field)
	if err != nil {
		return false, ErrControl
	}
	if !v.Valid {
		return false, nil
	}
	if v.Kind != catalog.Text {
		return false, ErrControl
	}
	return len(v.Text) > 0 && (v.Text[0] == 't' || v.Text[0] == 'T' || v.Text[0] == '1'), nil
}

func order(rows []ref) {
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].parent < rows[j].parent || rows[i].parent == rows[j].parent && rows[i].row < rows[j].row
	})
}
func children(rows []ref, parent uint32) []ref {
	start := sort.Search(len(rows), func(i int) bool { return rows[i].parent >= parent })
	end := start
	for end < len(rows) && rows[end].parent == parent {
		end++
	}
	return rows[start:end]
}

func New(pack, ambient *catalog.Catalog) (*Bindings, error) {
	if pack == nil || ambient == nil || pack.Bytes() > MaxPackBytes || len(pack.Tables()) != len(schema) {
		return nil, ErrControl
	}
	b := &Bindings{pack: pack}
	for _, s := range schema {
		t, ok := pack.Table(s.name)
		if !ok {
			return nil, ErrControl
		}
		want := append([]string(nil), s.columns...)
		sort.Strings(want)
		got := t.Columns()
		if len(got) != len(want) {
			return nil, ErrControl
		}
		for i := range got {
			if got[i] != want[i] {
				return nil, ErrControl
			}
		}
		for row := 0; row < t.Rows(); row++ {
			key, err := id(t, row, "id", false)
			if err != nil || key == 0 {
				return nil, ErrControl
			}
		}
	}
	b.spawners, _ = ambient.Table("npc_spawners")
	if b.spawners == nil {
		return nil, ErrControl
	}
	b.schedules, _ = pack.Table("game_schedules")
	members, ok := ambient.Table("npc_spawner_npcs")
	if !ok {
		return nil, ErrControl
	}
	b.membersPresent = make([]byte, (b.spawners.Rows()+7)/8)
	ignoredMembers := 0
	for row := 0; row < members.Rows(); row++ {
		parent, err := id(members, row, "npc_spawner_id", false)
		if err != nil {
			return nil, err
		}
		at, ok := b.spawners.FindID(int64(parent))
		if !ok {
			ignoredMembers++
			continue
		}
		b.membersPresent[at/8] |= 1 << uint(at%8)
	}
	b.links, _ = pack.Table("game_schedule_spawners")
	b.towers, _ = pack.Table("tower_defs")
	b.programs, _ = pack.Table("tower_def_progs")
	b.targets, _ = pack.Table("tower_def_prog_spawn_targets")
	b.coverage = Coverage{Schedules: b.schedules.Rows(), ScheduleLinks: b.links.Rows(), Towers: b.towers.Rows(), Programs: b.programs.Rows(), Targets: b.targets.Rows(), PackBytes: pack.Bytes()}
	for row := 0; row < b.links.Rows(); row++ {
		// Rows with missing schedule parents are omitted by the native loader.
		parent, e1 := id(b.links, row, "game_schedule_id", false)
		tpl, e2 := id(b.links, row, "spawner_id", false)
		if e1 != nil || e2 != nil {
			return nil, ErrControl
		}
		if _, ok := b.schedules.FindID(int64(parent)); !ok {
			b.coverage.IgnoredScheduleParents++
			continue
		}
		// The native link holds the raw template ID. A missing description has
		// no matching valid placement; it is not turned into a placement ID.
		b.scheduleIndex = append(b.scheduleIndex, ref{tpl, uint32(row)})
	}
	for row := 0; row < b.towers.Rows(); row++ {
		if _, err := id(b.towers, row, "target_npc_spawner_id", true); err != nil {
			return nil, err
		}
	}
	for row := 0; row < b.programs.Rows(); row++ {
		parent, err := id(b.programs, row, "tower_def_id", false)
		if err != nil {
			return nil, err
		}
		if _, ok := b.towers.FindID(int64(parent)); !ok {
			b.coverage.IgnoredProgramParents++
			continue
		}
		b.programIndex = append(b.programIndex, ref{parent, uint32(row)})
	}
	for row := 0; row < b.targets.Rows(); row++ {
		parent, e1 := id(b.targets, row, "tower_def_prog_id", false)
		target, e2 := id(b.targets, row, "spawn_target_id", true)
		kind, e3 := b.targets.Get(row, "spawn_target_type")
		_, e4 := sourceBool(b.targets, row, "despawn_on_next_step")
		if e1 != nil || e2 != nil || e3 != nil || !kind.Valid || kind.Kind != catalog.Text || e4 != nil {
			return nil, ErrControl
		}
		if _, ok := b.programs.FindID(int64(parent)); !ok {
			b.coverage.IgnoredTargetParents++
			continue
		}
		switch kind.Text {
		case "NpcSpawner":
			b.coverage.NpcTargets++
			if _, ok := b.spawners.FindID(int64(target)); !ok {
				return nil, fmt.Errorf("%w: unresolved NPC target descriptor %d", ErrControl, target)
			}
		case "DoodadAlmighty":
			b.coverage.DoodadTargets++
		default:
			b.coverage.UnknownTargets++ // Native unknown discriminator becomes 0, not NPC.
		}
		b.targetIndex = append(b.targetIndex, ref{parent, uint32(row)})
	}
	order(b.scheduleIndex)
	b.coverage.MemberPresenceBytes = len(b.membersPresent)
	b.coverage.IgnoredMemberParents = ignoredMembers
	order(b.programIndex)
	order(b.targetIndex)
	b.coverage.IndexLogicalBytes = 8 * (len(b.scheduleIndex) + len(b.programIndex) + len(b.targetIndex))
	return b, nil
}

func (b *Bindings) Coverage() Coverage { return b.coverage }

// MatchesAmbient prevents joining a plan to a different catalog generation.
func (b *Bindings) MatchesAmbient(c *catalog.Catalog) bool {
	if b == nil || c == nil {
		return false
	}
	t, ok := c.Table("npc_spawners")
	return ok && t == b.spawners
}

const (
	enabled byte = 1 << iota
	sourceActive
	tower
	schedule
	active
	initializable
	missingDescriptor
	emptyMembers
)

type Policy struct {
	SpawnerID, TemplateID                                     uint32
	Enabled, SourceActive, TowerDefense, GameSchedule, Active bool
	Initializable                                             bool
}

func (p Policy) SignalPolicy() spawn.SignalPolicy {
	return spawn.SignalPolicy{Enabled: p.Enabled, TowerDefense: p.TowerDefense, GameSchedule: p.GameSchedule}
}

type Summary struct {
	Placements, SourceInactive, TowerPlacements, SchedulePlacements, OverlapPlacements, ActivePlacements int
	SelectedTowerDefinitions, FlagBytes                                                                  int
	MissingDescriptors, EmptyMemberPlacements                                                            int
}

// Plan shares both the binding catalog and the already-required scene/ID index.
// Exactly one new flag byte per placement persists; template scratch is released.
// No runtime occupancy, active calendar set, timers or actor references are shared.
type Plan struct {
	bindings *Bindings
	scene    *placement.Scene
	flags    []byte
	summary  Summary
}

func (b *Bindings) Classify(scene *placement.Scene) (*Plan, error) {
	if b == nil || scene == nil {
		return nil, ErrControl
	}
	p := &Plan{bindings: b, scene: scene, flags: make([]byte, scene.Count())}
	byTemplate := make(map[uint32]byte, scene.Count())
	for row := 0; row < scene.Count(); row++ {
		place, _ := scene.Placement(row)
		if _, done := byTemplate[place.SpawnerType]; done {
			continue
		}
		source, ok := b.spawners.FindID(int64(place.SpawnerType))
		if !ok {
			byTemplate[place.SpawnerType] = missingDescriptor
			continue
		}
		on, err := sourceBool(b.spawners, source, "activation_state")
		if err != nil {
			return nil, err
		}
		f := enabled | initializable
		if on {
			f |= sourceActive | active
		}
		if len(children(b.scheduleIndex, place.SpawnerType)) > 0 {
			f |= schedule
			f &^= active
		}
		if b.membersPresent[source/8]&(1<<uint(source%8)) == 0 {
			f = emptyMembers
			if on {
				f |= sourceActive
			}
		}
		byTemplate[place.SpawnerType] = f
	}
	for row := 0; row < b.towers.Rows(); row++ {
		key, _ := id(b.towers, row, "id", false)
		seed, _ := id(b.towers, row, "target_npc_spawner_id", true)
		programs := children(b.programIndex, key)
		f, local := byTemplate[seed]
		if !local || f&initializable == 0 || len(programs) == 0 {
			continue
		}
		p.summary.SelectedTowerDefinitions++
		byTemplate[seed] = (f | tower) &^ active
		for _, program := range programs {
			pid, _ := id(b.programs, int(program.row), "id", false)
			for _, target := range children(b.targetIndex, pid) {
				kind, _ := b.targets.Get(int(target.row), "spawn_target_type")
				if kind.Text != "NpcSpawner" {
					continue
				}
				tpl, _ := id(b.targets, int(target.row), "spawn_target_id", true)
				if f, ok := byTemplate[tpl]; ok && f&initializable != 0 {
					byTemplate[tpl] = (f | tower) &^ active
				}
			}
		}
	}
	for row := range p.flags {
		place, _ := scene.Placement(row)
		f := byTemplate[place.SpawnerType]
		p.flags[row] = f
		if f&missingDescriptor != 0 {
			p.summary.MissingDescriptors++
		}
		if f&emptyMembers != 0 {
			p.summary.EmptyMemberPlacements++
		}
		if f&sourceActive == 0 && f&missingDescriptor == 0 {
			p.summary.SourceInactive++
		}
		if f&tower != 0 {
			p.summary.TowerPlacements++
		}
		if f&schedule != 0 {
			p.summary.SchedulePlacements++
		}
		if f&(tower|schedule) == tower|schedule {
			p.summary.OverlapPlacements++
		}
		if f&active != 0 {
			p.summary.ActivePlacements++
		}
	}
	p.summary.Placements = scene.Count()
	p.summary.FlagBytes = len(p.flags)
	return p, nil
}

func (p *Plan) Summary() Summary { return p.summary }
func (p *Plan) At(row int) (Policy, bool) {
	place, ok := p.scene.Placement(row)
	if !ok {
		return Policy{}, false
	}
	f := p.flags[row]
	return Policy{place.ID, place.SpawnerType, f&enabled != 0, f&sourceActive != 0, f&tower != 0, f&schedule != 0, f&active != 0, f&initializable != 0}, true
}
func (p *Plan) Find(id uint32) (Policy, bool) {
	row, ok := p.scene.FindRow(id)
	if !ok {
		return Policy{}, false
	}
	return p.At(row)
}
