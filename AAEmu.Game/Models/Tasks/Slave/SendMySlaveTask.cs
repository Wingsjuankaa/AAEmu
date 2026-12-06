using AAEmu.Game.Models.Game.World;

namespace AAEmu.Game.Models.Tasks.Slave;

public class SendMySlaveTask(WorldInstance world) : Task
{
    public override void Execute()
    {
        if (world.IsDisposed)
            return;
        world.SlaveManager.SendMySlavePacketToAllOwners();
    }
}
