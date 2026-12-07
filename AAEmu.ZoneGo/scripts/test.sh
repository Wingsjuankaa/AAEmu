#!/bin/sh
set -eu
fuzz_seconds=${1:-5}
case "$fuzz_seconds" in *[!0-9]*|'') exit 2 ;; esac
if [ -n "$(gofmt -l internal cmd)" ]; then
    printf '%s\n' 'Go source needs gofmt.' >&2
    exit 1
fi
go version
go test -count=1 -timeout=30s ./...
go vet ./...
go test '-run=^$' -fuzz=FuzzReadFrame -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' -fuzz=FuzzDecodeJoinResponse -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' -fuzz=FuzzCatalog -fuzztime="${fuzz_seconds}s" ./internal/catalog
go test '-run=^$' -fuzz=FuzzNetMission -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' -fuzz=FuzzNavigation -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' -fuzz=FuzzWorldBootstrap -fuzztime="${fuzz_seconds}s" ./internal/bootstrap
go test '-run=^$' -fuzz=FuzzPersistentChunkSequence -fuzztime="${fuzz_seconds}s" ./internal/bootstrap
go test '-run=^$' -fuzz=FuzzWorldDefinition -fuzztime="${fuzz_seconds}s" ./internal/worlddef
go test '-run=^$' -fuzz=FuzzHeightmap -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzNativeTerrain$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' -fuzz=FuzzAreaBlock -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' -fuzz=FuzzArchivedModifierIEEE -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' -fuzz=FuzzArchivedModifierOffsetIEEE -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCGF$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCGFBinding$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' -fuzz=FuzzPhysicalBlob -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledCell$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledPlacements$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzPhysicalCatalog$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzPhysicalSceneReferences$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzRayTriangleIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzTriangleNormalIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzMeshRayIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzBoxRayIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzPhysicalFrameIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzFramedMeshRayIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzBrushPoseIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCGFProfiled$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzProfiledPhysicalCatalog$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzArchivedInstancesLab$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzArchivedSceneRayLab$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzFramedBoxRayIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzExternalPhysicalMesh$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzExternalMeshRayIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCGFCompiledSimpleNode$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledModelMetadataProof$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzExternalPhysicalMeshCompact$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledSimpleNoGeometry$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledModelPayload$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzArchivedPhysicalCatalogV3$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzArchivedSceneRayV3Lab$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledCompoundMetadata$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledCompoundPayload$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledVegetationReferences$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzPhysicalSimpleBlob$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledSimplePayload$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledSimpleCatalog$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledWaterRoadReferences$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledVoxelCloudReferences$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzVoxelBlockCGFLab$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzPhysicalMatrixPoseIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzPhysicalVoxelMeshBlobLab$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzVoxelPhysicalMeshLab$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzCompiledVoxelMaterialNamesLab$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzVoxelPhysicalCatalogLab$' -fuzztime="${fuzz_seconds}s" ./internal/geometry

go test '-run=^$' '-fuzz=^FuzzMeshRayIndexIEEE$' -fuzztime="${fuzz_seconds}s" ./internal/geometry
go test '-run=^$' '-fuzz=^FuzzTransferComponentsRNELab$' -fuzztime="${fuzz_seconds}s" ./internal/aggro

go test '-run=^$' '-fuzz=^FuzzWorldDirectTableLab$' -fuzztime="${fuzz_seconds}s" ./internal/aggro

go test '-run=^$' '-fuzz=^FuzzWorldDirectWireLab$' -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' '-fuzz=^FuzzWorldThreatFactsWire$' -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' '-fuzz=^FuzzWorldThreatFactsTable$' -fuzztime="${fuzz_seconds}s" ./internal/aggro
go test '-run=^$' '-fuzz=^FuzzActorObservationBodies$' -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' '-fuzz=^FuzzUnitStatePlayer$' -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' '-fuzz=^FuzzGoActorProtocol$' -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' '-fuzz=^FuzzGoActorSession$' -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' '-fuzz=^FuzzRuntimeOwnerInterleaving$' -fuzztime="${fuzz_seconds}s" ./internal/runtimeowner
go test '-run=^$' '-fuzz=^FuzzZoneActionWire$' -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' '-fuzz=^FuzzRuntimeOwnerActionAck$' -fuzztime="${fuzz_seconds}s" ./internal/runtimeowner
go test '-run=^$' -fuzz=FuzzNPCSnapshot -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' -fuzz=FuzzUnitMoves -fuzztime="${fuzz_seconds}s" ./internal/wire
go test '-run=^$' -fuzz=FuzzScene -fuzztime="${fuzz_seconds}s" ./internal/placement
go test '-run=^$' -fuzz=FuzzSpawnerTime -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' -fuzz=FuzzClockDecode -fuzztime="${fuzz_seconds}s" ./internal/gametime
go test '-run=^$' -fuzz=FuzzClockState -fuzztime="${fuzz_seconds}s" ./internal/gametime
go test '-run=^$' -fuzz=FuzzRearmLifecycle -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' -fuzz=FuzzIndexedQueue -fuzztime="${fuzz_seconds}s" ./internal/spawn
go test '-run=^$' -fuzz=FuzzPopulationController -fuzztime="${fuzz_seconds}s" ./internal/spawn
go test '-run=^$' -fuzz=FuzzLivePopulationOwnership -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' -fuzz=FuzzScheduledPopulationClock -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' -fuzz=FuzzSpawnerEvent -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' -fuzz=FuzzSignalPlan -fuzztime="${fuzz_seconds}s" ./internal/spawn
go test '-run=^$' -fuzz=FuzzPopulationSignalOwnership -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' -fuzz=FuzzImmediatePopulationOwnership -fuzztime="${fuzz_seconds}s" ./internal/entity
go test '-run=^$' -fuzz=FuzzPersistentPopulationOwnership -fuzztime="${fuzz_seconds}s" ./internal/entity
