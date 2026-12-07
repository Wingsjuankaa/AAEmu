package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

// LoadExternalPhysicalMeshCompact reads geometry without a CGF. Provenance is
// explicit metadata supplied by the caller/pack compiler; omitted CGF bytes
// cannot be authenticated from this compact payload alone. V3 additionally
// binds this value to its checked source-metadata proof.
func LoadExternalPhysicalMeshCompact(path, expectedSHA string, provenance ExternalPhysicalMeshProvenance) (*ExternalPhysicalMesh, error) {
	b, err := asset.Read(path, expectedSHA, MaxCGFBytes)
	if err != nil {
		return nil, err
	}
	return parseExternalPhysicalMeshCompactOwned(b, provenance)
}

// The caller transfers an immutable owned span. Embedded V3 payloads can use
// this parser on a capacity-clipped subspan without duplicating their buffer.
func parseExternalPhysicalMeshCompactOwned(b []byte, prov ExternalPhysicalMeshProvenance) (*ExternalPhysicalMesh, error) {
	if len(b) < 32 || len(b) > MaxCGFBytes || !bytes.Equal(b[:8], []byte("AA10EXT\x00")) || catalogWord(b, 8) != 1 {
		return nil, externalMeshBad("compact header/version")
	}
	nv, nt, extNT, blobN, slot := catalogWord(b, 12), catalogWord(b, 16), catalogWord(b, 20), catalogWord(b, 24), catalogWord(b, 28)
	if nv == 0 || nv > MaxPhysicalVertices || nt == 0 || nt > MaxPhysicalTriangles || extNT == 0 || extNT > MaxPhysicalTriangles || blobN > MaxPhysicalBlobBytes || slot > 3 {
		return nil, externalMeshBad("compact counts/profile budget")
	}
	verticesAt := uint64(32) + uint64(blobN)
	indicesAt := verticesAt + uint64(nv)*12
	materialsAt := indicesAt + uint64(extNT)*6
	if materialsAt+uint64(extNT) != uint64(len(b)) {
		return nil, externalMeshBad("compact exact spans/EOF")
	}
	blob := b[32:verticesAt:verticesAt]
	vertices := b[verticesAt:indicesAt:indicesAt]
	indices := b[indicesAt:materialsAt:materialsAt]
	materials := b[materialsAt:len(b):len(b)]
	for at := 0; at < len(vertices); at += 4 {
		if !triangleNormalIEEEFinite(math.Float32frombits(binary.LittleEndian.Uint32(vertices[at:]))) {
			return nil, externalMeshBad("nonfinite compact vertex")
		}
	}
	for at := 0; at < len(indices); at += 2 {
		if uint32(binary.LittleEndian.Uint16(indices[at:])) >= nv {
			return nil, externalMeshBad("compact external index range")
		}
	}
	for _, v := range materials {
		if v > 127 {
			return nil, externalMeshBad("compact MatID0..127 profile")
		}
	}
	geometry, view, gotNT, err := inspectExternalPhysicalMeshGeometry(blob, indices, nv, extNT)
	if err != nil {
		return nil, err
	}
	if gotNT != nt {
		return nil, externalMeshBad("compact/native triangle count mismatch")
	}
	if prov.SourceCGFSHA256 == ([32]byte{}) || prov.SourceCGFBytes < 20 || prov.SourceCGFBytes > MaxCGFBytes || prov.SourceHeader.Magic != ([8]byte{'C', 'r', 'y', 'T', 'e', 'k', 0, 0}) || prov.SourceHeader.FileType != 0xffff0000 || (prov.SourceHeader.Version != 0x744 && prov.SourceHeader.Version != 0x745) {
		return nil, externalMeshBad("compact declared source identity/header")
	}
	kinds := [5]uint32{0xcccc0000, 0xcccc0018, 0xcccc0016, 0xcccc0016, 0xcccc0017}
	minRows := uint64(0)
	for i, ch := range prov.Chunks {
		if ch.ID <= 0 || ch.TableRow >= MaxCGFChunks || !catalogValidChunk(ch, prov.SourceCGFBytes, kinds[i], 0x800, 16) || prov.ChunkSHA256[i] == ([32]byte{}) {
			return nil, externalMeshBad("compact source chunk descriptor/digest")
		}
		if uint64(ch.TableRow)+1 > minRows {
			minRows = uint64(ch.TableRow) + 1
		}
		for _, previous := range prov.Chunks[:i] {
			if previous.ID == ch.ID || previous.TableRow == ch.TableRow {
				return nil, externalMeshBad("compact source chunk identities must be distinct")
			}
		}
	}
	width := uint64(16)
	if prov.SourceHeader.Version == 0x745 {
		width = 20
	}
	if prov.SourceHeader.TableOffset < 20 || uint64(prov.SourceHeader.TableOffset)+4+width*minRows > uint64(prov.SourceCGFBytes) {
		return nil, externalMeshBad("compact declared source directory extent")
	}
	sizes := [4]uint64{276, 40 + uint64(blobN), 40 + uint64(nv)*12, 40 + uint64(extNT)*6}
	for i, n := range sizes {
		if uint64(prov.Chunks[i].Size) != n {
			return nil, externalMeshBad("compact source size/count mismatch")
		}
	}
	subsets := prov.Chunks[4].Size
	if subsets < 68 || (subsets-32)%36 != 0 || (subsets-32)/36 > 10000 {
		return nil, externalMeshBad("compact subset source envelope")
	}
	s := prov.Slot
	physical := prov.Chunks[1]
	if s.Slot != slot || s.RegistrationType != 0x1000+slot || !s.Present || s.ArchivedChunkID != physical.ID || s.SourceChunk != physical || s.Stream != (PhysicalSpan{physical.Offset + 40, blobN}) {
		return nil, externalMeshBad("compact source slot identity/span")
	}
	h := s.Header40Raw
	if catalogWord(h[:], 0) != physical.TypeRaw || catalogWord(h[:], 4) != physical.VersionRaw || catalogWord(h[:], 8) != physical.Offset || int32(catalogWord(h[:], 12)) != physical.ID || catalogWord(h[:], 16) != blobN {
		return nil, externalMeshBad("compact physical source header")
	}
	digest := sha256.New()
	_, _ = digest.Write(h[:])
	_, _ = digest.Write(blob)
	var physicalSHA [32]byte
	copy(physicalSHA[:], digest.Sum(nil))
	if physicalSHA != prov.ChunkSHA256[1] {
		return nil, externalMeshBad("compact physical source digest mismatch")
	}
	m := &ExternalPhysicalMesh{data: b, provenance: prov, counts: ExternalPhysicalMeshCounts{view.Count, nt, extNT}, view: view}
	m.layout.NativeBlob = PhysicalSpan{32, blobN}
	m.layout.ExternalVertices = PhysicalSpan{uint32(verticesAt), nv * 12}
	m.layout.ExternalIndices = PhysicalSpan{uint32(indicesAt), extNT * 6}
	m.layout.ExternalMaterials = PhysicalSpan{uint32(materialsAt), extNT}
	rebase := func(span PhysicalSpan) PhysicalSpan { span.Offset += 32; return span }
	m.layout.VertexMap = rebase(geometry.VertexMap)
	m.layout.TriangleMap = rebase(geometry.TriangleMap)
	m.layout.TreeNodes = rebase(geometry.TreeNodes)
	m.layout.TreeTrailer = rebase(geometry.TreeTrailer)
	return m, nil
}

// Shared framing/remapping validation for import and owned compact loading.
// Spans returned here are relative to the original native blob.
func inspectExternalPhysicalMeshGeometry(blob, indices []byte, nv, extNT uint32) (ExternalPhysicalMeshLayout, ExternalPhysicalVertexView, uint32, error) {
	if len(blob) < 90 || len(blob) > MaxPhysicalBlobBytes || binary.LittleEndian.Uint32(blob) != 1 || binary.LittleEndian.Uint32(blob[68:]) != uint32(PhysicalTriMesh) || binary.LittleEndian.Uint32(blob[72:]) != nv || binary.LittleEndian.Uint32(blob[84:]) != 0x20 {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("external CTriMesh envelope, vertex count or flags20 profile")
	}
	nt := binary.LittleEndian.Uint32(blob[76:])
	if nt == 0 || nt > MaxPhysicalTriangles {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("physical triangle budget")
	}
	r := physicalCursor{data: blob, at: 88}
	if r.octet() != 1 {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("observed vertex map byte1 required")
	}
	vmap := r.span(uint64(nv) * 2)
	if r.octet() != 1 {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("observed external selector byte1 required")
	}
	tmap := r.span(uint64(nt) * 2)
	r.span(16)
	if int32(r.word()) != 0 {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("mode0 required")
	}
	r.span(32)
	if r.word() != 0 {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("COBB tree kind0 required")
	}
	nn := r.word()
	if r.err != nil {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, r.err)
	}
	if nn == 0 || nn > MaxPhysicalTreeNodes {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("tree node budget")
	}
	nodes := r.span(uint64(nn) * 72)
	trailer := r.span(16)
	if r.err != nil {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, r.err)
	}
	if r.at != uint64(len(blob)) {
		return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("physical exact EOF")
	}
	for i := uint32(0); i < nv; i++ {
		if uint32(binary.LittleEndian.Uint16(blob[vmap.Offset+2*i:])) >= nv {
			return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("vertex map range")
		}
	}
	base := nv
	for i := uint32(0); i < nt; i++ {
		t := uint32(binary.LittleEndian.Uint16(blob[tmap.Offset+2*i:]))
		if t >= extNT {
			return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("external triangle map range")
		}
		for k := uint32(0); k < 3; k++ {
			a := uint32(binary.LittleEndian.Uint16(indices[(3*t+k)*2:]))
			mapped := uint32(binary.LittleEndian.Uint16(blob[vmap.Offset+2*a:]))
			if mapped < base {
				base = mapped
			}
			again := uint32(binary.LittleEndian.Uint16(blob[vmap.Offset+2*mapped:]))
			if again < base {
				base = again
			}
		}
	}
	view := ExternalPhysicalVertexView{ArchivedCount: nv, CandidateBase: base, Count: nv}
	if uint64(nv) < 4*uint64(base) {
		view.Compacted = true
		view.Base = base
		view.Count = nv - base
	}
	for i := uint32(0); i < nn; i++ {
		o := nodes.Offset + 72*i
		first := int32(binary.LittleEndian.Uint32(blob[o+64:]))
		n := int32(binary.LittleEndian.Uint32(blob[o+68:]))
		if n > 0 && (first < 0 || uint64(uint32(first))+uint64(uint32(n)) > uint64(nt)) {
			return ExternalPhysicalMeshLayout{}, ExternalPhysicalVertexView{}, 0, externalMeshBad("positive COBB triangle range")
		}
	}

	return ExternalPhysicalMeshLayout{VertexMap: vmap, TriangleMap: tmap, TreeNodes: nodes, TreeTrailer: trailer}, view, nt, nil
}
