# Acciones por vida sobre el owner de Zone

Contrato de implementación H5, basado en HEAD66 `5fbdd8a7f7c8151db3fda286926c52bf67e1359d`.
Todavía no acredita ejecución ni aceptación. Es protocolo privado Go/World nuevo;
no son opcodes ni envelopes del cliente o de Zone nativa. El movimiento interior
sí conserva el writer/parser y los efectos originales de World. H1–H4 permanecen
sin cambios. La funcionalidad completa, población, AI, física y ahorro de RAM
del roadmap siguen pendientes.

## Negociación y límites

H5 usa Hello magic `AA10GOH5`, versión5, features exactas `0xef` y enum propio4.
Sólo el perfil combinado nuevo `go-zone-actions-lab-v1` lo selecciona. El perfil
`go-zone-runtime-lab-v1` sigue negociando H4. Helpers por conjuntos explícitos:
WorldState H4/H5; WorldFacts H3/H4/H5; WorldActions H5. Direct continúa sólo H2.
Se conservan las reglas de scope/epoch y rechazo de instance sentinel.

Request opcode `0x7f09`, ACK `0x7f0a`. Un pending y un último resultado por owner,
sin otro registro de NPCs. Deadline explícito `action_timeout_ms` (1..3600000),
obligatorio en el perfil de acciones y ausente/cero en el perfil H4. EOF, timeout,
ACK inválido o commit incierto revocan ambos transportes. No se crea un timer por
NPC. El bucle sigue procesando observaciones, Facts y RETIRE mientras espera ACK.

## Layout little endian

Header16: magic8 (`AA10ZAR1` request, `AA10ZAA1` ACK), versión u16=1,
kind u16 (Move=1, Remove=2), body bytes u32 (216 o224). Longitud exacta, EOF y
reserved/padding cero se validan antes de usar el mensaje.

Ticket56 desde offset16: ocho u32 en orden ownerZone, normalJoinInstance,
actorInstance, runtimeWorld, transformInstance, spatialZone, worldSpawnRoute,
normalSession; luego generation/controlSerial/actorEpoch como tres u64.
Sequence u64 en72; Life48 en80 (token u64, ID u32, kind u8, reserved3,
snapshotSHA32). Primera cohorte NPC kind1. Contadores positivos <=2^63-1,
salvo baselineRevision Move que admite0 como observación ausente.
Se compara todo el ticket provisionado, también las referencias locales exactas
en World; los escalares no constituyen autenticación de producción.
NormalSession es el ID u32 del emisor original, no un contador; su valor0 es
válido y no reemplaza la comparación de la conexión exacta ni del ticket completo.

Request216: baselineRevision u64 en128; baselineDigest32 en136;
payloadBytes u32 en168; reserved u32 en172; union40 en176.
Move tiene payloadBytes40: body original UnitMoves count1 + record simple36,
Unit discriminator1, flags2/4, ActorFlags4 e ID igual a Life. Coordenadas WORLD,
rotación raw i8x3 del formato de movimiento original de128 pasos. Se validan
posición finita y representable y el record entero; no controller/parent/push/
ground/flying unions. No se inventan unidades ni restricciones de velocidad,
delta, timestamp, stance o alertness que no existan en el formato original.
El envelope admite baselineRevision0..2^63-1 y digest arbitrario: World rechaza
baseline ausente o incorrecto antes del commit. La API Go ordinaria sólo emite
Move cuando ya tiene una observación; no fabrica una al recibir una orden.
Remove tiene payloadBytes4: delay i32 seguido por36 ceros; baselineRevision y
digest cero. Delay<=0 admite retirada inmediata. Delay>0 es un valor estructural
válido pero se rechaza antes de commit en esta primera implementación.

ACK224: header/ticket/sequence/life hasta128; SHA256 de todos los216 bytes del
request en128; baselineRevision/digest40 en160; status u16 en200; effects u16
en202; pose WORLD3xf32 en204; rotación raw3xi8 en216; cero byte219 y u32 en220.
Status: Applied=1, NoChange=2, RejectedBeforeCommit=3. Effects sólo admite
WorldPoseCommitted=1 para Move Applied y RetireCompleted=2 para Remove Applied;
resto cero. Los40 bytes de baseline del ACK son eco EXACTO del request en los
tres estados, incluido ausente/stale; no son una nueva observación. Los
ACK Move ordinarios contienen pose/rotación actuales capturadas en el
dispatcher, finitas, también al suprimir idle o rechazar sin mutación. La
excepción de retirada descrita abajo lleva pose/rotación cero como dato ausente,
sin captura World ni autoridad sobre la posición. Remove
siempre lleva pose/rotación/baseline cero. No hay promesa de entrega a clientes.
ACK Remove Applied sólo sale después del receipt H4 RETIRE.

## Baseline reproducible sin otra copia por actor

Digest nuevo, distinto del SHA del envelope H4: SHA256 de128 bytes canónicos:
domain8 `AA10ZAB1`, epoch u64, ownerZone i32, actorInstance u32, Life48,
WorldStateRevision u64, ActorObservationState48 original. State48 mantiene
runtimeWorld u32, coordinateFrame u32, flags u32, HP/MP i32, scale f32 y pose/rotación
WORLD3xf32 cada una. Se calcula desde el único observation view Go existente;
no se añaden32 bytes a todos los actores.

World exige sync confirmado, misma revisión y digest recomputado del estado
ACTUAL en el dispatcher antes del primer write. Baseline ausente, obsoleto o
físicamente no admitido produce RejectedBeforeCommit, consume secuencia y guarda
resultado; no se reajusta silenciosamente. Después de Move se captura y confirma
otra observación H4/H5 antes de Stop u otro Move. ActionACK no modifica el
observation view, el snapshot de nacimiento ni su revisión.

## Secuencia, retirada y efectos originales

Sequence empieza1 y crece exactamente por owner. Repetición idéntica del último
sequence+requestSHA devuelve ACK cacheado sin Transform/fanout/delete repetidos.
Mismo sequence con otro hash, salto, agotamiento o orden inválido cierra. Ticket,
perfil o Life incorrectos y mensajes estructuralmente inválidos cierran antes de
mutación. La comparación de ACK usa pending exacto incluso si el NPC ya se retiró
o su ID se reutilizó: sólo H4 RETIRE purga la vida Go. ACK no revive ni borra otra.

Una propuesta legítima puede cruzarse con una retirada World: el worker aún
conserva la vida Go cuando recibe el ACK de su acción anterior. Desde el
incremento87, si la Birth actual coincide en toda la Life y assignment pero ya
tiene `RetireRequested` o `Retiring`, World responde `RejectedBeforeCommit`,
effects0 y pose/rotación cero. Aquí cero significa dato ausente, no posición
actual ni nueva observación H4. No se consulta la Unit ni se reserva trabajo
World. Se consumen y cachean secuencia/hash/resultado bajo el mismo gate,
después de validar codec, ticket, replay, pending y secuencia siguiente. No
reclasifica una acción preadmitida ni su ACK Applied cacheado. Identidad
desconocida, otro token/SHA o una vida ya olvidada mantienen el fallo de protocolo.

Este alcance aprovecha el orden real del transporte: el bucle Go escribe la
propuesta y el receipt RETIRE en el mismo TCP; Session procesa sus callbacks de
recepción en serie y Frontend inicia la admisión de acciones antes de completar
el waiter RETIRE posterior. Por ello la propuesta en tránsito se clasifica antes
de `Forget`. No se añade historial terminal ni se autoriza una vida por su ID
reutilizado. Adelantar el receipt a la propuesta mediante el proxy diferido
invierte ese orden y no acredita una carrera del productor real. La evidencia
de transporte ya archivada se conserva en
`artifacts/zonego/go-private-frontend-transport-evidence/`.

El controlador local nombra referencia Go completa (ID, token y generación
local), no sólo ID. La API calcula Life/baseline desde el mismo owner. Un segundo
comando mientras pending está ocupado se rechaza sin enviar otra acción.

World resuelve únicamente su Birth/Npc exacto y revalida en su dispatcher serial.
Primera cohorte ambient NPC sin Parent, StickyParent, hijos ordinarios/sticky,
fly/swim. Respeta los killswitch de movimiento antes de mutar. Reutiliza
ShouldSuppressIdle, RememberRelayedMotion incluso al suprimir y, al aplicar,
Transform.Local.SetPosition → FinalizeTransform y diagnóstico original. No cambia
esa secuencia por Unit.SetPosition directo. Serializa SC antes del primer write;
fanout original por clientes Ready/AOI, con overload de AOI que recibe Unit exacto
y comprueba World exacto. El camino legacy conserva sus gates y conversiones.
WORLD no pasa por ShiftLocalToWorld ni la heurística de2km.

Excepción tras el primer write significa commit incierto: fail-close, nunca
RejectedBeforeCommit ni rollback simulado. Resultado normal se fija antes del ACK;
fallos de fanout no repiten la acción. Remove reutiliza RetireNpcAsync exacto,
sin DoDie/loot. Receive H5 no espera el trabajo de acción ni bloquea la FIFO que
procesa RETIREACK; toda tarea y fallo quedan observados y acotados.

## Prueba conectada requerida

Dos copias reales World7/8, claves distintas (129,normal0)->runtime7, spawnRoute7,
y (129,normal8)->runtime8, validadas por resolver original. Fábrica y liberación
originales, origen no cero, Move cruzando región, observación fresca, Stop una
vez e idle repetido suprimido, SC original y filtro Ready/AOI observable. RETIRE
retenido mientras ActionACK pendiente, reutilización de ID, replay exacto y
rechazo de vida/ticket/baseline viejos, bytes/union/seq/scope inválidos sin cambio.
También regresión H1–H4 exacta, bounds, deadline y cierre. Los seams de fixtures
no acreditan login, ZoneLoaded, cliente retail ni simulación completa.
