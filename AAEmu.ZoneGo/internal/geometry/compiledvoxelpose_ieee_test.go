package geometry

import (
	"errors"
	"math"
	"testing"
)

func voxelPoseFixture(t testing.TB, m [12]uint32) (*CompiledObjectCell, *CompiledPlacements) {
	t.Helper()
	b := voxelCloudVoxel(0, 0)
	for i, v := range m {
		voxelCloudPut(b, 4+CompiledVoxelMatrixBodyOffset+4*i, v)
	}
	return voxelCloudIndex(t, b, 0)
}

func TestCompiledVoxelPoseTranslationAndOwnership(t *testing.T) {
	raw := [12]uint32{0x3f800000, 0, 0, 0x3f800000, 0, 0x3f800000, 0, 0xc0000000, 0, 0, 0x3f800000, 0x80000000}
	cell, p := voxelPoseFixture(t, raw)
	before := voxelCloudSHA(cell.data)
	out, e := CompiledVoxelPoseIEEELab(p, 0, 16, 19)
	if e != nil || out.RawMatrixBits != raw || out.SourceCellSHA256 != cell.inputSHA || out.Record.Kind != 6 || out.PlacementRow != 0 || out.CellX != 16 || out.CellY != 19 {
		t.Fatal(out, e)
	}
	for i, v := range raw {
		want := v
		switch i {
		case 3:
			want = math.Float32bits(16385)
		case 7:
			want = math.Float32bits(19454)
		case 11:
			want = 0
		}
		if out.MatrixBits[i] != want {
			t.Fatal("matrix", i, out.MatrixBits[i], want)
		}
	}
	if out.Pose.Pose.Position != (Vec3{16385, 19454, 0}) || out.Pose.Scale != 1 || out.Pose.Pose.Quaternion != ([4]float32{0, 0, 0, 1}) || !out.Pose.PositionWritten || !out.Pose.RotationScaleWritten {
		t.Fatal(out.Pose)
	}
	out.RawMatrixBits[0] = 0
	out.MatrixBits[3] = 0
	out.Pose.Pose.Position.X = 0
	again, e := CompiledVoxelPoseIEEELab(p, 0, 16, 19)
	if e != nil || again.RawMatrixBits != raw || again.MatrixBits[3] != math.Float32bits(16385) || voxelCloudSHA(cell.data) != before {
		t.Fatal("alias or repeated translation", e)
	}
	if n := testing.AllocsPerRun(100, func() {
		if _, e := CompiledVoxelPoseIEEELab(p, 0, 16, 19); e != nil {
			panic(e)
		}
	}); n != 0 {
		t.Fatal("allocations", n)
	}
}

func TestCompiledVoxelPoseRoundingWrappingAndRejects(t *testing.T) {
	raw := [12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}
	for _, tt := range []struct {
		x, y   int32
		tx, ty uint32
	}{
		{-1, -2, 0xc4800000, 0xc5000000},
		{0x200000, 0x400000, 0xcf000000, 0},
		{0x7fffffff, -0x7fffffff - 1, 0xc4800000, 0},
	} {
		_, p := voxelPoseFixture(t, raw)
		o, e := CompiledVoxelPoseIEEELab(p, 0, tt.x, tt.y)
		if e != nil || o.MatrixBits[3] != tt.tx || o.MatrixBits[7] != tt.ty {
			t.Fatal(tt, o, e)
		}
	}
	// Halfway additions on each side of an even significand: ADDSS RNE.
	for _, tt := range []struct{ bits, want uint32 }{{0x3d800000, 0x49800000}, {0x3e400000, 0x49800002}} {
		m := raw
		m[3] = tt.bits
		_, p := voxelPoseFixture(t, m)
		o, e := CompiledVoxelPoseIEEELab(p, 0, 1024, 0)
		if e != nil || o.MatrixBits[3] != tt.want {
			t.Fatal("RNE", tt, o, e)
		}
	}
	for _, bits := range []uint32{0x7fc12345, 0x7f800000, 0xff800000} {
		m := raw
		m[9] = bits
		_, p := voxelPoseFixture(t, m)
		o, e := CompiledVoxelPoseIEEELab(p, 0, 0, 0)
		if !errors.Is(e, ErrPhysicalMatrixPoseIEEENonFiniteInput) || o != (CompiledVoxelPoseIEEEResult{}) {
			t.Fatal("nonfinite", e)
		}
	}
	m := raw
	m[0] = 0
	_, p := voxelPoseFixture(t, m)
	if o, e := CompiledVoxelPoseIEEELab(p, 0, 0, 0); !errors.Is(e, ErrPhysicalMatrixPoseIEEEZeroScale) || o != (CompiledVoxelPoseIEEEResult{}) {
		t.Fatal("zero scale", e)
	}
	for _, q := range []*CompiledPlacements{nil, {}, p} {
		row := 0
		if q == p {
			row = -1
		}
		if o, e := CompiledVoxelPoseIEEELab(q, row, 0, 0); !errors.Is(e, ErrCompiledPlacements) || o != (CompiledVoxelPoseIEEEResult{}) {
			t.Fatal("invalid index", e)
		}
	}
	_, cloud := voxelCloudIndex(t, voxelCloudCloud(-1), 0)
	if _, e := CompiledVoxelPoseIEEELab(cloud, 0, 0, 0); !errors.Is(e, ErrCompiledPlacements) {
		t.Fatal("wrong type", e)
	}
}
