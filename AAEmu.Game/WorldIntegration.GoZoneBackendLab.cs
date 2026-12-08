#nullable enable
using System.Numerics;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.World.Zones;
using AAEmu.Game.Models.StaticValues;

namespace AAEmu.Game;

public static partial class WorldIntegration
{
    // Exact optional World backend ownership, called on the admitted World
    // thread after Game's own death/loot deadline calculation. A true claim
    // excludes only legacy corpse scheduling; it never replaces Game death.
    // The third argument distinguishes completed DoDie from a loot deadline
    // update (which may itself occur before the outer DoDie tail completes).
    public static Func<Npc, DateTime, bool, bool>? TryHandleGoZoneNpcCorpse { get; set; }

    [ThreadStatic] private static GoZoneCreationScope? _goZoneCreation;

    // Spawn buffs can be announced before AddObject indexes the NPC. Only the
    // exact reserved factory id on this synchronous thread is known here;
    // this query is not a live actor binding or a gameplay authority token.
    public static bool IsGoZoneBackendCreationId(uint objId) =>
        _goZoneCreation is { } creation && creation.Id == objId;

    public static void ValidateGoZoneBackendMappingLab(WorldInstance world, uint ownerZone, uint joinInstance,
        uint runtimeWorld, uint transformInstance, uint spatialZone, uint worldSpawnRoute)
    {
        ArgumentNullException.ThrowIfNull(world);
        if (ownerZone == 0 || ownerZone > int.MaxValue || ownerZone != spatialZone ||
            runtimeWorld == uint.MaxValue || runtimeWorld != transformInstance || world.Id != runtimeWorld ||
            world.Template?.ZoneKeys?.Contains(ownerZone) != true ||
            !WorldManager.Instance.GetWorlds().Any(item => ReferenceEquals(item, world)) ||
            !ReferenceEquals(ResolveWorldForZone(ownerZone, joinInstance), world) ||
            (joinInstance != 0 && joinInstance != world.Id) ||
            ZoneCopySpawnRouteRules.InstanceIdForSpawn(world.Id, transformInstance) != worldSpawnRoute)
            throw new InvalidOperationException("Go backend requires an explicit verified owner/copy/runtime/spatial mapping");
    }

    // A synchronous factory scope only. It never flows through async tasks.
    private sealed class GoZoneCreationScope : IDisposable
    {
        internal readonly WorldInstance World;
        internal readonly uint Id, Template;
        private readonly Action<Npc> _created;
        private readonly GoZoneCreationScope? _prior;
        private readonly int _thread = Environment.CurrentManagedThreadId;
        private bool _disposed, _seen;
        internal Npc? Npc;
        internal GoZoneCreationScope(WorldInstance world, uint id, uint template, Action<Npc> created)
        { World = world; Id = id; Template = template; _created = created; _prior = _goZoneCreation; _goZoneCreation = this; }
        internal void Created(Npc npc)
        {
            if (_seen || _disposed || Environment.CurrentManagedThreadId != _thread ||
                !ReferenceEquals(npc.ParentWorld, World) || npc.ObjId != Id || npc.TemplateId != Template)
                throw new InvalidOperationException("Go backend factory scope mismatch/reentry");
            _seen = true; Npc = npc; _created(npc);
        }
        public void Dispose()
        {
            if (_disposed) return;
            if (_thread != Environment.CurrentManagedThreadId || !ReferenceEquals(_goZoneCreation, this))
                throw new InvalidOperationException("Go backend factory scope must end on its original synchronous thread");
            _goZoneCreation = _prior; _disposed = true;
        }
    }

    // Called from the original Create→Spawn boundary. Outside the opt-in scope
    // the existing factory has exactly its prior behavior.
    private static void ObserveGoZoneBackendCreatedNpc(Npc npc) => _goZoneCreation?.Created(npc);

    public static Npc CreateGoZoneBackendNpcLab(WorldInstance exactWorld, uint ownerZone, uint joinInstance,
        uint id, uint template, float x, float y, float z, float rotation, float scale,
        Action<Npc> beforeSpawn)
    {
        ArgumentNullException.ThrowIfNull(beforeSpawn);
        if (!ZoneAuthority || id == 0 || template == 0 || !float.IsFinite(x) || !float.IsFinite(y) ||
            !float.IsFinite(z) || !float.IsFinite(rotation) || !float.IsFinite(scale) || scale <= 0 ||
            !ReferenceEquals(ResolveWorldForZone(ownerZone, joinInstance), exactWorld) || FindUnitAcrossWorlds(id) != null)
            throw new InvalidOperationException("Go backend original NPC creation preconditions");
        using var scope = new GoZoneCreationScope(exactWorld, id, template, beforeSpawn);
        if (!MirrorZoneNpcSpawn(ownerZone, joinInstance, id, template, x, y, z, rotation, scale) || scope.Npc == null)
            throw new InvalidOperationException("Original MirrorZoneNpcSpawn failed");
        var npc = scope.Npc;
        if (!ReferenceEquals(exactWorld.GetUnit(id), npc) || npc.Transform.InstanceId != exactWorld.Id ||
            WorldManager.Instance.GetZoneId(exactWorld.Template, npc.Transform.World.Position.X, npc.Transform.World.Position.Y) != ownerZone ||
            npc.Transform.ZoneId != ownerZone)
            throw new InvalidOperationException("Go backend NPC spatial/runtime mapping changed during original Spawn");
        return npc;
    }

    public static byte[] BuildGoZoneBackendNpcBodyLab(Npc exactNpc, uint spawnerId, byte member, byte part,
        ushort table, uint groupType, uint groupId, byte groupMember, float localX, float localY, float localZ)
    {
        ArgumentNullException.ThrowIfNull(exactNpc);
        if (!ReferenceEquals(exactNpc.ParentWorld?.GetUnit(exactNpc.ObjId), exactNpc) || exactNpc.GameActorLifeUnavailable)
            throw new InvalidOperationException("Go backend body requires the exact live original NPC");
        return BuildWzNpcStateBody(exactNpc,
            new WzNpcSpawnMetadata(spawnerId, member, part, table, NpcSpawnReasonType.Default, null, 0f,
                groupType, groupId, groupMember), null, 0f, false, false,
            new Vector3(localX, localY, localZ), forceLocalPlacement: true);
    }

    public static void DeleteGoZoneBackendNpcLab(Npc exactNpc)
    {
        ArgumentNullException.ThrowIfNull(exactNpc);
        var indexed = exactNpc.ParentWorld?.GetUnit(exactNpc.ObjId);
        if (indexed != null && !ReferenceEquals(indexed, exactNpc))
            throw new InvalidOperationException("A different World life owns this NPC id");
        CancelNpcHandoff(exactNpc.ObjId);
        exactNpc.ParentWorld?.SpawnManager?.CancelDespawn(exactNpc);
        // ObjectId ownership stays with the World backend ledger, not Delete
        // and never an H4 ACK. No death/credit is synthesized.
        exactNpc.Delete();
    }
}
