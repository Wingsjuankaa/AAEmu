using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Templates;

static partial class Probe
{
    static void NativeIdentityEvidenceControls(WorldInstance world, string output)
    {
        var packets=new OriginalGameFixtures.PacketCapture();
        var owner=OriginalGameFixtures.Npc(world,0x112235);
        var player=OriginalGameFixtures.Player(world,packets,1700);
        var source=owner.AttachGameAggroFacts(new(16,8,true,FreshUngroupedOwner:true));
        GameAggroRowEvidenceLab Current()
        {
            Check(source.RequestCurrentSnapshot(source.Summary.StreamId),"native proof publication");
            Check(source.TryDequeue(out var snapshot)&&snapshot!.Rows.Count==1,"native proof exact row");
            return snapshot!.Rows[0].AdditionEvidence!;
        }
        try
        {
            owner.AddUnitAggro(AggroKind.Damage,player,7);
            Check(Current() is {UnmodifiedDamageHistory:true,NativeIdentityDamage:true},"fresh explicit ungrouped/no-modifier input is qualified");
            owner.AddUnitAggro(AggroKind.Damage,player,0);
            Check(Current() is {UnmodifiedDamageHistory:true,NativeIdentityDamage:true},"zero Damage preserves cumulative identity");
            var zero=OriginalGameFixtures.Bonus(player,90,0);
            Check(player.AggroMul==100,"zero modifier leaves current percentage at100");
            owner.AddUnitAggro(AggroKind.Damage,player,1);
            Check(Current() is {UnmodifiedDamageHistory:false,NativeIdentityDamage:false},"percentage100 alone cannot certify modifier absence");
            player.RemoveBonus(90,UnitAttribute.AggroMul);owner.AddUnitAggro(AggroKind.Damage,player,1);
            Check(!Current().UnmodifiedDamageHistory,"later good input cannot recover unsupported intermediate history");
            owner.ClearAggroOfUnit(player);owner.AddUnitAggro(AggroKind.Damage,player,7);
            Check(Current().NativeIdentityDamage,"new relationship has fresh input history");
            OriginalGameFixtures.Bonus(owner,62,0);owner.RemoveBonus(62,UnitAttribute.IncomingAggroMul);
            Check(owner.IncomingAggroMul==100&&!Current().NativeIdentityDamage,"temporary incoming modifier permanently invalidates this source proof");
            // Synthetic terminal notification exercises the same observer used
            // by actual Game DoDie; no live gameplay death is claimed here.
            owner.Events.OnDeath?.Invoke(owner,new OnDeathArgs{Victim=owner,Killer=player});
            owner.ClearAllAggro();
            foreach(var kind in new[]{AggroKind.Damage,AggroKind.Heal,AggroKind.Etc})
                Check(!owner.AddUnitAggro(kind,player,1)&&owner.AggroTable.IsEmpty&&
                    !player.IsInAggroListOf.ContainsKey(owner.ObjId),
                    "a terminal Game source cannot regain outgoing/reverse aggro after its death cleanup");
        }
        finally{owner.ClearAllAggro();source.StopCapturing();source.DetachAuthority(true);}
        var taunted=OriginalGameFixtures.Npc(world,0x112236);
        var ts=taunted.AttachGameAggroFacts(new(16,8,true,FreshUngroupedOwner:true));
        try
        {
            taunted.AddUnitAggro(AggroKind.Damage,player,7);
            var buff=new Buff(taunted,player,new SkillCasterUnit(player.ObjId),new BuffTemplate{Id=0xabcdef,Taunt=true,TauntWithTopAggro=true},null!,DateTime.UtcNow);
            // Original Release's top-aggro branch returns without legacy relay;
            // the new observer must still invalidate, not invent a native clock.
            buff.ReleaseTaunt();ts.RequestCurrentSnapshot(ts.Summary.StreamId);ts.TryDequeue(out var snapshot);
            Check(snapshot!.Rows[0].AdditionEvidence is {UnmodifiedDamageHistory:true,NativeIdentityDamage:false},"actual taunt release observer invalidates source even for top-aggro branch");
        }
        finally{taunted.ClearAllAggro();ts.StopCapturing();ts.DetachAuthority(true);}
        Save(System.IO.Path.Combine(output,"native-identity-controls.json"),new{passed=true,scope="explicit no-modifier/no-taunt ungrouped cohort only; arbitrary modifiers/groups/taunt replay unimplemented"});
    }
    // Synthetic DATA in the existing supplement only, never an original AI proof.
    static void AdditionEvidenceControls(WorldInstance world, string output)
    {
        var records = new List<object>();
        var packets = new OriginalGameFixtures.PacketCapture();
        var owner = OriginalGameFixtures.Npc(world, 0x112230);
        var copy = OriginalGameFixtures.Npc(world, 0x112231);
        var player = OriginalGameFixtures.Player(world, packets);
        var source = owner.AttachGameAggroFacts(new(16, 8, CaptureAdditionEvidence: true));
        var copySource = copy.AttachGameAggroFacts(new(16, 8, CaptureAdditionEvidence: true));
        GameAggroFactsSnapshot Snapshot(GameAggroFactsSource current)
        {
            Check(current.RequestCurrentSnapshot(current.Summary.StreamId), "addition evidence current absolute snapshot");
            Check(current.TryDequeue(out var value) && value != null, "addition evidence snapshot available");
            return value!;
        }
        GameAggroFactsRow Row() => Snapshot(source).Rows.Single();
        static object Detached(GameAggroFactsRow row) => new { row.SourceObjId, row.Damage, row.Heal,
            row.Direct, row.AdditionEvidence };
        try
        {
            player.Transform.Local.Position = new(1, 2, 3);
            owner.AddUnitAggro(AggroKind.Damage, player, 7);
            var first = Row(); var creation = first.AdditionEvidence!.Creation;
            Check(first.Damage == 7 && creation.InputAmount == 7 && creation.AppliedAmount == 7 &&
                creation.SourceMultiplierBits == BitConverter.SingleToUInt32Bits(100) &&
                creation.IncomingMultiplierBits == BitConverter.SingleToUInt32Bits(100), "original Game arithmetic inputs captured exactly");
            Check(creation.SourcePose is { X: 1, Y: 2, Z: 3 } && creation.OwnerPose != null,
                "validated mutation-time poses, not later observation");
            player.Transform.Local.Position = new(30, 2, 3);
            owner.AddUnitAggro(AggroKind.Damage, player, 0);
            var zero = Row().AdditionEvidence!;
            Check(zero.Creation == creation && zero.Latest.SourcePose!.Value.X == 30 &&
                zero.LastNonzeroInput == creation && first.AdditionEvidence!.Latest == creation,
                "zero input preserves nonzero witness and earlier immutable snapshot");
            var oldStream = source.Summary.StreamId;
            source.ResyncBaseline();
            Check(source.Summary.StreamId != oldStream && Row().AdditionEvidence == zero,
                "transport resync preserves creation/capture life");
            OriginalGameFixtures.Bonus(player, 90, -99);
            OriginalGameFixtures.Bonus(owner, 62, 25);
            owner.AddUnitAggro(AggroKind.Damage, player, 1);
            var truncated = Row();
            Check(truncated.Damage == 7 && truncated.AdditionEvidence!.LastNonzeroInput is { InputAmount: 1, AppliedAmount: 0 } &&
                truncated.AdditionEvidence.Latest.Sequence > zero.Latest.Sequence &&
                truncated.AdditionEvidence.Latest.SourceMultiplierBits == BitConverter.SingleToUInt32Bits(1) &&
                truncated.AdditionEvidence.Latest.IncomingMultiplierBits == BitConverter.SingleToUInt32Bits(125),
                "nonzero input retained even when numerical delta truncates to zero");
            owner.AddUnitAggro(AggroKind.Heal, player, 200);
            var healed = Row();
            Check(healed.Heal == 1 && healed.AdditionEvidence!.Latest is { Kind: AggroKind.Heal, AppliedAmount: 2 },
                "existing heal point-six arithmetic unchanged; applied input is before component scaling");
            owner.AddUnitAggro(AggroKind.Damage, player, -200);
            var negative = Row();
            Check(negative.Damage == 5 && negative.AdditionEvidence!.LastNonzeroInput is { InputAmount: -200, AppliedAmount: -2 },
                "signed reduction keeps exact input and unchanged double truncation");
            copy.CopyAggroFrom(owner);
            Check(Snapshot(copySource).Rows.Single().AdditionEvidence == null, "copied components do not fabricate history");
            owner.ApplyAggroReset(1, 0, 0, 9);
            Check(Row().AdditionEvidence == null, "component selector invalidates creation history");
            owner.AddUnitAggro(AggroKind.Damage, player, 100);
            Check(Row().AdditionEvidence == null, "later known addition cannot repair unknown prior history");
            owner.ClearAggroOfUnit(player); Check(Snapshot(source).Rows.Count == 0, "withdrawal removes row/evidence");
            var replacement = OriginalGameFixtures.Player(world, packets, player.ObjId);
            owner.AddUnitAggro(AggroKind.Damage, replacement, 5);
            var reused = Row();
            Check(ReferenceEquals(reused.Source, replacement) && reused.AdditionEvidence!.Creation.Sequence > creation.Sequence,
                "same ObjId new relationship has independent birth");
            owner.AggroTable[replacement.ObjId].AddAggro(AggroKind.Damage, 1);
            Check(Row().AdditionEvidence == null, "public bypass invalidates evidence atomically");
            owner.ClearAggroOfUnit(replacement);
            replacement.Transform.Local.Position = new(float.NaN, 2, 3);
            owner.AddUnitAggro(AggroKind.Damage, replacement, 6);
            var unknown = Row();
            Check(unknown.Damage == 7 && unknown.AdditionEvidence!.Creation.SourcePose == null,
                "invalid pose is unknown without interrupting original numerical addition");
            records.Add(new { first = Detached(first), zero, truncated = Detached(truncated),
                healed = Detached(healed), negative = Detached(negative), reused = Detached(reused), unknown = Detached(unknown) });
        }
        finally
        {
            owner.ClearAllAggro(); copy.ClearAllAggro();
            source.StopCapturing(); copySource.StopCapturing();
            source.DetachAuthority(true); copySource.DetachAuthority(true);
        }
        owner.AddUnitAggro(AggroKind.Damage, player, 100);
        var adopted = owner.AttachGameAggroFacts(new(16, 8, CaptureAdditionEvidence: true));
        try
        {
            Check(Snapshot(adopted).Rows.Single().AdditionEvidence == null, "adopted existing row has unknown history");
            owner.AddUnitAggro(AggroKind.Damage, player, 100);
            Check(Snapshot(adopted).Rows.Single().AdditionEvidence == null, "adoption cannot invent creation geometry");
        }
        finally { owner.ClearAllAggro(); adopted.StopCapturing(); adopted.DetachAuthority(true); }
        var disabled = owner.AttachGameAggroFacts(new(16, 8));
        try
        {
            owner.AddUnitAggro(AggroKind.Damage, player, 100);
            Check(Snapshot(disabled).Rows.Single().AdditionEvidence == null, "default profile remains opt-out");
        }
        finally { owner.ClearAllAggro(); disabled.StopCapturing(); disabled.DetachAuthority(true); }
        Save(System.IO.Path.Combine(output, "addition-evidence-controls.json"), new { passed = true,
            scope = "synthetic Game mutation/lifecycle supplement; no native selection or wire extension", records });
    }
}
