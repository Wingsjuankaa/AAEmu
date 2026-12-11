using System.Reflection;
using System.Security.Cryptography;
using System.Text;
using TUnit.Mocks;
using AAEmu.Commons.Utils;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.Items;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.Models;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills.Templates;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.UnitTests.World.Core.Relay;

[NotInParallel]
public class GoScenePostureProtocolTests
{
    [Test]
    [Arguments(3475u,312u,2)] [Arguments(3492u,316u,1)] [Arguments(7648u,219u,3)]
    public async Task OriginalGroundSourceRetainsModelLevelFactionEquipmentAndRejectsHumanoidAlias(uint id,uint model,int level)
    {
        var d=GoSceneSoloRoamingTemplateGuard.FindGroundDefinition(id)!;
        await Assert.That(d.Model).IsEqualTo(model);await Assert.That(d.Level).IsEqualTo((byte)level);
        Npc Original()=>new Npc {TemplateId=id,ModelId=d.Model,Template=new NpcTemplate {
            Id=id,ModelId=d.Model,Level=d.Level,FactionId=(FactionsEnum)d.Faction,AiFileId=13,AiFileName="roaming",
            NativeRoamingSourceFieldsKnown=true,NpcAiClientParamId=0,BaseSkillId=2,BaseSkillStrafe=true,
            EquipWeaponsId=d.Pack,NativeRoamingSourceWeaponPackId=d.Pack,NativeRoamingSourceMainhandId=0}};
        await Assert.That(GoSceneSoloRoamingTemplateGuard.Matches(Original())).IsTrue();
        foreach(var change in new Action<Npc>[] {
            n=>n.ModelId=10,n=>n.Template.ModelId=10,n=>n.Template.Level++,n=>n.Template.FactionId=(FactionsEnum)101,
            n=>n.Template.EquipWeaponsId=0,n=>n.Template.NativeRoamingSourceWeaponPackId=null,
            n=>n.Template.NativeRoamingSourceMainhandId=null,n=>n.Template.Items.Mainhand=1830,
            n=>n.Template.NpcAiParamId=1,n=>n.Template.Aggression=true,n=>n.Template.NativeRoamingSourceFieldsKnown=false,
            n=>n.Template.NpcPostureSetId=1,n=>n.Template.NpcPostureSets.Add(new NpcPosture {AnimActionId=75}),
            n=>n.Template.Skills.Add(default,[new NpcSkill()])
        }) { var n=Original();change(n);await Assert.That(GoSceneSoloRoamingTemplateGuard.Matches(n)).IsFalse(); }
        SkillRowsLoaded.SetValue(NpcGameData.Instance,false);
        await Assert.That(GoSceneSoloRoamingTemplateGuard.Matches(Original())).IsFalse();
    }

    private static Npc QualifiedDefinedFist(uint id)
    {
        var d = GoSceneHoldDefinedFistSource.Find(id)!;
        return new Npc { TemplateId=id, ModelId=d.Model, Template=new NpcTemplate {
            Id=id, ModelId=d.Model, Level=d.Level, FactionId=(FactionsEnum)d.Faction,
            AiFileId=15, AiFileName="hold_position", NativeRoamingSourceFieldsKnown=true,
            NpcAiClientParamId=0, BaseSkillId=2, BaseSkillStrafe=true,
            EquipWeaponsId=d.Pack, NativeRoamingSourceWeaponPackId=d.Pack, NativeRoamingSourceMainhandId=0,
            NpcPostureSetId=(int)d.Set, NpcPostureSets=[new NpcPosture {
                NpcPostureSetId=d.Set, AnimActionId=d.Action, TalkAnim=d.Talk }]
        }};
    }

    [Test]
    [Arguments(5329u,133u)] [Arguments(7657u,157u)] [Arguments(5338u,100u)] [Arguments(3509u,98u)]
    [Arguments(3524u,54u)] [Arguments(5340u,106u)] [Arguments(5339u,73u)] [Arguments(7654u,82u)]
    public async Task OriginalDefinedFistPostureRetainsSourceAndCurrentEquipment(uint id,uint action)
    {
        var original=QualifiedDefinedFist(id);
        await Assert.That(original.AnimActionId).IsEqualTo(action);
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(original)).IsTrue();
        await Assert.That(GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(original)).IsTrue();
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(original)).IsFalse();
        original.GameDefaultPostureActiveLab=false;
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(original)).IsTrue();
        await Assert.That(GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(original,out var band)).IsTrue();
        await Assert.That(band.Max).IsEqualTo(3f);
        Action<Npc>[] changes=[
            n=>n.Template.Id++, n=>n.ModelId=n.ModelId==10?11u:10u,
            n=>n.Template.NativeRoamingSourceFieldsKnown=false,
            n=>n.Template.NativeRoamingSourceWeaponPackId=null, n=>n.Template.NativeRoamingSourceMainhandId=null,
            n=>n.Template.NativeRoamingSourceMainhandId=1830, n=>n.Template.Items.Mainhand=1830,
            n=>n.Equipment.Items.Add(new Weapon {Slot=15,TemplateId=1830,Template=new WeaponTemplate {Id=1830}}),
            n=>n.Template.NpcAiParamId=1, n=>n.Template.NpcAiClientParamId=null,
            n=>n.Template.AiFileId=13, n=>n.Template.Aggression=true, n=>n.Template.BaseSkillStrafe=false,
            n=>n.Template.BaseSkillDelay=BitConverter.UInt32BitsToSingle(0x80000000), n=>n.Template.ActivateAiAlways=true,
            n=>n.Template.Level++, n=>n.Template.FactionId=(FactionsEnum)115, n=>n.Template.EquipWeaponsId++,
            n=>n.Template.NpcPostureSetId=0, n=>n.Template.NpcPostureSets.Clear(),
            n=>n.Template.NpcPostureSets[0].AnimActionId++, n=>n.Template.NpcPostureSets[0].TalkAnim="changed",
            n=>n.Template.NpcPostureSets[0].StartTodTime=1, n=>n.Template.NpcPostureSets.Add(n.Template.NpcPostureSets[0]),
            n=>n.Template.Skills.Add(default,[new NpcSkill()])
        ];
        foreach(var change in changes) {
            var n=QualifiedDefinedFist(id);change(n);
            await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(n)).IsFalse();
            await Assert.That(GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(n)).IsFalse();
        }
        SkillRowsLoaded.SetValue(NpcGameData.Instance,false);
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedDefinedFist(id))).IsFalse();
    }

    [Test]
    public async Task AggressiveOriginalSourceCannotAliasPassiveOrChangedTemplate()
    {
        var modelField=typeof(Singleton<ModelManager>).GetField("s_instance",BindingFlags.Static|BindingFlags.NonPublic)!;
        var previous=modelField.GetValue(null);
        try
        {
            var models=new ModelManager();
            typeof(ModelManager).GetField("_loaded",BindingFlags.Instance|BindingFlags.NonPublic)!.SetValue(models,true);
            typeof(ModelManager).GetField("_modelTypes",BindingFlags.Instance|BindingFlags.NonPublic)!.SetValue(models,new Dictionary<uint,ModelType>{{10,new ModelType{Id=10,SubType="ActorModel",SubId=1}}});
            typeof(ModelManager).GetField("_models",BindingFlags.Instance|BindingFlags.NonPublic)!.SetValue(models,new Dictionary<string,Dictionary<uint,Model>>{{"ActorModel",new Dictionary<uint,Model>{{1,new ActorModel{Id=1}}}}});
            modelField.SetValue(null,models);
            Npc Original()=>new Npc{TemplateId=1598,ModelId=10,Template=new NpcTemplate{
                Id=1598,ModelId=10,Level=28,FactionId=(FactionsEnum)115,AiFileId=13,AiFileName="roaming",NativeRoamingSourceFieldsKnown=true,
                NpcAiClientParamId=0,BaseSkillId=2,Aggression=true,BaseSkillStrafe=true,UseRangeMod=true,AttackStartRangeScale=1,
                EquipWeaponsId=136,NativeRoamingSourceWeaponPackId=136,NativeRoamingSourceMainhandId=8143,
                Items=new(){Mainhand=8143}}};
            Npc Armed(){var n=Original();n.Equipment.Items.Add(new Weapon{Slot=15,TemplateId=8143,Template=new WeaponTemplate{Id=8143,HoldableTemplate=new Holdable{Id=5,MinRange=0,MaxRange=4}}});return n;}
            await Assert.That(GoSceneAggressiveRoamingTemplateGuard.Matches(Armed())).IsTrue();
            await Assert.That(GoSceneSoloRoamingTemplateGuard.Matches(Armed())).IsFalse();
            await Assert.That(GoSceneAggressiveRoamingTemplateGuard.Matches(Original())).IsFalse();
            foreach(var mutate in new Action<Npc>[] {
                n=>n.Template.Aggression=false,n=>n.Template.NativeRoamingSourceFieldsKnown=false,n=>n.Template.NpcAiClientParamId=null,
                n=>n.Template.UseRangeMod=false,n=>n.Template.AttackStartRangeScale=2,n=>n.Template.NativeRoamingSourceMainhandId=null,
                n=>n.Template.EquipWeaponsId=0,n=>n.Template.NpcPostureSets.Add(new NpcPosture{AnimActionId=75}),
                n=>n.Template.Skills.Add(default,[new NpcSkill()]),n=>n.Template.BaseSkillDelay=BitConverter.UInt32BitsToSingle(0x80000000),
                n=>n.Equipment.Items[0].TemplateId=1830 })
            {
                var n=Armed();mutate(n);
                await Assert.That(GoSceneAggressiveRoamingTemplateGuard.Matches(n)).IsFalse();
            }
        }
        finally {modelField.SetValue(null,previous);}
    }

    [Test]
    [Arguments(0,28,28,9f,true)]
    [Arguments(0,28,28,10f,false)]
    [Arguments(0,28,55,9f,false)]
    [Arguments(0,28,55,4.99f,true)]
    [Arguments(0,28,55,5f,false)]
    [Arguments(100,28,28,10f,true)]
    [Arguments(100,28,28,10.01f,false)]
    [Arguments(-50,28,28,5f,false)]
    [Arguments(int.MaxValue,28,28,9f,true)]
    public async Task AggressiveNearRechecksCurrentLevelsAndStrictServerBoundary(int raw,int npcLevel,int targetLevel,float distance,bool expected)
    {
        await Assert.That(GoSceneAggressiveRoamingTemplateGuard.NearRangeAllowed(new(0,0,0),new(distance,0,0),raw,(byte)npcLevel,(byte)targetLevel)).IsEqualTo(expected);
        await Assert.That(GoSceneAggressiveRoamingTemplateGuard.NearRangeAllowed(new(float.NaN,0,0),new(distance,0,0),raw,(byte)npcLevel,(byte)targetLevel)).IsFalse();
    }
    private static readonly FieldInfo NpcDataInstance = typeof(Singleton<NpcGameData>)
        .GetField("s_instance", BindingFlags.Static | BindingFlags.NonPublic)!;
    private static readonly FieldInfo SkillInstance = typeof(Singleton<SkillManager>)
        .GetField("s_instance", BindingFlags.Static | BindingFlags.NonPublic)!;
    private static readonly FieldInfo ItemInstance = typeof(Singleton<ItemManager>)
        .GetField("s_instance", BindingFlags.Static | BindingFlags.NonPublic)!;
    private static readonly FieldInfo HoldableRows = typeof(ItemManager)
        .GetField("_holdables", BindingFlags.Instance | BindingFlags.NonPublic)!;
    private static readonly FieldInfo SkillRowsLoaded = typeof(NpcGameData)
        .GetField("_skillRowsLoaded", BindingFlags.Instance | BindingFlags.NonPublic)!;
    private object _previousNpcData;
    private object _previousSkill;
    private object _previousItems;

    [Before(Test)]
    public void Setup()
    {
        _previousNpcData = NpcDataInstance.GetValue(null);
        _previousSkill = SkillInstance.GetValue(null);
        _previousItems = ItemInstance.GetValue(null);
        var data = new NpcGameData();
        // Model a completed empty np_skills load, independently of Template.Skills.
        SkillRowsLoaded.SetValue(data, true);
        NpcDataInstance.SetValue(null, data);
        var skills = new SkillManager(Mock.Of<IAnimationManager>().Object, Mock.Of<IPlotManager>().Object);
        skills.SetSkillForTest(new SkillTemplate { Id = 2, WeaponSlotForRangeId = 15 });
        SkillInstance.SetValue(null, skills);
        // Only this already-qualified original fist row is read by the guard.
        // No item/inventory is created and no Game service is started.
        var items = new ItemManager(null!, null!, null!, null!, null!, null!);
        HoldableRows.SetValue(items, new Dictionary<uint, Holdable>
        {
            [0] = new Holdable { Id = 0, MinRange = 0, MaxRange = 3 }
        });
        ItemInstance.SetValue(null, items);
    }

    [After(Test)]
    public void Cleanup()
    {
        NpcDataInstance.SetValue(null, _previousNpcData);
        SkillInstance.SetValue(null, _previousSkill);
        ItemInstance.SetValue(null, _previousItems);
    }

    private static Npc QualifiedPosture(uint templateId)
    {
        var original = templateId switch
        {
            7669 => (Level: (byte)7, Faction: 115u, Pack: 252u, Item: 24176u, Holdable: 10u, Set: 5u, Action: 50u, Talk: ""),
            502 => (Level: (byte)50, Faction: 1u, Pack: 350u, Item: 26033u, Holdable: 12u, Set: 209u, Action: 213u, Talk: "fist_pos_priest_resurrection_talk"),
            3484 => (Level: (byte)5, Faction: 115u, Pack: 39u, Item: 1830u, Holdable: 9u, Set: 49u, Action: 75u, Talk: "fist_pos_sit_crouch_gang_talk"),
            3529 => (Level: (byte)7, Faction: 101u, Pack: 19u, Item: 2674u, Holdable: 2u, Set: 63u, Action: 69u, Talk: "fist_pos_stn_soldier_archer_talk"),
            7651 => (Level: (byte)1, Faction: 101u, Pack: 19u, Item: 2674u, Holdable: 2u, Set: 53u, Action: 70u, Talk: "fist_pos_sit_crouch_investigation_talk"),
            _ => throw new ArgumentOutOfRangeException(nameof(templateId))
        };
        var model=templateId==502?11u:10u;
        var npc = new Npc { TemplateId = templateId, ModelId = model, Template = new NpcTemplate
        {
            Id = templateId, ModelId = model, Level = original.Level, FactionId = (FactionsEnum)original.Faction,
            AiFileId = 15, AiFileName = "hold_position", NativeRoamingSourceFieldsKnown = true,
            NpcAiClientParamId = 0, BaseSkillId = 2, BaseSkillStrafe = true,
            EquipWeaponsId = original.Pack, NativeRoamingSourceWeaponPackId = original.Pack,
            NativeRoamingSourceMainhandId = original.Item, NpcPostureSetId = (int)original.Set,
            NpcPostureSets = [new NpcPosture { NpcPostureSetId = original.Set, AnimActionId = original.Action, TalkAnim = original.Talk }]
        } };
        npc.Equipment.Items.Add(new Weapon { Slot = 15, TemplateId = original.Item,
            Template = new WeaponTemplate { Id = original.Item, HoldableTemplate = new Holdable { Id = original.Holdable, MinRange = 0, MaxRange = 4 } } });
        return npc;
    }

    private static Npc QualifiedAbsentPosture(uint templateId = 3597)
    {
        if (templateId is not (3597 or 10584)) throw new ArgumentOutOfRangeException(nameof(templateId));
        var armed = templateId == 10584;
        var npc = new Npc
        {
            TemplateId = templateId, ModelId = 10,
            Template = new NpcTemplate
            {
                Id = templateId, ModelId = 10, Level = armed ? (byte)7 : (byte)50, FactionId = (FactionsEnum)(armed ? 115 : 101),
                AiFileId = 15, AiFileName = "hold_position", NativeRoamingSourceFieldsKnown = true,
                NpcAiClientParamId = 0, BaseSkillId = 2, BaseSkillStrafe = true,
                EquipWeaponsId = armed ? 38u : 130u, NativeRoamingSourceWeaponPackId = armed ? 38u : 130u,
                NativeRoamingSourceMainhandId = armed ? 1830u : 0u, NpcPostureSetId = 0, NpcPostureSets = []
            }
        };
        if (armed)
        {
            npc.Template.Items.Mainhand = 1830;
            npc.Equipment.Items.Add(new Weapon { Slot = 15, TemplateId = 1830, Template = new WeaponTemplate
                { Id = 1830, HoldableTemplate = new Holdable { Id = 9, MinRange = 0, MaxRange = 4 } } });
        }
        return npc;
    }

    [Test]
    [Arguments(3597u)]
    [Arguments(10584u)]
    public async Task AbsentPostureSourceIsKnownButNeverGrantsDefaultPostureAction(uint templateId)
    {
        var npc = QualifiedAbsentPosture(templateId);
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(npc)).IsTrue();
        await Assert.That(GoSceneSoloRoamingTemplateGuard.Matches(npc)).IsFalse();
        await Assert.That(GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc, out var band)).IsTrue();
        await Assert.That(band.Min).IsEqualTo(0d);
        await Assert.That(band.Max).IsEqualTo(templateId == 10584 ? 4d : 3d);
        await Assert.That(GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(npc)).IsFalse();
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsTrue();
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue(); // Irrelevant for None; no synthetic disable.
        npc.GameDefaultPostureActiveLab = false;
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(npc)).IsTrue();
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsTrue();
        await Assert.That(GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(npc)).IsFalse();
    }

    [Test]
    public async Task ArmedNoPostureSourceRejectsChangedMetadataAndNeverFallsBackToFists()
    {
        Action<Npc>[] mutations =
        [
            n => n.TemplateId = n.Template.Id = 999999,
            n => n.Template.Id++,
            n => n.ModelId++,
            n => n.Template.ModelId++,
            n => n.ModelId = 11,
            n => n.Template.ModelId = 11,
            n => n.Template.NativeRoamingSourceFieldsKnown = false,
            n => n.Template.AiFileId = 13,
            n => n.Template.AiFileName = "roaming",
            n => n.Template.NpcAiClientParamId = null,
            n => n.Template.NpcAiParamId = 1,
            n => n.Template.Level = 6,
            n => n.Template.FactionId = (FactionsEnum)101,
            n => n.Template.BaseSkillId = 0,
            n => n.Template.BaseSkillStrafe = false,
            n => n.Template.BaseSkillDelay = BitConverter.UInt32BitsToSingle(0x80000000),
            n => n.Template.ActivateAiAlways = true,
            n => n.Template.Aggression = true,
            n => n.Template.NativeRoamingSourceWeaponPackId = null,
            n => n.Template.NativeRoamingSourceMainhandId = null,
            n => n.Template.NativeRoamingSourceMainhandId = 0,
            n => n.Template.EquipWeaponsId = 39,
            n => n.Template.Items = null!,
            n => n.Template.Items.Mainhand = 0,
            n => n.Template.NpcPostureSetId = 49,
            n => n.Template.NpcPostureSets = null!,
            n => n.Template.NpcPostureSets.Add(new NpcPosture { NpcPostureSetId = 0, AnimActionId = 0 }),
            n => n.Template.NpcPostureSets.Add(new NpcPosture { NpcPostureSetId = 0, AnimActionId = 75 }),
            n => n.Template.Skills = null!,
            n => n.Template.Skills.Add(default, [new NpcSkill()]),
            n => n.Template.Skills.Add(default, null!),
            n => n.Equipment.Items.Clear(),
            n => n.Equipment.Items[0].Slot = 14,
            n => n.Equipment.Items[0].Template.Id++,
            n => ((WeaponTemplate)n.Equipment.Items[0].Template).HoldableTemplate.Id++,
            n => ((WeaponTemplate)n.Equipment.Items[0].Template).HoldableTemplate.MinRange = 1,
            n => ((WeaponTemplate)n.Equipment.Items[0].Template).HoldableTemplate.MaxRange = 3
        ];
        foreach (var mutate in mutations)
        {
            var npc = QualifiedAbsentPosture(10584); mutate(npc);
            await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(npc)).IsFalse();
            await Assert.That(GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(npc)).IsFalse();
        }
        SkillManager.Instance.SetSkillForTest(new SkillTemplate { Id = 2, WeaponSlotForRangeId = 0 });
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedAbsentPosture(10584))).IsFalse();
        SkillManager.Instance.SetSkillForTest(new SkillTemplate { Id = 2, WeaponSlotForRangeId = 15 });
        SkillRowsLoaded.SetValue(NpcGameData.Instance, false);
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedAbsentPosture(10584))).IsFalse();
    }

    [Test]
    [Arguments(3597u)]
    [Arguments(10584u)]
    public async Task AbsentPostureAttackReadinessDoesNotRequirePrivateGameDisable(uint templateId)
    {
        var npc = QualifiedAbsentPosture(templateId);
        npc.IsInBattle = true;
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsTrue();
        await Assert.That(GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(npc)).IsFalse();
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
        npc.Template.NpcPostureSets.Add(new NpcPosture { NpcPostureSetId = 0, AnimActionId = 0 });
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsFalse();
        npc.Template.NpcPostureSets.Clear();
        npc.Template.Id++;
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsFalse();
    }

    [Test]
    public async Task MissingOrChangedNoPostureSourceNeverBecomesAbsence()
    {
        Action<Npc>[] mutations =
        [
            n => n.TemplateId = n.Template.Id = 11999,
            n => n.Template.Id++,
            n => n.ModelId = 11,
            n => n.Template.ModelId = 11,
            n => n.Template.NativeRoamingSourceFieldsKnown = false,
            n => n.Template.AiFileId = 13,
            n => n.Template.AiFileName = "roaming",
            n => n.Template.NpcAiClientParamId = null,
            n => n.Template.NpcAiParamId = 1,
            n => n.Template.Level = 49,
            n => n.Template.FactionId = (FactionsEnum)115,
            n => n.Template.BaseSkillId = 0,
            n => n.Template.BaseSkillStrafe = false,
            n => n.Template.BaseSkillDelay = BitConverter.UInt32BitsToSingle(0x80000000),
            n => n.Template.ActivateAiAlways = true,
            n => n.Template.Aggression = true,
            n => n.Template.NativeRoamingSourceWeaponPackId = null,
            n => n.Template.NativeRoamingSourceMainhandId = null,
            n => n.Template.NativeRoamingSourceMainhandId = 1830,
            n => n.Template.EquipWeaponsId = 0,
            n => n.Template.Items = null!,
            n => n.Template.Items.Mainhand = 1830,
            n => n.Template.NpcPostureSetId = 49,
            n => n.Template.NpcPostureSets = null!,
            n => n.Template.NpcPostureSets.Add(new NpcPosture { NpcPostureSetId = 0, AnimActionId = 0 }),
            n => n.Template.NpcPostureSets.Add(new NpcPosture { NpcPostureSetId = 0, AnimActionId = 75 }),
            n => n.Template.Skills = null!,
            n => n.Template.Skills.Add(default, [new NpcSkill()]),
            n => n.Template.Skills.Add(default, null!),
            n => n.Equipment.Items.Add(new Weapon { Slot = 15, Template = new WeaponTemplate
                { Id = 1830, HoldableTemplate = new Holdable { Id = 9, MinRange = 0, MaxRange = 4 } } })
        ];
        foreach (var mutate in mutations)
        {
            var npc = QualifiedAbsentPosture(); mutate(npc);
            await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(npc)).IsFalse();
            await Assert.That(GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(npc)).IsFalse();
        }
        var holdables = (Dictionary<uint, Holdable>)HoldableRows.GetValue(ItemManager.Instance)!;
        holdables[0].MaxRange = 4;
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedAbsentPosture())).IsFalse();
        holdables[0].MaxRange = 3;
        SkillManager.Instance.SetSkillForTest(new SkillTemplate { Id = 2, WeaponSlotForRangeId = 0 });
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedAbsentPosture())).IsFalse();
        SkillManager.Instance.SetSkillForTest(new SkillTemplate { Id = 2, WeaponSlotForRangeId = 15 });
        holdables.Clear();
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedAbsentPosture())).IsFalse();
        HoldableRows.SetValue(ItemManager.Instance, new Dictionary<uint, Holdable>
        {
            [0] = new Holdable { Id = 0, MinRange = 0, MaxRange = 3 }
        });
        SkillRowsLoaded.SetValue(NpcGameData.Instance, false);
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedAbsentPosture())).IsFalse();
    }

    [Test]
    [Arguments(3484u)]
    [Arguments(3529u)]
    [Arguments(7651u)]
    [Arguments(502u)]
    [Arguments(7669u)]
    public async Task SourceAdmissionRemainsExactForEachOriginalTemplate(uint templateId)
    {
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedPosture(templateId))).IsTrue();
        await Assert.That(GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(QualifiedPosture(templateId))).IsTrue();
        Action<Npc>[] mutations =
        [
            n => n.TemplateId = n.Template.Id = 999999,
            n => n.Template.Id++,
            n => n.Template.NativeRoamingSourceFieldsKnown = false,
            n => n.Template.AiFileId = 13,
            n => n.Template.NpcAiClientParamId = null,
            n => n.Template.NpcAiParamId = 1,
            n => n.Template.Level++,
            n => n.Template.FactionId = (FactionsEnum)999999,
            n => n.Template.NativeRoamingSourceWeaponPackId = null,
            n => n.Template.NativeRoamingSourceMainhandId = null,
            n => n.Template.EquipWeaponsId++,
            n => n.Template.NpcPostureSetId++,
            n => n.Template.NpcPostureSets[0].NpcPostureSetId++,
            n => n.Template.NpcPostureSets[0].AnimActionId++,
            n => n.Template.NpcPostureSets[0].StartTodTime = 1,
            n => n.Template.NpcPostureSets[0].TalkAnim = "unqualified",
            n => n.Template.NpcPostureSets.Add(n.Template.NpcPostureSets[0]),
            n => n.Template.Skills.Add(default, [new NpcSkill()]),
            n => n.Template.BaseSkillDelay = BitConverter.UInt32BitsToSingle(0x80000000),
            n => n.Template.ActivateAiAlways = true,
            n => n.Template.Aggression = true,
            n => n.Equipment.Items.Clear(),
            n => n.Equipment.Items[0].Template.Id++,
            n => ((WeaponTemplate)n.Equipment.Items[0].Template).HoldableTemplate.Id++,
            n => ((WeaponTemplate)n.Equipment.Items[0].Template).HoldableTemplate.MaxRange = 3
        ];
        foreach (var mutate in mutations)
        {
            var npc = QualifiedPosture(templateId);
            mutate(npc);
            await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(npc)).IsFalse();
        }
        SkillRowsLoaded.SetValue(NpcGameData.Instance, false);
        await Assert.That(GoSceneHoldPositionTemplateGuard.Matches(QualifiedPosture(templateId))).IsFalse();
    }

    [Test]
    [Arguments(3484u)]
    [Arguments(3529u)]
    [Arguments(7651u)]
    [Arguments(502u)]
    [Arguments(7669u)]
    public async Task RawDamageBattleFlagDoesNotGrantAttackWithIdlePostureStillActive(uint templateId)
    {
        var npc = new Npc { TemplateId = templateId };
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsFalse();
        npc.IsInBattle = true;
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsFalse();
        npc.GameDefaultPostureActiveLab = false;
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsTrue();
    }

    [Test]
    [Arguments(false, "dfec2e375e1a8d3f57b5d3f78a97d8b338e9be46b73ba10af99bdab7ddde5f0a")]
    [Arguments(true, "970b7a29666e86cefa299a52ad5ca09b954fa710d839aaa7bc4ed321f8091d7b")]
    public async Task PostureIntentMatchesIndependentGoGoldenAndKeepsH5Closed(bool enabled, string golden)
    {
        var ticket = new GoZoneActionTicket(129, 0, 7, 7, 7, 129, 7, 19, 1, 9, 77);
        var life = new GoWorldThreatLife(1, 257, GoActorKind.Npc, GoActorDigest.Hash(Encoding.UTF8.GetBytes("birth")));
        var r = new GoZoneActionRequest(GoZoneActionKind.DefaultPosture, ticket, 1, life, 3,
            GoActorDigest.Hash(Encoding.UTF8.GetBytes("baseline")), default, 0) { DefaultPostureEnabled = enabled };
        var body = GoSceneActionProtocolWire.EncodeRequest(r);
        await Assert.That(Convert.ToHexStringLower(SHA256.HashData(body))).IsEqualTo(golden);
        await Assert.That(GoSceneActionProtocolWire.DecodeRequest(body)).IsEqualTo(r);
        await Assert.That(() => GoZoneActionProtocolWire.EncodeRequest(r)).Throws<GoActorProtocolException>();
        await Assert.That(() => GoZoneActionProtocolWire.DecodeRequest(body)).Throws<GoActorProtocolException>();
        foreach (var status in new[] { GoZoneActionStatus.Applied, GoZoneActionStatus.NoChange, GoZoneActionStatus.RejectedBeforeCommit })
        {
            var effect = status == GoZoneActionStatus.Applied ? GoZoneActionEffects.PostureCommitted : GoZoneActionEffects.None;
            var a = new GoZoneActionAck(r.Kind, ticket, r.Sequence, life, GoActorDigest.Hash(body), 3, r.BaselineDigest, status, effect, default, 0, 0, 0);
            var ack = GoSceneActionProtocolWire.EncodeAck(a);
            await Assert.That(GoSceneActionProtocolWire.DecodeAck(ack)).IsEqualTo(a);
            await Assert.That(() => GoZoneActionProtocolWire.DecodeAck(ack)).Throws<GoActorProtocolException>();
            ack[202] = (byte)GoZoneActionEffects.SkillAccepted;
            await Assert.That(() => GoSceneActionProtocolWire.DecodeAck(ack)).Throws<GoActorProtocolException>();
        }
        foreach (var offset in new[] { 172, 177, 215 })
        {
            var bad = body.ToArray(); bad[offset] = 1;
            await Assert.That(() => GoSceneActionProtocolWire.DecodeRequest(bad)).Throws<GoActorProtocolException>();
        }
        var badFlag = body.ToArray(); badFlag[176] = 2;
        await Assert.That(() => GoSceneActionProtocolWire.DecodeRequest(badFlag)).Throws<GoActorProtocolException>();
        var oldEnvelope = body.ToArray(); "AA10ZSR1"u8.CopyTo(oldEnvelope);
        await Assert.That(() => GoSceneActionProtocolWire.DecodeRequest(oldEnvelope)).Throws<GoActorProtocolException>();
    }
}
