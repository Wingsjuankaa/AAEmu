using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

// Admission predicate only. It never resolves Units, grants a skill lease or
// replaces the World-dispatcher identity/visibility/credit checks.
public static class GoSceneThreatRevisionGuard
{
    public static bool Matches(ulong proposed, ulong stream, GameAggroFactsSummary source,
        GoWorldDirectLifeHandle owner, GoWorldThreatSync? replicated) =>
        proposed is > 0 and <= GoActorProtocolWire.MaxSequence &&
        source.Capturing && source.AuthorityAttached && !source.Unsynced && !source.OwnerDead &&
        source.StreamId == stream && stream != 0 && source.WorldRevision == proposed &&
        replicated is { State: GoWorldThreatSyncState.Confirmed, OwnerDead: false } confirmed &&
        confirmed.Owner == owner && confirmed.WorldRevision == proposed;
}
