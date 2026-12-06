"""Prepare a private container-only World/DB profile without copying client data.

Never starts/stops an existing service, copies a database, or prints credentials.
Only the task-owned runtime/zonego-aa10 profile is written. Start its explicit
Compose project after reviewing the generated summary.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import secrets
import ipaddress
import subprocess

from aa10_sandbox import read_jsonc

REPO = Path(__file__).resolve().parents[1]
AA10 = REPO.parents[1]
PROFILE_ID = "aaemu10-zonego-lab-v1"
LAB_SUBNET = "10.217.179.0/24"


def write_json(path: Path, value) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")


def read_json(path: Path):
    return read_jsonc(path)


def prepare() -> dict:
    root = AA10 / "runtime/zonego-aa10"
    marker = root / "profile.json"
    if root.exists() and not marker.exists() and any(root.iterdir()):
        raise ValueError("Refusing a nonempty unowned profile directory")
    if marker.exists() and read_json(marker).get("profile_id") != PROFILE_ID:
        raise ValueError("Profile ownership mismatch")
    # Default Docker pools are exhausted on this development host. Reserve only
    # this lab's verified non-overlapping subnet; never prune networks or alter
    # the engine's global pools/restart other projects.
    ids = subprocess.check_output(["docker", "network", "ls", "--quiet"], text=True).split()
    networks = json.loads(subprocess.check_output(["docker", "network", "inspect", *ids], text=True)) if ids else []
    candidate = ipaddress.ip_network(LAB_SUBNET)
    for network in networks:
        if network.get("Name") == "aaemu10-zonego-lab_default":
            continue
        for settings in network.get("IPAM", {}).get("Config") or []:
            if settings.get("Subnet") and candidate.overlaps(ipaddress.ip_network(settings["Subnet"])):
                raise ValueError("Lab subnet overlaps an existing network; leave all networks untouched")
    original = AA10 / "client/ArcheAge-Returns-10.0.2.13-r575"
    native_game = AA10 / "zones/retail-zone-server-r575/game"
    retail_db = AA10 / "data/sqlite/authoritative/game_decrypted.sqlite3"
    data = REPO / ".server_files/AAEmu.Game/Data"
    configurations = REPO / ".server_files/AAEmu.Game/Configurations"
    for path in (original / "game_pak", retail_db, data, configurations, native_game):
        if not path.exists():
            raise FileNotFoundError(path)
    root.mkdir(parents=True, exist_ok=True)
    # Reuse only this lab's secrets across regenerations; never clone production credentials.
    credentials = root / "credentials.local.json"
    private = read_json(credentials) if credentials.exists() else {
        "profile_id": PROFILE_ID, "db_password": secrets.token_hex(24), "game_secret": secrets.token_hex(32)}
    if private.get("profile_id") != PROFILE_ID:
        raise ValueError("Credential ownership mismatch")
    write_json(credentials, private)
    # Mark ownership before any subsequent run can reuse the directory.
    write_json(marker, {"schema_version": 1, "profile_id": PROFILE_ID,
                        "compose_project": "aaemu10-zonego-lab", "players_allowed": False,
                        "purpose": "World/ZoneGo integration; no production replacement",
                        "full_client_or_database_copies": 0})
    game_config = read_json(REPO / ".server_files/AAEmu.Game/Config.json")
    game_config["Id"] = 101
    game_config["SecretKey"] = private["game_secret"]
    game_config["Connections"] = {"AutoApplyUpdates": True, "MySQLProvider": {
        "Host": "db", "Port": 3306, "User": "root", "Password": private["db_password"], "Database": "aaemu_game"}}
    for network, port in (("Network", 1239), ("StreamNetwork", 1250), ("WebApiNetwork", 1280)):
        game_config.setdefault(network, {}).update(Host="0.0.0.0", Port=port)
    # Existing Game starts mechanics independently. Its optional reconnect loop
    # is confined to its own loopback; it can never reach the production Login.
    game_config["LoginNetwork"] = {"Host": "127.0.0.1", "Port": 1234, "NumConnections": 1}
    write_json(root / "game/Config.json", game_config)
    for path in configurations.glob("*.json"):
        value = read_json(path)
        if path.name == "ClientData.json":
            value = {"ClientData": {"Sources": ["ClientData", "ClientData/game_pak"]}}
        write_json(root / "game/Configurations" / path.name, value)
    write_json(root / "world/Config.json", {
        "ZoneNetwork": {"Host": "*", "Port": 1240}, "GameContentRoot": "/app/game",
        "ZoneGameDataRoot": "/native-game", "GameBridge": {"Enabled": False},
        "ZoneHost": {"Enabled": False}, "NpcSpawnerActivate": {"Enabled": True, "PrewarmOnZoneLoaded": False}})
    write_json(root / "go-bootstrap.json", {
        "profile": "world-bootstrap-lab-v1", "world_endpoint": "world:1240",
        "zones": [{"zone_id": 179, "instance_id": 0}, {"zone_id": 178, "instance_id": 0}]})
    nlog = """<?xml version="1.0" encoding="utf-8"?>
<nlog xmlns="http://www.nlog-project.org/schemas/NLog.xsd" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <targets><target name="console" xsi:type="Console" layout="${longdate}|${level}|${logger}|${message} ${exception:format=message}" /></targets>
  <rules><logger name="*" minlevel="Info" writeTo="console" /></rules>
</nlog>
"""
    (root / "NLog.config").write_text(nlog, encoding="utf-8", newline="\n")

    def bind(source, target, read_only=True):
        return {"type": "bind", "source": str(source), "target": target, "read_only": read_only}

    logging = {"driver": "json-file", "options": {"max-size": "10m", "max-file": "2"}}
    labels = {"aaemu.task": "zonego", "aaemu.profile": PROFILE_ID}
    world_image = "aaemu-world:10.0.2.13-r575-local"
    image_manifest = AA10 / "artifacts/zonego/world-build/image-manifest.json"
    if image_manifest.exists():
        built = read_json(image_manifest)
        if built.get("image") != "aaemu10-zonego:world-lab" or not built.get("package_set_matches_base"):
            raise ValueError("Unrecognized private World build manifest")
        inspected = json.loads(subprocess.check_output(["docker", "image", "inspect", built["image"]], text=True))[0]
        if inspected["Id"] != built["image_id"] or inspected["Config"]["Labels"].get("aaemu.profile") != PROFILE_ID:
            raise ValueError("Private World image identity mismatch")
        world_image = built["image"]
    services = {
        "db": {"image": "mysql:8.0.36", "labels": labels, "restart": "no", "mem_limit": "1g", "cpus": 2,
               "environment": {"MYSQL_ROOT_PASSWORD": private["db_password"]},
               "volumes": [bind(root / "mysql", "/var/lib/mysql", False),
                           bind(REPO / "SQL/aaemu_game.sql", "/docker-entrypoint-initdb.d/aaemu_game.sql")],
               "healthcheck": {"test": ["CMD-SHELL", "MYSQL_PWD=$$MYSQL_ROOT_PASSWORD mysqladmin ping -h 127.0.0.1 -u root --silent"],
                               "interval": "5s", "timeout": "3s", "retries": 30, "start_period": "30s"}, "logging": logging},
        "world": {"image": world_image, "pull_policy": "never", "labels": labels,
                  "restart": "no", "mem_limit": "6g", "cpus": 4,
                  "depends_on": {"db": {"condition": "service_healthy"}},
                  "environment": {"GameContentRoot": "/app/game", "ZoneGameDataRoot": "/native-game",
                                  "AAEMU_ZONEGO_LAB_INSTANCES": "1",
                                  "DOTNET_SYSTEM_GLOBALIZATION_INVARIANT": "1", "DOTNET_CLI_TELEMETRY_OPTOUT": "1"},
                  "volumes": [bind(root / "world/Config.json", "/app/Config.json"),
                              bind(root / "game/Config.json", "/app/game/Config.json"),
                              bind(root / "game/Configurations", "/app/game/Configurations"),
                              bind(original, "/app/game/ClientData"), bind(data, "/app/game/Data"),
                              bind(retail_db, "/app/game/Data/compact.sqlite3"), bind(native_game, "/native-game"),
                              bind(root / "NLog.config", "/app/NLog.config"), bind(root / "NLog.config", "/app/game/NLog.config")],
                  "logging": logging}}
    # Isolated network and no published ports: prototypes cannot admit retail players.
    compose = {"name": "aaemu10-zonego-lab", "services": services,
               "networks": {"default": {"internal": True, "ipam": {"config": [{"subnet": LAB_SUBNET}]}}}}
    write_json(root / "compose.json", compose)
    summary = {"profile_id": PROFILE_ID, "compose_file": str(root / "compose.json"),
               "compose_project": "aaemu10-zonego-lab", "services": list(services), "published_ports": [],
               "login_service": False, "immutable_input_mounts": True, "full_copies": 0,
               "private_subnet": LAB_SUBNET,
               "compose_sha256": hashlib.sha256((root / "compose.json").read_bytes()).hexdigest()}
    write_json(root / "preparation-summary.json", summary)
    return summary


if __name__ == "__main__":
    argparse.ArgumentParser(description=__doc__).parse_args()
    print(json.dumps(prepare(), ensure_ascii=False))
