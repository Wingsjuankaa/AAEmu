namespace AAEmu.World.Core.Zone;

/// <summary>
/// Serializes mirror creation and teardown for one TCP connection. Closing is
/// permanent; buffered receives cannot create NPCs after the cleanup snapshot.
/// Reentrant Close (a send closes its own session) defers cleanup until the
/// outermost operation returns, so it also sees mirrors created by that operation.
/// </summary>
public sealed class ZoneNpcLifetime
{
    private readonly object _sync = new();
    private bool _closed;
    private int _active;
    private Action? _cleanup;

    public T Run<T>(Func<T> operation, T closedResult)
    {
        lock (_sync)
        {
            if (_closed) return closedResult;
            _active++;
            try { return operation(); }
            finally
            {
                _active--;
                if (_active == 0 && _cleanup is { } cleanup)
                {
                    _cleanup = null;
                    cleanup();
                }
            }
        }
    }

    public void Close(Action cleanup)
    {
        lock (_sync)
        {
            if (_closed) return;
            _closed = true;
            if (_active == 0) cleanup();
            else _cleanup = cleanup;
        }
    }
}
