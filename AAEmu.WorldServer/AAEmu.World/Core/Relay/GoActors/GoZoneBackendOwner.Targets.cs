#nullable enable
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.StaticValues;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendOwner
{
    private static GoWorldThreatLife SceneLife(GoWorldDirectLifeHandle life) => new(life.Token, life.ObjId, life.Kind, life.SnapshotSha256);
    private bool TrySceneTargetReference(GoSceneActionTarget target, out Character player, out GoWorldDirectLifeHandle life)
    {
        player = null!;
        if (!_bridge.TryGetSceneActorReference(target.Token, target.ObjId, target.Kind, out var unit, out life) || unit is not Character character ||
            life.Assignment != Ticket.ActorAssignment || !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, target.ObjId, out var live) || GoWorldDirectLifeHandle.From(live) != life ||
            character.GameActorLifeUnavailable || !ReferenceEquals(character.ParentWorld, _reservation.World) ||
            !ReferenceEquals(_reservation.World.GetBaseUnit(target.ObjId), character)) return false;
        player = character; return true;
    }
    private static GoActorObservationValue SceneObservation(Unit unit, GoZoneBackendMapping mapping)
    {
        var s = GameActorObservationLab.Capture(unit, new(mapping.RuntimeWorldId, mapping.TransformInstanceId, mapping.SpatialZoneId));
        return SceneObservation(s);
    }
    private static GoActorObservationValue SceneObservation(GameActorObservationLabValue s)
    {
        var flags = (s.Dead ? GoActorObservationFlags.Dead : 0) | (s.Visible ? GoActorObservationFlags.Visible : 0) |
            (s.Stealth ? GoActorObservationFlags.Stealth : 0) | (s.NoFight ? GoActorObservationFlags.NoFight : 0) | (s.Returning ? GoActorObservationFlags.Returning : 0);
        return new(s.Scope.RuntimeWorldId, 1, flags, s.Hp, s.Mp, s.Scale,
            new(s.WorldPosition.X, s.WorldPosition.Y, s.WorldPosition.Z), new(s.WorldRotationRadians.X, s.WorldRotationRadians.Y, s.WorldRotationRadians.Z));
    }
    private bool TrySceneBaseline(Unit unit, GoWorldDirectLifeHandle life, ulong revision, out GoActorDigest digest, out GoActorObservationValue value)
    {
        digest = default; value = default;
        if (!_directory.TryGetActorObservationSync(life, out var sync) || sync.State != GoWorldThreatSyncState.Confirmed || sync.WorldStateRevision != revision) return false;
        try { value = SceneObservation(unit, Ticket.Mapping); }
        catch (InvalidOperationException) { return false; }
        digest = GoSceneActionProtocolWire.ActorBaselineDigest(Ticket.ActorAssignment.Epoch, Ticket.ActorAssignment.Endpoint, SceneLife(life), revision, value);
        return true;
    }

    // Entire method runs synchronously on the SAME quiescent World dispatcher.
    // A callback failure after mutation is uncertain and propagates fail-close;
    // it is never disguised as a RejectedBeforeCommit receipt.
    private GoZoneActionAck ExecuteSceneTargetAction(Birth birth, Npc npc, GoZoneActionRequest request, GoActorDigest hash)
    {
        var rejected = ActionAck(request, hash, GoZoneActionStatus.RejectedBeforeCommit);
        if (request.Kind == GoZoneActionKind.UseBasicSkill) return rejected; // BASIC uses its separate asynchronous lease path, never this synchronous target branch.
        var source = birth.Source;
        if (source == null || !ReferenceEquals(npc.GameAggroFacts, source)) return rejected;
        var sourceState = source.Summary;
        if (!sourceState.Capturing || !sourceState.AuthorityAttached || sourceState.Unsynced || sourceState.StreamId != birth.Stream) return rejected;
        if (!MatchesSceneThreatRevision(birth, request.Target.ThreatRevision)) return rejected;
        if (!TrySceneBaseline(npc, birth.Life, request.BaselineRevision, out var npcDigest, out var npcValue)) return rejected;
        if (request.Kind == GoZoneActionKind.ClearTarget)
        {
            if (npcDigest != request.BaselineDigest || !TargetKeyMatches(birth.SceneTarget, request.Target)) return rejected;
            if (!birth.SceneTargetActive) return ActionAck(request, hash, GoZoneActionStatus.NoChange);
            var found = _bridge.TryGetSceneActorReference(request.Target.Token, request.Target.ObjId, request.Target.Kind, out var exactTarget, out var targetLife) &&
                SceneLife(targetLife) == birth.SceneTarget;
            if (!found)
            {
                // Retired counterpart: only a previously drained exact key can
                // clear idempotently. Never resolve a reused ObjId as that life.
                if (npc.CurrentTarget != null || npc.CurrentAggroTarget != null || npc.AggroTable.ContainsKey(request.Target.ObjId)) return rejected;
                birth.SceneTargetActive = false; RequestSceneFacts(birth);
                return ActionAck(request, hash, GoZoneActionStatus.NoChange);
            }
            if ((npc.CurrentTarget != null && !ReferenceEquals(npc.CurrentTarget, exactTarget)) ||
                (npc.CurrentAggroTarget != null && !ReferenceEquals(npc.CurrentAggroTarget, exactTarget))) return rejected;
            var changed = ClearSceneRelationship(birth, npc, exactTarget);
            birth.SceneTargetActive = false; RequestSceneFacts(birth);
            return ActionAck(request, hash, changed ? GoZoneActionStatus.Applied : GoZoneActionStatus.NoChange);
        }

        // Guard8172 and the explicit aggressive original1598 source can acquire
        // with Direct+1. Passive sources still require canonical Damage.
        var reactiveRoaming = IsOriginalReactiveTemplate(npc);
        var aggressiveRoaming = GoSceneAggressiveRoamingTemplateGuard.Matches(npc);
        if (npc.TemplateId != 8172 && !reactiveRoaming && !aggressiveRoaming) return rejected;
        if (!GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)) return rejected;

        if (!TrySceneTargetReference(request.Target, out var player, out var playerLife) ||
            !TrySceneBaseline(player, playerLife, request.Target.ObservationRevision, out var playerDigest, out var playerValue) ||
            GoSceneActionProtocolWire.PairBaselineDigest(npcDigest, playerDigest) != request.BaselineDigest) return rejected;
        var blocked = GoActorObservationFlags.Dead | GoActorObservationFlags.NoFight | GoActorObservationFlags.Returning;
        if ((npcValue.Flags & blocked) != 0 || (playerValue.Flags & blocked) != 0 || npc.Hp <= 0 || player.Hp <= 0 ||
            npc.Faction == null || player.Faction == null || !npc.CanAttack(player) || !npc.CanSeeTarget(player)) return rejected;
        var certified = reactiveRoaming && request.Target.ThreatRevision != 0;
        ReactiveSceneCredit[] credits = [];
        if (reactiveRoaming && !TryCaptureReactiveSceneCredits(birth, npc, player, request.Target.ThreatRevision, certified, out credits)) return rejected;
        var target = SceneLife(playerLife);
        if (birth.SceneTargetActive && birth.SceneTarget == target && npc.IsInBattle && ReferenceEquals(npc.CurrentTarget, player) && ReferenceEquals(npc.CurrentAggroTarget, player) && npc.HasExactGameAggroRelationship(player))
            return ActionAck(request, hash, GoZoneActionStatus.NoChange);
        // Preserve the old single-source/guard compatibility gate. Certified
        // reactive attention may switch while both original credits remain.
        if (!certified && ((npc.CurrentTarget != null && !ReferenceEquals(npc.CurrentTarget, player)) ||
            (npc.CurrentAggroTarget != null && !ReferenceEquals(npc.CurrentAggroTarget, player)) ||
            (birth.SceneTarget.Token != 0 && birth.SceneTarget != target && npc.AggroTable.ContainsKey(birth.SceneTarget.ObjId)))) return rejected;
        if (certified && !HasRecordedSceneAttention(birth, npc, player)) return rejected;
        if (npc.AggroTable.TryGetValue(player.ObjId, out var beforeRow) && !ReferenceEquals(beforeRow.Owner, player)) return rejected;
        if (beforeRow == null && npc.AggroTable.Count >= _reservation.Options.MaxRows) return rejected;
        if (aggressiveRoaming)
        {
            // This is the original fresh/no-existing-row near branch. Never
            // add Direct to a Damage relationship or use an old level read.
            var raw61 = npc.CalculateWithBonuses(0, UnitAttribute.AggroRangeMul);
            if (beforeRow != null || !npc.AggroTable.IsEmpty || npc.Level > 127 || player.Level > 127 ||
                !double.IsFinite(raw61) || Math.Truncate(raw61) != raw61 || raw61 < int.MinValue || raw61 > int.MaxValue ||
                (double)(float)raw61 != raw61 ||
                !GoSceneAggressiveRoamingTemplateGuard.NearRangeAllowed(npcValue.WorldPosition, playerValue.WorldPosition,
                    (int)raw61, (byte)npc.Level, (byte)player.Level)) return rejected;
        }
        if (reactiveRoaming)
        {
            // Attention changes never clear the prior relation or add Direct.
            // A live original application must finish before retargeting.
            if (npc.SkillTask != null || beforeRow == null) return rejected;
            lock (_gate) if (birth.SceneSkill != null || birth.SkillFamilies.Keys.Any(f => !f.ApplicationReceipt.IsCompleted)) return rejected;
            ValidateActionUnit(birth, npc); ValidateBackendPlayerLife(player, playerLife);
            birth.SceneTarget = target; birth.SceneTargetActive = true;
            npc.CurrentAggroTarget = player; npc.SetTarget(player); npc.IsInBattle = true;
            ValidateActionUnit(birth, npc); ValidateBackendPlayerLife(player, playerLife);
            ValidateReactiveCreditsUnchanged(birth, npc, player, request.Target.ThreatRevision, certified, credits);
            if (!ReferenceEquals(npc.CurrentTarget, player) || !ReferenceEquals(npc.CurrentAggroTarget, player) || !npc.IsInBattle)
                throw new GoActorProtocolException("reactive target changed canonical Damage credit");
            RequestSceneFacts(birth);
            return ActionAck(request, hash, GoZoneActionStatus.Applied);
        }
        // This is the explicitly qualified first cohort. The original World
        // arithmetic is identity at these fresh factors, producing raw +1.
        if (BitConverter.SingleToUInt32Bits(player.AggroMul) != 0x42c80000 || BitConverter.SingleToUInt32Bits(npc.IncomingAggroMul) != 0x42c80000) return rejected;
        var before = beforeRow?.GetComponents() ?? default;
        ValidateActionUnit(birth, npc); ValidateBackendPlayerLife(player, playerLife);
        npc.AddUnitAggro(AggroKind.Etc, player, 1);
        if (!npc.AggroTable.TryGetValue(player.ObjId, out var afterRow) || !ReferenceEquals(afterRow.Owner, player) ||
            afterRow.GetComponents() != new AggroComponents(before.Damage, before.Heal, unchecked(before.Direct + 1)))
            throw new GoActorProtocolException("canonical target Direct commit unsupported");
        birth.SceneTarget = target; birth.SceneTargetActive = true; // Before reentrant original target/battle callbacks.
        npc.CurrentAggroTarget = player; npc.SetTarget(player); npc.IsInBattle = true;
        ValidateActionUnit(birth, npc); ValidateBackendPlayerLife(player, playerLife);
        if (!ReferenceEquals(npc.CurrentTarget, player) || !ReferenceEquals(npc.CurrentAggroTarget, player) || !npc.IsInBattle)
            throw new GoActorProtocolException("canonical target publication changed");
        return ActionAck(request, hash, GoZoneActionStatus.Applied);
    }
    private bool MatchesSceneThreatRevision(Birth birth, ulong revision)
    {
        // ZSR1 compatibility is retained only for the existing single-source arm;
        // certified multi-source admission requires this versioned nonzero fence.
        if (revision == 0) return true;
        return birth.Source != null && GoSceneThreatRevisionGuard.Matches(revision, birth.Stream, birth.Source.Summary,
            birth.Life, _directory.TryGetWorldThreatSync(birth.Life, out var sync) ? sync : null);
    }

    private static bool TargetKeyMatches(GoWorldThreatLife life, GoSceneActionTarget key) => life.Token != 0 && life.Token == key.Token && life.ObjId == key.ObjId && life.Kind == key.Kind;
    private static bool ClearSceneRelationship(Birth birth, Npc npc, Unit exactTarget)
    {
        var changed = npc.HasExactGameAggroRelationship(exactTarget) || ReferenceEquals(npc.CurrentTarget, exactTarget) || ReferenceEquals(npc.CurrentAggroTarget, exactTarget);
        if (npc.HasExactGameAggroRelationship(exactTarget)) npc.ClearAggroOfUnit(exactTarget);
        if (ReferenceEquals(npc.CurrentAggroTarget, exactTarget)) npc.CurrentAggroTarget = null;
        if (ReferenceEquals(npc.CurrentTarget, exactTarget)) npc.SetTarget(null);
        if (npc.AggroTable.IsEmpty) npc.IsInBattle = false;
        if (npc.HasExactGameAggroRelationship(exactTarget) || ReferenceEquals(npc.CurrentTarget, exactTarget) || ReferenceEquals(npc.CurrentAggroTarget, exactTarget))
            throw new GoActorProtocolException("canonical Scene clear reentered its old target");
        return changed;
    }
    private static void RequestSceneFacts(Birth birth)
    {
        if (birth.Source == null || !ReferenceEquals(birth.Npc?.GameAggroFacts, birth.Source) || !birth.Source.RequestCurrentSnapshot(birth.Stream))
            throw new GoActorProtocolException("canonical target snapshot cannot be published");
    }
    private void ClearSceneTargetsForPlayerRetirement(Character player, GoWorldDirectLifeHandle life)
    {
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6) return;
        PreflightSceneTargetsForPlayerRetirement(player, life);
        var key = SceneLife(life);
        Birth[] affected;
        lock (_gate) affected = _births.Values.Where(b => b.SceneTarget == key && b.SceneTargetActive ||
            b.Npc is { } npc && GoSceneSoloRoamingTemplateGuard.HasAttachedRelationshipForCleanup(npc, b.Source, player)).ToArray();
        try
        {
            foreach (var birth in affected)
            {
                var npc = birth.Npc ?? throw new GoActorProtocolException("Scene target owner disappeared");
                ValidateActionUnit(birth, npc);
                ClearSceneRelationship(birth, npc, player);
                // An inactive credit's EOF cannot erase another Player's attention.
                if (birth.SceneTarget == key) birth.SceneTargetActive = false; // Retain key for Clear-after-RETIRE NoChange.
                RequestSceneFacts(birth);
            }
        }
        catch (Exception e) { throw new InvalidOperationException("Scene canonical retirement cleanup failed after preflight", e); }
    }
    private void PreflightSceneTargetsForPlayerRetirement(Character player, GoWorldDirectLifeHandle life)
    {
        var key = SceneLife(life);
        bool Controlled(Npc owner)
        {
            lock (_gate) return _births.TryGetValue(owner.ObjId, out var b) && ReferenceEquals(b.Npc, owner) &&
                (b.SceneTarget == key && b.SceneTargetActive ||
                    GoSceneSoloRoamingTemplateGuard.HasAttachedRelationshipForCleanup(owner, b.Source, player));
        }
        _bridge.PreflightSceneReplicaCleanup(player, life, Controlled);
    }
    private void ClearSceneReferencesAfterNpcLifeEnd(Birth birth)
    {
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6 || birth.Npc is not { } npc) return;
        if (!npc.GameActorLifeEnded) throw new GoActorProtocolException("Scene NPC reference cleanup requires finalized World life");
        if (npc.CurrentAggroTarget != null) npc.CurrentAggroTarget = null;
        if (npc.CurrentTarget != null) npc.SetTarget(null);
        if (npc.AggroTable.IsEmpty) npc.IsInBattle = false;
        birth.SceneTargetActive = false; birth.SceneTarget = default;
    }
}
