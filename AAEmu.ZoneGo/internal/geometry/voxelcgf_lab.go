package geometry

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// This is a portable laboratory limit, not a native CMemoryBlock limit.
const MaxVoxelCGFBlockBytes = 4 * 1024 * 1024

var ErrVoxelBlockCGF = errors.New("invalid or unsupported voxel block CGF laboratory profile")

// VoxelBlockCGFProvenance is detached from the source. Record offsets include
// the type word; Block spans address the body after that word. BlockFileOffset
// addresses the length-prefixed compressed block's data in the original cell.
// These are archived source identities, not native part IDs or World frames.
type VoxelBlockCGFProvenance struct {
	SourceCellSHA256 [sha256.Size]byte
	SourceCellBytes  uint32
	PlacementRow     uint32
	Record           CompiledPlacementRecord
	Block            CompiledVoxelBlockReference
	BlockFileOffset  uint32
	DeclaredCGFBytes uint32
	BlockSHA256      [sha256.Size]byte
	CGFSHA256        [sha256.Size]byte
}

// DecodeVoxelBlockCGFLab accepts exactly u32LE output length followed by one
// zlib stream, as evidenced by 419 archived blocks. Both expected SHA256 values
// are mandatory. It does not identify the native virtual codec or admit physics.
// The returned CGF owns only its new output buffer and compact index; neither
// it nor the value provenance retains the source cell/compressed allocation.
func DecodeVoxelBlockCGFLab(p *CompiledPlacements, row, block int, expectedBlockSHA, expectedCGFSHA string) (*CGF, VoxelBlockCGFProvenance, error) {
	var empty VoxelBlockCGFProvenance
	bad := func(reason string) (*CGF, VoxelBlockCGFProvenance, error) {
		return nil, empty, fmt.Errorf("%w: %s", ErrVoxelBlockCGF, reason)
	}
	if p == nil || row < 0 || block < 0 {
		return bad("placement or block index")
	}
	wantInput, err := hex.DecodeString(expectedBlockSHA)
	if err != nil || len(wantInput) != sha256.Size {
		return bad("expected block SHA256 required")
	}
	wantOutput, err := hex.DecodeString(expectedCGFSHA)
	if err != nil || len(wantOutput) != sha256.Size {
		return bad("expected CGF SHA256 required")
	}
	m, err := p.Record(row)
	if err != nil || m.Kind != CompiledPlacementVoxel {
		return bad("voxel placement required")
	}
	s, err := p.VoxelBlockSpan(row, block)
	if err != nil {
		return bad("voxel block span")
	}
	body, err := p.RawBody(row)
	if err != nil || body.cell == nil || uint64(s.Data.BodyOffset)+uint64(s.Data.Bytes) > uint64(body.size) {
		return bad("owned body range")
	}
	start := uint64(body.start) + uint64(s.Data.BodyOffset)
	end := start + uint64(s.Data.Bytes)
	if end > uint64(len(body.cell.data)) || s.Data.Bytes <= 4 || s.Data.Bytes > MaxVoxelCGFBlockBytes {
		return bad("compressed byte budget or envelope")
	}
	// Private immutable, capacity-clipped view: there is no compressed copy and
	// no mutable alias is returned. Verify it before codec/output allocations.
	compressed := body.cell.data[start:end:end]
	inputSHA := sha256.Sum256(compressed)
	if !bytes.Equal(inputSHA[:], wantInput) {
		return bad("block SHA256 mismatch")
	}
	declared := binary.LittleEndian.Uint32(compressed)
	if declared < 20 || declared > MaxCGFBytes {
		return bad("declared CGF byte budget")
	}
	// bytes.Reader also implements io.ByteReader. zlib therefore does not need
	// a buffering wrapper that could consume an unverified trailing stream.
	r := bytes.NewReader(compressed[4:len(compressed):len(compressed)])
	z, err := zlib.NewReader(r)
	if err != nil {
		return bad("zlib header")
	}
	output := make([]byte, int(declared))
	if _, err = io.ReadFull(z, output); err != nil {
		_ = z.Close()
		return bad("zlib output shorter than declared or checksum error")
	}
	var extra [1]byte
	n, finalErr := z.Read(extra[:])
	closeErr := z.Close()
	if n != 0 || finalErr != io.EOF {
		return bad("zlib exact output EOF or checksum")
	}
	if closeErr != nil || r.Len() != 0 {
		return bad("zlib close or trailing compressed data")
	}
	outputSHA := sha256.Sum256(output)
	if !bytes.Equal(outputSHA[:], wantOutput) {
		return bad("CGF SHA256 mismatch")
	}
	c, err := parseCGFOwned(output)
	if err != nil {
		return nil, empty, fmt.Errorf("%w: %w", ErrVoxelBlockCGF, err)
	}
	provenance := VoxelBlockCGFProvenance{
		SourceCellSHA256: body.cell.inputSHA, SourceCellBytes: uint32(len(body.cell.data)),
		PlacementRow: uint32(row), Record: m, Block: s, BlockFileOffset: uint32(start),
		DeclaredCGFBytes: declared, BlockSHA256: inputSHA, CGFSHA256: outputSHA,
	}
	return c, provenance, nil
}
