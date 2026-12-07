package geometry

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
)

const compiledModelPayloadHeader = 16
const compiledModelPayloadRow = 64
const compiledModelPayloadStart = compiledModelPayloadHeader + 4*compiledModelPayloadRow
const (
	compiledModelSlotAbsent uint32 = iota
	compiledModelSlotEmbedded
	compiledModelSlotExternal
	// Archived native kind4/5 bytes only; runtime finalization remains unknown.
	compiledModelSlotSimpleNative
)

var compiledModelPayloadMagic = [8]byte{'A', 'A', '1', '0', 'D', 'T', 'A', 0}
var ErrCompiledModelPayload = errors.New("invalid compiled model geometry payload")

type compiledModelPayloadSlot struct {
	info     CGFPhysicsSlot
	kind     uint32
	physical *PhysicalBlob
	external *ExternalPhysicalMesh
}

// One private geometry buffer and metadata-proof ownership; never a CGF owner.
// Repeated source slots share one object/body. External provenance names the
// first canonical slot; Slot(i), not that object, provides per-reference context.
type compiledModelPayload struct {
	data  []byte
	proof *compiledModelMetadataProof
	slots [4]compiledModelPayloadSlot
}

func compiledModelPayloadBad(s string) error { return fmt.Errorf("%w: %s", ErrCompiledModelPayload, s) }

// This value accessor is also available when all slots are absent and the
// canonical serialized payload/object is nil. Presence is a checked archived
// reference, not native admission or evidence that runtime registration ran.
func compiledModelSourceSlot(p *compiledModelMetadataProof, slot int) (CGFPhysicsSlot, error) {
	if p == nil || slot < 0 || slot >= 4 {
		return CGFPhysicsSlot{}, ErrCompiledModelPayload
	}
	ev, e := p.Evidence()
	if e != nil {
		return CGFPhysicsSlot{}, e
	}
	return compiledModelSourceSlotEvidence(p, ev, slot)
}
func compiledModelSourceSlotEvidence(p *compiledModelMetadataProof, ev CGFCompiledSimpleNodeEvidence, slot int) (CGFPhysicsSlot, error) {
	if p == nil || slot < 0 || slot >= 4 {
		return CGFPhysicsSlot{}, ErrCompiledModelPayload
	}
	return compiledModelSourceSlotID(p, ev.ArchivedSlotIDs[slot], slot)
}
func compiledModelSourceSlotID(p *compiledModelMetadataProof, id int32, slot int) (CGFPhysicsSlot, error) {
	out := CGFPhysicsSlot{Slot: uint32(slot), RegistrationType: 0x1000 + uint32(slot), ArchivedChunkID: id}
	if out.ArchivedChunkID <= 0 {
		return out, nil
	}
	ch, e := noGeometryFind(p, out.ArchivedChunkID)
	if e != nil || ch.TypeRaw != 0xcccc0018 || ch.VersionRaw != 0x800 || ch.Size < 40 {
		return out, compiledModelPayloadBad("positive slot source descriptor")
	}
	h, e := p.Header40(ch.TableRow, 0xcccc0018)
	if e != nil {
		return out, e
	}
	n := catalogWord(h[:], 16)
	if n == 0 || uint64(n)+40 != uint64(ch.Size) {
		return out, compiledModelPayloadBad("physical source exact dataSize required")
	}
	out.Present = true
	out.SourceChunk = ch
	out.Stream = PhysicalSpan{ch.Offset + 40, n}
	out.Header40Raw = h
	return out, nil
}

func compileCompiledModelPayload(c *CGF, p *compiledModelMetadataProof) (*compiledModelPayload, error) {
	if c == nil || p == nil {
		return nil, compiledModelPayloadBad("verified CGF/proof source identity")
	}
	ev, e := p.Evidence()
	if e != nil {
		return nil, e
	}
	original, e := InspectCGFCompiledSimpleNode(c)
	if e != nil || ev != original {
		return nil, compiledModelPayloadBad("Node evidence differs from original")
	}
	return compileCompiledMeshPayload(c, p, ev.ArchivedMeshID)
}

// A selected Mesh has an explicit source descriptor and four raw references.
// It is not a fabricated simple Node, nor a substitute for a binding profile.
type compiledMeshPayloadContext struct {
	MeshChunk       CGFChunk
	MeshHeaderRaw   [276]byte
	ArchivedMeshID  int32
	ArchivedSlotIDs [4]int32
}

func compiledMeshPayloadMetadata(p *compiledModelMetadataProof, meshID int32) (compiledMeshPayloadContext, error) {
	var out compiledMeshPayloadContext
	if p == nil || meshID <= 0 {
		return out, compiledModelPayloadBad("positive selected Mesh required")
	}
	ch, e := noGeometryFind(p, meshID)
	if e != nil {
		return out, e
	}
	raw, e := noGeometryChunk(p, ch, 0xcccc0000, 0x800)
	if e != nil {
		return out, e
	}
	if len(raw) != 276 {
		return out, compiledModelPayloadBad("selected Mesh800 exact size")
	}
	out.MeshChunk = ch
	out.ArchivedMeshID = meshID
	copy(out.MeshHeaderRaw[:], raw)
	for slot := range out.ArchivedSlotIDs {
		out.ArchivedSlotIDs[slot] = int32(catalogWord(raw, 0x6c+4*slot))
	}
	return out, nil
}
func compiledMeshSourceSlot(p *compiledModelMetadataProof, ev compiledMeshPayloadContext, slot int) (CGFPhysicsSlot, error) {
	if p == nil || slot < 0 || slot >= 4 {
		return CGFPhysicsSlot{}, ErrCompiledModelPayload
	}
	return compiledModelSourceSlotID(p, ev.ArchivedSlotIDs[slot], slot)
}

// The caller separately proves the complete single/compound Node binding. The
// shared source-authentication and typed geometry kernel remain identical.
func compileCompiledMeshPayload(c *CGF, p *compiledModelMetadataProof, meshID int32) (*compiledModelPayload, error) {
	if c == nil || p == nil || len(c.data) < 20 || len(c.data) > MaxCGFBytes || sha256.Sum256(c.data) != c.inputSHA || c.inputSHA != p.sourceSHA || c.Header() != p.Header() || c.InputBytes() != p.InputBytes() || c.ChunkCount() != p.ChunkCount() {
		return nil, compiledModelPayloadBad("verified CGF/proof source identity")
	}
	ev, e := compiledMeshPayloadMetadata(p, meshID)
	if e != nil {
		return nil, e
	}
	if !bytes.Equal(c.noGeometryHeaderBytes(), p.noGeometryHeaderBytes()) || !bytes.Equal(c.noGeometryDirectoryBytes(), p.noGeometryDirectoryBytes()) {
		return nil, compiledModelPayloadBad("original header/directory differs")
	}
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		copych, e := p.Chunk(i)
		if e != nil || ch != copych {
			return nil, compiledModelPayloadBad("source chunk identity differs")
		}
		if compiledModelProofRetains(ch.TypeRaw) {
			got, e := p.stored(ch.TableRow)
			if e != nil || !bytes.Equal(got, c.data[ch.Offset:ch.Offset+uint32(len(got))]) {
				return nil, compiledModelPayloadBad("retained source metadata differs")
			}
		}
	}
	var infos [4]CGFPhysicsSlot
	var bodies [4][]byte
	var kinds [4]uint32
	var first [4]int
	any := false
	total := uint64(compiledModelPayloadStart)
	for i := range infos {
		infos[i], e = compiledMeshSourceSlot(p, ev, i)
		if e != nil {
			return nil, e
		}
		first[i] = i
		if !infos[i].Present {
			continue
		}
		any = true
		for j := 0; j < i; j++ {
			if infos[j].Present && infos[j].SourceChunk.TableRow == infos[i].SourceChunk.TableRow {
				first[i] = first[j]
				kinds[i] = kinds[j]
				bodies[i] = bodies[j]
				break
			}
		}
		if first[i] != i {
			continue
		}
		s := infos[i].Stream
		raw := c.data[s.Offset : s.Offset+s.Size : s.Offset+s.Size]
		_, embeddedErr := parsePhysicalBlobOwned(raw)
		if embeddedErr == nil {
			kinds[i] = compiledModelSlotEmbedded
			bodies[i] = raw
		} else {
			if !errors.Is(embeddedErr, ErrPhysicalBlobProfile) {
				return nil, fmt.Errorf("%w: slot%d: %w", ErrCompiledModelPayload, i, embeddedErr)
			}
			if len(raw) >= 72 && (PhysicalKind(catalogWord(raw, 68)) == PhysicalSphere || PhysicalKind(catalogWord(raw, 68)) == PhysicalCylinder) {
				if _, err := parsePhysicalSimpleBlobOwned(raw); err != nil {
					return nil, fmt.Errorf("%w: simple slot%d: %w", ErrCompiledModelPayload, i, err)
				}
				kinds[i] = compiledModelSlotSimpleNative
				bodies[i] = raw
			} else {
				nv, ni := catalogWord(ev.MeshHeaderRaw[:], 24), catalogWord(ev.MeshHeaderRaw[:], 28)
				estimate := uint64(32) + uint64(len(raw)) + uint64(nv)*12 + uint64(ni/3)*7
				if total+estimate > MaxCGFBytes {
					return nil, compiledModelPayloadBad("external aggregate byte budget")
				}
				ext, externalErr := ImportCGFExternalPhysicalMesh(c, ev.ArchivedMeshID, uint32(i))
				if externalErr != nil {
					return nil, fmt.Errorf("%w: slot%d embedded(%v) external(%w)", ErrCompiledModelPayload, i, embeddedErr, externalErr)
				}
				kinds[i] = compiledModelSlotExternal
				bodies[i] = ext.data
			}
		}
		total += uint64(len(bodies[i]))
		if total > MaxCGFBytes {
			return nil, compiledModelPayloadBad("aggregate byte budget")
		}
	}
	if !any {
		return nil, nil
	}
	data := make([]byte, int(total))
	copy(data, compiledModelPayloadMagic[:])
	catalogPut(data, 8, 1)
	catalogPut(data, 12, 4)
	cursor := uint32(compiledModelPayloadStart)
	for i := range infos {
		if !infos[i].Present {
			continue
		}
		at := 16 + 64*i
		catalogPut(data, at, kinds[i])
		catalogPut(data, at+4, infos[i].SourceChunk.TableRow)
		if first[i] != i {
			previous := 16 + 64*first[i]
			copy(data[at+8:at+48], data[previous+8:previous+48])
			continue
		}
		catalogPut(data, at+8, cursor)
		catalogPut(data, at+12, uint32(len(bodies[i])))
		h := sha256.Sum256(bodies[i])
		copy(data[at+16:at+48], h[:])
		copy(data[cursor:], bodies[i])
		cursor += uint32(len(bodies[i]))
	}
	return parseCompiledMeshPayloadOwned(data, p, meshID)
}

// The caller supplies an owned or capacity-clipped immutable V3 subspan. No
// CGF/visual buffers or second geometry allocation are needed while loading.
func parseCompiledModelPayloadOwned(data []byte, p *compiledModelMetadataProof) (*compiledModelPayload, error) {
	if p == nil {
		return nil, compiledModelPayloadBad("metadata proof required")
	}
	ev, e := p.Evidence()
	if e != nil {
		return nil, e
	}
	return parseCompiledMeshPayloadOwned(data, p, ev.ArchivedMeshID)
}

func parseCompiledMeshPayloadOwned(data []byte, p *compiledModelMetadataProof, meshID int32) (*compiledModelPayload, error) {
	ev, e := compiledMeshPayloadMetadata(p, meshID)
	if e != nil {
		return nil, e
	}
	var infos [4]CGFPhysicsSlot
	any := false
	for i := range infos {
		infos[i], e = compiledMeshSourceSlot(p, ev, i)
		if e != nil {
			return nil, e
		}
		any = any || infos[i].Present
	}
	if !any {
		if len(data) != 0 {
			return nil, compiledModelPayloadBad("all absent has canonical nil payload")
		}
		return nil, nil
	}
	if len(data) < compiledModelPayloadStart || len(data) > MaxCGFBytes || !bytes.Equal(data[:8], compiledModelPayloadMagic[:]) || catalogWord(data, 8) != 1 || catalogWord(data, 12) != 4 {
		return nil, compiledModelPayloadBad("header/version/slots/byte budget")
	}
	out := &compiledModelPayload{data: data, proof: p}
	cursor := uint32(compiledModelPayloadStart)
	var sourceBodies [12]compiledModelPayloadSourceInterval
	bodyN := 0
	for i, info := range infos {
		at := 16 + 64*i
		kind, table, off, n := catalogWord(data, at), catalogWord(data, at+4), catalogWord(data, at+8), catalogWord(data, at+12)
		if !bytes.Equal(data[at+48:at+64], make([]byte, 16)) {
			return nil, compiledModelPayloadBad("reserved row bytes")
		}
		out.slots[i].info = info
		out.slots[i].kind = kind
		if !info.Present {
			if !bytes.Equal(data[at:at+64], make([]byte, 64)) {
				return nil, compiledModelPayloadBad("absent row must be zero")
			}
			continue
		}
		if (kind != compiledModelSlotEmbedded && kind != compiledModelSlotExternal && kind != compiledModelSlotSimpleNative) || table != info.SourceChunk.TableRow || n == 0 || uint64(off)+uint64(n) > uint64(len(data)) {
			return nil, compiledModelPayloadBad("present row type/source/span")
		}
		previous := -1
		for j := 0; j < i; j++ {
			if infos[j].Present && infos[j].SourceChunk.TableRow == table {
				previous = j
				break
			}
		}
		if previous >= 0 {
			old := 16 + 64*previous
			if kind != catalogWord(data, old) || !bytes.Equal(data[at+8:at+48], data[old+8:old+48]) {
				return nil, compiledModelPayloadBad("same source row must reuse canonical kind/span/digest")
			}
			out.slots[i].physical = out.slots[previous].physical
			out.slots[i].external = out.slots[previous].external
			continue
		}
		if off != cursor {
			return nil, compiledModelPayloadBad("canonical unique body order")
		}
		cursor += n
		body := data[off : off+n : off+n]
		h := sha256.Sum256(body)
		if !bytes.Equal(h[:], data[at+16:at+48]) {
			return nil, compiledModelPayloadBad("body digest")
		}
		if kind == compiledModelSlotEmbedded || kind == compiledModelSlotSimpleNative {
			if n != info.Stream.Size {
				return nil, compiledModelPayloadBad("embedded/native source size")
			}
			parse := parsePhysicalBlobOwned
			if kind == compiledModelSlotSimpleNative {
				parse = parsePhysicalSimpleBlobOwned
			}
			blob, err := parse(body)
			if err != nil {
				return nil, fmt.Errorf("%w: embedded slot%d: %w", ErrCompiledModelPayload, i, err)
			}
			out.slots[i].physical = blob
			sourceBodies[bodyN] = compiledModelPayloadSourceInterval{info.Stream.Offset, body}
			bodyN++
		} else {
			ext, spans, err := compiledModelPayloadExternal(p, ev, info, body)
			if err != nil {
				return nil, err
			}
			out.slots[i].external = ext
			for _, span := range spans {
				sourceBodies[bodyN] = span
				bodyN++
			}
		}
	}
	if cursor != uint32(len(data)) {
		return nil, compiledModelPayloadBad("trailing bytes")
	}
	if e := validateCompiledModelPayloadSourceIntervals(p, sourceBodies[:bodyN]); e != nil {
		return nil, e
	}
	return out, nil
}

type compiledModelPayloadSourceInterval struct {
	offset uint32
	raw    []byte
}

func compiledModelPayloadExternal(p *compiledModelMetadataProof, ev compiledMeshPayloadContext, slot CGFPhysicsSlot, b []byte) (*ExternalPhysicalMesh, [3]compiledModelPayloadSourceInterval, error) {
	var spans [3]compiledModelPayloadSourceInterval
	fail := func(s string) (*ExternalPhysicalMesh, [3]compiledModelPayloadSourceInterval, error) {
		return nil, spans, compiledModelPayloadBad(s)
	}
	if len(b) < 32 || !bytes.Equal(b[:8], []byte("AA10EXT\x00")) || catalogWord(b, 8) != 1 || catalogWord(b, 28) != slot.Slot {
		return fail("external canonical slot/header")
	}
	nv, nt, extNT, blobN := catalogWord(b, 12), catalogWord(b, 16), catalogWord(b, 20), catalogWord(b, 24)
	if nv == 0 || nv > MaxPhysicalVertices || nt == 0 || nt > MaxPhysicalTriangles || extNT == 0 || extNT > MaxPhysicalTriangles || blobN != slot.Stream.Size {
		return fail("external counts/native size")
	}
	vertAt := uint64(32) + uint64(blobN)
	idxAt := vertAt + uint64(nv)*12
	matAt := idxAt + uint64(extNT)*6
	if matAt+uint64(extNT) != uint64(len(b)) {
		return fail("external exact geometry spans")
	}
	mesh, e := p.noGeometryBytes(ev.MeshChunk)
	if e != nil {
		return nil, spans, e
	}
	if len(mesh) != 276 || catalogWord(mesh, 16) != 0 || catalogWord(mesh, 24) != nv || uint64(catalogWord(mesh, 28)) != uint64(extNT)*3 {
		return fail("external Mesh counts/flags")
	}
	var prov ExternalPhysicalMeshProvenance
	prov.SourceCGFSHA256 = p.sourceSHA
	prov.SourceCGFBytes = p.sourceBytes
	prov.SourceHeader = p.header
	prov.Slot = slot
	prov.Chunks[0] = ev.MeshChunk
	prov.Chunks[1] = slot.SourceChunk
	prov.ChunkSHA256[0] = sha256.Sum256(mesh)
	native := b[32:vertAt:vertAt]
	vertices := b[vertAt:idxAt:idxAt]
	indices := b[idxAt:matAt:matAt]
	materials := b[matAt:len(b):len(b)]
	wholeHash := func(header [40]byte, payload []byte) [32]byte {
		h := sha256.New()
		_, _ = h.Write(header[:])
		_, _ = h.Write(payload)
		var out [32]byte
		copy(out[:], h.Sum(nil))
		return out
	}
	prov.ChunkSHA256[1] = wholeHash(slot.Header40Raw, native)
	for j, item := range []struct {
		selector, count, elem uint32
		raw                   []byte
	}{{0, nv, 12, vertices}, {5, extNT * 3, 2, indices}} {
		id := int32(catalogWord(mesh, 0x2c+4*int(item.selector)))
		if id <= 0 {
			return fail("positive external DataStream reference")
		}
		ch, err := noGeometryFind(p, id)
		if err != nil || ch.TypeRaw != 0xcccc0016 || ch.VersionRaw != 0x800 || uint64(ch.Size) != 40+uint64(len(item.raw)) {
			return fail("external DataStream source descriptor/size")
		}
		header, err := p.Header40(ch.TableRow, 0xcccc0016)
		if err != nil {
			return nil, spans, err
		}
		if catalogWord(header[:], 20) != item.selector || catalogWord(header[:], 24) != item.count || catalogWord(header[:], 28) != item.elem {
			return fail("external DataStream selector/count/stride")
		}
		prov.Chunks[2+j] = ch
		prov.ChunkSHA256[2+j] = wholeHash(header, item.raw)
		spans[1+j] = compiledModelPayloadSourceInterval{ch.Offset + 40, item.raw}
	}
	subID := int32(catalogWord(mesh, 0x24))
	ch, e := noGeometryFind(p, subID)
	if e != nil {
		return nil, spans, e
	}
	sub, e := noGeometryChunk(p, ch, 0xcccc0017, 0x800)
	if e != nil {
		return nil, spans, e
	}
	if len(sub) < 32 || catalogWord(sub, 16) != 0 {
		return fail("external Subsets header/flags")
	}
	ns := catalogWord(sub, 20)
	if ns == 0 || ns > 10000 || uint64(len(sub)) != 32+uint64(ns)*36 {
		return fail("external Subsets count/exact size")
	}
	expected := make([]byte, int(extNT))
	for i := range expected {
		expected[i] = 128
	}
	for i := uint32(0); i < ns; i++ {
		s := sub[32+36*i:]
		first, nidx, fv, nvert, mat := catalogWord(s, 0), catalogWord(s, 4), catalogWord(s, 8), catalogWord(s, 12), catalogWord(s, 16)
		if first%3 != 0 || nidx%3 != 0 || uint64(first)+uint64(nidx) > uint64(extNT)*3 || uint64(fv)+uint64(nvert) > uint64(nv) || mat > 127 {
			return fail("external Subsets bounded aligned ranges/MatID")
		}
		for t := first / 3; t < (first+nidx)/3; t++ {
			if expected[t] != 128 {
				return fail("external material overlap")
			}
			expected[t] = byte(mat)
		}
	}
	for _, v := range expected {
		if v == 128 {
			return fail("external material gap")
		}
	}
	if !bytes.Equal(expected, materials) {
		return fail("external material bytes differ from metadata subsets")
	}
	prov.Chunks[4] = ch
	prov.ChunkSHA256[4] = sha256.Sum256(sub)
	ext, e := parseExternalPhysicalMeshCompactOwned(b, prov)
	if e != nil {
		return nil, spans, fmt.Errorf("%w: %w", ErrCompiledModelPayload, e)
	}
	spans[0] = compiledModelPayloadSourceInterval{slot.Stream.Offset, native}
	return ext, spans, nil
}
func validateCompiledModelPayloadSourceIntervals(p *compiledModelMetadataProof, geometry []compiledModelPayloadSourceInterval) error {
	known := make([]compiledModelPayloadSourceInterval, 0, int(p.payloads)+2+len(geometry))
	known = append(known, compiledModelPayloadSourceInterval{0, p.noGeometryHeaderBytes()}, compiledModelPayloadSourceInterval{p.header.TableOffset, p.noGeometryDirectoryBytes()})
	for row := uint32(0); row < p.payloads; row++ {
		at := 80 + int(p.dirBytes+row*44)
		table := catalogWord(p.data, at)
		ch, e := p.sourceChunk(table)
		if e != nil {
			return e
		}
		raw, e := p.stored(table)
		if e != nil {
			return e
		}
		known = append(known, compiledModelPayloadSourceInterval{ch.Offset, raw})
	}
	for _, span := range geometry {
		if uint64(span.offset)+uint64(len(span.raw)) > uint64(p.sourceBytes) {
			return compiledModelPayloadBad("geometry source interval range")
		}
		known = append(known, span)
	}
	slices.SortFunc(known, func(a, b compiledModelPayloadSourceInterval) int {
		if a.offset < b.offset {
			return -1
		}
		if a.offset > b.offset {
			return 1
		}
		return 0
	})
	anchor := known[0]
	end := uint64(anchor.offset) + uint64(len(anchor.raw))
	for _, cur := range known[1:] {
		curEnd := uint64(cur.offset) + uint64(len(cur.raw))
		if uint64(cur.offset) < end {
			n := min(end, curEnd) - uint64(cur.offset)
			start := uint64(cur.offset) - uint64(anchor.offset)
			if !bytes.Equal(cur.raw[:n], anchor.raw[start:start+n]) {
				return compiledModelPayloadBad("contradictory known source metadata/geometry intervals")
			}
		}
		if curEnd > end {
			anchor = cur
			end = curEnd
		}
	}
	return nil
}

func (p *compiledModelPayload) valid() bool {
	return p != nil && p.proof != nil && len(p.data) >= compiledModelPayloadStart
}
func (p *compiledModelPayload) OwnBufferBytes() int {
	if p == nil {
		return 0
	}
	return len(p.data)
}
func (p *compiledModelPayload) Slot(slot int) (CGFPhysicsSlot, error) {
	if !p.valid() || slot < 0 || slot >= 4 {
		return CGFPhysicsSlot{}, ErrCompiledModelPayload
	}
	return p.slots[slot].info, nil
}
func (p *compiledModelPayload) Kind(slot int) (uint32, error) {
	if slot < 0 || slot >= 4 {
		return 0, ErrCompiledModelPayload
	}
	if p == nil {
		return compiledModelSlotAbsent, nil
	}
	if !p.valid() {
		return 0, ErrCompiledModelPayload
	}
	return p.slots[slot].kind, nil
}
func (p *compiledModelPayload) Physical(slot int) (*PhysicalBlob, bool, error) {
	if slot < 0 || slot >= 4 {
		return nil, false, ErrCompiledModelPayload
	}
	if p == nil {
		return nil, false, nil
	}
	if !p.valid() {
		return nil, false, ErrCompiledModelPayload
	}
	b := p.slots[slot].physical
	return b, b != nil, nil
}
func (p *compiledModelPayload) External(slot int) (*ExternalPhysicalMesh, bool, error) {
	if slot < 0 || slot >= 4 {
		return nil, false, ErrCompiledModelPayload
	}
	if p == nil {
		return nil, false, nil
	}
	if !p.valid() {
		return nil, false, ErrCompiledModelPayload
	}
	b := p.slots[slot].external
	return b, b != nil, nil
}
func (p *compiledModelPayload) NativeEligibility() PhysicalNativeEligibility {
	return PhysicalNativeEligibilityUnknown
}
func (p *compiledModelPayload) ReadAt(dst []byte, off int64) (int, error) {
	if !p.valid() || off < 0 {
		return 0, ErrCompiledModelPayload
	}
	if uint64(off) > uint64(len(p.data)) {
		return 0, io.EOF
	}
	n := copy(dst, p.data[int(off):])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
func (p *compiledModelPayload) WriteTo(w io.Writer) (int64, error) {
	if !p.valid() {
		return 0, ErrCompiledModelPayload
	}
	var buf [4096]byte
	var total int64
	for at := 0; at < len(p.data); {
		n := copy(buf[:], p.data[at:])
		written, e := w.Write(buf[:n])
		if written < 0 || written > n {
			return total, io.ErrShortWrite
		}
		total += int64(written)
		if e != nil {
			return total, e
		}
		if written != n {
			return total, io.ErrShortWrite
		}
		at += n
	}
	return total, nil
}
