"""Replay accepted C#63 bytes against a current Go CLI; never execute C#/Game.

Host mode validates provenance and invokes the Linux-only stdlib TCP worker.
The worker compares every received byte and all recorded JSONL event values.
"""
from __future__ import annotations

import argparse
import collections
import datetime as dt
import hashlib
import json
from pathlib import Path
import socket
import struct
import subprocess
import sys
import time

sys.dont_write_bytecode = True
REPO = Path(__file__).resolve().parent.parent  # Also valid for worker mount /method.py.
ROOT = REPO.parent.parent
BASE = "bec4770ef9ff5953aad48b94fb6f8491d83ef267"
CHECKPOINT_SHA = "fa60de7d0453e2687f6a5478a78bf31c35755fa3ce01ce3cf95e8e5d72231235"
RECORDING = "actor-observation-frontend-lab/run-20261207T141333221322Z"
CATALOG_SHA = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485"
PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
RECORDED_FILES = ("transport-frames.json", "go-original.jsonl", "game-captures.json",
                  "original.json", "controlled.json", "actors-v4.json", "source-manifest.json",
                  "typed-observation-verification.json")


def sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def read(path):
    # Preserve JSON -0 even when the encoder spells a float32 zero without a dot.
    return json.loads(Path(path).read_text(encoding="utf-8-sig"),
                      parse_int=lambda value: -0.0 if value == "-0" else int(value), parse_constant=bad_constant)


def bad_constant(value):
    raise ValueError("nonfinite JSON token: " + value)


def require(condition, message):
    if not condition:
        raise ValueError(message)


def save(path, value):
    Path(path).write_text(json.dumps(value, indent=2, allow_nan=False) + "\n", encoding="utf-8")


def canonical(value):
    """Order-independent objects, exact integers, explicit binary64/sign-zero."""
    if isinstance(value, dict):
        return ("object", tuple((key, canonical(item)) for key, item in sorted(value.items())))
    if isinstance(value, list):
        return ("array", tuple(map(canonical, value)))
    if isinstance(value, bool):
        return ("bool", value)
    if isinstance(value, int):
        return ("int", value)
    if isinstance(value, float):
        return ("float", struct.pack(">d", value).hex())
    return (type(value).__name__, value)


def recorded(checkpoint_path, recording_dir, source_proof):
    require(sha(checkpoint_path) == CHECKPOINT_SHA, "accepted63 checkpoint SHA")
    checkpoint = read(checkpoint_path)
    require(checkpoint["increment"] == 63 and checkpoint["delivered_commit"] == BASE,
            "accepted63 delivered source")
    hashes = checkpoint["archive_sha256"]
    require(sum((recording_dir / name).stat().st_size for name in RECORDED_FILES) <= 2 * 1024 * 1024, "recorded input budget")
    for name in RECORDED_FILES:
        require(sha(recording_dir / name) == hashes[RECORDING + "/" + name], "accepted63 recording " + name)
    require(sha(source_proof) == hashes["actor-observation-frontend-lab/proof-latest.json"], "accepted63 source proof")
    proof = read(source_proof)
    require(proof["passed"] and proof["exit_code"] == 0 and proof["source_before_after_equal"], "original SDK proof passed")
    require(proof["Go_ELF_SHA256"] == checkpoint["Go_ELF_SHA256"], "original source proof/accepted ELF agreement")
    original, controlled = read(recording_dir / "original.json"), read(recording_dir / "controlled.json")
    require(original["passed"] and controlled["passed"] and original["checks"] == 24 and controlled["checks"] == 155, "original63 scopes")
    typed = read(recording_dir / "typed-observation-verification.json")
    require(typed["succeeded"] and (typed["original_Game_samples"], typed["Go_observation_events"],
            typed["exact_replays"], typed["Go_events"]) == (8, 9, 1, 19), "accepted63 typed audit")
    return checkpoint, proof


def frame_bytes(entry):
    body = bytes.fromhex(entry["hex"])
    require(4 <= len(body) <= 10002, "bounded recorded frame")
    size, opcode = struct.unpack_from("<HH", body)
    require(size + 2 == len(body) and opcode == entry["opcode"], "recorded framing/opcode")
    return body


def exact_read(connection, size):
    chunks = bytearray()
    while len(chunks) < size:
        value = connection.recv(size - len(chunks))
        require(value, "unexpected EOF before complete current CLI frame")
        chunks.extend(value)
    return bytes(chunks)


def receive_frame(connection):
    prefix = exact_read(connection, 2)
    size = struct.unpack("<H", prefix)[0]
    require(2 <= size <= 10000, "current CLI frame budget")
    return prefix + exact_read(connection, size)


def linux_worker():
    require(sys.platform == "linux", "TCP/Go worker runs only in Linux Docker")
    output = Path("/out")
    checkpoint, _ = recorded(Path("/checkpoint.json"), Path("/recording"), Path("/source-proof.json"))
    entries = read("/recording/transport-frames.json")
    require(len(entries) <= 128, "recorded transcript entry budget")
    config = read("/recording/actors-v4.json")
    require(config["profile"] == "go-private-world-state-lab-v4" and
            config["catalog"]["sha256"] == CATALOG_SHA and
            config["zones"][0]["zone_id"] == 129 and config["zones"][0]["instance_id"] == 7, "recorded config scope")
    config["world_endpoint"] = "127.0.0.1:38090"  # Transport address only; wire scope is unchanged.
    config["catalog"]["path"] = "/catalog.zgpack"
    config_path = output / "actors-replay.json"
    save(config_path, config)
    require(sha("/catalog.zgpack") == CATALOG_SHA, "current consumer catalog SHA")
    sent, received = [], []
    started = time.monotonic()
    process = None
    report = {"passed": False, "scope": "Recorded C#63 TCP replay against current Go, not a new Game/CSharp/SDK execution"}
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as listener, \
                (output / "go-replay.jsonl").open("wb") as stdout, \
                (output / "go-replay.stderr.log").open("wb") as stderr:
            listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            listener.bind(("127.0.0.1", 38090)); listener.listen(1); listener.settimeout(8)
            process = subprocess.Popen(["/zoneworker", "--lab-actor-config", str(config_path), "--run-seconds", "3"],
                                       stdout=stdout, stderr=stderr)
            connection, _ = listener.accept()
            with connection:
                connection.settimeout(10)
                for index, entry in enumerate(entries):
                    expected = frame_bytes(entry)
                    if entry["direction"] == "go_to_world":
                        actual = receive_frame(connection)
                        received.append({"recorded_index": index, "direction": "go_to_world",
                                         "opcode": struct.unpack_from("<H", actual, 2)[0], "hex": actual.hex()})
                        require(actual == expected, "current CLI byte mismatch at recorded index " + str(index))
                    else:
                        require(entry["direction"] == "world_to_go", "recorded direction")
                        for duplicate in range(1 + bool(entry["exact_replay_follows"])):
                            connection.sendall(expected[:1]); connection.sendall(expected[1:])
                            sent.append({"recorded_index": index, "direction": "world_to_go", "opcode": entry["opcode"],
                                         "hex": expected.hex(), "exact_replay_injection": duplicate == 1})
                # Do not close the World endpoint first. The CLI's own duration
                # must close its connection normally and return exit0.
                require(connection.recv(1) == b"", "unexpected extra current CLI wire byte")
            code = process.wait(timeout=5)
            require(code == 0, "current CLI own-duration exit " + str(code))
        original = [read_json_line(line) for line in Path("/recording/go-original.jsonl").read_text().splitlines() if line.strip()]
        current = [read_json_line(line) for line in (output / "go-replay.jsonl").read_text().splitlines() if line.strip()]
        require(len(original) == len(current) == 19, "recorded/current event count")
        for index, (expected, actual) in enumerate(zip(original, current)):
            require(canonical(expected) == canonical(actual), "current CLI semantic event mismatch at index " + str(index))
        kinds = dict(collections.Counter(value["event"]["Kind"] for value in current))
        require(kinds == {"ready": 1, "context": 5, "snapshot": 2, "actor_observation": 9, "world_threat_facts": 1, "closed": 1}, "current event kinds")
        require(sum(value["exact_replay_injection"] for value in sent) == 1, "one exact transport replay")
        report.update(passed=True, CLI_exit_code=code, CLI_closed_before_server=True, recorded_event_count=19,
                      current_event_count=19, event_kinds=kinds, observation_commits=8, observation_events=9,
                      transport_replays=1, terminal_facts_events=1, retired_lives=2,
                      all_current_wire_frames_byteexact=True, all_19_event_values_semantically_equal=True,
                      JSON_int64_and_signed_zero_preserved=True, Game_or_CSharp_executed=False, SDK_compiled=False,
                      checkpoint_SHA256=CHECKPOINT_SHA, delivered_source_commit=checkpoint["delivered_commit"])
    except Exception as error:
        report["error"] = type(error).__name__ + ": " + str(error)
        raise
    finally:
        if process is not None and process.poll() is None:
            process.kill(); process.wait(timeout=5)  # Failure cleanup only, never a passing early-close path.
        report["seconds"] = time.monotonic() - started
        save(output / "sent-world-frames.json", sent); save(output / "received-go-frames.json", received)
        save(output / "report.json", report)


def read_json_line(line):
    return json.loads(line, parse_int=lambda value: -0.0 if value == "-0" else int(value), parse_constant=bad_constant)


def main(go_proof):
    out = ROOT / "artifacts/zonego/actor-observation-replay-proof"
    accepted = ROOT / "artifacts/zonego/accepted-increment-63"
    archive = accepted / RECORDING
    checkpoint_path = accepted / "acceptance-checkpoint.json"
    original_proof = accepted / "actor-observation-frontend-lab/proof-latest.json"
    checkpoint, old = recorded(checkpoint_path, archive, original_proof)
    worker_path = Path(go_proof).resolve()
    require(worker_path.is_relative_to(ROOT / "artifacts/zonego"), "current Go proof within artifacts")
    worker = read(worker_path)
    require(worker.get("succeeded", worker.get("passed")) is True and worker.get("exit_code", 0) == 0 and
            worker.get("source_base_commit", worker.get("base")) == BASE, "current Go proof/base")
    if "source_before_after_equal" in worker:
        require(worker["source_before_after_equal"] is True, "current Go producer source freeze")
    worker_run = worker_path.parent / worker["run_relative"]
    binary = worker_run / "zoneworker"
    require(0 < binary.stat().st_size <= 64 * 1024 * 1024, "bounded static Go CLI")
    require(sha(binary) == worker["CLI_ELF_SHA256"], "current Go ELF pin")
    source_manifest = worker_run / "source-manifest.json"
    compiler = read(source_manifest)
    current_go = {name: digest for name, digest in compiler["source_sha256"].items() if name.startswith("AAEmu.ZoneGo/")}
    require(len(current_go) >= 100, "complete Go module compiler source map required")
    require(current_go == {name: digest for name, digest in worker["source_sha256"].items() if name.startswith("AAEmu.ZoneGo/")},
            "ELF compiler and module proof Go inputs differ")
    require(all(sha(REPO / name) == digest for name, digest in current_go.items()), "current Go compiler sources changed")
    csharp = {**old["source_hashes"], **old["dependency_hashes"]}
    fixture = "Tools/AA10GoWorldDirectMirrorProbe/OriginalGameFixtures.cs"
    csharp[fixture] = read(archive / "source-manifest.json")["fixture_link_source_sha256"]
    require(len(csharp) == 20 and all(sha(REPO / name) == digest for name, digest in csharp.items()), "accepted CSharp/Game/Tools sources changed; replay cannot inherit SDK proof")
    require(all(checkpoint["owned_source_sha256"][name] == digest for name, digest in csharp.items() if name != fixture), "source proof matches accepted source freeze")
    catalog = REPO / "AAEmu.ZoneGo/internal/entity/testdata/content.zgpack"
    require(sha(catalog) == CATALOG_SHA, "consumer catalog pin")
    method = Path(__file__).resolve()
    before = {str(path): sha(path) for path in [method, worker_path, source_manifest, binary, checkpoint_path, original_proof, catalog]}
    out.mkdir(exist_ok=True)
    run = out / dt.datetime.now(dt.timezone.utc).strftime("run-%Y%m%dT%H%M%S%fZ"); run.mkdir()
    (run / "method.py").write_bytes(method.read_bytes())
    manifest = dict(schema_version=1, source_base_commit=BASE, method_SHA256=sha(method), Go_ELF_SHA256=sha(binary),
                    Go_proof_SHA256=sha(worker_path), Go_compiler_manifest_SHA256=sha(source_manifest),
                    Go_source_sha256=current_go, inherited_CSharp_source_sha256=csharp, checkpoint_SHA256=CHECKPOINT_SHA,
                    recorded_file_sha256={name: sha(archive / name) for name in RECORDED_FILES}, Python_image=PYTHON,
                    no_source_copy_or_build=True)
    save(run / "source-manifest.json", manifest)
    command = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
               "--security-opt", "no-new-privileges", "--user", "65532:65532", "--cpus", "2", "--memory", "1g", "--pids-limit", "64",
               "--tmpfs", "/tmp:rw,exec,nosuid,size=32m,mode=1777", "-e", "PYTHONDONTWRITEBYTECODE=1"]
    for source, target, readonly in [(method, "/method.py", True), (archive, "/recording", True),
            (checkpoint_path, "/checkpoint.json", True), (original_proof, "/source-proof.json", True),
            (binary, "/zoneworker", True), (catalog, "/catalog.zgpack", True), (run, "/out", False)]:
        command += ["--mount", "type=bind,source=" + str(source) + ",target=" + target + (",readonly" if readonly else "")]
    command += [PYTHON, "python", "-B", "/method.py", "--inside"]
    started = time.monotonic()
    with (run / "run.log").open("wb") as log:
        result = subprocess.run(command, stdout=log, stderr=subprocess.STDOUT, timeout=45)
    stable = all(sha(Path(name)) == digest for name, digest in before.items()) and \
        all(sha(REPO / name) == digest for name, digest in {**current_go, **csharp}.items())
    recorded(checkpoint_path, archive, original_proof)
    report = read(run / "report.json") if (run / "report.json").exists() else {"passed": False}
    proof = dict(schema_version=1, succeeded=result.returncode == 0 and report["passed"] and stable,
                 exit_code=result.returncode, run_relative=run.name, source_base_commit=BASE,
                 source_hashes={method.relative_to(REPO).as_posix(): sha(method)}, Go_source_hashes=current_go,
                 inherited_CSharp_source_hashes=csharp, CLI_ELF_SHA256=sha(binary), source_before_after_equal=stable,
                 seconds=time.monotonic() - started, replay_report=report,
                 source_manifest_SHA256=sha(run / "source-manifest.json"), SDK_compiled=False, Game_CSharp_executed=False,
                 scope="Current Go over immutable accepted63 CSharp bytes; no new World/Game/frontend execution or repetition of 179 CSharp checks")
    save(run / "proof.json", proof)
    if proof["succeeded"]:
        save(out / "proof-latest.json", proof)
    print(json.dumps({"succeeded": proof["succeeded"], "run_relative": run.name, "CLI_exit_code": report.get("CLI_exit_code")}))
    require(proof["succeeded"], "replay failed; see " + str(run))
    return proof


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--go-proof")
    parser.add_argument("--inside", action="store_true", help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.inside:
        linux_worker()
    else:
        parser.error("--go-proof is required") if not args.go_proof else main(args.go_proof)
