using System.Buffers.Binary;

namespace AAEmu.World.Core.Relay.GoActors;

public enum GoActorProfile { ActorV1, WorldDirectV2, WorldThreatFactsV3, WorldStateV4, WorldActionsV5, SceneV6 }
public readonly record struct GoWorldDirectLife(ulong Token, ulong Revision, uint ObjId, GoActorKind Kind, GoActorDigest SnapshotSha256, GoActorStatContext Stats);
public readonly record struct GoWorldDirectCommand(ulong Epoch, ulong Sequence, ulong ExpectedTableRevision, GoActorEndpoint Endpoint, int Amount, GoWorldDirectLife Owner, GoWorldDirectLife Source);
// Wire order is Direct,Damage,Heal; it differs from Game.AggroComponents.
public readonly record struct GoWorldDirectComponents(int Direct, int Damage, int Heal, int Total)
{
    public static GoWorldDirectComponents DirectOnly(int value) => new(value, 0, 0, value);
}
public readonly record struct GoWorldDirectArithmetic(uint SourceProductBits, uint IncomingProductBits, int SourceTruncated, int Delta);
public readonly record struct GoWorldDirectResult(ulong Epoch, ulong Sequence, ulong OldRevision, ulong NewRevision, GoActorEndpoint Endpoint,
    GoActorDigest RequestSha256, GoWorldDirectLife Owner, GoWorldDirectLife Source, GoWorldDirectComponents Before, GoWorldDirectComponents After,
    GoWorldDirectArithmetic Arithmetic, bool Created, int Amount);

// New private opt-in protocol, never a native WZ/ZW or unsigned-stat recipe.
public static class GoWorldDirectProtocolWire
{
    public const ushort CommandOpcode = 0x7f03, ResultOpcode = 0x7f04;
    public const int LifeBytes = 72, CommandBytes = 200, ResultBytes = 288;
    public const uint Features = 0x1f;
    public static byte[] EncodeHello(GoActorHello value)
    {
        HelloDomain(value); var b = new byte[32]; "AA10GOH2"u8.CopyTo(b); U16(b, 8, 2); U16(b, 10, value.Kind);
        U32(b, 12, unchecked((uint)value.Endpoint.ZoneId)); U32(b, 16, value.Endpoint.InstanceId); U32(b, 20, Features); U64(b, 24, value.Epoch); return b;
    }
    public static GoActorHello ReadHello(ReadOnlySpan<byte> b)
    {
        Header(b, "AA10GOH2"u8, 32, 2); var h = new GoActorHello(R16(b, 10), new(unchecked((int)R32(b, 12)), R32(b, 16)), R32(b, 20), R64(b, 24)); HelloDomain(h); return h;
    }
    private static void HelloDomain(GoActorHello h)
    {
        if (h.Endpoint.ZoneId <= 0 || h.Features != Features || h.Kind is not (1 or 2) || (h.Kind == 1 ? h.Epoch != 0 : !Counter(h.Epoch))) Bad("V2 Hello exact profile/scope");
    }
    public static byte[] EncodeCommand(GoWorldDirectCommand c)
    {
        Validate(c); var b = new byte[CommandBytes]; "AA10DTC1"u8.CopyTo(b); U16(b, 8, 1); U16(b, 10, 1); U32(b, 12, CommandBytes);
        U64(b, 16, c.Epoch); U64(b, 24, c.Sequence); U64(b, 32, c.ExpectedTableRevision); U32(b, 40, unchecked((uint)c.Endpoint.ZoneId)); U32(b, 44, c.Endpoint.InstanceId); U32(b, 48, unchecked((uint)c.Amount));
        Life(b.AsSpan(56, 72), c.Owner); Life(b.AsSpan(128, 72), c.Source); return b;
    }
    public static GoWorldDirectCommand ReadCommand(ReadOnlySpan<byte> b)
    {
        Header(b, "AA10DTC1"u8, CommandBytes, 1); if (R16(b, 10) != 1 || R32(b, 12) != CommandBytes || R32(b, 52) != 0) Bad("Direct command header/reserved");
        var c = new GoWorldDirectCommand(R64(b, 16), R64(b, 24), R64(b, 32), new(unchecked((int)R32(b, 40)), R32(b, 44)), unchecked((int)R32(b, 48)), ReadLife(b.Slice(56, 72)), ReadLife(b.Slice(128, 72))); Validate(c); return c;
    }
    public static byte[] EncodeResult(GoWorldDirectResult r)
    {
        Validate(r); var b = new byte[ResultBytes]; "AA10DTR1"u8.CopyTo(b); U16(b, 8, 1); U16(b, 10, 1); U32(b, 12, ResultBytes);
        U64(b, 16, r.Epoch); U64(b, 24, r.Sequence); U64(b, 32, r.OldRevision); U64(b, 40, r.NewRevision); U32(b, 48, unchecked((uint)r.Endpoint.ZoneId)); U32(b, 52, r.Endpoint.InstanceId); r.RequestSha256.Write(b.AsSpan(56, 32));
        Life(b.AsSpan(88, 72), r.Owner); Life(b.AsSpan(160, 72), r.Source); Components(b.AsSpan(232), r.Before); Components(b.AsSpan(248), r.After);
        U32(b, 264, r.Arithmetic.SourceProductBits); U32(b, 268, r.Arithmetic.IncomingProductBits); U32(b, 272, unchecked((uint)r.Arithmetic.SourceTruncated)); U32(b, 276, unchecked((uint)r.Arithmetic.Delta)); U32(b, 280, r.Created ? 1u : 0u); U32(b, 284, unchecked((uint)r.Amount)); return b;
    }
    public static GoWorldDirectResult ReadResult(ReadOnlySpan<byte> b)
    {
        Header(b, "AA10DTR1"u8, ResultBytes, 1); if (R16(b, 10) != 1 || R32(b, 12) != ResultBytes || R32(b, 280) > 1) Bad("Direct result header/flags");
        var r = new GoWorldDirectResult(R64(b, 16), R64(b, 24), R64(b, 32), R64(b, 40), new(unchecked((int)R32(b, 48)), R32(b, 52)), GoActorDigest.Read(b.Slice(56, 32)), ReadLife(b.Slice(88, 72)), ReadLife(b.Slice(160, 72)), ReadComponents(b.Slice(232)), ReadComponents(b.Slice(248)), new(R32(b, 264), R32(b, 268), unchecked((int)R32(b, 272)), unchecked((int)R32(b, 276))), R32(b, 280) == 1, unchecked((int)R32(b, 284))); Validate(r); return r;
    }
    public static GoWorldDirectArithmetic Scale(int amount, GoActorStatContext source, GoActorStatContext owner)
    {
        var p = (float)amount * BitConverter.UInt32BitsToSingle(source.AggroFactor);
        if (!Safe(p)) Bad("Direct source cast outside finite signed32 profile");
        var first = (int)p; var q = (float)first * BitConverter.UInt32BitsToSingle(owner.IncomingFactor);
        if (!Safe(q)) Bad("Direct incoming cast outside finite signed32 profile");
        return new(BitConverter.SingleToUInt32Bits(p), BitConverter.SingleToUInt32Bits(q), first, (int)q);
    }
    private static bool Safe(float f) => float.IsFinite(f) && Math.Truncate((double)f) >= int.MinValue && Math.Truncate((double)f) <= int.MaxValue;
    private static void Validate(GoWorldDirectCommand c)
    {
        if (!Counter(c.Epoch) || !Counter(c.Sequence) || c.ExpectedTableRevision >= GoActorProtocolWire.MaxSequence || c.Endpoint.ZoneId <= 0 || c.Owner.Kind != GoActorKind.Npc) Bad("Direct command domain");
        ValidateLife(c.Owner); ValidateLife(c.Source); if (c.Owner.ObjId == c.Source.ObjId && c.Owner != c.Source) Bad("Direct self descriptors disagree");
    }
    private static void Validate(GoWorldDirectResult r)
    {
        Validate(new GoWorldDirectCommand(r.Epoch, r.Sequence, r.OldRevision, r.Endpoint, r.Amount, r.Owner, r.Source));
        if (r.NewRevision != r.OldRevision + 1 || r.NewRevision > GoActorProtocolWire.MaxSequence) Bad("Direct result revision");
        if (r.Before != GoWorldDirectComponents.DirectOnly(r.Before.Direct) || r.After != GoWorldDirectComponents.DirectOnly(r.After.Direct) || (r.Created && r.Before != default)) Bad("Direct component shape");
        var a = Scale(r.Amount, r.Source.Stats, r.Owner.Stats);
        if (r.Arithmetic != a || r.After.Direct != unchecked(r.Before.Direct + a.Delta)) Bad("Direct result arithmetic");
    }
    private static void ValidateLife(GoWorldDirectLife l)
    {
        if (!Counter(l.Revision) || l.Revision < 2) Bad("Direct life requires UPDATE revision");
        GoActorProtocolWire.ValidateContext(new(GoActorOperation.Begin, 1, l.Token, 1, l.ObjId, l.Kind, l.SnapshotSha256, l.Stats));
    }
    private static void Life(Span<byte> b, GoWorldDirectLife l)
    {
        U64(b, 0, l.Token); U64(b, 8, l.Revision); U32(b, 16, l.ObjId); b[20] = (byte)l.Kind; l.SnapshotSha256.Write(b.Slice(24, 32));
        U32(b, 56, l.Stats.AggroGetter); U32(b, 60, l.Stats.IncomingGetter); U32(b, 64, l.Stats.AggroFactor); U32(b, 68, l.Stats.IncomingFactor);
    }
    private static GoWorldDirectLife ReadLife(ReadOnlySpan<byte> b)
    {
        if (b[21] != 0 || b[22] != 0 || b[23] != 0) Bad("Direct life reserved");
        return new(R64(b, 0), R64(b, 8), R32(b, 16), (GoActorKind)b[20], GoActorDigest.Read(b.Slice(24, 32)), new(R32(b, 56), R32(b, 60), R32(b, 64), R32(b, 68)));
    }
    private static void Components(Span<byte> b, GoWorldDirectComponents c) { U32(b, 0, unchecked((uint)c.Direct)); U32(b, 4, unchecked((uint)c.Damage)); U32(b, 8, unchecked((uint)c.Heal)); U32(b, 12, unchecked((uint)c.Total)); }
    private static GoWorldDirectComponents ReadComponents(ReadOnlySpan<byte> b) => new(unchecked((int)R32(b, 0)), unchecked((int)R32(b, 4)), unchecked((int)R32(b, 8)), unchecked((int)R32(b, 12)));
    private static bool Counter(ulong n) => n is > 0 and <= GoActorProtocolWire.MaxSequence;
    private static void Header(ReadOnlySpan<byte> b, ReadOnlySpan<byte> magic, int size, ushort version) { if (b.Length != size || !b[..8].SequenceEqual(magic) || R16(b, 8) != version) Bad("Direct magic/version/exact body"); }
    private static ushort R16(ReadOnlySpan<byte> b, int n) => BinaryPrimitives.ReadUInt16LittleEndian(b[n..]);
    private static uint R32(ReadOnlySpan<byte> b, int n) => BinaryPrimitives.ReadUInt32LittleEndian(b[n..]);
    private static ulong R64(ReadOnlySpan<byte> b, int n) => BinaryPrimitives.ReadUInt64LittleEndian(b[n..]);
    private static void U16(Span<byte> b, int n, ushort v) => BinaryPrimitives.WriteUInt16LittleEndian(b[n..], v);
    private static void U32(Span<byte> b, int n, uint v) => BinaryPrimitives.WriteUInt32LittleEndian(b[n..], v);
    private static void U64(Span<byte> b, int n, ulong v) => BinaryPrimitives.WriteUInt64LittleEndian(b[n..], v);
    private static void Bad(string s) => throw new GoActorProtocolException(s);
}
