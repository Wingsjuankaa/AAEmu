using System.Buffers.Binary;
using System.Security.Cryptography;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static void GameEvidenceWireControls(string output)
    {
        // Independent Python struct-layout vector, shared with the Go fixture.
        var body=Convert.FromBase64String("QUExMFdURjIBAAEA2AIAAAcAAAAAAAAAAQAAAAAAAACzAAAABwAAACUAAAAAAAAAAAAAAAAAAAABAAAAAgAAAIQDAAAAAAAAZAAAAAEAAAAfvHVW8Ca7BsJ4zBb52+5FOrHkn8YOPsWjr371d3YWFvQBAAAAAAAACgAAAAAAAABCiKSDcdQzMEYDnqXQVNetZ2krl208SP5MrLQRflp9xQcAAAAAAAAAAAAAACoAAAAAAAAABAAAAAAAAAAAAwAABwAAAAgAAAAAAMhCAAD6QgAAAAAHAAAABwAAALMAAAAAAACAAAAAQAAAQEAHAAAABwAAALMAAAAAAIA/AAAAQAAAQEAJAAAAAAAAAAADAAAAAAAAAAAAAAAAyEIAAPpCAAAAAAcAAAAHAAAAswAAAAAAAIAAAABAAABAQAcAAAAHAAAAswAAAAAA8EEAAABAAABAQAQAAAAAAAAAAAMAAAcAAAAIAAAAAADIQgAA+kIAAAAABwAAAAcAAACzAAAAAAAAgAAAAEAAAEBABwAAAAcAAACzAAAAAACAPwAAAEAAAEBA9QEAAAAAAAALAAAAAAAAABO5sU4SPn/sxxrffUpr7JhLYd+rk2hTrGWE5KsSUwTvBQAAAAEAAAAAAAAAKgAAAAAAAAABAAAAAAAAAAADAAA4/////v///wAAgD8AAPpCAAAAAAcAAAAHAAAAswAAAAAAAIAAAABAAABAQAcAAAAHAAAAswAAAAAAgD8AAABAAABAQAMAAAAAAAAAAAMAAGQAAAABAAAAAACAPwAA+kIAAAAABwAAAAcAAACzAAAAAAAAgAAAAEAAAEBABwAAAAcAAACzAAAAAACAPwAAAEAAAEBAAwAAAAAAAAAAAwAAZAAAAAEAAAAAAIA/AAD6QgAAAAAHAAAABwAAALMAAAAAAACAAAAAQAAAQEAHAAAABwAAALMAAAAAAIA/AAAAQAAAQEA=");
        Check(Convert.ToHexString(SHA256.HashData(body)).ToLowerInvariant()=="f260d399e07369b24d6d1a7ddb9fbd2213fdb0a7c3c9c3293e0eb5ddff4d9919", "independent Game-evidence bytes");
        var value=GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(body);
        var evidence=value.Rows[0].AdditionEvidence!;
        Check(value.HasGameEvidence && value.Rows.Count==2 && evidence.Creation.CaptureId==42 &&
            evidence.Creation.Sequence==4 && evidence.Latest.Sequence==9 && evidence.LastNonzeroInput==evidence.Creation &&
            evidence.Creation.InputAmount==7 && evidence.Creation.AppliedAmount==8 &&
            BitConverter.SingleToUInt32Bits(evidence.Creation.OwnerPose!.Value.X)==0x80000000 &&
            value.Rows[1].AdditionEvidence!.Creation.InputAmount==-200,
            "CSharp decoded exact witnesses, signed amounts and negative zero");
        Check(GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(value).SequenceEqual(body),"CSharp exact Python re-encoding");
        foreach(var offset in new[]{172,190,200,204,212,352,480})
        {
            var bad=(byte[])body.Clone();bad[offset]^=1;
            Reject<GoActorProtocolException>(()=>GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(bad),"malformed evidence rejected at "+offset);
        }
        var badLast=(byte[])body.Clone();BinaryPrimitives.WriteUInt64LittleEndian(badLast.AsSpan(340),9);
        Reject<GoActorProtocolException>(()=>GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(badLast),"conflicting latest zero/nonzero sequence");
        var invalid=evidence.Creation with{Kind=(AggroKind)256};
        var badRows=value.Rows.ToArray();badRows[0]=badRows[0] with{AdditionEvidence=evidence with{Creation=invalid,LastNonzeroInput=invalid}};
        Reject<GoActorProtocolException>(()=>GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(value with{Rows=badRows}),"enum must not wrap to a valid byte");
        var zero=evidence.Creation with{CaptureId=0};
        badRows[0]=value.Rows[0] with{AdditionEvidence=evidence with{Creation=zero,Latest=evidence.Latest with{CaptureId=0},LastNonzeroInput=zero}};
        Reject<GoActorProtocolException>(()=>GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(value with{Rows=badRows}),"known evidence cannot turn into unknown through capture zero");
        var qualifiedBody=Convert.FromBase64String("QUExMFdURjMBAAEA2AIAAAcAAAAAAAAAAQAAAAAAAACzAAAABwAAACUAAAAAAAAAAAAAAAAAAAABAAAAAgAAAIQDAAAAAAAAZAAAAAEAAAAfvHVW8Ca7BsJ4zBb52+5FOrHkn8YOPsWjr371d3YWFvQBAAAAAAAACgAAAAAAAABCiKSDcdQzMEYDnqXQVNetZ2krl208SP5MrLQRflp9xQoAAAAAAAAAAAAAACoAAAAAAAAABAAAAAAAAAAAAwAACgAAAAoAAAAAAMhCAADIQgcAAAAHAAAABwAAALMAAAAAAACAAAAAQAAAQEAHAAAABwAAALMAAAAAAIA/AAAAQAAAQEAJAAAAAAAAAAADAAAAAAAAAAAAAAAAyEIAAMhCAQAAAAcAAAAHAAAAswAAAAAAAIAAAABAAABAQAcAAAAHAAAAswAAAAAA8EEAAABAAABAQAQAAAAAAAAAAAMAAAoAAAAKAAAAAADIQgAAyEIBAAAABwAAAAcAAACzAAAAAAAAgAAAAEAAAEBABwAAAAcAAACzAAAAAACAPwAAAEAAAEBA9QEAAAAAAAALAAAAAAAAABO5sU4SPn/sxxrffUpr7JhLYd+rk2hTrGWE5KsSUwTvMgAAAAAAAAAAAAAAKgAAAAAAAAABAAAAAAAAAAADAAAUAAAAFAAAAAAAyEIAAMhCBwAAAAcAAAAHAAAAswAAAAAAAIAAAABAAABAQAcAAAAHAAAAswAAAAAAgD8AAABAAABAQAMAAAAAAAAAAAMAAB4AAAAeAAAAAADIQgAAyEIBAAAABwAAAAcAAACzAAAAAAAAgAAAAEAAAEBABwAAAAcAAACzAAAAAACAPwAAAEAAAEBAAwAAAAAAAAAAAwAAHgAAAB4AAAAAAMhCAADIQgEAAAAHAAAABwAAALMAAAAAAACAAAAAQAAAQEAHAAAABwAAALMAAAAAAIA/AAAAQAAAQEA=");
        var qualified=GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(qualifiedBody);
        Check(qualified.HasNativeQualification&&qualified.Rows[0].AdditionEvidence is {UnmodifiedDamageHistory:true,NativeIdentityDamage:true}&&
            qualified.Rows[0].AdditionEvidence.Creation.UnmodifiedDamageInput,"independent WF3 flags are explicit");
        Check(GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(qualified).SequenceEqual(qualifiedBody),"WF3 exact Python bytes");
        var ambiguous=(byte[])qualifiedBody.Clone();ambiguous[7]=(byte)'2';
        Reject<GoActorProtocolException>(()=>GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(ambiguous),"WF2 cannot claim WF3 flags");
        ambiguous=(byte[])qualifiedBody.Clone();ambiguous[208]=5;
        Reject<GoActorProtocolException>(()=>GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(ambiguous),"native flag without cumulative history");
        ambiguous=(byte[])qualifiedBody.Clone();ambiguous[160]=11;
        Reject<GoActorProtocolException>(()=>GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(ambiguous),"identity components contradict sparse event history");
        var legacy=value with{HasGameEvidence=false,Rows=value.Rows.Select(r=>r with{AdditionEvidence=null}).ToArray()};
        var old=GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(legacy);
        Check(old.AsSpan(0,8).SequenceEqual("AA10WTF1"u8)&&old.Length==232&&
            !GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(old).HasGameEvidence,"legacy H3 envelope retained");
        Save(System.IO.Path.Combine(output,"game-evidence-wire-controls.json"),new{passed=true,SHA256="f260d399e07369b24d6d1a7ddb9fbd2213fdb0a7c3c9c3293e0eb5ddff4d9919",rows=2,scope="Game evidence only; native operands remain unqualified"});
    }
}
