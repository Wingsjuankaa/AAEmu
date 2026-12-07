"""Frozen module regressions plus private actor protocol/receiver tests."""
from __future__ import annotations
import datetime as dt,json,re,subprocess,hashlib
from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoPlayerPresenceIntegrationProof import ROOT,main as run_player

OUT=ROOT/'artifacts/zonego/go-actor-session-integration-proof'
OVERLAYS=['AAEmu.ZoneGo/'+n for n in ['internal/wire/go_actor_protocol.go','internal/wire/go_actor_protocol_test.go',
 'internal/wire/testdata/go-actor-protocol-fixtures.json','internal/entity/go_actor_session.go',
 'internal/entity/go_actor_session_test.go','internal/entity/registry.go','scripts/test.sh']]

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def main():
    OUT.mkdir(exist_ok=True)
    method='Scripts/RunAa10ZoneGoActorSessionIntegrationProof.py';initial=sha(REPO/method)
    baseline=run_player(output=OUT/'baseline',overlays=OVERLAYS,additional_methods=[method])
    assert baseline['total_focal_tests_passed']==78 and baseline['registered_fuzz_targets']==75
    run=OUT/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir()
    script="set -eu\ngo version\ngo test ./internal/wire -run '^TestGoActorProtocol' -count=1 -v\ngo test ./internal/entity -run '^TestGoActorSession' -count=1 -v\ngo vet ./...\n"
    (run/'session.sh').write_text(script,encoding='utf-8',newline='\n')
    cmd=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges',
         '--user','65532:65532','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m',
         '-e','GOCACHE=/tmp/cache','-e','GOMAXPROCS=2','--entrypoint','sh',baseline['image_id'],'-c',script]
    r=subprocess.run(cmd,capture_output=True,timeout=180);log=r.stdout+r.stderr;(run/'session.log').write_bytes(log)
    assert r.returncode==0,str(run/'session.log')
    names=re.findall(rb'^--- PASS: (TestGoActor\w+)',log,re.M)
    assert len(names)==9 and b'--- SKIP:' not in log and b'go version go1.27.4 linux/amd64' in log
    assert sha(REPO/method)==initial and all(sha(REPO/n)==h for n,h in baseline['source_sha256'].items())
    proof={**baseline,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'prior_focal_tests_passed':78,
           'Go_private_protocol_and_session_tests_passed':9,'total_focal_tests_passed':87,
           'Go_receiver_lease_state_machine_applied_in_unit_proof':True,
           'actual_CSharp_to_Go_TCP_proven_by_this_runner':False,
           'World_runtime_routing_changed':False,'full_goal_complete':False}
    (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n',encoding='utf-8')
    (OUT/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(OUT).as_posix()},indent=2)+'\n',encoding='utf-8')
    print(json.dumps({k:proof[k] for k in ['succeeded','total_focal_tests_passed','registered_fuzz_targets']}));return proof
if __name__=='__main__':main()
