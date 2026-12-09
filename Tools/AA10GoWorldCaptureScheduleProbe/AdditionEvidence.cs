using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;

static partial class Probe
{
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
