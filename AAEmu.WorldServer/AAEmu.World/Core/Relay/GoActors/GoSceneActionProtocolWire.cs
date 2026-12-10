using System.Buffers.Binary;

namespace AAEmu.World.Core.Relay.GoActors;

// H6 has exclusive envelopes. H5 validation and bytes remain unchanged.
public static partial class GoSceneActionProtocolWire
{
    public const uint Features = 0x1ef;
    public const int RequestBytes = 216, AckBytes = 224;
    public const ushort RequestOpcode = GoZoneActionProtocolWire.RequestOpcode, AckOpcode = GoZoneActionProtocolWire.AckOpcode;
    public static byte[] EncodeHello(GoActorHello h)
    {
        if (h.Features != Features) Bad("H6 features");
        var b = GoZoneActionProtocolWire.EncodeHello(h with { Features = GoZoneActionProtocolWire.Features });
        "AA10GOH6"u8.CopyTo(b); BinaryPrimitives.WriteUInt16LittleEndian(b.AsSpan(8), 6);
        BinaryPrimitives.WriteUInt32LittleEndian(b.AsSpan(20), Features); return b;
    }
    public static GoActorHello ReadHello(ReadOnlySpan<byte> b)
    {
        if (b.Length != 32 || !b[..8].SequenceEqual("AA10GOH6"u8) || BinaryPrimitives.ReadUInt16LittleEndian(b[8..]) != 6 ||
            BinaryPrimitives.ReadUInt32LittleEndian(b[20..]) != Features) Bad("H6 Hello");
        Span<byte> local = stackalloc byte[32]; b.CopyTo(local); "AA10GOH5"u8.CopyTo(local);
        BinaryPrimitives.WriteUInt16LittleEndian(local[8..], 5); BinaryPrimitives.WriteUInt32LittleEndian(local[20..], GoZoneActionProtocolWire.Features);
        return GoZoneActionProtocolWire.ReadHello(local) with { Features = Features };
    }
    private static bool Flags(byte f) => f is 2 or 4 or 10 or 12;
    private static GoZoneWorldMove H5Move(GoZoneWorldMove m)
    {
        if (!Flags(m.Flags)) Bad("H6 move flags");
        var raw = m.WireBody;
        if (raw != default)
        {
            Span<byte> b = stackalloc byte[40]; raw.Write(b); b[12] &= 0xf7; raw = GoZoneMoveBody40.Read(b);
        }
        return m with { Flags = (byte)(m.Flags & 0xf7), WireBody = raw };
    }
    public static void ValidateMove(GoZoneWorldMove m) => GoZoneActionProtocolWire.ValidateMove(H5Move(m));
    public static byte[] EncodeRequest(GoZoneActionRequest r)
    {
        if (r.Kind == GoZoneActionKind.DefaultPosture) return EncodePostureRequest(r);
        if (TargetKind(r.Kind)) return EncodeTargetRequest(r);
        if (r.Target != default) Bad("Scene Move/Remove target union");
        var local = r.Kind == GoZoneActionKind.Move ? r with { Move = H5Move(r.Move) } : r;
        var b = GoZoneActionProtocolWire.EncodeRequest(local); "AA10ZSR1"u8.CopyTo(b);
        if (r.Kind == GoZoneActionKind.Move) b[188] = r.Move.Flags; return b;
    }
    public static GoZoneActionRequest DecodeRequest(ReadOnlySpan<byte> b)
    {
        if (b.Length != RequestBytes || (!b[..8].SequenceEqual("AA10ZSR1"u8) && !b[..8].SequenceEqual("AA10ZSR2"u8) && !b[..8].SequenceEqual("AA10ZSR3"u8))) Bad("H6 request envelope");
        if (b[..8].SequenceEqual("AA10ZSR3"u8) || Get16(b, 10) == (ushort)GoZoneActionKind.DefaultPosture) return DecodePostureRequest(b);
        if (TargetKind((GoZoneActionKind)BinaryPrimitives.ReadUInt16LittleEndian(b[10..]))) return DecodeTargetRequest(b);
        if (!b[..8].SequenceEqual("AA10ZSR1"u8)) Bad("Fenced Scene envelope requires target arm");
        Span<byte> local = stackalloc byte[RequestBytes]; b.CopyTo(local); "AA10ZAR1"u8.CopyTo(local);
        var move = BinaryPrimitives.ReadUInt16LittleEndian(b[10..]) == (ushort)GoZoneActionKind.Move;
        if (move) { if (!Flags(b[188])) Bad("H6 move flags"); local[188] &= 0xf7; }
        var r = GoZoneActionProtocolWire.DecodeRequest(local);
        return move ? r with { Move = r.Move with { Flags = b[188], WireBody = GoZoneMoveBody40.Read(b.Slice(176, 40)) } } : r;
    }
    public static byte[] EncodeAck(GoZoneActionAck a)
    { if (a.Kind == GoZoneActionKind.DefaultPosture) return EncodePostureAck(a); if (TargetKind(a.Kind)) return EncodeTargetAck(a); var b = GoZoneActionProtocolWire.EncodeAck(a); "AA10ZSA1"u8.CopyTo(b); return b; }
    public static GoZoneActionAck DecodeAck(ReadOnlySpan<byte> b)
    {
        if (b.Length != AckBytes || !b[..8].SequenceEqual("AA10ZSA1"u8)) Bad("H6 ACK envelope");
        if (Get16(b, 10) == (ushort)GoZoneActionKind.DefaultPosture) return DecodePostureAck(b);
        if (TargetKind((GoZoneActionKind)BinaryPrimitives.ReadUInt16LittleEndian(b[10..]))) return DecodeTargetAck(b);
        Span<byte> local = stackalloc byte[AckBytes]; b.CopyTo(local); "AA10ZAA1"u8.CopyTo(local); return GoZoneActionProtocolWire.DecodeAck(local);
    }
    private static void Bad(string reason) => throw new GoActorProtocolException(reason);
}
