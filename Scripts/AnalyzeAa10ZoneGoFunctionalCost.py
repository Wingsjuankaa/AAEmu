"""Read existing original App/collector evidence; never run or retime actors."""
from pathlib import Path
import argparse
import datetime as dt
import hashlib
import json
import statistics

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
    return {"case": case, "run": path.name, "source_proof_SHA256": H(path / "proof.json"),
            "raw_metric_SHA256": H(source), "method_SHA256": plan["method_SHA256"], "configured_source_scenes": count,
            "functional_original_journeys": canonical, "windows": output, "Csharp_managed_snapshots": managed, "measured_environment": environment,
            "Go_live_reserved_heap_or_CPU_profile_captured": False, "Native_functional_equivalence": False}



def summarize_profile(path):
    """Join opt-in Go runtime samples to existing actual App phase windows."""
    proof = json.loads((path / "proof.json").read_text(encoding="utf-8"))
    diagnostic = proof["Go_runtime_diagnostics"]
    assert diagnostic["enabled"] and diagnostic["passed"]
    count = proof["actual_owner_count"]
    assert count in (1, 2)
    # Reuse the authoritative journey/metric checks and identical phase windows.
    report = summarize("two-profile" if count == 2 else "one-profile", path, {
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
                       "Current one-NPC-per-source-scene cohort, not a completeZone or comparable Native baseline."]}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--comparison", type=Path)
    parser.add_argument("--runtime-profile-run", type=Path, action="append", default=[])
    parser.add_argument("--profile-output", type=Path)
    parser.add_argument("--runs-root", type=Path)
    parser.add_argument("--allow-partial", action="store_true")
    args = parser.parse_args()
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
