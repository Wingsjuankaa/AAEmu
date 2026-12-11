#nullable enable
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Skills.Templates;
using AAEmu.Game.Utils;

namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoZoneSceneSkillReport(bool Available, ulong Sequence, GoWorldThreatLife Caster,
    GoWorldThreatLife Target, GoSceneBasicSkillOutcome Outcome);

public sealed partial class GoZoneBackendOwner
{
    private GoZoneSceneSkillReport _lastSceneSkill;
    public GoZoneSceneSkillReport LastSceneSkill { get { lock (_gate) return _lastSceneSkill; } }

    // This FIFO item ends after the original synchronous Use. Its application
    // completion is joined OUTSIDE the FIFO, allowing capture/RETIRE/close to
    // proceed while the original scheduler owns the delayed application.
    private async Task BeginSceneBasicActionAsync(Birth birth, GoZoneActionRequest request, GoActorDigest hash, TaskCompletionSource<GoZoneActionAck> pending)
    {
        GoSceneBasicSkillLease? lease = null;
        Birth? admittedBirth = null;
        GoWorldThreatLife target = default;
        try
        {
            await _reservation.DispatchWorld(() =>
            {
                lock (_gate) ValidateAdmittedActionBirthLocked(birth, request);
                var npc = birth.Npc!; ValidateActionUnit(birth, npc);
                if (!TryPrepareBasicPair(birth, npc, request, out var player, out var playerLife, out var template)) return;
                lock (_gate) if (birth.SceneSkill != null || birth.SkillFamilies.Keys.Any(f => !f.ApplicationReceipt.IsCompleted)) return;
                target = SceneLife(playerLife);
                var created = new GoSceneBasicSkillLease(npc, player, _reservation.DispatchWorld,
                    () => ValidateBasicPairOnWorld(birth, npc, player, playerLife, template,
                        request.Target.ThreatRevision != 0), _stop.Token);
                lease = created; admittedBirth = birth;
                lock (_gate) birth.SceneSkill = created;
                var skill = new Skill(template) { GameApplicationLease = created, SuppressZoneSkillRelay = true };
                created.ExecuteUseOnWorld(skill, () => skill.Use(npc, new SkillCasterUnit(npc.ObjId), new SkillCastUnitTarget(player.ObjId), null, false, out _));
            }).ConfigureAwait(false);
            if (lease == null)
                CompleteSceneBasicAction(request, hash, pending, ActionAck(request, hash, GoZoneActionStatus.RejectedBeforeCommit));
            else
                _ = FinishSceneBasicActionAsync(admittedBirth!, lease, target, request, hash, pending);
        }
        catch (Exception e)
        {
            if (lease != null && admittedBirth != null)
                _ = FinishSceneBasicActionAsync(admittedBirth, lease, target, request, hash, pending);
            FailSceneBasicAction(pending, e);
            throw; // Existing FIFO failure path also observes this exception.
        }
    }
    private bool TryPrepareBasicPair(Birth birth, Npc npc, GoZoneActionRequest request,
        out Character player, out GoWorldDirectLifeHandle playerLife, out SkillTemplate template)
    {
        player = null!; playerLife = default; template = null!;
        if (birth.Source == null || !ReferenceEquals(npc.GameAggroFacts, birth.Source) || npc.SkillTask != null) return false;
        var source = birth.Source.Summary;
        if (!source.Capturing || source.Unsynced || !source.AuthorityAttached || source.StreamId != birth.Stream) return false;
        if (!MatchesSceneThreatRevision(birth, request.Target.ThreatRevision)) return false;
        if (!GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc) || request.Target.SkillId != 2 || npc.Template.BaseSkillId != 2 || !birth.SceneTargetActive ||
            !TargetKeyMatches(birth.SceneTarget, request.Target) ||
            !TrySceneTargetReference(request.Target, out player, out playerLife) || SceneLife(playerLife) != birth.SceneTarget ||
            !TrySceneBaseline(npc, birth.Life, request.BaselineRevision, out var npcDigest, out _) ||
            !TrySceneBaseline(player, playerLife, request.Target.ObservationRevision, out var targetDigest, out _) ||
            GoSceneActionProtocolWire.PairBaselineDigest(npcDigest, targetDigest) != request.BaselineDigest) return false;
        if (npc.TemplateId != 8172 && !GoSceneAggressiveRoamingTemplateGuard.HasDirectRelationship(npc, player) && !TryCaptureReactiveSceneCredits(birth, npc, player, request.Target.ThreatRevision,
                request.Target.ThreatRevision != 0, out _)) return false;
        template = SkillManager.Instance.GetSkillTemplate(2);
        if (template is not { Id: 2, CastingTime: 0, ChannelingTime: 0, Plot: null, PlotOnly: false, UseAnimTime: true } ||
            npc.GameActorLifeUnavailable || player.GameActorLifeUnavailable || npc.Hp <= 0 || player.Hp <= 0 ||
            !ReferenceEquals(npc.CurrentTarget, player) || !ReferenceEquals(npc.CurrentAggroTarget, player) || !npc.IsInBattle ||
            npc.Faction == null || player.Faction == null || !npc.CanAttack(player) || !npc.CanSeeTarget(player) ||
            !BasicRangeOnWorld(npc, player, template) || !MathUtil.IsFront(npc, player)) return false;
        return true;
    }
    private static bool BasicRangeOnWorld(Npc npc, Character player, SkillTemplate template)
    {
        // Keep the World guard even though Skill.Use bypasses Zone NPC range.
        // Share the original Game weapon-slot branch; an empty hand additionally
        // requires an actual original pack row and the loaded fist0 source.
        if (template.WeaponSlotForRangeId != 15 ||
            !GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc, out var band)) return false;
        var distance = npc.GetDistanceTo(player, true);
        return float.IsFinite(distance) && SkillRangeRules.Check(distance, band) == null;
    }
    private void ValidateBasicPairOnWorld(Birth birth, Npc npc, Character player, GoWorldDirectLifeHandle playerLife, SkillTemplate template,
        bool certifiedReactive)
    {
        RequireCurrent();
        lock (_gate)
            if (!_births.TryGetValue(birth.Id, out var current) || !ReferenceEquals(current, birth) || !ReferenceEquals(birth.Npc, npc) || !birth.Live ||
                birth.SceneTarget != SceneLife(playerLife) || !birth.SceneTargetActive)
                throw new GoActorProtocolException("Basic application lost its exact owner/target identity");
        // Retiring intent is allowed until CancelAndDrain joins already admitted
        // callbacks. Game life/World index must still be intact until then.
        if (npc.GameActorLifeUnavailable || !ReferenceEquals(npc.ParentWorld, _reservation.World) || !ReferenceEquals(_reservation.World.GetBaseUnit(npc.ObjId), npc) ||
            !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, npc.ObjId, out var live) || GoWorldDirectLifeHandle.From(live) != birth.Life)
            throw new GoActorProtocolException("Basic application lost the exact NPC life");
        ValidateBackendPlayerLife(player, playerLife);
        _ = SceneObservation(npc, Ticket.Mapping);
        if (!GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc) || npc.Hp <= 0 || player.Hp <= 0 || !ReferenceEquals(npc.CurrentTarget, player) || !ReferenceEquals(npc.CurrentAggroTarget, player) || !npc.IsInBattle ||
            (npc.TemplateId != 8172 && !GoSceneAggressiveRoamingTemplateGuard.HasDirectRelationship(npc, player) && !TryCaptureReactiveSceneCredits(birth, npc, player,
                birth.Source?.Summary.WorldRevision ?? 0, certifiedReactive, out _)) ||
            npc.Template.BaseSkillId != 2 || !ReferenceEquals(SkillManager.Instance.GetSkillTemplate(2), template) ||
            npc.Faction == null || player.Faction == null || !npc.CanAttack(player) || !npc.CanSeeTarget(player) ||
            !BasicRangeOnWorld(npc, player, template))
            throw new GoActorProtocolException("Basic application current World pair unsupported");
        // FrontOnly is checked by the lease in exactly the original operand
        // order. No old H4 revision/digest is required during an animation.
    }
    private async Task FinishSceneBasicActionAsync(Birth birth, GoSceneBasicSkillLease lease, GoWorldThreatLife target,
        GoZoneActionRequest request, GoActorDigest hash, TaskCompletionSource<GoZoneActionAck> pending)
    {
        try
        {
            var outcome = await lease.Completion.ConfigureAwait(false);
            lock (_gate)
                _lastSceneSkill = new(true, request.Sequence, request.Life, target, outcome);
            if (outcome.Error.Length != 0) throw new InvalidOperationException("Basic application/cleanup failed: " + outcome.Error);
            lock (_gate) if (ReferenceEquals(birth.SceneSkill, lease)) birth.SceneSkill = null;
            var status = !outcome.UseInvoked ? GoZoneActionStatus.RejectedBeforeCommit : outcome.UseAccepted ? GoZoneActionStatus.Applied :
                outcome.OriginalUseResult == SkillResult.CooldownTime && !outcome.BodyEntered ? GoZoneActionStatus.NoChange :
                throw new InvalidOperationException("Original Basic Use failed after invocation: " + outcome.OriginalUseResult);
            CompleteSceneBasicAction(request, hash, pending, ActionAck(request, hash, status));
        }
        catch (Exception e) { FailSceneBasicAction(pending, e); }
    }
    private void CompleteSceneBasicAction(GoZoneActionRequest request, GoActorDigest hash, TaskCompletionSource<GoZoneActionAck> pending, GoZoneActionAck result)
    {
        lock (_gate)
        {
            if (_revoking || _closed) throw new GoPrivateActorClosedException("Basic owner lost before result");
            if (!ReferenceEquals(_actionCompletion, pending)) throw new GoActorProtocolException("Basic completion superseded");
            CacheActionLocked(request, hash, result);
            _actionCompletion = null; _pendingActionHash = default; _pendingActionSequence = 0;
            pending.TrySetResult(result);
        }
    }
    private void FailSceneBasicAction(TaskCompletionSource<GoZoneActionAck> pending, Exception error)
    {
        // Revoke reserves cleanup/current drain before a waiting public Drain
        // can observe this failed action's terminal boundary.
        Revoke("Basic action failed: " + error.GetType().Name);
        lock (_gate)
        {
            if (ReferenceEquals(_actionCompletion, pending)) { _actionCompletion = null; _pendingActionHash = default; _pendingActionSequence = 0; }
            pending.TrySetException(error);
        }
        _ = pending.Task.Exception;
    }
    private async Task CancelSceneSkillAsync(Birth birth)
    {
        // Families include delayed child Uses and companion Plot tasks. Join
        // them even when this birth has no legacy Basic application in flight.
        await CancelOriginalSkillFamiliesAsync(birth).ConfigureAwait(false);
        GoSceneBasicSkillLease? lease; lock (_gate) lease = birth.SceneSkill;
        if (lease == null) return;
        var outcome = await lease.CancelAndDrainAsync().ConfigureAwait(false);
        if (outcome.Error.Length != 0) throw new InvalidOperationException("Basic lease cleanup quarantined: " + outcome.Error);
        lock (_gate) if (ReferenceEquals(birth.SceneSkill, lease)) birth.SceneSkill = null;
    }
    private async Task CancelSceneSkillsForTargetAsync(GoWorldThreatLife target)
    {
        Birth[] affected; lock (_gate) affected = _births.Values.Where(b =>
            b.SceneTarget == target && b.SceneSkill != null || b.SkillFamilies.Values.Contains(target)).ToArray();
        try
        {
            foreach (var birth in affected)
            {
                await CancelOriginalSkillFamiliesAsync(birth, target).ConfigureAwait(false);
                if (birth.SceneTarget == target) await CancelSceneSkillAsync(birth).ConfigureAwait(false);
            }
        }
        finally { Array.Clear(affected); }
    }
    private async Task CancelAllSceneSkillsAsync()
    {
        Birth[] births; lock (_gate) births = _births.Values.Where(b => b.SceneSkill != null || b.SkillFamilies.Count != 0).ToArray();
        var errors = new List<Exception>();
        foreach (var birth in births)
            try { await CancelSceneSkillAsync(birth).ConfigureAwait(false); }
            catch (Exception error) { errors.Add(error); }
        Array.Clear(births);
        if (errors.Count != 0) throw new AggregateException("Basic leases require explicit cleanup repair", errors);
    }
}
