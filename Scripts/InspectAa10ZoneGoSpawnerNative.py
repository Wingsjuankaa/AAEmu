"""Read the existing Zone Ghidra project in Linux Docker, without copying it.

Only analysis outputs/cache are writable. No native game DLL is executed, no
server is deployed, and neither the Ghidra project nor full client is copied.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess

from VerifyAa10ZoneGoNativeExport import BINARY, verify_rows

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / "artifacts/zonego/native-population"
GHIDRA = ROOT / "forensics/work/ghidra-12.1.3/ghidra_12.1.3_PUBLIC"
PROJECT = ROOT / "forensics/ghidra/ghidra-projects-aa10-server"
IMAGE = "eclipse-temurin:21-jdk-jammy@sha256:d8f38a1b0dd10ea48bfdd161614157d29ef6154ca86371446dcd54cadcda8faf"
EXPECTED_SHA = "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--addresses", nargs="+", help="explicit Ghidra virtual addresses to decompile")
    parser.add_argument("--symbols-match", nargs="+", help="bounded literal symbol/string filters instead of the default spawner inventory")
    args = parser.parse_args()
    sources = (Path(__file__), REPO / "Scripts/VerifyAa10ZoneGoNativeExport.py", REPO / "Tools/AA10ZoneGoNativeFrontier/ZoneGoSpawnerFrontier.java")
    source_hashes = {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}
    if args.addresses and args.symbols_match:
        raise ValueError("Select decompilation or symbol filtering, not both")
    if args.symbols_match and (len(args.symbols_match) > 16 or any(not 2 <= len(s) <= 100 or not s.isascii() for s in args.symbols_match)):
        raise ValueError("Use up to 16 ASCII literal filters, 2..100 characters each")
    if args.addresses and any(not re.fullmatch(r"(?:0x)?[0-9a-fA-F]{6,16}", a) for a in args.addresses):
        raise ValueError("Pass explicit hexadecimal addresses")
    OUT.mkdir(parents=True, exist_ok=True)
    phase = "decompile" if args.addresses else "symbols"
    query = args.addresses or args.symbols_match or []
    key = phase + ("-" + hashlib.sha256(" ".join(query).encode()).hexdigest()[:10] if query else "")
    name = "aaemu10-zonego-native-frontier"
    existing = subprocess.run(["docker", "ps", "-aq", "--filter", "name=^/" + name + "$"], capture_output=True, check=True).stdout
    if existing.strip():
        raise RuntimeError("Frontier container already exists; inspect its handle instead of restarting")
    command = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
               "--hostname", "zonego-native", "--add-host", "zonego-native:127.0.0.1",
               "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
               "--cpus", "2", "--memory", "3g", "--pids-limit", "128", "--tmpfs", "/tmp:rw,nosuid,size=512m",
               "--tmpfs", "/root:rw,nosuid,size=128m", "-e", "GHIDRA_HEADLESS_MAXMEM=2G",
               "-v", str(GHIDRA) + ":/ghidra:ro", "-v", str(PROJECT) + ":/project:ro",
               "-v", str(REPO / "Tools/AA10ZoneGoNativeFrontier") + ":/owned:ro",
               "-v", str(OUT) + ":/out", IMAGE, "bash", "/ghidra/support/analyzeHeadless", "/tmp", "ZoneGoFrontier",
               "-readOnly", "-noanalysis", "-scriptPath", "/owned",
               "-scriptlog", "/out/" + key + "-script.log", "-log", "/out/" + key + "-analysis.log",
               "-postScript", "ZoneGoSpawnerFrontier.java", "/out/" + key + ".json", phase, *query]
    with (OUT / (key + "-stdout.log")).open("wb") as log:
        process = subprocess.Popen(command, stdout=log, stderr=subprocess.STDOUT,
                                   **({"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}))
        print(json.dumps({"phase": phase, "process": process.pid, "owned_container": name}), flush=True)
        code = process.wait()
    log = (OUT / (key + "-stdout.log")).read_text(encoding="utf-8", errors="strict")
    if code != 0 or "ZONEGO_NATIVE_IDENTITY sha256=" + EXPECTED_SHA not in log:
        raise RuntimeError("Read-only native analysis failed; inspect " + str(OUT / (key + "-stdout.log")))
    data = json.loads((OUT / (key + ".json")).read_text(encoding="utf-8"))
    if source_hashes != {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}:
        raise RuntimeError("Native tooling changed during analysis; rerun before accepting provenance")
    if data["binary_sha256"] != EXPECTED_SHA or not data["project_read_only"]:
        raise RuntimeError("Native export identity differs")
    if args.addresses and len(data["functions"]) != len(args.addresses):
        raise RuntimeError("Requested function export is incomplete")
    verified = verify_rows(BINARY.read_bytes(), data, EXPECTED_SHA) if args.addresses else None
    evidence = {"schema_version": 1, "phase": phase, "image": IMAGE, "binary_sha256": EXPECTED_SHA,
                "project": str(PROJECT), "project_read_only": True, "automatic_analysis": False,
                "full_project_or_client_copies": 0, "game_dll_executed": False,
                "requested_addresses": args.addresses or [],
                "symbol_filters": args.symbols_match or [],
                "instruction_verification": verified,
                "tool_sha256": source_hashes,
                "ghidra_properties_sha256": hashlib.sha256((GHIDRA / "Ghidra/application.properties").read_bytes()).hexdigest(),
                "stdout_sha256": hashlib.sha256((OUT / (key + "-stdout.log")).read_bytes()).hexdigest(),
                "export_sha256": hashlib.sha256((OUT / (key + ".json")).read_bytes()).hexdigest()}
    (OUT / (key + "-manifest.json")).write_text(json.dumps(evidence, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"native_analysis": "passed", "phase": phase, "project_copies": 0}), flush=True)


if __name__ == "__main__":
    main()
