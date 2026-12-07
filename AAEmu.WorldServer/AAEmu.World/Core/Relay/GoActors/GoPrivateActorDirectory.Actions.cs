#nullable enable
namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoPrivateActorDirectory
{
    private readonly object _actionsGate = new();
    private readonly Dictionary<GoPrivateAssignment, Func<GoZoneActionRequest, Task<GoZoneActionAck>>> _actionHandlers = [];
    internal IDisposable RegisterActionHandler(GoPrivateAssignment assignment, Func<GoZoneActionRequest, Task<GoZoneActionAck>> handler)
    {
        if (assignment.Profile != GoActorProfile.WorldActionsV5) throw new GoActorProtocolException("actions require H5");
        Find(assignment, true);
        lock (_actionsGate)
            if (_actionHandlers.Count >= 1024 || !_actionHandlers.TryAdd(assignment, handler)) throw new GoActorProtocolException("action handler occupancy/capacity");
        return new ActionRegistration(this, assignment, handler);
    }
    internal Task<GoZoneActionAck> DispatchActionAsync(GoPrivateAssignment assignment, GoZoneActionRequest request)
    {
        if (assignment.Profile != GoActorProfile.WorldActionsV5) throw new GoActorProtocolException("actions require H5");
        Find(assignment, true);
        Func<GoZoneActionRequest, Task<GoZoneActionAck>> handler;
        lock (_actionsGate)
            if (!_actionHandlers.TryGetValue(assignment, out handler!)) throw new GoPrivateActorClosedException("H5 backend not bound");
        return handler(request); // Never invoke injected World dispatch under Directory/transport gates.
    }
    private sealed class ActionRegistration(GoPrivateActorDirectory directory, GoPrivateAssignment assignment,
        Func<GoZoneActionRequest, Task<GoZoneActionAck>> handler) : IDisposable
    {
        private int _disposed;
        public void Dispose()
        {
            if (Interlocked.Exchange(ref _disposed, 1) != 0) return;
            lock (directory._actionsGate)
                if (directory._actionHandlers.TryGetValue(assignment, out var current) && ReferenceEquals(current, handler)) directory._actionHandlers.Remove(assignment);
        }
    }
}
