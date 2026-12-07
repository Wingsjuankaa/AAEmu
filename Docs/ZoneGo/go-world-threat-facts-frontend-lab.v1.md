# Frontend privado de facts World H3 — laboratorio

Estado: validado como laboratorio con los scopes desglosados abajo, posterior a HEAD61
`dfa4e811611da476fb55ceb147ef717a7caf871d`. No activa `Program`, servicios,
`ZoneLoaded`, selección de target ni combate. El primer pase de este documento
no prueba el puente Game→Go: separa el codec/frontend de esa integración.

## Autoridad

World calcula y muta sus componentes Damage/Heal/Direct y ejecuta sus relaciones,
quests, HP y muerte síncronamente. El frontend H3 recibe valores absolutos ya
committed; no muestrea getters, no multiplica factores, no vuelve a ejecutar
`AggroEffect`/`AddUnitAggro`, ni hace rollback de gameplay ante un fallo de red.

H3 es un perfil opt-in distinto de H1 y H2: `WorldThreatFactsV3=2`, Hello32
`AA10GOH3`, versión3, features exactas `0x2f`. H1 conserva `0x0f`, H2 conserva
`0x1f`. H3 rechaza comandos/resultados Direct V2. Actor BEGIN/UPDATE/RETIRE
conserva Context96 y Receipt80; sólo usa la cola asíncrona acotada de perfil.

## Wire acordado

Todos los campos multibyte son little-endian. Life48 contiene token u64,
ObjID u32, kind u8, tres bytes reservados cero y SHA256 del body de admisión.
No lleva stats ni ContextRevision: identifica una vida estable admitida.

Snapshot `0x7f05` tiene body `112 + 60*n`, magic `AA10WTF1`, schema1/op1 y
máximo128 filas (7792B). Incluye epoch, secuencia, zone/instance, WorldRevision,
PreviousRevision, flags y vida owner NPC. Cada fila contiene vida source y
tres int32 Damage/Heal/Direct. Se ordenan por ObjID estrictamente ascendente,
sin duplicados. Total se deriva con wrap de32bits; no se transmite ni se aplica
ningún clamp o regla de fila positiva.

ACK `0x7f06` tiene144B, magic `AA10WTA1`, schema1/statusAccepted1. Repite scope,
epoch, secuencia, ambas revisiones, vida owner, número de filas y flags, además
del SHA256 del body canónico completo del snapshot. No existe ACK Rejected;
un frame inválido o una discrepancia cierra la réplica. Framer H3:148B.

Flags: Baseline=1 y OwnerDead=2. Baseline sólo inicia un owner de la réplica,
PreviousRevision=0 y WorldRevision>0. Las normales exigen PreviousRevision
igual a la última confirmada y WorldRevision mayor, sin exigir +1. Una revisión
puede saltar al coalescer snapshots completos de mutaciones World ya ejecutadas.
Baseline posterior sobre el mismo owner se rechaza. Resync de Game necesita una
réplica nueva y readmisión de vidas, no un reset de contador oculto.

OwnerDead exige filas0 y queda latched hasta RETIRE. Puede confirmarse otra
terminal vacía de revisión mayor; una snapshot alive posterior no revive esa
vida. El puente transforma la proyección operativa de un owner muerto a filas0;
eso no elimina filas de Game ni cambia crédito, loot o el orden de muerte.

## API y ownership

`GoPrivateActorDirectory.ApplyWorldThreatSnapshotAsync(owner, worldRevision,
flags, rows)` recibe filas `GoWorldThreatFactsRow(SourceLifeHandle, Damage,
Heal, Direct)`. Copia y ordena los valores al entrar, fuera de locks. El caller
no puede modificar una operación enviada alterando después su colección.
La cola común serializa actor lifecycle y snapshots: una operación activa y
hasta16 pendientes. Un overflow de facts cierra la réplica: World permanece
committed y debe tratarla como Unsynced.

No se guarda una segunda tabla quietview en C#. Tras ACK se conservan sólo
metadata acotada por actor capacity: vida owner, última WorldRevision,
secuencia, SHA, terminal y estado Pending/Confirmed/Unsynced. Las filas se
liberan al terminar la operación. `TryGetWorldThreatSync` exige assignment y
vida actuales; Confirmed es diagnóstico de replicación y no concede readiness.

El ACK se coteja campo por campo y con todas las vidas de la snapshot pendiente
antes de actualizar metadata o completar la tarea. Un ACK exacto de la última
operación puede repetirse mientras hay una nueva pendiente: se ignora sin
completar esa nueva operación. No se acepta un ACK arbitrario por ObjID.

RETIRE/replace invalidan conservadoramente la confirmación de todos los
owners, conservando revisiones y terminal hasta RETIRE. UPDATE conserva los
facts y su ACK: Life48 no depende de ContextRevision ni stats. C# no mantiene el grafo
para intentar reducir esa invalidación. RETIRE concurrente con facts en vuelo
cierra el owner de transporte por incertidumbre; un bridge debe drenar fuera de
gameplay o aceptar ese cierre, nunca posponer la muerte síncrona.

`MarkWorldThreatUnsynced(ticket, reason)` revoca sólo esa réplica Go. Cierra
waiters/cola y retira metadata sin llamar a código Game. Ni send=true ni un
ACK antiguo pueden volver a publicar una vida retirada. Los timeouts de Hello,
actor receipts y facts se verifican también al recibir, además del poll.

## Evidencia inicial y límites

`artifacts/zonego/world-direct-mirror-probe/frontend-20261207T123429538037Z`
contiene el primer contexto RAM HEAD61+12 overlays y logs: H3 codec y Commons
TCP real con peer C# controlado,34 comprobaciones; compatibilidad controlada
V1,192, y V2,161. Full Game/World compila con0 errores y152 warnings de base.
El contexto excluye Game/Go WIP ajenos y conserva hashes antes/después.

Los Tools V1/V2 del repositorio no se editaron: sus proyectos derivados en RAM
añaden una referencia a Game porque su glob de GoActors incluye desde61 el
adapter que usa tipos Game. Esa derivación está declarada en el manifest.

El peer controlado sólo prueba contrato, TCP y receipt bookkeeping. Sus bodies
de actor son sintéticos y opacos al receptor C#; no se presentan como WZ7 válido
ni como admisión Go. Las pruebas adicionales de correlación/cola y la futura
integración con Units originales, outbox y worker H3 real tendrán evidencias
separadas. No se reutiliza el TCP58 como aceptación de este perfil.

El pase focal `focused-20261207T124202727317Z` amplía el Tool a110
comprobaciones: nueve ACK con campos correlacionados discrepantes,128 filas,
overflow de cola con finalización de todos los waiters, lifecycle concurrente,
timeout, Stop y baseline repetido. La producción de nueve C# coincide por SHA
con el primer pase; sólo cambió el nuevo Program del Tool, por lo que no se
repitieron las campañas de compatibilidad V1/V2. Este pase tampoco acredita
todavía una réplica Go H3 ni los efectos originales Game.

## Recorrido original y orden de muerte

El primer pase `original-20261207T130653352475Z` usa Game6 del autor, el bridge
World y el frontend H3, junto al ELF de producción
`863aac643b067dbc2fb44c7cbc980018b1db27debd3a0e27c9304cac4899dc90`.
Compila Game/World/Commons completos desde HEAD61 y overlays explícitos en RAM;
no ejecuta GameMain ni World Program. Termina con55 comprobaciones originales,
0 errores/152 warnings de base, y conserva hashes de fuentes antes/después.

Se ejecutan seis `AggroEffect.Apply` originales, ocho eventos `OnAggro`, Heal
con IgnoreHealAggro, Damage/tagging, Copy/Reset, NoFight/Returning, limpieza,
reuso Player del mismo ObjID con otro token y un callback quest que lanza después
del commit. Un error de callback se conserva y el snapshot refleja el estado
real; Go no reintenta la skill. Los cuatro negativos añadidos para alias de
tokens en el codec forman parte del preludio obligatorio de ese modo.

El Tool usa `Npc`, `Character`, `Unit` y managers concretos, sin overrides de
daño/muerte/paquetes/MaxHp. Las fórmulas constantes de NPC (MaxHealth1000 y
otros términos1), managers con datos vacíos y los datos de tags/buffs son
fixtures sintéticas, no un catálogo retail. Los bodies se generan con los
writers C# originales sobre esas mismas Units y posiciones de fixture
explícitas. La captura de paquetes usa `GameConnection`/`Encode` reales y una
seam `ISession` de salida; no acredita entrega a un cliente.

Un proxy TCP privado duplica exactamente la snapshot seq2:16 commits reales
Go producen17 ACK/eventos de facts por un replay, no un segundo efecto World.
Los18 estados Game observados se reducen a16 snapshots enviados al coalescer
dos versiones. Las observaciones repetidas del outbox se deduplican por
StreamId/WorldRevision; las etiquetas no se cuentan como enqueues.

En el caso letal, el proxy retiene un ACK **producido por Go**, sin fabricarlo.
`ReduceCurrentHp`→`PostUpdateCurrentHp`→`Npc.DoDie` originales completan antes
de liberarlo. La contribución, OnDeath, World.OnUnitKilled y OnKill ocurren en
ese orden una vez; OnKill ve Direct12 y rank0 antes del clear. Game ya tiene
HP0 y tabla/reverse vacíos mientras Pump sigue pendiente. Se observan además
una snapshot Game terminal con la fila de crédito12 y la siguiente limpia;
Go termina con owner terminal y filas0. Repetir el daño con HP0 no repite muerte.

El killer es otro NPC, Taggers se limpia previamente, Dungeon es null y
SpawnManager es null: se evita la rama de XP/honor/pets y el corpse scheduler.
El loot fixture vacío sólo comprueba que GenerateLoot se ejecutó y retuvo el
killer correcto. OnAggro/contribución no prueban pago de quest, XP o items.
Tampoco se ejecuta DamageEffect completo. La réplica de facts no sincroniza HP
del actor Go: OwnerDead opera sobre la tabla, sin afirmar health replication.

El contraste de DTOs reconstruye bytes canónicos/SHA y compara todos los ACKs,
vidas y generaciones con `WorldThreatOwner.Rows`, emitido desde el store real
Go. Hay28 eventos totales y close purga actors/owners/relations/lives. La
verificación independiente Root se conserva aparte del contraste del autor.

## Fallo real y recuperación

`recovery-20261207T131918023867Z` dedica otro FullWorld/E2E exclusivamente a
recuperación, sin repetir el positivo ni suites Go/Game. Usa el mismo ELF y
el helper Game de lease atómico `d509bd4b...` con bridge `c710e284...`.
Pasa14 comprobaciones,0 errores/152 warnings, fuentes idénticas antes/después.

Después de commit World12 y con ACK real retenido se corta el enlace. El Pump
falla y la réplica queda Unsynced; Game conserva score12 y autoridad/captura
locales. Otro efecto original suma hasta15 con ZoneAuthority=true, sin relay,
retry ni cambio de HP. El Go viejo sale1 por EOF, resultado esperado del fallo.

Sin StopCapturing, `ResyncBaseline` asigna stream2/revisión World3. Una nueva
Directory y Go de epoch17001 readmiten las vidas y reciben baseline absoluto15
con Previous0. El código no vuelve a aplicar factores ni efectos. Dispose del
bridge viejo usa su lease y no detiene el nuevo source; su detach se rechaza
con InvalidOperationException. El bridge actual limpia su propio lease al
final. El segundo Go termina0 por su duración. Los epochs son seeds explícitos
del laboratorio, no un issuer durable entre reinicios World.

Las fuentes del primer positivo y de recuperación se registran por separado:
el helper añadió posteriormente las cuatro operaciones atómicas de stream y
el bridge las usa para impedir que un consumidor viejo robe/borre el baseline
nuevo. No se reetiqueta el primer pase histórico como ejecución de esos cambios.

La cola se prueba antes con el peer controlado; las pruebas originales y de
recuperación acreditan aplicación numérica y lifecycle de **este perfil**.
Quedan fuera Program/productive scheduler, gameplay global, AI/target,
loot/quest payout, NativeWorld, ZoneLoaded y ahorro funcional de RAM de Zone.

## Delta de copia acotada

La revisión detectó que una colección pública personalizada podía cambiar
`Count` entre validación y asignación, o entre validación de fila y escritura.
El frontend captura Count una vez, comprueba0..128 y copia únicamente ese rango.
El encoder público hace lo mismo: asigna un body acotado, lee cada índice una
sola vez y valida/escribe ese mismo valor local, sin enumerar la colección.
No añade otra copia ni modifica bytes canónicos para las filas ya desprendidas.

`copy-budget-20261207T133335945945Z` pasa10 comprobaciones del delta y compila
World/Game/Commons completos con0 errores/152 warnings de base. El caller
IReadOnlyList responde Count1 primero y129 después, prohíbe enumeración y sólo
admite una lectura de índice0. Tanto codec como frontend confirman una fila
3/−2/7; el segundo lo hace por Commons TCP real con peer C# controlado. Counts
iniciales−1 y129 fallan antes de indexar. No ejecuta Go ni repite las suites
anteriores: el ELF montado y su hash sólo son dependencias de procedencia.

El nuevo autor `validation-copy-budget-author.json` fija las17 fuentes actuales
y las7 dependencias. `validation-author.json`13bd... y los pases55/14 conservan
sus fuentes históricas exactas. La herencia se limita al camino normal con
colecciones inmutables; no se presenta ese positivo como otra ejecución del
codec modificado. Los tres deltas son codec, guard de copia y Program del Tool.
