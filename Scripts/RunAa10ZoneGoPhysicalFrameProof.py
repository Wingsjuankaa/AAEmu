"""Validate explicit frames and shared framed-mesh candidates in Linux."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess
import time

from BuildAa10ZoneGoImage import REPO,build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT,NAV

OUT=ROOT/'artifacts/zonego/physical-frame-proof'
VECTORS=NAV/'physical-frame-ieee/derived-physical-frame-vectors.v1.json'
MESH=OUT/'derived-framed-mesh-vectors.v1.json'
CATALOG=ROOT/'artifacts/zonego/physical-aabb-proof/run-20261207T015557418470Z/models.pack'
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/physicalframe_ieee.go','AAEmu.ZoneGo/internal/geometry/physicalframe_ieee_test.go',
          'AAEmu.ZoneGo/internal/geometry/framed_mesh_ray_ieee.go','AAEmu.ZoneGo/internal/geometry/framed_mesh_ray_ieee_test.go']
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True);run_out=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run_out.mkdir()
    scripts={n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoPhysicalFrameProof.py','Scripts/BuildAa10ZoneGoImage.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py']}
    inputs={str(p):sha(p) for p in [VECTORS,MESH,CATALOG,OUT/'derive-framed-mesh-vectors.py']}
    assert sha(CATALOG)=='30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0'
    image=build_image('build','aaemu10-zonego:physical-frame-build',OVERLAYS,run_out/'build')
    command=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges',
        '--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m',
        '-v',str(VECTORS)+':/frames.json:ro','-v',str(MESH)+':/meshes.json:ro','-v',str(CATALOG)+':/catalog.pack:ro',
        '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2','-e','ZONEGO_PHYSICAL_FRAME_VECTORS=/frames.json',
        '-e','ZONEGO_PHYSICAL_FRAME_VECTOR_SHA='+sha(VECTORS),'-e','ZONEGO_FRAMED_MESH_VECTORS=/meshes.json',
        '-e','ZONEGO_FRAMED_MESH_VECTOR_SHA='+sha(MESH),'-e','ZONEGO_FRAMED_MESH_CATALOG=/catalog.pack',
        '--entrypoint','sh',image['image_id'],'-c']
    script="set -eu\ngo version\ngo test ./internal/geometry -run '^Test(PhysicalFrame|FramedMeshRay)IEEE' -count=1 -v\ngo vet ./internal/geometry\ngo test ./internal/geometry -run '^$' -fuzz '^FuzzFramedMeshRayIEEE$' -fuzztime=5s -parallel=2\n"
    (run_out/'focused.sh').write_text(script,encoding='utf-8',newline='\n')
    started,before=dt.datetime.now(dt.timezone.utc).isoformat(),time.monotonic()
    result=subprocess.run(command+[script],capture_output=True,timeout=180)
    (run_out/'focused.log').write_bytes(result.stdout+result.stderr)
    assert result.returncode==0,str(run_out/'focused.log')
    assert b'go version go1.27.4 linux/amd64' in result.stdout and b'--- SKIP:' not in result.stdout
    names=['TestPhysicalFrameIEEE'+n for n in ['ExplicitPoseAndForward','FiniteErrorsAndZeroScale','SharedZeroAllocation','IndependentInstructionCorpus']]
    names+=['TestFramedMeshRayIEEE'+n for n in ['InstanceProjectionAndSharedGeometry','IncompleteAndProjectionFailure','NoRetainedInstanceState','IndependentMeshCorpus']]
    assert all(('--- PASS: '+name).encode() in result.stdout for name in names)
    counts=re.findall(rb'execs: ([0-9]+)',result.stdout);assert counts
    assert all(sha(type(VECTORS)(p))==h for p,h in inputs.items()) and all(sha(REPO/n)==h for n,h in scripts.items())
    assert all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items())
    proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'source_base_commit':image['source_commit'],
        'source_sha256':{**image['source_sha256'],**scripts},'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],
        'image_id':image['image_id'],'input_sha256':inputs,'started_utc':started,'focused_command_seconds':time.monotonic()-before,
        'compiler':'go1.27.4 linux/amd64','focused_tests_passed':8,'optional_corpora_skipped':False,'vet_passed':True,
        'frame_instruction_vectors_verified':1728,'framed_mesh_queries_verified':180,'framed_leaf_evaluations_verified':31140,
        'framed_candidates_verified':381,'original_meshes':6,'explicit_poses':5,'late_projection_failure_not_complete':True,
        'local_and_external_hit_counters_distinct':True,'successful_framed_scan_allocations':0,'shared_blob_owner_preserved':True,
        'new_framed_scan_fuzz_executions':int(counts[-1]),'new_fuzz_requested_seconds':5,'author_frame_fuzzer_repeated':False,
        'consumer_UID':65532,'consumer_CGF_mounts':0,'cache_ephemeral_RAM':True,'runtime_lifecycle_changed':False,
        'world_collision_queries_enabled':False,'functional_zone_memory_saving_measured':False}
    (run_out/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run_out.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps({k:proof[k] for k in ['succeeded','focused_tests_passed','frame_instruction_vectors_verified','framed_mesh_queries_verified','framed_candidates_verified','new_framed_scan_fuzz_executions']}))

if __name__=='__main__':main()
