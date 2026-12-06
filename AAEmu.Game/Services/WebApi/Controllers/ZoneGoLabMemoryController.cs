using NetCoreServer;

namespace AAEmu.Game.Services.WebApi.Controllers;

/// <summary>Explicit collection check for an empty, opt-in private instance lab.</summary>
internal sealed class ZoneGoLabMemoryController : BaseController
{
    [WebApiPost("^/api/world/zonego-lab-retired$")]
    public HttpResponse CollectRetired(HttpRequest request)
    {
        if (Environment.GetEnvironmentVariable("AAEMU_ZONEGO_LAB_INSTANCES") != "1" ||
            WorldIntegration.CollectZoneGoLabRetired == null)
            return BadRequestJson(new { Error = "Private ZoneGo instance lab is disabled." });
        var result = WorldIntegration.CollectZoneGoLabRetired();
        return result.Success ? OkJson(result) : BadRequestJson(result);
    }
}
