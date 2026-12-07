package geometry

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const PhysicalVoxelArchivedMeshFlags uint32 = 0x100040

// LoadPhysicalVoxelMeshBlobLab is a separate observed archival profile. It
// requires exact flags100040, map0/external0/materials1/mode0/CAABB1/tag-1;
// the bit100000 is retained opaque. It never broadens LoadPhysicalBlob or
// attributes native runtime semantics to the preserved extra bit.
func LoadPhysicalVoxelMeshBlobLab(path, expectedSHA string) (*PhysicalBlob, error) {
	b, e := asset.Read(path, expectedSHA, MaxPhysicalBlobBytes)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrPhysicalBlob, e)
	}
	return parsePhysicalVoxelMeshOwned(b)
}

// Private ownership is transferred or shared immutably with a capacity-clipped
// compact geometry owner. A CGF compiler must copy the selected physical stream
// into its final archive rather than retain an entire decompressed visual CGF.
func parsePhysicalVoxelMeshOwned(b []byte) (*PhysicalBlob, error) {
	return parsePhysicalBlobProfileOwned(b[:len(b):len(b)], true)
}
