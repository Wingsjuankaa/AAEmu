using AAEmu.Game.Models.Game.Quests.Static;
using AAEmu.Game.Models.Game.Quests.Templates;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.Game.Models.Game.Quests.Acts;

public class QuestActConReportDoodad(QuestComponentTemplate parentComponent) : QuestActTemplate(parentComponent)
{
    public uint DoodadId { get; set; }
    public bool UseAlias { get; set; }
    public uint QuestActObjAliasId { get; set; }

    /// <summary>
    /// Checks if quest was turned in at the specified Doodad
    /// </summary>
    /// <param name="quest"></param>
    /// <param name="questAct"></param>
    /// <param name="currentObjectiveCount"></param>
    /// <returns>False</returns>
    public override bool RunAct(Quest quest, QuestAct questAct, int currentObjectiveCount)
    {
        Logger.Debug($"{QuestActTemplateName}({DetailId}).RunAct: Quest: {quest.TemplateId}, Owner {quest.Owner.Name} ({quest.Owner.Id}), DoodadId {DoodadId}");
        return questAct.OverrideObjectiveCompleted;
    }

    public override void InitializeQuest(Quest quest, QuestAct questAct)
    {
        base.InitializeQuest(quest, questAct);
        quest.Owner.Events.OnReportDoodad += questAct.OnReportDoodad;
    }

    public override void FinalizeQuest(Quest quest, QuestAct questAct)
    {
        quest.Owner.Events.OnReportDoodad -= questAct.OnReportDoodad;
        base.FinalizeQuest(quest, questAct);
    }

    public override void OnReportDoodad(QuestAct questAct, object sender, OnReportDoodadArgs args)
    {
        var quest = questAct.QuestComponent.Parent.Parent;
        if (questAct.Id != ActId || args.QuestId != quest.TemplateId || args.DoodadId != DoodadId)
            return;

        var minimumProgress = quest.Template.LetItDone
            ? QuestObjectiveStatus.CanEarlyComplete
            : QuestObjectiveStatus.QuestComplete;
        var isReady = quest.GetQuestObjectiveStatus() >= minimumProgress;
        // TODO: Check doodad range?

        Logger.Debug(
            $"QuestActConReportDoodad({DetailId}).OnReportDoodad: Quest: {quest.TemplateId}, Owner {quest.Owner.Name} ({quest.Owner.Id}), DoodadId {args.DoodadId}, Selected {args.Selected}, isReady {isReady}");

        if (!isReady)
            return;

        // Same as ReportNpc: CSCompleteQuestContext carries the selective reward pick.
        quest.SelectedRewardIndex = args.Selected;
        questAct.OverrideObjectiveCompleted = true;
        if (quest.Step <= QuestComponentKind.Progress)
            quest.Step = QuestComponentKind.Ready;
        questAct.RequestEvaluation(); // Manual request since this does not use objective counters to trigger
    }
}
