# Puente de hechos World hacia la réplica Go H3

Estado: laboratorio explícito, sin instalación en Program ni disponibilidad de
una Zone. Sigue la [autoridad World](world-threat-authority.v1.md), el
[contrato de filas absolutas](world-threat-facts-lab.v1.md) y el
[coordinador Go](go-world-threat-facts-core-lab.v1.md).

## Captura y bombeo

`GoWorldThreatFactsWorldBridge` relaciona referencias Unit exactas con vidas ya
admitidas en Directory. Verifica tipo, ObjID y scope del mundo de ejecución
real, instancia y Zone. No deduce una vida sólo por ObjID. La correspondencia
inicial entre Unit y el cuerpo de admisión es responsabilidad del llamador.

El bridge tiene límites explícitos de actores y propietarios. Un único pump
recorre los propietarios por turnos y recoge un número acotado de snapshots.
Coalesce sus estados absolutos hasta el último disponible: los efectos de las
revisiones intermedias ya ocurrieron en World. No espera red bajo el gate de
Game ni crea una tarea o goroutine por NPC.

El primer envío de cada propietario incluye Baseline, incluso si una versión
posterior reemplazó el snapshot inicial durante la coalescencia. Sólo viajan
vidas y componentes Damage/Heal/Direct. OwnerDead envía cero filas operativas
sin borrar crédito, relaciones o historia de World desde el bridge.

Después del ACK se cotejan revisión, vida, flags, filas, SHA y confirmación
actual de Directory. Las referencias y vidas se vuelven a validar. Esta
confirmación sólo actualiza diagnósticos de la réplica; no invoca AddUnitAggro,
skills, eventos de muerte, quests ni loot.

## Cierre y recuperación

Cada registro de source captura su StreamId. Las operaciones destructivas del
bridge —sacar una fila del outbox, marcar Unsynced, detener captura y separar
autoridad— comprueban ese identificador dentro del mismo gate de Game que
protege la operación. Leer Summary y actuar después no basta: una reconexión
puede haber publicado otro baseline entre ambas acciones.

Al fallar el transporte se cierra la asignación y se marca Unsynced únicamente
su stream. World conserva su ejecución síncrona y su tabla. Capturing continúa
activo para permitir ResyncBaseline una vez que el bridge anterior haya
terminado sus tareas. Se admite una nueva asignación/epoch con vidas nuevas y
se registra el baseline completo del stream nuevo. No se reenvían efectos
relativos ni se reutiliza una réplica ya cerrada.

Dispose cierra y espera el pump antes de detener su captura. Si ya existe otro
stream, la operación antigua no lo detiene. Separar autoridad requiere Directory
detenido, cierre terminado, pump terminal y source detenido, quiescente y vacío;
un bridge antiguo tampoco puede separar la autoridad del stream nuevo. El
cierre o un overflow no devuelven por sí solos el NPC al relay nativo.

## Evidencia y límites

La primera prueba original preservada en
`world-direct-mirror-probe/original-20261207T130653352475Z` pasó 55 comprobaciones
con Game/World completos y el CLI Go Linux. Sus 16 snapshots confirmados y un
replay se cotejaron contra el outbox World, los ACK C# y las filas realmente
guardadas en Go. La muerte y contribución ocurren antes de liberar un ACK
retenido: una única secuencia OnMonsterContrHunt, OnDeath, World.OnUnitKilled y
OnKill. Esa ejecución precede al refuerzo de leases; su resultado histórico no
certifica por sí solo el cierre del bridge actual.

La ejecución separada `world-direct-mirror-probe/recovery-20261207T131918023867Z`
compila World/Game/Commons actuales y pasa 14 comprobaciones. Go confirma 12
antes del corte, World conserva ese valor y aplica el siguiente efecto hasta
15 sin relay ni repetición. El nuevo epoch recibe baseline en revisión World 3
con 15; Dispose y Detach del bridge antiguo dejan intacta la captura nueva.
El proceso Go antiguo termina por el EOF esperado y el nuevo termina por su
plazo normal. El cotejo independiente reconstruye el cuerpo canónico, sus SHA,
ACK, vidas, filas del store y las purgas de ambos procesos. No vuelve a atribuir
los 55 checks históricos al código modificado.

`game-aggro-facts-stream-lease-lab` conserva 82 comprobaciones focales de las
cuatro operaciones atómicas, con esperas controladas sobre el gate, identificadores
inválidos y límites del contador. El helper anterior se conserva por SHA y el
delta sólo añade control de stream y el plumbing de Detach; no cambia aritmética,
captura o los efectos originales ya comprobados.

Se conservan referencias fuertes acotadas por número hasta desprovisionar el
bridge. No hay todavía eliminación/reasignación individual en el mismo bridge
ni aceptación de operación prolongada. Los fixtures de muerte no prueban pago
real de quests, XP o botín con contenido completo. Tampoco aceptan el tail
completo de DamageEffect, AI, percepción, pathfinding, routing productivo,
ZoneLoaded o ahorro funcional de RAM/CPU.
