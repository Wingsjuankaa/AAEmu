"""Validate three explicit CGF bindings in restricted Linux containers."""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess
import time

from RunAa10ZoneGoCompiledAssetsProof import REPO, ROOT, NAV, PYTHON

OUT = ROOT / "artifacts/zonego/cgf-binding"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def sources():
    names = ["AAEmu.ZoneGo/internal/geometry/cgfbinding.go", "AAEmu.ZoneGo/internal/geometry/cgfbinding_test.go",
             "AAEmu.ZoneGo/cmd/zonecgfbinding/main.go", "AAEmu.ZoneGo/internal/geometry/cgf.go",
             "AAEmu.ZoneGo/internal/geometry/physicalblob.go", "AAEmu.ZoneGo/internal/asset/verified.go",
             "AAEmu.ZoneGo/go.mod", "AAEmu.ZoneGo/Dockerfile", "Scripts/VerifyAa10ZoneGoCGFBinding.py",
             "Scripts/RunAa10ZoneGoCGFBindingProof.py", "Scripts/RunAa10ZoneGoCompiledAssetsProof.py"]
    return {name: sha(REPO / name) for name in names}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--skip-build", action="store_true")
    args = parser.parse_args()
    OUT.mkdir(exist_ok=True)
    snapshot, timings, results = sources(), [], []
    records = json.loads((NAV / "physical-assets/extraction-manifest.json").read_text())["records"]
    assert len(records) == 3
    with (OUT / "validation-latest.log").open("wb") as log:
        def run(arguments, step, expected=0):
            start, begin = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
            result = subprocess.run(["docker", *arguments], capture_output=True, timeout=240)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            timings.append({"step": step, "started_utc": start, "elapsed_seconds": time.monotonic() - begin, "exit_code": result.returncode})
            if result.returncode != expected:
                raise RuntimeError("Container step failed: " + step)
            return result.stdout
        if not args.skip_build:
            run(["build", "--pull=false", "--network=none", "--target", "cgf-binding-inspector", "-t", "aaemu10-zonego:cgf-binding-lab", str(REPO / "AAEmu.ZoneGo")], "build")
        image = json.loads(run(["image", "inspect", "aaemu10-zonego:cgf-binding-lab"], "image-identity"))[0]
        assert image["Config"]["User"] == "65532:65532" and image["Config"]["Entrypoint"] == ["/zonecgfbinding"]
        base = ["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "128m", "--pids-limit", "32", "-v", str(NAV) + ":/nav:ro", "-v", str(OUT) + ":/out", "-v", str(REPO / "Scripts") + ":/scripts:ro"]
        for record in records:
            path = NAV / "physical-assets" / record["output_relative"]
            assert sha(path) == record["sha256"]
            mounted = "/nav/" + path.relative_to(NAV).as_posix()
            options = [image["Id"], "--cgf", mounted, "--sha256", record["sha256"]]
            first = run(base + options, "first:" + path.stem)
            assert first == run(base + options, "second:" + path.stem)
            output = path.stem + ".json"
            (OUT / output).write_bytes(first)
            checked = json.loads(run(base + ["-e", "PYTHONDONTWRITEBYTECODE=1", PYTHON, "python", "/scripts/VerifyAa10ZoneGoCGFBinding.py", "--bindings", "/nav/cgf-physics-binding/bindings.v1.json", "--inventory", "/nav/physical-assets/raw-inventory.json", "--vectors", "/nav/physical-geometry-reader/observed-geometry-vectors.v1.json", "--report", "/out/" + output, "--asset", record["archive_path"], "--negative-self-check"], "full-reference-and-negatives:" + path.stem))
            run(base + [image["Id"], "--cgf", mounted, "--sha256", "0" * 64], "reject-sha:" + path.stem, expected=1)
            results.append({"asset": record["archive_path"], "output_sha256": sha(OUT / output), **checked})
    assert sources() == snapshot, "Frozen binding source changed"
    proof = {"completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True,
             "source_sha256": snapshot, "image_id": image["Id"], "used_prebuilt_image": args.skip_build,
             "reference_sha256": {name: sha(NAV / name) for name in ["cgf-physics-binding/bindings.v1.json", "physical-assets/raw-inventory.json", "physical-geometry-reader/observed-geometry-vectors.v1.json"]},
             "results": results, "runtime_lifecycle_changed": False, "collision_queries_enabled": False,
             "functional_zone_memory_saving_measured": False}
    for name, value in [("proof-latest.json", proof), ("timings-latest.json", timings)]:
        (OUT / name).write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"cgf_binding": "passed", "assets": len(results), "negative_comparison_checks": sum(r["negative_comparison_checks"] for r in results), "collision_queries_enabled": False}))


if __name__ == "__main__":
    main()
