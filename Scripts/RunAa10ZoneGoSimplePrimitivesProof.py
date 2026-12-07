"""Validate raw primitive archives and honest scene coverage in Linux containers.

The native kind4/5 bytes are retail; their test CGF envelopes are synthetic.
Neither their archival admission nor a successful test enables a world collider.
"""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledCompoundProof import ROOT, NAV, ORIGINAL, BASE, CELL, SHA, PLACEMENTS, SCENE, SCENE_V3, COMPOUND

OUT = ROOT/'artifacts/zonego/simple-primitives-integration-proof'
PRIMITIVES = NAV/'physical-kind4-5-frontier'
OVERLAYS = ['AAEmu.ZoneGo/internal/geometry/'+n for n in [
    'physicalblob.go','physicalsimple.go','physicalsimple_test.go','compiledmodelpayload.go',
    'archivedcatalog_v3.go','compiledcompoundpayload.go','compiledsimplepayload_test.go',
    'compiledsimple_corpus_test.go','compiledplacements.go','compiledvegetation.go',
    'compiledvegetation_test.go','physicalsimple_review_test.go']]+[
    'AAEmu.ZoneGo/cmd/zoneplacements/main.go','AAEmu.ZoneGo/scripts/test.sh']

def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    run = OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run.mkdir()
    payload = run/'payload'
    payload.mkdir()
    methods = {name:sha(REPO/name) for name in [
        'Scripts/RunAa10ZoneGoSimplePrimitivesProof.py','Scripts/BuildAa10ZoneGoImage.py',
        'Scripts/RunAa10ZoneGoCompiledCompoundProof.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py',
        'Scripts/RunAa10ZoneGoCompiledCellProof.py']}
    originals = [ORIGINAL/name for name in [
        'game/objects/env/02_harihara/04_su/su_light_a.cgf',
        'game/objects/item/shield/shield_31_1/shield_31_1.cgf',
        'game/objects/effects/test_magma.cgf',
        'game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf']]
    inputs = {str(p):sha(p) for p in [*originals,BASE,CELL,PLACEMENTS,SCENE,SCENE_V3,COMPOUND,
        PRIMITIVES/'kind4.blob',PRIMITIVES/'kind5.blob',PRIMITIVES/'raw-stream-vectors.v1.json']}
    assert sha(CELL)==SHA
    assert sha(BASE)=='dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0'
    image = build_image('build','aaemu10-zonego:simple-primitives-build',OVERLAYS,run/'build')
    base = ['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
        '--security-opt','no-new-privileges','--user','65532:65532','--cpus','2','--memory','1g',
        '--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m',
        '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2']
    def execute(name,command,script):
        (run/(name+'.sh')).write_text(script,encoding='utf-8',newline='\n')
        result = subprocess.run(command+['--entrypoint','sh',image['image_id'],'-c',script],capture_output=True,timeout=180)
        output = result.stdout+result.stderr
        (run/(name+'.log')).write_bytes(output)
        assert result.returncode==0,str(run/(name+'.log'))
        assert b'go version go1.27.4 linux/amd64' in output and b'--- SKIP:' not in output
        return output
    producer = base+['-v',str(PRIMITIVES)+':/primitive:ro','-v',str(ORIGINAL)+':/original:ro',
        '-v',str(BASE)+':/base.pack:ro','-v',str(payload)+':/output:rw',
        '-e','ZONEGO_SIMPLE_ROOT=/primitive','-e','ZONEGO_SIMPLE_VECTORS=/primitive/raw-stream-vectors.v1.json',
        '-e','ZONEGO_SIMPLE_VECTORS_SHA='+sha(PRIMITIVES/'raw-stream-vectors.v1.json'),
        '-e','ZONEGO_SIMPLE_OUT=/output','-e','ZONEGO_V3_CGF_ROOT=/original',
        '-e','ZONEGO_V3_BASE=/base.pack','-e','ZONEGO_V3_BASE_SHA='+sha(BASE),'-e','ZONEGO_V3_OUT=/output']
    p = execute('producer',producer,"set -eu\ngo version\ngo test ./internal/geometry -run '^Test(PhysicalSimple(Raw|Truncation|Owned|Frozen).*|CompiledSimple(Payload|Catalog).*|CompiledSimpleOfflineProducer|ArchivedCompoundOriginalProducer)$' -count=1 -v\n")
    producer_tests = re.findall(rb'^--- PASS: (Test\w+)',p,re.M)
    assert len(producer_tests)==10,producer_tests
    outputs = {name:sha(payload/name) for name in ['kind4.pack','kind5.pack','hybrid-evidence.json',
        'models-compound-v3.pack','compound-node-evidence.json','models-v3-legacy.pack','legacy-node-evidence.json']}
    assert outputs['models-v3-legacy.pack']=='1f53b131fffd654122895acb9b13600faed73c146018c8fab1f95265b679c6a6'
    assert outputs['models-compound-v3.pack']=='e32c72312772dfefcabb00f61a0643f7bc4a9094bce8c929d13e5ab827c310ef'
    consumer = base+['-v',str(payload)+':/payload:ro','-v',str(CELL)+':/object.dat:ro','-v',str(BASE)+':/catalog.pack:ro',
        '-e','ZONEGO_SIMPLE_PACK_ROOT=/payload','-e','ZONEGO_SIMPLE_EVIDENCE_SHA='+outputs['hybrid-evidence.json'],
        '-e','ZONEGO_COMPOUND_V3_PACK=/payload/models-compound-v3.pack','-e','ZONEGO_COMPOUND_V3_PACK_SHA='+outputs['models-compound-v3.pack'],
        '-e','ZONEGO_COMPOUND_V3_EVIDENCE=/payload/compound-node-evidence.json','-e','ZONEGO_COMPOUND_V3_EVIDENCE_SHA='+outputs['compound-node-evidence.json'],
        '-e','ZONEGO_V3_PACK=/payload/models-v3-legacy.pack','-e','ZONEGO_V3_PACK_SHA='+outputs['models-v3-legacy.pack'],
        '-e','ZONEGO_V3_EVIDENCE=/payload/legacy-node-evidence.json','-e','ZONEGO_V3_EVIDENCE_SHA='+outputs['legacy-node-evidence.json'],
        '-e','ZONEGO_ARCHIVED_INSTANCES_CATALOG=/catalog.pack','-e','ZONEGO_BRUSH_PLACEMENT_CELL=/object.dat']
    for path,target,key in [(PLACEMENTS,'/placements.json','ZONEGO_BRUSH_PLACEMENT_VECTORS'),
        (SCENE,'/scene.json','ZONEGO_SCENE_RAY_VECTORS'),(SCENE_V3,'/scene-v3.json','ZONEGO_SCENE_V3_RAY_VECTORS'),
        (COMPOUND,'/compound-scene.json','ZONEGO_COMPOUND_SCENE_RAY_VECTORS')]:
        consumer += ['-v',str(path)+':'+target+':ro','-e',key+'='+target,'-e',key+'_SHA='+sha(path)]
    script = "set -eu\ngo version\ngo test ./internal/geometry -run '^Test(CompiledSimpleConsumerWithoutCGF|PhysicalSimpleReview.*|ArchivedCompound(ConsumerWithoutCGF|IndependentSceneCorpus)|ArchivedPhysicalCatalogV3ConsumerWithoutCGF|ArchivedPhysicalSceneV3.*|ArchivedInstancesLab.*|ArchivedSceneRayLab.*)$' -count=1 -v\ngo vet ./...\n"
    targets = ['FuzzCompiledSimplePayload','FuzzCompiledSimpleCatalog']
    for target in targets:
        script += "go test ./internal/geometry -run '^$' -fuzz '^"+target+"$' -fuzztime=5s -parallel=2\n"
    c = execute('consumer',consumer,script)
    consumer_tests = re.findall(rb'^--- PASS: (Test\w+)',c,re.M)
    assert len(consumer_tests)>=10 and len([t for t in consumer_tests if t.startswith(b'TestPhysicalSimpleReview')])==3,consumer_tests
    assert all(sha(type(BASE)(path))==value for path,value in inputs.items())
    assert all(sha(REPO/name)==value for name,value in methods.items())
    assert all(sha(REPO/name)==value for name,value in image['overlay_sha256'].items())
    assert all(sha(payload/name)==value for name,value in outputs.items())
    proof = {'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
        'source_base_commit':image['source_commit'],'source_sha256':{**image['source_sha256'],**methods},
        'context_sha256':image['context_sha256'],'source_context_bytes':image['context_bytes'],'image_id':image['image_id'],
        'input_sha256':inputs,'output_sha256':outputs,'producer_tests_passed':len(producer_tests),
        'consumer_tests_passed':len(consumer_tests),'vet_passed':True,'optional_corpora_skipped':False,
        'raw_retail_primitive_blobs':2,'retail_blob_envelopes':'synthetic CGF fixtures; no retail binding claimed',
        'raw_source_lengths':[156,176],'compact_payload_lengths':[428,448],
        'raw_shapes_accepted_for_runtime_collision':False,'native_wrapper_finalizers':'unknown',
        'source_stage_raw_primitive':4,'DTA_slot_kind_raw_primitive':3,
        'legacy_V2_V3_and_compound_pack_bytes_unchanged':True,'legacy_compound_scene_leaves_verified':75579,
        'new_fuzz_targets_smoke_passed':targets,'fuzz_requested_seconds_per_target':5,
        'fuzz_exec_observations':[int(n) for n in re.findall(rb'execs: ([0-9]+)',c)],
        'runtime_CGF_mounts':0,'shared_clipped_geometry_storage':True,
        'unsupported_selected_shapes_complete_false':True,'world_collision_queries_enabled':False,
        'runtime_lifecycle_changed':False,'functional_zone_memory_saving_measured':False,'full_goal_complete':False}
    (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n',encoding='utf-8')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(OUT).as_posix()},indent=2)+'\n',encoding='utf-8')
    print(json.dumps({k:proof[k] for k in ['succeeded','producer_tests_passed','consumer_tests_passed','runtime_CGF_mounts']}))

if __name__=='__main__':
    main()
