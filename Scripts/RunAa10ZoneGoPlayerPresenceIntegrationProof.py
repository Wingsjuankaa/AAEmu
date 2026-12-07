"""Whole-module geometry regressions plus the complete Character body corpus.

This does not admit players into Registry or negotiate the future Go bridge.
"""
from __future__ import annotations
import datetime as dt
import hashlib
import json
import re
import subprocess

from BuildAa10ZoneGoImage import REPO
from RunAa10ZoneGoVoxelPhysicalIntegrationProof import ROOT, NEW_GEOMETRY, main as run_geometry
from RunAa10ZoneGoVoxelCatalogIntegrationProof import EXTRA

OUT=ROOT/'artifacts/zonego/player-presence-integration-proof'
OVERLAYS=['AAEmu.ZoneGo/internal/wire/unitstate_player.go',
          'AAEmu.ZoneGo/internal/wire/unitstate_player_test.go',
          'AAEmu.ZoneGo/internal/wire/testdata/player-fixtures.json','AAEmu.ZoneGo/scripts/test.sh']

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main(*,output=None,overlays=None,additional_methods=()):
    out=OUT if output is None else output
    out.mkdir(exist_ok=True)
    method='Scripts/RunAa10ZoneGoPlayerPresenceIntegrationProof.py'
    initial=sha(REPO/method)
    fixtures=REPO/'AAEmu.ZoneGo/internal/wire/testdata/player-fixtures.json'
    expected='806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2'
    assert sha(fixtures)==expected
    baseline=run_geometry(output=out/'geometry',overlays=OVERLAYS if overlays is None else overlays,new_geometry=[*NEW_GEOMETRY,*EXTRA],
                          additional_methods=[method,'Scripts/RunAa10ZoneGoVoxelCatalogIntegrationProof.py',*additional_methods])
    assert baseline['total_focal_tests_passed']==74
    run=out/dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ');run.mkdir()
    script="set -eu\ngo version\ngo test ./internal/wire -run '^TestUnitStatePlayer' -count=1 -v\ngo vet ./...\n"
    (run/'player.sh').write_text(script,encoding='utf-8',newline='\n')
    command=['docker','run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL',
             '--security-opt','no-new-privileges','--user','65532:65532','--cpus','2','--memory','1g',
             '--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m','-e','GOCACHE=/tmp/cache',
             '-e','GOMAXPROCS=2',
             '--entrypoint','sh',baseline['image_id'],'-c',script]
    result=subprocess.run(command,capture_output=True,timeout=180);log=result.stdout+result.stderr
    (run/'player.log').write_bytes(log)
    assert result.returncode==0,str(run/'player.log')
    passed=re.findall(rb'^--- PASS: (TestUnitStatePlayer\w+)',log,re.M)
    assert len(passed)==4 and b'--- SKIP:' not in log and b'go version go1.27.4 linux/amd64' in log
    assert sha(fixtures)==expected and sha(REPO/method)==initial
    assert all(sha(REPO/n)==h for n,h in baseline['source_sha256'].items())
    assert baseline['registered_fuzz_targets']>=73
    proof={**baseline,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),
           'geometry_focal_tests_passed':74,'player_focal_tests_passed':4,'total_focal_tests_passed':78,
           'player_fixture_sha256':expected,'player_CSharp_bodies_verified':11,
           'player_fixture_optional_mounts':0,'player_fixture_versioned_and_mandatory':True,
           'player_test_names':[n.decode() for n in passed],
           'player_registry_admission_enabled':False,'World_stats_extension_applied':False,
           'go_private_frontend_negotiated':False,'actor_lease_or_aggro_table_applied':False,
           'runtime_lifecycle_changed':False,'full_goal_complete':False}
    (run/'proof.json').write_text(json.dumps(proof,indent=2)+'\n',encoding='utf-8')
    (out/'proof-latest.json').write_text(json.dumps({**proof,'run_relative':run.relative_to(out).as_posix()},indent=2)+'\n',encoding='utf-8')
    print(json.dumps({k:proof[k] for k in ['succeeded','total_focal_tests_passed','registered_fuzz_targets','player_CSharp_bodies_verified']}))
    return proof

if __name__=='__main__':main()
