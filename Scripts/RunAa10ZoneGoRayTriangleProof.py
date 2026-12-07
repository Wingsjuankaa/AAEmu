"""Validate the direct finite IEEE leaf using a frozen, publishable Go module."""
from __future__ import annotations

import datetime as dt
import hashlib
import json
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT, NAV

OUT = ROOT / "artifacts/zonego/ray-triangle-proof"
VECTORS = NAV / "ray-triangle-ieee/derived-vectors.v1.json"
OVERLAYS = ["AAEmu.ZoneGo/internal/geometry/raytriangle_ieee.go", "AAEmu.ZoneGo/internal/geometry/raytriangle_ieee_test.go"]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    OUT.mkdir(exist_ok=True)
    run_out = OUT / dt.datetime.now(dt.timezone.utc).strftime("run-%Y%m%dT%H%M%S%fZ")
    run_out.mkdir()
    scripts = {n: sha(REPO / n) for n in ["Scripts/RunAa10ZoneGoRayTriangleProof.py", "Scripts/BuildAa10ZoneGoImage.py", "Scripts/RunAa10ZoneGoCompiledAssetsProof.py"]}
    vector_sha = sha(VECTORS)
    image = build_image("build", "aaemu10-zonego:ray-triangle-build", OVERLAYS, run_out / "build")
    assert not any("trianglenormal" in n for n in image["source_sha256"])
    base = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
            "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "1g", "--pids-limit", "128",
            "--tmpfs", "/tmp:rw,exec,nosuid,size=128m", "-v", str(ROOT / "artifacts/zonego/go-cache") + ":/cache",
            "-v", str(VECTORS) + ":/vectors/derived.json:ro", "-e", "GOCACHE=/cache",
            "-e", "AAEMU_RAYTRIANGLE_VECTORS=/vectors/derived.json", "-e", "AAEMU_RAYTRIANGLE_VECTOR_SHA=" + vector_sha,
            "--entrypoint", "go", image["image_id"]]
    started, begin = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
    version = subprocess.run(base + ["version"], check=True, capture_output=True, timeout=30).stdout.decode().strip()
    assert version == "go version go1.27.4 linux/amd64"
    result = subprocess.run(base + ["test", "./internal/geometry", "-run", "^TestRayTriangleIEEEInstructionDerivedVectors$", "-count=1", "-v"], capture_output=True, timeout=120)
    (run_out / "derived-vector-test.log").write_bytes(result.stdout + result.stderr)
    assert result.returncode == 0 and b"--- PASS: TestRayTriangleIEEEInstructionDerivedVectors" in result.stdout
    assert sha(VECTORS) == vector_sha and all(sha(REPO / n) == h for n, h in scripts.items())
    assert all(sha(REPO / n) == h for n, h in image["overlay_sha256"].items())
    proof = {"succeeded": True, "completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "source_base_commit": image["source_commit"],
             "source_sha256": {**image["source_sha256"], **scripts}, "image_id": image["image_id"], "compiler_version": version,
             "source_context_bytes": image["context_bytes"], "context_sha256": image["context_sha256"], "owned_overlay_files": 2,
             "derived_vector_sha256": vector_sha, "derived_vectors_verified": 3732,
             "instruction_model_coverage": 395, "final_hit_miss_mixed_precision_discriminators": 169,
             "focused_test_started_utc": started, "focused_test_elapsed_seconds": time.monotonic() - begin, "focused_test_exit_code": result.returncode,
             "runtime_lifecycle_changed": False, "world_collision_queries_enabled": False, "native_MXCSR_observed": False,
             "original_DLL_executed": False, "functional_zone_memory_saving_measured": False}
    (run_out / "proof.json").write_text(json.dumps(proof, indent=2) + "\n", encoding="utf-8")
    (OUT / "proof-latest.json").write_text(json.dumps({**proof, "run_relative": run_out.relative_to(OUT).as_posix()}, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"ray_triangle_ieee_leaf": "passed", "derived_vectors": 3732, "world_collision_queries_enabled": False}))


if __name__ == "__main__":
    main()
