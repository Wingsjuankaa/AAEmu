"""Native-anchored spawner signal decode/planning proof, entirely offline.

Current production C# writer fixtures + independent Python wire/control model.
No World connection, actor execution, calendar or gameplay acceptance.
"""
from __future__ import annotations

import hashlib
import itertools
import json
import math
from pathlib import Path
import struct
import subprocess
import sys

GO = "golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
SDK = "sha256:7dc8b4e3c693398da8c3a63b1258ada26a6b2dd0f8e388ebe3720ed719491458"
NATIVE_SHA = "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a"
EXPORTS = ("decompile-25a4391c4f.json", "decompile-59e063edb8.json", "decompile-0ad6aa844e.json", "decompile-3f3a77734f.json", "decompile-1645f81d6c.json")


def require(value, message):
    if not value:
        raise RuntimeError(message)


def decode(raw):
    """Independent struct cursor; no Go helper or fixture expected values used."""
    if not 33 <= len(raw) <= 48:
        return None
    pos = 0

    def take(n):
        nonlocal pos
        if n > len(raw)-pos:
            raise ValueError("truncated")
        value, pos = raw[pos:pos+n], pos+n
        return value

    def number(fmt):
        return struct.unpack("<"+fmt, take(struct.calcsize("<"+fmt)))[0]

    try:
        sid, code, reason = number("I"), number("B"), number("B")
        r = {"Type": reason, "Scalar32": 0, "Scalar16": 0, "CastAction": [0]*15, "CastActionBytes": 0}
        if reason == 1:
            r["Scalar32"], r["Scalar16"] = number("I"), number("H")
        elif reason in (2, 4, 9):
            r["Scalar32"] = number("I")
        elif reason in (3, 6):
            start, kind = pos, number("B")
            if kind not in range(5):
                return None
            # Independent field schema for each native CastAction arm.
            shapes = ("IH", "IHII", "I3sIBB", "II3s", "I3s")
            take(struct.calcsize("<"+shapes[kind]))
            cast = list(raw[start:pos])
            r["CastAction"], r["CastActionBytes"] = cast+[0]*(15-len(cast)), len(cast)
        c = {"Type": number("B"), "CharacterID": 0, "Value": 0, "NPCID": 0, "TemplateID": 0, "OwnerID": 0, "Flag": 0}
        if c["Type"] == 0:
            c["CharacterID"], c["Value"] = number("Q"), number("Q")
        elif c["Type"] == 1:
            c["NPCID"] = int.from_bytes(take(3), "little")
            c["TemplateID"], c["OwnerID"], c["Flag"] = number("I"), number("Q"), number("B")
        else:
            return None
        trailing, death, aggro, lifetime = number("i"), bool(number("B")), bool(number("B")), number("f")
        if pos != len(raw) or not math.isfinite(lifetime):
            return None
        return {"SpawnerID": sid, "Code": code, "Reason": r, "Creator": c, "SpawnType": trailing,
                "DespawnOnCreatorDeath": death, "UseSummonerAggroTarget": aggro, "LifeTime": lifetime}
    except (ValueError, struct.error):
        return None


def reference_plan(policy, code, reason):
    gates = ((not policy["Enabled"], "ignored_disabled"),
             (policy["TowerDefense"] and reason != 1, "ignored_tower_reason"),
             (policy["GameSchedule"] and reason != 2, "ignored_schedule_reason"))
    disposition = next((name for closed, name in gates if closed), "accepted" if 1 <= code <= 9 else "unknown_event")
    actions = []
    if disposition == "accepted":
        # Branch-table contract transcribed from the verified native control
        # flow. "clear_queue" is inside native SpawnAllOnce, before its loop.
        branches = {
            1: ["activate", "clear_queue", "queue_missing"], 2: ["deactivate", "clear_queue"],
            3: ["activate", "clear_queue", "spawn_persistent_one", "disable_on_persistent_success"],
            4: ["deactivate", "clear_queue", "disable_events"],
            5: ["activate"]+([] if reason == 4 else ["remove_spawned"])+["clear_queue", "spawn_all_once", "deactivate"],
            6: ["deactivate", "remove_spawned", "clear_queue"],
            7: ["activate", "clear_queue", "spawn_all_once"],
            8: ["activate", "clear_queue", "spawn_all_once", "deactivate"],
            9: ["respawn_lost_group_members"]}
        actions = [{"Kind": name} for name in branches[code]]
        if code == 1:
            actions[2]["RetryMS"] = 100
        if code == 6 and reason == 2:
            actions[1]["RespectState2"] = True
    return {"Disposition": disposition, "Count": len(actions), "Actions": actions+[{"Kind": ""}]*(5-len(actions))}


def reason_payload(reason, kind=0):
    if reason == 1:
        return struct.pack("<IH", 0x76543210, 0xabcd)
    if reason in (2, 4, 9):
        return struct.pack("<I", 0xfedcba98)
    if reason in (3, 6):
        bodies = (struct.pack("<IH", 0x76543210, 0xabcd), struct.pack("<IHII", 0x76543210, 0xabcd, 0x89abcdef, 0xfedcba98),
                  struct.pack("<I3sIBB", 0x12345678, b"\x11\x22\x33", 0x89abcdef, 1, 0),
                  struct.pack("<II3s", 0x12345678, 0x89abcdef, b"\x11\x22\x33"), struct.pack("<I3s", 0x12345678, b"\x11\x22\x33"))
        return bytes([kind])+bodies[kind]
    return b""


def prepare():
    from VerifyAa10ZoneGoNativeExport import verify_rows
    raw = Path("/binary/x2game-dev_dedicate.dll").read_bytes()
    require(hashlib.sha256(raw).hexdigest() == NATIVE_SHA, "Native PE changed")
    verified = {}
    for name in EXPORTS:
        data = json.loads((Path("/native")/name).read_text())
        verified[name] = verify_rows(raw, data, NATIVE_SHA)
    pe = struct.unpack_from("<I", raw, 60)[0]
    count, optional_size = struct.unpack_from("<H", raw, pe+6)[0], struct.unpack_from("<H", raw, pe+20)[0]
    sections = [struct.unpack_from("<IIII", raw, pe+24+optional_size+40*i+8) for i in range(count)]
    def read(rva, n):
        offsets = [physical+rva-start for _, start, size, physical in sections if start <= rva and rva+n <= start+size]
        require(len(offsets) == 1, "Native table is not uniquely file-backed")
        return raw[offsets[0]:offsets[0]+n]
    table = struct.unpack("<9I", read(0x349b60, 36))
    require(table == (0x3499d8, 0x349a02, 0x349a1f, 0x349a78, 0x349a9d, 0x349ad1, 0x349afd, 0x349b19, 0x349b22), "Native event dispatch changed")
    reader_slots = {0x30: 0x39710d00, 0x38: 0x392a49f0, 0x40: 0x39710d00,
                    0x78: 0x39528be0, 0x80: 0x39528d60, 0x88: 0x39528d40,
                    0x90: 0x39528bc0, 0x98: 0x39528be0, 0xf0: 0x39528d60, 0xf8: 0x39528bc0}
    require(all(struct.unpack("<Q", read(0x10312f8+slot, 8))[0] == target for slot, target in reader_slots.items()), "XlNetInputSerialize vtable differs")
    doc = json.loads(Path("/fixture/fixtures.json").read_text())
    bodies = []
    for f in doc["fixtures"]:
        frame = bytes.fromhex(f["frame_hex"])
        require(len(frame) == 37 and struct.unpack_from("<HH", frame) == (35, 0x70), "C# signal envelope differs")
        bodies.append(frame[4:])
    require(len(bodies) == 88, "Current C# fixture coverage differs")
    policies = [dict(zip(("Enabled", "TowerDefense", "GameSchedule"), flags)) for flags in itertools.product((False, True), repeat=3)]
    count = invalid = 0
    with Path("/out/samples.jsonl").open("w") as stream:
        def add(body, policy):
            nonlocal count, invalid
            stream.write(json.dumps({"ID": count, "BodyHex": body.hex(), "Policy": policy}, separators=(",", ":"))+"\n")
            invalid += decode(body) is None
            count += 1
        for body, policy in itertools.product(bodies, policies):
            add(body, policy)
        for code, reason, policy in itertools.product(range(256), (0, 1, 2, 4, 5, 7, 8, 9, 255), policies):
            base = bytearray(bodies[0]); base[4] = code
            add(base[:5]+bytes([reason])+reason_payload(reason)+base[6:], policy)
        for code, reason, kind, policy in itertools.product(range(1, 10), (3, 6), range(5), policies):
            base = bytearray(bodies[0]); base[4] = code
            add(base[:5]+bytes([reason])+reason_payload(reason, kind)+base[6:], policy)
        for body in bodies:
            for cut in range(len(body)):
                add(body[:cut], policies[-1])
            add(body+b"\x00", policies[-1])
            v = bytearray(body); v[6] = 255; add(v, policies[-1])
            v = bytearray(body); v[-4:] = struct.pack("<f", float("inf")); add(v, policies[-1])
    require(count <= 32768 and Path("/out/samples.jsonl").stat().st_size < 16*1024*1024, "Signal corpus exceeds replay budget")
    Path("/out/preparation.json").write_text(json.dumps({"samples": count, "invalid_samples": invalid, "csharp_fixtures": len(bodies),
        "event_codes": 256, "policies": len(policies), "known_events": 9, "native_sha256": NATIVE_SHA,
        "native_event_targets_rva": list(table), "binary_reader_vtable_slots": {hex(k): hex(v) for k, v in reader_slots.items()},
        "binary_group_presence_bytes": 0, "native_exports_verified": verified}, indent=2)+"\n")


def verify():
    count = 0
    with Path("/out/samples.jsonl").open() as inputs, Path("/out/results.jsonl").open() as outputs:
        for line in inputs:
            s, got = json.loads(line), json.loads(next(outputs))
            require(got["ID"] == s["ID"] == count, "Lost/duplicate/reordered signal result")
            expected = decode(bytes.fromhex(s["BodyHex"]))
            if expected is None:
                require(got == {"ID": count, "Invalid": True}, "Invalid decode exposed partial data/plan")
            else:
                require(got.get("Decoded") == expected and not got.get("Invalid"), "Independent wire decode differs")
                require(got.get("Plan") == reference_plan(s["Policy"], expected["Code"], expected["Reason"]["Type"]), "Native event plan differs")
            count += 1
        require(not outputs.read(), "Extra signal results")
    result = json.loads(Path("/out/preparation.json").read_text())
    require(count == result["samples"], "Signal sample count differs")
    result.update({"passed": False, "decode_and_plan_checks_passed": True, "world_connections": 0,
                   "live_signal_execution_accepted": False, "functional_zone_memory_saving_measured": False})
    Path("/out/signal-proof-latest.json").write_text(json.dumps(result, indent=2)+"\n")


def main():
    repo = Path(__file__).resolve().parents[1]
    root = repo.parents[1]
    out = root/"artifacts/zonego/signals"
    out.mkdir(parents=True, exist_ok=True)
    manifest = out/"signal-proof-latest.json"
    manifest.write_text(json.dumps({"passed": False, "state": "running"})+"\n")
    paths = [Path(__file__), repo/"Scripts/VerifyAa10ZoneGoNativeExport.py", repo/"Tools/AA10ZoneGoSpawnerFixtures/Program.cs",
             repo/"Tools/AA10ZoneGoSpawnerFixtures/AA10ZoneGoSpawnerFixtures.csproj", *(repo/"AAEmu.ZoneGo").rglob("*.go")]
    hashes = {str(p.relative_to(repo)): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
    base = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "128", "--cpus", "2", "--memory", "1g"]
    artifact = root/"artifacts/zonego"
    fixture = artifact/"spawner-fixtures/fixtures.json"
    sdk = [*base, "--tmpfs", "/tmp:rw,nosuid,size=128m", "-e", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "-v", str(repo)+":/src:ro", "-v", str(artifact)+":/artifacts", "-w", "/src", SDK]
    subprocess.run([*sdk, "dotnet", "build", "Tools/AA10ZoneGoSpawnerFixtures/AA10ZoneGoSpawnerFixtures.csproj", "-c", "Release", "--artifacts-path", "/artifacts/spawner-fixtures", "--configfile", "/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config"], check=True)
    subprocess.run([*sdk, "dotnet", "/artifacts/spawner-fixtures/bin/AA10ZoneGoSpawnerFixtures/release/AA10ZoneGoSpawnerFixtures.dll", "/src", "/artifacts/spawner-fixtures/fixtures.json"], check=True)
    require(not list((artifact/"spawner-fixtures/bin").rglob("AAEmu.Game.dll")), "Fixture copied Game instead of resolving it in place")
    require(fixture.read_bytes() == (repo/"AAEmu.ZoneGo/internal/entity/testdata/spawner-event-fixtures.json").read_bytes(), "Committed producer fixture differs; review regeneration")
    writer_sources = json.loads(fixture.read_text())["source_files"]
    require(all(hashlib.sha256((repo/p).read_bytes()).hexdigest() == h for p, h in writer_sources.items()), "Current packet writer provenance differs")
    mounts = ["-e", "PYTHONDONTWRITEBYTECODE=1", "-v", str(repo/"Scripts")+":/scripts:ro", "-v", str(out)+":/out"]
    subprocess.run([*base, *mounts, "-v", str(fixture.parent)+":/fixture:ro", "-v", str(artifact/"native-population")+":/native:ro",
                    "-v", str(root/"zones/retail-zone-server-r575/Bin64/x2game-dev_dedicate.dll")+":/binary/x2game-dev_dedicate.dll:ro", PYTHON, "python", "-B", "/scripts/RunAa10ZoneGoSignalProof.py", "prepare"], check=True)
    subprocess.run([*base, "--tmpfs", "/tmp:rw,nosuid,size=128m", "-e", "GOTOOLCHAIN=local", "-e", "CGO_ENABLED=0", "-e", "GOMAXPROCS=2", "-e", "GOCACHE=/cache",
                    "-v", str(repo/"AAEmu.ZoneGo")+":/src:ro", "-v", str(artifact/"go-cache")+":/cache", "-v", str(out)+":/out", "-w", "/src", GO,
                    "go", "build", "-trimpath", "-ldflags=-s -w", "-o", "/out/zonesignal", "./cmd/zonesignal"], check=True)
    with (out/"samples.jsonl").open("rb") as source, (out/"results.jsonl").open("wb") as target:
        subprocess.run([*base, "--user", "65532:65532", "-i", "-v", str(out)+":/out:ro", GO, "/out/zonesignal"], stdin=source, stdout=target, check=True)
    subprocess.run([*base, *mounts, PYTHON, "python", "-B", "/scripts/RunAa10ZoneGoSignalProof.py", "verify"], check=True)
    require(hashes == {str(p.relative_to(repo)): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}, "Signal tooling/source changed during proof")
    result = json.loads(manifest.read_text())
    result.update({"passed": True, "source_hashes": hashes, "writer_source_hashes": writer_sources, "source_provenance_verified": True,
                   "docker_images": {"go": GO, "python": PYTHON, "sdk": SDK}, "binary_sha256": hashlib.sha256((out/"zonesignal").read_bytes()).hexdigest(),
                   "artifacts": {name: hashlib.sha256((out/name).read_bytes()).hexdigest() for name in ("samples.jsonl", "results.jsonl", "preparation.json")}})
    manifest.write_text(json.dumps(result, indent=2)+"\n")
    print(json.dumps({"signal_proof": "passed", "samples": result["samples"], "invalid_samples": result["invalid_samples"], "known_events": 9, "live_signal_execution_accepted": False}), flush=True)


if __name__ == "__main__":
    if len(sys.argv) == 2 and sys.argv[1] in ("prepare", "verify"):
        globals()[sys.argv[1]]()
    else:
        main()
