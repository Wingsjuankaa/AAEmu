"""Frozen shared-catalog profile using the accepted scene and voxel proof stages."""
from RunAa10ZoneGoVoxelPhysicalIntegrationProof import ROOT, NEW_GEOMETRY, main as run_profile

OUT=ROOT/'artifacts/zonego/voxel-catalog-integration-proof'
EXTRA=['compiledvoxelmaterials_lab.go','compiledvoxelmaterials_lab_test.go',
       'voxelphysicalcatalog_lab.go','voxelphysicalcatalog_compile_lab.go','voxelphysicalcatalog_lab_test.go']
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/'+n for n in ['voxelphysical_lab.go','voxelphysical_lab_test.go',*EXTRA]]+['AAEmu.ZoneGo/scripts/test.sh']

def main():
    return run_profile(output=OUT,overlays=OVERLAYS,new_geometry=[*NEW_GEOMETRY,*EXTRA],
                       additional_methods=['Scripts/RunAa10ZoneGoVoxelCatalogIntegrationProof.py'])

if __name__=='__main__':
    main()
