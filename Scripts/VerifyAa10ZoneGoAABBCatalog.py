"""Compare expanded physical pack bytes and every archived scene reference."""
import argparse
import hashlib
import json
from pathlib import Path
import struct

from VerifyAa10ZoneGoPhysicalCatalog import common, require
from VerifyAa10ZoneGoPhysicalScene import verify


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, required=True)
    parser.add_argument('--cell', type=Path, required=True)
    args = parser.parse_args()
    root = args.root
    read = lambda name: json.loads((root / name).read_text())
    compiled, loaded = read('compiled.json'), read('loaded.json')
    inputs, scene = read('inputs.json')['sources'], read('scene-1.json')
    pack = (root / 'models.pack').read_bytes()
    require(len(inputs) == len(compiled['models']) == compiled['unique_streams'] == 13, 'Thirteen-model scope')
    require(compiled['mode'] == 'compile' and loaded['mode'] == 'pack-load', 'Fresh consumer modes')
    require(common(compiled['models']) == common(loaded['models']), 'Complete retained model profiles differ')
    require(compiled['pack_sha256'] == loaded['pack_sha256'] == hashlib.sha256(pack).hexdigest(), 'Pack identity')
    require(compiled['pack_bytes'] == loaded['pack_bytes'] == len(pack), 'Pack size')
    streams, physical_bytes, aabb_models = set(), 0, 0
    for source, model in zip(inputs, compiled['models'], strict=True):
        raw = Path(source['path']).read_bytes()
        require(source['key'] == model['key'] and hashlib.sha256(raw).hexdigest() == source['sha256'] == model['source_cgf_sha256'], 'Source CGF identity')
        require(len(raw) == model['source_cgf_bytes'], 'Source CGF size')
        require(model['source_cgf_header'] == {'Magic': list(raw[:8]), 'FileType': struct.unpack_from('<I', raw, 8)[0],
                'Version': struct.unpack_from('<I', raw, 12)[0], 'TableOffset': struct.unpack_from('<I', raw, 16)[0]}, 'Raw CGF header')
        node = model['node']
        offset = node['NodeChunk']['Offset']
        require(raw[offset+16:offset+80] == bytes(node['NameRaw']), 'Node name')
        require(struct.unpack_from('<i', raw, offset+0x50)[0] == node['ArchivedMeshID'], 'Archived Mesh ID')
        require([struct.unpack_from('<I', raw, offset+x)[0] for x in [0x64,0x74,0x84,0x94,0x68,0x78,0x88,0x98,0x6c,0x7c,0x8c,0x9c]] == node['LocalMatrix34Bits'], 'Node matrix')
        for slot in model['slots']:
            src = slot['source_slot']
            if not src['Present']:
                continue
            original = raw[src['Stream']['Offset']:src['Stream']['Offset']+src['Stream']['Size']]
            stored = slot['pack_storage_span']
            body = pack[stored['Offset']:stored['Offset']+stored['Size']]
            require(body == original and hashlib.sha256(body).hexdigest() == slot['physical_sha256'], 'Physical stream bytes')
            require(bytes(src['Header40Raw']) == raw[src['SourceChunk']['Offset']:src['SourceChunk']['Offset']+40], 'Physical chunk header')
            streams.add(slot['physical_sha256'])
            physical_bytes += len(body)
            h = slot.get('physical_mesh_header')
            if h and h['TreeKindRaw'] == 1:
                require(h['FlagsRaw'] == 0x40 and slot['physical_layout']['TreeNodes'] == {'Offset':0,'Size':0}, 'CAABB remains distinct from COBB72')
                aabb_models += 1
    require(len(streams) == 13 and aabb_models == 4, 'Unique stream/tree counts')
    require((root / 'scene-1.json').read_bytes() == (root / 'scene-2.json').read_bytes() == (root / 'coverage-gate.json').read_bytes(), 'Deterministic complete strict report')
    checked = verify(args.cell, root / 'models.pack', compiled, scene)
    require(checked['brushes_catalogued'] == 84 and checked['brushes_missing'] == 32 and checked['records'] == 181, 'Expanded scene coverage')
    require(scene['coverage']['MissingModelNames'] == 10 and scene['coverage']['CataloguedModelNames'] == 13, 'Explicit missing names')
    require(scene['collision_queries_enabled'] is False and scene['native_runtime_readiness_accepted'] is False, 'Scope')
    print(json.dumps({**checked, 'models':13, 'aabb_models':4, 'streams':len(streams),
                      'physical_stream_bytes_compared':physical_bytes, 'pack_bytes':len(pack),
                      'all_pack_streams_equal_source_CGF_bytes':True, 'complete_fresh_loader_profiles_match':True}, sort_keys=True))


if __name__ == '__main__':
    main()
