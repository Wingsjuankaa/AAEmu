package aggro

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"sync"
	"testing"
)

func TestWorldDirectIndependentCSharpOracle(t *testing.T) {
	const expectedSHA = "56674aaf25f96eac550c3062584a3f7c923a450012e0737dfc8771e55ffbc4c4"
	digest := sha256.Sum256([]byte(worldDirectIndependentOracleJSON))
	if hex.EncodeToString(digest[:]) != expectedSHA {
		t.Fatal("independent fixture identity changed")
	}
	var corpus struct {
		Cases []struct {
			Name                string   `json:"name"`
			Amount              int32    `json:"amount"`
			SourceFactorBits    uint32   `json:"source_factor_bits"`
			IncomingFactorBits  uint32   `json:"incoming_factor_bits"`
			Initial             [3]int32 `json:"initial_components"`
			Supported           bool     `json:"supported"`
			ActualUnit          bool     `json:"actual_unit"`
			SourceProductBits   uint32   `json:"source_product_bits"`
			IncomingProductBits uint32   `json:"incoming_product_bits"`
			SourceTruncated     int32    `json:"source_truncated"`
			Delta               int32    `json:"delta"`
			Result              [3]int32 `json:"result_components"`
		} `json:"cases"`
	}
	if err := json.Unmarshal([]byte(worldDirectIndependentOracleJSON), &corpus); err != nil {
		t.Fatal(err)
	}
	supported, actualUnitSupported := 0, 0
	for _, c := range corpus.Cases {
		t.Run(c.Name, func(t *testing.T) {
			table, owner, other := directTableFixture(t, WorldDirectLimitsLab{1, 1, 1})
			directTableAdd(t, table, owner, other, 0, 0)
			// The oracle defines an existing row. Seed that declared initial
			// Direct value privately; production has no arbitrary setter.
			table.owners[owner].rows[other] = c.Initial[2]
			before, _ := table.Snapshot(owner)
			got, err := table.ApplyDirect(owner, other, 1, c.Amount, c.SourceFactorBits, c.IncomingFactorBits)
			if !c.Supported {
				if !errors.Is(err, ErrWorldDirectArithmeticLab) || got != (WorldDirectMutationLab{}) {
					t.Fatal("out-of-profile case", got, err)
				}
				if after, _ := table.Snapshot(owner); !reflect.DeepEqual(before, after) {
					t.Fatal("numeric failure mutated table")
				}
				return
			}
			want := WorldDirectArithmeticLab{c.SourceProductBits, c.IncomingProductBits, c.SourceTruncated, c.Delta}
			if err != nil || got.Arithmetic != want || got.Direct != c.Result[2] || got.BeforeDirect != c.Initial[2] || got.Revision != 2 {
				t.Fatal(got, want, c.Result, err)
			}
			// Damage/Heal belong to the independent C# fixture, not this
			// Direct-only table; no implementation of either is implied.
			if c.Initial[0] != c.Result[0] || c.Initial[1] != c.Result[1] {
				t.Fatal("fixture changed non-Direct components")
			}
			directInvariant(t, table)
		})
		if c.Supported {
			supported++
			if c.ActualUnit {
				actualUnitSupported++
			}
		}
	}
	if len(corpus.Cases) != 75 || supported != 60 || actualUnitSupported != 50 {
		t.Fatal("oracle coverage", len(corpus.Cases), supported, actualUnitSupported)
	}
}

func directTableFixture(t *testing.T, limits WorldDirectLimitsLab) (*WorldDirectTableLab, WorldDirectLifeKey, WorldDirectLifeKey) {
	t.Helper()
	scope := WorldDirectScopeLab{Epoch: 23, LocalSession: 101, ZoneID: 129, InstanceID: 7}
	table, err := NewWorldDirectTableLab(scope, limits)
	if err != nil {
		t.Fatal(err)
	}
	owner := WorldDirectLifeKey{Epoch: scope.Epoch, LocalSession: scope.LocalSession, ZoneID: scope.ZoneID,
		InstanceID: scope.InstanceID, ID: 400, WorldToken: 2, Generation: 2, Kind: WorldDirectNPCLab}
	other := owner
	other.ID, other.WorldToken, other.Generation, other.Kind = 301, 1, 1, WorldDirectPlayerLab
	return table, owner, other
}

func directTableAdd(t *testing.T, table *WorldDirectTableLab, owner, other WorldDirectLifeKey, expected uint64, amount int32) WorldDirectMutationLab {
	t.Helper()
	r, err := table.ApplyDirect(owner, other, expected, amount, 0x3f800000, 0x3f800000)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func directInvariant(t *testing.T, table *WorldDirectTableLab) {
	t.Helper()
	n := 0
	for owner, o := range table.owners {
		if o.revision == 0 || o.revision > WorldDirectMaxRevisionLab || len(o.rows) > table.limits.MaxRowsPerOwner {
			t.Fatal("owner invariant", o)
		}
		for other := range o.rows {
			if _, ok := table.reverse[other][owner]; !ok {
				t.Fatal("missing reverse edge")
			}
			n++
		}
	}
	back := 0
	for other, owners := range table.reverse {
		if len(owners) == 0 {
			t.Fatal("empty reverse set retained")
		}
		for owner := range owners {
			o := table.owners[owner]
			if o == nil {
				t.Fatal("orphan reverse owner")
			}
			if _, ok := o.rows[other]; !ok {
				t.Fatal("orphan reverse edge")
			}
			back++
		}
	}
	if n != table.relations || back != n || n > table.limits.MaxRelations || len(table.owners) > table.limits.MaxOwners {
		t.Fatal("relation accounting", n, back, table.Summary())
	}
}

func TestWorldDirectSignedRNEStagesAndGates(t *testing.T) {
	cases := []struct {
		name   string
		amount int32
		a, b   uint32
		first  int32
		delta  int32
		p, q   uint32
	}{
		{"two-truncations", 3, 0x3f000000, 0x40000000, 1, 2, 0x3fc00000, 0x40000000},
		{"negative-products", 7, 0xbf000000, 0xbf000000, -3, 1, 0xc0600000, 0x3fc00000},
		{"negative-input", -7, 0x3f000000, 0x3f000000, -3, -1, 0xc0600000, 0xbfc00000},
		{"negative-zero-source", 1, 0x80000000, 0x3f800000, 0, 0, 0x80000000, 0},
		{"negative-zero-incoming", 1, 0, 0x80000000, 0, 0, 0, 0x80000000},
		{"min-int", math.MinInt32, 0x3f800000, 0x3f800000, math.MinInt32, math.MinInt32, 0xcf000000, 0xcf000000},
		{"largest-f32-int-below-upper", 2147483520, 0x3f800000, 0x3f800000, 2147483520, 2147483520, 0x4effffff, 0x4effffff},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ScaleWorldDirectRNELab(c.amount, c.a, c.b)
			want := WorldDirectArithmeticLab{c.p, c.q, c.first, c.delta}
			if err != nil || got != want {
				t.Fatal(got, want, err)
			}
		})
	}
	for _, c := range []struct {
		amount int32
		a, b   uint32
	}{
		{math.MaxInt32, 0x3f800000, 0x3f800000}, // amount itself rounds to2^31
		{1, 0x4f000000, 0x3f800000},
		{1, 0x3f800000, 0x4f000000},
		{math.MinInt32, 0xbf800000, 0x3f800000},
		{1, 0xcf000001, 0x3f800000},
		{0, 0x7f800000, 0x3f800000},
		{0, 0x3f800000, 0xff800000},
		{0, 0x7fc12345, 0x3f800000},
		{0, 0x3f800000, 0xffc12345},
		{2147483520, 0x7f7fffff, 0x3f800000},
	} {
		got, err := ScaleWorldDirectRNELab(c.amount, c.a, c.b)
		if !errors.Is(err, ErrWorldDirectArithmeticLab) || got != (WorldDirectArithmeticLab{}) {
			t.Fatal("unsupported numeric domain", c, got, err)
		}
	}
}

func TestWorldDirectAppliedRowsRevisionAndWrap(t *testing.T) {
	table, owner, other := directTableFixture(t, WorldDirectLimitsLab{4, 8, 12})
	if table.Summary().Owners != 0 {
		t.Fatal("not lazy")
	}
	zero := directTableAdd(t, table, owner, other, 0, 0)
	if !zero.Created || zero.Revision != 1 || zero.Direct != 0 || zero.SessionRelations != 1 {
		t.Fatal(zero)
	}
	negative := directTableAdd(t, table, owner, other, 1, -7)
	if negative.Created || negative.BeforeDirect != 0 || negative.Direct != -7 || negative.Revision != 2 {
		t.Fatal(negative)
	}
	directTableAdd(t, table, owner, other, 2, 7)
	row, ok, err := table.Lookup(owner, other)
	if err != nil || !ok || row.Direct != 0 {
		t.Fatal("zero row lost", row, ok, err)
	}
	directTableAdd(t, table, owner, other, 3, 2147483520)
	wrap := directTableAdd(t, table, owner, other, 4, 256)
	if wrap.Direct != -2147483520 || wrap.Arithmetic.Delta != 256 || wrap.Revision != 5 {
		t.Fatal("signed wrap", wrap)
	}
	before, _ := table.Snapshot(owner)
	for _, expected := range []uint64{0, 4, 6, math.MaxUint64} {
		got, err := table.ApplyDirect(owner, other, expected, 1, 0x3f800000, 0x3f800000)
		if !errors.Is(err, ErrWorldDirectRevisionLab) || got != (WorldDirectMutationLab{}) {
			t.Fatal("revision admitted", expected, got, err)
		}
	}
	if after, _ := table.Snapshot(owner); !reflect.DeepEqual(before, after) {
		t.Fatal("revision failure mutated")
	}
	directInvariant(t, table)
}

func TestWorldDirectCapacityAndNumericFailureAtomic(t *testing.T) {
	for _, limits := range []WorldDirectLimitsLab{{1, 4, 4}, {4, 1, 4}, {4, 4, 1}} {
		table, owner, other := directTableFixture(t, limits)
		directTableAdd(t, table, owner, other, 0, 3)
		before, _ := table.Snapshot(owner)
		nextOwner, nextOther, expected := owner, other, uint64(1)
		if limits.MaxOwners == 1 {
			nextOwner.ID++
			expected = 0
		} else {
			nextOther.ID++
		}
		got, err := table.ApplyDirect(nextOwner, nextOther, expected, 4, 0x3f800000, 0x3f800000)
		if !errors.Is(err, ErrWorldDirectCapacityLab) || got != (WorldDirectMutationLab{}) {
			t.Fatal("capacity admitted", limits, got, err)
		}
		got, err = table.ApplyDirect(owner, other, 1, math.MaxInt32, 0x3f800000, 0x3f800000)
		if !errors.Is(err, ErrWorldDirectArithmeticLab) || got != (WorldDirectMutationLab{}) {
			t.Fatal("bad cast admitted", got, err)
		}
		if after, _ := table.Snapshot(owner); !reflect.DeepEqual(before, after) {
			t.Fatal("rejection mutated", limits)
		}
		// Existing rows can update while at the relation/row/owner limits.
		directTableAdd(t, table, owner, other, 1, 2)
		directInvariant(t, table)
	}
}

func TestWorldDirectLifeScopeAndBothDirectionRemoval(t *testing.T) {
	table, a, player := directTableFixture(t, WorldDirectLimitsLab{4, 8, 12})
	b, c := a, a
	b.ID, b.WorldToken, b.Generation = 401, 3, 3
	c.ID, c.WorldToken, c.Generation = 402, 4, 4
	directTableAdd(t, table, a, b, 0, 1)
	directTableAdd(t, table, a, a, 1, 2) // self-edge is supported, not a native gate
	directTableAdd(t, table, b, a, 0, 3)
	directTableAdd(t, table, b, player, 1, 4)
	directTableAdd(t, table, c, b, 0, 5)
	removed, err := table.RemoveLife(b)
	if err != nil || removed.RowsRemoved != 4 || removed.Relations != 1 || len(removed.Owners) != 3 {
		t.Fatal(removed, err)
	}
	if table.owners[b] != nil || table.owners[a].revision != 3 || table.owners[c].revision != 2 {
		t.Fatal("purge or revisions", table.Summary())
	}
	newB := b
	newB.WorldToken, newB.Generation = 30, 30
	directTableAdd(t, table, a, newB, 3, 7)
	if _, ok, _ := table.Lookup(a, b); ok {
		t.Fatal("reused ObjID aliases old life")
	}
	if old, err := table.RemoveLife(b); err != nil || old.RowsRemoved != 0 || len(old.Owners) != 0 {
		t.Fatal("old removal touched replacement", old, err)
	}
	directInvariant(t, table)
	self, err := table.RemoveLife(a)
	if err != nil || self.RowsRemoved != 2 || self.Relations != 0 {
		t.Fatal("self-edge double count", self, err)
	}
	directInvariant(t, table)
	if len(table.owners[c].rows) != 0 || table.owners[c].revision != 2 {
		t.Fatal("empty surviving revision lost")
	}
	for _, mutate := range []func(*WorldDirectLifeKey){
		func(k *WorldDirectLifeKey) { k.Epoch++ }, func(k *WorldDirectLifeKey) { k.LocalSession++ },
		func(k *WorldDirectLifeKey) { k.ZoneID++ }, func(k *WorldDirectLifeKey) { k.InstanceID++ },
		func(k *WorldDirectLifeKey) { k.ID = 0 }, func(k *WorldDirectLifeKey) { k.ID = 0x1000000 },
		func(k *WorldDirectLifeKey) { k.WorldToken = 0 }, func(k *WorldDirectLifeKey) { k.Generation = 0 },
		func(k *WorldDirectLifeKey) { k.WorldToken = math.MaxUint64 }, func(k *WorldDirectLifeKey) { k.Generation = math.MaxUint64 },
		func(k *WorldDirectLifeKey) { k.Kind = 2 },
	} {
		bad := player
		mutate(&bad)
		if _, err := table.ApplyDirect(c, bad, 2, 1, 0x3f800000, 0x3f800000); !errors.Is(err, ErrWorldDirectLifeLab) {
			t.Fatal("bad life admitted", bad, err)
		}
	}
	if _, err := table.ApplyDirect(player, c, 0, 1, 0x3f800000, 0x3f800000); !errors.Is(err, ErrWorldDirectLifeLab) {
		t.Fatal("Player table owner admitted", err)
	}
}

func TestWorldDirectEmptyOwnerABAAndRevisionExhaustion(t *testing.T) {
	table, owner, other := directTableFixture(t, WorldDirectLimitsLab{1, 2, 2})
	directTableAdd(t, table, owner, other, 0, 1)
	if r, err := table.RemoveLife(other); err != nil || r.Owners[0].Revision != 2 {
		t.Fatal(r, err)
	}
	if _, err := table.ApplyDirect(owner, other, 0, 1, 0x3f800000, 0x3f800000); !errors.Is(err, ErrWorldDirectRevisionLab) {
		t.Fatal("empty owner ABA", err)
	}
	newOwner := owner
	newOwner.ID++
	if _, err := table.ApplyDirect(newOwner, other, 0, 1, 0x3f800000, 0x3f800000); !errors.Is(err, ErrWorldDirectCapacityLab) {
		t.Fatal("unbounded empty owners", err)
	}
	directTableAdd(t, table, owner, other, 2, 1)
	table.owners[owner].revision = WorldDirectMaxRevisionLab
	before, _ := table.Snapshot(owner)
	if _, err := table.ApplyDirect(owner, other, WorldDirectMaxRevisionLab, 1, 0x3f800000, 0x3f800000); !errors.Is(err, ErrWorldDirectRevisionLab) {
		t.Fatal("revision wrapped", err)
	}
	if r, err := table.RemoveLife(other); !errors.Is(err, ErrWorldDirectRevisionLab) || !reflect.DeepEqual(r, WorldDirectRemovalLab{}) {
		t.Fatal("retire exhaustion did not fail atomically", r, err)
	}
	if after, _ := table.Snapshot(owner); !reflect.DeepEqual(before, after) {
		t.Fatal("failed purge mutated")
	}
	// The coordinator must fail-close on the preceding error, not ACK retire.
	table.Close()
	table.Close()
	if !table.Summary().Closed || table.Summary().Owners != 0 || table.Summary().Relations != 0 || len(table.reverse) != 0 {
		t.Fatal("unconditional cleanup", table.Summary())
	}
	if _, err := table.ApplyDirect(owner, other, 0, 1, 0x3f800000, 0x3f800000); err == nil {
		t.Fatal("closed owner revived")
	}
}

func TestWorldDirectDetachedSnapshotsAndOwnedConcurrency(t *testing.T) {
	table, owner, other := directTableFixture(t, WorldDirectLimitsLab{4, 8, 12})
	b := other
	b.ID--
	directTableAdd(t, table, owner, other, 0, 3)
	directTableAdd(t, table, owner, b, 1, 5)
	snapshot, _ := table.Snapshot(owner)
	if snapshot.Rows[0].Counterpart != b {
		t.Fatal("nondeterministic order")
	}
	snapshot.Rows[0].Direct = 999
	snapshot.Rows[0].Counterpart.ID = 1
	row, ok, _ := table.Lookup(owner, b)
	if !ok || row.Direct != 5 {
		t.Fatal("mutable snapshot alias")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Table is quiescent; only detached snapshots are mutated here.
			for j := 0; j < 40; j++ {
				s, err := table.Snapshot(owner)
				if err != nil || s.Revision != 2 || s.Rows[0].Direct != 5 {
					t.Error("quiescent read", s, err)
				}
				s.Rows[0].Direct = -1
			}
		}()
	}
	wg.Wait()
	if allocs := testing.AllocsPerRun(100, func() {
		if _, ok, err := table.Lookup(owner, other); err != nil || !ok {
			panic("lookup")
		}
	}); allocs != 0 {
		t.Fatal("value lookup allocates", allocs)
	}
	second, _, _ := directTableFixture(t, WorldDirectLimitsLab{4, 8, 12})
	directTableAdd(t, second, owner, other, 0, 20)
	if row, _, _ := table.Lookup(owner, other); row.Direct != 3 {
		t.Fatal("separate table shares mutable state")
	}
}

func TestWorldDirectConstructorZeroAndLimits(t *testing.T) {
	scope := WorldDirectScopeLab{1, 1, 129, 0}
	for _, limits := range []WorldDirectLimitsLab{{0, 1, 1}, {10001, 1, 1}, {1, 0, 1}, {1, 129, 1}, {1, 1, 0}, {1, 1, 4097}} {
		if got, err := NewWorldDirectTableLab(scope, limits); got != nil || err == nil {
			t.Fatal("limits", got, err)
		}
	}
	for _, bad := range []WorldDirectScopeLab{{0, 1, 129, 0}, {1, 0, 129, 0}, {1, 1, 0, 0}, {math.MaxUint64, 1, 129, 0}} {
		if got, err := NewWorldDirectTableLab(bad, WorldDirectLimitsLab{1, 1, 1}); got != nil || err == nil {
			t.Fatal("scope", got, err)
		}
	}
	var nilTable *WorldDirectTableLab
	for _, table := range []*WorldDirectTableLab{nilTable, {}} {
		if !table.Summary().Closed {
			t.Fatal("zero summary")
		}
		if _, err := table.Snapshot(WorldDirectLifeKey{}); err == nil {
			t.Fatal("zero snapshot")
		}
		if _, _, err := table.Lookup(WorldDirectLifeKey{}, WorldDirectLifeKey{}); err == nil {
			t.Fatal("zero lookup")
		}
		if _, err := table.RemoveLife(WorldDirectLifeKey{}); err == nil {
			t.Fatal("zero remove")
		}
		table.Close()
	}
}

func FuzzWorldDirectTableLab(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 7, 6, 9, 18})
	f.Add([]byte{0, 0, 0, 1, 4, 4, 6, 6, 0, 7})
	f.Fuzz(func(t *testing.T, ops []byte) {
		if len(ops) > 256 {
			ops = ops[:256]
		}
		table, owner, other := directTableFixture(t, WorldDirectLimitsLab{4, 4, 8})
		for i, op := range ops {
			a, b := owner, other
			a.ID += uint32(op % 4)
			b.ID += uint32((op / 4) % 4)
			switch op % 5 {
			case 0, 1, 2:
				s, err := table.Snapshot(a)
				if err != nil {
					t.Fatal(err)
				}
				before := table.Summary()
				_, err = table.ApplyDirect(a, b, s.Revision, int32(int8(op)), 0x3f800000, 0x3f000000)
				if err != nil && table.Summary() != before {
					t.Fatal("error mutated summary", i, err)
				}
			case 3:
				if _, err := table.RemoveLife(b); err != nil {
					t.Fatal(err)
				}
			case 4:
				if _, err := table.RemoveLife(a); err != nil {
					t.Fatal(err)
				}
			}
			directInvariant(t, table)
		}
		table.Close()
		if table.Summary().Relations != 0 {
			t.Fatal("close")
		}
	})
}

// Exact independent Fraction/C# oracle; author dossier explains actual Unit vs source-linked cases.
const worldDirectIndependentOracleJSON = `{
  "schema_version": 1,
  "profile": "WorldComponentThreatV1 direct signed32; IEEE RNE instruction model; no native stat recipe",
  "derivation": "Python Fraction only, explicit binary32 RN ties-even at int conversion, getter divide, multiply; truncation range tested before cast",
  "cases": [
    {
      "name": "unit-00",
      "amount": 0,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 1120403456,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-01",
      "amount": 0,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1069547520,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 1125515264,
      "incoming_getter_bits": 1125515264,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-02",
      "amount": 0,
      "source_factor_bits": 1051260355,
      "incoming_factor_bits": 1073657938,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 1107558400,
      "incoming_getter_bits": 1128726528,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-03",
      "amount": 0,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 2147483648,
      "source_getter_bits": 3267887104,
      "incoming_getter_bits": 1112014848,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-04",
      "amount": 0,
      "source_factor_bits": 0,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 0,
      "incoming_getter_bits": 3267887104,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-05",
      "amount": 0,
      "source_factor_bits": 1073741824,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 1128792064,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-06",
      "amount": 0,
      "source_factor_bits": 1008981770,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 1065353216,
      "incoming_getter_bits": 1128792064,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-07",
      "amount": 1,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1065353216,
      "source_getter_bits": 1120403456,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": 1,
      "incoming_product_bits": 1065353216,
      "delta": 1,
      "result_components": [
        7,
        -11,
        -2147483648
      ],
      "total": 2147483644,
      "total_raw": 2147483644
    },
    {
      "name": "unit-08",
      "amount": 1,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1069547520,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1069547520,
      "source_getter_bits": 1125515264,
      "incoming_getter_bits": 1125515264,
      "actual_unit": true,
      "source_truncated": 1,
      "incoming_product_bits": 1069547520,
      "delta": 1,
      "result_components": [
        7,
        -11,
        -2147483648
      ],
      "total": 2147483644,
      "total_raw": 2147483644
    },
    {
      "name": "unit-09",
      "amount": 1,
      "source_factor_bits": 1051260355,
      "incoming_factor_bits": 1073657938,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1051260355,
      "source_getter_bits": 1107558400,
      "incoming_getter_bits": 1128726528,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-10",
      "amount": 1,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3212836864,
      "source_getter_bits": 3267887104,
      "incoming_getter_bits": 1112014848,
      "actual_unit": true,
      "source_truncated": -1,
      "incoming_product_bits": 3204448256,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-11",
      "amount": 1,
      "source_factor_bits": 0,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 0,
      "incoming_getter_bits": 3267887104,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-12",
      "amount": 1,
      "source_factor_bits": 1073741824,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1073741824,
      "source_getter_bits": 1128792064,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": 2,
      "incoming_product_bits": 1073741824,
      "delta": 2,
      "result_components": [
        7,
        -11,
        -2147483647
      ],
      "total": 2147483645,
      "total_raw": 2147483645
    },
    {
      "name": "unit-13",
      "amount": 1,
      "source_factor_bits": 1008981770,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1008981770,
      "source_getter_bits": 1065353216,
      "incoming_getter_bits": 1128792064,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-14",
      "amount": -1,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3212836864,
      "source_getter_bits": 1120403456,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": -1,
      "incoming_product_bits": 3212836864,
      "delta": -1,
      "result_components": [
        7,
        -11,
        2147483646
      ],
      "total": 2147483642,
      "total_raw": 2147483642
    },
    {
      "name": "unit-15",
      "amount": -1,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1069547520,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3217031168,
      "source_getter_bits": 1125515264,
      "incoming_getter_bits": 1125515264,
      "actual_unit": true,
      "source_truncated": -1,
      "incoming_product_bits": 3217031168,
      "delta": -1,
      "result_components": [
        7,
        -11,
        2147483646
      ],
      "total": 2147483642,
      "total_raw": 2147483642
    },
    {
      "name": "unit-16",
      "amount": -1,
      "source_factor_bits": 1051260355,
      "incoming_factor_bits": 1073657938,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3198744003,
      "source_getter_bits": 1107558400,
      "incoming_getter_bits": 1128726528,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-17",
      "amount": -1,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1065353216,
      "source_getter_bits": 3267887104,
      "incoming_getter_bits": 1112014848,
      "actual_unit": true,
      "source_truncated": 1,
      "incoming_product_bits": 1056964608,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-18",
      "amount": -1,
      "source_factor_bits": 0,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 2147483648,
      "source_getter_bits": 0,
      "incoming_getter_bits": 3267887104,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-19",
      "amount": -1,
      "source_factor_bits": 1073741824,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3221225472,
      "source_getter_bits": 1128792064,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": -2,
      "incoming_product_bits": 3221225472,
      "delta": -2,
      "result_components": [
        7,
        -11,
        2147483645
      ],
      "total": 2147483641,
      "total_raw": 2147483641
    },
    {
      "name": "unit-20",
      "amount": -1,
      "source_factor_bits": 1008981770,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3156465418,
      "source_getter_bits": 1065353216,
      "incoming_getter_bits": 1128792064,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-21",
      "amount": 5,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1084227584,
      "source_getter_bits": 1120403456,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": 5,
      "incoming_product_bits": 1084227584,
      "delta": 5,
      "result_components": [
        7,
        -11,
        -2147483644
      ],
      "total": -2147483648,
      "total_raw": 2147483648
    },
    {
      "name": "unit-22",
      "amount": 5,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1069547520,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1089470464,
      "source_getter_bits": 1125515264,
      "incoming_getter_bits": 1125515264,
      "actual_unit": true,
      "source_truncated": 7,
      "incoming_product_bits": 1093140480,
      "delta": 10,
      "result_components": [
        7,
        -11,
        -2147483639
      ],
      "total": -2147483643,
      "total_raw": 2147483653
    },
    {
      "name": "unit-23",
      "amount": 5,
      "source_factor_bits": 1051260355,
      "incoming_factor_bits": 1073657938,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1070805812,
      "source_getter_bits": 1107558400,
      "incoming_getter_bits": 1128726528,
      "actual_unit": true,
      "source_truncated": 1,
      "incoming_product_bits": 1073657938,
      "delta": 1,
      "result_components": [
        7,
        -11,
        -2147483648
      ],
      "total": 2147483644,
      "total_raw": 2147483644
    },
    {
      "name": "unit-24",
      "amount": 5,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3231711232,
      "source_getter_bits": 3267887104,
      "incoming_getter_bits": 1112014848,
      "actual_unit": true,
      "source_truncated": -5,
      "incoming_product_bits": 3223322624,
      "delta": -2,
      "result_components": [
        7,
        -11,
        2147483645
      ],
      "total": 2147483641,
      "total_raw": 2147483641
    },
    {
      "name": "unit-25",
      "amount": 5,
      "source_factor_bits": 0,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 0,
      "incoming_getter_bits": 3267887104,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-26",
      "amount": 5,
      "source_factor_bits": 1073741824,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1092616192,
      "source_getter_bits": 1128792064,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": 10,
      "incoming_product_bits": 1092616192,
      "delta": 10,
      "result_components": [
        7,
        -11,
        -2147483639
      ],
      "total": -2147483643,
      "total_raw": 2147483653
    },
    {
      "name": "unit-27",
      "amount": 5,
      "source_factor_bits": 1008981770,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1028443340,
      "source_getter_bits": 1065353216,
      "incoming_getter_bits": 1128792064,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-28",
      "amount": -5,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3231711232,
      "source_getter_bits": 1120403456,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": -5,
      "incoming_product_bits": 3231711232,
      "delta": -5,
      "result_components": [
        7,
        -11,
        2147483642
      ],
      "total": 2147483638,
      "total_raw": 2147483638
    },
    {
      "name": "unit-29",
      "amount": -5,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1069547520,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3236954112,
      "source_getter_bits": 1125515264,
      "incoming_getter_bits": 1125515264,
      "actual_unit": true,
      "source_truncated": -7,
      "incoming_product_bits": 3240624128,
      "delta": -10,
      "result_components": [
        7,
        -11,
        2147483637
      ],
      "total": 2147483633,
      "total_raw": 2147483633
    },
    {
      "name": "unit-30",
      "amount": -5,
      "source_factor_bits": 1051260355,
      "incoming_factor_bits": 1073657938,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3218289460,
      "source_getter_bits": 1107558400,
      "incoming_getter_bits": 1128726528,
      "actual_unit": true,
      "source_truncated": -1,
      "incoming_product_bits": 3221141586,
      "delta": -1,
      "result_components": [
        7,
        -11,
        2147483646
      ],
      "total": 2147483642,
      "total_raw": 2147483642
    },
    {
      "name": "unit-31",
      "amount": -5,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1084227584,
      "source_getter_bits": 3267887104,
      "incoming_getter_bits": 1112014848,
      "actual_unit": true,
      "source_truncated": 5,
      "incoming_product_bits": 1075838976,
      "delta": 2,
      "result_components": [
        7,
        -11,
        -2147483647
      ],
      "total": 2147483645,
      "total_raw": 2147483645
    },
    {
      "name": "unit-32",
      "amount": -5,
      "source_factor_bits": 0,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 2147483648,
      "source_getter_bits": 0,
      "incoming_getter_bits": 3267887104,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-33",
      "amount": -5,
      "source_factor_bits": 1073741824,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3240099840,
      "source_getter_bits": 1128792064,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": -10,
      "incoming_product_bits": 3240099840,
      "delta": -10,
      "result_components": [
        7,
        -11,
        2147483637
      ],
      "total": 2147483633,
      "total_raw": 2147483633
    },
    {
      "name": "unit-34",
      "amount": -5,
      "source_factor_bits": 1008981770,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3175926988,
      "source_getter_bits": 1065353216,
      "incoming_getter_bits": 1128792064,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-35",
      "amount": 16777217,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1266679808,
      "source_getter_bits": 1120403456,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": 16777216,
      "incoming_product_bits": 1266679808,
      "delta": 16777216,
      "result_components": [
        7,
        -11,
        -2130706433
      ],
      "total": -2130706437,
      "total_raw": 2164260859
    },
    {
      "name": "unit-36",
      "amount": 16777217,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1069547520,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1270874112,
      "source_getter_bits": 1125515264,
      "incoming_getter_bits": 1125515264,
      "actual_unit": true,
      "source_truncated": 25165824,
      "incoming_product_bits": 1276116992,
      "delta": 37748736,
      "result_components": [
        7,
        -11,
        -2109734913
      ],
      "total": -2109734917,
      "total_raw": 2185232379
    },
    {
      "name": "unit-37",
      "amount": 16777217,
      "source_factor_bits": 1051260355,
      "incoming_factor_bits": 1073657938,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1252586947,
      "source_getter_bits": 1107558400,
      "incoming_getter_bits": 1128726528,
      "actual_unit": true,
      "source_truncated": 5536481,
      "incoming_product_bits": 1260920189,
      "delta": 11017597,
      "result_components": [
        7,
        -11,
        -2136466052
      ],
      "total": -2136466056,
      "total_raw": 2158501240
    },
    {
      "name": "unit-38",
      "amount": 16777217,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3414163456,
      "source_getter_bits": 3267887104,
      "incoming_getter_bits": 1112014848,
      "actual_unit": true,
      "source_truncated": -16777216,
      "incoming_product_bits": 3405774848,
      "delta": -8388608,
      "result_components": [
        7,
        -11,
        2139095039
      ],
      "total": 2139095035,
      "total_raw": 2139095035
    },
    {
      "name": "unit-39",
      "amount": 16777217,
      "source_factor_bits": 0,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 0,
      "incoming_getter_bits": 3267887104,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-40",
      "amount": 16777217,
      "source_factor_bits": 1073741824,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1275068416,
      "source_getter_bits": 1128792064,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": 33554432,
      "incoming_product_bits": 1275068416,
      "delta": 33554432,
      "result_components": [
        7,
        -11,
        -2113929217
      ],
      "total": -2113929221,
      "total_raw": 2181038075
    },
    {
      "name": "unit-41",
      "amount": 16777217,
      "source_factor_bits": 1008981770,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1210308362,
      "source_getter_bits": 1065353216,
      "incoming_getter_bits": 1128792064,
      "actual_unit": true,
      "source_truncated": 167772,
      "incoming_product_bits": 1218696960,
      "delta": 335544,
      "result_components": [
        7,
        -11,
        -2147148105
      ],
      "total": -2147148109,
      "total_raw": 2147819187
    },
    {
      "name": "unit-42",
      "amount": 2147483647,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": false,
      "source_product_bits": 1325400064,
      "source_getter_bits": 1120403456,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "reject_stage": "source"
    },
    {
      "name": "unit-43",
      "amount": 2147483647,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1069547520,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": false,
      "source_product_bits": 1329594368,
      "source_getter_bits": 1125515264,
      "incoming_getter_bits": 1125515264,
      "actual_unit": true,
      "reject_stage": "source"
    },
    {
      "name": "unit-44",
      "amount": 2147483647,
      "source_factor_bits": 1051260355,
      "incoming_factor_bits": 1073657938,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1311307203,
      "source_getter_bits": 1107558400,
      "incoming_getter_bits": 1128726528,
      "actual_unit": true,
      "source_truncated": 708669632,
      "incoming_product_bits": 1319640446,
      "delta": 1410252544,
      "result_components": [
        7,
        -11,
        -737231105
      ],
      "total": -737231109,
      "total_raw": 3557736187
    },
    {
      "name": "unit-45",
      "amount": 2147483647,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3472883712,
      "source_getter_bits": 3267887104,
      "incoming_getter_bits": 1112014848,
      "actual_unit": true,
      "source_truncated": -2147483648,
      "incoming_product_bits": 3464495104,
      "delta": -1073741824,
      "result_components": [
        7,
        -11,
        1073741823
      ],
      "total": 1073741819,
      "total_raw": 1073741819
    },
    {
      "name": "unit-46",
      "amount": 2147483647,
      "source_factor_bits": 0,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 0,
      "source_getter_bits": 0,
      "incoming_getter_bits": 3267887104,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-47",
      "amount": 2147483647,
      "source_factor_bits": 1073741824,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": false,
      "source_product_bits": 1333788672,
      "source_getter_bits": 1128792064,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "reject_stage": "source"
    },
    {
      "name": "unit-48",
      "amount": 2147483647,
      "source_factor_bits": 1008981770,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 1269028618,
      "source_getter_bits": 1065353216,
      "incoming_getter_bits": 1128792064,
      "actual_unit": true,
      "source_truncated": 21474836,
      "incoming_product_bits": 1277417226,
      "delta": 42949672,
      "result_components": [
        7,
        -11,
        -2104533977
      ],
      "total": -2104533981,
      "total_raw": 2190433315
    },
    {
      "name": "unit-49",
      "amount": -2147483648,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3472883712,
      "source_getter_bits": 1120403456,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "source_truncated": -2147483648,
      "incoming_product_bits": 3472883712,
      "delta": -2147483648,
      "result_components": [
        7,
        -11,
        -1
      ],
      "total": -5,
      "total_raw": 4294967291
    },
    {
      "name": "unit-50",
      "amount": -2147483648,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1069547520,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": false,
      "source_product_bits": 3477078016,
      "source_getter_bits": 1125515264,
      "incoming_getter_bits": 1125515264,
      "actual_unit": true,
      "reject_stage": "source"
    },
    {
      "name": "unit-51",
      "amount": -2147483648,
      "source_factor_bits": 1051260355,
      "incoming_factor_bits": 1073657938,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3458790851,
      "source_getter_bits": 1107558400,
      "incoming_getter_bits": 1128726528,
      "actual_unit": true,
      "source_truncated": -708669632,
      "incoming_product_bits": 3467124094,
      "delta": -1410252544,
      "result_components": [
        7,
        -11,
        737231103
      ],
      "total": 737231099,
      "total_raw": 737231099
    },
    {
      "name": "unit-52",
      "amount": -2147483648,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": false,
      "source_product_bits": 1325400064,
      "source_getter_bits": 3267887104,
      "incoming_getter_bits": 1112014848,
      "actual_unit": true,
      "reject_stage": "source"
    },
    {
      "name": "unit-53",
      "amount": -2147483648,
      "source_factor_bits": 0,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 2147483648,
      "source_getter_bits": 0,
      "incoming_getter_bits": 3267887104,
      "actual_unit": true,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        7,
        -11,
        2147483647
      ],
      "total": 2147483643,
      "total_raw": 2147483643
    },
    {
      "name": "unit-54",
      "amount": -2147483648,
      "source_factor_bits": 1073741824,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": false,
      "source_product_bits": 3481272320,
      "source_getter_bits": 1128792064,
      "incoming_getter_bits": 1120403456,
      "actual_unit": true,
      "reject_stage": "source"
    },
    {
      "name": "unit-55",
      "amount": -2147483648,
      "source_factor_bits": 1008981770,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        7,
        -11,
        2147483647
      ],
      "supported": true,
      "source_product_bits": 3416512266,
      "source_getter_bits": 1065353216,
      "incoming_getter_bits": 1128792064,
      "actual_unit": true,
      "source_truncated": -21474836,
      "incoming_product_bits": 3424900874,
      "delta": -42949672,
      "result_components": [
        7,
        -11,
        2104533975
      ],
      "total": 2104533971,
      "total_raw": 2104533971
    },
    {
      "name": "raw-00",
      "amount": 0,
      "source_factor_bits": 2147483648,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 2147483648,
      "actual_unit": false,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "total": 2147483647,
      "total_raw": 2147483647
    },
    {
      "name": "raw-01",
      "amount": 0,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 2147483648,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 2147483648,
      "actual_unit": false,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "total": 2147483647,
      "total_raw": 2147483647
    },
    {
      "name": "raw-02",
      "amount": 1,
      "source_factor_bits": 1,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 1,
      "actual_unit": false,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "total": 2147483647,
      "total_raw": 2147483647
    },
    {
      "name": "raw-03",
      "amount": -1,
      "source_factor_bits": 1,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 2147483649,
      "actual_unit": false,
      "source_truncated": 0,
      "incoming_product_bits": 0,
      "delta": 0,
      "result_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "total": 2147483647,
      "total_raw": 2147483647
    },
    {
      "name": "raw-04",
      "amount": -2147483648,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 3472883712,
      "actual_unit": false,
      "source_truncated": -2147483648,
      "incoming_product_bits": 3472883712,
      "delta": -2147483648,
      "result_components": [
        -2147483648,
        2147483647,
        0
      ],
      "total": -1,
      "total_raw": 4294967295
    },
    {
      "name": "raw-05",
      "amount": 2147483647,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": 1325400064,
      "actual_unit": false,
      "reject_stage": "source"
    },
    {
      "name": "raw-06",
      "amount": 2147483520,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 1065353216,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 1325400063,
      "actual_unit": false,
      "source_truncated": 2147483520,
      "incoming_product_bits": 1325400063,
      "delta": 2147483520,
      "result_components": [
        -2147483648,
        2147483647,
        -128
      ],
      "total": -129,
      "total_raw": 4294967167
    },
    {
      "name": "raw-07",
      "amount": 2147483647,
      "source_factor_bits": 1056964608,
      "incoming_factor_bits": 1073741824,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": 1317011456,
      "actual_unit": false,
      "source_truncated": 1073741824,
      "incoming_product_bits": 1325400064,
      "reject_stage": "incoming"
    },
    {
      "name": "raw-08",
      "amount": -2147483648,
      "source_factor_bits": 3212836864,
      "incoming_factor_bits": 0,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": 1325400064,
      "actual_unit": false,
      "reject_stage": "source"
    },
    {
      "name": "raw-09",
      "amount": 1,
      "source_factor_bits": 2139095040,
      "incoming_factor_bits": 0,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": null,
      "actual_unit": false,
      "reject_stage": "source"
    },
    {
      "name": "raw-10",
      "amount": 1,
      "source_factor_bits": 2143289345,
      "incoming_factor_bits": 0,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": null,
      "actual_unit": false,
      "reject_stage": "source"
    },
    {
      "name": "raw-11",
      "amount": 1,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 4286578688,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": 1065353216,
      "actual_unit": false,
      "source_truncated": 1,
      "incoming_product_bits": null,
      "reject_stage": "incoming"
    },
    {
      "name": "raw-12",
      "amount": 1,
      "source_factor_bits": 1065353216,
      "incoming_factor_bits": 4290777652,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": 1065353216,
      "actual_unit": false,
      "source_truncated": 1,
      "incoming_product_bits": null,
      "reject_stage": "incoming"
    },
    {
      "name": "raw-13",
      "amount": 2147483647,
      "source_factor_bits": 2139095039,
      "incoming_factor_bits": 0,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": 2139095040,
      "actual_unit": false,
      "reject_stage": "source"
    },
    {
      "name": "raw-14",
      "amount": 5,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 1089470464,
      "actual_unit": false,
      "source_truncated": 7,
      "incoming_product_bits": 1080033280,
      "delta": 3,
      "result_components": [
        -2147483648,
        2147483647,
        -2147483645
      ],
      "total": -2147483646,
      "total_raw": 2147483650
    },
    {
      "name": "raw-15",
      "amount": -5,
      "source_factor_bits": 1069547520,
      "incoming_factor_bits": 1056964608,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 3236954112,
      "actual_unit": false,
      "source_truncated": -7,
      "incoming_product_bits": 3227516928,
      "delta": -3,
      "result_components": [
        -2147483648,
        2147483647,
        2147483645
      ],
      "total": 2147483644,
      "total_raw": 2147483644
    },
    {
      "name": "raw-16",
      "amount": 16777217,
      "source_factor_bits": 1065353215,
      "incoming_factor_bits": 1065353217,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 1266679807,
      "actual_unit": false,
      "source_truncated": 16777215,
      "incoming_product_bits": 1266679808,
      "delta": 16777216,
      "result_components": [
        -2147483648,
        2147483647,
        -2130706432
      ],
      "total": -2130706433,
      "total_raw": 2164260863
    },
    {
      "name": "raw-17",
      "amount": 2147483647,
      "source_factor_bits": 0,
      "incoming_factor_bits": 2139095040,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": false,
      "source_product_bits": 0,
      "actual_unit": false,
      "source_truncated": 0,
      "incoming_product_bits": null,
      "reject_stage": "incoming"
    },
    {
      "name": "raw-18",
      "amount": 1,
      "source_factor_bits": 2147483648,
      "incoming_factor_bits": 3212836864,
      "initial_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "supported": true,
      "source_product_bits": 2147483648,
      "actual_unit": false,
      "source_truncated": 0,
      "incoming_product_bits": 2147483648,
      "delta": 0,
      "result_components": [
        -2147483648,
        2147483647,
        -2147483648
      ],
      "total": 2147483647,
      "total_raw": 2147483647
    }
  ]
}
`
