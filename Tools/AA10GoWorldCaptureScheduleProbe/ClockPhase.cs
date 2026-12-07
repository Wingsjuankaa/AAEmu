using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static async Task ClockPhase(Scene s)
    {
        var clock = new ControlledClock();
        var schedule = s.Start(s.First, Options, clock);
        clock.Advance(TimeSpan.FromMilliseconds(79)); await Task.Delay(20);
        Check(schedule.Summary.Started == 0, "no capture before explicit first period");
        clock.Advance(TimeSpan.FromMilliseconds(1));
        await Until(() => schedule.Summary.Completed == 1, "fast pump finishes at first exact clock tick");
        await Task.Delay(20); // Completed publishes just before the loop rearms its next await; let that real continuation settle.
        clock.Advance(TimeSpan.FromMilliseconds(79)); await Task.Delay(20);
        Check(schedule.Summary.Started == 1, "fast pump does not add an early expiration");
        var held = s.Actor.Arm("go_to_world", GoActorObservationProtocolWire.AckOpcode, Endpoint(7));
        clock.Advance(TimeSpan.FromMilliseconds(1)); await held.WaitAsync(TimeSpan.FromSeconds(5));
        Check(schedule.Summary.Started == 2 && schedule.Summary.Busy, "next normal tick was not skipped after a healthy pump");
        clock.Advance(TimeSpan.FromMilliseconds(200)); await Task.Delay(20);
        Check(schedule.Summary.Started == 2 && schedule.Summary.Completed == 1, "slow held pump coalesces several expired periods");
        await s.Record("controlled-clock-slow-phase"); s.Actor.Release();
        await Until(() => schedule.Summary.Completed == 2 && schedule.Summary.CoalescedExpirations == 1, "one retained PeriodicTimer signal consumed without catch-up capture");
        clock.Advance(TimeSpan.FromMilliseconds(39)); await Task.Delay(20);
        Check(schedule.Summary.Started == 2, "release at phase360ms does not invent tick before400ms");
        clock.Advance(TimeSpan.FromMilliseconds(1));
        await Until(() => schedule.Summary.Completed == 3, "new tick after slow phase resumes exactly once");
        await Task.Delay(20); // Clock advancement is controlled input, not evidence that the other thread already observed it.
        clock.Advance(TimeSpan.FromMilliseconds(80));
        await Until(() => schedule.Summary.Completed == 4, "fast consecutive tick remains present after phase recovery");
        await s.Record("controlled-clock-fast-recovered");
        schedule.Stop(); await schedule.DisposeAsync(); clock.Advance(TimeSpan.FromSeconds(1)); await Task.Delay(20);
        Check(schedule.Summary.Started == 4 && schedule.Summary.Disposed && clock.ActiveTimers == 0,
            "disposed timer and timeout registrations are removed and cannot run old callback after clock advances");
        await s.Finish(0);
    }
}
