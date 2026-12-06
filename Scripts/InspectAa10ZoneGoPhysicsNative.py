"""Bounded AA10 CryPhysics queries in Linux Docker; never executes retail DLLs.

Imports the pinned single 2.2 MB module once into an owned index below 256 MiB.
Later exports open that index read-only. Byte verification also runs in Linux.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess

SHA = "b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20"
DEFAULT = ["351aa730", "350964f0"]
VERIFY_IMAGE = "sha256:67fd5f7b4b120eaa3308775fe87aff98a2492287576bd6656ef785d54a1b5605"
MAX_INDEX = 256 * 1024 * 1024


def index_bytes(project: Path) -> int:
    return sum(p.stat().st_size for p in project.rglob("*") if p.is_file())


def selected_addresses(values: list[str]) -> list[str]:
    if not 1 <= len(values) <= 8 or any(not re.fullmatch(r"35[0-9a-fA-F]{6}", a) for a in values):
        raise ValueError("Require 1..8 explicit Physics virtual addresses")
    if len(set(a.lower() for a in values)) != len(values):
        raise ValueError("Duplicate Physics selectors")
    return [a.lower() for a in values]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--addresses", nargs="+", default=DEFAULT)
    selected = selected_addresses(parser.parse_args().addresses)
    from InspectAa10ZoneGoSpawnerNative import GHIDRA, IMAGE, REPO, ROOT
    BINARY = ROOT / "zones/retail-zone-server-r575/Bin64/cryphysics_dedicate.dll"
    OUT = ROOT / "artifacts/zonego/native-navigation/physics-query"
    PROJECT = OUT / "physics-project"
    raw = BINARY.read_bytes()
    if len(raw) != 2192384 or hashlib.sha256(raw).hexdigest() != SHA:
        raise ValueError("Pinned dedicate Physics identity differs")
    name = "aaemu10-zonego-physics-native"
    if subprocess.check_output(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).strip():
        raise RuntimeError("Owned Physics analysis exists; follow its current handle")
    OUT.mkdir(parents=True, exist_ok=True)
    PROJECT.mkdir(exist_ok=True)
    existing = (PROJECT/"ZoneGoPhysics.gpr").is_file()
    accepted = PROJECT/"accepted-import.json"
    if existing and not accepted.is_file():
        raise RuntimeError("Owned first import is unfinished; inspect retained logs before further work")
    if existing and json.loads(accepted.read_text())["binary_sha256"] != SHA:
        raise RuntimeError("Owned Physics index identity differs")
    if index_bytes(PROJECT) >= MAX_INDEX:
        raise RuntimeError("Owned Physics index exceeds the strict 256 MiB limit")
    if not existing and selected != DEFAULT:
        raise ValueError("First import must inspect exactly the two requested Physics consumers")
    phase = "physics-view" if existing else "physics-import"
    key = ("view-" if existing else "import-")+hashlib.sha256(" ".join(selected).encode()).hexdigest()[:10]
    initial = key
    serial = 1
    while any(OUT.glob(key+"*")):
        serial += 1
        if serial > 99:
            raise RuntimeError("Owned evidence run limit exceeded")
        key = initial+"-"+str(serial).zfill(2)
    sources = [Path(__file__), REPO/"Scripts/VerifyAa10ZoneGoNativeExport.py",
               REPO/"Scripts/InspectAa10ZoneGoSpawnerNative.py",
               REPO/"Tools/AA10ZoneGoNativeFrontier/ZoneGoSpawnerFrontier.java"]
    hashes = {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}
    command = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
               "--hostname", "zonego-native", "--add-host", "zonego-native:127.0.0.1",
               "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
               "--cpus", "2", "--memory", "3g", "--pids-limit", "128",
               "--tmpfs", "/tmp:rw,nosuid,size=512m", "--tmpfs", "/root:rw,nosuid,size=128m",
               "-e", "GHIDRA_HEADLESS_MAXMEM=2G", "-v", str(GHIDRA)+":/ghidra:ro",
               "-v", str(BINARY)+":/binary/cryphysics_dedicate.dll:ro",
               "-v", str(REPO/"Tools/AA10ZoneGoNativeFrontier")+":/owned:ro",
               "-v", str(OUT)+":/out", "-v", str(PROJECT)+":/project"+(":ro" if existing else ""), IMAGE,
               "bash", "/ghidra/support/analyzeHeadless"]
    command += (["/tmp", "ZoneGoPhysicsView", "-readOnly", "-noanalysis"] if existing else
                ["/project", "ZoneGoPhysics", "-import", "/binary/cryphysics_dedicate.dll",
                 "-analysisTimeoutPerFile", "300"])
    command += ["-scriptPath", "/owned", "-scriptlog", "/out/"+key+"-script.log",
                "-log", "/out/"+key+"-analysis.log", "-postScript", "ZoneGoSpawnerFrontier.java",
                "/out/"+key+".json", phase, *selected]
    with (OUT/(key+"-stdout.log")).open("wb") as log:
        opts = {"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}
        process = subprocess.Popen(command, stdout=log, stderr=subprocess.STDOUT, **opts)
        print(json.dumps({"owned_container": name, "analysis_process": process.pid,
                          "phase": phase, "index_reused_read_only": existing, "evidence_key": key}), flush=True)
        code = process.wait()
    log = (OUT/(key+"-stdout.log")).read_text(encoding="utf-8")
    if code or "ZONEGO_NATIVE_IDENTITY sha256="+SHA not in log or "analysis timed out" in log.lower():
        raise RuntimeError("Physics analysis failed/incomplete; preserve and inspect its current logs/index")
    if hashes != {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}:
        raise RuntimeError("Analysis source changed during execution")
    data = json.loads((OUT/(key+".json")).read_text())
    if not data.get("owned_physics_project") or data["project_read_only"] != existing or data["binary_sha256"] != SHA:
        raise RuntimeError("Physics analysis scope differs")
    if int(data["base"], 16) != 0x35000000 or len(data["functions"]) != len(selected):
        raise RuntimeError("Physics function selection/base differs")
    # The unchanged byte verifier executes inside Linux, on only pinned PE + export.
    worker = ("import json,sys; from pathlib import Path; sys.path.insert(0,'/verify'); "
              "from VerifyAa10ZoneGoNativeExport import verify_rows; "
              "d=json.loads(Path('/out/'+sys.argv[1]).read_text()); "
              "print(json.dumps(verify_rows(Path('/binary/cryphysics_dedicate.dll').read_bytes(),d,sys.argv[2])))")
    verified = json.loads(subprocess.check_output([
        "docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only",
        "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "256m",
        "-e", "PYTHONDONTWRITEBYTECODE=1",
        "-v", str(BINARY)+":/binary/cryphysics_dedicate.dll:ro",
        "-v", str(OUT)+":/out:ro",
        "-v", str(REPO/"Scripts/VerifyAa10ZoneGoNativeExport.py")+":/verify/VerifyAa10ZoneGoNativeExport.py:ro",
        VERIFY_IMAGE, "python", "-c", worker, key+".json", SHA
    ], text=True))
    size = index_bytes(PROJECT)
    if size >= MAX_INDEX or (OUT/(key+".json")).stat().st_size > 16*1024*1024:
        raise RuntimeError("Physics index/export exceeds its disk budget")
    verify_image_id = subprocess.check_output(["docker", "image", "inspect", "--format", "{{.Id}}", VERIFY_IMAGE], text=True).strip()
    manifest = {"binary_sha256": SHA, "binary_bytes": len(raw), "image": IMAGE,
                "verification_image": VERIFY_IMAGE, "verification_image_id": verify_image_id,
                "selected": selected, "phase": phase, "index_reused_read_only": existing,
                "new_module_imports": 0 if existing else 1, "index_bytes": size,
                "verification": verified, "source_sha256": hashes,
                "game_dll_executed": False, "full_client_or_runtime_copies": 0, "copied_other_indexes": 0,
                "export_sha256": hashlib.sha256((OUT/(key+".json")).read_bytes()).hexdigest()}
    (OUT/(key+"-manifest.json")).write_text(json.dumps(manifest, indent=2)+"\n", encoding="utf-8")
    if not existing:
        accepted.write_text(json.dumps({"binary_sha256": SHA, "automatic_analysis_completed": True,
                                        "first_export": key+".json"})+"\n")
    print(json.dumps({"physics_query_frontier": "passed", "functions": len(selected),
                      "index_bytes": size, "phase": phase, "evidence_key": key}), flush=True)


if __name__ == "__main__":
    main()
