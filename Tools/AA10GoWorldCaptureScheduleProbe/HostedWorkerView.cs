using System.Diagnostics;
using System.Text;
using System.Text.Json;
using System.Reflection;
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
    readonly CancellationTokenSource sampleStop = new();
    Task? sampler;
    JsonElement? lastSampled;
    Exception? sampleFailure;
    bool samplesStopped;
    long bytes;
    // The longer reactive3497 + two-guard acceptance run retains its complete
    // lossless Tool transcript. This does not resize the production worker ring.
    readonly int maxHostedEvents = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REACTIVE_ROAMING3497") == "1" ? 32768 : 16384;
    // Three-owner App147 measured 13,932 events at the 32MiB byte cap
    // before completing its old scenes. Preserve the lossless bounded Tool
    // capture; production ring/event limits and ownership remain unchanged.
    // AI15's two bounded sequential ordinary cohorts retain their complete
    // lifecycle trace. A failed long combat already reached the32MiB Tool cap.
    internal static long TranscriptByteLimit()=>Environment.GetEnvironmentVariable("AAEMU_ZONEGO_OTHER_SOLO_ROAMING")=="1"||
        Environment.GetEnvironmentVariable("AAEMU_ZONEGO_FOCUS_SCENARIO")=="hold-lifecycle"||File.Exists("/hold-crossarm-route.json")
        ?64L*1024*1024:Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REACTIVE_ROAMING3497")=="1"?32L*1024*1024:16L*1024*1024;
    readonly long maxHostedBytes=TranscriptByteLimit();
    internal HostedWorkerView(string output) => directory = output;
    private HostedWorkerView(string output,long validationLimit):this(output){maxHostedBytes=validationLimit;}
    internal HostedWorkerView(string binary, string config, string output, int seconds, int maxEvents = 4096)
    { directory = output; legacy = new(binary, config, output, seconds, maxEvents); }
    // Focal stress of the actual observer on the recorded failed run. Repeating
    // the trace is synthetic byte-pressure only, never an actor/gameplay replay.
    internal static bool ValidateRecordedTranscript(string input,string output)
    {
        if(!File.Exists(input)||new FileInfo(input).Length>64L*1024*1024||TranscriptByteLimit()!=64L*1024*1024)
            throw new ArgumentException("bounded original transcript and joint64MiB Tool profile required");
        var old=new HostedWorkerView(output,32L*1024*1024);
        var current=new HostedWorkerView(output);
        var oldRejected=false;long linesRead=0;
        for(var pass=0;pass<2;pass++)foreach(var line in File.ReadLines(input)){
            if(string.IsNullOrWhiteSpace(line))continue;
            using var document=JsonDocument.Parse(line);
            if(!oldRejected)try{old.Observe(document.RootElement);}catch(IOException error)when(error.Message.StartsWith("hosted Tool transcript budget:")){oldRejected=true;}
            current.Observe(document.RootElement);linesRead++;
        }
        var passed=oldRejected&&current.events.Count==linesRead&&current.bytes>32L*1024*1024&&current.bytes<=current.maxHostedBytes;
        Directory.CreateDirectory(output);
        File.WriteAllText(Path.Combine(output,"hosted-transcript-replay.json"),JsonSerializer.Serialize(new{
            passed,source_input_bytes=new FileInfo(input).Length,synthetic_trace_repetitions=2,old32MiB_rejected=oldRejected,
            events=current.events.Count,retained_UTF8_bytes=current.bytes,max_events=current.maxHostedEvents,max_bytes=current.maxHostedBytes,
            World_started=false,MySQL_started=false,actors_simulated=0,gameplay_acceptance=false,full_transcript_copies_written=0}));
        old.sampleStop.Dispose();current.sampleStop.Dispose();return passed;
    }

    internal void Attach(GoZoneWorkerProcess worker)
    {
        if (ReferenceEquals(hosted, worker)) return;
        if (legacy != null || hosted != null) throw new InvalidOperationException("worker view already attached");
        hosted = worker;
    }
    // The real Program constructs its own host. Observe that host's existing
    // bounded event ring without replacing callbacks, transports or ownership.
    // JsonElement identity is retained by the original queue; overlap detects
    // an overrun instead of silently presenting a partial transcript as whole.
    internal void AttachReadOnlyRing(GoZoneWorkerProcess worker)
    {
        Attach(worker);
        if (sampler != null) throw new InvalidOperationException("worker ring sampler already attached");
        SampleRecent();
        sampler = Task.Run(async () => {
            try
            {
                while (!sampleStop.IsCancellationRequested)
                {
                    SampleRecent();
                    await Task.Delay(5, sampleStop.Token).ConfigureAwait(false);
                }
            }
            catch (OperationCanceledException) when (sampleStop.IsCancellationRequested) { }
            catch (Exception error) { lock (gate) sampleFailure = error; }
        });
    }
    void SampleRecent()
    {
        var worker = hosted ?? throw new InvalidOperationException("worker not attached");
        var type = typeof(GoZoneWorkerProcess);
        var workerGate = type.GetField("_gate", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(worker)!;
        JsonElement[] recent;
        lock (workerGate)
        {
            var ring = (Queue<(JsonElement Value, int Bytes)>)type.GetField("_events", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(worker)!;
            recent = ring.Select(item => item.Value).ToArray();
        }
        var start = 0;
        if (lastSampled is { } last)
        {
            var index = Array.FindIndex(recent, value => value.Equals(last));
            if (index < 0) throw new IOException("original worker ring overran the read-only Tool observer");
            start = index + 1;
        }
        for (var index = start; index < recent.Length; ++index) Observe(recent[index]);
        if (recent.Length != 0) lastSampled = recent[^1];
    }
    internal async Task StopReadOnlyRingAsync()
    {
        if (sampler == null || samplesStopped) return;
        sampleStop.Cancel();
        await sampler.ConfigureAwait(false);
        samplesStopped = true;
        lock (gate) { if (sampleFailure != null) throw new IOException("worker ring observation failed", sampleFailure); }
        try { SampleRecent(); }
        catch (Exception error) { lock (gate) sampleFailure = error; throw; }
    }
    internal void Observe(JsonElement value)
    {
        var line = value.GetRawText(); var length = Encoding.UTF8.GetByteCount(line);
        lock (gate)
        {
            if (events.Count >= maxHostedEvents || length > 1024 * 1024 || bytes + length > maxHostedBytes)
                throw new IOException($"hosted Tool transcript budget: events={events.Count}/{maxHostedEvents}, bytes={bytes}+{length}/{maxHostedBytes}");
            bytes += length; events.Add(value.Clone()); lines.Add(line);
        }
    }
    internal JsonElement[] Events { get { if (legacy != null) return legacy.Events; lock (gate) {
        if (sampleFailure != null) throw new IOException("worker ring observation failed", sampleFailure);
        return events.ToArray(); } } }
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
            await StopReadOnlyRingAsync();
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
