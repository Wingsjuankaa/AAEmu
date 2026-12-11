package entity

import (
	"math"
	"reflect"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func spawnCacheRefLab(id uint32) GoActorRef {
	return GoActorRef{Epoch: 1, WorldToken: uint64(id), Generation: 1, LocalSession: 1, ZoneID: 179, ID: id, Kind: wire.GoActorNPC}
}
func spawnCacheFixtureLab(t *testing.T) (*SpawnActorCacheLab, [32]byte, OriginalSpawnOccupancySpatialQueryLab) {
	t.Helper()
	scope := [32]byte{1}
	c, err := NewSpawnActorCacheLab(scope, SpawnActorCacheConfigLab{InverseCellSize: 1, NX: 8, NY: 8, Banks: 2, MaxEntries: 128, MaxQueryCells: 64})
	if err != nil {
		t.Fatal(err)
	}
	shape, err := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	if err != nil {
		t.Fatal(err)
	}
	q, err := NewOriginalSpawnOccupancySpatialQueryLab([3]float32{2, 2, 0}, shape)
	if err != nil {
		t.Fatal(err)
	}
	return c, scope, q
}
func cacheIDsLab(refs []GoActorRef) []uint32 {
	ids := make([]uint32, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	return ids
}

func TestSpawnActorCachePreservesCellVectorOrderAndSwapLastLab(t *testing.T) {
	c, scope, q := spawnCacheFixtureLab(t)
	for _, row := range []struct {
		id uint32
		p  [3]float32
	}{{3, [3]float32{2.5, 1.5, 0}}, {2, [3]float32{1.5, 2.5, 0}}, {4, [3]float32{2.5, 2.5, 0}}, {1, [3]float32{1.5, 1.5, 0}}, {5, [3]float32{2.6, 2.6, 0}}} {
		if changed, err := c.Insert(scope, spawnCacheRefLab(row.id), 1, row.p); err != nil || !changed {
			t.Fatal(row, err)
		}
	}
	player := spawnCacheRefLab(6)
	player.Kind = wire.GoActorCharacter
	if _, err := c.Insert(scope, player, 0, [3]float32{2, 2, 0}); err != nil {
		t.Fatal(err)
	}
	scratch := make([]GoActorRef, 0, 50)
	refs, count, err := c.Candidates(scope, q, scratch)
	if err != nil || count != 5 || !reflect.DeepEqual(cacheIDsLab(refs), []uint32{1, 2, 3, 4, 5}) {
		t.Fatal("X outer/Y inner/vector order, bank0 excluded", cacheIDsLab(refs), count, err)
	}
	if _, err := c.Remove(scope, spawnCacheRefLab(4)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Insert(scope, spawnCacheRefLab(7), 1, [3]float32{2.7, 2.7, 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Remove(scope, spawnCacheRefLab(5)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Move(scope, spawnCacheRefLab(7), [3]float32{2.8, 2.8, 0}); err != nil {
		t.Fatal("swap-last handle not updated", err)
	}
	if _, err := c.Move(scope, spawnCacheRefLab(3), [3]float32{1.8, 1.8, 0}); err != nil {
		t.Fatal(err)
	}
	refs, count, err = c.Candidates(scope, q, scratch)
	if err != nil || count != 4 || !reflect.DeepEqual(cacheIDsLab(refs), []uint32{1, 3, 2, 7}) {
		t.Fatal("cell crossing must append; moved handle must remain coherent", cacheIDsLab(refs), count, err)
	}
	if changed, err := c.Insert(scope, spawnCacheRefLab(7), 99, [3]float32{float32(math.NaN()), 0, 0}); err != nil || changed {
		t.Fatal("already inserted native handle must be a no-op", err)
	}
	if _, err := c.Move(scope, spawnCacheRefLab(1), [3]float32{1.5, 1.5, 3}); err != nil {
		t.Fatal(err)
	}
	refs, count, err = c.Candidates(scope, q, scratch)
	if err != nil || count != 3 || !reflect.DeepEqual(cacheIDsLab(refs), []uint32{3, 2, 7}) {
		t.Fatal("cached Z, not XY/latest unrelated pose", cacheIDsLab(refs), count, err)
	}
}

func TestSpawnActorCacheCountsBeforeFiltersAndBoundsPairScratchLab(t *testing.T) {
	c, scope, q := spawnCacheFixtureLab(t)
	for n := uint32(1); n <= 51; n++ {
		if _, err := c.Insert(scope, spawnCacheRefLab(n), 1, [3]float32{2, 2, 0}); err != nil {
			t.Fatal(err)
		}
	}
	scratch := make([]GoActorRef, 0, 50)
	refs, count, err := c.Candidates(scope, q, scratch)
	if err != nil || count != 51 || refs != nil {
		t.Fatal("native caller rejects>50 without pair reads", len(refs), count, err)
	}
	if _, err := c.Remove(scope, spawnCacheRefLab(51)); err != nil {
		t.Fatal(err)
	}
	refs, count, err = c.Candidates(scope, q, scratch)
	if err != nil || count != 50 || len(refs) != 50 {
		t.Fatal("exactly50 must retain all ordered pair candidates", len(refs), count, err)
	}
	for i, r := range refs {
		if r.ID != uint32(i+1) {
			t.Fatal("candidate order", i, r)
		}
	}
	if _, _, err := c.Candidates(scope, q, nil); err == nil {
		t.Fatal("insufficient pair scratch masqueraded as empty")
	}
	if allocations := testing.AllocsPerRun(100, func() {
		_, _, err := c.Candidates(scope, q, scratch)
		if err != nil {
			panic(err)
		}
	}); allocations != 0 {
		t.Fatal("query allocated despite caller scratch", allocations)
	}
}

func TestSpawnActorCacheDoesNotInsertOnMoveOrRetireReplacementLifeLab(t *testing.T) {
	c, scope, q := spawnCacheFixtureLab(t)
	old := spawnCacheRefLab(1)
	if changed, err := c.Move(scope, old, [3]float32{float32(math.NaN()), 0, 0}); err != nil || changed || c.Stats().Entries != 0 {
		t.Fatal("unregistered handle was inserted or evaluated", err)
	}
	c.Insert(scope, old, 1, [3]float32{2, 2, 0})
	c.Remove(scope, old)
	replacement := old
	replacement.Generation++
	replacement.WorldToken++
	c.Insert(scope, replacement, 1, [3]float32{2, 2, 0})
	if changed, err := c.Remove(scope, old); err != nil || changed {
		t.Fatal("stale life removed replacement", err)
	}
	if changed, err := c.Move(scope, old, [3]float32{3, 3, 0}); err != nil || changed {
		t.Fatal("stale life moved replacement", err)
	}
	refs, count, err := c.Candidates(scope, q, make([]GoActorRef, 0, 50))
	if err != nil || count != 1 || len(refs) != 1 || refs[0] != replacement {
		t.Fatal(refs, count, err)
	}
	if _, _, err := c.Candidates([32]byte{2}, q, make([]GoActorRef, 0, 50)); err == nil {
		t.Fatal("wrong scope queried index")
	}
	c.Close()
	if c.Stats() != (SpawnActorCacheStatsLab{Closed: true}) {
		t.Fatal("close retained index entries", c.Stats())
	}
	if _, _, err := c.Candidates(scope, q, nil); err == nil {
		t.Fatal("closed index became a valid empty native bank")
	}
}

func TestSpawnActorCacheSparseConstructionAndAtomicBudgetErrorsLab(t *testing.T) {
	scope := [32]byte{1}
	config := SpawnActorCacheConfigLab{InverseCellSize: 1.0 / 64, NX: 32768, NY: 32768, Banks: 10, MaxEntries: 1, MaxQueryCells: 64}
	c, err := NewSpawnActorCacheLab(scope, config)
	if err != nil || c.Stats().OccupiedCells != 0 {
		t.Fatal("empty grid should not allocate a dense cell array", err)
	}
	if _, err := c.Insert(scope, spawnCacheRefLab(1), 1, [3]float32{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	before := c.Stats()
	if _, err := c.Insert(scope, spawnCacheRefLab(2), 1, [3]float32{4, 5, 6}); err == nil || c.Stats() != before {
		t.Fatal("entry budget failure mutated cache")
	}
	if _, err := c.Move(scope, spawnCacheRefLab(1), [3]float32{float32(math.NaN()), 0, 0}); err == nil || c.Stats() != before {
		t.Fatal("invalid update mutated cache")
	}
	if _, err := c.Remove(scope, spawnCacheRefLab(1)); err != nil || c.Stats().OccupiedCells != 0 {
		t.Fatal("empty cell retained", err)
	}
	config.InverseCellSize = 1
	config.MaxQueryCells = 1
	c, err = NewSpawnActorCacheLab(scope, config)
	if err != nil {
		t.Fatal(err)
	}
	shape, _ := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	q, _ := NewOriginalSpawnOccupancySpatialQueryLab([3]float32{2, 2, 0}, shape)
	if _, _, err := c.Candidates(scope, q, nil); err == nil {
		t.Fatal("query budget failure became a complete empty result")
	}
	config.NX = 32769
	if _, err := NewSpawnActorCacheLab(scope, config); err == nil {
		t.Fatal("unsupported signed16 handle coordinate domain")
	}
}
