using AAEmu.Game;
using AAEmu.Game.Core.Managers.World;
using AAEmu.World.Core.Relay;

// This probe links the production ownership/lifecycle gate. World allocation,
// players, peers and Dispose are explicit stubs; real World copies are tested
// separately in the private integration proof.
var checks = 0;
void Check(bool ok, string message)
{
    if (!ok) throw new InvalidOperationException(message);
    checks++;
}
var manager = WorldManager.Instance;
Environment.SetEnvironmentVariable("AAEMU_ZONEGO_LAB_INSTANCES", null);
WorldIntegration.ZoneAuthority = true;
Check(!ZoneGoLabInstances.Execute("create", 0).Success && manager.Worlds.Count == 0, "disabled gate allocated");
Check(!ZoneGoLabInstances.CollectRetired().Success, "disabled diagnostic collected");
Environment.SetEnvironmentVariable("AAEMU_ZONEGO_LAB_INSTANCES", "1");
WorldIntegration.ZoneAuthority = false;
Check(!ZoneGoLabInstances.Execute("create", 0).Success, "non-World accepted allocation");
WorldIntegration.ZoneAuthority = true;
Check(!ZoneGoLabInstances.Execute("create", 0).Success, "missing peer observer accepted allocation");
WorldIntegration.GetZoneConnectionStatus = () => [];
foreach (var bad in new[] { "", "reset", "DELETE", "list" })
    Check(!ZoneGoLabInstances.Execute(bad, 3).Success, "invalid operation accepted");
manager.Players.Add(new());
Check(!ZoneGoLabInstances.Execute("create", 0).Success, "allocated with a player");
manager.Players.Clear();
WorldIntegration.GetZoneConnectionStatus = () => [new()];
Check(!ZoneGoLabInstances.Execute("create", 0).Success, "allocated with a Zone peer");
WorldIntegration.GetZoneConnectionStatus = () => [];
manager.Template.CellX = 3;
Check(!ZoneGoLabInstances.Execute("create", 0).Success, "unexpected world shape accepted");
manager.Template.CellX = 2;
Parallel.For(0, 12, _ => ZoneGoLabInstances.Execute("create", 0));
var owned = ZoneGoLabInstances.Execute("list", 0);
Check(owned.Success && owned.Instances.Count == 2 && manager.Worlds.Count == 2, "concurrent copies exceeded bound");
Check(!ZoneGoLabInstances.CollectRetired().Success, "collection ran before deleting owned copies");
var ids = owned.Instances.Select(copy => copy.InstanceId).ToArray();
Check(ids[0] != ids[1] && ids.All(id => id != 0), "copies share an instance identity");
Check(!ZoneGoLabInstances.Execute("delete", 0).Success && !ZoneGoLabInstances.Execute("delete", 123456).Success, "deleted unowned world");
WorldIntegration.GetZoneConnectionStatus = () => [new()];
Check(!ZoneGoLabInstances.Execute("delete", ids[0]).Success, "deleted with a Zone peer");
WorldIntegration.GetZoneConnectionStatus = () => [];
manager.Worlds[ids[0]].Npcs.Add(new() { IsZoneMirror = true });
Check(!ZoneGoLabInstances.Execute("delete", ids[0]).Success, "deleted with a live mirror");
manager.Worlds[ids[0]].Npcs.Clear();
var first = manager.Worlds[ids[0]];
Check(ZoneGoLabInstances.Execute("delete", ids[0]).Success && first.DisposeCalls == 1 && manager.Removed.Contains(ids[0]), "owned teardown failed");
Check(!ZoneGoLabInstances.Execute("delete", ids[0]).Success && first.DisposeCalls == 1, "duplicate delete disposed twice");
Check(ZoneGoLabInstances.Execute("delete", ids[1]).Success && manager.Worlds.Count == 0, "second copy did not drain");
Check(ZoneGoLabInstances.Execute("list", 0).Instances.Count == 0, "owned scope retained disposed worlds");
Check(ZoneGoLabInstances.CollectRetired().Success && ZoneGoLabInstances.CollectRetired().RetiredCopies == 2, "retired observation lost weak references");
Console.WriteLine(System.Text.Json.JsonSerializer.Serialize(new { passed = true, checks, linked_production_gate = true, world_allocation_stubbed = true }));

namespace AAEmu.Game
{
    public sealed record WorldZoneGoLabInstanceSnapshot(uint InstanceId, string WorldName, uint ZoneId);
    public sealed record WorldZoneGoLabInstanceResult(bool Success, string Error, IReadOnlyList<WorldZoneGoLabInstanceSnapshot> Instances);
    public static class WorldIntegration
    {
        public static bool ZoneAuthority;
        public static Func<IReadOnlyList<object>>? GetZoneConnectionStatus;
    }
}
namespace AAEmu.Game.Models.Game.World
{
    public sealed class WorldTemplate
    {
        public string Name = "instance_hadir_farm";
        public List<uint> ZoneKeys = [241];
        public int CellX = 2, CellY = 2;
    }
    public sealed class Npc { public bool IsZoneMirror; }
    public sealed class WorldInstance(uint id, WorldTemplate template)
    {
        public uint Id = id;
        public WorldTemplate Template = template;
        public bool IsDisposed;
        public int DisposeCalls;
        public List<Npc> Npcs = [];
        public List<Npc> GetAllNpcs() => Npcs;
        public void Dispose() { IsDisposed = true; DisposeCalls++; }
    }
}
namespace AAEmu.Game.Core.Managers.World
{
    using AAEmu.Game.Models.Game.World;
    public sealed class WorldManager
    {
        public static WorldManager Instance { get; } = new();
        public WorldTemplate Template = new();
        public Dictionary<uint, WorldInstance> Worlds = [];
        public HashSet<uint> Removed = [];
        public List<object> Players = [];
        private uint next = 100;
        public List<object> GetAllCharacters() => Players;
        public IEnumerable<WorldInstance> GetWorlds() => Worlds.Values;
        public WorldTemplate? GetWorldTemplateByName(string name) => name == Template.Name ? Template : null;
        public WorldInstance CreateWorldInstance(WorldTemplate template, uint channelId)
        {
            var world = new WorldInstance(++next, template);
            Worlds.Add(world.Id, world);
            return world;
        }
        public void RemoveWorld(uint id) { Worlds.Remove(id); Removed.Add(id); }
    }
}
