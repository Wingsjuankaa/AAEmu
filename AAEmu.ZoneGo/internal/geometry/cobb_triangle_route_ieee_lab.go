package geometry

import (
	"encoding/binary"
	"errors"
	"math"
)

var ErrCOBBTriangleRouteLab = errors.New("selected COBB triangle route lab profile")

// Portable profile budget, not a depth limit attributed to Physics.
const maxCOBBTriangleRouteLab = 64

type COBBTriangleRouteIEEELab struct {
	Nodes                [maxCOBBTriangleRouteLab]uint32 //root0 first, selected leaf last
	Length               uint8
	LeafFirst, LeafCount int32
}

// The selected local-child branch copies the same stored basis/center/half
// as GetNodeBV, but sets the nonzero oriented tag to childIndex+1 (35194d70).
// 35195ea0 tests that word against ZERO, not against literal1.
func cobbRouteBoxIEEELab(blob *PhysicalBlob, row int) ([64]byte, error) {
	var box [64]byte
	node, err := blob.TreeNode(row)
	if err != nil {
		return box, err
	}
	copy(box[:36], node[:36])
	binary.LittleEndian.PutUint32(box[36:], uint32(row)+1)
	copy(box[40:], node[36:60])
	return box, nil
}

// Validate ONE selected triangle's path in the original local COBB coordinate
// frame. The caller must qualify that native dispatch branch and provide the
// corresponding relative ray. This is neither a full tree traversal/order nor
// an actual triangle hit or a World miss. It retains no copied tree/vertices.
// A unique leaf range is this admitted source profile, not a format invariant.
func COBBTriangleRayRouteIEEELab(blob *PhysicalBlob, triangle int, localRay PhysicalRayIEEE) (COBBTriangleRouteIEEELab, bool, error) {
	var route COBBTriangleRouteIEEELab
	if blob == nil || blob.kind != PhysicalTriMesh || blob.mesh.ModeRaw != 0 || blob.mesh.TreeKindRaw != 0 || triangle < 0 || uint64(triangle) >= uint64(blob.mesh.TriangleCount) {
		return route, false, ErrCOBBTriangleRouteLab
	}
	leaf := -1
	for row := 0; row < int(blob.mesh.TreeNodeCount); row++ {
		first, count, err := blob.TreeNodeRange(row)
		if err != nil {
			return COBBTriangleRouteIEEELab{}, false, err
		}
		if count > 0 && int64(triangle) >= int64(first) && int64(triangle) < int64(first)+int64(count) {
			if leaf >= 0 {
				return COBBTriangleRouteIEEELab{}, false, ErrCOBBTriangleRouteLab
			}
			leaf = row
			route.LeafFirst, route.LeafCount = first, count
		}
	}
	if leaf < 0 {
		return COBBTriangleRouteIEEELab{}, false, ErrCOBBTriangleRouteLab
	}
	row := leaf
	for {
		if int(route.Length) >= len(route.Nodes) {
			return COBBTriangleRouteIEEELab{}, false, ErrCOBBTriangleRouteLab
		}
		for i := 0; i < int(route.Length); i++ {
			if route.Nodes[i] == uint32(row) {
				return COBBTriangleRouteIEEELab{}, false, ErrCOBBTriangleRouteLab
			}
		}
		route.Nodes[route.Length] = uint32(row)
		route.Length++
		if row == 0 {
			break
		}
		node, err := blob.TreeNode(row)
		if err != nil {
			return COBBTriangleRouteIEEELab{}, false, err
		}
		parent := int32(binary.LittleEndian.Uint32(node[60:]))
		if parent < 0 || uint64(parent) >= uint64(blob.mesh.TreeNodeCount) {
			return COBBTriangleRouteIEEELab{}, false, ErrCOBBTriangleRouteLab
		}
		first, count, err := blob.TreeNodeRange(int(parent))
		if err != nil {
			return COBBTriangleRouteIEEELab{}, false, err
		}
		// A stored backlink merely locates a predecessor. Every transition is
		// proved against the native child-pair rule: first and first+1 at+40.
		if count != 0 || first < 0 || uint64(first)+1 >= uint64(blob.mesh.TreeNodeCount) || (int64(row) != int64(first) && int64(row) != int64(first)+1) {
			return COBBTriangleRouteIEEELab{}, false, ErrCOBBTriangleRouteLab
		}
		row = int(parent)
	}
	for i, j := 0, int(route.Length)-1; i < j; i, j = i+1, j-1 {
		route.Nodes[i], route.Nodes[j] = route.Nodes[j], route.Nodes[i]
	}
	for i := 0; i < int(route.Length); i++ {
		box, err := cobbRouteBoxIEEELab(blob, int(route.Nodes[i]))
		if err != nil {
			return COBBTriangleRouteIEEELab{}, false, err
		}
		overlap, err := OverlapCOBBRayBVIEEELab(box, localRay)
		if err != nil {
			return COBBTriangleRouteIEEELab{}, false, err
		}
		if !overlap {
			return route, false, nil
		}
		if i+1 < int(route.Length) {
			// Static3514dfd0 descends this tree only when its native priority is
			// greater than the ray's zero priority.35192070 multiplies halfY*halfX,
			// then halfZ for an internal node. A zero-volume internal BV cannot
			// be treated as a traversed path merely because its SAT overlaps.
			read := func(at int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(box[at:])) }
			var ops physicalFrameArithmetic
			priority := ops.mul32(ops.mul32(read(56), read(52)), read(60))
			if ops.bad {
				return COBBTriangleRouteIEEELab{}, false, ErrPhysicalFrameIEEENonFiniteIntermediate
			}
			if priority <= 0 {
				return route, false, nil
			}
		}
	}
	return route, true, nil
}
