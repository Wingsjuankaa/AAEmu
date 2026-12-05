using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Utils.AAPak;

// Read-only sparse access, not a patcher or full archive extraction command.
if (args.Length < 4 || args[0] is not ("list" or "extract"))
    throw new ArgumentException("list PAK PREFIX MANIFEST | extract PAK OUTPUT MANIFEST ENTRY...");
var command = args[0];
var source = Path.GetFullPath(args[1]);
var manifestPath = Path.GetFullPath(args[3]);
if (source == manifestPath) throw new ArgumentException("Manifest cannot replace input");
var stat = new FileInfo(source);
var sourceLength = stat.Length;
var sourceTime = stat.LastWriteTimeUtc;
using var raw = File.OpenRead(source);
raw.Seek(-512, SeekOrigin.End);
var footer = new byte[512];
raw.ReadExactly(footer);
var footerSha = Convert.ToHexString(SHA256.HashData(footer)).ToLowerInvariant();
var pak = new AAPak(""); // Avoid the constructor's redundant second header load.
try
{
    if (!pak.OpenPak(source, openAsReadOnly: true) || !pak.isOpen || !pak.readOnly || pak.isDirty)
        throw new InvalidDataException("Package did not open read-only");
    var records = new List<object>();
    long extractedBytes = 0;
    if (command == "list")
    {
        var prefix = args[2].Replace('\\', '/').TrimStart('/');
        if (prefix.Length < 15 || prefix.Contains("..")) throw new ArgumentException("Specific prefix required");
        var matches = pak.pakFiles.Values.Where(f => f.name.StartsWith(prefix, StringComparison.OrdinalIgnoreCase))
            .OrderBy(f => f.name, StringComparer.Ordinal).ToArray();
        if (matches.Length > 512) throw new InvalidDataException("Prefix exceeds 512-entry inventory budget");
        foreach (var entry in matches)
            records.Add(new { entry = entry.name, bytes = entry.size, offset = entry.offset,
                md5 = Convert.ToHexString(entry.md5).ToLowerInvariant() });
    }
    else
    {
        if (args.Length < 5 || args.Length > 37) throw new ArgumentException("Extract 1..33 explicit entries");
        var output = Path.GetFullPath(args[2]);
        var entries = args[4..];
        if (entries.Distinct(StringComparer.OrdinalIgnoreCase).Count() != entries.Length)
            throw new ArgumentException("Duplicate entry");
        foreach (var name in entries)
        {
            if (name.StartsWith('/') || name.Contains('\\') || name.Split('/').Any(p => p is "" or "." or "..") || name.Contains(':'))
                throw new ArgumentException("Unsafe entry path");
            if (!pak.GetFileByName(name, out var entry)) throw new FileNotFoundException(name);
            if (entry.size < 0 || entry.size > 16 * 1024 * 1024 || extractedBytes + entry.size > 64 * 1024 * 1024)
                throw new InvalidDataException("Sparse extraction exceeds 16 MiB/entry or 64 MiB total");
            var destination = Path.GetFullPath(Path.Combine(output, name));
            if (!destination.StartsWith(output.TrimEnd(Path.DirectorySeparatorChar) + Path.DirectorySeparatorChar, StringComparison.Ordinal))
                throw new InvalidDataException("Entry escapes output root");
            Directory.CreateDirectory(Path.GetDirectoryName(destination)!);
            // Refuse overwrites; callers reuse existing verified extracts instead.
            using (var content = pak.ExportFileAsStream(entry))
            using (var file = new FileStream(destination, FileMode.CreateNew, FileAccess.Write))
            {
                content.CopyTo(file);
                if (file.Length != entry.size) throw new InvalidDataException("Short asset extraction");
            }
            using var verify = File.OpenRead(destination);
            var md5 = MD5.HashData(verify);
            if (!md5.SequenceEqual(entry.md5)) throw new InvalidDataException("Package entry MD5 mismatch");
            verify.Position = 0;
            var sha = Convert.ToHexString(SHA256.HashData(verify)).ToLowerInvariant();
            extractedBytes += entry.size;
            records.Add(new { entry = name, bytes = entry.size, offset = entry.offset,
                md5 = Convert.ToHexString(md5).ToLowerInvariant(), sha256 = sha });
        }
    }
    stat.Refresh();
    if (stat.Length != sourceLength || stat.LastWriteTimeUtc != sourceTime || pak.isDirty)
        throw new InvalidDataException("Source package changed while reading");
    var manifest = new { schema_version = 1, mode = command, source_bytes = sourceLength,
        source_mtime_utc = sourceTime, source_footer_sha256 = footerSha,
        whole_package_hash = "not_recomputed_for_this_sparse_read", source_read_only = true,
        extracted_bytes = extractedBytes, records };
    Directory.CreateDirectory(Path.GetDirectoryName(manifestPath)!);
    File.WriteAllText(manifestPath, JsonSerializer.Serialize(manifest, new JsonSerializerOptions { WriteIndented = true }) + "\n");
    Console.WriteLine($"Read-only {command}: {records.Count} entries, {extractedBytes} extracted bytes; package unchanged");
}
finally { pak.ClosePak(); }
