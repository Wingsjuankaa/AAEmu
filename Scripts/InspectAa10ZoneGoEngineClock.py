"""Analyze only the 3 MiB dedicate engine in Linux Docker.

No retail DLL execution, existing-project writes or full runtime copies. The
owned, bounded single-module index avoids repeated imports. Later queries open
it read-only; every exported byte is checked against PE.
"""
from __future__ import annotations

import hashlib
import argparse
import json
from pathlib import Path
import subprocess

from InspectAa10ZoneGoSpawnerNative import GHIDRA, IMAGE, REPO, ROOT
from VerifyAa10ZoneGoNativeExport import verify_rows

BINARY = ROOT / "zones/retail-zone-server-r575/Bin64/cry3dengine_dedicate.dll"
SHA = "5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf"
OUT = ROOT / "artifacts/zonego/native-clock/exports"
ADDRESSES = ("300add60", "300b73a0", "301358a0", "300adcf0", "300ad570", "300b73b0", "300b73c0", "300b73d0", "300b7320")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--addresses", nargs="+", default=list(ADDRESSES))
    selected = parser.parse_args().addresses
    import re
    if not 1 <= len(selected) <= 32 or any(not re.fullmatch(r"30[0-9a-fA-F]{6}", a) for a in selected):
        raise ValueError("Use 1..32 explicit engine virtual addresses")
    OUT.mkdir(parents=True, exist_ok=True)
    project = OUT.parent / "engine-project"
    project.mkdir(exist_ok=True)
    existing = (project / "ZoneGoEngineClock.gpr").exists()
    if sum(p.stat().st_size for p in project.rglob("*") if p.is_file()) > 256*1024*1024:
        raise RuntimeError("Single-module analysis index exceeds its 256 MiB budget")
    key = "engine-" + hashlib.sha256(" ".join(selected).encode()).hexdigest()[:10]
    name = "aaemu10-zonego-engine-clock"
    if subprocess.check_output(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).strip():
        raise RuntimeError("Owned analysis is already present; follow its handle")
    raw = BINARY.read_bytes()
    if hashlib.sha256(raw).hexdigest() != SHA:
        raise RuntimeError("Dedicate engine identity differs")
    sources = (Path(__file__), REPO/"Scripts/VerifyAa10ZoneGoNativeExport.py", REPO/"Tools/AA10ZoneGoNativeFrontier/ZoneGoSpawnerFrontier.java")
    hashes = {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}
    args = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
            "--hostname", "zonego-native", "--add-host", "zonego-native:127.0.0.1", "--network", "none",
            "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "3g", "--pids-limit", "128",
            "--tmpfs", "/tmp:rw,nosuid,size=512m", "--tmpfs", "/root:rw,nosuid,size=128m", "-e", "GHIDRA_HEADLESS_MAXMEM=2G",
            "-v", str(GHIDRA)+":/ghidra:ro", "-v", str(BINARY)+":/binary/cry3dengine_dedicate.dll:ro",
            "-v", str(REPO/"Tools/AA10ZoneGoNativeFrontier")+":/owned:ro", "-v", str(OUT)+":/out",
            "-v", str(project)+":/project"+(":ro" if existing else ""), IMAGE, "bash", "/ghidra/support/analyzeHeadless"]
    args += (["/tmp", "ZoneGoEngineView", "-readOnly", "-noanalysis"] if existing else
             ["/project", "ZoneGoEngineClock", "-import", "/binary/cry3dengine_dedicate.dll", "-analysisTimeoutPerFile", "180"])
    args += ["-scriptPath", "/owned", "-scriptlog", "/out/"+key+"-script.log", "-log", "/out/"+key+"-analysis.log",
             "-postScript", "ZoneGoSpawnerFrontier.java", "/out/"+key+".json", "engine-view" if existing else "engine", *selected]
    with (OUT/(key+"-stdout.log")).open("wb") as log:
        opts = {"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}
        process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, **opts)
        print(json.dumps({"owned_container": name, "analysis_process": process.pid}), flush=True)
        code = process.wait()
    log = (OUT/(key+"-stdout.log")).read_text(encoding="utf-8")
    if code or "ZONEGO_NATIVE_IDENTITY sha256="+SHA not in log or "analysis timed out" in log.lower():
        raise RuntimeError("Engine analysis did not complete; inspect its bounded logs")
    if hashes != {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}:
        raise RuntimeError("Analysis source changed during execution")
    data = json.loads((OUT/(key+".json")).read_text(encoding="utf-8"))
    if not data["owned_engine_project"] or data["project_read_only"] != existing or len(data["functions"]) != len(selected):
        raise RuntimeError("Incomplete engine frontier")
    evidence = {"binary_sha256": SHA, "binary_bytes": len(raw), "image": IMAGE,
                "requested_addresses": selected, "project_reused_read_only": existing, "game_dll_executed": False,
                "preexisting_retail_project_opened": False, "full_client_or_runtime_copies": 0,
                "owned_single_module_index_bytes": sum(p.stat().st_size for p in project.rglob("*") if p.is_file()),
                "verified": verify_rows(raw, data, SHA), "source_hashes": hashes,
                "export_sha256": hashlib.sha256((OUT/(key+".json")).read_bytes()).hexdigest()}
    (OUT/(key+"-manifest.json")).write_text(json.dumps(evidence, indent=2)+"\n", encoding="utf-8")
    print(json.dumps({"engine_clock_frontier": "passed", "functions": len(selected), "index_bytes": evidence["owned_single_module_index_bytes"]}))


if __name__ == "__main__":
    main()
