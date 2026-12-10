#nullable enable
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendOwner
{
    private readonly record struct ReactiveSceneCredit(uint Id, Aggro Row, AggroComponents Components,
        GoWorldDirectLifeHandle Life, GameAggroRowEvidenceLab? Evidence);

    private static bool IsOriginalReactiveTemplate(Npc npc) =>
        GoSceneSoloRoamingTemplateGuard.Matches(npc) || GoSceneHoldPositionTemplateGuard.Matches(npc);

    // World admission, not another ranking implementation. Go's native-derived
    // head comparison proposes a source; World proves current canonical credit,
    // original input qualification and every referenced life before committing.
    private bool TryCaptureReactiveSceneCredits(Birth birth, Npc npc, Character selected,
        ulong revision, bool certified, out ReactiveSceneCredit[] credits)
    {
        credits = [];
        if (!IsOriginalReactiveTemplate(npc) || !GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc, out _) ||
            !GoSceneSoloRoamingTemplateGuard.CreditProtocolAllowed(npc.TemplateId, certified)) return false;
        GameAggroFactsRow[] rows;
        if (certified)
        {
            if (birth.Source == null || !ReferenceEquals(npc.GameAggroFacts, birth.Source) ||
                !birth.Source.TryCaptureNativeIdentityDamageRows(birth.Stream, revision, out rows)) return false;
        }
        else
        {
            // Existing ZSR1 single-source compatibility cannot grant retarget
            // across two credits or certify native scalar/modifier history.
            if (npc.AggroTable.Count != 1 || !npc.AggroTable.TryGetValue(selected.ObjId, out var only) ||
                !ReferenceEquals(only.Owner, selected) || only.GetComponents() is not { Damage: > 0, Heal: 0, Direct: 0 }) return false;
            var value = only.GetComponents();
            rows = [new(selected, selected.ObjId, value.Damage, value.Heal, value.Direct)];
        }
        var values = new List<ReactiveSceneCredit>(2);
        var found = false;
        foreach (var row in rows)
        {
            if (row.Source is not Character player || player.GameActorLifeUnavailable || player.Hp <= 0 ||
                !npc.AggroTable.TryGetValue(row.SourceObjId, out var original) || !ReferenceEquals(original.Owner, player) ||
                original.GetComponents() != new AggroComponents(row.Damage, row.Heal, row.Direct) ||
                !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, row.SourceObjId, out var live)) return false;
            var life = GoWorldDirectLifeHandle.From(live);
            if (!TrySceneTargetReference(new(life.Token, life.ObjId, life.Kind, 0, 0), out var resolved, out var exact) ||
                exact != life || !ReferenceEquals(resolved, player)) return false;
            if (certified)
            {
                var evidence = row.AdditionEvidence;
                if (evidence is not { NativeIdentityDamage: true, UnmodifiedDamageHistory: true }) return false;
                var stored = evidence.LastNonzeroInput ?? evidence.Creation;
                if (stored.OwnerPose is not { } ownerPose || stored.SourcePose is not { } sourcePose ||
                    ownerPose.Scope != sourcePose.Scope || ownerPose.Scope.RuntimeWorldId != Ticket.Mapping.RuntimeWorldId ||
                    ownerPose.Scope.InstanceId != Ticket.Mapping.TransformInstanceId || ownerPose.Scope.ZoneId != Ticket.Mapping.SpatialZoneId) return false;
            }
            found |= ReferenceEquals(player, selected);
            values.Add(new(row.SourceObjId, original, new(row.Damage, row.Heal, row.Direct), life, row.AdditionEvidence));
        }
        if (!found || values.Count is < 1 or > 2 || npc.AggroTable.Count != values.Count) return false;
        credits = values.ToArray();
        return true;
    }

    private void ValidateReactiveCreditsUnchanged(Birth birth, Npc npc, Character selected, ulong revision,
        bool certified, ReactiveSceneCredit[] before)
    {
        if (!TryCaptureReactiveSceneCredits(birth, npc, selected, revision, certified, out var after) || after.Length != before.Length)
            throw new GoActorProtocolException("reactive retarget changed its canonical credit cohort");
        foreach (var row in before)
            if (!after.Any(current => current.Id == row.Id && ReferenceEquals(current.Row, row.Row) &&
                current.Components == row.Components && current.Life == row.Life && current.Evidence == row.Evidence))
                throw new GoActorProtocolException("reactive retarget changed canonical row, life, components or history");
    }

    private bool HasRecordedSceneAttention(Birth birth, Npc npc, Character proposed)
    {
        if ((npc.CurrentTarget == null || ReferenceEquals(npc.CurrentTarget, proposed)) &&
            (npc.CurrentAggroTarget == null || ReferenceEquals(npc.CurrentAggroTarget, proposed))) return true;
        return birth.SceneTargetActive &&
            _bridge.TryGetSceneActorReference(birth.SceneTarget.Token, birth.SceneTarget.ObjId, birth.SceneTarget.Kind, out var prior, out var life) &&
            SceneLife(life) == birth.SceneTarget && ReferenceEquals(npc.CurrentTarget, prior) &&
            ReferenceEquals(npc.CurrentAggroTarget, prior) && npc.HasExactGameAggroRelationship(prior);
    }
}
