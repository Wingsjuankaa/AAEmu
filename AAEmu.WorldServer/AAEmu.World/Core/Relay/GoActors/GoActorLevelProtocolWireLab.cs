using System.Buffers.Binary;

namespace AAEmu.World.Core.Relay.GoActors;

// Optional read on SceneV6, not a native opcode or gameplay authorization.
public readonly record struct GoActorLevelPairRequestLab(GoActorAimPairRequestLab Pair);
public readonly record struct GoActorLevelPairValueLab(byte Domain, byte Caster, byte Target);
public readonly record struct GoActorLevelPairResponseLab(GoActorLevelPairRequestLab Request,
    GoActorDigest RequestSha256, bool Available, GoActorLevelPairValueLab Value);

public static class GoActorLevelProtocolWireLab
{
    public const ushort RequestOpcode = 0x7f0e, ResponseOpcode = 0x7f0f;
    public const int RequestBytes = 224, ResponseBytes = 264;
    public const byte WorldUnitStateDomain = 1;

    public static void ValidateRequest(GoActorLevelPairRequestLab q) => GoActorAimProtocolWireLab.ValidateRequest(q.Pair);
    public static byte[] EncodeRequest(GoActorLevelPairRequestLab q)
    {
        ValidateRequest(q); var b = new byte[RequestBytes];
        GoActorAimProtocolWireLab.WriteRequest(b,q.Pair,"AA10LVQ1"u8,0); return b;
    }
    public static GoActorLevelPairRequestLab DecodeRequest(ReadOnlySpan<byte> b)
    {
        GoActorAimProtocolWireLab.Header(b,"AA10LVQ1"u8,RequestBytes);
        if (BinaryPrimitives.ReadUInt16LittleEndian(b[10..])!=0) Bad("level query reserved");
        var q = new GoActorLevelPairRequestLab(GoActorAimProtocolWireLab.ReadRequest(b)); ValidateRequest(q); return q;
    }
    public static void ValidateValue(GoActorLevelPairValueLab v)
    {
        if (v.Domain!=WorldUnitStateDomain || v.Caster>127 || v.Target>127) Bad("unsupported canonical UnitState level domain");
    }
    public static void ValidateResponse(GoActorLevelPairResponseLab r)
    {
        ValidateRequest(r.Request);
        if (GoActorDigest.Hash(EncodeRequest(r.Request))!=r.RequestSha256) Bad("level pair request hash");
        if (!r.Available) { if (r.Value!=default) Bad("unavailable level pair contains values"); }
        else ValidateValue(r.Value);
    }
    public static byte[] EncodeResponse(GoActorLevelPairResponseLab r)
    {
        ValidateResponse(r); var b = new byte[ResponseBytes];
        GoActorAimProtocolWireLab.WriteRequest(b,r.Request.Pair,"AA10LVP1"u8,r.Available?(ushort)1:(ushort)2);
        r.RequestSha256.Write(b.AsSpan(224,32)); b[256]=r.Value.Domain; b[257]=r.Value.Caster; b[258]=r.Value.Target; return b;
    }
    public static GoActorLevelPairResponseLab DecodeResponse(ReadOnlySpan<byte> b)
    {
        GoActorAimProtocolWireLab.Header(b,"AA10LVP1"u8,ResponseBytes); var status=BinaryPrimitives.ReadUInt16LittleEndian(b[10..]);
        if (status is not (1 or 2) || b.Slice(259,5).IndexOfAnyExcept((byte)0)>=0) Bad("level response status/reserved");
        var r=new GoActorLevelPairResponseLab(new(GoActorAimProtocolWireLab.ReadRequest(b)),GoActorDigest.Read(b.Slice(224,32)),status==1,new(b[256],b[257],b[258]));
        ValidateResponse(r); return r;
    }
    private static void Bad(string reason) => throw new GoActorProtocolException(reason);
}
