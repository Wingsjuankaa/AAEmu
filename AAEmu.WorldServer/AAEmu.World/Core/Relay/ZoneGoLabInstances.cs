using AAEmu.Game;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Models.Game.World;

namespace AAEmu.World.Core.Relay;

/// <summary>Two task-owned real World copies for the private persistent-NPC proof.
/// Does not call SpawnAll, start a native ZoneHost or admit players.</summary>
internal static class ZoneGoLabInstances
{
    private static readonly object Gate = new();
    private static readonly Dictionary<uint, WorldInstance> Owned = [];
    private static readonly List<WeakReference<WorldInstance>> Retired = [];
    private const string WorldName = "instance_hadir_farm";
    private const uint ZoneId = 241;

    private static bool Enabled => Environment.GetEnvironmentVariable("AAEMU_ZONEGO_LAB_INSTANCES") == "1" && WorldIntegration.ZoneAuthority;
    private static bool Drained => !WorldManager.Instance.GetAllCharacters().Any() && WorldIntegration.GetZoneConnectionStatus != null &&
        WorldIntegration.GetZoneConnectionStatus().Count == 0 &&
        !WorldManager.Instance.GetWorlds().Any(world => world.GetAllNpcs().Any(npc => npc.IsZoneMirror));

    // Diagnostic GC is explicit and confined to the empty private lab. Weak
    // references prove collection without keeping full worlds alive themselves.
    public static WorldZoneGoLabRetiredSnapshot CollectRetired()
    {
        lock (Gate)
        {
            if (!Enabled || !Drained || Owned.Count != 0)
                return new(false, "Drain and delete the private owned copies first.", Retired.Count, -1);
            GC.Collect();
            GC.WaitForPendingFinalizers();
            GC.Collect();
            return new(true, "", Retired.Count, Retired.Count(reference => reference.TryGetTarget(out _)));
        }
    }

    public static WorldZoneGoLabInstanceResult Execute(string action, uint instanceId)
    {
        lock (Gate)
        {
            WorldZoneGoLabInstanceResult Result(bool success, string error = "") => new(success, error,
                Owned.Values.OrderBy(world => world.Id)
                    .Select(world => new WorldZoneGoLabInstanceSnapshot(world.Id, world.Template.Name, ZoneId)).ToArray());
            if (!Enabled)
                return Result(false, "Private ZoneGo instance lab is disabled.");
            if (action == "list" && instanceId == 0)
                return Result(true);
            if (action != "create" && action != "delete" || action == "create" && instanceId != 0)
                return Result(false, "Unknown instance operation.");
            // Refuse lifecycle changes while any player or peer can own state.
            // The harness creates both copies before connecting either worker.
            if (!Drained)
                return Result(false, "Drain all players, Zone peers and mirrored NPCs first.");
            if (action == "create")
            {
                if (Owned.Count >= 2)
                    return Result(false, "Private proof is bounded to two copies.");
                var template = WorldManager.Instance.GetWorldTemplateByName(WorldName);
                if (template == null || template.Name != WorldName || template.ZoneKeys.Count != 1 || template.ZoneKeys[0] != ZoneId ||
                    template.CellX != 2 || template.CellY != 2)
                    return Result(false, "Expected the bounded retail Hadir world definition.");
                var before = WorldManager.Instance.GetWorlds().Select(world => world.Id).ToHashSet();
                var created = WorldManager.Instance.CreateWorldInstance(template, channelId: 0);
                if (created == null || created.Id == 0 || before.Contains(created.Id) || created.IsDisposed)
                    return Result(false, "World factory did not create a fresh owned copy.");
                Owned.Add(created.Id, created);
                return Result(true);
            }
            if (!Owned.TryGetValue(instanceId, out var owned))
                return Result(false, "Only a copy created by this proof can be removed.");
            if (!WorldManager.Instance.GetWorlds().Any(world => ReferenceEquals(world, owned)) || owned.IsDisposed)
                return Result(false, "Owned copy no longer matches the live World instance.");
            WorldManager.Instance.RemoveWorld(instanceId); // Clears the per-instance saved-spawner cache.
            owned.Dispose(); // Includes transfer-tick unsubscription and ID release.
            Owned.Remove(instanceId);
            if (Retired.Count == 16)
                Retired.RemoveAt(0);
            Retired.Add(new(owned));
            return Result(true);
        }
    }
}
