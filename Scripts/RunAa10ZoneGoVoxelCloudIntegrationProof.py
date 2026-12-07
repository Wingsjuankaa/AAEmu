"""Add archived voxel/cloud coverage to the shared frozen scene proof runner."""
from RunAa10ZoneGoWorldReferencesProof import ROOT,NAV,main as run_profile

OUT=ROOT/'artifacts/zonego/voxel-cloud-integration-proof'
OVERLAYS=['AAEmu.ZoneGo/'+n for n in [
 'internal/geometry/compiledplacements.go','internal/geometry/compiledbody.go',
 'internal/geometry/compiledvoxelcloud.go','internal/geometry/compiledvoxelcloud_test.go',
 'cmd/zoneplacements/main.go','cmd/zoneplacements/voxel_test.go','scripts/test.sh']]

def main():
 return run_profile(output=OUT,overlays=OVERLAYS,voxel_inputs={
  'boundary':NAV/'compiled-placement-type6-14-frontier/static-boundary-vectors.v1.json',
  'original':NAV/'compiled-placement-type6-14-frontier/original-record-vectors.v1.json'},
  additional_methods=['Scripts/RunAa10ZoneGoVoxelCloudIntegrationProof.py'])

if __name__=='__main__':main()
