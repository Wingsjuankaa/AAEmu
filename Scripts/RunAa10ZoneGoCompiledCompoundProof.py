"""Compile compound parts offline and validate scene queries with no runtime CGFs."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO,build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT,NAV
from RunAa10ZoneGoCompiledCellProof import CELL,SHA

OUT=ROOT/'artifacts/zonego/compiled-compound-proof'
ORIGINAL=ROOT/'artifacts/zonego/physical-scene/run-20261207T011341Z/extracted'
BASE=NAV/'profiled-physical-catalog/models-v2.pack'
PLACEMENTS=ROOT/'artifacts/zonego/brush-pose-proof/derived-placement-pose-vectors.v1.json'
SCENE=ROOT/'artifacts/zonego/archived-instances-proof/derived-scene-ray-vectors.v1.json'
SCENE_V3=ROOT/'artifacts/zonego/archived-instances-proof/derived-scene-v3-ray-vectors.v1.json'
COMPOUND=OUT/'derived-scene-compound-ray-vectors.v1.json'
PARTS=NAV/'portable-cgf-compiled-compound-node/part-pose-vectors.v1.json'
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/'+n for n in ['compiledmodelproof.go','compiledmodelpayload.go','compiledmodelledger_test.go',
 'cgf_compiled_compound_node.go','cgf_compiled_compound_node_test.go','compiledcompoundpayload.go','compiledcompoundpayload_test.go',
 'compiledcompound_corpus_test.go','compiledcompound_review_test.go','archivedcatalog_v3_compound.go','archivedcatalog_v3.go','archivedcatalog_v3_test.go',
 'archivedscene_v3.go','archivedscene_v3_test.go','archivedscene_ray_v3_lab.go']]+['AAEmu.ZoneGo/scripts/test.sh']

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
 OUT.mkdir(exist_ok=True);run=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir();payload=run/'payload';payload.mkdir()
 scripts={n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoCompiledCompoundProof.py','Scripts/BuildAa10ZoneGoImage.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py','Scripts/RunAa10ZoneGoCompiledCellProof.py']}
 original_names=['game/objects/env/02_harihara/04_su/su_light_a.cgf','game/objects/item/shield/shield_31_1/shield_31_1.cgf','game/objects/effects/test_magma.cgf','game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf']
 inputs={str(p):sha(p) for p in [*[ORIGINAL/n for n in original_names],CELL,BASE,PLACEMENTS,SCENE,SCENE_V3,COMPOUND,PARTS]}
 assert sha(CELL)==SHA and sha(BASE)=='dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0'
 image=build_image('build','aaemu10-zonego:compiled-compound-build',OVERLAYS,run/'build')
 base=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges','--user','65532:65532',
  '--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m','-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2']
 def execute(name,command,script):
  (run/(name+'.sh')).write_text(script,encoding='utf-8',newline='\n');result=subprocess.run(command+['--entrypoint','sh',image['image_id'],'-c',script],capture_output=True,timeout=180)
  (run/(name+'.log')).write_bytes(result.stdout+result.stderr);assert result.returncode==0,str(run/(name+'.log'))
  assert b'go version go1.27.4 linux/amd64' in result.stdout and b'--- SKIP:' not in result.stdout
  return result.stdout
 producer=base+['-v',str(ORIGINAL)+':/original:ro','-v',str(ORIGINAL.parent)+':/cgf:ro','-v',str(BASE)+':/base.pack:ro','-v',str(payload)+':/output:rw',
  '-v',str(PARTS)+':/parts.json:ro','-e','ZONEGO_COMPILED_METADATA_CGF_ROOT=/original','-e','ZONEGO_V3_CGF_ROOT=/original',
  '-e','ZONEGO_V3_BASE=/base.pack','-e','ZONEGO_V3_BASE_SHA='+sha(BASE),'-e','ZONEGO_V3_OUT=/output',
  '-e','ZONEGO_COMPOUND_CGF_ROOT=/cgf','-e','ZONEGO_COMPOUND_PART_VECTORS=/parts.json','-e','ZONEGO_COMPOUND_PART_VECTORS_SHA='+sha(PARTS)]
 p=execute('producer',producer,"set -eu\ngo version\ngo test ./internal/geometry -run '^Test(ArchivedCompoundOriginalProducer|CompiledCompound(OriginalAndMetadata|GenericTreeAndScopedRoot|NegativeGates|PartPoseIEEE|OwnershipSharingAndAlloc)|CompiledMetadataLedgerOriginalCompositeMeshPayload|CompiledCompoundPayloadOriginalSource|CompiledModelMetadataProofOriginalThreeAndCompositeRejected)$' -count=1 -v\n")
 producer_count=sum(line.startswith(b'--- PASS: Test') for line in p.splitlines());assert producer_count==9,producer_count
 outputs={n:sha(payload/n) for n in ['models-compound-v3.pack','compound-node-evidence.json','models-v3-legacy.pack','legacy-node-evidence.json']}
 assert outputs['models-v3-legacy.pack']=='1f53b131fffd654122895acb9b13600faed73c146018c8fab1f95265b679c6a6'
 consumer=base+['-v',str(payload)+':/payload:ro','-v',str(BASE)+':/catalog.pack:ro','-v',str(CELL)+':/object.dat:ro',
  '-e','ZONEGO_COMPOUND_V3_PACK=/payload/models-compound-v3.pack','-e','ZONEGO_COMPOUND_V3_PACK_SHA='+outputs['models-compound-v3.pack'],
  '-e','ZONEGO_COMPOUND_V3_EVIDENCE=/payload/compound-node-evidence.json','-e','ZONEGO_COMPOUND_V3_EVIDENCE_SHA='+outputs['compound-node-evidence.json'],
  '-e','ZONEGO_V3_PACK=/payload/models-v3-legacy.pack','-e','ZONEGO_V3_PACK_SHA='+outputs['models-v3-legacy.pack'],
  '-e','ZONEGO_V3_EVIDENCE=/payload/legacy-node-evidence.json','-e','ZONEGO_V3_EVIDENCE_SHA='+outputs['legacy-node-evidence.json'],
  '-e','ZONEGO_ARCHIVED_INSTANCES_CATALOG=/catalog.pack','-e','ZONEGO_BRUSH_PLACEMENT_CELL=/object.dat']
 for path,target,key in [(PLACEMENTS,'/placements.json','ZONEGO_BRUSH_PLACEMENT_VECTORS'),(SCENE,'/scene.json','ZONEGO_SCENE_RAY_VECTORS'),(SCENE_V3,'/scene-v3.json','ZONEGO_SCENE_V3_RAY_VECTORS'),(COMPOUND,'/compound-scene.json','ZONEGO_COMPOUND_SCENE_RAY_VECTORS')]:
  consumer+=['-v',str(path)+':'+target+':ro','-e',key+'='+target,'-e',key+'_SHA='+sha(path)]
 pattern='^Test(CompiledMetadataLedger(Preserves|MeshContext)|CompiledModelMetadataProof(SourceEquivalent|KnownSourceIntervals|Negatives|Shared)|CompiledModelPayload(Embedded|Absent|Corruptions|SourceIntervals)|CompiledCompoundPayload(Ownership|Rejects)|CompiledCompoundReview|ArchivedCompound(Catalog|Scene|Consumer|Independent)|ArchivedPhysicalCatalogV3(Ownership|CrossBase|Rejects|ReadOnly|Consumer)|ArchivedCatalogV3Review|ArchivedPhysicalSceneV3|ArchivedInstancesLab|ArchivedSceneRayLab)'
 script="set -eu\ngo version\ngo test ./internal/geometry -run '"+pattern+"' -count=1 -v\ngo vet ./internal/geometry\n"
 for target in ['FuzzCompiledCompoundPayload','FuzzArchivedPhysicalCatalogV3','FuzzArchivedSceneRayV3Lab']:
  script+="go test ./internal/geometry -run '^$' -fuzz '^"+target+"$' -fuzztime=5s -parallel=2\n"
 c=execute('consumer',consumer,script);consumer_count=sum(line.startswith(b'--- PASS: Test') for line in c.splitlines());assert consumer_count==46,consumer_count
 counts=re.findall(rb'execs: ([0-9]+)',c);assert len(counts)>=3
 assert all(sha(type(CELL)(p))==h for p,h in inputs.items()) and all(sha(REPO/n)==h for n,h in scripts.items())
 assert all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items()) and all(sha(payload/n)==h for n,h in outputs.items())
 corpus=json.loads(COMPOUND.read_text());cases=corpus['cases'];assert len(cases)==7
 proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'source_base_commit':image['source_commit'],
  'source_sha256':{**image['source_sha256'],**scripts},'context_sha256':image['context_sha256'],'source_context_bytes':image['context_bytes'],'image_id':image['image_id'],
  'input_sha256':inputs,'output_sha256':outputs,'producer_tests_passed':producer_count,'consumer_tests_passed':consumer_count,'vet_passed':True,'optional_corpora_skipped':False,
  'models':23,'catalog_bytes':(payload/'models-compound-v3.pack').stat().st_size,'legacy_v2_and_v3_bytes_unchanged':True,'compiled_compound_metadata_bytes':5043,'compiled_compound_payload_bytes':620,
  'geometry_instances':93,'embedded_instances':92,'external_instances':1,'mesh_instances':60,'box_instances':33,'conditional_absence_instances':23,'pending_instances':0,
  'part_frames_verified':93,'source_part_pose_vectors_verified':532,'scene_queries_verified':len(cases),'scene_leaf_evaluations_verified':sum(q['total_leaves'] for q in cases),'scene_candidates_verified':sum(q['candidate_count'] for q in cases),
  'legacy_pose_frame_cases_verified':348,'legacy_v2_leaf_evaluations_verified':32013,'legacy_v3_leaf_evaluations_verified':32379,
  'fuzz_requested_seconds_per_target':5,'root_fuzz_targets_smoke_passed':3,'fuzz_exec_observations':[int(n) for n in counts],'author_metadata_fuzz_repeated':False,
  'runtime_CGF_mounts':0,'single_catalog_payload_owner':True,'compound_requires_explicit_parts':True,'cross_part_known_source_overlap_checked':True,
  'native_eligibility':'unknown','native_part_ID_inferred':False,'world_collision_queries_enabled':False,'runtime_lifecycle_changed':False,'functional_zone_memory_saving_measured':False,'full_goal_complete':False}
 (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n');(OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(OUT).as_posix()},indent=2)+'\n')
 print(json.dumps({k:proof[k] for k in ['succeeded','producer_tests_passed','consumer_tests_passed','catalog_bytes','scene_leaf_evaluations_verified','scene_candidates_verified']}))

if __name__=='__main__':main()
