"""Bounded original AA10 navigation/AI analysis in Linux Docker.

Imports only the pinned 2 MiB AI DLL into a task-owned index once. Later calls
reuse that index read-only; never executes retail code or copies a full runtime.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
from pathlib import Path
import struct
import subprocess

from VerifyAa10ZoneGoNativeExport import verify_rows

SHA = "a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921"
DEFAULT_FILTERS = ["netmission", "CGraph", "Waypoint", "Triangular", "Navigation", "GetEnclosing"]


def verify_symbol_strings(raw, data):
    """Check discovered string bytes, rather than trusting analyzed metadata."""
    pe = struct.unpack_from("<I", raw, 60)[0]
    optional = pe+24
    base = struct.unpack_from("<Q", raw, optional+24)[0]
    if base != int(data["base"], 16):
        raise ValueError("Analysis image base differs")
    count = struct.unpack_from("<H", raw, pe+6)[0]
    table = optional+struct.unpack_from("<H", raw, pe+20)[0]
    sections = [struct.unpack_from("<IIII", raw, table+i*40+8)[1:] for i in range(count)]
    checked = total = 0
    for symbol in data["symbols"]:
        value = symbol.get("string")
        if value is None:
            continue
        encoded = value.encode("utf-8")+b"\0"
        relative = int(symbol["address"], 16)-base
        offsets = [offset+relative-rva for rva, size, offset in sections
                   if rva <= relative and relative+len(encoded) <= rva+size]
        if len(offsets) != 1 or raw[offsets[0]:offsets[0]+len(encoded)] != encoded:
            raise ValueError("Analyzed symbol string differs from original PE")
        checked += 1
        total += len(encoded)
    return {"symbol_strings": checked, "string_bytes": total, "every_symbol_string_matches_pe": True}


def main():
    # Keep the byte verifier importable in a shallow, read-only Linux test mount;
    # runtime/project locations are needed only when actually launching analysis.
    from InspectAa10ZoneGoSpawnerNative import GHIDRA, IMAGE, REPO, ROOT
    BINARY = ROOT / "zones/retail-zone-server-r575/Bin64/cryaisystem_dedicate.dll"
    OUT = ROOT / "artifacts/zonego/native-navigation"
    PROJECT = OUT / "ai-project"
    parser = argparse.ArgumentParser(description=__doc__)
    selection = parser.add_mutually_exclusive_group()
    selection.add_argument("--addresses", nargs="+")
    selection.add_argument("--symbols-match", nargs="+")
    args = parser.parse_args()
    symbols = args.addresses is None
    selected = args.symbols_match or DEFAULT_FILTERS if symbols else args.addresses
    if not 1 <= len(selected) <= (16 if symbols else 32):
        raise ValueError("Selection exceeds the bounded query budget")
    if symbols and any(not s.isascii() or not 2 <= len(s) <= 100 for s in selected):
        raise ValueError("Require 2..100 character ASCII literal filters")
    if not symbols and any(not re.fullmatch(r"31[0-9a-fA-F]{6}", s) for s in selected):
        raise ValueError("Require explicit AI module virtual addresses")
    raw = BINARY.read_bytes()
    if len(raw) != 2160640 or hashlib.sha256(raw).hexdigest() != SHA:
        raise ValueError("Original AI module identity differs")
    name = "aaemu10-zonego-navigation-native"
    if subprocess.check_output(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).strip():
        raise RuntimeError("Owned analysis exists; follow its current handle")
    OUT.mkdir(parents=True, exist_ok=True)
    PROJECT.mkdir(exist_ok=True)
    existing = (PROJECT/"ZoneGoNavigationAI.gpr").exists()
    if existing and not (PROJECT/"accepted-import.json").is_file():
        raise RuntimeError("Inspect the unfinished owned import before reusing its index")
    if existing and json.loads((PROJECT/"accepted-import.json").read_text(encoding="utf-8"))["binary_sha256"] != SHA:
        raise RuntimeError("Owned index identity differs")
    if sum(p.stat().st_size for p in PROJECT.rglob("*") if p.is_file()) > 256*1024*1024:
        raise RuntimeError("Owned single-module index exceeds 256 MiB")
    mode = ("ai-symbols" if symbols else "ai-view") if existing else ("ai-import-symbols" if symbols else "ai-import")
    key = ("symbols-" if symbols else "decompile-")+hashlib.sha256(" ".join(selected).encode()).hexdigest()[:10]
    sources = [Path(__file__), REPO/"Scripts/InspectAa10ZoneGoSpawnerNative.py",
               REPO/"Scripts/VerifyAa10ZoneGoNativeExport.py", REPO/"Tools/AA10ZoneGoNativeFrontier/ZoneGoSpawnerFrontier.java"]
    hashes = {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}
    command = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
               "--hostname", "zonego-native", "--add-host", "zonego-native:127.0.0.1", "--network", "none", "--read-only",
               "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "3g", "--pids-limit", "128",
               "--tmpfs", "/tmp:rw,nosuid,size=512m", "--tmpfs", "/root:rw,nosuid,size=128m", "-e", "GHIDRA_HEADLESS_MAXMEM=2G",
               "-v", str(GHIDRA)+":/ghidra:ro", "-v", str(BINARY)+":/binary/cryaisystem_dedicate.dll:ro",
               "-v", str(REPO/"Tools/AA10ZoneGoNativeFrontier")+":/owned:ro", "-v", str(OUT)+":/out",
               "-v", str(PROJECT)+":/project"+(":ro" if existing else ""), IMAGE,
               "bash", "/ghidra/support/analyzeHeadless"]
    command += (["/tmp", "ZoneGoNavigationView", "-readOnly", "-noanalysis"] if existing else
                ["/project", "ZoneGoNavigationAI", "-import", "/binary/cryaisystem_dedicate.dll", "-analysisTimeoutPerFile", "180"])
    command += ["-scriptPath", "/owned", "-scriptlog", "/out/"+key+"-script.log", "-log", "/out/"+key+"-analysis.log",
                "-postScript", "ZoneGoSpawnerFrontier.java", "/out/"+key+".json", mode, *selected]
    with (OUT/(key+"-stdout.log")).open("wb") as log:
        options = {"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}
        process = subprocess.Popen(command, stdout=log, stderr=subprocess.STDOUT, **options)
        print(json.dumps({"owned_container": name, "analysis_process": process.pid, "index_reused_read_only": existing}), flush=True)
        code = process.wait()
    log = (OUT/(key+"-stdout.log")).read_text(encoding="utf-8")
    if code or "ZONEGO_NATIVE_IDENTITY sha256="+SHA not in log or "analysis timed out" in log.lower():
        raise RuntimeError("Native AI analysis failed or incomplete; inspect its retained logs")
    if hashes != {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}:
        raise RuntimeError("Analysis sources changed during execution")
    data = json.loads((OUT/(key+".json")).read_text(encoding="utf-8"))
    if not data.get("owned_ai_project") or data["project_read_only"] != existing or data["binary_sha256"] != SHA:
        raise RuntimeError("AI analysis scope differs")
    if not symbols and len(data["functions"]) != len(selected):
        raise RuntimeError("Function selection incomplete")
    verified = verify_symbol_strings(raw, data) if symbols else verify_rows(raw, data, SHA)
    index_bytes = sum(p.stat().st_size for p in PROJECT.rglob("*") if p.is_file())
    if index_bytes > 256*1024*1024 or (OUT/(key+".json")).stat().st_size > 16*1024*1024:
        raise RuntimeError("Analysis output exceeds its disk budget")
    manifest = {"binary_sha256": SHA, "binary_bytes": len(raw), "image": IMAGE,
                "symbols_only": symbols, "selected": selected, "index_reused_read_only": existing,
                "index_bytes": index_bytes, "verification": verified, "game_dll_executed": False,
                "full_client_or_runtime_copies": 0, "source_sha256": hashes,
                "export_sha256": hashlib.sha256((OUT/(key+".json")).read_bytes()).hexdigest()}
    (OUT/(key+"-manifest.json")).write_text(json.dumps(manifest, indent=2)+"\n", encoding="utf-8")
    if not existing:
        (PROJECT/"accepted-import.json").write_text(json.dumps({"binary_sha256": SHA, "automatic_analysis_completed": True})+"\n", encoding="utf-8")
    print(json.dumps({"native_navigation_frontier": "passed", "symbols" if symbols else "functions": len(data["symbols" if symbols else "functions"]), "index_bytes": index_bytes}), flush=True)


if __name__ == "__main__":
    main()
