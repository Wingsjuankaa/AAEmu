"""Whole-module integration of the life-bound Direct profile; TCP is separate.

Historical TCP58 is not reused because the Hello/receiver sources changed.
Current real V1/V2 C# frontend and World-producer proofs remain explicit gates.
"""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoMeshRayIndexIntegrationProof import ROOT, main as run_index

OUT=ROOT/'artifacts/zonego/world-direct-integration-proof'
OVERLAYS=['AAEmu.ZoneGo/'+n for n in [
 'internal/aggro/world_direct_table_lab.go','internal/aggro/world_direct_table_lab_test.go',
 'internal/wire/go_actor_world_direct_lab.go','internal/wire/go_actor_world_direct_lab_test.go',
 'internal/wire/go_actor_protocol.go','internal/wire/go_actor_protocol_test.go','internal/wire/go_actor_profiles_test.go',
 'internal/entity/go_actor_session.go','internal/entity/go_world_direct_coordinator.go','internal/entity/go_world_direct_coordinator_test.go',
 'internal/actorpeer/session.go','internal/actorpeer/world_direct_test.go',
 'internal/lab/actor.go','internal/lab/actor_test.go','scripts/test.sh']]

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    method='Scripts/RunAa10ZoneGoWorldDirectIntegrationProof.py';initial=sha(REPO/method)
    baseline=run_index(output=OUT/'baseline',overlays=OVERLAYS,additional_methods=[method],
                       expected_fuzz_targets=78,reuse_tcp58=False)
    assert baseline['total_focal_tests_passed']==93 and baseline['registered_fuzz_targets']==78
    assert not baseline['TCP58_acceptance_reused']['acceptance_reused']
    run=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir()
    script=("set -eu\ngo version\n"
      "go test ./internal/wire -run '^(TestGoActorHelloProfiles|TestWorldDirectWire)' -count=1 -v\n"
      "go test ./internal/entity -run '^TestGoWorldDirectCoordinator' -count=1 -v\n"
      "go test ./internal/aggro -run '^TestWorldDirect' -count=1 -v\n"
      "go test ./internal/actorpeer -run '^TestRun' -count=1 -v\n"
      "go test ./internal/lab -run '^TestActorPeer' -count=1 -v\n"
      "go vet ./...\n")
    (run/'integration.sh').write_text(script,encoding='utf-8',newline='\n')
    cmd=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
      '--security-opt','no-new-privileges','--user','65532:65532','--cpus','2','--memory','1g',
      '--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m','-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2',
      '--entrypoint','sh',baseline['image_id'],'-c',script]
    r=subprocess.run(cmd,capture_output=True,timeout=180);log=r.stdout+r.stderr;(run/'integration.log').write_bytes(log)
    assert r.returncode==0,str(run/'integration.log')
    names=re.findall(rb'^--- PASS: (Test\w+)',log,re.M)
    assert len(names)==36 and b'--- SKIP:' not in log and b'go version go1.27.4 linux/amd64' in log
    assert sha(REPO/method)==initial and all(sha(REPO/n)==h for n,h in baseline['source_sha256'].items())
    proof={**baseline,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
      'historical_prior_increment_focal_tests':105,'baseline_focal_tests_passed':93,
      'profile_stage_focal_tests':36,'total_focal_tests_passed':129,
      'profile_stage_test_names':[n.decode() for n in names],
      'production_actor_V1_and_WorldDirect_V2_compiled':True,'world_signed_direct_table_applied_in_unit_and_peer_proof':True,
      'current_CSharp_or_Game_producer_proven_by_this_runner':False,'historical_TCP58_reused_as_current_acceptance':False,
      'default_legacy_worker_routing_changed':False,'ZoneLoaded_or_Native_AI_enabled':False,
      'functional_zone_memory_saving_measured':False,'full_goal_complete':False}
    (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n',encoding='utf-8')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(OUT).as_posix()},indent=2)+'\n',encoding='utf-8')
    print(json.dumps({k:proof[k] for k in ['succeeded','total_focal_tests_passed','registered_fuzz_targets']}));return proof

if __name__=='__main__':main()
