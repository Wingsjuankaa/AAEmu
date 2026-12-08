#nullable enable
namespace AAEmu.Game.Models.Game.World;

/// <summary>
/// Optional, synchronous exclusion selected when a World is constructed, before
/// it is published or starts admitting writers. It is not a scheduler, actor
/// identity or permission to mutate another World. The gate lives with that
/// exact World; backend revocation never replaces or disables it.
/// </summary>
public sealed class WorldMutationGate
{
    [ThreadStatic] private static WorldMutationGate? _entered;
    private readonly object _sync = new();
    private int _waitingWriters;

    internal WorldMutationGate() { }

    public bool IsEnteredByCurrentThread => ReferenceEquals(_entered, this) && Monitor.IsEntered(_sync);
    public static bool IsAnyEnteredByCurrentThread => _entered != null;
    // Scalar contention diagnostic; it is not a queue, actor registry or proof
    // of which writer is waiting. A contender increments before Monitor.Enter.
    public int WaitingWriters => Volatile.Read(ref _waitingWriters);

    public void Run(Action action)
    {
        ArgumentNullException.ThrowIfNull(action);
        if (_entered != null && !ReferenceEquals(_entered, this))
            throw new InvalidOperationException("Nested mutation of another World requires a separate cross-World contract");
        if (IsEnteredByCurrentThread)
        {
            action(); // Physical same-thread reentrancy; no AsyncLocal permit.
            return;
        }

        Interlocked.Increment(ref _waitingWriters);
        var taken = false;
        try
        {
            try { Monitor.Enter(_sync, ref taken); }
            finally { Interlocked.Decrement(ref _waitingWriters); }
            _entered = this;
            action(); // Never await transport, receipts, cancellation or drain here.
        }
        finally
        {
            if (taken)
            {
                _entered = null;
                Monitor.Exit(_sync);
            }
        }
    }

    public static void Run(WorldInstance? world, Action action)
    {
        ArgumentNullException.ThrowIfNull(action);
        var gate = world?.MutationGate;
        // Check BEFORE the native/null fast path: a callback cannot leave its
        // admitted World merely because its other destination has no gate.
        if (_entered != null && !ReferenceEquals(_entered, gate))
            throw new InvalidOperationException("Nested mutation of another or unknown World is not admitted");
        if (gate == null) action();
        else gate.Run(action);
    }

    public static Task Dispatch(WorldInstance world, Action action)
    {
        ArgumentNullException.ThrowIfNull(world);
        Run(world, action);
        return Task.CompletedTask;
    }
}
