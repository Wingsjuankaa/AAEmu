package entity

import (
	"errors"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrSpawnActorCacheLab = errors.New("unqualified spawn actor cache scope/input/budget")

// All configuration comes from the caller's qualified index. These are portable
// laboratory budgets, not asserted native population/grid limits or defaults.
type SpawnActorCacheConfigLab struct {
	InverseCellSize float32
	NX, NY          int32
	Banks           uint16
	MaxEntries      int
	MaxQueryCells   int
}

type spawnActorCellLab struct {
	bank uint16
	x, y int32
}
type spawnActorCachedEntryLab struct {
	ref      GoActorRef
	position [3]float32
}
type spawnActorCacheLocationLab struct {
	cell spawnActorCellLab
	slot int
}

// SpawnActorCacheLab stores only life references and the SOURCE index's cached
// positions. Empty cells consume no per-cell arrays. It owns no actors, bodies,
// HP, templates or second Registry. Caller-confined to the existing owner loop.
// A scope/complete scan is not a certificate of native bank completeness.
type SpawnActorCacheLab struct {
	scope     [32]byte
	config    SpawnActorCacheConfigLab
	cells     map[spawnActorCellLab][]spawnActorCachedEntryLab
	locations map[GoActorRef]spawnActorCacheLocationLab
	bankOne   int
	closed    bool
}

func NewSpawnActorCacheLab(scope [32]byte, config SpawnActorCacheConfigLab) (*SpawnActorCacheLab, error) {
	if scope == ([32]byte{}) || !finiteNumber(config.InverseCellSize) || config.InverseCellSize <= 0 || config.NX <= 0 || config.NY <= 0 || config.NX > 32768 || config.NY > 32768 || config.Banks < 2 || config.Banks > 256 || config.MaxEntries <= 0 || config.MaxEntries > 1<<20 || config.MaxQueryCells <= 0 || config.MaxQueryCells > 1<<20 {
		return nil, ErrSpawnActorCacheLab
	}
	return &SpawnActorCacheLab{scope: scope, config: config, cells: make(map[spawnActorCellLab][]spawnActorCachedEntryLab), locations: make(map[GoActorRef]spawnActorCacheLocationLab)}, nil
}

func (s *SpawnActorCacheLab) check(scope [32]byte) bool {
	return s != nil && !s.closed && scope != ([32]byte{}) && scope == s.scope
}
func spawnActorCacheRefLab(r GoActorRef) bool {
	return r.Epoch != 0 && r.LocalSession != 0 && r.WorldToken != 0 && r.Generation != 0 && r.ZoneID > 0 && r.ID > 0 && r.ID <= 0xffffff && (r.Kind == wire.GoActorNPC || r.Kind == wire.GoActorCharacter)
}
func (s *SpawnActorCacheLab) cell(bank uint16, position [3]float32) (spawnActorCellLab, error) {
	if bank >= s.config.Banks || !finiteNumber(position[0]) || !finiteNumber(position[1]) || !finiteNumber(position[2]) {
		return spawnActorCellLab{}, ErrSpawnActorCacheLab
	}
	x, err := originalSpawnSpatialCellIndexLab(float32(position[0]*s.config.InverseCellSize), s.config.NX)
	if err != nil {
		return spawnActorCellLab{}, err
	}
	y, err := originalSpawnSpatialCellIndexLab(float32(position[1]*s.config.InverseCellSize), s.config.NY)
	return spawnActorCellLab{bank: bank, x: x, y: y}, err
}

// Insert mirrors39d2dbc0's append/no-op rule. Source membership must already be
// qualified by the producer; Kind/visibility are not silently used as a bank ID.
func (s *SpawnActorCacheLab) Insert(scope [32]byte, ref GoActorRef, bank uint16, position [3]float32) (bool, error) {
	if !s.check(scope) || !spawnActorCacheRefLab(ref) {
		return false, ErrSpawnActorCacheLab
	}
	if _, exists := s.locations[ref]; exists {
		return false, nil
	}
	cell, err := s.cell(bank, position)
	if err != nil {
		return false, err
	}
	if len(s.locations) >= s.config.MaxEntries || len(s.cells[cell]) >= 32768 {
		return false, ErrSpawnActorCacheLab
	}
	s.append(cell, spawnActorCachedEntryLab{ref, position})
	return true, nil
}
func (s *SpawnActorCacheLab) append(cell spawnActorCellLab, entry spawnActorCachedEntryLab) {
	rows := s.cells[cell]
	s.locations[entry.ref] = spawnActorCacheLocationLab{cell, len(rows)}
	s.cells[cell] = append(rows, entry)
	if cell.bank == 1 {
		s.bankOne++
	}
}
func (s *SpawnActorCacheLab) remove(ref GoActorRef, loc spawnActorCacheLocationLab) {
	rows := s.cells[loc.cell]
	last := len(rows) - 1
	if loc.slot != last {
		rows[loc.slot] = rows[last]
		s.locations[rows[loc.slot].ref] = spawnActorCacheLocationLab{loc.cell, loc.slot}
	}
	rows[last] = spawnActorCachedEntryLab{}
	if last == 0 {
		delete(s.cells, loc.cell)
	} else {
		s.cells[loc.cell] = rows[:last]
	}
	delete(s.locations, ref)
	if loc.cell.bank == 1 {
		s.bankOne--
	}
}

// Remove mirrors39d2d8c0: swap-last changes order and updates the moved handle.
// A stale full-life reference cannot remove a replacement using the same ObjID.
func (s *SpawnActorCacheLab) Remove(scope [32]byte, ref GoActorRef) (bool, error) {
	if !s.check(scope) {
		return false, ErrSpawnActorCacheLab
	}
	loc, exists := s.locations[ref]
	if !exists {
		return false, nil
	}
	s.remove(ref, loc)
	return true, nil
}

// Move is39d2dd60's explicit cache update, never an implicit insertion. Same
// cell retains order; a crossing removes then appends to the destination cell.
// Portable budget/input failure is checked before mutation.
func (s *SpawnActorCacheLab) Move(scope [32]byte, ref GoActorRef, position [3]float32) (bool, error) {
	if !s.check(scope) {
		return false, ErrSpawnActorCacheLab
	}
	loc, exists := s.locations[ref]
	if !exists {
		return false, nil
	}
	cell, err := s.cell(loc.cell.bank, position)
	if err != nil {
		return false, err
	}
	if cell == loc.cell {
		s.cells[cell][loc.slot].position = position
		return true, nil
	}
	if len(s.cells[cell]) >= 32768 {
		return false, ErrSpawnActorCacheLab
	}
	s.remove(ref, loc)
	s.append(cell, spawnActorCachedEntryLab{ref, position})
	return true, nil
}

// Candidates is the39347670 caller profile, not a general replacement for
// 39325250: dst must start empty. It counts ALL matches before any actor/body
// filter, preserving X/Y/vector order. Only up to50 refs are needed: >50 returns
// nil with the full count, since that caller rejects without reading any pair.
// Count0 means only "none in this cache"; no WorldClear/native-domain claim.
func (s *SpawnActorCacheLab) Candidates(scope [32]byte, query OriginalSpawnOccupancySpatialQueryLab, dst []GoActorRef) ([]GoActorRef, int, error) {
	if !s.check(scope) || len(dst) != 0 || cap(dst) < min(50, s.bankOne) {
		return nil, 0, ErrSpawnActorCacheLab
	}
	r, err := query.CellRange(s.config.InverseCellSize, s.config.NX, s.config.NY)
	if err != nil {
		return nil, 0, err
	}
	if int64(r.MaxX-r.MinX+1)*int64(r.MaxY-r.MinY+1) > int64(s.config.MaxQueryCells) {
		return nil, 0, ErrSpawnActorCacheLab
	}
	count := 0
	for x := r.MinX; x <= r.MaxX; x++ {
		for y := r.MinY; y <= r.MaxY; y++ {
			for _, entry := range s.cells[spawnActorCellLab{bank: 1, x: x, y: y}] {
				inside, e := query.ContainsCachedPosition(entry.position)
				if e != nil {
					return nil, 0, e
				}
				if inside {
					count++
					if count <= 50 {
						dst = append(dst, entry.ref)
					}
				}
			}
		}
	}
	if count > 50 {
		return nil, count, nil
	}
	return dst, count, nil
}

type SpawnActorCacheStatsLab struct {
	Entries, BankOne, OccupiedCells int
	Closed                          bool
}

func (s *SpawnActorCacheLab) Stats() SpawnActorCacheStatsLab {
	if s == nil {
		return SpawnActorCacheStatsLab{Closed: true}
	}
	return SpawnActorCacheStatsLab{len(s.locations), s.bankOne, len(s.cells), s.closed}
}
func (s *SpawnActorCacheLab) Close() {
	if s != nil {
		clear(s.cells)
		clear(s.locations)
		s.cells = nil
		s.locations = nil
		s.scope = [32]byte{}
		s.bankOne = 0
		s.closed = true
	}
}
