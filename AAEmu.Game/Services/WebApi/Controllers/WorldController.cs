using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Services.WebApi.Models;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Network.Connections;
using NetCoreServer;

namespace AAEmu.Game.Services.WebApi.Controllers;

/// <summary>
/// Character controller for the WebApi
/// </summary>6
internal class WorldController : BaseController
{
    [WebApiGet("/api/world/logged-characters")]
    public HttpResponse GetCharacter(HttpRequest request)
    {
        var loggedCharacters = WorldManager.Instance.GetAllCharacters()
            .Select(x => new CharacterModel(x.Id, x.Name, x.Level, x.Created, x.IsOnline));
        return OkJson(loggedCharacters);
    }

    [WebApiGet("/api/world/zone-manager-status")]
    public HttpResponse GetZoneManagerStatus(HttpRequest request)
    {
        var players = WorldManager.Instance.GetAllCharacters()
            .Where(character => character.IsOnline)
            .Select(character =>
            {
                var zoneKey = character.Transform?.ZoneId ?? 0;
                var zone = ZoneManager.Instance.GetZoneByKey(zoneKey);
                // World position drives the Zone Manager's proximity pre-start: a zone is brought
                // up while the nearest player is still short of its border, not on arrival.
                var position = character.Transform?.World.Position ?? default;
                return new WorldPlayerStatusModel(
                    character.Id,
                    character.ObjId,
                    character.Name,
                    character.Level,
                    zoneKey,
                    zone?.Name ?? "Unknown",
                    character.Transform?.InstanceId ?? 0,
                    position.X,
                    position.Y);
            })
            .OrderBy(character => character.Name)
            .ToArray();

        var zones = WorldIntegration.GetZoneConnectionStatus?.Invoke() ?? [];
        var loginReservations = GameConnectionTable.Instance.GetConnections()
            .Where(connection => connection.State == GameState.Lobby)
            .SelectMany(connection => connection.Characters.Values)
            .Where(character => character.Transform?.ZoneId > 0)
            .Select(character =>
            {
                var zoneKey = character.Transform.ZoneId;
                return new WorldLoginReservationModel(
                    character.Id,
                    character.Name,
                    zoneKey,
                    ZoneManager.Instance.GetZoneByKey(zoneKey)?.Name ?? "Unknown");
            })
            .DistinctBy(reservation => reservation.CharacterId)
            .OrderBy(reservation => reservation.CharacterName)
            .ToArray();
        return OkJson(new WorldStatusModel(
            DateTime.UtcNow,
            Program.UpTime,
            players.Length,
            players,
            loginReservations,
            zones));
    }

    [WebApiGet("/api/world/zone-units")]
    public HttpResponse GetZoneUnits(HttpRequest request)
    {
        var query = ParseQueryString(request.Url);
        if (!uint.TryParse(query.Get("zone_id"), out var zoneId) || zoneId == 0 ||
            !uint.TryParse(query.Get("instance_id"), out var instanceId) ||
            !int.TryParse(query.Get("limit"), out var limit) || limit is < 1 or > 1024)
            return BadRequestJson(new { Error = "Require zone_id > 0, instance_id >= 0 and limit 1..1024." });

        return OkJson(new
        {
            ServerTimeUtc = DateTime.UtcNow,
            ZoneId = zoneId,
            InstanceId = instanceId,
            TotalMirroredNpcs = WorldManager.Instance.GetWorlds()
                .Sum(world => world.GetAllNpcs().Count(npc => npc.IsZoneMirror)),
            Units = WorldIntegration.GetZoneUnitStatus?.Invoke(zoneId, instanceId, limit) ?? []
        });
    }

    [WebApiGet("/api/world/chat-events")]
    public HttpResponse GetChatEvents(HttpRequest request)
    {
        var query = ParseQueryString(request.Url);
        _ = long.TryParse(query.Get("afterId"), out var afterId);
        var limit = int.TryParse(query.Get("limit"), out var requestedLimit) ? requestedLimit : 200;
        return OkJson(ChatEventJournal.ReadAfter(Math.Max(0, afterId), limit));
    }

    [WebApiGet("^/api/world/zonego-lab-instances$")]
    public HttpResponse GetZoneGoLabInstances(HttpRequest request) => ZoneGoLabInstances("list", 0);

    [WebApiPost("^/api/world/zonego-lab-instances(?:\\?.*)?$")]
    public HttpResponse ChangeZoneGoLabInstances(HttpRequest request)
    {
        var query = ParseQueryString(request.Url);
        var action = query.Get("action");
        var id = query.Get("instance_id");
        if (action != "create" && action != "delete" ||
            action == "delete" && (!uint.TryParse(id, out _) || id == "0") ||
            action == "create" && id != null)
            return BadRequestJson(new { Error = "Require create, or delete with an owned instance_id." });
        return ZoneGoLabInstances(action, id == null ? 0 : uint.Parse(id));
    }

    private static HttpResponse ZoneGoLabInstances(string action, uint instanceId)
    {
        if (Environment.GetEnvironmentVariable("AAEMU_ZONEGO_LAB_INSTANCES") != "1" ||
            WorldIntegration.ManageZoneGoLabInstances == null)
            return JsonResponse(System.Net.HttpStatusCode.Forbidden, new { Error = "Private ZoneGo instance lab is disabled." });
        var result = WorldIntegration.ManageZoneGoLabInstances(action, instanceId);
        return result.Success ? OkJson(result) : BadRequestJson(result);
    }
}
