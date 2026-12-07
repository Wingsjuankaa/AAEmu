# Owner único de Zone y nacimientos correlacionados (laboratorio)

Este módulo semántico conecta bootstrap normal y vidas H4 sin red, scheduler, movimiento o ingreso de jugadores propios. Usa un solo `GoActorSession`/coordinador y pool H4 reutilizable. World continúa siendo creador de Unit/ObjID y autoridad numérica/crédito; un anuncio Go es una petición, nunca otra creación local de NPC. El adaptador de red/CLI y el emparejamiento World pertenecen a una integración posterior que debe validarse por separado.

## API y provisioning explícito

`runtimeowner.Options` recibe `Ticket`, `Request`/`Ack` H4 completos, `Capacity`, catálogo `Content` compartido, `Spawns`, `SpawnContext`, límites `WorldFacts`, `BirthTimeout`, `MaxHeldBytes` y `Diagnostics`. El ticket contiene `ZoneID int32`, `NormalInstanceID` y `ActorInstanceID uint32`, y `Generation`, `ControlSerial`, `ActorEpoch uint64`. Los dos seriales son independientes del SessionId uint de transporte. New exige ActorEpoch igual al ACK, Hello H4 exacto y endpoint Actor concordante; no deduce la asociación por IP, ordinal, coincidencia numérica de instancias o key espacial.

El caller confiable debe validar antes el ticket auténtico y su mapping normal/runtime/World, y entregar ambos transportes al mismo receive/event loop. Los métodos son seriales; no hay seguridad para mutaciones concurrentes arbitrarias ni callbacks de usuario dentro del owner.

- `New(Options) (*Owner,error)` crea bootstrap vacío y UN core con UN pool. No conecta red ni manda Hello.
- `Handle(ticket, SideNormal|SideActor, frame, now) (Step,error)` procesa exactamente una entrada.
- `RequestBirth(ticket, slot, now) (wire.Frame,error)` requiere bootstrap completo y slot autorizado libre; retorna el anuncio normal ZWSpawnNpc. El caller lo envía sólo por SideNormal.
- `Expire(ticket, now)`, `Fail(ticket,side)` y `Close()` acotan/cortan la vida. Un error actual de esquema, digest, límite, timeout o EOF debe cerrar AMBOS transportes en el glue. Un ticket antiguo devuelve ErrStaleTicket sin mutar/cerrar al owner actual.
- `Summary()` y `Lookup(id)` retornan valores. Bootstrap.Complete es evidencia de recepción, nunca ZoneLoaded/readiness.

`Step.Outbound` es un valor `{Side,Frame}` acompañado de `HasOutbound`: hay cero o una respuesta. Todo recibo/ACK actual es SideActor, incluso cuando una entrada normal liberó un body H4 retenido. `Step.Actor` contiene el `EngineStep`/evento diagnóstico desacoplado; el glue debe escribir satisfactoriamente Outbound ANTES de publicar el evento. Si falla write/observer, corta el owner y ambos peers. No se fabrican recibos Rejected. `Step.CloseBoth` hace explícito un error semántico; Expire/Fail también requieren cierre del par. Los buffers de salida pertenecen al caller, no se reutilizan en otra operación.

## Una sola representación viva

`actorpeer.Engine` extrae las mismas ramas semánticas de Run: constructor de core/perfil, context/snapshot, DirectV2, facts H3/H4 y observaciones H4. `actorpeer.Run` conserva handshake/deadlines/cancel, escritura antes de observer y cleanup; ahora llama al Engine en lugar de duplicar handlers. Los perfiles viejos no seleccionan runtimeowner. Engine no ejecuta I/O ni observers; mantiene validaciones del owner/observación incluso con diagnósticos desactivados, sin clonar la tabla de facts para ese camino.

El owner combinado nunca construye `entity.Registry` ni su segundo NPC completo/equipment/buffs. Sus expectativas se leen por valor del MISMO pool, sin segundo array Spawn. Content/catalog inmutable se puede compartir entre owners; cada owner tiene core, pool, bootstrap, metadata de nacimientos y plazos propios. Los accessors nuevos de contexto pendiente y expectativa retornan valores, no mapas/punteros mutables del core.

## Correlación de nacimiento y orden entre canales

Una solicitud conserva sólo metadata acotada por slot: deadline, digest de eco, ID/digest de respuesta, flags y, únicamente si llegó H4 primero, su body crudo temporal. No retiene el NPC decodificado normal.

Normal WZ2 y H4 Body pueden llegar en cualquier orden tras la solicitud. Ambos se decodifican completos y deben corresponder al mismo descriptor autorizado, ID y SHA256 del cuerpo entero. H4 además debe tener BEGIN vigente con kind NPC/ID/SHA exactos ANTES de copiar su body. El core publica NPC y recibo sólo después de ambas pruebas. Normal primero conserva ID/SHA sin copiar cuerpo. H4 primero copia una sola vez el body pendiente dentro del presupuesto; lo libera al hacer match, cancelar o cerrar. Las decodificaciones temporales se repiten para validar límites y el core; no se afirma cero alloc/parse por nacimiento.

NPC BEGIN sin solicitud pendiente rechaza explícitamente. Un BEGIN todavía sin descriptor reserva como máximo una unidad del presupuesto de solicitudes sin ID; un ID normal ya conocido exige digest exacto. La coincidencia completa sigue siendo obligatoria antes del commit. Player BEGIN no requiere solicitud de NPC y conserva el perfil H4 original.

Dos slots pueden compartir descriptor y estar vivos simultáneamente, pero no se envían dos solicitudes pendientes indistinguibles: WZ2 no contiene un request-ID para probar ese ordinal. RequestBirth exige el primer slot libre compatible con el core; rechaza ambigüedad/slot ocupado sin consumo. Luego se puede solicitar el siguiente una vez correlacionado el anterior. Un eco normal SpawnFailed debe coincidir por SHA con una solicitud no resuelta y la libera; no inventa motivo. Un rechazo contradictorio después de recibir identidad/body H4 cierra el par.

Normal WZUnitRemoved (opcode8, Bc U24) es compatibilidad y NO retira una vida H4. No tiene token de vida. Sólo RETIRE H4 exacto purga core/observaciones/facts y libera su slot. Un nuevo token/generación puede ocupar el slot/ObjID conforme al core65. Un snapshot NPC tardío que no corresponda a una solicitud actual no se adivina ni reubica: falla cerrado. Esa regla no se aplica al aviso observacional0x19 descrito abajo. Los duplicates idénticos previos al match no amplían el plazo ni vuelven a aplicar; no se promete replay de snapshots completos ya admitidos.

### Notificación de facción sin autoridad por ID

El productor World C# existente `WZUnitFactionChangedPacket` escribe exactamente Bc U24, dos int32 y bool:12B. `NpcSpawnRelay.SyncNpcFactionToZone` lo envía tras WZ2 con valores0/Faction.Id/false si la facción existe y no es cero. El owner clasifica0x19 explícitamente como `world_faction_notice`, exige únicamente cuerpo12B, Bc U24 no cero y bool0/1; conserva los dos signed words y el byte booleano por valor en Step.WorldNotice/HasWorldNotice. Admite también IDs desconocidos o ya retirados: los canales normal y H4 son independientes y un aviso original posterior a WZ2 puede observarse después de RETIRE. Sólo un cuerpo/ID cero/bool inválido falla cerrado. No conserva tombstones ni consulta una historia de vidas para decidirlo.

NO aplica esos words al actor, no conserva otra tabla de facción y no los asocia a una vida sólo por ObjID: el mensaje carece de token/epoch de vida. Ni un ID desconocido ni uno conocido autoriza actualizaciones tras reciclado; el evento es evidencia World-owned sin BoundLife. El perfil combinado no promete facción para AI ni diplomacia operativa; World mantiene su Faction real. El emisor normal conserva ese tráfico original, en lugar de suprimirlo para ocultar la capacidad pendiente. Vuelo0x36 y otros mensajes fuera del perfil continúan rechazados.

## Límites, tiempo y almacenamiento

Cohorte1..1024 y capacidad1..10000; el pool aplica validación de catálogo y contextos existentes. BirthTimeout explícito1ms..1h; `now` es duración monótona proporcionada al procesar cada mensaje, no hora de llegada que pueda reordenarse entre sockets. Reversa/overflow de tiempo cierra. Expire controla solicitudes y BEGIN pendientes; cualquier lado EOF corta el par. Ningún retry/fallback ocurre aquí.

MaxHeldBytes explícito1..16MiB es un máximo agregado de cuerpos H4 pendientes, no una reserva por conexión. Las copias usan len/cap exactos; no se conserva un array expandido NPC. Existen metadata fija por slot y mapa de plazos de contextos, ambos acotados; no son memoria cero. Summary de este nuevo owner recorre como máximo1024 slots para contar pending; no extiende el contrato O1 del summary de actores64. El core sigue reteniendo una sola vista NPC y las colas/budgets de red son responsabilidad del glue. No se ha medido ahorro de RAM de una Zone equivalente.

## Validación de autor y gates

Fuente base HEAD65 `588611394e804e9129caec41e650f3dbdb62117a` más seis overlays explícitos, sólo en Linux Docker Go1.27.4 pinned, CPU2/RAM1GiB/networknone, fuentes en RAM y caché existente. Pasan27 tests focales, incluidos nueve nuevos, y vet de actorpeer/runtimeowner/entity; sin SKIP. Incluye ambas llegadas, propiedad de raw retenido, dos slots/capacidad, ambigüedad no consumida, mismatch, budget, timeout/EOF, BEGIN no solicitado, Player sin birth, compat8, doce readmisiones y ticket viejo. El único fuzz nuevo corre5s,102056 ejecuciones sobre la revisión previa sin case0x19; se reutiliza para los mismos caminos sin repetirla. La clasificación0x19 posterior tiene prueba focal nueva para raw signed words, pendientes/vivos, IDs sin birth, aviso tardío tras RETIRE y reuso del mismo ID con token nuevo/facts firmados inmutables; conserva cuatro rechazos de framing/ID cero/bool. No se atribuye esa campaña anterior al SHA nuevo. El primer pase falló por dos fixtures RETIRE que llevaban Stats en lugar de +0; los logs se preservan y sólo se corrigieron esos tests.

Evidencia: `artifacts/zonego/zone-runtime-owner-lab`. El pase no compila CLI completo ni SDK, no ejecuta World y no reproduce la campaña global164. La integración Root debe probar provisioning real, bootstrap previo a RequestBirth, ambos canales con cuerpos World originales, serialización de sends/observers y cierre conjunto. Movimiento normal por ID no se admite como autoridad: necesita un contrato generacional negociado; no se habilita por analogía con observaciones. No AI, física, target, PlayerEnter, ZoneLoaded ni Zone funcional aceptados por este módulo.

## Corrección tras primer SDK World66

El primer SDK conjunto `zone-runtime-owner-probe/run-20261207T164121817653Z` compiló World con cero errores y alcanzó cuatro NPC originales, ambas llegadas y readmisión. Después falló: RETIRE H4 del token3 purgó ID257 antes de que se consumiera el aviso normal0x19 enviado tras su WZ2. Era un orden legítimo entre sockets. Se retira la restricción anterior de ID conocido para ese aviso observacional, preservada con author/focal/fuzz bajo `history/pre-late-faction-notice`; no se retrasan RETIRE ni se suprime tráfico World. El nuevo focal se registra sobre los seis archivos exactos. No se repite fuzz ni se atribuye el pase SDK fallido a esta fuente corregida; CLI/SDK siguientes pertenecen a Root/Reg. Nacimientos, descriptor/SHA, BEGIN y snapshots conservan todos sus gates estrictos.
