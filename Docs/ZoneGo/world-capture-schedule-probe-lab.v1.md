# Productor periódico World — prueba conectada68

Base HEAD67 `bbcca4ab119443f2e0f71bdac72376a694a750b0`. La herramienta nueva
`Tools/AA10GoWorldCaptureScheduleProbe` prueba CaptureSchedule, PumpWorld y
lifecycle contra Commons/TCP y el CLI Go reales. Es DATA sintético129 con dos
WorldInstance reales7/8 y claves normal7/runtime7 y8/8; no usa el alias0→7.
No ejecuta la navegación179 ni habilita Program, login, servicios o ZoneLoaded.

## Pase del productor

`world-capture-schedule-probe/run-20261207T190351040728Z` terminó exit0 en109.62s,
un build FullWorld Linux con cinco overlays de producción C# y seis archivos
del Tool. Pasaron158 comprobaciones: healthy64, clock-phase28, slow-dispatch22,
timeout22 y peer-loss22. El caso healthy incluye un segundo worker con ticket y
epoch nuevos: seis procesos Go en total,23 nacimientos,451frames y280eventos
JSONL observados. Los conteos de heartbeats/frames describen este pase, no una
frecuencia ni un contrato fijo.

El CLI se reutilizó sin rebuild: SHA
`fa7277ca423ef16e838a77ae5c6073b51a4073d0856e3703143cbfebb5168096`,
proof Go207/84 registrados de Root. Ese207 no se suma a158 como pruebas nuevas
del SDK. No se repiten los316 checks H5 anteriores ni las campañas de fuzz.
Las fuentes Tool/C#/Go y los58 archivos ajenos permanecieron iguales antes y
después. El contenedor usa SDK fijado, CPU2/RAM3GiB, rednone, capdropALL,
fuentes/assemblies temporales enRAM y sólo logs/hashes/JSON persistentes.

Compilación:0errores/154warnings, ninguno del Tool. Son153 compartidos previos
y CS8602 nuevo en GameNpcMovementEligibilityLab.cs58 (nullable model/stance).
Ese helper se compiló, pero su política de elegibilidad NO se ejercitó en este
pase. No se silencia el warning ni se le atribuye una aceptación funcional.

El log de runtime contiene cinco líneas ERROR de ZoneGameDataRootResolver:
una por proceso C# de escenario, por no configurar el catálogo de spawners
externo de DATA129. El bootstrap emite SpawnerList vacío; los nacimientos de
este fixture vienen de los descriptores explícitos del controlador. No se
afirma runtime ERROR0 ni restauración real del catálogo de población. Es un
baseline conocido del entorno de prueba, distinto de los cero errores del compilador.

## Qué se observó

- Fábrica original, Join/Hello y matching normal/H5 crean dos NPC por owner.
  Un owner7 con receipt retenido no impide los pumps/ACK de owner8.
- Pump manual concurrente retorna el mismo Task; un registro de techo1 rechaza
  un pump2 antes de coalescer. También rechaza inscribir techo1 sobre un pump2
  ya admitido. Límites de opciones, ticket obsoleto y doble registro se comprueban
  sin crear otro productor.
- El receipt H4 real retenido mantiene un solo pump. Se modifica HP/pose del NPC
  mediante el dispatcher de fixture mientras el await de red está fuera de él;
  una captura posterior replica esos valores al store real Go.
- Stop y Dispose durante el receipt retenido no abandonan el trabajo. Después
  de completarlo, el registro puede reemplazarse; Dispose del registro viejo no
  borra el nuevo. Stop/Dispose no retiran NPC ni devuelven autoridad a legacy.
- TimeProvider controlado, con PeriodicTimer/World/TCP reales, contrasta fase
  rápida y lenta: ticks80/160ms, retención hasta360ms, una expiración coalescida,
  captura siguiente400ms y otro tick sano480ms. Se deja asentar la continuación
  real antes de avanzar el reloj: tiempo virtual pasado no significa que el
  otro hilo ya lo observó. No es una cadencia nativa ni productiva demostrada.
- Un dispatcher provisionado lento deja Drain pendiente hasta liberar su tarea
  real. Timeout del pump y pérdida real del peer revocan/limpian ambos owners;
  las tareas/fallos de los productores se reúnen y observan.
- Retiro exacto, nueva Unit/token con mismoID y callbacks Stop/Dispose viejos
  preservan la vida nueva. Se retiene un Task de retiro terminado y se comprueba
  la recolección de una pareja WeakReference Unit/Source con supervivientes vivos;
  es un gate acotado del fixture, no prueba de todo el heap World.
- Rejoin real sobre los mismos endpoints crea nuevo ticket/generación/epoch;
  el productor del owner anterior no puede inscribirse en la asignación nueva.

Los controles sólo activan owners y solicitan nacimientos. Hay cero requests
H5 de acción en los frames. Los cambios de pose/HP mencionados son DATA de
prueba directos, no DamageEffect, movimiento autónomo ni navegación admitida.
El dispatcher serial es explícitamente provisionado: no se afirma que excluya
por sí solo todos los escritores del World productivo.

## Procedencia y fallos conservados

Se enlazan cinco helpers existentes por CompileLink. Se compila el blob HEAD67
inmutable. ActionsTcpProxy.cs está enLF en Git (SHA67da13…) yCRLF en la copia de
trabajo (SHAbd7cd1…): el manifest registra ambas identidades, verifica que sólo
difieren en EOL y comprueba los bytes compilados del TAR. No se modifica el helper
histórico. Los otros cuatro enlaces son byteexact también en la copia de trabajo.

El preflight inicial se detuvo por ese EOL antes de arrancar SDK; su diagnóstico
es `preflight-link-eol-failure.json`. El SDK de `run-20261207T190158448985Z`
falló sólo al compilar el Tool por un using de Server omitido: ningún caso de
runtime se ejecutó. Ambos fallos quedan separados del pase158 actual.

`AAEMU_ZONE_OBJID_HOLD_MS=0` se fija sólo en el contenedor antes de usar el tipo;
no se acepta el hold predeterminado de60000ms. Nada de este pase cierra loot,
combate, AI/target, geometría, rendimiento con población equivalente o ahorro
funcional de RAM de una Zone.

## Siguiente frontera

El inventario privado `npc-autonomous-probe-frontier` conserva los dos placements,
rutas, terrain y modelos originales179 y su mapping propuesto7/8. Su positivo
permanece **BlockedGeometry**: no se sustituye por una recta, Zconstante, nav2D
sin colisión ni un miss sobre cobertura parcial.

En el pase158 la política EnableAutonomousMovementPolicy y el helper Game de
CC/modelo/stance/MoveSpeedMul sólo se compilaron; no se ejecutaron sus gates.
Los suplementos25/87 descritos abajo prueban por separado Stop+Drain sin
Dispose y ocho acciones de elegibilidad World. No aceptan navegación ni se
reetiquetan como ejecuciones adicionales del pase158.


## Suplementos separados: registro y gates World

El build de `run-20261207T191748622036Z` compiló sin errores y ejecutó primero
Stop/Drain:25 comprobaciones pasaron. Tras Stop+Drain, SIN Dispose, Start y un
Pump superior al techo siguen rechazados; Pump1 es válido y el otro owner
progresa. Dispose libera el registro y un Dispose viejo no borra el nuevo.
Este resultado queda ligado a sus siete fuentes Tool y método exactos. El
mismo proceso de orquestación falló después en Eligibility: la fixture no había
inicializado BuffGameData y su cleanup RemoveEffect ocultó la excepción previa.
No se presenta ese SDK completo como PASS ni se aceptan casos Eligibility de él.
El cuerpo StopDrain se conserva en la fuente actual; no se volvió a ejecutarlo.

Se corrigió sólo DATA del helper de prueba: tres tablas SQLite en memoria
vacías alimentan BuffGameData.Load/PostLoad originales, antes de AddBuff.
Se restauran los cinco campos DATA previos; no se sustituyen getters. El helper
captura la excepción primaria y cualquier error de cleanup por separado.
`Eligibility.cs` está ahora versionado en el Tool y compila normalmente: no
requiere una variante de build ni código privado. Sólo el slice original de
modelos/stances permanece externo, fijado por SHA y montado en lectura sola.
El comentario inicial de procedencia del helper conserva su etapa privada;
la inclusión efectiva actual es la normal del proyecto SDK.

`run-20261207T192317357026Z` ejecutó únicamente Eligibility y terminó exit0 en
71.86s:87 comprobaciones totales, de las que70 pertenecen al helper y17 a
preparación/cierre del escenario. No son87+70. Se invocó ocho veces la API World
Owner.ApplyActionAsync directamente: dos positivos con modelo/stance conocidos
y exactamente cero desplazamiento/rotación; seis rechazos por stance ausente,
Root Move/Stop, MoveSpeedMul1.25 y controller Running Move/Stop. Los rechazos
preservaron bits de pose y memo idle. No son solicitudes H5 TCP ni decisiones Go.

Se usó la misma Unit de la fábrica original y su vida real. Los dos ActorModel
y18 game_stances provienen del slice original fijado; la plantilla sintética del escenario129
sigue siendo sintético. Root entra por Buff constructor/AddBuff y sale por
RemoveEffect; el bonus entra/sale por AddBonus/RemoveBonus. El controller Leap
real usa factory/Execute/End: no se inicia TickThread ni se ejecuta Tick mientras
está activo. Se toma CurrentGameStance por su setter original y se prepara una
orientación DATA canónica mediante la conversión original antes del baseline.
No se acredita fanout SC, desplazamiento ni clearance por esos positivos.

El pase87 conserva cuatro observaciones/ACK H4 reales (los otros tres NPC se
incluyen en el pump inicial),70frames y44eventos Go. Hay cero requests H5 y
primary_failure/cleanup_failure son null. Compiló0errores/154warnings, ninguno
del Tool. Su runtime contiene una línea ERROR del mismo resolver de DATA129 ya
descrito, no runtime ERROR0. El SDK anterior contiene dos de esas líneas por
sus dos modos, además de la excepción de fixture conservada. El producer158,
StopDrain25 y Eligibility87 son evidencias separadas: no se repiten las suites
Go ni los casos históricos para sumar aceptación. Todos usan el mismo ELF Go
fa727… y cinco fuentes de producción; los cambios posteriores sólo afectan el
Tool y su orquestación. Los manifests preservan fuentes compiladas y guardas.

Para reproducir el suplemento se usa
`Scripts/RunAa10ZoneGoWorldCaptureProof.py --supplement --mode eligibility`
con el proof Go, freeze C# y slice DATA fijados. `--mode stop-drain` permite
seleccionar ese caso por separado; no se volvió a correr aquí. Los positivos
sin geometría siguen sin aceptar navegación autónoma179, AI, combate, un
scheduler World productivo ni ahorro funcional de RAM.


## Character real en el mismo owner H5, posterior a68

Sobre HEAD68 `7a00cc9a2a93edd763af93c34451ef88a4ae7434`, el modo acotado
`player-scene` reutiliza esta misma herramienta, sus servidores Commons/TCP y
la fábrica NPC original. Un owner tiene capacidad2, una expectativa NPC y una
Character original registrada mediante World.AddObject. La otra copia existe
para comprobar el rechazo por World distinto. No se crea un store de Players,
un servicio, un harness alternativo ni una ruta de login.

La admisión llama Owner.AdmitPlayerAsync(ticket, Character). El writer original
SCUnitStatePacket.WriteWzBody recibe la posición WORLD actual de esa misma Unit;
el Tool coteja los bytes del body7 real contra otra llamada al writer sobre el
mismo estado. No usa el helper PlayerBody histórico con posición fija. Los datos
iniciales siguen siendo DATA sintético129: NPC de la fábrica enWorld7 y Character
a dos metros de su posición actual. Esto no coloca todavía el jugador de la
escena179 ni admite geometría.

`run-20261207T195622521690Z` pasó33 comprobaciones, exit0, en72.50s: un NPC y
un Player distintos conviven en el mismo owner Go. Los cuatro samples/ACK H4
incluyen ambos tipos antes y después de retirar/re-admitir la réplica Player.
Otro World se rechaza sin revocar el owner sano. ReplicaOnly conserva la misma
Character, ObjID y HP en World y mantiene la vida/fuente canónica NPC. La misma
Character reingresa con otro token; una petición nueva con la vida vieja se
rechaza sin retirar la nueva. Hay dos body7,64frames y34eventos Go en este pase.
No hay request_move, ataque ni una prueba de detección por distancia.

Al salir el CLI se observa primero Revoking/Closed del backend y después se
reúne Drain. La captura desprendida prueba la diferencia: tras salir el proceso
el owner aún estaba abierto, y tras la señal/Drain ya estaba cerrado; la misma
Character permanecía indexada conHP1000. El cierre libera sólo la réplica Player;
la fixture quita luego explícitamente sus dos raíces World.RemoveObject y
WorldManager.TryRemoveCharacter originales. WeakReference se recolecta aun
reteniendo tres Tasks públicas terminadas de admisión/retiro/readmisión. Es una
prueba acotada de esas raíces, no del heap completo ni de logout productivo.

El primer pase `run-20261207T195250817649Z` compiló pero falló un check compuesto
al mirar el cierre inmediatamente tras WaitForExit y Drain, antes de observar
el callback de desconexión. No guardó cuál de los tres predicados falló y no
se presenta como aceptado. El segundo pase añadió sólo la barrera causal y
observabilidad del Tool; las dos fuentes de producción permanecieron iguales.

Compilación actual:0errores/154warnings, ninguno del Tool. Hay una línea ERROR
del resolver DATA129 sin catálogo de spawners, igual al entorno anterior: no se
reclama runtime ERROR0 ni restauración de población. Las58 fuentes ajenas y las
fuentes Tool/C# se conservaron. El ELF fa727… se reutiliza sin rebuild: sus324
inputs se cotejan con los blobs publicados HEAD68. La fuente Go de su proof
procede de HEAD67+cinco overlays, ya incluidos en68. El trabajo Go posterior de
planner está expresamente excluido; no se afirma que este SDK ejecute ese WIP
ni que los207 tests Go se hayan repetido. El método admite el proof inmutable
del run, conserva sus bytes y fija el SHA del ELF.

El prerequisito de presencia Player compartida queda probado. Continúan
pendientes detección, persecución, ataque World, retorno, geometría y scheduler
productivo sobre esas mismas vidas; no hay escena autónoma ni ahorro funcional
RAM aceptados. Este paso no reduce el objetivo ni suma suites históricas como
pruebas nuevas.


## Preparación original NPC8172/World179 y Character en el mismo owner

El pase `run-20261207T211154210673Z` termina con 27 comprobaciones, salida0,
compilación0 errores/154 warnings y fuentes/inputs/58ajenos intactos. Se crea
un NPC8172 por la fábrica original dentro de main_world35x38, Zone179/copy7;
copy8 comparte el mismo perfil H5 pero no recibe otro NPC. No se ejecuta el
inicializador sintético129. El XML, HMAP, compact derivado original, catálogo
NPC y combat_sync_event_list.g se montan RO. El catálogo de movimiento queda
fijado por hash, sin consumirse como navegación en esta preparación.

La captura temprana, anterior al constructor Character, conserva pose actual
(15723.93,15080.73,126.298805), HP397392/MP17650, Combat0, sin batalla ni CC ni
controller activo. El modelo10 resuelve ActorModel1/stance73 y escala1.05;
BaseMoveSpeed1.8, MoveSpeedMul1.3 y velocidad efectiva2.34 provienen de getters
originales con equipo225/533, mainhand23644 y buffs3590/6613/29590 instalados.
No se quita el pasivo para satisfacer Mul1. El getter61 DOUBLE vale0, con bits
f64/f32 y conversión integral signed32 exactos; no se afirma equivalencia con
la composición nativa del atributo.

El Character original conserva HP1000/MP500 de su fixture declarada; su
serializer actual recibe la pose World actual sobre el terreno original,
no PlayerBody histórico. Se asignan Faction/OriginFaction149 originales; el
NPC167/mother148 permite CanAttack por la relación original, sin null-faction
fallback. Eso sólo prueba relación válida, no detección ni ataque. Dos tipos
coexisten en el mismo owner y sus dos observaciones/ACK H4 contienen el estado
actual. Se conservan 57frames (41normal/16actor),28eventos Go, un par de cuerpos
NPC normal/H4, body7 Character y un snapshot/ACK H3 vacío. No hay acción H5.

La copia runtime7 recibe InstanceId, posición y después ZoneId por las APIs
originales. El setter Character intenta el handoff129→179 y registra rechazo
porque la fixture no instala RelayCharacterZoneHandoff. No se ha iniciado un
cliente StateWorld/login; el guard original de ReturnToCharacterSelect no
acepta esa transición. Se conserva ese ERROR y no se acepta un handoff,
login, housing ni gameplay readiness. SubZoneManager se construye con los
World/ZoneManager originales, sin cargar un catálogo housing inventado. El
cleanup llama LeaveChannel original y elimina explícitamente los dos índices
fixture tras observar el callback de pérdida y reunir Drain.

El log runtime contiene33 WARN de metadatos item-set ajenos al equipo probado
y4 ERROR: catálogos Temper/Lunagem incompletos, unit_reqs vacío y el handoff
anterior. No se afirma runtime ERROR0, mejora, quests ni catálogo completo.
La fixture excluye sólo cachés persistentes de usuario/merchants que exigen
MySQL; conserva los loaders estáticos y la validación íntegra de478 contratos
summon-mate. La clausura contiene las membresías tagged_buffs originales,
no listas vacías artificiales ni cambios Buffs/Unit/ItemManager.

Los cinco intentos anteriores conservan sus fuentes y fallos: enum_equip_slot,
look-convert, path relativo de policy, membresía EquipmentBuffTag y dependencia
DI SubZoneManager. Los primeros dos no llegaron a crear la escena; el cuarto
intentó la fábrica y el quinto sí completó el nacimiento antes de fallar al
crear el Character. Sólo el sexto acepta esta preparación acotada. El oracle
puro de diez pares se guarda antes de los loaders; su aceptación de primitivas
originales procede del SDK2 fallido y no se vuelve a contar como diez tests
nuevos. Los27 checks actuales no suman los33 Player ni158/25/87 históricos.

Se reutiliza el ELF aceptado fa727… sobre324 inputs cotejados con HEAD68; el
Go posterior de planner/percepción/H6 queda excluido explícitamente. No se ha
reconstruido Go ni repetido una campaña histórica. Preparar estos actores y
replicar sus estados no acepta movimiento, detección, persecución, ataque,
retorno, clearance, equivalencia AI ni ahorro RAM funcional. El objetivo y la
prioridad de la escena integrada siguen pendientes sobre estas mismas vidas.


## Escena integrada privada H6: detección, persecución, Basic2 y retorno

`run-20261207T221535834018Z` termina con392 comprobaciones y salida0 en161,68s,
compilación0 errores/154warnings. Se ejecuta el mismo Tool/Scene sobre HEAD68
con27 overlays C# explícitos y dos CompileLinks de observación acotados. Go235
es un pase previo, no235 tests nuevos del SDK: se reutiliza su ELF0ad9… actual,
con349 inputs cotejados antes/después. No hay otro actor store ni otro CLI.

El NPC8172 original conserva model10/Actor1, equipo225/533, mainhand23644,
pasivo3590, Combat0 y MoveSpeedMul1.3. El Character original se prepara desde
zona0 en World179/copy7 con ParentWorld y setters públicos, altura del terreno
original, Faction/Origin149, World.AddObject y Show originales. CanAttack y
CanSeeTarget dan true; el H4 visible no procede de asignar flags a mano. El
Character conserva HP1000/MP500 de la fixture declarada, sin login ni StateWorld.
No se ejecuta el handoff129→179 que limitaba el setup27 anterior.

Un CaptureSchedule de50ms/budget2 toma getters y estados World. El mismo owner
Go decide target, recorrido, facing, stop y Basic2; el controlador sólo envía
activate/request_birth. Tras damage_observed, el Tool retira la réplica Player
por la API exact-life ReplicaOnly, conservando el Character canónico. Se
observan idle/acquiring/chasing/attacking/waiting_damage/damage_observed/clearing/
returning/stopping_home/confirming_return/returned. No hay request_move,
Skill.Use, DamageEffect directo ni escritura de HP desde el Tool.

Se conservan355 muestras World,3816frames (3619actor/197normal) y2177eventos Go.
Hay866 pares H4/ACK,653 mobility facts y5 pares H3/ACK. De606 requests/ACK H6,
598 son Move:365 Applied y233 RejectedBeforeCommit; un Target y un Clear se
aplican; Basic2 tiene seis peticiones, dos Applied y cuatro rechazadas antes
de commit. Los rechazos no se cuentan como movimiento ni casts ejecutados.
El último LastSceneSkill confirma UseInvoked, resultado original Success,
BodyEntered y Completion sin error/cancelación. El HP World del Character pasa
de1000 a0; ese descenso es independiente del simple ACK de una invocación.

La pose final World está a1,98054m del home observado tras la fábrica y su
ajuste de altura, no del spawnZ previo. CurrentTarget/CurrentAggroTarget quedan
null, IsInBattle false y AggroTable vacío; la source conserva autoridad,
Capturing=true, Unsynced=false, Pending0. El muestreo desprendido registra el
target aggro y las filas; CurrentTarget null también se comprueba directamente
sobre la propiedad original al alcanzar returned. Después se detiene/drain la
captura, se espera el límite propio del CLI y los callbacks de cierre, y se
reúne Drain. Los owners cancelan/drain sus leases antes de detener TaskManager,
TickManager y el dispatcher; Hide y LeaveChannel originales liberan las raíces
de visibilidad/chat del Character antes de quitar sus índices fixture.

El scheduler es TaskManager.Start/TickManager.Initialize original, sólo en
WholeJourney. La lease usa la aplicación original y espera su Completion fuera
del FIFO; no hay Task/Tick falso. Los tres delegates legacy de damage, points y
casting-stopped se comprueban null al arrancar: ésta es una integración privada,
no activación de Program ni permiso de usarla en producción. Los dos helpers
compilados aceptan H6 estricto y budgets explícitos de16384frames/eventos para
90s/50ms; conservan los defaults2048frames/4096eventos y los topes4MiB por canal/
16MiB de JSONL. Las otras tres fuentes CompileLink siguen los blobs HEAD68.

El suelo/navmesh/modelos y las580records/1024parts estáticas configuradas se
leen de inputs originales RO. El segmento directo solapa el obstáculo y Go
sigue una ruta del mismo conjunto configurado; los597 segmentos propuestos
reportados por Go no son597 commits World ni una prueba global de física.
No se acepta equivalencia de flags/AI/foot physics nativos, objetos dinámicos
arbitrarios ni una ruta libre fuera del conjunto estático fijado por hash.

El log tiene34WARN y4ERROR:33 sets ajenos al equipo probado y un LootOwner None;
Temper/Lunagem/unit_reqs incompletos y un death-drop de backpack que encuentra
DoodadManager DI ausente. El código original atrapa ese fallo y continúa death
cleanup. Se observa muerte/daño, pero no se aceptan backpack, corpse, loot, XP,
quests ni recompensa completa. No se ocultan esos límites como runtimeERROR0.
El campo constante movement_or_attack_executed=false de Describe pertenece al
helper de preparación27; no es un contador de ejecución. Las poses, HP, frames
y LastSceneSkill del recorrido actual acreditan la ejecución por separado.

SDK1 del recorrido falló sólo en compilación por BridgeMain omitido del mapa;
SDK2 compiló pero el proxy H5 rechazó el Hello H6 antes del nacimiento. Ambos
se preservan como fallidos. El método ahora coteja cada dependencia declarada
con sus bytes reales del compilador, permite exclusivamente CRLF/LF y exige
overlay explícito para cualquier diferencia de cuerpo. No importa WIP de forma
implícita. Ni los392 checks ni los235 Go incorporan27/33/158/25/87 históricos.
La escena privada conectada queda probada en este perfil; el objetivo completo,
la activación productiva, la cobertura general y el ahorro RAM siguen abiertos.


## Routing del owner y regresión de la escena, base 69

El modo `guard-routing` del mismo Tool terminó con 404 checks, exit0 y
157,806s en `run-20261207T230839348756Z`. La compilación tiene cero errores y
154 warnings. Es una ejecución actual de este modo; no suma los 235 tests Go
históricos ni los 392 checks del recorrido publicado en69. Los cinco cambios
productivos de routing y los cambios del Tool/método permanecieron idénticos
antes y después. El ELF V15 no se reconstruyó: sus 349 inputs se verificaron
tanto contra los blobs Git de base69 como contra el árbol actual; su proof de
compilación sigue declarando la base68 original.

Las APIs originales de PlayerEnterService y Registry se ejercitan con un sink
PacketCapture simulado, no con un servidor Native real. MainWorld resuelve a
runtime7: Native179/copy0 es alias de Go7 y queda bloqueado. El control permitido
es Native179/copy9, sin crear World9 ni otro actor. El probe comprueba el fence
de NPC/Character mientras ambas vidas están admitidas, después del retiro
ReplicaOnly del Player y después del cierre/drain de los owners, conservando
el Character indexado hasta terminar la observación. Aun con primary fallback1,
ForUnit/ForCharacter y las cadenas de fallback no eligen el sink. Los controles
explícitos de copy9/Primary/AnyJoined permanecen disponibles; ForZoneId179 y sus
variantes Joined no atraviesan el fence del destino por defecto Go.

En Zone129 real del XML, una entrada UnitRegistry de conteo sin Game Unit ni
ID asignado impide apropiarse de la población Native7 mediante una reserva
join0. Tras quitar sólo esa metadata se admite la reserva unbound y se verifica
fence runtime7, no8. Otra zona real,133, sirve para contrastar Loaded frente a
Joined: el destino sólo Joined no satisface la ruta Loaded por defecto; el
preferJoined explícito y el fallback allowJoined con env1 conservan su contrato.
El cierre del sink no se presenta como un EOF Native ni como StateClosed real.

El sink y env1 se instalan antes del nacimiento original. Dos callbacks
RelayBuffCreatedToZone del NPC256 se observaron antes de AddObject: ambos
registran factory creation query=true, Indexed=false, RuntimeFenceQuery=true,
destino null y body original39B con SHA. No se reenvía el callback ni se copian
las lambdas de Program. El delegate y la variable de entorno se restauran en
finally. Program se compiló y revisó; su Main no se ejecutó en este laboratorio.
Tampoco se acredita autorización de actores desconocidos por ID ni cobertura
general de consumidores legacy.

La regresión conectada conserva la fábrica8172, Character visible original,
H6, captura periódica y el driver Go autónomo sin comandos Tool por paso. Hay
315 muestras World, 3441 frames (3244actor/197normal) y1948 eventos Go;780 pares
H4/ACK,578 mobility facts y5 pares H3/ACK. Las542 peticiones H6 incluyen536 Move,
un Target, un Clear y cuatro Basic2. Se alcanza returned con los targets y aggro
vacíos, IsInBattle=false y source Capturing/sin Unsynced/Pending0; los owners
terminan cerrados y vacíos antes del cleanup fixture del Character. Los dos
eventos runtime_closed conservan i/o timeout en las lecturas al terminar el
proceso: no se presenta ese cierre como un EOF limpio. Los535
segmentos propuestos reportados por Go no son535 commits ni física global.

Los dos SCSkillFired capturados tienen delay wire10, que el writer original
representa como EffectDelayMs0. Basic2 autoattack original selecciona ExecuteInline:
UseAnimTime no arma por sí solo una aplicación diferida. El intento anterior
`run-20261207T223830017998Z` esperó un callback que nunca se admitió y terminó
fallido; su caso de desconexión no se ejecutó. Se preserva sin aceptar CancelAndDrain
con body pendiente, sin alterar duración/RNG/kit y sin atribuir timing nativo
completo. El modo/getter de aquel intento no forma parte de esta entrega.

Persisten34WARN/4ERROR del entorno:33 ItemSets ajenos al equipo probado y un
LootOwner None; catálogos Temper/Lunagem/unit_reqs incompletos y el death-drop
atrapado por DoodadManager DI ausente. No se aceptan loot, backpack, corpse,
quests, recompensas completas, login, paridad de flags/física nativa ni ahorro
RAM funcional. Esta ampliación prueba el routing y su regresión privada en la
escena configurada; el objetivo completo sigue abierto.


## Entrada CS del Player y persecución actualizada, base 70

El modo `guard-player-move` del mismo Tool terminó con836 checks, exit0 y
154,23549s en `run-20261207T234106440993Z`. Compiló con cero errores y154 warnings.
Los conteos pertenecen sólo a esta ejecución, sin sumar los404 del routing70 ni
los235 Go históricos. El ELF V15 se reutilizó sin reconstruir Go: sus349 inputs
coinciden exactamente tanto con Git base70 como con el árbol actual. Las fuentes,
el método, las dependencias, los inputs y los58 archivos ajenos permanecieron
idénticos durante el pase.

El estímulo del Player emplea53 cuerpos CS de36B:52 Move y un Stop. Cada cuerpo
se escribe/lee con UnitMoveType original y entra por CSMoveUnitPacket.Decode en
el dispatcher de la fixture, con la conexión y el Character exactos. Se declara
la rama efectiva: ZoneAuthority=true, RelayMoveToZone=null y actualización local
original; no es ingreso por socket Game, ejecución de Main, login ni aceptación
del scheduler o anticheat de producción. No se instala un delegate ficticio ni
se cambian el NPC, su HP, velocidad, skills o RNG desde el Tool.

La ruta testigo admitida `201933266631Z/query.json`, SHAe82f2086…, fija22 segmentos
con separación configurada en ambos sentidos. El Player recorre únicamente el
último segmento en sentido inverso: del endpoint original al punto21. El destino
fuente XY es15720,28515625/15087,1494140625; el writer original lo cuantiza a
15720,28515625/15087,1484375, con Z World123,5553970336914. La fixture usa los getters
reales de Player (BaseMoveSpeed1, Mul1), limita cada avance y comprueba XYZ contra
speed por intervalo real, sin acreditar tiempo ni relajar el bound. La superficie
para initial/steps de este modo es WorldTemplate.GetHeight bilinear original;
GeoDataMode=false placement y sus alturas nearest se registran por separado.
No se atribuye igualdad de altura o precisión entre Go y la física nativa.
SusManager original se provisiona una vez como dependencia real de Transform.

Antes del estímulo ya hay Move NPC Applied y H4 confirmado, fase chasing y ningún
Basic. El Player conserva su vida token2 y se publica su pose final en H4rev102,
sequence204; el ACK correspondiente aparece en GlobalObservationSequence756.
Después, el Move NPC sequence103 usa su propio H4rev103 fresco, GOS761, sin Basic
previo. Move contiene sólo baseline NPC. Por el flujo determinista de
runtime_scene.go, un goalXY diferente del H4 Player obliga a plan antes de emitir
el siguiente Move de persecución. Ésta es una inferencia anclada al código y a
los bytes observados: no existe evento replan, no se afirma dirección distinta
ni se presenta el baseline NPC como un digest del Player.

Basic2 sequence128 sí contiene el target exacto token2/rev131. Su pair digest se
reconstruye con los H4 NPC y Player reales y la pose nueva; el ACK Applied coincide
con el SHA del request. LastSceneSkill confirma UseInvoked/Success/BodyEntered,
sin error ni cancelación, y el HP World del Player baja1000→0. Después se retira
su réplica exacta, el NPC vuelve a menos de2m del home observado, targets/aggro
quedan vacíos y battle=false; source Capturing, Unsynced=false y Pending0.
Los owners terminan cerrados/vacíos antes de quitar las raíces fixture del Player.
Los dos eventos Go de cierre conservan read timeout, no un EOF limpio.

Hay196 muestras World,2802 frames (2605actor/197normal) y1568 eventos Go;599 pares
H4/ACK,465 mobility facts y5 pares H3/ACK. De460 requests/ACK H6,456 son Move
(310 Applied/146 RejectedBeforeCommit), un Target y un Clear Applied; Basic2 tiene
un Applied y un RejectedBeforeCommit. Los455 segmentos propuestos de Go no se
cuentan como455 commits World ni como cobertura física global. El routing con
sink simulado y las observaciones preíndice se vuelven a comprobar en este modo,
incluida la frontera después de la entrada CS; Program sigue sólo compilado.

Los tres intentos anteriores se preservan como fallidos, sin sumar sus checks:
`232729926391Z` compiló pero falló en SusManager antes del primer Decode completo;
`233117698501Z` completó45 CS y el siguiente fue rechazado antes de Decode porque
la altura placement nearest saltó unos0,297m al cruzar una celda y excedió el bound
XYZ; `233829528741Z` completó70 CS sobre la bilinear, pero Basic apareció antes
de terminar el estímulo. El cuarto pase ajusta sólo el avance fixture a
min(0,075m, speed×0,06s) por intervalo nominal100ms; conserva el bound XYZ con
tiempo real y la prohibición de Basic durante todo el input.

Persisten34WARN/4ERROR del entorno previamente descrito, incluido el death-drop
atrapado por DoodadManager DI ausente. No se aceptan loot/quests/recompensas,
CancelAndDrain de Basic2 diferido, paridad de timing/flags/AI/física nativa,
autorización general por IDs, login ni ahorro RAM funcional. Se acredita este
consumidor CS original y la persecución privada que consume su nueva observación;
el objetivo completo permanece abierto.


## Exclusión World productiva y consumidores concurrentes, base 71

El modo `guard-world-mutations` del mismo Tool terminó con868 checks, exit0 y
153,68683s en `run-20261208T001105347032Z`. Compiló con cero errores y154 warnings
(sin warnings propios del Tool). No se suman836/404 ni los235 tests Go históricos.
Se reutiliza el ELF V15 con sus349 inputs exactamente iguales a Git base71 y
al árbol actual, sin reconstrucción ni campaña Go nueva. Fuentes, método,
inputs y58 archivos ajenos permanecieron idénticos antes y después del pase.

Cinco fuentes productivas conectan el componente: WorldMutationGate,
WorldInstance, GamePacket, GoZoneBackendReservation y WorldManager. El gate es
optativo al construir el World, get-only y estable para esa instancia; se
conserva el constructor público de cuatro argumentos que delega al caso sin
exclusión. La cohorte nueva construye los Worlds7/8 con esa opción. El executor
opcional de FixtureWorldDispatcher ejecuta directamente con el componente
productivo, sin crear su hilo ni su cola privados. DispatchProvisioned selecciona
el World exacto7 u8 y las lecturas multicuenta se hacen con sus gates por separado.
Los modos anteriores conservan el executor legacy por defecto; no se afirma que
este pase los haya repetido.

El primer CS compite con una acción Go real. El selector observa sólo la
identidad metadata del callback original capturado en el wrapper productivo
de la reservation; ejecuta el wrapper entero, sin reemplazar handler ni invocar
el inner por fuera. El hold ocurre bajo el gate antes del closure Go completo,
no después de su lectura de digest. En thread10, el holder captura Player/NPC
pose y recursos, luego observa desde ese mismo thread que siguen intactos.
El CS original entra por thread15 y ActiveRegionTick original por thread16:
ambos Started, ambos WaitSleepJoin, ninguno completo y WaitingWriters=2.
Estas señales y la inspección del holder acreditan contención; un Task pendiente
por sí solo no se usa como prueba del mutex. Tras release, validación/commit Go
terminan en la misma sección crítica y sólo después el CS modifica al Player.
La preparación y comprobación de los53 cuerpos CS de36B (52 Move/1 Stop) usan el
gate, pero cada Decode entra desde su propio hilo dedicado sin permiso heredado,
fuera del executor fixture. Los joins de competidores se hacen fuera del gate.

Se comprueba reentrancia física del mismo World y rechazo de nesting de otro
World. Un Task.Run creado dentro del scope retenido se ejecuta en otro thread
sin heredar permiso; un trabajo en World8 puede completar mientras World7 sigue
retenido. El gate no es un scheduler, una identidad de actor ni una autorización
para mutar otra instancia. No se prueba hotattach, handoff o el teardown mientras
el gate sigue retenido, ni se extiende la aceptación a otros writers arbitrarios.

ActiveRegionTick se liga al método privado original de WorldManager y se invoca
una vez con delta1s desde un competidor explícito. Se ejecuta el callback virtual
completo Character/Unit, incluidos regen, breath e inactivity, sin sustituir
getters, restaurar HP o desactivar regen. El Character está vivo/seco, Breath60000
y actividad real reciente. HP1000→1070 y MP500→578 coinciden con HpRegen70/MpRegen78;
los máximos frescos son10246/7180. Se guardan MVID, token y SHA CIL de los seis
cuerpos tick relacionados, además de GamePacket Decode, CS Read/Execute y Run.
Esto no acepta cadencia productiva ni inicialización completa de WorldManager.

La persecución consume luego el Player H4rev106/sequence212, HP1070/MP578, con ACK
GOS784. El siguiente Move fresco usa sólo el baseline NPCrev107, sequence107 y
GOS789. Basic2 sequence142 contiene el target exacto token2/rev151 y pair digest
reconstruido con ambas observaciones actuales. La aplicación original reduce
HP1070→0; después se solicitan Capture y RetirePlayerAsync como Tasks concurrentes,
se reúnen fuera del gate y ReplicaOnly conserva el Character World y la autoridad
del NPC. No se presenta toda la operación async de retiro como una sola transacción
atómica. El NPC retorna a menos de2m del home observado; targets/aggro vacíos,
battle=false, source Capturing/sin Unsynced/Pending0. El cierre y cleanup existentes
vacían los Worlds y owners, con el Character retirado de las raíces fixture.

Se conservan204 muestras World,2888 frames (2691actor/197normal) y1621 eventos Go;
631 pares H4/ACK,477 mobility facts y5 pares H3/ACK. De465 requests/ACK H6,459 son
Move (312 Applied/147 RejectedBeforeCommit), un Target y un Clear Applied; Basic2
presenta un Applied y tres RejectedBeforeCommit. Los458 segmentos propuestos no
son458 commits World ni prueba de física global. La relación entre el nuevo XY y
el replanteo sigue siendo la inferencia de código ya acotada, sin evento replan ni
comparación de direcciones contrafactuales. No hay controles Tool de NPC por paso.

SDK1 `run-20261208T000820364125Z` queda fallido: dos CS1503 del nuevo snapshot
(uint[] declarado frente a Bits(Vector3) int[]) y154 warnings, antes de cualquier
World runtime. La corrección cambia únicamente esas dos declaraciones a int[],
sin convertir bits ni alterar los cinco cuerpos productivos. El segundo pase es
la única ejecución runtime aceptada de esta unidad.

Persisten34WARN/4ERROR del entorno anterior, incluido el death-drop atrapado por
DoodadManager DI ausente. Hay dos eventos Go runtime_closed, uno con read timeout;
no se infiere un EOF limpio a partir de la ausencia de error en el otro. Main,
login, servidor Native real, anticheat/full-life de ingreso, loot/quests/recompensas,
paridad de altura/flags/AI/física/timing nativos, alloc nativo, readiness global y
ahorro RAM funcional siguen fuera de esta aceptación. Se acredita el componente
productivo usado por estos consumidores reales en la cohorte configurada; no un
scheduler general ni el objetivo completo.


## Cierre y reparación con writer retenido, base 72

El agregado `guard-world-teardown` pasó al primer intento en
`run-20261208T003350177356Z`: un build, dos procesos .NET frescos, casos
`guard-world-revoke`52 checks y `guard-world-quarantine`56 checks, exit0 del
agregado y78,402s. Compilación0 errores/154 warnings, sin warnings propios del
Tool. Las fuentes productivas y Go no cambian; se reutilizan el positivo72 y
el ELF V15/349 inputs exactos, sin repetir868 checks ni235 tests Go. Sólo se
recorre bootstrap original, admisión, target y primer Move confirmado antes de
Basic; no se repite el positivo de90s ni se añaden controles NPC por paso.

En ambos casos el wrapper productivo completo de una acción Move Go se retiene
bajo el gate antes de ejecutar su closure. Un CS Move original36B entra en su
hilo dedicado y queda Started/WaitSleepJoin, WaitingWriters1, sin completar.
Revoke retorna en otro Task y se observa también el retorno del prefijo síncrono
de Registry.DisposeAsync. Sólo después se inspecciona desde el holder: Revoking,
fence vigente, Drain/Dispose pendientes, poses/HP y los dos índices exactos
intactos, Source aún con autoridad pero Unsynced, sin Ending/Ended ni ID libre.
No se usa Revoking aislado como señal de que Cancel ya ocurrió.

Al liberar el hold, el closure Go original se invoca y lanza
OperationCanceledException con token cancelado; el stack nombra RequireCurrent,
ValidateActionUnit y ExecuteActionAsync. No se convierte ese error en MoveApplied
ni se afirma un hook después de leer el digest. El CS termina fuera del permiso
heredado y escribe su pose cuantizada en el Character canónico, que conserva
HP1000/MP500 e índice World. Los joins de writer, Drain y Dispose se hacen fuera
del gate. El NPC se limpia y su ID se libera una sola vez: FreeIds100742→100743
en cada proceso; repetir Dispose completado no vuelve a liberarlo.

El caso quarantine rechaza una sola llamada al dispatcher del CleanupAsync
original, antes de ejecutar Action o entrar en el gate, identificado por metadata
del wrapper/inner exactos. No se guarda ese Action. Sólo después de liberar el
Go Work puede alcanzarse ese punto por el FIFO. Drain y Dispose fallan con el
mismo tipo InjectedCleanupDispatchFailure; otra llamada Dispose conserva el
fallo y el fence. El owner queda revocado/no cerrado, Birth1, NPC/Source/ID
retenidos y Unsynced. Es cuarentena del owner, no prueba de cuarentena
ActorBinding ni de Ending. Desarmado el inyector, RepairCleanupAsync real,
Drain y Dispose completan el cleanup; el fence se desprende sólo entonces.

El CLI sale con código1 esperado antes de agotar su límite. Los errores reales
son exactamente `Zone runtime side 1 read: EOF` en revoke y `side 2 read: EOF`
en quarantine; se prohíben timeout y errores de protocolo como sustituto. En
cada caso hay dos runtime_closed con stores Go vacíos. El Character persiste
hasta el cleanup fixture explícito, que luego deja vacíos World7 y World8.

Revoke conserva67 frames (48actor/19normal),49 eventos Go y10 pares H4/ACK;
cuatro requests tienen ACK y el Move5 retenido no lo tiene. Quarantine conserva
74 frames (55actor/19normal),53 eventos y12 pares H4/ACK; cinco requests tienen
ACK y el Move6 retenido no lo tiene. Los dos cuerpos CS decodifican al ID1698 y
sus bits de pose coinciden con el estado final del Character. No hay request
Basic en ninguno, ni aceptación nueva de skill cancelada/diferida o daño.

El log tiene66WARN y6ERROR: por proceso,33 ItemSets ajenos al equipo y los tres
catálogos incompletos Temper/Lunagem/unit_reqs. No hay muerte ni death-drop en
estos casos. Los errores de cancelación y la inyección de Cleanup se registran
como evidencia controlada, sin presentarlos como fallos runtime ausentes.
Siguen fuera login/Main/ingreso Game real, startup global, handoff, cobertura
general de writers, paridad nativa, loot/quests/recompensas, readiness y ahorro
RAM. La evidencia positiva72 y su historia se mantienen separadas e intactas.


## Fábrica World cold real, base 73

El agregado `guard-world-factory` pasó en `run-20261208T005824573440Z`:
un build y dos procesos .NET frescos, gated26 checks y legacy26 checks,
exit0 y80,418s; compilación0 errores/154 warnings. Cambian las dos fuentes
productivas WorldManager/IWorldManager para seleccionar el gate al crear y
rechazar una selección incompatible al reutilizar. Los consumidores de exclusión
y cierre de72/73 se reutilizan como evidencia histórica de esos caminos sin
repetir sus recorridos. No se afirma que todas las fuentes productivas sigan iguales.

Cada caso usa WorldManager.Load y CreateWorldInstance originales con el XML
main_world sin renombrar ni modificar IsInstance, template0/fixed Main0 real.
No existía un World publicado al llegar dos callers distintos a la barrera común:
hilos11/7 en gated y9/7 en legacy. Ambos invocan la API pública real al liberarse;
se esperan AMBOS retornos antes de inspeccionar regiones o managers. Comparten la
misma referencia indexada World0: la nueva firma explícita crea gated y la firma
pública anterior crea legacy sin gate. Se comprueban340.480 regiones (560×608),
agua y los seis managers originales; HousingTaxTask y SendMySlaveTask quedan
programados2, sin arrancar TickManager/TaskManager, y StopAsync los deja en0.
La notificación única al sink de paquetes es exactamente
`0E00DD010000EB018100000000000000` (16B), sin login ni Character admitido.

La fábrica ejecuta HousingManager real sobre MySQL8 efímero, aislado en tmpfs,
sin puertos host ni acceso a servicios existentes. Se extraen sólo los dos DDL
publicados originales housings/housing_ucc_slots, con0 filas y sin cuentas ni
players. SpawnDoodads=false es configuración explícita de esta cohorte; no se
prueba persistencia de doodads ni se marcan cachés housing como cargadas. Sólo
WorldManager/TaskManager son dependencias housing alcanzadas con0 casas; las
demás se declaran ausentes. Se verifica general_log activo/TABLE en el servidor
TCP final3306. El log SQL conserva Query housings y Prepare+Execute ucc; el filtro
exacto Query/Execute cuenta2 por cold, acumulado0→2→4, nunca cuenta Prepare como
otra carga. Se guardan las filas y argumentos HEX antes de la aserción, además
del export raw del servicio. El sidecar y SDK fueron eliminados y los errores
de cleanup del runner están vacíos.

Reutilización legacy y explícita compatible, y llamadas matching/contraria
concurrentes tras inicializar, conservan el World/gate exactos, la única
notificación y las cargas SQL. El mismatch lanza antes de efectos. Se conserva
sin variación el contador raw WorldId−102: no es capacidad útil del allocator;
el contador unit100743 tampoco cambia. Main0 es fixed, por lo que el rollback
de IDs dinámicos sólo tiene revisión de fuente, no ejecución. La carrera cold
usa dos callers liberados juntos, sin pausa forzada entre lookup/publicación
ni campaña de stress. No se afirma init-ready al publicar. World.Dispose y
TaskManager.StopAsync se ejecutan; Dispose no vacía por sí solo el índice de
WorldManager ni constituye Stop/RemoveWorld. El RespawnThread original recibe
Stop, sin afirmar un Join que la API no ofrece.

SDK1 `run-20261208T005150728980Z` queda fallido tras compilar0 errores: la
fábrica gated avanzó, pero el testigo SQL no pasó; general_log se activaba en el
servidor temporal del entrypoint y no en el servidor TCP final. Ese primer log
SQL no fue recuperado y no se inventa su conteo. SDK2
`run-20261208T005558532649Z` conserva otro fallo Tool: GetString sobre el BLOB
mysql.general_log.argument produjo InvalidCastException. Su export raw sí
confirmó los dos SELECT exactos. SDK3 sólo corrige esa lectura a bytes→HEX y
acepta ambos casos completos; los dos fallos y sus fuentes exactas permanecen
separados, sin sumar sus checks al pase aceptado ni relajar el +2.

El log runtime del PASS tiene10WARN/4ERROR: ocho avisos de reutilización
main_world y dos de entities.xml ausente; dos errores por world_spawns.json
ausente y dos por ZoneGameDataRoot no configurado para quest_area_sphere.g.
Se ejecutan las llamadas originales de inicialización, sin afirmar población
completa de spawns, spheres o gimmicks. No se ejecutan GoWorker,235 tests Go,
Main/Program/GameServices ni escena NPC/Player; el ELF V15/349 inputs exactos se
verifica como referencia, no como nueva ejecución. Tampoco se acepta handoff,
startup general, cobertura global de writers, capacidad allocator, física/AI
nativa, readiness ni ahorro RAM. El siguiente paso integrado pendiente es
conectar la instancia seleccionada por esta fábrica a owner179, conservando
este caso Main0 y el positivo72/73 con sus alcances propios.


## Recorrido integrado sobre Main0 de fábrica, base 74

`guard-main-world` pasó al primer intento en `run-20261208T011521197236Z`:
840 checks del mismo Tool, un build/proceso .NET, exit0 y165,156s; compilación
0 errores/154 warnings. El pase usa base74 y tres overlays Tool; las fuentes
productivas C# publicadas74 no cambian. El Go237/vet/CLI nuevo se validó antes
en su proof separado por dos archivos de configuración/test que permiten el
mapping0; el SDK ejecuta ese ELF, no reconstruye Go ni repite sus237 tests.
No se suman los checks52 de fábrica74,868 de72 o108 de73 a los840 actuales.

La carga DATA8172 original comparte los managers de contenido existentes y llama
WorldManager.Load→CreateWorldInstance0 gated; no construye copias7/8. El único
World indexado y MainWorld son la referencia devuelta por la fábrica, con su
gate frío, regiones y managers completos. Context.Second=null es sólo adaptación
al record histórico; AllWorlds=[0] y Owners tiene un elemento real. Bootstrap,
configuración, asignación y ticket usan zone179 y normal/runtime/transform/route0
exactos, epoch68000/generation1/control1. NPC256/token1 y Player1698/token2 comparten
esa asignación. El body NPC2 coincide byte a byte en normal y actor, y su SHA y
el del body Player7 actual corresponden a las vidas H4; no se infiere alias0→7.

La escena179 conserva puerta/obstáculo, fuente estática580records/1024parts,
XML/HMAP, modelos y kit8172 originales. El Go decide persecución/Basic/retorno,
sin controles NPC por paso. El Player envía53 cuerpos CS originales36B:52 Move y
un Stop. Se reconstruyeron sus posiciones cuantizadas desde los bytes y coinciden
con WorldAfter; el máximo desplazamiento3D/(speed fresco×elapsed real) fue≈0,6571.
Se conserva el límite estricto, sin crédito de tiempo ni cambios de velocidad,
skill, RNG o duración. La rama es Decode original local con delegate relay null;
no socket Game, login, anticheat ni ingreso productivo completo.

El wrapper Go real, CS y ActiveRegionTick original1s se ejecutan sobre el gate
Main0: holder15, CS16 y tick17, WaitingWriters2/WaitSleepJoin y poses/HP intactos
antes de liberar. El Task.Run no hereda el permiso. OtherWorld=null omite sólo
independencia/crossWorld8, que sigue como evidencia72; no se fabrica un segundo
World. Tampoco se repiten aquí los controles routing72/70. La invocación real de
regen cambia HP1000→1070 y MP500→578; el daño original Basic2 posterior lleva HP a0.
Basic135 usa el pair baseline actualizado del Player, no un HP setter del Tool.
El cierre ReplicaOnly conserva el Character canónico hasta Hide/LeaveChannel y
retiro explícito de índices fixture, mientras el NPC retorna a≈1,98m del home
observado, con CurrentTarget/CurrentAggroTarget nulos, !IsInBattle, aggro canónico y relaciones facts vacíos; el owner/source NPC sigue vivo hasta cleanup.

Se conservan239 muestras World,3150 frames (3050actor/100normal) y1826 eventos Go.
Los693 pares H4/ACK reconstruidos tienen SHA/scope/life/revisión exactos y sus
state48 coinciden con el store Go. Los546 pares H6 conservan SHA del request,
ticket0 y baseline; Move542=309Applied+233RejectedBeforeCommit, Target/Clear un
Applied cada uno y Basic2 un Applied/un RejectedBeforeCommit. Los309 MoveApplied
posebits aparecen en H4 posterior. El H4Player revision108/ACKglobal783 precede
Move109/global788 y Basic135/global984 (targetrevision137). El replanteo sigue
siendo inferencia del flujo source, no evento ni dirección contrafactual nueva.
Los541 segmentos propuestos no son541 commits ni aceptación de física nativa.

MySQL8 aislado74 conserva sólo dos tablas originales vacías y no toca servicios
existentes. Housing y SendMySlave programan2 tareas al crear; sólo este recorrido
arranca TaskManager/TickManager originales. Se verifica carga housing0 real y
scheduler original, sin afirmar un conteo instrumentado de ejecuciones del tax
timer ni impuestos con casas. Tras drenar y cerrar el único owner, World.Dispose
cierra sus managers; TaskManager.StopAsync deja0 tareas y Tick.Stop se invoca.
El guard retiene World si algún drain falla o falta Closed. Esa rama nueva de
fábrica sólo se revisó en fuente en75; no se ejecutó su camino de fallo. La
evidencia73 aporta el antecedente de cuarentena/drain del owner, no la ejecución
de este guard de fábrica. El cierre observado tiene
owner cerrado con Births/Live/Pending0, Worldunits0, Worlddisposed=true, índiceWorldManager[0]
retenido y cleanup_errors vacío. Summary.Error='normal connection removed' es la
razón de Revoke, no un cleanup fault. No se promete Join inexistente del respawner.
Ambos contenedores efímeros se eliminaron, sin errores de cleanup del runner.

El proceso Go sale0, pero su único runtime_closed conserva un read i/o timeout
del canal actor(side2) al cierre del límite propio; no se etiqueta EOF limpio.
El log runtime tiene35WARN/6ERROR:33 ItemSets ajenos al equipo, entities.xml ausente,
LootOwner no soportado; Temper/Lunagem/unit_reqs incompletos, world_spawns.json
faltante, ZoneGameDataRoot de spheres sin configurar y death-drop atrapado por
DoodadManager DI ausente. No se acepta población global de spawns/spheres/gimmicks,
loot/quests/recompensas, Main/Program/GameServices, handoff, paridad de altura,
flags/timing/AI/física nativa, cobertura global de writers, readiness ni ahorro
RAM. El objetivo completo y la prioridad de la escena integrada siguen activos.


## Configuración de startup e ingreso por parser original, base 75

La unidad76 conserva dos ejecuciones separadas: `guard-world-factory` en
`run-20261208T014001389463Z`,28+28 checks/86,427s, y `guard-main-world` en
`run-20261208T014001391581Z`,1270 checks/175,626s. Ambas salen0 y cada build tiene
0 errores/154 warnings. No se suman a checks anteriores ni a los237 tests Go:
el ELF237 ya publicado se reutiliza sin recompilar ni ejecutar de nuevo la suite,
verificando sus349 inputs contra GitBASE75 y el working tree exacto. El proof
conserva la base74 de aquella compilación Go; no la reetiqueta como build76.

La configuración productiva `World:SerializeMainWorldMutations` empieza false.
CreateStaticInstances captura esa selección y usa la fábrica pública explícita,
no un attach posterior. Los dos coldcases API conservan Main0 real,340.480
regiones,2 tareas, notificación16B y SQL housing exacto0→2→4; además ejecutan
CreateStaticInstances como reentry compatible, con configtrue para gated y
false para legacy, y rechazan su opuesto sin cambiar índice, gate, IDs,
notificación o SQL. Esto no se presenta como otro cold startupfalse por sí solo.
En la escena, en cambio, la creación cold sí pasa por CreateStaticInstances
original con configtrue: el observador de NotifyMainWorldReady ve el Main0
exacto ya gated/indexado. Esa llamada ocurre antes de construir Scene/Directory/
Registry y enlazar el owner, según el orden fuente ejecutado; no se instala una
lambda de Program ni se ejecuta Main/GameServices/login.

El nuevo input conserva Character/World179/Main0 originales, pero cruza
GameProtocolHandler.OnReceive(ISession) real. El handler se provisiona sólo con
el registro original CSMoveUnitPacket; su GameConnection exacta se incorpora
transitoriamente a la tabla original y se verifica su retirada exacta al terminar
cada input. Los53 ingress contienen44B: header8B `2A00DD010000C800` más el body36B
registrado. Llegan en fragmentos3B/41B; el primero queda bufferizado sin cambiar
pose/HP/actividad, el segundo drena el buffer y actualiza actividad con la pose
canónica esperada. Se decodificaron independientemente los11B de posición de
cada body: coinciden con los53 WorldAfter,52Move y un Stop sin vel/delta. La ruta
Player mide≈3,152m y el máximo desplazamiento3D/(speed fresco×elapsed real)
fue≈0,6464. No se inyecta el body directamente a Decode como sustituto del parser.
Es ISession fixture provisionado, plaintext level1, sin GameTCP/socket real,
auth, cifrado/login/logout, registro completo de paquetes ni admisión productiva
de velocidad/otros UnitMove.

El primer ingreso se bloquea junto al tick original1s bajo el gate de la acción
Go completa: holder9, CS14, tick15, WaitingWriters2 y WaitSleepJoin, sin mutar
Transforms/HP hasta liberar; no hay fixture queue/thread que sustituya al gate,
ni hook tras leer el digest. Regen real lleva1000/500→1070/578. El PlayerH4rev102
con ACKglobal741 precede Move103/global746 y Basic121/global886, cuyo pairdigest
usa Playerrev123. Basic2 original aplicado entra en su body y lleva HP1070→0;
ReplicaOnly conserva el Character canónico y la autoridad NPC hasta su cleanup.
El NPC vuelve a≈1,98m del home: CurrentTarget/CurrentAggroTarget nulos,
!IsInBattle, aggro canónico y relaciones facts vacíos, con owner/source aún vivos
hasta cleanup. La inferencia de replanteo sigue siendo flujo source, sin evento
replan ni dirección contrafactual instrumentada. No hay controles Tool del NPC.

Se conservan192 muestras World,2667 frames (2567actor/100normal),1539 eventos Go,
587 pares H4/ACK con state48 exacto en Go y456 pares H6 con SHA/ticket/life/
baselines reconstruidos. Move452=309Applied+143RejectedBeforeCommit; Target/Clear
un Applied cada uno y Basic2 un Applied/un RejectedBeforeCommit. Los309 MoveApplied
posebits se observan en H4 posterior. Root corroboró451 propuestas traslacionales
contra las1024 AABB originales y celda, y309 commits con mobility fresca2,34/7,02
y cap50ms; camino NPC≈34,187m. Propuestas, commits y metros no se presentan como
paridad de física/flags/feet/timing nativos. El único owner179 usa normal/runtime/
transform/route0, NPC256/token1 y Player1698/token2; no hay World8 ni owner ficticio.

El scheduler original arranca para la escena con las2 tareas housing/slave reales
sobre tablas vacías, sin caché housing falso ni conteo inventado de tax executions.
Drains exitosos y Closed permiten World.Dispose; después TaskStop deja0 tareas,
Worldunits0 y un owner cerrado con Births/Live/Pending0. El índiceWorldManager[0]
permanece, sin afirmar RemoveWorld ni Join del respawner. La rama nueva que
retiene World por drain fallido/falta Closed sigue sólo source-reviewed: no se
ejecuta aquí su fallo;73 conserva únicamente el antecedente ownerquarantine/drain.
Ambos sidecars/SDK propios se eliminaron, cleanup_errors vacío. El Go termina0
al límite propio90s: hay un runtime_closed con ActorsClosed/Pending/Players/NPC0,
sin campo error en eventos y stderr vacío. No se afirma EOF explícito ni timeout
emitido; el timeout registrado en75 sigue siendo sólo su evidencia histórica.

Factory conserva4ERROR/12WARN y escena6ERROR/35WARN, separados de compilación.
Persisten world_spawns/spheres/entities ausentes; en escena además Temper/Lunagem/
unit_reqs incompletos,33 ItemSets ajenos al equipo, LootOwner no soportado y
death-drop atrapado por DoodadManager DI ausente. No se acepta carga global de
spawns/spheres/gimmicks, loot/quests/recompensas, Program/Main/GameServices,
ingreso autenticado, handoff, otros writers o paquetes, cadencia productiva,
paridad nativa, readiness global ni ahorro RAM. CrossWorld8/routing y la
cuarentena73 conservan sus pruebas anteriores, sin atribuir nuevas ejecuciones.
## Incremento77: GameTCP real y cierre de la sesión Main0

El mismo Tool termina `run-20261208T024504749195Z` con PASS1378, exit0,
168,131s y compilación0 errores/157 warnings. Ejecuta un Main0 de fábrica y un
owner179 con normal/runtime/transform/route0. El ELF Go237 publicado se reutiliza:
349 inputs exactos contrastados con GitBASE76 y working tree, sin reconstruir ni
repetir la suite. El freeze combina22 overlays y65 dependencias declaradas; las
diferencias exclusivamente CRLF/LF del compilado constan en el manifest.

GameNetwork.Start registra los paquetes originales y abre un socket loopback
real. La GameConnection se selecciona por endpoint y referencia ISession exactos,
no por orden ni sólo SessionId. La cuenta efímera2130706433 se provisiona sin
credenciales ni autenticación; el avatar sigue siendo una fixture preautenticada.
Los53 inputs (52Move y Stop) cruzan OnReceive/Decode reales:44B, header8B más
body36B, fragmentados3B/41B. El primero no muta estado, el segundo drena el buffer
y actualiza actividad. Position11 coincide independientemente con cada
WorldAfter; el Player recorre≈3,152m. El thread17 es el emisor cliente, no el
callback servidor: ServerThreadId es null y WaitingWriters no identifica un hilo.

Antes de Add/Notify, la preparación deja una lease de sesión contada1, Admission
pendiente y ningún Player live en Directory. Tras admitir Player1698/token2,
Dispose del Registry rechaza exactamente conservar leases activas sin revocar al
owner ni perder índice/fence/vida. Los controles anteriores al avatar ejecutan
OnDisconnect con una ISession distinta de igual ID y OnConnect duplicado: ambos
preservan tabla, token y DisconnectCompletion pendiente de la conexión actual.
Una conexión parcial separada, sin World/Go y con Craft nulo deliberado, falla en
logout original; su Task fault se observa y finally retira sus propios token y
entrada exacta. Es un control de fallo, no paridad de una sesión Native sana.

La exclusión productiva vuelve a bloquear input y tick1s con una acción Go
original: holder11, emisor17, tick18 y dos waiters; no se atribuye un hook después
del digest ni cadencia productiva. Regen original cambia HP/MP1000/500→1070/578.
PlayerH4rev126/ACKglobal911 precede Move127/global916 y Basic137/global999, cuyo
pairdigest usa la nueva observación Playerrev139. Basic2 original entra en su
body y lleva HP1070→0. La persecución/replan se infiere del flujo source y las
observaciones; no hay contador replan ni prueba de dirección contrafactual.

El EOF del socket Game real inicia el cierre original. La lease Player exacta se
retira antes de logout/Delete/Save; no se llama Retire ni Delete del Player desde
el Tool. Count1→0, Directory Player ausente, tabla/token retirados y
DisconnectCompletion unido con éxito. La ausencia de ambos índices Character
se comprueba en las aserciones ejecutadas antes de publicar
`game-socket-disconnect.json`; el snapshot posterior `game-socket-close-state`
fue sobrescrito por el cierre con Character null y no demuestra por sí solo esos
dos índices. En esa frontera el NPC sigue Live1; su cleanup ocurre después.

MySQL8 aislado conserva10 DDL byteexactos de GitBASE, sin puertos host ni acceso
a servicios existentes. Sólo se inserta la cuenta efímera con sentinelUTC2000;
las otras nueve tablas empiezan vacías. LoadUserItems e Inventory originales
inicializan las cachés reales; ItemTimerTask queda agendado junto a las dos tareas
housing/slave, sin bypass de caché de usuarios. El SQL real, excluyendo Prepare,
contiene REPLACE characters1/abilities29/item_containers7, DELETE collections1 y
active_buffs1, INSERT zone_scores1 y UPDATE accounts1. Save original ocurre
DESPUÉS de Delete en memoria. Quedan Character2271560481 HP0/MP578/zone179,
29 abilities,7 containers,85 bytes de slots y last_login UTC02:46:30. Los XYZ SQL
≈15720,2998/15087,0996/123,5550 reflejan la serialización/esquema originales y
difieren de los bits World: no se afirma persistencia exacta de pose raw.

Se guardan251 muestras World y3349 frames (3249actor/100normal),1945 eventos Go,
733 pares H4/ACK y586 pares H6 con ticket/life/SHA/baselines reconstruidos.
Move582=308Applied+274Rejected; Target y Clear un Applied cada uno, Basic un
Applied/un Rejected. Root corroboró581 propuestas traslacionales contra las1024
AABB originales/celda y los308 commits en H4 posterior con mobility fresca2,34/
7,02 y cap50ms; camino NPC≈34,080m. El retorno queda≈1,98m del home (1,97751387m
restaurando Single a f32), sin targets, battle ni aggro canónico/relaciones facts.
Owner/source NPC siguen vivos hasta cleanup. Finalmente un owner cerrado con
Births/Live/Pending0, leases0 y drains unidos permite World.Dispose; units0 y
TaskStop0. WorldManager conserva el índice0. El guard nuevo exige además count0;
su rama de fallo no se ejecuta aquí. Los containers pueden retener Owner/ParentUnit:
no se reclama WeakRef, liberación global ni ahorro RAM.

Go sale0 al plazo propio90s; su único runtime_closed registra un error real de
lectura side2 `i/o timeout`, con stderr vacío. No se confunde con el EOF Game ni
se presenta como EOF Go limpio. SDK/MySQL propios quedan eliminados con
cleanup_errors vacío. Runtime registra8ERROR/37WARN: baseline6ERROR/35WARN,
controles parcial/duplicado2ERROR y stale1WARN, más ActiveRegionTick879ms1WARN.
Persisten datos incompletos y death-drop atrapado por DoodadManager ausente;
no se acepta muerte/loot/quests completos ni cero errores runtime.

Los tres intentos previos quedan inmutables y no se suman:022250 falla compilación
por namespace, sin ejecución Go/World aunque su metadata antigua los marcaba;
022804 falla selección endpoint dual-mode;023118 llega al daño/logout pero falla
por caché Item no inicializada y Mail. En este último el guard World anterior sí
dispuso World; la retención de count posterior es inferencia, no una lectura nueva.
CSNotify/Leave/ServiceStop están cableados y revisados, pero no se ejecutan completos.
No se acepta login/auth, logout de una sesión nativa completa, Program/Main,
GameServices globales, anticheat, otros writers, paridad física/flags/timing ni RAM.
## Incremento78: composición del host Go productivo en Main0

El mismo `guard-main-world` completa `run-20261208T120843021624Z`, PASS1337,
exit0/132,612s. El probe de frontend existente completa por separado11596 checks;
no se suman entre sí ni a Go240. El primer build tiene157 warnings/0 errores,
sin cinco avisos null nuevos; el segundo reutiliza salida y termina0 warnings/
0 errores en18,61s. Go240+vet/CLI sí se compiló de nuevo sobre base77 porque cambió
la vida del runtime: ELF `a29e5288…a50b8a`,349 inputs. El SDK usa ese ELF exacto y
no repite su suite ni lo reconstruye.

Main0 sustituye su composición de prueba por `GoZoneBackendHost` productivo:
Registry, Directory, reservas, listeners, Bind/activate/bootstrap, worker,
fábrica Player y captura periódica tienen un único propietario. El Tool conserva
sólo proxies raw, observaciones acotadas y estímulos de escena. No crea otro
proceso/binder/timer para aparentar integración. Se mantiene un World0 y owner179
reales, mappings normal/runtime/transform/route0, NPC256/token1 y Player1698/token2.
La vista de transcript limita16.384 eventos/16MiB; stderr es únicamente el tail
productivo16KiB, no un historial ilimitado ni una medida de heap/RSS.

Los controles previos a los actores ocurren en ese Main0 original. Un SHA de
worker incorrecto rechaza antes de crear Registry/proceso/listeners o instalar
fábrica. Otro Start real llega a PID273 y HelloH6 retenido por la proxy exacta;
se cancela antes de Bind/Ready. Su terminal espera proceso y lectores, sale0 y
restaura fábricas, sin listeners, fences, peers ni actores. No se llama Kill ni
se fabrica un EOF de control desde el Tool. El host positivo arranca después y
su worker PID281 continúa sin duración de prueba (`--run-seconds=0`) ni deadline
de inactividad (`read_timeout_ms=0` explícito). Los plazos de handshake, escritura,
Birth, action/ACK y demás perfiles siguen acotados, corroborados por Go240.

Una lease Player viva/count1 rechaza Stop síncronamente con el mensaje exacto,
antes de devolver/consumir stopTask o cambiar IsStarted/captura/owner/fence.
La misma escena continúa con GameTCP original,53 inputs36B dentro de frames44B
fragmentados3/41, parser y actividad originales, tick1s y exclusión World real.
Player sigue preautenticado por fixture: no es login. Captura, NPC pursuit/Basic2,
daño, EOF Game, retiro exacto previo a logout/Delete/Save y retorno usan los mismos
caminos originales; no hay órdenes Tool de Move/Skill NPC. Se conservan200
muestras World. Root comprobó490 propuestas trasladadas contra580 registros/
1024 AABB originales y celda, con separación mínima0,265625m. El home retornado
queda≈1,98m (1,9772139407m restaurando Single a f32), sin targets, battle ni aggro
canónico/relaciones facts; NPC owner/source viven hasta cleanup.

Tras EOF Game/count0 y retorno, Stop productivo envía SIGTERM/context, une el
worker/lectores con exit0 y restaura su fábrica exacta. No espera un plazo90s ni
cierra stdin para fabricar éxito. El runtime_closed positivo no tiene error y
stderr está vacío. El productor termina503/503 pumps,30 señales coalescidas,
0 timeouts, cerrado/disposed; no se atribuye cadencia productiva exacta. Owner
cerrado con Births/Live/Pending0 y leases0 permite World.Dispose, units0 y
TaskStop0. WorldManager conserva el índice0. El guard que retiene World si falla
el join permanece; no se declara una nueva ejecución de su reparación/fallo.
El snapshot Game final Character=null no demuestra por sí solo los dos índices:
esa ausencia está en las aserciones ejecutadas y el disconnect exacto publicado.

SQL MySQL10DDL aislado conserva una cuenta efímera y el guardado original tras
Delete: REPLACE characters1/abilities29/item_containers7, DELETE collections1 y
active_buffs1, INSERT zone_scores1 y UPDATE accounts1 (sin contar Prepare).
last_login UTC12:10:34, HP0/MP578,29 abilities y7 containers. Se mantienen inventario
y timer originales; XYZ SQL redondeados no equivalen a pose World raw exacta.
Los containers pueden retener Owner/ParentUnit, sin aceptación WeakRef/RAM.

El control TX usa el probe TCP de frontend existente, separado de Scene y sin
otro Go ni Game Unit. Lee/valida/ACK el mismo body fixture original:1.114.386 bytes
persistentes en1954 reemplazos, cola drenada0 y asignación viva. El modo default
rechaza en1.048.166 bytes/1838 reemplazos por su límite acumulativo1MiB histórico.
Un peer TCP real que no lee, con buffers pequeños, alcanza
`Session.SendAsync returned false`:1119 tareas pendientes fallan y quedan sin
peers/Live/waiters. Las muestras pending524050/sending470 son getters separados,
no una suma atómica. La cota lógica1MiB procede del límite interno512KiB en cada
buffer main/flush; excluye kernel/socket/RSS y no admite paridad del peer C# con Go.
Los seams históricos continúan explícitos; el constructor interno se accede por
reflexión exacta, sin ampliar visibilidad de producción ni duplicar sus fuentes.

Las proxies conservan2834 frames (2788actor/46normal), incluyendo la conexión
cancelada de startup, y el worker positivo1670 eventos. Native reconstruyó637
pares H4/ACK,503 mobility144 y495 request/ACK H6 exactos. Move491=308Applied
(307 traslaciones+Stop) y183Rejected; Target/Clear un Applied cada uno, Basic un
Rejected/un Applied. Las308 poses ACK aparecen bitexactas en H4 posterior; el
máximo ratio XYZ/(speed×50ms) es≈0,999731. Se verifican también las rotaciones
World posteriores:116 ACK fueron canonicalizados por MathUtil original, no
ecos del input. Los53 CS conservan Position11→World
exacto y ratio3D/(speed×elapsed)≈0,600775. La nueva Playerrev125/ACKglobal919
precede Move126/global924 con NPCrev128; Basic129/global963 usa NPCrev134 y
Playerrev132, y HP0 aparece en H4rev133/global970. Esto no convierte Move en
portador de baseline Player ni instrumenta un evento explícito de replanteo.

Se conserva íntegro el primer intento120325: compila y pasa frontend11591 y los
controles de startup, pero el birth falla antes del catch antiguo y Dispose
oculta su excepción primaria exacta, que no se reconstruye retrospectivamente.
La causa source confirmada fue confundir Go birth_committed/ACK enviado con la
publicación posterior C# RegisterActor/RegisterSource/Live. El host corregido
espera esa publicación acotada y conserva todos los guards de vida/SHA/refWorld;
no se rebaja validación ni se acepta un sleep como prueba. El Tool amplía el
boundary de captura para conservar primary y cleanup juntos. Ese diagnóstico
negativo nuevo está source-reviewed; el PASS no fabrica otro fallo para probarlo.

Runtime mantiene8ERROR/37WARN: baseline6ERROR/35WARN, controles parciales/duplicado
2ERROR y stale1WARN, más tick802ms1WARN. Frontend focal no registra ERROR/WARN.
Persisten el death-drop atrapado por DoodadManager ausente y las limitaciones de
catálogos, loot/quests y Native. Program/GameService y su opt-in compilan y se
revisan, pero no se ejecuta su arranque completo: ésa sigue siendo la frontera.
No se acepta auth/login, startup global, otros writers, cadencia productiva,
paridad física/flags/timing, readiness global ni ahorro RAM.

## Incremento79: arranque original de Program/GameService y cierre unido

El componente App de `run-20261208T124254991257Z` completa21 checks en una
invocación .NET fresca de World.Program→Game.Program→GameService. Startup tarda
113,6956868s y el componente completo114,0615694s; recibe SIGTERM y World.Main
termina0. Ese run agregado sigue FALLIDO por Scene1037. Se reutiliza únicamente
su App21 (resultado SHA `f3660f93…ca9b13`), con Game4, helper ApplicationBootstrap,
Main, dependencias,349 inputs Go, SQL y configuraciones byteexactos. El único
cambio posterior GuardScene está fuera de la rama App. El nuevo run
`run-20261208T125413121296Z` pasa Scene1480 y frontend11600 en139,953s; no vuelve
a ejecutar App ni Go240/vet/CLI, y no suma esos tres conteos. Compilación157
warnings/0 errores, segundo build0/0 por reutilización de salida.

App carga SQLite original completa (552.178.688 bytes, SHA `fb9273ae…bafdaf`)
y abre game_pak RO, sin inicializadores de
fixture ni bypass de loaders. Se verifican SHA de world.xml y heightmap.dat
extraídos por FileManager/GamePak original; el paquete completo sólo tiene stat,
no un hash integral afirmado. MySQL propio `zonego_full` contiene157 tablas y180
marcadores updates: no se afirma ejecución de180 migraciones. Main0 real tiene
gate, host/worker originales y NPC8172/Obj268/token1 observado por H4 y mobility;
Game y Stream aceptan conexiones TCP reales sin enviar ni leer protocolo cliente.
No se crea Character ni se acepta login/auth. El cierre une host/worker exit0,
captura10/10, leases0 y restaura los hooks; desaparecen listeners e índice World.
World.Dispose deja12 objetos originales housing/otros de los13 iniciales: no se
presenta como Units0 ni liberación global. SQL conserva12 housings; accounts0→1
proviene del arranque original, no de una cuenta Player sembrada por el Tool.

Es una cohorte Main0 configurada: dungeon autocreate y cuatro dominios auxiliares
de spawn están desactivados por configuración. App registra138ERROR/550WARN/
0FATAL; no se ocultan faltantes de catálogos ni se convierte ApplicationStarted
en readiness completa. Item Smelting continúa DEPRECADO/fuera de alcance. El
frontend existente comprueba ahora los binds Game y Stream: puerto ocupado real
rechaza con IOException y causa original, dispone el server fallido y conserva
el listener competidor; liberar ese mismo puerto permite retry real y Stop,
seguido de rebind del kernel. Sin cliente Game, SQL, World ni login en ese control.

Los tres intentos previos se conservan:123653 falla compilación CS1061 sin App;
123937 expone SocketException98 durante el control bind, antes de App;124254 pasa
App21 pero falla antes de construir el input51 de Scene, después de50 movimientos.
Basic119/global871 fue rechazado global874, sin efectos; Player H4 contiguo tenía
HP1070. No se atribuye el fallo a daño ni al parser. El estímulo corregido espera
un objetivo de100ms entre inicios descontando TCP, sin catch-up ni bursts; registra los
conjuncts de Input.Precheck y conserva getters, distancias, elapsed real, límite
XYZ, identidad, visibilidad y guard sin Basic previo. No modifica NPC, Go, skill,
RNG ni scheduler.

Las proxies conservan4203 frames (4146actor/57normal),923 pares H4/ACK,
769 mobility y755 pares H6 exactos. Move749=313Applied (312 traslaciones+Stop)
y436Rejected; Target/Clear un Applied cada uno, Basic tres Rejected/un Applied.
Las313 poses ACK y sus rotaciones aparecen exactas en H4 posterior. Root verificó
748 propuestas traslacionales contra580 registros/1024 AABB originales/celda,
separación mínima0,265625m y343 muestras World; retorno≈1,98m (1,9775138699m
restaurando f32). Los52 prechecks de movimiento pasan todos sus conjuncts; los
intervalos medidos0,099845457..0,777339064s no prueban un mínimo estricto100ms.
El ratio máximo Player XYZ/(speed×elapsed real) es≈0,625894. Playerrev109/ACK803
precede Move110/global808 y Basic144/global1091, con baseline NPC154/Player152.
El ACK Basic global1092/effects16 precede HP0 H4rev153/global1098; LastSkill144
confirma UseInvoked/Accepted/BodyEntered, no Cancelled ni Error. El retiro conserva
Player token2/rev2/global1111 y el SHA de nacimiento. Es inferencia de replanteo
por source, no evento replan ni dirección contrafactual.

La regresión nueva mantiene GameTCP preautenticado de fixture,53 inputs
(52 Move y Stop),36B dentro de44B con fragmentos3/41; no ejecuta CSNotify/Leave
completos ni autenticación. Tick original lleva HP1000→1070/MP578; Basic2 original
produce el daño, EOF Game retira la lease antes de logout/Delete/Save, y NPC
regresa sin target, battle ni aggro canónico/relaciones facts. Host Stop usa
SIGTERM/context,769/769 pumps,35 coalescidas,0 timeouts y worker290 exit0;
World0 queda disposed/Units0/tasks0/leases0, conservando índice[0] en esta Scene.
No confundir este lifecycle con la eliminación del índice en App. SQL Scene ejecuta41 escrituras Query/Execute sin contar Prepare: REPLACE
characters1/abilities29/containers7, DELETE collections1/active_buffs1, INSERT
zone_scores1 y UPDATE accounts1. HP0/MP578 y last_login UTC12:56:00 quedan
persistidos; no se afirma pose SQL bitexacta. Los límites de
snapshot Character=null, persistencia SQL redondeada y retención por containers
siguen vigentes. Scene registra8ERROR/36WARN y frontend0ERROR/0WARN. No se acepta
readiness global, paridad Native completa, otros writers, replan instrumentado,
WeakRef, ahorro RAM ni login. El siguiente consumidor sigue siendo la entrada
canónica Character/CSNotify/Leave después del arranque real.

## Personaje completo en la aplicación original — incremento80

`run-20261208T133512401102Z` pasa57 comprobaciones en una ejecución nueva de
World.Program → Game.Program → GameService. Arranque107,9485616s, componente
App121,5143949s y ejecución Docker195,652768s, con restore/build158 warnings y
0 errores. Usa los loaders, SQL original nuevo, SQLite completa y PAK RO ya
acotados en79. No repite la escena1480, frontend11600 ni Go240: sus fuentes
aceptadas se reutilizan; Go conserva349 inputs y el mismo ELF.

La conexión Game anónima se identifica por su Session/endpoint exactos; se espera
DisconnectCompletion y SQL conserva0 cuentas y0 filas de account_id=0. El único
cambio de producción omite UpdateLoginTime cuando AccountId sigue siendo0,
porque su lookup puede crear una cuenta y consumir la política de primera cuenta.
Las cuentas positivas siguen la ruta original, comprobada hasta su UPDATE real.

Una segunda conexión TCP provisiona explícitamente una cuenta preautenticada,
sin LoginNetwork, cookie de entrada, RSA ni autenticación aceptada. Los accesos
default/primera cuenta/primer Character son0 sólo en esta configuración aislada.
AccountManager.Add y CharacterManager.Create originales generan Probehero,
Nuian masculino, equipo y submodelos persistentes. Antes de LoadAccount se guarda
una pose de prueba en179: X=home.X+64, Y original y Z del heightmap original.
La distancia cuadrada4440,8 supera ambos radios actuales25m, calculados desde
SQLite/modelo/escala y el getter raw61=0; no se afirma transitabilidad de esa pose.
LoadAccount reconstruye otra instancia desde SQL; 4C ejecuta Character.Load
completo y asigna Obj269 al Character1000. No hay Add/Spawn/Show/Prepare/Notify
manuales desde el Tool. El state SQL redondea la pose a15787,9/15080,7/107,73;
no se afirma igualdad bit a bit con la pose inicial sin guardar.

Se capturan167 frames completos observados (5 C2S/162 S2C,143.758bytes) en el
capturador acotado16.384frames/16MiB. Los C2S son4C/4E/51/52/01 y los cuerpos
coinciden con el productor original. Se exige el tail ReturnAccountStatus del51,
el CraftOrder del52, logs originales de Spawn/Notify/Completed ordenados, gate
World liberado y ningún error de dispatch/FATAL/ERROR posterior al tail Spawn.
Las banderas Live/WorldEntryCompleted no bastan por sí solas. La entrada conserva
los dos índices exactos, lease1 y Player token2, mismo assignment/epoch68000 que
el NPC, con H4 ACK y SHA completos.

Leave CharacterSelect anuncia10.000ms y tarda10,2013284s, con no-battle/no-slave
observados sin reescribir flags, HP ni temporizadores. Se reciben Granted y
ChangeState Lobby con TCP aún abierto. RETIRE revision2/status1 conserva ticket,
vida y digest completos; desaparecen Directory y ambos índices, leases0 y se
espera el Task real retenido _backendLeave fuera del gate. No se confunde con el
Task inicial del delay ni con LeaveTask=null. Luego EOF une DisconnectCompletion,
elimina tabla y token Stream y actualiza last_login de13:38:13 a13:38:26UTC.
SQL conserva Character1000/HP388/MP300/zona179,14items/7containers y slots BLOB145B;
no se equipara ese tamaño con los85slots. Notify conserva sus efectos originales,
incluidos fidelidad y temporizadores; no se afirma ausencia de otras escrituras.

SIGTERM real termina Main0/worker0,175/175 capturas,74 expiraciones coalescidas,
0 timeouts, owner/leases0 y los cuatro hooks restaurados. WorldManager.Stop
elimina el índice; la referencia dispuesta conserva12 unidades housing originales.
No demuestra GC, ausencia de caches, rendimiento ni ahorro de RAM. Se conservan
157tablas/180marcadores SQL; no son180 migraciones ejecutadas. El log tiene
138ERROR/573WARN/0FATAL: los errores de catálogo siguen los de79, sin ERROR tras
Spawn. Los23WARN adicionales son CharacterManager1, BuffTemplate19 del seed con
ObjId0, IndunManager1 sin portales y ticks World/Tick1+1 de≈914ms. No se promueven
esos dominios a paridad completa ni se ocultan sus exclusiones. Smelting sigue
DEPRECADO/fuera de alcance.

Se conservan dos intentos fallidos, sin sumar sus comprobaciones:132646 llegó
hasta entrada pero el observador leyó HasObservation en otro tipo de evento;
133109 completó Leave pero su lectura escalar exigía DateTime cuando el conector
original devuelve MySqlDateTime. Se corrigieron los discriminantes exactos y la
lectura tipada GetDateTime, sin cambiar producción ni relajar las guardas. Ambos
unieron su limpieza. No se afirma captura de todo el flujo S2C sin cola parcial
al EOF: el lector tolera IOException durante el cierre intencional; sí se
comprueban los tails completos recibidos antes. Tampoco hay login, nuevo combate,
paridad Native global, handoff ni memoria funcional aceptados. El siguiente paso
es conectar el personaje canónico al recorrido de combate con obstáculo existente,
reutilizando los componentes y la geometría aceptados, antes de medir carga
funcional equivalente. El objetivo global de20 tareas continúa activo.

## Recorrido con Character canónico en la aplicación real — incremento81

`run-20261208T142010255014Z` pasa en una aplicación nueva, con13648 comprobaciones
que incluyen validaciones repetidas de los eventos inmutables; ese conteo no
representa13648 mecánicas distintas. El resultado integrado es Create/Save →
LoadAccount → Select/Character.Load → Spawn/Notify/Completed → persecución alrededor
del obstáculo → Basic2 original/HP0 → EOF/guardado → mismo NPC de vuelta al origen
→ SIGTERM/joins. Startup108,8120335s, recorrido69,4495555s, App182,2493682s y Docker
con restore/build255,5446127s; compilación158WARN/0errores. Se reutilizan Go240/vet/
ELF y349 inputs; no se reejecutan Scene79, frontend79 ni Leave CharacterSelect80.

El personaje es Hariharan masculino original (Race5, plantilla9/modelo18/facción109,
mother149), enemigo del guard167/mother148. Nuian101/mother148 de80 es amistoso:
no se sobrescribe ninguna facción para forzar combate. Create produce kit y
retornos182/183; se fija sólo su pose previa a Save/Load en179, Goal22 y altura
original. SQL conserva su redondeo; el estímulo comienza desde la pose real,
sin recolocación posterior. SusManager y los callbacks Program son los originales;
no se nulifican relays ni se crea otro World, proceso o CaptureSchedule.
La cuenta sigue siendo un fixture preautenticado; no se acepta login/RSA.

Dos correcciones de producción fueron necesarias. OnZoneChange intentaba
serializar un Character persistente aún con ObjId0 al cambiar la pose preworld:
el bloque de handoff ahora exige identidad asignada y conserva los demás eventos
base/quest/chat. Además, Targets y los dos puntos de validación de Basic exigían
OriginFaction no nula. Ese campo sólo guarda la facción anterior temporal de arena;
Create/Load originales asignan la facción actual y dejan OriginFaction null.
Se eliminan únicamente esas tres condiciones, manteniendo facciones actuales,
CanAttack/CanSee, HP/flags, índices, vidas, revisiones y digests. La ejecución
corrobora faction109/OriginFaction null, ambos factores de aggro100, permiso original
de ataque/visibilidad y Target/Basic aplicados. No se simula una arena.

El observador existente HostedWorkerView lee la cola limitada del worker real
bajo su lock, sin reemplazar callbacks ni controlar el proceso. Conserva identidad
JsonElement/orden FIFO y falla si pierde solapamiento; mantiene los límites
16384eventos/16MiB, se une antes de SIGTERM y guarda4070 eventos. No es captura
raw del TCP privado ni prueba de todo el stdout hasta EOF. Los errores primarios
y de cleanup permanecen separados. El capturador Game observa329 frames completos:
57C2S (4entrada y52Move+Stop) y272S2C,150651bytes. Cada cuerpo CS de movimiento36B
pasa por TCP/handler originales; speed/getters y elapsed reales limitan XYZ.
El ratio máximo observado es0,66007305; la cadencia nominal100ms no acumula crédito
ni acredita anticheat de producción. Los tails Notify146/Completed152 y sus logs
ordenados se verifican sin ERROR ni dispatch exception posterior a Spawn.

La protección LoggedOn2423 original conserva20000ms desde Select. Al entrar aún
restan18491ms y antes de esperar daño12755ms, con inmunidad melee real. EndTime
aparece MinValue; no se atribuye un deadline a ese campo. Go ya poseía gracia de
observación2s/reintentos acotados y separación Basic300ms de esta cohorte: no se
modificó ese algoritmo, el buff ni sus timers para pasar. Hay7BasicApplied/4Rejected;
la confirmación de daño combina LastSceneSkill139 UseInvoked/Accepted/BodyEntered,
HP World/H4 y un S2C0xDD original (seq325, Skill2/Tl16, NPC268→Player269,
daño1242/absorbido79), seguido por SQLHP0/MP300. No hay Immune0x12 S2C observado:
la rama original de inmunidad usa BroadcastPacket(self=false) y excluye al propio
jugador; no se inventa esa notificación ni se equipara SkillAccepted con daño.

La auditoría independiente reconstruye1631 H4 (1299NPC/332Player), todos sus SHA152B,
los baselines de Move y12 pair-digests (Target+11Basic) desde estados confirmados.
Los1068ACK incluyen TargetApplied1, MoveApplied310/Rejected745, Basic7/4 y Clear1.
De los310MoveApplied hay309 traslaciones; Root comprueba cada segmento contra580
registros/1024 AABB originales, expansión RNE32 y límites de celda: todos libres,
separación mínima0,265625m y cada pose aplicada confirmada en H4 posterior. Esto
cubre las traslaciones aplicadas de esta ejecución; no pretende capturar todas
sus propuestas rechazadas ni sustituir física global/contacto con terreno.
La pose inicial redondeada → point21 también conserva separación conservadora.

Orden local del observador: PlayerH4 cambiado index528/rev105 → MoveACK533/seq106
→ BasicACK1256/seq139 (NPCrev364/Playerrev329) → RETIRE1274 → returned4059. No hay
intento Basic en la fase fuente antes del Move fresco. Se comprueban ticket11,
vida/SHA completos y pareja exacta; no se atribuye un orden TCP global a estos
índices. EOF sólo después del HP0 une DisconnectCompletion y retiro original,
leases0/Directory ausente/ambos índices y token Stream eliminados. SQL conserva
Character1000,14items/7containers y BLOBslots145B; Obj269 pertenece al runtime
de esta prueba, no es una identidad SQL afirmada. El timestamp pasa
14:23:11→14:23:34UTC. Sus coordenadas SQL15720,3/15087,1/123,555 no son una promesa
bitexacta del pose World. La ventana SQL1024filas conserva505DML Query/Execute
(152INSERT/313REPLACE/13UPDATE/27DELETE), excluyendo118Prepare; no es todo el
bootstrap, sólo Save ni filas afectadas/commits individuales. Incluye efectos
originales loyalty+5/divine_clock. Persisten157tablas/180marcadores, no180 migraciones.

El NPC268/token1/epoch68000 regresa a1,9760188236m del origen conservando identidad,
source sincronizado y target/aggro/battle vacíos. Se observan11 fases hasta
returned. No hay comandos de movimiento/skill/HP del Tool sobre NPC. Los campos
constantes de setup en OriginalGuardData.Describe no miden actividad dinámica;
la actividad se acredita con World/H4/ACK/Skill. App cierra worker0,1304/1304capturas,
129 coalescidas/0timeouts, owner/leases0 y cuatro hooks restaurados. World queda
dispuesto/índice[] y retiene12housing originales: no Units0, GC ni ahorro RAM.

El log conserva138ERROR/627WARN/0FATAL. Los errores siguen los catálogos de79;
Smelting sigue DEPRECADO. A los573WARN de80 se suman53avisos del relay Native
sin ZoneLoaded durante CS (fence Go impide destino Native y se observa commit
local) y LootingContainer1 Unsupported LootOwner None:269. No hay ERROR tras
Spawn, envío WZ paralelo ni UpdateAggro Native observado. La prueba no acepta
loot, modo mixto ni todos los productores nativos por esta ausencia de logs.

Tres intentos fallidos permanecen:135616 expuso la serialización preSelect Obj0;
140130 alcanzó entrada pero964TargetRejected, sin CS/Basic, y permitió observar
la expiración natural de protección;141217 ya hizo53CS/daño/EOF pero el token de
startup180s compartido cortó un regreso que avanzaba a4,0299m. El pase final
separa startup180s de un consumidor90s después de ApplicationStarted, manteniendo
los límites75s por fase y joins originales. No acelera ni teletransporta al NPC.
La instrumentación temporal de reject_stage se retiró sin ejecutarse. Ningún
intento fallido se agrega al conteo aceptado. Login, paridad AI/Native global,
otros writers/handoff, caches/WeakRef y RAM/CPU equivalentes siguen pendientes.
La escena integrada en aplicación real queda aceptada sólo en esta cohorte;
el objetivo global de20 tareas continúa activo.

## Incremento82 — coste funcional de la aplicación integrada

Tres procesos nuevos repiten la aplicación original y la misma cohorte: Character
canónico, NPC8172, obstáculo real, daño World/Game, EOF/SQL y regreso. Los pases
150121/150633/151042 terminan0; los recorridos duran41,948/45,590/41,883s y el
mismo NPC vuelve a1,977m aproximadamente. Se reutilizan Go240/349inputs/ELF y
los controles anteriores sin contarlos como reejecutados. No cambia producción.

El runner existente observa `/proc` y cgroup de sus dos contenedores, ligados a
CID y PID/start-time/exe/command-SHA. Clasifica ventanas completas por el timeline
real y excluye CPU entre fases. Dos ventanas5s se sitúan antes de crear Character
y después de su retiro/regreso, con servicios/NPC/captura todavía activos. La
primera no consume la inmunidad LoggedOn20s. No hay GC forzado ni resta estimada
del coste de instrumentación. La fase activa incluye creación/entrada y cierre,
además del combate; las ventanas cortas no prueban reposo prolongado.

PSS en MiB: **mediana de las tres medianas por ejecución**; el rango activo es
entre esas medianas, y el pico es la mayor muestra activa observada.

| Proceso | Antes de Character | Recorrido activo | Después del regreso | Rango activo | Pico activo observado |
|---|---:|---:|---:|---:|---:|
| Game/World .NET |2048,793|2032,683|2053,292|1703,005–2068,049|2130,795|
| Worker Go |41,117|45,203|49,309|43,268–45,254|49,336|
| MySQL aislado |166,300|168,850|168,979|167,218–204,709|204,745|

CPU propia activa: medianas6,667% .NET y0,833% Go de **un núcleo**, con HZ100;
MySQL0% como mediana, con hasta0,685% entre medianas. Cero por ticks no significa
coste continuo nulo. Cgroup incluye procesos auxiliares y el observador: su
memory.current activa mediana es2268,227MiB SDK y318,742MiB SQL, separadas del
PSS y nunca sumadas a él. SDKapp+Go PSS sólo se suma dentro de una misma muestra:
mediana de medianas2076,351MiB. La variación natural de GC no se atribuye a ahorro.

Entorno: Docker Desktop/WSL2 Linux5.15.167.4 x86_64, i9-14900KF, cgroupv1,
SDK10.0.403 fijado por digest con3GiB/2CPU y MySQL fijado con512MiB/1CPU;32CPU
visibles y VM MemTotal33524871168B. Contexto idéntico60416000B/4581inputs,
87dependencias C# y349Go, sin compilar WIP ajeno. Mismos catálogos/configs/SQL/PAK
RO; cada DB es nueva, pero no se vacía page cache del SO. El sampler sólo usa
contenedores propios; no se opera ninguna Zone de jugadores.

Cadencia: pausa1s más docker-exec (~1,2s),378/392/372filas, todas las coberturas
requeridas, PID coherente y ningún error del recolector. Hay3–4 muestras de PSS
por ventana corta y2–3 intervalos CPU. UTC portable tiene resolución1s; el
clasificador incorpora la incertidumbre, no inventa nanosegundos. El máximo
PSS .NET de todos los pases es2210,789MiB. El pico cgroup SDK2351,898–2448,617MiB
incluye compilación, tmpfs y cache: no es el pico exclusivo del servicio.
Cgroupv1 memory.usage puede ser aproximado; swap.max no disponible queda null.

El intento145031 conserva escena PASS pero medición inválida: el primer sampler
suponía cgroupv2 y `%N` no existía en BusyBox. Se corrigieron ambos contratos y
el cierre de errores antes de los tres perfiles válidos; ese intento no se suma.
La auditoría independiente revisó contadores crudos del primer perfil y luego
identidades, fuentes, inputs y agregados de los tres. El observer se une antes
de eliminar los contenedores. Main/worker terminan0, leases0, hooks restaurados,
World index[]; la referencia World dispuesta conserva12housing originales.

Autor privado habitual: `artifacts/zonego/world-capture-schedule-probe/validation-main0-functional-cost-author.json`;
agregado: `canonical-application-functional-cost.v1.json`. Se conservan el dossier
y autor81 exactos en `history/pre-main0-functional-cost-update`, sin copias completas.
El sampler tiene SHAfd4606eef037996bf4cedb4e0d2dec2e9578871308a5927f6b633e0b7ca80057;
el runner medido,77e373c89cadefe05aaa94ad0a38abb4897e11e8ecf5626f9fef7d8190ba8fa7;
el contexto,178ad2a8427471db0fe643da5d8f2ec333c730e932a23e990b543b39b84e6e47.

Aceptamos **coste absoluto de esta cohorte**, con Tool/capturas habilitados.
No hay baseline Native funcional equivalente ni ahorro porcentual, tamaño alpha,
proyección94Zones, soak o capacidad multizone aceptados. PSS no es compromiso
privado Windows. Tampoco separa heap vivo de basura recuperable/asignación nativa.
El siguiente bloqueo medido es el coste dominante de Game/World: identificar su
retención/carga global y probar una reducción conservando este recorrido y sus
controles de autoridad/identidad/persistencia. No basta aligerar el worker y mover
costes al host. El objetivo global y los20estados del backlog siguen abiertos.

## Incremento83 — tabla del PAK en lectura con memoria acotada

El lector global de Game/World conservaba la tabla cifrada completa después de
construir su índice. El App original152701 observó FATLength175827456B y
Capacity268435456B:256MiB reservados por ese array, no256MiB de PSS demostrados.
Ahora las aperturas RO leen registros originales336B mediante SubStream acotado
y un buffer temporal128KiB; FAT quedaLength/Capacity0. Conservan523291entradas,
3deleted y ambos hashes originales de world.xml/heightmap. Es una copia global
por lector de Game/World, no una copia por cada ZoneGo.

El algoritmo de offset/alineación y los layouts A/B/F permanecen iguales.
ReadExactly exige el registro completo; no cambia campos, claves ni índices.
LoadRawFAT explícito y la ruta writable conservan su almacenamiento original.
ReadFileTable público puede releer on-demand con archivo RO abierto y FAT vacío;
si se cargó raw explícitamente, procesa ese buffer como antes. ReadHeaderRO
libera también un buffer previo al reabrir el mismo objeto RW→RO. El finally
cubre el parser; un footer corto puede fallar antes de él, sin nueva garantía de
limpieza de todos los errores de apertura. No se cambia la doble lectura del
constructor ni se añade concurrencia segura. BufferedStream dispone SubStream;
SubStream no cierra el FileStream propietario. Export busca por índice/offset.

Las16pruebas focales pasan:12casos de apertura/index/MD5/times/exports/missing,
rechazo de escrituras RO, raw explícito, on-demand, RW Save/Replace/Add/Delete,
reapertura y archivos vacíos para A/B/F, más4SubStream. Sólo escriben paquetes
sintéticos pequeños en /tmp; ningún cliente/PAK real se modifica. Se compila el
proyecto UnitTests completo desde HEAD inmutable y dos overlays propios, luego
se filtra ese namespace. El primer build3GiB agotó memoria en el analizador
Roslyn, antes de ejecutar tests. El build focal final6GiB pasa16/16; las
aplicaciones medidas mantienen3GiB. Este límite de compilación no es RAM runtime.

Tres pases finales Docker:154928/155341/155737, todosPASS0/medición válida. El
Character original entra, mueve, recibe daño World/Game, sale por EOF/SQL y
el mismo NPC regresa≤2m. Conserva LoggedOn20s, vidas, autoridad y cierre. Las
fuentes/configs/inputs son idénticas entre pases y sólo AAPak difiere del
baseline inmediato152701; el Tool ya contiene la observación O(1) de FAT en ambos.
El samplerfd4606… no cambia; el runner sólo admite ese archivo Commons concreto
como overlay en la aplicación Main0. Se reutilizan Go240/349inputs/ELF, sin
atribuir nueva ejecución a esos controles anteriores.

PSS activo: mediana de las tres medianas por pase, con rango entre esas medianas.

| Proceso | Incremento82 MiB | Incremento83 MiB | Rango83 MiB |
|---|---:|---:|---:|
| Game/World |2032,683|2085,489|1903,802–2197,046|
| Go |45,203|43,174|43,100–45,152|
| MySQL aislado |168,850|171,121|170,386–171,596|

**No se demuestra ahorro residente total:** Game/World sube52,806MiB en esta
mediana y los rangos se solapan; no se atribuye causalmente la variación al
lector ni a GC. La reducción demostrada es del buffer raw retenido, no de los
≈2GiB completos. CPU propia activa mediana6,667% .NET/0,833% Go de un núcleo,
con resolución de ticks; SQL mediana0 no equivale a coste continuo nulo.
Cgroup SDK activo2330,781MiB y SQL317,051MiB se mantienen separados del PSS.
Startup109,213/109,986/109,262s (mediana109,262;82mediana109,572), sin promesa de
aceleración. Se mantienen el muestreo1s+exec, las ventanas5s, Tool/capturas activos,
cache SO sin vaciar y límites/entorno del82. No hay benchmark Native equivalente.

El prototipo sin buffer153906 pasó la escena/FAT0 pero tardó132,222s en startup;
las lecturas agrupadas corrigen ese coste observado. El segundo pase encolado
154328 se canceló137 sólo en su SDK propio, antes de la aceptación final, y el
runner retiró ambos contenedores. No se suma a los tres pases finales ni al
resultado. Se conserva su evidencia y el fuente59KiB del prototipo, sin copias
completas. Las tres versiones de Unit y el fallo3GiB quedan diferenciados.

Cada final une Main/worker0, captura sin timeout, leases0/hooks restaurados e
índice World[]; conserva12housing en la referencia dispuesta. Las auditorías
independientes revisan fuente/ownership y después fuentes/inputs/identidades,
metadatos retail, coberturas y agregados de los tres. Los16asserts nuevos tienen
revisión Root; su autor no se presenta como revisor independiente de sí mismo.

Autor: `artifacts/zonego/world-capture-schedule-probe/validation-main0-pak-FAT-streaming-author.json`;
agregado `canonical-pak-FAT-functional-cost.v1.json`. Dossier/autor82 se preservan
en `history/pre-pak-FAT-streaming-update`. ContextoSHAcba28a8428bfdd4a5de0e14e306e99217496c8851c542fcf3e7c1297e140fe6b;
AAPak79fcb5f9b7d63b3bd9b3fd761c468eb6b8ba739f4a429f1bb0a1baf820d0d59b.

Siguiente bloqueo medido: atribuir memoria administrada/nativa y reservas frente
a PSS, con observación sin forzar GC en el mismo App. SQLite abre el archivo RO;
la fuente no copia sus552MiB a una DB en memoria. Modelos y diccionarios globales
sí permanecen en managers, y hay consultas SQLite durante runtime; no se borran
catálogos ni se atribuye un tamaño de heap sin medirlo. El objetivo global, sus
20estados y los límites de cohorte/login/otras mecánicas/escala siguen abiertos.

## Incremento84 — memoria administrada y vida de transforms AES

El mismo App añade observaciones GC acotadas al timeline existente: lectura sin
colección solicitada, contadores antes/después y UTC que encierra todas las APIs.
GetTotalMemory(false) estima heap sin fragmentación, puede incluir basura todavía
no recogida; GetTotalAllocatedBytes(false) es acumulado aproximado, no retenido.
GCMemoryInfo informa su últimoGC por Index/generación; no censa objetos vivos.
CommittedBytes del heap no equivale a PSS/commit Windows ni reservado virtual.
CountsChanged=false tampoco garantiza atomicidad o ausencia de GC de fondo.
No se calculan bytes nativos restando estas contabilidades. Los pequeños DTOs y
la captura del Tool permanecen incluidos; no se cambia configuración del GC.

Se observa primero el productor83 y luego sólo se corrige el ownership de los
transforms de EncryptAES/EncryptAESUsingIV: using ICryptoTransform dispone el
transform al terminar TransformFinalBlock o al fallar, antes de disponer Aes.
Firma, clave, IV, CBC/None, buffers, layouts y catch LastAESError→null se conservan.
Los helpers CryptoStream y la doble lectura del constructor no se modifican.
La revisión focal del código [.NET10.0.0](https://github.com/dotnet/runtime/blob/v10.0.0/src/libraries/System.Security.Cryptography/src/System/Security/Cryptography/AesImplementation.cs)
se usa como comparador de ownership, no como prueba del binario10.0.14 medido.
El contrato IDisposable y los resultados ejecutados cierran el cambio de código.

Los dos pases161433/162724 terminanPASS0, con mismo Tool3153f7…/Go/inputs/método y
la única diferencia compilada en AAPak79fcb5…→2eb47c…. El runner/sampler no cambian.
Los datos GC se interpretan desde la referencia XML del SDK10.0.403 fijado:
Microsoft.NETCore.App.Ref10.0.14/System.Runtime.xml; extracto privado9c8437f7….
La ruta bootstrap retorna antes de Scenarios/PlayerScene y no llama los collectors
manuales de DoodadSave ni ZoneGoLabInstances. No se fuerza GC en estos pases.

| Observación | Antes | Cierre explícito |
|---|---:|---:|
| Startup s |108,706|109,173|
| PSS activo Game/World MiB |2090,580|2143,402|
| Estimación managed al ApplicationStarted MiB |1448,226|1396,217|
| Committed managed informado MiB |1912,848|1960,934|
| Asignado acumulado al ApplicationStarted GiB |13,217|13,213|
| GCIndex/generación informada |638/0|646/0|
| Colecciones gen2 observadas |17|17|

**No hay ahorro residente demostrado ni benchmark de rendimiento aceptado:** es
una observación por variante, con la variación conocida del83. No se repiten dos
pases extra para buscar una cifra favorable. El contador pending612→610 no está
tipado por clase y no se atribuye a AES. Las cifras apuntan a una componente
administrada importante, sin atribuir a clases/catálogos concretos ni separar
basura de objetos vivos. El GC informa2304MiB disponibles bajo límite SDK3GiB;
modo Workstation/Interactive observado. La asignación acumulada≈13GiB es volumen
de trabajo desde proceso, no RAM simultánea. El host compartido sigue≈2GiB PSS.

Los16tests existentes pasan con el nuevo productor (12PAKA/B/F+4SubStream), build
Linux6GiB separado del App3GiB. Ejercitan el helper de IV por defecto; no se
atribuye cobertura dinámica específica al helper de IV personalizado, cuyo cambio
de lifetime se revisa estáticamente. El PAK real conserva FAT0/0,523291entradas,
3deleted y2assetsSHA originales. En ambos pases el Character original completa
entrada/CS/persecución/daño/EOF SQL y el mismo NPC regresa≤2m, con vidas/autoridad
intactas, Main/worker0, capturas unidas, leases0/hooks restaurados e índice World[].
Permanecen12housing en la referencia dispuesta. No se amplía aceptación de loot,
login, AI/física global ni otras mecánicas. Go240/349inputs se reutilizan.

Se descartan dos hipótesis para guiar el siguiente trabajo: SQLite abre filesystem
RO, no copia los552MiB enteros a memoria; la cuadrícula560×608 tiene340480Region
y locks, con arrays de objetos/vecinos y heightmaps ya lazy. Su conteo de cuerpos
base apunta a decenasMiB, no demuestra1GiB. Volver sparse toda la cuadrícula sin
respetar identidad/AOI/actividad rompería consumidores; no se hace ese rediseño.

Autor privado habitual: `artifacts/zonego/world-capture-schedule-probe/validation-main0-managed-memory-author.json`;
dossier/autor83 preservados en `history/pre-managed-memory-lifetime-update`.
Se acepta telemetría fiel y cierre correcto de recursos con bytes/API/escena
conservados. Sigue medir coste marginal y comportamiento con más NPCs compartiendo
World/datos: el worker actual sólo demostró un controlador. Se necesita estado por
vida y correlación por slot; un segundo NPC pasivo no sustituye la aceptación de
varios controladores activos sobre geometría real. Se conserva todo el objetivo.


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


## Incremento86: encuentros repetidos y vida recreada (2026-12-08)

El App privado `run-20261208T180903156815Z` completa dos encuentros con el mismo
NPC original, vida y home: dos Characters canónicos, daño World/Game, retorno≤2m
y rearme con facts conocidos vacíos, Clear exacto y H4/mobility posterior al Stop.
La recreación con A todavía viva se rechaza sin consumir caché; tras retiro exacto
la fábrica reutiliza ID268 con token/generación4, frente a1 de A. El retiro antiguo
no modifica B; su controlador empieza idle con contador0. Todo termina unido.

Autor y límites: `artifacts/zonego/world-capture-schedule-probe/validation-main0-repeated-encounter-author.json`.
Go261+vet, 609tramos ACKWorld auditados y regresiones H5 pasan. No es respawn
automático ni AI/física completa. Falta cerrar una ventana de retiro en caliente:
un ACKMove puede salir antes de RETIRE y una propuesta Go posterior aún de la
vida vieja puede cerrar el owner. Siguiente: retener ese callback en el mismo
control existente, reproducir y corregir rechazo/barrera sin afectar al otro NPC.
El objetivo completo sigue activo y se conservan los20estados del backlog.

Mismo Program/World0/worker/owner179 durante ambos encuentros. Duran65,655s y
48,004s; retornos1,977214m/1,974533m; 2+2Ping/Pong originales. El consumidor
repeat tiene180s explícitos, frente a90s de85; startup180s y esperas75s originales
siguen iguales. La primera adquisición puede ser rechazada y reintentada dentro
del mismo ordinal. La fuente Lua es return_state268432f6…/almighty0112202a…;
no se ejecutó Lua ni una Zone PE para la prueba.

App compila y termina0 con SIGTERM, callbacks restaurados, leases0, captura
2251/2251 unida con318coalescencias/0timeouts. World dispuesto retiene12housing
y no está indexado; no es demostración de liberaciónGC. B nace con0encuentros,
Target0 y sin fases posteriores de A después de su RETIRE ACK. La auditoría del
verificador existente usa H4 inicial real y609ACK Move únicos de A (incluidas
paradas y ambos encuentros), todos separados del conjunto estático, sin Z del
descriptor ni línea recta alternativa. Los22tramos fuente y sus inversos pasan.

H5 `zone-actions-probe/run-20261208T180208097486Z` repite positivo, diez negativos
y el control nuevo25checks. Sus tres fuentes Owner son idénticas a las del App;
el Host recibió después una corrección de finally/cache no ejecutada por H5,
y queda compilado/ejercitado en el App final. Se conservan ambas procedencias;
no se afirma que ambos DLL World sean el mismo binario.

Mediana PSS activa (98muestras): Go51,828MiB, host2031,730MiB y MySQL206,290MiB
separados; CPU mediana Go0,840% y host7,746% de un núcleo. Es un único recorrido
más largo con instrumentación, no pendiente por NPC, mejora sobre85, memoria
Native equivalente ni proyección para todas las Zones. No hay copias completas
de checkout/cliente/DB; contexto/assemblies de build siguen en RAM.

## Incremento88: consumidor activo en el mismo repeat-guard

Desde este incremento `--repeat-guard` conserva dos cuentas/sesiones canónicas:
A1 termina normalmente; el segundo Player atraviesa A2 activo → retirada exacta
de A → recreación B → B1/Basic/EOF/retorno. Se reutiliza la prueba86/87 de dos
encuentros completos de A. No hay otro modo, cuenta, reloj ni harness. La propiedad
opcional de Cohort sólo permite al App esperar sus APIs de lifecycle fuera del
gate; por defecto es null y no cambia los demás recorridos.

El runner exige `active_NPC_retirement.passed`, además de los anteriores tails,
persistencia y cierre. El pase `run-20261208T185414401262Z` compila con Game/World
idénticos al App87 y termina0; el primer intento de compilación queda rechazado.
El query existente inicia una cadena por fullLife/H4:312tramos de A y313de B,
sin segmento artificial que una ambas vidas por ID. La retención de A por el
Tool para rechazar su retiro obsoleto no constituye un test de GC o RAM.
Detalles y autor en [PROGRESS](PROGRESS.md#incremento88-retirada-con-target-activo-y-continuidad-del-jugador-2026-12-08).
