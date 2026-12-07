"""Compile V3 offline, then validate shared scene queries without original CGFs."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO,build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT,NAV
from RunAa10ZoneGoCompiledCellProof import CELL,SHA

OUT=ROOT/'artifacts/zonego/archived-catalog-v3-proof'
ORIGINAL=ROOT/'artifacts/zonego/physical-scene/run-20261207T011341Z/extracted'
BASE=NAV/'profiled-physical-catalog/models-v2.pack'
PLACEMENTS=ROOT/'artifacts/zonego/brush-pose-proof/derived-placement-pose-vectors.v1.json'
SCENE=ROOT/'artifacts/zonego/archived-instances-proof/derived-scene-ray-vectors.v1.json'
SCENE_V3=ROOT/'artifacts/zonego/archived-instances-proof/derived-scene-v3-ray-vectors.v1.json'
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/'+n for n in ['cgfprofiled.go','compiledsimplenogeometry.go','compiledsimplenogeometry_test.go',
 'compiledmodelpayload.go','compiledmodelpayload_test.go','archivedcatalog_v3.go','archivedcatalog_v3_test.go','archivedcatalog_v3_review_test.go',
 'archivedinstances_lab.go','archivedscene_v3.go','archivedscene_v3_test.go','archivedscene_v3_corpus_test.go','archivedscene_ray_v3_lab.go']]+['AAEmu.ZoneGo/scripts/test.sh']

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
 OUT.mkdir(exist_ok=True);run=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir();payload=run/'payload';payload.mkdir()
 scripts={n:sha(REPO/n) for n in ['Scripts/RunAa10ZoneGoArchivedCatalogV3Proof.py','Scripts/BuildAa10ZoneGoImage.py','Scripts/RunAa10ZoneGoCompiledAssetsProof.py','Scripts/RunAa10ZoneGoCompiledCellProof.py']}
 originals=[ORIGINAL/n for n in ['game/objects/env/02_harihara/04_su/su_light_a.cgf','game/objects/item/shield/shield_31_1/shield_31_1.cgf','game/objects/effects/test_magma.cgf']]
 inputs={str(p):sha(p) for p in [*originals,CELL,BASE,PLACEMENTS,SCENE,SCENE_V3]}
 assert sha(CELL)==SHA and sha(BASE)=='dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0'
 image=build_image('build','aaemu10-zonego:archived-catalog-v3-build',OVERLAYS,run/'build')
 command=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges',
  '--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m','-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2']
 def execute(name,cmd,script):
  (run/(name+'.sh')).write_text(script,encoding='utf-8',newline='\n')
  result=subprocess.run(cmd+['--entrypoint','sh',image['image_id'],'-c',script],capture_output=True,timeout=180)
  (run/(name+'.log')).write_bytes(result.stdout+result.stderr)
  assert result.returncode==0,str(run/(name+'.log'))
  assert b'go version go1.27.4 linux/amd64' in result.stdout and b'--- SKIP:' not in result.stdout
  return result.stdout
 producer=command+['-v',str(ORIGINAL)+':/original:ro','-v',str(BASE)+':/base.pack:ro','-v',str(payload)+':/output:rw',
  '-e','ZONEGO_V3_CGF_ROOT=/original','-e','ZONEGO_V3_BASE=/base.pack','-e','ZONEGO_V3_BASE_SHA='+sha(BASE),'-e','ZONEGO_V3_OUT=/output']
 produced=execute('producer',producer,"set -eu\ngo version\ngo test ./internal/geometry -run '^TestArchivedPhysicalCatalogV3OriginalProducer$' -count=1 -v\n")
 assert sum(line.startswith(b'--- PASS: Test') for line in produced.splitlines())==1
 outputs={n:sha(payload/n) for n in ['models-v3.pack','node-evidence.json']}
 consumer=command+['-v',str(payload)+':/payload:ro','-v',str(BASE)+':/catalog.pack:ro','-v',str(CELL)+':/object.dat:ro',
  '-e','ZONEGO_V3_PACK=/payload/models-v3.pack','-e','ZONEGO_V3_PACK_SHA='+outputs['models-v3.pack'],
  '-e','ZONEGO_V3_EVIDENCE=/payload/node-evidence.json','-e','ZONEGO_V3_EVIDENCE_SHA='+outputs['node-evidence.json'],
  '-e','ZONEGO_ARCHIVED_INSTANCES_CATALOG=/catalog.pack','-e','ZONEGO_BRUSH_PLACEMENT_CELL=/object.dat']
 for path,target,key in [(PLACEMENTS,'/placements.json','ZONEGO_BRUSH_PLACEMENT_VECTORS'),(SCENE,'/scene.json','ZONEGO_SCENE_RAY_VECTORS'),(SCENE_V3,'/scene-v3.json','ZONEGO_SCENE_V3_RAY_VECTORS')]:
  consumer+=['-v',str(path)+':'+target+':ro','-e',key+'='+target,'-e',key+'_SHA='+sha(path)]
 script="set -eu\ngo version\ngo test ./internal/geometry -run '^Test(ArchivedPhysicalCatalogV3(Ownership|CrossBase|Rejects|ReadOnly|Consumer)|ArchivedCatalogV3Review|ArchivedPhysicalSceneV3|ArchivedInstancesLab|ArchivedSceneRayLab)' -count=1 -v\ngo vet ./internal/geometry\ngo test ./internal/geometry -run '^$' -fuzz '^FuzzArchivedPhysicalCatalogV3$' -fuzztime=5s -parallel=2\ngo test ./internal/geometry -run '^$' -fuzz '^FuzzArchivedSceneRayV3Lab$' -fuzztime=5s -parallel=2\n"
 result=execute('consumer',consumer,script)
 focused=sum(line.startswith(b'--- PASS: Test') for line in result.splitlines());assert focused==24,focused
 counts=re.findall(rb'execs: ([0-9]+)',result);assert len(counts)>=2
 assert all(sha(type(CELL)(p))==h for p,h in inputs.items()) and all(sha(REPO/n)==h for n,h in scripts.items())
 assert all(sha(REPO/n)==h for n,h in image['overlay_sha256'].items()) and all(sha(payload/n)==h for n,h in outputs.items())
 corpus=json.loads(SCENE_V3.read_text());cases=corpus['cases']
 proof={'succeeded':True,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'source_base_commit':image['source_commit'],
  'source_sha256':{**image['source_sha256'],**scripts},'context_sha256':image['context_sha256'],'source_context_bytes':image['context_bytes'],'image_id':image['image_id'],
  'input_sha256':inputs,'output_sha256':outputs,'producer_tests_passed':1,'consumer_tests_passed':focused,'vet_passed':True,'optional_corpora_skipped':False,
  'models':22,'embedded_base_v2_unchanged':True,'catalog_bytes':(payload/'models-v3.pack').stat().st_size,
  'geometry_instances':89,'embedded_instances':88,'external_instances':1,'mesh_instances':60,'box_instances':29,'conditional_absence_instances':23,'pending_instances':4,
  'scene_queries_verified':len(cases),'scene_leaf_evaluations_verified':sum(c['total_leaves'] for c in cases),'scene_candidates_verified':sum(c['candidate_count'] for c in cases),
  'legacy_queries_verified':3,'legacy_leaf_evaluations_verified':32013,'legacy_candidates_verified':15,'legacy_pose_frame_cases_verified':348,
  'fuzz_requested_seconds_per_target':5,'root_fuzz_targets_smoke_passed':2,'fuzz_exec_observations':[int(n) for n in counts],
  'new_helpers_author_fuzz_repeated':False,'runtime_CGF_mounts':0,'single_catalog_payload_owner':True,'source_metadata_and_geometry_aliases_shared':True,
  'external_source_stage':'PostRenderUnknown','native_eligibility':'unknown','world_collision_queries_enabled':False,'runtime_lifecycle_changed':False,
  'full_functional_zone_memory_saving_measured':False,'full_goal_complete':False}
 (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n');(OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(OUT).as_posix()},indent=2)+'\n')
 print(json.dumps({k:proof[k] for k in ['succeeded','producer_tests_passed','consumer_tests_passed','catalog_bytes','scene_leaf_evaluations_verified','scene_candidates_verified']}))

if __name__=='__main__':main()
