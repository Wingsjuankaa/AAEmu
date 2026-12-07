"""Validate raw-node CAABB inputs and expanded catalog using frozen sources."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT, NAV, PYTHON
from RunAa10ZoneGoCompiledCellProof import CELL, SHA

OUT = ROOT / 'artifacts/zonego/physical-aabb-proof'
EXPANDED = ROOT / 'artifacts/zonego/physical-scene/run-20261207T011341Z'
VECTORS = NAV / 'physical-stream-flags40/run-20261207T013835Z/observed-flags40-vectors.v1.json'
OLD_VECTORS = NAV / 'physical-geometry-reader/observed-geometry-vectors.v1.json'
OVERLAYS = ['AAEmu.ZoneGo/internal/geometry/physicalblob.go', 'AAEmu.ZoneGo/internal/geometry/physicalblob_test.go',
            'AAEmu.ZoneGo/cmd/zonephysical/main.go']


def sha(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def main():
    OUT.mkdir(exist_ok=True)
    run_out = OUT / dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run_out.mkdir()
    scripts = {n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoPhysicalAABBProof.py', 'Scripts/VerifyAa10ZoneGoAABBCatalog.py',
               'Scripts/BuildAa10ZoneGoImage.py', 'Scripts/RunAa10ZoneGoCompiledAssetsProof.py',
               'Scripts/RunAa10ZoneGoCompiledCellProof.py', 'Scripts/VerifyAa10ZoneGoPhysicalCatalog.py',
               'Scripts/VerifyAa10ZoneGoPhysicalScene.py', 'Scripts/VerifyAa10ZoneGoPlacements.py', 'Scripts/VerifyAa10ZoneGoCompiledCell.py']}
    fixed = [VECTORS, OLD_VECTORS, CELL, EXPANDED/'additional-pack9/inputs.json']
    input_hashes = {str(p):sha(p) for p in fixed}
    samples = json.loads(VECTORS.read_text())['samples']
    inputs = json.loads((EXPANDED/'additional-pack9/inputs.json').read_text())
    assert len(inputs['sources']) == 9 and len(samples) == 4 and sha(CELL) == SHA
    inputs['sources'] += [{'key':s['path'], 'path':'/new/extracted/'+s['path'], 'sha256':s['cgf_sha256']} for s in samples]
    assert len({s['key'] for s in inputs['sources']}) == 13
    (run_out/'inputs.json').write_text(json.dumps(inputs, indent=2)+'\n')
    images = {}
    for label, target in [('compiler','build'), ('catalog','physical-catalog'), ('scene','physical-scene-inspector')]:
        images[label] = build_image(target, 'aaemu10-zonego:aabb-'+label, OVERLAYS, run_out/label)
    compiler = images['compiler']
    assert all(image['source_sha256'] == compiler['source_sha256'] for image in images.values())
    for label, entry in [('catalog','/zonephysicalpack'), ('scene','/zonephysicalscene')]:
        assert images[label]['image_user'] == '65532:65532' and images[label]['image_entrypoint'] == [entry]
    timings = []
    def run(base, args, name, code=0):
        start, before = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
        result = subprocess.run(base+args, capture_output=True, timeout=180)
        (run_out/(name+'.log')).write_bytes(result.stderr)
        timings.append({'step':name,'started_utc':start,'elapsed_seconds':time.monotonic()-before,'exit_code':result.returncode})
        assert result.returncode == code, (name, result.stderr.decode(errors='replace'))
        return result.stdout
    base = ['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
            '--security-opt','no-new-privileges','--cpus','1','--memory','256m','--pids-limit','64']
    test_base = base + ['--tmpfs','/tmp:rw,exec,nosuid,size=128m','-v',str(ROOT/'artifacts/zonego/go-cache')+':/cache',
                       '-v',str(NAV/'physical-assets/extracted')+':/old:ro','-v',str(EXPANDED/'extracted')+':/new:ro',
                       '-v',str(VECTORS)+':/vectors/new.json:ro','-v',str(OLD_VECTORS)+':/vectors/old.json:ro',
                       '-e','GOCACHE=/cache','-e','ZONEGO_PHYSICAL_ASSETS=/old','-e','ZONEGO_PHYSICAL_VECTORS=/vectors/old.json',
                       '-e','ZONEGO_PHYSICAL_FLAGS40_CGFS=/new','-e','ZONEGO_PHYSICAL_FLAGS40_VECTORS=/vectors/new.json',
                       '--entrypoint','go',compiler['image_id']]
    tests = run(test_base, ['test','./internal/geometry','-run','^TestPhysicalBlob','-count=1','-v'], 'physical-blob-tests')
    (run_out/'physical-blob-tests.stdout.log').write_bytes(tests)
    assert b'--- SKIP:' not in tests and b'--- PASS: TestPhysicalBlobFlags40FrozenPythonVectors' in tests and b'--- PASS: TestPhysicalBlobFrozenPythonVectors' in tests
    mounted = base + ['-v',str(NAV/'physical-assets')+':/existing:ro', '-v',str(EXPANDED)+':/new:ro', '-v',str(run_out)+':/out']
    compiled = run(mounted, [images['catalog']['image_id'],'--manifest','/out/inputs.json','--out','/out/models.pack'], 'compile-catalog')
    (run_out/'compiled.json').write_bytes(compiled)
    pack_sha = sha(run_out/'models.pack')
    # Fresh consumers get the pack and cell only; no CGF directory is mounted.
    consumers = base + ['-v',str(run_out)+':/out:ro','-v',str(CELL)+':/cell.dat:ro']
    loaded = run(consumers, [images['catalog']['image_id'],'--pack','/out/models.pack','--sha256',pack_sha], 'load-catalog')
    (run_out/'loaded.json').write_bytes(loaded)
    scene_args = [images['scene']['image_id'],'--cell','/cell.dat','--sha256',SHA,'--catalog','/out/models.pack','--catalog-sha256',pack_sha]
    for n in [1,2]:
        (run_out/('scene-'+str(n)+'.json')).write_bytes(run(consumers, scene_args, 'scene-'+str(n)))
    (run_out/'coverage-gate.json').write_bytes(run(consumers, scene_args+['--require-all-brush-models'], 'strict-coverage-gate', code=1))
    checked = json.loads(run(mounted+['--user','65532:65532','-v',str(CELL)+':/cell.dat:ro','-v',str(REPO/'Scripts')+':/scripts:ro',
                            '-e','PYTHONDONTWRITEBYTECODE=1'], [PYTHON,'python','/scripts/VerifyAa10ZoneGoAABBCatalog.py','--root','/out','--cell','/cell.dat'], 'complete-catalog-scene-comparison'))
    assert all(sha(type(CELL)(p)) == h for p,h in input_hashes.items()) and all(sha(REPO/n) == h for n,h in scripts.items())
    assert all(sha(REPO/n) == h for n,h in compiler['overlay_sha256'].items())
    proof = {'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
             'source_base_commit':compiler['source_commit'],'source_sha256':{**compiler['source_sha256'],**scripts},
             'source_context_bytes':compiler['context_bytes'],'context_sha256':compiler['context_sha256'],
             'image_ids':{k:v['image_id'] for k,v in images.items()},'input_sha256':input_hashes,
             'pack_sha256':pack_sha,'result':checked,'timings':timings,'optional_golden_corpora_skipped':False,
             'legacy_fixtures':3,'additional_CAABB_fixtures':4,'fresh_scene_processes':2,
             'strict_coverage_gate_preserved_complete_report':True,'fresh_consumers_CGF_mounts':0,
             'runtime_lifecycle_changed':False,'collision_queries_enabled':False,'functional_zone_memory_saving_measured':False}
    (run_out/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run_out.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps(checked, sort_keys=True))


if __name__ == '__main__':
    main()
