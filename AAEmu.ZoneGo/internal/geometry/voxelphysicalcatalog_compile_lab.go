package geometry

import (
	"bytes"
	"crypto/sha256"
)

// CompileVoxelPhysicalCatalogLab preserves caller model order, including
// repeated CGFs, but stores each distinct physical stream once. Equal SHA256
// is confirmed by bytes, never used to silently merge a collision. Temporary
// source models/maps are offline builder state, not retained by the catalog.
func CompileVoxelPhysicalCatalogLab(models []*VoxelPhysicalMeshLab) (*VoxelPhysicalCatalogLab, error) {
	if len(models) > MaxVoxelPhysicalCatalogModels {
		return nil, voxelCatalogBad("source count budget")
	}
	indices := make([]uint32, len(models))
	unique := make([]*PhysicalBlob, 0, len(models))
	lookup := make(map[[32]byte]uint32, len(models))
	total := uint64(32) + uint64(len(models))*488
	for i, m := range models {
		if m == nil || m.physical == nil {
			return nil, voxelCatalogBad("nil source model")
		}
		v, p := m.provenance, m.physical
		if e := validateVoxelCatalogProvenance(v); e != nil {
			return nil, e
		}
		if v.PhysicalStreamSHA256 != p.inputSHA || uint64(len(p.data)) != uint64(v.PhysicalStream.Size) || sha256.Sum256(p.data) != p.inputSHA {
			return nil, voxelCatalogBad("source physical identity")
		}
		ref, ok := lookup[p.inputSHA]
		if ok {
			if !bytes.Equal(unique[ref].data, p.data) {
				return nil, voxelCatalogBad("SHA256 collision")
			}
		} else {
			ref = uint32(len(unique))
			lookup[p.inputSHA] = ref
			unique = append(unique, p)
			total += 40 + uint64(len(p.data))
			if total > MaxVoxelPhysicalCatalogBytes {
				return nil, voxelCatalogBad("compiled byte budget")
			}
		}
		indices[i] = ref
	}
	b := make([]byte, int(total))
	copy(b[:8], voxelPhysicalCatalogMagic[:])
	catalogPut(b, 8, 1)
	catalogPut(b, 12, uint32(len(models)))
	catalogPut(b, 16, uint32(len(unique)))
	catalogPut(b, 20, 32)
	dir := 32 + len(models)*488
	cursor := dir + len(unique)*40
	catalogPut(b, 24, uint32(dir))
	catalogPut(b, 28, uint32(cursor))
	for i, m := range models {
		r := b[32+i*488 : 32+(i+1)*488]
		voxelCatalogPutProvenance(r, m.provenance)
		catalogPut(r, 480, indices[i])
	}
	for i, p := range unique {
		r := b[dir+i*40 : dir+(i+1)*40]
		copy(r[:32], p.inputSHA[:])
		catalogPut(r, 32, uint32(cursor))
		catalogPut(r, 36, uint32(len(p.data)))
		copy(b[cursor:], p.data)
		cursor += len(p.data)
	}
	return parseVoxelPhysicalCatalogOwned(b)
}
