package geometry

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"unsafe"
)

const compiledCompoundPayloadHeader = 16
const compiledCompoundPayloadRow = 64

var compiledCompoundPayloadMagic = [8]byte{'A', 'A', '1', '0', 'C', 'D', 'T', 0}

// The compound retains one source ledger and one compact geometry buffer.
// Profile part rows preserve the selected Node/Mesh relationship. They never
// stand in for native part IDs, collider selection or native runtime admission.
type compiledCompoundModelPayload struct {
	data     []byte
	proof    *compiledModelMetadataProof
	metadata *CGFCompiledCompoundMetadata
	parts    []*compiledModelPayload
}

func compileCompiledCompoundModelPayload(c *CGF, p *compiledModelMetadataProof) (*compiledCompoundModelPayload, error) {
	if c == nil || p == nil {
		return nil, compiledModelPayloadBad("compound original/ledger required")
	}
	original, e := InspectCGFCompiledCompound(c)
	if e != nil {
		return nil, e
	}
	view, e := inspectCGFCompiledCompoundMetadata(p, p.sourceSHA)
	if e != nil {
		return nil, e
	}
	if c.inputSHA != p.sourceSHA || original.NodeCount() != view.NodeCount() {
		return nil, compiledModelPayloadBad("compound source/Node count")
	}
	n := view.NodeCount()
	payloads := make([]*compiledModelPayload, n)
	first := make([]uint32, n)
	// Deduplicate complete equal DTA records across source parts. Runtime views
	// are still checked in each Mesh context, so external provenance stays exact.
	hashes := make(map[[32]byte]uint32, n)
	total := uint64(16) + uint64(n)*64
	for row := uint32(0); row < n; row++ {
		node, e := view.Node(row)
		if e != nil {
			return nil, e
		}
		rawNode, e := original.Node(row)
		if e != nil || node != rawNode {
			return nil, compiledModelPayloadBad("compound source Node evidence differs")
		}
		payload, e := compileCompiledMeshPayload(c, p, node.ArchivedMeshID)
		if e != nil {
			return nil, e
		}
		payloads[row] = payload
		first[row] = row
		if payload == nil {
			if row != 0 {
				return nil, compiledModelPayloadBad("only scoped root may lack geometry")
			}
			continue
		}
		h := sha256.Sum256(payload.data)
		if old, ok := hashes[h]; ok {
			if !bytes.Equal(payloads[old].data, payload.data) {
				return nil, compiledModelPayloadBad("compound payload SHA collision")
			}
			first[row] = old
		} else {
			hashes[h] = row
			total += uint64(len(payload.data))
		}
		if total > MaxCGFBytes {
			return nil, compiledModelPayloadBad("compound payload byte budget")
		}
	}
	out := make([]byte, int(total))
	copy(out, compiledCompoundPayloadMagic[:])
	catalogPut(out, 8, 1)
	catalogPut(out, 12, n)
	cursor := uint32(16) + n*64
	for row := uint32(0); row < n; row++ {
		node, _ := view.Node(row)
		at := 16 + int(row)*64
		catalogPut(out, at, row)
		catalogPut(out, at+4, uint32(node.NodeChunk.ID))
		catalogPut(out, at+8, uint32(node.ArchivedMeshID))
		kind, _ := archivedCatalogV3Kinds(payloads[row])
		catalogPut(out, at+20, uint32(kind))
		if payloads[row] == nil {
			continue
		}
		h := sha256.Sum256(payloads[row].data)
		copy(out[at+24:at+56], h[:])
		if first[row] != row {
			oldAt := 16 + int(first[row])*64
			copy(out[at+12:at+20], out[oldAt+12:oldAt+20])
			continue
		}
		catalogPut(out, at+12, cursor)
		catalogPut(out, at+16, uint32(len(payloads[row].data)))
		copy(out[cursor:], payloads[row].data)
		cursor += uint32(len(payloads[row].data))
	}
	return parseCompiledCompoundModelPayloadOwned(out, p)
}

func parseCompiledCompoundModelPayloadOwned(b []byte, p *compiledModelMetadataProof) (*compiledCompoundModelPayload, error) {
	bad := func(s string) (*compiledCompoundModelPayload, error) {
		return nil, compiledModelPayloadBad("compound: " + s)
	}
	if p == nil || len(b) < 16 || len(b) > MaxCGFBytes || !bytes.Equal(b[:8], compiledCompoundPayloadMagic[:]) || catalogWord(b, 8) != 1 {
		return bad("header/version/ledger/budget")
	}
	metadata, e := inspectCGFCompiledCompoundMetadata(p, p.sourceSHA)
	if e != nil {
		return nil, e
	}
	n := catalogWord(b, 12)
	start := uint64(16) + uint64(n)*64
	if n != metadata.NodeCount() || start > uint64(len(b)) {
		return bad("part count/rows")
	}
	out := &compiledCompoundModelPayload{data: b, proof: p, metadata: metadata, parts: make([]*compiledModelPayload, n)}
	hashes := make(map[[32]byte]uint32, n)
	cursor := uint32(start)
	sourceBodies := make([]compiledModelPayloadSourceInterval, 0, int(n)*4)
	for row := uint32(0); row < n; row++ {
		node, e := metadata.Node(row)
		if e != nil {
			return nil, e
		}
		at := 16 + int(row)*64
		off, size := catalogWord(b, at+12), catalogWord(b, at+16)
		if catalogWord(b, at) != row || int32(catalogWord(b, at+4)) != node.NodeChunk.ID || int32(catalogWord(b, at+8)) != node.ArchivedMeshID || !bytes.Equal(b[at+56:at+64], make([]byte, 8)) {
			return bad("part index/Node/Mesh/reserved")
		}
		var digest [32]byte
		copy(digest[:], b[at+24:at+56])
		if size == 0 {
			if row != 0 || off != 0 || digest != ([32]byte{}) || catalogWord(b, at+20) != uint32(ArchivedPhysicalConditionalAbsence) {
				return bad("scoped root canonical nil payload")
			}
			// Inspector has proven scoped root absence, not whole-model absence.
			payload, e := parseCompiledMeshPayloadOwned(nil, p, node.ArchivedMeshID)
			if e != nil || payload != nil {
				return bad("scoped root Mesh references")
			}
			continue
		}
		if row == 0 || size > MaxCGFBytes || uint64(off)+uint64(size) > uint64(len(b)) {
			return bad("child payload span")
		}
		raw := b[off : off+size : off+size]
		if sha256.Sum256(raw) != digest {
			return bad("payload digest")
		}
		if previous, ok := hashes[digest]; ok {
			old := 16 + int(previous)*64
			if off != catalogWord(b, old+12) || size != catalogWord(b, old+16) {
				return bad("equal payload must share canonical storage")
			}
		} else {
			if off != cursor {
				return bad("canonical unique payload order")
			}
			cursor += size
			hashes[digest] = row
		}
		payload, e := parseCompiledMeshPayloadOwned(raw, p, node.ArchivedMeshID)
		if e != nil {
			return nil, e
		}
		if payload == nil {
			return bad("child lost geometry")
		}
		kind, _ := archivedCatalogV3Kinds(payload)
		if catalogWord(b, at+20) != uint32(kind) {
			return bad("part kind differs from payload")
		}
		out.parts[row] = payload
		// Check bodies against one another as well as ledger/header prefixes. An
		// overlap beyond a retained prefix cannot describe two contradictory sources.
		sourceBodies = appendCompiledMeshSourceIntervals(sourceBodies, payload)
	}
	if cursor != uint32(len(b)) {
		return bad("trailing bytes")
	}
	if e := validateCompiledModelPayloadSourceIntervals(p, sourceBodies); e != nil {
		return nil, e
	}
	return out, nil
}

func appendCompiledMeshSourceIntervals(dst []compiledModelPayloadSourceInterval, p *compiledModelPayload) []compiledModelPayloadSourceInterval {
	if p == nil {
		return dst
	}
	for slot, s := range p.slots {
		if !s.info.Present {
			continue
		}
		duplicate := false
		for j := 0; j < slot; j++ {
			if p.slots[j].info.Present && p.slots[j].info.SourceChunk.TableRow == s.info.SourceChunk.TableRow {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		if s.physical != nil {
			dst = append(dst, compiledModelPayloadSourceInterval{s.info.Stream.Offset, s.physical.data})
			continue
		}
		if x := s.external; x != nil {
			for i, span := range [3]PhysicalSpan{x.layout.NativeBlob, x.layout.ExternalVertices, x.layout.ExternalIndices} {
				offset := s.info.Stream.Offset
				if i > 0 {
					offset = x.provenance.Chunks[1+i].Offset + 40
				}
				dst = append(dst, compiledModelPayloadSourceInterval{offset, x.data[span.Offset : span.Offset+span.Size : span.Offset+span.Size]})
			}
		}
	}
	return dst
}
func (c *compiledCompoundModelPayload) kinds() (ArchivedPhysicalDataKind, ArchivedPhysicalSourceStage) {
	if c == nil {
		return 0, 0
	}
	embedded, external, simple := false, false, false
	for _, p := range c.parts {
		if p == nil {
			continue
		}
		kind, stage := archivedCatalogV3Kinds(p)
		embedded = embedded || kind == ArchivedPhysicalEmbedded || kind == ArchivedPhysicalMixed
		external = external || kind == ArchivedPhysicalExternal || kind == ArchivedPhysicalMixed
		simple = simple || stage == ArchivedPhysicalRawPrimitiveRuntimeUnknown
	}
	if embedded && external {
		return ArchivedPhysicalMixed, ArchivedPhysicalPostRenderUnknown
	}
	if external {
		return ArchivedPhysicalExternal, ArchivedPhysicalPostRenderUnknown
	}
	if embedded {
		if simple {
			return ArchivedPhysicalEmbedded, ArchivedPhysicalRawPrimitiveRuntimeUnknown
		}
		return ArchivedPhysicalEmbedded, ArchivedPhysicalBlobStage
	}
	return 0, 0
}
func (c *compiledCompoundModelPayload) part(row int) (*compiledModelPayload, CGFCompiledCompoundNodeEvidence, error) {
	if c == nil || row < 0 || row >= len(c.parts) {
		return nil, CGFCompiledCompoundNodeEvidence{}, fmt.Errorf("%w: compound part row", ErrCompiledModelPayload)
	}
	node, e := c.metadata.Node(uint32(row))
	return c.parts[row], node, e
}
func (c *compiledCompoundModelPayload) indexBytes() int {
	if c == nil {
		return 0
	}
	n := int(unsafe.Sizeof(compiledCompoundModelPayload{})) + int(unsafe.Sizeof(CGFCompiledCompoundMetadata{})) + len(c.parts)*int(unsafe.Sizeof((*compiledModelPayload)(nil))) + int(c.metadata.NodeCount())*4
	for _, p := range c.parts {
		if p == nil {
			continue
		}
		n += int(unsafe.Sizeof(compiledModelPayload{}))
		for slot, s := range p.slots {
			duplicate := false
			for j := 0; j < slot; j++ {
				if s.info.Present && p.slots[j].info.Present && s.info.SourceChunk.TableRow == p.slots[j].info.SourceChunk.TableRow {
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
	return n
}
