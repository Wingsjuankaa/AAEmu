using System.Collections.Concurrent;

// Explicit private quiescent fixture scheduler. It executes ORIGINAL Game work
// on one thread; it is not a claim that the productive World has this scheduler.
sealed class FixtureWorldDispatcher : IDisposable
{
    sealed class Work(Action action)
    {
        internal Action? Action = action;
        internal readonly TaskCompletionSource<bool> Done = new(TaskCreationOptions.RunContinuationsAsynchronously);
    }
    readonly BlockingCollection<Work> queue = new(64);
    readonly Thread thread;
    bool closed;
    internal FixtureWorldDispatcher()
    {
        thread = new Thread(Run) { IsBackground = true, Name = "private-original-World-fixture" };
        thread.Start();
    }
    internal Task Dispatch(Action action)
    {
        ArgumentNullException.ThrowIfNull(action);
        if (Thread.CurrentThread == thread) { action(); return Task.CompletedTask; }
        var work = new Work(action);
        try
        {
            if (!queue.TryAdd(work)) throw new InvalidOperationException("fixture World queue full");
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
        foreach (var work in queue.GetConsumingEnumerable())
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
        closed = true; queue.CompleteAdding();
        if (!thread.Join(TimeSpan.FromSeconds(5))) throw new TimeoutException("fixture World dispatcher failed to quiesce");
        queue.Dispose();
    }
}
