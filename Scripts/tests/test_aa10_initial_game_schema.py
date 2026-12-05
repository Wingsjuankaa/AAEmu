"""Prevent fresh installs skipping persistent feature tables in 2026 updates."""
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[2]
CREATE = re.compile(r"CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?`?(\w+)`?", re.I)


class InitialGameSchemaTests(unittest.TestCase):
    def test_persistent_feature_tables_exist_before_migrations_are_marked_installed(self):
        initial = set(CREATE.findall((ROOT / "SQL/aaemu_game.sql").read_text(encoding="utf-8-sig")))
        missing = {}
        for path in sorted((ROOT / "SQL/updates").glob("2026-*_aaemu_game*.sql")):
            needed = set(CREATE.findall(path.read_text(encoding="utf-8-sig"))) - initial
            if needed:
                missing[path.name] = sorted(needed)
        self.assertFalse(missing, f"Fresh schema skips feature migrations: {missing}")


if __name__ == "__main__":
    unittest.main()
