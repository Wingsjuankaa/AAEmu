package geometry

import (
	"encoding/binary"
	"math"
)

// SourceHeightAt reproduces the terrain-only branch of r575 300d4e00/300d4670
// on this archived cell. Coordinates use its explicit logical 8192m frame.
// This does not apply runtime seam edits, object queries, spawn offsets or a
// collider. Native zero returns are preserved; invalid source domains error.
func (t *NativeTerrainCellSamplesV1) SourceHeightAt(x, y float32) (float32, error) {
	if t == nil || !nativeTerrainFinite(x) || !nativeTerrainFinite(y) ||
		x < float32(t.cellX)*1024 || x >= float32(t.cellX+1)*1024 ||
		y < float32(t.cellY)*1024 || y >= float32(t.cellY+1)*1024 {
		return 0, ErrNativeTerrainRange
	}
	sx, sy := float32(x*.5), float32(y*.5)
	if sx < 1 || sy < 1 {
		return 0, nil // 300d4e7d..300d4e8a, not an invented ground plane.
	}
	gx, gy := int(math.Floor(float64(sx))), int(math.Floor(float64(sy)))
	qx, qy := gx-int(t.cellX)*512, gy-int(t.cellY)*512
	row := t.leaves[(qx>>5)*16+(qy>>5)]
	at := int(t.offsets[row])
	side := binary.LittleEndian.Uint16(t.data[at+37:])
	if side == 0 {
		return 0, nil // Missing source sample buffer: 300d4f27..300d4fd9.
	}
	h := t.sourceHeightQuad(at, gx, gy, side)
	for _, v := range h {
		if !nativeTerrainFinite(v) {
			return 0, nativeTerrainUnsupported("non-finite height quad")
		}
		if v == 0 {
			return 0, nil // Every corner is tested, even one with zero weight.
		}
	}
	fx, fy := float32(sx-float32(gx)), float32(sy-float32(gy))
	sum := float32(fx + fy)
	var height float32
	if sum < 1 {
		weight := float32(float32(1-fx) - fy)
		height = float32(float32(float32(weight*h[0])+float32(h[1]*fx)) + float32(h[2]*fy))
	} else {
		// Original SSE order: h11, h01, h10; no bilinear substitution or FMA.
		height = float32(float32(float32(float32(sum-1)*h[3])+float32(float32(1-fx)*h[2])) + float32(float32(1-fy)*h[1]))
	}
	if !nativeTerrainFinite(height) {
		return 0, nativeTerrainUnsupported("non-finite interpolated height")
	}
	if height < 0 {
		height = 0
	}
	return height, nil
}

// 300d4670 uses one base node for all four outputs, including grid/leaf edges.
// Coarse LOD reconstructs neighboring unit samples with distinct SSE sum orders;
// querying Sample four times would change both rounding and boundary behavior.
func (t *NativeTerrainCellSamplesV1) sourceHeightQuad(at, gx, gy int, side uint16) [4]float32 {
	shift, inv := nativeTerrainLOD(side)
	mask := int(side) - 2
	ix, iy := (gx>>shift)&mask, (gy>>shift)&mask
	base := at + 45
	read := func(x, y int) float32 {
		return float32(binary.LittleEndian.Uint16(t.data[base+2*(x*int(side)+y):]) & 0xffe0)
	}
	h := [4]float32{read(ix, iy), read(ix+1, iy), read(ix, iy+1), read(ix+1, iy+1)}
	scale, offset := nativeTerrainFloat(t.data, at+33), nativeTerrainFloat(t.data, at+29)
	if shift == 0 {
		for i, v := range h {
			h[i] = float32(float32(v*scale) + offset)
		}
		return h
	}
	fx := float32(float32(float32(gx)*inv) - float32(gx>>shift))
	fy := float32(float32(float32(gy)*inv) - float32(gy>>shift))
	blend := func(x, y float32, baseFirst bool) float32 {
		ox, oy := float32(1-x), float32(1-y)
		a := float32(float32(h[1]*x) * oy)
		b := float32(float32(h[0]*ox) * oy)
		v := float32(a + b)
		if baseFirst {
			v = float32(b + a)
		}
		v = float32(v + float32(float32(h[2]*ox)*y))
		v = float32(v + float32(float32(h[3]*x)*y))
		return float32(float32(v*scale) + offset)
	}
	return [4]float32{blend(fx, fy, false), blend(float32(fx+inv), fy, true),
		blend(fx, float32(fy+inv), false), blend(float32(inv+fx), float32(inv+fy), false)}
}
