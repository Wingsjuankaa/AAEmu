#nullable enable
using System.Threading;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.Game;

public enum WorldDirectLabOutcome { NotHandled, Submitted, Rejected }
// Exactly one input is present: already-valid signed amount OR the original
// floating sample which a scoped producer must range-check BEFORE its cast.
public readonly record struct WorldDirectLabRequest(Npc Owner, Unit Source, int? Amount, float? Sample);

public static partial class WorldIntegration
{
    private sealed class WorldDirectLabRegistration(Func<WorldDirectLabRequest, WorldDirectLabOutcome> handler) : IDisposable
    {
        internal readonly Func<WorldDirectLabRequest, WorldDirectLabOutcome> Handler = handler;
        internal int Disposed;
        public void Dispose()
        {
            lock (GameAggroRegistrationGate)
            {
                Interlocked.Exchange(ref Disposed, 1);
                Interlocked.CompareExchange(ref _worldDirectLabRegistration, null, this);
            }
        }
    }

    private static WorldDirectLabRegistration? _worldDirectLabRegistration;

    // No default registration, Program hook or replacement of legacy delegates.
    // CAS ownership prevents an old registration from clearing a later owner.
    public static IDisposable RegisterWorldDirectLabProducer(Func<WorldDirectLabRequest, WorldDirectLabOutcome> handler)
    {
        ArgumentNullException.ThrowIfNull(handler);
        var registration = new WorldDirectLabRegistration(handler);
        lock (GameAggroRegistrationGate)
        {
            if (_gameAggroFactsAuthorities != 0 ||
                Interlocked.CompareExchange(ref _worldDirectLabRegistration, registration, null) != null)
                throw new InvalidOperationException("World Direct lab producer or Game aggro facts authority already registered");
        }
        return registration;
    }

    // True means handled, including rejected. A registered-provider fault is
    // fail-closed; it must never be converted into a second legacy submission.
    public static bool TryPublishWorldDirectLab(Npc owner, Unit source, int amount)
        => TryPublishWorldDirectLabCore(new(owner, source, amount, null));

    public static bool TryPublishWorldDirectLabSample(Npc owner, Unit source, float sample)
        => TryPublishWorldDirectLabCore(new(owner, source, null, sample));

    private static bool TryPublishWorldDirectLabCore(WorldDirectLabRequest request)
    {
        var registration = Volatile.Read(ref _worldDirectLabRegistration);
        if (registration == null) return false;
        if (Volatile.Read(ref registration.Disposed) != 0) return true;
        try
        {
            var outcome = registration.Handler(request);
            return outcome != WorldDirectLabOutcome.NotHandled;
        }
        catch (Exception) { return true; }
    }
}
