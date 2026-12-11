#nullable enable
using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using System.Text.Json;
using AAEmu.Game.Models;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Faction;
using AAEmu.Game.Models.StaticValues;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.World.Models;

static partial class ApplicationBootstrap
{
    private static int OriginalHoldInitialSlots() => 3+(File.Exists("/hold-population-route.json")?2:0)+(File.Exists("/hold-no-posture-route.json")?1:0)+OriginalHoldPriestSpawners().Length+OriginalHoldDefinedFistSpawns().Count(s=>s.Owner==179);

    private static (uint Owner,uint Spawner,uint Template)[] OriginalHoldDefinedFistSpawns()
    {
        const string path="/hold-defined-fist3-qualification.json";
        if(!File.Exists(path))return [];
        using var document=JsonDocument.Parse(File.ReadAllBytes(path));
        return document.RootElement.GetProperty("Groups").EnumerateArray().SelectMany(g=>{
            var owner=g.TryGetProperty("OwnerZoneID",out var value)?value.GetUInt32():179u;
            return g.GetProperty("Spawns").EnumerateArray().Select(s=>(owner,s.GetProperty("spawner_id").GetUInt32(),s.GetProperty("template_id").GetUInt32()));
        }).ToArray();
    }

    private static uint[] OriginalHoldPriestSpawners()
    {
        if(!File.Exists("/hold-priest-route.json"))return [];
        if(!File.Exists("/hold-priest-population-route.json"))return [4846u];
        using var document=JsonDocument.Parse(File.ReadAllBytes("/hold-priest-population-route.json"));
        var ids=document.RootElement.GetProperty("qualified").EnumerateArray().Select(x=>x.GetProperty("Spawn").GetProperty("spawner_id").GetUInt32()).ToArray();
        if(!ids.SequenceEqual(new uint[]{4846,41199,41198,167879}))throw new InvalidDataException("qualified original502 population differs from its source witness");
        return ids;
    }

    // Same Tool, runtime parser and canonical acquisition validator. This path
    // never invokes Program.Main, a World factory, a Character factory or MySQL.
    internal static async Task<bool> RunPreflightAsync(string output,Action<bool,string> check)
    {
        Directory.CreateDirectory(output);
        var clock=Stopwatch.StartNew();
        var phases=new Dictionary<string,double>();
        var facts=new Dictionary<string,object?>{["passed"]=false,["preflight_only"]=true,
            ["World_started"]=false,["MySQL_started"]=false,["simulated_actors"]=0,
            ["live_state_validation_still_required"]=true};
        try
        {
            using var worldConfig=JsonDocument.Parse(File.ReadAllBytes("/out/application-inputs/world-local.json"));
            using var gameConfig=JsonDocument.Parse(File.ReadAllBytes("/out/application-inputs/game-local.json"));
            var config=JsonSerializer.Deserialize<GoZoneBackendHostConfig>(worldConfig.RootElement.GetProperty("GoZones").GetRawText())
                ?? throw new InvalidDataException("Missing actual Go host configuration");
            var plans=config.ReadPlans(); // Original strict mapping/hash/limits parser, no host constructed.
            if(SelfAreaSoloPopulationEnabled)facts["self_area_host_plan_controls"]=ValidateHostPlanControls(check);
            var phase=Stopwatch.StartNew();
            using var process=new Process{StartInfo=new ProcessStartInfo(config.WorkerExecutable){
                RedirectStandardOutput=true,RedirectStandardError=true,UseShellExecute=false,CreateNoWindow=true}};
            process.StartInfo.ArgumentList.Add("--lab-preflight-runtime");
            process.StartInfo.ArgumentList.Add(config.RuntimeConfigPath);
            check(process.Start(),"original Go preflight validator starts");
            var stdout=process.StandardOutput.ReadToEndAsync();var stderr=process.StandardError.ReadToEndAsync();
            try{await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(20)).ConfigureAwait(false);}
            finally{if(!process.HasExited){process.Kill(entireProcessTree:true);await process.WaitForExitAsync().ConfigureAwait(false);}}
            var text=await stdout.ConfigureAwait(false);var error=await stderr.ConfigureAwait(false);
            check(text.Length<=256*1024&&error.Length<=16*1024,"bounded Go preflight output");
            check(process.ExitCode==0,"original Go runtime preflight: "+error);
            using var prepared=JsonDocument.Parse(text);var go=prepared.RootElement;
            check(go.GetProperty("preflight_only").GetBoolean()&&go.GetProperty("network_connections").GetInt32()==0&&
                go.GetProperty("simulated_actors").GetInt32()==0&&go.GetProperty("owners").GetInt32()==plans.Count,
                "original runtime source preparation returns without transports or actors");
            facts["Go_runtime_preflight"]=go.Clone();phases["runtime_sources"]=phase.Elapsed.TotalSeconds;phase.Restart();
            var focus=Environment.GetEnvironmentVariable("AAEMU_ZONEGO_FOCUS_SCENARIO");
            var armedNone=File.Exists("/hold-armed-no-posture-route.json");
            var crossarm=File.Exists("/hold-crossarm-route.json");
            var crossarmPopulation=File.Exists("/hold-crossarm-population-route.json");
            var armedPopulation=File.Exists("/hold-armed-no-posture-population-route.json");
            var crossarmLifecycle=crossarm&&focus=="hold-lifecycle";
            var populationSources=focus=="hold-position"||crossarmLifecycle;
            var otherInitialSlots=armedPopulation?6:crossarmPopulation?4:crossarm?3:2;
            facts["Tool_transcript_byte_limit"]=HostedWorkerView.TranscriptByteLimit();
            if(crossarm)check(HostedWorkerView.TranscriptByteLimit()==64L*1024*1024,"joint two-cohort trace has its bounded64MiB observer profile before World startup");
            var combinedHold=armedNone&&File.Exists("/hold-population-route.json")&&File.Exists("/hold-no-posture-route.json");
            if(focus is "hold-position" or "hold-lifecycle")
            {
                var primary=plans.Single(p=>p.Mapping.SpatialZoneId==179);
                var population=File.Exists("/hold-population-route.json");
                var noPosture=File.Exists("/hold-no-posture-route.json");
                var priest=File.Exists("/hold-priest-route.json");
                var slots=OriginalHoldInitialSlots();
                var definedFist=OriginalHoldDefinedFistSpawns().Where(s=>s.Owner==179).ToArray();
                for(var i=0;i<definedFist.Length;i++){
                    var descriptor=primary.InitialNpcSpawns[slots-definedFist.Length+i];
                    check(descriptor.SpawnerId==definedFist[i].Spawner&&descriptor.TemplateId==definedFist[i].Template,
                        "defined-posture fist population retains each qualified original descriptor");
                }
                if(priest)check(populationSources&&population&&noPosture&&armedNone&&primary.InitialNpcSpawns[6].SpawnerId==4846&&primary.InitialNpcSpawns[6].TemplateId==502,
                    "priest population retains original502/4846 with all prior source controls");
                check(primary.InitialNpcSlots==slots&&primary.InitialNpcSpawns.Count==slots&&
                    primary.InitialNpcSpawns.Count(s=>s.SpawnerId==4795&&s.TemplateId==3484)==1,
                    "hold-position producer/consumer agree on distinct original initial179 slots");
                if(population)check(populationSources&&primary.InitialNpcSpawns[3].SpawnerId==15755&&primary.InitialNpcSpawns[3].TemplateId==3529&&
                    primary.InitialNpcSpawns[4].SpawnerId==15821&&primary.InitialNpcSpawns[4].TemplateId==7651&&
                    Enumerable.Range(0,slots).All(i=>!primary.IsDeathRespawnSlot(i)),"extra hold slots retain original identities and no unqualified death population");
                var noPostureSlot=population?5:3;
                if(noPosture)check(populationSources&&primary.InitialNpcSpawns[noPostureSlot].SpawnerId==4859&&primary.InitialNpcSpawns[noPostureSlot].TemplateId==3597&&
                    Enumerable.Range(0,slots).All(i=>!primary.IsDeathRespawnSlot(i)),"no-posture3597 preserves the exact source slot without unqualified death population");
                if(armedNone){var other=plans.Single(p=>p.Mapping.SpatialZoneId==142);
                    check((focus is "hold-position" or "hold-lifecycle")&&((!population&&!noPosture)||(populationSources&&population&&noPosture))&&other.InitialNpcSlots==otherInitialSlots&&other.InitialNpcSpawns.Count==otherInitialSlots&&
                        other.InitialNpcSpawns[1].SpawnerId==66016&&other.InitialNpcSpawns[1].TemplateId==10584&&
                        Enumerable.Range(0,otherInitialSlots).All(i=>other.IsDeathRespawnSlot(i)==(focus=="hold-lifecycle"&&i==(crossarm?2:1))),"armed None selects its exact original142 slot and source lifecycle control");
                    check(Enumerable.Range(0,primary.InitialNpcSlots).All(i=>!primary.IsDeathRespawnSlot(i)),"armed None lifecycle does not enable an unrelated179 slot");}
                if(crossarm){var other=plans.Single(p=>p.Mapping.SpatialZoneId==142);
                    check(populationSources&&combinedHold&&other.InitialNpcSpawns[2].SpawnerId==32643&&other.InitialNpcSpawns[2].TemplateId==7669&&other.IsDeathRespawnSlot(2)==crossarmLifecycle,
                        "original7669 shares142 and only its exact32643 slot selects the original lifecycle");}
                if(crossarmPopulation){var other=plans.Single(p=>p.Mapping.SpatialZoneId==142);
                    check(crossarm&&other.InitialNpcSlots==otherInitialSlots&&other.InitialNpcSpawns[3].SpawnerId==32641&&other.InitialNpcSpawns[3].TemplateId==7669&&!other.IsDeathRespawnSlot(3),"additional original7669 keeps a distinct exact slot without unproven lifecycle");}
                if(armedPopulation){var other=plans.Single(p=>p.Mapping.SpatialZoneId==142);
                    check(focus=="hold-position"&&crossarmPopulation&&other.InitialNpcSlots==6&&other.InitialNpcSpawns[4].SpawnerId==66020&&other.InitialNpcSpawns[4].TemplateId==10584&&
                        other.InitialNpcSpawns[5].SpawnerId==66018&&other.InitialNpcSpawns[5].TemplateId==10584&&Enumerable.Range(0,6).All(i=>!other.IsDeathRespawnSlot(i)),"additional original10584 lives keep their exact slots without inherited lifecycle");}
                if(focus=="hold-lifecycle"&&!armedNone)check(Enumerable.Range(0,primary.InitialNpcSlots).All(i=>primary.IsDeathRespawnSlot(i)==(i==2)),
                    "AI15 lifecycle enables population only for its exact original3484 slot");
            }
            if(focus=="hold-position"&&File.Exists("/solo-roaming-inputs.json")){
                check(plans.Single(p=>p.Mapping.SpatialZoneId==179).InitialNpcSlots==10+OriginalHoldDefinedFistSpawns().Count(s=>s.Owner==179)&&plans.Single(p=>p.Mapping.SpatialZoneId==142).InitialNpcSlots==6&&
                    plans.Single(p=>p.Mapping.SpatialZoneId==149).InitialNpcSlots==2,
                    "combined population retains its exact configured slots across179/142/149; no live actors claimed");
            }
            foreach(var group in OriginalHoldDefinedFistSpawns().Where(s=>s.Owner!=179).GroupBy(s=>s.Owner)){
                var plan=plans.Single(p=>p.Mapping.SpatialZoneId==group.Key);var descriptors=group.ToArray();
                check(plan.InitialNpcSlots==descriptors.Length&&plan.InitialNpcSpawns.Count==descriptors.Length,"extra original owner has only its qualified point slots");
                for(var i=0;i<descriptors.Length;i++)check(plan.InitialNpcSpawns[i].SpawnerId==descriptors[i].Spawner&&plan.InitialNpcSpawns[i].TemplateId==descriptors[i].Template&&!plan.IsDeathRespawnSlot(i),"extra owner source identity and lifecycle remain exact");
            }
            var rows=new List<object>();
            foreach(var source in go.GetProperty("sources").EnumerateArray())
            {
                var template=source.GetProperty("template_id").GetUInt32();
                var owner=source.GetProperty("owner_zone_id").GetUInt32();
                var spawner=source.GetProperty("spawner_id").GetUInt32();
                if(OriginalHoldDefinedFistSpawns().Any(s=>s.Owner==owner&&s.Spawner==spawner&&s.Template==template))
                    rows.Add(new{owner,spawner,template,character_session_planned=false,metadata=ReadPreflightMetadata(template,owner,
                        source.GetProperty("basic_skill_id").GetUInt32(),source.GetProperty("basic_max_range").GetSingle(),check)});
                check(plans.Any(p=>p.Mapping.SpatialZoneId==owner&&p.InitialNpcSpawns.Any(s=>s.SpawnerId==spawner&&s.TemplateId==template)),
                    "Go-prepared source identifies an exact original host descriptor");
                if((focus is "roaming-lifecycle" or "reactive-roaming" or "aggro-two-players") && template!=3497)continue;
                if(focus=="other-roaming"&&GroundSoloRoamingEnabled&&template==3475&&File.Exists("/solo-population-inputs.json")){
                    rows.Add(new{owner,spawner,template,character_session_planned=false,metadata=ReadPreflightMetadata(template,owner,
                        source.GetProperty("basic_skill_id").GetUInt32(),source.GetProperty("basic_max_range").GetSingle(),check)});continue;}
                if(focus=="other-roaming"&&template is not (1599 or 3626 or 551 or 7648))continue;
                if(focus=="aggressive-roaming"&&template!=1598)continue;
                if(crossarmLifecycle&&template!=7669){
                    rows.Add(new{owner,spawner,template,character_session_planned=false,metadata=ReadPreflightMetadata(template,owner,
                        source.GetProperty("basic_skill_id").GetUInt32(),source.GetProperty("basic_max_range").GetSingle(),check)});continue;}
                if((focus is "hold-position" or "hold-lifecycle")&&armedNone&&!combinedHold&&template!=10584)continue;
                if((focus is "hold-position" or "hold-lifecycle")&&(!armedNone||combinedHold)&&template!=3484&&(!crossarm||template!=7669)){
                    if(File.Exists("/hold-population-route.json")&&template is 3529 or 7651)
                        rows.Add(new{owner,spawner,template,character_session_planned=false,metadata=ReadPreflightMetadata(template,owner,
                            source.GetProperty("basic_skill_id").GetUInt32(),source.GetProperty("basic_max_range").GetSingle(),check)});
                    if((File.Exists("/hold-no-posture-route.json")&&template==3597)||(combinedHold&&template==10584)||(File.Exists("/hold-priest-route.json")&&template==502))
                        rows.Add(new{owner,spawner,template,character_session_planned=false,metadata=ReadPreflightMetadata(template,owner,
                            source.GetProperty("basic_skill_id").GetUInt32(),source.GetProperty("basic_max_range").GetSingle(),check)});
                    if(File.Exists("/solo-roaming-inputs.json")&&owner==149&&template is 1598 or 1599)
                        rows.Add(new{owner,spawner,template,character_session_planned=false,metadata=ReadPreflightMetadata(template,owner,
                            source.GetProperty("basic_skill_id").GetUInt32(),source.GetProperty("basic_max_range").GetSingle(),check)});
                    continue;
                }
                if(crossarmPopulation&&template==7669&&spawner==32641){
                    rows.Add(new{owner,spawner,template,character_session_planned=false,metadata=ReadPreflightMetadata(template,owner,
                        source.GetProperty("basic_skill_id").GetUInt32(),source.GetProperty("basic_max_range").GetSingle(),check)});continue;}
                var level=template==7648?(byte)3:template==1598?(byte)28:template==551?(byte)27:template==1599?CanonicalCharacterSession.OtherArmedRoamingLevel:
                    template==3484?(byte)5:(template is 10584 or 7669)?(byte)7:focus=="roaming-lifecycle"?CanonicalCharacterSession.RoamingLifecycleLevel:CanonicalCharacterSession.BaseProbeLevel;
                level=CanonicalCharacterSession.ResolveRequestedLevel(level);
                var acquisition=CanonicalCharacterSession.ReadAcquisitionSource(template,level,check,"/original");
                var metadata=ReadPreflightMetadata(template,owner,source.GetProperty("basic_skill_id").GetUInt32(),
                    source.GetProperty("basic_max_range").GetSingle(),check,ordinaryCombatPlanned:true);
                rows.Add(new{owner,spawner,template,requested_character_level=level,acquisition=acquisition.Source,metadata});
            }
            check(rows.Count>0,"selected focus has original canonical character source data");
            facts["characters"]=rows;phases["character_sources"]=phase.Elapsed.TotalSeconds;phase.Restart();
            var ports=new List<(string Role,string Host,int Port)>{("normal","127.0.0.1",config.NormalListenPort),("actor","127.0.0.1",config.ActorListenPort)};
            void AddPort(string role,JsonElement value)=>ports.Add((role,value.GetProperty("Host").GetString()!,value.GetProperty("Port").GetInt32()));
            AddPort("zone",worldConfig.RootElement.GetProperty("ZoneNetwork"));
            AddPort("game",gameConfig.RootElement.GetProperty("Network"));
            AddPort("stream",gameConfig.RootElement.GetProperty("StreamNetwork"));
            var publicGame=worldConfig.RootElement.GetProperty("PublicNetwork");
            check(publicGame.GetProperty("Host").GetString()==ports[3].Host&&publicGame.GetProperty("Port").GetInt32()==ports[3].Port,
                "World public endpoint aliases the same in-process Game listener");
            var seen=new HashSet<IPEndPoint>();
            foreach(var port in ports)
            {
                check(IPAddress.TryParse(port.Host,out var ip)&&IPAddress.IsLoopback(ip)&&port.Port is >=1024 and <=65535,
                    "isolated original listener uses an explicit loopback endpoint");
                check(seen.Add(new(ip!,port.Port)),"conflicting original listener roles: "+port.Role);
                var listener=new TcpListener(ip!,port.Port);
                try{listener.Start();}finally{listener.Stop();}
            }
            phases["port_probes"]=phase.Elapsed.TotalSeconds;
            facts["ports"]=ports.Select(p=>new{p.Role,p.Host,p.Port}).ToArray();facts["focus_scenario"]=focus;
            facts["passed"]=true;
        }
        catch(Exception error){facts["error"]=error.ToString();}
        finally
        {
            phases["total"]=clock.Elapsed.TotalSeconds;facts["phase_seconds"]=phases;
            File.WriteAllText(Path.Combine(output,"preflight.json"),JsonSerializer.Serialize(facts,Json));
        }
        return facts["passed"] is true;
    }

    static object ReadPreflightMetadata(uint template,uint owner,uint basic,float profileRange,Action<bool,string> check,bool ordinaryCombatPlanned=false)
    {
        using var sql=AAEmu.Game.Utils.DB.SQLite.CreateConnection("/original");
        using var command=sql.CreateCommand();
        command.CommandText="SELECT n.faction_id,n.equip_weapons_id,p.id AS pack_id,p.mainhand_id,w.item_id,h.id AS holdable_id,h.min_range,h.max_range "+
            "FROM npcs n LEFT JOIN equip_pack_weapons p ON p.id=n.equip_weapons_id AND n.equip_weapons_id>0 "+
            "LEFT JOIN item_weapons w ON w.item_id=p.mainhand_id AND p.mainhand_id>0 LEFT JOIN holdables h ON h.id=w.holdable_id WHERE n.id=@npc";
        command.Parameters.AddWithValue("@npc",template);
        uint faction,pack;object? weapon=null;var emptyMainhand=false;
        using(var row=command.ExecuteReader())
        {
            check(row.Read(),"original NPC equipment source exists");
            faction=Convert.ToUInt32(row["faction_id"]);pack=Convert.ToUInt32(row["equip_weapons_id"]);
            if(pack>0)
            {
                check(!row.IsDBNull(2)&&Convert.ToUInt32(row["pack_id"])==pack,"positive original weapon pack is resolved");
                var mainhand=Convert.ToUInt32(row["mainhand_id"]);
                if(basic!=0 && mainhand==0)
                {
                    check((template is 551 or 3597 || (template==7648 || template==3475 && File.Exists("/solo-population-inputs.json")) && GroundSoloRoamingEnabled || OriginalHoldDefinedFistSpawns().Any(s=>s.Template==template)) &&
                        profileRange==3 && row.IsDBNull(4) && row.IsDBNull(5),
                        "only source-qualified original explicit empty mainhand uses the Basic3 source band");
                    emptyMainhand=true;
                }
                else if(basic!=0)
                {
                    check(mainhand>0&&!row.IsDBNull(4)&&!row.IsDBNull(5)&&Convert.ToUInt32(row["item_id"])==mainhand,
                        "combat profile has its original explicit mainhand/holdable, not a fist fallback");
                    var min=Convert.ToSingle(row["min_range"]);var max=Convert.ToSingle(row["max_range"]);
                    check(float.IsFinite(min)&&float.IsFinite(max)&&min==0&&max==profileRange,"source weapon matches the already validated runtime profile band");
                    weapon=new{mainhand,holdable=Convert.ToUInt32(row["holdable_id"]),min,max};
                }
            }
            else check(basic==0,"no weapon pack cannot become permission for this armed combat profile");
            check(!row.Read(),"equipment joins are unambiguous");
        }
        if(emptyMainhand)
        {
            command.Parameters.Clear();command.CommandText="SELECT id,min_range,max_range FROM holdables WHERE id=0";
            using var row=command.ExecuteReader();
            check(row.Read() && Convert.ToUInt32(row[0])==0 && Convert.ToSingle(row[1])==0 && Convert.ToSingle(row[2])==profileRange,
                "original fist source agrees with qualified runtime Basic3 profile");
            check(!row.Read(),"unique original fist definition");
            weapon=new{mainhand=0u,holdable=0u,min=0f,max=profileRange,explicit_empty_original_pack=true};
        }
        command.Parameters.Clear();
        command.CommandText="SELECT model_id,faction_id FROM characters WHERE char_race_id=@race AND char_gender_id=@gender";
        command.Parameters.AddWithValue("@race",(byte)Race.Hariharan);command.Parameters.AddWithValue("@gender",(byte)Gender.Male);
        uint playerModel,playerFaction;
        using(var row=command.ExecuteReader()){check(row.Read(),"original canonical race/gender template exists");playerModel=Convert.ToUInt32(row["model_id"]);playerFaction=Convert.ToUInt32(row["faction_id"]);check(!row.Read(),"unique canonical template");}
        command.Parameters.Clear();command.CommandText="SELECT newbie_weapon_pack_id,newbie_cloth_pack_id FROM character_equip_packs WHERE id=@ability";
        command.Parameters.AddWithValue("@ability",(byte)AbilityType.Fight);
        uint characterWeapon,characterCloth;
        using(var row=command.ExecuteReader()){check(row.Read(),"original Fight equipment recipe exists");characterWeapon=Convert.ToUInt32(row[0]);characterCloth=Convert.ToUInt32(row[1]);check(!row.Read(),"unique original Fight recipe");}
        foreach(var pair in new[]{(Table:"equip_pack_weapons",Id:characterWeapon),(Table:"equip_pack_cloths",Id:characterCloth)})
            if(pair.Id>0){command.Parameters.Clear();command.CommandText="SELECT COUNT(*) FROM "+pair.Table+" WHERE id=@id";command.Parameters.AddWithValue("@id",pair.Id);check(Convert.ToInt32(command.ExecuteScalar())==1,"original Character equipment pack reference exists");}
        var factionSources=new Dictionary<uint,SystemFaction>();
        foreach(var id in new[]{faction,playerFaction}.Distinct()){
            command.Parameters.Clear();command.CommandText="SELECT id,mother_id FROM system_factions WHERE id=@id";command.Parameters.AddWithValue("@id",id);
            using var row=command.ExecuteReader();check(row.Read(),"original NPC/Player faction reference exists");
            factionSources[id]=new SystemFaction{Id=(FactionsEnum)Convert.ToUInt32(row["id"]),MotherId=(FactionsEnum)Convert.ToUInt32(row["mother_id"])};
            check(!row.Read(),"original faction source is unique");
        }
        var rootMutualAttack=PreflightFactionCompatibility.OriginalRootMutualAttack(factionSources[faction],factionSources[playerFaction]);
        if(ordinaryCombatPlanned)check(rootMutualAttack is not false,"original source root factions forbid this ordinary canonical combat; preserve source faction instead of starting World/MySQL");
        command.Parameters.Clear();command.CommandText="SELECT faction_id FROM zones WHERE zone_key=@zone";command.Parameters.AddWithValue("@zone",owner);
        uint zoneFaction;using(var row=command.ExecuteReader()){check(row.Read(),"original spatial zone key exists");zoneFaction=Convert.ToUInt32(row[0]);check(!row.Read(),"unique original spatial zone key");}
        if(basic!=0){command.Parameters.Clear();command.CommandText="SELECT weapon_slot_for_range_id FROM skills WHERE id=@skill";command.Parameters.AddWithValue("@skill",basic);using var row=command.ExecuteReader();check(row.Read()&&Convert.ToInt32(row[0])==15&&!row.Read(),"original combat skill uses the qualified mainhand slot");}
        return new{faction,pack,weapon,playerModel,playerFaction,zoneFaction,characterWeapon,characterCloth,
            ordinaryCombatPlanned,root_faction_mutual_attack_source=rootMutualAttack,root_faction_unknown_requires_live_validation=rootMutualAttack==null,
            live_equipment_and_faction_permission_still_required=true};
    }
}
