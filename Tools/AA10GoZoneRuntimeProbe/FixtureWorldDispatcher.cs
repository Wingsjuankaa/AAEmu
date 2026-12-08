using System.Collections.Concurrent;

// The legacy default is the private single-thread quiescent fixture scheduler.
// An explicit executor uses its productive exclusion instead, with no fixture queue/thread.
sealed class FixtureWorldDispatcher : IDisposable
{
    sealed class Work(Action action)
    {
        internal Action? Action = action;
        internal readonly TaskCompletionSource<bool> Done = new(TaskCreationOptions.RunContinuationsAsynchronously);
    }
    readonly BlockingCollection<Work>? queue;
    readonly Thread? thread;
    readonly Action<Action>? execute;
    bool closed;
    internal FixtureWorldDispatcher(Action<Action>? execute = null)
    {
        this.execute = execute;
        if (execute != null) return; // Productive exclusion owns this cohort; no fixture queue/thread.
        queue = new(64);
        thread = new Thread(Run) { IsBackground = true, Name = "private-original-World-fixture" };
        thread.Start();
    }
    internal Task Dispatch(Action action)
    {
        ArgumentNullException.ThrowIfNull(action);
        if (closed) throw new ObjectDisposedException(nameof(FixtureWorldDispatcher));
        if (execute != null) { execute(action); return Task.CompletedTask; }
        if (Thread.CurrentThread == thread) { action(); return Task.CompletedTask; }
        var work = new Work(action);
        try
        {
            if (!queue!.TryAdd(work)) throw new InvalidOperationException("fixture World queue full");
        }
        catch { work.Action = null; throw; }
        return work.Done.Task;
    }
    internal async Task<T> Read<T>(Func<T> read)
    {
        T result = default!;
        await Dispatch(() => result = read()).ConfigureAwait(false);
        return result;
    }
    void Run()
    {
        foreach (var work in queue!.GetConsumingEnumerable())
        {
            Exception? error = null;
            try { work.Action!(); }
            catch (Exception e) { error = e; }
            finally { work.Action = null; }
            if (error == null) work.Done.TrySetResult(true); else work.Done.TrySetException(error);
        }
    }
    public void Dispose()
    {
        if (closed) return;
        closed = true;
        if (execute != null) return;
        queue!.CompleteAdding();
        if (!thread!.Join(TimeSpan.FromSeconds(5))) throw new TimeoutException("fixture World dispatcher failed to quiesce");
        queue.Dispose();
    }
}
