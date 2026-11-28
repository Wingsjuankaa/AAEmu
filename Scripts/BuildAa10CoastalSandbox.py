"""Stage resource and package plans for the isolated AA10 coastal laboratory."""
from __future__ import annotations

import argparse
import hashlib
from pathlib import Path
import re
import struct
import xml.etree.ElementTree as ET

import Aa10SandboxZonePak as packages
import BuildAa10SandboxZoneCatalog as catalog
import BuildAa10SandboxZoneEntry as entry
import aa10_sandbox as sandbox
import aa10_sandbox_scenarios as scenes
import aa10_sandbox_zone as prior


PATCH_ID = 'aa10-sandbox-zone412-v1'
ZONE = scenes.COAST['zoneKey']
NAME = scenes.COAST['zoneName']
CAPTION = 'Laboratorio AA10 · costa de prácticas'
ZONE_ROW = 325
GROUP = 160
PREFIX = 'game/worlds/main_world/'
SCHOOL_ENTRY = PREFIX+'level_design/cells/015_015/doodad.g'
SCHOOL = (15665, 15427, 100)
STATIONS = {
    'shore': (15646, 15424, 104.15),
    'fishSchool': SCHOOL,
    'boatWater': (15692, 15436, 100),
    'quest': (15576, 15400, 127.17),
    'loot': (15555, 15373, 126.54),
}
DONOR_WORLD_SHA = '83B94752055FF1750A3AF8CB49FD5C57A5AC0AFCA8A82C419655904E6665005B'
DONOR_RESOURCES = {
    'zone/179/env.xml': '7BEF085250029BC9899890C29ED675367D066FE2A57F8E9CD80C41DEE9342DE8',
    'zone/179/clouds.xml': 'B2471995815EBB0FC5A4644D7E76869BC0AB48D2DE6D6F572D93F9E63B0E0B29',
    'zone/179/time_of_day.xml': '257F48525B2A594635FE8D4848442223AD274101EA41D20999926A6031FBDCDC',
    SCHOOL_ENTRY.removeprefix(PREFIX): '5D44FC2B5794AB9BD20DF6819112BCE86FAC5C7791FBAFFC31E866E8D3453AB9',
}
PRESET = Path(__file__).with_name('aa10_sandbox_training_hub_zone412.json')


def sector_coordinate(x, y):
    return int(x)//1024, int(y)//1024, int(x)%1024//64, int(y)%1024//64


def build_world(data, points):
    root = ET.fromstring(data)
    zone_list = root.find('ZoneList')
    expected = {'name': 'main_world', 'resolution': '1024', 'unitSize': '2',
                'oceanLevel': '100', 'maxTerrainHeight': '4096', 'isInstance': '0'}
    if root.tag != 'World' or zone_list is None or any(root.get(k) != v for k, v in expected.items()):
        raise ValueError('The donor is not the r575 continental world')
    donors = zone_list.findall('./Zone[@id="179"]')
    if len(donors) != 1 or donors[0].attrib != {
            'name': 'w_solzreed_3', 'id': '179', 'originX': '14', 'originY': '13'}:
        raise ValueError('The coastal donor identity changed')
    coast = donors[0]
    cells = set()
    sectors = set()
    for cell in coast.findall('./cellList/cell'):
        cx, cy = int(cell.attrib['x']), int(cell.attrib['y'])
        cells.add((cx, cy))
        for sector in cell.findall('./sectorList/sector'):
            sx, sy = int(sector.attrib['x']), int(sector.attrib['y'])
            if not 0 <= sx < 16 or not 0 <= sy < 16 or (cx, cy, sx, sy) in sectors:
                raise ValueError('Invalid or repeated coastal sector')
            sectors.add((cx, cy, sx, sy))
    if cells != {(x, y) for x in (14, 15) for y in (13, 14, 15)} or len(sectors) != 646:
        raise ValueError('The coastal footprint was not the reviewed six cells and 646 sectors')
    if any(sector_coordinate(x, y) not in sectors for x, y, _ in points):
        raise ValueError('A test station is outside the private Zone footprint')
    coast.set('name', NAME)
    coast.set('id', str(ZONE))
    zone_list.clear()
    zone_list.append(coast)
    width = max(x for x, _ in cells)+1
    height = max(y for _, y in cells)+1
    root.set('cellXCount', str(width))
    root.set('cellYCount', str(height))
    ET.indent(root, ' ')
    managed = ET.tostring(root, encoding='utf-8')+b'\n'
    lines = ['name main_world', f'cellX {width}', f'cellY {height}', 'oceanLevel 100',
             'isUsingSandboxLock false', 'zones', f'    zone ( name {NAME}, id {ZONE} )', 'cells']
    for x in range(width):
        for y in range(height):
            membership = f', zones {ZONE}' if (x, y) in cells else ''
            lines.append(f'    cell ( x {x}, y {y}{membership} )')
    return managed, ('\n'.join(lines)+'\n').encode('ascii'), sorted(cells)


def add_school(data):
    blocks = re.findall(rb'(?m)^doodad(?:\r?\n[ \t]+[^\r\n]*)+', data)
    donor = next((block for block in blocks if re.search(rb'(?m)^    type 6448\r?$', block)), None)
    if donor is None:
        raise ValueError('The cell no longer provides a native saltwater school record')
    x, y, z = SCHOOL
    position = f'    pos ( x {x-15*1024}, y {y-15*1024}, z {z} )'.encode('ascii')
    if position in data:
        raise ValueError('The test school is already present')
    school, count = re.subn(rb'(?m)^    pos \([^\r\n]*\)', position, donor)
    if count != 1:
        raise ValueError('The school does not have one reusable native position record')
    newline = b'\r\n' if b'\r\n' in data else b'\n'
    separator = b'' if data.endswith(b'\n') else newline
    return data+separator+school+newline


def catalog_rows(db):
    donor = catalog.row(db, 'SELECT * FROM zones WHERE zone_key=179')
    group = catalog.row(db, 'SELECT * FROM zone_groups WHERE id=5')
    if (donor['id'], donor['name'], donor['group_id']) != (125, 'w_solzreed_3', 5):
        raise ValueError('The coastal zone catalog donor changed')
    if (group['name'], group['buff_id'], group['fishing_land_loot_pack_id'],
            group['fishing_sea_loot_pack_id']) != ('w_solzreed', None, 11947, 11946):
        raise ValueError('The donor group does not have the expected fishing packs')
    if not db.execute("SELECT 1 FROM zones WHERE zone_key=411 AND name='aa10_sandbox_lab'").fetchone():
        raise ValueError('Zone412 derives from the private Zone411 catalog')
    if db.execute('SELECT 1 FROM zones WHERE id=? OR zone_key=? OR lower(name)=?',
                  (ZONE_ROW, ZONE, NAME)).fetchone():
        raise ValueError('The coastal zone key, row or name is already in use')
    if db.execute('SELECT 1 FROM zone_groups WHERE id=? OR lower(name)=?', (GROUP, NAME)).fetchone():
        raise ValueError('The coastal zone group is already in use')
    donor.update(id=ZONE_ROW, zone_key=ZONE, group_id=GROUP, name=NAME, display_text=CAPTION,
                 closed='f', abox_show='f', integration='f', closed_to_foreigner='f')
    group.update(id=GROUP, name=NAME, display_text=CAPTION, hide_world_pos='t')
    labels = []
    for table, old_idx, idx, label_id in [('zones', 125, ZONE_ROW, 810334), ('zone_groups', 5, GROUP, 810335)]:
        if db.execute("SELECT 1 FROM localized_texts WHERE id=? OR (tbl_name=? AND tbl_column_name='display_text' AND idx=?)",
                      (label_id, table, idx)).fetchone():
            raise ValueError('A coastal localization row is already in use')
        label = catalog.row(db, "SELECT * FROM localized_texts WHERE tbl_name=? AND tbl_column_name='display_text' AND idx=?",
                            (table, old_idx))
        labels.append({k: label[k] if k in ('tbl_name', 'tbl_column_name') else
                       {'id': label_id, 'idx': idx, 'en_us': CAPTION, 'es': CAPTION, 'ko': CAPTION}.get(k, '')
                       for k in label})
    return {'zones': [donor], 'zone_groups': [group], 'localized_texts': labels}


def derive_catalog(source, target, role):
    return catalog._derive_verified(
        source, target, {'bytes': source.stat().st_size, 'sha256': prior.digest(source)}, role,
        plan_rows=catalog_rows, patch_id=PATCH_ID+'-catalog')['output']


def write_asset(output, relative, data):
    target = output/'assets'/relative
    target.parent.mkdir(parents=True, exist_ok=True)
    with target.open('xb') as stream:
        stream.write(data)
    return target


def prepare(output):
    output = Path(output).resolve()
    allowed = (sandbox.PROJECT/'artifacts/sandbox').resolve()
    if not output.is_relative_to(allowed) or output == allowed or output.exists() or output.drive.upper() != 'E:':
        raise ValueError('A new staging directory within artifacts/sandbox on E is required')
    root = sandbox.DEFAULT_ROOT
    sandbox.verify_runtime_binding(root)
    if scenes.selected(root)['zoneKey'] != 411:
        raise ValueError('The coastal laboratory uses the accepted Zone411 as its rollback base')
    sandbox.validate_client(root)
    installed = sandbox.read_jsonc(root/'zone411-installed.json')
    donor_world = prior.WORK/'assets/main-metadata/worlds/main_world/world.xml'
    prior.ensure_hash(donor_world, DONOR_WORLD_SHA)
    donor_extract = prior.WORK/'assets/main-metadata/worlds/main_world'
    origin = sandbox.read_jsonc(PRESET)['Origin']
    if origin != scenes.COAST['origin']:
        raise ValueError('The coastal preset and launcher disagree on the fixed spawn')
    points = [tuple(origin[axis] for axis in ('X','Y','Z')), *STATIONS.values()]
    xml, native_world, cells = build_world(donor_world.read_bytes(), points)
    output.mkdir(parents=True)
    resources = {
        PREFIX+'world.xml': write_asset(output, 'world.xml', xml),
        PREFIX+'world.g': write_asset(output, 'world.g', native_world),
    }
    for name in ('surface.xml', 'vegetation.xml'):
        original = prior.extract(sandbox.SOURCE_CLIENT/'game_pak', [PREFIX+name], output/'retail')
        verified = Path(original[PREFIX+name]['path'])
        prior.ensure_hash(donor_extract/name, original[PREFIX+name]['sha256'])
        resources[PREFIX+name] = write_asset(output, name, verified.read_bytes())
    source_roles = ('client', 'native')
    active_paths = {'client': root/'client/game_pak', 'native': root/'zone/game_pak'}
    needed = list(resources)+[SCHOOL_ENTRY, 'game/db/compact.sqlite3', *prior.SENTINELS]
    before = {}
    for role in source_roles:
        entries = needed + [PREFIX+resource for resource in DONOR_RESOURCES if PREFIX+resource not in needed]
        if role == 'client':
            entries += [entry.ENTRY]
        before[role] = prior.extract(active_paths[role], entries, output/f'before-{role}')
    for relative, sha in DONOR_RESOURCES.items():
        source_name = PREFIX+relative
        for role in source_roles:
            if before[role][source_name]['sha256'] != sha:
                raise ValueError(f'Pinned coastal donor changed in {role}: {source_name}')
        data = Path(before['client'][source_name]['path']).read_bytes()
        if source_name == SCHOOL_ENTRY:
            resources[source_name] = write_asset(output, 'doodad.g', add_school(data))
        else:
            filename = Path(relative).name
            resources[f'{PREFIX}zone/{ZONE}/{filename}'] = write_asset(output, filename, data)
    previous_driver = entry.build(output/'entry/previous411.alb')
    if before['client'][entry.ENTRY]['sha256'] != previous_driver['after_sha256']:
        raise ValueError('The installed client driver does not match the reproduced Zone411 driver')
    new_driver = entry.build(output/'entry/stage_server.alb', zone_key=ZONE)
    source_compose = root/('compose.watch.json' if (root/'watch-mode.json').exists() else 'compose.json')
    mounts = sandbox.read_jsonc(source_compose)['services']['game']['volumes']
    world_sources = [Path(m['source']).resolve() for m in mounts if m.get('target') == '/app/game/Data/compact.sqlite3']
    if len(world_sources) != 1 or not world_sources[0].is_relative_to(root.resolve()):
        raise ValueError('The managed catalog mount is not isolated to the sandbox')
    outputs = {'world': derive_catalog(world_sources[0], output/'catalogs/world.sqlite3', 'world')}
    plan = {'schema': 1, 'patch_id': PATCH_ID, 'state': 'staged', 'zoneKey': ZONE, 'zoneName': NAME,
            'worldId': 0, 'donorZoneKey': 179, 'cells': cells, 'sectorCount': 646,
            'origin': origin, 'stations': STATIONS,
            'preset': {'path': str(PRESET), 'sha256': prior.digest(PRESET)}, 'driver': new_driver,
            'packages': {}, 'catalogs': outputs}
    spawns_original = root/'zone411/server/world_spawns.json'
    spawns = [s for s in sandbox.read_jsonc(spawns_original) if s.get('Name') != 'main_world']
    spawns.append({'Name': 'main_world', 'SpawnPosition': {'ZoneId': ZONE,
                   **{axis: origin[axis] for axis in ('X', 'Y', 'Z')}, 'Yaw': 180}})
    spawns_target = output/'world_spawns.json'
    sandbox.write_json(spawns_target, spawns)
    plan['worldSpawns'] = {'path': str(spawns_target), 'sha256': prior.digest(spawns_target)}
    for role in source_roles:
        old_catalog = Path(before[role]['game/db/compact.sqlite3']['path'])
        outputs[role] = derive_catalog(old_catalog, output/f'catalogs/{role}.sqlite3', role)
        files = resources | {'game/db/compact.sqlite3': Path(outputs[role]['path'])}
        if role == 'client':
            files[entry.ENTRY] = Path(new_driver['payload_path'])
        records = []
        for name, payload in sorted(files.items()):
            matched = before[role].get(name)
            records.append({'entry': name, 'payload_path': str(payload), 'after_sha256': prior.digest(payload),
                            'before_size': matched['size'] if matched else None,
                            'before_sha256': matched['sha256'] if matched else None})
        physical = installed['packages'][role]
        contract = {'schema': 1, 'patch_id': PATCH_ID, 'package': physical, 'entries': records}
        sandbox.write_json(output/f'{role}-contract.json', contract)
        packages.prepare(active_paths[role], contract, output/f'{role}-plan', allow_shared_source=True)
        manifest = output/f'{role}-plan/manifest.json'
        plan['packages'][role] = {'manifest': str(manifest), 'sha256': prior.digest(manifest),
                                  'sentinels': {n: before[role][n]['sha256'] for n in prior.SENTINELS}}
    sandbox.write_json(output/'deployment.json', plan)
    return plan


def verify(plan_path):
    plan_path = Path(plan_path).resolve()
    root = (sandbox.PROJECT/'artifacts/sandbox').resolve()
    if not plan_path.is_relative_to(root):
        raise ValueError('Use a coastal staging plan on E')
    plan = sandbox.read_jsonc(plan_path)
    if plan.get('patch_id') != PATCH_ID or plan.get('state') != 'staged':
        raise ValueError('Only a staged coastal laboratory can be verified')
    if set(plan['packages']) != {'client', 'native'}:
        raise ValueError('Both private package plans are required')
    prior.ensure_hash(plan['preset']['path'], plan['preset']['sha256'])
    prior.ensure_hash(plan['worldSpawns']['path'], plan['worldSpawns']['sha256'])
    for artifact in plan['catalogs'].values():
        prior.ensure_hash(artifact['path'], artifact['sha256'])
    proofs = {}
    rehearsal = (prior.WORK/'rehearsal'/plan_path.parent.parent.name/plan_path.parent.name).resolve()
    rehearsal.mkdir(parents=True, exist_ok=True)
    for role, record in plan['packages'].items():
        _, package, frozen = packages._load_manifest(record['manifest'], record['sha256'], read_only=True)
        expected_path = sandbox.DEFAULT_ROOT/('client' if role == 'client' else 'zone')/'game_pak'
        if package != expected_path.resolve() or not packages._matches_stat(
                packages._stat(package), frozen['package_before']):
            raise ValueError(f'The frozen plan no longer binds the private {role} package')
        replacements = {x['record_index'] for x in frozen['entries'] if x['operation'] == 'replace'}
        expected = {x['entry']: x['after_sha256'] for x in frozen['entries']}
        expected.update(record['sentinels'])
        copy_names = {x['entry'] for x in frozen['entries'] if x['new_offset'] < frozen['suffix_offset']}
        copy_names.update(record['sentinels'])
        copy_names = {name.encode('ascii'): name for name in copy_names}
        suffix_offset = frozen['suffix_offset']
        with package.open('rb') as source:
            offset, original, live, extras = packages.wibo.read_tail(source)
            if (offset != suffix_offset or packages.wibo.sha(original) != frozen['suffix_before']['sha256']
                    or live != frozen['live_before'] or extras != frozen['extras_before']):
                raise ValueError(f'The {role} index drifted since staging')
            with Path(frozen['suffix_after']['path']).open('rb') as payload:
                payload.seek(frozen['new_fat_offset']-suffix_offset)
                new_index = payload.read()
            record_size = packages.wibo.RECORD
            prefix = memoryview(original)
            updated = memoryview(new_index)
            start = 0
            for index in sorted(replacements):
                end = index*record_size
                if prefix[start:end] != updated[start:end]:
                    raise ValueError(f'An unrelated native record changed in {role}')
                start = end+record_size
            old_end, new_end = live*record_size, frozen['live_after']*record_size
            if prefix[start:old_end] != updated[start:old_end] or (
                    prefix[old_end:old_end+extras*record_size] != updated[new_end:new_end+extras*record_size]):
                raise ValueError(f'The remaining native records or tombstones changed in {role}')
            ranges = {}
            for index in range(live):
                raw = packages.wibo.aes(original[index*record_size:(index+1)*record_size])
                name = copy_names.get(raw[:264].split(b'\0', 1)[0])
                if name:
                    start, length = struct.unpack_from('<qq', raw, 264)
                    if name in ranges or start < 0 or length < 0 or start+length > suffix_offset:
                        raise ValueError('Invalid native extent during sparse rehearsal')
                    ranges[name] = (start, length)
            if set(ranges) != set(copy_names.values()):
                raise ValueError('The replacement rehearsal lacks an unchanged entry or sentinel')
            fixture = rehearsal/f'{role}-coast.sparse.pak'
            fixture.touch(exist_ok=False)
            prior.run('fsutil', 'sparse', 'setflag', fixture)
            with fixture.open('r+b') as target, Path(frozen['suffix_after']['path']).open('rb') as suffix:
                target.seek(suffix_offset)
                while block := suffix.read(packages.BLOCK):
                    target.write(block)
                for name, (offset, remaining) in sorted(ranges.items()):
                    source.seek(offset)
                    target.seek(offset)
                    copied = hashlib.sha256()
                    while remaining:
                        block = source.read(min(packages.BLOCK, remaining))
                        if not block:
                            raise ValueError('The source extent ended early')
                        copied.update(block)
                        target.write(block)
                        remaining -= len(block)
                    if copied.hexdigest().upper() != expected[name]:
                        raise ValueError(f'The original extent drifted: {name}')
        if fixture.stat().st_size != frozen['package_after']['size']:
            raise ValueError('The sparse rehearsal length differs from the frozen package')
        actual = prior.extract(fixture, list(expected), rehearsal/f'{role}-extracted')
        if any(actual[name]['sha256'] != digest for name, digest in expected.items()):
            raise ValueError(f'The independent extraction of {role} disagreed with the package plan')
        proofs[role] = {'entriesVerified': len(expected), 'allUnrelatedIndexRecordsIdentical': True,
                        'fixture': str(fixture), 'extracts': actual}
    proof_path = plan_path.with_name('verification.json')
    sandbox.write_json(proof_path, {'deploymentSha256': prior.digest(plan_path),
                                   'scope': 'non-executable sparse package rehearsal', 'packages': proofs})
    return proof_path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument('--output', type=Path)
    action.add_argument('--verify', type=Path)
    args = parser.parse_args()
    if args.verify is not None:
        print(f'Independent offline package verification: {verify(args.verify)}')
        return
    plan = prepare(args.output)
    print(f"Zone {plan['zoneKey']} staged on E with {plan['sectorCount']} sectors. Live sandbox unchanged.")


if __name__ == '__main__':
    main()
