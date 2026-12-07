"""Integrate reusable H4 NPC slot lifecycles and build the current production CLI."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoMeshRayIndexIntegrationProof import ROOT, main as run_index

OUT=ROOT/'artifacts/zonego/actor-lifecycle-integration-proof'
BASE='8a093922f232486e74bbaffad4494bf2117b6779'
OVERLAYS=['AAEmu.ZoneGo/'+n for n in [
 'internal/entity/go_npc_slots.go','internal/entity/go_actor_session.go',
 'internal/actorpeer/session.go','internal/lab/actor.go',
 'internal/entity/go_npc_slots_test.go','internal/actorpeer/npc_slots_test.go',
 'internal/lab/npc_slots_test.go']]
FACT_VECTOR=ROOT/'artifacts/zonego/world-threat-facts-lab/wire-vectors.json'
FACT_SHA='b01812c947e8c5f5e4b6d198cbd5b65d725632d65221736322bb08276c9f972c'
OBS_VECTOR=REPO/'AAEmu.ZoneGo/internal/wire/testdata/actor-observation-vectors.json'
OBS_SHA='928aa04eadef6d9d4e35ec86228be0f22b984fed7092c9993535638429d7f52b'
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    method='Scripts/RunAa10ZoneGoActorLifecycleIntegrationProof.py';initial=sha(REPO/method)
    assert sha(FACT_VECTOR)==FACT_SHA and sha(OBS_VECTOR)==OBS_SHA
    baseline=run_index(output=OUT/'baseline',overlays=OVERLAYS,additional_methods=[method],expected_fuzz_targets=81,reuse_tcp58=False)
    assert baseline['source_base_commit']==BASE
    assert baseline['total_focal_tests_passed']==93 and baseline['registered_fuzz_targets']==81
    assert not baseline['TCP58_acceptance_reused']['acceptance_reused']
    run=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir()
    # Preserve the complete compiler input manifest from the image actually used.
    manifest=dict(source_commit=BASE,source_sha256=baseline['source_sha256'],
                  own_overlays={n:baseline['source_sha256'][n] for n in OVERLAYS},image_id=baseline['image_id'])
    (run/'source-manifest.json').write_text(json.dumps(manifest,indent=2)+'\n',encoding='utf-8')
    script=("set -eu\ngo version\n"
      "go test ./internal/wire -run '^(TestGoActorHelloProfiles|TestWorldDirectWire|TestWorldThreatFacts|TestActorObservation)' -count=1 -v\n"
      "go test ./internal/entity -run '^(TestGoWorldDirectCoordinator|TestGoWorldThreatFacts|TestGoActorObservation|TestGoActorSummaryCounters|TestValidateThreatOwner|TestReusableNPCSlots)' -count=1 -v\n"
      "go test ./internal/aggro -run '^(TestWorldDirect|TestWorldThreatFacts)' -count=1 -v\n"
      "go test ./internal/actorpeer -run '^(TestRun|TestReusableNPCSlotsOption)' -count=1 -v\n"
      "go test ./internal/lab -run '^TestActorPeer' -count=1 -v\n"
      "go vet ./...\n"
      "go build -trimpath -o /out/zoneworker ./cmd/zoneworker\n"
      "sha256sum /out/zoneworker\n")
    (run/'integration.sh').write_text(script,encoding='utf-8',newline='\n')
    cmd=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
      '--security-opt','no-new-privileges','--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128',
      '--tmpfs','/tmp:rw,exec,nosuid,size=384m','-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2','-e','CGO_ENABLED=0','-e','GOTOOLCHAIN=local',
      '--mount','type=bind,source='+str(FACT_VECTOR)+',target=/inputs/world-threat-vectors.json,readonly',
      '--mount','type=bind,source='+str(run)+',target=/out',
      '-e','ZONEGO_WORLD_THREAT_FACTS_VECTORS=/inputs/world-threat-vectors.json',
      '--entrypoint','sh',baseline['image_id'],'-c',script]
    r=subprocess.run(cmd,capture_output=True,timeout=180);log=r.stdout+r.stderr;(run/'integration.log').write_bytes(log)
    assert r.returncode==0,str(run/'integration.log')
    names=re.findall(rb'^--- PASS: (Test\w+)',log,re.M)
    assert len(names)==71 and len(set(names))==71 and b'--- SKIP:' not in log
    assert b'go version go1.27.4 linux/amd64' in log
    assert sha(REPO/method)==initial and sha(FACT_VECTOR)==FACT_SHA and sha(OBS_VECTOR)==OBS_SHA
    assert all(sha(REPO/n)==h for n,h in baseline['source_sha256'].items())
    proof={**baseline,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
      'historical_prior_increment_focal_tests':159,'baseline_focal_tests_passed':93,
      'profile_stage_focal_tests':71,'total_focal_tests_passed':164,'profile_stage_test_names':[n.decode() for n in names],
      'mandatory_World_facts_vectors_SHA256':FACT_SHA,'mandatory_actor_observation_vectors_SHA256':OBS_SHA,
      'CLI_ELF_SHA256':sha(run/'zoneworker'),'exit_code':r.returncode,
      'constant_actor_summary_and_nil_observer_compiled':True,'reusable_NPC_slots_compiled':True,
      'CSharp_wire_Game_or_recorded_replay_proven_by_this_runner':False,
      'historical_TCP58_reused_as_current_acceptance':False,
      'fuzz_campaigns_or_benchmark_repeated_by_this_runner':False,
      'gameplay_or_wire_changed':False,'default_legacy_worker_routing_changed':False,
      'ZoneLoaded_or_Native_AI_enabled':False,'functional_zone_memory_saving_measured':False,'full_goal_complete':False}
    (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n',encoding='utf-8')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.name},indent=2)+'\n',encoding='utf-8')
    print(json.dumps({k:proof[k] for k in ['succeeded','total_focal_tests_passed','registered_fuzz_targets','CLI_ELF_SHA256']}));return proof

if __name__=='__main__':main()
