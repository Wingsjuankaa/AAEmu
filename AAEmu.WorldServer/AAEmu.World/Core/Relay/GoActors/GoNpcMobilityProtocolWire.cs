using System.Buffers.Binary;

namespace AAEmu.World.Core.Relay.GoActors;

[Flags] public enum GoNpcMobilityFlags : ushort { None = 0, InBattle = 1, MovementAllowed = 2, CanTurn = 4, TurnFactsKnown = 8 }
public readonly record struct GoNpcMobility(ulong Epoch, GoWorldThreatLife Life, ulong ObservationRevision,
    GoActorDigest ObservationDigest, uint ModelId, sbyte Stance, byte Alertness, GoNpcMobilityFlags Flags,
    uint BaseSpeedBits, uint MultiplierBits, uint EffectiveSpeedBits, uint AggroRangeGetterBits, int AggroRangeGetterInt);

public static class GoNpcMobilityProtocolWire
{
    public const ushort Opcode = 0x7f0b;
    public const int Bytes = 144;
    public static void Validate(GoNpcMobility m)
    {
        if (!Counter(m.Epoch) || !Counter(m.Life.Token) || m.Life.ObjId is 0 or > 0xffffff || m.Life.Kind != GoActorKind.Npc ||
            !Counter(m.ObservationRevision) || m.ModelId == 0 || m.Stance < 0 ||
            (m.Flags & ~(GoNpcMobilityFlags.InBattle | GoNpcMobilityFlags.MovementAllowed | GoNpcMobilityFlags.CanTurn | GoNpcMobilityFlags.TurnFactsKnown)) != 0 ||
            ((m.Flags & GoNpcMobilityFlags.CanTurn) != 0 && (m.Flags & GoNpcMobilityFlags.TurnFactsKnown) == 0))
            Bad("mobility identity/flags");
        var b = BitConverter.UInt32BitsToSingle(m.BaseSpeedBits); var mul = BitConverter.UInt32BitsToSingle(m.MultiplierBits);
        var effective = BitConverter.UInt32BitsToSingle(m.EffectiveSpeedBits);
        if (!float.IsFinite(b) || !float.IsFinite(mul) || !float.IsFinite(effective) || b < 0 || mul <= 0 || effective < 0 ||
            BitConverter.SingleToUInt32Bits(b * mul) != m.EffectiveSpeedBits || ((m.Flags & GoNpcMobilityFlags.MovementAllowed) != 0 && effective <= 0))
            Bad("mobility speed");
        var range = (double)BitConverter.UInt32BitsToSingle(m.AggroRangeGetterBits);
        if (!double.IsFinite(range) || range < -2147483648d || range >= 2147483648d || Math.Truncate(range) != range || (int)range != m.AggroRangeGetterInt)
            Bad("mobility signed32 range getter");
    }
    public static byte[] Encode(GoNpcMobility m)
    {
        Validate(m); var b = new byte[Bytes]; "AA10ZMF1"u8.CopyTo(b); W16(b, 8, 1); W32(b, 12, Bytes); W64(b, 16, m.Epoch);
        W64(b, 24, m.Life.Token); W32(b, 32, m.Life.ObjId); b[36] = (byte)m.Life.Kind; m.Life.SnapshotSha256.Write(b.AsSpan(40, 32));
        W64(b, 72, m.ObservationRevision); m.ObservationDigest.Write(b.AsSpan(80, 32)); W32(b, 112, m.ModelId);
        b[116] = unchecked((byte)m.Stance); b[117] = m.Alertness; W16(b, 118, (ushort)m.Flags);
        W32(b, 120, m.BaseSpeedBits); W32(b, 124, m.MultiplierBits); W32(b, 128, m.EffectiveSpeedBits);
        W32(b, 132, m.AggroRangeGetterBits); W32(b, 136, unchecked((uint)m.AggroRangeGetterInt)); return b;
    }
    public static GoNpcMobility Decode(ReadOnlySpan<byte> b)
    {
        if (b.Length != Bytes || !b[..8].SequenceEqual("AA10ZMF1"u8) || R16(b, 8) != 1 || R16(b, 10) != 0 || R32(b, 12) != Bytes ||
            b.Slice(37, 3).IndexOfAnyExcept((byte)0) >= 0 || b[140..].IndexOfAnyExcept((byte)0) >= 0) Bad("mobility envelope/reserved");
        var m = new GoNpcMobility(R64(b, 16), new(R64(b, 24), R32(b, 32), (GoActorKind)b[36], GoActorDigest.Read(b.Slice(40, 32))),
            R64(b, 72), GoActorDigest.Read(b.Slice(80, 32)), R32(b, 112), unchecked((sbyte)b[116]), b[117], (GoNpcMobilityFlags)R16(b, 118),
            R32(b, 120), R32(b, 124), R32(b, 128), R32(b, 132), unchecked((int)R32(b, 136)));
        Validate(m); return m;
    }
    private static bool Counter(ulong v) => v is > 0 and <= GoActorProtocolWire.MaxSequence;
    private static ushort R16(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt16LittleEndian(b[at..]);
    private static uint R32(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt32LittleEndian(b[at..]);
    private static ulong R64(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt64LittleEndian(b[at..]);
    private static void W16(Span<byte> b, int at, ushort v) => BinaryPrimitives.WriteUInt16LittleEndian(b[at..], v);
    private static void W32(Span<byte> b, int at, uint v) => BinaryPrimitives.WriteUInt32LittleEndian(b[at..], v);
    private static void W64(Span<byte> b, int at, ulong v) => BinaryPrimitives.WriteUInt64LittleEndian(b[at..], v);
    private static void Bad(string why) => throw new GoActorProtocolException(why);
}
