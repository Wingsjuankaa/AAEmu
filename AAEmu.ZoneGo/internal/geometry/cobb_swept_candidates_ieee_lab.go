package geometry

import (
	"errors"
	"math"
)

// Source: Physics SHA256 b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20,
// base35000000; REA-033/035 descent and REA-036 at-write A seed.
var ErrCOBBSweptCandidatesLab = errors.New("COBB swept candidate projection requires a complete positive-priority tree profile")

type COBBSweptLeafRangeIEEELab struct {
	Node         uint32
	First, Count int32
}

type COBBSweptCandidatesIEEELab struct {
	Leaves       []COBBSweptLeafRangeIEEELab
	VisitedNodes uint32
}

// PrepareOriginalAreaCapsuleBVIEEELab produces the explicit vertical500 query
// box/frame from REA-036: 3933f3e9 and 35093baa move the primitive center into
// frameA, 35141920/351ae290 seed the oriented CSingleBoxTree. SweepCenter is
// ALREADY candidateZ+500, as in PrepareOriginalAreaCapsuleTrianglePairIEEELab.
// No Native preservation/registration or current query outcome is inferred.
func PrepareOriginalAreaCapsuleBVIEEELab(sweepCenter Vec3, radius, halfHeight float32) ([64]byte, PhysicalFrameIEEE, error) {
	if !finiteVector(sweepCenter) || !finite(radius) || !finite(halfHeight) || radius <= 0 || halfHeight < 0 {
		return [64]byte{}, PhysicalFrameIEEE{}, ErrSweptBoxBVLab
	}
	var o rayTriangleIEEEOps
	h := o.add(radius, halfHeight)
	if o.bad {
		return [64]byte{}, PhysicalFrameIEEE{}, ErrSweptBoxBVLab
	}
	// The source axis is (+0,+0,+1); helper selector0, norm1. Retain -0.
	source := sweptBVPut([9]float32{0, 1, math.Float32frombits(0x80000000), -1, 0, 0, 0, 0, 1}, [3]float32{}, [3]float32{radius, radius, h}, 1)
	box, err := MaterializeSweptBoxBVIEEELab(source, Vec3{0, 0, -1}, 500)
	if err != nil {
		return [64]byte{}, PhysicalFrameIEEE{}, err
	}
	return box, PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1, Position: sweepCenter}, nil
}

// COBBSweptCandidatesIEEELab projects the BV predicates/positive-priority B
// descent BEFORE triangle/contact effects. It consumes the original tree,
// root/hybrid child materializers and both native predicate branches; it does
// not enumerate all triangles. DFS preserves first then first+1. A remains
// fixed: this is a candidate roster, not execution of Native leaf callbacks,
// early contact limits, scalar context writes, World reduction or a Clear.
// Any unsupported node/branch disagreement discards the entire partial result.
func EnumerateCOBBSweptCandidatesIEEELab(blob *PhysicalBlob, sweptA [64]byte, relative PhysicalFrameIEEE) (COBBSweptCandidatesIEEELab, error) {
	if _, _, _, ok := sweptBVRead(sweptA); !ok {
		return COBBSweptCandidatesIEEELab{}, ErrSweptBoxBVLab
	}
	root, err := MaterializeCOBBRootBVIEEELab(blob, relative)
	if err != nil {
		return COBBSweptCandidatesIEEELab{}, err
	}
	// The existing selected-route lab admits depth<=64. This is a portable
	// stack budget, not a depth restriction attributed to Physics. No tree copy.
	var stack [maxCOBBTriangleRouteLab]SweptMeshBVIEEELab
	stack[0] = root
	length := 1
	var out COBBSweptCandidatesIEEELab
	for length > 0 {
		length--
		node := stack[length]
		out.VisitedNodes++
		if out.VisitedNodes > blob.mesh.TreeNodeCount {
			return COBBSweptCandidatesIEEELab{}, ErrCOBBSweptCandidatesLab
		}
		overlap, err := OverlapOrientedBoxBVIEEELab(sweptA, node.Box64)
		if err != nil {
			return COBBSweptCandidatesIEEELab{}, err
		}
		if !overlap {
			continue
		}
		first, count, err := blob.TreeNodeRange(int(node.Node))
		if err != nil || first < 0 || count < 0 {
			return COBBSweptCandidatesIEEELab{}, ErrCOBBSweptCandidatesLab
		}
		if count > 0 {
			if uint64(first)+uint64(count) > uint64(blob.mesh.TriangleCount) {
				return COBBSweptCandidatesIEEELab{}, ErrCOBBSweptCandidatesLab
			}
			out.Leaves = append(out.Leaves, COBBSweptLeafRangeIEEELab{node.Node, first, count})
			continue
		}
		_, _, half, _ := sweptBVRead(node.Box64)
		var o rayTriangleIEEEOps
		priority := o.mul(o.mul(half[1], half[0]), half[2]) // 35192070 vs A priority0
		if o.bad || priority <= 0 || length+2 > len(stack) {
			return COBBSweptCandidatesIEEELab{}, ErrCOBBSweptCandidatesLab
		}
		children, err := MaterializeCOBBChildrenBVIEEELab(blob, node.Node, relative)
		if err != nil {
			return COBBSweptCandidatesIEEELab{}, err
		}
		// LIFO: push second then first, retaining Native output order.
		stack[length], stack[length+1] = children[1], children[0]
		length += 2
	}
	return out, nil
}
