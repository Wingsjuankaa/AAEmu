using System.Diagnostics;
using System.Text.Json;

// The only Go executable is Root's frozen production zoneworker. This helper
// supplies its explicit private stdin controller and preserves actual JSONL.
sealed class RuntimeWorkerProcess : IAsyncDisposable
{
    readonly Process process;
    readonly Task output;
    readonly Task<string> error;
    readonly object gate = new();
    readonly List<JsonElement> events = [];
    readonly List<string> lines = [];
    readonly string directory;
    readonly int eventLimit;
    long bytes;
    internal RuntimeWorkerProcess(string binary, string config, string directory, int seconds, int maxEvents = 4096)
    {
        if (maxEvents is <= 0 or > 16384) throw new ArgumentOutOfRangeException(nameof(maxEvents));
        eventLimit = maxEvents;
        this.directory = directory;
        process = new() { StartInfo = new(binary) { UseShellExecute = false, RedirectStandardInput = true,
            RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-runtime-config"); process.StartInfo.ArgumentList.Add(config);
        process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add(seconds.ToString(System.Globalization.CultureInfo.InvariantCulture));
        if (!process.Start()) throw new Exception("production runtime worker failed to start");
        process.StandardInput.AutoFlush = true;
        output = ReadOutput(); error = process.StandardError.ReadToEndAsync();
    }
    internal JsonElement[] Events { get { lock (gate) return events.ToArray(); } }
    internal int ExitCode => process.ExitCode;
    internal bool HasExited => process.HasExited;
    async Task ReadOutput()
    {
        while (await process.StandardOutput.ReadLineAsync() is { } line)
        {
            if (line.Length > 1024 * 1024) throw new IOException("worker JSON line budget");
            using var doc = JsonDocument.Parse(line);
            lock (gate)
            {
                if (events.Count >= eventLimit || bytes + line.Length > 16 * 1024 * 1024) throw new IOException("worker transcript budget");
                bytes += line.Length; lines.Add(line); events.Add(doc.RootElement.Clone());
            }
        }
    }
    internal async Task<JsonElement> WaitFor(string kind, uint instance, int occurrence = 1)
    {
        var until = Stopwatch.StartNew();
        while (until.Elapsed < TimeSpan.FromSeconds(6))
        {
            if (output.IsFaulted) await output;
            var matching = Events.Where(e => e.TryGetProperty("kind", out var k) && k.GetString() == kind &&
                e.TryGetProperty("normal_instance_id", out var i) && i.GetUInt32() == instance).ToArray();
            if (matching.Length >= occurrence) return matching[occurrence - 1];
            if (process.HasExited) throw new Exception("worker exited before " + kind + ": " + await error);
            await Task.Delay(5);
        }
        throw new TimeoutException("worker event " + kind + " instance " + instance);
    }
    internal Task Control(object command) => process.StandardInput.WriteLineAsync(JsonSerializer.Serialize(command));
    internal async Task<JsonElement> WaitWhere(Func<JsonElement, bool> predicate, string description)
    {
        var until = Stopwatch.StartNew();
        while (until.Elapsed < TimeSpan.FromSeconds(6))
        {
            if (output.IsFaulted) await output;
            foreach (var value in Events) if (predicate(value)) return value;
            if (process.HasExited) throw new Exception("worker exited before " + description + ": " + await error);
            await Task.Delay(5);
        }
        throw new TimeoutException(description);
    }
    internal void UnexpectedControlEOF() => process.StandardInput.Close();
    internal async Task WaitForExit(int expectedExit, int seconds = 30)
    {
        await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(seconds));
        await output;
        if (process.ExitCode != expectedExit) throw new Exception("worker exit " + process.ExitCode + ", expected " + expectedExit + ": " + await error);
    }
    public async ValueTask DisposeAsync()
    {
        if (!process.HasExited) { process.Kill(); await process.WaitForExitAsync(); }
        try { await output; }
        finally
        {
            Directory.CreateDirectory(directory);
            string[] captured; lock (gate) captured = lines.ToArray();
            await File.WriteAllLinesAsync(Path.Combine(directory, "go-runtime.jsonl"), captured);
            await File.WriteAllTextAsync(Path.Combine(directory, "go-runtime.stderr.log"), await error);
            process.Dispose();
        }
    }
}
