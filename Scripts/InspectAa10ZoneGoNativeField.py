"""Find bounded native field-offset candidates in getter/global-reference callers.

Matches are discovery only: the scalar may belong to another object. Follow
each candidate's real def/use before assigning field semantics or changing Go.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess

from InspectAa10ZoneGoSpawnerNative import REPO, ROOT, OUT, GHIDRA, PROJECT, IMAGE, EXPECTED_SHA
from VerifyAa10ZoneGoNativeExport import BINARY, verify_rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("getter")
    parser.add_argument("offset")
    parser.add_argument("singleton")
    parser.add_argument("--function-range", nargs=2, help="optional explicit VA range, at most 256 KiB; discovery only")
    parser.add_argument("--global-stores", action="store_true", help="bounded whole-code store candidates, no receiver-alias inference")
    args = parser.parse_args()
    values = [args.getter, args.offset, args.singleton]
    if any(not re.fullmatch(r"[0-9a-fA-F]{1,16}", v) for v in values) or int(args.offset, 16) > 0x10000:
        raise ValueError("Explicit hexadecimal addresses/offset within 64 KiB required")
    values.append(format(int(args.singleton, 16)+int(args.offset, 16), "x"))
    if args.function_range:
        if args.global_stores:
            raise ValueError("Select a function range or the bounded global store scan")
        if any(not re.fullmatch(r"[0-9a-fA-F]{1,16}", v) for v in args.function_range):
            raise ValueError("Explicit hexadecimal function range required")
        span = int(args.function_range[1],16)-int(args.function_range[0],16)
        if not 0 < span <= 0x40000:
            raise ValueError("Function range exceeds 256 KiB")
        values.extend(args.function_range)
    if args.global_stores:
        values.extend(["39000000", "3a000000", "global-stores"])
    sources = [Path(__file__), REPO/"Tools/AA10ZoneGoNativeFrontier/ZoneGoFieldCallers.java",
               REPO/"Scripts/InspectAa10ZoneGoSpawnerNative.py", REPO/"Scripts/VerifyAa10ZoneGoNativeExport.py"]
    hashes = {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}
    name = "aaemu10-zonego-native-frontier"
    existing = subprocess.check_output(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"])
    if existing.strip():
        raise RuntimeError("A native frontier is active; inspect its existing handle")
    OUT.mkdir(parents=True, exist_ok=True)
    key = "field-callers-"+hashlib.sha256(" ".join(values).encode()).hexdigest()[:10]
    command = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
               "--hostname", "zonego-native", "--add-host", "zonego-native:127.0.0.1", "--network", "none", "--read-only",
               "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "3g", "--pids-limit", "128",
               "--tmpfs", "/tmp:rw,nosuid,size=512m", "--tmpfs", "/root:rw,nosuid,size=128m", "-e", "GHIDRA_HEADLESS_MAXMEM=2G",
               "-v", str(GHIDRA)+":/ghidra:ro", "-v", str(PROJECT)+":/project:ro",
               "-v", str(REPO/"Tools/AA10ZoneGoNativeFrontier")+":/owned:ro", "-v", str(OUT)+":/out", IMAGE,
               "bash", "/ghidra/support/analyzeHeadless", "/tmp", "ZoneGoField", "-readOnly", "-noanalysis", "-scriptPath", "/owned",
               "-scriptlog", "/out/"+key+"-script.log", "-log", "/out/"+key+"-analysis.log",
               "-postScript", "ZoneGoFieldCallers.java", "/out/"+key+".json", *values]
    with (OUT/(key+"-stdout.log")).open("wb") as log:
        options = {"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}
        process = subprocess.Popen(command, stdout=log, stderr=subprocess.STDOUT, **options)
        print(json.dumps({"owned_container": name, "process": process.pid}), flush=True)
        code = process.wait()
    log = (OUT/(key+"-stdout.log")).read_text(encoding="utf-8")
    if code or "ZONEGO_NATIVE_IDENTITY sha256="+EXPECTED_SHA not in log:
        raise RuntimeError("Field candidate discovery failed; inspect "+str(OUT/(key+"-stdout.log")))
    data = json.loads((OUT/(key+".json")).read_text())
    if hashes != {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}:
        raise RuntimeError("Field discovery sources changed during inspection")
    verified = verify_rows(BINARY.read_bytes(), data, EXPECTED_SHA)
    manifest = {"binary_sha256": EXPECTED_SHA, "image": IMAGE, "candidate_only": True,
                "project_read_only": True, "game_dll_executed": False, "full_copies": 0,
                "source_sha256": hashes, "instruction_verification": verified,
                "export_sha256": hashlib.sha256((OUT/(key+".json")).read_bytes()).hexdigest()}
    (OUT/(key+"-manifest.json")).write_text(json.dumps(manifest,indent=2)+"\n",encoding="utf-8")
    print(json.dumps({"discovery": "passed", "candidate_functions": len(data["functions"]), "export": key+".json"}),flush=True)


if __name__ == "__main__":
    main()
