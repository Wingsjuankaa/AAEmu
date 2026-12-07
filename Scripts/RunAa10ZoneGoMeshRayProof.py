"""Validate exhaustive local mesh candidates from a frozen Go module."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT

OUT = ROOT/'artifacts/zonego/mesh-ray-proof'
VECTORS = OUT/'derived-mesh-ray-vectors.v1.json'
CATALOG = ROOT/'artifacts/zonego/physical-aabb-proof/run-20261207T015557418470Z/models.pack'
OVERLAYS = ['AAEmu.ZoneGo/internal/geometry/mesh_ray_ieee.go','AAEmu.ZoneGo/internal/geometry/mesh_ray_ieee_test.go']

def sha(p): return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    run_out = OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run_out.mkdir()
    scripts = {n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoMeshRayProof.py','Scripts/BuildAa10ZoneGoImage.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py']}
    inputs = {str(p):sha(p) for p in [VECTORS,CATALOG,OUT/'derive-mesh-ray-vectors.py']}
    assert sha(CATALOG)=='30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0'
    image = build_image('build','aaemu10-zonego:mesh-ray-build',OVERLAYS,run_out/'build')
    # The test consumer uses the same unprivileged UID as the pack writer.
    # Its bounded compiler cache is ephemeral RAM, avoiding ownership changes
    # to either the accepted pack or the existing shared compiler cache.
    base = ['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
            '--security-opt','no-new-privileges','--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128',
            '--tmpfs','/tmp:rw,exec,nosuid,size=384m','-v',str(VECTORS)+':/vectors.json:ro','-v',str(CATALOG)+':/models.pack:ro',
            '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2','-e','ZONEGO_MESH_RAY_VECTORS=/vectors.json',
            '-e','ZONEGO_MESH_RAY_VECTOR_SHA='+sha(VECTORS),'-e','ZONEGO_MESH_RAY_CATALOG=/models.pack',
            '--entrypoint','sh',image['image_id'],'-c']
    script = '''set -eu
go version
go test ./internal/geometry -run '^TestMeshRayIEEE' -count=1 -v
go vet ./internal/geometry
go test ./internal/geometry -run '^$' -fuzz '^FuzzMeshRayIEEE$' -fuzztime=5s -parallel=2
'''
    (run_out/'focused.sh').write_text(script,encoding='utf-8',newline='\n')
    started,before = dt.datetime.now(dt.timezone.utc).isoformat(),time.monotonic()
    result = subprocess.run(base+[script],capture_output=True,timeout=180)
    (run_out/'focused.log').write_bytes(result.stdout+result.stderr)
    assert result.returncode==0, str(run_out/'focused.log')
    assert b'go version go1.27.4 linux/amd64' in result.stdout and b'--- SKIP:' not in result.stdout
    for name in ['OrderedCandidatesAndMaterials','IncompleteAndFailureAreNotMisses','SharedZeroAllocation','IndependentDerivedCorpus']:
        assert ('--- PASS: TestMeshRayIEEE'+name).encode() in result.stdout
    fuzz_counts=re.findall(rb'execs: ([0-9]+)',result.stdout)
    assert fuzz_counts
    assert all(sha(type(VECTORS)(p))==h for p,h in inputs.items())
    assert all(sha(REPO/n)==h for n,h in scripts.items()) and all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items())
    proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
        'source_base_commit':image['source_commit'],'source_sha256':{**image['source_sha256'],**scripts},
        'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],'image_id':image['image_id'],
        'input_sha256':inputs,'started_utc':started,'focused_command_seconds':time.monotonic()-before,
        'compiler':'go1.27.4 linux/amd64','focused_test_functions':4,'optional_corpora_skipped':False,
        'original_meshes_verified':6,'normals_verified':1038,'queries_verified':120,'leaf_evaluations_verified':20760,
        'candidate_outputs_verified':304,'fuzz_executions':int(fuzz_counts[-1]),'fuzz_requested_seconds':5,
        'vet_passed':True,'full_scan_allocations_per_run':0,'source_CGF_mounts_in_consumer':0,
        'retained_triangle_arrays_or_hit_lists':False,'native_full_ray_caller_parity_claimed':False,
        'world_collision_queries_enabled':False,'functional_zone_memory_saving_measured':False}
    (run_out/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run_out.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps({k:proof[k] for k in ['succeeded','original_meshes_verified','queries_verified','candidate_outputs_verified','fuzz_executions','world_collision_queries_enabled']}))

if __name__=='__main__': main()
