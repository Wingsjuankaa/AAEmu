# Owner World de backend Zone normal + H4 — perfil de laboratorio

Base de autor: HEAD65 `588611394e804e9129caec41e650f3dbdb62117a`. Este corte une el bootstrap normal y una asignación H4 con un ticket explícito. World conserva la creación del Npc, ObjectId, relaciones, números y crédito. Go recibe una sola vida operativa; no se instala este perfil en Program y no admite ZoneLoaded ni ingreso Player. La validación del SDK conjunto se registra en el dossier `backend-owner-world-lab`, separada del historial65.

## Provisionamiento e identidad

`GoZoneBackendRegistry(ZoneSession.Instance)` reserva una clave `GoZoneBackendKey(OwnerZoneId,JoinInstanceId)` con el World real, `GoZoneBackendMapping`, dispatcher y límites. La reserva entrega `Generation` y `ControlSerial` positivos de64bits, acotados a `long.MaxValue`; no son el `SessionId` de32bits. Una clave activa no se reemplaza hasta finalizar su cleanup. Las claves reservadas permanecen cercadas durante su registro, incluso tras el cierre de su owner; no vuelven automáticamente a un backend nativo.

El mapping conserva seis dimensiones: OwnerZoneId, JoinInstanceId, RuntimeWorldId, TransformInstanceId, SpatialZoneId y WorldSpawnRouteInstanceId. El helper Game verifica el World registrado por referencia, su Template.ZoneKeys, el resolver original `ResolveWorldForZone` y `ZoneCopySpawnRouteRules`. RuntimeWorldId debe igualar TransformInstanceId y World.Id;0 es válido para un World real. Este primer perfil exige OwnerZoneId=SpatialZoneId y, cuando JoinInstanceId no es0, igualdad con World.Id. No interpreta Join0 como World0 ni fabrica un binding0→7. Después de Spawn verifica también `WorldManager.GetZoneId` sobre la pose World real.

El wrapper `GoZoneBackendProtocolHandler(registry, Func<ZoneConnection,GoZoneBackendKey,GoZoneBackendReservation>)` mantiene referencias exactas de ISession. `CreateServer` produce un Commons.Server derivado únicamente para cerrar rechazos después del logger OnConnected; no reemplaza el codec ni el Join original. OnConnect queda UNBOUND, cercado frente a spawn/move/remove. El Join original escribe ZoneId/InstanceId; el primer `ResetNpcStateSentForZone` prepara la selección antes de modificar marcadores o ZoneBuffRegistry. El selector recibe esa clave decodificada, nunca IP/ordinal/orden de conexiones. `IndexByZoneId` aserta que la selección ocurrió. El índice unscoped de Session debe seguir apuntando al objeto exacto tanto al recibir como al seleccionar. Una transacción de identidad compartida con Add/Remove conserva el gate desde la selección/CAS hasta los dos resets y la indexación original, con liberación en finally antes de bootstrap/I/O. El selector externo se resuelve antes de adquirirla y las notificaciones de revocación ocurren fuera del gate. Un Join viejo no puede resetear o sobrescribir el índice después de que otra sesión haya adquirido su identidad.

`Bind(reservation, exactNormal, directory, assignment)` exige normal Joined, bootstrap original terminado, no Loaded, índice de sesión e índice lógico exactos, H4 listo y mapping compatible. El ticket conserva el assignment completo Directory/ConnectionSerial/Endpoint/Epoch/Profile. `Ticket.Activation` exporta sólo escalares para el control privado del runner Go; no es un opcode nativo ni otro Hello. El controlador envía activate sólo después de Bind y request_birth después de activate.

Cada ISession serializa Receive y tiene su propio buffer pendiente de hasta65537 bytes de frame. Se usa `LengthPrefixedFrames` original; su PacketStream redondea el backing hasta131072B en el peor caso, no se promete un buffer sin capacidad adicional. El wrapper entrega al handler base únicamente frames completos Join/Heartbeat/Spawn; longitud inválida, reentrancia o cualquier otro opcode cierran el perfil antes de CombatRelay/ZoneSimRelay. El pending del wrapper no comparte `LastPacket` del parser base. La identidad de sesión y reserva se comprueba antes de cada frame, también en un receive coalescido.

## Población real y bytes compartidos

`NpcSpawnRelay.OnSpawn` selecciona el owner antes de la rama legacy. El perfil acepta únicamente el anuncio ambient de78B: contexto final45..77 exactamente cero, coordenadas finitas y scale positivo, más los gates originales de horario/conflicto. Un contexto desconocido no se convierte en defaults. Un descriptor idéntico pendiente se rechaza antes de asignar otro ID; después de Live pueden procesarse solicitudes idénticas secuenciales según capacidad. No hay drop silencioso de una petición pendiente.

El dispatcher inyectado ejecuta el trabajo World de forma serial. `UnitRegistry.Register` usa ObjectIdManager original; `CreateGoZoneBackendNpcLab` llama a `MirrorZoneNpcSpawn` original, que crea mediante NpcManager. Un contexto ThreadStatic síncrono exacto envuelve la frontera Create→Spawn y restaura el contexto previo en finally. El hook se ejecuta después de `NpcManager.Create` y antes de `Npc.Spawn`/OnSpawn; captura el Npc exacto y adjunta GameAggroFacts/autoridad antes de esos callbacks. No pretende cubrir callbacks internos anteriores de `NpcManager.Create`; el fixture aceptado debe declarar sus datos. Flying/swimming queda fuera del perfil.

`BuildGoZoneBackendNpcBodyLab` serializa WZ2 una vez desde ese Npc exacto usando el escritor original. La pose normal se expresa explícitamente en las coordenadas locales del anuncio, mientras las observaciones H4 conservan la pose World original. Normal WZ2 y H4 BEGIN/body usan los mismos bytes y ambos se encolan antes de esperar Live. Se conserva0x19 FactionChanged original como aviso World-owned; no crea otra vida, actor store ni política de facción Go. Se omite el antiguo reset de compatibilidad0x8 previo a WZ2. Source y Npc ya existen mientras se espera ACK; `TryGetNpc` sólo publica el binding después de Live y registro del bridge.

No se conserva el WZ2 completo en el owner después de la operación; UnitRegistry conserva el anuncio original corto. El ledger activo guarda referencias Npc/Source y vida exacta, no un segundo snapshot/equipment/buffs. La cohorte y cola son acotadas. No se afirma ahorro de RAM de toda Zone ni cero allocations.

## Retiro, pérdida de peers y reparación

`RetireNpcAsync(ticket, exactNpc, expectedLife)` es la entrada World autorizada. Exige ticket, referencia y vida exactos. Sobre el dispatcher, el bridge65 hace WorldLifeEnded y limpieza Game síncrona antes de esperar RETIRE. Sólo tras finalizar Game se llama a Delete del Npc exacto; no se inventa DoDie, loot ni crédito. El ledger World retira el registro normal y programa la devolución de ObjectId una sola vez con la política original de hold. El ACK Go no libera IDs. Antes de borrar/devolver se vuelven a comprobar identidad/runtime e inexistencia de otra Unit con ese ID.

El perfil combinado rechaza ZWRemove y movimiento normal por ID. Un frame viejo recibido después de reuso no acredita una vida por lookup. El próximo envelope de acción deberá negociar generación/vida; este rechazo no es una solución final de movimiento. Las rutas legacy fuera de la selección mantienen su comportamiento. Remirror legacy y forced-remove por ID no se ejecutan sobre una selección Go; un forced-remove no soportado revoca el owner.

La pérdida de cualquiera de los peers revoca el ticket, cancela trabajo pendiente, cierra el otro transporte y encola cleanup detrás del trabajo admitido. `MarkWorldThreatUnsynced` llega a `GoPrivateActorFrontend.Owner.Close`, que revoca Directory, despierta pendientes y cierra el socket H4; no se confunde un flag diagnóstico con cierre de TCP. La desconexión normal opt-in hace RemoveExact y teardown por referencia; no llama a los resets/NotifyZoneLost legacy por clave, que podrían alcanzar otra generación.

La publicación de Revoking y del drain pendiente es una sola transacción: el item reservado de cleanup ya está en cola al observar Revoking. Espera una señal escalar tras los intentos de cierre, ejecutados fuera del gate. Un fallo de Close se registra y no abandona al consumidor de cola ni anuncia un drain anterior como si el teardown hubiera terminado. La fase UNBOUND también fija su marca de cierre, por lo que un error en un frame corta los siguientes frames coalescidos aunque aún no exista una reserva seleccionada.

Cuando Directory ya no considera Current al H4 viejo, `DeprovisionWorldLifeAfterPeerLoss` permite cleanup local del binding exacto sobre bridge cerrado. No emite RETIRE aceptado ni requiere un ACK para limpiar World. Las creaciones incompletas conservan su referencia capturada y fuente propia para finalizar incluso si todavía no alcanzaron World.Add. Se limpia sólo la cohorte declarada; no se promete barrer owners externos arbitrarios.

Errores de callbacks/cleanup conservan el nacimiento/fuente/reserva en cuarentena acotada. `DrainAsync` falla en vez de anunciar cleanup exitoso. `RepairCleanupAsync` permite otro intento explícito sobre el mismo dispatcher, sin bucle automático; las filas ya retiradas no se reconstruyen ni se repite la muerte. El registro sigue cercado. Dispose del registry también cierra conexiones seleccionadas todavía pre-Bind; si un drain falla, retiene su control y un Dispose posterior, después de reparar, completa Clear/Detach. Close/Dispose no transfieren autoridad a legacy.

## Límites y aceptación

Capacity1..10000, QueueCapacity1..16, OutboxCapacity/MaxRows1..128, registro de claves1..1024 y conexiones normales hasta1024. El dispatcher real es responsabilidad del llamador; no se presenta Task.Run como scheduler World. Los gates protegen ownership del perfil y no convierten los diccionarios ni callbacks de todo Game en un snapshot global atómico.

El SDK conjunto debe usar managers/World/Npc originales y ambos canales TCP: dos instancias en el mismo listener, ambos órdenes de WZ2/H4, ACK retenido, población/churn y retirada real, pérdida de cada canal, referencias de generación vieja, IDs no liberados dos veces, Source antes de ACK y cleanup antes de borrar. El dossier debe distinguir ejecución actual de los históricos65. No se afirma AI, percepción, suelo/física, Native parity, World bootstrap productivo ni operación de todas las clases de spawn.


## Composición del host compartido — incremento119

`GoZoneBackendHostConfig.ReadPlans()` valida entre1 y32 scopes Main0 únicos,
con el mapping explícito y límites anteriores. `ReadPlan()` conserva el API
escalar sólo para un plan. Program y el host consumen el conjunto antes de
publicar listeners. La validación World verifica cada key contra el Main0
original. Un duplicado o segundo mapping inválido no puede iniciar parcialmente.

El host raíz posee un worker, listeners, Registry/Directory y los hooks globales.
`ZoneHosts` es una vista inmutable de controladores por Zone, seleccionables con
`ForZone(spatialZoneId)`. Cada controlador expone su Plan, Owner, Reservation,
CaptureSchedule y operaciones por slot; comparte Worker/Registry/Directory. Los
controladores secundarios rechazan Start/Stop/Dispose: sólo la raíz gobierna esos
recursos. No hay selector mutable de owner actual. Los nacimientos automáticos
se distribuyen por key antes de leer el slot; observer/lease siguen siendo los
de su owner exacto. La factory Player usa el registro compartido para seleccionar
el scope; la de cuerpos/retirada elige el owner exacto por World/Zone y vida.

El Stop raíz conserva el preflight de leases globales, cancela/une nacimientos y
capturas de todos, termina el worker una vez, revoca/draina cada owner, y sólo
entonces libera transportes/registro/hooks. Un owner sin cerrar conserva el fence
global. El fallo inesperado del worker revoca todos sus owners y cierra sólo sus
sesiones canónicas. Esto es un grupo de fallo compartido, no recuperación por Zone.

El runtime Go puede asociar `zones[].scene` a fuentes propias; si se omite, usa
la Scene raíz. Sin ambas no hay controlador autónomo para ese assignment. Los
entornos se preparan antes de los peers, con workspace por owner. Content conserva
una única instancia de cada catálogo de movimiento exacto (path/SHA), validada
antes de publicar el cache. No equivale a compartir ya todos los meshes/celdas.
La aceptación119 de142 es sólo composición/H4/Player/EOF: Scene ausente mientras
se cierra su geometría física; ninguna aceptación AI/colisión ni ahorro RAM.
