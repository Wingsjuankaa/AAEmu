// Clock seam only: callbacks execute outside its gate. World, transports,
// PeriodicTimer and receipt handling are the original implementations.
sealed class ControlledClock : TimeProvider
{
    readonly object gate = new();
    readonly List<ClockTimer> timers = [];
    long ticks;
    public override long TimestampFrequency => TimeSpan.TicksPerSecond;
    internal int ActiveTimers { get { lock (gate) return timers.Count; } }
    public override long GetTimestamp() { lock (gate) return ticks; }
    public override DateTimeOffset GetUtcNow() { lock (gate) return DateTimeOffset.UnixEpoch.AddTicks(ticks); }
    public override ITimer CreateTimer(TimerCallback callback, object? state, TimeSpan dueTime, TimeSpan period)
    {
        ArgumentNullException.ThrowIfNull(callback);
        lock (gate)
        {
            if (timers.Count >= 16) throw new InvalidOperationException("controlled clock timer bound");
            var timer = new ClockTimer(this, callback, state); timers.Add(timer); timer.ChangeLocked(dueTime, period); return timer;
        }
    }
    internal void Advance(TimeSpan amount)
    {
        if (amount < TimeSpan.Zero || amount > TimeSpan.FromSeconds(5)) throw new ArgumentOutOfRangeException(nameof(amount));
        long target; lock (gate) target = checked(ticks + amount.Ticks);
        for (var count = 0; ; count++)
        {
            ClockTimer? timer;
            lock (gate)
            {
                timer = timers.Where(t => !t.Disposed && t.Due <= target).OrderBy(t => t.Due).FirstOrDefault();
                if (timer == null) { ticks = target; return; }
                if (count >= 256) throw new InvalidOperationException("controlled clock expiration bound");
                ticks = Math.Max(ticks, timer.Due);
                timer.Due = timer.Period == long.MaxValue ? long.MaxValue : checked(timer.Due + timer.Period);
            }
            timer.Callback(timer.State);
        }
    }
    sealed class ClockTimer(ControlledClock clock, TimerCallback callback, object? state) : ITimer
    {
        internal readonly TimerCallback Callback = callback;
        internal readonly object? State = state;
        internal long Due = long.MaxValue, Period = long.MaxValue;
        internal bool Disposed;
        internal void ChangeLocked(TimeSpan due, TimeSpan period)
        {
            if ((due < TimeSpan.Zero && due != Timeout.InfiniteTimeSpan) || (period < TimeSpan.Zero && period != Timeout.InfiniteTimeSpan))
                throw new ArgumentOutOfRangeException(nameof(due));
            Due = due == Timeout.InfiniteTimeSpan ? long.MaxValue : checked(clock.ticks + due.Ticks);
            Period = period <= TimeSpan.Zero ? long.MaxValue : period.Ticks;
        }
        public bool Change(TimeSpan dueTime, TimeSpan period)
        { lock (clock.gate) { if (Disposed) return false; ChangeLocked(dueTime, period); return true; } }
        public void Dispose() { lock (clock.gate) { if (Disposed) return; Disposed = true; clock.timers.Remove(this); } }
        public ValueTask DisposeAsync() { Dispose(); return ValueTask.CompletedTask; }
    }
}
