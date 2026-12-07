"""Reproducible host orchestration: exact HEAD67+owned overlays, one RAM SDK build.

The Tool uses current real Commons/Game/World producers and the production Go
runtime CLI supplied by Root. No alternate Go CLI, services or checkout copy.
"""
import argparse
import datetime as dt
import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import time

sys.dont_write_bytecode = True
REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / 'artifacts/zonego/world-capture-schedule-probe'
BASE = 'bbcca4ab119443f2e0f71bdac72376a694a750b0'
SDK = 'mcr.microsoft.com/dotnet/sdk@sha256:cc02b814237a76c4735fb6eeee87181597b5e56f2ce458a435e527674d91f4d7'
CATALOG_SHA = '62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485'
FOREIGN_HANDLER = 'AAEmu.WorldServer/AAEmu.World/Core/Network/ZoneProtocolHandler.cs'
LINK = 'Tools/AA10GoWorldDirectMirrorProbe/OriginalGameFixtures.cs'
LINKS = [LINK, 'Tools/AA10GoZoneRuntimeProbe/RuntimeGameFixtures.cs',
         'Tools/AA10GoZoneRuntimeProbe/FixtureWorldDispatcher.cs',
         'Tools/AA10GoZoneRuntimeProbe/RuntimeWorkerProcess.cs',
         'Tools/AA10GoZoneActionsProbe/ActionsTcpProxy.cs']
H = lambda b: hashlib.sha256(b).hexdigest()


def read(path):
    return json.loads(path.read_text(encoding='utf-8-sig'))


def save(path, value):
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + '\n', encoding='utf-8')


def repo_path(name):
    path = Path(name)
    assert not path.is_absolute() and '..' not in path.parts
    result = (REPO / path).resolve()
    assert result.is_relative_to(REPO)
    return result


def main():
    method_before = H(Path(__file__).read_bytes())
    parser = argparse.ArgumentParser()
    parser.add_argument('--go-proof', type=Path, required=True)
    parser.add_argument('--csharp-freeze', type=Path, required=True)
    parser.add_argument('--supplement', action='store_true')
    parser.add_argument('--mode', choices=('eligibility', 'stop-drain'))
    parser.add_argument('--eligibility-slice', type=Path)
    args = parser.parse_args()
    private_inputs = {}
    assert not args.mode or args.supplement, '--mode requires --supplement'
    if args.supplement:
        assert args.eligibility_slice
        p = args.eligibility_slice
        assert p.resolve().is_relative_to(ROOT / 'artifacts/zonego') and p.is_file() and p.stat().st_size <= 128 * 1024
        assert H(p.read_bytes()) == 'd5ddc9b7ef94b795b86c6b69af4cf3366c1d4ef259ab8c02e9603e296a287cb9'
        private_inputs = {str(p.resolve()): H(p.read_bytes())}
    go_proof = args.go_proof.resolve()
    assert go_proof.is_relative_to(ROOT / 'artifacts/zonego')
    worker = read(go_proof)
    assert worker['succeeded'] and worker['exit_code'] == 0
    assert worker['source_base_commit'] == BASE
    binary = go_proof.parent / worker['run_relative'] / 'zoneworker'
    assert H(binary.read_bytes()) == worker['CLI_ELF_SHA256']
    go_sources = worker['source_sha256']
    assert all(H(repo_path(p).read_bytes()) == s for p, s in go_sources.items())
    assert H(repo_path('AAEmu.ZoneGo/internal/entity/testdata/content.zgpack').read_bytes()) == CATALOG_SHA
    freeze_bytes = args.csharp_freeze.read_bytes()
    declared = json.loads(freeze_bytes.decode('utf-8-sig'))
    assert declared['base_head'] == BASE
    overlays = {p: s for p, s in declared['source_hashes'].items() if p.endswith('.cs')}
    assert 1 <= len(overlays) <= 32 and FOREIGN_HANDLER not in overlays
    assert all(p.startswith(('AAEmu.Game/', 'AAEmu.WorldServer/')) for p in overlays)
    assert all(H(repo_path(p).read_bytes()) == s for p, s in overlays.items())
    tool_directory = REPO / 'Tools/AA10GoWorldCaptureScheduleProbe'
    own = sorted(p.relative_to(REPO).as_posix() for p in tool_directory.iterdir()
                 if p.is_file() and p.suffix.lower() in ('.cs', '.csproj', '.config'))
    assert 'Tools/AA10GoWorldCaptureScheduleProbe/Program.cs' in own
    frozen = {p: H(repo_path(p).read_bytes()) for p in [*own, *overlays, *LINKS]}
    linked_compiled = {}
    for link in LINKS:
        linked_base = subprocess.check_output(['git', 'show', BASE + ':' + link], cwd=REPO)
        # Compile the immutable published blob. A working CRLF checkout can
        # differ from its LF Git blob; preserve both identities and permit
        # only that exact line-ending distinction, never a code delta.
        assert repo_path(link).read_bytes().replace(b'\r\n', b'\n') == linked_base.replace(b'\r\n', b'\n')
        linked_compiled[link] = H(linked_base)
    foreign_before = read(ROOT / 'artifacts/zonego/temporal/foreign-files-before-commit.json')
    assert len(foreign_before) == 58 and not set(foreign_before).intersection([*own, *overlays])
    assert all(H(repo_path(p).read_bytes()) == s for p, s in foreign_before.items())
    archive = subprocess.check_output(['git', 'archive', '--format=tar', BASE,
        'Directory.Build.props', 'Directory.Packages.props', 'AAEmu.Commons',
        'AAEmu.Game', 'AAEmu.WorldServer', *LINKS], cwd=REPO)
    assert len(archive) <= 64 * 1024 * 1024
    files = {}
    with tarfile.open(fileobj=io.BytesIO(archive)) as source:
        for member in source:
            if member.isfile():
                assert not member.name.startswith('/') and '..' not in Path(member.name).parts
                files[member.name] = source.extractfile(member).read()
    handler_base_sha = H(files[FOREIGN_HANDLER])
    assert all(H(files[p]) == s for p, s in linked_compiled.items())
    for p in [*own, *overlays]:
        files[p] = repo_path(p).read_bytes()
    assert H(files[FOREIGN_HANDLER]) == handler_base_sha
    data = io.BytesIO()
    with tarfile.open(fileobj=data, mode='w:') as target:
        for name, value in sorted(files.items()):
            member = tarfile.TarInfo(name)
            member.size = len(value)
            member.mode = 0o644
            member.mtime = 0
            target.addfile(member, io.BytesIO(value))
    context = data.getvalue()
    assert len(context) <= 64 * 1024 * 1024
    run = OUT / dt.datetime.now(dt.timezone.utc).strftime('run-%Y%m%dT%H%M%S%fZ')
    run.mkdir()
    (run / 'method-run-author.py').write_bytes(Path(__file__).read_bytes())
    (run / 'csharp-freeze-input.json').write_bytes(freeze_bytes)
    # Preserve only the small owned Tool sources, not a repository/runtime copy.
    for p in own:
        target = run / 'owned-tool-sources' / Path(p).name
        target.parent.mkdir(exist_ok=True)
        target.write_bytes(files[p])
    manifest = dict(base=BASE, source_hashes={p: H(b) for p, b in sorted(files.items())},
        own_overlays=own, dependency_overlays=overlays, Go_source_hashes=go_sources,
        Go_proof_sha256=H(go_proof.read_bytes()), Go_ELF_SHA256=H(binary.read_bytes()),
        csharp_freeze_sha256=H(freeze_bytes), context_bytes=len(context), context_sha256=H(context),
        linked_source_hashes=linked_compiled,
        linked_working_source_hashes={p: frozen[p] for p in LINKS},
        SDK=SDK, source_obj_assemblies_RAM_only=True, foreign_current_sha256=foreign_before,
        test_environment={'AAEMU_ZONE_OBJID_HOLD_MS': '0'},
        default_object_id_hold_60000ms_acceptance=False,
        compiled_foreign_handler_base_sha256=handler_base_sha,
        foreign_handler_current_sha256=H(repo_path(FOREIGN_HANDLER).read_bytes()))
    manifest['private_input_sha256'] = private_inputs
    manifest['mode_group'] = 'supplement' if args.supplement else 'producer'
    manifest['selected_mode'] = args.mode
    manifest['method_source_path'] = str(Path(__file__).resolve())
    save(run / 'source-manifest.json', manifest)
    shell = '''set -eu
tar -xf - -C /src
cd /src
dotnet --version
dotnet build Tools/AA10GoWorldCaptureScheduleProbe/AA10GoWorldCaptureScheduleProbe.csproj -c Release -o /tmp/probe --configfile Tools/AA10GoWorldCaptureScheduleProbe/NuGet.Config -p:UseSharedCompilation=false -p:NuGetAudit=false -p:RestoreSources=/nuget -maxcpucount:2 --disable-build-servers
sha256sum /tmp/probe/AAEmu.Game.dll /tmp/probe/AAEmu.World.dll /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll
for mode in healthy clock-phase slow-dispatch timeout peer-loss; do
  mkdir -p "/out/$mode"
  dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker "/out/$mode" "$mode"
done
'''
    if args.supplement:
        modes = args.mode or 'stop-drain eligibility'
        shell = shell[:shell.index('for mode in healthy')] + '''for mode in MODE_LIST; do
  mkdir -p "/out/$mode"
  dotnet /tmp/probe/AA10GoWorldCaptureScheduleProbe.dll /zoneworker "/out/$mode" "$mode" /eligibility-slice.json
done
'''
        shell = shell.replace('MODE_LIST', modes)
    (run / 'run.sh').write_text(shell, encoding='utf-8', newline='\n')
    command = ['docker', 'run', '--rm', '-i', '--pull', 'never', '--network', 'none', '--read-only',
        '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges', '--cpus', '2', '--memory', '3g', '--pids-limit', '256',
        '--tmpfs', '/src:rw,exec,nosuid,size=256m', '--tmpfs', '/tmp:rw,exec,nosuid,size=768m',
        '--mount', f'type=bind,source={ROOT}/artifacts/cache/nuget,target=/nuget,readonly',
        '--mount', f'type=bind,source={run},target=/out',
        '--mount', f'type=bind,source={binary},target=/zoneworker,readonly',
        '--mount', f'type=bind,source={REPO}/AAEmu.ZoneGo/internal/entity/testdata/content.zgpack,target=/catalog.zgpack,readonly',
        '-e', 'NUGET_PACKAGES=/nuget', '-e', 'DOTNET_CLI_HOME=/tmp/cli', '-e', 'DOTNET_PROCESSOR_COUNT=2',
        '-e', 'AAEMU_ZONE_OBJID_HOLD_MS=0', SDK, 'sh', '-c', shell]
    if args.supplement:
        command[command.index('-e'):command.index('-e')] = ['--mount', f'type=bind,source={args.eligibility_slice.resolve()},target=/eligibility-slice.json,readonly']
    tick = time.monotonic()
    with (run / 'run.log').open('wb') as log:
        result = subprocess.run(command, input=context, stdout=log, stderr=subprocess.STDOUT, timeout=360)
    private_stable = all(H(Path(p).read_bytes()) == s for p, s in private_inputs.items())
    method_stable = H(Path(__file__).read_bytes()) == method_before
    source_stable = all(H(repo_path(p).read_bytes()) == s for p, s in frozen.items())
    go_stable = all(H(repo_path(p).read_bytes()) == s for p, s in go_sources.items())
    foreign_stable = all(H(repo_path(p).read_bytes()) == s for p, s in foreign_before.items())
    same_tool_set = own == sorted(p.relative_to(REPO).as_posix() for p in tool_directory.iterdir()
        if p.is_file() and p.suffix.lower() in ('.cs', '.csproj', '.config'))
    proof = dict(passed=result.returncode == 0 and source_stable and go_stable and foreign_stable and same_tool_set and private_stable and method_stable,
        exit_code=result.returncode, seconds=time.monotonic() - tick, run_relative=run.name, base=BASE,
        source_hashes={p: frozen[p] for p in own}, dependency_hashes=overlays,
        source_before_after_equal=source_stable and same_tool_set, Go_source_before_after_equal=go_stable,
        foreign58_before_after_equal=foreign_stable, Go_ELF_SHA256=H(binary.read_bytes()),
        Go_proof_sha256=H(go_proof.read_bytes()), source_manifest_sha256=H((run / 'source-manifest.json').read_bytes()),
        method_sha256=method_before, method_before_after_equal=method_stable, method_source_path=str(Path(__file__).resolve()),
        mode_group='supplement' if args.supplement else 'producer', selected_mode=args.mode, private_input_sha256=private_inputs, private_inputs_before_after_equal=private_stable, Go_rebuilt=False,
        test_environment={'AAEMU_ZONE_OBJID_HOLD_MS': '0'}, default_object_id_hold_60000ms_acceptance=False,
        scope=(('Eligibility-only: eight direct World owner policy calls, real H4 baselines; no H5 request TCP/Go planner or navigation clearance.' if args.mode == 'eligibility' else 'Supplement: Stop+Drain without Dispose and eight direct World eligibility API calls, real H4 baselines but no H5 request TCP/Go planner or navigation clearance.') if args.supplement else 'Producer-only periodic capture through real TCP/World, DATA129 copies7/8; no autonomous movement.'))
    save(run / 'proof.json', proof)
    if proof['passed']:
        save(OUT / ((args.mode + '-proof-latest.json') if args.mode else ('supplement-proof-latest.json' if args.supplement else 'proof-latest.json')), proof)
    print(json.dumps(proof), flush=True)
    if not proof['passed']:
        raise SystemExit(result.returncode or 1)


if __name__ == '__main__':
    main()
