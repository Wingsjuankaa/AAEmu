using AAEmu.World.Core.Zone;

static void Require(bool value, string message)
{
    if (!value) throw new InvalidOperationException(message);
}

var lifetime = new ZoneNpcLifetime();
using var entered = new ManualResetEventSlim();
using var release = new ManualResetEventSlim();
using var closerStarted = new ManualResetEventSlim();
var live = 0;
var cleanup = 0;
var spawning = Task.Run(() => lifetime.Run(() =>
{
    entered.Set();
    Require(release.Wait(TimeSpan.FromSeconds(3)), "spawn release timeout");
    live++;
    return true;
}, false));
Require(entered.Wait(TimeSpan.FromSeconds(3)), "spawn did not enter");
var closing = Task.Run(() =>
{
    closerStarted.Set();
    lifetime.Close(() =>
    {
        Require(live == 1, "cleanup overtook accepted spawn");
        live = 0;
        cleanup++;
    });
});
Require(closerStarted.Wait(TimeSpan.FromSeconds(3)), "close did not start");
Require(!closing.Wait(TimeSpan.FromMilliseconds(100)), "close bypassed in-flight spawn");
release.Set();
await Task.WhenAll(spawning, closing).WaitAsync(TimeSpan.FromSeconds(5));
Require(live == 0 && cleanup == 1 && !lifetime.Run(() => { live++; return true; }, false),
    "post-close mirror escaped");
lifetime.Close(() => cleanup++);
Require(cleanup == 1, "duplicate cleanup");

var reentrant = new ZoneNpcLifetime();
live = 0;
cleanup = 0;
reentrant.Run(() =>
{
    reentrant.Close(() =>
    {
        Require(live == 1, "reentrant cleanup too early");
        live = 0;
        cleanup++;
    });
    Require(!reentrant.Run(() => true, false), "nested spawn after close");
    live++;
    return true;
}, false);
Require(live == 0 && cleanup == 1, "reentrant close leaked mirror");
var sibling = new ZoneNpcLifetime();
Require(sibling.Run(() => true, false), "sibling lifetime closed");

var throwing = new ZoneNpcLifetime();
var cleaned = false;
try
{
    throwing.Run<bool>(() =>
    {
        throwing.Close(() => cleaned = true);
        throw new InvalidOperationException("expected operation failure");
    }, false);
}
catch (InvalidOperationException e) when (e.Message == "expected operation failure") { }
Require(cleaned && !throwing.Run(() => true, false), "exception bypassed teardown");
Console.WriteLine("NPC lifetime: concurrent close, reentrant close, exceptions and sibling isolation passed");
