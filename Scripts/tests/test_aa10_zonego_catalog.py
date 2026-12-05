import hashlib
from contextlib import closing
import importlib.util
import pathlib
import sqlite3
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parents[1] / "BuildAa10ZoneGoCatalog.py"
spec = importlib.util.spec_from_file_location("zonego_catalog", SCRIPT)
catalog = importlib.util.module_from_spec(spec)
spec.loader.exec_module(catalog)


def make_fixture(folder):
    source = folder / "synthetic.sqlite3"
    with closing(sqlite3.connect(source)) as db:
        db.execute("CREATE TABLE npcs(id INTEGER PRIMARY KEY, name TEXT, optional INTEGER, aggression BOOLEAN, scale REAL)")
        db.executemany("INSERT INTO npcs VALUES (?,?,?,?,?)", [
            (1, "NPC de prueba ñ", None, "f", 1.25),
            (5000, "NPC de prueba ñ", -9007199254740993, "t", 2.5)])
        db.commit()
    return source


class CatalogCompilerTests(unittest.TestCase):
    def test_source_unchanged_deterministic_values_and_nulls(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = pathlib.Path(tmp)
            source = make_fixture(folder)
            before = catalog.sha256(source)
            first = catalog.compile_catalog(source, folder / "first.zgpack", ("npcs",))
            second = catalog.compile_catalog(source, folder / "second.zgpack", ("npcs",))
            self.assertEqual(first["output"]["sha256"], second["output"]["sha256"])
            self.assertEqual(before, catalog.sha256(source))
            self.assertEqual(first["tables"][0]["rows"], 2)
            self.assertEqual(first["tables"][0]["columns"][2]["null_count"], 1)
            self.assertEqual(first["tables"][0]["columns"][3]["kind"], "utf8_pool_ref")
            self.assertEqual(first["interned_strings"], 3)
            self.assertFalse(first["gameplay_ready"])
            self.assertEqual((folder / "first.zgpack").stat().st_mode & 0o444, 0o444)
            self.assertEqual(hashlib.sha256((folder / "first.zgpack").read_bytes()).hexdigest(), first["output"]["sha256"])

    def test_rejects_bad_schema_blob_and_source_overwrite(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = pathlib.Path(tmp)
            source = make_fixture(folder)
            with self.assertRaises(ValueError):
                catalog.compile_catalog(source, source, ("npcs",))
            with self.assertRaises(ValueError):
                catalog.compile_catalog(source, folder / "missing.zgpack", ("absent",))
            with closing(sqlite3.connect(source)) as db:
                db.execute("UPDATE npcs SET name=? WHERE id=1", (b"opaque",))
                db.commit()
            with self.assertRaises(ValueError):
                catalog.compile_catalog(source, folder / "blob.zgpack", ("npcs",))

    def test_numeric_promotion_is_exact_or_rejected(self):
        for integer, accepted in [(3, True), (9007199254740993, False)]:
            with tempfile.TemporaryDirectory() as tmp:
                folder = pathlib.Path(tmp)
                source = folder / "numeric.sqlite3"
                with closing(sqlite3.connect(source)) as db:
                    db.execute("CREATE TABLE npcs(id INTEGER PRIMARY KEY, value)")
                    db.executemany("INSERT INTO npcs VALUES (?,?)", [(1, integer), (2, 1.5)])
                    db.commit()
                if accepted:
                    result = catalog.compile_catalog(source, folder / "numeric.zgpack", ("npcs",))
                    self.assertEqual(result["tables"][0]["columns"][1]["kind"], "float64")
                else:
                    with self.assertRaises(ValueError):
                        catalog.compile_catalog(source, folder / "numeric.zgpack", ("npcs",))


if __name__ == "__main__":
    unittest.main()
