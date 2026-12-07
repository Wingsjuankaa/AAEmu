#nullable enable
namespace AAEmu.World.Core.Relay.GoActors;

public sealed record GoZoneWorldCaptureOptions(TimeSpan Period, int MaxActorsPerPump, TimeSpan PumpTimeout)
{
    internal void Validate(int capacity)
    {
        if (Period < TimeSpan.FromMilliseconds(50) || Period > TimeSpan.FromMinutes(1))
            throw new ArgumentOutOfRangeException(nameof(Period));
        if (MaxActorsPerPump is < 1 or > 128 || MaxActorsPerPump > capacity)
            throw new ArgumentOutOfRangeException(nameof(MaxActorsPerPump));
        if (PumpTimeout < TimeSpan.FromMilliseconds(1) || PumpTimeout > TimeSpan.FromHours(1))
            throw new ArgumentOutOfRangeException(nameof(PumpTimeout));
    }
}

public readonly record struct GoZoneWorldCaptureSummary(ulong Started, ulong Completed,
    ulong CoalescedExpirations, ulong Timeouts, bool Busy, bool Stopping, bool Closed, bool Disposed, string Error);

// One timer/loop per owner, not per NPC. The clock only signals; all actual
// getters and snapshots run through Owner.PumpWorldAsync and its dispatcher.
public sealed class GoZoneWorldCaptureSchedule : IAsyncDisposable
{
    private readonly object _gate = new();
    private readonly GoZoneBackendOwner _owner;
    private readonly GoZoneWorldCaptureOptions _options;
    private readonly TimeProvider _time;
    private readonly CancellationTokenSource _stop = new();
    private readonly TaskCompletionSource<bool> _completed = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private ulong _started, _finished, _coalesced, _timeouts;
    private bool _busy, _stopping, _closed, _disposed;
    private string _error = "";

    internal GoZoneWorldCaptureSchedule(GoZoneBackendOwner owner, GoZoneWorldCaptureOptions options, TimeProvider time)
    { _owner = owner; _options = options; _time = time; }
    internal void Start() { _ = RunAsync(); }
    internal int MaxActorsPerPump => _options.MaxActorsPerPump;
    public GoZoneWorldCaptureSummary Summary
    { get { lock (_gate) return new(_started, _finished, _coalesced, _timeouts, _busy, _stopping, _closed, _disposed, _error); } }
    public void Stop()
    {
        lock (_gate) _stopping = true;
        // Do not dispose the CTS: Stop can race owner revocation or Dispose.
        // No WaitHandle is requested and cancellation never releases authority.
        _stop.Cancel();
    }
    public Task DrainAsync() => _completed.Task;
    public async ValueTask DisposeAsync()
    {
        Stop();
        try { await DrainAsync().ConfigureAwait(false); }
        finally
        {
            lock (_gate) _disposed = true;
            // The exact-reference CAS cannot clear a subsequent registration,
            // including when an old caller disposes the same object again.
            _owner.ReleaseCaptureSchedule(this);
        }
    }

    private static void Increment(ref ulong value)
    {
        if (value == ulong.MaxValue) throw new InvalidOperationException("Capture summary counter exhausted");
        ++value;
    }
    private async Task RunAsync()
    {
        Exception? failure = null;
        try
        {
            using var timer = new PeriodicTimer(_options.Period, _time);
            var hasCompleted = false;
            while (true)
            {
                bool tick;
                var retained = false;
                try
                {
                    var wait = timer.WaitForNextTickAsync(_stop.Token);
                    retained = hasCompleted && wait.IsCompletedSuccessfully;
                    tick = await wait.ConfigureAwait(false);
                }
                catch (OperationCanceledException) when (_stop.IsCancellationRequested) { break; }
                if (!tick) break;
                if (_stop.IsCancellationRequested) break;
                // Discard an already retained signal after a pump, regardless
                // of duration/phase. Await a new tick rather than catch up.
                if (retained)
                { lock (_gate) Increment(ref _coalesced); continue; }
                lock (_gate)
                {
                    if (_stopping) break; // Stop and tick admission linearize on this gate.
                    Increment(ref _started); _busy = true;
                }
                try
                {
                    var pump = _owner.PumpWorldAsync(_options.MaxActorsPerPump);
                    try { await pump.WaitAsync(_options.PumpTimeout, _time).ConfigureAwait(false); }
                    catch (TimeoutException) when (!pump.IsCompleted)
                    {
                        Exception? counterError = null;
                        try { lock (_gate) Increment(ref _timeouts); }
                        catch (InvalidOperationException error) { counterError = error; }
                        // Closing the exact assignment wakes held receipts.
                        // A dispatcher that never completes remains an honest
                        // non-drained dependency, never an abandoned live Task.
                        try { _owner.Revoke("World capture pump timeout"); }
                        finally { try { await pump.ConfigureAwait(false); } catch { } }
                        if (counterError != null) throw counterError;
                        throw;
                    }
                    lock (_gate) Increment(ref _finished);
                    hasCompleted = true;
                }
                finally { lock (_gate) _busy = false; }
            }
        }
        catch (Exception error)
        {
            failure = error;
            lock (_gate) _error = error.GetType().Name;
            try { _owner.Revoke("World capture failed: " + error.GetType().Name); }
            catch (Exception closeError) { failure = new AggregateException(error, closeError); }
        }
        finally
        {
            lock (_gate)
            {
                _closed = true; _busy = false;
                if (failure == null) _completed.TrySetResult(true);
                else { _completed.TrySetException(failure); _ = _completed.Task.Exception; }
            }
        }
    }
}
