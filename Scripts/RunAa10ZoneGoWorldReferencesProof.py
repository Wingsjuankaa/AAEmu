"""Frozen module integration: variable placement references and scalar aggro.

Native geometry admission and complete AI remain outside these lab profiles.
Author fuzz evidence is reused rather than rerunning identical campaigns.
"""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledCompoundProof import ROOT,NAV,ORIGINAL,BASE,CELL,SHA,PLACEMENTS,SCENE,SCENE_V3,COMPOUND

OUT=ROOT/'artifacts/zonego/world-references-integration-proof'
PRIMITIVES=NAV/'physical-kind4-5-frontier'
WATER_VECTORS=NAV/'compiled-water-road-references/reference-vectors.v1.json'
AGGRO_VECTORS=ROOT/'artifacts/zonego/aggro-contract-frontier/mutation-v4/numeric-vectors.v4.json'
OVERLAYS=['AAEmu.ZoneGo/'+n for n in [
 'internal/geometry/compiledplacements.go','internal/geometry/compiledvegetation.go',
 'internal/geometry/compiledwaterroad.go','internal/geometry/compiledwaterroad_test.go',
 'cmd/zoneplacements/main.go','cmd/zoneplacements/main_test.go',
 'internal/aggro/components_lab.go','internal/aggro/components_lab_test.go','scripts/test.sh']]

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main(*, output=None, overlays=None, voxel_inputs=None, additional_methods=()):
 out=OUT if output is None else output
 out.mkdir(exist_ok=True);run=out/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir();payload=run/'payload';payload.mkdir()
 methods={n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoWorldReferencesProof.py','Scripts/BuildAa10ZoneGoImage.py',
  'Scripts/RunAa10ZoneGoCompiledCompoundProof.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py','Scripts/RunAa10ZoneGoCompiledCellProof.py',*additional_methods]}
 original_names=['game/objects/env/02_harihara/04_su/su_light_a.cgf','game/objects/item/shield/shield_31_1/shield_31_1.cgf',
  'game/objects/effects/test_magma.cgf','game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf']
 inputs={str(p):sha(p) for p in [*[ORIGINAL/n for n in original_names],BASE,CELL,PLACEMENTS,SCENE,SCENE_V3,COMPOUND,
  PRIMITIVES/'kind4.blob',PRIMITIVES/'kind5.blob',PRIMITIVES/'raw-stream-vectors.v1.json',WATER_VECTORS,AGGRO_VECTORS,
  *(voxel_inputs.values() if voxel_inputs else [])]}
 assert sha(CELL)==SHA and sha(BASE)=='dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0'
 assert sha(WATER_VECTORS)=='a092e4b54fd09700a89f72d703ee25e49c758ebf60b07c7d3e5253ba8aafbe72'
 assert sha(AGGRO_VECTORS)=='bc8c0d8a6c3613474ed592881969ee5bacd4da011fd40a9ca5ba84a53f2d08b7'
 image=build_image('build','aaemu10-zonego:world-references-build',OVERLAYS if overlays is None else overlays,run/'build')
 base=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges',
  '--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m',
  '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2']
 def execute(name,command,script):
  (run/(name+'.sh')).write_text(script,encoding='utf-8',newline='\n')
  result=subprocess.run(command+['--entrypoint','sh',image['image_id'],'-c',script],capture_output=True,timeout=180)
  output=result.stdout+result.stderr;(run/(name+'.log')).write_bytes(output)
  assert result.returncode==0,str(run/(name+'.log'))
  assert b'go version go1.27.4 linux/amd64' in output and b'--- SKIP:' not in output
  return output
 producer=base+['-v',str(PRIMITIVES)+':/primitive:ro','-v',str(ORIGINAL)+':/original:ro','-v',str(BASE)+':/base.pack:ro',
  '-v',str(payload)+':/output:rw','-e','ZONEGO_SIMPLE_ROOT=/primitive','-e','ZONEGO_SIMPLE_VECTORS=/primitive/raw-stream-vectors.v1.json',
  '-e','ZONEGO_SIMPLE_VECTORS_SHA='+sha(PRIMITIVES/'raw-stream-vectors.v1.json'),'-e','ZONEGO_SIMPLE_OUT=/output',
  '-e','ZONEGO_V3_CGF_ROOT=/original','-e','ZONEGO_V3_BASE=/base.pack','-e','ZONEGO_V3_BASE_SHA='+sha(BASE),'-e','ZONEGO_V3_OUT=/output']
 p=execute('producer',producer,"set -eu\ngo version\ngo test ./internal/geometry -run '^Test(PhysicalSimple(Raw|Truncation|Owned|Frozen).*|CompiledSimple(Payload|Catalog).*|CompiledSimpleOfflineProducer|ArchivedCompoundOriginalProducer)$' -count=1 -v\n")
 producer_tests=re.findall(rb'^--- PASS: (Test\w+)',p,re.M);assert len(producer_tests)==10,producer_tests
 outputs={n:sha(payload/n) for n in ['kind4.pack','kind5.pack','hybrid-evidence.json','models-compound-v3.pack',
  'compound-node-evidence.json','models-v3-legacy.pack','legacy-node-evidence.json']}
 assert outputs['models-v3-legacy.pack']=='1f53b131fffd654122895acb9b13600faed73c146018c8fab1f95265b679c6a6'
 assert outputs['models-compound-v3.pack']=='e32c72312772dfefcabb00f61a0643f7bc4a9094bce8c929d13e5ab827c310ef'
 consumer=base+['-v',str(payload)+':/payload:ro','-v',str(CELL)+':/object.dat:ro','-v',str(BASE)+':/catalog.pack:ro',
  '-v',str(WATER_VECTORS)+':/water-vectors.json:ro','-e','ZONEGO_WATER_ROAD_VECTORS=/water-vectors.json',
  '-e','ZONEGO_WATER_ROAD_VECTORS_SHA='+sha(WATER_VECTORS),'-v',str(AGGRO_VECTORS)+':/aggro-vectors.json:ro',
  '-e','ZONEGO_AGGRO_COMPONENT_VECTORS=/aggro-vectors.json','-e','ZONEGO_SIMPLE_PACK_ROOT=/payload',
  '-e','ZONEGO_SIMPLE_EVIDENCE_SHA='+outputs['hybrid-evidence.json'],
  '-e','ZONEGO_COMPOUND_V3_PACK=/payload/models-compound-v3.pack','-e','ZONEGO_COMPOUND_V3_PACK_SHA='+outputs['models-compound-v3.pack'],
  '-e','ZONEGO_COMPOUND_V3_EVIDENCE=/payload/compound-node-evidence.json','-e','ZONEGO_COMPOUND_V3_EVIDENCE_SHA='+outputs['compound-node-evidence.json'],
  '-e','ZONEGO_V3_PACK=/payload/models-v3-legacy.pack','-e','ZONEGO_V3_PACK_SHA='+outputs['models-v3-legacy.pack'],
  '-e','ZONEGO_V3_EVIDENCE=/payload/legacy-node-evidence.json','-e','ZONEGO_V3_EVIDENCE_SHA='+outputs['legacy-node-evidence.json'],
  '-e','ZONEGO_ARCHIVED_INSTANCES_CATALOG=/catalog.pack','-e','ZONEGO_BRUSH_PLACEMENT_CELL=/object.dat']
 for path,target,key in [(PLACEMENTS,'/placements.json','ZONEGO_BRUSH_PLACEMENT_VECTORS'),(SCENE,'/scene.json','ZONEGO_SCENE_RAY_VECTORS'),
  (SCENE_V3,'/scene-v3.json','ZONEGO_SCENE_V3_RAY_VECTORS'),(COMPOUND,'/compound-scene.json','ZONEGO_COMPOUND_SCENE_RAY_VECTORS')]:
  consumer+=['-v',str(path)+':'+target+':ro','-e',key+'='+target,'-e',key+'_SHA='+sha(path)]
 if voxel_inputs:
  assert set(voxel_inputs)=={'boundary','original'}
  consumer+=['-v',str(voxel_inputs['boundary'])+':/voxel-boundary.json:ro','-e','ZONEGO_VOXEL_BOUNDARY_VECTORS=/voxel-boundary.json',
   '-v',str(voxel_inputs['original'])+':/voxel-original.json:ro','-e','ZONEGO_VOXEL_ORIGINAL_VECTORS=/voxel-original.json']
 extra_pattern='CompiledVoxelCloud.*|' if voxel_inputs else ''
 cli_pattern='^Test(Voxel|ReferenceProjection)' if voxel_inputs else '^TestReferenceProjection'
 c=execute('consumer',consumer,"set -eu\ngo version\ngo test ./internal/geometry -run '^Test("+extra_pattern+"CompiledWaterRoad.*|CompiledSimpleConsumerWithoutCGF|PhysicalSimpleReview.*|ArchivedCompound(ConsumerWithoutCGF|IndependentSceneCorpus)|ArchivedPhysicalCatalogV3ConsumerWithoutCGF|ArchivedPhysicalSceneV3.*|ArchivedInstancesLab.*|ArchivedSceneRayLab.*)$' -count=1 -v\ngo test ./internal/aggro -run '^TestTransferComponentsRNELab' -count=1 -v\ngo test ./cmd/zoneplacements -run '"+cli_pattern+"' -count=1 -v\ngo vet ./...\n")
 consumer_tests=re.findall(rb'^--- PASS: (Test\w+)',c,re.M);assert len(consumer_tests)==(39 if voxel_inputs else 32),consumer_tests
 assert all(sha(type(BASE)(path))==h for path,h in inputs.items()) and all(sha(REPO/n)==h for n,h in methods.items())
 assert all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items()) and all(sha(payload/n)==h for n,h in outputs.items())
 proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'source_base_commit':image['source_commit'],
  'source_sha256':{**image['source_sha256'],**methods},'source_context_bytes':image['context_bytes'],'context_sha256':image['context_sha256'],
  'image_id':image['image_id'],'input_sha256':inputs,'output_sha256':outputs,'producer_tests_passed':10,'consumer_tests_passed':len(consumer_tests),
  'vet_passed':True,'optional_corpora_skipped':False,'water_road_original_records':12,'water_road_original_point_triplets':270,
  'raw_record_index_bytes_each':8,'expanded_point_arrays_in_loader':False,'CLI_scratch_bytes':32768,
  'aggro_scalar_independent_RNE_vectors':50,'aggro_full_table_or_World_applied':False,'native_MXCSR_observed':False,
  'legacy_V2_V3_and_compound_pack_bytes_unchanged':True,'legacy_compound_scene_leaf_evaluations':75579,
  'runtime_CGF_mounts':0,'author_fuzz_repeated':False,'registered_fuzz_targets':len(set(re.findall(r'Fuzz\w+',(REPO/'AAEmu.ZoneGo/scripts/test.sh').read_text()))),
  'world_collision_queries_enabled':False,'runtime_lifecycle_changed':False,
  'functional_zone_memory_saving_measured':False,'full_goal_complete':False}
 if voxel_inputs:proof.update(voxel_skip_archive_profile=True,voxel_active_loader_equivalence_proven=False,voxel_geometry_queries_enabled=False,
  voxel_boundary_vectors_verified=28,cloud_original_vectors_verified=2,voxel_dense_headers_expanded=False,body_views_share_cell_owner=True,voxel_iterator_avoids_repeated_extent_scan=True)
 (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n',encoding='utf-8')
 (out/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(out).as_posix()},indent=2)+'\n',encoding='utf-8')
 print(json.dumps({k:proof[k] for k in ['succeeded','producer_tests_passed','consumer_tests_passed','registered_fuzz_targets']}))
 return proof

if __name__=='__main__':main()
