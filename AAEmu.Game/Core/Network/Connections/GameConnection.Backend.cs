using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.World;
using NLog;

namespace AAEmu.Game.Core.Network.Connections;

public partial class GameConnection
{
    private static readonly Logger BackendLogger = LogManager.GetCurrentClassLogger();
    private readonly object _backendGate = new();
    private IGameCharacterBackendSession _backendSession;
    private Task _backendLeave;
    private TaskCompletionSource _backendPreparation;
    private TaskCompletionSource _disconnectCompletion;
    private bool _disconnectStarted;
    private int _disconnecting, _backendLeaving;

    public bool IsClosing => Volatile.Read(ref _disconnecting) != 0 || Volatile.Read(ref _backendLeaving) != 0;
    public IGameCharacterBackendSession BackendSession { get { lock (_backendGate) return _backendSession; } }
    public Task BackendAdmission => BackendSession?.Admission ?? Task.CompletedTask;
    internal Task BackendPreparation { get { lock (_backendGate) return _backendPreparation?.Task ?? Task.CompletedTask; } }
    public Task DisconnectCompletion
    {
        get
        {
            lock (_backendGate)
                return (_disconnectCompletion ??= new(TaskCreationOptions.RunContinuationsAsynchronously)).Task;
        }
    }
    internal bool BelongsToSession(AAEmu.Commons.Network.Core.ISession session) => ReferenceEquals(_session, session);
    internal AAEmu.Commons.Network.Core.ISession TransportSession => _session;

    public bool PrepareBackendCharacterSession(Character character)
    {
        var prepare = WorldIntegration.PreparePlayerBackendSession;
        if (prepare == null) return false;
        TaskCompletionSource preparation;
        lock (_backendGate)
        {
            if (IsClosing || !ReferenceEquals(ActiveChar, character) || !ReferenceEquals(character.Connection, this))
                throw new InvalidOperationException("Backend preparation requires the exact active Game Character");
            if (_backendSession != null)
            {
                if (!ReferenceEquals(_backendSession.Character, character))
                    throw new InvalidOperationException("Another Character owns this connection's backend session");
                return true;
            }
            if (_backendPreparation is { Task.IsCompleted: false })
                throw new InvalidOperationException("Backend Character preparation is already pending");
            _backendPreparation = preparation = new(TaskCreationOptions.RunContinuationsAsynchronously);
        }
        IGameCharacterBackendSession selected = null;
        var published = false;
        try
        {
            // Registry validation may take the World gate. Never call it while
            // holding the connection's gate (CS Notify takes World first).
            selected = prepare(this, character);
            if (selected == null) return false;
            lock (_backendGate)
            {
                if (IsClosing || _backendSession != null || !ReferenceEquals(ActiveChar, character) ||
                    !ReferenceEquals(selected.Character, character))
                    throw new InvalidOperationException("Backend Character changed before preparation publication");
                _backendLeave = null;
                _backendSession = selected;
                published = true;
                return true;
            }
        }
        finally
        {
            if (!published && selected != null) _ = Task.Run(() => AbandonPreparedSessionAsync(selected));
            preparation.TrySetResult();
        }
    }

    private static async Task AbandonPreparedSessionAsync(IGameCharacterBackendSession session)
    {
        try { await session.RetireAsync().ConfigureAwait(false); session.Release(); }
        catch (Exception error) { BackendLogger.Error(error, "Unpublished Character backend preparation cleanup failed"); }
    }

    public void NotifyBackendCharacterSpawned()
    {
        var session = BackendSession;
        if (session == null) return;
        if (IsClosing || !ReferenceEquals(ActiveChar, session.Character))
            throw new InvalidOperationException("Backend spawn notification changed its Character");
        session.NotifySpawned();
        _ = ObserveBackendAdmissionAsync(session);
    }

    private async Task ObserveBackendAdmissionAsync(IGameCharacterBackendSession session)
    {
        try { await session.Admission.ConfigureAwait(false); }
        catch (Exception error)
        {
            BackendLogger.Error(error, "Game Character backend admission failed");
            // The ordinary disconnect path joins the same admission/retirement.
            Shutdown();
        }
    }

    /// <summary>Join retirement outside the World gate, then run the original cleanup on that World.</summary>
    public Task CompleteBackendCharacterLeaveAsync(IGameCharacterBackendSession expectedSession,
        Character exactCharacter, Action cleanup)
    {
        ArgumentNullException.ThrowIfNull(exactCharacter);
        ArgumentNullException.ThrowIfNull(cleanup);
        lock (_backendGate)
        {
            var session = _backendSession ?? throw new InvalidOperationException("No selected Character backend session");
            if (!ReferenceEquals(session, expectedSession) || !ReferenceEquals(session.Character, exactCharacter) ||
                (ActiveChar != null && !ReferenceEquals(ActiveChar, exactCharacter)))
                throw new InvalidOperationException("Backend leave requires its original Character reference");
            if (_backendLeave != null) return _backendLeave;
            if (!ReferenceEquals(ActiveChar, exactCharacter))
                throw new InvalidOperationException("Backend Character is absent before its leave began");
            Volatile.Write(ref _backendLeaving, 1);
            var completion = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
            _backendLeave = completion.Task;
            // Task.Run deliberately does not inherit a physical WorldMutationGate permit.
            _ = Task.Run(() => FinishBackendCharacterLeaveAsync(session, exactCharacter, cleanup, completion));
            return completion.Task;
        }
    }

    private async Task FinishBackendCharacterLeaveAsync(IGameCharacterBackendSession session,
        Character exactCharacter, Action cleanup, TaskCompletionSource completion)
    {
        Exception failure = null;
        try
        {
            await session.RetireAsync().ConfigureAwait(false);
            await session.DispatchCleanupAsync(() =>
            {
                lock (_backendGate)
                    if (!ReferenceEquals(_backendSession, session) || !ReferenceEquals(ActiveChar, exactCharacter))
                        throw new InvalidOperationException("Backend Character changed before original cleanup");
                cleanup();
            }).ConfigureAwait(false);
            lock (_backendGate)
            {
                if (!ReferenceEquals(_backendSession, session) ||
                    (ActiveChar != null && !ReferenceEquals(ActiveChar, exactCharacter)))
                    throw new InvalidOperationException("Backend session changed during original cleanup");
                session.Release();
                if (ReferenceEquals(ActiveChar, exactCharacter)) ActiveChar = null;
                _backendSession = null;
                Volatile.Write(ref _backendLeaving, 0);
            }
        }
        catch (Exception error) { failure = error; }
        finally { session = null; exactCharacter = null; cleanup = null; }
        // The connection retains only this value Task, never the worker's
        // Character/cleanup closure after a successful return to the lobby.
        if (failure == null) completion.TrySetResult();
        else { completion.TrySetException(failure); _ = completion.Task.Exception; }
    }

    // Only the protocol handler starts transport disconnect. The Task is visible
    // before scheduling; duplicate notifications observe the same completion.
    internal void StartDisconnect(Func<Task> disconnect, bool asynchronous)
    {
        TaskCompletionSource completion;
        lock (_backendGate)
        {
            if (_disconnectStarted) return;
            _disconnectStarted = true;
            completion = _disconnectCompletion ??= new(TaskCreationOptions.RunContinuationsAsynchronously);
            Volatile.Write(ref _disconnecting, 1);
        }
        async Task Complete()
        {
            try { await disconnect().ConfigureAwait(false); completion.TrySetResult(); }
            catch (Exception error)
            {
                BackendLogger.Error(error, "Game connection disconnect cleanup failed");
                completion.TrySetException(error);
                _ = completion.Task.Exception;
            }
        }
        if (asynchronous || WorldMutationGate.IsAnyEnteredByCurrentThread) _ = Task.Run(Complete);
        else _ = Complete(); // Native keeps its original synchronous logout path.
    }
}
