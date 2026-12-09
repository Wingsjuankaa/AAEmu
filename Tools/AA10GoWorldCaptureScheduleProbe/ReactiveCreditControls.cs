using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;

static partial class Probe
{
    static void ReactiveCreditControls(WorldInstance world, string output)
    {
        var packets = new OriginalGameFixtures.PacketCapture();
        var owner = OriginalGameFixtures.Npc(world, 0x112240);
        var first = OriginalGameFixtures.Player(world, packets, 1710);
        var second = OriginalGameFixtures.Player(world, packets, 1711);
        var third = OriginalGameFixtures.Player(world, packets, 1712);
        var source = owner.AttachGameAggroFacts(new(128, 8, true, FreshUngroupedOwner: true));
        try
        {
            owner.AddUnitAggro(AggroKind.Damage, first, 10);
            owner.AddUnitAggro(AggroKind.Damage, second, 20);
            var before = source.Summary;
            Check(source.TryCaptureNativeIdentityDamageRows(before.StreamId, before.WorldRevision, out var rows) &&
                rows.Length == 2 && rows.All(r => r.AdditionEvidence is { NativeIdentityDamage: true, UnmodifiedDamageHistory: true }) &&
                rows.Single(r => ReferenceEquals(r.Source, first)).Damage == 10 &&
                rows.Single(r => ReferenceEquals(r.Source, second)).Damage == 20,
                "read-only native identity admission captures both exact canonical Damage rows");
            Check(source.Summary == before && owner.AggroTable[first.ObjId].GetComponents() == new AggroComponents(10, 0, 0) &&
                owner.AggroTable[second.ObjId].GetComponents() == new AggroComponents(20, 0, 0),
                "qualification read neither publishes H3 nor changes either credit");
            Check(!source.TryCaptureNativeIdentityDamageRows(before.StreamId, before.WorldRevision - 1, out _) &&
                !source.TryCaptureNativeIdentityDamageRows(before.StreamId + 1, before.WorldRevision, out _) &&
                !source.TryCaptureNativeIdentityDamageRows(before.StreamId, 0, out _),
                "old stream or absent/stale revision cannot certify current rows");
            owner.AggroTable[first.ObjId].AddAggro(AggroKind.Damage, 1);
            Check(source.Summary == before && !source.TryCaptureNativeIdentityDamageRows(before.StreamId, before.WorldRevision, out _),
                "same H3 revision cannot hide a public bypass which invalidated row evidence");
            owner.ClearAggroOfUnit(first); owner.AddUnitAggro(AggroKind.Damage, first, 12);
            var current = source.Summary;
            Check(source.TryCaptureNativeIdentityDamageRows(current.StreamId, current.WorldRevision, out rows) &&
                rows.Single(r => ReferenceEquals(r.Source, second)).Damage == 20,
                "replacement relationship is fresh without erasing the other canonical credit");
            owner.AddUnitAggro(AggroKind.Damage, third, 5); current = source.Summary;
            Check(!source.TryCaptureNativeIdentityDamageRows(current.StreamId, current.WorldRevision, out _),
                "two-row admission does not silently generalize to an unported native suffix");
            owner.ClearAggroOfUnit(third); current = source.Summary;
            Check(source.TryCaptureNativeIdentityDamageRows(current.StreamId, current.WorldRevision, out rows) && rows.Length == 2,
                "individual relationship removal preserves the remaining two qualified rows");
            owner.ClearAggroOfUnit(first); current = source.Summary;
            Check(source.TryCaptureNativeIdentityDamageRows(current.StreamId, current.WorldRevision, out rows) &&
                rows.Length == 1 && ReferenceEquals(rows[0].Source, second) && rows[0].Damage == 20,
                "individual source cleanup keeps the exact other credit intact");
            OriginalGameFixtures.Bonus(owner, 62, 0); owner.RemoveBonus(62, UnitAttribute.IncomingAggroMul); current = source.Summary;
            Check(!source.TryCaptureNativeIdentityDamageRows(current.StreamId, current.WorldRevision, out _),
                "temporary incoming modifier invalidates read-only admission even after returning to100");
        }
        finally { owner.ClearAllAggro(); source.StopCapturing(); source.DetachAuthority(true); }
        var copyOwner = OriginalGameFixtures.Npc(world, 0x112241);
        var copy = copyOwner.AttachGameAggroFacts(new(16, 8, true, FreshUngroupedOwner: true));
        try
        {
            copyOwner.AggroTable.TryAdd(first.ObjId, new Aggro(first, new(10, 0, 0)));
            var state = copy.Summary;
            Check(!copy.TryCaptureNativeIdentityDamageRows(state.StreamId, state.WorldRevision, out _),
                "copied/adopted numeric components alone never fabricate an identity certificate");
        }
        finally { copyOwner.ClearAllAggro(); copy.StopCapturing(); copy.DetachAuthority(true); }
        Save(System.IO.Path.Combine(output, "reactive-credit-controls.json"), new { passed = true,
            scope = "read-only two-row Game qualification and credit preservation; actual two-Player World retarget requires the application journey" });
    }
}
