import json
import hashlib
from contextlib import closing
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
import xml.etree.ElementTree as ET

sys.path.insert(0, str(Path(__file__).parents[1]))
import BuildAa10CoastalSandbox as coast
import BuildAa10SandboxZoneEntry as entry
import ActivateAa10CoastalSandbox as activation
import MaterializeAa10CoastalSandbox as copy_packages
import test_patch_aa10_sandbox_autoentry as retail


class CoastalSandboxTests(unittest.TestCase):
    def world_source(self):
        return (coast.prior.WORK/'assets/main-metadata/worlds/main_world/world.xml').read_bytes()

    def test_world_uses_original_sectors_and_no_other_zone(self):
        original = self.world_source()
        data, native, cells = coast.build_world(original, list(coast.STATIONS.values()))
        world = ET.fromstring(data)
        source = ET.fromstring(original).find('./ZoneList/Zone[@id="179"]/cellList')
        [zone] = world.findall('./ZoneList/Zone')
        self.assertEqual(zone.attrib['id'], '412')
        self.assertEqual(zone.attrib['name'], 'aa10_sandbox_coast')
        self.assertEqual(world.get('oceanLevel'), '100')
        self.assertEqual((world.get('cellXCount'), world.get('cellYCount')), ('16', '16'))
        self.assertEqual([s.attrib for s in source.findall('.//sector')],
                         [s.attrib for s in zone.findall('.//sector')])
        self.assertEqual(len(cells), 6)
        self.assertEqual(native.count(b', zones 412 )'), 6)
        self.assertNotIn(b'id 179', native)

    def test_off_zone_station_is_rejected(self):
        with self.assertRaisesRegex(ValueError, 'outside'):
            coast.build_world(self.world_source(), [(575, 506, 256)])

    def test_school_keeps_native_role_and_changes_only_its_position(self):
        original = (b'doodad\r\n    category 17\r\n    type 6448\r\n    family 0\r\n'
                    b'    vegetation false\r\n    pos ( x 198, y 845, z 100 )\r\n'
                    b'    ori ( x 0, y 0, z 0, w 1 )\r\n    scale 1\r\n')
        candidate = coast.add_school(original)
        self.assertEqual(candidate[:len(original)], original)
        self.assertEqual(candidate[len(original):],
                         original.replace(b'x 198, y 845', b'x 305, y 67'))
        with self.assertRaisesRegex(ValueError, 'already present'):
            coast.add_school(candidate)
        with self.assertRaisesRegex(ValueError, 'school record'):
            coast.add_school(original.replace(b'6448', b'6447'))

    def test_spanish_entry_requests_only_the_coastal_lab(self):
        source = entry.source_for_zone(entry.SOURCE.read_text(encoding='utf-8-sig'), 412)
        fixture = retail.RetailTests().widget_fixture()
        assertions = '''
local wnd=CreateServerWnd("serverWnd")
wnd:Show(true)
worldInfos={{id=1,name="Ordinary World"}}
wnd.handlers.OnUpdate(wnd,250);assert(#requests==0)
worldInfos={{id=1,name="AA10 Sandbox"}}
wnd.handlers.OnUpdate(wnd,250);assert(#requests==1)
assert(requests[1].world==1 and requests[1].zone==412)
wnd.handlers.OnUpdate(wnd,1000);assert(#requests==1)
'''
        result = subprocess.run([str(retail.LUA), '-'], input=(fixture+source+assertions).encode(),
                                capture_output=True)
        self.assertEqual(result.returncode, 0, result.stderr.decode(errors='replace'))

    def test_zone_preserves_normal_catalogue_fishing_packs(self):
        with closing(sqlite3.connect(':memory:')) as db:
            db.executescript("""
                CREATE TABLE zones (id INTEGER PRIMARY KEY, zone_key INTEGER, group_id INTEGER, name TEXT);
                INSERT INTO zones VALUES (125, 179, 5, 'w_solzreed_3');
                INSERT INTO zones VALUES (324, 411, 159, 'aa10_sandbox_lab');
                CREATE TABLE zone_groups (id INTEGER PRIMARY KEY, name TEXT, buff_id INTEGER,
                    fishing_land_loot_pack_id INTEGER, fishing_sea_loot_pack_id INTEGER);
                INSERT INTO zone_groups VALUES (5, 'w_solzreed', NULL, 11947, 11946);
                CREATE TABLE localized_texts (id INTEGER PRIMARY KEY, tbl_name TEXT,
                    tbl_column_name TEXT, idx INTEGER, en_us TEXT);
                INSERT INTO localized_texts VALUES (1, 'zones', 'display_text', 125, 'Solzreed');
                INSERT INTO localized_texts VALUES (2, 'zone_groups', 'display_text', 5, 'Solzreed Peninsula');
            """)
            rows = coast.catalog_rows(db)
        [zone] = rows['zones']
        [group] = rows['zone_groups']
        self.assertEqual((zone['zone_key'], zone['group_id']), (412, 160))
        self.assertEqual((group['fishing_land_loot_pack_id'], group['fishing_sea_loot_pack_id']), (11947, 11946))
        self.assertEqual(group['hide_world_pos'], 't')

    def test_profile_and_all_actor_offsets_bind_to_the_coastal_footprint(self):
        profile = json.loads(coast.PRESET.read_text(encoding='utf-8'))
        origin = profile['Origin']
        points = [(origin['X']-actor['Right'], origin['Y']-actor['Forward'], origin['Z']+actor['Up'])
                  for actor in profile['Dummies']+profile['Services']]
        coast.build_world(self.world_source(), points)
        self.assertEqual([actor['Forward'] for actor in profile['Dummies']], [10, 20, 30, 45])
        self.assertEqual([actor['TemplateId'] for actor in profile['Services']], [18870, 1023, 1497, 1498])

    def test_physical_copy_reuses_the_exact_prefix_and_leaves_shared_source_intact(self):
        with tempfile.TemporaryDirectory(dir=activation.ROOT/'temp') as directory:
            root = Path(directory)
            source, candidate, suffix = (root/name for name in ('old.pak', 'new.pak', 'suffix.bin'))
            original = b'unchanged payloads' + b'old index'
            source.write_bytes(original)
            suffix.write_bytes(b'new and longer index')
            expected = b'unchanged payloads' + suffix.read_bytes()
            identity = copy_packages.write_package(source, candidate, {
                'suffix_offset': len(b'unchanged payloads'),
                'package_before': activation.packages._stat(source) | {
                    'sha256': hashlib.sha256(original).hexdigest().upper()},
                'package_after': {'size': len(expected)}, 'suffix_after': {'path': str(suffix)},
            })
            self.assertEqual(source.read_bytes(), original)
            self.assertEqual(candidate.read_bytes(), expected)
            self.assertEqual(identity['sha256'], hashlib.sha256(expected).hexdigest().upper())

    def test_install_requires_explicit_authorization_before_touching_runtime(self):
        with patch.object(activation, 'launcher_lock') as lock:
            with self.assertRaisesRegex(ValueError, 'Explicit authorization'):
                activation.activate('unused', 'unused')
            lock.assert_not_called()

    def test_compose_binding_updates_the_two_private_world_mounts(self):
        volumes = [
            {'target': '/app/game/Data/compact.sqlite3', 'source': str(activation.ROOT/'compact-old')},
            {'target': '/app/game/Data/Worlds/world_spawns.json', 'source': str(activation.ROOT/'spawns-old')},
            {'target': '/app/game/ClientData', 'source': str(activation.ROOT/'client')},
        ]
        source = {'services': {'game': {'volumes': volumes}, 'db': {'image': 'original'}}}
        value = activation.compose_for_coast(source)
        target = value['services']['game']['volumes']
        self.assertEqual(Path(target[0]['source']), activation.SERVER_DATA/'compact.sqlite3')
        self.assertEqual(Path(target[1]['source']), activation.SERVER_DATA/'world_spawns.json')
        self.assertEqual(target[2], volumes[2])
        self.assertEqual(value['services']['db'], source['services']['db'])
        volumes[0]['source'] = str(activation.sandbox.PROJECT/'data/authoritative.sqlite3')
        with self.assertRaisesRegex(ValueError, 'non-sandbox'):
            activation.compose_for_coast(source)


if __name__ == '__main__':
    unittest.main()
