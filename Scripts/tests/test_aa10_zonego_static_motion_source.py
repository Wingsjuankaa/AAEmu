import copy
import importlib.util
from pathlib import Path
import tempfile
import unittest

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


if __name__ == "__main__":
    unittest.main()
