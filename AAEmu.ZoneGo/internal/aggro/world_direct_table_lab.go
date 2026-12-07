package aggro

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// This is an explicit World signed-component laboratory profile. It is not
// native AddAggro, a target selector, a credit ledger or a command dispatcher.
const WorldDirectMaxRevisionLab uint64 = 1<<63 - 1

type WorldDirectActorKindLab uint8

const (
	WorldDirectPlayerLab WorldDirectActorKindLab = 0
	WorldDirectNPCLab    WorldDirectActorKindLab = 1
)

var (
	ErrWorldDirectTableLab      = errors.New("invalid World direct table")
	ErrWorldDirectLifeLab       = errors.New("invalid World direct life")
	ErrWorldDirectRevisionLab   = errors.New("World direct revision conflict or exhaustion")
	ErrWorldDirectCapacityLab   = errors.New("World direct capacity exceeded")
	ErrWorldDirectArithmeticLab = errors.New("unsupported World direct arithmetic")
)

type WorldDirectScopeLab struct {
	Epoch, LocalSession uint64
	ZoneID              int32
	InstanceID          uint32
}

// WorldDirectLifeKey must be obtained from a freshly resolved actor reference.
// Syntactic validation here cannot prove the actor is currently live. The caller
// owns that check and the stat-context revision barrier in the same receive loop.
type WorldDirectLifeKey struct {
	Epoch, WorldToken, Generation, LocalSession uint64
	ZoneID                                      int32
	InstanceID, ID                              uint32
	Kind                                        WorldDirectActorKindLab
}

type WorldDirectLimitsLab struct {
	MaxOwners, MaxRowsPerOwner, MaxRelations int
}

type WorldDirectArithmeticLab struct {
	SourceProductBits, IncomingProductBits uint32
	SourceTruncated, Delta                 int32
}

// ScaleWorldDirectRNELab reproduces the two separate World float32 products and
// int32 truncations. Factors are already World getter/100f raw words. It does not
// calculate (nativeStat+100)/100. Every intermediate cast is gated before use;
// nonfinite factors/products and truncated values outside int32 are unsupported.
func ScaleWorldDirectRNELab(amount int32, sourceFactorBits, incomingFactorBits uint32) (WorldDirectArithmeticLab, error) {
	var zero WorldDirectArithmeticLab
	source := math.Float32frombits(sourceFactorBits)
	incoming := math.Float32frombits(incomingFactorBits)
	if !worldDirectFiniteLab(source) || !worldDirectFiniteLab(incoming) {
		return zero, ErrWorldDirectArithmeticLab
	}
	p := float32(float32(amount) * source)
	if !worldDirectInt32Lab(p) {
		return zero, ErrWorldDirectArithmeticLab
	}
	first := int32(p)
	q := float32(float32(first) * incoming)
	if !worldDirectInt32Lab(q) {
		return zero, ErrWorldDirectArithmeticLab
	}
	return WorldDirectArithmeticLab{math.Float32bits(p), math.Float32bits(q), first, int32(q)}, nil
}

func worldDirectFiniteLab(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func worldDirectInt32Lab(v float32) bool {
	// At these magnitudes all binary32 values are integral. The excluded upper
	// endpoint is exact 2^31; INT_MAX converted to binary32 already equals it.
	return worldDirectFiniteLab(v) && float64(v) >= -2147483648 && float64(v) < 2147483648
}

type WorldDirectRowLab struct {
	Counterpart WorldDirectLifeKey
	Direct      int32
}

type WorldDirectSnapshotLab struct {
	Owner    WorldDirectLifeKey
	Revision uint64
	Rows     []WorldDirectRowLab
}

type WorldDirectMutationLab struct {
	Owner, Counterpart          WorldDirectLifeKey
	PreviousRevision, Revision  uint64
	BeforeDirect, Direct        int32
	Created                     bool
	Arithmetic                  WorldDirectArithmeticLab
	OwnerRows, SessionRelations int
}

type WorldDirectOwnerRemovalLab struct {
	Owner                      WorldDirectLifeKey
	PreviousRevision, Revision uint64
	RowsRemoved                int
	OwnerRemoved               bool
}

type WorldDirectRemovalLab struct {
	Life                   WorldDirectLifeKey
	Owners                 []WorldDirectOwnerRemovalLab
	RowsRemoved, Relations int
}

type WorldDirectSummaryLab struct {
	Scope             WorldDirectScopeLab
	Owners, Relations int
	Closed            bool
}

type worldDirectOwnerLab struct {
	revision uint64
	rows     map[WorldDirectLifeKey]int32
}

// WorldDirectTableLab is mutable and exclusively owned by one receive loop.
// Separate instances do not share state. Detached snapshots may be shared;
// concurrent access to this table while any caller mutates it is not supported.
type WorldDirectTableLab struct {
	scope       WorldDirectScopeLab
	limits      WorldDirectLimitsLab
	owners      map[WorldDirectLifeKey]*worldDirectOwnerLab
	reverse     map[WorldDirectLifeKey]map[WorldDirectLifeKey]struct{}
	relations   int
	initialized bool
	closed      bool
}

func worldDirectCounterLab(v uint64) bool { return v > 0 && v <= WorldDirectMaxRevisionLab }

func NewWorldDirectTableLab(scope WorldDirectScopeLab, limits WorldDirectLimitsLab) (*WorldDirectTableLab, error) {
	if !worldDirectCounterLab(scope.Epoch) || !worldDirectCounterLab(scope.LocalSession) || scope.ZoneID <= 0 ||
		limits.MaxOwners < 1 || limits.MaxOwners > 10000 || limits.MaxRowsPerOwner < 1 || limits.MaxRowsPerOwner > 128 ||
		limits.MaxRelations < 1 || limits.MaxRelations > 4096 {
		return nil, ErrWorldDirectTableLab
	}
	return &WorldDirectTableLab{scope: scope, limits: limits, initialized: true,
		owners: make(map[WorldDirectLifeKey]*worldDirectOwnerLab), reverse: make(map[WorldDirectLifeKey]map[WorldDirectLifeKey]struct{})}, nil
}

func (t *WorldDirectTableLab) checkLife(life WorldDirectLifeKey, owner bool) error {
	if t == nil || !t.initialized || t.closed {
		return ErrWorldDirectTableLab
	}
	if life.Epoch != t.scope.Epoch || life.LocalSession != t.scope.LocalSession || life.ZoneID != t.scope.ZoneID || life.InstanceID != t.scope.InstanceID ||
		!worldDirectCounterLab(life.WorldToken) || !worldDirectCounterLab(life.Generation) || life.ID == 0 || life.ID > 0xffffff ||
		(life.Kind != WorldDirectPlayerLab && life.Kind != WorldDirectNPCLab) || (owner && life.Kind != WorldDirectNPCLab) {
		return fmt.Errorf("%w: %w", ErrWorldDirectTableLab, ErrWorldDirectLifeLab)
	}
	return nil
}

// ApplyDirect creates a row even for a zero delta and retains negative/zero
// components. Each admitted operation advances this owner's revision once.
// It applies no target, HP, heal, credit, quest, packet or membership side effect.
func (t *WorldDirectTableLab) ApplyDirect(owner, counterpart WorldDirectLifeKey, expectedRevision uint64, amount int32, sourceFactorBits, incomingFactorBits uint32) (WorldDirectMutationLab, error) {
	var zero WorldDirectMutationLab
	if err := t.checkLife(owner, true); err != nil {
		return zero, err
	}
	if err := t.checkLife(counterpart, false); err != nil {
		return zero, err
	}
	o := t.owners[owner]
	revision := uint64(0)
	if o != nil {
		revision = o.revision
	}
	if expectedRevision != revision || revision == WorldDirectMaxRevisionLab {
		return zero, fmt.Errorf("%w: %w", ErrWorldDirectTableLab, ErrWorldDirectRevisionLab)
	}
	before, exists := int32(0), false
	if o != nil {
		before, exists = o.rows[counterpart]
	}
	if (o == nil && len(t.owners) == t.limits.MaxOwners) ||
		(!exists && (t.relations == t.limits.MaxRelations || (o != nil && len(o.rows) == t.limits.MaxRowsPerOwner))) {
		return zero, fmt.Errorf("%w: %w", ErrWorldDirectTableLab, ErrWorldDirectCapacityLab)
	}
	arithmetic, err := ScaleWorldDirectRNELab(amount, sourceFactorBits, incomingFactorBits)
	if err != nil {
		return zero, err
	}
	// All admission, capacity, revision and arithmetic checks precede allocation
	// or retained-state changes. Unsigned addition makes wrap explicit.
	after := int32(uint32(before) + uint32(arithmetic.Delta))
	if o == nil {
		o = &worldDirectOwnerLab{rows: make(map[WorldDirectLifeKey]int32)}
		t.owners[owner] = o
	}
	if !exists {
		if t.reverse[counterpart] == nil {
			t.reverse[counterpart] = make(map[WorldDirectLifeKey]struct{})
		}
		t.reverse[counterpart][owner] = struct{}{}
		t.relations++
	}
	o.rows[counterpart] = after
	o.revision++
	return WorldDirectMutationLab{Owner: owner, Counterpart: counterpart, PreviousRevision: revision, Revision: o.revision,
		BeforeDirect: before, Direct: after, Created: !exists, Arithmetic: arithmetic,
		OwnerRows: len(o.rows), SessionRelations: t.relations}, nil
}

func (t *WorldDirectTableLab) Lookup(owner, counterpart WorldDirectLifeKey) (WorldDirectRowLab, bool, error) {
	if err := t.checkLife(owner, true); err != nil {
		return WorldDirectRowLab{}, false, err
	}
	if err := t.checkLife(counterpart, false); err != nil {
		return WorldDirectRowLab{}, false, err
	}
	if o := t.owners[owner]; o != nil {
		if direct, ok := o.rows[counterpart]; ok {
			return WorldDirectRowLab{counterpart, direct}, true, nil
		}
	}
	return WorldDirectRowLab{}, false, nil
}

func worldDirectLessLab(a, b WorldDirectLifeKey) bool {
	aa := [...]uint64{uint64(a.ID), uint64(a.Kind), a.WorldToken, a.Generation, a.LocalSession, a.Epoch, uint64(a.ZoneID), uint64(a.InstanceID)}
	bb := [...]uint64{uint64(b.ID), uint64(b.Kind), b.WorldToken, b.Generation, b.LocalSession, b.Epoch, uint64(b.ZoneID), uint64(b.InstanceID)}
	for i, v := range aa {
		if v != bb[i] {
			return v < bb[i]
		}
	}
	return false
}

// Snapshot copies rows in a stable full-life order. No internal map or backing
// array is lent to the caller. A never-created owner has revision0 and no rows.
func (t *WorldDirectTableLab) Snapshot(owner WorldDirectLifeKey) (WorldDirectSnapshotLab, error) {
	if err := t.checkLife(owner, true); err != nil {
		return WorldDirectSnapshotLab{}, err
	}
	s := WorldDirectSnapshotLab{Owner: owner}
	if o := t.owners[owner]; o != nil {
		s.Revision = o.revision
		s.Rows = make([]WorldDirectRowLab, 0, len(o.rows))
		for k, v := range o.rows {
			s.Rows = append(s.Rows, WorldDirectRowLab{k, v})
		}
		sort.Slice(s.Rows, func(i, j int) bool { return worldDirectLessLab(s.Rows[i].Counterpart, s.Rows[j].Counterpart) })
	}
	return s, nil
}

// RemoveLife atomically purges this life as owner AND counterpart. Every affected
// owner advances revision, including the deleted owner in the detached result.
// Empty surviving owners retain revisions to prevent expectedRevision0 ABA.
// Exhaustion rejects without mutation; the coordinator must then fail-close the
// session. Close remains unconditional cleanup even in that situation.
func (t *WorldDirectTableLab) RemoveLife(life WorldDirectLifeKey) (WorldDirectRemovalLab, error) {
	var zero WorldDirectRemovalLab
	if err := t.checkLife(life, false); err != nil {
		return zero, err
	}
	keys := make([]WorldDirectLifeKey, 0, len(t.reverse[life])+1)
	for key := range t.reverse[life] {
		keys = append(keys, key)
	}
	if t.owners[life] != nil {
		if _, selfRow := t.reverse[life][life]; !selfRow {
			keys = append(keys, life)
		}
	}
	for _, key := range keys {
		if t.owners[key].revision == WorldDirectMaxRevisionLab {
			return zero, fmt.Errorf("%w: %w", ErrWorldDirectTableLab, ErrWorldDirectRevisionLab)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return worldDirectLessLab(keys[i], keys[j]) })
	result := WorldDirectRemovalLab{Life: life, Owners: make([]WorldDirectOwnerRemovalLab, 0, len(keys))}
	for _, key := range keys {
		o := t.owners[key]
		n := 1
		if key == life {
			n = len(o.rows)
		}
		result.Owners = append(result.Owners, WorldDirectOwnerRemovalLab{key, o.revision, o.revision + 1, n, key == life})
		result.RowsRemoved += n
	}
	for _, key := range keys {
		o := t.owners[key]
		if key == life {
			for counterpart := range o.rows {
				delete(t.reverse[counterpart], key)
				if len(t.reverse[counterpart]) == 0 {
					delete(t.reverse, counterpart)
				}
			}
			delete(t.owners, key)
		} else {
			delete(o.rows, life)
			o.revision++
		}
	}
	delete(t.reverse, life)
	t.relations -= result.RowsRemoved
	result.Relations = t.relations
	return result, nil
}

func (t *WorldDirectTableLab) Summary() WorldDirectSummaryLab {
	if t == nil || !t.initialized {
		return WorldDirectSummaryLab{Closed: true}
	}
	return WorldDirectSummaryLab{t.scope, len(t.owners), t.relations, t.closed}
}

func (t *WorldDirectTableLab) Close() {
	if t == nil {
		return
	}
	t.closed = true
	t.owners = nil
	t.reverse = nil
	t.relations = 0
}
