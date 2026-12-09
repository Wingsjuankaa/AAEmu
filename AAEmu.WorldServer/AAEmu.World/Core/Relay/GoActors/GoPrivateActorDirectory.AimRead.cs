#nullable enable
namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoPrivateActorDirectory
{
    private readonly object _aimReadsGate = new();
    private readonly Dictionary<GoPrivateAssignment, Func<GoActorAimPairRequestLab, Task<GoActorAimPairResponseLab>>> _aimReadHandlers = [];
    internal IDisposable RegisterAimReadHandler(GoPrivateAssignment assignment,
        Func<GoActorAimPairRequestLab, Task<GoActorAimPairResponseLab>> handler)
    {
        if (assignment.Profile != GoActorProfile.SceneV6) throw new GoActorProtocolException("Aim read requires SceneV6");
        Find(assignment, true);
        lock (_aimReadsGate)
            if (_aimReadHandlers.Count >= 1024 || !_aimReadHandlers.TryAdd(assignment, handler)) throw new GoActorProtocolException("Aim read handler occupancy/capacity");
        return new AimReadRegistration(this, assignment, handler);
    }
    internal Task<GoActorAimPairResponseLab> DispatchAimReadAsync(GoPrivateAssignment assignment, GoActorAimPairRequestLab request)
    {
        if (assignment.Profile != GoActorProfile.SceneV6) throw new GoActorProtocolException("Aim read requires SceneV6");
        Find(assignment, true);
        Func<GoActorAimPairRequestLab, Task<GoActorAimPairResponseLab>> handler;
        lock (_aimReadsGate)
            if (!_aimReadHandlers.TryGetValue(assignment, out handler!)) throw new GoPrivateActorClosedException("Scene Aim read backend not bound");
        return handler(request); // Never dispatch World under a directory/transport gate.
    }
    private sealed class AimReadRegistration(GoPrivateActorDirectory directory, GoPrivateAssignment assignment,
        Func<GoActorAimPairRequestLab, Task<GoActorAimPairResponseLab>> handler) : IDisposable
    {
        private int _disposed;
        public void Dispose()
        {
            if (Interlocked.Exchange(ref _disposed, 1) != 0) return;
            lock (directory._aimReadsGate)
                if (directory._aimReadHandlers.TryGetValue(assignment, out var current) && ReferenceEquals(current, handler)) directory._aimReadHandlers.Remove(assignment);
        }
    }
}
