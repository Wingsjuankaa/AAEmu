package geometry

// areaQueryFrameIEEE is passed by value. The raw API does not add even a zero
// offset: ADDSS(+0) can change an archived negative zero. The offset API always
// performs the two additions, including when the offset itself is zero.
type areaQueryFrameIEEE struct {
	offset      Vec2
	applyOffset bool
}

// ContainsArchivedModifierOffsetIEEE applies the confirmed loader's float32 XY
// additions to each vertex before bounds and crossings, without retaining a
// translated point list. point must already be in that explicit offset frame.
// Z and archived Height/MinZ/MaxZ are unchanged. Subtracting offset only from
// point is not equivalent at float32 rounding boundaries.
//
// This shares ArchivedModifierQueryIEEEProfile and its numeric error policy.
// It does not derive an offset from Zone/World identities, resolve runtime IDs,
// select between modifiers, or prove native MXCSR or gameplay parity.
func (b *AreaBlock) ContainsArchivedModifierOffsetIEEE(row int, point Vec3, offset Vec2) (bool, error) {
	return b.containsArchivedModifierFrameIEEE(row, point, areaQueryFrameIEEE{offset: offset, applyOffset: true})
}

func (b *AreaBlock) areaQueryPointFrameIEEE(index areaRecordIndex, row int, frame areaQueryFrameIEEE) (Vec3, error) {
	p := vector(b.data, int(index.points)+12*row)
	if frame.applyOffset {
		// Match the original loader's separate ADDSS operations, not inverse
		// translation of the query or reassociation with the ray expression.
		p.X = float32(p.X + frame.offset.X)
		p.Y = float32(p.Y + frame.offset.Y)
		if !finite(p.X) || !finite(p.Y) {
			return Vec3{}, ErrAreaQueryArithmetic
		}
	}
	return p, nil
}
