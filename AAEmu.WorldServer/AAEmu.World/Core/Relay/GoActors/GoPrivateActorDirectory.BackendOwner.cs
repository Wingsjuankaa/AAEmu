#nullable enable
namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoPrivateActorDirectory
{
    private readonly object _backendObserversGate = new();
    private readonly Dictionary<GoPrivateAssignment, Action> _backendObservers = [];
    internal IDisposable ObserveBackendAssignmentLoss(GoPrivateAssignment ticket, Action notify)
    {
        lock (_backendObserversGate)
        {
            if (_backendObservers.Count >= 1024 || !_backendObservers.TryAdd(ticket, notify))
                throw new InvalidOperationException("Backend assignment observer capacity/occupancy");
        }
        return new BackendObserver(this, ticket, notify);
    }
    private sealed class BackendObserver(GoPrivateActorDirectory directory, GoPrivateAssignment ticket, Action notify) : IDisposable
    {
        private int _disposed;
        public void Dispose()
        {
            if (Interlocked.Exchange(ref _disposed, 1) != 0) return;
            lock (directory._backendObserversGate)
                if (directory._backendObservers.TryGetValue(ticket, out var current) && ReferenceEquals(current, notify))
                    directory._backendObservers.Remove(ticket);
        }
    }
    private void NotifyBackendAssignmentLost(GoPrivateAssignment ticket)
    {
        Action? notify;
        lock (_backendObserversGate) _backendObservers.Remove(ticket, out notify);
        // This notification is outside Directory and transport Owner monitors.
        // A failing observer cannot skip socket/core shutdown.
        try { notify?.Invoke(); } catch { }
    }
}
