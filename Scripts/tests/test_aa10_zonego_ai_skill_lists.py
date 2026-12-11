"""The actual raw1087 grammar and fail-closed compiler boundaries; no Lua runtime."""
import hashlib
import copy
import importlib.util
import json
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


SKILL_ROWS = [{'id': 20276,
  'min_range': 10,
  'max_range': 20,
  'target_angle': 360,
  'weapon_slot_for_angle_id': -1,
  'weapon_slot_for_range_id': -1,
  'valid_height': 5.0,
  'valid_height_edge_to_edge': 't',
  'check_obstacle': 't',
  'check_terrain': 'f',
  'front_angle': 0},
 {'id': 39547,
  'min_range': 0,
  'max_range': 4,
  'target_angle': 360,
  'weapon_slot_for_angle_id': -1,
  'weapon_slot_for_range_id': -1,
  'valid_height': 2.0,
  'valid_height_edge_to_edge': 't',
  'check_obstacle': 't',
  'check_terrain': 'f',
  'front_angle': 0},
 {'id': 39549,
  'min_range': 0,
  'max_range': 4,
  'target_angle': 360,
  'weapon_slot_for_angle_id': -1,
  'weapon_slot_for_range_id': -1,
  'valid_height': 2.0,
  'valid_height_edge_to_edge': 't',
  'check_obstacle': 't',
  'check_terrain': 'f',
  'front_angle': 0},
 {'id': 39552,
  'min_range': 0,
  'max_range': 11,
  'target_angle': 360,
  'weapon_slot_for_angle_id': -1,
  'weapon_slot_for_range_id': -1,
  'valid_height': 5.0,
  'valid_height_edge_to_edge': 't',
  'check_obstacle': 't',
  'check_terrain': 'f',
  'front_angle': 0}]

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
        first = compiler._document([NPC], [param], SKILL_ROWS)
        second = compiler._document([dict(reversed(list(NPC.items())))], [dict(reversed(list(param.items())))], list(reversed(SKILL_ROWS)))
        self.assertEqual(compiler._json(first), compiler._json(second))
        self.assertEqual(len(first["templates"]), 1)
        self.assertEqual(len(first["parameters"]), 1)
        self.assertEqual(first["templates"][0]["ai_param_id"], first["parameters"][0]["id"])
        self.assertEqual(first["parameters"][0]["phase_change_type"], 0)
        self.assertEqual(first["provenance"]["lua_default_sha256"], compiler.DEFAULT_LUA_SHA256)
        self.assertEqual(first["schema_version"], 3)
        self.assertEqual(first["caller_profile"], {
            "pipe": "phase_base", "operation": "useskill", "blocking": True, "flags": 7,
            "lua_sha256": "b589c94281edcdce77dbd6057f7d5f7d019878ed40e50c79c9cdcd65b6be908f",
            "action_module_sha256": compiler.CONSTANTS_MODULE_SHA256,
            "ai_module_sha256": "a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921"})
        for npc, parameter in [({**NPC, "ai_file_id": 28}, param), ({**NPC, "id": 8173}, param),
                               (NPC, {**param, "ai_param": MINIMAL}), (NPC, {**param, "id": 1088})]:
            with self.subTest(npc=npc, parameter_id=parameter["id"]):
                with self.assertRaises(ValueError):
                    compiler._document([npc], [parameter], SKILL_ROWS)

    def test_decoder_source_hash_is_stable_across_git_line_endings(self):
        with mock.patch.object(Path, "read_bytes", return_value=b"source\nsecond\n"):
            lf = compiler._decoder_sha()
        with mock.patch.object(Path, "read_bytes", return_value=b"source\r\nsecond\r\n"):
            crlf = compiler._decoder_sha()
        self.assertEqual(lf, crlf)
        self.assertEqual(lf, compiler.hashlib.sha256(b"source\nsecond\n").hexdigest())
        doc = compiler._document([NPC], [{"id": 1087, "ai_param": RAW}], SKILL_ROWS)
        self.assertEqual(doc["provenance"]["decoder_source_normalization"], "utf8-lf")

    def test_shared_geometry_preserves_native_fields_and_requires_complete_rows(self):
        doc = compiler._document([NPC], [{"id": 1087, "ai_param": RAW}], SKILL_ROWS)
        rows = doc["skill_geometry"]
        self.assertEqual([r["skill_type"] for r in rows], [20276, 39547, 39549, 39552])
        self.assertEqual([r["valid_height_word"] for r in rows], [0x40a00000, 0x40000000, 0x40000000, 0x40a00000])
        self.assertTrue(all(r["height_edge_to_edge"] and r["check_obstacle"] and not r["check_terrain"] for r in rows))
        self.assertTrue(all(r["target_angle"] == 360 and r["weapon_range_slot"] == -1 and r["weapon_angle_slot"] == -1 for r in rows))
        variants = [SKILL_ROWS[:-1], SKILL_ROWS + SKILL_ROWS[:1],
            [{**r, "valid_height": float("nan")} for r in SKILL_ROWS],
            [{**r, "check_terrain": None} for r in SKILL_ROWS],
            [{k: v for k, v in r.items() if k != "valid_height_edge_to_edge"} for r in SKILL_ROWS],
            [{**r, "invented": 0} for r in SKILL_ROWS]]
        for bad in variants:
            with self.subTest(rows=bad):
                with self.assertRaises(ValueError):
                    compiler._document([NPC], [{"id": 1087, "ai_param": RAW}], bad)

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



class RoamingIdleSourceTests(unittest.TestCase):
    def test_original_empty_idle_is_explicit_and_base_skill_stays_separate(self):
        npc = {"id": 3497, "model_id": 10, "ai_file_id": 13, "npc_ai_param_id": 0,
               "aggression": "f", "base_skill_id": 2, "ai_file_name": "roaming"}
        doc = compiler._roaming_idle_document([npc], [], [])
        self.assertEqual(doc["idle_skills"], [])
        self.assertEqual(doc["roaming_distances"], [1, 6])
        self.assertEqual(doc["caller_profile"]["flags"], 4)
        self.assertFalse(doc["caller_profile"]["allow_base"])
        self.assertEqual(doc["templates"][0]["source_row_sha256"], compiler._row_sha(npc))
        self.assertEqual(npc["base_skill_id"], 2)
        for changes in [{"id": 8172}, {"model_id": 11}, {"aggression": "t"},
                        {"ai_file_id": 15}, {"npc_ai_param_id": 1}, {"extra": 0}]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                compiler._roaming_idle_document([{**npc, **changes}], [], [])
        for parameters, skills in [([{"id": 0, "ai_param": ""}], []),
                                   ([], [{"owner_id": 3497, "skill_use_condition_id": 1}])]:
            with self.assertRaises(ValueError):
                compiler._roaming_idle_document([npc], parameters, skills)

    def test_idle_wrong_source_is_atomic_and_legacy_mapping_is_not_reinterpreted(self):
        with tempfile.TemporaryDirectory() as directory:
            source = Path(directory) / "wrong.sqlite3"
            source.write_bytes(b"wrong source")
            output = Path(directory) / "idle.json"
            output.write_bytes(b"prior")
            with self.assertRaises(ValueError):
                compiler.compile_roaming_idle(source, output)
            with self.assertRaises(ValueError):
                compiler.compile_roaming_idle(source, output, 8172)
            self.assertEqual(output.read_bytes(), b"prior")
            self.assertEqual(source.read_bytes(), b"wrong source")


class SharedSoloRoamingSourceTests(unittest.TestCase):
    def row(self, identity=3626):
        return dict(id=identity, model_id=10, ai_file_id=13, npc_ai_param_id=0, base_skill_id=2,
                    aggression="f", base_skill_strafe="t", base_skill_delay=0.0, activate_ai_always="f", npc_ai_client_param_id=0)

    def test_source_cohort_excludes_real_additional_skills_and_retains_source_order(self):
        rows=[self.row(3497),self.row(3626),self.row(3700)]
        doc=compiler._solo_roaming_document(rows,[],{3700})
        self.assertEqual([r["template_id"] for r in doc["templates"]],[3497,3626])
        self.assertEqual(doc["provenance"]["excluded_nonempty_skill_owners"],[3700])
        self.assertEqual(doc["templates"][1]["source_row_sha256"],compiler._row_sha(rows[1]))
        self.assertEqual(doc["parameters"],[])
        self.assertEqual(doc["additional_skills"],[])
        self.assertEqual(doc["idle_skills"],[])
        self.assertFalse(doc["caller_profile"]["allow_base"])
        with self.assertRaises(ValueError): compiler._solo_roaming_document(rows[::-1],[],set())
        with self.assertRaises(ValueError): compiler._solo_roaming_document(rows,[{"id":0}],set())
        with self.assertRaises(ValueError): compiler._solo_roaming_document([rows[0],rows[0]],[],set())

    def test_unknown_or_incompatible_fields_never_become_empty_default_profile(self):
        for change in [{"npc_ai_param_id":None},{"npc_ai_param_id":False},{"npc_ai_client_param_id":False},
                       {"base_skill_strafe":None},{"base_skill_delay":-0.0},{"aggression":"t"},{"model_id":11},
                       {"activate_ai_always":"t"},{"base_skill_id":3}]:
            with self.subTest(change=change),self.assertRaises(ValueError):
                compiler._solo_roaming_document([{**self.row(),**change}],[],set())
        with self.assertRaises(ValueError): compiler._solo_roaming_document([self.row()],[],{3626})
        with self.assertRaises(ValueError): compiler._solo_roaming_document([{**self.row(),"unknown":0}],[],set())

    def test_wrong_database_cannot_publish_a_shared_cohort(self):
        with tempfile.TemporaryDirectory() as directory:
            source=Path(directory)/"unknown.sqlite3";source.write_bytes(b"not pinned")
            output=Path(directory)/"cohort.json";output.write_bytes(b"keep")
            with self.assertRaises(ValueError):compiler.compile_solo_roaming_cohort(source,output)
            self.assertEqual(output.read_bytes(),b"keep")

class AggressiveSoloRoamingSourceTests(unittest.TestCase):
    def test_original_aggression_and_skill_ownership_keep_cohorts_disjoint(self):
        row = SharedSoloRoamingSourceTests().row
        rows = [{**row(3486), "aggression": "t"}, row(3497), {**row(3700), "aggression": "t"}]
        aggressive = compiler._solo_roaming_document(rows, [], {3700}, aggressive=True)
        passive = compiler._solo_roaming_document(rows, [], {3700})
        self.assertEqual([r["template_id"] for r in aggressive["templates"]], [3486])
        self.assertEqual([r["template_id"] for r in passive["templates"]], [3497])
        self.assertIs(aggressive["templates"][0]["aggressive"], True)
        self.assertEqual(aggressive["templates"][0]["source_row_sha256"], compiler._row_sha(rows[0]))
        self.assertEqual(aggressive["provenance"]["excluded_nonempty_skill_owners"], [3700])

    def test_aggression_does_not_default_unknown_flags_or_parameters(self):
        row = {**SharedSoloRoamingSourceTests().row(3486), "aggression": "t"}
        for change in ({"aggression": None}, {"aggression": True}, {"npc_ai_param_id": 1},
                       {"npc_ai_client_param_id": None}, {"base_skill_delay": -0.0}, {"activate_ai_always": "t"}):
            with self.subTest(change=change), self.assertRaises(ValueError):
                compiler._solo_roaming_document([{**row, **change}], [], set(), aggressive=True)
        with self.assertRaises(ValueError):
            compiler._solo_roaming_document([row], [], set(), aggressive=1)

    def test_unsupported_aggressive_combat_band_cannot_replace_prior_artifact(self):
        with tempfile.TemporaryDirectory() as directory:
            source = Path(directory) / "not-read.sqlite3"
            output = Path(directory) / "source.json"
            output.write_bytes(b"preserved")
            for options in ({}, {"unarmed_basic3": True}, {"armed_basic4": True, "unarmed_basic3": True}):
                with self.subTest(options=options), self.assertRaises(ValueError):
                    compiler.compile_solo_roaming_cohort(source, output, aggressive=True, **options)
            self.assertEqual(output.read_bytes(), b"preserved")


class ArmedSoloRoamingSourceTests(unittest.TestCase):
    def fixture(self):
        original = SharedSoloRoamingSourceTests()
        doc = compiler._solo_roaming_document([original.row(1599), original.row(3626)], [], set())
        skill = {"id": 2, "min_range": 0, "max_range": 25, "weapon_slot_for_range_id": 15}
        armed = dict(template_id=1599,equip_weapons_id=138,pack_id=138,mainhand_id=13881,
                     weapon_id=1756,item_id=13881,holdable_id=12,resolved_holdable_id=12,min_range=0,max_range=4)
        empty = dict(template_id=3626,equip_weapons_id=130,pack_id=130,mainhand_id=0,
                     weapon_id=None,item_id=None,holdable_id=None,resolved_holdable_id=None,min_range=None,max_range=None)
        return doc, skill, [armed, empty]

    def test_explicit_original_weapon_subset_does_not_grant_unarmed_fallback(self):
        doc, skill, rows = self.fixture()
        result = compiler._armed_solo_roaming_document(doc, skill, rows)
        self.assertEqual([r["template_id"] for r in result["templates"]], [1599])
        self.assertEqual(result["provenance"]["armed_basic4"]["source_rows"], [rows[0]])
        self.assertEqual(len(doc["templates"]), 2)
        self.assertEqual(result["templates"][0]["source_row_sha256"], doc["templates"][0]["source_row_sha256"])
        rows[0]["max_range"] = 3
        with self.assertRaises(ValueError): compiler._armed_solo_roaming_document(doc, skill, rows)

    def test_missing_joins_unknown_range_or_changed_skill_are_not_an_empty_hand(self):
        for change in [{"pack_id":None},{"mainhand_id":None},{"weapon_id":None},{"resolved_holdable_id":None},
                       {"item_id":2674},{"min_range":None},{"max_range":float("nan")}]:
            doc, skill, rows = self.fixture(); rows[0].update(change)
            with self.subTest(change=change), self.assertRaises(ValueError):
                compiler._armed_solo_roaming_document(doc, skill, rows)
        doc, skill, rows = self.fixture()
        with self.assertRaises(ValueError): compiler._armed_solo_roaming_document(doc, {**skill,"weapon_slot_for_range_id":0}, rows)
        with self.assertRaises(ValueError): compiler._armed_solo_roaming_document(doc, skill, rows[::-1])
        with self.assertRaises(ValueError): compiler._armed_solo_roaming_document(doc, skill, [rows[0],rows[0]])


class UnarmedSoloRoamingSourceTests(unittest.TestCase):
    def test_explicit_empty_pack_uses_original_fist_without_widening_armed_or_idle(self):
        doc, skill, rows = ArmedSoloRoamingSourceTests().fixture()
        fist = {"id": 0, "name": "fist", "min_range": 0, "max_range": 3}
        result = compiler._unarmed_solo_roaming_document(doc, skill, rows, fist)
        self.assertEqual([r["template_id"] for r in result["templates"]], [3626])
        self.assertEqual(result["provenance"]["unarmed_basic3"]["source_rows"], [rows[1]])
        self.assertEqual(result["provenance"]["unarmed_basic3"]["fist"], fist)
        self.assertEqual(len(doc["templates"]), 2)
        self.assertEqual([r["template_id"] for r in compiler._armed_solo_roaming_document(doc, skill, rows)["templates"]], [1599])
        # A missing pack remains excluded even when another valid source exists.
        rows[0].update(equip_weapons_id=None, pack_id=None)
        result = compiler._unarmed_solo_roaming_document(doc, skill, rows, fist)
        self.assertEqual(result["provenance"]["unarmed_basic3"]["excluded_templates"],
                         [{"template_id":1599,"reason":"no_original_weapon_pack"}])

    def test_unknown_pack_hand_or_fist_cannot_manufacture_an_unarmed_source(self):
        fist = {"id": 0, "name": "fist", "min_range": 0, "max_range": 3}
        for change in [{"pack_id":None},{"mainhand_id":None},{"mainhand_id":-1},
                       {"item_id":1},{"holdable_id":0},{"weapon_id":1},{"max_range":3}]:
            doc, skill, rows = ArmedSoloRoamingSourceTests().fixture(); rows[1].update(change)
            with self.subTest(change=change), self.assertRaises(ValueError):
                compiler._unarmed_solo_roaming_document(doc, skill, rows, fist)
        for change in [{"id":1},{"name":"unknown"},{"min_range":None},{"max_range":4}]:
            doc, skill, rows = ArmedSoloRoamingSourceTests().fixture()
            with self.subTest(fist=change), self.assertRaises(ValueError):
                compiler._unarmed_solo_roaming_document(doc, skill, rows, {**fist, **change})
        doc, skill, rows = ArmedSoloRoamingSourceTests().fixture()
        with self.assertRaises(ValueError):
            compiler._unarmed_solo_roaming_document(doc,{**skill,"weapon_slot_for_range_id":0},rows,fist)
        with self.assertRaises(ValueError):
            compiler._unarmed_solo_roaming_document(doc,skill,rows[::-1],fist)


class HoldPositionSourceTests(unittest.TestCase):
    def fixture(self):
        fixture = SCRIPT.parent.parent / "AAEmu.ZoneGo/internal/entity/testdata/hold-position3484-source.v1.json"
        original = json.loads(fixture.read_text(encoding="utf-8"))
        provenance = original["provenance"]
        npc = dict(zip(compiler.SOLO_FIELDS, (3484, 10, 15, 0, 2, "f", "t", 0.0, "f", 0)))
        npc.update(level=5, faction_id=115, equip_weapons_id=39, npc_posture_set_id=49, so_state="")
        return [npc, [], [], provenance["equipment_rows"], provenance["Basic2"],
                provenance["posture_set"], provenance["postures"]]

    def test_original_ai15_keeps_posture_direction_and_empty_idle_without_runtime_permission(self):
        args = self.fixture()
        doc = compiler._hold_position_document(*args)
        self.assertEqual(doc["templates"][0]["ai_file_id"], 15)
        self.assertEqual(doc["templates"][0]["default_anim_action_id"], 75)
        self.assertEqual(doc["idle_contract"], {"continuous_stick": False, "saves_idle_direction": True,
            "return_spawn_position_when_absent": True, "return_threshold_metres": 3,
            "update_timeout_seconds": 2, "idle_use_skill_flags": 4, "idle_allow_base": False})
        self.assertEqual(doc["parameters"], [])
        self.assertEqual(doc["idle_skills"], [])
        self.assertIn("not runtime admission", doc["meaning"])
        self.assertEqual(doc["provenance"]["equipment_rows"][0]["weapon_id"], 388)
        self.assertEqual(compiler._json(doc), compiler._json(compiler._hold_position_document(*copy.deepcopy(args))))

    def test_hold_position_cannot_drop_posture_or_invent_missing_source_defaults(self):
        mutations = [lambda a: a[1].append({"id": 0}), lambda a: a[2].append({"skill_id": 2}),
            lambda a: a[0].update(ai_file_id=13), lambda a: a[0].update(npc_posture_set_id=0),
            lambda a: a[0].update(npc_ai_param_id=False), lambda a: a[0].update(base_skill_delay=-0.0),
            lambda a: a[0].pop("so_state"), lambda a: a[0].update(so_state=None),
            lambda a: a[3][0].update(weapon_id=389), lambda a: a[3][0].update(mainhand_id=0),
            lambda a: a[3][0].update(min_range=False), lambda a: a[3][0].pop("pack_id"),
            lambda a: a[4].update(weapon_slot_for_range_id=0), lambda a: a[4].update(min_range=False),
            lambda a: a[5].update(name="standing"), lambda a: a[5].update(quest_anim_action_id=False),
            lambda a: a[6].clear(), lambda a: a[6].append(dict(a[6][0])),
            lambda a: a[6][0].update(anim_action_id=0), lambda a: a[6][0].update(start_tod_time=False)]
        for i, mutate in enumerate(mutations):
            args = self.fixture()
            mutate(args)
            with self.subTest(mutation=i), self.assertRaises(ValueError):
                compiler._hold_position_document(*args)


class SharedHoldBasic4SourceTests(unittest.TestCase):
    def fixture(self):
        path = SCRIPT.parent.parent / "AAEmu.ZoneGo/internal/entity/testdata/hold-position-basic4-source.v1.json"
        d = json.loads(path.read_text(encoding="utf-8")); p = d["provenance"]
        sets = {r["id"]: r for r in p["posture_sets"]}
        poses = {i: [r for r in p["postures"] if r["npc_posture_set_id"] == i] for i in sets}
        return [p["npc_rows"], [], {i: [] for i in compiler.HOLD_BASIC4_IDS}, p["equipment_rows"], p["Basic2"], sets, poses]

    def test_shared_original_rows_keep_each_posture_and_source_identity(self):
        args = self.fixture(); d = compiler._hold_basic4_document(*args)
        self.assertEqual([(r["template_id"], r["default_anim_action_id"], r["mainhand_item_id"]) for r in d["templates"]],
                         [(3484, 75, 1830), (3529, 69, 2674), (7651, 70, 2674)])
        self.assertEqual(compiler._json(d), compiler._json(compiler._hold_basic4_document(*copy.deepcopy(args))))
        self.assertEqual(d["idle_contract"]["update_timeout_seconds"], 2)
        self.assertEqual(d["parameters"], [])
        self.assertIn("not runtime admission", d["meaning"])

    def test_missing_or_changed_shared_source_never_supplies_defaults(self):
        changes = [lambda a: a[0][1].update(model_id=11), lambda a: a[0][1].update(base_skill_delay=-0.0),
                   lambda a: a[0][2].update(npc_posture_set_id=0), lambda a: a[0][1].update(level=True),
                   lambda a: a[2][3529].append({"skill_id": 2}), lambda a: a[2].pop(7651),
                   lambda a: a[3][1].update(mainhand_id=0), lambda a: a[3][1].update(max_range=3),
                   lambda a: a[5][63].update(quest_anim_action_id=1), lambda a: a[6][53].clear(),
                   lambda a: a[6][63][0].update(anim_action_id=75),
                   lambda a: a[6][63].append(dict(a[6][63][0]))]
        for index, change in enumerate(changes):
            args = self.fixture(); change(args)
            with self.subTest(index=index), self.assertRaises(ValueError):
                compiler._hold_basic4_document(*args)


class HoldNoPostureSourceTests(unittest.TestCase):
    def fixture(self):
        p = SCRIPT.parent.parent / "AAEmu.ZoneGo/internal/entity/testdata/hold-position-no-posture3597-source.v1.json"
        d = json.loads(p.read_text(encoding="utf-8")); v = d["provenance"]
        return [v["npc_rows"][0], [], [], v["equipment_rows"], v["Basic2"], v["posture_sets"], v["postures"], v["fist"]]

    def test_confirmed_absent_source_is_no_action_not_animation_zero(self):
        args = self.fixture(); d = compiler._hold_no_posture_document(*args)
        self.assertEqual(d["templates"][0]["posture_set_id"], 0)
        self.assertEqual(d["templates"][0]["default_anim_action_id"], 0)
        self.assertEqual(d["provenance"]["posture_sets"], [])
        self.assertEqual(d["provenance"]["postures"], [])
        self.assertIn("neither enter nor destructor emits", d["meaning"])
        self.assertEqual(compiler._json(d), compiler._json(compiler._hold_no_posture_document(*copy.deepcopy(args))))

    def test_unknown_or_changed_source_cannot_become_absence(self):
        changes = [lambda a: a[0].pop("npc_posture_set_id"), lambda a: a[0].update(npc_posture_set_id=False),
            lambda a: a[0].update(npc_posture_set_id=49), lambda a: a[0].update(base_skill_delay=-0.0),
            lambda a: a[0].update(so_state=None), lambda a: a[1].append({"id":0}),
            lambda a: a[2].append({"skill_id":2}), lambda a: a[5].append({"id":0}),
            lambda a: a[6].append({"npc_posture_set_id":0,"anim_action_id":75}),
            lambda a: a.__setitem__(5,None), lambda a: a.__setitem__(6,None),
            lambda a: a[3][0].update(mainhand_id=8143), lambda a: a[3][0].update(min_range=False),
            lambda a: a[7].update(max_range=4), lambda a: a[4].update(weapon_slot_for_range_id=0)]
        for index, change in enumerate(changes):
            args = self.fixture(); change(args)
            with self.subTest(index=index), self.assertRaises(ValueError): compiler._hold_no_posture_document(*args)


class HoldArmedNoPostureSourceTests(unittest.TestCase):
    def fixture(self):
        p = SCRIPT.parent.parent / "AAEmu.ZoneGo/internal/entity/testdata/hold-position-no-posture10584-source.v1.json"
        v = json.loads(p.read_text(encoding="utf-8"))["provenance"]
        return [v["npc_rows"][0], [], [], v["equipment_rows"], v["Basic2"], v["posture_sets"], v["postures"], v["fist"]]

    def test_source_none_keeps_its_explicit_weapon_instead_of_fist_fallback(self):
        args = self.fixture(); d = compiler._hold_no_posture_document(*args,10584)
        self.assertEqual(d["scope"], "aa10-original-hold-position-no-posture10584-v1")
        r = d["templates"][0]
        self.assertEqual((r["template_id"],r["level"],r["faction_id"],r["mainhand_item_id"],r["holdable_id"],r["default_anim_action_id"]),(10584,7,115,1830,9,0))
        self.assertEqual(d["provenance"]["equipment_rows"][0]["max_range"],4)
        self.assertEqual(d["provenance"]["postures"],[])
        self.assertEqual(compiler._json(d),compiler._json(compiler._hold_no_posture_document(*copy.deepcopy(args),10584)))

    def test_changed_armed_source_or_absence_evidence_is_rejected(self):
        for change in (lambda a:a[0].update(id=3597),lambda a:a[0].update(level=50),
            lambda a:a[0].update(faction_id=101),lambda a:a[0].update(equip_weapons_id=130),
            lambda a:a[0].pop("npc_posture_set_id"),lambda a:a[0].update(npc_posture_set_id=False),
            lambda a:a[0].update(so_state=None),lambda a:a[0].update(base_skill_delay=-0.0),
            lambda a:a[2].append({"skill_id":2}),lambda a:a[5].append({"id":0}),
            lambda a:a[6].append({"anim_action_id":75}),lambda a:a[3][0].update(mainhand_id=0),
            lambda a:a[3][0].update(holdable_id=0),lambda a:a[3][0].update(weapon_id=None),
            lambda a:a[3][0].update(max_range=3),lambda a:a[3][0].update(min_range=False)):
            args=self.fixture();change(args)
            with self.assertRaises(ValueError):compiler._hold_no_posture_document(*args,10584)
        with self.assertRaises(ValueError):compiler._hold_no_posture_document(*self.fixture(),10585)



class HoldPriestSourceTests(unittest.TestCase):
    def fixture(self):
        p=SCRIPT.parent.parent/"AAEmu.ZoneGo/internal/entity/testdata/hold-position-basic4-priest-source.v1.json"
        v=json.loads(p.read_text(encoding="utf-8"))["provenance"]
        return [v["npc_rows"],[],{i:[] for i in (3484,3529,7651,502)},v["equipment_rows"],v["Basic2"],
            {r["id"]:r for r in v["posture_sets"]},{i:[r for r in v["postures"] if r["npc_posture_set_id"]==i] for i in (49,53,63,209)},v["model"],v["actor"]]

    def test_original_four_share_definition_without_replacing_historical_three(self):
        d=compiler._hold_priest_document(*self.fixture())
        self.assertEqual([r["template_id"] for r in d["templates"]],[3484,3529,7651,502])
        self.assertEqual((d["templates"][-1]["model_id"],d["templates"][-1]["default_anim_action_id"]),(11,213))
        self.assertEqual(compiler._json(d),compiler._json(compiler._hold_priest_document(*self.fixture())))

    def test_unknown_model_weapon_posture_parameter_skill_or_actor_rejected(self):
        for change in (
            lambda a:a[0][-1].update(model_id=10),lambda a:a[0][-1].update(base_skill_delay=-0.0),
            lambda a:a[0][-1].update(aggression="t"),lambda a:a[1].append({"id":0}),lambda a:a[2][502].append({"skill_id":2}),
            lambda a:next(r for r in a[3] if r["template_id"]==502).update(mainhand_id=0),
            lambda a:next(r for r in a[3] if r["template_id"]==502).update(min_range=False),
            lambda a:a[5][209].update(quest_anim_action_id=False),lambda a:a[6][209][0].update(start_tod_time=False),
            lambda a:a[6][209][0].update(anim_action_id=75),lambda a:a[7].update(sub_id=1),
            lambda a:a[8].update(movement_id=False),lambda a:a[8].update(radius=.5),lambda a:a[0].pop(1),
        ):
            a=self.fixture();change(a)
            with self.assertRaises(ValueError):compiler._hold_priest_document(*a)

class HoldCrossarmSourceTests(unittest.TestCase):
    def fixture(self):
        p=SCRIPT.parent.parent/"AAEmu.ZoneGo/internal/entity/testdata/hold-position-basic4-crossarm-source.v1.json"
        v=json.loads(p.read_text(encoding="utf-8"))["provenance"]
        return [v["npc_rows"],[],{i:[] for i in (3484,3529,7651,7669)},v["equipment_rows"],v["Basic2"],
            {r["id"]:r for r in v["posture_sets"]},{i:[r for r in v["postures"] if r["npc_posture_set_id"]==i] for i in (5,49,53,63)}]

    def test_original_crossarm_default50_keeps_separate_quest97_and_shared_legacy_rows(self):
        d=compiler._hold_crossarm_document(*self.fixture())
        self.assertEqual([r["template_id"] for r in d["templates"]],[3484,3529,7651,7669])
        row=d["templates"][-1]
        self.assertEqual((row["level"],row["faction_id"],row["default_anim_action_id"],row["mainhand_item_id"]),(7,115,50,24176))
        self.assertEqual(next(r for r in d["provenance"]["posture_sets"] if r['id']==5)['quest_anim_action_id'],97)
        self.assertEqual(compiler._json(d),compiler._json(compiler._hold_crossarm_document(*self.fixture())))

    def test_unknown_or_changed_fields_skills_weapon_and_default_quest_confusion_rejected(self):
        for change in (lambda a:a[0][-1].update(model_id=11),lambda a:a[0][-1].update(faction_id=1),
            lambda a:a[0][-1].update(base_skill_delay=-0.0),lambda a:a[0][-1].update(aggression="t"),
            lambda a:a[0][-1].update(level=True),lambda a:a[1].append({'id':0}),
            lambda a:a[2][7669].append({'skill_id':2}),
            lambda a:next(r for r in a[3] if r['template_id']==7669).update(mainhand_id=0),
            lambda a:next(r for r in a[3] if r['template_id']==7669).update(max_range=3),
            lambda a:a[5][5].update(quest_anim_action_id=50),lambda a:a[6][5][0].update(anim_action_id=97),
            lambda a:a[6][5][0].update(start_tod_time=False),lambda a:a[6][5].clear()):
            a=self.fixture();change(a)
            with self.assertRaises(ValueError):compiler._hold_crossarm_document(*a)



class HoldDefinedFist3SourceTests(unittest.TestCase):
    def fixture(self):
        p=Path(__file__).parent/'fixtures/aa10_hold_defined_fist3_original.v1.json'
        d=json.loads(p.read_text(encoding='utf-8'))
        self.assertEqual(d['source_sqlite_sha256'],compiler.SOURCE_SHA256)
        poses={r['id']:[] for r in d['posture_sets']}
        for row in d['postures']:poses[row['npc_posture_set_id']].append(row)
        return [d['npc_rows'],[],set(),d['equipment_rows'],d['Basic2'],d['fist'],
            {r['id']:r for r in d['posture_sets']},poses,{r['id']:r for r in d['models']},{r['id']:r for r in d['actors']}]

    def test_original_eight_preserve_posture_talk_and_explicit_empty_source(self):
        a=self.fixture();d=compiler._hold_defined_fist3_document(*a)
        self.assertEqual([r['template_id'] for r in d['templates']],[r['id'] for r in a[0]])
        self.assertEqual(len(d['templates']),8)
        self.assertEqual({r['model_id'] for r in d['templates']},{10,11})
        for row in d['templates']:
            pose=a[7][row['posture_set_id']][0]
            self.assertEqual((row['default_anim_action_id'],row['talk_anim']),(pose['anim_action_id'],pose['talk_anim']))
            self.assertEqual((row['mainhand_item_id'],row['holdable_id']),(0,0))
            self.assertGreater(row['weapon_pack_id'],0)
        self.assertEqual(d['parameters'],[]);self.assertEqual(d['idle_skills'],[]);self.assertEqual(d['additional_skills'],[])

    def test_missing_source_is_not_a_parameter_fist_model_or_equipment_default(self):
        for change in (
            lambda a:a.__setitem__(1,None),lambda a:a[1].append({'id':0}),
            lambda a:a[4].update(min_range=False),lambda a:a[5].update(min_range=False),
            lambda a:a[5].update(max_range=4),lambda a:a[3][0].update(pack_id=None),
            lambda a:a[3][0].update(mainhand_id=None),lambda a:a[8][10].update(sub_id=True),
            lambda a:a[9][1].update(physics_flags=False),lambda a:a[9][2].update(add_box='t'),
            lambda a:a[7][a[0][0]['npc_posture_set_id']][0].update(anim_action_id=True),
        ):
            a=self.fixture();change(a)
            with self.assertRaises(ValueError):compiler._hold_defined_fist3_document(*a)

    def test_unsupported_or_missing_original_variants_are_excluded_without_substitution(self):
        changes=[(lambda a:a[2].add(a[0][0]['id']),'original_NpSkills_present'),
            (lambda a:a[0][0].update(npc_ai_param_id=1),'outside_closed_core'),
            (lambda a:a[3][0].update(mainhand_id=1),'original_mainhand_not_empty'),
            (lambda a:a[6].pop(a[0][0]['npc_posture_set_id']),'missing_original_posture_join'),
            (lambda a:a[7][a[0][0]['npc_posture_set_id']].clear(),'quest_or_multiple_original_postures'),
            (lambda a:a[6][a[0][0]['npc_posture_set_id']].update(quest_anim_action_id=75),'quest_or_multiple_original_postures'),
            (lambda a:a[7][a[0][0]['npc_posture_set_id']][0].update(start_tod_time=12),'time_varying_original_posture')]
        for change,reason in changes:
            a=self.fixture();first=a[0][0]['id'];change(a);d=compiler._hold_defined_fist3_document(*a)
            self.assertNotIn(first,[r['template_id'] for r in d['templates']])
            self.assertEqual(len(d['templates']),7)
            self.assertGreater(d['provenance']['excluded_reason_counts'].get(reason,0),0)

    def test_new_artifact_bound_does_not_widen_legacy_or_partially_replace_output(self):
        d=compiler._hold_defined_fist3_document(*self.fixture());d['meaning']='x'*300000
        with tempfile.TemporaryDirectory() as folder:
            target=Path(folder)/'source.json';compiler._write_atomic(target,d)
            self.assertEqual(json.loads(target.read_text(encoding='utf-8')),d)
            before=target.read_bytes();d['scope']='legacy-unqualified'
            with self.assertRaises(ValueError):compiler._write_atomic(target,d)
            self.assertEqual(target.read_bytes(),before)
            self.assertLess(len(before),512*1024)


class GroundSoloRoamingSourceTests(unittest.TestCase):
    def fixture(self):
        d=json.loads((Path(__file__).parent/'fixtures/aa10_ground_roaming_original.v1.json').read_text(encoding='utf-8'))
        self.assertEqual(d['source_sqlite_sha256'],compiler.SOURCE_SHA256)
        return [d['npc_rows'],d['parameters'],set(d['skill_owners']),d['equipment_rows'],d['Basic2'],d['fist'],d['models'],d['actors'],d['stances']]

    def test_original_bear_boar_fox_preserve_ground_body_and_empty_hand(self):
        a=self.fixture();d=compiler._ground_solo_roaming_document(*a)
        self.assertEqual([(n['template_id'],n['model_id']) for n in d['templates']],[(3475,312),(3492,316),(7648,219)])
        self.assertEqual(d['scope'],'aa10-shared-solo-roaming-ground-basic3-v1')
        self.assertEqual(d['provenance']['ground_motion']['actors'],a[7])
        self.assertEqual(d['provenance']['unarmed_basic3']['fist']['max_range'],3)
        self.assertTrue(all(w['mainhand_id']==0 and w['equip_weapons_id']==130 for w in d['provenance']['unarmed_basic3']['source_rows']))
        self.assertEqual(d['parameters'],[]);self.assertEqual(d['additional_skills'],[])

    def test_missing_body_flight_box_topology_and_unknown_stance_do_not_default(self):
        changes=[lambda a:a.__setitem__(1,None),lambda a:a[1].append({'id':0}),
            lambda a:a[6][0].update(sub_id=True),lambda a:a[6].pop(),lambda a:a[7].pop(),
            lambda a:a[7][0].update(movement_id=2),lambda a:a[7][0].update(fly_mode='t'),
            lambda a:a[7][0].update(underwater_creature='t'),lambda a:a[7][0].update(add_box='t'),
            lambda a:a[7][0].update(radius=.55),lambda a:a[7][0].update(physics_flags=False),
            lambda a:a[8].pop(),lambda a:a[8].append(copy.deepcopy(a[8][0])),
            lambda a:a[8][0].update(ai_move_speed_walk=0),lambda a:a[8][0].update(max_speed=float('nan')),
            lambda a:a[4].update(min_range=False),lambda a:a[5].update(min_range=False)]
        for change in changes:
            a=self.fixture();change(a)
            with self.assertRaises(ValueError):compiler._ground_solo_roaming_document(*a)

    def test_parameters_skills_posture_or_absent_pack_do_not_gain_membership(self):
        for change in [lambda a:a[2].add(3475),
            lambda a:next(n for n in a[0] if n['id']==3475).update(npc_posture_set_id=1),
            lambda a:next(n for n in a[0] if n['id']==3475).update(npc_ai_param_id=1),
            lambda a:next(n for n in a[0] if n['id']==3475).update(aggression='t'),
            lambda a:next(w for w in a[3] if w['template_id']==3475).update(equip_weapons_id=None)]:
            a=self.fixture();change(a);d=compiler._ground_solo_roaming_document(*a)
            self.assertEqual([n['template_id'] for n in d['templates']],[3492,7648])

    def test_untrusted_SQLite_does_not_replace_output(self):
        with tempfile.TemporaryDirectory() as folder:
            source=Path(folder)/'source.sqlite3';source.write_bytes(b'unknown')
            output=Path(folder)/'source.json';output.write_bytes(b'keep')
            with self.assertRaises(ValueError):compiler.compile_ground_solo_roaming_source(source,output)
            self.assertEqual(output.read_bytes(),b'keep')


if __name__ == "__main__":
    unittest.main()
