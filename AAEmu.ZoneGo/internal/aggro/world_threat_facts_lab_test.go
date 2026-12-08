package aggro

import (
	"crypto/sha256"
	"errors"
	"math"
	"reflect"
	"sync"
	"testing"
	"unsafe"
)

func factsScope() WorldThreatFactsScopeLab {
	return WorldThreatFactsScopeLab{Epoch: 7, LocalSession: 3, ZoneID: 61, InstanceID: 9}
}
func factsKey(id uint32, kind uint8) WorldThreatFactsLifeKey {
	return WorldThreatFactsLifeKey{Token: uint64(id) + 1000, Generation: 1, ID: id, Kind: kind}
}
func factsTable(t testing.TB, owners, rows, relations int) *WorldThreatFactsLab {
	t.Helper()
	v, e := NewWorldThreatFactsLab(factsScope(), WorldThreatFactsLimitsLab{owners, rows, relations})
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func factsSnapshot(owner WorldThreatFactsLifeKey, seq, rev, prev uint64, rows ...WorldThreatFactsRowLab) WorldThreatFactsSnapshotLab {
	return WorldThreatFactsSnapshotLab{Scope: factsScope(), Sequence: seq, WorldRevision: rev, PreviousRevision: prev, Owner: owner, Baseline: prev == 0, Rows: rows}
}
func factsApply(t testing.TB, v *WorldThreatFactsLab, s WorldThreatFactsSnapshotLab) WorldThreatFactsAckLab {
	t.Helper()
	h := worldThreatResolvedDigestLab(s)
	a, replay, e := v.ApplySnapshot(s, h)
	if e != nil || replay {
		t.Fatalf("apply: replay=%v %v", replay, e)
	}
	return a
}

func TestWorldThreatFactsOwnerStateDistinguishesUnknownPrunedAndEmpty(t *testing.T) {
	v := factsTable(t, 2, 2, 4)
	o, source := factsKey(100, 1), factsKey(10, 0)
	if state, err := v.State(o); !errors.Is(err, ErrWorldThreatFactsLifeLab) || state != (WorldThreatFactsOwnerStateLab{}) {
		t.Fatal("absent is not known empty", state, err)
	}
	factsApply(t, v, factsSnapshot(o, 1, 10, 0, WorldThreatFactsRowLab{Source: source, Direct: 1}))
	state, err := v.State(o)
	if err != nil || state.Owner != o || state.WorldRevision != 10 || state.RowCount != 1 || state.OwnerDead || state.OperationallyPruned {
		t.Fatal(state, err)
	}
	for _, wrong := range []WorldThreatFactsLifeKey{{Token: o.Token, Generation: o.Generation + 1, ID: o.ID, Kind: o.Kind}, {Token: o.Token, Generation: o.Generation, ID: o.ID + 1, Kind: o.Kind}, {Token: o.Token + 1, Generation: o.Generation, ID: o.ID, Kind: o.Kind}} {
		if _, err := v.State(wrong); !errors.Is(err, ErrWorldThreatFactsLifeLab) {
			t.Fatal("nonexact owner", err)
		}
	}
	if allocations := testing.AllocsPerRun(1000, func() {
		if _, err := v.State(o); err != nil {
			panic(err)
		}
	}); allocations != 0 {
		t.Fatal("scalar state allocated", allocations)
	}
	if _, err := v.RemoveLife(source); err != nil {
		t.Fatal(err)
	}
	pruned, err := v.State(o)
	if err != nil || pruned.RowCount != 0 || pruned.WorldRevision != 10 || !pruned.OperationallyPruned || pruned.OwnerDead {
		t.Fatal("retire purge is not canonical empty", pruned, err)
	}
	bad := factsSnapshot(o, 2, 20, 9)
	if _, _, err := v.ApplySnapshot(bad, [32]byte{}); err == nil {
		t.Fatal("bad revision accepted")
	}
	if after, err := v.State(o); err != nil || after != pruned {
		t.Fatal("failed commit changed scalar state", after, err)
	}
	empty := factsSnapshot(o, 2, 20, 10)
	factsApply(t, v, empty)
	state, err = v.State(o)
	if err != nil || state.RowCount != 0 || state.WorldRevision != 20 || state.OperationallyPruned || state.OwnerDead {
		t.Fatal("fresh canonical empty", state, err)
	}
	if _, replay, err := v.ApplySnapshot(empty, worldThreatResolvedDigestLab(empty)); err != nil || !replay {
		t.Fatal("exact empty replay", replay, err)
	}
	if after, err := v.State(o); err != nil || after != state {
		t.Fatal("replay changed state", after, err)
	}
	dead := factsSnapshot(o, 3, 30, 20)
	dead.OwnerDead = true
	factsApply(t, v, dead)
	if state, err := v.State(o); err != nil || !state.OwnerDead || state.RowCount != 0 {
		t.Fatal("terminal empty not marked", state, err)
	}
	if _, err := v.RemoveLife(o); err != nil {
		t.Fatal(err)
	}
	if _, err := v.State(o); !errors.Is(err, ErrWorldThreatFactsLifeLab) {
		t.Fatal("retired owner still known", err)
	}
	next := o
	next.Token++
	next.Generation++
	factsApply(t, v, factsSnapshot(next, 4, 2, 0))
	if _, err := v.State(o); !errors.Is(err, ErrWorldThreatFactsLifeLab) {
		t.Fatal("old owner aliases new life", err)
	}
	if state, err := v.State(next); err != nil || state.Owner != next || state.WorldRevision != 2 || state.OwnerDead {
		t.Fatal("new life state", state, err)
	}
	v.Close()
	if _, err := v.State(next); !errors.Is(err, ErrWorldThreatFactsLab) {
		t.Fatal("closed state", err)
	}
}

func TestWorldThreatFactsAbsoluteRevisionsAndReplay(t *testing.T) {
	v := factsTable(t, 4, 4, 8)
	o := factsKey(100, 1)
	p := factsKey(10, 0)
	s := factsSnapshot(o, 1, 37, 0, WorldThreatFactsRowLab{Source: p, Damage: math.MinInt32, Heal: math.MaxInt32, Direct: -1}, WorldThreatFactsRowLab{Source: o, Direct: -7})
	h := sha256.Sum256([]byte("canonical wire body"))
	a, replayed, e := v.ApplySnapshot(s, h)
	if e != nil || replayed || a.RowCount != 2 || a.SnapshotSHA256 != h || a.Scope != factsScope() {
		t.Fatal(a, replayed, e)
	}
	before := v.Summary()
	same, replayed, e := v.ApplySnapshot(s, h)
	if e != nil || !replayed || same != a || v.Summary() != before {
		t.Fatal("exact replay", e)
	}
	changed := s
	changed.Rows = append([]WorldThreatFactsRowLab(nil), s.Rows...)
	changed.Rows[0].Direct++
	if _, _, e = v.ApplySnapshot(changed, h); !errors.Is(e, ErrWorldThreatFactsSequenceLab) {
		t.Fatal("same hash changed DTO", e)
	}
	wrongHash := h
	wrongHash[0]++
	if _, _, e = v.ApplySnapshot(s, wrongHash); !errors.Is(e, ErrWorldThreatFactsSequenceLab) {
		t.Fatal("hash conflict", e)
	}
	s.Rows[0].Direct = 1234 // detached input ownership
	row, ok, e := v.Lookup(o, p)
	if e != nil || !ok || row.Total() != -2 || row.Direct != -1 {
		t.Fatal("absolute raw words/alias", row, e)
	}
	snapshot, e := v.Snapshot(o)
	if e != nil {
		t.Fatal(e)
	}
	snapshot.Rows[0].Direct = 555
	row, _, _ = v.Lookup(o, p)
	if row.Direct != -1 {
		t.Fatal("snapshot alias")
	}
	next := factsSnapshot(o, 2, 999, 37, WorldThreatFactsRowLab{Source: p, Damage: 1, Heal: 2, Direct: 3})
	factsApply(t, v, next)
	row, _, _ = v.Lookup(o, p)
	if row.Direct != 3 || row.Total() != 6 {
		t.Fatal("absolute, not additive")
	}
	reject := factsSnapshot(o, 3, 1000, 38)
	sum := v.Summary()
	if _, _, e = v.ApplySnapshot(reject, h); !errors.Is(e, ErrWorldThreatFactsRevisionLab) || v.Summary() != sum {
		t.Fatal("previous exact", e)
	}
	reject = factsSnapshot(o, 3, 1000, 0)
	if _, _, e = v.ApplySnapshot(reject, h); e == nil {
		t.Fatal("second baseline")
	}
	next = factsSnapshot(o, 3, WorldThreatFactsMaxCounterLab, 999)
	factsApply(t, v, next)
	if _, e = v.RemoveLife(o); e != nil {
		t.Fatal("cleanup at max World rev", e)
	}
	if v.Summary().Owners != 0 || v.Summary().Relations != 0 || v.Summary().Lives != 0 {
		t.Fatal(v.Summary())
	}
}
func TestWorldThreatFactsTerminalAndPurge(t *testing.T) {
	v := factsTable(t, 5, 4, 10)
	o := factsKey(100, 1)
	other := factsKey(200, 1)
	p := factsKey(10, 0)
	factsApply(t, v, factsSnapshot(o, 1, 10, 0, WorldThreatFactsRowLab{Source: p, Direct: 1}))
	factsApply(t, v, factsSnapshot(other, 2, 20, 0, WorldThreatFactsRowLab{Source: p, Damage: 3}, WorldThreatFactsRowLab{Source: o, Direct: 4}))
	dead := factsSnapshot(o, 3, 30, 10)
	dead.OwnerDead = true
	factsApply(t, v, dead)
	isDead, e := v.IsTerminal(o)
	if e != nil || !isDead {
		t.Fatal(e)
	}
	x, e := v.Snapshot(other)
	if e != nil || x.WorldRevision != 20 || !x.OperationallyPruned || len(x.Rows) != 1 || x.Rows[0].Source != p {
		t.Fatal("source death purge cannot invent World revision", x, e)
	}
	alive := factsSnapshot(o, 4, 31, 30)
	if _, _, e = v.ApplySnapshot(alive, [32]byte{}); !errors.Is(e, ErrWorldThreatFactsTerminalLab) {
		t.Fatal("resurrection", e)
	}
	resurrectSource := factsSnapshot(other, 4, 40, 20, WorldThreatFactsRowLab{Source: o})
	if _, _, e = v.ApplySnapshot(resurrectSource, [32]byte{}); !errors.Is(e, ErrWorldThreatFactsTerminalLab) {
		t.Fatal("terminal source", e)
	}
	next := factsSnapshot(other, 4, 50, 20, WorldThreatFactsRowLab{Source: p, Direct: 8})
	factsApply(t, v, next)
	removal, e := v.RemoveLife(p)
	if e != nil || removal.OwnerRemoved || removal.RowsRemoved != 1 || !removal.ReplayInvalidated || !reflect.DeepEqual(removal.AffectedOwners, []WorldThreatFactsLifeKey{other}) {
		t.Fatal(removal, e)
	}
	x, _ = v.Snapshot(other)
	if x.WorldRevision != 50 || len(x.Rows) != 0 || !x.OperationallyPruned {
		t.Fatal(x)
	}
	if _, _, e = v.ApplySnapshot(next, worldThreatResolvedDigestLab(next)); !errors.Is(e, ErrWorldThreatFactsSequenceLab) {
		t.Fatal("purged replay", e)
	}
	dead = factsSnapshot(o, 5, 1000, 30)
	dead.OwnerDead = true
	factsApply(t, v, dead)
	removal, e = v.RemoveLife(o)
	if e != nil || !removal.OwnerRemoved || !removal.ReplayInvalidated {
		t.Fatal(removal, e)
	}
	newLife := o
	newLife.Token++
	newLife.Generation++
	factsApply(t, v, factsSnapshot(newLife, 6, 3, 0))
	if terminal, e := v.IsTerminal(newLife); e != nil || terminal {
		t.Fatal("new life not old terminal", e)
	}
	v.Close()
	v.Close()
	s := v.Summary()
	if !s.Closed || s.Owners != 0 || s.Relations != 0 || s.Lives != 0 {
		t.Fatal(s)
	}
	if _, _, e = v.ApplySnapshot(factsSnapshot(newLife, 7, 4, 3), [32]byte{}); !errors.Is(e, ErrWorldThreatFactsLab) {
		t.Fatal(e)
	}
}
func TestWorldThreatFactsValidationAtomicAndBounds(t *testing.T) {
	o := factsKey(100, 1)
	p := factsKey(10, 0)
	q := factsKey(20, 0)
	v := factsTable(t, 1, 2, 2)
	factsApply(t, v, factsSnapshot(o, 1, 7, 0, WorldThreatFactsRowLab{Source: p}))
	base := factsSnapshot(o, 2, 10, 7, WorldThreatFactsRowLab{Source: p}, WorldThreatFactsRowLab{Source: q})
	bad := []WorldThreatFactsSnapshotLab{base, base, base, base, base, base, base, base, base, base, base}
	bad[0].Rows = []WorldThreatFactsRowLab{{Source: p}, {Source: q}, {Source: factsKey(30, 0)}}
	bad[1].Rows = []WorldThreatFactsRowLab{{Source: q}, {Source: p}}
	bad[2].Rows = []WorldThreatFactsRowLab{{Source: p}, {Source: p}}
	bad[3].Rows = []WorldThreatFactsRowLab{{Source: p}, {Source: WorldThreatFactsLifeKey{Token: p.Token, Generation: 1, ID: 20}}}
	bad[4].Rows = []WorldThreatFactsRowLab{{Source: p}, {Source: WorldThreatFactsLifeKey{Token: o.Token + 1, Generation: 1, ID: o.ID, Kind: 1}}}
	bad[5].Scope.LocalSession++
	bad[6].Sequence = 3
	bad[7].Owner.Kind = 0
	bad[8].Rows = []WorldThreatFactsRowLab{{Source: WorldThreatFactsLifeKey{Token: p.Token, Generation: 2, ID: p.ID}}}
	bad[9].WorldRevision = 7
	bad[10].OwnerDead = true
	old, _ := v.Snapshot(o)
	sum := v.Summary()
	for i, s := range bad {
		if _, _, e := v.ApplySnapshot(s, [32]byte{}); e == nil {
			t.Fatalf("bad %d", i)
		}
		now, _ := v.Snapshot(o)
		if v.Summary() != sum || !reflect.DeepEqual(old, now) {
			t.Fatalf("partial state %d", i)
		}
	}
	if _, _, e := v.ApplySnapshot(factsSnapshot(factsKey(200, 1), 2, 1, 0), [32]byte{}); !errors.Is(e, ErrWorldThreatFactsCapacityLab) {
		t.Fatal("owner bound", e)
	}
	factsApply(t, v, base)
	// Replacement releases old capacity before accounting for new rows.
	factsApply(t, v, factsSnapshot(o, 3, 11, 10, WorldThreatFactsRowLab{Source: q, Direct: 0}))
	if v.Summary().Relations != 1 || v.Summary().Lives != 2 {
		t.Fatal(v.Summary())
	}
	wrong := q
	wrong.Generation++
	before := v.Summary()
	if _, e := v.RemoveLife(wrong); !errors.Is(e, ErrWorldThreatFactsLifeLab) || v.Summary() != before {
		t.Fatal("wrong generation purge", e)
	}
	for _, l := range []WorldThreatFactsLimitsLab{{0, 1, 1}, {10001, 1, 1}, {1, 129, 1}, {1, 1, 4097}} {
		if _, e := NewWorldThreatFactsLab(factsScope(), l); e == nil {
			t.Fatal("limits", l)
		}
	}
	scope := factsScope()
	scope.Epoch = 0
	if _, e := NewWorldThreatFactsLab(scope, WorldThreatFactsLimitsLab{1, 1, 1}); e == nil {
		t.Fatal("scope")
	}
}
func TestWorldThreatFactsCleanupOrderSelfAndExhaustion(t *testing.T) {
	v := factsTable(t, 4, 4, 8)
	p := factsKey(10, 0)
	a := factsKey(100, 1)
	b := factsKey(200, 1)
	factsApply(t, v, factsSnapshot(b, 1, 1, 0, WorldThreatFactsRowLab{Source: p}, WorldThreatFactsRowLab{Source: b}))
	factsApply(t, v, factsSnapshot(a, 2, 1, 0, WorldThreatFactsRowLab{Source: p}, WorldThreatFactsRowLab{Source: a}))
	r, e := v.RemoveLife(p)
	if e != nil || len(r.AffectedOwners) != 2 || r.AffectedOwners[0] != a || r.AffectedOwners[1] != b || r.RowsRemoved != 2 || !r.ReplayInvalidated {
		t.Fatal(r, e)
	}
	r, e = v.RemoveLife(a)
	if e != nil || !r.OwnerRemoved || r.RowsRemoved != 1 || v.Summary().Lives != 1 || v.Summary().Relations != 1 {
		t.Fatal("self edge counted once", r, v.Summary(), e)
	}
	// Global sequence exhaustion is independent of unconditional cleanup.
	v.sequence = WorldThreatFactsMaxCounterLab
	before := v.Summary()
	if _, _, e = v.ApplySnapshot(factsSnapshot(b, WorldThreatFactsMaxCounterLab, 2, 1), [32]byte{}); e == nil || v.Summary() != before {
		t.Fatal("sequence exhausted", e)
	}
	v.Close()
	if v.Summary().Lives != 0 {
		t.Fatal("close purge")
	}
	var nilTable *WorldThreatFactsLab
	nilTable.Close()
	if !nilTable.Summary().Closed {
		t.Fatal("nil summary")
	}
}
func TestWorldThreatFactsOwnershipConcurrentReads(t *testing.T) {
	v := factsTable(t, 2, 2, 2)
	o := factsKey(100, 1)
	p := factsKey(10, 0)
	factsApply(t, v, factsSnapshot(o, 1, 1, 0, WorldThreatFactsRowLab{Source: p, Damage: 7, Heal: -2, Direct: 0}))
	if n := testing.AllocsPerRun(100, func() {
		r, ok, e := v.Lookup(o, p)
		if e != nil || !ok || r.Total() != 5 {
			panic("lookup")
		}
		_, _ = v.IsTerminal(o)
		_ = v.Summary()
	}); n != 0 {
		t.Fatal("read alloc", n)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				x, e := v.Snapshot(o)
				if e != nil || len(x.Rows) != 1 {
					t.Error(e)
					return
				}
				x.Rows[0].Damage = -100
				row, _, e := v.Lookup(o, p)
				if e != nil || row.Damage != 7 {
					t.Error("snapshot alias", e)
					return
				}
			}
		}()
	}
	wg.Wait()
	t.Logf("retained compact row=%d key=%d bytes on this build; maps/owners/slices and allocator overhead additional, no Zone memory claim", unsafe.Sizeof(WorldThreatFactsRowLab{}), unsafe.Sizeof(WorldThreatFactsLifeKey{}))
}
func FuzzWorldThreatFactsTable(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 255, 128, 64})
	f.Add([]byte{0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 96 {
			data = data[:96]
		}
		v := factsTable(t, 3, 3, 4)
		type modelOwner struct {
			revision uint64
			dead     bool
			rows     map[uint32]WorldThreatFactsRowLab
		}
		model := map[uint32]*modelOwner{}
		var seq uint64
		for step, b := range data {
			if b&4 != 0 {
				p := factsKey(uint32(b%3)+1, 0)
				if _, e := v.RemoveLife(p); e != nil {
					t.Fatal(e)
				}
				for _, o := range model {
					delete(o.rows, p.ID)
				}
			} else {
				id := uint32(100 + b%3)
				owner := factsKey(id, 1)
				old := model[id]
				prev := uint64(0)
				if old != nil {
					prev = old.revision
				}
				s := factsSnapshot(owner, seq+1, prev+uint64(b>>4)+1, prev)
				s.OwnerDead = b&128 != 0
				rows := map[uint32]WorldThreatFactsRowLab{}
				if !s.OwnerDead {
					for n := uint32(1); n <= uint32(b%4); n++ {
						r := WorldThreatFactsRowLab{Source: factsKey(n, 0), Damage: int32(b) - 130, Heal: int32(step), Direct: -int32(b)}
						s.Rows = append(s.Rows, r)
						rows[n] = r
					}
				}
				relations := len(rows)
				for other, o := range model {
					if other != id {
						relations += len(o.rows)
					}
				}
				reject := old != nil && old.dead && !s.OwnerDead || old == nil && len(model) >= 3 || relations > 4
				h := sha256.Sum256([]byte{b, byte(step)})
				_, replay, e := v.ApplySnapshot(s, h)
				if reject {
					if e == nil {
						t.Fatal("reference expected reject")
					}
				} else {
					if e != nil || replay {
						t.Fatal("reference expected apply", e)
					}
					seq++
					model[id] = &modelOwner{revision: s.WorldRevision, dead: s.OwnerDead, rows: rows}
				}
			}
			sum := v.Summary()
			relations := 0
			for id, want := range model {
				x, e := v.Snapshot(factsKey(id, 1))
				if e != nil || x.WorldRevision != want.revision || x.OwnerDead != want.dead || len(x.Rows) != len(want.rows) {
					t.Fatal("reference owner", e)
				}
				for _, r := range x.Rows {
					if r != want.rows[r.Source.ID] {
						t.Fatal("reference row")
					}
				}
				relations += len(want.rows)
			}
			if sum.Owners != len(model) || sum.Relations != relations || sum.LastSequence != seq || sum.Lives > sum.Owners+sum.Relations {
				t.Fatal("reference totals", sum)
			}
		}
		v.Close()
		if s := v.Summary(); s.Owners != 0 || s.Relations != 0 || s.Lives != 0 {
			t.Fatal(s)
		}
	})
}

func TestWorldThreatFactsPurgeRetainedCapacity(t *testing.T) {
	v := factsTable(t, 2, 128, 128)
	owner := factsKey(1000, 1)
	rows := make([]WorldThreatFactsRowLab, 128)
	for i := range rows {
		rows[i] = WorldThreatFactsRowLab{Source: factsKey(uint32(i+1), 0), Direct: int32(i)}
	}
	factsApply(t, v, factsSnapshot(owner, 1, 1, 0, rows...))
	for i := 0; i < 128; i++ {
		if _, err := v.RemoveLife(rows[i].Source); err != nil {
			t.Fatal(err)
		}
		o := v.owners[owner.Token]
		if cap(o.rows) > 2*len(o.rows) {
			t.Fatalf("historical peak retained after purge %d: len=%d cap=%d", i, len(o.rows), cap(o.rows))
		}
		if len(o.rows) == 0 && o.rows != nil {
			t.Fatal("empty rows retained")
		}
		if v.Summary().Relations != 127-i || v.Summary().Lives != 128-i {
			t.Fatal(v.Summary())
		}
	}
	s, _ := v.Snapshot(owner)
	if s.WorldRevision != 1 || !s.OperationallyPruned || len(s.Rows) != 0 {
		t.Fatal("capacity trim changed semantics", s)
	}
}
