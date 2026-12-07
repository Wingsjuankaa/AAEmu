package geometry

// validateCompiledSimpleNoGeometrySource proves only absence of geometry
// produced under the conditional compiled, successful fresh simple-load profile.
// Its caller must retain PhysicalNativeEligibilityUnknown and an explicit
// conditional absence tag; success is never a native World miss/NoCollision.
// Node raw matrix/properties pass the shared metadata inspector unchanged.
// Neither identity projection nor a synthetic/reconstructed CGF is used.
func validateCompiledSimpleNoGeometrySource(c noGeometrySource, sourceSHA [32]byte, key string) (noGeometryValidation, error) {
	if e := validateNoGeometryPrimaryKey(key); e != nil {
		return noGeometryValidation{}, e
	}
	inspected, e := inspectCGFCompiledSimpleNodeMetadata(c, sourceSHA)
	if e != nil {
		return noGeometryValidation{}, e
	}
	if inspected.NativeEligibility != PhysicalNativeEligibilityUnknown || inspected.TransformPolicy != NodeTransformIgnoredOnlyInCompiledSimpleProfile {
		return noGeometryValidation{}, cgfBindingUnsupported("conditional compiled simple Node policy required")
	}
	node := CGFNodeBinding{
		NodeChunk:          inspected.NodeChunk,
		MeshChunk:          inspected.MeshChunk,
		MaterialChunk:      inspected.MaterialChunk,
		NameRaw:            inspected.NameRaw,
		ArchivedMeshID:     inspected.ArchivedMeshID,
		ArchivedParentID:   inspected.ArchivedParentID,
		ArchivedMaterialID: inspected.ArchivedMaterialID,
		LocalMatrix34Bits:  inspected.MatrixRaw34Bits,
	}
	// Only this inspector-gated one-ordinary-root/Mesh profile admits raw bit0
	// in addition to bit2. Consumer30030d90 selects its simple branch from the
	// single-mesh count independently of that bit. V2 stays on the fixed mask4.
	// These are raw export bits, not native NoCollision flags.
	validated, e := validateNoGeometryPostNodeSource(c, node, 5)
	if e != nil {
		return noGeometryValidation{}, e
	}
	if validated.evidence.ExportFlagsRaw&1 != 0 {
		// 301d4560 may override Node material with CommonMaterial when bit0 is
		// set. A sole material makes that replacement identical in either loader
		// branch; several materials would require a separate selection proof.
		materials := 0
		for i := 0; i < c.ChunkCount(); i++ {
			ch, e := c.Chunk(i)
			if e != nil {
				return noGeometryValidation{}, e
			}
			if ch.TypeRaw == 0xcccc0014 {
				materials++
			}
		}
		if materials != 1 {
			return noGeometryValidation{}, cgfBindingUnsupported("compiled simple bit0 requires the same sole material")
		}
	}
	return validated, nil
}
