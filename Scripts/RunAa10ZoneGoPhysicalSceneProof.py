"""Verify full archived scene-reference coverage, including the missing models."""
from __future__ import annotations

import datetime as dt
import hashlib
import json
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT, PYTHON
from RunAa10ZoneGoCompiledCellProof import CELL, SHA

OUT = ROOT / "artifacts/zonego/physical-scene-proof"
CATALOG_PROOF = ROOT / "artifacts/zonego/physical-catalog-proof"
OVERLAYS = ["AAEmu.ZoneGo/Dockerfile", "AAEmu.ZoneGo/internal/geometry/physicalscene.go",
            "AAEmu.ZoneGo/internal/geometry/physicalscene_test.go", "AAEmu.ZoneGo/cmd/zonephysicalscene/main.go"]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    OUT.mkdir(exist_ok=True)
    run_out = OUT / dt.datetime.now(dt.timezone.utc).strftime("run-%Y%m%dT%H%M%S%fZ")
    run_out.mkdir()
    script_names = ["Scripts/RunAa10ZoneGoPhysicalSceneProof.py", "Scripts/VerifyAa10ZoneGoPhysicalScene.py",
                    "Scripts/BuildAa10ZoneGoImage.py", "Scripts/VerifyAa10ZoneGoPlacements.py", "Scripts/VerifyAa10ZoneGoCompiledCell.py",
                    "Scripts/RunAa10ZoneGoCompiledAssetsProof.py", "Scripts/RunAa10ZoneGoCompiledCellProof.py"]
    scripts = {name: sha(REPO / name) for name in script_names}
    prior_path = CATALOG_PROOF / "proof-latest.json"
    prior_sha = sha(prior_path)
    prior = json.loads(prior_path.read_text())
    pack = CATALOG_PROOF / prior["run_relative"] / "models-a.pack"
    compiled = pack.parent / "compile-a.json"
    assert sha(CELL) == SHA and sha(pack) == prior["result"]["pack_sha256"]
    image = build_image("physical-scene-inspector", "aaemu10-zonego:physical-scene-lab", OVERLAYS, run_out / "build")
    assert image["image_user"] == "65532:65532" and image["image_entrypoint"] == ["/zonephysicalscene"]
    assert not any("raytriangle" in name for name in image["source_sha256"])
    timings = []
    with (run_out / "validation.log").open("wb") as log:
        def run(args, step, expected=0, report_on_failure=False):
            start, before = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
            result = subprocess.run(["docker", *args], capture_output=True, timeout=240)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            timings.append({"step": step, "started_utc": start, "elapsed_seconds": time.monotonic() - before,
                            "exit_code": result.returncode, "stdout_bytes": len(result.stdout)})
            if result.returncode != expected or (expected and result.stdout and not report_on_failure):
                raise RuntimeError("Container step failed: " + step)
            return result.stdout
        base = ["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
                "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "128m", "--pids-limit", "32",
                "-v", str(CELL) + ":/input/object.dat:ro", "-v", str(pack) + ":/input/catalog.pack:ro"]
        args = [image["image_id"], "--cell", "/input/object.dat", "--sha256", SHA,
                "--catalog", "/input/catalog.pack", "--catalog-sha256", sha(pack)]
        first = run(base + args, "first-process")
        assert first == run(base + args, "second-process"), "Fresh-process scene reports differ"
        gated = run(base + args + ["--require-all-brush-models"], "reject-incomplete-coverage-preserving-report", expected=1, report_on_failure=True)
        assert gated == first, "Strict incomplete-coverage report lost records"
        (run_out / "scene.json").write_bytes(first)
        (run_out / "coverage-gate.json").write_bytes(gated)
        wrong_cell = args.copy(); wrong_cell[wrong_cell.index("--sha256") + 1] = "0" * 64
        wrong_pack = args.copy(); wrong_pack[wrong_pack.index("--catalog-sha256") + 1] = "0" * 64
        run(base + wrong_cell, "reject-cell-sha", expected=1)
        run(base + wrong_pack, "reject-catalog-sha", expected=1)
        checked = json.loads(run(base + ["--user", "65532:65532", "-e", "PYTHONDONTWRITEBYTECODE=1",
                                  "-v", str(compiled) + ":/input/compiled.json:ro", "-v", str(REPO / "Scripts") + ":/scripts:ro",
                                  "-v", str(run_out) + ":/out:ro", PYTHON, "python", "/scripts/VerifyAa10ZoneGoPhysicalScene.py",
                                  "--cell", "/input/object.dat", "--catalog", "/input/catalog.pack", "--compiled", "/input/compiled.json", "--report", "/out/scene.json"], "complete-original-record-and-name-comparison"))
        assert checked["records"] == 181 and checked["model_names"] == 23 and checked["brushes_catalogued"] == 24 and checked["brushes_missing"] == 92
    assert sha(prior_path) == prior_sha and all(sha(REPO / n) == h for n, h in scripts.items())
    assert all(sha(REPO / n) == h for n, h in image["overlay_sha256"].items())
    proof = {"completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True,
             "source_base_commit": image["source_commit"], "source_sha256": {**image["source_sha256"], **scripts},
             "image_id": image["image_id"], "source_context_bytes": image["context_bytes"], "context_sha256": image["context_sha256"],
             "cell_sha256": SHA, "catalog_sha256": sha(pack), "prior_catalog_proof_sha256": prior_sha,
             "output_sha256": sha(run_out / "scene.json"), "result": checked,
             "strict_coverage_gate_preserved_complete_report": True, "fresh_deterministic_processes": 2,
             "input_sha_negatives": 2, "timings": timings, "cgf_files_mounted": False,
             "runtime_lifecycle_changed": False, "functional_zone_memory_saving_measured": False}
    (run_out / "proof.json").write_text(json.dumps(proof, indent=2) + "\n", encoding="utf-8")
    (OUT / "proof-latest.json").write_text(json.dumps({**proof, "run_relative": run_out.relative_to(OUT).as_posix()}, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(checked, sort_keys=True))


if __name__ == "__main__":
    main()
