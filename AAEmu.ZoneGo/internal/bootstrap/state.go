// Package bootstrap consumes the actual World bring-online sequence. It does
// not announce ZoneLoaded, create actors, or claim gameplay capabilities.
package bootstrap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

const (
	FactionList       uint16 = 0x0013
	RelationList      uint16 = 0x0014
	SpawnerList       uint16 = 0x0005
	TimeOfDay         uint16 = 0x0054
	DetailedTimeOfDay uint16 = 0x0055
	WorldGameTime     uint16 = 0x0085
	GimmickMovement   uint16 = 0x005C
)

var ErrBootstrap = errors.New("invalid or unsupported World bootstrap")

type Faction struct {
	ID, MotherID               uint32
	Name                       string
	OwnerID                    uint64
	OwnerName                  string
	UnitOwnerType              int8
	PoliticalSystem            byte
	CreatedUnix                int64
	AggroLink, DiplomacyTarget bool
	AllowChangeName            byte
	RenameUnix                 int64
	IntegrationFaction         bool
}
type Relation struct {
	ID, OtherID            uint32
	State, NextState       byte
	UpdateUnix, ChangeUnix int64
	UpdaterID              uint64
	UpdaterName            string
	ConfirmerID            uint64
	ConfirmerName          string
}
type Spawner struct {
	// Type is the saved NPC template, not the placement's spawner descriptor.
	ID, Type uint32
	State    byte
}
type Summary struct {
	Factions           int  `json:"factions"`
	Relations          int  `json:"relations"`
	PersistentSpawners int  `json:"persistent_spawners"`
	ClockSeeded        bool `json:"clock_seeded"`
	Complete           bool `json:"complete"`
	PendingMovements   int  `json:"pending_world_owned_movements"`
}

// PendingMovement is an authoritative World-owned pose, retained until its
// object definition/collision capability exists. It is not a simulated object.
type PendingMovement struct {
	ID, Time                  uint32
	X, Y                      int64 // Preserve fixed-point wire bits; do not infer a coordinate conversion.
	Z                         float32
	Rotation                  [4]float32
	Velocity, AngularVelocity [3]float32
	Scale                     float32
}
type State struct {
	factions                                             map[uint32]Faction
	relations                                            []Relation          // Preserve source rows/order, including directed-pair aliases.
	spawners                                             []Spawner           // Native application preserves chunk/row order.
	spawnerIDs                                           map[uint32]struct{} // Released after the final chunk.
	factionTotal, relationTotal                          uint32
	factionsSeen, relationsSeen, spawnerFinal, clockSeen bool
	hour                                                 float32
	detailed                                             [4]float32
	worldSeconds                                         uint32
	pendingMovements                                     map[uint32]PendingMovement
}

func New() *State {
	return &State{factions: map[uint32]Faction{}, spawnerIDs: map[uint32]struct{}{}, pendingMovements: map[uint32]PendingMovement{}}
}

// PersistentSpawners exposes a detached, ordered snapshot only after last=1.
// Reading it does not apply restoration or grant simulation capabilities.
func (s *State) PersistentSpawners() ([]Spawner, bool) {
	if !s.spawnerFinal {
		return nil, false
	}
	return append([]Spawner(nil), s.spawners...), true
}
func (s *State) Complete() bool {
	return s.factionsSeen && uint32(len(s.factions)) == s.factionTotal && s.relationsSeen &&
		uint32(len(s.relations)) == s.relationTotal && s.spawnerFinal && s.clockSeen
}
func (s *State) Summary() Summary {
	return Summary{len(s.factions), len(s.relations), len(s.spawners), s.clockSeen, s.Complete(), len(s.pendingMovements)}
}

type reader struct {
	b   []byte
	pos int
	err bool
}

func (r *reader) take(n int) []byte {
	if n < 0 || n > len(r.b)-r.pos {
		r.err = true
		return nil
	}
	b := r.b[r.pos : r.pos+n]
	r.pos += n
	return b
}
func (r *reader) u8() byte {
	b := r.take(1)
	if r.err {
		return 0
	}
	return b[0]
}
func (r *reader) u16() uint16 {
	b := r.take(2)
	if r.err {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}
func (r *reader) u32() uint32 {
	b := r.take(4)
	if r.err {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}
func (r *reader) u64() uint64 {
	b := r.take(8)
	if r.err {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}
func (r *reader) boolean() bool { return r.u8() != 0 }
func (r *reader) text() string {
	n := r.u16()
	if n > 32767 {
		r.err = true
		return ""
	} // Current PacketStream string length is signed i16.
	b := r.take(int(n))
	if !utf8.Valid(b) {
		r.err = true
	}
	return strings.Trim(string(b), "\x00")
}
func (r *reader) done() bool { return !r.err && r.pos == len(r.b) }

func (s *State) Apply(frame wire.Frame) error {
	if len(frame.Body) > wire.MaxBodyBytes {
		return ErrBootstrap
	}
	r := reader{b: frame.Body}
	switch frame.Opcode {
	case FactionList:
		total, count := r.u32(), int(r.u8())
		if total > 65536 || count > 20 || (s.factionsSeen && total != s.factionTotal) || uint64(len(s.factions)+count) > uint64(total) {
			return ErrBootstrap
		}
		rows := make([]Faction, count)
		seen := map[uint32]bool{}
		for i := range rows {
			rows[i] = Faction{r.u32(), r.u32(), r.text(), r.u64(), r.text(), int8(r.u8()), r.u8(), int64(r.u64()), r.boolean(), r.boolean(), r.u8(), int64(r.u64()), r.boolean()}
			id := rows[i].ID
			if _, exists := s.factions[id]; exists || seen[id] {
				return ErrBootstrap
			}
			seen[id] = true
		}
		if !r.done() || (count == 0 && total != uint32(len(s.factions))) {
			return ErrBootstrap
		}
		for _, row := range rows {
			s.factions[row.ID] = row
		}
		s.factionTotal = total
		s.factionsSeen = true
	case RelationList:
		total, count := r.u32(), int(r.u8())
		if total > 262144 || count > 200 || (s.relationsSeen && total != s.relationTotal) || uint64(len(s.relations)+count) > uint64(total) {
			return ErrBootstrap
		}
		rows := make([]Relation, count)
		for i := range rows {
			rows[i] = Relation{r.u32(), r.u32(), r.u8(), r.u8(), int64(r.u64()), int64(r.u64()), r.u64(), r.text(), r.u64(), r.text()}
			if rows[i].ID > rows[i].OtherID {
				return ErrBootstrap
			}
		}
		if !r.done() || (count == 0 && total != uint32(len(s.relations))) {
			return ErrBootstrap
		}
		s.relations = append(s.relations, rows...)
		s.relationTotal = total
		s.relationsSeen = true
	case SpawnerList:
		last, count := r.u8(), int(r.u8())
		if last > 1 || count > 100 || s.spawnerFinal || len(s.spawners)+count > 262144 {
			return ErrBootstrap
		}
		rows := make([]Spawner, count)
		seen := map[uint32]bool{}
		for i := range rows {
			rows[i] = Spawner{r.u32(), r.u32(), r.u8()}
			if _, exists := s.spawnerIDs[rows[i].ID]; exists || seen[rows[i].ID] {
				return ErrBootstrap
			}
			seen[rows[i].ID] = true
		}
		if !r.done() || (last == 0 && count == 0) {
			return ErrBootstrap
		}
		for _, row := range rows {
			s.spawnerIDs[row.ID] = struct{}{}
		}
		s.spawners = append(s.spawners, rows...)
		s.spawnerFinal = last == 1
		if s.spawnerFinal {
			s.spawnerIDs = nil
		}
	case TimeOfDay:
		value := math.Float32frombits(r.u32())
		if !r.done() || !finite(value) {
			return ErrBootstrap
		}
		s.hour = value
	case DetailedTimeOfDay:
		var values [4]float32
		for i := range values {
			values[i] = math.Float32frombits(r.u32())
			if !finite(values[i]) {
				return ErrBootstrap
			}
		}
		if !r.done() {
			return ErrBootstrap
		}
		s.detailed = values
	case WorldGameTime:
		seconds := r.u32()
		if !r.done() || seconds >= 86400 {
			return ErrBootstrap
		}
		s.worldSeconds = seconds
		s.clockSeen = true
	case GimmickMovement:
		movement := PendingMovement{ID: r.u32(), Time: r.u32(), X: int64(r.u64()), Y: int64(r.u64()), Z: math.Float32frombits(r.u32())}
		for i := range movement.Rotation {
			movement.Rotation[i] = math.Float32frombits(r.u32())
			if !finite(movement.Rotation[i]) {
				return ErrBootstrap
			}
		}
		for i := range movement.Velocity {
			movement.Velocity[i] = math.Float32frombits(r.u32())
			if !finite(movement.Velocity[i]) {
				return ErrBootstrap
			}
		}
		for i := range movement.AngularVelocity {
			movement.AngularVelocity[i] = math.Float32frombits(r.u32())
			if !finite(movement.AngularVelocity[i]) {
				return ErrBootstrap
			}
		}
		movement.Scale = math.Float32frombits(r.u32())
		if !r.done() || !finite(movement.Z) || !finite(movement.Scale) {
			return ErrBootstrap
		}
		if _, exists := s.pendingMovements[movement.ID]; !exists && len(s.pendingMovements) >= 65536 {
			return ErrBootstrap
		}
		s.pendingMovements[movement.ID] = movement
	default:
		return fmt.Errorf("%w: opcode 0x%04X", ErrBootstrap, frame.Opcode)
	}
	return nil
}

func finite(f float32) bool { return !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) }
