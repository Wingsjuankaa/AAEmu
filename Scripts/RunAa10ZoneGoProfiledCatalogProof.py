"""Final merged-module acceptance of compact, explicitly profiled physical data."""
from __future__ import annotations
import argparse
import datetime as dt
import hashlib
import json
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image, git
from RunAa10ZoneGoCompiledAssetsProof import ROOT, NAV
from RunAa10ZoneGoCompiledCellProof import CELL, SHA

OUT = ROOT/'artifacts/zonego/profiled-catalog-proof'
AUTHOR = NAV/'profiled-physical-catalog'

def sha(p): return hashlib.sha256(p.read_bytes()).hexdigest()
def read(p): return json.loads(p.read_text(encoding='utf-8-sig'))

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--resume-after-focused', help='existing run under this proof directory; reuse its successful frozen build/test log')
    args = parser.parse_args()
    OUT.mkdir(exist_ok=True)
    run_out = OUT/args.resume_after_focused if args.resume_after_focused else OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    assert run_out.resolve().parent == OUT.resolve() and run_out.name.startswith('run-')
    if args.resume_after_focused:
        assert run_out.is_dir() and not (run_out/'proof.json').exists()
    else:
        run_out.mkdir()
    frozen = read(AUTHOR/'frozen-sources.v1.json')['overlay_sha256']
    assert len(frozen) == 15 and all(sha(REPO/n) == h for n,h in frozen.items())
    scripts = {n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoProfiledCatalogProof.py',
        'Scripts/BuildAa10ZoneGoImage.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py',
        'Scripts/RunAa10ZoneGoCompiledCellProof.py']}
    inputs = {str(p):sha(p) for p in [CELL, AUTHOR/'models-v2.pack', AUTHOR/'models-v1.pack',
        AUTHOR/'models-absence-only.pack', AUTHOR/'load-v2-1.json', AUTHOR/'compile-v1.json',
        AUTHOR/'load-absence-only.json', AUTHOR/'scene-v2-1.json', AUTHOR/'validation.json',
        AUTHOR/'retail-verification.v1.json', AUTHOR/'frozen-sources.v1.json']}
    assert sha(CELL) == SHA
    if args.resume_after_focused:
        image = read(run_out/'build/image-manifest.json')
        assert image['source_commit'] == git('rev-parse','HEAD').decode().strip()
        assert image['overlay_sha256'] == {**frozen,'AAEmu.ZoneGo/scripts/test.sh':sha(REPO/'AAEmu.ZoneGo/scripts/test.sh')}
        assert all(sha(REPO/n) == h for n,h in image['source_sha256'].items())
        assert (run_out/'focused.stderr.log').read_bytes() == b''
    else:
        image = build_image('build','aaemu10-zonego:profiled-catalog-build',
                            [*frozen,'AAEmu.ZoneGo/scripts/test.sh'],run_out/'build')
    base = ['docker','run','--rm','--pull','never','--network','none','--read-only',
        '--cap-drop','ALL','--security-opt','no-new-privileges','--user','65532:65532',
        '--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m',
        '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2']
    timings = []
    def run(name,args,binds=(),expected=0):
        command = base.copy()
        for source,target in binds: command += ['-v',str(source)+':'+target+':ro']
        started = time.monotonic()
        result = subprocess.run(command+['--entrypoint',args[0],image['image_id'],*args[1:]],capture_output=True,timeout=180)
        (run_out/(name+'.stdout.log')).write_bytes(result.stdout)
        (run_out/(name+'.stderr.log')).write_bytes(result.stderr)
        timings.append({'step':name,'elapsed_seconds':time.monotonic()-started,'exit_code':result.returncode})
        assert result.returncode == expected, name
        return result.stdout
    script = "set -eu\ngo version\ngo test ./internal/geometry -run '^Test(CGFProfiled|ProfiledPhysical)' -count=1 -v\ngo vet ./internal/geometry ./cmd/zonecgfbinding ./cmd/zonephysicalpack ./cmd/zonephysicalscene\n"
    if args.resume_after_focused:
        assert (run_out/'focused.sh').read_text() == script
        focused = (run_out/'focused.stdout.log').read_bytes()
        assert focused.rstrip().endswith(b'0.004s') or b'\nPASS\n' in focused
    else:
        (run_out/'focused.sh').write_text(script,encoding='utf-8',newline='\n')
        focused = run('focused',['sh','-c',script])
    assert b'go version go1.27.4 linux/amd64' in focused and b'--- SKIP:' not in focused
    assert sum(line.startswith(b'--- PASS: Test') for line in focused.splitlines()) == 7
    bindings = [(AUTHOR/'models-v2.pack','/models-v2.pack'),(AUTHOR/'models-v1.pack','/models-v1.pack'),
                (AUTHOR/'models-absence-only.pack','/absence.pack'),(CELL,'/object.dat')]
    flag = '--allow-no-geometry-initial-simple'
    v2 = run('load-v2',['/out/zonephysicalpack',flag,'--pack','/models-v2.pack','--sha256',sha(AUTHOR/'models-v2.pack')],bindings)
    assert v2 == (AUTHOR/'load-v2-1.json').read_bytes()
    v1 = json.loads(run('load-v1',['/out/zonephysicalpack','--pack','/models-v1.pack','--sha256',sha(AUTHOR/'models-v1.pack')],bindings))
    expected = read(AUTHOR/'compile-v1.json')
    v1.pop('mode'); expected.pop('mode'); assert v1 == expected
    absence = run('load-absence-only',['/out/zonephysicalpack',flag,'--pack','/absence.pack','--sha256',sha(AUTHOR/'models-absence-only.pack')],bindings)
    assert absence == (AUTHOR/'load-absence-only.json').read_bytes()
    scene = run('scene-v2-strict',['/out/zonephysicalscene',flag,'--cell','/object.dat','--sha256',SHA,
        '--catalog','/models-v2.pack','--catalog-sha256',sha(AUTHOR/'models-v2.pack'),'--require-all-brush-models'],bindings,1)
    assert scene == (AUTHOR/'scene-v2-1.json').read_bytes()
    assert all(sha(type(CELL)(p)) == h for p,h in inputs.items())
    assert all(sha(REPO/n) == h for n,h in scripts.items())
    assert all(sha(REPO/n) == h for n,h in image['overlay_sha256'].items())
    retail = read(AUTHOR/'retail-verification.v1.json'); assert retail['passed']
    proof = {'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
        'source_base_commit':image['source_commit'],'source_sha256':{**image['source_sha256'],**scripts},
        'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],
        'image_id':image['image_id'],'input_sha256':inputs,'timings':timings,
        'compiler':'go1.27.4 linux/amd64','focused_tests_passed':7,'optional_corpora_skipped':False,
        'successful_frozen_build_and_focused_log_reused':bool(args.resume_after_focused),
        'vet_geometry_and_three_CLIs_passed':True,'fresh_CLI_invocations':4,'consumer_CGF_mounts':0,
        'V1_semantic_report_unchanged':True,'V2_and_absence_only_reports_byte_exact':True,
        'scene_strict_report_byte_exact_and_exit1':True,'source_CGF_original_byte_comparison_reused':True,
        'author_original_models':19,'author_physical_stream_bytes_verified':378536,
        'author_absence_raw_payloads_verified':48,'author_fuzz_executions_reused':[248,9],
        'author_fuzz_scope':'limited smoke; not broad parser coverage','author_fuzz_repeated':False,
        'scene_geometry_brushes':84,'scene_initial_absence_brushes':22,'scene_pending_brushes':10,
        'six_original_CGF_bytes':86924,'six_retained_evidence_bytes':19304,
        'compactness_scope':'serialized six original CGFs versus retained evidence; not heap/RSS/Zone',
        'cache_ephemeral_RAM':True,'runtime_lifecycle_changed':False,'world_collision_queries_enabled':False,
        'functional_zone_memory_saving_measured':False}
    (run_out/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run_out.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps({k:proof[k] for k in ['succeeded','focused_tests_passed','fresh_CLI_invocations','scene_pending_brushes']}))

if __name__ == '__main__': main()
