"""Build and compare the raw compiled-cell inspector entirely in Linux Docker."""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess
import time

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / "artifacts/zonego/compiled-cell"
CELL = ROOT / "forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/cells/000_000/client/object.dat"
SHA = "29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819"
PYTHON = "sha256:67fd5f7b4b120eaa3308775fe87aff98a2492287576bd6656ef785d54a1b5605"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def sources():
    paths = [Path(__file__), REPO / "Scripts/VerifyAa10ZoneGoCompiledCell.py", REPO / "AAEmu.ZoneGo/Dockerfile", REPO / "AAEmu.ZoneGo/go.mod"]
    paths += [p for name in ["internal", "cmd"] for p in (REPO / "AAEmu.ZoneGo" / name).rglob("*") if p.is_file()]
    return {p.relative_to(REPO).as_posix(): sha(p) for p in paths}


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

        run(["build", "--pull=false", "--network=none", "--target", "cell-inspector", "-t", "aaemu10-zonego:cell-lab", str(REPO / "AAEmu.ZoneGo")], "build")
        image = json.loads(run(["image", "inspect", "aaemu10-zonego:cell-lab"], "image-identity"))[0]
        assert image["Config"]["User"] == "65532:65532" and image["Config"]["Entrypoint"] == ["/zonecell"]
        base = ["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "128m", "--pids-limit", "32", "-v", str(CELL) + ":/input/object.dat:ro"]
        args = [image["Id"], "--cell", "/input/object.dat", "--sha256", SHA]
        first = run(base + args, "first-process")
        assert first == run(base + args, "second-process"), "Fresh-process projection differs"
        (OUT / "cell.json").write_bytes(first)
        run(base + [image["Id"], "--cell", "/input/object.dat", "--sha256", "0" * 64], "reject-wrong-sha", expected=1)
        result = json.loads(run(base + ["-v", str(OUT) + ":/out:ro", "-v", str(REPO / "Scripts") + ":/scripts:ro", "-e", "PYTHONDONTWRITEBYTECODE=1", PYTHON, "python", "/scripts/VerifyAa10ZoneGoCompiledCell.py", "--cell", "/input/object.dat", "--sha256", SHA, "--report", "/out/cell.json"], "independent-full-projection"))
        assert result["nodes"] == 285 and result["names"] == [23, 25] and result["payload_bytes"] == 22787
    assert sources() == snapshot, "Source changed during validation"
    proof = {"completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True, "source_sha256": snapshot,
             "image_id": image["Id"], "input_sha256": SHA, "output_sha256": sha(OUT / "cell.json"), "result": result,
             "runtime_lifecycle_changed": False, "object_records_interpreted": False,
             "collision_queries_enabled": False, "functional_zone_memory_saving_measured": False}
    for name, value in [("proof-latest.json", proof), ("timings-latest.json", timings)]:
        (OUT / name).write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
