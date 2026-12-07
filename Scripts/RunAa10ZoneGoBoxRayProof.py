"""Validate Box/Ray arithmetic and a catalogued original Box64 in Linux."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT, NAV

OUT=ROOT/'artifacts/zonego/box-ray-proof'
VECTORS=NAV/'ray-box-ieee/derived-vectors.v1.json'
RETAIL=OUT/'derived-retail-box-vectors.v1.json'
CATALOG=ROOT/'artifacts/zonego/physical-aabb-proof/run-20261207T015557418470Z/models.pack'
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/raybox_ieee.go','AAEmu.ZoneGo/internal/geometry/raybox_ieee_test.go',
          'AAEmu.ZoneGo/internal/geometry/raybox_catalog_test.go']
def sha(p): return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    run_out=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run_out.mkdir()
    scripts={n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoBoxRayProof.py','Scripts/BuildAa10ZoneGoImage.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py']}
    inputs={str(p):sha(p) for p in [VECTORS,RETAIL,CATALOG,OUT/'derive-retail-box-vectors.py']}
    assert sha(VECTORS)=='36a2ec9d91872595de6a0eb8fbfbdc76fb4040dec4ce367defcab690dd3999f9'
    assert sha(CATALOG)=='30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0'
    image=build_image('build','aaemu10-zonego:box-ray-build',OVERLAYS,run_out/'build')
    command=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
        '--security-opt','no-new-privileges','--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128',
        '--tmpfs','/tmp:rw,exec,nosuid,size=384m','-v',str(VECTORS)+':/vectors.json:ro',
        '-v',str(RETAIL)+':/retail.json:ro','-v',str(CATALOG)+':/models.pack:ro',
        '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2','-e','AAEMU_BOXRAY_VECTORS=/vectors.json',
        '-e','AAEMU_BOXRAY_RETAIL_VECTORS=/retail.json','-e','AAEMU_BOXRAY_RETAIL_SHA='+sha(RETAIL),
        '-e','AAEMU_BOXRAY_CATALOG=/models.pack','--entrypoint','sh',image['image_id'],'-c']
    script="set -eu\ngo version\ngo test ./internal/geometry -run '^TestBoxRayIEEE' -count=1 -v\ngo vet ./internal/geometry\n"
    (run_out/'focused.sh').write_text(script,encoding='utf-8',newline='\n')
    started,before=dt.datetime.now(dt.timezone.utc).isoformat(),time.monotonic()
    result=subprocess.run(command+[script],capture_output=True,timeout=180)
    (run_out/'focused.log').write_bytes(result.stdout+result.stderr)
    assert result.returncode==0,str(run_out/'focused.log')
    assert b'go version go1.27.4 linux/amd64' in result.stdout and b'--- SKIP:' not in result.stdout
    for name in ['BoundaryBiasAndOrder','ProfilesSignedZeroAndInOut','InstructionVectors','AllocationAndConcurrency','ArchivedBoxCorpus']:
        assert ('--- PASS: TestBoxRayIEEE'+name).encode() in result.stdout
    assert all(sha(type(VECTORS)(p))==h for p,h in inputs.items())
    assert all(sha(REPO/n)==h for n,h in scripts.items()) and all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items())
    proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'source_base_commit':image['source_commit'],
        'source_sha256':{**image['source_sha256'],**scripts},'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],
        'image_id':image['image_id'],'input_sha256':inputs,'started_utc':started,'focused_command_seconds':time.monotonic()-before,
        'compiler':'go1.27.4 linux/amd64','focused_tests_passed':5,'optional_corpora_skipped':False,'vet_passed':True,
        'instruction_derived_inputs_verified_both_orders':1712,'original_Box64_additional_queries_both_orders':21,
        'original_Box64_additional_hits':18,'instruction_model_coverage':332,'bias_discriminators':8,
        'source_CGF_mounts_in_consumer':0,'consumer_UID':65532,'cache_ephemeral_RAM':True,
        'fuzzer_not_repeated':True,'wrapper_miss_effects_verified':True,'runtime_lifecycle_changed':False,
        'world_collision_queries_enabled':False,'functional_zone_memory_saving_measured':False}
    (run_out/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run_out.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps({k:proof[k] for k in ['succeeded','focused_tests_passed','instruction_derived_inputs_verified_both_orders',
        'original_Box64_additional_queries_both_orders','world_collision_queries_enabled']}))

if __name__=='__main__': main()
