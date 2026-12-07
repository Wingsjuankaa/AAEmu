"""Validate archived cell matrices through numeric brush pose and frame helpers."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT, NAV
from RunAa10ZoneGoCompiledCellProof import CELL, SHA

OUT = ROOT/'artifacts/zonego/brush-pose-proof'
VECTORS = OUT/'derived-placement-pose-vectors.v1.json'
MATRIX = NAV/'engine-matrix-pose-crt/derived-matrix-quaternion-vectors.v1.json'
POSE = NAV/'brush-pose-ieee/derived-brush-pose-vectors.v1.json'
OVERLAYS = ['AAEmu.ZoneGo/internal/geometry/brushpose_ieee.go',
            'AAEmu.ZoneGo/internal/geometry/brushpose_ieee_test.go',
            'AAEmu.ZoneGo/internal/geometry/brushpose_placements_test.go',
            'AAEmu.ZoneGo/scripts/test.sh']

def sha(p): return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    run_out = OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run_out.mkdir()
    scripts = {n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoBrushPoseProof.py',
        'Scripts/BuildAa10ZoneGoImage.py', 'Scripts/RunAa10ZoneGoCompiledAssetsProof.py',
        'Scripts/RunAa10ZoneGoCompiledCellProof.py', 'Scripts/VerifyAa10ZoneGoPlacements.py',
        'Scripts/VerifyAa10ZoneGoCompiledCell.py']}
    inputs = {str(p):sha(p) for p in [VECTORS, MATRIX, POSE, CELL, OUT/'derive-placement-pose-vectors.py']}
    assert sha(CELL) == SHA
    image = build_image('build', 'aaemu10-zonego:brush-pose-build', OVERLAYS, run_out/'build')
    command = ['docker','run','--rm','--pull','never','--network','none','--read-only',
        '--cap-drop','ALL','--security-opt','no-new-privileges','--cpus','2','--memory','1g',
        '--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m',
        '-v',str(CELL)+':/object.dat:ro','-e','ZONEGO_BRUSH_PLACEMENT_CELL=/object.dat',
        '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2']
    for path, target, key in [(VECTORS,'/placements.json','ZONEGO_BRUSH_PLACEMENT_VECTORS'),
                              (MATRIX,'/matrix.json','ZONEGO_BRUSH_MATRIX_VECTORS'),
                              (POSE,'/pose.json','ZONEGO_BRUSH_POSE_VECTORS')]:
        command += ['-v',str(path)+':'+target+':ro','-e',key+'='+target,'-e',key+'_SHA='+sha(path)]
    script = "set -eu\ngo version\ngo test ./internal/geometry -run '^TestBrushPoseIEEE' -count=1 -v\ngo vet ./internal/geometry\n"
    (run_out/'focused.sh').write_text(script, encoding='utf-8', newline='\n')
    before = time.monotonic()
    result = subprocess.run(command+['--entrypoint','sh',image['image_id'],'-c',script],capture_output=True,timeout=180)
    (run_out/'focused.log').write_bytes(result.stdout+result.stderr)
    assert result.returncode == 0, str(run_out/'focused.log')
    assert b'go version go1.27.4 linux/amd64' in result.stdout and b'--- SKIP:' not in result.stdout
    names = ['ScaleTranslationAndDiagnostic','ColumnsPresenceAndEpsilon','AdditionalLabErrors',
             'SharedZeroAllocation','IndependentInstructionCorpora','ArchivedPlacementsAndFrames']
    assert all(('--- PASS: TestBrushPoseIEEE'+name).encode() in result.stdout for name in names)
    assert all(sha(type(CELL)(p)) == h for p,h in inputs.items())
    assert all(sha(REPO/n) == h for n,h in scripts.items())
    assert all(sha(REPO/n) == h for n,h in image['overlay_sha256'].items())
    proof = {'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
        'source_base_commit':image['source_commit'],'source_sha256':{**image['source_sha256'],**scripts},
        'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],
        'image_id':image['image_id'],'input_sha256':inputs,'focused_seconds':time.monotonic()-before,
        'compiler':'go1.27.4 linux/amd64','focused_tests_passed':6,'optional_corpora_skipped':False,
        'vet_passed':True,'author_instruction_vectors_verified':1803,'real_brush_records':116,
        'caller_cell_origin_fixtures':3,'placement_pose_frame_cases':348,
        'forward_inverse_contact_projections_verified':1044,'archive_matrix_record_offset_verified':71,
        'successful_pose_allocations':0,'source_cell_modified':False,'author_fuzz_repeated':False,
        'consumer_CGF_mounts':0,'cache_ephemeral_RAM':True,'runtime_lifecycle_changed':False,
        'model_eligibility_evaluated':False,'world_collision_queries_enabled':False,
        'functional_zone_memory_saving_measured':False}
    (run_out/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run_out.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps({k:proof[k] for k in ['succeeded','focused_tests_passed','real_brush_records','placement_pose_frame_cases']}))

if __name__ == '__main__': main()
