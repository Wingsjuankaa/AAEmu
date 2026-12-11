package geometry

// PrimitiveSpatialClassBitMatchesLab is ONLY35084680's ordinary spatial-record
// class bit test: record.word8>>20 supplies this byte; its low3bits select a bit
// in the query mask. Other entity/bounds/cache/skip and part gates still apply.
// The special World+620 entry uses bit8 (0x100), not literal mask8.
func PrimitiveSpatialClassBitMatchesLab(entityMask uint32, rawSpatialClassByte byte) bool {
	return entityMask&(uint32(1)<<(rawSpatialClassByte&7)) != 0
}
