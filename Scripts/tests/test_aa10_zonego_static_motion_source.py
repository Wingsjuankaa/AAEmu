import copy
import struct
import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location("motion_source", Path(__file__).resolve().parents[1] / "BuildAa10ZoneGoStaticMotionSource.py")
source = importlib.util.module_from_spec(spec)
spec.loader.exec_module(source)


def inputs():
    identity = "game/model.cgf "
    placements = {"input_sha256": "cell", "record_count": 5,
                  "tables": [{"raw_records_hex": [(b"\0" * 4 + identity.encode() + b"\0").hex()]}],
                  "records": [{"kind": 1, "model_index": 0},
                              {"kind": 11, "raw_sha256": "water", "volume_type_raw": 2, "point_counts_u32": [3, 3],
                               "point_streams_bits": [[[0, 0, 0]] * 3, [[0, 0, 0]] * 3]},
                              {"kind": 13, "raw_sha256": "road", "point_count_raw_i32": 4, "point_streams_bits": [[[0, 0, 0]] * 4]},
                              {"kind": 9, "raw_sha256": "decal"}, {"kind": 2}]}
    bounds = {"schema": "aa10-zone142-brush-vegetation-enclosures-v1", "unknown_models": {}, "whole_scene_admitted": False,
              "source_records": 2, "records": [
                  {"record_row": 0, "kind": 1, "key": identity, "status": "Bounded_CompiledArchive_RNE_Profile", "parts": [], "all_helpers_and_slots_retained": True},
                  {"record_row": 4, "kind": 2, "key": "game/tree.cgf", "status": "NoArchivedPhysicalShapes_ConditionalKnownProducerAbsence", "parts": []}]}
    native = {"schema": "aa10-initial-water2-road13-motion-channel-qualification-v1", "accepted_motion_source_component": True,
              "fresh_activation_profile": "aa10-initial-water2-road13-v1", "motion_entity_mask": 0x10107,
              "placement_reference_SHA256": "placements", "brush_vegetation_SHA256": "bounds", "source_cell_SHA256": "cell",
              "water": {"physical_class": 5, "class_selected": False}}
    return placements, bounds, native


class StaticMotionSource(unittest.TestCase):
    def compile(self, p, b, n):
        return source.compile_source(p, b, n, "placements", "bounds", .5775)

    def test_river3_empty_or_even_contour_requires_native_contract_and_preserves_channel(self):
        p,b,n=inputs();n["fresh_activation_profile"]="aa10-initial-water2-river3-road13-v1"
        n["river3_empty_contour"]={"constructor":"300f6cf0","primary":"300f8730","primary_create_physics":0,
            "secondary_physics_stream_count":0,"fresh_physics_data_null":True,"fresh_physical_entity_null":True,"global_NoGeometry":False}
        n["river3_physics_contour"]={"secondary":"300f9a80","minimum_points":4,"even_points":True,
            "physicalize":"300f5e90","physical_class":5,"global_NoGeometry":False}
        r=p["records"][1];r["volume_type_raw"]=3
        for count in (0,138,214):
            r["point_counts_u32"]=[4,count];r["point_streams_bits"]=[[[0,0,0]]*4,[[0,0,0]]*count]
            value=self.compile(p,b,n)["records"][1]
            self.assertEqual(value["volume_type"],3);self.assertEqual(value["archived_physics_points"],count)
            self.assertEqual(value.get("excluded_physical_class",0),5 if count else 0)
        for count in (1,2,3,139,4098):
            r["point_counts_u32"]=[4,count];r["point_streams_bits"]=[[[0,0,0]]*4,[[0,0,0]]*count]
            with self.subTest(count=count),self.assertRaises(ValueError):self.compile(p,b,n)
        r["point_counts_u32"]=[4,0];r["point_streams_bits"]=[[[0,0,0]]*4,[]]
        for key in ("river3_empty_contour","river3_physics_contour"):
            bad=copy.deepcopy(n);del bad[key]
            with self.assertRaises(ValueError):self.compile(p,b,bad)
        legacy=copy.deepcopy(n);legacy["fresh_activation_profile"]="aa10-initial-water2-road13-v1"
        with self.assertRaises(ValueError):self.compile(p,b,legacy)
        r["point_streams_bits"][0][0][0]=0x7f800000
        with self.assertRaises(ValueError):self.compile(p,b,n)

    def test_complete_join_preserves_identity_and_limits_class_exclusion(self):
        result = self.compile(*inputs())
        self.assertEqual([r["record_row"] for r in result["records"]], list(range(5)))
        self.assertEqual(result["records"][0]["key"], "game/model.cgf ")
        self.assertEqual(result["records"][1]["excluded_physical_class"], 5)
        self.assertEqual(result["query_entity_mask"] & (1 << 5), 0)
        self.assertEqual(result["records"][2]["status"], "NoArchivedRoadCollision_FreshCompiledProfile")

    def test_generic_cell_requires_its_own_qualified_enclosures(self):
        p, b, n = inputs()
        legacy = self.compile(p, b, n)
        b.update(schema="aa10-cell-brush-vegetation-enclosures-v1", source_cell_SHA256="cell")
        self.assertEqual(self.compile(p, b, n), legacy)
        # Even a matching new native channel cannot reuse another cell's bounds.
        p["input_sha256"] = n["source_cell_SHA256"] = "another-cell"
        with self.assertRaises(ValueError): self.compile(p, b, n)
        b["source_cell_SHA256"] = "another-cell"
        self.compile(p, b, n)
        del b["source_cell_SHA256"]
        with self.assertRaises(ValueError): self.compile(p, b, n)

    def test_unknown_cell_schema_never_grants_qualification(self):
        p, b, n = inputs()
        b.update(schema="unqualified", source_cell_SHA256="cell")
        with self.assertRaises(ValueError): self.compile(p, b, n)

    def test_missing_or_foreign_physical_join_never_becomes_empty(self):
        for mutation in ["missing", "duplicate", "identity", "kind"]:
            p, b, n = inputs()
            if mutation == "missing":
                b["records"].pop()
                b["source_records"] = 1
            elif mutation == "duplicate":
                b["records"].append(copy.deepcopy(b["records"][0]))
            elif mutation == "identity":
                b["records"][0]["key"] = "game/model.cgf"
            else:
                b["records"][0]["kind"] = 2
            with self.assertRaises(ValueError):
                self.compile(p, b, n)

    def test_unsupported_or_nonfinite_reference_rejects_complete_pack(self):
        for mutation in ["volume", "nonfinite", "point_count", "unknown_kind", "unqualified", "wrong_source", "wrong_mask"]:
            p, b, n = inputs()
            if mutation == "volume": p["records"][1]["volume_type_raw"] = 1
            elif mutation == "nonfinite": p["records"][1]["point_streams_bits"][0][0] = [0x7f800000, 0, 0]
            elif mutation == "point_count": p["records"][2]["point_count_raw_i32"] = 6
            elif mutation == "unknown_kind": p["records"][3]["kind"] = 14
            elif mutation == "unqualified": n["accepted_motion_source_component"] = False
            elif mutation == "wrong_source": n["brush_vegetation_SHA256"] = "other"
            else: n["motion_entity_mask"] |= 1 << 5
            with self.assertRaises(ValueError):
                self.compile(p, b, n)

    def test_declared_sha_rejects_changed_input_before_compilation(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "input.json"
            path.write_bytes(b"{}")
            with self.assertRaises(ValueError):
                source.read_declared(path, "0" * 64)


    def auxiliary_inputs(self):
        p, b, n = inputs()
        row = b["records"][1]
        row.update(key=source.AUX_KEY, status="Bounded_CompiledArchive_RNE_Profile",
                   all_helpers_and_slots_retained=True,
                   parts=[{"physical_id": 40, "node_id": 42, "mesh_id": 41, "slot": 0},
                          {"physical_id": 69, "node_id": 71, "mesh_id": 70, "slot": 1}])
        q = {"schema": source.AUX_PROFILE, "source_cgf_SHA256": source.AUX_CGF_SHA,
             "binding": [69, 71, 70, 1], "key": source.AUX_KEY,
             "native_auxiliary_add_geometry_flags": list(source.AUX_FLAGS),
             "AddGeometry": {"primary_offset": 0x44, "stored_mask": 0xfffdffff, "optional_or": 0x400000},
             "PWI": {"requireAll": 0, "requireAny": 3}, "RWI": {"requireAll": 2, "requireAny": 0xfdff}}
        return p, b, n, q

    def test_auxiliary_profile_retains_raw_parts_without_mutating_bounds(self):
        p, b, n, q = self.auxiliary_inputs()
        before = copy.deepcopy(b)
        result = self.compile(p, b, n)
        raw = copy.deepcopy(result["records"])
        self.assertEqual(source.apply_auxiliary_query_profile(result, q), 1)
        self.assertEqual(b, before)
        self.assertEqual(result["schema"], "aa10-compiled-static-motion-enclosure-v3")
        for row, expected in zip(result["records"], raw):
            for part in row["parts"]:
                part.pop("native_auxiliary_add_geometry_flags", None)
            self.assertEqual(row, expected)

    def test_auxiliary_query_cannot_clear_other_bindings_or_channels(self):
        for mutate in (
            lambda q: q.update(schema="other"),
            lambda q: q.update(source_cgf_SHA256="0" * 64),
            lambda q: q.update(binding=[69, 71, 70, 0]),
            lambda q: q.update(key="other.cgf"),
            lambda q: q["native_auxiliary_add_geometry_flags"].__setitem__(0, 2),
            lambda q: q["PWI"].update(requireAny=0),
            lambda q: q["RWI"].update(requireAll=0),
            lambda q: q["AddGeometry"].update(stored_mask=0xffffffff),
        ):
            p, b, n, q = self.auxiliary_inputs()
            result = self.compile(p, b, n)
            before = copy.deepcopy(result)
            mutate(q)
            with self.assertRaises(ValueError):
                source.apply_auxiliary_query_profile(result, q)
            self.assertEqual(result, before)


class BigFirAuxiliaryQualification(unittest.TestCase):
    def fixture(self):
        old=StaticMotionSource();p,b,n,q=old.auxiliary_inputs();result=old.compile(p,b,n);source.apply_auxiliary_query_profile(result,q)
        result['records'].append(dict(record_row=99,kind=2,key=source.BIGFIR_KEY,parts=[
            dict(physical_id=34,node_id=37,mesh_id=36,slot=0),dict(physical_id=35,node_id=37,mesh_id=36,slot=1),dict(physical_id=56,node_id=58,mesh_id=57,slot=1)]))
        q=dict(schema=source.BIGFIR_PROFILE,key=source.BIGFIR_KEY,source_cgf_SHA256=source.BIGFIR_CGF_SHA,binding=[56,58,57,1],native_auxiliary_add_geometry_flags=[0x8000],top_binding=[35,37,36,1],top_native_auxiliary_add_geometry_flags=[0x8000,0x200000,0x202000,0x300000,0x302000,0x304000,0x306000],AddGeometry={'primary_offset':68,'stored_mask':0xfffdffff,'optional_or':0x400000},PWI={'requireAll':0,'requireAny':3},RWI={'requireAll':2,'requireAny':0xfdff})
        return result,q

    def test_exact_bigfir_helper_is_tagged_without_erasing_other_parts(self):
        result,q=self.fixture();raw=copy.deepcopy(result['records']);self.assertEqual(source.apply_bigfir_auxiliary_query_profile(result,q),1)
        self.assertEqual(result['schema'],'aa10-compiled-static-motion-enclosure-v4');self.assertEqual(result['part_selection_profile'],source.TREE_AUX_PROFILE)
        result['records'][-1]['parts'][-1].pop('native_auxiliary_add_geometry_flags');result['records'][-1]['parts'][1].pop('native_auxiliary_add_geometry_flags');self.assertEqual(result['records'],raw)

    def test_other_part_flags_query_or_source_cannot_borrow_permission(self):
        for mutate in [lambda q:q.update(binding=[35,37,36,1]),lambda q:q.update(source_cgf_SHA256='0'*64),
                       lambda q:q.update(native_auxiliary_add_geometry_flags=[2]),lambda q:q['PWI'].update(requireAny=0),
                       lambda q:q['RWI'].update(requireAll=0),lambda q:q['AddGeometry'].update(optional_or=0),lambda q:q.update(key='other'),
                       lambda q:q.update(top_binding=[34,37,36,0]),lambda q:q['top_native_auxiliary_add_geometry_flags'].pop()]:
            result,q=self.fixture();before=copy.deepcopy(result);mutate(q)
            with self.assertRaises(ValueError):source.apply_bigfir_auxiliary_query_profile(result,q)
            self.assertEqual(result,before)


class IndexedPartQualification(unittest.TestCase):
    def fixture(self):
        cell = "0275451b7b4f1f36aefa30c98bc7267c2eccd8eade3f4d52e000cb553fd2df38"
        blob = "7964c7e83712f260b54c0901f72fe1c222ce8ffd2f46adef29bb8f554e7bc52c"
        bits = [[0, struct.unpack("<I", struct.pack("<f", 1))[0]]] * 3
        rows = [None] * 1885
        records = []
        for row in (1592, 1884):
            rows[row] = {"record_row": row, "kind": 1, "key": "game/objects/env/01_nuia/01_sol/sol_crescent_slum_c.cgf",
                         "parts": [{"physical_id": 35, "node_id": 37, "mesh_id": 36, "slot": 0, "enclosure": [0,0,0,10,10,10]}]}
            records.append({"record_row": row, "binding": [row,35,37,36,0], "blob_SHA256": blob,
                            "source_vertices": 190, "source_triangles": 110, "vertex_map_applied": True, "pose_families": 4,
                            "triangles": [{"face": i, "enclosure": [0,0,0,1,1,1], "interval_bits": copy.deepcopy(bits)} for i in range(110)]})
        return ({"source_cell_SHA256": cell, "source_enclosures_SHA256": "bounds", "records": rows},
                {"schema": "source-indexed-part-triangle-enclosures-v1", "cell_SHA256": cell, "source_bounds_SHA256": "bounds", "records": records})

    def test_silo_profile_keeps_all929_faces_and_rejects_slum_binding(self):
        data, proof = self.fixture()
        cell = "f4feb3aa9d442dbf34eaa9dade5850c0511b155bc2a69ed733edef0f598b30d1"
        data["source_cell_SHA256"] = proof["cell_SHA256"] = cell
        row = copy.deepcopy(data["records"][1592]); row["record_row"] = 809
        row["key"] = "game/objects/env/01_nuia/01_sol/sol_silohouse_a.cgf"
        part = row["parts"][0];part.update(physical_id=33,node_id=35,mesh_id=34)
        data["records"] = [None] * 810;data["records"][809] = row
        record = proof["records"][0];record.update(record_row=809,binding=[809,33,35,34,0],
            blob_SHA256="cff2956a6366b913e14a1f9fdd636abf036b29e5298a6e99f8bd4eff9de52009",source_vertices=1466,source_triangles=929)
        record["triangles"] = [copy.deepcopy(record["triangles"][0]) for _ in range(929)]
        for i,t in enumerate(record["triangles"]):t["face"] = i
        proof["records"] = [record]
        self.assertEqual(source.apply_indexed_triangle_enclosures(data, proof), 1)
        self.assertEqual(len(part["indexed_triangles"]["interval_bits"]), 929)
        del part["indexed_triangles"];record["binding"] = [809,35,37,36,0]
        with self.assertRaises(ValueError):source.apply_indexed_triangle_enclosures(data, proof)

    def test_complete_indexed_mesh_and_source_binding(self):
        data, proof = self.fixture()
        self.assertEqual(source.apply_indexed_triangle_enclosures(data, proof), 2)
        self.assertEqual(len(data["records"][1592]["parts"][0]["indexed_triangles"]["interval_bits"]), 110)
        for mutate in (
                lambda p: p.update(cell_SHA256="other"),
                lambda p: p.update(source_bounds_SHA256="other"),
                lambda p: p["records"].pop(),
                lambda p: p["records"][0].update(binding=[1592,35,37,36,1]),
                lambda p: p["records"][0].update(vertex_map_applied=False),
                lambda p: p["records"][0].update(pose_families=3),
                lambda p: p["records"][0]["triangles"].pop(),
                lambda p: p["records"][0]["triangles"][0].update(face=1),
                lambda p: p["records"][0]["triangles"][0].update(enclosure=[0,0,0,2,1,1]),
                lambda p: p["records"][0]["triangles"][0]["interval_bits"][0].__setitem__(0, 0x7fc00000)):
            data, proof = self.fixture(); mutate(proof)
            with self.assertRaises(ValueError): source.apply_indexed_triangle_enclosures(data, proof)

    def test_oak_refinement_retains_all_faces_and_requires_vegetation_binding(self):
        data, proof = self.fixture()
        cell = "fc43db6c0058f3d6010342ebff4ca110887dff4dc037ebae291c132297856d90"
        data["source_cell_SHA256"] = proof["cell_SHA256"] = cell
        row = copy.deepcopy(data["records"][1592])
        row.update(record_row=1649, kind=2, key="game/objects/env/05_nature/03_temp/temp_tree_oak02.cgf")
        part = row["parts"][0]; part.update(physical_id=24, node_id=26, mesh_id=25)
        data["records"] = [None] * 1650; data["records"][1649] = row
        record = proof["records"][0]
        record.update(record_row=1649, binding=[1649,24,26,25,0], source_vertices=2907, source_triangles=168,
                      blob_SHA256="deee583a215c941df7b46f6824624e27b6685300fd1827af03e079d844bdb6d0")
        record["triangles"] = [copy.deepcopy(record["triangles"][0]) for _ in range(168)]
        for i, triangle in enumerate(record["triangles"]): triangle["face"] = i
        proof["records"] = [record]
        before = copy.deepcopy(part)
        self.assertEqual(source.apply_indexed_triangle_enclosures(data, proof), 1)
        self.assertEqual(len(part["indexed_triangles"]["interval_bits"]), 168)
        del part["indexed_triangles"]
        self.assertEqual(part, before)
        for mutate in (lambda p: p["records"][0]["triangles"].pop(),
                       lambda p: p["records"][0].update(blob_SHA256="0" * 64),
                       lambda p: p["records"][0].update(binding=[1649,24,26,25,1])):
            bad = copy.deepcopy(proof); mutate(bad)
            with self.assertRaises(ValueError): source.apply_indexed_triangle_enclosures(data, bad)
        row["kind"] = 1
        with self.assertRaises(ValueError): source.apply_indexed_triangle_enclosures(data, proof)

    def test_three_original_oak_instances_require_their_complete_distinct_bindings(self):
        data,proof=self.fixture()
        data['source_cell_SHA256']=proof['cell_SHA256']='fc43db6c0058f3d6010342ebff4ca110887dff4dc037ebae291c132297856d90'
        base=copy.deepcopy(data['records'][1592]);record=copy.deepcopy(proof['records'][0])
        record.update(source_vertices=2907,source_triangles=168,blob_SHA256='deee583a215c941df7b46f6824624e27b6685300fd1827af03e079d844bdb6d0')
        record['triangles']=[copy.deepcopy(record['triangles'][0]) for _ in range(168)]
        for i,t in enumerate(record['triangles']):t['face']=i
        data['records']=[None]*1659;proof['records']=[]
        for row_id in [1649,1657,1658]:
            row=copy.deepcopy(base);row.update(record_row=row_id,kind=2,key='game/objects/env/05_nature/03_temp/temp_tree_oak02.cgf')
            row['parts'][0].update(physical_id=24,node_id=26,mesh_id=25)
            data['records'][row_id]=row
            item=copy.deepcopy(record);item.update(record_row=row_id,binding=[row_id,24,26,25,0]);proof['records'].append(item)
        original=copy.deepcopy(data)
        self.assertEqual(source.apply_indexed_triangle_enclosures(data,proof),3)
        for row_id in [1649,1657,1658]:self.assertEqual(data['records'][row_id]['parts'][0]['indexed_triangles']['count'],168)
        for mutate in [lambda p:p['records'].pop(),lambda p:p['records'][1].update(record_row=1649,binding=[1649,24,26,25,0]),
                       lambda p:p['records'][2].update(record_row=1659,binding=[1659,24,26,25,0]),
                       lambda p:p['records'][1].update(blob_SHA256='0'*64),lambda p:p['records'][1]['triangles'].pop()]:
            bad=copy.deepcopy(proof);mutate(bad)
            with self.assertRaises(ValueError):source.apply_indexed_triangle_enclosures(copy.deepcopy(original),bad)


    def area4904_fixture(self):
        data,proof=self.fixture()
        data['source_cell_SHA256']=proof['cell_SHA256']='fc43db6c0058f3d6010342ebff4ca110887dff4dc037ebae291c132297856d90'
        base=copy.deepcopy(data['records'][1592]);template=copy.deepcopy(proof['records'][0]);data['records']=[None]*1682;proof['records']=[]
        targets=[(r,24,26,25,0,2907,168,2,'game/objects/env/05_nature/03_temp/temp_tree_oak02.cgf','deee583a215c941df7b46f6824624e27b6685300fd1827af03e079d844bdb6d0') for r in [1649,1657,1658,1489,1496]]
        targets.append((1681,34,37,36,0,1437,80,2,'game/objects/env/05_nature/04_subpol/sub_tree_bigfir01.cgf','77c58de6d904e9f7902e57ca3b79bdadaba5e1476a2fd1f1dee3c780c8c20505'))
        targets.extend((r,32,34,33,0,686,1182,1,'game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.cgf','a46beb302e9a175bc91c330fb6e21f6e44b1b624b01114fd53ac515503799908') for r in [1497,1498])
        for row_id,pid,nid,mid,slot,nv,nt,kind,key,sha in targets:
            row=copy.deepcopy(base);row.update(record_row=row_id,kind=kind,key=key)
            row['parts'][0].update(physical_id=pid,node_id=nid,mesh_id=mid,slot=slot);data['records'][row_id]=row
            item=copy.deepcopy(template);item.update(record_row=row_id,binding=[row_id,pid,nid,mid,slot],blob_SHA256=sha,source_vertices=nv,source_triangles=nt)
            item['triangles']=[dict(copy.deepcopy(template['triangles'][0]),face=i) for i in range(nt)];proof['records'].append(item)
        return data,proof

    def test_area4904_keeps_complete_original_oak_and_rock_faces(self):
        data,proof=self.area4904_fixture();bounds=copy.deepcopy(data)
        self.assertEqual(source.apply_indexed_triangle_enclosures(data,proof),8)
        for record in proof['records']:
            part=data['records'][record['record_row']]['parts'][0]
            self.assertEqual(part['indexed_triangles']['count'],record['source_triangles'])
            self.assertEqual(part['enclosure'],bounds['records'][record['record_row']]['parts'][0]['enclosure'])
        self.assertEqual(data['records'][1497]['parts'][0]['indexed_triangles']['count'],1182)

    def test_area4904_cannot_drop_rock_faces_change_bindings_or_substitute_geometry(self):
        for mutate in [lambda p:p['records'].pop(),lambda p:p['records'][-1]['triangles'].pop(),
                       lambda p:p['records'][-1].update(source_triangles=1181),lambda p:p['records'][-1].update(source_vertices=687),
                       lambda p:p['records'][-1].update(blob_SHA256='0'*64),lambda p:p['records'][-1].update(binding=[1498,32,34,33,1]),
                       lambda p:p['records'][-1].update(record_row=1497,binding=[1497,32,34,33,0]),
                       lambda p:p['records'][-1]['triangles'][0].update(face=1),
                       lambda p:p['records'][-1].update(pose_families=1),lambda p:p['records'][-1].update(vertex_map_applied=False)]:
            data,proof=self.area4904_fixture();mutate(proof)
            with self.assertRaises(ValueError):source.apply_indexed_triangle_enclosures(data,proof)
        data,proof=self.area4904_fixture();data['records'][1497]['kind']=2
        with self.assertRaises(ValueError):source.apply_indexed_triangle_enclosures(data,proof)


class GalleonIndexedPartQualification(unittest.TestCase):
    def fixture(self):
        cell="13ba1e2736fd39a8b002f747fa44affd902cc1cf54510f13ba95685a6363678b"
        rows=[None]*182;parts=[];records=[];bits=[[0,0x3f800000]]*3
        for pid,nid,mid,nv,nt,sha in [
            (216,218,217,2890,20,"03543031b87852e022ffd439b327110a36d8b91db0f6c811b2d7d57271d4d858"),
            (226,228,227,6675,20,"27f033eeb0e37043c7b25ce551a705511f931e74f8f26afabe0433f93517f84a"),
            (236,238,237,12961,68,"7210c7aa8c556d5539aa90a2cc78e30c5f7cacf30424efd6102cc34e7501c91d")]:
            parts.append(dict(physical_id=pid,node_id=nid,mesh_id=mid,slot=0,enclosure=[0,0,0,10,10,10]))
            records.append(dict(record_row=181,binding=[181,pid,nid,mid,0],blob_SHA256=sha,source_vertices=nv,source_triangles=nt,
                vertex_map_applied=True,pose_families=4,triangles=[dict(face=i,enclosure=[0,0,0,1,1,1],interval_bits=copy.deepcopy(bits)) for i in range(nt)]))
        rows[181]=dict(record_row=181,kind=1,key="game/objects/env/06_unit/01_ship/galleon/galleon_body.cgf",parts=parts)
        return (dict(source_cell_SHA256=cell,source_enclosures_SHA256="bounds",records=rows),
            dict(schema="source-indexed-part-triangle-enclosures-v1",cell_SHA256=cell,source_bounds_SHA256="bounds",records=records))

    def test_three_distinct_source_bindings_on_same_placement_keep_all108_faces(self):
        data,proof=self.fixture();original=copy.deepcopy(data)
        self.assertEqual(source.apply_indexed_triangle_enclosures(data,proof),3)
        self.assertEqual([p['indexed_triangles']['count'] for p in data['records'][181]['parts']],[20,20,68])
        for part in data['records'][181]['parts']:part.pop('indexed_triangles')
        self.assertEqual(data,original)

    def test_missing_duplicate_or_substituted_ship_part_and_face_loss_rejected(self):
        for change in (lambda p:p['records'].pop(),lambda p:p['records'].__setitem__(1,copy.deepcopy(p['records'][0])),
            lambda p:p['records'][1].update(binding=[181,236,238,237,0]),
            lambda p:p['records'][0].update(blob_SHA256='0'*64),lambda p:p['records'][2]['triangles'].pop(),
            lambda p:p['records'][2].update(pose_families=3),lambda p:p['records'][0].update(vertex_map_applied=False)):
            data,proof=self.fixture();change(proof)
            with self.assertRaises(ValueError):source.apply_indexed_triangle_enclosures(data,proof)



class ArchivedQueryBudgetTests(unittest.TestCase):
    def fixture(self):
        return dict(schema="aa10-cell015014-route-static-enclosure-admission-v1",source_records=2,
            records=[dict(record_row=0,parts=[dict(enclosure=[-1,-1,0,1,1,2],interval_bits=[[0,0]])]),dict(record_row=1,parts=[])],
            model_errors={},conditional_terrain_records=0,unknown_records=0,radius_RNE32_bits=0x3f000000,
            additional_XY_margin_m=.01,route_source={"SHA256":"earlier"},segments=[{"static_XY_superset_admitted":True}],all_segments_admitted=True)

    def test_radius_budget_preserves_geometry_and_does_not_inherit_clearance(self):
        original=self.fixture();before=copy.deepcopy(original)
        result=source.requalify_archived_query_budget(original,source.ARCHIVED_SOURCE_SHA256,1.1)
        self.assertEqual(original,before);self.assertEqual(result['records'],original['records'])
        self.assertEqual(result['additional_XY_margin_m'],original['additional_XY_margin_m'])
        self.assertEqual(result['radius_RNE32_bits'],struct.unpack('<I',struct.pack('<f',1.1))[0])
        self.assertFalse(result['all_segments_admitted']);self.assertEqual(result['segments'],[])
        self.assertTrue(result['previous_route_evidence']['all_segments_admitted'])
        self.assertEqual(result['previous_route_evidence']['radius_RNE32_bits'],0x3f000000)
        self.assertEqual(result['previous_route_evidence']['segments'],original['segments'])

    def test_unknown_incomplete_or_invalid_budget_is_rejected(self):
        for radius in [True,0,-1,101,1e40,1e-50,float('nan'),float('inf')]:
            with self.assertRaises(ValueError):source.requalify_archived_query_budget(self.fixture(),source.ARCHIVED_SOURCE_SHA256,radius)
        with self.assertRaises(ValueError):source.requalify_archived_query_budget(self.fixture(),'0'*64,1.1)
        for change in [lambda d:d.update(schema='unknown'),lambda d:d.update(source_records=3),lambda d:d.update(unknown_records=1),lambda d:d.update(conditional_terrain_records=1),lambda d:d.update(model_errors={'unknown':'shape'})]:
            d=self.fixture();change(d)
            with self.assertRaises(ValueError):source.requalify_archived_query_budget(d,source.ARCHIVED_SOURCE_SHA256,1.1)

    def test_cli_authenticates_original_bytes_before_replacing_output(self):
        with tempfile.TemporaryDirectory() as folder:
            p=Path(folder)/'unknown.json';p.write_bytes(b'{}');out=Path(folder)/'keep.json';out.write_bytes(b'keep')
            args=['compiler','--archived-source',str(p),'--archived-source-sha256',source.ARCHIVED_SOURCE_SHA256,'--radius','1.1','--output',str(out)]
            with mock.patch('sys.argv',args),self.assertRaises(ValueError):source.main()
            self.assertEqual(out.read_bytes(),b'keep');self.assertEqual(p.read_bytes(),b'{}')


if __name__ == "__main__":
    unittest.main()
