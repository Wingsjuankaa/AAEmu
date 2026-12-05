"""Generate a tiny synthetic compiler fixture; never reads the retail database."""
import argparse
import json
import pathlib
import tempfile

from test_aa10_zonego_catalog import catalog, make_fixture

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--output", type=pathlib.Path, required=True)
args = parser.parse_args()
with tempfile.TemporaryDirectory() as tmp:
    source = make_fixture(pathlib.Path(tmp))
    manifest = catalog.compile_catalog(source, args.output, ("npcs",))
print(json.dumps({"synthetic_fixture_bytes": manifest["output"]["bytes"], "sha256": manifest["output"]["sha256"]}))
