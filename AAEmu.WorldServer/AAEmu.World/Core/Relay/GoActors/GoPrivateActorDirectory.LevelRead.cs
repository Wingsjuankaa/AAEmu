#nullable enable
namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoPrivateActorDirectory
{
    private readonly object _levelReadsGate = new();
    private readonly Dictionary<GoPrivateAssignment, Func<GoActorLevelPairRequestLab, Task<GoActorLevelPairResponseLab>>> _levelReadHandlers = [];
    internal IDisposable RegisterLevelReadHandler(GoPrivateAssignment assignment,
        Func<GoActorLevelPairRequestLab, Task<GoActorLevelPairResponseLab>> handler)
    {
        if (assignment.Profile != GoActorProfile.SceneV6) throw new GoActorProtocolException("Level read requires SceneV6");
        Find(assignment, true);
        lock (_levelReadsGate)
            if (_levelReadHandlers.Count >= 1024 || !_levelReadHandlers.TryAdd(assignment, handler)) throw new GoActorProtocolException("Level read handler occupancy/capacity");
        return new LevelReadRegistration(this, assignment, handler);
    }
    internal Task<GoActorLevelPairResponseLab> DispatchLevelReadAsync(GoPrivateAssignment assignment, GoActorLevelPairRequestLab request)
    {
        if (assignment.Profile != GoActorProfile.SceneV6) throw new GoActorProtocolException("Level read requires SceneV6");
        Find(assignment, true);
        Func<GoActorLevelPairRequestLab, Task<GoActorLevelPairResponseLab>> handler;
        lock (_levelReadsGate)
            if (!_levelReadHandlers.TryGetValue(assignment, out handler!)) throw new GoPrivateActorClosedException("Scene Level read backend not bound");
        return handler(request); // Never dispatch World under a directory/transport gate.
    }
    private sealed class LevelReadRegistration(GoPrivateActorDirectory directory, GoPrivateAssignment assignment,
        Func<GoActorLevelPairRequestLab, Task<GoActorLevelPairResponseLab>> handler) : IDisposable
    {
        private int _disposed;
        public void Dispose()
        {
            if (Interlocked.Exchange(ref _disposed, 1) != 0) return;
            lock (directory._levelReadsGate)
                if (directory._levelReadHandlers.TryGetValue(assignment, out var current) && ReferenceEquals(current, handler)) directory._levelReadHandlers.Remove(assignment);
        }
    }
}
