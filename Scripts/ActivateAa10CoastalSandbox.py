"""Install the verified coastal packages in the private AA10 sandbox."""
from __future__ import annotations

import argparse
from contextlib import contextmanager
from pathlib import Path
import json
import os
import shutil

import Aa10SandboxZonePak as packages
import BuildAa10CoastalSandbox as coast
import aa10_sandbox as sandbox
import aa10_sandbox_scenarios as scenes
import aa10_sandbox_zone as prior


ROOT = sandbox.DEFAULT_ROOT
INSTALLATION = ROOT/'zone412-installed.json'
CONFIG = ROOT/'config/Configurations'
TARGET_PACKAGES = {'client': ROOT/'client/game_pak', 'native': ROOT/'zone/game_pak'}
SERVER_DATA = ROOT/'zone412/server'


@contextmanager
def launcher_lock():
    import msvcrt
    with (ROOT/'temp/launcher.lock').open('a+b') as stream:
        if stream.seek(0, os.SEEK_END) == 0:
            stream.write(b'0')
            stream.flush()
        stream.seek(0)
        try:
            msvcrt.locking(stream.fileno(), msvcrt.LK_NBLCK, 1)
        except OSError as error:
            raise RuntimeError('Espera a que termine el lanzador del sandbox antes de cambiar de Zone.') from error
        try:
            yield
        finally:
            stream.seek(0)
            msvcrt.locking(stream.fileno(), msvcrt.LK_UNLCK, 1)


def load_release(path, expected_sha):
    path = Path(path).resolve()
    if not path.is_relative_to((sandbox.PROJECT/'artifacts/sandbox').resolve()):
        raise ValueError('The coastal release must be staged on E')
    prior.ensure_hash(path, expected_sha)
    plan = sandbox.read_jsonc(path)
    proof = sandbox.read_jsonc(path.with_name('verification.json'))
    work = path.parent/'physical-candidates'
    materialized = sandbox.read_jsonc(work/'verified-packages.json')
    if (plan['patch_id'] != coast.PATCH_ID or plan['state'] != 'staged' or
            (plan['zoneKey'], plan['zoneName'], plan['worldId'], plan['origin']) !=
            (coast.ZONE, coast.NAME, 0, scenes.COAST['origin'])):
        raise ValueError('The release is not the reviewed coastal scene')
    if any(record['deploymentSha256'] != expected_sha for record in (proof, materialized)):
        raise ValueError('The rehearsal and physical packages do not certify this exact release')
    if any(set(document['packages']) != set(TARGET_PACKAGES) for document in (plan, proof, materialized)):
        raise ValueError('Both private package roles must be verified')
    action_files = []
    for role, target in TARGET_PACKAGES.items():
        record = plan['packages'][role]
        _, package, frozen = packages._load_manifest(record['manifest'], record['sha256'], read_only=True)
        identity = materialized['packages'][role]
        candidate = Path(identity['candidate']['path']).resolve()
        if package != target.resolve() or candidate != (work/f'{role}.pak').resolve():
            raise ValueError('The package file escaped its pinned staging or runtime path')
        if not packages._matches_stat(packages._stat(target), frozen['package_before']):
            raise ValueError(f'The installed {role} package changed since staging')
        if (identity['source'] != frozen['package_before'] or
                candidate.stat().st_nlink != 1 or candidate.stat().st_size != frozen['package_after']['size'] or
                not packages._matches_stat(packages._stat(candidate), identity['candidate'])):
            raise ValueError(f'The physical {role} package changed since its complete hash check')
        packages._digest(identity['candidate']['sha256'])
        if not proof['packages'][role]['allUnrelatedIndexRecordsIdentical']:
            raise ValueError(f'The {role} package has an incomplete rehearsal')
        for item in frozen['entries']:
            name = item['entry']
            payload = Path(item['payload_path']).resolve()
            if not payload.is_relative_to(path.parent):
                raise ValueError('An operational payload escaped the staged release')
            prior.ensure_hash(payload, item['after_sha256'])
            loose = prior.owned_target(target.parent/name)
            if name == coast.entry.ENTRY and not loose.exists():
                continue
            action_files.append((loose, payload, item['after_sha256']))
    for target, artifact in [
        (ROOT/'client/game/db/game.sqlite3', plan['catalogs']['native']),
        (ROOT/'zone/game/db/game.sqlite3', plan['catalogs']['native']),
        (SERVER_DATA/'compact.sqlite3', plan['catalogs']['world']),
        (SERVER_DATA/'world_spawns.json', plan['worldSpawns']),
    ]:
        source = Path(artifact['path']).resolve()
        if not source.is_relative_to(path.parent):
            raise ValueError('A managed overlay escaped the staged release')
        prior.ensure_hash(source, artifact['sha256'])
        action_files.append((prior.owned_target(target), source, artifact['sha256']))
    prior.ensure_hash(plan['preset']['path'], plan['preset']['sha256'])
    if Path(plan['preset']['path']).resolve() != coast.PRESET.resolve():
        raise ValueError('Unexpected coastal profile source')
    return plan, materialized['packages'], action_files


def compose_for_coast(document):
    result = json.loads(json.dumps(document))
    volumes = result['services']['game']['volumes']
    mounts = {
        '/app/game/Data/compact.sqlite3': SERVER_DATA/'compact.sqlite3',
        '/app/game/Data/Worlds/world_spawns.json': SERVER_DATA/'world_spawns.json',
    }
    for target, replacement in mounts.items():
        matches = [mount for mount in volumes if mount.get('target') == target]
        if len(matches) != 1 or not Path(matches[0]['source']).resolve().is_relative_to(ROOT.resolve()):
            raise ValueError('Refusing to replace a non-sandbox Docker bind')
        matches[0]['source'] = replacement.as_posix()
    return result


def start_services(zone_key):
    sandbox.compose(ROOT, 'up', '-d', 'game')
    sandbox.wait_for(lambda: sandbox.api(ROOT, '/api/world/zone-manager-status'),
                     'Carga de World del sandbox', seconds=600)
    profile = sandbox.read_jsonc(ROOT/'sandbox.json')
    if profile['zoneKey'] != zone_key:
        raise ValueError('The requested and installed sandbox profiles disagree')
    sandbox.start_zone(ROOT, profile)
    return sandbox.wait_for(lambda: sandbox.zone_ready(sandbox.api(ROOT, '/api/world/zone-manager-status'), zone_key),
                            f'Carga nativa de Zone {zone_key}', seconds=180)


def activate(path, expected_sha, *, authorized=False):
    if not authorized:
        raise ValueError('Explicit authorization is required to switch only the private sandbox to Zone412')
    expected_sha = packages._digest(expected_sha)
    with launcher_lock():
        if INSTALLATION.exists():
            record = sandbox.read_jsonc(INSTALLATION)
            if record.get('deployment_sha256') == expected_sha and scenes.selected(ROOT)['zoneKey'] == coast.ZONE:
                sandbox.verify_runtime_binding(ROOT)
                sandbox.validate_client(ROOT)
                return {'state': 'already-installed', 'zoneKey': coast.ZONE}
        sandbox.verify_runtime_binding(ROOT)
        sandbox.validate_client(ROOT)
        if scenes.selected(ROOT)['zoneKey'] != 411:
            raise ValueError('The verified rollback base is the private Zone411')
        return install(path, expected_sha)


def install(path, expected_sha):
    plan, physical, file_actions = load_release(path, expected_sha)
    compose_paths = [p for p in (ROOT/'compose.json', ROOT/'compose.watch.json') if p.exists()]
    compose_documents = {p: compose_for_coast(sandbox.read_jsonc(p)) for p in compose_paths}
    lobby_path = CONFIG/'InitialConfig.json'
    lobby = sandbox.read_jsonc(lobby_path)
    if lobby['InitialConfig'].get('LobbyLevel') != scenes.LAB['zoneName']:
        raise ValueError('The original lobby binding drifted')
    lobby['InitialConfig']['LobbyLevel'] = coast.NAME
    settings_path = CONFIG/'MechanicsSandbox.json'
    settings = sandbox.read_jsonc(settings_path)
    settings['MechanicsSandbox'].update({key: value for key, value in
        sandbox.read_jsonc(coast.PRESET).items() if key != 'schema'})
    profile_path = ROOT/'sandbox.json'
    profile = sandbox.read_jsonc(profile_path)
    profile.update(zoneKey=coast.ZONE, zoneName=coast.NAME, origin=scenes.COAST['origin'],
                   scenarioPatch=coast.PATCH_ID, deploymentManifest=str(path), deploymentSha256=expected_sha)
    autoentry_path = ROOT/'autoentry-applied.json'
    autoentry = sandbox.read_jsonc(autoentry_path)
    backup = prior.secure_backup(coast.ZONE)
    saved = prior.backup_files([*(target for target, _, _ in file_actions), *compose_paths,
                                lobby_path, settings_path, profile_path, autoentry_path, INSTALLATION], backup)
    package_backup = backup/'packages'
    package_backup.mkdir()
    sandbox.write_json(backup/'deployment-reference.json', {'plan': str(path), 'sha256': expected_sha})
    interrupted = files_changed = position_changed = False
    swaps = []
    position = None
    try:
        live = sandbox.api(ROOT, '/api/world/zone-manager-status')
        if any(p['Id'] != sandbox.CHARACTER_ID for p in live.get('Players', [])):
            raise ValueError('Unexpected player in the private sandbox')
        if live.get('Players'):
            sandbox.command(ROOT, 'clear')
            sandbox.wait_for(lambda: sandbox.idle_result(ROOT), 'Retirada de la escena anterior', seconds=30)
        interrupted = True
        prior.close_owned_client()
        sandbox.wait_for(lambda: not sandbox.api(ROOT, '/api/world/zone-manager-status').get('Players'),
                         'Cierre de la sesión anterior', seconds=45)
        processes = sandbox.sandbox_zone_processes(ROOT)
        if processes:
            sandbox.stop_owned_zone(ROOT, processes, planned_replacement=True)
        sandbox.compose(ROOT, 'stop', 'game')
        position = prior.actor_position()
        sandbox.write_json(backup/'actor-position.json', position)
        for role, target in TARGET_PACKAGES.items():
            candidate = Path(physical[role]['candidate']['path'])
            original = package_backup/f'{role}-zone411.pak'
            target.rename(original)
            swaps.append((target, original, candidate))
            candidate.rename(target)
        files_changed = True
        for target, source, sha in file_actions:
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(source, target)
            prior.ensure_hash(target, sha)
        resource_proof = prior.verify_packaged_resources(plan, backup/'verified-resources')
        identities = {role: dict(prior.stats(target), sha256=physical[role]['candidate']['sha256'])
                      for role, target in TARGET_PACKAGES.items()}
        if any(not packages._matches_stat(identities[role], physical[role]['candidate']) for role in identities):
            raise ValueError('A relocated package differs from the completely verified candidate')
        client = identities['client']
        autoentry.update(package_path=client['path'], package_size=client['size'],
                         package_mtime_ns=client['mtime_ns'], package_inode=client['inode'],
                         package_sha256=client['sha256'], zone_key=coast.ZONE,
                         derived_zone_patch=coast.PATCH_ID, stage_server_sha256=plan['driver']['after_sha256'],
                         state='verified-zone412-derivative')
        installed = {'schema': 1, 'patch_id': coast.PATCH_ID, 'state': 'resources_verified',
                     'zoneKey': coast.ZONE, 'zoneName': coast.NAME, 'worldId': 0,
                     'packages': identities, 'deployment_sha256': expected_sha, 'deployment': str(path),
                     'backup': str(backup), 'resource_verification': resource_proof,
                     'native_acceptance': 'pending user observation'}
        for target, value in compose_documents.items():
            sandbox.write_json(target, value)
        for target, value in [(lobby_path, lobby), (settings_path, settings), (autoentry_path, autoentry),
                              (INSTALLATION, installed), (profile_path, profile)]:
            sandbox.write_json(target, value)
        position_changed = True
        origin = scenes.COAST['origin']
        prior.set_actor_position({'zone_id': coast.ZONE, 'x': origin['X'], 'y': origin['Y'], 'z': origin['Z'],
                                  'yaw': 0, 'pitch': 0, 'roll': 0})
        sandbox.verify_runtime_binding(ROOT)
        sandbox.validate_client(ROOT)
        print('Paquetes y configuración instalados; iniciando sólo World y Zone 412 del sandbox.', flush=True)
        start_services(coast.ZONE)
        sandbox.capture(ROOT, 'zone412-server-ready', {
            'deployment': str(path), 'backup': str(backup),
            'world': sandbox.api(ROOT, '/api/world/zone-manager-status'),
            'runtime': sandbox.api(ROOT, '/api/mechanics-sandbox/runtime')})
        return {'state': 'native-zone-ready', 'zoneKey': coast.ZONE, 'backup': str(backup)}
    except Exception as error:
        print(f'La costa no arrancó, recuperando Zone411: {error}', flush=True)
        failures = []
        if interrupted:
            try:
                if files_changed:
                    processes = sandbox.sandbox_zone_processes(ROOT)
                    if processes:
                        sandbox.stop_owned_zone(ROOT, processes, planned_replacement=True)
                sandbox.compose(ROOT, 'stop', 'game')
            except Exception as recovery:
                failures.append(f'detener: {recovery}')
        for target, original, candidate in reversed(swaps):
            try:
                if target.exists():
                    target.rename(candidate)
                original.rename(target)
            except Exception as recovery:
                failures.append(f'paquete {target.parent.name}: {recovery}')
        try:
            if files_changed:
                prior.restore_files(saved)
            if position_changed:
                prior.set_actor_position(position)
        except Exception as recovery:
            failures.append(f'archivos o posición: {recovery}')
        if interrupted and not failures:
            try:
                sandbox.verify_runtime_binding(ROOT)
                start_services(411)
            except Exception as recovery:
                failures.append(f'recuperar Zone411: {recovery}')
        sandbox.write_json(backup/'failure.json', {'error': str(error), 'rollback_errors': failures})
        status = '; '.join(failures) if failures else 'Zone411 recuperada'
        raise RuntimeError(f'Zone412: {error}. {status}. Respaldo en {backup}') from error


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--plan', required=True, type=Path)
    parser.add_argument('--sha256', required=True)
    parser.add_argument('--authorize-sandbox-only', action='store_true')
    parser.add_argument('--verify-only', action='store_true')
    args = parser.parse_args()
    if args.verify_only:
        candidate, _, actions = load_release(args.plan, packages._digest(args.sha256))
        print(json.dumps({'state': 'activation-preflight-passed', 'zoneKey': candidate['zoneKey'],
                          'looseFileActions': len(actions)}))
    else:
        print(json.dumps(activate(args.plan, args.sha256, authorized=args.authorize_sandbox_only), ensure_ascii=False))
