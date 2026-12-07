"""Validate the paired single-owner profile and build its exact Linux CLI.

The original C# factory/TCP proof remains a separate, frozen integration stage.
This runner registers fuzz coverage without repeating author campaigns.
"""
from __future__ import annotations
import datetime as dt
import argparse
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoMeshRayIndexIntegrationProof import ROOT, main as run_index

OUT = ROOT / 'artifacts/zonego/zone-runtime-integration-proof'
BASE = '588611394e804e9129caec41e650f3dbdb62117a'
OVERLAYS = ['AAEmu.ZoneGo/' + n for n in [
    'internal/actorpeer/session.go', 'internal/actorpeer/engine.go',
    'internal/actorpeer/engine_test.go', 'internal/entity/go_actor_pending_birth.go',
    'internal/runtimeowner/owner.go', 'internal/runtimeowner/owner_test.go',
    'internal/lab/runtime.go', 'internal/lab/runtime_config.go',
    'internal/lab/runtime_test.go', 'cmd/zoneworker/main.go',
    'cmd/zoneworker/runtime_control_linux.go', 'cmd/zoneworker/runtime_control_other.go',
    'cmd/zoneworker/runtime_control_linux_test.go', 'scripts/test.sh']]
NEW_TEST_FILES = ['internal/actorpeer/engine_test.go',
                  'internal/runtimeowner/owner_test.go', 'internal/lab/runtime_test.go',
                  'cmd/zoneworker/runtime_control_linux_test.go']
FACT_VECTOR = ROOT / 'artifacts/zonego/world-threat-facts-lab/wire-vectors.json'
FACT_SHA = 'b01812c947e8c5f5e4b6d198cbd5b65d725632d65221736322bb08276c9f972c'
OBS_VECTOR = REPO / 'AAEmu.ZoneGo/internal/wire/testdata/actor-observation-vectors.json'
OBS_SHA = '928aa04eadef6d9d4e35ec86228be0f22b984fed7092c9993535638429d7f52b'


def sha(path): return hashlib.sha256(path.read_bytes()).hexdigest()


def main(*, resume_baseline=False):
    OUT.mkdir(exist_ok=True)
    method = 'Scripts/RunAa10ZoneGoRuntimeOwnerIntegrationProof.py'
    initial = sha(REPO / method)
    assert sha(FACT_VECTOR) == FACT_SHA and sha(OBS_VECTOR) == OBS_SHA
    names = []
    for path in NEW_TEST_FILES:
        names.extend(re.findall(r'^func (Test\w+)\(t \*testing.T\)',
            (REPO / 'AAEmu.ZoneGo' / path).read_text(encoding='utf-8'), re.M))
    assert len(names) == 13 and len(set(names)) == 13
    reused = None
    if resume_baseline:
        baseline_path = OUT / 'baseline/proof-latest.json'
        baseline = json.loads(baseline_path.read_text(encoding='utf-8'))
        assert baseline['succeeded']
        # Only this host orchestrator changed after the completed baseline.
        # Its change fixes manifest bookkeeping, not compiler or test inputs.
        assert all(sha(REPO / p) == h for p,h in baseline['source_sha256'].items() if p != method)
        assert all(sha(ROOT / 'artifacts/zonego' / p) == v['sha256'] for p,v in baseline['mandatory_index_inputs'].items())
        reused = dict(path=str(baseline_path.relative_to(ROOT)), sha256=sha(baseline_path),
            prior_host_method_sha256=baseline['source_sha256'][method],
            reason='Completed 93-test baseline reused after host-only overlay-manifest bookkeeping correction; compiler inputs unchanged.')
        baseline['source_sha256'][method] = initial
    else:
        baseline = run_index(output=OUT / 'baseline', overlays=OVERLAYS,
                             additional_methods=[method], expected_fuzz_targets=82, reuse_tcp58=False)
    assert baseline['source_base_commit'] == BASE
    assert baseline['total_focal_tests_passed'] == 93
    assert baseline['registered_fuzz_targets'] == 82
    assert not baseline['TCP58_acceptance_reused']['acceptance_reused']
    run = OUT / dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run.mkdir()
    manifest = dict(source_commit=BASE, source_sha256=baseline['source_sha256'],
                    own_overlays={n: sha(REPO / n) for n in OVERLAYS},
                    image_id=baseline['image_id'])
    (run / 'source-manifest.json').write_text(json.dumps(manifest, indent=2) + '\n', encoding='utf-8')
    script = ("set -eu\ngo version\nsha256sum /inputs/fuzz-registry.sh\n"
        "go test ./internal/wire -run '^(TestGoActorHelloProfiles|TestWorldDirectWire|TestWorldThreatFacts|TestActorObservation)' -count=1 -v\n"
        "go test ./internal/entity -run '^(TestGoWorldDirectCoordinator|TestGoWorldThreatFacts|TestGoActorObservation|TestGoActorSummaryCounters|TestValidateThreatOwner|TestReusableNPCSlots)' -count=1 -v\n"
        "go test ./internal/aggro -run '^(TestWorldDirect|TestWorldThreatFacts)' -count=1 -v\n"
        "go test ./internal/actorpeer -run '^(TestRun|TestReusableNPCSlotsOption)' -count=1 -v\n"
        "go test ./internal/lab -run '^TestActorPeer' -count=1 -v\n")
    for package, path in [('internal/actorpeer', NEW_TEST_FILES[0]), ('internal/runtimeowner', NEW_TEST_FILES[1]), ('internal/lab', NEW_TEST_FILES[2]), ('cmd/zoneworker', NEW_TEST_FILES[3])]:
        selected = re.findall(r'^func (Test\w+)\(t \*testing.T\)', (REPO / 'AAEmu.ZoneGo' / path).read_text(encoding='utf-8'), re.M)
        script += "go test ./" + package + " -run '^(" + '|'.join(selected) + ")$' -count=1 -v\n"
    script += "go vet ./...\ngo build -trimpath -o /out/zoneworker ./cmd/zoneworker\nsha256sum /out/zoneworker\n"
    (run / 'integration.sh').write_text(script, encoding='utf-8', newline='\n')
    command = ['docker', 'run', '--rm', '--pull', 'never', '--network', 'none', '--read-only', '--cap-drop', 'ALL',
        '--security-opt', 'no-new-privileges', '--user', '65532:65532', '--cpus', '2', '--memory', '1g', '--pids-limit', '128',
        '--tmpfs', '/tmp:rw,exec,nosuid,size=384m', '-e', 'GOCACHE=/tmp/cache', '-e', 'GOMAXPROCS=2', '-e', 'CGO_ENABLED=0', '-e', 'GOTOOLCHAIN=local',
        '--mount', 'type=bind,source=' + str(FACT_VECTOR) + ',target=/inputs/world-threat-vectors.json,readonly',
        '--mount', 'type=bind,source=' + str(REPO / 'AAEmu.ZoneGo/scripts/test.sh') + ',target=/inputs/fuzz-registry.sh,readonly',
        '--mount', 'type=bind,source=' + str(run) + ',target=/out',
        '-e', 'ZONEGO_WORLD_THREAT_FACTS_VECTORS=/inputs/world-threat-vectors.json',
        '--entrypoint', 'sh', baseline['image_id'], '-c', script]
    started = dt.datetime.now(dt.timezone.utc).isoformat()
    result = subprocess.run(command, capture_output=True, timeout=180)
    log = result.stdout + result.stderr
    (run / 'integration.log').write_bytes(log)
    assert result.returncode == 0, str(run / 'integration.log')
    passed = re.findall(rb'^--- PASS: (Test\w+)', log, re.M)
    assert len(passed) == 84 and len(set(passed)) == 84 and b'--- SKIP:' not in log
    assert all(n.encode() in passed for n in names)
    assert sha(REPO / 'AAEmu.ZoneGo/scripts/test.sh').encode() + b'  /inputs/fuzz-registry.sh' in log
    assert b'go version go1.27.4 linux/amd64' in log
    assert sha(REPO / method) == initial and sha(FACT_VECTOR) == FACT_SHA and sha(OBS_VECTOR) == OBS_SHA
    assert all(sha(REPO / n) == h for n, h in baseline['source_sha256'].items())
    proof = {**baseline, 'integration_started_utc': started,
        'completed_utc': dt.datetime.now(dt.timezone.utc).isoformat(),
        'historical_prior_increment_focal_tests': 164, 'baseline_focal_tests_passed': 93,
        'profile_stage_focal_tests': 84, 'total_focal_tests_passed': 177,
        'profile_stage_test_names': [n.decode() for n in passed], 'new_profile_test_names': names,
        'completed_baseline_reused': reused, 'non_compiler_overlay_hashes': {'AAEmu.ZoneGo/scripts/test.sh': sha(REPO / 'AAEmu.ZoneGo/scripts/test.sh')},
        'mandatory_World_facts_vectors_SHA256': FACT_SHA, 'mandatory_actor_observation_vectors_SHA256': OBS_SHA,
        'CLI_ELF_SHA256': sha(run / 'zoneworker'), 'exit_code': result.returncode,
        'single_runtime_owner_compiled': True, 'paired_TCP_IO_and_trusted_control_barrier_tested': True,
        'reusable_NPC_slots_compiled': True,
        'CSharp_original_factory_or_real_World_scheduler_proven_by_this_runner': False,
        'historical_TCP58_or_SDK65_reused_as_current_acceptance': False,
        'fuzz_campaigns_or_benchmark_repeated_by_this_runner': False,
        'default_legacy_worker_routing_changed': False,
        'ZoneLoaded_or_Native_AI_enabled': False, 'functional_zone_memory_saving_measured': False, 'full_goal_complete': False}
    (run / 'proof.json').write_text(json.dumps(proof, indent=2) + '\n', encoding='utf-8')
    (OUT / 'proof-latest.json').write_text(json.dumps({**proof, 'run_relative': run.name}, indent=2) + '\n', encoding='utf-8')
    print(json.dumps({k: proof[k] for k in ['succeeded', 'total_focal_tests_passed', 'registered_fuzz_targets', 'CLI_ELF_SHA256']}))
    return proof


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--resume-baseline', action='store_true')
    main(resume_baseline=parser.parse_args().resume_baseline)
