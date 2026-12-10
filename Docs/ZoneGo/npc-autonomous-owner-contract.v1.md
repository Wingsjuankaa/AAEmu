# Ciclo autónomo sobre el owner de Zone

Contrato iniciado sobre HEAD67
`bbcca4ab119443f2e0f71bdac72376a694a750b0`; los apartados de validación registran
las cohortes aceptadas posteriormente. No acredita AI completa, navegación global
ni ahorro funcional de RAM. Conserva los perfiles previos y la autoridad
numérica/lifecycle de World. No activa Program ni ZoneLoaded.

## Captura periódica de World

API acordada de `GoZoneBackendOwner`:

```csharp
GoZoneWorldCaptureSchedule StartCaptureSchedule(
    GoZoneBackendTicket expected, GoZoneWorldCaptureOptions options,
    TimeProvider? timeProvider = null);
```

Options: Period de50ms a1min, MaxActorsPerPump de1 a128 sin exceder Capacity,
PumpTimeout de1ms a1h. Valores explícitos, sin defaults de cadencia nativa.
Sólo el ticket actual exacto puede inscribir un productor. Uno por owner:
una PeriodicTimer y un loop por Zone asignada, nunca por NPC. Las reservas del
Registry ya acotan el número de owners. No añade mapa de Units ni otra captura
de estado mutable por actor. TimeProvider es reloj del perfil; no es dispatcher.

`PumpWorldAsync` coalesce llamadas concurrentes al mismo Task por owner, también
manuales. La reserva de busy se limpia bajo gate antes de publicar el Task
terminal. Una llamada secuencial posterior sí captura otra revisión. Timer y
cadencia no ejecutan Game getters: usan el Pump y DispatchWorld provisionados.
Se conserva el round-robin de bindings. No await ni callbacks externos bajo
gates, ni espera de receipts dentro del dispatcher World.

Mientras existe una inscripción activa, MaxActorsPerPump es techo también para
llamadas manuales: un budget mayor se rechaza antes de coalescer. Start rechaza
un pump previo con budget superior, sin modificar el owner. Sin inscripción se
conserva el rango manual anterior1..10000. Una inscripción nueva con el mismo
ticket requiere Stop+Drain+Dispose completos de la anterior; el clear es por
referencia exacta, para que un callback antiguo no retire la inscripción nueva.

No hay cola de vencimientos: máximo un pump y un vencimiento coalescido. No se
recuperan ticks atrasados en ráfaga ni se crea una Task por vencimiento mientras
otra captura está pendiente. Los resúmenes son escalares (completados, busy,
timeout, cerrado/error); no clonan bindings ni filas de amenaza para métricas.

`Stop()` cancela futuras expiraciones. `DrainAsync()` reúne loop y trabajo real
en curso; `DisposeAsync` hace Stop+Drain. Stop no concede autoridad legacy ni
retira NPCs. PumpTimeout revoca el owner, despierta receipts por su cierre y
observa también el trabajo subyacente: nunca abandona una operación viva porque
terminó un WaitAsync. Revoke detiene la inscripción sin await; cleanup reúne el
productor fuera de gates y sin esperarse a sí mismo a través de la FIFO.
Una inscripción vieja nunca actúa sobre otro ticket/generación.

Este perfil sigue usando un dispatcher serial explícitamente provisionado.
TaskManager, TickManager o Task.Run no se declaran una autoridad World quiescente:
sus callbacks no excluyen todos los escritores de red/Game. La aceptación de
producción necesitará cerrar también esa frontera.

## Decisión Go y admisión de movimiento

El tick y Handle/Expire pertenecen al mismo bucle y al mismo GoActorSession.
La visita usa los slots ya existentes con cursor estable y presupuesto explícito;
no ordena el map completo ni crea otro Registry. Backpressure pending1 impide
otra acción mientras una espera ACK. No se mantienen XYZ/HP predichos por actor.
Los metadatos de ruta son acotados y pertenecen a una generación de slot, que se
limpian al retirarla o cerrar el owner.

La decisión se basa en observación WORLD confirmada de la vida actual. ActionACK
no mueve ni actualiza esa observación. El flujo autónomo espera recaptura después
de cada propuesta y verifica el progreso real antes de avanzar ruta/segmento.
No acumula distancia atrasada durante espera de ACK, CC o captura lenta.

La reutilización del planner comparte NavMesh, TerrainSurface y MotionModels,
con un workspace mutable por owner. El modelo se verifica contra el WZ2 completo
en admisión, antes de descartarlo; no se añade otro snapshot ni ModelID a todos
los GoActorView. Plantilla/stance/modelo desconocidos bloquean la política.

La ruta179 histórica en runtime0 no se reetiqueta como runtime7: necesita mapping
real de World/template/copia/origen. La celda015_014 contiene326 brushes y254
vegetaciones, además de3 decals. Un catálogo de voxel de otra selección no
demuestra que esa celda esté libre. Deben cerrarse binding, geometría, consulta
y cobertura necesarias para admitir el segmento del agente; UNKNOWN bloquea
movimiento mientras se trabaja esa dependencia. No sustituir el positivo por
una recta, altura constante o un miss sobre geometría parcial.

H5 admite ActorFlags4 en su primer subperfil. Flags5 del stepNavigation anterior
no se convierten silenciosamente a4. Un nuevo adaptador GroundSimpleSolid4Lab
puede basarse en la forma admitida y sus efectos World explícitos; no afirma
que walk/run de los comentarios C# cierre la semántica nativa. Heading dinámico
requiere contraste con la conversión original de128 pasos, no el helper127 ni
redondeo supuesto. No se cambian bytes/features de un perfil previo por inferencia.

## Gates World pendientes de la política autónoma

La locomoción necesita volver a validar dentro del dispatcher los CC, dead,
controller, stance/modelo y modificador de velocidad relevantes del original.
H4 State48 no los transporta. NoFight no significa ausencia de Root/Stun.
Una primera cohorte puede exigir MoveSpeedMul1 y rechazar otros valores hasta
su contrato ampliado; no usar fallback móvil1 por falta de datos. Estas reglas
C# World se identifican como tales, sin atribuirles paridad nativa no demostrada.

Target/CurrentTarget afecta eventos, crédito y referencias a Units; requiere
otro commit causal por vidas con cleanup y pruebas. No se implementa como un
maxTotal supuesto ni como espejo pasivo para completar una demostración.

## Validación

### Extensión necesaria para el guardia real8172 (en desarrollo)

La escena reutiliza este owner y sus conexiones. El guardia original conserva
equipo225 y buff3590; sus getters pueden dar MoveSpeedMul distinto de1 y entra
en combate. El subperfil68 que exige Mul1/no-battle no puede demostrarlo. H4
State48 tampoco transporta modelo, stance, CC ni velocidad. Se añade únicamente
un perfil privado explícito SceneV6: Hello `AA10GOH6`, versión6, features0x1ef;
los bytes y features H1–H5 permanecen iguales. No concede ZoneLoaded ni paridad
de AI. El constructor Lua original de8172 usa almighty_npc, idle hold_position
y alertDuration3.0. La rama nativa cercana comprobada puede adquirir sin esa
espera; no convierte alertDuration en una demora obligatoria para toda detección.

Facts de locomoción NPC, opcode0x7f0b,144 bytes little-endian: magic
`AA10ZMF1` en0, versión ushort1 en8, reservado ushort0 en10, tamaño uint144
en12, epoch ulong en16, WorldThreatLife48 en24, revisión H4 ulong en72,
digest H5 baseline32 en80, ModelID uint en112, stance sbyte en116, alertness
byte en117, flags ushort en118 (InBattle1, MovementAllowed2), bits float32
de BaseMoveSpeed en120, MoveSpeedMul en124 y producto float32 en128;
bits de la proyección float32 de CalculateWithBonuses(0,AggroRangeMul61) en132 y su conversión
signed32 explícita en136;140..143 son cero. El getter61 debe ser finito,
integral y estar en[-2^31,2^31), con conversión exacta; no se presupone0 ni
equivalencia general entre los productores World y el ABI nativo signed32.
El getter World devuelve double: antes de emitir o admitir su uso, el productor
exige además double finito/integral/en rango y roundtrip double→float→double
exacto. El diagnóstico conserva f64 original; H6 sólo lleva su proyección
calificada f32/signed32. Se rechazan valores como16777217 o2147483647 que
perderían identidad al proyectarse. No se normalizan bits silenciosamente.
Producto de velocidad finito exacto, base>=0, multiplicador>0;
MovementAllowed requiere producto>0. Stance desconocido o getter no capturable
no se sustituye por1. Se envían después de confirmar la captura H4 de esa vida.

Las propuestas Move/Remove conservan el layout216 y ACK224 de H5 con envelopes
exclusivos SceneV6 `AA10ZSR1`/`AA10ZSA1`, versión de envelope1. Sólo Move admite
flags2/4/10/12, con bit8 concordante con IsInBattle actual; el resto de Move40
conserva sus validaciones. Remove conserva sus ceros reservados. Un receptor
H5 rechaza estos envelopes y sigue rechazando flags10/12. ACK no demuestra daño
ni actualiza observación. Los commits World de target/skill se verifican en la
cohorte acotada descrita abajo; no conceden aceptación productiva.

Los arms SceneV6 SetTarget3/ClearTarget4/UseBasicSkill5 conservan216 bytes.
Su payload40 en176 es: TargetToken ulong en0, TargetObjID uint en8,
TargetKind byte en12 (sóloPlayer0 en este cohorte),13..15 cero,
TargetObservationRevision ulong en16, SkillID uint en24,28..39 cero.
Move/Remove union deben ser cero. SetTarget exige revisiónTarget>0/Skill0;
UseBasicSkill exige revisiónTarget>0/Skill>0 y World validará el skill básico
permitido por la plantilla; no hay daño directo desde Go. ClearTarget exige
revisiónTarget0/Skill0 y compara la clave previa registrada por ese NPC, aunque
el counterpart se haya retirado, sin borrar un objetivo de otra vida.

SetTarget/UseBasicSkill usan revisiónNPC en128 y digest en136 de
SHA256(`AA10ZSB1`8 || baselineH5NPC32 || baselineH5Target32). Cada baselineH5
incluye la vida completa y su State48/revisión: World resuelve ambos tokens en
el mapping/epoch actual y recalcula ambos dentro del dispatcher antes del
commit. ClearTarget usa baselineH5NPC solo, más clave previa exacta de Target.
TargetID solo no concede identidad. El ACK conserva224 y requestSHA; para estos
arms pose/rotación/tail son cero. Applied devuelve respectivamente efecto4
TargetCommitted/8TargetCleared/16SkillAccepted; NoChange/Rejected tienen0.
SkillAccepted no acredita impacto ni cambio de HP: éstos se observan de World.

Estos facts son entrada de decisión y no otra copia de un actor ni permiso de
ataque. Se retienen sólo en metadatos del slot de esa vida/revisión; retiro,
reemplazo o cierre los invalidan. Un ACK no actualiza H4. CC/controller/battle y
modificadores pueden cambiar sin cambiar State48: World vuelve a leerlos dentro
del mismo dispatcher inmediatamente antes de cada movimiento. Las condiciones
de Skill.Use se mantienen separadas: un Root no representa automáticamente un
bloqueo para atacar. La integración de target/skill y su limpieza se verifican
en la cohorte inferior; otras capacidades siguen pendientes.

Primero se prueba el productor con ticket exacto, coalescencia, dos owners,
captura lenta/timeout, revocación, dispose durante receipt retenido, cleanup y
callbacks tardíos. Después se conecta el tick a la ruta/colisión admitidas y
fábrica original sin request_move manual por paso. Las pruebas sintéticas de
control no se presentan como aceptación del tránsito del mapa ni como el fin
de la migración. El roadmap y backlog completos continúan en progreso.

### Bucle integrado verificado en la cohorte mínima

El perfil optativo `world-basic2-front-guard8172-lab-v1` ya conecta la escena
al Handle/Expire existente, con un planner por owner y assets compartidos. Sólo
el NPC y el Player del mismo store observado participan. El siguiente movimiento
parte del último H4 confirmado, exige revisión nueva y pasa la consulta de los
obstáculos estáticos configurados después de cuantizarse. No acumula tiempo ni
escribe una posición predicha desde el ACK. El Tool sólo crea la escena y retira
la réplica del Player tras observar daño; no dirige cada paso del NPC.

La respuesta SkillAccepted se emite tras completar la aplicación original,
pero una captura anterior puede llegar después. El bucle conserva el HP del
request durante una espera acotada de observación de2s; una muestra intacta no
finaliza esa espera. Los2s son política de laboratorio, no duración nativa ni
daño simulado. Se admite un máximo de16 usos aceptados y128 solicitudes; un
NoChange por cooldown no consume usos aceptados. El daño fatal se registra antes
de limpiar el objetivo. Un CC impide también propuestas Stop/rotación y pausa
el movimiento, manteniendo procesables la observación y la retirada.

El SDK Linux del run `world-capture-schedule-probe/run-20261207T221535834018Z`
demuestra detección→persecución→Basic2 original→HP1000→0→retiro ReplicaOnly→
regreso y cierre, con las mismas vidas. Los movimientos aplicados suman41,15m;
sus poses aparecen en H4 World. Los597 segmentos propuestos se contrastan con
las1024 partes originales configuradas y el cap de velocidad fresco. El regreso
termina a1,981m del origen observado, dentro del approach2 admitido, con targets
nulos, aggro vacío y sin combate. El cierre World vacío es una aserción ejecutada
del Tool tras ambos Drain; no hay un DTO C# post-cierre. El owner Go7 registra
un read timeout al terminar la duración; no se presenta como EOF limpio.

La cohorte usa guards World explícitos y una entrada AI de rango
calificada como proxy; siguen abiertas la equivalencia de flags nativos, la
geometría dinámica/global, Back/timers y los relays de daño/Stop de producción.
El laboratorio deja esos delegates legacy sin instalar. La muerte produce daño
real, pero el drop de mochila falla por DI DoodadManager y no acepta loot; los
gates quest/sphere quedan sin filas. Nada de esto acepta un
despliegue productivo, ahorro funcional de RAM ni el objetivo global terminado.

### Frontera de routing verificada en el incremento70

El Registry existente protege el scope espacial/runtime y el alias Join0;
Revoked/Closed sigue protegido hasta Dispose exitoso. Los helpers legacy no
convierten un rechazo Go en un fallback a otra copia Native. Las reservas
superpuestas y la población Native por alias impiden una admisión Go. El
contexto síncrono de la fábrica protege sus SpawnBuff antes de indexar el NPC.
El SDK PASS404 del run `run-20261207T230839348756Z` conserva el recorrido y
comprueba esos límites con sinks Native de captura, incluidos dos callbacks
originales preíndice y tres fronteras de lifecycle. Program sólo está compilado
y revisado; sus delegates productivos no se ejecutan en este laboratorio.
Esto no acredita identidad de vida de callbacks heredados por ID ni handoff,
convivencia de gameplay mixto o serialización de todos los escritores productivos.

La ruta World/Game actual de Basic2 aplica inline: EffectDelay/EffectSpeed0,
animación NPC automática1/2 y delay wire10 convertido a0ms. Los2s del bucle Go
son gracia de observación posterior al receipt, no tiempo de casteo ni efecto
diferido. El intento de interrupción diferida `run-20261207T223830017998Z`
falló sin alcanzar el hold; su candidato se retiró conservando el fallo. La
cancelación de habilidades que sí programen efectos permanece sin aceptación.
No se modifica timing original para fabricar ese caso.

### Movimiento del Player verificado en el incremento71

El mismo Tool ejecuta53 cuerpos CS originales mediante Decode en el dispatcher
de fixture:52 Move y1 Stop, sobre el último segmento del witness admitido201933.
World conserva el Character y su vida; H4 Playerrev102/ACK756 precede a H4 NPC
fresco y Move761. Ningún Basic precede a ese Move. El replanteo se infiere por
la rama obligatoria de runtime_scene.go al cambiar XY; no hay evento ni prueba
de dirección diferenciable. Move contiene sólo baseline NPC; Basic128 sí usa
el digest NPC+Player reconstruido con el destino nuevo y produce daño real.

La superficie del Player en este modo usa WorldTemplate.GetHeight bilinear
original, sin atribuir igualdad a Go/native foot. SusManager real recibe una vez
el WorldManager provisionado; su análisis permanece activo. El input se limita
con getters reales y distancia XYZ por intervalo observado, sin modificar velocidad,
reloj, NPC, skills o daño. Los intentos se conservan antes de admisión/Decode.
Otros modos mantienen su altura original de placement.

El SDK PASS836 del run `run-20261207T234106440993Z` termina daño, retiro ReplicaOnly,
regreso y limpieza. La rama CS ejecutada es local, con RelayMoveToZone=null y
conexión de fixture. No acredita socket Game, login, anticheat, Main ni exclusión
productiva de escritores. El bloqueo siguiente es aportar esa autoridad real
para captura y commit Go frente a red/Game, reutilizando la escena existente.

### Exclusión productiva optativa verificada en el incremento72

WorldInstance conserva su constructor público de cuatro argumentos; el de cinco
selecciona serializeMutations antes de publicar la instancia. MutationGate es
readonly y se conserva hasta que el World deje de estar referenciado; no hay
hot-attach, desactivación ni sustitución durante cierre de un backend. Alias y
Zones que referencien el mismo World comparten ese único gate. No añade estado
por Unit ni una cola de simulación. Es exclusión síncrona, no un hilo World.

WorldMutationGate usa Monitor y ThreadStatic físico. Una entrada del mismo hilo
al mismo gate es reentrante; otra World o destino desconocido anidado se rechaza
antes del fastpath. Task.Run no recibe permiso. Los callers no deben esperar
transporte, receipts, cancelación ni drain dentro de Run. La reserva entra en el
gate dentro del Action enviado al dispatcher; la vida de leases y cleanup puede
seguir requiriéndolo después de Revoke. El gate no se retira al cerrar el owner.

GamePacket.Decode abarca Read y Execute, con revalidación exacta de Connection,
ActiveChar y ParentWorld después de esperar. Esto no es autenticación por fullLife
ni anticheat. El callback de región de WorldManager entra antes del virtual
completo de Character/mate/slave y revalida su World cuando está seleccionado.
No se añaden locks World dentro de Buffs ni TaskManager: allí se invertiría el
orden existente. El perfil actual no agenda ticks de sus tres buffs y Basic2 es
inline; otros productores deben incorporarse antes de aceptar perfiles ampliados.

El mismo Tool ejecuta la escena sin su hilo/cola de fixture y demuestra CS y
ActiveRegionTick reales bloqueados por un closure Go completo, recursos intactos
antes de liberar, luego regeneración original y el recorrido entero. El SDK
PASS868 `run-20261208T001105347032Z` conserva cuerpos, vidas y limpieza. La entrada
de tick es explícita de1s; no acredita cadencia real. El hold está antes de todo
el closure, no después de leer un digest Go. La captura y el retiro concurrentes
se reúnen fuera del gate y no convierten todo RetireAsync en una transacción.

No acepta arranque productivo, socket/login/Main, otros writers, handoff,
revocación con un writer retenido ni latencia/allocaciones/RAM funcional. La
verificación siguiente cierra esa interacción de teardown con el mismo componente
y Tool; la migración global sigue en progreso.

### Cierre con writer retenido verificado en el incremento73

El gate pertenece al World y sobrevive a la retirada del backend. En los dos
casos del mismo Tool, Revoke ya ha retornado y DisposeAsync ha completado su
prefijo síncrono, mientras Drain/Dispose esperan al closure Go retenido. No se
infiere limpieza por la terminación de Revoke ni por Summary.Live. El hilo del
gate observa poses, recursos, índices e IDs intactos. Al liberar, el wrapper Go
original falla en RequireCurrent por cancelación antes de mutar; el Decode CS
original puede completar sobre el Character canónico conservado.

El rechazo único del dispatch CleanupAsync ocurre antes del Action y del gate:
conserva el owner en cuarentena por cleanupError, no un ActorBinding quarantined
ni una Unit Ending. Drain y los Dispose repetidos fallan y retienen el fence;
RepairCleanupAsync real, Drain y Dispose completan la limpieza. La prueba confirma
la devolución única del ID del NPC y el mantenimiento del mismo gate. El jugador
no se elimina por cerrar su réplica: la fixture lo retira explícitamente después.

SDK52+56 en `run-20261208T003350177356Z`, dos procesos .NET tras una compilación,
sin cambios productivos ni Go. El código1 Go corresponde a EOF controlado, sin
timeouts ni errores de protocolo aceptados. Son controles de lifecycle anteriores
a Basic; el recorrido positivo72 conserva su evidencia y no se repite. No amplía
la aceptación a otros writers, handoff, arranque/ingreso ni RAM funcional.

### Selección explícita en la factory real, incremento74

WorldManager/IWorldManager preservan el método público de cinco argumentos. Su
omisión crea legacy, pero reutiliza un World ya creado conservando su selección.
La overload de seis argumentos exige bool serializeMutations explícito: una
selección incompatible con el singleton existente falla antes de IDs, notificación
o carga. El gate se construye antes de publicar; no hay habilitación en caliente.
Un lock de creación cubre lookup, selección, asignación del ID, constructor y
TryAdd. La inicialización posterior y las notificaciones quedan fuera del lock.
La devolución de un ID dinámico no publicado ante fallo tiene revisión de fuente;
el caso de ejecución aquí usa fixed0 y no acredita esa rama dinámica.

Dos procesos originales MainWorld0 (gated/legacy) completan la factory con el XML
original,340480 regiones y managers. Dos callers concurrentes matching comparten
instancia; tras inicializar, reuse matching y mismatch conservan identidad, IDs,
notificación y lecturas SQL. La persistencia es un MySQL efímero sin filas sobre
dos tablas con su esquema original: no se marca housing como cargado para evitar consultas.
Se ejecutan Dispose de World y StopAsync de TaskManager; no se afirma índice
World vacío ni Join o confirmación individual de salida de RespawnThread;
ambos procesos .NET terminan.

SDK26+26, `run-20261208T005824573440Z`. La publicación sigue precediendo a la
carga de managers, como antes: selección atómica no es una garantía init-ready.
Stop/Remove concurrentes, startup Program/GameService, ingreso Go, población
persistente y RAM funcional siguen fuera. El recorrido72 y lifecycle73 se
reutilizan; no se ejecuta Go ni otra escena en este pase. Próximo consumidor:
los owners/transportes existentes del recorrido179 sobre este Main0 real.

### Recorrido Main0 con una factory y un owner reales, incremento75

El mismo Scene usa ahora un único MainWorld0 construido por WorldManager.Load y
CreateWorldInstance con selección explícita del gate. MainWorld es ese objeto
indexado; los endpoints, configuración, reservas y owners se derivan de la lista
real de Worlds. Context.Second=null sólo adapta el record histórico: nunca se
crea ni cuenta una copia8. El ticket conserva179 y todas las identidades de
instancia0 explícitas, sin inferencia de alias ni fallback.

El lector Go admite ese mapping coherente en H5/H6. Se conserva el resto de sus
validaciones; H2/H3 no se relajan. Go237/vet/CLI y SDK840 conectados acreditan el
recorrido original, incluido CS/tick/Go concurrentes, daño World, retiro exacto y
retorno. La independencia de un segundo World y el routing Native se reutilizan
de72/73, no se simulan sobre un segundo nombre del mismo objeto.

Las tareas reales de la factory se ejecutan con0casas/slaves; no se cancelan para
ocultar esa interacción. Tras el drain del owner y de productores se dispone el
World y luego se reúnen TaskManager/TickManager. Si cualquier drain falla o un
owner sigue abierto, el World queda retenido y se propaga el fallo; el cleanup de
transportes continúa. Ese guard nuevo tiene revisión de fuente, sin ejecución de
su rama fallida en75;73 acredita la cuarentena del owner/Drain, no esa rama de
factory. El pase positivo termina con Units0, owner cerrado y tareas0,
conservando el índice World[0]. No se afirma Join de RespawnThread ni un cierre Go
por EOF: el evento registra I/O timeout al final del plazo acotado.

`run-20261208T011521197236Z` es laboratorio conectado, con el mismo NPC, Player y
obstáculo de datos originales. Persistencia vacía, física estática configurada y
CS Decode directo delimitan su alcance. Program/Game socket/login, handoff,
cobertura global de writers, población persistente y RAM funcional siguen abiertos.

## Incremento76: consumidor estático y parser Game originales

La selección `World:SerializeMainWorldMutations` es de construcción, false por
defecto. CreateStaticInstances consume su valor capturado antes de publicar
Main0; un World existente con otra selección se rechaza antes de SpawnAll/Notify.
El recorrido ejecuta ese consumidor y observa Main0/gate en el callback ready.

Los53 inputs de movimiento entran por OnReceive(ISession), conexión exacta en
GameConnectionTable y framing original level1:44B, cuerpo36B, fragmentos3+41B.
El primer fragmento sólo queda en el búfer; el segundo llega a Decode y al gate.
La prueba verifica pose/actividad y el recorrido completo hasta daño, retirada,
retorno y cierre, sin depender sólo del retorno del parser que captura errores.

El ISession y el Character son provisionados en el laboratorio; no hay socket
Game, autenticación, logout ni ejecución de Program aceptados. La tabla temporal
se retira fuera del gate, sin fingir OnDisconnect. El plazo del worker termina
con store vacío y sin error reportado en76; no acredita EOF ni otra política de
cierre. Se conservan todos los límites de geometría, persistencia y memoria.

## Incremento77: lease de conexión y cierre Game real

GameConnection conserva una lease exacta, con preparación previa al registro,
admisión posterior y retirada asíncrona antes del logout original. La salida
captura tanto Character como lease: reusar la referencia de Character no concede
permiso sobre otra sesión. No se espera un ACK bajo World/connection gate.
El retiro ReplicaOnly no borra crédito canónico para forzar aceptación; un fallo
incierto revoca y une al owner. Un cleanup fallido conserva lease/referencias y
reserva; no hay reparación automática aceptada.

La prueba ejecuta GameNetwork/Commons.Session TCP y el protocolo original, con
Character/token provisionados. EOF retira la réplica exacta y ejecuta Delete,
remoción global por referencia, Save y UpdateLoginTime originales. Verifica las
filas y el cierre de token/tabla/índices, además del recorrido hasta regreso NPC.
OnDisconnect conserva Task fallida y finally exacto ante un logout parcial;
stale-session y connect duplicado no reemplazan la conexión actual.

PlayerSessionCount impide desmontar una reserva activa y pasa1→0 en el cierre
positivo. World.Dispose exige también cero leases. El fallo de persistencia del
tercer intento ocurrió antes de ese nuevo guard de World; no se presenta como
prueba de recuperación o retención correcta por dicho guard.

CSNotify/Leave/GameService tienen consumidores nuevos, pero no se ejecuta su
flujo completo ni Program/login. El hilo cliente observado no acredita identidad
del callback servidor. Inventario/caches persistentes, otros writers, handoff,
física nativa y RAM funcional conservan sus límites abiertos.

## Host persistente sobre Main0 — incremento78

GoZoneBackendHost es el único dueño de listeners privados, Registry, owner,
proceso GoZoneWorkerProcess, factory Player y captura del Main0 seleccionado.
La configuración es explícita, con archivos/SHA exactos; Native por defecto no
cambia. Duración0 del worker y read_timeout_ms0 conservan los demás deadlines.
Start no publica éxito hasta Bind/activación/bootstrap; el recibo de nacimiento
no sustituye la publicación de la vida exacta en World. Stop rechaza leases
activas antes de cambiar estado, une captura/proceso/owner antes de desmontar y
conserva rechazo del scope si falla la limpieza. No hace reparación ni restart.

El pase Docker120843 verificó cancelación real en handshake, rechazo con lease1,
recorrido original TCP/SQL, EOF/lease0 y SIGTERM/exit0 con join y factory restaurada.
La cola TX persistente usa el límite interno512KiB por buffer; la cota combinada
es de payload lógico1MiB, no de RSS. El modo histórico conserva su techo total.
Program/GameService están compilados y revisados; su ejecución completa, login,
modo mixto, física global y ahorro funcional de RAM siguen pendientes. Evidencia:
[prueba conectada](world-capture-schedule-probe-lab.v1.md), incremento78.

## Consumer completo de startup — incremento79

El Tool existente llama World.Program.Main en proceso nuevo; no crea managers ni
World sintéticos. ApplicationStarted, host/vida NPC/H4/movilidad y TCP observados
preceden SIGTERM al proceso real; RunAsync y ambos niveles Main terminan0 y el
worker/captura/owner/leases quedan unidos con los hooks restaurados. Son21checks
sobre full SQLite/PAK RO y SQL original nuevo; sin Character/autenticación.
La configuración acota Main0 y desactiva spawns auxiliares/dungeon autocreate.

Startup fatal y cancelado deja de informar éxito; fallos bind por bool o excepción
limpian el server. Go Stop espera logout/retirada aunque venza el token del host.
La misma escena pasa después con cadencia CS nominal100ms que usa elapsed real
(99,845–777,339ms), límites originales y ningún crédito acumulativo. App21 se
reutiliza con su procedencia exacta; no se reejecutó en el pase final de Scene.
WorldManager.Stop del App limpia el índice, pero la referencia dispuesta conserva
12housing originales. No acredita GC/RAM, ausencia de drops de catálogo, ingreso
completo CSNotify/Leave ni login. Ver el dossier conectado79 y sus fallos previos.

## Consumidor Character canónico — incremento80

La misma aplicación original admite y retira un Character creado/guardado por
CharacterManager, reconstruido por LoadAccount y cargado por CSSelect4C. El Tool
sólo provisiona una cuenta preautenticada y la pose previa a LoadAccount; los
paquetes TCP4E/51/52 realizan sus operaciones originales. Se exigen tails completos,
ausencia de dispatch errors, fullLife/SHA/H4, lease1 y ambos índices exactos.

Leave1 conserva el delay10s, observa Granted/Lobby con TCP abierto y une el Task
_backendLeave real fuera del gate, RETIRE revision2/status1 y leases0/índices
eliminados. EOF y su DisconnectCompletion se comprueban después, con SQL original
persistente y last_login actualizado. AccountId0 ya no materializa cuentas al
cerrar el transporte; la cuenta positiva conserva UpdateLoginTime. No se atribuye
a este caso autenticación, persecución/ataque nuevos, memoria liberada ni flujo
S2C completo al EOF. Evidencia y fallos: dossier conectado80.

## Character real, autoridad y recorrido — incremento81

Se acepta el recorrido existente ahora dentro del World.Program/GameService real,
con Create/Save/LoadAccount/full Character.Load y CS TCP originales. Hariharan109
es enemigo por datos originales; OriginFaction permanece null fuera de arena.
Target y ambos gates Basic dejan de exigir ese campo opcional, manteniendo la
facción actual y todos los filtros de vidas/HP/flags/visibilidad/digests. Handoff
Native requiere ObjId asignado antes de serializar, sin saltar otros ZoneChange.

La inmunidad LoggedOn20s permanece; SkillAccepted sólo acredita invocación, y
se exige HP World/H4+S2C/SQL para afirmar daño. EOF une la retirada original;
la misma vida NPC vuelve≤2m y limpia target/aggro/battle. La observación de la cola
worker es readonly, acotada y falla ante gaps; su orden no se confunde con TCP
privado global. Geometría conservadora y309commits están auditados; paridad AI,
física global, loot, login, otros writers/handoff y memoria funcional permanecen
fuera de aceptación. Bootstrap180s y consumidor90s son plazos de laboratorio,
con phaseguards75s/joins originales. Evidencia, advertencias y fallos: dossier81.

## Incremento82 — coste funcional de la aplicación integrada

El recorrido81 pasa tres veces con el mismo código de mecánicas/Go y dos ventanas
5s de observación, antes de crear Character y después de EOF/regreso. El sampler
externo readonly del runner existente liga memoria/CPU a CID, PID/start-time,
exe y SHA de argumentos, y excluye intervalos entre fases. Se une antes del
cleanup de contenedores; fallos o cobertura insuficiente rechazan la medición.

Se acepta coste absoluto acotado: PSS activo mediano por ejecución2032,683MiB
Game/World y45,203MiB Go; SQL168,850MiB aparte. Son medianas de tres medianas,
con captura/Tool habilitados. No equivalen a ahorro Native, vida útil del heap,
pico continuo, capacidad multizone ni coste por NPC. El host es el coste dominante
medido y su retención/carga global es el siguiente bloqueo; ninguna optimización
puede saltar autoridad única, fullLife, geometría, EOF/persistencia o joins. Ver
el dossier82 para dispersión, cgroup separado, entorno y errores conservados.

## Incremento83 — tabla del PAK en lectura con memoria acotada

La misma aplicación/escena pasa tres veces con tabla PAK RO por SubStream y
buffer temporal128KiB. Se comprueba FATLength/Capacity0, índice/2assets idénticos,
vida/daño/EOF/retorno y joins. La API raw explícita y RW/reapertura están cubiertas
por16pruebas focales; no se modifica ningún PAK de cliente ni se amplía autoridad.

Retirar la referencia raw256MiB no prueba reducción PSS: la mediana activa .NET
es2085,489MiB frente2032,683 del82 con rangos solapados. No hay ahorro funcional
Native/global aceptado ni atribución causal de esa diferencia. Se mantiene el
coste completo de host/worker/SQL e instrumentación. El siguiente dato necesario
es heap administrado/reservas/nativo frente a PSS por fase, sin GC forzado; no se
borra ningún catálogo requerido por Skill/Buff/Inventory/localización. Ver dossier83.

## Incremento84 — memoria administrada y vida de transforms AES

El App timeline incorpora metadatos del último GC, estimación managed y asignación
acumulada, con ventana/identidad y contadores antes/después, sin colección forzada.
No acredita live set ni bytes nativos por resta de PSS. En dos ejecuciones con
mismos inputs se preserva el recorrido original y sus joins; la única diferencia
productiva es disponer los dos transforms AES byte[] en éxito y excepción.

Pasaron16tests/PAK real y assets exactos; el IV personalizado sólo tiene revisión
estática específica. No se acepta ahorro residente/performance por una observación
por variante. Las cifras/~2GiB de host y las exclusiones siguen en el dossier84.
El siguiente consumer debe mantener FSM por fullLife y receipts por slot para
varios NPCs, compartiendo datos/workspace; ninguna variante pasiva reemplaza la
aceptación futura de controladores activos y geometría original. Objetivo global abierto.


## Incremento85: dos controladores activos con navegación compartida (2026-12-08)

Aceptado en el App real privado `run-20261208T173459669790Z`: dos guardias
originales8172 (100200/100203), dos Characters canónicos y un único Main0/owner179.
Ambos detectan, persiguen, aplican Basic2 mediante World/Game y regresan≤2m.
El primer EOF conserva la vida/índices y FSM del otro par; después se une el
segundo EOF y el cierre de Main/worker/capturas. El segundo Character ya tiene
HP0 y su guardia puede haber regresado: no se afirma que siga vivo o persiguiendo.

Los controladores guardan home/ruta/fase por referencia de vida completa. Las
respuestas se enrutan a la referencia congelada al emitir, incluso tras ABA;
la retirada elimina sólo esa vida. Los nacimientos correlacionan slot, los14
valores del descriptor, SHA78B y ticket completo antes de publicar World.
Se conserva el default0 del JSON antiguo para los6 metadatos ambient omitidos.

Una sola navegación preparada comparte terreno/modelos, dos bloques originales
061_058/061_059 y un workspace por owner de67296bytes lógicos (2804×24, sin
cabeceras/allocator), sin copiarlo por NPC. Las rutas resultantes sí pertenecen
a cada vida. El segundo spawn cae dentro del AABB conservador de una roca: se
refina exclusivamente row197/physical33/Node35/Mesh34/slot0 con sus1724triángulos
y4frames RNE verificados, todos los materiales y mapas; sus vértices quedan
dentro del AABB original. Los1023otros parts permanecen. Separación XY
conservadora no equivale a cápsula nativa, suelo o colisión dinámica/global.

El verificador existente admite22+14tramos de ruta y sus inversos; repite con
poses H4 iniciales reales y las cadenas de313+57ACK Move aplicados por World
(incluidas paradas), todos separados del conjunto estático configurado. No
sustituye por una recta ni usa el Z del descriptor como altura World.

Go256tests+vet y ELF5f1f026c pasan con fuentes estables. El App Linux compila y
sale0; ambos Characters conservan Create/Save/Load/4C/4E/51/52 originales,
Basic/HP, SQL y EOF. Sólo el primero añade el estímulo53CS anterior. El intento
inicial descubrió que el cliente de prueba omitía el Ping: el watchdog original
30s retiró al segundo Player antes del assert. Se corrige enviando ProxyPing
0x012/nivel2 por el mismo TCP cada10s, con Pong0x013/echo validado, escrituras
serializadas y tarea cancelada/unida antes de EOF. No se toca LastPing, flags
ni relojes directamente. Pasan2+4Ping/Pong reales y aislamiento del otro par.

Mediana PSS activa de este único pase: Go45,297MiB, host compartido2169,057MiB,
MySQL202,304MiB separados; CPU mediana Go0,826% de un núcleo y host10%.
Instrumentación incluida; no es pendiente por NPC, ahorro frente a Native ni
proyección de todas las Zones. Captura512/512unidas,501expiraciones coalescidas
y0timeouts: no se afirma una cadencia nativa50ms. Quedan12housing en la
referencia World dispuesta, con índice mundial vacío; no se atribuye liberaciónGC.

Autor privado: `artifacts/zonego/world-capture-schedule-probe/validation-main0-multi-active-guards-author.json`.
El objetivo global sigue activo, con20tareas y sus estados conservados. El
cohorte mantiene `returned` terminal: falta repetición de encuentros y retirada/
renacimiento de NPC por vida, ampliar mecánicas/población y medir escala.
No hay aceptación de Login/RSA, loot/quests, AI/física global, operación larga
ni despliegue sobre Zones de jugadores. Siguiente trabajo reutiliza estos
componentes para cerrar el ciclo repetido y su identidad; no abre otro harness.


## Incremento86: rearme y sustitución explícita de vida

`returned` deja de ser terminal. El rearme conserva fullRef/home/homeRotation,
spawner, revisión de acción y último reloj de intento. Sólo limpia ruta, target
y presupuestos/resultados locales del encuentro. Los ordinales son correlación
Lab; un SetTarget rechazado por World no consume el siguiente encuentro.
`WorldThreatFactsOwnerStateLab` lee escalares bajo el lock existente, sin clonar
filas: ausente, terminal, revisión vieja o poda por RETIRE no equivalen a vacío
canónico. Stop debe tener ACK exacto y otro H4 posterior a todos los ya consumidos
al recibirlo, movilidad coincidente sin battle/returning y home≤2m. No se añade
cooldown nativo; Lua demuestra salida de return y reactivación de aggro, no cierra
el constructor run_command_set.

Owner reserva admisión y Work bajo una sola gate, arrancando el consumidor
fuera. RetireRequested cierra admisión; Retiring empieza en cabeza FIFO. Move/
Target/Basic ya admitidos conservan la Birth exacta; Remove<=0 reserva retiro
también, incluido-1 del contrato original. El control H5 prueba Move retenido,
retiro posterior, reuso y ACK viejo sin tocar al otro slot; no ejecuta carrera
SceneTarget/delayedBasic ni cubre nuevas propuestas tras solicitar retiro.

`RecreateNpcAsync(slot, retiredReceipt)` requiere retiro previo por Owner con
Unit/life exactas. Une Finished anterior, verifica ausencia World/Directory/normal
y exige token/generación superiores, misma sesión Go y descriptor/ticket exactos.
El ring viejo no puede resolver la nueva vida. Antes de enviar, un fallo restaura
la caché sólo después de soltar recursos y publicar Completion/Finished bajo la
misma gate que usa Stop; no queda cadena de requests por vida. App prueba rechazo
prematuro/restauración, retiro, reuso268 y rechazo del retiro de A sobre B.

Sigue abierta la ventana ACKMove→RETIRE: una propuesta Go nueva puede llegar
con vida vieja aún visible y causar error de protocolo/cierre de owner. Se
reproducirá con otro hold en el mismo admitted-retire; no se declara hot-replace
completo, respawn automático, operación larga ni readiness global.

## Incremento87: propuesta posterior al cierre de admisión

Se cierra la ventana anterior para la Birth exacta en RetireRequested/Retiring:
rechazo canónico sin World work, con secuencia y replay conservados. Pose cero
en ese rechazo expresa ausencia de dato, no estado World. Véase el
[contrato de acciones](go-zone-actions-contract.v1.md#secuencia-retirada-y-efectos-originales)
para el orden TCP/Session que permite clasificar antes de Forget sin historial
terminal. El control H5 conserva el otro NPC y une retiro/reuso/Remove; el App
de dos encuentros pasa. Sigue pendiente retirada con target Scene activo o
Basic realmente diferido; no se amplía el alcance de simulación aceptado.

## Incremento88: target activo al retirar la vida

El App real demuestra retirada de A con target/aggro/battle World confirmados,
limpieza de sus referencias y continuidad del Character/vida/lease/SQL. B nace
por la fábrica original con nueva vida, adquiere ese mismo Player y completa
Basic/EOF/retorno. El handoff del Tool cambia fullLife, watermark y home al primer
H4 de B; no reasigna pose, HP ni target del NPC. Los ACK antiguos siguen ligados
a su request congelado y no reviven la FSM de A. A y B se auditan por separado.
La retirada explícita de una vida activa no acredita muerte, cadáver, loot ni
respawn automático; ese enlace con el scheduler permanece como siguiente trabajo.


## Incremento89: población operativa y cuerpo World

Para el cohorte explícito8172/9075, `scene.death_respawn` habilita una unidad de
población por placement, con reglas originales min0/max1/delay10/10 y ventana
todo el día. La primera vida se solicita explícitamente. La primera observación
H4 muerta confirmada libera población y encola10s; un RETIRE posterior sólo
libera la réplica. Un nacimiento pendiente o ACK de acción bloquea otra emisión.
Duplicados y refs viejas no modifican el nuevo ciclo. La recuperación de un
rechazo World usando el delay fuente es política del adaptador Go; no prueba
el retry nativo de esa respuesta.

World conserva por vida una lease de cadáver separada del pool Go, con presupuesto
`CorpseCapacity`. El tail original de DoDie certifica la muerte; el hook de loot
interno no puede adelantarla. FinalDeadH4+ACK precede a ReplicaOnly RETIRE y
liberación del slot operativo. Se conservan Unit, fuente/autoridad, cuerpo normal
y ObjectId hasta `Npc.Despawn` original, incluidas actualizaciones de loot.
La expiración limpia World y libera el ID por el guard Released de la Birth,
sin segundo RETIRE ni segunda liberación de población. Stop conserva la misma
propiedad y limpieza o cuarentena ante fallo; no presenta Stop como expiración.
No se aceptan por esta escena todos los órdenes de fallo o concurrencia.

Host observa la reposición sin enviar request_birth: correlación de ticket11,
slot, descriptor14, SHA78 y predecessor; publicación sólo después de comprobar
World/Directory/life y raw78 exactos. El TCS por request automático es transitorio,
no almacena un segundo actor tras publicar. Automáticos no toman el semáforo de
controles manuales ni esperan recibos viejos en el ring acotado. Stop cierra
admisión, cancela y une los límites Finished/Completion antes de desmontar hooks.

El original nativo ancla población en393452D0→39345220→39344AA0→393438D0.
El anclaje Go observable es su primer H4 muerto; no se atribuye igualdad de
latencia ni de reloj con el proceso nativo. El corpse20s+300si loot es política
World conservada; sólo20s sin loot fue probado. La carrera forced-retire/DoDie
sigue failclosed y requiere el siguiente control de retirada World completa.
Véanse [recorrido y límites](PROGRESS.md#incremento89-muerte-real-y-reposición-independiente-del-cadáver-2026-12-08).


## Incremento90: muerte que gana a una retirada FULL reservada

La intención de `RetireNpcAsync(ticket, exactNpc, fullLife)` se registra junto
con la Task del Work bajo el mismo lock de admisión. Requested por sí solo no
autoriza una claim: puede provenir de fallo o revocación. Sólo una reserva FULL
exacta pendiente admite el tail completado de muerte pese a Requested/Retiring.
Conserva la lease para certificar el final H4 y no encola otro Work.

El Work elige vivo/remoción dentro de una sola entrada World, sin una ventana
entre precheck vivo y borrado. Si hay muerte certificada, captura el H4 final,
espera su ACK fuera del gate y ejecuta después la retirada WorldLifeEnded y su
limpieza original. Lease y cola se quitan tras el recibo exacto sin Expired++.
Forget limpia intención/Task; los fallos conservan la ruta de reparación existente.

Host captura la Task del mismo Work durante el tail antes de Forget. Instalar
la espera no ejecuta getters/capture en ese stack: la continuación automática
cede y usa el gate físico. Éxito de esa Task acredita retirada completa; la espera
no exige que el entero ObjId continúe libre si ya está ligada una vida nueva.
La publicación de B conserva todos sus guards de ticket/fullLife/raw78.
No se retiene otro mapa de vidas terminales ni un resultado Unit en la Task.

[Control y evidencia](PROGRESS.md#incremento90-retirada-completa-concurrente-con-muerte-2026-12-08):
098 es Decode inyectado y054 es TCP. El orden typed DeadH4ACK/RETIRE se apoya en
el await productivo; no se presenta como captura raw de todos los canales.
La reposición automática de un retiro vivo sin muerte sigue pendiente en Host.


## Incremento91: observar la reserva FULL antes de ejecutarla

El observador interno de Owner recibe fullLife y la misma Task ya reservada
por RetireNpcAsync. Se captura bajo el monitor; se invoca fuera de él. El Work
observado espera Ready RCS antes de RetireAsync, incluso con consumidor previo
activo. Callback y barrera no crean otra cola ni resultado Unit. Si el callback
falla, Ready termina fallada y el FIFO conserva la Task y el cierre habitual;
no se pierde un Work ya admitido por lanzar después de reservarlo.

El callback de Host instala el mismo Automatic request sin exigir un cadáver
para una reserva FULL certificada. TAIL, observer y Recreate coalescen por el
Predecessor exacto. La continuación cede antes de esperar esa Task/World y aplica
los mismos guards de ausencia/nueva vida y publicación de B de90. En Stop, el
callback puede declinar sin faultar Ready: el Work sigue unido por Owner.Drain.
El observador se valida/desinstala sólo tras OwnerClosed; un fallo de cleanup
retiene la propiedad y la fence. Las condiciones sin suscriptor no cambian.

[Recorrido y alcance](PROGRESS.md#incremento91-reposición-automática-tras-retiro-vivo-2026-12-08):
A viva→fullRetire→alive_retire_release10s→B con nueva vida y mismo Player.
No se fabrica una muerte/corpse, ni otro request_birth, ni un recibo por ID.

### Continuación de combate, incremento92

La fase `damage_observed` ya no termina un encuentro con un objetivo vivo.
Conserva un evento por delta aceptado/observado, consume su ACK una sola vez y
retoma `chasing` con las mismas vidas/ancla. Cada propuesta toma HP/revisión
actuales. El contador booleano de primer daño no suprime los impactos siguientes.
Los contadores diagnósticos se saturan sin cerrar encuentros a128/16; pending1,
frescura, deadline, retiro y Clear/return por muerte/invisibilidad permanecen.
`NoChange` conserva el backoff y no incrementa usos aceptados ni daños. La espera
sin descenso HP sigue acotada por2s; no inventa un hit para continuar.

Aceptado sobre Character original nivel55, MaxHP10758 y GodModefalse: dos Basic
originales con HP positivo, mismo fullLife/TCP, EOF/SQL HP8330 y retorno1,9775m.
Cada delta queda dentro del siguiente Basic ACKpair; no se usa la lectura conjunta
de un reporte/HP como prueba de ausencia de una aplicación aún sin Finish.
274 tests+vet y dos aplicaciones reales, incluida retirada viva→B automática,
con geometría de311/622 segmentos y Stop exit0. [Continuidad](PROGRESS.md#incremento92-combate-continuo-con-vida-y-sesión-originales-2026-12-08).
Esta repetición de Basic2 es política World explícita del cohorte, sin paridad del
selector AI1087 ni sus habilidades Plot/diferidas, Login o coste equivalente.

### Núcleo AI y frontera de ejecución, incremento93

Las definiciones27/1087 originales se compilan una vez y se comparten; los cursores
por vida son valores. El núcleo None0/Sequence1 conserva selección por pesos,
continuación, avance al pretest, espera/reset, nearest f32 y consumo de RNG.
Necesita hechos World calificados; no emite Use, daño o movimiento ni activa
listas en el loop actual. Falta de hechos equivale a Unsupported/propuesta vacía,
con cursor original y DrawsUsed; no a NoPick/Basic ni permiso de ejecución.
Ver [fuentes, pruebas y límites](PROGRESS.md#incremento93-núcleo-de-selección-ai-y-datos-originales-compartidos-2026-12-08).

La siguiente capacidad debe preservar el árbol original: lease de hijo ANTES de
Schedule, reserva de Plot ANTES de Task.Run, tramos síncronos bajo World y awaits
fuera del gate; registrar errores capturados y unir tareas reales al cerrar.
No reutilizar una lease de una sola aplicación para todo el árbol. El receipt de
Use/aplicación y el Drain completo tienen fronteras distintas; el cursor nativo
avanza antes del ACK World, no al terminar todos los descendientes.

El proveedor no puede invocar Skill.Use como preview ni identificar cooldown
nativo con remaining>0 sin cerrar su contrato. El controlador de39552 sigue
fuera de la aceptación: World lo omite en ZoneMirror y Go aún no acredita ese
movimiento. Se conservan efectos, chance y temporizadores originales, sin optar
por una skill más sencilla para eludir hijos, Plot o Leap.

### Familias de ejecución World, incremento94

`IGameSkillExecutionLease` reserva un nodo por Skill antes del Schedule original
de sus hijos. El grupo reserva y une también el Task real de cada Plot; sus
tramos síncronos usan el mismo World y sus esperas quedan fuera del gate. Use y
aplicación tienen receipts propios; Drain incluye todos los descendientes y
los cierres de scheduling. El owner los une al retirar NPC, Player o conexión.
No se espera ese Drain para decidir el avance del cursor AI.

Una tarea hija liberada conserva su marca opt-in y queda inerte ante callbacks
tardíos. El Plot completa su rama de timeline tras unir su Task, incluso si la
cancelación impidió crear PlotState; completar antes reciclaría un ID todavía
usado y omitirlo retendría al actor. La limpieza comprueba referencias y vidas
en los bindings locales conservados: perder readiness de transporte no impide
cerrar antes del unlink. Un fallo propaga el cierre y no certifica éxito.

Aceptado para20276/Plot687,39547→39548,39549→39550→39551 y aplicación39552,
con originales casting0/channel0 y sin grafos de canal. No se amplía el wire
Basic2 ni se activa AI. Se preserva CanCreateController: el movimiento Leap no
queda aceptado. El perfil de cancelación de canales requiere otra clausura.
[Pruebas y alcance](PROGRESS.md#incremento94-familias-de-ejecución-world-y-cierre-original-2026-12-08).

### Frontera de hechos AI, incremento95

Los words de rango sólo se producen desde resultados enteros originales de
modificadores17/2 calificados por plantilla/arma y vidas. No acreditan geometría,
raycast ni permiso de ejecución. PeekActivity es una lectura World en UTC, sin
prune/timers/refresh; conserva el predicado estricto de250ms y requiere exclusión
de escritores para el par own/tag. No traduce contadores nativos o GCD.

El perfil de listas sólo admite time[0,0], predicado que nunca rechaza elapsed
uint32; no requiere ni inventa ese reloj. Ventanas adicionales son Unsupported.
El enlace completo PushGoal→flags del caller y la traducción de atención CryAI
permanecen sin acreditar: no se fuerza FlagsKnown ni se sustituye el finalizador
por World.SetTarget. [Pruebas y alcance](PROGRESS.md#incremento95-rangos-nativos-y-consulta-pura-de-cooldowns-2026-12-08).

### Perfil de caller calificado, incremento96

Load schema2 exige phase_base/useskill/blocking/flags7 con los hashes originales
Lua/CryAction/CryAI; un Compile de definiciones conserva caller desconocido.
PhaseBaseCallerFlagsLab entrega sólo metadatos compartidos del pipe: bits0/2
y argumento6 constante1. El consumidor aún debe demostrar activación del pipe,
fase, target y pretest por vida; el getter no modifica ni autoriza esos hechos.
[Evidencia original y pruebas](PROGRESS.md#incremento96-flags-del-caller-desde-el-lua-original-2026-12-08).

### Enteros de modificadores, incremento97

ResolveAIModifierIntegerLab recibe los acumuladores originales ya calificados:
valor entero64 y factor porcentual entero32 inicial100. Preserva ADD64, bypass
exacto100, MULSD con0.01f promovida, CVTT64 y clamp; no descubre modificadores
aplicables ni traduce doubles World arbitrarios. Sus salidas alimentan el
transformador f32 de95. [Fuentes y pruebas](PROGRESS.md#incremento97-aritmética-original-de-los-modificadores-de-rango-2026-12-08).
La distancia aún exige tipos/shapes originales; el dispatch4x4 conocido no
acredita una fórmula de distancia universal ni permiso de ejecución.

### Geometría de AimSphere, incremento98

La entrada contiene centros WORLD ya transformados/redondeados f32 y radios
escalados f32, calificados por el productor con vidas/pose/modelo vigentes.
La fórmula0→0 conserva radios sumadosf32, cálculo f64 y resultadof32 negativo
en solapamiento. El scan conserva FLT_MAX, mínimo estricto y early-return por
mínimo<threshold. No deriva cuerpos a partir de Radius/posición por su nombre,
ni aporta raycast, altura, ángulo o permiso de Use. Otros shapes y más de50
esferas quedan fuera de este perfil explícito, sin inferir un límite nativo
universal. [Pruebas y frontera World](PROGRESS.md#incremento98-distancia-de-aimsphere-y-orden-original-2026-12-08).

### Snapshot de AimSphere World por vida, incremento99

CaptureActorAimPairAsync sólo lee en el dispatcher World existente. Entrega
words de esferas/modelo, postura/animación, ticket, vidas, revisiones y digest
del par cuando el valor actual coincide con el hash del H4 confirmado. El
predecesor viene del ACK, nunca de revision-1. No retiene Unit/poses ni concede
un permiso de Skill.Use o un hecho de ray/altura/ángulo resuelto.

WorldNoCharacterInstanceYaw es un dominio explícito del host sin instancia
nativa de personaje: esfera local(0,0,height), escala y redondeos originales,
pose raíz World. Admite None y el estado de animación de reposo de Npc, que
conserva y vuelve a comprobar. Parents, pitch/roll, big/add_box y otros estados
quedan fuera. No certifica el ajuste de raíz de un esqueleto retail poblado.
El consumidor futuro debe revalidar vidas, modelo/forma/postura y estado al usar
el valor; H4 no contiene un compromiso nuevo de esos campos geométricos.
[Pruebas y límites](PROGRESS.md#incremento99-cuerpos-world-actuales-por-vida-2026-12-08).

### Pretest esférico y metadatos compartidos, incremento100

El plan schema3 almacena una sola definición estática por raíz referenciada;
SkillGeometryDefinitionLab retorna una copia. No concede RangeKnown/AngleKnown,
fase ni NativeTestCode. Metadatos faltantes/null, duplicados o de procedencia
ajena no se sustituyen por defaults. La plantilla base de fallback todavía
requiere su mapping real; no se agrega Basic2 por conveniencia.

EvaluateAISphereGeometryLab consume formas/rangos efectivos calificados y
aplica el componente geométrico del contexto AI0x877. Su código es parcial:
no sustituye validaciones anteriores de source/target o autorización World.
La consulta RayQuery conserva origin/delta f32, mask7/107, flags0x2048f y capacidad1.
El provider síncrono debe estar ligado al mismo par vivo, excluir sus entidades
físicas si existen y acreditar cobertura/selección. No se retienen callbacks.
Unknown/error permanece Unsupported; los providers simulados de tests no son
raycasts de World. Conos direccionales y fallback diminuto no quedan calificados.
[Fuentes, pruebas y alcance](PROGRESS.md#incremento100-datos-compartidos-y-pretest-esférico-2026-12-08).


### Espera por ruta no disponible (incremento118)

En la cohorte Scene actual, ErrNoRoute/ErrSearchLimit y la separación estática
no admitida del plan producen `scene.route_block`, no una acción ni el cierre
del worker. `reason`, `target` (GoActorRef completo), `start` y `goal` describen
el rechazo; el evento se emite al cambiar estado/entradas, no por cada H4.
La fase y las relaciones World no se fabrican. Antes de replanificar se descarta
la ruta anterior, incluso si el nuevo resultado es fatal. El cache es un único
valor por NPC, sobre vida completa del destino, pose inicial/meta, escala,
modelo y stance; la geometría/configuración compartida permanece inmutable.
Sólo cambiar esas entradas permite repetir una consulta rechazada. Reset,
retirada exacta y cierre invalidan el cache; una vida con ID reutilizado no lo
hereda. HP/revisión/tiempo solos no autorizan otro intento. Fuentes/modelos/
configuración/protocolo inválidos siguen fallando; no se convierten en Clear.
Esto no extiende cobertura a colisión dinámica o terreno no soportado.
La planificación precede la lectura Aim en adquisición; la lectura real y sus
fences vigentes siguen siendo obligatorios antes de adquirir/atacar cuando
existe la fuente estática instalada. Ningún resultado de ruta autoriza Move/Use.


### Confirmación de consumo de movilidad (incremento136)

La movilidad privada SceneV6 usa el mismo cuerpo144 AA10ZMF1 en ambos
sentidos. Go devuelve el valor exacto después de dar al NPC de esa vida una
oportunidad de decisión. Si necesita lecturas Aim/Level asíncronas, conserva
una única captura pendiente hasta consumir sus respuestas bajo el mismo H4;
no avanza ni usa una lectura de otra revisión. Si propone una acción, escribe
primero esa solicitud y después el eco, sin esperar el resultado de la acción. El receptor reserva
la acción en la cola del propietario antes de liberar la captura que esperaba
el eco. Esperar el resultado antes del eco bloquearía esa misma cola.

World confirma primero el H4 de todos los actores del lote acotado, incluido
el jugador, y sólo después publica movilidad y espera decisiones. Así una
adquisición no queda detrás de una captura del jugador que el mismo pump
todavía debía publicar. Las lecturas y commits conservan su par exacto.

World mantiene un único recibo pendiente por productor serializado, con vida,
asignación, revisión y valor exactos; utiliza el plazo y barrido de recibos
existentes. Desconexión, retirada incompatible o cierre resuelven la espera con
error y retiran sus referencias. No se crean timers por NPC ni snapshots de
Unit. Las decisiones de escena se ejecutan al consumir la movilidad de esa
vida, independientes del cursor de otro NPC, antes de confirmar su consumo.

El eco no confirma desplazamiento ni concede autoridad. Cada Move conserva las
validaciones World de revisión/digest actuales, vida, CC/controlador, postura,
CanTurn y velocidad/cadencia. Los cambios externos aún pueden rechazar una
propuesta. Este orden es una decisión del protocolo privado Go/World, no una
regla atribuida al motor original; requiere actualizar ambos extremos juntos.
Los ACK H3/H4 también tienen cuerpo144: el lector debe distinguir sus opcodes.
El Game wire externo conserva sus bytes. Las dos aceptaciones originales
(backoff y regreso largo), con ambos guardias y las cuatro sesiones/SQL/EOF,
pasaron por separado sobre los mismos binarios de producción. Consultar
PROGRESS para evidencia, límites y el alcance del protocolo privado.


### Definición compartida de roaming original (incremento145)

`solo-roaming-model10-v1` compila una única definición desde la SQLite completa
r575 SHA87531, con AI13 `roaming`, modelo10, parámetro0 ausente, Base2,
noagresión, strafe activo, delay+0, activación permanente desactivada y
parámetro cliente0 explícitos. Excluye cualquier plantilla con filas NpSkill;
no interpreta una lista desconocida o NULL como vacía. La fuente actual contiene
158 plantillas y registra las 17 exclusiones por skills adicionales. Se conserva
el compilador anterior y su artefacto histórico de3497.

Content verifica el SHA exacto, conserva sólo un vector inmutable de IDs y
comparte su referencia entre configuraciones del catálogo. Cada alias de asset
se verifica antes de reutilizarla. No crea otro grafo NPC ni estado por vida.
El preflight vuelve a comprobar campos explícitos y pertenencia/escala del
spawner en el catálogo compartido; no concede colisión, posición, facción,
selección, ataque ni propiedad de una Zone. La preparación completa mantiene
los gates separados de navegación, terreno, estáticos y reglas de población.

El perfil idle existente puede consumir esa definición sin fijar una plantilla
o Zone por número. La rama reactiva conserva el descriptor original
3497/27103/3394 y owner179 hasta calificar su consumidor World para otras
plantillas. Su fuente compartida no amplía derechos de combate. Las pruebas de
3626/4643/3523 owner178 certifican datos y pertenencia al spawner, no una escena
integrada: requiere su celda014013/nav059053 y comprobar su facción real. No se
sustituye por otro spawn del3497 ni se altera su facción para obtener un positivo.


### Calificación World de la cohorte compartida (incremento146)

World comprueba el perfil original actual antes de seleccionar un objetivo,
admitir Basic y aplicar su cuerpo: identidad de plantilla/modelo, AI13 roaming,
param0 explícitamente ausente, client-param0 conocido, Base2, noagresión,
strafe, delay+0 y noalways. El loader conserva presencia y tipos originales
por plantilla compartida; los defaults CLR/getters no acreditan esos hechos.
La ausencia de NpSkills sólo vale después de completar su SELECT original y
se contrasta además con las skills actualmente ligadas a la plantilla. No se
copia otro catálogo por NPC. NULL, columna ausente o recarga fallida revocan
la calificación. Se conserva el error de carga real cuando corresponde.

Las nuevas plantillas requieren crédito H3 certificado y los fences actuales
de vida/stream/revisión/digest. La compatibilidad ZSR1 del3497 también exige
la calificación; otras plantillas no la heredan. Guard8172 mantiene su rama.
No se sustituyen World.CanAttack, visibilidad, leases ni Skill.Use. La limpieza
de una relación fuente/jugador exacta depende de su ownership, incluso cuando
una modificación actual de plantilla/skills ya impide combatir; no deja crédito
varado por haber perdido la elegibilidad. El rango real del arma y la geometría
siguen siendo gates separados antes de activar combate para otro NPC.

La celda014013 dispone de una fuente compilada propia con sus 3.183 registros
y 4.227 partes, incluyendo las 24 poses alineadas al terreno. Se reutiliza la
política inicial de agua/roads y el filtro auxiliar previamente calificado.
Para las dos esferas observadas se verificaron el materializador Physics
RVA1aeac0 y el getter RVA38cb0 contra el PE SHA b558cd33; la caja archivada
coincide con sus centros/radios y se aplica el proyector RNE existente. El lector
raw4/5 conserva su contrato anterior. Las fuentes vacías se restringen a los
productores del archivo compilado, incluidos todos sus LODs presentes, con
slots/materiales comprobados y sin callbacks/runtime externo. Esto no acredita
NativeEligibility ni ausencia global de colisión en el motor retail.
La fuente de 1.761.312 bytes aún requiere su validación Go y una escena World
para el nuevo NPC: compilar estos datos no concede activación ni ahorro de RAM.


### Incremento147: source3626/owner178 integrado, alcance protegido

La evidencia App run-20261210T095203982739Z integra un tercer owner178 en el
mismo Main0/worker y conserva179/142. Su NPC3626/spawn4643/type3523 usa punto,
modelo10, celda014013, nav059053 y facción originales. El preflight Go usa el
mismo prepareRuntimeSceneGroup y planner productivos; no sustituye actores World.
La observación posterior demuestra movimientos/ACK de la misma vida, sin
provocación ni acciones de combate, y retiro/EOF/SQL exactos.

La negativa de daño exige simultáneamente LoggedOn expirado, distancia
shape-to-shape dentro de la banda original Skill.Use, SCSkillFired del par
Player/NPC tras su CS, HP intacto y ausencia de aggro/combate. El original
World.CanAttack protege la facción101/madre148 en zona148. No se reescribe esa
regla ni se usa la prueba para autorizar combate reactivo del3626. La guardia
actual de fuente/skills y todos los fences de ownership se conservan.

Los límites Tool de captura64MiB/32.768eventos y consumer210s sólo aplican al
App de tres owners; el ring productivo, la cadencia y las mecánicas no cambian.
Se preservan las regresiones3497 retarget/EOF/regreso, ambos8172 y seis
sesiones canónicas. No se amplían por ello NativeEligibility, protocolo Login,
AI global, escala ni equivalencia de memoria.


### Incremento148: definición armada compartida y actor1599 real

La fuente Basic4 SHA44516415214cdf31078c62fa7ab2563e49c58712699dbce1742dd92882b7cbef
es un subconjunto21 del idle158 con las mismas condiciones AI13/model10/param0,
NpSkills vacías y caller idle. El compilador original añade joins explícitos
Npc→pack→mainhand→item_weapon→holdable y exige Basic2/slot15, min0/max4.
Desconocido no equivale a sin arma;137 fuentes sin arma no ganan este perfil.
Su vector/caché inmutable es independiente del idle completo. La admisión
reactiva compartida exige este hash y membresía/catálogo/spawner válidos;
el source idle completo no pierde su fence histórico3497. World revalida
el arma explícita actual0..4 junto con sus fences de crédito/vida y las
comprobaciones originales de target/skill. Limpieza e idle no dependen del arma.

App run-20261210T104908346114Z demuestra la fuente1599/36555/1575 owner149
original, Character.Create29, Damage/Target/Basic con autoridad World/Game,
persecución confirmada, EOF, regreso traducido24pasos/2.0854762m, RETIRE y SQL.
No se fuerza hostilidad, stats, pose o skills del NPC. El caso no ejecuta
retarget de dos fuentes para1599: esa regresión pertenece al3497 y se conserva
por separado. Ambos8172 y el cierre de los tres owners también pasan.

La misma escena usa físico012011/nav050045 y una propuesta Player del nodo981
calificada por el planner con separación bidireccional; no es un sorteo NPC.
El perfil mixto conserva los seis triángulos exactamente colapsados como
filas excluidas, no como área o portal. No cambia la fuente raw ni la política
estricta. El source v2 sin auxiliares no puede declarar el binding fir v3.
Nada de esto acredita NativeWorld completa, activación/población equivalente,
Login, escala o ahorro funcional de memoria.

### Incremento149: lifecycle roaming original por slot

El3497/27103/type3394 comparte owner179 con8172, con selección de población
por binding. Cada tipo conserva sus Rules originales inmutables; cada slot
habilitado usa el controller/cola existente y el loop del owner. Slots sin
population no adquieren timers ni nacimientos automáticos. El primer H4 Dead
confirmado ancla el delay fijo50s; RETIRE no lo reinicia. World aplica la misma
selección por slot, sin activar al hermano deshabilitado.

Focal `run-20261210T120733255685Z`: Create4/acceso0 y CS Basic2 originales,
cadáver reclamado, H4/ReplicaRETIRE, due+50000 y request+50038ms, vida B nueva,
primer ciclo roaming, EOF/SQL, caducidad original320s y retirada B. La traza Tool
termina tras la sesión canónica; captura/World/worker siguen vivos durante la
caducidad, comprobada por la propiedad World exacta. No se recrean ni retiman
A/B para fabricar el positivo. Stop cancela el siguiente trabajo de población.

Autoataque programado opt-in y CS/Go comparten el gate del mismo World. El
marcador terminal Game impide reañadir aggro después de DoDie; no se suprime el
validador estricto del cadáver. Control negativo256 y Go401/vet/build pasan.
Default `run-20261210T121801151424Z` conserva seis sesiones y sus cierres.
Focal no acredita los escenarios omitidos, física/AI completa, population
equivalente, lifecycle1599/85s ni ahorro funcional de RAM. Preflight y los demás
dispatch focales siguen pendientes de aceptación según el plan vigente.

## Preflight de fuentes — incremento 150

`zoneworker --lab-preflight-runtime PATH` comparte `prepareZoneRuntime` con el
arranque conectado: validación estricta de configuración, contenido, escenas y
spawns. Devuelve los descriptores originales, la política y el Basic/rango ya
validados; no abre transportes ni simula actores. No concede autoridad de World
ni aceptación de escenas. La preparación canónica del Tool comparte el validador
de adquisición original con la sesión viva; ésta exige además coincidencia del
nivel NPC con la fuente y conserva las verificaciones vivas originales.

`--preflight-only` en el runner utiliza ese CLI y el `ReadPlans` original del
host. No llama Program/Main0 ni inicia MySQL. La relación de facciones y equipo
se comprueba como referencias de datos; la autorización de ataque y el equipo
actual permanecen bajo World/Game. Evidencia: incremento150,
`preflight-validation.v3.json`; un rechazo esperado no se presenta como escena
positiva. Las escenas focales registran sólo lo realmente ejecutado.

Esta primera versión requiere el cohorte canónico source137 calificado; rechaza
otros perfiles de personaje antes de compilar. El SDK recibe nombre/etiqueta
propios y su ausencia se verifica incluso tras rechazo o timeout, usando el
mismo cierre del runner. El deadline preflight está limitado a 180 s.
