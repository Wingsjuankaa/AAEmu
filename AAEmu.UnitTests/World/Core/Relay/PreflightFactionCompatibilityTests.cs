using AAEmu.Game.Models.Game.Faction;
using AAEmu.Game.Models.StaticValues;

namespace AAEmu.UnitTests.World.Core.Relay;

public class PreflightFactionCompatibilityTests
{
    [Test]
    [Arguments(1u,0u,109u,149u,false)] // Original502 and canonical Hariharan.
    [Arguments(109u,149u,1u,0u,false)]
    [Arguments(2u,0u,109u,149u,false)]
    [Arguments(3u,0u,109u,149u,true)]
    [Arguments(3u,0u,1u,0u,false)] // One hostile direction is insufficient.
    [Arguments(101u,148u,103u,148u,false)]
    [Arguments(115u,0u,109u,149u,null)] // Original3484 needs actual diplomacy/live state.
    [Arguments(101u,148u,109u,149u,null)]
    public async Task OriginalGetterRejectsKnownIncompatibleRootsAndLeavesOtherDiplomacyUnknown(uint id,uint mother,uint playerId,uint playerMother,bool? expected)
    {
        var npc=new SystemFaction{Id=(FactionsEnum)id,MotherId=(FactionsEnum)mother};
        var player=new SystemFaction{Id=(FactionsEnum)playerId,MotherId=(FactionsEnum)playerMother};
        await Assert.That(PreflightFactionCompatibility.OriginalRootMutualAttack(npc,player)).IsEqualTo(expected);
    }
}
