using System.Diagnostics;
using System.Text;
using System.Text.Json;
using AAEmu.World.Core.Relay.GoActors;

// Tool-only bounded transcript/wait view. Main0 never starts, controls or stops
// a process here: the productive host owns it. Historical modes retain their
// accepted RuntimeWorkerProcess semantics through the legacy constructor.
sealed class HostedWorkerView : IAsyncDisposable
{
    readonly RuntimeWorkerProcess? legacy;
    readonly string directory;
    readonly object gate = new();
    readonly List<JsonElement> events = [];
    readonly List<string> lines = [];
    GoZoneWorkerProcess? hosted;
    long bytes;
    internal HostedWorkerView(string output) => directory = output;
    internal HostedWorkerView(string binary, string config, string output, int seconds, int maxEvents = 4096)
    { directory = output; legacy = new(binary, config, output, seconds, maxEvents); }
    internal void Attach(GoZoneWorkerProcess worker)
    {
        if (ReferenceEquals(hosted, worker)) return;
        if (legacy != null || hosted != null) throw new InvalidOperationException("worker view already attached");
        hosted = worker;
    }
    internal void Observe(JsonElement value)
    {
        var line = value.GetRawText(); var length = Encoding.UTF8.GetByteCount(line);
        lock (gate)
        {
            if (events.Count >= 16384 || length > 1024 * 1024 || bytes + length > 16 * 1024 * 1024)
                throw new IOException("hosted Tool transcript budget");
            bytes += length; events.Add(value.Clone()); lines.Add(line);
        }
    }
    internal JsonElement[] Events { get { if (legacy != null) return legacy.Events; lock (gate) return events.ToArray(); } }
    internal bool HasExited => legacy?.HasExited ?? hosted?.HasExited ?? false;
    internal int ExitCode => legacy?.ExitCode ?? hosted?.ExitCode ?? throw new InvalidOperationException("worker has not exited");
    internal Task Control(object command) => legacy?.Control(command) ??
        throw new InvalidOperationException("Main0 controls belong exclusively to GoZoneBackendHost");
    internal void UnexpectedControlEOF()
    {
        if (legacy == null) throw new InvalidOperationException("Main0 shutdown belongs to GoZoneBackendHost");
        legacy.UnexpectedControlEOF();
    }
    internal Task<JsonElement> WaitFor(string kind, uint instance, int occurrence = 1) => legacy != null
        ? legacy.WaitFor(kind, instance, occurrence)
        : WaitWhere(e => e.TryGetProperty("kind", out var k) && k.GetString() == kind &&
            e.TryGetProperty("normal_instance_id", out var i) && i.GetUInt32() == instance,
            "hosted worker event " + kind, occurrence);
    internal async Task<JsonElement> WaitWhere(Func<JsonElement, bool> predicate, string description, int occurrence = 1)
    {
        if (legacy != null) return await legacy.WaitWhere(predicate, description);
        var timer = Stopwatch.StartNew();
        while (timer.Elapsed < TimeSpan.FromSeconds(6))
        {
            var matching = Events.Where(predicate).ToArray();
            if (matching.Length >= occurrence) return matching[occurrence - 1];
            if (hosted != null && hosted.Completion.IsCompleted)
            {
                await hosted.Completion;
                throw new EndOfStreamException("hosted worker exited before " + description);
            }
            await Task.Delay(5);
        }
        throw new TimeoutException(description);
    }
    internal async Task WaitForExit(int expectedExit, int seconds = 30)
    {
        if (legacy != null) { await legacy.WaitForExit(expectedExit, seconds); return; }
        if (hosted == null) throw new InvalidOperationException("hosted worker view not attached");
        await hosted.Completion.WaitAsync(TimeSpan.FromSeconds(seconds));
        if (hosted.ExitCode != expectedExit)
            throw new IOException("hosted worker exit " + hosted.ExitCode + ", expected " + expectedExit + ": " + hosted.StderrTail);
    }
    public async ValueTask DisposeAsync()
    {
        if (legacy != null) { await legacy.DisposeAsync(); return; }
        try
        {
            if (hosted != null && hosted.Completion.IsCompleted) await hosted.Completion;
        }
        finally
        {
            Directory.CreateDirectory(directory);
            string[] captured; lock (gate) captured = lines.ToArray();
            await File.WriteAllLinesAsync(Path.Combine(directory, "go-runtime.jsonl"), captured);
            // The production worker intentionally retains only its bounded tail.
            await File.WriteAllTextAsync(Path.Combine(directory, "go-runtime.stderr.log"), hosted?.StderrTail ?? "");
        }
    }
}
