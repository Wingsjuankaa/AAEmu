"""Create/delete two empty private World copies and test actual collection.

No NPC worker, client, native ZoneHost, durable DB recovery or RAM-equivalence
claim. Preserves the collection failure for diagnosis.
"""
from __future__ import annotations

import datetime as dt
import json

from RunAa10ZoneGoPersistentLifecycleProof import instances, drained, collect_retired, verify_collection
from RunAa10ZoneGoPersistenceWorldProof import require


def main():
    import RunAa10ZoneGoNpcProof as npc
    out = npc.ROOT / "artifacts/zonego/persistent-lifecycle"
    out.mkdir(parents=True, exist_ok=True)
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and marker["players_allowed"] is False and
            world["State"]["Running"] and not world["HostConfig"]["PortBindings"] and
            world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL, "Expected empty private World")
    drained()
    require(instances()["Instances"] == [], "Inspect existing owned copies before testing")
    ids = []
    try:
        ids = [row["InstanceId"] for row in instances("create")["Instances"]]
        ids = [row["InstanceId"] for row in instances("create")["Instances"]]
        require(len(ids) == len(set(ids)) == 2, "Expected two real copies")
    finally:
        drained()
        for iid in ids:
            instances("delete", iid)
    require(instances()["Instances"] == [], "Copy registry did not drain")
    snapshot = collect_retired()
    report = {"observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "world_image": world["Image"],
              "copy_ids": ids, "npc_workers": 0, "created_npcs": 0, "collection": snapshot,
              "passed": snapshot.get("Success") is True and snapshot.get("RetainedRetiredCopies") == 0,
              "production_lifecycle_changed": False, "full_copies": 0}
    npc.write(out / "empty-world-lifetime-latest.json", report)
    print(json.dumps(report), flush=True)
    verify_collection(snapshot)


if __name__ == "__main__":
    main()
