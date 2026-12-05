"""Small, reproducible source inventory. This is not a C# semantic parser or native proof."""
from __future__ import annotations

import argparse
import hashlib
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
WORLD = Path("AAEmu.WorldServer/AAEmu.World/Core")
CONST = re.compile(r"public const ushort\s+(\w+)\s*=\s*(0x[0-9A-Fa-f]+|\d+)\s*;")


def audit(root: Path = ROOT) -> dict:
    paths = sorted((root / WORLD).rglob("*.cs"))
    paths += [root / "AAEmu.Commons/Network/PacketStream.cs",
              root / "AAEmu.Commons/Network/LengthPrefixedFrames.cs",
              root / "AAEmu.Game/WorldIntegration.cs",
              root / "AAEmu.Game/Core/Managers/World/ZoneCoordBoundary.cs"]
    sources = {p.relative_to(root).as_posix(): p.read_text(encoding="utf-8-sig") for p in paths}
    hashes = {p.relative_to(root).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
    entries = []
    known_zw = set()
    for direction, folder in [("WZ", "Wz"), ("ZW", "Zw")]:
        declaration = (WORLD / "Packets" / folder / f"{folder}Opcodes.cs").as_posix()
        for name, literal in CONST.findall(sources[declaration]):
            opcode = int(literal, 0)
            if direction == "ZW":
                known_zw.add(opcode)
            symbol = f"{folder}Opcodes.{name}"
            refs = []
            for path, source in sources.items():
                lines = [i for i, line in enumerate(source.splitlines(), 1)
                         if re.search(r"\b" + re.escape(symbol) + r"\b", line)]
                if lines:
                    refs.append({"path": path, "lines": lines})
            entries.append({"direction": direction, "name": name, "opcode": opcode,
                            "opcode_hex": f"0x{opcode:04X}", "declaration": declaration,
                            "source_references": refs,
                            "native_validation": "not_established_by_this_inventory",
                            "go_status": "not_assessed_by_source_inventory"})

    combat_path = (WORLD / "Relay/CombatRelay.cs").as_posix()
    combat = sources[combat_path]
    block = re.search(r"CombatOpcodes\s*=\s*\[(.*?)\];", combat, re.S)
    if not block:
        raise ValueError("CombatOpcodes shape changed; review inventory scanner")
    for literal, label in re.findall(r"(0x[0-9A-Fa-f]+),\s*//\s*(\w+)", block[1]):
        opcode = int(literal, 0)
        if opcode not in known_zw:
            entries.append({"direction": "ZW", "name": label, "opcode": opcode,
                            "opcode_hex": f"0x{opcode:04X}", "declaration": None,
                            "source_references": [{"path": combat_path,
                                "lines": [i for i, line in enumerate(combat.splitlines(), 1)
                                          if literal in line]}],
                            "discovery": "literal in CombatOpcodes; label from source comment",
                            "native_validation": "not_established_by_this_inventory",
                            "go_status": "not_assessed_by_source_inventory"})
            known_zw.add(opcode)

    entries.sort(key=lambda e: (e["direction"], e["opcode"]))
    if len({(e['direction'], e['opcode']) for e in entries}) != len(entries):
        raise ValueError("Duplicate opcode within a direction; inspect aliases explicitly")
    return {"schema_version": 1, "scope": "AA10 C# source inventory, not proof of wire parity",
            "limitations": ["Text scanner, not a semantic C# parser",
                            "A source reference does not imply an active publisher or complete handler",
                            "Native evidence, field layouts and behavior require separate closure"],
            "counts": {d: sum(e["direction"] == d for e in entries) for d in ("WZ", "ZW")},
            "source_sha256": dict(sorted(hashes.items())), "opcodes": entries}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path,
                        default=ROOT / "Docs/ZoneGo/protocol-inventory.v1.json")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    result = audit()
    encoded = json.dumps(result, ensure_ascii=False, indent=2) + "\n"
    if args.check:
        if json.loads(args.output.read_text(encoding="utf-8")) != result:
            raise SystemExit("Inventory differs; inspect sources and regenerate explicitly")
    else:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(encoded, encoding="utf-8", newline="\n")
    print(json.dumps({"counts": result["counts"], "source_files": len(result["source_sha256"]),
                      "check": args.check, "bytes": len(encoded.encode())}))


if __name__ == "__main__":
    main()
