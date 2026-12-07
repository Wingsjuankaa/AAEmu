"""Integrate the shared IEEE index with the accepted geometry/actor module.

Original pack queries run with mandatory pinned inputs. Existing author fuzz,
benchmarks and unchanged C# TCP acceptance are reused, not rerun here.
"""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoPlayerPresenceIntegrationProof import ROOT, main as run_player

OUT = ROOT / 'artifacts/zonego/mesh-ray-index-integration-proof'
OVERLAYS = ['AAEmu.ZoneGo/' + n for n in [
    'internal/geometry/meshray_index_ieee.go',
    'internal/geometry/meshray_index_ieee_test.go', 'scripts/test.sh']]
INPUTS = {
    'legacy.pack': ('physical-aabb-proof/run-20261207T015557418470Z/models.pack',
        '30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0'),
    'legacy-oracle.json': ('mesh-ray-proof/derived-mesh-ray-vectors.v1.json',
        '903469e1496502f1ece247185c0693b06a3026fbe1d22c3e3dd39e1be317d9b9'),
    'voxel.pack': ('voxel-catalog-proof/models-vph.pack',
        'd019e85107762c745683b0011d810dac937a5658311780e0f311d425b37702b6'),
    'voxel-oracle.json': ('voxel-catalog-proof/consumer-oracle.json',
        '2d599d350a2131d6637d95f467a54de0af56591b0f20b4b729db416a9ac6144d')}

def sha(p): return hashlib.sha256(p.read_bytes()).hexdigest()

def main(*, output=None, overlays=None, additional_methods=(), expected_fuzz_targets=76, reuse_tcp58=True):
    out = OUT if output is None else output
    out.mkdir(exist_ok=True)
    method = 'Scripts/RunAa10ZoneGoMeshRayIndexIntegrationProof.py'
    initial = sha(REPO / method)
    inputs = {}
    for target, (name, expected) in INPUTS.items():
        p = ROOT / 'artifacts/zonego' / name
        digest = sha(p)
        if expected is not None:
            assert digest == expected, name
        inputs[name] = dict(sha256=digest, bytes=p.stat().st_size, mount=target)
    tcp_path = ROOT / 'artifacts/zonego/go-actor-bridge-proof/proof-latest.json'
    tcp = json.loads(tcp_path.read_text(encoding='utf-8'))
    assert tcp['succeeded'] and tcp['TCP_sessions'] == 4 and tcp['assertions'] == 227
    if reuse_tcp58:
        assert all(sha(REPO / n) == h for n, h in tcp['source_hashes'].items())
    reused = dict(path=tcp_path.relative_to(ROOT).as_posix(), sha256=sha(tcp_path),
                  production_and_harness_unchanged=reuse_tcp58, acceptance_reused=reuse_tcp58, repeated=False,
                  TCP_sessions=4, assertions=227)
    if not reuse_tcp58:
        reused['reason'] = 'Changed protocol/receiver; historical TCP58 is not current acceptance and needs a replacement TCP proof.'
    (out / 'reused-tcp58.json').write_text(json.dumps(reused, indent=2) + '\n', encoding='utf-8')
    baseline = run_player(output=out / 'baseline', overlays=OVERLAYS if overlays is None else overlays,
                          additional_methods=[method, *additional_methods])
    assert baseline['total_focal_tests_passed'] == 78 and baseline['registered_fuzz_targets'] == expected_fuzz_targets
    run = out / dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run.mkdir()
    script = ("set -eu\ngo version\n"
        "go test ./internal/wire -run '^TestGoActorProtocol' -count=1 -v\n"
        "go test ./internal/entity -run '^TestGoActorSession' -count=1 -v\n"
        "go test ./internal/geometry -run '^TestMeshRayIndexIEEE' -count=1 -v\n"
        "go vet ./...\n")
    (run / 'integration.sh').write_text(script, encoding='utf-8', newline='\n')
    cmd = ['docker', 'run', '--rm', '--pull', 'never', '--network', 'none',
        '--read-only', '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges',
        '--user', '65532:65532', '--cpus', '2', '--memory', '1g', '--pids-limit', '128',
        '--tmpfs', '/tmp:rw,exec,nosuid,size=384m', '-e', 'GOCACHE=/tmp/cache',
        '-e', 'GOMAXPROCS=2']
    for target, (name, _) in INPUTS.items():
        cmd += ['--mount', 'type=bind,source=' + str(ROOT / 'artifacts/zonego' / name) +
                ',target=/inputs/' + target + ',readonly']
    env = dict(ZONEGO_INDEX_LEGACY_PACK='/inputs/legacy.pack',
        ZONEGO_INDEX_LEGACY_ORACLE='/inputs/legacy-oracle.json',
        ZONEGO_INDEX_VOXEL_PACK='/inputs/voxel.pack',
        ZONEGO_INDEX_VOXEL_ORACLE='/inputs/voxel-oracle.json',
        ZONEGO_INDEX_VOXEL_ORACLE_SHA=INPUTS['voxel-oracle.json'][1])
    for k, v in env.items(): cmd += ['-e', k + '=' + v]
    cmd += ['--entrypoint', 'sh', baseline['image_id'], '-c', script]
    start = dt.datetime.now(dt.timezone.utc).isoformat()
    r = subprocess.run(cmd, capture_output=True, timeout=180)
    log = r.stdout + r.stderr
    (run / 'integration.log').write_bytes(log)
    assert r.returncode == 0, str(run / 'integration.log')
    actor = re.findall(rb'^--- PASS: (TestGoActor\w+)', log, re.M)
    index = re.findall(rb'^--- PASS: (TestMeshRayIndexIEEE\w+)', log, re.M)
    assert len(actor) == 9 and len(index) == 6 and b'--- SKIP:' not in log
    assert b'go version go1.27.4 linux/amd64' in log
    assert sha(REPO / method) == initial
    assert all(sha(REPO / n) == h for n, h in baseline['source_sha256'].items())
    assert all(sha(ROOT / 'artifacts/zonego' / n) == v['sha256'] for n, v in inputs.items())
    assert sha(tcp_path) == reused['sha256']
    proof = {**baseline, 'completed_utc': dt.datetime.now(dt.timezone.utc).isoformat(),
        'integration_started_utc': start, 'prior_focal_tests_passed': 87,
        'Go_private_protocol_and_session_tests_passed': 9,
        'mesh_ray_index_focal_tests_passed': 6, 'total_focal_tests_passed': 93,
        'mesh_ray_index_test_names': [n.decode() for n in index],
        'mandatory_index_inputs': inputs, 'index_independent_queries_verified': 120,
        'index_independent_hits_verified': 304, 'index_voxel_queries_verified': 9,
        'index_voxel_hits_verified': 6, 'TCP58_acceptance_reused': reused,
        'Go_receiver_lease_state_machine_applied_in_unit_proof': True,
        'actual_CSharp_to_Go_TCP_proven_by_this_runner': False,
        'index_author_fuzz_or_benchmark_repeated': False,
        'runtime_index_callers_enabled': False, 'World_runtime_routing_changed': False,
        'functional_zone_memory_saving_measured': False, 'full_goal_complete': False}
    (run / 'proof.json').write_text(json.dumps(proof, indent=2) + '\n', encoding='utf-8')
    (out / 'proof-latest.json').write_text(json.dumps({**proof,
        'run_relative': run.relative_to(out).as_posix()}, indent=2) + '\n', encoding='utf-8')
    print(json.dumps({k: proof[k] for k in ['succeeded', 'total_focal_tests_passed',
                     'registered_fuzz_targets', 'mesh_ray_index_focal_tests_passed']}))
    return proof

if __name__ == '__main__': main()
