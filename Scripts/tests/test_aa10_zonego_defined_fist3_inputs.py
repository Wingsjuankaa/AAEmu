"""Input integrity only; these synthetic cases claim no geometry or World proof."""
import hashlib
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import RunAa10ZoneGoAutonomyProof as runner


class DefinedFist3InputTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name).resolve()
        self.output = self.root / "artifacts/zonego"
        self.output.mkdir(parents=True)
        repo = Path(__file__).resolve().parents[2]
        self.files = {}
        for name, relative in [
            ("definition", "AAEmu.ZoneGo/internal/entity/testdata/hold-position-defined-fist3-source.v1.json"),
            ("qualification", "AAEmu.ZoneGo/internal/lab/testdata/hold-defined-fist3-qualification.v1.json"),
        ]:
            path = self.output / (name + ".json")
            path.write_bytes((repo / relative).read_bytes())
            self.files[name] = self.record(path)
        geometry = self.output / "geometry.json"
        geometry.write_text(json.dumps({"Catalog": {"path": "/unused", "sha256": "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7"},
            "Definition": self.files["definition"]}), encoding="utf-8")
        self.files["geometry_inputs"] = self.record(geometry)
        self.manifest = self.output / "inputs.json"

    @staticmethod
    def record(path):
        return dict(path=str(path), sha256=hashlib.sha256(path.read_bytes()).hexdigest())

    def load(self):
        self.manifest.write_text(json.dumps(dict(schema="source-qualified-hold-defined-fist3-population-v1", files=self.files)), encoding="utf-8")
        with patch.object(runner, "ROOT", self.root):
            return runner.load_hold_defined_fist3_inputs(self.manifest, self.record(self.manifest)["sha256"])

    def test_known_bytes_map_without_copying_per_actor(self):
        _, certificate, sources, by_sha, geometry = self.load()
        self.assertEqual(sum(len(g["Spawns"]) for g in certificate["Groups"]), 3)
        self.assertEqual(len(sources), 4)
        self.assertEqual(len(by_sha), 3)
        self.assertEqual(geometry["Catalog"]["path"], "/inputs/guard-catalog.zgpack")
        self.assertEqual(geometry["Definition"]["path"], "/hold-defined-fist3/" + self.files["definition"]["sha256"])

    def test_changed_source_rejected_even_when_a_new_hash_is_declared(self):
        path = Path(self.files["definition"]["path"])
        path.write_text("{}", encoding="utf-8")
        self.files["definition"] = self.record(path)
        with self.assertRaises(AssertionError): self.load()

    def test_cached_identity_never_trusts_corrupt_file(self):
        Path(self.files["definition"]["path"]).write_bytes(b"{}")
        with self.assertRaises(AssertionError): self.load()

    def test_path_outside_root_rejected(self):
        self.files["definition"]["path"] = str(Path(__file__).resolve())
        with self.assertRaises(AssertionError): self.load()

    def test_unknown_asset_reference_has_no_default(self):
        path = Path(self.files["geometry_inputs"]["path"])
        path.write_text(json.dumps({"Unknown": dict(path="/unused", sha256="0"*64)}), encoding="utf-8")
        self.files["geometry_inputs"] = self.record(path)
        with self.assertRaises(AssertionError): self.load()

    def test_unknown_large_asset_does_not_borrow_movement_budget(self):
        path = self.output / "large.bin"
        path.write_bytes(b"x"*((2 << 20)+1))
        self.files["unknown"] = self.record(path)
        with self.assertRaises(AssertionError): self.load()

    def multi_owner_source(self):
        repo=Path(__file__).resolve().parents[2]
        path=Path(self.files["qualification"]["path"])
        path.write_bytes((repo/"AAEmu.ZoneGo/internal/lab/testdata/hold-defined-fist3-qualification.v2.json").read_bytes())
        self.files["qualification"]=self.record(path)
        self.files["geometry133_inputs"]=self.files["geometry_inputs"].copy()

    def test_multi_owner_qualification_keeps_independent_original_slots(self):
        self.multi_owner_source()
        _,cert,_,_,_=self.load()
        descriptors=runner.hold_defined_fist_descriptors(cert)
        self.assertEqual([(d["owner_zone_id"],d["slot"]) for d in descriptors],[(179,10),(179,11),(179,12),(133,0),(133,1)])
        self.assertEqual([(d["template_id"],d["spawner_id"]) for d in descriptors[-2:]],[(5121,583),(647,628)])

    def test_multi_owner_source_requires_its_geometry_case(self):
        self.multi_owner_source()
        del self.files["geometry133_inputs"]
        with self.assertRaises(AssertionError):self.load()

    def test_legacy_qualification_cannot_lend_membership_to_another_case(self):
        self.files["geometry133_inputs"]=self.files["geometry_inputs"].copy()
        with self.assertRaises(AssertionError):self.load()


if __name__ == "__main__":
    unittest.main()
