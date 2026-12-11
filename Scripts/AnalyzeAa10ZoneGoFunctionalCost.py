"""Read existing original App/collector evidence; never run or retime actors."""
from pathlib import Path
import argparse
import copy
import datetime as dt
import hashlib
import json
import math
import statistics
import struct
from RunAa10ZoneGoAutonomyProof import hold_defined_fist_descriptors

H = lambda p: hashlib.sha256(p.read_bytes()).hexdigest()


def stamp(value):
    return dt.datetime.fromisoformat(value.replace("Z", "+00:00")).timestamp()


def stats(values):
    return {"samples": len(values), "min": min(values), "median": statistics.median(values), "max": max(values)} if values else {"samples": 0}


def summarize(case, path, plan):
    proof = json.loads((path / "proof.json").read_text(encoding="utf-8"))
    go_input = json.loads((path / "go-proof-input.json").read_text(encoding="utf-8"))
    assert go_input["CLI_ELF_SHA256"] == plan["worker_SHA256"]
    assert all(proof["source_hashes"][key] == value for key, value in plan["current_Csharp_Tool_inputs_SHA256"].items())
    appdir = path / "application-bootstrap"
    app = json.loads((appdir / "application-bootstrap.json").read_text(encoding="utf-8"))
    assert proof["passed"] and proof["exit_code"] == 0 and proof["runtime_metrics"]["measurement_accepted"]
    assert H(path / "method-run-author.py") == plan["method_SHA256"]
    assert app["cleanup_errors"] == [] and app["host_after_stop"]["worker_exit"] == 0
    count = 2 if case.startswith("two") else 1
    assert app["two_zones"] == (count == 2)
    owners = app["zone_owners_before_stop"]
    assert len(owners) == count
    assert {entry["Mapping"]["OwnerZoneId"] for entry in owners} == ({179, 142} if count == 2 else {179})
    if count == 2:
        assert proof["two_original_source_scenes_accepted"]
        assert app["two_zone_composition"]["secondary_Scene_enabled"]
    timeline = app["timeline"]
    assert app["timeline_dropped"] == 0 and timeline[-1]["phase"] == "completed"
    pids = {row["process_id"] for row in timeline}
    assert len(pids) == 1
    canonical = []
    for scope in [""] + (["zone142"] if count == 2 else []):
        directory = appdir / scope
        session = json.loads((directory / "canonical-character-session.json").read_text(encoding="utf-8"))
        combat = json.loads((directory / "canonical-combat-journey.json").read_text(encoding="utf-8"))
        assert session["passed"] and combat["passed"] and combat["manual_NPC_movement_skill_or_HP"] is False
        assert {"chasing", "damage_observed", "returned"} <= set(combat["phases"])
        present = [row for row in combat["World_samples"] if row.get("Player")]
        assert present and any(row["Player"]["Hp"] > 0 for row in present) and any(row["Player"]["Hp"] == 0 for row in present)
        canonical.append({"start": stamp(present[0]["utc"]), "end": stamp(session["canonical_EOF"]["eofUtc"]),
                          "seconds": combat["seconds"], "return_distance_m": combat["returned"]["distance"]})
    windows = {"all-configured-Players-admitted-to-first-EOF": (max(c["start"] for c in canonical), min(c["end"] for c in canonical))}
    managed = {}
    for label in ["metrics-idle-before-Character", "metrics-idle-after-return"]:
        index = next(i for i, entry in enumerate(timeline) if entry["phase"] == label)
        windows[label] = (stamp(timeline[index]["utc"]), stamp(timeline[index + 1]["utc"]))
        memory = timeline[index]["managed_memory"]
        assert not memory["forcing_collection"]
        managed[label] = {key: memory.get(key) for key in ["estimated_managed_bytes_excluding_fragmentation", "cumulative_allocated_bytes_approx", "total_gc_pause_seconds", "collection_counts_before", "collection_counts_after", "collections_changed_during_read", "atomic_snapshot"]}
        managed[label]["last_completed_collection"] = memory["last_completed_collection"]
    output, environment, source = summarize_process_windows(case, path, app, windows, pids)
    return {"case": case, "run": path.name, "source_proof_SHA256": H(path / "proof.json"),
            "raw_metric_SHA256": H(source), "method_SHA256": plan["method_SHA256"], "configured_source_scenes": count,
            "functional_original_journeys": canonical, "windows": output, "Csharp_managed_snapshots": managed, "measured_environment": environment,
            "Go_live_reserved_heap_or_CPU_profile_captured": False, "Native_functional_equivalence": False}



def summarize_process_windows(case, path, app, windows, pids):
    """Existing same-process/read-window rules, reused by population evidence."""
    values = {label: {"roles": {}, "paired": [], "cpu_intervals": {}} for label in windows}
    environment = {}
    previous = {}
    by_sequence = {}
    source = path / "runtime-metrics.jsonl"
    for line in source.open(encoding="utf-8"):
        row = json.loads(line)
        snapshot = row.get("snapshot")
        if not snapshot:
            continue
        environment.setdefault(row["scope"], {"platform": snapshot["platform"],
                                               "clock_ticks_per_second": snapshot["clock"]["clock_ticks_per_second"],
                                               "page_size": snapshot["clock"]["page_size"],
                                               "cpu_max": snapshot["cgroup"].get("cpu.max"),
                                               "memory_max": snapshot["cgroup"].get("memory.max"),
                                               "swap_max": snapshot["cgroup"].get("memory.swap.max"),
                                               "cgroup_version": snapshot["cgroup_version"]})
        # Existing Linux date readings have SECOND precision. Accept the whole
        # uncertainty/read window, using original App UTC from the same OS.
        begin = stamp(snapshot["clock"]["utc"])
        end = stamp(snapshot["clock_end"]["utc"]) + snapshot["clock_end"]["UTC_resolution_seconds"]
        for label, (low, high) in windows.items():
            qualified = low <= begin and end <= high
            current = {}
            for process in snapshot["processes"]:
                if process["role"] not in ("application", "go_worker", "mysql") or not process["identity_valid"]:
                    continue
                role = process["role"]
                if role == "application": assert process["pid"] in pids
                if role == "go_worker": assert process["pid"] == app["worker_pid"]
                key = (label, row["container_id"], role, process["pid"], process["stat_after"]["starttime_ticks"], process["cmd_sha_after"])
                old = previous.get(key)
                previous[key] = (begin, end, qualified)
                if not qualified:
                    continue
                role_values = values[label]["roles"].setdefault(role, {})
                for field in ["RSS_bytes", "PSS_bytes", "private_resident_base_bytes", "private_hugetlb_bytes", "swap_bytes"]:
                    value = process.get(field)
                    assert isinstance(value, (int, float))
                    role_values.setdefault(field, []).append(value)
                if old and old[2]:
                    for field in ["self_CPU_percent_one_core", "self_CPU_percent_one_core_lower_bound_read_window", "self_CPU_percent_one_core_upper_bound_read_window"]:
                        value = process.get(field)
                        if value is not None:
                            role_values.setdefault(field, []).append(value)
                    if process.get("self_CPU_percent_one_core") is not None:
                        duration = process["self_CPU_interval_seconds_boottime"]
                        values[label]["cpu_intervals"].setdefault(role, []).append(
                            (duration, process["self_CPU_percent_one_core"] * duration / 100))
                current[role] = process
            # SDK and MySQL are observed serially. Only sum SAME collector
            # sequence, both wholly within this semantic window. PSS/private
            # resident avoid claiming an RSS sum as host physical memory.
            if qualified and current:
                by_sequence.setdefault((label, row["sequence"]), {})[row["scope"]] = (current, snapshot["cgroup"])
    for (label, sequence), pair in by_sequence.items():
        if set(pair) != {"sdk", "mysql"}:
            continue
        sdk, cg_sdk = pair["sdk"]
        mysql, cg_mysql = pair["mysql"]
        if set(sdk) != {"application", "go_worker"} or set(mysql) != {"mysql"}:
            continue
        processes = list(sdk.values()) + list(mysql.values())
        item = {"sequence": sequence, "three_process_PSS_sum_bytes": sum(p["PSS_bytes"] for p in processes),
                "three_process_private_resident_sum_bytes": sum(p["private_resident_base_bytes"] + p["private_hugetlb_bytes"] for p in processes)}
        if isinstance(cg_sdk.get("memory.current"), int) and isinstance(cg_mysql.get("memory.current"), int):
            item["two_owned_cgroups_memory_current_sum_bytes"] = cg_sdk["memory.current"] + cg_mysql["memory.current"]
        values[label]["paired"].append(item)
    output = {}
    for label, group in values.items():
        assert set(group["roles"]) == {"application", "go_worker", "mysql"}, (case, label, group["roles"].keys())
        roles = {role: {field: stats(data) for field, data in fields.items()} for role, fields in group["roles"].items()}
        for role, intervals in group["cpu_intervals"].items():
            seconds = sum(v[0] for v in intervals)
            cpu = sum(v[1] for v in intervals)
            roles[role]["CPU_interval_weighted"] = {"intervals": len(intervals), "covered_seconds": seconds,
                                                    "process_CPU_seconds": cpu, "percent_one_core": 100 * cpu / seconds}
        assert all(v["RSS_bytes"]["samples"] >= 2 for v in roles.values()), (case, label, "insufficient samples")
        paired = group["paired"]
        assert len(paired) >= 2, (case, label, "insufficient paired windows")
        output[label] = {"UTC_begin": dt.datetime.fromtimestamp(windows[label][0], dt.timezone.utc).isoformat(),
                         "UTC_end": dt.datetime.fromtimestamp(windows[label][1], dt.timezone.utc).isoformat(),
                         "roles": roles, "paired": {field: stats([v[field] for v in paired if field in v]) for field in paired[0] if field != "sequence"}}
    return output, environment, source


def summarize_profile(path):
    """Join opt-in Go runtime samples to existing actual App phase windows."""
    proof = json.loads((path / "proof.json").read_text(encoding="utf-8"))
    diagnostic = proof["Go_runtime_diagnostics"]
    assert diagnostic["enabled"] and diagnostic["passed"]
    count = proof["actual_owner_count"]
    population_mode = bool(proof.get("original_population_accepted"))
    assert count in ((3,) if population_mode else (1, 2))
    # Reuse the authoritative journey/metric checks and identical phase windows.
    report = summarize_population(path) if population_mode else summarize("two-profile" if count == 2 else "one-profile", path, {
        "worker_SHA256": proof["Go_ELF_SHA256"],
        "current_Csharp_Tool_inputs_SHA256": proof["source_hashes"],
        "method_SHA256": H(path / "method-run-author.py"),
    })
    profile_dir = path / "go-runtime-profile"
    for name, identity in diagnostic["files"].items():
        assert H(profile_dir / name) == identity["SHA256"]
    rows = [json.loads(line) for line in (profile_dir / "memory.jsonl").read_text(encoding="utf-8").splitlines()]
    assert rows[0] == diagnostic["metadata"] and rows[0]["forced_gc"] is False
    memory = rows[1:]
    assert len(memory) == diagnostic["memory_samples"]
    fields = ["HeapAlloc", "HeapSys", "HeapInuse", "HeapIdle", "HeapReleased", "StackInuse", "StackSys",
              "Sys", "TotalAlloc", "GCSys", "MSpanSys", "MCacheSys", "OtherSys", "NumGC", "PauseTotalNs"]
    if population_mode:
        fields += ["HeapObjects", "Mallocs", "Frees", "NextGC"]
    result = {}
    for label, window in report["windows"].items():
        low, high = stamp(window["UTC_begin"]), stamp(window["UTC_end"])
        samples = [row for row in memory if low <= stamp(row["utc"]) <= high]
        assert len(samples) >= 2, (path.name, label, "insufficient Go memory samples")
        values = {field: stats([row["memory"][field] for row in samples]) for field in fields}
        values["runtime_Sys_minus_HeapReleased_estimate"] = stats([row["memory"]["Sys"] - row["memory"]["HeapReleased"] for row in samples])
        values["heap_idle_not_released"] = stats([row["memory"]["HeapIdle"] - row["memory"]["HeapReleased"] for row in samples])
        result[label] = {"UTC_begin": window["UTC_begin"], "UTC_end": window["UTC_end"],
                         "Go_runtime_samples": values, "process_metrics": window["roles"]["go_worker"]}
        if population_mode:
            first, last = samples[0], samples[-1]
            seconds = (last["elapsed_ns"] - first["elapsed_ns"]) / 1e9
            assert seconds > 0 and last["memory"]["NumGC"] >= first["memory"]["NumGC"]
            allocated = last["memory"]["TotalAlloc"] - first["memory"]["TotalAlloc"]
            assert allocated >= 0
            result[label]["observed_allocation_interval"] = {
                "UTC_begin": first["utc"], "UTC_end": last["utc"], "seconds": seconds,
                "allocated_bytes": allocated, "allocated_bytes_per_second": allocated / seconds,
                "automatic_GC_cycles": last["memory"]["NumGC"] - first["memory"]["NumGC"],
                "HeapAlloc_begin": first["memory"]["HeapAlloc"], "HeapAlloc_end": last["memory"]["HeapAlloc"],
                "scope": "Cumulative allocation delta between periodic samples inside this phase; not retained bytes per actor."}
    return {"run": path.name, "configured_source_scenes": count, "worker_SHA256": proof["Go_ELF_SHA256"],
            "proof_SHA256": H(path / "proof.json"), "profile_files": diagnostic["files"], "metadata": rows[0],
            "windows": result, "initial_memory": memory[0], "final_memory": memory[-1],
            "Go_heap_CPU_profiles_captured": True, "Native_saving_accepted": False,
            "limits": ["Opt-in diagnostic overhead present; these are not the unprofiled repeated122 costs.",
                       "HeapAlloc includes unreachable objects until collected; HeapSys is runtime heap reservation, not RSS or Windows commit.",
                       "Sys minus HeapReleased is a Go runtime estimate, not a physical process measurement; ELF, mappings and native allocations differ.",
                       "Memory samples are time-aligned point observations, not atomic with the Linux collector.",
                       "Heap profile is sampled allocation callsites at last GC; no forced GC and no exact instantaneous live-heap claim.",
                       "CPU profile covers startup, idle, original functional encounters and teardown; not isolated steady combat.",
                       ("Original owner149 one/two/one activation; sibling owners remain included, not a completeZone or comparable Native baseline."
                        if population_mode else "Current one-NPC-per-source-scene cohort, not a completeZone or comparable Native baseline.")]}


def validate_hold_population(population):
    """Require every observed full life and exact withdrawal, not a source catalog count."""
    multi_ai=population["schema"]=="original-multi-ai-population-v1"
    defined_profiles=[];defined_descriptors=[]
    if population.get("defined_fist3_descriptors") is not None:
        repo=Path(__file__).resolve().parents[1]
        source=repo/"AAEmu.ZoneGo/internal/entity/testdata/hold-position-defined-fist3-source.v1.json"
        qualification_sha=population.get("defined_fist3_qualification_SHA256","f4a045cde39d36190033e59c420abe5d8a10fc1ee0aabbf6ec1a4cac24465c27")
        certificates={"f4a045cde39d36190033e59c420abe5d8a10fc1ee0aabbf6ec1a4cac24465c27":"v1","fe0105ddb0100b6b168cf44b399d0c7150557fb499e41b6397311829b8c6333b":"v2"}
        assert qualification_sha in certificates
        cert=repo/("AAEmu.ZoneGo/internal/lab/testdata/hold-defined-fist3-qualification."+certificates[qualification_sha]+".json")
        assert H(source)=="c390083e34743fcdc4b92bce7cb4a100321351745d178b0c15053bb522984267" and H(cert)==qualification_sha
        definitions={r["template_id"]:r for r in json.loads(source.read_text(encoding="utf-8"))["templates"]}
        certificate=json.loads(cert.read_text(encoding="utf-8"))
        defined_descriptors=hold_defined_fist_descriptors(certificate)
        for group in certificate["Groups"]:
            for spawn in group["Spawns"]:
                row=definitions[spawn["template_id"]]
                defined_profiles.append((row["template_id"],row["level"],row["default_anim_action_id"]))
        assert multi_ai and population["defined_fist3_descriptors"]==defined_descriptors
    additional_defined=len(defined_profiles)
    priest=multi_ai or population["schema"]=="original-hold-priest-population-v1"
    multi = priest or population["schema"] == "original-hold-multi-owner-population-v1"
    owner_ids=list(dict.fromkeys(([179,142,149] if multi_ai else [179,142] if multi else [179])+[d["owner_zone_id"] for d in defined_descriptors]))
    def key(life):
        assignment = life["Assignment"]; endpoint = assignment["Endpoint"]
        digest = struct.pack("<4Q", *(life["SnapshotSha256"][k] for k in "ABCD"))
        assert endpoint["ZoneId"] in owner_ids and assignment["Epoch"] > 0 and life["Kind"] == 1 and life["Token"] > 0 and any(digest)
        identity = (endpoint["ZoneId"], endpoint["InstanceId"], assignment["Epoch"], life["ObjId"], life["Kind"], life["Token"], digest)
        if multi:
            assert assignment["Profile"] == 5 and all(type(assignment[k]) is int and assignment[k]>0 for k in ("Directory","ConnectionSerial"))
            identity += (assignment["Directory"], assignment["ConnectionSerial"], assignment["Profile"])
        return identity
    mixed = multi or population["schema"] == "original-hold-mixed-population-v1"
    no_posture = mixed or population["schema"] == "original-hold-no-posture-population-v1"
    assert population["schema"] in ("original-hold-population-v1","original-hold-no-posture-population-v1","original-hold-mixed-population-v1","original-hold-multi-owner-population-v1","original-hold-priest-population-v1","original-multi-ai-population-v1") and population["passed"]
    count = 14+additional_defined if multi_ai else (population["simultaneous_original_NPCs"] if population.get("simultaneous_original_NPCs") in (9,10,12) else 6) if priest else 5 if multi else 4 if mixed else 2 if no_posture else 3
    middle = {2:"two",3:"three",4:"four",5:"five",6:"six",9:"nine",10:"ten",12:"twelve",14:"fourteen"}.get(count,str(count))
    assert population["simultaneous_original_NPCs"] == count and population["extra_retirement_joined"]
    if no_posture:
        assert population["absent_default_posture_verified"] and population["extra_posture_action_ACKs"] == []
        assert population["Game_private_posture_marker_not_assigned_or_compared_to_Go"] is True
    assert population["manual_NPC_pose_HP_target_or_skill"] is False and population["extra_combat_or_return_claimed"] is False
    lives = [population["primary_life"], *population["extra_lives"]]
    identities = [key(life) for life in lives]
    assert len(identities) == len(set(identities)) == count
    phases = {"one-original-idle": identities[:1], middle+"-original-idle": identities,
              "one-after-extra-retirement": identities[:1]}
    legacy_count=14 if multi_ai else count
    profiles = [(3484,5,75), (3529,7,69), (7651,1,70)]
    if mixed: profiles.append((3597,50,0))
    elif no_posture: profiles = [(3484,5,75),(3597,50,0)]
    if multi:
        if priest:profiles.extend([(502,50,213)]*(4 if legacy_count in (9,10,12,14,17) else 1))
        profiles.append((10584,7,0))
        if legacy_count in (10,12,14,17):profiles.append((7669,7,50))
        if legacy_count in (12,14,17):profiles.extend([(10584,7,0)]*2)
        assert population["owner_zone_ids"] == owner_ids
        assert [identity[0] for identity in identities] == [179]*(8 if legacy_count in (10,12,14,17) else legacy_count-1)+([142]*4 if legacy_count in (12,14,17) else [142]*2 if legacy_count==10 else [142])+([d["owner_zone_id"] for d in defined_descriptors])+([149]*2 if multi_ai else [])
        assert {key(life) for life in population["absent_default_posture_lives"]} == ({identities[3],identities[8],identities[10],identities[11]} if legacy_count in (12,14,17) else {identities[3],identities[8] if legacy_count==10 else identities[-1]})
    if legacy_count in (9,10,12,14,17):
        descriptors=[
            dict(owner_zone_id=179,slot=3,spawner_id=15755,template_id=3529),
            dict(owner_zone_id=179,slot=4,spawner_id=15821,template_id=7651),
            dict(owner_zone_id=179,slot=5,spawner_id=4859,template_id=3597),
            *[dict(owner_zone_id=179,slot=6+i,spawner_id=spawner,template_id=502) for i,spawner in enumerate((4846,41199,41198,167879))],
            dict(owner_zone_id=142,slot=1,spawner_id=66016,template_id=10584)]+([dict(owner_zone_id=142,slot=3,spawner_id=32641,template_id=7669)] if legacy_count in (10,12,14,17) else [])+([dict(owner_zone_id=142,slot=4,spawner_id=66020,template_id=10584),dict(owner_zone_id=142,slot=5,spawner_id=66018,template_id=10584)] if legacy_count in (12,14,17) else [])
        descriptors += defined_descriptors
        if multi_ai:
            descriptors += [dict(owner_zone_id=149,slot=0,spawner_id=36554,template_id=1598),dict(owner_zone_id=149,slot=1,spawner_id=36555,template_id=1599)]
        assert population["source_descriptors"]==descriptors
    profiles.extend(defined_profiles)
    if multi_ai:
        assert population["hold_original_NPCs"]==12+additional_defined and population["roaming_original_NPCs"]==2
        assert [key(life) for life in population["roaming_lives"]]==identities[-2:]
        assert population["roaming_posture_action_ACKs"]==[]
        profiles.extend([(1598,28,0),(1599,29,0)])
    expected = dict(zip(identities, profiles))
    initial = {}; times = {}; roaming_positions = {}
    for row in population["samples"]:
        identity = key(row["Life"]); phase = row["phase"]
        assert phase in phases and identity in phases[phase] and row["ObjId"] == identity[3]
        assert (row["TemplateId"], row["Level"], row["AnimActionId"]) == expected[identity]
        assert row["Hp"] > 0
        if row["TemplateId"]==502:assert row["ModelPostureType"]==4 and row["posture_body_hex"]=="0400d500000001"
        if row["TemplateId"]==7669:assert row["ModelPostureType"]==4 and row["posture_body_hex"]=="04003200000001"
        if row["TemplateId"] in {p[0] for p in defined_profiles}:
            assert row["ModelPostureType"]==4 and bytes.fromhex(row["posture_body_hex"])==b"\x04\x00"+struct.pack("<I",row["AnimActionId"])+b"\x01"
        roaming = multi_ai and row["TemplateId"] in (1598,1599)
        if multi_ai:assert row["ai_family"] == ("roaming" if roaming else "hold_position")
        if no_posture and row["TemplateId"] in (3597,10584) or roaming:
            assert row["ModelPostureType"] == 0 and row["posture_body_hex"] == "0000"
            assert type(row["GameDefaultPostureActiveLab"]) is bool # Recorded, never compared to Go or forced false.
        else:
            assert row["GameDefaultPostureActiveLab"] is True
        state = (row["position"], row["rotation"], row["Hp"])
        if roaming:
            assert len(row["position"])==len(row["rotation"])==3 and all(math.isfinite(x) for x in row["position"]+row["rotation"])
            assert initial.setdefault(identity,row["Hp"])==row["Hp"], "unprovoked roaming HP changed"
            roaming_positions.setdefault(identity,set()).add(tuple(row["position"]))
        else:
            assert initial.setdefault(identity, state) == state, "idle full life changed home/direction/HP"
        assert bytes.fromhex(row["posture_body_hex"]) and bytes.fromhex(row["full_state_hex"])
        at = stamp(row["utc"]); old = times.setdefault((phase,identity), [])
        assert not old or old[-1] < at
        old.append(at)
    assert set(times) == {(phase, identity) for phase, active in phases.items() for identity in active}
    assert all(len(values) >= 2 for values in times.values())
    if multi_ai:assert set(roaming_positions)==set(identities[-2:]) and min(map(len,roaming_positions.values()))>=4
    receipts = population["extra_RETIRE_ACKs"]
    assert len(receipts) == count-1
    for life, event in zip(lives[1:], receipts):
        identity = key(life); receipt = event["actor"]["Receipt"]
        assert event["owner_zone_id"] == identity[0] and event["actor_epoch"] == identity[2]
        assert receipt["Operation"] == 4 and receipt["Status"] == 1
        assert receipt["ID"] == identity[3] and receipt["Token"] == identity[5] and bytes(receipt["SnapshotSHA256"]) == identity[6]
    return {"metrics-original-population-one-idle":1, "metrics-original-population-"+middle+"-idle":count,
            "metrics-original-population-one-after-extra":1}


def ground_population_owners(population):
    """Use the actual host ticket schema, including its private assignment."""
    tickets=population['owner_tickets'];assert len(tickets)==2
    owners=set()
    for t in tickets:
        a=t['ActorAssignment'];endpoint=a['Endpoint'];zone=endpoint['ZoneId'];epoch=a['Epoch']
        assert zone in (179,142) and endpoint['InstanceId']==0 and epoch>0 and a['Profile']==5 and a['Directory']>0 and a['ConnectionSerial']>0
        assert t['Key']==dict(OwnerZoneId=zone,JoinInstanceId=0) and t['Generation']>0 and t['ControlSerial']>0 and t['NormalSessionId']>0
        mapping=t['Mapping'];assert mapping==dict(OwnerZoneId=zone,JoinInstanceId=0,RuntimeWorldId=0,TransformInstanceId=0,SpatialZoneId=zone,WorldSpawnRouteInstanceId=0)
        activation=t['Activation'];assert activation==dict(owner_zone_id=zone,normal_instance_id=0,actor_instance_id=0,runtime_world_id=0,transform_instance_id=0,spatial_zone_id=zone,world_spawn_route_instance_id=0,normal_session_id=t['NormalSessionId'],generation=t['Generation'],control_serial=t['ControlSerial'],actor_epoch=epoch,command='activate')
        if zone==179:assert a==population['primary_life']['Assignment']
        owners.add((zone,0,epoch))
    assert len(owners)==2 and {o[0] for o in owners}=={179,142}
    return owners


def validate_ground_population(population):
    """Exact original ground lives, distinct from the retained root roster."""
    assert population['schema']=='original-ground-roaming-population-v1'
    count=population['simultaneous_original_NPCs']
    assert population['passed'] and count in (2,5) and population['extra_retirement_joined']
    assert population['manual_NPC_pose_HP_target_or_skill'] is False and population['extra_combat_or_return_claimed'] is False
    assert population['source_definition_SHA256']=='eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904'
    profiles=[dict(owner_zone_id=179,spawner_id=26613,template_id=7648,model_id=219,level=3,scale=struct.unpack('<f',struct.pack('<f',.6))[0]),
              dict(owner_zone_id=179,spawner_id=134225,template_id=3475,model_id=312,level=2,scale=1)]
    area=population.get('original_self_area_cohort',False);assert type(area) is bool
    if area:
        assert population['source_placements_SHA256']=='e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf'
        profiles=[dict(profiles[0],spawner_id=4905) for _ in range(count)]
        cohort=population['source_cohort'];assert len(cohort)==count and [s['table_index'] for s in cohort]==([24,21] if count==2 else [24,25,23,12,21])
        for s in cohort:
            assert (s['spawner_id'],s['spawner_type'],s['template_id'])==(4905,3712,7648)
            assert all(type(s[k]) is int and s[k]==0 for k in ('member_index','part_index','group_type','group_id','group_member_index'))
            assert all(type(s[k]) in (int,float) and math.isfinite(s[k]) for k in ('x','y','z','heading','scale'))
            assert struct.pack('<f',s['scale'])==struct.pack('<f',.6)
    else:assert count==2
    descriptors=population['source_descriptors'];assert len(descriptors)==count
    for got,want in zip(descriptors,profiles):
        assert set(got)==set(want)
        assert all(struct.pack('<f',got[k])==struct.pack('<f',v) if k=='scale' else type(got[k]) is int and got[k]==v for k,v in want.items())
    lives=[population['primary_life'],*population['extra_lives']] if count==5 else [population['primary_life'],population['extra_life']]
    identities=[json.dumps(l,sort_keys=True) for l in lives];assert len(identities)==len(set(identities))==count
    middle='five' if count==5 else 'two'
    by_identity=dict(zip(identities,profiles));phases={'one-original-idle':{identities[0]},middle+'-original-idle':set(identities),'one-after-extra-retirement':{identities[0]}}
    retained=population['retained_original_full_lives'];assert len(retained)==2
    all_lives=lives+retained;assert len({json.dumps(l,sort_keys=True) for l in all_lives})==count+2 and len({l['ObjId'] for l in all_lives})==count+2
    for life in all_lives:
        endpoint=life['Assignment']['Endpoint'];assert endpoint==dict(ZoneId=179,InstanceId=0) and life['Kind']==1 and life['Token']>0
        assert life['Assignment']==lives[0]['Assignment'] and any(life['SnapshotSha256'].values())
    if area:
        records=population['self_area_events_by_life'];assert len(records)==count
        for record,life in zip(records,lives):
            assert record['Life']==life and record['events']
            refs=[];decisions=[]
            for event in record['events']:
                ref=event['NPC'];roam=event['roaming'];refs.append(ref);decisions.append(roam['self_area_destination_decision'])
                assert (ref['ID'],ref['Epoch'],ref['WorldToken'],ref['ZoneID'],ref['InstanceID'],ref['Kind'])==(life['ObjId'],life['Assignment']['Epoch'],life['Token'],179,0,1)
                assert ref['Generation']>0 and ref['LocalSession']>0 and ref==refs[0]
                assert roam['self_area_name']=='4905' and decisions[-1] in (1,2)
            assert 2 in decisions
    ground_population_owners(population)
    times={};hp={};positions={}
    for row in population['samples']:
        key=json.dumps(row['Life'],sort_keys=True);phase=row['phase'];assert phase in phases and key in phases[phase]
        assert row['ObjId']==row['Life']['ObjId'];profile=by_identity[key]
        assert (row['TemplateId'],row['ModelId'],row['Level'])==(profile['template_id'],profile['model_id'],profile['level'])
        assert struct.pack('<f',row['Scale'])==struct.pack('<f',profile['scale'])
        assert type(row['Hp']) is int and row['Hp']>0 and hp.setdefault(key,row['Hp'])==row['Hp']
        point=row['position'];assert len(point)==3 and all(type(v) in (int,float) and math.isfinite(v) for v in point)
        positions.setdefault(key,set()).add(tuple(point));at=stamp(row['utc']);old=times.setdefault((phase,key),[]);assert not old or at>old[-1];old.append(at)
    assert set(times)=={(phase,key) for phase,keys in phases.items() for key in keys} and min(map(len,times.values()))>=2
    assert min(map(len,positions.values()))>=4 and len(population['distinct_World_positions'])==count and min(population['distinct_World_positions'].values())>=4
    if count==5:
        records=population['extra_RETIRE_ACKs'];assert len(records)==count-1
        by_life={json.dumps(r['Life'],sort_keys=True):r['Receipt'] for r in records}
        assert len(by_life)==count-1 and set(by_life)==set(identities[1:])
        receipts=[by_life[k] for k in identities[1:]]
    else:receipts=[population['extra_RETIRE_ACK']]
    for extra,event in zip(lives[1:],receipts):
        receipt=event['actor']['Receipt']
        assert event['owner_zone_id']==179 and event['actor_epoch']==extra['Assignment']['Epoch']
        assert receipt['Operation']==4 and receipt['Status']==1 and receipt['ID']==extra['ObjId'] and receipt['Token']==extra['Token']
        assert bytes(receipt['SnapshotSHA256'])==struct.pack('<4Q',*(extra['SnapshotSha256'][k] for k in 'ABCD'))
    return {'metrics-original-population-one-idle':1,'metrics-original-population-'+middle+'-idle':count,'metrics-original-population-one-after-extra':1}


def summarize_population(path):
    proof = json.loads((path / "proof.json").read_text(encoding="utf-8"))
    app = json.loads((path / "application-bootstrap/application-bootstrap.json").read_text(encoding="utf-8"))
    population = app["canonical_character"]["original_population"]
    ground=population.get("schema")=="original-ground-roaming-population-v1"
    aggressive=population.get("schema")=="original-aggressive-mixed-population-v1"
    multi_ai=population.get("schema")=="original-multi-ai-population-v1"
    priest=multi_ai or population.get("schema")=="original-hold-priest-population-v1"
    multi = priest or population.get("schema") == "original-hold-multi-owner-population-v1"
    mixed = multi or population.get("schema") == "original-hold-mixed-population-v1"
    no_posture = population.get("schema") == "original-hold-no-posture-population-v1"
    hold = mixed or population.get("schema") in ("original-hold-population-v1","original-hold-no-posture-population-v1")
    acceptance = "multi_ai_population_accepted" if multi_ai else "aggressive_roaming_population_accepted" if aggressive else "hold_priest_population_accepted" if priest else "hold_armed_no_posture_population_accepted" if multi else "hold_mixed_population_accepted" if mixed else "hold_no_posture_accepted" if no_posture else "hold_population_accepted" if hold else "original_population_accepted"
    assert proof["exit_code"] == 0 and proof[acceptance] and app["passed"]
    assert proof["focused_scenario_accepted"] and proof["canonical_session_count_valid"] and proof["scenarios_executed"] == ["aggressive-roaming" if aggressive else "hold-position" if hold else "other-roaming"]
    assert proof["Program_GameService_startup_executed"] and proof["Program_ApplicationStarted_proven_in_source_run"] and proof["Go_executed_in_application"]
    assert proof["canonical_handler_tail_log_validation"] and all(row["passed"] for row in proof["canonical_handler_tail_log_validation"])
    assert app["cleanup_errors"] == [] and app["WorldMain_completed"] and app["WorldMain_exit"] == 0 and app["host_after_stop"]["worker_exit"] == 0
    assert all(owner["IsStopped"] and owner["owner"]["Births"] == owner["owner"]["Live"] == owner["owner"]["Pending"] == 0 for owner in app["zone_owners_after_stop"])
    canonical = app["canonical_character"]; control = canonical["entry_control"]; combat = control if aggressive else control["reactive_combat"]
    assert canonical["passed"] and control["passed"] and control["retirement_joined"] and control["Player_EOF_joined"]
    keys = ["passed","Direct_before_Damage","pursuit_around_retained_obstacle","original_NPC_Basic_damage_seen","return_completed","Player_EOF_joined"] if aggressive else ["passed","damage_seen","World_target_seen","original_NPC_Basic_damage_seen","return_completed","Player_EOF_joined"]
    assert all(combat[key] is True for key in keys)
    metrics = proof["runtime_metrics"]; reclassified = False
    if not metrics["measurement_accepted"]:
        missing = metrics["missing_required_coverage"]
        # Reuse original raw measurements only for these exact obsolete phase
        # classifications. All current windows/identities/errors are revalidated;
        # the failed original runner report is preserved, never rewritten.
        obsolete_transition = missing and all(row["phase"] == "metrics-Character-start" for row in missing)
        obsolete_multi_owner = (multi and proof.get("hold_armed_no_posture_population_accepted") is True and missing and
            {row["phase"] for row in missing} == {"metrics-original-population-two-idle","other-roaming-after-population-idle"} and
            "metrics-original-population-two-idle" in metrics["required_application_phases"] and
            "other-roaming-after-population-idle" in metrics["required_application_phases"] and
            "metrics-original-population-five-idle" not in metrics["required_application_phases"])
        assert not proof["passed"] and (obsolete_transition or obsolete_multi_owner)
        assert metrics["collector_joined"] and not metrics["errors"] and not metrics["application_identity_mismatches"]
        from RunAa10ZoneGoWorldCaptureProof import summarize_runtime_metrics
        rows = [json.loads(line) for line in (path/"runtime-metrics.jsonl").open(encoding="utf-8")]
        metrics = summarize_runtime_metrics(path,rows,copy.deepcopy(metrics),app,"population-metrics-revalidated",write_phases=False)
        reclassified = True
    assert metrics["measurement_accepted"]
    assert proof["passed"] or reclassified
    if hold:
        counts = validate_hold_population(population)
    elif population.get("schema")=="original-ground-roaming-population-v1":
        counts=validate_ground_population(population)
    else:
        assert population["passed"] and population["simultaneous_original_NPCs"] == 2 and population["extra_retirement_joined"]
        assert population["manual_NPC_pose_HP_target_or_skill"] is False and population["extra_combat_or_return_claimed"] is False
        assert len(population["distinct_World_positions"]) == 2 and min(population["distinct_World_positions"].values()) >= 4
        counts = {"metrics-original-population-one-idle":1,"metrics-original-population-two-idle":2,"metrics-original-population-one-after-extra":1}
    timeline = app["timeline"]; assert not app["timeline_dropped"] and timeline[-1]["phase"] == "completed"
    pids = {entry["process_id"] for entry in timeline}; assert len(pids) == 1
    windows = {}; managed = {}
    for phase in counts:
        entries = [i for i,entry in enumerate(timeline) if entry["phase"] == phase]; assert len(entries) == 1
        index = entries[0]; windows[phase] = (stamp(timeline[index]["utc"]),stamp(timeline[index+1]["utc"]))
        if hold:
            sample_phase = {"metrics-original-population-one-idle":"one-original-idle",
                "metrics-original-population-three-idle":"three-original-idle",
                "metrics-original-population-four-idle":"four-original-idle",
                "metrics-original-population-five-idle":"five-original-idle",
                "metrics-original-population-six-idle":"six-original-idle",
                "metrics-original-population-nine-idle":"nine-original-idle",
                "metrics-original-population-ten-idle":"ten-original-idle",
                "metrics-original-population-twelve-idle":"twelve-original-idle",
                "metrics-original-population-fourteen-idle":"fourteen-original-idle",
                "metrics-original-population-17-idle":"17-original-idle",
                "metrics-original-population-19-idle":"19-original-idle",
                "metrics-original-population-two-idle":"two-original-idle",
                "metrics-original-population-one-after-extra":"one-after-extra-retirement"}[phase]
            per_life = {}
            for row in population["samples"]:
                if row["phase"] == sample_phase:
                    per_life.setdefault(json.dumps(row["Life"],sort_keys=True),[]).append(stamp(row["utc"]))
            assert len(per_life) == counts[phase]
            low, high = windows[phase]
            windows[phase] = (max(low,*(v[0] for v in per_life.values())),min(high,*(v[-1] for v in per_life.values())))
            assert windows[phase][0] < windows[phase][1]
        managed[phase] = timeline[index]["managed_memory"]; assert not managed[phase]["forcing_collection"]
    values, environment, source = summarize_process_windows("original-population",path,app,windows,pids)
    return {"schema":"original-population-functional-cost-v1","run":str(path),"source_proof_SHA256":H(path/"proof.json"),
            "source_population_SHA256":H(path/"application-bootstrap/original-population.json"),"raw_metric_SHA256":H(source),
            "analyzer_SHA256":H(Path(__file__)),"method_SHA256":H(path/"method-run-author.py"),
            "source_runner_report_passed":proof["passed"],"functional_population_accepted":True,
            "measurement_reclassified_from_original_raw_records":reclassified,"metric_validation":metrics,
            **({"measurement_reclassification_reason":"Obsolete population phase requirements; current classifier revalidates original raw records. Original runner report remains failed."} if reclassified else {}),
            "application_reexecuted_by_analyzer":False,
            "population_scope":"Counts name the selected original sample cohort, not every live worker NPC; process costs include all owners and already-active actors.",
            ("original_mixed_AI_actors_across_owners_by_window" if multi_ai else "original_hold_actors_across_owners_by_window" if multi else "original_hold_actors_in_owner179_by_window" if hold else "original_actors_in_owner179_by_window" if ground else "original_actors_in_owner149_by_window"):counts,
            **({"original_self_area_cohort":population.get("original_self_area_cohort",False),"source_template_ids":sorted({s['template_id'] for s in population['source_descriptors']}),"source_spawner_ids":sorted({s['spawner_id'] for s in population['source_descriptors']})} if ground else {}),
            "windows":values,("Csharp_managed_phase_marker_snapshots" if hold else "Csharp_managed_snapshots"):managed,"measured_environment":environment,
            "Native_functional_equivalence":False,"functional_memory_saving_measured":False,"full_goal_complete":False,
            "limits":[("Original179/142 hold_position plus149 roaming population, no Character during windows;" if multi_ai else "Original179/142 hold_position idle population only; the other two179 actors, original142 guard and shared World/MySQL remain included."
                       if multi else "Original owner179 hold_position idle population only; the other two179 actors, owner142 and shared World/MySQL remain included."
                       if hold else "Original owner179 ground roaming sample; its retained root pair, original owner142 and shared World/MySQL remain included."
                       if ground else "Original owner149 idle population only; sibling configured owners and shared World/MySQL remain included."),
                      "All measured slots and their shared source data were configured before the first window; this compares activation, not full slot provisioning cost.",
                      ("The extra hold actors prove their original defined/absent posture and exact retirement; their combat/translated return is not claimed." if hold else
                       "The extra actor has source-qualified idle movement and exact retirement; its combat/translated return is not claimed."),
                      "Read windows are serial and non-atomic; no forced GC or overhead subtraction.",
                      ("Hold process windows intersect the first/last World sample of every active life, excluding birth/withdrawal transitions; CSharp managed snapshots remain phase-marker observations."
                       if hold else "Application phase windows retain their original observer scope."),
                      "The application process includes Game/World and the Tool's growing capture; its memory delta is not isolated per-NPC memory.",
                      "One execution cannot establish marginal per-actor RAM, scale, latency SLA or Native saving.",
                      "Idle hold actors issue no continuous movement workload; active-population action latency remains unmeasured." if hold else
                      "Successful movement latency can be read separately from the matched ACK diagnostics."]}


def population_action_latency(events, population, phase_windows):
    """Read matched ACK diagnostics; never infer timestamps from transcript order."""
    def world_key(life):
        assignment = life["Assignment"]; endpoint = assignment["Endpoint"]; digest = life["SnapshotSha256"]
        return (endpoint["ZoneId"], endpoint["InstanceId"], assignment["Epoch"], life["ObjId"], life["Kind"],
                life["Token"], struct.pack("<4Q", *(digest[k] for k in "ABCD")).hex())

    multi_ai=population.get("schema")=="original-multi-ai-population-v1"
    ground=population.get("schema")=="original-ground-roaming-population-v1"
    if ground:validate_ground_population(population)
    tracked_population=multi_ai or ground
    cohort=ground and population['simultaneous_original_NPCs']==5
    lives = dict(zip(("roaming1598","roaming1599"),population["roaming_lives"])) if multi_ai else (dict(primary=population['primary_life'],**{'extra'+str(i+1):l for i,l in enumerate(population['extra_lives'])}) if cohort else {"primary": population["primary_life"], "extra": population["extra_life"]})
    identities = {world_key(life): role for role, life in lives.items()}
    assert len(identities) == (5 if cohort else 2)
    sample_phases = {"metrics-original-population-one-idle": ("one-original-idle", ["primary"]),
                     "metrics-original-population-two-idle": ("two-original-idle", ["primary", "extra"]),
                     "metrics-original-population-one-after-extra": ("one-after-extra-retirement", ["primary"])}
    if cohort:
        sample_phases.pop('metrics-original-population-two-idle')
        sample_phases['metrics-original-population-five-idle']=('five-original-idle',list(lives))
    if multi_ai:
        middle=str(population["simultaneous_original_NPCs"]) if population.get("defined_fist3_descriptors") is not None else "fourteen"
        sample_phases={"metrics-original-population-"+middle+"-idle":(middle+"-original-idle",list(lives))}
    windows = {}; output = {}
    for phase, (sample_phase, roles) in sample_phases.items():
        samples = [row for row in population["samples"] if row["phase"] == sample_phase and (not multi_ai or world_key(row["Life"]) in identities)]
        assert all(row["ObjId"] == row["Life"]["ObjId"] for row in samples)
        assert {identities[world_key(row["Life"])] for row in samples} == set(roles)
        per_life = {}
        for role in roles:
            times = [stamp(row["utc"]) for row in samples if world_key(row["Life"]) == world_key(lives[role])]
            assert len(times) >= 2 and all(a < b for a, b in zip(times, times[1:]))
            per_life[role] = (times[0], times[-1])
        # Existing World samples end before birth/retirement control begins.
        # Intersect each life's first/last samples to exclude those transitions.
        low = max(stamp(phase_windows[phase]["UTC_begin"]), *(v[0] for v in per_life.values()))
        high = min(stamp(phase_windows[phase]["UTC_end"]), *(v[1] for v in per_life.values()))
        assert low < high
        windows[phase] = (low, high, roles)
        output[phase] = {"UTC_begin": dt.datetime.fromtimestamp(low, dt.timezone.utc).isoformat(),
                         "UTC_end": dt.datetime.fromtimestamp(high, dt.timezone.utc).isoformat(),
                         "source_World_samples": len(samples), "values": {r: [] for r in roles}, "rejected_moves": 0}

    seen = {}; origins = {}; replayed = 0; timed = 0; excluded = 0
    # Selected sample cardinality is not the worker's total population. Join the
    # existing sequential summaries to validated ACK clocks in steady windows.
    owners = {(life["Assignment"]["Endpoint"]["ZoneId"],life["Assignment"]["Endpoint"]["InstanceId"],life["Assignment"]["Epoch"]) for life in
        ([population["primary_life"],*population["extra_lives"]] if multi_ai else [])}
    if ground:owners=ground_population_owners(population)
    owner_counts = {}; population_counts = {phase:{} for phase in phase_windows} if tracked_population else {}
    for event in events:
        actors=(event.get("summary") or {}).get("Actors")
        if tracked_population and actors is not None:
            source=(event["owner_zone_id"],event["actor_instance_id"],event["actor_epoch"])
            assert actors["Epoch"]==source[2] and type(actors["NPCs"]) is int and actors["NPCs"]>=0
            if source in owners:owner_counts[source]=actors["NPCs"]
        ack = event.get("action_ack"); timing = event.get("action_timing")
        if ack is None:
            assert timing is None, "timing without a validated ACK"
            continue
        ticket = ack["Ticket"]; life = ack["Life"]
        assert (event["owner_zone_id"], event["actor_instance_id"], event["actor_epoch"]) == (
            ticket["ZoneID"], ticket["ActorInstanceID"], ticket["ActorEpoch"])
        key = (json.dumps(ticket, sort_keys=True), json.dumps(life, sort_keys=True), ack["Sequence"], tuple(ack["RequestSHA256"]))
        body = json.dumps(ack, sort_keys=True)
        if key in seen:
            assert timing is None and seen[key] == body, "duplicate timed ACK or changed replay"
            replayed += 1
            continue
        assert isinstance(timing, dict), "fresh ACK lacks measured clocks"
        seen[key] = body
        assert len(seen) <= 32768
        clocks = [timing[k] for k in ("request_created_ns", "frame_read_ns", "ack_handle_ns", "ack_validated_ns")]
        assert timing["clock_ordered"] is True and all(type(v) is int for v in clocks)
        q, r, h, v = clocks
        assert 0 <= q <= r <= h <= v, "backward action clock"
        begin, end = stamp(timing["request_utc"]), stamp(timing["ack_utc"])
        assert abs((end - begin) - (v - q) / 1e9) <= .000002, "UTC/monotonic duration mismatch"
        owner = (ticket["ZoneID"], ticket["ActorInstanceID"], ticket["ActorEpoch"])
        origin = begin - q / 1e9
        assert owner not in origins or abs(origin - origins[owner]) <= .000002, "owner clock origin changed"
        origins[owner] = origin
        timed += 1
        if tracked_population and set(owner_counts)==owners:
            for phase, window in phase_windows.items():
                if stamp(window["UTC_begin"])<=begin<=end<=stamp(window["UTC_end"]):
                    snapshot=tuple(sorted((owner[0],count) for owner,count in owner_counts.items()))
                    population_counts[phase][snapshot]=population_counts[phase].get(snapshot,0)+1
        selected = [(p, roles) for p, (low, high, roles) in windows.items() if low <= begin <= end <= high]
        assert len(selected) <= 1
        if not selected or ticket["ZoneID"] != (179 if ground else 149):
            excluded += 1
            continue
        phase, roles = selected[0]
        identity = (*owner, life["ID"], life["Kind"], life["Token"], bytes(life["SnapshotSHA256"]).hex())
        if ground and identity not in identities:
            assert identity in {world_key(l) for l in population['retained_original_full_lives']}, "unknown/stale root life in selected ground window"
            excluded += 1
            continue
        assert identity in identities and identities[identity] in roles, "wrong population life in observed window"
        if ack["Kind"] != 1:
            excluded += 1
            continue
        if ack["Status"] == 3:
            output[phase]["rejected_moves"] += 1
            continue
        assert ack["Status"] in (1, 2)
        output[phase]["values"][identities[identity]].append({"request_to_frame_read_ns": r-q,
            "input_queue_ns": h-r, "ack_validation_ns": v-h, "request_to_validated_ack_ns": v-q})

    def distribution(values):
        ordered = sorted(values)
        return {**stats(values), "mean": statistics.mean(values),
                **{f"p{p}_nearest_rank": ordered[math.ceil(p * len(ordered) / 100) - 1] for p in (50, 95, 99)}}

    for phase, result in output.items():
        result["by_life"] = {}
        for role, values in result.pop("values").items():
            assert len(values) >= 2, (phase, role, "insufficient successful move ACK samples")
            result["by_life"][role] = {"canonical_life": lives[role], "samples": len(values),
                "nanoseconds": {k: distribution([row[k] for row in values]) for k in values[0]}}
    return {"schema": "original-population-action-latency-v1", "windows": output,
            "observed_worker_NPC_counts_by_window":{phase:[dict(owner_NPC_counts=dict(values),total_NPCs=sum(v for _,v in values),validated_ACK_clock_snapshots=count) for values,count in snapshots.items()] for phase,snapshots in population_counts.items()} if tracked_population else None,
            "population_count_scope":"Sequential exact owner/instance/epoch summaries at validated ACK clocks inside accepted steady windows; selected sample counts do not include every configured actor.",
            "active_workload_scope": "Only the two149 roaming lives during the accepted mixed population window; stationary hold actors produce no movement workload." if multi_ai else "Selected original roaming lives in one/two/one windows; configured background lives are separate.",
            "matched_nonreplayed_ACKs_all_owners": timed, "replayed_ACKs_not_counted": replayed,
            "outside_selected_population_moves": excluded,
            "scope": "Owner request creation to matched validated ACK; includes planning/write/World/network/Go queue. Not isolated network RTT or client rendering.",
            "window_scope": "Intersection of existing application phase and first/last World samples for every active full life; transition/control intervals excluded.",
            "identity_scope": "Wire owner/instance/epoch/id/kind/token/all32 snapshot bytes; private directory/connection binding remains proven by canonical application evidence.",
            "limits": ["UTC joins phases on the shared VM clock; elapsed components use only the owner's monotonic clock.",
                       "Diagnostics and observer overhead included. Small sample nearest-rank tails are descriptive, not an SLA or a confidence interval.",
                       "Successful Applied/NoChange moves only; rejected moves counted separately; extra actor combat/return not claimed."]}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--comparison", type=Path)
    parser.add_argument("--population-run", type=Path)
    parser.add_argument("--population-output", type=Path)
    parser.add_argument("--population-latency", action="store_true")
    parser.add_argument("--runtime-profile-run", type=Path, action="append", default=[])
    parser.add_argument("--profile-output", type=Path)
    parser.add_argument("--runs-root", type=Path)
    parser.add_argument("--allow-partial", action="store_true")
    args = parser.parse_args()
    if args.population_run:
        assert args.population_output and not args.comparison and not args.runtime_profile_run
        result = summarize_population(args.population_run.resolve())
        if args.population_latency:
            path = args.population_run.resolve(); log = path / "application-bootstrap/go-runtime.jsonl"
            assert 0 < log.stat().st_size <= 64 * 1024 * 1024
            population = json.loads((path / "application-bootstrap/original-population.json").read_text(encoding="utf-8"))
            assert population.get('schema') not in ('original-hold-population-v1','original-hold-no-posture-population-v1','original-hold-mixed-population-v1','original-hold-multi-owner-population-v1','original-hold-priest-population-v1'), 'idle hold population has no continuous successful move ACK workload; active latency remains unmeasured'
            with log.open(encoding="utf-8") as source:
                result["action_latency"] = population_action_latency((json.loads(line) for line in source), population, result["windows"])
            result["action_latency"]["raw_transcript_SHA256"] = H(log)
        args.population_output.write_text(json.dumps(result,ensure_ascii=False,indent=2)+"\n",encoding="utf-8")
        print(json.dumps({"run":result["run"],"windows":list(result["windows"]),"Native_saving_accepted":False}))
        return
    assert not args.population_output and not args.population_latency
    if args.runtime_profile_run:
        assert args.profile_output and not args.comparison and not args.runs_root and not args.allow_partial
        paths = [path.resolve() for path in args.runtime_profile_run]
        assert len(set(paths)) == len(paths), "duplicate executions are not independent profiles"
        result = {"schema": "aa10-functional-worker-runtime-attribution-v1", "runs": [summarize_profile(path) for path in paths],
                  "full_goal_complete": False, "ZG008_Native_cost_gate_passed": False}
        args.profile_output.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")
        print(json.dumps({"profile_runs": [path.name for path in paths], "Native_saving_accepted": False}))
        return
    assert args.comparison and args.runs_root and not args.profile_output
    D, runs_root = args.comparison.resolve(), args.runs_root.resolve()
    plan = json.loads((D / "comparison-plan.v1.json").read_text(encoding="utf-8"))
    state = json.loads((D / "comparison-execution.v1.json").read_text(encoding="utf-8"))
    assert args.allow_partial or state["state"] == "completed"
    samples = [{"case": "two1", **plan["reused_two_sample1"]}] + state["samples"]
    expected_cases = {"one1", "one2", "one3", "two1", "two2", "two3"}
    assert len({row["case"] for row in samples}) == len(samples)
    assert len({row["run"] for row in samples}) == len(samples), "a repeated read of one execution is not another trial"
    assert {row["case"] for row in samples} <= expected_cases
    assert state["state"] != "completed" or {row["case"] for row in samples} == expected_cases
    assert all(Path(row["run"]).name == row["run"] and (runs_root / row["run"]).resolve().is_relative_to(runs_root) for row in samples)
    reports = [summarize(row["case"], runs_root / row["run"], plan) for row in samples]
    proofs = [json.loads((runs_root / row["run"] / "proof.json").read_text(encoding="utf-8")) for row in samples]
    manifests = [json.loads((runs_root / row["run"] / "source-manifest.json").read_text(encoding="utf-8")) for row in samples]
    assert all(p["source_hashes"] == proofs[0]["source_hashes"] for p in proofs), "compiled Csharp Tool sources changed"
    common_keys = set.intersection(*(set(p["private_input_sha256"]) for p in proofs))
    assert common_keys
    assert all(len({p["private_input_sha256"][key] for p in proofs}) == 1 for key in common_keys), "shared immutable source changed"
    common_sources = {key: proofs[0]["private_input_sha256"][key] for key in sorted(common_keys)}
    common_source_digest = hashlib.sha256(json.dumps(common_sources, sort_keys=True).encode()).hexdigest()
    identities = {key: manifests[0]["application_bootstrap"][key] for key in
                  ["compact_read_only", "package_read_only", "original_full_SQL_and_update_working_hashes"]}
    assert all(all(m["application_bootstrap"][key] == value for key, value in identities.items()) for m in manifests)
    assert all(r["measured_environment"] == reports[0]["measured_environment"] for r in reports)
    for row, report in zip(samples, reports):
        assert row.get("proof_SHA256", report["source_proof_SHA256"]) == report["source_proof_SHA256"]
    aggregate = {}
    for count in [1, 2]:
        cohort = [r for r in reports if r["configured_source_scenes"] == count]
        entry = {"runs": len(cohort), "cases": [r["case"] for r in cohort], "windows": {}}
        if cohort:
            for label in cohort[0]["windows"]:
                item = {"roles": {}, "paired": {}}
                for role in ["application", "go_worker", "mysql"]:
                    role_data = {}
                    for field in ["RSS_bytes", "PSS_bytes", "private_resident_base_bytes", "swap_bytes"]:
                        per_run = [r["windows"][label]["roles"][role][field]["median"] for r in cohort]
                        observed_max = max(r["windows"][label]["roles"][role][field]["max"] for r in cohort)
                        role_data[field] = {"run_medians": per_run, "run_medians_summary": stats(per_run), "observed_max_all_runs": observed_max}
                    cpu = [r["windows"][label]["roles"][role].get("CPU_interval_weighted", {}).get("percent_one_core") for r in cohort]
                    cpu = [v for v in cpu if v is not None]
                    role_data["process_CPU_percent_one_core_weighted_per_run"] = {"values": cpu, "summary": stats(cpu)}
                    item["roles"][role] = role_data
                for field in cohort[0]["windows"][label]["paired"]:
                    per_run = [r["windows"][label]["paired"][field]["median"] for r in cohort]
                    item["paired"][field] = {"run_medians": per_run, "run_medians_summary": stats(per_run)}
                entry["windows"][label] = item
        aggregate[str(count)] = entry
    result = {"schema": "current-functional-one-two-source-scene-cost-v1", "state": state["state"],
              "created_UTC": dt.datetime.now(dt.timezone.utc).isoformat(), "method_SHA256": H(Path(__file__)),
              "source_execution_SHA256": H(D / "comparison-execution.v1.json"), "runs": reports, "aggregate": aggregate,
              "three_runs_per_configuration_complete": all(aggregate[str(n)]["runs"] == 3 for n in [1, 2]),
              "comparison_integrity": {"unique_original_executions": len(samples), "shared_private_sources": len(common_keys),
                                       "shared_private_source_map_SHA256": common_source_digest,
                                       "same_Csharp_Tool_inputs": True, "same_compact_package_SQL_and_environment": True,
                                       "compact_identity": identities["compact_read_only"],
                                       "package_identity": identities["package_read_only"]},
              "full_goal_complete": False, "ZG008_Native_cost_gate_passed": False,
              "limits": ["One NPC per configured source scene; original Native179 511-unit figure is NOT equivalent.",
                         "Linux observed RSS/PSS/private resident and owned cgroups, not Windows private commit.",
                         "Original Game/World, MySQL, capture and observer costs remain included; no subtraction of harness overhead.",
                         "Same-sequence process sums are serial read windows, not an atomic host snapshot; unrelated host/daemon costs absent.",
                         "Csharp managed estimates/last completed GC are non-atomic; no forced GC; Go heap/CPU profiles absent.",
                         "Source179 and142 geometry/workload differ; this measures these actual configured scenes only, no all-world extrapolation."]}
    (D / "comparison-window-results.v1.json").write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")
    print(json.dumps({"state": state["state"], "measured_runs": [r["case"] for r in reports], "Native_saving_accepted": False}))


if __name__ == "__main__":
    main()
