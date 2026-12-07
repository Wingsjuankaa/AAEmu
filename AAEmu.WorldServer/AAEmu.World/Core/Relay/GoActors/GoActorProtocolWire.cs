using System.Buffers.Binary;
using System.Security.Cryptography;
using System.Diagnostics.CodeAnalysis;

namespace AAEmu.World.Core.Relay.GoActors;

// Experimental Go-only protocol. These values are not native WZ/ZW opcodes.
public enum GoActorKind : byte { Player = 0, Npc = 1 }
public enum GoActorOperation : ushort { Begin = 1, Update = 2, Retire = 4 }
public enum GoActorReceiptStatus : byte { Accepted = 1, Rejected = 2 }
public readonly record struct GoActorEndpoint(int ZoneId, uint InstanceId);
public readonly record struct GoActorHello(ushort Kind, GoActorEndpoint Endpoint, uint Features, ulong Epoch);

// Four words, rather than an exposed byte[], keep digests detached by value.
public readonly record struct GoActorDigest(ulong A, ulong B, ulong C, ulong D)
{
    public static GoActorDigest Read(ReadOnlySpan<byte> bytes)
    {
        if (bytes.Length != 32) throw new GoActorProtocolException("digest length");
        return new(BinaryPrimitives.ReadUInt64LittleEndian(bytes), BinaryPrimitives.ReadUInt64LittleEndian(bytes[8..]),
            BinaryPrimitives.ReadUInt64LittleEndian(bytes[16..]), BinaryPrimitives.ReadUInt64LittleEndian(bytes[24..]));
    }
    public static GoActorDigest Hash(ReadOnlySpan<byte> body)
    {
        Span<byte> hash = stackalloc byte[32];
        SHA256.HashData(body, hash);
        return Read(hash);
    }
    public void Write(Span<byte> destination)
    {
        if (destination.Length != 32) throw new GoActorProtocolException("digest length");
        BinaryPrimitives.WriteUInt64LittleEndian(destination, A);
        BinaryPrimitives.WriteUInt64LittleEndian(destination[8..], B);
        BinaryPrimitives.WriteUInt64LittleEndian(destination[16..], C);
        BinaryPrimitives.WriteUInt64LittleEndian(destination[24..], D);
    }
}

// World getters already include baseline100 and all World bonus composition.
// They must not be reinterpreted as the native signed-stat delta kernel.
public readonly record struct GoActorStatContext(uint AggroGetter, uint IncomingGetter, uint AggroFactor, uint IncomingFactor)
{
    public static GoActorStatContext FromWorldGetters(float aggro, float incoming) => new(
        BitConverter.SingleToUInt32Bits(aggro), BitConverter.SingleToUInt32Bits(incoming),
        BitConverter.SingleToUInt32Bits(aggro / 100f), BitConverter.SingleToUInt32Bits(incoming / 100f));
}
public readonly record struct GoActorContext(GoActorOperation Operation, ulong Epoch, ulong Token, ulong Revision,
    uint ObjId, GoActorKind ActorKind, GoActorDigest BodySha256, GoActorStatContext Stats);
public readonly record struct GoActorReceipt(GoActorOperation Operation, ulong Epoch, ulong Token, ulong Revision,
    uint ObjId, GoActorKind ActorKind, GoActorReceiptStatus Status, GoActorDigest BodySha256);
public sealed class GoActorProtocolException(string message) : Exception(message);

public static class GoActorProtocolWire
{
    public const ushort HelloOpcode = 0x7f00, ContextOpcode = 0x7f01, ReceiptOpcode = 0x7f02;
    public const int HelloBytes = 32, ContextBytes = 96, ReceiptBytes = 80, MaxBodyBytes = 65533;
    public const uint RequiredFeatures = 0x0f; // leases, World factors, receipts, tagged retirement
    public const ulong MaxSequence = long.MaxValue;
    private static ReadOnlySpan<byte> HelloMagic => "AA10GOH1"u8;
    private static ReadOnlySpan<byte> ContextMagic => "AA10AGC1"u8;
    private static ReadOnlySpan<byte> ReceiptMagic => "AA10AGR1"u8;

    public static byte[] EncodeHello(GoActorHello value)
    {
        ValidateHello(value);
        var b = new byte[HelloBytes]; HelloMagic.CopyTo(b);
        Put16(b, 8, 1); Put16(b, 10, value.Kind); Put32(b, 12, unchecked((uint)value.Endpoint.ZoneId));
        Put32(b, 16, value.Endpoint.InstanceId); Put32(b, 20, value.Features); Put64(b, 24, value.Epoch);
        return b;
    }
    public static GoActorHello ReadHello(ReadOnlySpan<byte> b)
    {
        Header(b, HelloMagic, HelloBytes);
        var value = new GoActorHello(U16(b, 10), new(unchecked((int)U32(b, 12)), U32(b, 16)), U32(b, 20), U64(b, 24));
        ValidateHello(value); return value;
    }
    public static byte[] EncodeContext(GoActorContext value)
    {
        ValidateContext(value);
        var b = new byte[ContextBytes]; ContextMagic.CopyTo(b); Put16(b, 8, 1);
        Put16(b, 10, (ushort)value.Operation); Put32(b, 12, ContextBytes);
        Identity(b, value.Epoch, value.Token, value.Revision, value.ObjId, value.ActorKind, value.BodySha256);
        Put32(b, 80, value.Stats.AggroGetter); Put32(b, 84, value.Stats.IncomingGetter);
        Put32(b, 88, value.Stats.AggroFactor); Put32(b, 92, value.Stats.IncomingFactor); return b;
    }
    public static GoActorContext ReadContext(ReadOnlySpan<byte> b)
    {
        Header(b, ContextMagic, ContextBytes);
        if (U32(b, 12) != ContextBytes || b[45] != 0 || U16(b, 46) != 0) Bad("context total/reserved");
        var v = new GoActorContext((GoActorOperation)U16(b, 10), U64(b, 16), U64(b, 24), U64(b, 32),
            U32(b, 40), (GoActorKind)b[44], GoActorDigest.Read(b[48..80]), new(U32(b, 80), U32(b, 84), U32(b, 88), U32(b, 92)));
        ValidateContext(v); return v;
    }
    public static byte[] EncodeReceipt(GoActorReceipt value)
    {
        ValidateReceipt(value);
        var b = new byte[ReceiptBytes]; ReceiptMagic.CopyTo(b); Put16(b, 8, 1);
        Put16(b, 10, (ushort)value.Operation); Put32(b, 12, ReceiptBytes);
        Identity(b, value.Epoch, value.Token, value.Revision, value.ObjId, value.ActorKind, value.BodySha256);
        b[45] = (byte)value.Status; return b;
    }
    public static GoActorReceipt ReadReceipt(ReadOnlySpan<byte> b)
    {
        Header(b, ReceiptMagic, ReceiptBytes);
        if (U32(b, 12) != ReceiptBytes || U16(b, 46) != 0) Bad("receipt total/reserved");
        var v = new GoActorReceipt((GoActorOperation)U16(b, 10), U64(b, 16), U64(b, 24), U64(b, 32),
            U32(b, 40), (GoActorKind)b[44], (GoActorReceiptStatus)b[45], GoActorDigest.Read(b[48..80]));
        ValidateReceipt(v); return v;
    }
    public static byte[] Frame(ushort opcode, ReadOnlySpan<byte> body)
    {
        if (body.Length > MaxBodyBytes) Bad("frame byte budget");
        var b = new byte[body.Length + 4]; Put16(b, 0, checked((ushort)(body.Length + 2))); Put16(b, 2, opcode);
        body.CopyTo(b.AsSpan(4)); return b;
    }
    public static byte[] Batch(params byte[][] frames)
    {
        var total = 0;
        foreach (var f in frames)
        {
            if (f is null || f.Length < 4 || f.Length != 2 + U16(f, 0) || U16(f, 0) < 2) Bad("batch frame extent");
            total = checked(total + f.Length);
        }
        if (total > 2 * 65537) Bad("batch budget");
        var b = new byte[total]; var at = 0;
        foreach (var f in frames) { f.CopyTo(b, at); at += f.Length; }
        return b;
    }
    public static void ValidateContext(GoActorContext v)
    {
        Common(v.Operation, v.Epoch, v.Token, v.Revision, v.ObjId, v.ActorKind);
        if (v.Operation == GoActorOperation.Begin && v.Revision != 1) Bad("Begin revision1 required");
        if (v.Operation != GoActorOperation.Retire && v.Revision == MaxSequence) Bad("last revision reserved for Retire");
        if (v.Operation == GoActorOperation.Retire)
        {
            if (v.Stats != default) Bad("Retire stats must be four positive-zero words");
        }
        else ValidateStats(v.Stats);
    }
    public static void ValidateStats(GoActorStatContext s)
    {
        var a = BitConverter.UInt32BitsToSingle(s.AggroGetter); var i = BitConverter.UInt32BitsToSingle(s.IncomingGetter);
        var af = BitConverter.UInt32BitsToSingle(s.AggroFactor); var inf = BitConverter.UInt32BitsToSingle(s.IncomingFactor);
        if (!float.IsFinite(a) || !float.IsFinite(i) || !float.IsFinite(af) || !float.IsFinite(inf) ||
            BitConverter.SingleToUInt32Bits(a / 100f) != s.AggroFactor || BitConverter.SingleToUInt32Bits(i / 100f) != s.IncomingFactor)
            Bad("finite World getter/factor bits mismatch");
    }
    private static void ValidateHello(GoActorHello h)
    {
        if (h.Endpoint.ZoneId <= 0 || h.Features != RequiredFeatures || h.Kind is not (1 or 2) ||
            (h.Kind == 1 ? h.Epoch != 0 : h.Epoch == 0 || h.Epoch > MaxSequence)) Bad("Hello capability/scope/epoch");
    }
    private static void ValidateReceipt(GoActorReceipt v)
    {
        Common(v.Operation, v.Epoch, v.Token, v.Revision, v.ObjId, v.ActorKind);
        if (v.Operation == GoActorOperation.Begin && v.Revision != 1) Bad("Begin receipt revision");
        if (v.Operation != GoActorOperation.Retire && v.Revision == MaxSequence) Bad("receipt reserved revision");
        if (v.Status is not (GoActorReceiptStatus.Accepted or GoActorReceiptStatus.Rejected)) Bad("receipt status");
    }
    private static void Common(GoActorOperation op, ulong epoch, ulong token, ulong revision, uint id, GoActorKind kind)
    {
        if (op is not (GoActorOperation.Begin or GoActorOperation.Update or GoActorOperation.Retire) ||
            epoch == 0 || epoch > MaxSequence || token == 0 || token > MaxSequence || revision == 0 || revision > MaxSequence ||
            (op != GoActorOperation.Begin && revision < 2) ||
            id == 0 || id > 0xffffff || kind is not (GoActorKind.Player or GoActorKind.Npc)) Bad("actor operation/scope/sequence");
    }
    private static void Identity(Span<byte> b, ulong epoch, ulong token, ulong revision, uint id, GoActorKind kind, GoActorDigest digest)
    {
        Put64(b, 16, epoch); Put64(b, 24, token); Put64(b, 32, revision); Put32(b, 40, id); b[44] = (byte)kind; digest.Write(b[48..80]);
    }
    private static void Header(ReadOnlySpan<byte> b, ReadOnlySpan<byte> magic, int length)
    {
        if (b.Length != length || !b[..Math.Min(8, b.Length)].SequenceEqual(magic) || U16(b, 8) != 1) Bad("magic/version/exact length");
    }
    private static ushort U16(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt16LittleEndian(b[at..]);
    private static uint U32(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt32LittleEndian(b[at..]);
    private static ulong U64(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt64LittleEndian(b[at..]);
    private static void Put16(Span<byte> b, int at, ushort n) => BinaryPrimitives.WriteUInt16LittleEndian(b[at..], n);
    private static void Put32(Span<byte> b, int at, uint n) => BinaryPrimitives.WriteUInt32LittleEndian(b[at..], n);
    private static void Put64(Span<byte> b, int at, ulong n) => BinaryPrimitives.WriteUInt64LittleEndian(b[at..], n);
    [DoesNotReturn]
    private static void Bad(string message) => throw new GoActorProtocolException(message);
}
