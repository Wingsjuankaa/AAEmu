"""Compile the production actor peer/worker with the accepted whole Go module.

This runner does not start the C# frontend; its actual TCP proof is separate.
"""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoMeshRayIndexIntegrationProof import ROOT, main as run_index

OUT = ROOT / 'artifacts/zonego/actor-peer-integration-proof'
OVERLAYS = ['AAEmu.ZoneGo/' + n for n in [
    'internal/actorpeer/session.go', 'internal/actorpeer/session_test.go',
    'internal/lab/actor.go', 'internal/lab/actor_test.go', 'cmd/zoneworker/main.go']]

def sha(p): return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    OUT.mkdir(exist_ok=True)
    method = 'Scripts/RunAa10ZoneGoActorPeerIntegrationProof.py'
    initial = sha(REPO / method)
    baseline = run_index(output=OUT / 'baseline', overlays=OVERLAYS,
                         additional_methods=[method])
    assert baseline['total_focal_tests_passed'] == 93 and baseline['registered_fuzz_targets'] == 76
    run = OUT / dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run.mkdir()
    script = ("set -eu\ngo version\n"
        "go test ./internal/actorpeer -run '^TestRun' -count=1 -v\n"
        "go test ./internal/lab -run '^TestActorPeer' -count=1 -v\n"
        "go vet ./...\n")
    (run / 'integration.sh').write_text(script, encoding='utf-8', newline='\n')
    cmd = ['docker', 'run', '--rm', '--pull', 'never', '--network', 'none',
        '--read-only', '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges',
        '--user', '65532:65532', '--cpus', '2', '--memory', '1g', '--pids-limit', '128',
        '--tmpfs', '/tmp:rw,exec,nosuid,size=384m', '-e', 'GOCACHE=/tmp/cache',
        '-e', 'GOMAXPROCS=2', '--entrypoint', 'sh', baseline['image_id'], '-c', script]
    r = subprocess.run(cmd, capture_output=True, timeout=180)
    log = r.stdout + r.stderr
    (run / 'integration.log').write_bytes(log)
    assert r.returncode == 0, str(run / 'integration.log')
    names = re.findall(rb'^--- PASS: ((?:TestRun|TestActorPeer)\w+)', log, re.M)
    assert len(names) == 12 and b'--- SKIP:' not in log
    assert b'go version go1.27.4 linux/amd64' in log
    assert sha(REPO / method) == initial
    assert all(sha(REPO / n) == h for n, h in baseline['source_sha256'].items())
    proof = {**baseline, 'completed_utc': dt.datetime.now(dt.timezone.utc).isoformat(),
        'prior_focal_tests_passed': 93, 'actor_peer_and_worker_tests_passed': 12,
        'total_focal_tests_passed': 105, 'actor_peer_test_names': [n.decode() for n in names],
        'production_actor_peer_and_CLI_compiled': True,
        'actual_CSharp_frontend_proven_by_this_runner': False,
        'default_legacy_worker_routing_changed': False,
        'runtime_lifecycle_changed': False, 'functional_zone_memory_saving_measured': False,
        'full_goal_complete': False}
    (run / 'proof.json').write_text(json.dumps(proof, indent=2) + '\n', encoding='utf-8')
    (OUT / 'proof-latest.json').write_text(json.dumps({**proof,
        'run_relative': run.relative_to(OUT).as_posix()}, indent=2) + '\n', encoding='utf-8')
    print(json.dumps({k: proof[k] for k in ['succeeded', 'total_focal_tests_passed',
                     'registered_fuzz_targets', 'actor_peer_and_worker_tests_passed']}))
    return proof

if __name__ == '__main__': main()
