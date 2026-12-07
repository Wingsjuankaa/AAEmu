# Sesión privada Go: presencia y vida de actores

Esta es una extensión nueva, explícita y experimental para Go. No reconstruye
opcodes nativos ni modifica WZ7/WZ2. El listener/route World de producción y
`worker.Run` todavía no la activan. La prueba de transporte se realiza aparte
en loopback Linux; no equivale a autorizar jugadores o anunciar ZoneLoaded.

## Protocolo y factores

| Mensaje Go privado | Opcode | Cuerpo |
|---|---:|---:|
| Hello/Ack |0x7f00|32B|
| Context BEGIN/UPDATE/RETIRE |0x7f01|96B|
| Receipt Accepted/Rejected |0x7f02|80B|

Hello usa magic `AA10GOH1`, versión1, kind1/2, ZoneID i32, InstanceID u32,
features0xf y epoch u64. El request lleva epoch0; World responde con epoch
no0. El receptor exige que ACK y request coincidan en Zone/Instance, sin usar
WorldID/RegionID del snapshot como identidad de instancia. La identificación
del backend no se infiere de Dev/AccountID del Join legacy.

Context usa `AA10AGC1`; conserva los offsets de96B definidos en la propuesta
Player57 y añade RETIRE4 a BEGIN1/UPDATE2. Receipt usa `AA10AGR1`, longitud80,
operación, epoch/token/revision/ObjID/tipo, status1/2 y SHA del snapshot.
Todos los enteros son little endian. Los campos reservados deben ser0.
Los contadores están entre1 y long.MaxValue; BEGIN usa revision1, UPDATE y
RETIRE revision>=2. La última revisión se reserva a RETIRE. ObjID debe estar
entre1 y0xffffff, y el tipo es Character0/Npc1.

El contexto transporta getters World y factores como cuatro words float32.
Getter/factor deben ser finitos y el factor debe coincidir bit a bit con
`getter/100f`. Se preservan valores negativos y signed-zero como inputs;
eso no define una regla de aggro o daño negativo. No se interpreta getter100
como bono nativo. RETIRE exige cuatro words de cero positivo y no aplica stats.
Los vectores C# sintéticos se versionan con SHA
`0b99acf737e87ba37da9a5b1c42ef899ee983d10f12be7d13cf2b24aa20c1000`.

## Receptor Go real

`entity.NewGoActorSession(request,ack,capacity,npcPool)` crea un propietario
de un único loop de recepción. Su capacidad es explícita y acotada. El pool
NPC, si existe, se reclama con una referencia privada: un segundo propietario
no puede tomar el mismo pool vacío. Las colecciones mutables no se comparten
con otra sesión; Content y geometría sí pueden ser compartidos.

BEGIN valida schema/epoch/token/capacidad y sólo crea una entrada pendiente.
No devuelve receipt de éxito ni ActorLive hasta recibir y decodificar todo el
snapshot. Character usa el codec completo57; NPC usa el decoder existente.
Tipo, ObjID y SHA deben coincidir con el BEGIN. La generación local se reserva
antes del commit y no puede desbordar.

El namespace de ObjID es común, con almacenamientos/proyecciones tipadas.
Player no recibe template, grupo o slot NPC. Antes de publicar un NPC se exige
una solicitud pendiente real que coincida en spawner/member/part/table,
template, grupo y contexto. Un slot en retirada no se admite por esta ruta.
Todos esos gates preceden al consumo de la solicitud. El pool sigue usando
su implementación aceptada de creación, en el mismo loop y sin callbacks
externos entre preflight y commit.

Un `GoActorRef` contiene epoch, token World, generación, asignación y un serial
local de sesión. Este último se emite con contador atómico acotado, no viaja
por el protocolo ni sustituye autenticación de World. Evita que trabajo local
encolado se asocie a otra sesión incluso si el frontend repitiese un epoch.
Los snapshots/proyecciones se devuelven por valor, sin arrays de equipos o
buffs mutables expuestos por la vista de presencia.

UPDATE exige la misma vida/digest y revisión creciente; cambia el contexto,
no HP/MP, daño o inventario. RETIRE elimina la entrada exacta y revoca sus
referencias. Si el actor es NPC, retira también su instancia del pool propio.
Un retiro del token anterior no elimina el actor nuevo del mismo ObjID.
Raw WZ8 no es una operación de esta API Go: el perfil exige retiro etiquetado.
Los opcodes legacy de faction/flying/movement necesitan su contrato de vida
antes de entrar en este receptor; no se aceptan por compartir ObjID.

Close descarta entradas vivas/pendientes y marca el pool como no reutilizable.
No envía frames de borrado ni efectos de juego. Pueden permanecer counters y
tombstones escalares del pool hasta que se libere su propietario; no se
afirma una purga del heap ni recuperación de estado duradero.

## Emisor C# y aceptación de extremo a extremo

Las nuevas clases `GoActorProtocolWire`, `GoPeerSession` y
`GoActorLeaseBridge` construyen batches y conservan pendientes hasta receipt
coincidente. Replace usa RETIREold+BEGINnew+snapshot en una llamada SendBatch;
los retiros anteriores tienen almacenamiento acotado separado. Un ACK viejo
no borra la vida nueva. Validación, asignación de contadores, encoding y envío
están bajo el mismo gate. Fallar el envío invalida la sesión; no se reutilizan
tokens potencialmente enviados.

El transporte se inyecta para la asignación exacta. Estas clases no buscan
PrimaryFallback, no tratan Joined como Loaded ni se enganchan todavía a
PlayerEnterService/NpcSpawnRelay/ZoneProtocolHandler. El probe C# inicial usa
un receptor contractual C#; sólo la prueba posterior con el receptor Go real
puede sostener una afirmación de admisión Go sobre TCP.

Las pruebas Go cubren fixtures C#, límites/EOF/reserved, representación World,
leases, duplicados, reemplazo, retiro viejo, reconexión, pool exclusivo,
namespace Player/NPC, errores de preflight sin mutación y cleanup. El fuzz del
protocolo y el fuzz de secuencias Player tienen alcances separados. No prueban
por sí solos todas las carreras de World, aggro o los efectos de combate.

Permanecen pendientes el frontend real, productores/hooks y routing World,
frescura de stats por operación, tabla/mirror de aggro, combate, manifiesto y
coste RAM/CPU de Zones funcionalmente equivalentes. No hay ZoneLoaded ni
despliegue de capacidades de juego con esta biblioteca.
