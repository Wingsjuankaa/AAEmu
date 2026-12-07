"""Build and compare archived brush/decal projections in Linux Docker."""
from __future__ import annotations

import datetime as dt
import json
import subprocess
import time

from RunAa10ZoneGoCompiledCellProof import REPO, ROOT, CELL, SHA, PYTHON, sha, sources as cell_sources

OUT = ROOT / "artifacts/zonego/compiled-placements"


def sources():
    result = cell_sources()
    for name in ["Scripts/RunAa10ZoneGoPlacementsProof.py", "Scripts/VerifyAa10ZoneGoPlacements.py"]:
        result[name] = sha(REPO / name)
    return result


def main():
    OUT.mkdir(exist_ok=True)
    assert sha(CELL) == SHA
    snapshot, timings = sources(), []
    with (OUT / "validation-latest.log").open("wb") as log:
        def run(args, step, expected=0):
            started, begin = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
            result = subprocess.run(["docker", *args], capture_output=True, timeout=240)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            timings.append({"step": step, "started_utc": started, "elapsed_seconds": time.monotonic() - begin, "exit_code": result.returncode})
            if result.returncode != expected:
                raise RuntimeError("Container step failed: " + step)
            return result.stdout
        run(["build", "--pull=false", "--network=none", "--target", "placement-inspector", "-t", "aaemu10-zonego:placements-lab", str(REPO / "AAEmu.ZoneGo")], "build")
        image = json.loads(run(["image", "inspect", "aaemu10-zonego:placements-lab"], "image-identity"))[0]
        assert image["Config"]["User"] == "65532:65532" and image["Config"]["Entrypoint"] == ["/zoneplacements"]
        base = ["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "128m", "--pids-limit", "32", "-v", str(CELL) + ":/input/object.dat:ro"]
        options = [image["Id"], "--cell", "/input/object.dat", "--sha256", SHA]
        first = run(base + options, "first-process")
        assert first == run(base + options, "second-process"), "Fresh-process projection differs"
        (OUT / "placements.json").write_bytes(first)
        run(base + [image["Id"], "--cell", "/input/object.dat", "--sha256", "0" * 64], "reject-wrong-sha", expected=1)
        result = json.loads(run(base + ["-v", str(OUT) + ":/out:ro", "-v", str(REPO / "Scripts") + ":/scripts:ro", "-e", "PYTHONDONTWRITEBYTECODE=1", PYTHON, "python", "/scripts/VerifyAa10ZoneGoPlacements.py", "--cell", "/input/object.dat", "--sha256", SHA, "--report", "/out/placements.json", "--negative-self-check"], "independent-full-projection-and-negatives"))
        assert result["records"] == 181 and result["brushes"] == 116 and result["decals"] == 65
    assert sources() == snapshot, "Source changed during validation"
    proof = {"completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True, "source_sha256": snapshot,
             "image_id": image["Id"], "input_sha256": SHA, "output_sha256": sha(OUT / "placements.json"), "result": result,
             "runtime_lifecycle_changed": False, "world_poses_resolved": False,
             "collision_queries_enabled": False, "functional_zone_memory_saving_measured": False}
    for name, value in [("proof-latest.json", proof), ("timings-latest.json", timings)]:
        (OUT / name).write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
