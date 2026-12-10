using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static async Task RunSupplement(string binary, string output, string mode, string sourceSlice)
    {
        await using var s = new Scene(output);
        GameEvidenceWireControls(output);
        SceneThreatRevisionControls();
        AdditionEvidenceControls(s.Data.First, output);
        NativeIdentityEvidenceControls(s.Data.First, output);
        ReactiveCreditControls(s.Data.First, output);
        SoloRoamingTemplateControls(s.Data.First, output);
        await s.Open(binary, 8);
        var first = await s.Spawn(s.First, 0, 1); await s.Spawn(s.First, 1, 2);
        await s.Spawn(s.Second, 0, 1); await s.Spawn(s.Second, 1, 2);
        if (mode == "eligibility")
        {
            if (string.IsNullOrEmpty(sourceSlice)) throw new ArgumentException("pinned original model/stance DATA slice required");
            await Eligibility(s, first, sourceSlice);
        }
        else await StopDrainWithoutDispose(s);
        await s.Record("supplement-before-own-duration"); await s.Finish(0); await s.Record("finished");
        Check(!s.Actor.Frames.Any(f => f.Opcode == GoZoneActionProtocolWire.RequestOpcode), "supplement sends no H5 request; policy calls are explicitly direct World API");
    }
    static async Task StopDrainWithoutDispose(Scene s)
    {
        var other = s.Start(s.Second);
        var held = s.Actor.Arm("go_to_world", GoActorObservationProtocolWire.AckOpcode, Endpoint(7));
        var old = s.Start(s.First); await held.WaitAsync(TimeSpan.FromSeconds(5)); old.Stop();
        var drain = old.DrainAsync(); Check(!drain.IsCompleted, "stopped registration still awaits actual held pump");
        s.Actor.Release(); await drain.WaitAsync(TimeSpan.FromSeconds(5));
        Check(old.Summary.Closed && old.Summary.Stopping && !old.Summary.Disposed, "Stop+Drain terminal without Dispose is a distinct lifecycle state");
        Reject<InvalidOperationException>(() => s.First.StartCaptureSchedule(s.First.Ticket, Options), "closed but undisposed registration still owns the producer slot");
        Reject<InvalidOperationException>(() => s.First.PumpWorldAsync(2), "closed but undisposed registration still enforces batch ceiling1");
        await s.First.PumpWorldAsync(1);
        Check(s.First.Summary.Live == 2 && !s.First.Summary.Closed, "allowed manual pump under ceiling retains World authority");
        await Until(() => other.Summary.Completed >= 2, "independent owner continues while first registration is stopped");
        await s.Record("stop-drain-without-dispose-registration-held");
        await old.DisposeAsync(); var current = s.Start(s.First);
        await old.DisposeAsync();
        Reject<InvalidOperationException>(() => s.First.StartCaptureSchedule(s.First.Ticket, Options), "old repeated Dispose cannot erase current registration");
        await Until(() => current.Summary.Completed >= 2, "new registration progresses after exact disposal released slot");
        await s.Record("new-registration-after-exact-disposal"); current.Stop(); other.Stop();
        await current.DisposeAsync(); await other.DisposeAsync();
    }
}
