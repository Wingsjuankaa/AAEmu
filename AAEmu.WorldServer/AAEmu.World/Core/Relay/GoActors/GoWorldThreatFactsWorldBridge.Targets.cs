#nullable enable
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoWorldThreatFactsWorldBridge
{
    // A bounded scan of the existing binding store, not an ID-based authority
    // lookup or another actor dictionary. Closed bindings remain available for
    // exact local cleanup before Dispose unlinks them; the caller checks live
    // Directory identity separately when admitting a new action.
    internal bool TryGetSceneActorReference(ulong token, uint id, GoActorKind kind,
        out Unit unit, out GoWorldDirectLifeHandle life)
    {
        lock (_gate)
        {
            foreach (var binding in _actors.Values)
                if (binding.ObjId == id && binding.Life.Token == token && binding.Life.Kind == kind)
                { unit = binding.Unit; life = binding.Life; return true; }
        }
        unit = null!; life = default; return false;
    }
    internal void PreflightSceneReplicaCleanup(Unit exactUnit, GoWorldDirectLifeHandle life, Func<Npc, bool> controlledOwner)
    {
        ActorBinding binding; SourceBinding[] cohort;
        lock (_gate)
        {
            if (_closed || _pump != null || _retirement != null || !_actors.TryGetValue(exactUnit, out binding!) || binding.Life != life)
                throw new GoActorProtocolException("Scene replica cleanup requires idle exact binding");
            cohort = _sources.Values.ToArray();
        }
        Validate(binding, exactUnit.ObjId);
        foreach (var source in cohort)
            if (source.Owner.Unit.HasExactGameAggroRelationship(exactUnit) &&
                (source.Owner.Unit is not Npc npc || !controlledOwner(npc)))
                throw new GoActorProtocolException("Scene replica retirement has a non-Scene canonical dependency");
    }
}
