using System.Buffers.Binary;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

// Optional read-only SceneV6 extension on the existing private actor stream.
// These are not native opcodes, actions, a collision verdict or gameplay rights.
public readonly record struct GoActorAimPairRequestLab(GoZoneActionTicket Ticket, ulong Sequence,
    GoWorldThreatLife Caster, GoWorldThreatLife Target, ulong CasterRevision, ulong TargetRevision,
    GoActorDigest PairBaselineDigest);
public readonly record struct GoActorAimPairResponseLab(GoActorAimPairRequestLab Request, GoActorDigest RequestSha256,
    bool Available, GoWorldActorAimSphereLab CasterSphere, GoWorldActorAimSphereLab TargetSphere);

public static class GoActorAimProtocolWireLab
{
    public const ushort RequestOpcode = 0x7f0c, ResponseOpcode = 0x7f0d;
    public const int RequestBytes = 224, ResponseBytes = 336, SphereBytes = 40;

    public static byte[] EncodeRequest(GoActorAimPairRequestLab request)
    {
        ValidateRequest(request); var b = new byte[RequestBytes];
        WriteRequest(b, request, "AA10AMQ1"u8, 0); return b;
    }
    public static GoActorAimPairRequestLab DecodeRequest(ReadOnlySpan<byte> b)
    {
        Header(b, "AA10AMQ1"u8, RequestBytes);
        if (R16(b, 10) != 0) Bad("Aim query reserved");
        var r = ReadRequest(b); ValidateRequest(r); return r;
    }
    public static byte[] EncodeResponse(GoActorAimPairResponseLab response)
    {
        ValidateResponse(response); var b = new byte[ResponseBytes];
        WriteRequest(b, response.Request, "AA10AMP1"u8, response.Available ? (ushort)1 : (ushort)2);
        response.RequestSha256.Write(b.AsSpan(224, 32));
        WriteSphere(b.AsSpan(256, 40), response.CasterSphere); WriteSphere(b.AsSpan(296, 40), response.TargetSphere);
        return b;
    }
    public static GoActorAimPairResponseLab DecodeResponse(ReadOnlySpan<byte> b)
    {
        Header(b, "AA10AMP1"u8, ResponseBytes); var status = R16(b, 10);
        if (status is not (1 or 2)) Bad("Aim response status");
        var r = new GoActorAimPairResponseLab(ReadRequest(b), GoActorDigest.Read(b.Slice(224, 32)), status == 1,
            ReadSphere(b.Slice(256, 40)), ReadSphere(b.Slice(296, 40)));
        ValidateResponse(r); return r;
    }
    public static void ValidateRequest(GoActorAimPairRequestLab r)
    {
        var t = r.Ticket;
        if (t.OwnerZoneId is 0 or > int.MaxValue || t.OwnerZoneId != t.SpatialZoneId ||
            t.ActorInstanceId != t.RuntimeWorldId || t.TransformInstanceId != t.RuntimeWorldId || t.RuntimeWorldId == uint.MaxValue ||
            (t.NormalInstanceId != 0 && t.NormalInstanceId != t.RuntimeWorldId) || t.WorldSpawnRouteInstanceId != t.RuntimeWorldId ||
            !Counter(t.Generation) || !Counter(t.ControlSerial) || !Counter(t.ActorEpoch) || !Counter(r.Sequence) ||
            !Counter(r.CasterRevision) || !Counter(r.TargetRevision) || r.PairBaselineDigest == default)
            Bad("Aim query ticket/counters/baseline");
        Life(r.Caster, GoActorKind.Npc); Life(r.Target, GoActorKind.Player);
        if (r.Caster.ObjId == r.Target.ObjId) Bad("Aim query distinct lives");
    }
    private static void ValidateResponse(GoActorAimPairResponseLab r)
    {
        ValidateRequest(r.Request);
        if (r.RequestSha256 == default || r.RequestSha256 != GoActorDigest.Hash(EncodeRequest(r.Request))) Bad("Aim response query hash");
        if (r.Available) { Sphere(r.CasterSphere, true); Sphere(r.TargetSphere, false); }
        else if (r.CasterSphere != default || r.TargetSphere != default) Bad("unavailable Aim shapes must be zero");
    }
    private static void Sphere(GoWorldActorAimSphereLab s, bool npc)
    {
        if (s.ModelId == 0 || s.ActorModelId == 0 || s.PoseDomain != GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw ||
            !(s.ModelPosture == ModelPostureType.None || (npc && s.ModelPosture == ModelPostureType.ActorModelState && s.AnimActionId != 0)) ||
            (!npc && s.AnimActionId != 0) || !Finite(s.DefinitionHeightWord) || F32(s.DefinitionHeightWord) < 0 ||
            !Finite(s.DefinitionRadiusWord) || F32(s.DefinitionRadiusWord) <= 0 ||
            !Finite(s.XWord) || !Finite(s.YWord) || !Finite(s.ZWord) || !Finite(s.RadiusWord) || F32(s.RadiusWord) <= 0)
            Bad("Aim shape domain/model/finite words");
    }
    private static void Life(GoWorldThreatLife l, GoActorKind kind)
    { if (!Counter(l.Token) || l.ObjId is 0 or > 0xffffff || l.Kind != kind || l.SnapshotSha256 == default) Bad("Aim exact life"); }
    internal static void Header(ReadOnlySpan<byte> b, ReadOnlySpan<byte> magic, int bytes)
    { if (b.Length != bytes || !b[..8].SequenceEqual(magic) || R16(b, 8) != 1 || R32(b, 12) != bytes) Bad("Aim header/EOF"); }
    internal static void WriteRequest(Span<byte> b, GoActorAimPairRequestLab r, ReadOnlySpan<byte> magic, ushort status)
    {
        magic.CopyTo(b); W16(b, 8, 1); W16(b, 10, status); W32(b, 12, (uint)b.Length);
        var t = r.Ticket;
        ReadOnlySpan<uint> words = stackalloc uint[] {t.OwnerZoneId, t.NormalInstanceId, t.ActorInstanceId, t.RuntimeWorldId, t.TransformInstanceId, t.SpatialZoneId, t.WorldSpawnRouteInstanceId, t.NormalSessionId };
        for (var i = 0; i < words.Length; i++) W32(b, 16 + i * 4, words[i]);
        W64(b, 48, t.Generation); W64(b, 56, t.ControlSerial); W64(b, 64, t.ActorEpoch); W64(b, 72, r.Sequence);
        WriteLife(b.Slice(80, 48), r.Caster); WriteLife(b.Slice(128, 48), r.Target);
        W64(b, 176, r.CasterRevision); W64(b, 184, r.TargetRevision); r.PairBaselineDigest.Write(b.Slice(192, 32));
    }
    internal static GoActorAimPairRequestLab ReadRequest(ReadOnlySpan<byte> b) => new(
        new(R32(b, 16), R32(b, 20), R32(b, 24), R32(b, 28), R32(b, 32), R32(b, 36), R32(b, 40), R32(b, 44), R64(b, 48), R64(b, 56), R64(b, 64)),
        R64(b, 72), ReadLife(b.Slice(80, 48)), ReadLife(b.Slice(128, 48)), R64(b, 176), R64(b, 184), GoActorDigest.Read(b.Slice(192, 32)));
    private static void WriteLife(Span<byte> b, GoWorldThreatLife l)
    { W64(b, 0, l.Token); W32(b, 8, l.ObjId); b[12] = (byte)l.Kind; l.SnapshotSha256.Write(b.Slice(16, 32)); }
    private static GoWorldThreatLife ReadLife(ReadOnlySpan<byte> b)
    { if (b.Slice(13, 3).IndexOfAnyExcept((byte)0) >= 0) Bad("Aim life reserved"); return new(R64(b, 0), R32(b, 8), (GoActorKind)b[12], GoActorDigest.Read(b.Slice(16, 32))); }
    private static void WriteSphere(Span<byte> b, GoWorldActorAimSphereLab s)
    {
        ReadOnlySpan<uint> words = stackalloc uint[] {s.ModelId, s.ActorModelId, s.DefinitionHeightWord, s.DefinitionRadiusWord, s.XWord, s.YWord, s.ZWord, s.RadiusWord };
        for (var i = 0; i < words.Length; i++) W32(b, 4 * i, words[i]);
        b[32] = (byte)s.PoseDomain; b[33] = (byte)s.ModelPosture; W32(b, 36, s.AnimActionId);
    }
    private static GoWorldActorAimSphereLab ReadSphere(ReadOnlySpan<byte> b)
    {
        if (R16(b, 34) != 0) Bad("Aim shape reserved");
        return new(R32(b, 0), R32(b, 4), R32(b, 8), R32(b, 12), R32(b, 16), R32(b, 20), R32(b, 24), R32(b, 28),
            (GameActorAimPoseDomainLab)b[32], (ModelPostureType)b[33], R32(b, 36));
    }
    private static bool Counter(ulong v) => v is > 0 and <= GoActorProtocolWire.MaxSequence;
    private static float F32(uint v) => BitConverter.UInt32BitsToSingle(v);
    private static bool Finite(uint v) => float.IsFinite(F32(v));
    private static ushort R16(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt16LittleEndian(b[at..]);
    private static uint R32(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt32LittleEndian(b[at..]);
    private static ulong R64(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt64LittleEndian(b[at..]);
    private static void W16(Span<byte> b, int at, ushort v) => BinaryPrimitives.WriteUInt16LittleEndian(b[at..], v);
    private static void W32(Span<byte> b, int at, uint v) => BinaryPrimitives.WriteUInt32LittleEndian(b[at..], v);
    private static void W64(Span<byte> b, int at, ulong v) => BinaryPrimitives.WriteUInt64LittleEndian(b[at..], v);
    private static void Bad(string message) => throw new GoActorProtocolException(message);
}
