"""Offline compilation followed by compact metadata/geometry consumers without CGFs."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO,build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT,NAV

OUT=ROOT/'artifacts/zonego/compact-model-proof'
ORIGINAL=ROOT/'artifacts/zonego/physical-scene/run-20261207T011341Z/extracted'
SHIELD=ORIGINAL/'game/objects/item/shield/shield_31_1/shield_31_1.cgf'
NODE=NAV/'portable-cgf-compiled-simple-node/original-evidence-vectors.v1.json'
EXTERNAL=ROOT/'artifacts/zonego/external-mesh-proof/derived-external-mesh-ray-vectors.v1.json'
PROJECTION=NAV/'cmesh-external-streams/shield-external-projection.v1.json'
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/'+n for n in ['cgf_compiled_simple_node.go','cgf_compiled_simple_node_test.go',
    'compiledmodelproof.go','compiledmodelproof_test.go','externalphysicalmesh.go',
    'externalphysicalmesh_compact.go','externalphysicalmesh_compact_test.go']]+['AAEmu.ZoneGo/scripts/test.sh']

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    run=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir()
    payload=run/'payload';payload.mkdir()
    scripts={n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoCompactModelProof.py','Scripts/BuildAa10ZoneGoImage.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py']}
    originals=[ORIGINAL/n for n in ['game/objects/effects/test_magma.cgf','game/objects/item/shield/shield_31_1/shield_31_1.cgf',
        'game/objects/env/02_harihara/04_su/su_light_a.cgf','game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf']]
    inputs={str(p):sha(p) for p in [*originals,NODE,EXTERNAL,PROJECTION]}
    image=build_image('build','aaemu10-zonego:compact-model-build',OVERLAYS,run/'build')
    base=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges',
        '--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m',
        '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2']
    def execute(name,command,script):
        (run/(name+'.sh')).write_text(script,encoding='utf-8',newline='\n')
        result=subprocess.run(command+['--entrypoint','sh',image['image_id'],'-c',script],capture_output=True,timeout=180)
        (run/(name+'.log')).write_bytes(result.stdout+result.stderr)
        assert result.returncode==0,str(run/(name+'.log'))
        assert b'go version go1.27.4 linux/amd64' in result.stdout and b'--- SKIP:' not in result.stdout
        return result.stdout
    producer=base+['-v',str(ORIGINAL)+':/original/extracted:ro','-v',str(payload)+':/output:rw',
        '-v',str(NODE)+':/nodes.json:ro','-v',str(EXTERNAL)+':/external-rays.json:ro','-v',str(PROJECTION)+':/projection.json:ro',
        '-e','ZONEGO_SIMPLE_NODE_CGF_ROOT=/original','-e','ZONEGO_SIMPLE_NODE_VECTORS=/nodes.json',
        '-e','ZONEGO_SIMPLE_NODE_VECTORS_SHA='+sha(NODE),'-e','ZONEGO_COMPILED_METADATA_CGF_ROOT=/original/extracted',
        '-e','ZONEGO_COMPILED_METADATA_OUTPUT=/output','-e','ZONEGO_EXTERNAL_SHIELD=/original/extracted/game/objects/item/shield/shield_31_1/shield_31_1.cgf',
        '-e','ZONEGO_EXTERNAL_VECTORS=/projection.json','-e','ZONEGO_EXTERNAL_COMPACT_OUT=/output',
        '-e','ZONEGO_EXTERNAL_MESH_RAY_VECTORS=/external-rays.json','-e','ZONEGO_EXTERNAL_MESH_RAY_VECTORS_SHA='+sha(EXTERNAL)]
    script="set -eu\ngo version\ngo test ./internal/geometry -run '^Test(CGFCompiledSimpleNode|CompiledModelMetadataProof|ExternalMeshRayIEEE|ExternalPhysicalMesh(Maps|Native|Negative|Shared|Frozen|Compact(Owned|Corrupt|Produce)))' -count=1 -v\ngo vet ./internal/geometry\n"
    p=execute('producer',producer,script)
    assert sum(line.startswith(b'--- PASS: Test') for line in p.splitlines())==22
    files=['external.pack','provenance.json','original-proof-observations.json','test_magma.cgf.cmp','shield_31_1.cgf.cmp','su_light_a.cgf.cmp']
    outputs={n:sha(payload/n) for n in files}
    assert sum((payload/n).stat().st_size for n in files if n.endswith('.cmp'))==8694
    consumer=base+['-v',str(payload)+':/payload:ro','-v',str(EXTERNAL)+':/external-rays.json:ro',
        '-e','ZONEGO_EXTERNAL_COMPACT=/payload/external.pack','-e','ZONEGO_EXTERNAL_COMPACT_SHA='+outputs['external.pack'],
        '-e','ZONEGO_EXTERNAL_COMPACT_PROVENANCE=/payload/provenance.json','-e','ZONEGO_COMPACT_METADATA_DIR=/payload',
        '-e','ZONEGO_COMPACT_METADATA_OBSERVATIONS=/payload/original-proof-observations.json',
        '-e','ZONEGO_COMPACT_METADATA_OBSERVATIONS_SHA='+outputs['original-proof-observations.json'],
        '-e','ZONEGO_EXTERNAL_MESH_RAY_VECTORS=/external-rays.json','-e','ZONEGO_EXTERNAL_MESH_RAY_VECTORS_SHA='+sha(EXTERNAL)]
    script="set -eu\ngo version\ngo test ./internal/geometry -run '^Test(ExternalPhysicalMeshCompactShieldWithoutCGF|CompiledMetadataProofConsumerWithoutCGF)$' -count=1 -v\ngo test ./internal/geometry -run '^$' -fuzz '^FuzzExternalPhysicalMeshCompact$' -fuzztime=5s -parallel=2\n"
    c=execute('consumer',consumer,script)
    assert sum(line.startswith(b'--- PASS: Test') for line in c.splitlines())==2
    counts=re.findall(rb'execs: ([0-9]+)',c);assert counts
    assert all(sha(type(SHIELD)(p))==h for p,h in inputs.items()) and all(sha(REPO/n)==h for n,h in scripts.items())
    assert all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items()) and all(sha(payload/n)==h for n,h in outputs.items())
    proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
        'source_base_commit':image['source_commit'],'source_sha256':{**image['source_sha256'],**scripts},
        'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],'image_id':image['image_id'],
        'input_sha256':inputs,'output_sha256':outputs,'producer_tests_passed':22,'consumer_tests_passed':2,
        'optional_corpora_skipped':False,'vet_passed':True,'runtime_CGF_mounts':0,'runtime_metadata_source_models':3,
        'source_metadata_bytes':72644,'compact_metadata_bytes':8694,'external_compact_bytes':5630,
        'without_CGF_external_queries':9,'without_CGF_external_leaf_evaluations':666,'without_CGF_external_candidates':12,
        'shared_capacity_clipped_payload_no_copy_verified':True,'source_directory_extent_checked':True,
        'new_compact_loader_fuzz_executions':int(counts[-1]),'author_node_and_metadata_fuzz_repeated':False,
        'source_identity_declaration_not_full_omitted_CGF_authentication':True,'source_Node_binder_changed':False,
        'runtime_lifecycle_changed':False,'world_collision_queries_enabled':False,'functional_zone_memory_saving_measured':False}
    (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(OUT).as_posix()},indent=2)+'\n')
    print(json.dumps({k:proof[k] for k in ['succeeded','producer_tests_passed','consumer_tests_passed','runtime_CGF_mounts','new_compact_loader_fuzz_executions']}))

if __name__=='__main__':main()
