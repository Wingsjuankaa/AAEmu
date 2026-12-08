using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Items.Actions;
using AAEmu.Game.Models.Game.Skills.Effects;
using AAEmu.Game.Models.Game.Skills.Plots.Tree;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.MechanicsSandbox;

namespace AAEmu.Game.Models.Game.Skills.Plots;

public class Plot
{
    public uint Id { get; set; }
    public uint TargetTypeId { get; set; }

    // Probably not needed anymore
    public PlotEventTemplate EventTemplate { get; set; }

    public PlotTree Tree { get; set; }

    public async Task RunAsync(BaseUnit caster, SkillCaster casterCaster, BaseUnit target, SkillCastTarget targetCaster,
        SkillObject skillObject, Skill skill, ushort castTlId = 0, IGameSkillPlotExecutionLease executionLease = null)
    {
        PlotState state = null;
        Exception failure = null;
        try
        {
            void Setup()
            {
                if (caster is not Unit casterUnit)
                {
                    if (executionLease != null)
                        throw new InvalidOperationException("Leased plot requires its exact Unit caster");
                    return;
                }
                using var sandboxExecution = MechanicsSandboxExecution.EnterScheduled(caster, skill.SandboxExecutionStamp);
                if (!sandboxExecution.Allowed)
                {
                    if (executionLease != null)
                        throw new InvalidOperationException("Leased plot lost its original sandbox admission");
                    return;
                }
                state = BindState(casterUnit, casterCaster, target, targetCaster, skillObject, skill, castTlId, executionLease);
            }
            if (executionLease != null)
                await executionLease.RunWorldAsync(Setup).ConfigureAwait(false);
            else
                Setup();
            if (state == null)
                return;
            var runTree = false;
            await state.RunWorldAsync(() =>
            {
                if (skill.Cancelled)
                    state.RequestCancellation();
                if (PlotEndRules.ShouldEndWithoutTree(Tree))
                {
                    if (PlotEndRules.OwnsSkillEnd(skill.Template?.PlotOnly ?? false, skill.ForcePlotGraphOnly, skill.PlayerAuthoredPlotCast))
                        PlotTree.EndPlotWithoutTree(state);
                    else
                        PlotTree.DropPlotState(state);
                }
                else
                    runTree = true;
            }, cleanup: state.CancellationRequested()).ConfigureAwait(false);
            if (runTree)
                await Tree.ExecuteAsync(state).ConfigureAwait(false);

            await state.RunWorldAsync(() =>
            {
                if (casterCaster is SkillItem skillItem && caster is Character player && skillItem.SkillSourceItem != null)
                {
                    if (!state.CancellationRequested())
                        player.ItemUse(skillItem.SkillSourceItem);
                    player.SendPacket(new SCItemTaskSuccessPacket(ItemTaskType.ItemUnlock, [], []));
                }
            }, cleanup: state.CancellationRequested()).ConfigureAwait(false);
        }
        catch (Exception error)
        {
            if (executionLease == null)
                throw;
            failure = error;
        }
        finally
        {
            if (executionLease != null && state != null)
                try
                {
                    await executionLease.RunWorldAsync(() =>
                    {
                        // Closing may win before the first graph/no-tree decision.
                        // Preserve that original end owner rather than inventing
                        // a graph-owned end for a cast-owned empty plot.
                        if (!state.PlotEndStarted && PlotEndRules.ShouldEndWithoutTree(Tree))
                        {
                            if (PlotEndRules.OwnsSkillEnd(skill.Template?.PlotOnly ?? false, skill.ForcePlotGraphOnly, skill.PlayerAuthoredPlotCast))
                                PlotTree.EndPlotWithoutTree(state);
                            else
                                PlotTree.DropPlotState(state);
                        }
                        PlotTree.FinishLeasedState(state);
                        state.DetachExecutionLease();
                    }, cleanup: true).ConfigureAwait(false);
                }
                catch (Exception cleanupFailure)
                {
                    failure = failure == null ? cleanupFailure :
                        new AggregateException("Plot job and final cleanup failed", failure, cleanupFailure);
                }
        }
        if (failure != null)
        {
            if (failure is not OperationCanceledException || !executionLease.IsCancellationRequested)
                executionLease.ReportFailure(failure);
            System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(failure).Throw();
        }
    }

    internal static PlotState BindState(Unit casterUnit, SkillCaster casterCaster, BaseUnit target,
        SkillCastTarget targetCaster, SkillObject skillObject, Skill skill, ushort castTlId = 0,
        IGameSkillPlotExecutionLease executionLease = null)
    {
        // New cast-time or channel plot while the previous one is still on the bar: cancel so
        // anims / projectiles do not stack. Sport-fish holds replace each other immediately but
        // must not tear down the rod channel (plots 809 / 821).
        var prev = casterUnit.ActivePlotState;
        if (!skill.IsBackgroundProc && prev != null && !ReferenceEquals(prev.ActiveSkill, skill))
        {
            var incomingTags = SkillManager.Instance.GetSkillTags(skill.Id);
            var prevSkill = prev.ActiveSkill;
            var prevTags = prevSkill != null ? SkillManager.Instance.GetSkillTags(prevSkill.Id) : null;
            var incomingHold = SportFishCombat.IsFishingHoldSkill(skill.Template.TargetType, incomingTags);
            var prevHold = prevSkill?.Template != null &&
                           SportFishCombat.IsFishingHoldSkill(prevSkill.Template.TargetType, prevTags);
            var incomingCombo = skill.Template != null &&
                                SkillCastOverlapRules.IsInstantComboHit(
                                    skill.Template.CastingTime, skill.Template.CustomGcd);
            var incomingSame = prevSkill != null && prevSkill.Id == skill.Id;
            var previousIsFollowUp = prevSkill != null &&
                                     SkillComboRules.IsComboFollowUpOf(
                                         skill.Id, prevSkill.Id, SkillComboRules.NextFollowUp);
            var incomingIsFollowUp = prevSkill != null &&
                                     SkillComboRules.IsComboFollowUpOf(
                                         prevSkill.Id, skill.Id, SkillComboRules.NextFollowUp);
            var previousMustYield = SkillCastOverlapRules.PreviousPlotMustYield(
                prev.IsCasting, prev.HasFired, prev.WaitingOnChannel || prev.IsChanneling);
            if (SkillCastOverlapRules.ShouldCancelPreviousPlot(
                    previousMustYield,
                    incomingCombo,
                    incomingSame,
                    SportFishCombat.ShouldCancelPreviousPlot(
                        previousMustYield,
                        prevHold,
                        incomingHold),
                    previousIsFollowUp,
                    incomingIsFollowUp))
                prev.RequestCancellation();
        }

        var state = new PlotState(casterUnit, casterCaster, target, targetCaster, skillObject, skill, castTlId, executionLease);
        if (!skill.IsBackgroundProc)
            casterUnit.ActivePlotState = state;
        skill.ActivePlotState = state;
        return state;
    }
}
