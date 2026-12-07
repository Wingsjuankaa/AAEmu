"""Whole-module H3 integration; real Game/World TCP acceptance stays separate."""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoMeshRayIndexIntegrationProof import ROOT, main as run_index

OUT=ROOT/'artifacts/zonego/world-threat-facts-integration-proof'
OVERLAYS=['AAEmu.ZoneGo/'+n for n in [
 'internal/wire/go_actor_protocol.go','internal/wire/go_actor_protocol_test.go','internal/wire/go_actor_profiles_test.go',
 'internal/entity/go_actor_session.go','internal/entity/go_world_direct_coordinator.go','internal/entity/go_world_direct_coordinator_test.go',
 'internal/entity/go_world_threat_facts_coordinator.go','internal/entity/go_world_threat_facts_coordinator_test.go',
 'internal/wire/world_threat_facts_lab.go','internal/wire/world_threat_facts_lab_test.go',
 'internal/aggro/world_threat_facts_lab.go','internal/aggro/world_threat_facts_lab_test.go',
 'internal/actorpeer/session.go','internal/actorpeer/world_threat_facts_test.go',
 'internal/lab/actor.go','internal/lab/actor_test.go','scripts/test.sh']]
VECTOR=ROOT/'artifacts/zonego/world-threat-facts-lab/wire-vectors.json'
VECTOR_SHA='b01812c947e8c5f5e4b6d198cbd5b65d725632d65221736322bb08276c9f972c'
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    method='Scripts/RunAa10ZoneGoWorldThreatFactsIntegrationProof.py';initial=sha(REPO/method)
    assert sha(VECTOR)==VECTOR_SHA
    baseline=run_index(output=OUT/'baseline',overlays=OVERLAYS,additional_methods=[method],
                       expected_fuzz_targets=80,reuse_tcp58=False)
    assert baseline['total_focal_tests_passed']==93 and baseline['registered_fuzz_targets']==80
    assert not baseline['TCP58_acceptance_reused']['acceptance_reused']
    run=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir()
    script=("set -eu\ngo version\n"
      "go test ./internal/wire -run '^(TestGoActorHelloProfiles|TestWorldDirectWire|TestWorldThreatFacts)' -count=1 -v\n"
      "go test ./internal/entity -run '^(TestGoWorldDirectCoordinator|TestGoWorldThreatFacts)' -count=1 -v\n"
      "go test ./internal/aggro -run '^(TestWorldDirect|TestWorldThreatFacts)' -count=1 -v\n"
      "go test ./internal/actorpeer -run '^TestRun' -count=1 -v\n"
      "go test ./internal/lab -run '^TestActorPeer' -count=1 -v\n"
      "go vet ./...\n")
    (run/'integration.sh').write_text(script,encoding='utf-8',newline='\n')
    cmd=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
      '--security-opt','no-new-privileges','--user','65532:65532','--cpus','2','--memory','1g',
      '--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m','-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2',
      '--mount','type=bind,source='+str(VECTOR)+',target=/inputs/world-threat-vectors.json,readonly',
      '-e','ZONEGO_WORLD_THREAT_FACTS_VECTORS=/inputs/world-threat-vectors.json',
      '--entrypoint','sh',baseline['image_id'],'-c',script]
    r=subprocess.run(cmd,capture_output=True,timeout=180);log=r.stdout+r.stderr;(run/'integration.log').write_bytes(log)
    assert r.returncode==0,str(run/'integration.log')
    names=re.findall(rb'^--- PASS: (Test\w+)',log,re.M)
    assert len(names)==51 and len(set(names))==51 and b'--- SKIP:' not in log
    assert b'go version go1.27.4 linux/amd64' in log
    assert sha(REPO/method)==initial and sha(VECTOR)==VECTOR_SHA
    assert all(sha(REPO/n)==h for n,h in baseline['source_sha256'].items())
    proof={**baseline,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
      'historical_prior_increment_focal_tests':129,'baseline_focal_tests_passed':93,
      'profile_stage_focal_tests':51,'total_focal_tests_passed':144,
      'profile_stage_test_names':[n.decode() for n in names],
      'mandatory_World_facts_vectors_SHA256':VECTOR_SHA,
      'production_actor_V1_Direct_V2_World_facts_H3_compiled':True,
      'World_canonical_absolute_components_applied_in_Go':True,
      'current_Game_outbox_or_CSharp_H3_peer_proven_by_this_runner':False,
      'historical_TCP58_reused_as_current_acceptance':False,
      'default_legacy_worker_routing_changed':False,'ZoneLoaded_or_Native_AI_enabled':False,
      'functional_zone_memory_saving_measured':False,'full_goal_complete':False}
    (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n',encoding='utf-8')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(OUT).as_posix()},indent=2)+'\n',encoding='utf-8')
    print(json.dumps({k:proof[k] for k in ['succeeded','total_focal_tests_passed','registered_fuzz_targets']}));return proof

if __name__=='__main__':main()
