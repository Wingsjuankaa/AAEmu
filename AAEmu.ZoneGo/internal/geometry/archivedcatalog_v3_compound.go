package geometry

const ArchivedPhysicalCompiledCompoundIdentityBasis ArchivedPhysicalSourceProfile = 3

// Explicit compiler opt-in. Existing V3 compilation stays on its original
// single-Node profiles; readers reject unsupported source-profile tags.
func CompileArchivedPhysicalCatalogV3CompoundLab(base *ProfiledPhysicalCatalog, sources []PhysicalCatalogSource) (*ArchivedPhysicalCatalogV3, error) {
	return compileArchivedPhysicalCatalogV3(base, sources, true)
}
func compileArchivedV3Source(c *CGF, key string, permitCompound bool) (archivedCatalogV3ModelData, error) {
	var out archivedCatalogV3ModelData
	nodes := 0
	if c != nil {
		for row := 0; row < c.ChunkCount(); row++ {
			ch, _ := c.Chunk(row)
			if ch.TypeRaw == 0xcccc000b {
				nodes++
			}
		}
	}
	if permitCompound && nodes > 1 {
		if e := validateNoGeometryPrimaryKey(key); e != nil {
			return out, e
		}
		proof, e := compileCompiledModelMetadataLedger(c)
		if e != nil {
			return out, e
		}
		compound, e := compileCompiledCompoundModelPayload(c, proof)
		if e != nil {
			return out, e
		}
		out.proof, out.compound = proof, compound
		out.kind, out.stage = compound.kinds()
		return out, nil
	}
	proof, e := compileCompiledModelMetadataProof(c)
	if e != nil {
		return out, e
	}
	payload, e := compileCompiledModelPayload(c, proof)
	if e != nil {
		return out, e
	}
	if payload == nil {
		if _, e = validateCompiledSimpleNoGeometrySource(proof, proof.sourceSHA, key); e != nil {
			return out, e
		}
	}
	out.proof, out.payload = proof, payload
	out.kind, out.stage = archivedCatalogV3Kinds(payload)
	return out, nil
}
func parseArchivedV3Metadata(b []byte, profile ArchivedPhysicalSourceProfile) (*compiledModelMetadataProof, error) {
	switch profile {
	case ArchivedPhysicalCompiledSingle:
		return parseCompiledModelMetadataProofOwned(b)
	case ArchivedPhysicalCompiledCompoundIdentityBasis:
		return parseCompiledModelMetadataLedgerOwned(b)
	default:
		return nil, catalogBad("V3 unsupported source profile")
	}
}
func parseArchivedV3Payload(b []byte, p *compiledModelMetadataProof, profile ArchivedPhysicalSourceProfile, key string) (archivedCatalogV3ModelData, error) {
	out := archivedCatalogV3ModelData{proof: p}
	if profile == ArchivedPhysicalCompiledCompoundIdentityBasis {
		if e := validateNoGeometryPrimaryKey(key); e != nil {
			return out, e
		}
		compound, e := parseCompiledCompoundModelPayloadOwned(b, p)
		if e != nil {
			return out, e
		}
		out.compound = compound
		out.kind, out.stage = compound.kinds()
		return out, nil
	}
	if profile != ArchivedPhysicalCompiledSingle {
		return out, catalogBad("V3 unsupported source profile")
	}
	payload, e := parseCompiledModelPayloadOwned(b, p)
	if e != nil {
		return out, e
	}
	if payload == nil {
		if _, e = validateCompiledSimpleNoGeometrySource(p, p.sourceSHA, key); e != nil {
			return out, e
		}
	}
	out.payload = payload
	out.kind, out.stage = archivedCatalogV3Kinds(payload)
	return out, nil
}
func (x archivedCatalogV3ModelData) rawPayload() []byte {
	if x.compound != nil {
		return x.compound.data
	}
	return archivedCatalogV3PayloadBytes(x.payload)
}
func (x archivedCatalogV3ModelData) sourceProfile() ArchivedPhysicalSourceProfile {
	if x.compound != nil {
		return ArchivedPhysicalCompiledCompoundIdentityBasis
	}
	return ArchivedPhysicalCompiledSingle
}
func (m ArchivedPhysicalCatalogV3Model) PartCount() int {
	if !m.valid() {
		return 0
	}
	if x := m.extra(); x != nil && x.compound != nil {
		return len(x.compound.parts)
	}
	return 1
}

// A part view preserves source Node/Mesh identity independently of slots.
// ProfilePartRow is a stable archive-profile index, never a native part ID.
type ArchivedPhysicalCatalogV3Part struct {
	model ArchivedPhysicalCatalogV3Model
	row   uint32
}

func (m ArchivedPhysicalCatalogV3Model) Part(row int) (ArchivedPhysicalCatalogV3Part, error) {
	if row < 0 || row >= m.PartCount() {
		return ArchivedPhysicalCatalogV3Part{}, catalogBad("V3 part row")
	}
	return ArchivedPhysicalCatalogV3Part{m, uint32(row)}, nil
}
func (p ArchivedPhysicalCatalogV3Part) valid() bool {
	return p.model.valid() && uint64(p.row) < uint64(p.model.PartCount())
}
func (p ArchivedPhysicalCatalogV3Part) compound() *compiledCompoundModelPayload {
	if !p.valid() {
		return nil
	}
	if x := p.model.extra(); x != nil {
		return x.compound
	}
	return nil
}
func (p ArchivedPhysicalCatalogV3Part) DataKind() ArchivedPhysicalDataKind {
	if !p.valid() {
		return 0
	}
	if c := p.compound(); c != nil {
		kind, _ := archivedCatalogV3Kinds(c.parts[p.row])
		return kind
	}
	return p.model.DataKind()
}
func (p ArchivedPhysicalCatalogV3Part) CompoundNodeEvidence() (CGFCompiledCompoundNodeEvidence, bool, error) {
	if !p.valid() {
		return CGFCompiledCompoundNodeEvidence{}, false, ErrPhysicalCatalog
	}
	if c := p.compound(); c != nil {
		node, e := c.metadata.Node(p.row)
		return node, e == nil, e
	}
	return CGFCompiledCompoundNodeEvidence{}, false, nil
}
func (p ArchivedPhysicalCatalogV3Part) Node() CGFNodeBinding {
	if !p.valid() {
		return CGFNodeBinding{}
	}
	if c := p.compound(); c != nil {
		node, e := c.metadata.Node(p.row)
		if e != nil {
			return CGFNodeBinding{}
		}
		return compiledCompoundBinding(node)
	}
	return p.model.Node()
}
func (p ArchivedPhysicalCatalogV3Part) Slot(slot int) (CGFPhysicsSlot, error) {
	if !p.valid() || slot < 0 || slot >= 4 {
		return CGFPhysicsSlot{}, ErrPhysicalCatalog
	}
	if c := p.compound(); c != nil {
		if payload := c.parts[p.row]; payload != nil {
			return payload.Slot(slot)
		}
		node, e := c.metadata.Node(p.row)
		if e != nil {
			return CGFPhysicsSlot{}, e
		}
		return compiledModelSourceSlotID(c.proof, node.ArchivedSlotIDs[slot], slot)
	}
	return p.model.Slot(slot)
}
func (p ArchivedPhysicalCatalogV3Part) Physical(slot int) (*PhysicalBlob, bool, error) {
	if !p.valid() || slot < 0 || slot >= 4 {
		return nil, false, ErrPhysicalCatalog
	}
	if c := p.compound(); c != nil {
		return c.parts[p.row].Physical(slot)
	}
	return p.model.Physical(slot)
}
func (p ArchivedPhysicalCatalogV3Part) External(slot int) (*ExternalPhysicalMesh, bool, error) {
	if !p.valid() || slot < 0 || slot >= 4 {
		return nil, false, ErrPhysicalCatalog
	}
	if c := p.compound(); c != nil {
		return c.parts[p.row].External(slot)
	}
	return p.model.External(slot)
}
func (p ArchivedPhysicalCatalogV3Part) NativeEligibility() PhysicalNativeEligibility {
	return PhysicalNativeEligibilityUnknown
}

// A physical frame exists only for a part with geometry. The entity scale is
// incorporated in its runtime part position/scale once, before composition.
func (c ArchivedBrushCandidateV3Lab) PartFrame(row int) (PhysicalFrameIEEEComposition, error) {
	if c.State != ArchivedBrushCandidateGeometry || !c.PoseAvailable {
		return PhysicalFrameIEEEComposition{}, ErrArchivedPhysicalInstancesLab
	}
	part, e := c.Model.Part(row)
	if e != nil {
		return PhysicalFrameIEEEComposition{}, e
	}
	if part.DataKind() == ArchivedPhysicalConditionalAbsence {
		return PhysicalFrameIEEEComposition{}, catalogBad("scoped absence has no physical frame")
	}
	node, compound, e := part.CompoundNodeEvidence()
	if e != nil {
		return PhysicalFrameIEEEComposition{}, e
	}
	if !compound {
		if !c.FrameAvailable {
			return PhysicalFrameIEEEComposition{}, ErrArchivedPhysicalInstancesLab
		}
		return c.Composition, nil
	}
	pose, e := CompiledCompoundPartPoseIEEELab(node, c.Pose.Scale)
	if e != nil {
		return PhysicalFrameIEEEComposition{}, e
	}
	return ComposePhysicalFrameIEEELab(PhysicalPoseIEEE{c.Pose.EntityPose.Position, c.Pose.EntityPose.Quaternion}, pose)
}
