package geometry

// AA10 Physics SHA256 b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20,
// base35000000, 351c4204 -> 351968f0 / 351960b0. REA-038 oriented profile.
// Inputs are the PRE-materialization triangle in A's frame, not the later
// recentered triangle passed to contact/unprojection. No context writes.

// OverlapOrientedBoxTriangleBVIEEELab projects the pure boolean with unknown
// native selector. Both demonstrated branches must agree. Finite RNE and
// executed finite intermediates are additional lab policy, not native misses.
func OverlapOrientedBoxTriangleBVIEEELab(box [64]byte, vertices [3]Vec3, normal Vec3) (bool, error) {
	a, ea := overlapBoxTriangleBVBranch(box, vertices, normal, true)
	b, eb := overlapBoxTriangleBVBranch(box, vertices, normal, false)
	if ea != nil {
		return false, ea
	}
	if eb != nil {
		return false, eb
	}
	if a != b {
		return false, ErrBoxBVSelectorUnknownLab
	}
	return a, nil
}

func overlapBoxTriangleBVBranch(box [64]byte, vertices [3]Vec3, normal Vec3, simd bool) (bool, error) {
	u, c, h, ok := sweptBVRead(box)
	if !ok || !finiteVector(normal) {
		return false, ErrSweptBoxBVLab
	}
	var o rayTriangleIEEEOps
	var p [3][3]float32
	for i, v := range vertices {
		if !finiteVector(v) {
			return false, ErrSweptBoxBVLab
		}
		d := [3]float32{o.sub(v.X, c[0]), o.sub(v.Y, c[1]), o.sub(v.Z, c[2])}
		for j := 0; j < 3; j++ {
			p[i][j] = sweptBVDot(&o, [3]float32{u[j*3], u[j*3+1], u[j*3+2]}, d, true)
		}
	}
	var n [3]float32
	for i := range n {
		n[i] = sweptBVDot(&o, [3]float32{u[i*3], u[i*3+1], u[i*3+2]}, [3]float32{normal.X, normal.Y, normal.Z}, simd || i == 0)
	}
	reject := func(magnitude, limit float32) (bool, error) {
		if o.bad {
			return false, ErrSweptBoxBVLab
		}
		return rayTriangleIEEEAbs(magnitude) > limit, nil
	}
	for axis := 0; axis < 3; axis++ {
		x, y, z := p[0][axis], p[1][axis], p[2][axis]
		a, b, d := rayTriangleIEEEAbs(o.sub(y, z)), rayTriangleIEEEAbs(o.sub(x, y)), rayTriangleIEEEAbs(o.sub(z, x))
		s := o.add(o.add(a, b), d)
		numerator := o.mul(o.add(o.add(o.mul(o.add(z, y), a), o.mul(o.add(y, x), b)), o.mul(o.add(z, x), d)), .5)
		if no, err := reject(numerator, o.mul(o.add(o.mul(.25, s), h[axis]), s)); no || err != nil {
			return false, err
		}
	}
	dot := func(a, b [3]float32) float32 {
		if !simd {
			return sweptBVDot(&o, a, b, true)
		}
		return o.add(o.add(o.mul(a[0], b[0]), o.mul(a[1], b[1])), o.add(o.mul(a[2], b[2]), 0)) // DPPS7f
	}
	if no, err := reject(dot(n, p[0]), dot([3]float32{rayTriangleIEEEAbs(n[0]), rayTriangleIEEEAbs(n[1]), rayTriangleIEEEAbs(n[2])}, h)); no || err != nil {
		return false, err
	}
	cross := func(a, b [3]float32) [3]float32 {
		return [3]float32{o.sub(o.mul(a[1], b[2]), o.mul(a[2], b[1])), o.sub(o.mul(a[2], b[0]), o.mul(a[0], b[2])), o.sub(o.mul(a[0], b[1]), o.mul(a[1], b[0]))}
	}
	for i := 0; i < 3; i++ {
		j, k := (i+1)%3, (i+2)%3
		e := [3]float32{o.sub(p[j][0], p[i][0]), o.sub(p[j][1], p[i][1]), o.sub(p[j][2], p[i][2])}
		a, b := cross(e, p[i]), cross(e, p[k])
		for axis := 0; axis < 3; axis++ {
			l, m := (axis+1)%3, (axis+2)%3
			x, y := rayTriangleIEEEAbs(o.mul(h[m], e[l])), rayTriangleIEEEAbs(o.mul(h[l], e[m]))
			var limit float32
			if simd {
				limit = o.add(o.add(rayTriangleIEEEAbs(o.mul(o.sub(a[axis], b[axis]), .5)), x), y)
			} else {
				limit = o.add(o.add(y, x), o.mul(rayTriangleIEEEAbs(o.sub(a[axis], b[axis])), .5))
			}
			if no, err := reject(o.mul(o.add(b[axis], a[axis]), .5), limit); no || err != nil {
				return false, err
			}
		}
	}
	return true, nil
}
