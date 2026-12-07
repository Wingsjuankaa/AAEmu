"""Independent Pak->Python->Go type2 reference proof, Linux and RAM source data.

Host work only orchestrates a read-only source archive and Docker. Two sparse
Pak cell reads remain in Python memory/sealed memfd; no World/CGF is extracted.
"""
from __future__ import annotations

import argparse
import collections
import copy
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import struct
import subprocess
import sys
import time

ROOT = Path("E:/AAEmu/rama_10")
REPO = ROOT / "server/AAEmu"
OUT = ROOT / "artifacts/zonego/vegetation-reference-proof"
PIN = "45fd9b663fb42ef8206fab1a173546925ace3d18"
GO = "golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
OVERLAYS = ["AAEmu.ZoneGo/internal/geometry/compiledplacements.go", "AAEmu.ZoneGo/internal/geometry/compiledvegetation.go", "AAEmu.ZoneGo/cmd/zoneplacements/main.go"]
FOOTER_SHA = "60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17"
NATIVE_SHA = "335b24dc8816a1f5f1c3e9e0c6c9183c373d1533bd9f48a3a306d8bc7f48d0cf"
SPANS_SHA = "2caf177f6f2bf3c9629e7029e24b84ad09fb6aa2cf0e7ef1dbb59b49f2dba4e9"
SPECS = [
    ("004_008", 63682849280, 135999, "223a9493774566011c0e134c937d0492", "bca64504d0f25429a9af2c6baaee7e32a68868358d54f6c5c85610e8cdeca0ad"),
    ("004_009", 63686357504, 138978, "3f302a94596b291fd2cf26d42c1a86f4", "c28c2c206d28481ac3cb47ad169712ae2b4c0ba98f1a29afa3d6ef8a8b5e5189"),
]


def digest(data):
    return hashlib.sha256(data).hexdigest()


def file_sha(path):
    return digest(path.read_bytes())


def require(condition, message):
    if not condition:
        raise ValueError(message)


def project(data):
    """Independent source framing, no Go output or imported parser as expected."""
    require(41 <= len(data) <= 64 * 1024 * 1024, "cell byte budget")
    u32 = lambda at: struct.unpack_from("<I", data, at)[0]
    i32 = lambda at: struct.unpack_from("<i", data, at)[0]
    at, tables = 0, []
    for _ in range(2):
        require(at + 4 <= len(data), "name count")
        count = i32(at)
        at += 4
        require(0 <= count <= 100000 and count * 260 <= len(data) - at, "name range")
        tables.append({"row_count": count, "raw_records_hex": [data[at + row * 260:at + (row + 1) * 260].hex() for row in range(count)]})
        at += count * 260
    stack, nodes, records, source_spans = [0], 0, [], []
    counts = collections.Counter()
    while stack:
        depth = stack.pop()
        require(depth < 64 and nodes < 200000 and at + 33 <= len(data), "node bounds")
        header, row = at, nodes
        require(u32(at) == 2, "node version2")
        length, mask = i32(at + 28), data[at + 32]
        at += 33
        require(0 <= length <= len(data) - at, "node payload range")
        start, end, cursor = at, at + length, at
        nodes += 1
        while cursor < end:
            require(end - cursor >= 4, "record typeword truncated")
            kind = u32(cursor)
            width = {1: 132, 2: 68, 9: 115}.get(kind)
            require(width is not None, "unsupported type; no resynchronization")
            require(width <= end - cursor, "record body truncated")
            body = data[cursor + 4:cursor + width]
            common = {"node": row, "offset": cursor, "payload_relative_offset": cursor - start, "kind": kind, "bytes": width, "raw_sha256": digest(body)}
            if kind == 1:
                model, material = struct.unpack_from("<i", body, 123)[0], struct.unpack_from("<i", body, 115)[0]
                require(model < tables[0]["row_count"] and material < tables[1]["row_count"], "local brush references")
                common.update(model_index=model, material_index=material, bounds_bits=list(struct.unpack_from("<6I", body)), matrix12_words=list(struct.unpack_from("<12I", body, 67)))
            elif kind == 2:
                common.update(bounds_bits=list(struct.unpack_from("<6I", body)), position_raw_bits=list(struct.unpack_from("<3I", body, 0x27)), scale_raw_bits=struct.unpack_from("<I", body, 0x33)[0], global_group_index_i16=struct.unpack_from("<h", body, 0x37)[0], tail_raw=list(body[0x39:0x40]))
            else:
                word = struct.unpack_from("<I", body, 107)[0]
                require((word & 0xffffff) < tables[1]["row_count"], "local decal reference")
                common.update(material_word=word, material_low24=word & 0xffffff, material_high8=word >> 24)
            records.append(common)
            source_spans.append({"node": row, "node_header_offset": header, "payload_start": start, "payload_bytes": length, "file_offset": cursor, "payload_offset": cursor - start, "kind": kind, "bytes": width, "full_record_SHA256": digest(data[cursor:cursor + width]), "body_SHA256": digest(body)})
            counts[kind] += 1
            cursor += width
        at = end
        for child in range(7, -1, -1):
            if mask & (1 << child):
                stack.append(depth + 1)
    require(at == len(data), "cell trailing bytes")
    expected = {"schema_version": 1, "profile": "compiled-placement-records-types-1-2-9-reference-lab-v1", "input_sha256": digest(data), "input_bytes": len(data), "node_count": nodes, "cell_index_bytes": nodes * 12, "record_index_bytes": len(records) * 8, "record_count": len(records), "brush_count": counts[1], "decal_count": counts[9], "vegetation_count": counts[2], "global_group_bindings_resolved": False, "collision_queries_enabled": False, "tables": tables, "records": records}
    return expected, source_spans


def compare(expected, actual):
    require(expected == actual, "full field/span/table/record projection differs")


def comparator_negatives(expected):
    row = next(i for i, rec in enumerate(expected["records"]) if rec["kind"] == 2)
    changes = []
    for key, value in [("node", 0xffffffff), ("offset", 0xffffffff), ("payload_relative_offset", 0xffffffff), ("bytes", 64), ("raw_sha256", "0" * 64), ("global_group_index_i16", -32768), ("scale_raw_bits", 0), ("position_raw_bits", [0, 0, 0]), ("bounds_bits", [0] * 6), ("tail_raw", [])]:
        altered = copy.deepcopy(expected)
        altered["records"][row][key] = value
        if altered == expected:
            altered["records"][row].pop(key)
        changes.append(("record-" + key, altered))
    altered = copy.deepcopy(expected); altered["records"].pop(); changes.append(("omitted-record", altered))
    altered = copy.deepcopy(expected); altered["global_group_bindings_resolved"] = True; changes.append(("false-global-binding", altered))
    altered = copy.deepcopy(expected); altered["tables"][0]["raw_records_hex"][0] = "00" * 260; changes.append(("table-bytes", altered))
    for name, altered in changes:
        try:
            compare(expected, altered)
        except ValueError:
            continue
        raise ValueError("negative comparator accepted " + name)
    return [name for name, _ in changes]


def worker():
    import fcntl
    out, pak = Path("/out"), Path("/pak")
    require(file_sha(Path("/native/validation.json")) == NATIVE_SHA, "native manifest SHA")
    require(file_sha(Path("/native/sample-record-spans.v1.json")) == SPANS_SHA, "native source spans SHA")
    prior = json.loads(Path("/native/sample-record-spans.v1.json").read_text())
    timings, results, cli_negatives = [], [], []

    def cli(data, label, allow=True, expected_sha=None, code=0):
        fd = os.memfd_create("aa10-cell", os.MFD_ALLOW_SEALING)
        try:
            with os.fdopen(os.dup(fd), "wb") as f:
                f.write(data)
            seals = fcntl.F_SEAL_WRITE | fcntl.F_SEAL_GROW | fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_SEAL
            fcntl.fcntl(fd, fcntl.F_ADD_SEALS, seals)
            args = ["/zoneplacements", "--cell", "/proc/self/fd/" + str(fd), "--sha256", expected_sha or digest(data)]
            if allow:
                args.append("--allow-vegetation-references")
            began, clock = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
            p = subprocess.run(args, pass_fds=[fd], capture_output=True, timeout=30)
            timings.append({"step": label, "started_utc": began, "seconds": time.monotonic() - clock, "exit": p.returncode, "sealed_memfd": True})
            require(p.returncode == code, label + ": unexpected CLI exit: " + p.stderr.decode(errors="replace"))
            if code:
                require(not p.stdout and bool(p.stderr), label + ": rejected CLI emitted output/no error")
                reason = ("requires explicit vegetation reference profile" if "default-reject" in label else
                          "SHA-256 mismatch" if "SHA-reject" in label else
                          "unsupported type" if label == "unknown11-no-resync" else
                          "truncated record" if label == "truncated-type2-no-resync" else "")
                require(bool(reason) and reason in p.stderr.decode(), label + ": incorrect rejection reason")
                cli_negatives.append({"name": label, "exit": p.returncode, "stdout_bytes": len(p.stdout), "stderr": p.stderr.decode()})
            return p.stdout
        finally:
            os.close(fd)

    before = pak.stat(); require(before.st_size == 68963258880, "pak bytes")
    total, first, first_spans = 0, None, None
    with pak.open("rb") as f:
        f.seek(-512, 2); footer = f.read(512); require(digest(footer) == FOOTER_SHA, "footer")
        for cell, off, size, md5, sha in SPECS:
            f.seek(off); data = f.read(size); total += len(data)
            require(len(data) == size and hashlib.md5(data).hexdigest() == md5 and digest(data) == sha, cell + " source MD5/SHA")
            expected, spans = project(data)
            native = next(c for c in prior["cells"] if c["cell"] == cell)
            native_records = [r for n in native["nodes"] for r in n["records"]]
            require(expected["node_count"] == native["node_count"] and len(spans) == len(native_records) and all(n["stop"] is None for n in native["nodes"]), "source native counts/complete")
            for new, old in zip(spans, native_records):
                require((new["file_offset"], new["payload_offset"], new["kind"], new["bytes"], new["full_record_SHA256"]) == (old["file_offset"], old["payload_offset"], old["kind"], old["bytes"], old["SHA256"]), "native source record span/hash")
            a = cli(data, cell + "-allow-process1"); b = cli(data, cell + "-allow-process2")
            require(a == b, "fresh-process nondeterminism")
            compare(expected, json.loads(a))
            (out / (cell + "-projection.json")).write_bytes(a)
            (out / (cell + "-expected.json")).write_text(json.dumps(expected, indent=2) + "\n")
            (out / (cell + "-source-spans.json")).write_text(json.dumps(spans, indent=2) + "\n")
            cli(data, cell + "-default-reject", allow=False, code=1)
            cli(data, cell + "-SHA-reject", expected_sha="0" * 64, code=1)
            negatives = comparator_negatives(expected)
            groups = [r["global_group_index_i16"] for r in expected["records"] if r["kind"] == 2]
            require(all(g >= expected["tables"][0]["row_count"] for g in groups), "global group proof should exceed local table")
            results.append({"cell": cell, "source_package_offset": off, "bytes": size, "MD5_actual_and_index": md5, "SHA256_actual": sha, "node_count": expected["node_count"], "records": expected["record_count"], "vegetation": expected["vegetation_count"], "brushes": expected["brush_count"], "decals": expected["decal_count"], "global_group_min": min(groups), "global_group_max": max(groups), "NameTable260_counts": [t["row_count"] for t in expected["tables"]], "projection_SHA256": digest(a), "all_fields_spans_raw64_SHA_compared": True, "comparator_negatives_rejected": negatives})
            if first is None:
                first, first_spans = data, spans
        f.seek(-512, 2); require(f.read(512) == footer, "footer changed")
    after = pak.stat(); require((before.st_size, before.st_mtime_ns, before.st_ino) == (after.st_size, after.st_mtime_ns, after.st_ino), "package metadata changed")
    require(total == 274977 and sum(r["vegetation"] for r in results) == 225 and sum(r["brushes"] for r in results) == 41 and sum(r["node_count"] for r in results) == 7673, "two-cell totals")
    rec = next(r for r in first_spans if r["kind"] == 2)
    mutated = bytearray(first); struct.pack_into("<I", mutated, rec["file_offset"], 11)
    cli(mutated, "unknown11-no-resync", code=1)
    last = next(r for r in first_spans if r["kind"] == 2 and r["file_offset"] + r["bytes"] == r["payload_start"] + r["payload_bytes"])
    cut = last["file_offset"] + last["bytes"] - 1
    mutated = bytearray(first[:cut] + first[cut + 1:]); struct.pack_into("<I", mutated, last["node_header_offset"] + 28, last["payload_bytes"] - 1)
    cli(mutated, "truncated-type2-no-resync", code=1)
    mutated = bytearray(first); struct.pack_into("<h", mutated, rec["file_offset"] + 4 + 0x37, -32768); struct.pack_into("<I", mutated, rec["file_offset"] + 4 + 0x33, 0x7fc12345)
    expected, _ = project(mutated); compare(expected, json.loads(cli(mutated, "synthetic-signed-group-NaN-scale")))
    report = {"schema_version": 1, "completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "script_SHA256": file_sha(Path(__file__)), "native_manifest_SHA256": NATIVE_SHA, "native_record_spans_SHA256": SPANS_SHA, "runtime_uid": os.getuid(), "binary_SHA256": file_sha(Path("/zoneplacements")), "cells": results, "totals": {"source_bytes_read": total, "footer_bytes_read": 1024, "nodes": 7673, "records": 266, "vegetation": 225, "brushes": 41, "decals": 0}, "CLI_negatives": cli_negatives, "synthetic_signed_group_NaN_scale_preserved": True, "timings": timings, "cells_in_sealed_memfd_only": True, "World_CGF_payload_files_persisted": 0, "global_group_model_binding_resolved": False, "collision_queries_enabled": False, "full_main_census_claimed": False, "package_footer_SHA256": FOOTER_SHA, "package_stable": True}
    (out / "worker-proof.json").write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({"status": "PASS", "totals": report["totals"], "CLI_negative_count": len(cli_negatives), "worker_SHA256": file_sha(out / "worker-proof.json")}))


def host():
    sys.path.insert(0, str(REPO / "Scripts"))
    import BuildAa10ZoneGoImage as build
    OUT.mkdir(parents=True, exist_ok=True)
    script = REPO / "Scripts/RunAa10ZoneGoVegetationProof.py"
    snapshot = {name: file_sha(REPO / name) for name in OVERLAYS}
    script_sha, helper_sha = file_sha(script), file_sha(REPO / "Scripts/BuildAa10ZoneGoImage.py")
    original = build.git
    def pinned(*args):
        return (PIN + "\n").encode() if args == ("rev-parse", "HEAD") else original(*args)
    build.git = pinned
    try:
        context, manifest = build.source_context(OVERLAYS)
    finally:
        build.git = original
    require(manifest["overlay_sha256"] == snapshot, "source overlay capture")
    (OUT / "source-context-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
    started = dt.datetime.now(dt.timezone.utc).isoformat(); clock = time.monotonic()
    build_cmd = ["docker", "run", "--rm", "-i", "--network", "none", "--read-only", "--cpus", "2", "--memory", "1g", "--pids-limit", "128", "--tmpfs", "/tmp:rw,exec,nosuid,size=384m", "--tmpfs", "/src:rw,nosuid,size=32m", "--mount", "type=bind,source=" + str(OUT) + ",target=/out", "--mount", "type=bind,source=" + str(ROOT / "artifacts/zonego/go-cache") + ",target=/cache", GO, "sh", "-c", "tar -xf - -C /src && cd /src && GOCACHE=/cache GOMAXPROCS=2 CGO_ENABLED=0 GOTOOLCHAIN=local go build -o /out/zoneplacements ./cmd/zoneplacements"]
    with (OUT / "build.log").open("wb") as log:
        result = subprocess.run(build_cmd, input=context, stdout=log, stderr=subprocess.STDOUT, timeout=240)
    require(result.returncode == 0, "CLI build failed; see build.log")
    build_seconds = time.monotonic() - clock
    native = ROOT / "artifacts/zonego/native-navigation/compiled-placement-type2-frontier"
    cmd = ["docker", "run", "--rm", "--network", "none", "--read-only", "--user", "65532:65532", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "1g", "--pids-limit", "64", "-e", "PYTHONDONTWRITEBYTECODE=1", "--mount", "type=bind,source=" + str(ROOT / "zones/retail-zone-server-r575/game_pak") + ",target=/pak,readonly", "--mount", "type=bind,source=" + str(native) + ",target=/native,readonly", "--mount", "type=bind,source=" + str(script) + ",target=/proof.py,readonly", "--mount", "type=bind,source=" + str(OUT / "zoneplacements") + ",target=/zoneplacements,readonly", "--mount", "type=bind,source=" + str(OUT) + ",target=/out", PYTHON, "python", "/proof.py", "--worker"]
    with (OUT / "worker.log").open("wb") as log:
        result = subprocess.run(cmd, stdout=log, stderr=subprocess.STDOUT, timeout=180)
    require(result.returncode == 0, "independent worker failed; see worker.log")
    worker_result = json.loads((OUT / "worker-proof.json").read_text())
    require(snapshot == {name: file_sha(REPO / name) for name in OVERLAYS} and file_sha(script) == script_sha and file_sha(REPO / "Scripts/BuildAa10ZoneGoImage.py") == helper_sha, "sources changed")
    (OUT / "README_es.md").write_text(
        "# Prueba independiente de referencias CVegetation\n\n"
        "Dos lecturas dispersas RO del Pak Zone retail: main/cells/004_008 y004_009,274977B total; "
        "MD5/SHA actuales y footer512 verificados. No se guarda object.dat ni CGF: cada ejecución Go recibe "
        "los bytes por memfd sellado write/grow/shrink/seal, UID65532, CPU2/RAM1GiB, sin red.\n\n"
        "El parser Python propio recorre dos tablas260 y preorder33/version2, sin importar código Go ni el "
        "parser nativo anterior como expected. Los266records(225type2/41brush/0decal) y7673Nodes se cotejan "
        "con el dossier nativo SHA-pinned y con la CLI. Cada type2 compara Node/file/payload offsets, width68, "
        "SHA del cuerpo64, bounds6, position3, scale raw, signedI16 global group ytail7. El header opaco15B "
        "restante queda cubierto por SHA64; no se le inventan campos. Tablas260 completas y todas las filas "
        "brush también se cotejan. Cada celda se ejecuta dos veces en procesos nuevos y stdout coincide.\n\n"
        "Los grupos908..3287 exceden las tablas locales[1,1]; no son StatObj índices. Global binding permanece "
        "false. Hay26 falsificaciones de proyección rechazadas y6negativos CLI con exit1/stdout0 y razón "
        "específica: default2, SHA2, unknown11 ytruncado2. Un sintético conserva group−32768 yscaleNaN raw.\n\n"
        "Sólo HEAD51+3overlays Root explícitos se compilan en RAM; hashes antes/después iguales. No se "
        "resuelven modelos/posesWorld, materiales ni colliders; no se recorre unknown11/13/6/14, no se amplía "
        "el censo main ni se declara cobertura completa World o ahorroRAM. Los archivos expected/projection "
        "son metadatos/valores/hash; no serializan el payload World completo.\n", encoding="utf-8")
    artifacts = {p.name: {"bytes": p.stat().st_size, "SHA256": file_sha(p)} for p in sorted(OUT.iterdir()) if p.is_file() and p.name != "proof-latest.json"}
    proof = {"schema_version": 1, "started_utc": started, "completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True, "script_SHA256": script_sha, "helper_SHA256": helper_sha, "source_context_commit": PIN, "explicit_overlays": snapshot, "context_files": manifest["files"], "context_bytes_in_RAM": manifest["context_bytes"], "build_seconds": build_seconds, "total_seconds": time.monotonic() - clock, "images": {"Go": GO, "Python": PYTHON}, "worker_totals": worker_result["totals"], "all_sources_before_after_equal": True, "World_CGF_payload_files_persisted": 0, "DLL_Ghidra_runtime_Git_changes": False, "global_group_binding_resolved": False, "artifacts": artifacts}
    (OUT / "proof-latest.json").write_text(json.dumps(proof, indent=2) + "\n")
    print((OUT / "worker.log").read_text())
    print(json.dumps({"proof_SHA256": file_sha(OUT / "proof-latest.json"), "source_commit": PIN, "sources": snapshot, "total_seconds": proof["total_seconds"]}))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--worker", action="store_true", help=argparse.SUPPRESS)
    args = parser.parse_args()
    worker() if args.worker else host()
