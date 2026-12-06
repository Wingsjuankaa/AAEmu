"""Anchor exported Ghidra instructions to the exact on-disk AA10 PE bytes.

The project metadata hash alone does not prove that its analyzed memory has not
been patched. This verifier checks each instruction without executing the DLL.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import struct

ROOT = Path(__file__).resolve().parents[1].parent.parent
BINARY = ROOT / "zones/retail-zone-server-r575/Bin64/x2game-dev_dedicate.dll"
EXPECTED_SHA = "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a"


def verify_rows(raw: bytes, data: dict, expected_sha: str) -> dict:
    def require(value, message):
        if not value:
            raise ValueError(message)

    require(hashlib.sha256(raw).hexdigest() == expected_sha == data["binary_sha256"], "PE identity differs")
    require(raw[:2] == b"MZ" and len(raw) >= 64, "Not a PE image")
    pe = struct.unpack_from("<I", raw, 60)[0]
    require(pe + 24 <= len(raw) and raw[pe:pe+4] == b"PE\0\0", "Missing PE header")
    machine, count = struct.unpack_from("<HH", raw, pe + 4)
    optional_size = struct.unpack_from("<H", raw, pe + 20)[0]
    optional = pe + 24
    require(machine == 0x8664 and count > 0 and optional_size >= 32 and optional + optional_size + count * 40 <= len(raw), "Invalid x64 PE layout")
    require(struct.unpack_from("<H", raw, optional)[0] == 0x20b, "Not PE32+")
    image_base = struct.unpack_from("<Q", raw, optional + 24)[0]
    require(image_base == int(data["base"], 16), "Rebased analysis requires explicit relocation verification")
    sections = []
    for i in range(count):
        offset = optional + optional_size + i * 40
        _, rva, size, physical = struct.unpack_from("<IIII", raw, offset + 8)
        require(physical + size <= len(raw), "Truncated section")
        sections.append((rva, size, physical))
    instructions = compared = 0
    functions = data["functions"]
    require(functions, "No exported functions")
    for function in functions:
        require(int(function["entry"],16) - image_base == int(function["rva"],16), "Function RVA differs")
        require(function["instructions"], "Function has no instructions")
        seen = set()
        for instruction in function["instructions"]:
            address = int(instruction["address"],16)
            value = bytes.fromhex(instruction["bytes"])
            require(0 < len(value) <= 15 and address not in seen, "Invalid/duplicate instruction extent")
            seen.add(address)
            relative = address - image_base
            candidates = [(physical + relative - rva) for rva, size, physical in sections
                          if relative >= rva and relative + len(value) <= rva + size]
            require(len(candidates) == 1, "Instruction is not uniquely backed by PE bytes")
            offset = candidates[0]
            require(raw[offset:offset+len(value)] == value, "Analyzed instruction bytes differ at " + instruction["address"])
            instructions += 1
            compared += len(value)
    return {"functions": len(functions), "instructions": instructions, "instruction_bytes": compared,
            "binary_sha256": expected_sha, "every_exported_instruction_matches_pe": True}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--export", type=Path, required=True)
    args = parser.parse_args()
    result = verify_rows(BINARY.read_bytes(), json.loads(args.export.read_text(encoding="utf-8")), EXPECTED_SHA)
    result["export_sha256"] = hashlib.sha256(args.export.read_bytes()).hexdigest()
    output = args.export.with_name(args.export.stem + "-pe-verification.json")
    output.write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(result))


if __name__ == "__main__":
    main()
