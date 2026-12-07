using System.Runtime.CompilerServices;
using System.Text.Json;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    readonly record struct RetirementWitness(WeakReference Unit, WeakReference Source, Task CompletedRetirement);
    [MethodImpl(MethodImplOptions.NoInlining)]
    static RetirementWitness RetireWitness(GoZoneBackendOwner owner, Birth birth)
    {
        Check(owner.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life, "weakref witness captures exact retiring life");
        Check(npc.GameAggroFacts != null, "retiring source weakref starts from a real attached source");
        var witness = new RetirementWitness(new(npc), new(npc.GameAggroFacts!), owner.RetireNpcAsync(owner.Ticket, npc, life));
        return witness;
    }
    static async Task ObserveFault(Scene scene, GoZoneWorldCaptureSchedule schedule)
    {
        try { await schedule.DrainAsync().WaitAsync(TimeSpan.FromSeconds(6)); }
        catch (Exception error) when (error is not TimeoutException || schedule.Summary.Timeouts > 0)
        {
            Check(schedule.DrainAsync().IsCompleted, "observed schedule fault is terminal, not an outer wait timeout");
            scene.ExpectedFaults.Add(schedule);
            scene.Observations.Add(new { phase = "observed-schedule-fault", type = error.GetType().Name, summary = schedule.Summary });
            return;
        }
        Check(schedule.Summary.Closed, "schedule shutdown without error is terminal");
    }
    static async Task Run(string binary, string output, string mode)
    {
        if (mode is not ("healthy" or "timeout" or "peer-loss" or "slow-dispatch" or "clock-phase")) throw new ArgumentException("unknown bounded capture mode");
        await using var scene = new Scene(output); await scene.Open(binary, mode == "healthy" ? 10 : 15);
        var first = await scene.Spawn(scene.First, 0, 1);
        await scene.Spawn(scene.First, 1, 2); await scene.Spawn(scene.Second, 0, 1); await scene.Spawn(scene.Second, 1, 2);
        if (mode == "healthy") await Healthy(scene, first, binary);
        else if (mode == "clock-phase") await ClockPhase(scene);
        else await Fault(scene, mode);
        Check(!scene.Controls.Any(c => JsonSerializer.Serialize(c).Contains("request_move", StringComparison.Ordinal)), "no manual movement per capture or autonomous decision emulation");
        Check(!scene.Actor.Frames.Any(f => f.Opcode == GoZoneActionProtocolWire.RequestOpcode), "producer-only emits no H5 movement or remove action");
        await scene.Record("finished");
    }
    static async Task Healthy(Scene s, Birth first, string binary)
    {
        foreach (var invalid in new[] {
            new GoZoneWorldCaptureOptions(TimeSpan.FromMilliseconds(49),1,TimeSpan.FromSeconds(1)),
            new GoZoneWorldCaptureOptions(TimeSpan.FromMinutes(1.1),1,TimeSpan.FromSeconds(1)),
            new GoZoneWorldCaptureOptions(TimeSpan.FromMilliseconds(80),0,TimeSpan.FromSeconds(1)),
            new GoZoneWorldCaptureOptions(TimeSpan.FromMilliseconds(80),3,TimeSpan.FromSeconds(1)),
            new GoZoneWorldCaptureOptions(TimeSpan.FromMilliseconds(80),1,TimeSpan.Zero) })
            Reject<ArgumentOutOfRangeException>(() => s.First.StartCaptureSchedule(s.First.Ticket, invalid), "option bounds before registration");
        Reject<InvalidOperationException>(() => s.First.StartCaptureSchedule(s.First.Ticket with { Generation = s.First.Ticket.Generation + 1 }, Options), "stale ticket cannot register producer");
        var held = s.Actor.Arm("go_to_world", GoActorObservationProtocolWire.AckOpcode, Endpoint(7));
        var manual = s.First.PumpWorldAsync(2); await held.WaitAsync(TimeSpan.FromSeconds(5));
        Check(ReferenceEquals(manual, s.First.PumpWorldAsync(2)), "concurrent manual pumps share exact Task before schedule exists");
        Reject<InvalidOperationException>(() => s.First.StartCaptureSchedule(s.First.Ticket, Options), "cannot start ceiling1 over an in-flight manual budget2");
        var other = s.Start(s.Second);
        await Until(() => other.Summary.Completed >= 2, "owner8 progresses while owner7 manual receipt retained");
        Check(!manual.IsCompleted && s.First.Summary.Live == 2, "held pump did not publish terminal or lose NPC");
        await s.Record("manual-pump-held-other-owner-progress"); s.Actor.Release(); await manual.WaitAsync(TimeSpan.FromSeconds(5));

        held = s.Actor.Arm("go_to_world", GoActorObservationProtocolWire.AckOpcode, Endpoint(7));
        var schedule = s.Start(s.First); await held.WaitAsync(TimeSpan.FromSeconds(5));
        Reject<InvalidOperationException>(() => s.First.StartCaptureSchedule(s.First.Ticket, Options), "one active registration");
        Reject<InvalidOperationException>(() => s.First.PumpWorldAsync(2), "registered ceiling enforced before returning active Task");
        var same1 = s.First.PumpWorldAsync(1); var same2 = s.First.PumpWorldAsync(1);
        Check(ReferenceEquals(same1, same2) && !same1.IsCompleted, "timer and manual callers share one held pump");
        var count = s.ObservationCount(7); var progress8 = other.Summary.Completed;
        await Until(() => other.Summary.Completed >= progress8 + 2, "owner8 remains independent during periodic owner7 ACKhold");
        Check(schedule.Summary.Started == 1 && schedule.Summary.Completed == 0 && schedule.Summary.Busy && s.ObservationCount(7) == count,
            "no per-expiration pump/backlog while ACK held");
        var changed = await s.World.Read(() => {
            Check(s.First.TryGetNpc(first.Id, out var npc, out _), "actual NPC before fixture state change");
            npc.Hp -= 1; var p = npc.Transform.World.Position;
            npc.Transform.Local.SetPosition(p.X + 0.125f, p.Y, p.Z); npc.Transform.FinalizeTransform();
            return new { Hp = npc.Hp, X = npc.Transform.World.Position.X };
        }); // Direct controlled DATA change, not DamageEffect or an autonomous move.
        schedule.Stop(); var drain = schedule.DrainAsync();
        Check(!drain.IsCompleted, "Stop does not abandon actual held receipt");
        Reject<InvalidOperationException>(() => s.First.StartCaptureSchedule(s.First.Ticket, Options), "Stop without disposal retains registration");
        var disposal = schedule.DisposeAsync().AsTask(); Check(!disposal.IsCompleted, "Dispose gathers held pump rather than only cancelling wait");
        await s.Record("periodic-pump-held-stop-dispose"); s.Actor.Release(); await same1; await same2; await drain; await disposal;
        Check(schedule.Summary.Closed && schedule.Summary.Disposed && !s.First.Summary.Closed && s.First.Summary.Live == 2,
            "Stop+Drain+Dispose does not retire NPC or release World authority");

        var replacement = s.Start(s.First, Options with { MaxActorsPerPump = 2 });
        await schedule.DisposeAsync();
        Reject<InvalidOperationException>(() => s.First.StartCaptureSchedule(s.First.Ticket, Options), "old Dispose must not erase replacement registration");
        await Until(() => replacement.Summary.Completed >= 2, "replacement registration progresses");
        await s.Worker.WaitWhere(e => e.TryGetProperty("actor", out var actor) && actor.GetProperty("Kind").GetString() == "actor_observation" &&
            actor.GetProperty("Actor").GetProperty("Ref").GetProperty("ID").GetUInt32() == first.Id &&
            e.GetProperty("normal_instance_id").GetUInt32() == 7 &&
            actor.GetProperty("Actor").GetProperty("Observation").GetProperty("State").GetProperty("HP").GetInt32() == changed.Hp &&
            actor.GetProperty("Actor").GetProperty("Observation").GetProperty("State").GetProperty("WorldPosition")[0].GetSingle() == changed.X,
            "subsequent real Go stored observation reflects World change made while old ACK was held");
        await s.Record("replacement-and-current-Go-observation");
        replacement.Stop(); other.Stop(); await replacement.DisposeAsync(); await other.DisposeAsync();
        var after = s.ObservationCount(7); await Task.Delay(180); Check(s.ObservationCount(7) == after, "disposed producer emits no later capture");
        var witness = await s.World.Read(() => RetireWitness(s.First, first)); await witness.CompletedRetirement;
        var fresh = await s.Spawn(s.First, 0, 3);
        Check(fresh.Id == first.Id && fresh.Life.Token != first.Life.Token, "new original factory life reuses released ID with fresh token");
        var next = s.Start(s.First); await replacement.DisposeAsync();
        await Until(() => next.Summary.Completed >= 2, "new generation is captured after fresh registration");
        for (var i = 0; i < 4 && (witness.Unit.IsAlive || witness.Source.IsAlive); i++) { GC.Collect(); GC.WaitForPendingFinalizers(); GC.Collect(); await Task.Delay(15); }
        Check(!witness.Unit.IsAlive && !witness.Source.IsAlive && witness.CompletedRetirement.IsCompletedSuccessfully,
            "completed retirement Task and disposed schedules do not retain retired Unit/Source while survivors remain");
        await s.Record("retired-weakrefs-collected-new-life-live"); next.Stop(); await next.DisposeAsync();
        var oldOwner = s.First; var oldTicket = oldOwner.Ticket;
        await s.Finish(0);
        await s.RestartWorker(binary);
        Check(s.First.Ticket.Generation > oldTicket.Generation && s.First.Ticket.ControlSerial > oldTicket.ControlSerial &&
            s.First.Ticket.ActorAssignment.Epoch > oldTicket.ActorAssignment.Epoch, "actual rejoin provisions new ticket/epoch, not old owner revival");
        await s.Spawn(s.First, 0, 1); await s.Spawn(s.Second, 0, 1);
        var current = s.Start(s.First); var currentOther = s.Start(s.Second);
        next.Stop(); await next.DisposeAsync(); await schedule.DisposeAsync();
        Reject<OperationCanceledException>(() => oldOwner.StartCaptureSchedule(oldTicket, Options), "old owner cannot start a callback on current generation");
        await Until(() => current.Summary.Completed >= 2 && currentOther.Summary.Completed >= 2,
            "new owners continue after old Stop/Dispose calls");
        Check(s.First.Summary.Live == 1 && s.Second.Summary.Live == 1, "old callbacks cannot retire new live entries");
        await s.Record("new-ticket-old-producer-callbacks-fenced");
        current.Stop(); currentOther.Stop(); await current.DisposeAsync(); await currentOther.DisposeAsync(); await s.Finish(0);
    }
    static async Task Fault(Scene s, string mode)
    {
        var other = s.Start(s.Second); GoZoneWorldCaptureSchedule schedule;
        if (mode == "slow-dispatch")
        {
            var release = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            s.DispatchRelease = release;
            s.DispatchEntered = new(TaskCreationOptions.RunContinuationsAsynchronously); s.DispatchBlock = release;
            schedule = s.Start(s.First); await s.DispatchEntered.Task.WaitAsync(TimeSpan.FromSeconds(5));
            await Until(() => other.Summary.Completed >= 2, "other owner progresses across injected slow dispatch");
            Check(schedule.Summary.Started == 1 && schedule.Summary.Busy, "slow dispatcher is one actual pending pump");
            schedule.Stop(); var drain = schedule.DrainAsync(); Check(!drain.IsCompleted, "slow underlying dispatch is not abandoned on Stop");
            await s.Record("slow-dispatch-stopped-before-release"); release.TrySetResult(true); await drain.WaitAsync(TimeSpan.FromSeconds(5));
            Check(schedule.Summary.Completed == 1 && !s.First.Summary.Closed, "in-flight dispatch completes once after Stop");
            await schedule.DisposeAsync(); other.Stop(); await other.DisposeAsync();
            await s.Finish(0); return;
        }
        var held = s.Actor.Arm("go_to_world", GoActorObservationProtocolWire.AckOpcode, Endpoint(7));
        schedule = s.Start(s.First, Options with { PumpTimeout = mode == "timeout" ? TimeSpan.FromMilliseconds(500) : TimeSpan.FromSeconds(3) });
        await held.WaitAsync(TimeSpan.FromSeconds(5)); await s.Record("fault-receipt-held");
        if (mode == "peer-loss")
        {
            var disposal = schedule.DisposeAsync().AsTask(); Check(!disposal.IsCompleted, "Dispose remains pending before actual peer-loss wakes receipt");
            s.Actor.BreakLink(Endpoint(7));
            try { await disposal.WaitAsync(TimeSpan.FromSeconds(6)); } catch (Exception e) { s.ExpectedFaults.Add(schedule); s.Observations.Add(new { phase = "dispose-peer-loss-observed", type = e.GetType().Name }); }
        }
        else
            await Until(() => schedule.Summary.Timeouts == 1, "actual pump timeout counter is observable");
        await s.Finish(1);
        await ObserveFault(s, schedule); await ObserveFault(s, other);
        Check(schedule.Summary.Closed && !schedule.Summary.Busy, "faulted schedule joins actual pump before reporting closed");
        await s.Record("fault-drained");
    }
}
