package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"unicode/utf8"
	"unsafe"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const profiledCatalogHeader = 48
const profiledCatalogRow = 56

var profiledCatalogMagic = [8]byte{'A', 'A', '1', '0', 'P', 'H', 'Y', '2'}

// ProfiledPhysicalCatalog is explicit V2: an unchanged embedded V1 physical pack
// plus compact, validated NoGeometry evidence. It owns one private allocation;
// both V1 streams and evidence are clipped immutable subspans of that allocation.
// No original visual CGF/vertex/index buffer survives compilation or loading.
type ProfiledPhysicalCatalog struct {
	data     []byte
	physical *PhysicalCatalog
	absent   []*noGeometryProof
	rows     uint32
	inputSHA [32]byte
}
type ProfiledPhysicalCatalogModel struct {
	catalog *ProfiledPhysicalCatalog
	row     uint32
}
type NoGeometryEvidencePayload struct {
	SourceChunk CGFChunk
	Storage     PhysicalSpan
	SHA256      [32]byte
}

var _ ArchivedPhysicalModel = ProfiledPhysicalCatalogModel{}
var _ ArchivedPhysicalModel = (*CGFProfiledBinding)(nil)

func profiledCatalogKey(key string) bool {
	return len(key) > 0 && len(key) <= MaxPhysicalCatalogKeyBytes && utf8.ValidString(key) && bytes.IndexByte([]byte(key), 0) < 0
}
func CompileProfiledPhysicalCatalog(sources []PhysicalCatalogSource) (*ProfiledPhysicalCatalog, error) {
	if len(sources) == 0 || len(sources) > MaxPhysicalCatalogModels {
		return nil, catalogBad("V2 source count")
	}
	var physical []PhysicalCatalogSource
	type absentSource struct {
		key   string
		proof *noGeometryProof
	}
	var absent []absentSource
	keys := make(map[string]bool, len(sources))
	retained := uint64(0)
	for _, s := range sources {
		if !profiledCatalogKey(s.Key) || keys[s.Key] {
			return nil, catalogBad("V2 unique bounded UTF-8 key")
		}
		keys[s.Key] = true
		p, e := LoadCGFProfiledBinding(s.Path, s.SHA256, s.Key)
		if e != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrPhysicalCatalog, s.Key, e)
		}
		if p.Profile() == PhysicalModelEmbeddedStreamsV1 {
			physical = append(physical, s)
			continue
		}
		proof, e := compileNoGeometryProof(p, s.Key)
		if e != nil {
			return nil, e
		}
		retained += uint64(len(proof.data)) + uint64(len(s.Key)) + profiledCatalogRow
		if retained > MaxPhysicalCatalogBytes {
			return nil, catalogBad("V2 evidence byte budget")
		}
		absent = append(absent, absentSource{s.Key, proof})
	}
	if len(absent) == 0 {
		return nil, catalogBad("V2 requires explicit NoGeometry models; physical-only uses V1")
	}
	var base *PhysicalCatalog
	var baseData []byte
	if len(physical) != 0 {
		var e error
		base, e = CompilePhysicalCatalog(physical)
		if e != nil {
			return nil, e
		}
		baseData = base.data
	}
	total := uint64(profiledCatalogHeader) + uint64(len(baseData)) + retained
	if total > MaxPhysicalCatalogBytes {
		return nil, catalogBad("V2 complete byte budget")
	}
	out := make([]byte, int(total))
	copy(out, profiledCatalogMagic[:])
	catalogPut(out, 8, 2)
	catalogPut(out, 12, uint32(len(sources)))
	catalogPut(out, 16, profiledCatalogHeader)
	catalogPut(out, 20, uint32(len(baseData)))
	catalogPut(out, 24, uint32(len(physical)))
	catalogPut(out, 28, uint32(len(absent)))
	rows := uint32(profiledCatalogHeader + len(baseData))
	catalogPut(out, 32, rows)
	catalogPut(out, 36, uint32(len(out)))
	catalogPut(out, 40, uint32(PhysicalModelNoGeometryInitialSimple))
	copy(out[48:rows], baseData)
	cursor := rows + uint32(len(absent))*profiledCatalogRow
	for i, s := range absent {
		at := int(rows) + i*profiledCatalogRow
		catalogPut(out, at, cursor)
		catalogPut(out, at+4, uint32(len(s.key)))
		copy(out[cursor:], s.key)
		cursor += uint32(len(s.key))
		catalogPut(out, at+8, cursor)
		catalogPut(out, at+12, uint32(len(s.proof.data)))
		copy(out[at+16:at+48], s.proof.sourceSHA[:])
		catalogPut(out, at+48, uint32(PhysicalModelNoGeometryInitialSimple))
		copy(out[cursor:], s.proof.data)
		cursor += uint32(len(s.proof.data))
	}
	return parseProfiledPhysicalCatalogOwned(out)
}
func LoadProfiledPhysicalCatalog(path, expectedSHA string) (*ProfiledPhysicalCatalog, error) {
	b, e := asset.Read(path, expectedSHA, MaxPhysicalCatalogBytes)
	if e != nil {
		return nil, e
	}
	return parseProfiledPhysicalCatalogOwned(b)
}
func parseProfiledPhysicalCatalogOwned(b []byte) (*ProfiledPhysicalCatalog, error) {
	bad := func(s string) (*ProfiledPhysicalCatalog, error) { return nil, catalogBad("V2: " + s) }
	if len(b) < 48 || len(b) > MaxPhysicalCatalogBytes || !bytes.Equal(b[:8], profiledCatalogMagic[:]) || catalogWord(b, 8) != 2 || catalogWord(b, 16) != 48 || catalogWord(b, 36) != uint32(len(b)) || catalogWord(b, 40) != uint32(PhysicalModelNoGeometryInitialSimple) || catalogWord(b, 44) != 0 {
		return bad("header/version/profile/EOF")
	}
	total, physical, absent, baseBytes, rows := catalogWord(b, 12), catalogWord(b, 24), catalogWord(b, 28), catalogWord(b, 20), catalogWord(b, 32)
	end := uint64(rows) + uint64(absent)*profiledCatalogRow
	if total == 0 || total > MaxPhysicalCatalogModels || absent == 0 || uint64(physical)+uint64(absent) != uint64(total) || uint64(48)+uint64(baseBytes) != uint64(rows) || end > uint64(len(b)) || (physical == 0) != (baseBytes == 0) {
		return bad("counts/row spans")
	}
	var base *PhysicalCatalog
	if physical != 0 {
		var e error
		base, e = parsePhysicalCatalogOwned(b[48:rows:rows])
		if e != nil {
			return nil, e
		}
		if base.ModelCount() != int(physical) {
			return bad("V1 model count differs")
		}
	}
	c := &ProfiledPhysicalCatalog{data: b, physical: base, absent: make([]*noGeometryProof, absent), rows: rows}
	keys := make(map[string]bool, total)
	hashes := make(map[[32]byte]int, total)
	for i := 0; i < base.ModelCount(); i++ {
		m, _ := base.Model(i)
		s, _ := m.Source()
		keys[s.Key] = true
		hashes[s.SHA256] = -1
	}
	cursor := uint32(end)
	for row := uint32(0); row < absent; row++ {
		at := int(rows + row*profiledCatalogRow)
		keyAt, keyN, proofAt, proofN := catalogWord(b, at), catalogWord(b, at+4), catalogWord(b, at+8), catalogWord(b, at+12)
		if keyAt != cursor || keyN == 0 || keyN > MaxPhysicalCatalogKeyBytes || uint64(keyAt)+uint64(keyN) != uint64(proofAt) || uint64(proofAt)+uint64(proofN) > uint64(len(b)) || proofN == 0 || proofN > MaxCGFBytes || catalogWord(b, at+48) != uint32(PhysicalModelNoGeometryInitialSimple) || catalogWord(b, at+52) != 0 {
			return bad("canonical key/evidence span/tag")
		}
		key := string(b[keyAt:proofAt])
		if !profiledCatalogKey(key) || keys[key] {
			return bad("key identity")
		}
		keys[key] = true
		proof, e := parseNoGeometryProofOwned(b[proofAt:proofAt+proofN:proofAt+proofN], key)
		if e != nil {
			return nil, e
		}
		if !bytes.Equal(proof.sourceSHA[:], b[at+16:at+48]) {
			return bad("source digest differs from evidence")
		}
		if old, ok := hashes[proof.sourceSHA]; ok {
			if old < 0 || !bytes.Equal(c.absent[old].data, proof.data) {
				return bad("contradictory source SHA provenance/profile")
			}
		} else {
			hashes[proof.sourceSHA] = int(row)
		}
		c.absent[row] = proof
		cursor = proofAt + proofN
	}
	if cursor != uint32(len(b)) {
		return bad("trailing bytes")
	}
	c.inputSHA = sha256.Sum256(b)
	return c, nil
}
func (c *ProfiledPhysicalCatalog) ModelCount() int {
	if c == nil {
		return 0
	}
	return c.physical.ModelCount() + len(c.absent)
}
func (c *ProfiledPhysicalCatalog) GeometryModelCount() int {
	if c == nil {
		return 0
	}
	return c.physical.ModelCount()
}
func (c *ProfiledPhysicalCatalog) NoGeometryModelCount() int {
	if c == nil {
		return 0
	}
	return len(c.absent)
}
func (c *ProfiledPhysicalCatalog) StreamCount() int {
	if c == nil {
		return 0
	}
	return c.physical.StreamCount()
}
func (c *ProfiledPhysicalCatalog) InputBytes() int {
	if c == nil {
		return 0
	}
	return len(c.data)
}
func (c *ProfiledPhysicalCatalog) InputSHA256() string {
	if c == nil {
		return ""
	}
	return hex.EncodeToString(c.inputSHA[:])
}
func (c *ProfiledPhysicalCatalog) EmbeddedV1SHA256() string {
	if c == nil {
		return ""
	}
	return c.physical.InputSHA256()
}
func (c *ProfiledPhysicalCatalog) IndexBytes() int {
	if c == nil {
		return 0
	}
	n := c.physical.IndexBytes() + len(c.absent)*(int(unsafe.Sizeof(noGeometryProof{}))+int(unsafe.Sizeof((*noGeometryProof)(nil))))
	for _, p := range c.absent {
		n += 8 * len(p.chunks)
	}
	return n
}
func (c *ProfiledPhysicalCatalog) WriteTo(w io.Writer) (int64, error) {
	if c == nil {
		return 0, ErrPhysicalCatalog
	}
	return (&PhysicalCatalog{data: c.data}).WriteTo(w)
}
func (c *ProfiledPhysicalCatalog) Model(row int) (ProfiledPhysicalCatalogModel, error) {
	if c == nil || row < 0 || row >= c.ModelCount() {
		return ProfiledPhysicalCatalogModel{}, ErrPhysicalCatalog
	}
	return ProfiledPhysicalCatalogModel{c, uint32(row)}, nil
}
func (m ProfiledPhysicalCatalogModel) valid() bool {
	return m.catalog != nil && int(m.row) < m.catalog.ModelCount()
}
func (m ProfiledPhysicalCatalogModel) absence() *noGeometryProof {
	if !m.valid() || int(m.row) < m.catalog.GeometryModelCount() {
		return nil
	}
	return m.catalog.absent[int(m.row)-m.catalog.GeometryModelCount()]
}
func (m ProfiledPhysicalCatalogModel) Profile() PhysicalModelProfile {
	if !m.valid() {
		return 0
	}
	if m.absence() != nil {
		return PhysicalModelNoGeometryInitialSimple
	}
	return PhysicalModelEmbeddedStreamsV1
}
func (m ProfiledPhysicalCatalogModel) Source() (PhysicalCatalogSourceInfo, error) {
	if !m.valid() {
		return PhysicalCatalogSourceInfo{}, ErrPhysicalCatalog
	}
	if p := m.absence(); p != nil {
		at := int(m.catalog.rows) + (int(m.row)-m.catalog.GeometryModelCount())*profiledCatalogRow
		off, n := catalogWord(m.catalog.data, at), catalogWord(m.catalog.data, at+4)
		return PhysicalCatalogSourceInfo{Key: string(m.catalog.data[off : off+n]), SHA256: p.sourceSHA, Bytes: p.sourceBytes, Header: p.header}, nil
	}
	v, _ := m.catalog.physical.Model(int(m.row))
	return v.Source()
}
func (m ProfiledPhysicalCatalogModel) Node() CGFNodeBinding {
	if !m.valid() {
		return CGFNodeBinding{}
	}
	if p := m.absence(); p != nil {
		return p.validated.node
	}
	v, _ := m.catalog.physical.Model(int(m.row))
	return v.Node()
}
func (m ProfiledPhysicalCatalogModel) Slot(slot int) (CGFPhysicsSlot, error) {
	if !m.valid() || slot < 0 || slot >= 4 {
		return CGFPhysicsSlot{}, ErrPhysicalCatalog
	}
	if m.absence() != nil {
		return CGFPhysicsSlot{Slot: uint32(slot), RegistrationType: 0x1000 + uint32(slot)}, nil
	}
	v, _ := m.catalog.physical.Model(int(m.row))
	return v.Slot(slot)
}
func (m ProfiledPhysicalCatalogModel) Physical(slot int) (*PhysicalBlob, bool, error) {
	if !m.valid() || slot < 0 || slot >= 4 {
		return nil, false, ErrPhysicalCatalog
	}
	if m.absence() != nil {
		return nil, false, nil
	}
	v, _ := m.catalog.physical.Model(int(m.row))
	return v.Physical(slot)
}
func (m ProfiledPhysicalCatalogModel) StorageSpan(slot int) (PhysicalSpan, bool, error) {
	if !m.valid() || slot < 0 || slot >= 4 {
		return PhysicalSpan{}, false, ErrPhysicalCatalog
	}
	if m.absence() != nil {
		return PhysicalSpan{}, false, nil
	}
	v, _ := m.catalog.physical.Model(int(m.row))
	s, ok, e := v.StorageSpan(slot)
	if ok {
		s.Offset += 48
	}
	return s, ok, e
}
func (m ProfiledPhysicalCatalogModel) NoGeometryEvidence() (CGFNoGeometryEvidence, bool) {
	if p := m.absence(); p != nil {
		return p.validated.evidence, true
	}
	return CGFNoGeometryEvidence{}, false
}
func (m ProfiledPhysicalCatalogModel) NoGeometrySubset(row int) (CGFNoGeometrySubset, error) {
	if p := m.absence(); p != nil {
		return cgfProfiledSubset(p, p.validated.node, p.validated.evidence, row)
	}
	return CGFNoGeometrySubset{}, ErrPhysicalCatalog
}
func (m ProfiledPhysicalCatalogModel) EvidenceBytes() int {
	if p := m.absence(); p != nil {
		return len(p.data)
	}
	return 0
}
func (m ProfiledPhysicalCatalogModel) EvidencePayloadCount() int {
	if p := m.absence(); p != nil {
		return int(p.payloads)
	}
	return 0
}
func (m ProfiledPhysicalCatalogModel) EvidencePayload(row int) (NoGeometryEvidencePayload, error) {
	p := m.absence()
	if p == nil || row < 0 || row >= int(p.payloads) {
		return NoGeometryEvidencePayload{}, ErrPhysicalCatalog
	}
	at := 80 + int(p.dirBytes) + row*noGeometryProofRow
	ch, e := noGeometryFind(p, int32(p.word(catalogWord(p.data, at), 12)))
	if e != nil {
		return NoGeometryEvidencePayload{}, e
	}
	outer := int(m.catalog.rows) + (int(m.row)-m.catalog.GeometryModelCount())*profiledCatalogRow
	out := NoGeometryEvidencePayload{SourceChunk: ch, Storage: PhysicalSpan{catalogWord(m.catalog.data, outer+8) + catalogWord(p.data, at+4), catalogWord(p.data, at+8)}}
	copy(out.SHA256[:], p.data[at+12:at+44])
	return out, nil
}
