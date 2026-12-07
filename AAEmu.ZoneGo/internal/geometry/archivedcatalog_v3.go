package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"unsafe"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const archivedCatalogV3Header = 64
const archivedCatalogV3Row = 128

var archivedCatalogV3Magic = [8]byte{'A', 'A', '1', '0', 'P', 'H', 'Y', '3'}

// Data availability, source-load assumptions and native admission are separate
// axes. In particular External means archived CMesh inputs, not post-render
// runtime CMesh or a registered World collider.
type ArchivedPhysicalDataKind uint32

const (
	ArchivedPhysicalEmbedded           ArchivedPhysicalDataKind = 1
	ArchivedPhysicalExternal           ArchivedPhysicalDataKind = 2
	ArchivedPhysicalConditionalAbsence ArchivedPhysicalDataKind = 3
	ArchivedPhysicalMixed              ArchivedPhysicalDataKind = 4
)

type ArchivedPhysicalSourceProfile uint32

const (
	ArchivedPhysicalInitialSimpleV2 ArchivedPhysicalSourceProfile = 1
	ArchivedPhysicalCompiledSingle  ArchivedPhysicalSourceProfile = 2
)

type ArchivedPhysicalSourceStage uint32

const (
	ArchivedPhysicalBlobStage               ArchivedPhysicalSourceStage = 1
	ArchivedPhysicalPostRenderUnknown       ArchivedPhysicalSourceStage = 2
	ArchivedPhysicalConditionalAbsenceStage ArchivedPhysicalSourceStage = 3
	// Shape/tree bytes are archived, but native wrapper finalization and query
	// semantics have not been accepted. This is never a collider-ready stage.
	ArchivedPhysicalRawPrimitiveRuntimeUnknown ArchivedPhysicalSourceStage = 4
)

// One immutable buffer owns the unchanged V2 block, compact source metadata and
// slot payloads. Model views retain this owner, never a complete visual CGF.
// Additional models sharing an exact source SHA share proof/payload objects.
type ArchivedPhysicalCatalogV3 struct {
	data       []byte
	base       *ProfiledPhysicalCatalog
	additional []archivedCatalogV3ModelData
	rows       uint32
	inputSHA   [32]byte
}
type archivedCatalogV3ModelData struct {
	proof    *compiledModelMetadataProof
	payload  *compiledModelPayload
	compound *compiledCompoundModelPayload
	kind     ArchivedPhysicalDataKind
	stage    ArchivedPhysicalSourceStage
}
type ArchivedPhysicalCatalogV3Model struct {
	catalog *ArchivedPhysicalCatalogV3
	row     uint32
}

func archivedCatalogV3Kinds(payload *compiledModelPayload) (ArchivedPhysicalDataKind, ArchivedPhysicalSourceStage) {
	if payload == nil {
		return ArchivedPhysicalConditionalAbsence, ArchivedPhysicalConditionalAbsenceStage
	}
	embedded, external, simple := false, false, false
	for _, s := range payload.slots {
		embedded = embedded || s.kind == compiledModelSlotEmbedded || s.kind == compiledModelSlotSimpleNative
		external = external || s.kind == compiledModelSlotExternal
		simple = simple || s.kind == compiledModelSlotSimpleNative
	}
	if embedded && external {
		return ArchivedPhysicalMixed, ArchivedPhysicalPostRenderUnknown
	}
	if external {
		return ArchivedPhysicalExternal, ArchivedPhysicalPostRenderUnknown
	}
	if simple {
		return ArchivedPhysicalEmbedded, ArchivedPhysicalRawPrimitiveRuntimeUnknown
	}
	return ArchivedPhysicalEmbedded, ArchivedPhysicalBlobStage
}

// Sources are compiled one at a time from verified originals. An explicit V2
// base is required; existing V1/V2 loaders and their supported profiles do not
// change. The result's loader rechecks every compact proof and payload.
func CompileArchivedPhysicalCatalogV3(base *ProfiledPhysicalCatalog, sources []PhysicalCatalogSource) (*ArchivedPhysicalCatalogV3, error) {
	return compileArchivedPhysicalCatalogV3(base, sources, false)
}
func compileArchivedPhysicalCatalogV3(base *ProfiledPhysicalCatalog, sources []PhysicalCatalogSource, permitCompound bool) (*ArchivedPhysicalCatalogV3, error) {
	if base == nil || base.ModelCount() == 0 || len(sources) == 0 || uint64(base.ModelCount())+uint64(len(sources)) > MaxPhysicalCatalogModels {
		return nil, catalogBad("V3 source count/base")
	}
	// Revalidate the base before serializing; do not trust a hand-built descriptor.
	checked, e := parseProfiledPhysicalCatalogOwned(base.data)
	if e != nil {
		return nil, e
	}
	keys := make(map[string]bool, checked.ModelCount()+len(sources))
	for row := 0; row < checked.ModelCount(); row++ {
		m, _ := checked.Model(row)
		s, _ := m.Source()
		keys[s.Key] = true
	}
	type compiled struct {
		key string
		archivedCatalogV3ModelData
		first int
	}
	models := make([]compiled, 0, len(sources))
	hashes := make(map[[32]byte]int, len(sources))
	total := uint64(archivedCatalogV3Header) + uint64(len(base.data)) + uint64(len(sources))*archivedCatalogV3Row
	for _, s := range sources {
		if !profiledCatalogKey(s.Key) || keys[s.Key] {
			return nil, catalogBad("V3 unique exact UTF-8 key")
		}
		keys[s.Key] = true
		c, err := LoadCGF(s.Path, s.SHA256)
		if err != nil {
			return nil, err
		}
		value, err := compileArchivedV3Source(c, s.Key, permitCompound)
		if err != nil {
			return nil, err
		}
		proof := value.proof
		item := compiled{s.Key, value, len(models)}
		total += uint64(len(s.Key))
		if previous, ok := hashes[proof.sourceSHA]; ok {
			old := models[previous]
			if !bytes.Equal(old.proof.data, proof.data) || !bytes.Equal(old.rawPayload(), value.rawPayload()) {
				return nil, catalogBad("V3 contradictory source SHA")
			}
			item.archivedCatalogV3ModelData, item.first = old.archivedCatalogV3ModelData, previous
		} else {
			hashes[proof.sourceSHA] = len(models)
			total += uint64(len(proof.data)) + uint64(len(value.rawPayload()))
		}
		if total > MaxPhysicalCatalogBytes {
			return nil, catalogBad("V3 byte budget")
		}
		models = append(models, item)
	}
	out := make([]byte, int(total))
	copy(out, archivedCatalogV3Magic[:])
	catalogPut(out, 8, 3)
	catalogPut(out, 12, uint32(checked.ModelCount()+len(models)))
	catalogPut(out, 16, 64)
	catalogPut(out, 20, uint32(len(base.data)))
	catalogPut(out, 24, uint32(checked.ModelCount()))
	catalogPut(out, 28, uint32(len(models)))
	rows := uint32(64 + len(base.data))
	catalogPut(out, 32, rows)
	catalogPut(out, 36, uint32(len(out)))
	catalogPut(out, 40, 128)
	copy(out[64:rows], base.data)
	cursor := rows + uint32(len(models))*128
	for i, m := range models {
		at := int(rows) + 128*i
		catalogPut(out, at, cursor)
		catalogPut(out, at+4, uint32(len(m.key)))
		copy(out[cursor:], m.key)
		cursor += uint32(len(m.key))
		if m.first != i {
			old := int(rows) + 128*m.first
			copy(out[at+8:at+24], out[old+8:old+24])
		} else {
			catalogPut(out, at+8, cursor)
			catalogPut(out, at+12, uint32(len(m.proof.data)))
			copy(out[cursor:], m.proof.data)
			cursor += uint32(len(m.proof.data))
			if raw := m.rawPayload(); len(raw) != 0 {
				catalogPut(out, at+16, cursor)
				catalogPut(out, at+20, uint32(len(raw)))
				copy(out[cursor:], raw)
				cursor += uint32(len(raw))
			}
		}
		kind, stage := m.kind, m.stage
		catalogPut(out, at+24, uint32(kind))
		catalogPut(out, at+28, uint32(m.sourceProfile()))
		catalogPut(out, at+36, uint32(stage))
		copy(out[at+40:at+72], m.proof.sourceSHA[:])
		if raw := m.rawPayload(); len(raw) != 0 {
			h := sha256.Sum256(raw)
			copy(out[at+72:at+104], h[:])
		}
	}
	return parseArchivedPhysicalCatalogV3Owned(out)
}
func archivedCatalogV3PayloadBytes(p *compiledModelPayload) []byte {
	if p == nil {
		return nil
	}
	return p.data
}
func LoadArchivedPhysicalCatalogV3(path, expectedSHA string) (*ArchivedPhysicalCatalogV3, error) {
	b, e := asset.Read(path, expectedSHA, MaxPhysicalCatalogBytes)
	if e != nil {
		return nil, e
	}
	return parseArchivedPhysicalCatalogV3Owned(b)
}
func parseArchivedPhysicalCatalogV3Owned(b []byte) (*ArchivedPhysicalCatalogV3, error) {
	bad := func(s string) (*ArchivedPhysicalCatalogV3, error) { return nil, catalogBad("V3: " + s) }
	if len(b) < 64 || len(b) > MaxPhysicalCatalogBytes || !bytes.Equal(b[:8], archivedCatalogV3Magic[:]) || catalogWord(b, 8) != 3 || catalogWord(b, 16) != 64 || catalogWord(b, 36) != uint32(len(b)) || catalogWord(b, 40) != 128 || !bytes.Equal(b[44:64], make([]byte, 20)) {
		return bad("header/version/reserved/EOF")
	}
	total, baseN, baseCount, count, rows := catalogWord(b, 12), catalogWord(b, 20), catalogWord(b, 24), catalogWord(b, 28), catalogWord(b, 32)
	end := uint64(rows) + uint64(count)*128
	if total == 0 || total > MaxPhysicalCatalogModels || baseCount == 0 || count == 0 || uint64(baseCount)+uint64(count) != uint64(total) || baseN == 0 || uint64(64)+uint64(baseN) != uint64(rows) || end > uint64(len(b)) {
		return bad("counts/base/rows span")
	}
	base, e := parseProfiledPhysicalCatalogOwned(b[64:rows:rows])
	if e != nil {
		return nil, e
	}
	if base.ModelCount() != int(baseCount) {
		return bad("embedded V2 count")
	}
	out := &ArchivedPhysicalCatalogV3{data: b, base: base, rows: rows, additional: make([]archivedCatalogV3ModelData, count)}
	keys := make(map[string]bool, total)
	baseHashes := make(map[[32]byte]int, baseCount)
	for i := 0; i < base.ModelCount(); i++ {
		m, _ := base.Model(i)
		s, _ := m.Source()
		keys[s.Key] = true
		baseHashes[s.SHA256] = i
	}
	hashes := make(map[[32]byte]int, count)
	cursor := uint32(end)
	for i := uint32(0); i < count; i++ {
		at := int(rows + i*128)
		keyAt, keyN, proofAt, proofN, payloadAt, payloadN := catalogWord(b, at), catalogWord(b, at+4), catalogWord(b, at+8), catalogWord(b, at+12), catalogWord(b, at+16), catalogWord(b, at+20)
		sourceProfile := ArchivedPhysicalSourceProfile(catalogWord(b, at+28))
		if keyAt != cursor || keyN == 0 || keyN > MaxPhysicalCatalogKeyBytes || uint64(keyAt)+uint64(keyN) > uint64(len(b)) || proofN == 0 || proofN > MaxCGFBytes || payloadN > MaxCGFBytes || (sourceProfile != ArchivedPhysicalCompiledSingle && sourceProfile != ArchivedPhysicalCompiledCompoundIdentityBasis) || catalogWord(b, at+32) != 0 || !bytes.Equal(b[at+104:at+128], make([]byte, 24)) {
			return bad("key/span/profile/eligibility/reserved")
		}
		key := string(b[keyAt : keyAt+keyN])
		if !profiledCatalogKey(key) || keys[key] {
			return bad("key identity")
		}
		keys[key] = true
		cursor += keyN
		var sourceSHA [32]byte
		copy(sourceSHA[:], b[at+40:at+72])
		if previous, ok := hashes[sourceSHA]; ok {
			oldAt := int(rows) + 128*previous
			if !bytes.Equal(b[at+8:at+40], b[oldAt+8:oldAt+40]) || !bytes.Equal(b[at+72:at+104], b[oldAt+72:oldAt+104]) {
				return bad("source alias must share spans/tags/digest")
			}
			out.additional[i] = out.additional[previous]
			if out.additional[i].compound != nil {
				if err := validateNoGeometryPrimaryKey(key); err != nil {
					return nil, err
				}
			}
			if out.additional[i].payload == nil && out.additional[i].compound == nil {
				if _, err := validateCompiledSimpleNoGeometrySource(out.additional[i].proof, sourceSHA, key); err != nil {
					return nil, err
				}
			}
		} else {
			if proofAt != cursor || uint64(proofAt)+uint64(proofN) > uint64(len(b)) {
				return bad("canonical proof span")
			}
			p, err := parseArchivedV3Metadata(b[proofAt:proofAt+proofN:proofAt+proofN], sourceProfile)
			if err != nil {
				return nil, err
			}
			if p.sourceSHA != sourceSHA {
				return bad("source SHA differs from proof")
			}
			cursor += proofN
			if (payloadN == 0 && payloadAt != 0) || (payloadN != 0 && (payloadAt != cursor || uint64(payloadAt)+uint64(payloadN) > uint64(len(b)))) {
				return bad("canonical payload span")
			}
			var raw []byte
			if payloadN != 0 {
				raw = b[payloadAt : payloadAt+payloadN : payloadAt+payloadN]
				cursor += payloadN
			}
			var digest [32]byte
			if payloadN != 0 {
				digest = sha256.Sum256(raw)
			}
			if !bytes.Equal(digest[:], b[at+72:at+104]) {
				return bad("payload digest")
			}
			value, err := parseArchivedV3Payload(raw, p, sourceProfile, key)
			if err != nil {
				return nil, err
			}
			if catalogWord(b, at+24) != uint32(value.kind) || catalogWord(b, at+36) != uint32(value.stage) {
				return bad("data kind/source stage differs from payload")
			}
			out.additional[i] = value
			hashes[sourceSHA] = int(i)
			if old, ok := baseHashes[sourceSHA]; ok {
				m, _ := base.Model(old)
				if err = validateArchivedCatalogV3BaseAlias(m, out.additional[i]); err != nil {
					return nil, err
				}
			}
		}
	}
	if cursor != uint32(len(b)) {
		return bad("trailing bytes")
	}
	out.inputSHA = sha256.Sum256(b)
	return out, nil
}

// Compare every field/byte available in both profiles. Omitted visual source
// bytes are compiler provenance authenticated by the expected outer pack SHA;
// no compact loader claims to reproduce the entire original CGF digest.
func validateArchivedCatalogV3BaseAlias(base ProfiledPhysicalCatalogModel, extra archivedCatalogV3ModelData) error {
	if extra.compound != nil {
		return catalogBad("V3 cross-base source profile differs")
	}
	s, e := base.Source()
	if e != nil {
		return e
	}
	p := extra.proof
	if s.Bytes != p.sourceBytes || s.Header != p.header {
		return catalogBad("V3 cross-base source identity")
	}
	ev, e := p.Evidence()
	if e != nil {
		return e
	}
	if base.Node() != archivedCatalogV3Node(ev) {
		return catalogBad("V3 cross-base Node differs")
	}
	for slot := 0; slot < 4; slot++ {
		a, err := base.Slot(slot)
		if err != nil {
			return err
		}
		b, err := compiledModelSourceSlotEvidence(p, ev, slot)
		if err != nil {
			return err
		}
		if a != b {
			return catalogBad("V3 cross-base slot differs")
		}
		if a.Present {
			old, ok, err := base.Physical(slot)
			if err != nil || !ok {
				return catalogBad("V3 cross-base missing physical")
			}
			if extra.payload == nil || extra.payload.slots[slot].kind != compiledModelSlotEmbedded || !bytes.Equal(old.data, extra.payload.slots[slot].physical.data) {
				return catalogBad("V3 cross-base geometry differs")
			}
		}
	}
	if proof := base.absence(); proof != nil {
		if extra.payload != nil {
			return catalogBad("V3 cross-base absence differs")
		}
		if !bytes.Equal(proof.noGeometryHeaderBytes(), p.noGeometryHeaderBytes()) || !bytes.Equal(proof.noGeometryDirectoryBytes(), p.noGeometryDirectoryBytes()) {
			return catalogBad("V3 cross-base metadata directory differs")
		}
		for i := 0; i < proof.ChunkCount(); i++ {
			ch, _ := proof.Chunk(i)
			if !noGeometryRequired(ch.TypeRaw) {
				continue
			}
			old, err := proof.noGeometryBytes(ch)
			if err != nil {
				return err
			}
			raw, err := p.noGeometryBytes(ch)
			if err != nil || !bytes.Equal(old, raw) {
				return catalogBad("V3 cross-base metadata bytes differ")
			}
		}
	}
	return nil
}
func archivedCatalogV3Node(ev CGFCompiledSimpleNodeEvidence) CGFNodeBinding {
	return CGFNodeBinding{NodeChunk: ev.NodeChunk, MeshChunk: ev.MeshChunk, MaterialChunk: ev.MaterialChunk, NameRaw: ev.NameRaw, ArchivedMeshID: ev.ArchivedMeshID, ArchivedParentID: ev.ArchivedParentID, ArchivedMaterialID: ev.ArchivedMaterialID, LocalMatrix34Bits: ev.MatrixRaw34Bits}
}
func (c *ArchivedPhysicalCatalogV3) ModelCount() int {
	if c == nil {
		return 0
	}
	return c.base.ModelCount() + len(c.additional)
}
func (c *ArchivedPhysicalCatalogV3) InputBytes() int {
	if c == nil {
		return 0
	}
	return len(c.data)
}
func (c *ArchivedPhysicalCatalogV3) InputSHA256() string {
	if c == nil {
		return ""
	}
	return hex.EncodeToString(c.inputSHA[:])
}
func (c *ArchivedPhysicalCatalogV3) EmbeddedV2SHA256() string {
	if c == nil {
		return ""
	}
	return c.base.InputSHA256()
}
func (c *ArchivedPhysicalCatalogV3) IndexBytes() int {
	if c == nil {
		return 0
	}
	n := c.base.IndexBytes() + len(c.additional)*int(unsafe.Sizeof(archivedCatalogV3ModelData{}))
	for i, x := range c.additional {
		at := int(c.rows) + i*128
		if catalogWord(c.data, at+8) != catalogWord(c.data, at)+catalogWord(c.data, at+4) {
			continue
		}
		n += int(unsafe.Sizeof(compiledModelMetadataProof{})) + x.proof.IndexBytes()
		if x.compound != nil {
			n += x.compound.indexBytes()
			continue
		}
		if x.payload != nil {
			n += int(unsafe.Sizeof(compiledModelPayload{}))
			for slot, s := range x.payload.slots {
				duplicate := false
				for j := 0; j < slot; j++ {
					if s.info.Present && s.info.SourceChunk.TableRow == x.payload.slots[j].info.SourceChunk.TableRow {
						duplicate = true
						break
					}
				}
				if duplicate {
					continue
				}
				if s.physical != nil {
					n += int(unsafe.Sizeof(PhysicalBlob{}))
				}
				if s.external != nil {
					n += int(unsafe.Sizeof(ExternalPhysicalMesh{}))
				}
			}
		}
	}
	return n
}
func (c *ArchivedPhysicalCatalogV3) WriteTo(w io.Writer) (int64, error) {
	if c == nil {
		return 0, ErrPhysicalCatalog
	}
	return (&PhysicalCatalog{data: c.data}).WriteTo(w)
}
func (c *ArchivedPhysicalCatalogV3) Model(row int) (ArchivedPhysicalCatalogV3Model, error) {
	if c == nil || row < 0 || row >= c.ModelCount() {
		return ArchivedPhysicalCatalogV3Model{}, ErrPhysicalCatalog
	}
	return ArchivedPhysicalCatalogV3Model{c, uint32(row)}, nil
}
func (m ArchivedPhysicalCatalogV3Model) valid() bool {
	return m.catalog != nil && uint64(m.row) < uint64(m.catalog.ModelCount())
}
func (m ArchivedPhysicalCatalogV3Model) extra() *archivedCatalogV3ModelData {
	if !m.valid() || m.row < uint32(m.catalog.base.ModelCount()) {
		return nil
	}
	return &m.catalog.additional[m.row-uint32(m.catalog.base.ModelCount())]
}
func (m ArchivedPhysicalCatalogV3Model) baseModel() ProfiledPhysicalCatalogModel {
	if !m.valid() || m.row >= uint32(m.catalog.base.ModelCount()) {
		return ProfiledPhysicalCatalogModel{}
	}
	v, _ := m.catalog.base.Model(int(m.row))
	return v
}
func (m ArchivedPhysicalCatalogV3Model) Source() (PhysicalCatalogSourceInfo, error) {
	if !m.valid() {
		return PhysicalCatalogSourceInfo{}, ErrPhysicalCatalog
	}
	x := m.extra()
	if x == nil {
		return m.baseModel().Source()
	}
	at := int(m.catalog.rows) + (int(m.row)-m.catalog.base.ModelCount())*128
	off, n := catalogWord(m.catalog.data, at), catalogWord(m.catalog.data, at+4)
	return PhysicalCatalogSourceInfo{string(m.catalog.data[off : off+n]), x.proof.sourceSHA, x.proof.sourceBytes, x.proof.header}, nil
}
func (m ArchivedPhysicalCatalogV3Model) DataKind() ArchivedPhysicalDataKind {
	if !m.valid() {
		return 0
	}
	if x := m.extra(); x != nil {
		return x.kind
	}
	if m.baseModel().Profile() == PhysicalModelNoGeometryInitialSimple {
		return ArchivedPhysicalConditionalAbsence
	}
	return ArchivedPhysicalEmbedded
}
func (m ArchivedPhysicalCatalogV3Model) SourceProfile() ArchivedPhysicalSourceProfile {
	if !m.valid() {
		return 0
	}
	if x := m.extra(); x != nil {
		return x.sourceProfile()
	}
	return ArchivedPhysicalInitialSimpleV2
}
func (m ArchivedPhysicalCatalogV3Model) SourceStage() ArchivedPhysicalSourceStage {
	if !m.valid() {
		return 0
	}
	if x := m.extra(); x != nil {
		return x.stage
	}
	if m.DataKind() == ArchivedPhysicalConditionalAbsence {
		return ArchivedPhysicalConditionalAbsenceStage
	}
	return ArchivedPhysicalBlobStage
}
func (m ArchivedPhysicalCatalogV3Model) NativeEligibility() PhysicalNativeEligibility {
	return PhysicalNativeEligibilityUnknown
}
func (m ArchivedPhysicalCatalogV3Model) Node() CGFNodeBinding {
	if !m.valid() {
		return CGFNodeBinding{}
	}
	if x := m.extra(); x != nil {
		if x.compound != nil {
			node, e := x.compound.metadata.Node(0)
			if e != nil {
				return CGFNodeBinding{}
			}
			return compiledCompoundBinding(node)
		}
		ev, e := x.proof.Evidence()
		if e != nil {
			return CGFNodeBinding{}
		}
		return archivedCatalogV3Node(ev)
	}
	return m.baseModel().Node()
}
func (m ArchivedPhysicalCatalogV3Model) NodeEvidence() (CGFCompiledSimpleNodeEvidence, bool, error) {
	if !m.valid() {
		return CGFCompiledSimpleNodeEvidence{}, false, ErrPhysicalCatalog
	}
	if x := m.extra(); x != nil {
		if x.compound != nil {
			return CGFCompiledSimpleNodeEvidence{}, false, nil
		}
		ev, e := x.proof.Evidence()
		return ev, e == nil, e
	}
	return CGFCompiledSimpleNodeEvidence{}, false, nil
}
func (m ArchivedPhysicalCatalogV3Model) Slot(slot int) (CGFPhysicsSlot, error) {
	if !m.valid() || slot < 0 || slot >= 4 {
		return CGFPhysicsSlot{}, ErrPhysicalCatalog
	}
	if x := m.extra(); x != nil {
		if x.compound != nil {
			return CGFPhysicsSlot{}, catalogBad("compound model requires explicit Part")
		}

		return compiledModelSourceSlot(x.proof, slot)
	}
	return m.baseModel().Slot(slot)
}

// Physical is only the embedded view. Use Slot.Present plus External to
// distinguish absent from external data; this bool is never native admission.
func (m ArchivedPhysicalCatalogV3Model) Physical(slot int) (*PhysicalBlob, bool, error) {
	if !m.valid() || slot < 0 || slot >= 4 {
		return nil, false, ErrPhysicalCatalog
	}
	if x := m.extra(); x != nil {
		if x.compound != nil {
			return nil, false, catalogBad("compound model requires explicit Part")
		}

		if x.payload == nil {
			return nil, false, nil
		}
		v := x.payload.slots[slot].physical
		return v, v != nil, nil
	}
	return m.baseModel().Physical(slot)
}
func (m ArchivedPhysicalCatalogV3Model) External(slot int) (*ExternalPhysicalMesh, bool, error) {
	if !m.valid() || slot < 0 || slot >= 4 {
		return nil, false, ErrPhysicalCatalog
	}
	x := m.extra()
	if x != nil && x.compound != nil {
		return nil, false, catalogBad("compound model requires explicit Part")
	}

	if x == nil || x.payload == nil {
		return nil, false, nil
	}
	v := x.payload.slots[slot].external
	return v, v != nil, nil
}
