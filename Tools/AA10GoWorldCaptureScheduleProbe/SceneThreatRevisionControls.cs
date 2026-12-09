using System.Buffers.Binary;
using AAEmu.Game.Models.Game.Units;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static void SceneThreatRevisionControls()
    {
        // Independent Python struct layout, byte-identical to the Go control.
        var b=Convert.FromBase64String("QUExMFpTUjIBAAMA2AAAAIEAAAAAAAAABwAAAAcAAAAHAAAAgQAAAAcAAAATAAAAAQAAAAAAAAAJAAAAAAAAAE0AAAAAAAAAAQAAAAAAAAABAAAAAAAAAAEBAAABAAAA96GGEfQu/41fuoBUbaDvfRS4+rqpa0IQgexeVxBXq3MDAAAAAAAAAIuoSWolJa4XH/0QTWMt7ebvQY2blZYqnYji/NvI1I0kKAAAAAAAAAACAAAAAAAAAKIGAAAAAAAABwAAAAAAAAAAAAAAAAAAAAgHBgUEAwIB");
        var r=GoSceneActionProtocolWire.DecodeRequest(b);
        Check(r.Kind==GoZoneActionKind.SetTarget && r.Target.ThreatRevision==0x0102030405060708 &&
            GoSceneActionProtocolWire.EncodeRequest(r).SequenceEqual(b),"versioned H3 fence independent cross-language bytes");
        foreach(var offset in new[]{204,215})
        {
            var bad=(byte[])b.Clone();bad[offset]=offset==215?(byte)0x80:(byte)1;
            Reject<GoActorProtocolException>(()=>GoSceneActionProtocolWire.DecodeRequest(bad),"malformed H3 fence at "+offset);
        }
        var legacy=(byte[])b.Clone();"AA10ZSR1"u8.CopyTo(legacy);
        Reject<GoActorProtocolException>(()=>GoSceneActionProtocolWire.DecodeRequest(legacy),"legacy envelope cannot hide H3 fence");
        var zero=(byte[])b.Clone();zero.AsSpan(208).Clear();
        Reject<GoActorProtocolException>(()=>GoSceneActionProtocolWire.DecodeRequest(zero),"new envelope requires a nonzero fence");
        var move=(byte[])b.Clone();BinaryPrimitives.WriteUInt16LittleEndian(move.AsSpan(10),(ushort)GoZoneActionKind.Move);
        Reject<GoActorProtocolException>(()=>GoSceneActionProtocolWire.DecodeRequest(move),"fenced envelope cannot downgrade to Move");
        var clear=r with{Kind=GoZoneActionKind.ClearTarget,Target=r.Target with{ObservationRevision=0}};
        Reject<GoActorProtocolException>(()=>GoSceneActionProtocolWire.EncodeRequest(clear),"Clear remains independent of retired facts");
        var owner=new GoWorldDirectLifeHandle(default,257,GoActorKind.Npc,1,default);
        var source=new GameAggroFactsSummary(4,9,false,true,false,"",0,true);
        var sync=new GoWorldThreatSync(owner,9,8,default,false,GoWorldThreatSyncState.Confirmed);
        Check(GoSceneThreatRevisionGuard.Matches(9,4,source,owner,sync),"current H3 and same-life confirmed replication admit fence");
        Check(!GoSceneThreatRevisionGuard.Matches(8,4,source,owner,sync) &&
            !GoSceneThreatRevisionGuard.Matches(10,4,source,owner,sync) &&
            !GoSceneThreatRevisionGuard.Matches(0,4,source,owner,sync),"older future and absent H3 fences reject");
        foreach(var changed in new[]{source with{WorldRevision=10},source with{StreamId=5},source with{Capturing=false},
            source with{Unsynced=true},source with{AuthorityAttached=false},source with{OwnerDead=true}})
            Check(!GoSceneThreatRevisionGuard.Matches(9,4,changed,owner,sync),"changed source rejects before target or credit mutation");
        foreach(var changed in new[]{sync with{WorldRevision=8},sync with{State=GoWorldThreatSyncState.Pending},
            sync with{State=GoWorldThreatSyncState.Unsynced},sync with{OwnerDead=true},sync with{Owner=owner with{Token=2}}})
            Check(!GoSceneThreatRevisionGuard.Matches(9,4,source,owner,changed),"unconfirmed stale retired or replacement replica cannot admit fence");
        Check(!GoSceneThreatRevisionGuard.Matches(9,4,source,owner,null),"absent replica rejects");
    }
}
