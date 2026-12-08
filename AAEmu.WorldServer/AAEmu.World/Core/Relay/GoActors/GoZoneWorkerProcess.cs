#nullable enable
using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;

namespace AAEmu.World.Core.Relay.GoActors;

/// <summary>
/// One Linux worker and its trusted JSONL control pipe. No restart, actor
/// registry or unbounded transcript. The observer must return; Stop cannot
/// interrupt arbitrary observer code and reports a join timeout instead.
/// </summary>
public sealed class GoZoneWorkerProcess : IAsyncDisposable
{
    private const int MaxLineBytes = 128 * 1024, MaxEventBytes = 1024 * 1024;
    private const int MaxEvents = 256, MaxWaiters = 64, MaxControlBytes = 4096, TailBytes = 16 * 1024;
    private static readonly TimeSpan StopGrace = TimeSpan.FromSeconds(10), KillGrace = TimeSpan.FromSeconds(5);
    private readonly object _gate = new();
    private readonly SemaphoreSlim _controlGate = new(1, 1);
    private readonly string _executable, _runtimeConfigPath;
    private readonly byte[] _expectedSha256;
    // The byte ceiling measures retained UTF8 event payloads, not CLR heap/RSS.
    private readonly Queue<(JsonElement Value, int Bytes)> _events = new();
    private readonly byte[] _stderr = new byte[TailBytes];
    private readonly TaskCompletionSource _completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private TaskCompletionSource _pulse = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private Action<JsonElement>? _eventObserver;
    private Process? _process;
    private Task? _stop, _dispose;
    private Exception? _failure;
    private int _eventBytes, _tailStart, _tailLength, _waiters;
    private int? _pid, _exitCode;
    private bool _started, _stopping;

    public GoZoneWorkerProcess(string executable, string expectedSha256, string runtimeConfigPath,
        int runSeconds, Action<JsonElement>? eventObserver = null)
    {
        ArgumentException.ThrowIfNullOrWhiteSpace(executable);
        ArgumentException.ThrowIfNullOrWhiteSpace(runtimeConfigPath);
        if (runSeconds != 0) throw new ArgumentOutOfRangeException(nameof(runSeconds), "The host worker has no test-duration deadline");
        if (expectedSha256 == null || expectedSha256.Length != 64)
            throw new ArgumentException("An exact SHA256 is required", nameof(expectedSha256));
        try { _expectedSha256 = Convert.FromHexString(expectedSha256); }
        catch (FormatException error) { throw new ArgumentException("Invalid worker SHA256", nameof(expectedSha256), error); }
        _executable = Path.GetFullPath(executable);
        _runtimeConfigPath = Path.GetFullPath(runtimeConfigPath);
        _eventObserver = eventObserver;
    }

    public Task Completion => _completion.Task;
    public bool HasExited { get { lock (_gate) return _exitCode.HasValue; } }
    public int? ExitCode { get { lock (_gate) return _exitCode; } }
    public int? ProcessId { get { lock (_gate) return _pid; } }
    public string StderrTail
    {
        get
        {
            lock (_gate)
            {
                var bytes = new byte[_tailLength];
                for (var i = 0; i < bytes.Length; ++i) bytes[i] = _stderr[(_tailStart + i) % TailBytes];
                return Encoding.UTF8.GetString(bytes);
            }
        }
    }

    public void Start()
    {
        lock (_gate)
        {
            if (_started || _stopping) throw new InvalidOperationException("Worker has already started or stopped");
            Process? process = null;
            try
            {
                if (!OperatingSystem.IsLinux()) throw new PlatformNotSupportedException("Go World host requires Linux ELF execution");
                using (var file = File.OpenRead(_executable))
                {
                    Span<byte> magic = stackalloc byte[4];
                    file.ReadExactly(magic);
                    if (!magic.SequenceEqual(new byte[] { 0x7f, (byte)'E', (byte)'L', (byte)'F' }))
                        throw new InvalidDataException("Worker is not an ELF image");
                    file.Position = 0;
                    if (!CryptographicOperations.FixedTimeEquals(SHA256.HashData(file), _expectedSha256))
                        throw new InvalidDataException("Worker ELF SHA256 mismatch");
                }
                if (!File.Exists(_runtimeConfigPath)) throw new FileNotFoundException("Worker runtime config is absent", _runtimeConfigPath);
                process = new Process { StartInfo = new ProcessStartInfo(_executable) {
                    UseShellExecute = false, RedirectStandardInput = true, RedirectStandardOutput = true, RedirectStandardError = true } };
                process.StartInfo.ArgumentList.Add("--lab-runtime-config");
                process.StartInfo.ArgumentList.Add(_runtimeConfigPath);
                process.StartInfo.ArgumentList.Add("--run-seconds");
                process.StartInfo.ArgumentList.Add("0");
                if (!process.Start()) throw new IOException("Worker Process.Start returned false");
                _process = process; _pid = process.Id; _started = true;
                var output = Task.Run(() => ReadOutputAsync(process.StandardOutput.BaseStream));
                var error = Task.Run(() => ReadErrorAsync(process.StandardError.BaseStream));
                _ = CompleteAsync(process, output, error);
            }
            catch (Exception error)
            {
                process?.Dispose(); _process = null; _stopping = true; _eventObserver = null;
                _failure = error; _completion.TrySetException(error); _ = _completion.Task.Exception;
                PulseLocked();
                throw;
            }
        }
    }

    private async Task ReadOutputAsync(Stream? stream)
    {
        try
        {
            var chunk = new byte[8192]; var line = new byte[MaxLineBytes]; var length = 0;
            while (true)
            {
                var read = await stream!.ReadAsync(chunk).ConfigureAwait(false);
                if (read == 0) break;
                for (var i = 0; i < read; ++i)
                {
                    if (chunk[i] == (byte)'\n') { PublishEvent(line.AsMemory(0, length)); length = 0; }
                    else
                    {
                        if (length == MaxLineBytes) throw new InvalidDataException("Worker stdout JSONL line exceeds 128 KiB");
                        line[length++] = chunk[i];
                    }
                }
            }
            if (length != 0) PublishEvent(line.AsMemory(0, length));
        }
        catch (Exception error) { Fail(error); throw; }
        finally { stream = null; }
    }

    private void PublishEvent(ReadOnlyMemory<byte> line)
    {
        if (line.Length != 0 && line.Span[^1] == (byte)'\r') line = line[..^1];
        using var document = JsonDocument.Parse(line, new JsonDocumentOptions { MaxDepth = 128 });
        if (document.RootElement.ValueKind != JsonValueKind.Object ||
            !document.RootElement.TryGetProperty("kind", out var kind) || kind.ValueKind != JsonValueKind.String)
            throw new InvalidDataException("Worker event requires an object and kind");
        var value = document.RootElement.Clone();
        Action<JsonElement>? observer;
        lock (_gate)
        {
            while (_events.Count >= MaxEvents || _eventBytes + line.Length > MaxEventBytes)
                _eventBytes -= _events.Dequeue().Bytes;
            _events.Enqueue((value, line.Length)); _eventBytes += line.Length;
            observer = _eventObserver;
            PulseLocked();
        }
        // Only detached JSON values cross this boundary, outside every lock.
        observer?.Invoke(value);
    }

    private async Task ReadErrorAsync(Stream? stream)
    {
        try
        {
            var bytes = new byte[4096];
            while (true)
            {
                var count = await stream!.ReadAsync(bytes).ConfigureAwait(false);
                if (count == 0) return;
                lock (_gate)
                    for (var i = 0; i < count; ++i)
                    {
                        if (_tailLength == TailBytes) { _stderr[_tailStart] = bytes[i]; _tailStart = (_tailStart + 1) % TailBytes; }
                        else { _stderr[(_tailStart + _tailLength) % TailBytes] = bytes[i]; ++_tailLength; }
                    }
            }
        }
        catch (Exception error) { Fail(error); throw; }
        finally { stream = null; }
    }

    private async Task CompleteAsync(Process? process, Task? output, Task? error)
    {
        Exception? failure = null;
        try
        {
            await process!.WaitForExitAsync().ConfigureAwait(false);
            lock (_gate) _exitCode = process.ExitCode;
            try { await Task.WhenAll(output!, error!).ConfigureAwait(false); }
            catch (Exception readError) { failure = readError; }
            lock (_gate) failure = _failure ?? failure;
            if (failure == null && process.ExitCode != 0)
                failure = new IOException("Go worker exited with code " + process.ExitCode + ": " + StderrTail);
            // Process exit closes the pipe's remote reader. Join any current
            // writer before disposing streams; Stop never waits for this gate
            // before signalling the child.
            await _controlGate.WaitAsync().ConfigureAwait(false);
            try
            {
                lock (_gate) _process = null;
                process.Dispose();
            }
            finally { _controlGate.Release(); }
        }
        catch (Exception completionError) { failure ??= completionError; }
        finally
        {
            // A current control writer can fail while the monitor is joining
            // it. Re-read the recorded failure after that join, before publish.
            lock (_gate) { failure = _failure ?? failure; _eventObserver = null; _process = null; }
            process = null; output = null; error = null;
        }
        if (failure == null) _completion.TrySetResult();
        else { _completion.TrySetException(failure); _ = _completion.Task.Exception; }
        lock (_gate) PulseLocked();
    }

    public async Task<JsonElement> WaitForEventAsync(string kind, uint normalInstance, CancellationToken ct,
        Func<JsonElement, bool>? predicate = null)
    {
        if (string.IsNullOrEmpty(kind) || kind.Length > 128) throw new ArgumentException("Event kind budget", nameof(kind));
        lock (_gate)
        {
            if (!_started) throw new InvalidOperationException("Worker has not started");
            if (_waiters >= MaxWaiters) throw new InvalidOperationException("Worker event waiter capacity");
            ++_waiters;
        }
        JsonElement[]? recent = null;
        try
        {
            while (true)
            {
                ct.ThrowIfCancellationRequested();
                Task pulse;
                Exception? failure;
                lock (_gate) { pulse = _pulse.Task; recent = _events.Select(e => e.Value).ToArray(); failure = _failure; }
                if (failure != null) System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(failure).Throw();
                if (_completion.Task.IsCompleted)
                {
                    await _completion.Task.ConfigureAwait(false);
                    throw new EndOfStreamException("Go worker ended before event " + kind);
                }
                foreach (var value in recent)
                    if (value.TryGetProperty("kind", out var k) && k.GetString() == kind &&
                        value.TryGetProperty("normal_instance_id", out var i) && i.TryGetUInt32(out var instance) && instance == normalInstance &&
                        (predicate == null || predicate(value))) return value;
                recent = null;
                // Completion also pulses. WaitAsync removes its cancellation
                // continuation rather than leaving orphan WhenAny waiters.
                await pulse.WaitAsync(ct).ConfigureAwait(false);
            }
        }
        finally { recent = null; predicate = null; lock (_gate) --_waiters; }
    }

    public async Task SendControlAsync(object command, CancellationToken ct)
    {
        ArgumentNullException.ThrowIfNull(command);
        using var buffer = new ControlBuffer();
        try
        {
            using var writer = new Utf8JsonWriter(buffer);
            JsonSerializer.Serialize(writer, command, command.GetType()); writer.Flush();
        }
        finally { command = null!; }
        await _controlGate.WaitAsync(ct).ConfigureAwait(false);
        Process? process = null;
        try
        {
            lock (_gate)
            {
                if (!_started || _stopping || _completion.Task.IsCompleted || _process == null)
                    throw new InvalidOperationException("Go worker control is not open");
                process = _process;
            }
            try
            {
                await process.StandardInput.BaseStream.WriteAsync(buffer.Line, ct).ConfigureAwait(false);
                await process.StandardInput.BaseStream.FlushAsync(ct).ConfigureAwait(false);
            }
            catch (Exception writeError) { Fail(writeError); throw; } // A cancelled partial line is uncertain, too.
        }
        finally { process = null; _controlGate.Release(); }
    }

    private sealed class ControlBuffer : Stream
    {
        private readonly byte[] _bytes = new byte[MaxControlBytes + 1];
        private int _length;
        internal ReadOnlyMemory<byte> Line { get { _bytes[_length] = (byte)'\n'; return _bytes.AsMemory(0, _length + 1); } }
        public override void Write(byte[] buffer, int offset, int count) => Write(buffer.AsSpan(offset, count));
        public override void Write(ReadOnlySpan<byte> buffer)
        {
            if (buffer.Length > MaxControlBytes - _length) throw new InvalidDataException("Worker control exceeds 4096 bytes");
            buffer.CopyTo(_bytes.AsSpan(_length)); _length += buffer.Length;
        }
        public override bool CanRead => false;
        public override bool CanSeek => false;
        public override bool CanWrite => true;
        public override long Length => _length;
        public override long Position { get => _length; set => throw new NotSupportedException(); }
        public override void Flush() { }
        public override int Read(byte[] buffer, int offset, int count) => throw new NotSupportedException();
        public override long Seek(long offset, SeekOrigin origin) => throw new NotSupportedException();
        public override void SetLength(long value) => throw new NotSupportedException();
    }

    private void PulseLocked()
    {
        var pulse = _pulse;
        _pulse = new(TaskCreationOptions.RunContinuationsAsynchronously);
        pulse.TrySetResult();
    }
    private void Fail(Exception error)
    {
        lock (_gate) { _failure ??= error; _eventObserver = null; PulseLocked(); }
        _ = ObserveStopAsync(StopAsync(CancellationToken.None));
    }
    private static async Task ObserveStopAsync(Task stop) { try { await stop.ConfigureAwait(false); } catch { } }

    public Task StopAsync(CancellationToken ct)
    {
        Task stop;
        lock (_gate)
        {
            _stopping = true;
            if (!_started)
            {
                _eventObserver = null; _completion.TrySetResult(); PulseLocked();
                stop = _stop ??= _completion.Task;
            }
            else stop = _stop ??= Task.Run(StopCoreAsync);
        }
        // Cancelling this caller's wait never cancels the independent teardown.
        return ct.CanBeCanceled ? stop.WaitAsync(ct) : stop;
    }

    [DllImport("libc", EntryPoint = "kill", SetLastError = true)]
    private static extern int Signal(int pid, int signal);

    private async Task StopCoreAsync()
    {
        lock (_gate)
        {
            // Process disposal clears this field under the same gate. Never
            // dereference a captured Process after the completion monitor may
            // have disposed it. ESRCH permits the already exiting child.
            try
            {
                if (_process is { } process && !_exitCode.HasValue && !process.HasExited && Signal(process.Id, 15) != 0)
                {
                    var errno = Marshal.GetLastPInvokeError();
                    if (errno != 3) { _failure ??= new IOException("SIGTERM failed, errno " + errno); PulseLocked(); }
                }
            }
            catch (Exception signalError) { _failure ??= signalError; PulseLocked(); }
        }
        try { await _completion.Task.WaitAsync(StopGrace).ConfigureAwait(false); }
        catch (TimeoutException) when (!_completion.Task.IsCompleted)
        {
            var fallback = new TimeoutException("Go worker did not join after SIGTERM; Kill fallback required");
            Exception? killError = null;
            lock (_gate)
            {
                _failure ??= fallback; PulseLocked();
                try { if (_process is { } process && !_exitCode.HasValue && !process.HasExited) process.Kill(entireProcessTree: true); }
                catch (Exception error) { killError = error; }
            }
            try { await _completion.Task.WaitAsync(KillGrace).ConfigureAwait(false); }
            catch (Exception joinError)
            { throw killError == null ? new AggregateException(fallback, joinError) : new AggregateException(fallback, killError, joinError); }
            throw killError == null ? fallback : new AggregateException(fallback, killError);
        }
    }

    public ValueTask DisposeAsync()
    {
        lock (_gate) return new(_dispose ??= Task.Run(DisposeCoreAsync));
    }
    private async Task DisposeCoreAsync()
    {
        try { await StopAsync(CancellationToken.None).ConfigureAwait(false); }
        finally
        {
            // Completion's monitor owns Process.Dispose after both readers and
            // the current writer join. Never dispose beneath a live callback.
            if (_completion.Task.IsCompleted)
                lock (_gate) { _eventObserver = null; _events.Clear(); _eventBytes = 0; PulseLocked(); }
        }
    }
}
