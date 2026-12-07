"""Build a frozen physical-only catalog and compare fresh retained consumers."""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT, NAV, PYTHON

OUT = ROOT / "artifacts/zonego/physical-catalog-proof"
OVERLAYS = ["AAEmu.ZoneGo/Dockerfile", "AAEmu.ZoneGo/internal/geometry/physicalcatalog.go",
            "AAEmu.ZoneGo/internal/geometry/physicalcatalog_test.go", "AAEmu.ZoneGo/cmd/zonephysicalpack/main.go"]
SCRIPT_INPUTS = ["Scripts/BuildAa10ZoneGoImage.py", "Scripts/RunAa10ZoneGoPhysicalCatalogProof.py",
                 "Scripts/VerifyAa10ZoneGoPhysicalCatalog.py", "Scripts/RunAa10ZoneGoCompiledAssetsProof.py"]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    OUT.mkdir(exist_ok=True)
    run_out = OUT / dt.datetime.now(dt.timezone.utc).strftime("run-%Y%m%dT%H%M%S%fZ")
    run_out.mkdir()
    scripts = {name: sha(REPO / name) for name in SCRIPT_INPUTS}
    build = build_image("physical-catalog", "aaemu10-zonego:physical-catalog-lab", OVERLAYS, run_out / "build")
    assert build["image_user"] == "65532:65532" and build["image_entrypoint"] == ["/zonephysicalpack"]
    # Only committed sources plus four explicit overlays were compiled. Other
    # active Go development is intentionally absent, without copying a checkout.
    assert not any("nativeterrain" in name for name in build["source_sha256"])
    records = json.loads((NAV / "physical-assets/extraction-manifest.json").read_text())["records"]
    assert len(records) == 3
    manifest = {"schema_version": 1, "sources": []}
    for record in records:
        source = NAV / "physical-assets" / record["output_relative"]
        assert sha(source) == record["sha256"]
        manifest["sources"].append({"key": record["archive_path"], "path": "/assets/" + record["output_relative"], "sha256": record["sha256"]})
    (run_out / "inputs.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    timings = []
    with (run_out / "validation.log").open("wb") as log:
        def run(args, step, expected=0):
            started, before = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
            result = subprocess.run(["docker", *args], capture_output=True, timeout=240)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            timings.append({"step": step, "started_utc": started, "elapsed_seconds": time.monotonic() - before,
                            "exit_code": result.returncode, "stdout_bytes": len(result.stdout)})
            if result.returncode != expected or (expected and result.stdout):
                raise RuntimeError("Container step failed: " + step)
            return result.stdout
        base = ["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
                "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "256m", "--pids-limit", "32"]
        out_ro = ["-v", str(run_out) + ":/out:ro"]
        out_rw = ["-v", str(run_out) + ":/out"]
        assets = ["-v", str(NAV / "physical-assets") + ":/assets:ro"]
        for suffix in ["a", "b"]:
            report = run(base + out_rw + assets + [build["image_id"], "--manifest", "/out/inputs.json", "--out", "/out/models-" + suffix + ".pack"], "compile:" + suffix)
            (run_out / ("compile-" + suffix + ".json")).write_bytes(report)
        pack_sha = sha(run_out / "models-a.pack")
        for index in range(1, 4):
            report = run(base + out_ro + assets + [build["image_id"], "--manifest", "/out/inputs.json", "--measure-cgf", "--repeat", "1"], "cgf-baseline:" + str(index))
            (run_out / ("cgf-baseline-" + str(index) + ".json")).write_bytes(report)
            # The pack consumer is tested without any CGF mount or manifest.
            report = run(base + out_ro + [build["image_id"], "--pack", "/out/models-a.pack", "--sha256", pack_sha, "--measure", "--repeat", "1"], "pack-load-no-cgf:" + str(index))
            (run_out / ("pack-load-" + str(index) + ".json")).write_bytes(report)
        run(base + out_ro + [build["image_id"], "--pack", "/out/models-a.pack", "--sha256", "0" * 64], "reject-sha", expected=1)
        run(base + out_rw + assets + [build["image_id"], "--manifest", "/out/inputs.json", "--out", "/out/models-a.pack"], "reject-existing-destination", expected=1)
        checked = json.loads(run(base + out_ro + assets + ["--user", "65532:65532", "-e", "PYTHONDONTWRITEBYTECODE=1", "-v", str(REPO / "Scripts") + ":/scripts:ro",
                                  "-v", str(ROOT / "artifacts/zonego/cgf-binding") + ":/binding:ro", PYTHON, "python", "/scripts/VerifyAa10ZoneGoPhysicalCatalog.py",
                                  "--root", "/out", "--bindings", "/binding"], "full-physical-consumer-and-byte-comparison"))
    assert all(sha(REPO / name) == value for name, value in scripts.items())
    assert all(sha(REPO / name) == value for name, value in build["overlay_sha256"].items())
    proof = {"completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True, "source_base_commit": build["source_commit"],
             "source_sha256": {**build["source_sha256"], **scripts}, "image_id": build["image_id"],
             "source_context_bytes": build["context_bytes"], "context_sha256": build["context_sha256"],
             "explicit_owned_overlay_files": len(OVERLAYS), "excluded_parallel_native_terrain": True,
             "reference_sha256": {"extraction-manifest": sha(NAV / "physical-assets/extraction-manifest.json"),
                                   **{p.name: sha(p) for p in (ROOT / "artifacts/zonego/cgf-binding").glob("*.json") if p.name in ("proxy_box.json", "arena_proxy.json", "arena_wall_a.json")}},
             "result": checked, "timings": timings, "measurement_processes": 6, "pack_load_cgf_mounted": False,
             "runtime_lifecycle_changed": False, "functional_zone_memory_saving_measured": False}
    (run_out / "proof.json").write_text(json.dumps(proof, indent=2) + "\n", encoding="utf-8")
    (OUT / "proof-latest.json").write_text(json.dumps({**proof, "run_relative": run_out.relative_to(OUT).as_posix()}, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"physical_catalog": "passed", "models": checked["models"], "pack_bytes": checked["pack_bytes"], "measurements": checked["measurements"], "functional_zone_memory_saving_measured": False}))


if __name__ == "__main__":
    main()
