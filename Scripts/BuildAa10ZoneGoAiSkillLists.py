"""Compile qualified AI27/param1087 definitions or original3497 empty idle source.

This is a complete, bounded literal parser, not Lua execution or a general AI
loader. Only the authoritative full r575 SQLite is admitted. Missing optional
fields retain their source presence separately from confirmed effective defaults;
explicit nil, target/timeRange, inline skills and other scripts are unsupported.
The output contains one parameter definition, never a copy per spawned actor.
"""
from __future__ import annotations

import argparse
from contextlib import closing
import hashlib
import json
import math
import os
import sqlite3
import struct
import sys
import tempfile
from pathlib import Path

SOURCE_SHA256 = "87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f"
SOURCE_BYTES = 552178688
RAW_SHA256 = "d6234cc89b83bab7388b0afd95dad7e43f18f4cd2db63c479fa249ac884d0fbc"
DEFAULT_LUA_SHA256 = "0112202ae5b27b50b96382eadc057d830973a16738b62df8f83bd2dccf3105ab"
CONSTANTS_MODULE_SHA256 = "a676fb8c6355f8225cde0590501ad169fc275c62170b15e29b0dffce2b27c05b"
USE_CONSTANTS = {"USE_RANDOM": 0, "USE_SEQUENCE": 1, "USE_DRAGON_APPROACH1": 2,
                 "USE_DRAGON_APPROACH2": 3, "USE_DRAGON_APPROACH3": 4}
MAX_RAW_BYTES = 16 * 1024
MAX_TOKENS = 8192
MAX_DEPTH = 8
MAX_LISTS = 16
MAX_SKILLS = 64
MAX_OUTPUT_BYTES = 256 * 1024
# Original phase_base useskill argument3, through verified PushGoal/GoalParams
# and COPUseSkill constructor. This identifies a pipe profile, not its live
# activation, phase predicate, target attention or Skill.Use permission.
GOAL_PIPE_LUA_SHA256 = "b589c94281edcdce77dbd6057f7d5f7d019878ed40e50c79c9cdcd65b6be908f"
NPC_QUERY = ("SELECT n.id,n.ai_file_id,n.npc_ai_param_id,a.name AS ai_file_name "
             "FROM npcs n LEFT JOIN ai_files a ON a.id=n.ai_file_id WHERE n.id=?")
PARAM_QUERY = "SELECT id,ai_param FROM npc_ai_params WHERE id=?"
SKILL_GEOMETRY_COLUMNS = ("id", "min_range", "max_range", "target_angle",
    "weapon_slot_for_angle_id", "weapon_slot_for_range_id", "valid_height",
    "valid_height_edge_to_edge", "check_obstacle", "check_terrain", "front_angle")
SKILL_GEOMETRY_QUERY = "SELECT " + ",".join(SKILL_GEOMETRY_COLUMNS) + " FROM skills WHERE id=?"



class LiteralError(ValueError):
    """Input is outside the confirmed literal cohort; never partially compile it."""


def _ascii_letter(char: str) -> bool:
    return "a" <= char <= "z" or "A" <= char <= "Z" or char == "_"


def _tokens(raw: str) -> list[tuple[str, object, int]]:
    if not isinstance(raw, str) or len(raw.encode("utf-8")) > MAX_RAW_BYTES:
        raise LiteralError("AI source exceeds the bounded UTF-8 input size")
    result = []
    i = 0
    while i < len(raw):
        char = raw[i]
        if char in " \t\r\n":
            i += 1
            continue
        if raw.startswith("--", i):
            if raw.startswith("--[", i):
                raise LiteralError(f"Long/bracket comments are unsupported at {i}")
            end = raw.find("\n", i + 2)
            i = len(raw) if end < 0 else end + 1
            continue
        start = i
        if char in "{}=,;":
            kind, value = char, char
            i += 1
        elif _ascii_letter(char):
            i += 1
            while i < len(raw) and (_ascii_letter(raw[i]) or "0" <= raw[i] <= "9"):
                i += 1
            kind, value = "name", raw[start:i]
        elif "0" <= char <= "9" or char == "-":
            if char == "-":
                i += 1
            digits = i
            while i < len(raw) and "0" <= raw[i] <= "9":
                i += 1
            if i == digits:
                raise LiteralError(f"Expected decimal number at {start}")
            if i < len(raw) and raw[i] == ".":
                i += 1
                digits = i
                while i < len(raw) and "0" <= raw[i] <= "9":
                    i += 1
                if i == digits:
                    raise LiteralError(f"Expected fractional digits at {start}")
            if i < len(raw) and raw[i] in "eE":
                i += 1
                if i < len(raw) and raw[i] in "+-":
                    i += 1
                digits = i
                while i < len(raw) and "0" <= raw[i] <= "9":
                    i += 1
                if i == digits:
                    raise LiteralError(f"Expected exponent digits at {start}")
            number = raw[start:i]
            if len(number) > 64:
                raise LiteralError(f"Numeric literal budget exceeded at {start}")
            value = float(number) if any(c in number for c in ".eE") else int(number)
            if not math.isfinite(value):
                raise LiteralError(f"Non-finite number at {start}")
            kind = "number"
        else:
            raise LiteralError(f"Unsupported character at {i}: {char!r}")
        result.append((kind, value, start))
        if len(result) > MAX_TOKENS:
            raise LiteralError("AI token budget exceeded")
    result.append(("eof", None, len(raw)))
    return result


class _Parser:
    def __init__(self, raw: str):
        self.tokens = _tokens(raw)
        self.at = 0

    def take(self, kind: str) -> object:
        token, value, position = self.tokens[self.at]
        if token != kind:
            raise LiteralError(f"Expected {kind}, found {token} at {position}")
        self.at += 1
        return value

    def value(self, depth: int = 0) -> object:
        if depth > MAX_DEPTH:
            raise LiteralError("AI table nesting budget exceeded")
        kind, value, position = self.tokens[self.at]
        if kind == "{":
            self.take("{")
            named: dict[str, object] = {}
            indexed: list[object] = []
            mode = None
            while self.tokens[self.at][0] != "}":
                field = kind = None
                if self.tokens[self.at][0] == "name" and self.tokens[self.at + 1][0] == "=":
                    field = str(self.take("name"))
                    self.take("=")
                    if field in named:
                        raise LiteralError(f"Duplicate field: {field}")
                    kind = "named"
                else:
                    kind = "indexed"
                if mode is not None and mode != kind:
                    raise LiteralError("Mixed keyed/indexed Lua tables are unsupported")
                mode = kind
                item = self.value(depth + 1)
                if kind == "named":
                    named[field] = item
                else:
                    indexed.append(item)
                if self.tokens[self.at][0] in (",", ";"):
                    self.at += 1
                elif self.tokens[self.at][0] != "}":
                    raise LiteralError(f"Expected table separator at {self.tokens[self.at][2]}")
            self.take("}")
            return named if mode == "named" else indexed
        if kind == "number":
            return self.take("number")
        if kind == "name":
            self.take("name")
            if value == "true":
                return True
            if value == "false":
                return False
            if value == "nil":
                raise LiteralError("Explicit nil is not an absent/default field in this subset")
            if value in USE_CONSTANTS:
                return USE_CONSTANTS[str(value)]
        raise LiteralError(f"Unsupported literal/symbol {value!r} at {position}")

    def parse(self) -> object:
        if self.take("name") != "aiSkillLists":
            raise LiteralError("Only the aiSkillLists assignment is supported")
        self.take("=")
        result = self.value()
        if self.tokens[self.at][0] == ";":
            self.take(";")
        self.take("eof")
        return result


def _fields(value: object, allowed: set[str], required: set[str], where: str) -> dict:
    if not isinstance(value, dict) or set(value) - allowed or required - set(value):
        raise LiteralError(f"Unsupported/missing {where} fields")
    return value


def _integer(value: object, low: int, high: int, where: str) -> int:
    if type(value) not in (int, float) or not low <= value <= high or int(value) != value:
        raise LiteralError(f"{where} must be an integer in [{low},{high}]")
    result = int(value)
    if struct.unpack("<f", struct.pack("<f", result))[0] != result:
        raise LiteralError(f"{where} is not exactly representable by native ScriptAny f32")
    return result


def _health(value: object) -> list[float]:
    if not isinstance(value, list) or len(value) != 2:
        raise LiteralError("healthRange requires two literal endpoints")
    result = []
    for number in value:
        if type(number) not in (int, float) or not 0 <= number <= 100:
            raise LiteralError("healthRange endpoint outside this cohort's [0,100] domain")
        result.append(struct.unpack("<f", struct.pack("<f", number))[0])
    if result[0] > result[1]:
        raise LiteralError("healthRange endpoints are reversed")
    return result


def parse_ai_param(raw: str) -> list[dict]:
    """Decode only the qualified literal grammar; do not select or execute lists."""
    lists = _Parser(raw).parse()
    if not isinstance(lists, list) or not 1 <= len(lists) <= MAX_LISTS:
        raise LiteralError("aiSkillLists requires a bounded non-empty array")
    decoded = []
    for entry in lists:
        entry = _fields(entry, {"useType", "dice", "healthRange", "skills"}, {"useType", "skills"}, "list")
        skills = entry["skills"]
        if not isinstance(skills, list) or not 1 <= len(skills) <= MAX_SKILLS:
            raise LiteralError("skills requires a bounded non-empty array")
        typed = []
        for skill in skills:
            skill = _fields(skill, {"skillType", "delay", "strafe"}, {"skillType"}, "skill")
            strafe = skill.get("strafe", True)
            if type(strafe) is not bool:
                raise LiteralError("strafe must be a boolean literal")
            typed.append({"skill_type": _integer(skill["skillType"], 1, 0xffffff, "skillType"),
                          "delay": _integer(skill.get("delay", 0), -(1 << 31), (1 << 31) - 1, "delay"),
                          "strafe": strafe, "present_fields": list(skill)})
        decoded.append({"use_type": _integer(entry["useType"], 0, 4, "useType"),
                        "dice": _integer(entry.get("dice", 100), 0, 100, "dice"),
                        "health_range": _health(entry.get("healthRange", [0, 100])),
                        "skills": typed, "present_fields": list(entry)})
    return decoded


def _json(value: object) -> bytes:
    return (json.dumps(value, ensure_ascii=False, sort_keys=True, indent=2, allow_nan=False) + "\n").encode("utf-8")


def _row_sha(row: dict) -> str:
    return hashlib.sha256(json.dumps(row, ensure_ascii=False, sort_keys=True,
                                     separators=(",", ":"), allow_nan=False).encode("utf-8")).hexdigest()


def _geometry_rows(rows: list[dict], expected: set[int]) -> list[dict]:
    # Native39ae6d50/39ac4c70 directly bind these SELECT columns to SkillDesc.
    # Raw template values are NOT effective modifiers, current geometry or Use.
    if not isinstance(rows, list) or len(rows) != len(expected) or not 1 <= len(rows) <= MAX_LISTS * MAX_SKILLS:
        raise ValueError("Expected one shared geometry row per referenced skill")
    result = []
    seen = set()
    for row in rows:
        if not isinstance(row, dict) or set(row) != set(SKILL_GEOMETRY_COLUMNS):
            raise ValueError("Incomplete or unknown skill geometry source fields")
        def integer(name):
            value = row[name]
            if type(value) is not int or not -(1 << 31) <= value < (1 << 31):
                raise ValueError("Skill geometry integer outside native int32: " + name)
            return value
        def boolean(name):
            # This pinned full-source profile has explicit t/f. Do not silently
            # manufacture false for absent/null or a different source format.
            if row[name] not in ("t", "f"):
                raise ValueError("Unknown skill geometry boolean: " + name)
            return row[name] == "t"
        identity = integer("id")
        if identity not in expected or identity in seen:
            raise ValueError("Unexpected or duplicate shared skill geometry row")
        seen.add(identity)
        height = row["valid_height"]
        if type(height) not in (int, float) or not math.isfinite(height):
            raise ValueError("Invalid skill geometry height")
        try:
            height_word = struct.unpack("<I", struct.pack("<f", height))[0]
        except (OverflowError, struct.error) as error:
            raise ValueError("Skill geometry height outside f32") from error
        if not math.isfinite(struct.unpack("<f", struct.pack("<I", height_word))[0]):
            raise ValueError("Skill geometry height outside finite f32")
        result.append({"skill_type": identity, "minimum_range": integer("min_range"),
            "maximum_range": integer("max_range"), "target_angle": integer("target_angle"),
            "weapon_range_slot": integer("weapon_slot_for_range_id"),
            "weapon_angle_slot": integer("weapon_slot_for_angle_id"),
            "front_angle": integer("front_angle"), "valid_height_word": height_word,
            "height_edge_to_edge": boolean("valid_height_edge_to_edge"),
            "check_obstacle": boolean("check_obstacle"), "check_terrain": boolean("check_terrain"),
            "source_row_sha256": _row_sha(row)})
    return sorted(result, key=lambda row: row["skill_type"])


def _document(npcs: list[dict], parameters: list[dict], skills: list[dict]) -> dict:
    # This qualification is deliberately narrower than the literal parser.
    if len(npcs) != 1 or npcs[0] != {"id": 8172, "ai_file_id": 27, "npc_ai_param_id": 1087, "ai_file_name": "almighty_npc"}:
        raise ValueError("Only the source-confirmed NPC8172 -> almighty_npc27/param1087 mapping is admitted")
    if len(parameters) != 1 or parameters[0].get("id") != 1087 or set(parameters[0]) != {"id", "ai_param"}:
        raise ValueError("Expected exactly one shared original parameter1087 row")
    raw = parameters[0]["ai_param"]
    raw_sha = hashlib.sha256(raw.encode("utf-8")).hexdigest() if isinstance(raw, str) else None
    if raw_sha != RAW_SHA256:
        raise ValueError("Parameter1087 differs from the source-confirmed raw Lua definition")
    lists = parse_ai_param(raw)
    geometry = _geometry_rows(skills, {s["skill_type"] for entry in lists for s in entry["skills"]})
    return {"schema_version": 3, "skill_geometry": geometry, "scope": "qualified almighty_npc27/param1087 literal definitions, shared SkillDesc geometry and phase_base caller; no AI execution",
            "caller_profile": {"pipe": "phase_base", "operation": "useskill", "blocking": True,
                               "flags": 7, "lua_sha256": GOAL_PIPE_LUA_SHA256,
                               "action_module_sha256": CONSTANTS_MODULE_SHA256,
                               "ai_module_sha256": "a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921"},
            "provenance": {"source_role": "authoritative_full_r575", "source_sqlite_sha256": SOURCE_SHA256,
                           "source_sqlite_bytes": SOURCE_BYTES, "decoder_sha256": _decoder_sha(),
                           "decoder_source_normalization": "utf8-lf",
                           "npc_query": NPC_QUERY, "npc_query_parameters": [8172],
                           "parameter_query": PARAM_QUERY, "parameter_query_parameters": [1087],
                           "lua_default_path": "game/scripts/ai/characters/x2/almighty_npc.lua",
                           "lua_default_sha256": DEFAULT_LUA_SHA256,
                           "constants_module_sha256": CONSTANTS_MODULE_SHA256,
                           "native_architecture": "x86-64",
                           "native_geometry_module_sha256": "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a",
                           "native_skill_loader_rva": "0xae6d50", "native_skill_copy_rva": "0xac4c70",
                           "skill_geometry_query": SKILL_GEOMETRY_QUERY,

                           "native_list_parser_module_sha256": "a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921",
                           "native_list_parser_image_base": "0x31000000",
                           "native_list_parser_rva": "0x1643a4",
                           "native_list_parser": "cryaisystem_dedicate!0x311643a4",
                           "native_constants_image_base": "0x30500000",
                           "native_constants_registration_rva": "0x4cb09..0x4cbc0",
                           "native_constants_registration": "cryaction_dedicate!0x3054cb09..0x3054cbc0"},
            "templates": [{"template_id": 8172, "ai_file_id": 27, "ai_param_id": 1087,
                           "source_row_sha256": _row_sha(npcs[0])}],
            "parameters": [{"id": 1087, "raw_sha256": raw_sha, "source_row_sha256": _row_sha(parameters[0]),
                            "phase_change_type": 0, "phase_origin": "original ai_file27 Lua default PHASE_TYPE_NONE",
                            "lists": lists}]}


def _decoder_sha() -> str:
    # Git stores text as LF; Windows checkouts may be CRLF. Hash the same
    # Python source semantics so the catalog is reproducible on both hosts.
    return hashlib.sha256(Path(__file__).read_bytes().replace(b"\r\n", b"\n")).hexdigest()


def _sha(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as source:
        for block in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def _write_atomic(output: Path, document: dict) -> None:
    defined_fist = document.get("scope") == "aa10-shared-hold-position-defined-fist3-v1"
    payload = (json.dumps(document,ensure_ascii=False,sort_keys=True,separators=(",",":"),allow_nan=False)+"\n").encode("utf-8") if defined_fist else _json(document)
    limit = 512 * 1024 if defined_fist else MAX_OUTPUT_BYTES
    if len(payload) > limit:
        raise ValueError("Typed AI output exceeds the bounded artifact size")
    output.parent.mkdir(parents=True, exist_ok=True)
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(dir=output.parent, prefix=output.name + ".", suffix=".tmp", delete=False) as stream:
            temporary = Path(stream.name)
            stream.write(payload)
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, output)
    finally:
        if temporary is not None:
            temporary.unlink(missing_ok=True)


def compile_ai_skill_lists(source: Path, output: Path, npc_id: int = 8172) -> dict:
    source = source.resolve(strict=True)
    output = output.resolve()
    if source == output or npc_id != 8172:
        raise ValueError("Output must differ from input; only NPC8172 is qualified")
    before = source.stat()
    if before.st_size != SOURCE_BYTES or _sha(source) != SOURCE_SHA256:
        raise ValueError("Input is not the pinned authoritative full r575 SQLite")
    with closing(sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True)) as connection:
        connection.execute("PRAGMA query_only=ON")
        connection.row_factory = sqlite3.Row
        npcs = [dict(row) for row in connection.execute(NPC_QUERY, (npc_id,))]
        parameters = [dict(row) for row in connection.execute(PARAM_QUERY, (1087,))]
        if len(parameters) != 1:
            raise ValueError("Missing original parameter1087")
        ids = sorted({s["skill_type"] for entry in parse_ai_param(parameters[0]["ai_param"]) for s in entry["skills"]})
        skills = [dict(row) for identity in ids for row in connection.execute(SKILL_GEOMETRY_QUERY, (identity,))]
    document = _document(npcs, parameters, skills)
    after = source.stat()
    if (after.st_size, after.st_mtime_ns) != (before.st_size, before.st_mtime_ns):
        raise ValueError("Input changed while compiling the read-only definition")
    _write_atomic(output, document)
    return document



ROAMING_CHARACTER_SHA256 = "f4ebd6f15ee1c1004dc489b051a1ff3ea14e4e1e0440ccfd4d77e685bea049e9"
ROAMING_BEHAVIOR_SHA256 = "99c9f290036d0456278c35d6811996949ad850921b03030bb2a2a066dae89fa6"
ROAMING_NPC_QUERY = ("SELECT n.id,n.model_id,n.ai_file_id,n.npc_ai_param_id,n.aggression,"
                    "n.base_skill_id,a.name AS ai_file_name FROM npcs n "
                    "LEFT JOIN ai_files a ON a.id=n.ai_file_id WHERE n.id=?")
ROAMING_SKILLS_QUERY = "SELECT * FROM np_skills WHERE owner_id=? ORDER BY id"


def _roaming_idle_document(npcs: list[dict], parameters: list[dict], skills: list[dict]) -> dict:
    expected = {"id": 3497, "model_id": 10, "ai_file_id": 13, "npc_ai_param_id": 0,
                "aggression": "f", "base_skill_id": 2, "ai_file_name": "roaming"}
    if npcs != [expected] or parameters or skills:
        raise ValueError("Require original nonaggressive roaming3497/AI13/param0 with no parameter or NpSkill rows")
    # Native39265e50 explicitly creates the idle table; only condition1 appends
    # to it. Base skill2 goes into combat, not idle. This is not a missing-list
    # fallback and never generalizes another NPC or a nonempty/changed source.
    return {"schema_version": 1, "scope": "aa10-original-roaming3497-idle-v1",
            "templates": [{"template_id": 3497, "ai_file_id": 13, "ai_param_id": 0,
                           "model_id": 10, "aggressive": False,
                           "source_row_sha256": _row_sha(expected)}],
            "parameters": [], "idle_skills": [], "roaming_distances": [1, 6],
            "caller_profile": {"pipe": "roaming_Base", "operation": "useskill",
                               "blocking": True, "flags": 4, "allow_base": False},
            "provenance": {"source_role": "authoritative_full_r575",
                "source_sqlite_sha256": SOURCE_SHA256, "source_sqlite_bytes": SOURCE_BYTES,
                "decoder_sha256": _decoder_sha(), "decoder_source_normalization": "utf8-lf",
                "npc_query": ROAMING_NPC_QUERY, "npc_query_parameters": [3497],
                "parameter_query": PARAM_QUERY, "parameter_query_parameters": [0],
                "skill_query": ROAMING_SKILLS_QUERY, "skill_query_parameters": [3497],
                "character_lua_sha256": ROAMING_CHARACTER_SHA256,
                "behavior_lua_sha256": ROAMING_BEHAVIOR_SHA256,
                "pipe_lua_sha256": GOAL_PIPE_LUA_SHA256,
                "native_server_sha256": "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a",
                "native_idle_table_producer_rva": "0x265e50",
                "native_set_skill_list_rva": "0x354860"},
            "meaning": "Fresh immutable source; no live phase/skill mutation, target, NPC action or AI activation permission"}


def compile_roaming_idle(source: Path, output: Path, npc_id: int = 3497) -> dict:
    source = source.resolve(strict=True)
    output = output.resolve()
    if source == output or npc_id != 3497:
        raise ValueError("Output must differ from input; only original3497 idle source is qualified")
    before = source.stat()
    if before.st_size != SOURCE_BYTES or _sha(source) != SOURCE_SHA256:
        raise ValueError("Input is not the pinned authoritative full r575 SQLite")
    with closing(sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True)) as connection:
        connection.execute("PRAGMA query_only=ON")
        connection.row_factory = sqlite3.Row
        npcs = [dict(row) for row in connection.execute(ROAMING_NPC_QUERY, (npc_id,))]
        parameters = [dict(row) for row in connection.execute(PARAM_QUERY, (0,))]
        skills = [dict(row) for row in connection.execute(ROAMING_SKILLS_QUERY, (npc_id,))]
    document = _roaming_idle_document(npcs, parameters, skills)
    after = source.stat()
    if (after.st_size, after.st_mtime_ns) != (before.st_size, before.st_mtime_ns):
        raise ValueError("Input changed while compiling the read-only idle source")
    _write_atomic(output, document)
    return document


SOLO_FIELDS = ("id", "model_id", "ai_file_id", "npc_ai_param_id", "base_skill_id", "aggression",
               "base_skill_strafe", "base_skill_delay", "activate_ai_always", "npc_ai_client_param_id")
SOLO_QUERY = "SELECT " + ",".join(SOLO_FIELDS) + " FROM npcs ORDER BY id"


def _solo_roaming_document(npcs: list[dict], parameters: list[dict], skill_owners: set[int], *, aggressive=False, models=(10,)) -> dict:
    if type(aggressive) is not bool:
        raise ValueError("Explicit original aggression branch required")
    if parameters:
        raise ValueError("Parameter zero must be absent in the authoritative source")
    templates = []
    excluded = []
    previous = 0
    for row in npcs:
        if set(row) != set(SOLO_FIELDS) or type(row["id"]) is not int or row["id"] <= previous:
            raise ValueError("Complete strictly ordered original NPC rows required")
        previous = row["id"]
        if not (all(type(row[k]) is int for k in ("model_id", "ai_file_id", "npc_ai_param_id", "base_skill_id", "npc_ai_client_param_id")) and
                row["model_id"] in models and row["ai_file_id"] == 13 and row["npc_ai_param_id"] == 0 and
                row["base_skill_id"] == 2 and row["aggression"] == ("t" if aggressive else "f") and row["base_skill_strafe"] == "t" and
                type(row["base_skill_delay"]) in (int, float) and row["base_skill_delay"] == 0 and struct.pack("<f", row["base_skill_delay"]) == bytes(4) and
                row["activate_ai_always"] == "f" and row["npc_ai_client_param_id"] == 0):
            continue
        if row["id"] in skill_owners:
            excluded.append(row["id"])
            continue
        templates.append({"template_id": row["id"], "model_id": row["model_id"], "ai_file_id": 13, "ai_param_id": 0,
                          "base_skill_id": 2, "aggressive": aggressive, "base_skill_strafe": True,
                          "base_skill_delay_bits": 0, "activate_ai_always": False, "ai_client_param_id": 0,
                          "source_row_sha256": _row_sha(row)})
    if not templates or len(templates) > 256:
        raise ValueError("Bounded nonempty original roaming cohort required")
    return {"schema_version": 1, "scope": "aa10-shared-solo-roaming-model10-v1", "templates": templates,
            "parameters": [], "idle_skills": [], "additional_skills": [], "roaming_distances": [1, 6],
            "caller_profile": {"pipe": "roaming_Base", "operation": "useskill", "blocking": True,
                               "flags": 4, "allow_base": False},
            "provenance": {"source_role": "authoritative_full_r575", "source_sqlite_sha256": SOURCE_SHA256,
                           "source_sqlite_bytes": SOURCE_BYTES, "decoder_sha256": _decoder_sha(),
                           "decoder_source_normalization": "utf8-lf", "npc_query": SOLO_QUERY,
                           "parameter_query": PARAM_QUERY, "parameter_query_parameters": [0],
                           "skill_owner_query": "SELECT DISTINCT owner_id FROM np_skills ORDER BY owner_id",
                           "excluded_nonempty_skill_owners": excluded, "character_lua_sha256": ROAMING_CHARACTER_SHA256,
                           "behavior_lua_sha256": ROAMING_BEHAVIOR_SHA256, "pipe_lua_sha256": GOAL_PIPE_LUA_SHA256,
                           "native_server_sha256": "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a",
                           "native_idle_table_producer_rva": "0x265e50", "native_set_skill_list_rva": "0x354860"},
            "meaning": "Shared immutable definitions only; runtime spawn, geometry, World eligibility and lifecycle remain separately validated"}


ARMED_BASIC4_SKILL_QUERY = "SELECT id,min_range,max_range,weapon_slot_for_range_id FROM skills WHERE id=2"
ARMED_BASIC4_QUERY = ("SELECT n.id AS template_id,n.equip_weapons_id,p.id AS pack_id,p.mainhand_id,"
                      "w.id AS weapon_id,w.item_id,w.holdable_id,h.id AS resolved_holdable_id,h.min_range,h.max_range "
                      "FROM npcs n LEFT JOIN equip_pack_weapons p ON p.id=n.equip_weapons_id AND n.equip_weapons_id>0 "
                      "LEFT JOIN item_weapons w ON w.item_id=p.mainhand_id AND p.mainhand_id>0 "
                      "LEFT JOIN holdables h ON h.id=w.holdable_id WHERE n.id IN ({ids}) ORDER BY n.id")


def _armed_solo_roaming_document(document: dict, skill: dict, weapon_rows: list[dict]) -> dict:
    if skill != {"id": 2, "min_range": 0, "max_range": 25, "weapon_slot_for_range_id": 15}:
        raise ValueError("Original Basic2 mainhand range branch changed")
    ids = [row["template_id"] for row in document["templates"]]
    if [row["template_id"] for row in weapon_rows] != ids:
        raise ValueError("Complete unambiguous original equipment joins required")
    selected, excluded = [], []
    for row in weapon_rows:
        equip = row["equip_weapons_id"]
        if equip is None or type(equip) is int and equip == 0:
            excluded.append({"template_id": row["template_id"], "reason": "no_original_weapon_pack"})
            continue
        if type(equip) is not int or equip <= 0 or row["pack_id"] != equip or type(row["mainhand_id"]) is not int:
            raise ValueError("Missing or unknown original weapon pack")
        if row["mainhand_id"] == 0:
            excluded.append({"template_id": row["template_id"], "reason": "explicit_empty_original_mainhand"})
            continue
        if row["mainhand_id"] < 0 or row["item_id"] != row["mainhand_id"] or type(row["weapon_id"]) is not int or row["weapon_id"] <= 0 or row["holdable_id"] != row["resolved_holdable_id"] or row["resolved_holdable_id"] is None:
            raise ValueError("Missing or unknown original weapon/holdable join")
        if any(type(row[k]) not in (int, float) or not math.isfinite(row[k]) for k in ("min_range", "max_range")):
            raise ValueError("Unknown original holdable range")
        if row["min_range"] != 0 or row["max_range"] != 4:
            excluded.append({"template_id": row["template_id"], "reason": "outside_explicit_armed_basic4_profile"})
            continue
        selected.append(row)
    if not selected:
        raise ValueError("No qualified original armed Basic4 templates")
    result = json.loads(json.dumps(document))
    admitted = {row["template_id"] for row in selected}
    result["scope"] = "aa10-shared-solo-roaming-model10-basic4-v1"
    result["templates"] = [row for row in result["templates"] if row["template_id"] in admitted]
    result["provenance"]["armed_basic4"] = {"skill_query": ARMED_BASIC4_SKILL_QUERY, "skill": skill,
        "equipment_query": ARMED_BASIC4_QUERY, "equipment_query_parameters": ids,
        "source_rows": selected, "excluded_templates": excluded,
        "rule": "Original explicit mainhand Weapon/holdable min0 max4 only; no fist fallback. Current World equipment/range, original damage credit, authority, geometry and faction remain independent gates."}
    result["meaning"] = "Shared immutable armed Basic4 source subset; no actor, faction, target or skill permission by source membership alone"
    return result


FIST_BASIC3_QUERY = "SELECT id,name,min_range,max_range FROM holdables WHERE id=0"


def _unarmed_solo_roaming_document(document: dict, skill: dict, weapon_rows: list[dict], fist: dict) -> dict:
    if skill != {"id": 2, "min_range": 0, "max_range": 25, "weapon_slot_for_range_id": 15} or fist != {
            "id": 0, "name": "fist", "min_range": 0, "max_range": 3}:
        raise ValueError("Original Basic2/fist source changed")
    ids = [row["template_id"] for row in document["templates"]]
    if [row["template_id"] for row in weapon_rows] != ids:
        raise ValueError("Complete unambiguous original equipment joins required")
    selected, excluded = [], []
    for row in weapon_rows:
        equip = row["equip_weapons_id"]
        if equip is None or type(equip) is int and equip == 0:
            excluded.append({"template_id": row["template_id"], "reason": "no_original_weapon_pack"})
            continue
        if type(equip) is not int or equip <= 0 or row["pack_id"] != equip or type(row["mainhand_id"]) is not int:
            raise ValueError("Missing or unknown original weapon pack")
        if row["mainhand_id"] > 0:
            excluded.append({"template_id": row["template_id"], "reason": "explicit_original_mainhand"})
            continue
        if row["mainhand_id"] != 0 or any(row[key] is not None for key in (
                "weapon_id", "item_id", "holdable_id", "resolved_holdable_id", "min_range", "max_range")):
            raise ValueError("Empty original mainhand must not resolve to a manufactured Weapon")
        selected.append(row)
    if not selected:
        raise ValueError("No qualified original empty-mainhand templates")
    result = json.loads(json.dumps(document))
    admitted = {row["template_id"] for row in selected}
    result["scope"] = "aa10-shared-solo-roaming-model10-basic3-v1"
    result["templates"] = [row for row in result["templates"] if row["template_id"] in admitted]
    result["provenance"]["unarmed_basic3"] = {"skill_query": ARMED_BASIC4_SKILL_QUERY, "skill": skill,
        "equipment_query": ARMED_BASIC4_QUERY, "equipment_query_parameters": ids,
        "fist_query": FIST_BASIC3_QUERY, "fist": fist, "source_rows": selected, "excluded_templates": excluded,
        "rule": "Positive original weapon pack and explicit mainhand0, original fist0 range0..3. Missing packs remain unsupported. Live equipment, faction, authority, range and geometry remain independent gates."}
    result["meaning"] = "Shared immutable explicit empty-mainhand Basic3 definitions only; no simulated actors or attack permission"
    return result


def compile_solo_roaming_cohort(source: Path, output: Path, *, armed_basic4=False, unarmed_basic3=False, aggressive=False) -> dict:
    if aggressive and (not armed_basic4 or unarmed_basic3):
        raise ValueError("Aggressive source currently requires the original armed Basic4 join")
    if armed_basic4 and unarmed_basic3:
        raise ValueError("Select one original combat source band")
    source = source.resolve(strict=True)
    output = output.resolve()
    before = source.stat()
    if source == output or before.st_size != SOURCE_BYTES or _sha(source) != SOURCE_SHA256:
        raise ValueError("Require preserved pinned authoritative full r575 SQLite")
    with closing(sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True)) as connection:
        connection.execute("PRAGMA query_only=ON")
        connection.row_factory = sqlite3.Row
        if dict(connection.execute("SELECT id,name FROM ai_files WHERE id=13").fetchone() or {}) != {"id": 13, "name": "roaming"}:
            raise ValueError("Original roaming script mapping changed")
        npcs = [dict(row) for row in connection.execute(SOLO_QUERY)]
        parameters = [dict(row) for row in connection.execute(PARAM_QUERY, (0,))]
        owners = {row[0] for row in connection.execute("SELECT DISTINCT owner_id FROM np_skills ORDER BY owner_id")}
        document = _solo_roaming_document(npcs, parameters, owners, aggressive=aggressive)
        if armed_basic4 or unarmed_basic3:
            skill = dict(connection.execute(ARMED_BASIC4_SKILL_QUERY).fetchone() or {})
            ids = [row["template_id"] for row in document["templates"]]
            query = ARMED_BASIC4_QUERY.format(ids=",".join("?" for _ in ids))
            weapon_rows = [dict(row) for row in connection.execute(query, ids)]
            document = (_armed_solo_roaming_document(document, skill, weapon_rows) if armed_basic4 else
                _unarmed_solo_roaming_document(document, skill, weapon_rows, dict(connection.execute(FIST_BASIC3_QUERY).fetchone() or {})))
        if aggressive:
            document["scope"] = "aa10-shared-aggressive-solo-roaming-model10-basic4-v1"
            document["meaning"] = "Original aggressive armed roaming definitions only; no live target, route, World permission or gameplay acceptance by membership"
    after = source.stat()
    if (after.st_size, after.st_mtime_ns) != (before.st_size, before.st_mtime_ns):
        raise ValueError("Original source changed during read-only cohort compilation")
    _write_atomic(output, document)
    return document

HOLD_FIELDS = SOLO_FIELDS + ("level", "faction_id", "equip_weapons_id", "npc_posture_set_id", "so_state")
HOLD_QUERY = "SELECT " + ",".join(HOLD_FIELDS) + " FROM npcs WHERE id=?"


def _hold_position_document(npc, parameters, skills, weapon_rows, basic, posture_set, postures):
    expected = dict(zip(SOLO_FIELDS, (3484, 10, 15, 0, 2, "f", "t", 0.0, "f", 0)))
    expected.update(level=5, faction_id=115, equip_weapons_id=39, npc_posture_set_id=49, so_state="")
    if (npc != expected or set(npc) != set(HOLD_FIELDS) or
            any(type(npc[key]) is not type(value) for key, value in expected.items()) or
            struct.pack("<f", npc["base_skill_delay"]) != bytes(4) or parameters != [] or skills != []):
        raise ValueError("Require exact original3484, absent parameter0 and positively empty NpSkills")
    if (basic != {"id": 2, "min_range": 0, "max_range": 25, "weapon_slot_for_range_id": 15} or
            any(type(value) is not int for value in basic.values()) or len(weapon_rows) != 1):
        raise ValueError("Original hold-position Basic2 branch or equipment join changed")
    weapon = weapon_rows[0]
    if (weapon != {"template_id": 3484, "equip_weapons_id": 39, "pack_id": 39, "mainhand_id": 1830,
                   "item_id": 1830, "weapon_id": 388, "holdable_id": 9, "resolved_holdable_id": 9,
                   "min_range": 0, "max_range": 4} or any(type(value) is not int for value in weapon.values())):
        raise ValueError("Original3484 mainhand1830/holdable9 range0..4 required")
    if (posture_set != {"id": 49, "name": "sit_gang_male", "quest_anim_action_id": 0, "comment": ""} or
            postures != [{"id": 49, "npc_posture_set_id": 49, "anim_action_id": 75,
                          "talk_anim": "fist_pos_sit_crouch_gang_talk", "start_tod_time": 0}] or
            any(type(value) is not (str if key in ("name", "comment") else int) for key, value in posture_set.items()) or
            any(type(value) is not (str if key == "talk_anim" else int) for row in postures for key, value in row.items())):
        raise ValueError("Original single default posture75 cannot be removed or substituted")
    row = {"template_id": 3484, "model_id": 10, "ai_file_id": 15, "ai_param_id": 0,
           "base_skill_id": 2, "aggressive": False, "base_skill_strafe": True, "base_skill_delay_bits": 0,
           "activate_ai_always": False, "ai_client_param_id": 0, "level": 5, "faction_id": 115,
           "weapon_pack_id": 39, "mainhand_item_id": 1830, "holdable_id": 9, "posture_set_id": 49,
           "default_anim_action_id": 75, "so_state": "", "source_row_sha256": _row_sha(npc)}
    return {"schema_version": 1, "scope": "aa10-shared-hold-position3484-source-v1", "templates": [row],
            "parameters": [], "idle_skills": [], "additional_skills": [],
            "idle_contract": {"continuous_stick": False, "saves_idle_direction": True,
                              "return_spawn_position_when_absent": True, "return_threshold_metres": 3,
                              "update_timeout_seconds": 2, "idle_use_skill_flags": 4, "idle_allow_base": False},
            "provenance": {"source_role": "authoritative_full_r575", "source_sqlite_sha256": SOURCE_SHA256,
                           "source_sqlite_bytes": SOURCE_BYTES, "decoder_sha256": _decoder_sha(),
                           "decoder_source_normalization": "utf8-lf", "npc_query": HOLD_QUERY, "npc_query_parameters": [3484],
                           "parameter_query": PARAM_QUERY, "parameter_query_parameters": [0],
                           "skill_query": "SELECT * FROM np_skills WHERE owner_id=? ORDER BY id", "skill_query_parameters": [3484],
                           "equipment_rows": weapon_rows, "Basic2": basic, "posture_set": posture_set, "postures": postures,
                           "character_bytecode_sha256": "2693f4c0044a7631f27e7cd1deb8b57cf59146591af27618c1e46a4c800cc9cd",
                           "behavior_bytecode_sha256": "640a1e155a47189a3a6d7dc283ecdafeea54ccaf99b1259140c95837be69d481",
                           "native_server_sha256": "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a",
                           "native_default_posture_rva": "0xb34d0", "native_set_check_pos_context_rva": "0x354640",
                           "native_default_so_state_rva": "0x3546d0"},
            "meaning": "Immutable original AI15 definition, including posture75; not runtime admission, actor simulation, collision or World skill permission"}


def compile_hold_position_source(source: Path, output: Path, npc_id: int = 3484) -> dict:
    source, output = source.resolve(), output.resolve()
    if npc_id != 3484:
        raise ValueError("Only the source-qualified original3484 representative is admitted by this compiler profile")
    before = source.stat()
    if source == output or before.st_size != SOURCE_BYTES or _sha(source) != SOURCE_SHA256:
        raise ValueError("Require preserved pinned authoritative full r575 SQLite")
    with closing(sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True)) as connection:
        connection.execute("PRAGMA query_only=ON"); connection.row_factory = sqlite3.Row
        if dict(connection.execute("SELECT id,name FROM ai_files WHERE id=15").fetchone() or {}) != {"id": 15, "name": "hold_position"}:
            raise ValueError("Original AI15 script mapping changed")
        npc = dict(connection.execute(HOLD_QUERY, (npc_id,)).fetchone() or {})
        parameters = [dict(row) for row in connection.execute(PARAM_QUERY, (0,))]
        skills = [dict(row) for row in connection.execute("SELECT * FROM np_skills WHERE owner_id=? ORDER BY id", (npc_id,))]
        weapon_rows = [dict(row) for row in connection.execute(ARMED_BASIC4_QUERY.format(ids="?"), (npc_id,))]
        basic = dict(connection.execute(ARMED_BASIC4_SKILL_QUERY).fetchone() or {})
        posture_set = dict(connection.execute("SELECT * FROM npc_posture_sets WHERE id=49").fetchone() or {})
        postures = [dict(row) for row in connection.execute("SELECT * FROM npc_postures WHERE npc_posture_set_id=49 ORDER BY id")]
        document = _hold_position_document(npc, parameters, skills, weapon_rows, basic, posture_set, postures)
    after = source.stat()
    if (after.st_size, after.st_mtime_ns) != (before.st_size, before.st_mtime_ns):
        raise ValueError("Original source changed during read-only hold-position compilation")
    _write_atomic(output, document)
    return document


HOLD_BASIC4_IDS = (3484, 3529, 7651)
HOLD_BASIC4_EXTRA = {
    # level,faction,pack,item,weapon,holdable,posture,action,talk,set name
    3529: (7, 101, 19, 2674, 410, 2, 63, 69, "fist_pos_stn_soldier_archer_talk", "stn_soldier_archer_male"),
    7651: (1, 101, 19, 2674, 410, 2, 53, 70, "fist_pos_sit_crouch_investigation_talk", "sit_investigation_male"),
}


def _hold_basic4_document(npcs, parameters, skills, weapons, basic, sets, postures):
    if tuple(n["id"] for n in npcs) != HOLD_BASIC4_IDS or set(skills) != set(HOLD_BASIC4_IDS):
        raise ValueError("Require the exact three ordered original hold-position templates")
    by_id = {n["id"]: n for n in npcs}
    legacy_weapons = [w for w in weapons if w["template_id"] == 3484]
    document = _hold_position_document(by_id[3484], parameters, skills[3484], legacy_weapons, basic,
                                       sets[49], postures[49])
    if len(weapons) != 3 or {w["template_id"] for w in weapons} != set(HOLD_BASIC4_IDS):
        raise ValueError("Original mainhand join must identify each hold template exactly once")
    for npc_id in HOLD_BASIC4_IDS[1:]:
        level, faction, pack, item, weapon, holdable, posture, action, talk, name = HOLD_BASIC4_EXTRA[npc_id]
        npc = by_id[npc_id]
        expected = dict(zip(SOLO_FIELDS, (npc_id, 10, 15, 0, 2, "f", "t", 0.0, "f", 0)))
        expected.update(level=level, faction_id=faction, equip_weapons_id=pack, npc_posture_set_id=posture, so_state="")
        if (npc != expected or set(npc) != set(HOLD_FIELDS) or
                any(type(npc[k]) is not type(v) for k, v in expected.items()) or
                struct.pack("<f", npc["base_skill_delay"]) != bytes(4) or skills[npc_id] != []):
            raise ValueError("Require original hold fields and positively empty NpSkills")
        source_weapon = next(w for w in weapons if w["template_id"] == npc_id)
        expected_weapon = dict(template_id=npc_id, equip_weapons_id=pack, pack_id=pack, mainhand_id=item,
                               item_id=item, weapon_id=weapon, holdable_id=holdable, resolved_holdable_id=holdable,
                               min_range=0, max_range=4)
        if source_weapon != expected_weapon or any(type(v) is not int for v in source_weapon.values()):
            raise ValueError("Original shared hold mainhand0..4 join changed")
        expected_set = dict(id=posture, name=name, quest_anim_action_id=0, comment="")
        expected_pose = dict(id=posture, npc_posture_set_id=posture, anim_action_id=action, talk_anim=talk, start_tod_time=0)
        if (sets[posture] != expected_set or postures[posture] != [expected_pose] or
                any(type(v) is not (str if k in ("name", "comment") else int) for k, v in sets[posture].items()) or
                any(type(v) is not (str if k == "talk_anim" else int) for k, v in postures[posture][0].items())):
            raise ValueError("Original single all-day default posture cannot be removed or substituted")
        row = dict(document["templates"][0])
        row.update(template_id=npc_id, level=level, faction_id=faction, weapon_pack_id=pack,
                   mainhand_item_id=item, holdable_id=holdable, posture_set_id=posture,
                   default_anim_action_id=action, source_row_sha256=_row_sha(npc))
        document["templates"].append(row)
    document["scope"] = "aa10-shared-hold-position-basic4-source-v1"
    p = document["provenance"]
    for key in ("npc_query", "npc_query_parameters", "skill_query", "skill_query_parameters", "posture_set", "postures"):
        del p[key]
    p.update(npc_queries=[dict(sql=HOLD_QUERY, parameters=[i]) for i in HOLD_BASIC4_IDS], npc_rows=npcs,
             skill_queries=[dict(sql="SELECT * FROM np_skills WHERE owner_id=? ORDER BY id", parameters=[i]) for i in HOLD_BASIC4_IDS],
             equipment_rows=weapons, posture_sets=[sets[i] for i in sorted(sets)],
             postures=[row for i in sorted(postures) for row in postures[i]])
    document["meaning"] = "Shared immutable original3484/3529/7651 AI15 definitions; not runtime admission, actor simulation, geometry, hostility or World skill permission"
    return document


def compile_hold_basic4_source(source: Path, output: Path) -> dict:
    source, output = source.resolve(), output.resolve()
    before = source.stat()
    if source == output or before.st_size != SOURCE_BYTES or _sha(source) != SOURCE_SHA256:
        raise ValueError("Require preserved pinned authoritative full r575 SQLite")
    with closing(sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True)) as connection:
        connection.execute("PRAGMA query_only=ON"); connection.row_factory = sqlite3.Row
        if dict(connection.execute("SELECT id,name FROM ai_files WHERE id=15").fetchone() or {}) != {"id": 15, "name": "hold_position"}:
            raise ValueError("Original AI15 mapping changed")
        npcs = [dict(connection.execute(HOLD_QUERY, (i,)).fetchone() or {}) for i in HOLD_BASIC4_IDS]
        parameters = [dict(r) for r in connection.execute(PARAM_QUERY, (0,))]
        skills = {i: [dict(r) for r in connection.execute("SELECT * FROM np_skills WHERE owner_id=? ORDER BY id", (i,))] for i in HOLD_BASIC4_IDS}
        weapons = [dict(r) for r in connection.execute(ARMED_BASIC4_QUERY.format(ids="?,?,?"), HOLD_BASIC4_IDS)]
        basic = dict(connection.execute(ARMED_BASIC4_SKILL_QUERY).fetchone() or {})
        sets = {i: dict(connection.execute("SELECT * FROM npc_posture_sets WHERE id=?", (i,)).fetchone() or {}) for i in (49, 53, 63)}
        postures = {i: [dict(r) for r in connection.execute("SELECT * FROM npc_postures WHERE npc_posture_set_id=? ORDER BY id", (i,))] for i in sets}
        document = _hold_basic4_document(npcs, parameters, skills, weapons, basic, sets, postures)
    after = source.stat()
    if (after.st_size, after.st_mtime_ns) != (before.st_size, before.st_mtime_ns):
        raise ValueError("Original source changed during hold cohort compilation")
    _write_atomic(output, document)
    return document



def _hold_priest_document(npcs, parameters, skills, weapons, basic, sets, postures, model, actor):
    ids = (*HOLD_BASIC4_IDS, 502)
    if tuple(n["id"] for n in npcs) != ids or set(skills) != set(ids):
        raise ValueError("Exact four-template original hold source required")
    document = _hold_basic4_document(npcs[:3], parameters, {i:skills[i] for i in HOLD_BASIC4_IDS},
        [w for w in weapons if w["template_id"] != 502], basic, sets, postures)
    npc = npcs[-1]
    expected = dict(zip(SOLO_FIELDS,(502,11,15,0,2,"f","t",0.0,"f",0)))
    expected.update(level=50,faction_id=1,equip_weapons_id=350,npc_posture_set_id=209,so_state="")
    if (npc != expected or any(type(npc[k]) is not type(v) for k,v in expected.items()) or
            struct.pack("<f",npc["base_skill_delay"]) != bytes(4) or skills[502] != []):
        raise ValueError("Original502 zero-parameter empty-skill AI15 source changed")
    gear = [w for w in weapons if w["template_id"] == 502]
    if (len(weapons)!=4 or gear != [dict(template_id=502,equip_weapons_id=350,pack_id=350,mainhand_id=26033,
            weapon_id=4339,item_id=26033,holdable_id=12,resolved_holdable_id=12,min_range=0,max_range=4)] or
            any(type(v) is not int for row in gear for v in row.values())):
        raise ValueError("Original502 explicit staff26033/holdable12 range0..4 required")
    if sets.get(209) != dict(id=209,name="stn_priest_resurrection",quest_anim_action_id=0,comment="부활의 인도자") or postures.get(209) != [
            dict(id=235,npc_posture_set_id=209,anim_action_id=213,talk_anim="fist_pos_priest_resurrection_talk",start_tod_time=0)]:
        raise ValueError("Original502 single default posture213 required")
    if (any(type(v) is not (str if k in ("name","comment") else int) for k,v in sets[209].items()) or
            any(type(v) is not (str if k=="talk_anim" else int) for row in postures[209] for k,v in row.items())):
        raise ValueError("Original502 typed posture source required")
    if (model.get("id")!=11 or model.get("sub_type")!="ActorModel" or model.get("sub_id")!=2 or
            any(actor.get(k)!=v for k,v in dict(id=2,movement_id=0,radius=.55,height=1.5,fly_mode="f",underwater_creature="f").items())):
        raise ValueError("Original502 model11/actor2 ground source required")
    if (any(type(model[k]) is not int for k in ("id","sub_id")) or
            any(type(actor[k]) is not type(v) for k,v in dict(id=2,movement_id=0,radius=.55,height=1.5,fly_mode="f",underwater_creature="f").items())):
        raise ValueError("Original502 typed model/actor source required")
    row=dict(document["templates"][0]);row.update(template_id=502,model_id=11,level=50,faction_id=1,
        weapon_pack_id=350,mainhand_item_id=26033,holdable_id=12,posture_set_id=209,default_anim_action_id=213,source_row_sha256=_row_sha(npc))
    document["templates"].append(row)
    document["scope"]="aa10-shared-hold-position-basic4-priest-source-v1"
    provenance=document["provenance"]
    provenance.update(npc_queries=[dict(sql=HOLD_QUERY,parameters=[i]) for i in ids],npc_rows=npcs,
        skill_queries=[dict(sql="SELECT * FROM np_skills WHERE owner_id=? ORDER BY id",parameters=[i]) for i in ids],
        equipment_rows=weapons,posture_sets=[sets[i] for i in sorted(sets)],
        postures=[r for i in sorted(postures) for r in postures[i]],model_query="SELECT * FROM models WHERE id=11",model=model,
        actor_query="SELECT * FROM actor_models WHERE id=2",actor=actor)
    document["meaning"]="Immutable original four-template AI15 source; same defined-posture contract, model11/actor2 read from source. Not placement/collision/runtime/combat admission."
    return document


def compile_hold_priest_source(source: Path, output: Path) -> dict:
    source,output=source.resolve(),output.resolve();before=source.stat()
    if source==output or before.st_size!=SOURCE_BYTES or _sha(source)!=SOURCE_SHA256:
        raise ValueError("Require pinned authoritative full r575 source")
    ids=(*HOLD_BASIC4_IDS,502)
    with closing(sqlite3.connect(source.as_uri()+"?mode=ro&immutable=1",uri=True)) as c:
        c.execute("PRAGMA query_only=ON");c.row_factory=sqlite3.Row
        if dict(c.execute("SELECT id,name FROM ai_files WHERE id=15").fetchone() or {}) != dict(id=15,name="hold_position"):
            raise ValueError("Original AI15 mapping changed")
        npcs=[dict(c.execute(HOLD_QUERY,(i,)).fetchone() or {}) for i in ids]
        parameters=[dict(r) for r in c.execute(PARAM_QUERY,(0,))]
        skills={i:[dict(r) for r in c.execute("SELECT * FROM np_skills WHERE owner_id=? ORDER BY id",(i,))] for i in ids}
        weapons=[dict(r) for r in c.execute(ARMED_BASIC4_QUERY.format(ids="?,?,?,?"),ids)]
        basic=dict(c.execute(ARMED_BASIC4_SKILL_QUERY).fetchone() or {})
        sets={i:dict(c.execute("SELECT * FROM npc_posture_sets WHERE id=?",(i,)).fetchone() or {}) for i in (49,53,63,209)}
        postures={i:[dict(r) for r in c.execute("SELECT * FROM npc_postures WHERE npc_posture_set_id=? ORDER BY id",(i,))] for i in sets}
        model=dict(c.execute("SELECT * FROM models WHERE id=11").fetchone() or {})
        actor=dict(c.execute("SELECT * FROM actor_models WHERE id=2").fetchone() or {})
        document=_hold_priest_document(npcs,parameters,skills,weapons,basic,sets,postures,model,actor)
    after=source.stat()
    if (before.st_size,before.st_mtime_ns)!=(after.st_size,after.st_mtime_ns):raise ValueError("Original source changed")
    _write_atomic(output,document);return document

def _hold_crossarm_document(npcs, parameters, skills, weapons, basic, sets, postures):
    ids=(*HOLD_BASIC4_IDS,7669)
    if tuple(n["id"] for n in npcs)!=ids or set(skills)!=set(ids):
        raise ValueError("Exact original crossarm cohort required")
    document=_hold_basic4_document(npcs[:3],parameters,{i:skills[i] for i in HOLD_BASIC4_IDS},
        [w for w in weapons if w["template_id"]!=7669],basic,sets,postures)
    npc=npcs[-1]
    expected=dict(zip(SOLO_FIELDS,(7669,10,15,0,2,"f","t",0.0,"f",0)))
    expected.update(level=7,faction_id=115,equip_weapons_id=252,npc_posture_set_id=5,so_state="")
    if (npc!=expected or any(type(npc[k]) is not type(v) for k,v in expected.items()) or
            struct.pack("<f",npc["base_skill_delay"])!=bytes(4) or skills[7669]!=[]):
        raise ValueError("Original7669 zero-parameter empty-skill AI15 source required")
    gear=[w for w in weapons if w["template_id"]==7669]
    if (len(weapons)!=4 or gear!=[dict(template_id=7669,equip_weapons_id=252,pack_id=252,mainhand_id=24176,
            weapon_id=4046,item_id=24176,holdable_id=10,resolved_holdable_id=10,min_range=0,max_range=4)] or
            any(type(v) is not int for row in gear for v in row.values())):
        raise ValueError("Original7669 explicit24176/holdable10 source range0..4 required")
    if (sets.get(5)!=dict(id=5,name="stn_crossarm_all_notalk",quest_anim_action_id=97,comment="") or
            postures.get(5)!=[dict(id=5,npc_posture_set_id=5,anim_action_id=50,talk_anim="",start_tod_time=0)] or
            any(type(v) is not (str if k in ("name","comment") else int) for k,v in sets[5].items()) or
            any(type(v) is not (str if k=="talk_anim" else int) for row in postures[5] for k,v in row.items())):
        raise ValueError("Original7669 single all-day posture50, separate quest97 source required")
    row=dict(document["templates"][0]);row.update(template_id=7669,level=7,faction_id=115,weapon_pack_id=252,
        mainhand_item_id=24176,holdable_id=10,posture_set_id=5,default_anim_action_id=50,source_row_sha256=_row_sha(npc))
    document["templates"].append(row)
    document["scope"]="aa10-shared-hold-position-basic4-crossarm-source-v1"
    document["provenance"].update(npc_queries=[dict(sql=HOLD_QUERY,parameters=[i]) for i in ids],npc_rows=npcs,
        skill_queries=[dict(sql="SELECT * FROM np_skills WHERE owner_id=? ORDER BY id",parameters=[i]) for i in ids],
        equipment_rows=weapons,posture_sets=[sets[i] for i in sorted(sets)],
        postures=[r for i in sorted(postures) for r in postures[i]])
    document["meaning"]="Immutable original four-template AI15 source with7669 default50. Quest action97 retained as source, not executed. Not placement/collision/runtime/hostility/combat permission."
    return document


def compile_hold_crossarm_source(source: Path, output: Path) -> dict:
    source,output=source.resolve(),output.resolve();before=source.stat()
    if source==output or before.st_size!=SOURCE_BYTES or _sha(source)!=SOURCE_SHA256:
        raise ValueError("Require pinned authoritative full r575 source")
    ids=(*HOLD_BASIC4_IDS,7669)
    with closing(sqlite3.connect(source.as_uri()+"?mode=ro&immutable=1",uri=True)) as c:
        c.execute("PRAGMA query_only=ON");c.row_factory=sqlite3.Row
        if dict(c.execute("SELECT id,name FROM ai_files WHERE id=15").fetchone() or {})!=dict(id=15,name="hold_position"):
            raise ValueError("Original AI15 mapping changed")
        npcs=[dict(c.execute(HOLD_QUERY,(i,)).fetchone() or {}) for i in ids]
        parameters=[dict(r) for r in c.execute(PARAM_QUERY,(0,))]
        skills={i:[dict(r) for r in c.execute("SELECT * FROM np_skills WHERE owner_id=? ORDER BY id",(i,))] for i in ids}
        weapons=[dict(r) for r in c.execute(ARMED_BASIC4_QUERY.format(ids="?,?,?,?"),ids)]
        basic=dict(c.execute(ARMED_BASIC4_SKILL_QUERY).fetchone() or {})
        sets={i:dict(c.execute("SELECT * FROM npc_posture_sets WHERE id=?",(i,)).fetchone() or {}) for i in (5,49,53,63)}
        postures={i:[dict(r) for r in c.execute("SELECT * FROM npc_postures WHERE npc_posture_set_id=? ORDER BY id",(i,))] for i in sets}
        document=_hold_crossarm_document(npcs,parameters,skills,weapons,basic,sets,postures)
    after=source.stat()
    if (before.st_size,before.st_mtime_ns)!=(after.st_size,after.st_mtime_ns):raise ValueError("Original source changed")
    _write_atomic(output,document);return document


def _hold_no_posture_document(npc, parameters, skills, weapons, basic, sets, postures, fist, npc_id=3597):
    if type(npc_id) is not int or npc_id not in (3597, 10584):
        raise ValueError("Require a qualified original no-posture template")
    level, faction, pack, hand, holdable = (50,101,130,0,0) if npc_id == 3597 else (7,115,38,1830,9)
    expected = dict(zip(SOLO_FIELDS, (npc_id, 10, 15, 0, 2, "f", "t", 0.0, "f", 0)))
    expected.update(level=level, faction_id=faction, equip_weapons_id=pack, npc_posture_set_id=0, so_state="")
    if (npc != expected or set(npc) != set(HOLD_FIELDS) or
            any(type(npc[k]) is not type(v) for k, v in expected.items()) or
            struct.pack("<f", npc["base_skill_delay"]) != bytes(4) or
            parameters != [] or skills != [] or sets != [] or postures != []):
        raise ValueError("Require exact original source and positive query evidence of absent set0/postures/parameters/NpSkills")
    weapon = {"template_id": npc_id, "equip_weapons_id": pack, "pack_id": pack, "mainhand_id": hand,
              "weapon_id": None, "item_id": None, "holdable_id": None, "resolved_holdable_id": None, "min_range": None, "max_range": None}
    if npc_id == 10584:
        weapon.update(weapon_id=388,item_id=1830,holdable_id=9,resolved_holdable_id=9,min_range=0,max_range=4)
    if (weapons != [weapon] or any(type(v) is not int for r in weapons for v in r.values() if v is not None) or
            basic != {"id": 2, "min_range": 0, "max_range": 25, "weapon_slot_for_range_id": 15} or
            any(type(v) is not int for v in basic.values()) or
            fist != {"id": 0, "name": "fist", "min_range": 0, "max_range": 3} or
            any(type(v) is not (str if k == "name" else int) for k,v in fist.items())):
        raise ValueError("Original qualified pack/mainhand/holdable and independent original fist source required")
    return {"schema_version": 1, "scope": f"aa10-original-hold-position-no-posture{npc_id}-v1",
        "templates": [{"template_id": npc_id, "model_id": 10, "ai_file_id": 15, "ai_param_id": 0,
            "base_skill_id": 2, "aggressive": False, "base_skill_strafe": True, "base_skill_delay_bits": 0,
            "activate_ai_always": False, "ai_client_param_id": 0, "level": level, "faction_id": faction,
            "weapon_pack_id": pack, "mainhand_item_id": hand, "holdable_id": holdable, "posture_set_id": 0,
            "default_anim_action_id": 0, "so_state": "", "source_row_sha256": _row_sha(npc)}],
        "parameters": [], "idle_skills": [], "additional_skills": [],
        "idle_contract": {"continuous_stick": False, "saves_idle_direction": True,
            "return_spawn_position_when_absent": True, "return_threshold_metres": 3,
            "update_timeout_seconds": 2, "idle_use_skill_flags": 4, "idle_allow_base": False},
        "provenance": {"source_role": "authoritative_full_r575", "source_sqlite_sha256": SOURCE_SHA256,
            "source_sqlite_bytes": SOURCE_BYTES, "decoder_sha256": _decoder_sha(), "decoder_source_normalization": "utf8-lf",
            "npc_query": HOLD_QUERY, "npc_query_parameters": [npc_id], "npc_rows": [npc],
            "parameter_query": PARAM_QUERY, "parameter_query_parameters": [0],
            "skill_query": "SELECT * FROM np_skills WHERE owner_id=? ORDER BY id", "skill_query_parameters": [npc_id],
            "equipment_rows": weapons, "Basic2": basic, "fist_query": FIST_BASIC3_QUERY, "fist": fist,
            "posture_set_query": "SELECT * FROM npc_posture_sets WHERE id=?", "posture_set_parameters": [0], "posture_sets": sets,
            "posture_query": "SELECT * FROM npc_postures WHERE npc_posture_set_id=? ORDER BY id", "posture_parameters": [0], "postures": postures,
            "native_server_sha256": "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a",
            "native_posture_lookup_rva": "0xaf0af0", "native_default_selection_rva": "0xb3440", "native_default_posture_rva": "0xb34d0",
            "character_bytecode_sha256": "2693f4c0044a7631f27e7cd1deb8b57cf59146591af27618c1e46a4c800cc9cd",
            "behavior_bytecode_sha256": "640a1e155a47189a3a6d7dc283ecdafeea54ccaf99b1259140c95837be69d481"},
        "meaning": f"Original{npc_id} has no default posture: neither enter nor destructor emits a type4 change or fabricated World NoChange; not runtime admission, geometry, hostility or World skill permission"}


def compile_hold_no_posture_source(source: Path, output: Path, npc_id=3597) -> dict:
    if type(npc_id) is not int or npc_id not in (3597,10584):
        raise ValueError("Require a qualified original no-posture template")
    source, output = source.resolve(), output.resolve()
    before = source.stat()
    if source == output or before.st_size != SOURCE_BYTES or _sha(source) != SOURCE_SHA256:
        raise ValueError("Require preserved pinned authoritative full r575 SQLite")
    with closing(sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True)) as c:
        c.execute("PRAGMA query_only=ON"); c.row_factory = sqlite3.Row
        if dict(c.execute("SELECT id,name FROM ai_files WHERE id=15").fetchone() or {}) != {"id": 15, "name": "hold_position"}:
            raise ValueError("Original AI15 mapping changed")
        document = _hold_no_posture_document(dict(c.execute(HOLD_QUERY, (npc_id,)).fetchone() or {}),
            [dict(r) for r in c.execute(PARAM_QUERY, (0,))],
            [dict(r) for r in c.execute("SELECT * FROM np_skills WHERE owner_id=? ORDER BY id", (npc_id,))],
            [dict(r) for r in c.execute(ARMED_BASIC4_QUERY.format(ids="?"), (npc_id,))],
            dict(c.execute(ARMED_BASIC4_SKILL_QUERY).fetchone() or {}),
            [dict(r) for r in c.execute("SELECT * FROM npc_posture_sets WHERE id=?", (0,))],
            [dict(r) for r in c.execute("SELECT * FROM npc_postures WHERE npc_posture_set_id=? ORDER BY id", (0,))],
            dict(c.execute(FIST_BASIC3_QUERY).fetchone() or {}),npc_id)
    after = source.stat()
    if (after.st_size, after.st_mtime_ns) != (before.st_size, before.st_mtime_ns):
        raise ValueError("Original source changed during no-posture compilation")
    _write_atomic(output, document)
    return document



HOLD_DEFINED_FIST3_QUERY = ("SELECT " + ",".join(HOLD_FIELDS) +
    " FROM npcs WHERE ai_file_id=15 AND model_id IN (10,11) ORDER BY id")


def _hold_defined_fist3_document(npcs, parameters, skill_owners, weapons, basic, fist, sets, postures, models, actors):
    """Compose the closed all-day posture and explicit-empty-mainhand contracts.

    Membership is original data, never a grant to spawn, fight or bypass geometry.
    Missing joins fail; original but unsupported variants remain excluded.
    """
    if type(parameters) is not list or parameters or type(skill_owners) is not set or basic != {"id":2,"min_range":0,"max_range":25,"weapon_slot_for_range_id":15} or fist != {"id":0,"name":"fist","min_range":0,"max_range":3} or any(type(v) is not int for v in basic.values()) or any(type(v) is not (str if k=="name" else int) for k,v in fist.items()):
        raise ValueError("Original parameter0 absence, Basic2 range branch and fist0 required")
    for identity, actor_id in ((10,1),(11,2)):
        if models.get(identity) != {"id":identity,"sub_id":actor_id,"sub_type":"ActorModel"} or any(type(v) is not (str if k=="sub_type" else int) for k,v in models[identity].items()):
            raise ValueError("Require already qualified model10/11 to actor1/2 bindings")
        actor=actors.get(actor_id,{})
        expected=dict(id=actor_id,radius=.55,height=1.5,movement_id=0,add_box="f",fly_mode="f",underwater_creature="f",physics_flags=0)
        if any(actor.get(k)!=v or type(actor.get(k)) is not (str if isinstance(v,str) else float if isinstance(v,float) else int) for k,v in expected.items()):
            raise ValueError("Defined fist source cannot introduce another actor/physics contract")
    if len(npcs)>8192 or [r["template_id"] for r in weapons] != [r["id"] for r in npcs]:
        raise ValueError("Bounded complete ordered original equipment joins required")
    selected=[]; selected_rows=[]; selected_weapons=[]; selected_sets={}; selected_poses={}; excluded=[];previous=0
    for n,w in zip(npcs,weapons):
        if set(n)!=set(HOLD_FIELDS) or type(n["id"]) is not int or n["id"]<=previous:
            raise ValueError("Complete ordered original hold fields required")
        previous=n["id"]
        core=(all(type(n[k]) is int for k in ("model_id","ai_file_id","npc_ai_param_id","npc_ai_client_param_id","base_skill_id","level","faction_id","npc_posture_set_id")) and
            n["model_id"] in (10,11) and n["ai_file_id"]==15 and n["npc_ai_param_id"]==n["npc_ai_client_param_id"]==0 and n["base_skill_id"]==2 and
            n["aggression"]=="f" and n["base_skill_strafe"]=="t" and n["activate_ai_always"]=="f" and n["so_state"]=="" and
            type(n["base_skill_delay"]) in (int,float) and n["base_skill_delay"]==0 and struct.pack("<f",n["base_skill_delay"])==bytes(4) and
            1<=n["level"]<=127 and n["faction_id"]>0)
        reason=""
        if not core:reason="outside_closed_core"
        elif n["id"] in skill_owners:reason="original_NpSkills_present"
        elif n["npc_posture_set_id"]<=0:reason="no_defined_posture"
        elif n["equip_weapons_id"] is None or n["equip_weapons_id"]==0:reason="no_original_weapon_pack"
        if reason:excluded.append(dict(template_id=n["id"],reason=reason));continue
        if type(n["equip_weapons_id"]) is not int or n["equip_weapons_id"]<0 or w["equip_weapons_id"]!=n["equip_weapons_id"] or w["pack_id"]!=n["equip_weapons_id"] or type(w["mainhand_id"]) is not int:
            raise ValueError("Missing original equipment row is not an empty hand")
        if w["mainhand_id"]!=0:
            excluded.append(dict(template_id=n["id"],reason="original_mainhand_not_empty"));continue
        if any(w[k] is not None for k in ("weapon_id","item_id","holdable_id","resolved_holdable_id","min_range","max_range")):
            raise ValueError("Explicit empty mainhand cannot carry a fabricated weapon join")
        pid=n["npc_posture_set_id"];ps=sets.get(pid);poses=postures.get(pid)
        if ps is None or poses is None or ps.get("id")!=pid:
            excluded.append(dict(template_id=n["id"],reason="missing_original_posture_join"));continue
        if ps.get("quest_anim_action_id")!=0 or len(poses)!=1:
            excluded.append(dict(template_id=n["id"],reason="quest_or_multiple_original_postures"));continue
        pose=poses[0]
        if set(ps)!={"id","name","quest_anim_action_id","comment"} or set(pose)!={"id","npc_posture_set_id","anim_action_id","talk_anim","start_tod_time"} or any(type(v) is not (str if k in ("name","comment") else int) for k,v in ps.items()) or type(pose["id"]) is not int or pose["id"]<=0 or type(pose["npc_posture_set_id"]) is not int:
            raise ValueError("Unknown original posture shape")
        if pose["npc_posture_set_id"]!=pid or type(pose["anim_action_id"]) is not int or not 0<pose["anim_action_id"]<=0xffffffff or not isinstance(pose["talk_anim"],str):
            raise ValueError("Unresolved original default posture")
        if type(pose["start_tod_time"]) is not int or pose["start_tod_time"]!=0:
            excluded.append(dict(template_id=n["id"],reason="time_varying_original_posture"));continue
        selected.append(dict(template_id=n["id"],model_id=n["model_id"],ai_file_id=15,ai_param_id=0,base_skill_id=2,aggressive=False,
            base_skill_strafe=True,base_skill_delay_bits=0,activate_ai_always=False,ai_client_param_id=0,level=n["level"],faction_id=n["faction_id"],
            weapon_pack_id=n["equip_weapons_id"],mainhand_item_id=0,holdable_id=0,posture_set_id=pid,default_anim_action_id=pose["anim_action_id"],
            talk_anim=pose["talk_anim"],so_state="",source_row_sha256=_row_sha(n)))
        selected_rows.append(n);selected_weapons.append(w);selected_sets[pid]=ps;selected_poses[pid]=poses
    if not selected or len(selected)>1024:raise ValueError("Bounded nonempty defined-posture/fist3 cohort required")
    excluded_counts={}
    for row in excluded:excluded_counts[row["reason"]]=excluded_counts.get(row["reason"],0)+1
    return dict(schema_version=1,scope="aa10-shared-hold-position-defined-fist3-v1",templates=selected,parameters=[],idle_skills=[],additional_skills=[],
        idle_contract=dict(continuous_stick=False,saves_idle_direction=True,return_spawn_position_when_absent=True,return_threshold_metres=3,update_timeout_seconds=2,idle_use_skill_flags=4,idle_allow_base=False),
        provenance=dict(source_role="authoritative_full_r575",source_sqlite_sha256=SOURCE_SHA256,source_sqlite_bytes=SOURCE_BYTES,
            decoder_sha256=_decoder_sha(),decoder_source_normalization="utf8-lf",npc_query=HOLD_DEFINED_FIST3_QUERY,npc_rows=selected_rows,
            parameter_query=PARAM_QUERY,parameter_query_parameters=[0],skill_query="SELECT DISTINCT owner_id FROM np_skills ORDER BY owner_id",
            empty_NpSkills_positively_checked=True,equipment_query=ARMED_BASIC4_QUERY,equipment_rows=selected_weapons,
            Basic2=basic,fist_query=FIST_BASIC3_QUERY,fist=fist,posture_sets=[selected_sets[k] for k in sorted(selected_sets)],
            postures=[r for k in sorted(selected_poses) for r in selected_poses[k]],models=[models[k] for k in sorted(models)],actors=[actors[k] for k in sorted(actors)],
            excluded_reason_counts=excluded_counts,excluded_templates=[row for row in excluded if row["reason"]!="outside_closed_core"],native_server_sha256="8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a",
            native_posture_lookup_rva="0xaf0af0",native_default_selection_rva="0xb3440",native_default_posture_rva="0xb34d0",
            character_bytecode_sha256="2693f4c0044a7631f27e7cd1deb8b57cf59146591af27618c1e46a4c800cc9cd",
            behavior_bytecode_sha256="640a1e155a47189a3a6d7dc283ecdafeea54ccaf99b1259140c95837be69d481"),
        meaning="Immutable original all-day defined posture plus explicit original empty-mainhand/fist3, models10/11 already qualified. Source coverage only; no placement, collision, World combat, actor or lifecycle admission.")


def compile_hold_defined_fist3_source(source: Path,output: Path) -> dict:
    source,output=source.resolve(),output.resolve();before=source.stat()
    if source==output or before.st_size!=SOURCE_BYTES or _sha(source)!=SOURCE_SHA256:
        raise ValueError("Require preserved pinned authoritative full r575 SQLite")
    with closing(sqlite3.connect(source.as_uri()+"?mode=ro&immutable=1",uri=True)) as c:
        c.execute("PRAGMA query_only=ON");c.row_factory=sqlite3.Row
        if dict(c.execute("SELECT id,name FROM ai_files WHERE id=15").fetchone() or {})!={"id":15,"name":"hold_position"}:
            raise ValueError("Original AI15 mapping changed")
        rows=[dict(r) for r in c.execute(HOLD_DEFINED_FIST3_QUERY)];ids=[r["id"] for r in rows]
        weapons=[dict(r) for r in c.execute(ARMED_BASIC4_QUERY.format(ids=",".join("?" for _ in ids)),ids)]
        sets={r["id"]:dict(r) for r in c.execute("SELECT * FROM npc_posture_sets")};poses={key:[] for key in sets}
        for row in c.execute("SELECT * FROM npc_postures ORDER BY id"):
            if row["npc_posture_set_id"] in poses:poses[row["npc_posture_set_id"]].append(dict(row))
        models={r["id"]:dict(r) for r in c.execute("SELECT id,sub_id,sub_type FROM models WHERE id IN (10,11)")}
        actors={r["id"]:dict(r) for r in c.execute("SELECT * FROM actor_models WHERE id IN (1,2)")}
        document=_hold_defined_fist3_document(rows,[dict(r) for r in c.execute(PARAM_QUERY,(0,))],{r[0] for r in c.execute("SELECT DISTINCT owner_id FROM np_skills")},
            weapons,dict(c.execute(ARMED_BASIC4_SKILL_QUERY).fetchone() or {}),dict(c.execute(FIST_BASIC3_QUERY).fetchone() or {}),sets,poses,models,actors)
    after=source.stat()
    if (after.st_size,after.st_mtime_ns)!=(before.st_size,before.st_mtime_ns):raise ValueError("Original source changed during read-only defined-fist compilation")
    _write_atomic(output,document);return document



# Three original ground model families in the existing179 census. This is source
# coverage only; each placement, body-scaled route and World life stays gated.
GROUND_ROAMING_MODELS = {219: (77, 2.2, 2.2), 312: (120, 1.1, 1.1), 316: (123, .4, .4)}
GROUND_ROAMING_QUERY = "SELECT " + ",".join(HOLD_FIELDS) + " FROM npcs WHERE model_id IN (219,312,316) ORDER BY id"
GROUND_MODELS_QUERY = "SELECT id,sub_id,sub_type FROM models WHERE id IN (219,312,316) ORDER BY id"
GROUND_ACTORS_QUERY = "SELECT * FROM actor_models WHERE id IN (77,120,123) ORDER BY id"
GROUND_STANCES_QUERY = "SELECT * FROM game_stances WHERE actor_model_id IN (77,120,123) AND stance_id=2 ORDER BY actor_model_id,id"


def _ground_solo_roaming_document(npcs, parameters, skill_owners, weapons, basic, fist, models, actors, stances):
    if type(parameters) is not list or parameters != []:
        raise ValueError("Positive absence of original parameter0 required")
    if any(type(basic.get(k)) is not int for k in ("id", "min_range", "max_range", "weapon_slot_for_range_id")) or any(type(fist.get(k)) is not int for k in ("id", "min_range", "max_range")):
        raise ValueError("Typed original Basic2/fist ranges required")
    if [m.get("id") for m in models] != sorted(GROUND_ROAMING_MODELS):
        raise ValueError("Complete original ground model bindings required")
    by_actor = {a.get("id"): a for a in actors}
    if len(by_actor) != len(actors) or set(by_actor) != {v[0] for v in GROUND_ROAMING_MODELS.values()}:
        raise ValueError("Complete unambiguous original ground actors required")
    for m in models:
        actor_id, radius, height = GROUND_ROAMING_MODELS[m["id"]]
        if m != dict(id=m["id"], sub_id=actor_id, sub_type="ActorModel") or type(m["id"]) is not int or type(m["sub_id"]) is not int:
            raise ValueError("Original ground model/actor mapping changed")
        a = by_actor[actor_id]
        expected = dict(radius=radius, height=height, movement_id=0, fly_mode="f", underwater_creature="f", add_box="f", physics_flags=0)
        if any(a.get(k) != v or type(a.get(k)) is not type(v) for k, v in expected.items()):
            raise ValueError("Original simple ground body contract required")
        stance = [q for q in stances if q.get("actor_model_id") == actor_id and q.get("stance_id") == 2]
        if len(stance) != 1 or any(type(stance[0].get(k)) not in (int, float) or not math.isfinite(stance[0][k]) or stance[0][k] <= 0 for k in ("ai_move_speed_walk", "max_speed")):
            raise ValueError("One positive original Walk stance per ground actor required")
    if len(stances) != len(actors):
        raise ValueError("Unknown or duplicate ground stance")
    if any(set(n) != set(HOLD_FIELDS) for n in npcs):
        raise ValueError("Complete original ground NPC fields required")
    core = _solo_roaming_document([{k: n[k] for k in SOLO_FIELDS} for n in npcs], parameters, skill_owners, models=tuple(GROUND_ROAMING_MODELS))
    supported = {n["id"] for n in npcs if type(n["npc_posture_set_id"]) is int and n["npc_posture_set_id"] == 0 and n["so_state"] == "" and
                 type(n["level"]) is int and 1 <= n["level"] <= 127 and type(n["faction_id"]) is int and n["faction_id"] > 0}
    core["templates"] = [n for n in core["templates"] if n["template_id"] in supported]
    ids = {n["template_id"] for n in core["templates"]}
    result = _unarmed_solo_roaming_document(core, basic, [w for w in weapons if w["template_id"] in ids], fist)
    result["scope"] = "aa10-shared-solo-roaming-ground-basic3-v1"
    admitted = {n["template_id"] for n in result["templates"]}
    result["provenance"].update(npc_query=GROUND_ROAMING_QUERY, npc_rows=[n for n in npcs if n["id"] in admitted],
        ground_motion=dict(model_query=GROUND_MODELS_QUERY, models=models, actor_query=GROUND_ACTORS_QUERY, actors=actors,
            stance_query=GROUND_STANCES_QUERY, stances=stances, wire_stance=1, scope="Original ground Walk body data only; no placement or navigation clearance"))
    result["meaning"] = "Original passive ground bear/boar/fox, no parameters/NpSkills/posture, explicit empty mainhand and fist3. Source membership is not actor, geometry, combat or lifecycle acceptance."
    return result


def compile_ground_solo_roaming_source(source: Path, output: Path) -> dict:
    source, output = source.resolve(strict=True), output.resolve()
    before = source.stat()
    if source == output or before.st_size != SOURCE_BYTES or _sha(source) != SOURCE_SHA256:
        raise ValueError("Require preserved pinned authoritative full r575 SQLite")
    with closing(sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True)) as c:
        c.execute("PRAGMA query_only=ON"); c.row_factory = sqlite3.Row
        if dict(c.execute("SELECT id,name FROM ai_files WHERE id=13").fetchone() or {}) != {"id":13, "name":"roaming"}:
            raise ValueError("Original roaming script mapping changed")
        rows = [dict(n) for n in c.execute(GROUND_ROAMING_QUERY)]
        ids = [n["id"] for n in rows]
        weapons = [dict(w) for w in c.execute(ARMED_BASIC4_QUERY.format(ids=",".join("?" for _ in ids)), ids)]
        result = _ground_solo_roaming_document(rows, [dict(p) for p in c.execute(PARAM_QUERY, (0,))],
            {s[0] for s in c.execute("SELECT DISTINCT owner_id FROM np_skills ORDER BY owner_id")}, weapons,
            dict(c.execute(ARMED_BASIC4_SKILL_QUERY).fetchone() or {}), dict(c.execute(FIST_BASIC3_QUERY).fetchone() or {}),
            [dict(m) for m in c.execute(GROUND_MODELS_QUERY)], [dict(a) for a in c.execute(GROUND_ACTORS_QUERY)], [dict(q) for q in c.execute(GROUND_STANCES_QUERY)])
    after = source.stat()
    if (after.st_size, after.st_mtime_ns) != (before.st_size, before.st_mtime_ns):
        raise ValueError("Original source changed during read-only ground compilation")
    _write_atomic(output, result)
    return result


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--npc-id", type=int)
    parser.add_argument("--profile", choices=("solo-roaming-ground-basic3-v1", "ai27-sequence-v1", "roaming3497-idle-v1", "solo-roaming-model10-v1", "solo-roaming-basic4-v1", "solo-roaming-basic3-v1", "aggressive-solo-roaming-basic4-v1", "hold-position3484-v1", "hold-position-defined-fist3-v1", "hold-position-basic4-v1", "hold-position-basic4-priest-v1", "hold-position-basic4-crossarm-v1", "hold-position-no-posture3597-v1", "hold-position-no-posture10584-v1"), default="ai27-sequence-v1")
    args = parser.parse_args()
    try:
        if args.profile == "solo-roaming-ground-basic3-v1":
            if args.npc_id is not None:raise ValueError("Shared ground source does not select a single NPC")
            document = compile_ground_solo_roaming_source(args.source, args.output)
        elif args.profile == "hold-position-defined-fist3-v1":
            if args.npc_id is not None:raise ValueError("Shared defined-fist source does not select a single NPC")
            document=compile_hold_defined_fist3_source(args.source,args.output)
        elif args.profile in ("hold-position-no-posture3597-v1","hold-position-no-posture10584-v1"):
            if args.npc_id is not None:
                raise ValueError("The no-posture profile selects only its exact original source")
            document = compile_hold_no_posture_source(args.source, args.output,10584 if args.profile == "hold-position-no-posture10584-v1" else 3597)
        elif args.profile == "hold-position-basic4-crossarm-v1":
            if args.npc_id!=7669:parser.error("crossarm source requires explicit --npc-id7669")
            document=compile_hold_crossarm_source(args.source,args.output)
        elif args.profile == "hold-position-basic4-priest-v1":
            if args.npc_id != 502:
                parser.error("four-template priest source requires explicit --npc-id502")
            document = compile_hold_priest_source(args.source,args.output)
        elif args.profile == "hold-position-basic4-v1":
            if args.npc_id is not None:
                raise ValueError("Shared hold profile does not select --npc-id")
            document = compile_hold_basic4_source(args.source, args.output)
        elif args.profile == "hold-position3484-v1":
            document = compile_hold_position_source(args.source, args.output, 3484 if args.npc_id is None else args.npc_id)
        elif args.profile in ("solo-roaming-model10-v1", "solo-roaming-basic4-v1", "solo-roaming-basic3-v1", "aggressive-solo-roaming-basic4-v1"):
            if args.npc_id is not None:
                raise ValueError("Shared cohort compilation does not select a single --npc-id")
            document = compile_solo_roaming_cohort(args.source, args.output,
                armed_basic4=args.profile in ("solo-roaming-basic4-v1", "aggressive-solo-roaming-basic4-v1"),
                unarmed_basic3=args.profile == "solo-roaming-basic3-v1", aggressive=args.profile == "aggressive-solo-roaming-basic4-v1")
        else:
            compile_source = compile_roaming_idle if args.profile == "roaming3497-idle-v1" else compile_ai_skill_lists
            document = compile_source(args.source, args.output, 8172 if args.npc_id is None else args.npc_id)
    except (OSError, ValueError, sqlite3.Error) as failure:
        parser.exit(2, str(failure) + "\n")
    print(json.dumps({"output": str(args.output), "sha256": _sha(args.output),
                      "templates": len(document["templates"]), "parameters": len(document["parameters"])}))
    return 0


if __name__ == "__main__":
    sys.exit(main())
