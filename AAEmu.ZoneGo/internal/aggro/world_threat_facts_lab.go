package aggro

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sort"
	"sync"
)

const WorldThreatFactsMaxCounterLab uint64 = 1<<63 - 1

// Opaque canonical Game witness slots, opt-in only. No extra actor/Unit graph.
const WorldThreatFactsGameEvidenceBytesLab = 248

var (
	ErrWorldThreatFactsLab         = errors.New("invalid or closed World threat facts replica")
	ErrWorldThreatFactsLifeLab     = errors.New("invalid World threat facts life")
	ErrWorldThreatFactsRevisionLab = errors.New("World threat facts revision conflict")
	ErrWorldThreatFactsSequenceLab = errors.New("World threat facts sequence or replay conflict")
	ErrWorldThreatFactsCapacityLab = errors.New("World threat facts capacity exceeded")
	ErrWorldThreatFactsTerminalLab = errors.New("World threat facts life is terminal")
)

type WorldThreatFactsScopeLab struct {
	Epoch, LocalSession uint64
	ZoneID              int32
	InstanceID          uint32
}
type WorldThreatFactsLimitsLab struct{ MaxOwners, MaxRowsPerOwner, MaxRelations int }

// Scope is retained once per replica. Generation is resolved locally by its
// coordinator. This key deliberately carries neither stats nor a Unit pointer.
type WorldThreatFactsLifeKey struct {
	Token, Generation uint64
	ID                uint32
	Kind              uint8
}
type WorldThreatFactsRowLab struct {
	Source               WorldThreatFactsLifeKey
	Damage, Heal, Direct int32
}

func (r WorldThreatFactsRowLab) Total() int32 {
	return int32(uint32(r.Damage) + uint32(r.Heal) + uint32(r.Direct))
}

type WorldThreatFactsSnapshotLab struct {
	Scope                                     WorldThreatFactsScopeLab
	Sequence, WorldRevision, PreviousRevision uint64
	Owner                                     WorldThreatFactsLifeKey
	Baseline, OwnerDead                       bool
	Rows                                      []WorldThreatFactsRowLab
	HasGameEvidence                           bool
	HasNativeQualification                    bool
	GameEvidence                              []byte
}
type WorldThreatFactsAckLab struct {
	Scope                                     WorldThreatFactsScopeLab
	Sequence, WorldRevision, PreviousRevision uint64
	Owner                                     WorldThreatFactsLifeKey
	Baseline, OwnerDead                       bool
	SnapshotSHA256                            [32]byte
	RowCount                                  uint32
}
type WorldThreatFactsOwnerSnapshotLab struct {
	Owner                          WorldThreatFactsLifeKey
	WorldRevision                  uint64
	OwnerDead, OperationallyPruned bool
	Rows                           []WorldThreatFactsRowLab
	HasGameEvidence                bool
	HasNativeQualification         bool
	GameEvidence                   []byte
}

// WorldThreatFactsOwnerStateLab is a detached scalar view of an existing owner.
// Successful lookup distinguishes known empty from absent. Pruned operational
// rows and terminal lives remain explicit; this view grants no AI permission.
type WorldThreatFactsOwnerStateLab struct {
	Owner                          WorldThreatFactsLifeKey
	WorldRevision                  uint64
	RowCount                       int
	OwnerDead, OperationallyPruned bool
}
type WorldThreatFactsRemovalLab struct {
	Life                            WorldThreatFactsLifeKey
	AffectedOwners                  []WorldThreatFactsLifeKey
	RowsRemoved                     int
	OwnerRemoved, ReplayInvalidated bool
}
type WorldThreatFactsSummaryLab struct {
	Owners, Relations, Lives, TerminalOwners int
	LastSequence                             uint64
	Closed                                   bool
}
type worldThreatOwnerLab struct {
	key                    WorldThreatFactsLifeKey
	revision               uint64
	terminal, pruned       bool
	rows                   []WorldThreatFactsRowLab
	hasGameEvidence        bool
	hasNativeQualification bool
	gameEvidence           []byte
}
type worldThreatLifeMetaLab struct {
	key   WorldThreatFactsLifeKey
	refs  int
	owner bool
}

// WorldThreatFactsLab is an absolute, bounded operational replica. It has no
// target/AI selection, World credit, numeric threat formula or network callbacks.
// Mutations are serialized internally; callers must not concurrently mutate an
// input slice. The coordinator must resolve EVERY life before calling Apply.
type WorldThreatFactsLab struct {
	mu                     sync.RWMutex
	scope                  WorldThreatFactsScopeLab
	limits                 WorldThreatFactsLimitsLab
	owners                 map[uint64]*worldThreatOwnerLab
	lives                  map[uint64]worldThreatLifeMetaLab
	relations              int
	sequence               uint64
	replay                 bool
	lastHash, lastResolved [32]byte
	lastAck                WorldThreatFactsAckLab
	closed                 bool
}

func worldThreatCounterLab(v uint64) bool { return v > 0 && v <= WorldThreatFactsMaxCounterLab }
func worldThreatLifeValidLab(k WorldThreatFactsLifeKey) bool {
	return worldThreatCounterLab(k.Token) && worldThreatCounterLab(k.Generation) && k.ID > 0 && k.ID <= 0xffffff && k.Kind <= 1
}
func NewWorldThreatFactsLab(s WorldThreatFactsScopeLab, l WorldThreatFactsLimitsLab) (*WorldThreatFactsLab, error) {
	if !worldThreatCounterLab(s.Epoch) || !worldThreatCounterLab(s.LocalSession) || s.ZoneID <= 0 {
		return nil, ErrWorldThreatFactsLab
	}
	if l.MaxOwners < 1 || l.MaxOwners > 10000 || l.MaxRowsPerOwner < 1 || l.MaxRowsPerOwner > 128 || l.MaxRelations < 1 || l.MaxRelations > 4096 {
		return nil, ErrWorldThreatFactsCapacityLab
	}
	return &WorldThreatFactsLab{scope: s, limits: l, owners: make(map[uint64]*worldThreatOwnerLab), lives: make(map[uint64]worldThreatLifeMetaLab)}, nil
}
func worldThreatSnapshotValidLab(s WorldThreatFactsSnapshotLab) error {
	if s.HasNativeQualification && !s.HasGameEvidence {
		return ErrWorldThreatFactsLab
	}
	if (s.HasGameEvidence && len(s.GameEvidence) != len(s.Rows)*WorldThreatFactsGameEvidenceBytesLab) || (!s.HasGameEvidence && len(s.GameEvidence) != 0) {
		return ErrWorldThreatFactsLab
	}
	if !worldThreatCounterLab(s.Sequence) || !worldThreatCounterLab(s.WorldRevision) || s.PreviousRevision > WorldThreatFactsMaxCounterLab {
		return ErrWorldThreatFactsRevisionLab
	}
	if s.Baseline {
		if s.PreviousRevision != 0 {
			return ErrWorldThreatFactsRevisionLab
		}
	} else if s.PreviousRevision == 0 || s.WorldRevision <= s.PreviousRevision {
		return ErrWorldThreatFactsRevisionLab
	}
	if !worldThreatLifeValidLab(s.Owner) || s.Owner.Kind != 1 {
		return ErrWorldThreatFactsLifeLab
	}
	if len(s.Rows) > 128 || s.OwnerDead && len(s.Rows) != 0 {
		return ErrWorldThreatFactsLab
	}
	for i, r := range s.Rows {
		if !worldThreatLifeValidLab(r.Source) {
			return ErrWorldThreatFactsLifeLab
		}
		if i > 0 && s.Rows[i-1].Source.ID >= r.Source.ID {
			return ErrWorldThreatFactsLifeLab
		}
		if (r.Source.ID == s.Owner.ID || r.Source.Token == s.Owner.Token) && r.Source != s.Owner {
			return ErrWorldThreatFactsLifeLab
		}
		for j := 0; j < i; j++ {
			if s.Rows[j].Source.Token == r.Source.Token {
				return ErrWorldThreatFactsLifeLab
			}
		}
	}
	return nil
}

// The canonical wire SHA is supplied by the coordinator. An additional private
// digest covers the resolved DTO including local generation, so a caller cannot
// make a changed DTO replay merely by reusing the supplied wire SHA.
func worldThreatResolvedDigestLab(s WorldThreatFactsSnapshotLab) [32]byte {
	h := sha256.New()
	var b [64]byte
	put := func(v uint64) { binary.LittleEndian.PutUint64(b[:8], v); _, _ = h.Write(b[:8]) }
	life := func(k WorldThreatFactsLifeKey) {
		put(k.Token)
		put(k.Generation)
		put(uint64(k.ID))
		put(uint64(k.Kind))
	}
	put(s.Scope.Epoch)
	put(s.Scope.LocalSession)
	put(uint64(uint32(s.Scope.ZoneID)))
	put(uint64(s.Scope.InstanceID))
	put(s.Sequence)
	put(s.WorldRevision)
	put(s.PreviousRevision)
	var f uint64
	if s.Baseline {
		f |= 1
	}
	if s.OwnerDead {
		f |= 2
	}
	put(f)
	life(s.Owner)
	put(uint64(len(s.Rows)))
	for _, r := range s.Rows {
		life(r.Source)
		put(uint64(uint32(r.Damage)))
		put(uint64(uint32(r.Heal)))
		put(uint64(uint32(r.Direct)))
	}
	if s.HasGameEvidence {
		if s.HasNativeQualification {
			put(2)
		} else {
			put(1)
		}
		_, _ = h.Write(s.GameEvidence)
	}
	var out [32]byte
	copy(out[:], h.Sum(b[:0]))
	return out
}
func (t *WorldThreatFactsLab) checkLifeLocked(k WorldThreatFactsLifeKey) error {
	if m, ok := t.lives[k.Token]; ok && m.key != k {
		return ErrWorldThreatFactsLifeLab
	}
	for token, m := range t.lives {
		if token != k.Token && m.key.ID == k.ID {
			return ErrWorldThreatFactsLifeLab
		}
	}
	return nil
}
func (t *WorldThreatFactsLab) ownerMetaLocked(k WorldThreatFactsLifeKey, yes bool) {
	m := t.lives[k.Token]
	m.key = k
	m.owner = yes
	if m.refs == 0 && !m.owner {
		delete(t.lives, k.Token)
	} else {
		t.lives[k.Token] = m
	}
}
func (t *WorldThreatFactsLab) refLocked(k WorldThreatFactsLifeKey, delta int) {
	m := t.lives[k.Token]
	m.key = k
	m.refs += delta
	if m.refs == 0 && !m.owner {
		delete(t.lives, k.Token)
	} else {
		t.lives[k.Token] = m
	}
}

// purgeSourceLocked changes operational rows without inventing a WorldRevision.
// It intentionally scans bounded compact rows instead of retaining a reverse
// graph. Returned owner ordering is canonical, independent of map iteration.
func (t *WorldThreatFactsLab) purgeSourceLocked(k WorldThreatFactsLifeKey) ([]WorldThreatFactsLifeKey, int) {
	var affected []WorldThreatFactsLifeKey
	removed := 0
	for _, o := range t.owners {
		for i, r := range o.rows {
			if r.Source == k {
				if o.hasGameEvidence {
					width := WorldThreatFactsGameEvidenceBytesLab
					copy(o.gameEvidence[i*width:], o.gameEvidence[(i+1)*width:])
					clear(o.gameEvidence[len(o.gameEvidence)-width:])
					o.gameEvidence = o.gameEvidence[:len(o.gameEvidence)-width]
					if len(o.gameEvidence) == 0 {
						o.gameEvidence = nil
					} else if cap(o.gameEvidence) > 2*len(o.gameEvidence) {
						o.gameEvidence = append([]byte(nil), o.gameEvidence...)
					}
				}
				copy(o.rows[i:], o.rows[i+1:])
				o.rows[len(o.rows)-1] = WorldThreatFactsRowLab{}
				o.rows = o.rows[:len(o.rows)-1]
				// Bound retained capacity by current rows, not historical peak.
				if len(o.rows) == 0 {
					o.rows = nil
				} else if cap(o.rows) > 2*len(o.rows) {
					compact := make([]WorldThreatFactsRowLab, len(o.rows))
					copy(compact, o.rows)
					o.rows = compact
				}
				o.pruned = true
				t.refLocked(k, -1)
				t.relations--
				removed++
				affected = append(affected, o.key)
				break
			}
		}
	}
	sort.Slice(affected, func(i, j int) bool { return affected[i].ID < affected[j].ID })
	return affected, removed
}
func (t *WorldThreatFactsLab) ApplySnapshot(s WorldThreatFactsSnapshotLab, canonicalSHA [32]byte) (WorldThreatFactsAckLab, bool, error) {
	var zero WorldThreatFactsAckLab
	if t == nil {
		return zero, false, ErrWorldThreatFactsLab
	}
	if err := worldThreatSnapshotValidLab(s); err != nil {
		return zero, false, err
	}
	resolved := worldThreatResolvedDigestLab(s)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || s.Scope != t.scope {
		return zero, false, ErrWorldThreatFactsLab
	}
	if s.Sequence == t.sequence {
		if t.replay && canonicalSHA == t.lastHash && resolved == t.lastResolved {
			return t.lastAck, true, nil
		}
		return zero, false, ErrWorldThreatFactsSequenceLab
	}
	if t.sequence == WorldThreatFactsMaxCounterLab || s.Sequence != t.sequence+1 {
		return zero, false, ErrWorldThreatFactsSequenceLab
	}
	old := t.owners[s.Owner.Token]
	if old != nil && old.key != s.Owner {
		return zero, false, ErrWorldThreatFactsLifeLab
	}
	if s.Baseline {
		if old != nil {
			return zero, false, ErrWorldThreatFactsRevisionLab
		}
	} else if old == nil || s.PreviousRevision != old.revision {
		return zero, false, ErrWorldThreatFactsRevisionLab
	}
	if old != nil && old.terminal && !s.OwnerDead {
		return zero, false, ErrWorldThreatFactsTerminalLab
	}
	if err := t.checkLifeLocked(s.Owner); err != nil {
		return zero, false, err
	}
	for _, r := range s.Rows {
		if err := t.checkLifeLocked(r.Source); err != nil {
			return zero, false, err
		}
		if o := t.owners[r.Source.Token]; o != nil && o.terminal {
			return zero, false, ErrWorldThreatFactsTerminalLab
		}
	}
	oldCount := 0
	if old != nil {
		oldCount = len(old.rows)
	}
	if len(s.Rows) > t.limits.MaxRowsPerOwner || (old == nil && len(t.owners) >= t.limits.MaxOwners) || t.relations-oldCount+len(s.Rows) > t.limits.MaxRelations {
		return zero, false, ErrWorldThreatFactsCapacityLab
	}
	// Everything rejectable above has completed before allocating retained rows
	// or changing any owner, revision, global sequence, metadata or replay cache.
	var rows []WorldThreatFactsRowLab
	if len(s.Rows) > 0 {
		rows = make([]WorldThreatFactsRowLab, len(s.Rows))
		copy(rows, s.Rows)
	}
	if old != nil {
		for _, r := range old.rows {
			t.refLocked(r.Source, -1)
		}
	}
	t.ownerMetaLocked(s.Owner, true)
	for _, r := range rows {
		t.refLocked(r.Source, 1)
	}
	t.relations += len(rows) - oldCount
	t.owners[s.Owner.Token] = &worldThreatOwnerLab{key: s.Owner, revision: s.WorldRevision, terminal: s.OwnerDead, rows: rows, hasGameEvidence: s.HasGameEvidence, hasNativeQualification: s.HasNativeQualification, gameEvidence: append([]byte(nil), s.GameEvidence...)}
	if s.OwnerDead {
		t.purgeSourceLocked(s.Owner)
	}
	a := WorldThreatFactsAckLab{Scope: s.Scope, Sequence: s.Sequence, WorldRevision: s.WorldRevision, PreviousRevision: s.PreviousRevision, Owner: s.Owner, Baseline: s.Baseline, OwnerDead: s.OwnerDead, SnapshotSHA256: canonicalSHA, RowCount: uint32(len(rows))}
	t.sequence = s.Sequence
	t.lastHash = canonicalSHA
	t.lastResolved = resolved
	t.lastAck = a
	t.replay = true
	return a, false, nil
}
func (t *WorldThreatFactsLab) RemoveLife(k WorldThreatFactsLifeKey) (WorldThreatFactsRemovalLab, error) {
	out := WorldThreatFactsRemovalLab{Life: k}
	if t == nil || !worldThreatLifeValidLab(k) {
		return out, ErrWorldThreatFactsLifeLab
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return out, ErrWorldThreatFactsLab
	}
	if m, ok := t.lives[k.Token]; ok && m.key != k {
		return out, ErrWorldThreatFactsLifeLab
	}
	if o := t.owners[k.Token]; o != nil {
		out.OwnerRemoved = true
		out.RowsRemoved = len(o.rows)
		for _, r := range o.rows {
			t.refLocked(r.Source, -1)
		}
		t.relations -= len(o.rows)
		delete(t.owners, k.Token)
		t.ownerMetaLocked(k, false)
	}
	var removed int
	out.AffectedOwners, removed = t.purgeSourceLocked(k)
	out.RowsRemoved += removed
	if t.replay {
		invalid := t.lastAck.Owner == k
		for _, owner := range out.AffectedOwners {
			if owner == t.lastAck.Owner {
				invalid = true
			}
		}
		if invalid {
			t.replay = false
			t.lastHash = [32]byte{}
			t.lastResolved = [32]byte{}
			t.lastAck = WorldThreatFactsAckLab{}
			out.ReplayInvalidated = true
		}
	}
	return out, nil
}
func (t *WorldThreatFactsLab) State(k WorldThreatFactsLifeKey) (WorldThreatFactsOwnerStateLab, error) {
	var out WorldThreatFactsOwnerStateLab
	if t == nil || !worldThreatLifeValidLab(k) {
		return out, ErrWorldThreatFactsLifeLab
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.closed {
		return out, ErrWorldThreatFactsLab
	}
	o := t.owners[k.Token]
	if o == nil || o.key != k {
		return out, ErrWorldThreatFactsLifeLab
	}
	return WorldThreatFactsOwnerStateLab{Owner: o.key, WorldRevision: o.revision, RowCount: len(o.rows), OwnerDead: o.terminal, OperationallyPruned: o.pruned}, nil
}

func (t *WorldThreatFactsLab) Snapshot(k WorldThreatFactsLifeKey) (WorldThreatFactsOwnerSnapshotLab, error) {
	var out WorldThreatFactsOwnerSnapshotLab
	if t == nil || !worldThreatLifeValidLab(k) {
		return out, ErrWorldThreatFactsLifeLab
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.closed {
		return out, ErrWorldThreatFactsLab
	}
	o := t.owners[k.Token]
	if o == nil || o.key != k {
		return out, ErrWorldThreatFactsLifeLab
	}
	return WorldThreatFactsOwnerSnapshotLab{Owner: o.key, WorldRevision: o.revision, OwnerDead: o.terminal, OperationallyPruned: o.pruned, Rows: append([]WorldThreatFactsRowLab(nil), o.rows...), HasGameEvidence: o.hasGameEvidence, HasNativeQualification: o.hasNativeQualification, GameEvidence: append([]byte(nil), o.gameEvidence...)}, nil
}
func (t *WorldThreatFactsLab) Lookup(owner, source WorldThreatFactsLifeKey) (WorldThreatFactsRowLab, bool, error) {
	var zero WorldThreatFactsRowLab
	if t == nil || !worldThreatLifeValidLab(owner) || !worldThreatLifeValidLab(source) {
		return zero, false, ErrWorldThreatFactsLifeLab
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.closed {
		return zero, false, ErrWorldThreatFactsLab
	}
	o := t.owners[owner.Token]
	if o == nil || o.key != owner {
		return zero, false, ErrWorldThreatFactsLifeLab
	}
	lo, hi := 0, len(o.rows)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if o.rows[mid].Source.ID < source.ID {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(o.rows) && o.rows[lo].Source == source {
		return o.rows[lo], true, nil
	}
	return zero, false, nil
}
func (t *WorldThreatFactsLab) IsTerminal(k WorldThreatFactsLifeKey) (bool, error) {
	if t == nil || !worldThreatLifeValidLab(k) {
		return false, ErrWorldThreatFactsLifeLab
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.closed {
		return false, ErrWorldThreatFactsLab
	}
	if m, ok := t.lives[k.Token]; ok && m.key != k {
		return false, ErrWorldThreatFactsLifeLab
	}
	o := t.owners[k.Token]
	return o != nil && o.terminal, nil
}
func (t *WorldThreatFactsLab) Summary() WorldThreatFactsSummaryLab {
	if t == nil {
		return WorldThreatFactsSummaryLab{Closed: true}
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	s := WorldThreatFactsSummaryLab{Owners: len(t.owners), Relations: t.relations, Lives: len(t.lives), LastSequence: t.sequence, Closed: t.closed}
	for _, o := range t.owners {
		if o.terminal {
			s.TerminalOwners++
		}
	}
	return s
}

// Close always purges, including terminal lives and exhausted revisions. It
// neither emits ACKs nor invokes observers. The caller must close before notify.
func (t *WorldThreatFactsLab) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	clear(t.owners)
	clear(t.lives)
	t.relations = 0
	t.replay = false
	t.lastHash = [32]byte{}
	t.lastResolved = [32]byte{}
	t.lastAck = WorldThreatFactsAckLab{}
	t.closed = true
}
