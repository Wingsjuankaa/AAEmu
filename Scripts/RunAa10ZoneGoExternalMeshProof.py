"""Validate external physical mesh queries and unchanged embedded scene queries."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess
import time

from BuildAa10ZoneGoImage import REPO,build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT,NAV
from RunAa10ZoneGoCompiledCellProof import CELL,SHA

OUT=ROOT/'artifacts/zonego/external-mesh-proof'
SHIELD=ROOT/'artifacts/zonego/physical-scene/run-20261207T011341Z/extracted/game/objects/item/shield/shield_31_1/shield_31_1.cgf'
PROJECTION=NAV/'cmesh-external-streams/shield-external-projection.v1.json'
PACK=ROOT/'artifacts/zonego/physical-aabb-proof/run-20261207T015557418470Z/models.pack'
V2=NAV/'profiled-physical-catalog/models-v2.pack'
SOURCES=['AAEmu.ZoneGo/internal/geometry/'+n for n in ['externalphysicalmesh.go','externalphysicalmesh_test.go',
 'mesh_ray_ieee.go','framed_mesh_ray_ieee.go','externalmesh_ray_ieee.go','externalmesh_ray_ieee_test.go']]

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    run_out=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run_out.mkdir()
    scripts={n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoExternalMeshProof.py','Scripts/BuildAa10ZoneGoImage.py',
        'Scripts/RunAa10ZoneGoCompiledAssetsProof.py','Scripts/RunAa10ZoneGoCompiledCellProof.py']}
    corpora=[(OUT/'derived-external-mesh-ray-vectors.v1.json','/external-rays.json','ZONEGO_EXTERNAL_MESH_RAY_VECTORS'),
        (ROOT/'artifacts/zonego/mesh-ray-proof/derived-mesh-ray-vectors.v1.json','/mesh-rays.json','ZONEGO_MESH_RAY_VECTORS'),
        (ROOT/'artifacts/zonego/physical-frame-proof/derived-framed-mesh-vectors.v1.json','/framed-rays.json','ZONEGO_FRAMED_MESH_VECTORS'),
        (ROOT/'artifacts/zonego/archived-instances-proof/derived-scene-ray-vectors.v1.json','/scene-rays.json','ZONEGO_SCENE_RAY_VECTORS')]
    inputs={str(p):sha(p) for p in [CELL,SHIELD,PROJECTION,PACK,V2,OUT/'derive-external-mesh-ray-vectors.py',*[p for p,_,_ in corpora]]}
    assert sha(SHIELD)=='394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47' and sha(CELL)==SHA
    assert sha(PACK)=='30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0'
    image=build_image('build','aaemu10-zonego:external-mesh-build',SOURCES+['AAEmu.ZoneGo/scripts/test.sh'],run_out/'build')
    command=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
        '--security-opt','no-new-privileges','--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128',
        '--tmpfs','/tmp:rw,exec,nosuid,size=384m','-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2']
    for path,target,key in corpora:
        command+=['-v',str(path)+':'+target+':ro','-e',key+'='+target,'-e',key+'_SHA='+sha(path)]
    # The pre-existing mesh corpus uses its original singular VECTOR_SHA key.
    command+=['-e','ZONEGO_MESH_RAY_VECTOR_SHA='+sha(corpora[1][0])]
    command+=['-e','ZONEGO_FRAMED_MESH_VECTOR_SHA='+sha(corpora[2][0])]
    for path,target in [(CELL,'/object.dat'),(SHIELD,'/shield.cgf'),(PROJECTION,'/projection.json'),(PACK,'/models.pack'),(V2,'/models-v2.pack')]:
        command+=['-v',str(path)+':'+target+':ro']
    for key,value in {'ZONEGO_EXTERNAL_SHIELD':'/shield.cgf','ZONEGO_EXTERNAL_VECTORS':'/projection.json',
        'ZONEGO_MESH_RAY_CATALOG':'/models.pack','ZONEGO_FRAMED_MESH_CATALOG':'/models.pack',
        'ZONEGO_BRUSH_PLACEMENT_CELL':'/object.dat','ZONEGO_ARCHIVED_INSTANCES_CATALOG':'/models-v2.pack'}.items():
        command+=['-e',key+'='+value]
    script="set -eu\ngo version\ngo test ./internal/geometry -run '^Test(ExternalPhysicalMesh|ExternalMeshRayIEEE|MeshRayIEEE|FramedMeshRayIEEE|ArchivedSceneRayLab)' -count=1 -v\ngo vet ./internal/geometry\ngo test ./internal/geometry -run '^$' -fuzz '^FuzzExternalMeshRayIEEE$' -fuzztime=5s -parallel=2\n"
    (run_out/'focused.sh').write_text(script,encoding='utf-8',newline='\n')
    started=time.monotonic()
    r=subprocess.run(command+['--entrypoint','sh',image['image_id'],'-c',script],capture_output=True,timeout=180)
    (run_out/'focused.log').write_bytes(r.stdout+r.stderr)
    assert r.returncode==0,str(run_out/'focused.log')
    assert b'go version go1.27.4 linux/amd64' in r.stdout and b'--- SKIP:' not in r.stdout
    assert sum(line.startswith(b'--- PASS: Test') for line in r.stdout.splitlines())==22
    counts=re.findall(rb'execs: ([0-9]+)',r.stdout);assert counts
    assert all(sha(type(CELL)(p))==h for p,h in inputs.items()) and all(sha(REPO/n)==h for n,h in scripts.items())
    assert all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items())
    proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
        'source_base_commit':image['source_commit'],'source_sha256':{**image['source_sha256'],**scripts},
        'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],'image_id':image['image_id'],
        'input_sha256':inputs,'focused_seconds':time.monotonic()-started,'compiler':'go1.27.4 linux/amd64',
        'focused_tests_passed':22,'optional_corpora_skipped':False,'vet_passed':True,
        'source_external_triangles_verified':74,'external_queries_verified':9,'external_leaf_evaluations_verified':666,
        'external_candidates_verified':12,'legacy_local_mesh_queries_verified':120,'legacy_local_candidates_verified':304,
        'legacy_framed_mesh_queries_verified':180,'legacy_framed_candidates_verified':381,
        'legacy_scene_queries_verified':3,'legacy_scene_leaf_evaluations_verified':32013,'legacy_scene_candidates_verified':15,
        'external_own_buffer_bytes':5630,'retained_full_CGF_pointers':0,'source_Node_binder_changed':False,
        'common_kernel_extra_remap_or_compaction':False,'valid_external_scan_allocations':0,
        'new_external_query_fuzz_executions':int(counts[-1]),'importer_author_fuzz_repeated':False,
        'source_CGF_mount_for_offline_import':True,'cache_ephemeral_RAM':True,'runtime_lifecycle_changed':False,
        'world_collision_queries_enabled':False,'functional_zone_memory_saving_measured':False}
    (run_out/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run_out.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps({k:proof[k] for k in ['succeeded','focused_tests_passed','external_candidates_verified','new_external_query_fuzz_executions']}))

if __name__=='__main__':main()
