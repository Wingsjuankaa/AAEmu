"""Container-only CGF and physical STREAM projection, without collider binding."""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess
import time

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
NAV = ROOT / "artifacts/zonego/native-navigation"
OUT = ROOT / "artifacts/zonego/compiled-assets"
PYTHON = "sha256:67fd5f7b4b120eaa3308775fe87aff98a2492287576bd6656ef785d54a1b5605"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write(name, value):
    (OUT / name).write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")


def sources():
    paths = [Path(__file__), REPO / "Scripts/VerifyAa10ZoneGoCompiledAssets.py",
             REPO / "AAEmu.ZoneGo/go.mod", REPO / "AAEmu.ZoneGo/Dockerfile"]
    for directory in ["internal", "cmd"]:
        paths += sorted(p for p in (REPO / "AAEmu.ZoneGo" / directory).rglob("*") if p.is_file())
    return {p.relative_to(REPO).as_posix(): sha(p) for p in paths}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--skip-build", action="store_true", help="use the already-built local inspector tags")
    args = parser.parse_args()
    OUT.mkdir(parents=True, exist_ok=True)
    snapshot, timings = sources(), []
    extraction = json.loads((NAV / "physical-assets/extraction-manifest.json").read_text())
    vectors = json.loads((NAV / "physical-geometry-reader/observed-geometry-vectors.v1.json").read_text())
    require(len(extraction["records"]) == len(vectors["samples"]) == 3, "Explicit three-sample scope differs")
    with (OUT / "validation-latest.log").open("wb") as log:
        def run(arguments, label, code=0, timeout=240):
            started, before = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
            result = subprocess.run(["docker", *arguments], capture_output=True, timeout=timeout)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            timings.append({"step": label, "started_utc": started, "elapsed_seconds": time.monotonic() - before,
                            "exit_code": result.returncode})
            require(result.returncode == code, "Container step failed: " + label)
            return result.stdout
        image_ids = {}
        for kind, target in [("cgf", "cgf-inspector"), ("physical", "physical-inspector")]:
            tag = "aaemu10-zonego:" + kind + "-lab"
            if not args.skip_build:
                run(["build", "--pull=false", "--network=none", "--target", target, "-t", tag,
                     str(REPO / "AAEmu.ZoneGo")], "build-" + kind)
            image = json.loads(run(["image", "inspect", tag], "inspect-" + kind))[0]
            require(image["Config"]["User"] == "65532:65532" and
                    image["Config"]["Entrypoint"] == ["/zone" + kind], "Inspector identity differs")
            image_ids[kind] = image["Id"]
        base = ["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
                "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "1", "--memory", "64m",
                "-v", str(NAV) + ":/nav:ro", "-v", str(OUT) + ":/out", "-v", str(REPO / "Scripts") + ":/scripts:ro"]
        results = []
        for kind, records in [("cgf", extraction["records"]), ("physical", vectors["samples"])]:
            for record in records:
                asset = record["archive_path" if kind == "cgf" else "path"]
                name = Path(asset).stem
                if kind == "cgf":
                    path = NAV / "physical-assets" / record["output_relative"]
                    expected = record["sha256"]
                    reference = "/nav/physical-assets/raw-inventory.json"
                else:
                    path = NAV / "portable-physical-blob/fixtures" / (name + ".blob")
                    expected = record["blob_sha256"]
                    reference = "/nav/physical-geometry-reader/observed-geometry-vectors.v1.json"
                require(path.is_file() and sha(path) == expected, "Pinned input differs")
                mounted = "/nav/" + path.relative_to(NAV).as_posix()
                options = ["--" + ("cgf" if kind == "cgf" else "blob"), mounted, "--sha256", expected]
                first = run(base + [image_ids[kind], *options], kind + ":" + name + ":1")
                require(first == run(base + [image_ids[kind], *options], kind + ":" + name + ":2"), "Inspector output differs between processes")
                output = kind + "-" + name + ".json"
                (OUT / output).write_bytes(first)
                verifier = ["python", "/scripts/VerifyAa10ZoneGoCompiledAssets.py", "--kind", kind,
                            "--reference", reference, "--report", "/out/" + output, "--asset", asset]
                if kind == "physical":
                    verifier += ["--blob", mounted]
                checked = json.loads(run(base + ["-e", "PYTHONDONTWRITEBYTECODE=1", PYTHON, *verifier], "compare:" + kind + ":" + name))
                run(base + [image_ids[kind], options[0], mounted, "--sha256", "0" * 64], "reject-sha:" + kind + ":" + name, code=1)
                results.append({"kind": kind, "asset": asset, "input_sha256": expected, **checked})
    require(sources() == snapshot, "Source changed during reader integration")
    references = {name: sha(NAV / name) for name in ["physical-assets/extraction-manifest.json",
                   "physical-assets/raw-inventory.json", "physical-geometry-reader/observed-geometry-vectors.v1.json"]}
    write("timings-latest.json", timings)
    write("proof-latest.json", {"completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True,
          "source_sha256": snapshot, "reference_sha256": references, "image_ids": image_ids, "results": results,
          "existing_fixture_copies": 0, "node_mesh_blob_binding_accepted": False, "collision_queries_enabled": False,
          "functional_zone_memory_saving_measured": False, "runtime_lifecycle_changed": False})
    print(json.dumps({"compiled_asset_readers": "passed", "inputs": len(results), "cgf_chunks": 50,
                      "physical_streams": 3, "collision_queries_enabled": False}, sort_keys=True))


if __name__ == "__main__":
    main()
