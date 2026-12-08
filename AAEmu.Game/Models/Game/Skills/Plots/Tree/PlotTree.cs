using System.Diagnostics;
using AAEmu.Game;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Plots;
using AAEmu.Game.Models.Game.Units;

using NLog;

namespace AAEmu.Game.Models.Game.Skills.Plots.Tree;

public class PlotTree(uint plotId)
{
    private static Logger Logger { get; } = LogManager.GetCurrentClassLogger();

    public uint PlotId { get; set; } = plotId;

    public PlotNode RootNode { get; set; }

    public async Task ExecuteAsync(PlotState state)
    {
        var treeWatch = Stopwatch.StartNew();
        Logger.Trace($"Executing plot tree with ID {PlotId}");
        var schedule = new PlotSchedule<(PlotNode node, PlotTargetInfo targetInfo)>();
        var executeQueue = new Queue<(PlotNode node, PlotTargetInfo targetInfo)>();
        byte lastEvent = 1;
        var endedInPass = false;
        Exception failure = null;
        try
        {
            try
            {
                await state.RunWorldAsync(() =>
                    schedule.Enqueue((RootNode, new PlotTargetInfo(state)), DateTime.UtcNow),
                    cleanup: state.CancellationRequested()).ConfigureAwait(false);
                while (true)
                {
                    var wait = 0;
                    await state.RunWorldAsync(() =>
                        wait = ExecutePass(state, schedule, executeQueue, ref lastEvent),
                        cleanup: state.CancellationRequested()).ConfigureAwait(false);
                    if (wait < 0)
                    {
                        endedInPass = wait == -2;
                        break;
                    }
                    // The original due-time/15ms slice is outside every World admission.
                    if (wait > 0)
                        await Task.Delay(wait).ConfigureAwait(false);
                }
            }
            catch (Exception e)
            {
                if (state.ExecutionLease == null || e is not OperationCanceledException || !state.ExecutionLease.IsCancellationRequested)
                    Logger.Error($"Main Loop Error: {e.Message}\n {e.StackTrace}");
                if (state.ExecutionLease != null)
                    failure = e;
            }
            if (!endedInPass && failure == null)
            {
                await state.RunWorldAsync(() => DoPlotEnd(state), cleanup: true).ConfigureAwait(false);
                Logger.Trace($"Tree with ID {PlotId} has finished executing took {treeWatch.ElapsedMilliseconds}ms");
            }
        }
        catch (Exception e)
        {
            if (state.ExecutionLease == null)
                throw;
            failure = e;
        }
        finally
        {
            if (state.ExecutionLease != null)
            {
                try
                {
                    await state.RunWorldAsync(() =>
                    {
                        schedule.DrainAll(); executeQueue.Clear();
                        FinishLeasedState(state, lastEvent);
                    }, cleanup: true).ConfigureAwait(false);
                }
                catch (Exception cleanupFailure)
                {
                    failure = failure == null ? cleanupFailure :
                        new AggregateException("Plot execution and cleanup failed", failure, cleanupFailure);
                }
            }
        }
        if (failure != null)
        {
            if (failure is not OperationCanceledException || !state.ExecutionLease.IsCancellationRequested)
                state.ExecutionLease.ReportFailure(failure);
            System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(failure).Throw();
        }
    }

    // One synchronous pass for both engines. Negative results end the loop;
    // positive results are the unchanged original wait, never an awaited gate.
    private int ExecutePass(PlotState state,
        PlotSchedule<(PlotNode node, PlotTargetInfo targetInfo)> schedule,
        Queue<(PlotNode node, PlotTargetInfo targetInfo)> executeQueue, ref byte lastEvent)
    {
        if (schedule.Count == 0)
        {
            FlushExecutionQueue(executeQueue, state);
            return -1;
        }
        // Bite and cancel are polled once per pass rather than once per due node: the wait for a
        // channel edge is minutes long, and both the rod's bite and CSStopCasting have to land
        // inside it. Everything below only runs when the earliest node is actually due.
        if (state.ExecutionLease != null && !state.CancellationRequested() &&
            (state.IsChanneling || state.WaitingOnChannel))
            throw new InvalidOperationException("Leased plot channel graphs require separate admission");
        if (state.IsChanneling && state.ChannelingFinishRequested() && state.ExecutionLease == null)
        {
            ResumeChannelEnd(state, schedule);
            lastEvent = 0;
            return 0;
        }
        if (state.CancellationRequested())
        {
            // Legacy channel cancellation keeps its original graph cleanup.
            // The opt-in non-channel profile never admits more nodes on close.
            var stoppedChannel = state.ExecutionLease == null
                ? ResumeChannelEnd(state, schedule)
                : state.IsChanneling;
            BroadcastCancellation(state, stoppedChannel, lastEvent);

            DoPlotEnd(state);
            return -2;
        }

        if (!schedule.TryDequeueDue(DateTime.UtcNow, out var item))
        {
            return PlotSchedule<(PlotNode, PlotTargetInfo)>.WaitSliceMs(
                schedule.NextDueUtc, DateTime.UtcNow);
        }

        var nodeWatch = new Stopwatch();
        nodeWatch.Start();
        var now = DateTime.UtcNow;
        var node = item.node;
        if (node?.ParentNextEvent?.Channeling == true)
            state.WaitingOnChannel = false;

        var selfLoop = node.Children.Exists(c => c.Event.Id == node.Event.Id);
        if (PlotTicketGate.IsExhausted(
                item.targetInfo.Visit(node.Event.Id), node.Event.Tickets, selfLoop))
        {
            return 0;
        }

        item.targetInfo.UpdateTargetInfo(node.Event, state);

        if (item.targetInfo.Target == null)
            return 0;

            // enum_plot_variable_kinds id 12 ("targets") is engine-provided: the hit count of
            // THIS event's target update. Conditions run BEFORE Execute, so the count has to be
            // published here as well — PlotNode.Execute recomputes the identical value, but by
            // then the gate below has already branched on a stale number.
            state.LastEffectedTargetCount = item.targetInfo.EffectedTargets.Count(
                t => t != null && t.ObjId != 0 && t.ObjId != uint.MaxValue);

            var condition = node.CheckConditions(state, item.targetInfo);

            if (condition)
            {
                executeQueue.Enqueue((node, item.targetInfo));
            }

            // Apply this node's effects before child condition gates. Plot 5796/5604 do
            // Area → SetVariable op 12 (hit count) → child Variable==0 ("no target").
            // Deferred Execute left Variables[] at 0 for the whole zero-delay chain, so
            // every gun-path cast took the no-target fail branch even with hostiles in range.
            FlushExecutionQueue(executeQueue, state);

            foreach (var child in PlotBranchRules.SelectChildren(node.Children, condition, Random.Shared.Next))
            {
                if (child.ParentNextEvent?.Channeling == true)
                    state.WaitingOnChannel = true;

                if (child.ParentNextEvent?.PerTarget ?? false)
                {
                    foreach (var target in item.targetInfo.EffectedTargets)
                    {
                        var targetInfo = item.targetInfo.Fork(item.targetInfo.Source, target);
                        schedule.Enqueue(
                            (child, targetInfo),
                            now.AddMilliseconds(child.ComputeDelayMs(state, targetInfo))
                        );
                    }
                }
                else
                {
                    var targetInfo = item.targetInfo.Fork(item.targetInfo.Source, item.targetInfo.Target);
                    schedule.Enqueue(
                        (child, targetInfo),
                        now.AddMilliseconds(child.ComputeDelayMs(state, targetInfo))
                    );
                }
            }

        if (nodeWatch.ElapsedMilliseconds > 100)
            Logger.Trace($"Event:{node.Event.Id} Took {nodeWatch.ElapsedMilliseconds} to finish.");
        return 0;
    }

    private static void BroadcastCancellation(PlotState state, bool stoppedChannel, byte lastEvent)
    {
        if (state.IsCasting || stoppedChannel)
        {
            if (state.IsCasting)
                state.Caster.BroadcastPacket(new SCPlotCastingStoppedPacket(state.CastTlId, 0, lastEvent), true);
            state.Caster.BroadcastPacket(new SCPlotChannelingStoppedPacket(state.CastTlId, 0, 1), true);
        }
    }

    // Caller must use RunWorldAsync(cleanup:true). This closes ownership/slots
    // even if a node or an original end callback failed; it never runs graph nodes.
    internal static void FinishLeasedState(PlotState state, byte lastEvent = 1)
    {
        if (state?.ExecutionLease == null)
            return;
        try
        {
            if (!state.PlotEndStarted)
            {
                state.RequestCancellation();
                BroadcastCancellation(state, state.IsChanneling, lastEvent);
                DoPlotEnd(state);
            }
        }
        finally
        {
            state.CompletePlotTimelineBranch();
            state.Caster?.ReleaseActivePlotState(state);
            state.ActiveSkill?.ReleaseActivePlotState(state);
        }
    }

    /// <summary>
    /// A child that repeats its parent stays on that charge's ticket chain. Any other child starts one.
    /// </summary>
    private static PlotTargetInfo ChildTarget(
        PlotState state, PlotNode parent, PlotNode child, PlotTargetInfo parentInfo, BaseUnit target)
    {
        var info = new PlotTargetInfo(parentInfo.Source, target);
        info.TicketChain = child.Event?.Id == parent.Event?.Id
            ? parentInfo.TicketChain
            : state.TicketChains.Allocate();
        return info;
    }

    /// <summary>
    /// Bite and cancel both cut the channel wait. The wait is the child entered by a
    /// channeling edge — not the bite-roll loop queued next to it. Ending that wait runs
    /// hook/fail (ClearProjectile) so the cast line is torn down.
    /// </summary>
    private bool ResumeChannelEnd(
        PlotState state,
        PlotSchedule<(PlotNode node, PlotTargetInfo targetInfo)> schedule)
    {
        if (state == null || schedule == null)
            return false;

        // Drained in due order: the channel wait is the node entered by a channeling edge, whichever
        // position it holds on the timeline.
        var waiting = schedule.DrainAll();

        var index = PlotChannelingRules.IndexOfChannelWait(
            waiting,
            entry => entry.Item.node?.ParentNextEvent?.Channeling == true);
        if (index < 0)
        {
            foreach (var entry in waiting)
                schedule.Enqueue(entry.Item, entry.DueUtc);
            return false;
        }

        EndPlotChannel(state);
        state.PermitChanneling();

        var channelItem = waiting[index];
        var channelNode = channelItem.Item.node;
        channelNode.Execute(state, channelItem.Item.targetInfo);
        FollowChannelEnd(
            state,
            channelNode,
            channelItem.Item.targetInfo,
            schedule,
            enqueueDelayed: !state.CancellationRequested());

        return true;
    }

    private static void FollowChannelEnd(
        PlotState state,
        PlotNode parent,
        PlotTargetInfo targetInfo,
        PlotSchedule<(PlotNode node, PlotTargetInfo targetInfo)> schedule,
        bool enqueueDelayed)
    {
        var eligible = new List<PlotNode>(parent.Children?.Count ?? 0);
        foreach (var child in parent.Children ?? [])
        {
            if (child?.Event == null || child.ParentNextEvent == null)
                continue;

            var condition = child.CheckConditions(state, targetInfo);
            if (condition == child.ParentNextEvent.Fail)
                continue;

            eligible.Add(child);
        }

        foreach (var child in PlotBranchRules.SelectEligible(eligible, Random.Shared.Next))
        {
            var childInfo = targetInfo.Fork(targetInfo.Source, targetInfo.Target);
            var delay = child.ComputeDelayMs(state, childInfo);
            if (delay > 0)
            {
                if (enqueueDelayed)
                    schedule.Enqueue((child, childInfo), DateTime.UtcNow.AddMilliseconds(delay));
                continue;
            }

            child.Execute(state, childInfo);
            FollowChannelEnd(state, child, childInfo, schedule, enqueueDelayed);
        }
    }
    private static void FlushExecutionQueue(Queue<(PlotNode node, PlotTargetInfo targetInfo)> executeQueue, PlotState state)
    {
        while (executeQueue.Count > 0)
        {
            var item = executeQueue.Dequeue();
            item.node.Execute(state, item.targetInfo);
        }
    }

    private static void EndPlotChannel(PlotState state)
    {
        foreach (var (unit, buffId) in state.ChanneledBuffs)
        {
            unit.Buffs.RemoveBuff(buffId);
        }
    }

    /// <summary>
    /// Ends a plot that has no tree to execute, through the same sequence <see cref="ExecuteAsync"/>
    /// finishes with. <see cref="PlotEndRules.ShouldEndWithoutTree"/> decides when this applies — 67 plots
    /// in 10.0.2.13 have no position-1 event, and 30 skills still cast them.
    /// </summary>
    /// <remarks>
    /// DoPlotEnd clears the caster's ActivePlotState but not the skill's — Plot.RunAsync sets
    /// Skill.ActivePlotState and the tree's own end path never had to undo it. Clear it here too, so a
    /// finished skill does not keep handing SetVariable / PlotCondition a plot state that is over; both
    /// read skill.ActivePlotState before the caster's.
    /// Empty graphs still complete successfully: mark fired so plot-end keeps the press-time CD
    /// instead of treating the end as an uncommitted range-gate refund.
    /// </remarks>
    public static void EndPlotWithoutTree(PlotState state)
    {
        if (state == null || state.PlotEndStarted)
            return;

        state.MarkFired();
        DoPlotEnd(state);

        state.ActiveSkill?.ReleaseActivePlotState(state);
    }

    /// <summary>
    /// Drops a plot state that a cast path still owns: both <c>ActivePlotState</c> fields are cleared and
    /// nothing else happens. The cast's own <c>EndSkill</c> is what arms the cooldown, releases the TlId
    /// and fires <c>OnSkillEnd</c>, so doing any of that here would end the skill twice from a plot thread.
    /// </summary>
    public static void DropPlotState(PlotState state)
    {
        if (state == null || !state.TryBeginPlotEnd())
            return;

        state.CompletePlotTimelineBranch();
        state.Caster?.ReleaseActivePlotState(state);
        state.ActiveSkill?.ReleaseActivePlotState(state);
    }

    private static void DoPlotEnd(PlotState state)
    {
        if (!state.TryBeginPlotEnd())
            return;
        try { DoPlotEndCore(state); }
        finally
        {
            if (state.ExecutionLease != null)
            {
                state.CompletePlotTimelineBranch();
                state.Caster?.ReleaseActivePlotState(state);
                state.ActiveSkill?.ReleaseActivePlotState(state);
            }
        }
    }

    private static void DoPlotEndCore(PlotState state)
    {
        state.Caster?.BroadcastPacket(new SCPlotEndedPacket(state.CastTlId), true);
        // A graph-owned interaction only relays a timeline it actually sent to Zone.
        // Other casts also retain the Zone-authority completion path, once, on the captured ID.
        var zoneOwnsTimeline = state.ZoneEventsRelayed ||
                               WorldIntegration.ZoneAuthority && !state.ActiveSkill.PlayerAuthoredPlotCast;
        if (PlotEndRules.RelaysPlotEndToZone(zoneOwnsTimeline, state.CastTlId))
            WorldIntegration.RelayPlotEndedToZone?.Invoke(state.CastTlId, state.Caster?.ObjId ?? 0);
        EndPlotChannel(state);

        if (state.ActiveSkill.PlayerAuthoredPlotCast)
        {
            // This cast stood its own end down so the client would see one timeline from the key press to
            // the end of the graph; the graph now runs the ordinary end sequence, which is what sends the
            // SCSkillEnded for the id the graph was launched on and releases it. ArmCooldowns is not
            // repeated here: the cast already armed it when it fired.
            state.ActiveSkill.EndSkill(state.Caster);

            if (state.CancellationRequested())
                state.Caster?.Events.OnChannelingCancel(state.ActiveSkill, new OnChannelingCancelArgs());

            state.Caster?.ReleaseActivePlotState(state);
            return;
        }

        // Plot-only arms CD at press. Refund when the graph never committed — cancel mid-setup
        // or a natural early exit (Bladefall Range fail with no fail child). After commit, keep it.
        if (SkillCooldownCancelRules.ShouldRefundPlotEnd(state.HasFired))
            state.ActiveSkill.RefundCooldownsOnCancel(state.Caster);
        else if (!state.CancellationRequested())
            state.ActiveSkill.ArmCooldowns(state.Caster);

        if (state.Caster is Character { IgnoreSkillCooldowns: true } character)
            character.ResetSkillCooldown(state.ActiveSkill.Template.Id, false, resetSkillTags: true);

        // Maybe always do this on end of plot?
        // Should we check if it was a channeled skill?
        if (state.CancellationRequested())
            state.Caster?.Events.OnChannelingCancel(state.ActiveSkill, new OnChannelingCancelArgs());

        // Mixed skills already end their ordinary cast in EndSkill. Only plot-only
        // execution owns the skill callback here; every plot owns its PlotEnded.
        if (state.ActiveSkill.Template.PlotOnly || state.ActiveSkill.ForcePlotGraphOnly)
        {
            state.ActiveSkill.RelayZoneSkillEndedIfNeeded();
            state.Caster?.OnSkillEnd(state.ActiveSkill);
            state.ActiveSkill.Callback?.Invoke();
        }
        state.CompletePlotTimelineBranch();
        state.Caster?.ReleaseActivePlotState(state);
        state.ActiveSkill?.ReleaseActivePlotState(state);
    }
}
