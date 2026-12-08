"""The actual raw1087 grammar and fail-closed compiler boundaries; no Lua runtime."""
import hashlib
import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest import mock


SCRIPT = Path(__file__).resolve().parents[1] / "BuildAa10ZoneGoAiSkillLists.py"
SPEC = importlib.util.spec_from_file_location("ai_skill_lists", SCRIPT)
compiler = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(compiler)

# Exact original npc_ai_params(1087). UTF-8/CRLF and comments are provenance,
# not executable statements or a test's replacement skill implementation.
RAW = "\r\n".join([
    "aiSkillLists = {", "  {", "    useType = USE_SEQUENCE,", "    dice = 100,",
    "    healthRange = {0, 100},", "", "    skills = {",
    "      { skillType = 20276, delay = 0, strafe = true }, --\ub2f9\uae30\uae30",
    "      { skillType = 39547, delay = 0, strafe = true }, --\uc62c\ub824\uce58\uae30",
    "      { skillType = 39549, delay = 0, strafe = true }, --\uc5f0\uc18d\uacf5\uaca9",
    "    },", "  },", "", "  {", "    useType = USE_SEQUENCE,", "    dice = 100,",
    "    healthRange = {0, 100},", "", "    skills = {",
    "      { skillType = 39552, delay = 0, strafe = true }, --\ub3cc\uaca9",
    "      { skillType = 39547, delay = 0, strafe = true }, --\uc62c\ub824\uce58\uae30",
    "      { skillType = 39549, delay = 0, strafe = true }, --\uc5f0\uc18d\uacf5\uaca9",
    "    },", "  },", "}"])
NPC = {"id": 8172, "ai_file_id": 27, "npc_ai_param_id": 1087, "ai_file_name": "almighty_npc"}
MINIMAL = "aiSkillLists={{useType=USE_SEQUENCE,skills={{skillType=2},{skillType=2}}}}"


class AiSkillListsTests(unittest.TestCase):
    def reject(self, raw):
        with self.assertRaises(compiler.LiteralError):
            compiler.parse_ai_param(raw)

    def test_actual_raw662_has_both_lists_without_collapsing_references(self):
        self.assertEqual(len(RAW.encode("utf-8")), 662)
        self.assertEqual(hashlib.sha256(RAW.encode("utf-8")).hexdigest(), compiler.RAW_SHA256)
        lists = compiler.parse_ai_param(RAW)
        self.assertEqual([[s["skill_type"] for s in x["skills"]] for x in lists],
                         [[20276, 39547, 39549], [39552, 39547, 39549]])
        self.assertEqual([x["use_type"] for x in lists], [1, 1])
        for entry in lists:
            self.assertEqual(entry["dice"], 100)
            self.assertEqual(entry["health_range"], [0.0, 100.0])
            self.assertEqual(entry["present_fields"], ["useType", "dice", "healthRange", "skills"])
            self.assertTrue(all(s["delay"] == 0 and s["strafe"] for s in entry["skills"]))

    def test_absence_is_distinct_from_confirmed_effective_defaults(self):
        entry = compiler.parse_ai_param(MINIMAL)[0]
        self.assertEqual(entry["present_fields"], ["useType", "skills"])
        self.assertEqual(entry["dice"], 100)
        self.assertEqual(entry["health_range"], [0.0, 100.0])
        self.assertEqual(len(entry["skills"]), 2)
        self.assertEqual(entry["skills"][0], {"skill_type": 2, "delay": 0, "strafe": True,
                                            "present_fields": ["skillType"]})
        self.assertEqual(entry["skills"][0], entry["skills"][1])

    def test_native_globals_have_exact_spelling_and_values(self):
        for symbol, value in [("USE_RANDOM", 0), ("USE_SEQUENCE", 1), ("USE_DRAGON_APPROACH1", 2),
                              ("USE_DRAGON_APPROACH2", 3), ("USE_DRAGON_APPROACH3", 4)]:
            with self.subTest(symbol=symbol):
                self.assertEqual(compiler.parse_ai_param(MINIMAL.replace("USE_SEQUENCE", symbol))[0]["use_type"], value)
        for symbol in ["USE_DRAGON_APPROACH_1", "USE_UNKNOWN", "PHASE_TYPE_NONE", "Sequence"]:
            with self.subTest(symbol=symbol):
                self.reject(MINIMAL.replace("USE_SEQUENCE", symbol))

    def test_truncated_code_and_trailing_tokens_never_compile_partially(self):
        for raw in [RAW[:100], RAW[:-1], RAW + " other=1", RAW + ";os.execute('x')",
                    "aiSkillLists=function() return {} end", MINIMAL.replace("skillType=2", "skillType=1+1"),
                    MINIMAL + "\n--[[ unterminated"]:
            with self.subTest(raw=raw[-65:]):
                self.reject(raw)

    def test_duplicate_fields_and_unsupported_features_fail_closed(self):
        for raw in [MINIMAL.replace("useType=USE_SEQUENCE", "useType=USE_SEQUENCE,useType=0"),
                    MINIMAL.replace("skillType=2", "skillType=2,skillType=3", 1),
                    MINIMAL.replace("useType=USE_SEQUENCE", "useType=USE_SEQUENCE,target={128,0}"),
                    MINIMAL.replace("useType=USE_SEQUENCE", "useType=USE_SEQUENCE,timeRange={0,0}"),
                    MINIMAL.replace("useType=USE_SEQUENCE", "useType=USE_SEQUENCE,skillType=2"),
                    MINIMAL.replace("useType=USE_SEQUENCE", "useType=USE_SEQUENCE,unknown=true"),
                    MINIMAL.replace("skillType=2", "skillType=2,strafe=nil", 1),
                    MINIMAL.replace("useType=USE_SEQUENCE", "useType=USE_SEQUENCE,dice=nil"),
                    MINIMAL.replace("useType=USE_SEQUENCE,", ""),
                    "aiSkillLists={ [1]={useType=1,skills={{skillType=2}}} }"]:
            with self.subTest(raw=raw):
                self.reject(raw)

    def test_numeric_and_container_bounds_do_not_round_or_execute(self):
        for raw in [MINIMAL.replace("USE_SEQUENCE", "5"), MINIMAL.replace("USE_SEQUENCE", "1.5"),
                    MINIMAL.replace("skillType=2", "skillType=16777217", 1),
                    MINIMAL.replace("skillType=2", "skillType=2,delay=0.5", 1),
                    MINIMAL.replace("skillType=2", "skillType=2,delay=2147483647", 1),
                    MINIMAL.replace("USE_SEQUENCE", "1e999"),
                    MINIMAL.replace("USE_SEQUENCE", "9" * 100),
                    MINIMAL.replace("useType=USE_SEQUENCE", "useType=1,healthRange={100,0}"),
                    "aiSkillLists={" + ",".join(["{useType=1,skills={{skillType=2}}}"] * 17) + "}",
                    "aiSkillLists=" + "{" * 10 + "1" + "}" * 10,
                    MINIMAL + " --" + "x" * compiler.MAX_RAW_BYTES]:
            with self.subTest(raw=raw[:100]):
                self.reject(raw)
        entry = compiler.parse_ai_param(MINIMAL.replace("skillType=2", "skillType=2,delay=-1,strafe=false", 1))
        self.assertEqual(entry[0]["skills"][0]["delay"], -1)
        self.assertIs(entry[0]["skills"][0]["strafe"], False)

    def test_document_is_deterministic_shared_and_source_qualified(self):
        param = {"id": 1087, "ai_param": RAW}
        first = compiler._document([NPC], [param])
        second = compiler._document([dict(reversed(list(NPC.items())))], [dict(reversed(list(param.items())))])
        self.assertEqual(compiler._json(first), compiler._json(second))
        self.assertEqual(len(first["templates"]), 1)
        self.assertEqual(len(first["parameters"]), 1)
        self.assertEqual(first["templates"][0]["ai_param_id"], first["parameters"][0]["id"])
        self.assertEqual(first["parameters"][0]["phase_change_type"], 0)
        self.assertEqual(first["provenance"]["lua_default_sha256"], compiler.DEFAULT_LUA_SHA256)
        self.assertEqual(first["schema_version"], 2)
        self.assertEqual(first["caller_profile"], {
            "pipe": "phase_base", "operation": "useskill", "blocking": True, "flags": 7,
            "lua_sha256": "b589c94281edcdce77dbd6057f7d5f7d019878ed40e50c79c9cdcd65b6be908f",
            "action_module_sha256": compiler.CONSTANTS_MODULE_SHA256,
            "ai_module_sha256": "a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921"})
        for npc, parameter in [({**NPC, "ai_file_id": 28}, param), ({**NPC, "id": 8173}, param),
                               (NPC, {**param, "ai_param": MINIMAL}), (NPC, {**param, "id": 1088})]:
            with self.subTest(npc=npc, parameter_id=parameter["id"]):
                with self.assertRaises(ValueError):
                    compiler._document([npc], [parameter])

    def test_atomic_failure_and_invalid_source_preserve_prior_artifact(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "ai.json"
            output.write_bytes(b"prior")
            with mock.patch.object(compiler.os, "replace", side_effect=OSError("injected replace failure")):
                with self.assertRaises(OSError):
                    compiler._write_atomic(output, {"valid": True})
            self.assertEqual(output.read_bytes(), b"prior")
            self.assertEqual(list(Path(directory).glob("*.tmp")), [])
            with self.assertRaises(ValueError):
                compiler._write_atomic(output, {"oversize": "x" * compiler.MAX_OUTPUT_BYTES})
            self.assertEqual(output.read_bytes(), b"prior")
            source = Path(directory) / "wrong.sqlite3"
            source.write_bytes(b"not the authoritative database")
            with self.assertRaises(ValueError):
                compiler.compile_ai_skill_lists(source, output)
            self.assertEqual(source.read_bytes(), b"not the authoritative database")
            self.assertEqual(output.read_bytes(), b"prior")
            compiler._write_atomic(output, {"valid": True})
            self.assertEqual(output.read_bytes(), b'{\n  "valid": true\n}\n')


if __name__ == "__main__":
    unittest.main()
