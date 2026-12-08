using System.Security.Cryptography;
using AAEmu.Commons.Utils.AAPak;
using PakArchive = AAEmu.Commons.Utils.AAPak.AAPak;

namespace AAEmu.UnitTests.Commons.Utils.AAPak;

public class AAPakReadOnlyTests
{
    private const string FirstName = "game/first.bin";
    private const string SecondName = "game/nested/second.bin";
    private const string DeletedName = "game/deleted.bin";
    private static readonly byte[] FirstBytes = [0, 1, 2, 0, 254, 255, 17, 33, 65];
    private static readonly byte[] SecondBytes = Enumerable.Range(0, 513).Select(i => (byte)(i % 251)).ToArray();
    private static readonly DateTime Created = new(2020, 1, 2, 3, 4, 5, DateTimeKind.Utc);
    private static readonly DateTime Modified = new(2021, 6, 7, 8, 9, 10, DateTimeKind.Utc);

    [Test]
    [Arguments(PakFileType.TypeA)]
    [Arguments(PakFileType.TypeB)]
    [Arguments(PakFileType.TypeF)]
    public async Task ReadOnlyOpen_PreservesIndexExportsAndBytes_WithoutRetainingRawFat(PakFileType type)
    {
        using var fixture = new SyntheticPak(type);
        var before = SHA256.HashData(File.ReadAllBytes(fixture.Path));
        var pak = new PakArchive(fixture.Path);
        try
        {
            await Assert.That(pak.isOpen).IsTrue();
            await Assert.That(pak.readOnly).IsTrue();
            await AssertFixtureIndex(pak, type);
            await AssertEmptyRawFat(pak);
            await AssertExport(pak, FirstName, FirstBytes);
            await AssertExport(pak, SecondName, SecondBytes);

            await Assert.That(pak.GetFileByName("game/missing.bin", out var missing)).IsFalse();
            await Assert.That(ReferenceEquals(missing, PakArchive.nullAAPakFileInfo)).IsTrue();
            await Assert.That(pak.FileExists(DeletedName)).IsFalse();
            using (var absent = pak.ExportFileAsStream("game/missing.bin"))
            {
                await Assert.That(absent.Length).IsEqualTo(0L);
                await Assert.That(absent.ReadByte()).IsEqualTo(-1);
            }

            await Assert.That(pak.GetFileByName(FirstName, out var first)).IsTrue();
            using (var replacement = new MemoryStream([9, 8, 7]))
                await Assert.That(pak.ReplaceFile(ref first, replacement, Modified)).IsFalse();
            await Assert.That(pak.DeleteFile(FirstName)).IsFalse();
            using (var addition = new MemoryStream([6, 5, 4]))
                await Assert.That(pak.AddFileFromStream("game/new.bin", addition, Created, Modified, false, out _)).IsFalse();
            await Assert.That(pak.isDirty).IsFalse();

            pak.ClosePak();
            await Assert.That(pak.OpenPak(fixture.Path, true)).IsTrue();
            await AssertFixtureIndex(pak, type);
            await AssertEmptyRawFat(pak);
            await AssertExport(pak, SecondName, SecondBytes);
        }
        finally { pak.ClosePak(); }
        await Assert.That(Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(fixture.Path))))
            .IsEqualTo(Convert.ToHexString(before));
    }

    [Test]
    [Arguments(PakFileType.TypeA)]
    [Arguments(PakFileType.TypeB)]
    [Arguments(PakFileType.TypeF)]
    public async Task PublicReadFileTable_SupportsOnDemandAndExplicitRawFat(PakFileType type)
    {
        using var fixture = new SyntheticPak(type);
        var pak = new PakArchive(fixture.Path);
        try
        {
            await Assert.That(pak.isOpen).IsTrue();
            await AssertEmptyRawFat(pak);
            pak.pakFiles.Clear(); pak.extraFiles.Clear();
            pak._header.ReadFileTable(); // Public API after streamed Open, no LoadRawFAT prerequisite.
            await AssertFixtureIndex(pak, type);
            await AssertEmptyRawFat(pak);
            await AssertExport(pak, FirstName, FirstBytes);

            await Assert.That(pak._header.LoadRawFAT()).IsTrue();
            await Assert.That(pak._header.FAT.Length).IsGreaterThanOrEqualTo(0x200L);
            await Assert.That(pak._header.FAT.Capacity).IsGreaterThanOrEqualTo(0x200);
            var rawLength = pak._header.FAT.Length;
            var rawCapacity = pak._header.FAT.Capacity;
            pak.pakFiles.Clear(); pak.extraFiles.Clear();
            pak._header.ReadFileTable();
            await AssertFixtureIndex(pak, type);
            await Assert.That(pak._header.FAT.Length).IsEqualTo(rawLength);
            await Assert.That(pak._header.FAT.Capacity).IsEqualTo(rawCapacity);
            await AssertExport(pak, SecondName, SecondBytes);

            pak.ClosePak();
            await Assert.That(pak.OpenPak(fixture.Path, true)).IsTrue();
            await AssertFixtureIndex(pak, type);
            await AssertEmptyRawFat(pak); // A new RO header must also release previously explicit raw storage.
        }
        finally { pak.ClosePak(); }
    }

    [Test]
    [Arguments(PakFileType.TypeA)]
    [Arguments(PakFileType.TypeB)]
    [Arguments(PakFileType.TypeF)]
    public async Task WritableSave_PreservesOriginalMutationApi_ThenReopensReadOnlyWithoutRawFat(PakFileType type)
    {
        using var fixture = new SyntheticPak(type);
        var pak = new PakArchive(fixture.Path, false);
        byte[] replacementBytes = [71, 0, 72, 255];
        byte[] addedBytes = [90, 91, 92];
        try
        {
            await Assert.That(pak.isOpen).IsTrue();
            await Assert.That(pak.readOnly).IsFalse();
            await AssertFixtureIndex(pak, type);
            await Assert.That(pak._header.FAT.Length).IsGreaterThanOrEqualTo(0x200L);
            await Assert.That(pak._header.FAT.Capacity).IsGreaterThanOrEqualTo(0x200);
            await Assert.That(pak.GetFileByName(FirstName, out var first)).IsTrue();
            using (var replacement = new MemoryStream(replacementBytes))
                await Assert.That(pak.ReplaceFile(ref first, replacement, Modified.AddDays(1))).IsTrue();
            using (var addition = new MemoryStream(addedBytes))
                await Assert.That(pak.AddFileFromStream("game/new.bin", addition, Created, Modified, false, out _)).IsTrue();
            await Assert.That(pak.DeleteFile(SecondName)).IsTrue();
            await Assert.That(pak.isDirty).IsTrue();
            pak.SaveHeader();
            await Assert.That(pak.isDirty).IsFalse();
            await Assert.That(pak._header.FAT.Length).IsGreaterThanOrEqualTo(0x200L);
            await AssertExport(pak, FirstName, replacementBytes);
            pak.ClosePak();

            await Assert.That(pak.OpenPak(fixture.Path, true)).IsTrue(); // Reuse the SAME RW->RO archive/header object.
            await Assert.That(pak.readOnly).IsTrue();
            await Assert.That(pak.PakType).IsEqualTo(type);
            await AssertEmptyRawFat(pak);
            await Assert.That(pak.pakFiles.Count).IsEqualTo(2);
            await Assert.That(pak.extraFiles.Count).IsEqualTo(1);
            await Assert.That(pak.FileExists(SecondName)).IsFalse();
            await AssertExport(pak, FirstName, replacementBytes);
            await AssertExport(pak, "game/new.bin", addedBytes);
            await Assert.That(pak.GetFileByName(FirstName, out first)).IsTrue();
            await Assert.That(first.modifyTime).IsEqualTo(Modified.AddDays(1).ToFileTimeUtc());
            await Assert.That(Convert.ToHexString(first.md5)).IsEqualTo(Convert.ToHexString(MD5.HashData(replacementBytes)));
        }
        finally { pak.ClosePak(); }
    }

    [Test]
    [Arguments(PakFileType.TypeA)]
    [Arguments(PakFileType.TypeB)]
    [Arguments(PakFileType.TypeF)]
    public async Task EmptyArchive_ReadOnlyHeaderAndOnDemandTable_RetainNoRawFat(PakFileType type)
    {
        using var fixture = new SyntheticPak(type, empty: true);
        var pak = new PakArchive(fixture.Path);
        try
        {
            await Assert.That(pak.isOpen).IsTrue();
            await Assert.That(pak.PakType).IsEqualTo(type);
            await Assert.That(pak._header.fileCount).IsEqualTo(0u);
            await Assert.That(pak._header.extraFileCount).IsEqualTo(0u);
            await Assert.That(pak.pakFiles.Count).IsEqualTo(0);
            await Assert.That(pak.extraFiles.Count).IsEqualTo(0);
            await AssertEmptyRawFat(pak);
            pak._header.ReadFileTable();
            await AssertEmptyRawFat(pak);
            await Assert.That(pak.FileExists("anything")).IsFalse();
        }
        finally { pak.ClosePak(); }
    }

    private static async Task AssertEmptyRawFat(PakArchive pak)
    {
        await Assert.That(pak._header.FAT.Length).IsEqualTo(0L);
        await Assert.That(pak._header.FAT.Capacity).IsEqualTo(0);
    }

    private static async Task AssertFixtureIndex(PakArchive pak, PakFileType type)
    {
        await Assert.That(pak.PakType).IsEqualTo(type);
        await Assert.That(pak._header.fileCount).IsEqualTo(2u);
        await Assert.That(pak._header.extraFileCount).IsEqualTo(1u);
        await Assert.That(pak.pakFiles.Count).IsEqualTo(2);
        await Assert.That(pak.extraFiles.Count).IsEqualTo(1);
        await Assert.That(pak._header.FirstFileInfoOffset).IsEqualTo(2048L);
        await Assert.That(pak._header.AddFileOffset).IsEqualTo(2048L);
        foreach (var (name, data, offset, index) in new[] {
            (FirstName, FirstBytes, 0L, 0), (SecondName, SecondBytes, 512L, 1) })
        {
            await Assert.That(pak.GetFileByName(name, out var entry)).IsTrue();
            await Assert.That(entry.name).IsEqualTo(name);
            await Assert.That(entry.offset).IsEqualTo(offset);
            await Assert.That(entry.size).IsEqualTo((long)data.Length);
            await Assert.That(entry.sizeDuplicate).IsEqualTo((long)data.Length);
            await Assert.That(entry.paddingSize).IsEqualTo((512 - data.Length % 512) % 512);
            await Assert.That(entry.createTime).IsEqualTo(Created.ToFileTimeUtc());
            await Assert.That(entry.modifyTime).IsEqualTo(Modified.ToFileTimeUtc());
            await Assert.That(Convert.ToHexString(entry.md5)).IsEqualTo(Convert.ToHexString(MD5.HashData(data)));
            // Preserve the original TypeB public-index convention, including its
            // -1 entry index on live rows. This change does not normalize formats.
            await Assert.That(entry.entryIndexNumber).IsEqualTo(type == PakFileType.TypeB ? -1 : index);
            await Assert.That(entry.deletedIndexNumber).IsEqualTo(type == PakFileType.TypeB ? index : -1);
            await Assert.That(pak.GetFileByIndex(index, out var byIndex)).IsEqualTo(type != PakFileType.TypeB);
            if (type != PakFileType.TypeB)
                await Assert.That(byIndex.name).IsEqualTo(name);
        }
        var deleted = pak.extraFiles[0];
        await Assert.That(deleted.name).IsEqualTo("__unused__");
        await Assert.That(deleted.offset).IsEqualTo(1536L);
        await Assert.That(deleted.size).IsEqualTo(512L);
        await Assert.That(deleted.sizeDuplicate).IsEqualTo(512L);
        await Assert.That(deleted.paddingSize).IsEqualTo(0);
        await Assert.That(Convert.ToHexString(deleted.md5)).IsEqualTo(new string('0', 32));
    }

    private static async Task AssertExport(PakArchive pak, string name, byte[] expected)
    {
        using (var stream = pak.ExportFileAsStream(name))
        {
            await Assert.That(stream.CanWrite).IsFalse();
            await Assert.That(stream.Length).IsEqualTo((long)expected.Length);
            var bytes = new byte[expected.Length]; stream.ReadExactly(bytes);
            await Assert.That(Convert.ToHexString(bytes)).IsEqualTo(Convert.ToHexString(expected));
            await Assert.That(stream.ReadByte()).IsEqualTo(-1);
        }
        await Assert.That(pak.GetFileByName(name, out var entry)).IsTrue();
        using var byInfo = pak.ExportFileAsStream(entry);
        using var exported = new MemoryStream(); byInfo.CopyTo(exported);
        await Assert.That(Convert.ToHexString(exported.ToArray())).IsEqualTo(Convert.ToHexString(expected));
    }

    private sealed class SyntheticPak : IDisposable
    {
        private readonly DirectoryInfo _directory = Directory.CreateTempSubdirectory("aaemu-aapak-readonly-");
        public string Path { get; }

        public SyntheticPak(PakFileType type, bool empty = false)
        {
            Path = System.IO.Path.Combine(_directory.FullName, "tiny.pak");
            var pak = new PakArchive("") { PakType = type };
            try
            {
                if (!pak.NewPak(Path)) throw new InvalidOperationException("Synthetic archive creation failed");
                if (!empty)
                {
                    Add(pak, FirstName, FirstBytes); Add(pak, SecondName, SecondBytes);
                    Add(pak, DeletedName, [1, 3, 5, 7, 9]);
                    if (!pak.DeleteFile(DeletedName)) throw new InvalidOperationException("Synthetic archive deletion failed");
                }
                pak.SaveHeader();
            }
            finally { pak.ClosePak(); }
        }

        private static void Add(PakArchive pak, string name, byte[] bytes)
        {
            using var data = new MemoryStream(bytes);
            if (!pak.AddAsNewFile(name, data, Created, Modified, false, out _))
                throw new InvalidOperationException("Synthetic archive addition failed: " + name);
        }

        public void Dispose() => _directory.Delete(recursive: true);
    }
}
