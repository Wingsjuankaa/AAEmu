"""Frozen integration of voxel archive geometry and Physics matrix conversion.

The original scene producer/consumer proof remains a separate stage. No native
World is started and author fuzz campaigns are not repeated by this runner.
"""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoWorldReferencesProof import ROOT, NAV, main as run_profile

OUT = ROOT / 'artifacts/zonego/voxel-physical-integration-proof'
NEW_GEOMETRY = [
    'physicalblob.go', 'physicalvoxelmesh.go', 'physicalvoxelmesh_test.go',
    'physical_matrix_pose_ieee.go', 'physical_matrix_pose_ieee_test.go',
    'compiledvoxelpose_ieee.go', 'compiledvoxelpose_ieee_test.go',
    'voxelcgf_lab.go', 'voxelcgf_lab_test.go',
    'voxelphysical_lab.go', 'voxelphysical_lab_test.go',
]
OVERLAYS = ['AAEmu.ZoneGo/internal/geometry/' + n for n in NEW_GEOMETRY] + ['AAEmu.ZoneGo/scripts/test.sh']


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main(*, output=None, overlays=None, new_geometry=None, additional_methods=()):
    out = OUT if output is None else output
    out.mkdir(exist_ok=True)
    method = 'Scripts/RunAa10ZoneGoVoxelPhysicalIntegrationProof.py'
    initial_method = sha(REPO / method)
    matrix = NAV / 'voxel-matrix-and-flags-frontier/matrix-adapter-vectors.v1.json'
    # The exact original-derived oracle is also pinned by the Go test itself.
    matrix_sha = sha(matrix)
    baseline = run_profile(output=out / 'legacy', overlays=OVERLAYS if overlays is None else overlays, voxel_inputs={
        'boundary': NAV / 'compiled-placement-type6-14-frontier/static-boundary-vectors.v1.json',
        'original': NAV / 'compiled-placement-type6-14-frontier/original-record-vectors.v1.json',
    }, additional_methods=[method, *additional_methods])
    names = []
    for name in NEW_GEOMETRY if new_geometry is None else new_geometry:
        if name.endswith('_test.go'):
            names.extend(re.findall(r'^func (Test\w+)\(t \*testing.T\)',
                                    (REPO / 'AAEmu.ZoneGo/internal/geometry' / name).read_text(encoding='utf-8'), re.M))
    # The all419 original sealed-cell proof exercises this optional corpus
    # separately. This stage has no retail cell/CGF mount or hidden skip.
    names.remove('TestVoxelBlockCGFRetailSealedCellCorpus')
    assert names and len(names) == len(set(names))
    pattern = '^(' + '|'.join(names) + ')$'
    run = out / dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run.mkdir()
    script = 'set -eu\ngo version\ngo test ./internal/geometry -run ' + repr(pattern) + ' -count=1 -v\ngo vet ./...\n'
    (run / 'numeric-and-archive.sh').write_text(script, encoding='utf-8', newline='\n')
    command = ['docker', 'run', '--rm', '--pull', 'never', '--network', 'none', '--read-only',
               '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges', '--user', '65532:65532',
               '--cpus', '2', '--memory', '1g', '--pids-limit', '128',
               '--tmpfs', '/tmp:rw,exec,nosuid,size=384m', '-e', 'GOCACHE=/tmp/cache', '-e', 'GOMAXPROCS=2',
               '-v', str(matrix) + ':/matrix-vectors.json:ro',
               '-e', 'ZONEGO_PHYSICAL_MATRIX_POSE_VECTORS=/matrix-vectors.json',
               '--entrypoint', 'sh', baseline['image_id'], '-c', script]
    result = subprocess.run(command, capture_output=True, timeout=180)
    log = result.stdout + result.stderr
    (run / 'numeric-and-archive.log').write_bytes(log)
    assert result.returncode == 0, str(run / 'numeric-and-archive.log')
    passed = re.findall(rb'^--- PASS: (Test\w+)', log, re.M)
    assert b'--- SKIP:' not in log and b'go version go1.27.4 linux/amd64' in log
    assert sorted(n.decode() for n in passed) == sorted(names), passed
    assert sha(matrix) == matrix_sha and sha(REPO / method) == initial_method
    for name, expected in baseline['source_sha256'].items():
        assert sha(REPO / name) == expected, name
    source_fuzz = set()
    for name in baseline['source_sha256']:
        if name.endswith('_test.go'):
            source_fuzz.update(re.findall(r'^func (Fuzz\w+)\(', (REPO / name).read_text(encoding='utf-8'), re.M))
    registered = set(re.findall(r'Fuzz\w+', (REPO / 'AAEmu.ZoneGo/scripts/test.sh').read_text(encoding='utf-8')))
    assert source_fuzz == registered, (source_fuzz - registered, registered - source_fuzz)
    proof = dict(schema_version=1, succeeded=True, completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(),
                 source_base_commit=baseline['source_base_commit'], source_sha256=baseline['source_sha256'],
                 image_id=baseline['image_id'], source_context_bytes=baseline['source_context_bytes'],
                 context_sha256=baseline['context_sha256'],
                 legacy_producer_tests_passed=baseline['producer_tests_passed'],
                 legacy_consumer_tests_passed=baseline['consumer_tests_passed'],
                 additional_tests_passed=len(passed), additional_test_names=names,
                 total_focal_tests_passed=baseline['producer_tests_passed'] + baseline['consumer_tests_passed'] + len(passed),
                 original_derived_matrix_oracle_sha256=matrix_sha,
                 registered_fuzz_targets=len(registered), author_fuzz_repeated=False,
                 vet_passed=True, optional_corpora_skipped=False,
                 legacy_V2_V3_and_compound_pack_bytes_unchanged=True,
                 legacy_compound_scene_leaf_evaluations=baseline['legacy_compound_scene_leaf_evaluations'],
                 runtime_CGF_mounts=0, world_collision_queries_enabled=False,
                 runtime_lifecycle_changed=False, functional_zone_memory_saving_measured=False,
                 full_goal_complete=False)
    (run / 'proof.json').write_text(json.dumps(proof, indent=2) + '\n', encoding='utf-8')
    (out / 'proof-latest.json').write_text(json.dumps({**proof, 'run_relative':run.relative_to(out).as_posix()}, indent=2) + '\n', encoding='utf-8')
    print(json.dumps({k:proof[k] for k in ['succeeded', 'total_focal_tests_passed', 'registered_fuzz_targets']}))
    return proof


if __name__ == '__main__':
    main()
