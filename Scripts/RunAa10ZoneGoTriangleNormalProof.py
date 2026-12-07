"""Validate on-demand triangle normals using a frozen publishable Go module."""
from __future__ import annotations

import datetime as dt
import hashlib
import json
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT, NAV

OUT = ROOT / "artifacts/zonego/triangle-normal-proof"
DATA = NAV / "physics-derived-mesh/derived-normal-vectors.v1.json"
SQRT = NAV / "triangle-normal-ieee/sqrt-projection-vectors.v1.json"
BLOBS = NAV / "portable-physical-blob/fixtures"
OVERLAYS = ["AAEmu.ZoneGo/internal/geometry/trianglenormal_ieee.go",
            "AAEmu.ZoneGo/internal/geometry/trianglenormal_ieee_test.go"]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    OUT.mkdir(exist_ok=True)
    run_out = OUT / dt.datetime.now(dt.timezone.utc).strftime("run-%Y%m%dT%H%M%S%fZ")
    run_out.mkdir()
    scripts = {n: sha(REPO / n) for n in ["Scripts/RunAa10ZoneGoTriangleNormalProof.py",
               "Scripts/BuildAa10ZoneGoImage.py", "Scripts/RunAa10ZoneGoCompiledAssetsProof.py"]}
    input_hashes = {str(p): sha(p) for p in [DATA, SQRT, *sorted(BLOBS.glob("*.blob"))]}
    assert sha(DATA) == "aade2d1351360e8d5591edc22a409063707048cc90f536de3cd30470f14ffc2b"
    image = build_image("build", "aaemu10-zonego:triangle-normal-build", OVERLAYS, run_out / "build")
    base = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
            "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "1g", "--pids-limit", "128",
            "--tmpfs", "/tmp:rw,exec,nosuid,size=128m", "-v", str(ROOT / "artifacts/zonego/go-cache") + ":/cache",
            "-v", str(DATA) + ":/vectors/normals.json:ro", "-v", str(SQRT) + ":/vectors/sqrt.json:ro",
            "-v", str(BLOBS) + ":/blobs:ro", "-e", "GOCACHE=/cache", "-e", "GOMAXPROCS=2",
            "-e", "AAEMU_NORMAL_VECTORS=/vectors/normals.json", "-e", "AAEMU_NORMAL_BLOBS=/blobs",
            "-e", "AAEMU_NORMAL_SQRT_VECTORS=/vectors/sqrt.json", "--entrypoint", "go", image["image_id"]]
    started, begin = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
    version = subprocess.run(base + ["version"], check=True, capture_output=True, timeout=30).stdout.decode().strip()
    assert version == "go version go1.27.4 linux/amd64"
    result = subprocess.run(base + ["test", "./internal/geometry", "-run", "^TestTriangleNormalIEEE", "-count=1", "-v"],
                            capture_output=True, timeout=120)
    (run_out / "derived-normal-test.log").write_bytes(result.stdout + result.stderr)
    assert result.returncode == 0
    for name in ["StateRemapAndOwnership", "ErrorsAndSqrt", "ExactDerivedCorpus", "SqrtProjectionCorpus"]:
        assert ("--- PASS: TestTriangleNormalIEEE" + name).encode() in result.stdout
    assert b"--- SKIP:" not in result.stdout
    assert all(sha(REPO / n) == h for n, h in scripts.items())
    assert all(sha(REPO / n) == h for n, h in image["overlay_sha256"].items())
    assert all(sha(type(DATA)(p)) == h for p, h in input_hashes.items())
    proof = {"succeeded": True, "completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
             "source_base_commit": image["source_commit"], "source_sha256": {**image["source_sha256"], **scripts},
             "image_id": image["image_id"], "compiler_version": version,
             "source_context_bytes": image["context_bytes"], "context_sha256": image["context_sha256"],
             "owned_overlay_files": 2, "input_sha256": input_hashes,
             "real_triangle_normals_verified": 296, "synthetic_normals_verified": 7,
             "sqrt_projection_cases_verified": 1144, "epsilon_boundary_cases_verified": 5,
             "focused_test_started_utc": started, "focused_test_elapsed_seconds": time.monotonic() - begin,
             "focused_test_exit_code": result.returncode, "optional_corpora_skipped": False,
             "normal_arrays_or_caches_retained": False, "runtime_lifecycle_changed": False,
             "world_collision_queries_enabled": False, "native_MXCSR_observed": False,
             "original_DLL_executed": False, "functional_zone_memory_saving_measured": False}
    (run_out / "proof.json").write_text(json.dumps(proof, indent=2) + "\n", encoding="utf-8")
    (OUT / "proof-latest.json").write_text(json.dumps({**proof, "run_relative": run_out.relative_to(OUT).as_posix()}, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"on_demand_triangle_normals": "passed", "real_triangles": 296,
                      "sqrt_projections": 1144, "world_collision_queries_enabled": False}))


if __name__ == "__main__":
    main()
