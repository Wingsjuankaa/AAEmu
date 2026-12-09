using System.Buffers.Binary;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoWorldThreatLife(ulong Token, uint ObjId, GoActorKind Kind, GoActorDigest SnapshotSha256);
public readonly record struct GoWorldThreatRow(GoWorldThreatLife Source, int Damage, int Heal, int Direct, GameAggroRowEvidenceLab? AdditionEvidence = null)
{
    public int Total => unchecked(Damage + Heal + Direct);
}
public readonly record struct GoWorldThreatSnapshot(ulong Epoch, ulong Sequence, GoActorEndpoint Endpoint,
    ulong WorldRevision, ulong PreviousRevision, GoWorldThreatFactsFlags Flags, GoWorldThreatLife Owner, IReadOnlyList<GoWorldThreatRow> Rows, bool HasGameEvidence = false, bool HasNativeQualification = false);
public readonly record struct GoWorldThreatAck(ulong Epoch, ulong Sequence, GoActorEndpoint Endpoint,
    ulong WorldRevision, ulong PreviousRevision, GoActorDigest SnapshotSha256, GoWorldThreatLife Owner,
    uint RowCount, GoWorldThreatFactsFlags Flags);

// A separate opt-in profile: World is the sole numeric gameplay authority.
// H3 transports absolute facts. It never reinterprets the H2 Direct command.
public static partial class GoWorldThreatFactsProtocolWire
{
    public const uint Features = 0x2f;
    public const ushort SnapshotOpcode = 0x7f05, AckOpcode = 0x7f06;
    public const int LifeBytes = 48, SnapshotHeaderBytes = 112, RowBytes = 60, MaxRows = 128, AckBytes = 144;
    public const int MaxSnapshotBytes = SnapshotHeaderBytes + RowBytes * MaxRows;
    public static byte[] EncodeHello(GoActorHello value)
    {
        ValidateHello(value);
        var bytes = new byte[GoActorProtocolWire.HelloBytes];
        "AA10GOH3"u8.CopyTo(bytes);
        BinaryPrimitives.WriteUInt16LittleEndian(bytes.AsSpan(8), 3);
        BinaryPrimitives.WriteUInt16LittleEndian(bytes.AsSpan(10), value.Kind);
        BinaryPrimitives.WriteInt32LittleEndian(bytes.AsSpan(12), value.Endpoint.ZoneId);
        BinaryPrimitives.WriteUInt32LittleEndian(bytes.AsSpan(16), value.Endpoint.InstanceId);
        BinaryPrimitives.WriteUInt32LittleEndian(bytes.AsSpan(20), value.Features);
        BinaryPrimitives.WriteUInt64LittleEndian(bytes.AsSpan(24), value.Epoch);
        return bytes;
    }
    public static GoActorHello ReadHello(ReadOnlySpan<byte> bytes)
    {
        if (bytes.Length != GoActorProtocolWire.HelloBytes || !bytes[..8].SequenceEqual("AA10GOH3"u8) ||
            BinaryPrimitives.ReadUInt16LittleEndian(bytes[8..]) != 3)
            throw new GoActorProtocolException("H3 Hello magic/version/exact bytes");
        var value = new GoActorHello(BinaryPrimitives.ReadUInt16LittleEndian(bytes[10..]),
            new(BinaryPrimitives.ReadInt32LittleEndian(bytes[12..]), BinaryPrimitives.ReadUInt32LittleEndian(bytes[16..])),
            BinaryPrimitives.ReadUInt32LittleEndian(bytes[20..]), BinaryPrimitives.ReadUInt64LittleEndian(bytes[24..]));
        ValidateHello(value); return value;
    }
    private static void ValidateHello(GoActorHello value)
    {
        if (value.Features != Features || value.Endpoint.ZoneId <= 0 || value.Kind is not (1 or 2) ||
            (value.Kind == 1 ? value.Epoch != 0 : value.Epoch == 0 || value.Epoch > GoActorProtocolWire.MaxSequence))
            throw new GoActorProtocolException("H3 Hello capability/scope/epoch");
    }
    public static byte[] EncodeWorldThreatSnapshot(GoWorldThreatSnapshot value)
    {
        ArgumentNullException.ThrowIfNull(value.Rows);
        var count = value.Rows.Count;
        ValidateCommon(value.Epoch, value.Sequence, value.Endpoint, value.WorldRevision, value.PreviousRevision, value.Flags, value.Owner, (uint)count);
        if (value.HasNativeQualification && !value.HasGameEvidence) Bad("qualification requires Game evidence");
        var stride = value.HasGameEvidence ? EvidenceRowBytes : RowBytes;
        var bytes = new byte[SnapshotHeaderBytes + count * stride];
        Header(bytes, value.HasNativeQualification ? "AA10WTF3"u8 : value.HasGameEvidence ? "AA10WTF2"u8 : "AA10WTF1"u8, 1); Common(bytes, value.Epoch, value.Sequence, value.Endpoint, value.WorldRevision, value.PreviousRevision);
        W32(bytes, 56, (uint)value.Flags); W32(bytes, 60, (uint)count); WriteLife(bytes.AsSpan(64, LifeBytes), value.Owner);
        uint prior = 0; var tokens = new HashSet<ulong>();
        ulong capture = 0; var births = new HashSet<ulong>();
        for (var i = 0; i < count; i++)
        {
            // Exactly one read: validate and encode the same detached value,
            // never enumerate/re-read an externally supplied collection.
            var row = value.Rows[i]; ValidateRow(row, value.Owner, prior, tokens); prior = row.Source.ObjId;
            var span = bytes.AsSpan(SnapshotHeaderBytes + i * stride, stride);
            WriteLife(span[..LifeBytes], row.Source); W32(span, 48, unchecked((uint)row.Damage));
            W32(span, 52, unchecked((uint)row.Heal)); W32(span, 56, unchecked((uint)row.Direct));
            if (value.HasGameEvidence)
            {
                WriteGameEvidence(span.Slice(RowBytes, GameEvidenceBytes), row.AdditionEvidence, value.HasNativeQualification);
                if (row.AdditionEvidence is { } evidence)
                {
                    if (evidence.UnmodifiedDamageHistory)
                    {
                        var minimum=(long)evidence.Creation.AppliedAmount;
                        if (evidence.LastNonzeroInput is { } last && last.Sequence>evidence.Creation.Sequence) minimum+=last.AppliedAmount;
                        if (row.Damage<0 || row.Heal!=0 || row.Direct!=0 || row.Damage<minimum ||
                            ((evidence.LastNonzeroInput?.Sequence ?? 0)<=evidence.Creation.Sequence && row.Damage!=evidence.Creation.AppliedAmount)) Bad("cumulative history contradicts components");
                    }
                    if ((capture != 0 && capture != evidence.Creation.CaptureId) || !births.Add(evidence.Creation.Sequence)) Bad("Game evidence mixed capture/duplicate birth");
                    capture = evidence.Creation.CaptureId;
                }
            }
            else if (row.AdditionEvidence != null) Bad("Game evidence outside versioned envelope");
        }
        return bytes;
    }
    public static GoWorldThreatSnapshot DecodeWorldThreatSnapshot(ReadOnlySpan<byte> bytes)
    {
        var qualified = bytes.Length >= 8 && bytes[..8].SequenceEqual("AA10WTF3"u8);
        var evidence = qualified || (bytes.Length >= 8 && bytes[..8].SequenceEqual("AA10WTF2"u8));
        var stride = evidence ? EvidenceRowBytes : RowBytes;
        CheckHeader(bytes, qualified ? "AA10WTF3"u8 : evidence ? "AA10WTF2"u8 : "AA10WTF1"u8, 1, SnapshotHeaderBytes, evidence ? MaxEvidenceSnapshotBytes : MaxSnapshotBytes);
        var count = R32(bytes, 60);
        if (count > MaxRows || bytes.Length != SnapshotHeaderBytes + count * stride) Bad("facts row count/exact EOF");
        var rows = new GoWorldThreatRow[(int)count];
        for (var i = 0; i < rows.Length; i++)
        {
            var span = bytes.Slice(SnapshotHeaderBytes + i * stride, stride);
            rows[i] = new(ReadLife(span[..LifeBytes]), unchecked((int)R32(span, 48)), unchecked((int)R32(span, 52)), unchecked((int)R32(span, 56)), evidence ? ReadGameEvidence(span.Slice(RowBytes, GameEvidenceBytes), qualified) : null);
        }
        var value = new GoWorldThreatSnapshot(R64(bytes, 16), R64(bytes, 24), new(unchecked((int)R32(bytes, 32)), R32(bytes, 36)),
            R64(bytes, 40), R64(bytes, 48), (GoWorldThreatFactsFlags)R32(bytes, 56), ReadLife(bytes.Slice(64, LifeBytes)), Array.AsReadOnly(rows), evidence, qualified);
        ValidateSnapshot(value);
        if (!EncodeWorldThreatSnapshot(value).AsSpan().SequenceEqual(bytes)) Bad("facts canonical encoding");
        return value;
    }
    public static byte[] EncodeWorldThreatAck(GoWorldThreatAck value)
    {
        ValidateAck(value);
        var bytes = new byte[AckBytes]; Header(bytes, "AA10WTA1"u8, 1);
        Common(bytes, value.Epoch, value.Sequence, value.Endpoint, value.WorldRevision, value.PreviousRevision);
        value.SnapshotSha256.Write(bytes.AsSpan(56, 32)); WriteLife(bytes.AsSpan(88, LifeBytes), value.Owner);
        W32(bytes, 136, value.RowCount); W32(bytes, 140, (uint)value.Flags); return bytes;
    }
    public static GoWorldThreatAck DecodeWorldThreatAck(ReadOnlySpan<byte> bytes)
    {
        CheckHeader(bytes, "AA10WTA1"u8, 1, AckBytes, AckBytes);
        var value = new GoWorldThreatAck(R64(bytes, 16), R64(bytes, 24), new(unchecked((int)R32(bytes, 32)), R32(bytes, 36)),
            R64(bytes, 40), R64(bytes, 48), GoActorDigest.Read(bytes.Slice(56, 32)), ReadLife(bytes.Slice(88, LifeBytes)),
            R32(bytes, 136), (GoWorldThreatFactsFlags)R32(bytes, 140));
        ValidateAck(value); return value;
    }
    private static void ValidateSnapshot(GoWorldThreatSnapshot value)
    {
        ArgumentNullException.ThrowIfNull(value.Rows);
        var count = value.Rows.Count;
        ValidateCommon(value.Epoch, value.Sequence, value.Endpoint, value.WorldRevision, value.PreviousRevision, value.Flags, value.Owner, (uint)count);
        uint prior = 0;
        var tokens = new HashSet<ulong>();
        for (var i = 0; i < count; i++)
        {
            var row = value.Rows[i]; ValidateRow(row, value.Owner, prior, tokens); prior = row.Source.ObjId;
        }
    }
    private static void ValidateRow(GoWorldThreatRow row, GoWorldThreatLife owner, uint prior, HashSet<ulong> tokens)
    {
        ValidateLife(row.Source);
        if (row.Source.ObjId <= prior) Bad("facts source ObjID order/duplicate");
        if (!tokens.Add(row.Source.Token)) Bad("facts source token duplicate");
        if (row.Source.Token == owner.Token && row.Source != owner) Bad("facts owner token aliases a different life");
        if (row.Source.ObjId == owner.ObjId && row.Source != owner) Bad("facts self life disagreement");
    }
    private static void ValidateAck(GoWorldThreatAck value) => ValidateCommon(value.Epoch, value.Sequence, value.Endpoint,
        value.WorldRevision, value.PreviousRevision, value.Flags, value.Owner, value.RowCount);
    private static void ValidateCommon(ulong epoch, ulong sequence, GoActorEndpoint endpoint, ulong revision, ulong previous,
        GoWorldThreatFactsFlags flags, GoWorldThreatLife owner, uint rows)
    {
        if (!Counter(epoch) || !Counter(sequence) || endpoint.ZoneId <= 0 || !Counter(revision) || previous >= revision ||
            rows > MaxRows || ((uint)flags & ~3u) != 0 || ((flags & GoWorldThreatFactsFlags.Baseline) != 0 ? previous != 0 : previous == 0) ||
            ((flags & GoWorldThreatFactsFlags.OwnerDead) != 0 && rows != 0)) Bad("facts domain/revision/baseline/terminal");
        ValidateLife(owner); if (owner.Kind != GoActorKind.Npc) Bad("facts owner must be NPC");
    }
    private static void ValidateLife(GoWorldThreatLife life)
    {
        if (!Counter(life.Token) || life.ObjId is 0 or > 0xffffff || life.Kind is not (GoActorKind.Player or GoActorKind.Npc)) Bad("facts life domain");
    }
    private static void WriteLife(Span<byte> bytes, GoWorldThreatLife life)
    {
        W64(bytes, 0, life.Token); W32(bytes, 8, life.ObjId); bytes[12] = (byte)life.Kind; life.SnapshotSha256.Write(bytes.Slice(16, 32));
    }
    private static GoWorldThreatLife ReadLife(ReadOnlySpan<byte> bytes)
    {
        if (bytes[13] != 0 || bytes[14] != 0 || bytes[15] != 0) Bad("facts life reserved");
        return new(R64(bytes, 0), R32(bytes, 8), (GoActorKind)bytes[12], GoActorDigest.Read(bytes.Slice(16, 32)));
    }
    private static void Common(Span<byte> bytes, ulong epoch, ulong sequence, GoActorEndpoint endpoint, ulong revision, ulong previous)
    {
        W64(bytes, 16, epoch); W64(bytes, 24, sequence); W32(bytes, 32, unchecked((uint)endpoint.ZoneId));
        W32(bytes, 36, endpoint.InstanceId); W64(bytes, 40, revision); W64(bytes, 48, previous);
    }
    private static void Header(Span<byte> bytes, ReadOnlySpan<byte> magic, ushort operation)
    {
        magic.CopyTo(bytes); W16(bytes, 8, 1); W16(bytes, 10, operation); W32(bytes, 12, (uint)bytes.Length);
    }
    private static void CheckHeader(ReadOnlySpan<byte> bytes, ReadOnlySpan<byte> magic, ushort operation, int min, int max)
    {
        if (bytes.Length < min || bytes.Length > max || !bytes[..8].SequenceEqual(magic) || R16(bytes, 8) != 1 ||
            R16(bytes, 10) != operation || R32(bytes, 12) != bytes.Length) Bad("facts magic/version/operation/extent");
    }
    private static bool Counter(ulong value) => value is > 0 and <= GoActorProtocolWire.MaxSequence;
    private static ushort R16(ReadOnlySpan<byte> bytes, int at) => BinaryPrimitives.ReadUInt16LittleEndian(bytes[at..]);
    private static uint R32(ReadOnlySpan<byte> bytes, int at) => BinaryPrimitives.ReadUInt32LittleEndian(bytes[at..]);
    private static ulong R64(ReadOnlySpan<byte> bytes, int at) => BinaryPrimitives.ReadUInt64LittleEndian(bytes[at..]);
    private static void W16(Span<byte> bytes, int at, ushort value) => BinaryPrimitives.WriteUInt16LittleEndian(bytes[at..], value);
    private static void W32(Span<byte> bytes, int at, uint value) => BinaryPrimitives.WriteUInt32LittleEndian(bytes[at..], value);
    private static void W64(Span<byte> bytes, int at, ulong value) => BinaryPrimitives.WriteUInt64LittleEndian(bytes[at..], value);
    private static void Bad(string reason) => throw new GoActorProtocolException(reason);
}
