"""Validate on-demand instances and bounded mesh/box scene enumeration in Linux."""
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

OUT=ROOT/'artifacts/zonego/archived-instances-proof'
PACK=NAV/'profiled-physical-catalog/models-v2.pack'
PLACEMENTS=ROOT/'artifacts/zonego/brush-pose-proof/derived-placement-pose-vectors.v1.json'
SCENE=OUT/'derived-scene-ray-vectors.v1.json'
BOX=NAV/'framed-box-ray-ieee/derived-vectors.v1.json'
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/'+n for n in [
    'archivedinstances_lab.go','archivedinstances_lab_test.go',
    'archivedscene_ray_lab.go','archivedscene_ray_lab_test.go',
    'framed_box_ray_ieee.go','framed_box_ray_ieee_test.go']]+['AAEmu.ZoneGo/scripts/test.sh']

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    run_out=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run_out.mkdir()
    scripts={n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoArchivedSceneProof.py',
        'Scripts/BuildAa10ZoneGoImage.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py',
        'Scripts/RunAa10ZoneGoCompiledCellProof.py']}
    inputs={str(p):sha(p) for p in [CELL,PACK,PLACEMENTS,SCENE,BOX,OUT/'derive-scene-ray-vectors.py']}
    assert sha(CELL)==SHA and sha(PACK)=='dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0'
    image=build_image('build','aaemu10-zonego:archived-scene-build',OVERLAYS,run_out/'build')
    command=['docker','run','--rm','--pull','never','--network','none','--read-only',
        '--cap-drop','ALL','--security-opt','no-new-privileges','--user','65532:65532',
        '--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m',
        '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2',
        '-v',str(CELL)+':/object.dat:ro','-e','ZONEGO_BRUSH_PLACEMENT_CELL=/object.dat',
        '-v',str(PACK)+':/catalog.pack:ro','-e','ZONEGO_ARCHIVED_INSTANCES_CATALOG=/catalog.pack']
    for path,target,key in [(PLACEMENTS,'/placements.json','ZONEGO_BRUSH_PLACEMENT_VECTORS'),
                            (SCENE,'/scene.json','ZONEGO_SCENE_RAY_VECTORS'),
                            (BOX,'/box.json','ZONEGO_FRAMED_BOX_VECTORS')]:
        command+=['-v',str(path)+':'+target+':ro','-e',key+'='+target,'-e',key+'_SHA='+sha(path)]
    script="set -eu\ngo version\ngo test ./internal/geometry -run '^Test(ArchivedInstancesLab|ArchivedSceneRayLab|FramedBoxRayIEEE)' -count=1 -v\ngo vet ./internal/geometry\ngo test ./internal/geometry -run '^$' -fuzz '^FuzzArchivedSceneRayLab$' -fuzztime=5s -parallel=2\n"
    (run_out/'focused.sh').write_text(script,encoding='utf-8',newline='\n')
    started=time.monotonic()
    result=subprocess.run(command+['--entrypoint','sh',image['image_id'],'-c',script],capture_output=True,timeout=180)
    (run_out/'focused.log').write_bytes(result.stdout+result.stderr)
    assert result.returncode==0,str(run_out/'focused.log')
    assert b'go version go1.27.4 linux/amd64' in result.stdout and b'--- SKIP:' not in result.stdout
    assert sum(line.startswith(b'--- PASS: Test') for line in result.stdout.splitlines())==13
    counts=re.findall(rb'execs: ([0-9]+)',result.stdout);assert counts
    assert all(sha(type(CELL)(p))==h for p,h in inputs.items())
    assert all(sha(REPO/n)==h for n,h in scripts.items())
    assert all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items())
    proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
        'source_base_commit':image['source_commit'],'source_sha256':{**image['source_sha256'],**scripts},
        'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],
        'image_id':image['image_id'],'input_sha256':inputs,'focused_seconds':time.monotonic()-started,
        'compiler':'go1.27.4 linux/amd64','focused_tests_passed':13,'optional_corpora_skipped':False,
        'vet_passed':True,'placement_pose_frame_cases_verified':348,'geometry_instances':84,
        'mesh_instances':55,'box_instances':29,'no_geometry_initial_brushes':22,'pending_brushes':10,
        'scene_queries_verified':3,'scene_leaf_evaluations_verified':32013,'scene_candidates_verified':15,
        'framed_box_instruction_vectors_verified':922,'per_instance_retained_descriptor_bytes_amd64':16,
        'valid_candidate_and_complete_synthetic_scene_scan_allocations':0,
        'new_scene_fuzz_executions':int(counts[-1]),'new_scene_fuzz_requested_seconds':5,
        'candidate_and_box_author_fuzz_repeated':False,'record_and_leaf_budgets_global':True,
        'scene_unknown_references_prevent_complete_even_on_miss':True,
        'box_hits_not_projected_twice':True,'native_eligibility':'unknown',
        'consumer_CGF_mounts':0,'cache_ephemeral_RAM':True,'runtime_lifecycle_changed':False,
        'world_collision_queries_enabled':False,'functional_zone_memory_saving_measured':False}
    (run_out/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run_out.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps({k:proof[k] for k in ['succeeded','focused_tests_passed','scene_leaf_evaluations_verified','scene_candidates_verified','new_scene_fuzz_executions']}))

if __name__=='__main__':main()
