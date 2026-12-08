#nullable enable
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendOwner
{
    // In-process capability only: this does not expand the Scene wire's Basic2
    // contract or activate an AI selector. Callers still need original pretest
    // facts. The owner admits one synchronous Use, then leaves its FIFO free for
    // capture and retirement while the original scheduler runs the descendants.
    public Task<GoWorldSkillExecutionFamily> StartOriginalWorldSkillFamilyAsync(
        GoZoneBackendTicket expectedTicket, GoWorldDirectLifeHandle casterLife,
        GoWorldDirectLifeHandle targetLife, uint skillId)
    {
        RequirePlayerTicket(expectedTicket);
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6 ||
            casterLife.Assignment != Ticket.ActorAssignment || casterLife.Kind != GoActorKind.Npc ||
            targetLife.Assignment != Ticket.ActorAssignment || targetLife.Kind != GoActorKind.Player)
            throw new GoActorProtocolException("Skill family requires the exact Scene NPC and Player lives");
        var completion = new TaskCompletionSource<GoWorldSkillExecutionFamily>(TaskCreationOptions.RunContinuationsAsynchronously);
        _ = Enqueue(async () =>
        {
            GoWorldSkillExecutionFamily? family = null;
            Birth? admittedBirth = null;
            try
            {
                await _reservation.DispatchWorld(() =>
                {
                    RequirePlayerTicket(expectedTicket);
                    Birth birth;
                    lock (_gate)
                    {
                        if (!_births.TryGetValue(casterLife.ObjId, out birth!) || birth.Life != casterLife ||
                            !birth.Live || birth.RetireRequested || birth.Retiring || birth.Npc == null ||
                            birth.SceneSkill != null || birth.SkillFamilies.Count >= _reservation.Options.QueueCapacity ||
                            birth.SkillFamilies.Keys.Any(f => !f.ApplicationReceipt.IsCompleted))
                            throw new GoActorProtocolException("Skill family caster unavailable or application pending");
                    }
                    var npc = birth.Npc!;
                    if (!_bridge.TryGetSceneActorReference(targetLife.Token, targetLife.ObjId, targetLife.Kind,
                            out var target, out var actualTargetLife) || actualTargetLife != targetLife || target is not Character player)
                        throw new GoActorProtocolException("Skill family target life unavailable");
                    ValidateActionUnit(birth, npc);
                    ValidateBackendPlayerLife(player, targetLife);
                    ValidateSkillFamilyLivesOnWorld(birth, npc, player, targetLife, npc, player);
                    var source = birth.Source?.Summary;
                    if (source == null || !ReferenceEquals(npc.GameAggroFacts, birth.Source) ||
                        !source.Value.Capturing || source.Value.Unsynced || !source.Value.AuthorityAttached ||
                        source.Value.StreamId != birth.Stream || npc.SkillTask != null || npc.Hp <= 0 || player.Hp <= 0 ||
                        birth.SceneTarget != SceneLife(targetLife) || !birth.SceneTargetActive ||
                        !ReferenceEquals(npc.CurrentTarget, player) || !ReferenceEquals(npc.CurrentAggroTarget, player) ||
                        !npc.IsInBattle || npc.Faction == null || player.Faction == null ||
                        !npc.CanAttack(player) || !npc.CanSeeTarget(player))
                        throw new GoActorProtocolException("Skill family current World pair unsupported");
                    var template = SkillManager.Instance.GetSkillTemplate(skillId);
                    if (template == null || template.WeaponSlotForRangeId > 0)
                        throw new GoActorProtocolException("Skill family requires a qualified template range");
                    var skill = new Skill(template) { SuppressZoneSkillRelay = true };
                    // Original Use bypasses range for Zone mirrors. Resolve its
                    // non-weapon branch before Use mutates any state; delayed
                    // effects keep their original range/target semantics.
                    var min = npc.ApplySkillModifiers(skill, SkillAttribute.MinRange, template.MinRange);
                    var max = npc.ApplySkillModifiers(skill, SkillAttribute.Range, template.MaxRange);
                    var distance = npc.GetDistanceTo(player, true);
                    if (!double.IsFinite(min) || !double.IsFinite(max) || !float.IsFinite(distance) ||
                        min < 0 || max <= 0 || SkillRangeRules.Check(distance, SkillRangeRules.Band.Of(min, max)) != null)
                        throw new GoActorProtocolException("Skill family outside original template range");
                    family = new(npc, player, _reservation.DispatchWorld,
                        (caster, resolvedTarget) => ValidateSkillFamilyLivesOnWorld(birth, npc, player, targetLife, caster, resolvedTarget),
                        _stop.Token);
                    // The profile check precedes original Use. Reject unsupported
                    // channel graphs without entering their cancellation path.
                    var admitted = new Skill(template) { GameApplicationLease = family.RootLease, SuppressZoneSkillRelay = true };
                    if (!family.RootLease.AcceptsOriginalSkill(admitted))
                        throw new GoActorProtocolException("Skill family original profile is not qualified");
                    lock (_gate) birth.SkillFamilies.Add(family, SceneLife(targetLife));
                    admittedBirth = birth;
                    family.ExecuteRootUseOnWorld(admitted, () => admitted.Use(npc, new SkillCasterUnit(npc.ObjId),
                        new SkillCastUnitTarget(player.ObjId), null, false, out _));
                }).ConfigureAwait(false);
                // Drain rejects an await from a World callback. Start this join
                // only after the synchronous producer has left that admission.
                _ = ObserveOriginalSkillFamilyAsync(admittedBirth!, family!);
                completion.TrySetResult(family!);
            }
            catch (Exception failure)
            {
                completion.TrySetException(failure);
                _ = completion.Task.Exception;
                // Once constructed, even a rejected producer owns a family and
                // must close it outside World before propagating uncertainty.
                if (family != null)
                {
                    await family.CancelAndDrainAsync().ConfigureAwait(false);
                    if (admittedBirth != null || failure is not GoActorProtocolException) throw;
                }
                if (failure is not GoActorProtocolException) throw;
            }
        });
        return completion.Task;
    }

    private void ValidateSkillFamilyLivesOnWorld(Birth birth, Npc npc, Character player,
        GoWorldDirectLifeHandle playerLife, BaseUnit caster, BaseUnit target)
    {
        // Cleanup remains legal during owner revocation/retirement. The family
        // admission fence closes gameplay first; both exact World lives remain
        // registered until its complete drain has joined every original task.
        lock (_gate)
            if (!_births.TryGetValue(birth.Id, out var current) || !ReferenceEquals(current, birth) ||
                !ReferenceEquals(birth.Npc, npc) || !birth.Live)
                throw new GoActorProtocolException("Skill family lost the exact owner birth");
        if ((!ReferenceEquals(caster, npc) && !ReferenceEquals(caster, player)) ||
            (!ReferenceEquals(target, npc) && !ReferenceEquals(target, player)) || npc.GameActorLifeEnded ||
            !ReferenceEquals(npc.ParentWorld, _reservation.World) || !ReferenceEquals(_reservation.World.GetBaseUnit(npc.ObjId), npc) ||
            !_bridge.TryGetSceneActorReference(birth.Life.Token, npc.ObjId, GoActorKind.Npc, out var exactNpc, out var boundNpcLife) ||
            !ReferenceEquals(exactNpc, npc) || boundNpcLife != birth.Life)
            throw new GoActorProtocolException("Skill family exact operands/NPC life changed");
        // Directory readiness can disappear when the peer/owner closes, while
        // its exact local bindings still own cleanup. Never resolve a reused id
        // or require transport readiness to join Skill.Stop/Plot cancellation.
        _ = CaptureBackendPlayer(player);
        if (!_bridge.TryGetSceneActorReference(playerLife.Token, player.ObjId, GoActorKind.Player,
                out var exactPlayer, out var boundPlayerLife) || !ReferenceEquals(exactPlayer, player) || boundPlayerLife != playerLife)
            throw new GoActorProtocolException("Skill family exact Player binding changed");
    }

    private async Task ObserveOriginalSkillFamilyAsync(Birth? birth, GoWorldSkillExecutionFamily? family)
    {
        try
        {
            await family!.DrainAsync().ConfigureAwait(false);
            if (family.Summary.Error.Length != 0)
                throw new InvalidOperationException("World skill family failed: " + family.Summary.Error);
            lock (_gate) birth!.SkillFamilies.Remove(family);
        }
        catch (Exception failure) { Revoke("World skill family requires cleanup: " + failure.GetType().Name); }
        finally { birth = null; family = null; }
    }

    private async Task CancelOriginalSkillFamiliesAsync(Birth birth, GoWorldThreatLife? target = null)
    {
        GoWorldSkillExecutionFamily[] families;
        lock (_gate) families = birth.SkillFamilies.Where(p => target == null || p.Value == target.Value).Select(p => p.Key).ToArray();
        var errors = new List<Exception>();
        try
        {
            foreach (var family in families)
                try
                {
                    await family.CancelAndDrainAsync().ConfigureAwait(false);
                    if (family.Summary.Error.Length != 0) throw new InvalidOperationException("World skill family cleanup failed: " + family.Summary.Error);
                    lock (_gate) birth.SkillFamilies.Remove(family);
                }
                catch (Exception failure) { errors.Add(failure); }
        }
        finally { Array.Clear(families); }
        if (errors.Count != 0) throw new AggregateException("World skill families require explicit cleanup repair", errors);
    }

    private async Task DrainOriginalSkillFamiliesAsync()
    {
        GoWorldSkillExecutionFamily[] families;
        lock (_gate) families = _births.Values.SelectMany(b => b.SkillFamilies.Keys).ToArray();
        try
        {
            foreach (var family in families)
            {
                await family.DrainAsync().ConfigureAwait(false);
                if (family.Summary.Error.Length != 0) throw new InvalidOperationException("World skill family failed: " + family.Summary.Error);
            }
        }
        finally { Array.Clear(families); }
    }
}
