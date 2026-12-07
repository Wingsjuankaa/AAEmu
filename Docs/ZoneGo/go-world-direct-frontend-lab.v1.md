# Frontend WorldDirect V2 de laboratorio

Este frontend agrega una cola por asignación y una vista quieta de componentes
Direct. Publica esa vista después de validar el resultado de una mutación
remota; un envío o un recibo de presencia no equivalen a amenaza aplicada.
No modifica HP, eventos de aggro, quests, loot, target, skills o readiness.
Los hooks de productores World y el enlace con el coordinador Go V2 tienen
evidencia de integración separada. No se activa desde Program.

## Perfil y wire

`GoPrivateActorDirectory(..., profile: GoActorProfile.ActorV1)` conserva el
default V1. HelloV1 mantiene magic AA10GOH1, versión1, features0x0f y sus
validaciones exactas. Sólo un directorio construido expresamente con
`WorldDirectV2` acepta AA10GOH2/versión2/features0x1f y responde con ese perfil.
Un ticket incluye el perfil. No hay detección automática, downgrade ni ACK V1
fabricado para una petición V2. Context96 y Receipt80 mantienen sus bytes V1.

`GoWorldDirectProtocolWire` implementa Life72, Command200/0x7f03 y
Result288/0x7f04 según `world-direct-threat-wire-frontier/contract.v2.md`.
Los componentes del resultado están en orden **Direct, Damage, Heal, Total**;
no se utiliza el orden diferente de `Game.AggroComponents` sin mapear.
Damage y Heal son cero. Total es Direct, y su suma con el delta usa wrap low32.
El codec valida longitudes, reservas, perfil, dominios, incrementos de revisión,
Created, revisión de vida>=2 (UPDATE), factores/getters finitos y los words de
la aritmética. No define una
respuesta Rejected: el error de protocolo/correlación cierra la asignación.

El framer V1 sigue reteniendo84 bytes. V2 empieza con84 y sólo después del
Hello validado selecciona292. Recibe únicamente Hello, Receipt80 o Result288
en su fase exacta; no usa la longitud recibida para reservar buffers arbitrarios.
Se conservan los cierres de fase temprana de Commons y el límite de60: la
garantía Stop/EOF probada empieza cuando el framework entregó OnConnect.

## Cola y contratos de llamada

Los métodos sync actor-only del directorio rechazan tickets V2. La nueva API
serializa BeginAsync, UpdateAsync, ReplaceAsync, RetireAsync y ApplyDirectAsync
en una cola con un trabajo activo y hasta16 pendientes. Una cola llena falla
inmediatamente, sin waiters de capacidad ilimitados ni consumir sequence.
El snapshot se copia con límite de65533 bytes antes de retenerlo en la cola.
Los snapshots, tareas y batches asignan memoria; no se promete cero alloc.

`GoWorldDirectLifeHandle.From(liveLease)` conserva directorio, serial, perfil,
pareja exacta, epoch, ObjID, tipo, token y SHA. Omite contextRevision para que
esa **misma vida** reciba stats frescos. Nunca sustituye token/SHA por el actor
que ahora tenga el mismo ObjID. Revalida la asignación y la publicación actual
antes de cada envío y al aplicar resultados. No hace búsquedas globales.

`ApplyDirectAsync(ownerLife, sourceLife, amount,
Func<Task<GoWorldDirectStatsSample>> captureOnWorldThread)` requiere owner NPC
y ambas vidas en la misma asignación. El provider se invoca dentro de la cola,
fuera de todos los gates, y debe retornar con prontitud una Task que capture
los getters en el scheduler/owner World real. La infraestructura no inventa
afinidad de World para un thread de ThreadPool y no congela buffs durante el
tránsito. El provider debe entregar los cuatro words actuales por actor;
no se reconstruyen bonus ni se rellenan stats ausentes con100.

Se envía UPDATE owner y se espera su ACK exacto; luego UPDATE source y su ACK.
Para self-life se exige sample idéntico y se actualiza una vez. Después se
revalidan las vidas y los contextos confirmados, se codifica el command y se
reserva sequence exactnext al enviarlo. No se reserva al encolar. Existe un
solo Direct en vuelo. Las esperas y continuaciones nunca mantienen Monitor
ni DirectoryGate; no se ofrece cancelación individual de operaciones enviadas.
El plazo de CADA await de captura/ACK/resultado es ReceiptTimeout del owner;
no se declara un único deadline agregado de toda la operación. Se utiliza
WaitAsync con token privado, para no retener timers exitosos hasta el plazo.
La captura síncrona debe retornar su Task con prontitud: no se puede interrumpir
un callback que bloquea antes de devolverla. Un fallo incierto
después de envío cierra la asignación, sin declarar NoChange ni reintentar.

La receta es la del perfil WorldComponentThreatV1: int32→f32, producto source,
trunc int32, nueva conversión f32, producto incoming, trunc int32, suma Direct
low32. Rechaza antes del command si alguno de los casts sale del dominio
finito signed32. No es el kernel nativo de componentes uint32/stat delta.

## Vista quieta y lifecycle

La vista guarda valores por vida completa, tablas/revisiones y reverse edges.
Límites: owners hasta capacidad de actores,128 rows/owner y4096 relaciones.
Conserva filas cero/negativas y revisiones de owners vivos aunque queden sin
filas. No llama a AddUnitAggro ni reproduce crédito o suscripciones de World.

Antes de publicar un resultado se comparan ticket, epoch, sequence, SHA del
command200 exacto, amount, ambos contextos/lifes/stats, revisión old/new,
fila Before/Created y aritmética completa. Se conserva el pending hasta que
la publicación termina o Close lo falla. Sólo entonces se completa la Task.
Una copia exacta del último resultado puede reconocerse sin aplicar otra vez,
mientras vidas/contextos y revisión sigan actuales. No existe resend automático
ni una garantía exactly-once entre reconexiones. C# invalida conservadoramente
su cache ante cualquier UPDATE; Go sólo exige invalidación si afecta a una vida
cacheada. Un duplicado tardío tras UPDATE de un tercero puede por tanto cerrar
C#, sin volver a aplicar amenaza.

Encolar Retire/Replace retira inmediatamente la elegibilidad de esa vida.
Un Direct que espera providerTask se despierta sin esperar a que esa Task
termine; no se ejecuta el command ni se consume sequence. El provider externo
no se cancela; si falla después, un observer estático lee su excepción sin
retener el owner, aplicar stats o invocar código del usuario bajo gates. Si el
Direct ya espera un UPDATE en red, espera su ACK/plazo antes de avanzar: no se
inventa certeza sobre ese envío. Un Direct todavía sin enviar falla al
revalidar; no consume sequence. Si ya
hay un Direct enviado, esa invalidación cierra la asignación por incertidumbre.
Hasta confirmar la retirada, la cola no procesa otro command. Un UPDATE ACK
de una vida retirada localmente no vuelve a publicarla Live.

Al confirmar RETIRE, el frontend purga primero la tabla del owner y sus rows
como counterpart, incrementa una vez cada owner superviviente afectado y
conserva su revisión aun vacío. Luego completa la retirada. Cualquier purge
que afecte al owner del último resultado invalida su cache, aunque retire a
otro counterpart. Una revisión agotada, incluso la tabla del propio owner que
se retira sin self-row, rechaza el purge y cierra/purga. Close elimina vista,
reverse edges, cache y todas las tareas activas/pendientes.

Replace mantiene las vidas vieja/nueva separadas. Si llega el BeginACK nuevo
antes del RetireACK viejo, V2 lo retiene hasta haber confirmado y reflejado
el purge viejo. Un retiro rechazado en V2 cierra por incertidumbre; no cambia
la política V1 que permitía rechazar un ACK viejo sin borrar el token nuevo.

## Evidencia de autor y fronteras

Base60 `7f08a504f427e31e2e394741f0a53028e543cbcb` más overlays C# explícitos.
Pase `world-direct-frontend-lab/run-20261207T112557723080Z`:161 checks V2 y
192 de compatibilidad V1, Docker Linux CPU2/RAM1GiB/red none/RO, Commons
compilado desde blobs Git y SDK/cache por digest. No se recompilan campañas Go.

Los bytes Hello/Command/Result C# coinciden con el fixture Python independiente
del contrato. El helper Scale coteja los75 vectores Fraction fijados por SHA
56674aaf25f96eac550c3062584a3f7c923a450012e0737dfc8771e55ffbc4c4.
Ese oráculo incluye50 invocaciones reales de Unit.AddUnitAggro sobre NPC y
fila existente; su fuente/assembly/CIL están en world-direct-threat-oracle,
validation491cda96291624af45d0958c863b6aaf0c1d5c1d26c127c0b48bc274e63292f7.
No se repiten esas invocaciones aquí ni se declara identidad de todo Game.

TCP Commons real con peer C# controlado cubre dos UPDATEACK antes del command,
vista12→22 con doble truncación, self-life/UPDATE único, purge de source que
conserva revisión owner3, replacement con ACK reordenado y cola llena/Close.
Los seams separados cubren recibos inline, resultado duplicado sin doble apply,
requestSHA/Before contradictorios, Stop y preemption de Direct no enviado.
El negativo de revisión agotada usa un seed por reflexión sólo del estado de
la vista de prueba; evita simular2^63 operaciones y no modifica descriptores
de lectores de producción. No son capturas nativas. Un primer test enviaba duplicate
por TCP seguido de Retire sin barrera de recepción: el resultado podía llegar
legítimamente después de invalidar la cache y cerraba. Se conserva ese intento;
la prueba determinista de duplicado usa dos frames inline en el mismo callback.

En el mismo pase se reutiliza el ELF de producción Root SHA
8a00af265b2644cde119b4c85f2b8c08d9de7ce6cdb575ceccef720feaf90d6f,
sin recompilar Go y verificando sus14 fuentes contra el proof. Perfil CLI
`go-private-world-direct-lab-v2`, límites configurados owners4/rows8/relations16,
un Registry NPC real y contenido SHA62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485.
El provider de este probe es controlado; los cuerpos Player/NPC conservan su
procedencia managed sellada, sin parchear bytes ni atribuir estos literales a
un muestreo de Unit dentro de esta conexión.

Dos procesos Go frescos, cuatro segundos cada uno, validan el enlace como
clientes del servidor Commons C# real. El primero aplica cuatro Directs:
0→12→22 sobre NPC/Player y self0→−1→0; la retirada del Player purga su edge,
avanza la revisión owner de3 a4 e invalida el cache de un command self de ese
owner. La retirada explícita del NPC elimina su tabla antes del ActorACK.
El segundo aplica self0→1 y recibe una repetición raw exacta del último command
desde el seam privado del probe; Go devuelve el mismo resultado sin mutar otra
vez. No se expone una API de resend en producción. Se deja como última acción,
sin UPDATE posterior que invalide el cache antes del reply.

El cotejo separado de27 eventos JSONL y cinco resultados publicados C# verifica
seis eventos WorldDirect (cinco commits y un replay), identidades/contextos,
SHA, Before/After, los cuatro words aritméticos y las revisiones, además de
purga de actores/tabla/frescura/cache en los dos Close. Las operaciones sucesivas
leen el valor anterior real12 y−1; la vista C# coincide tras cada resultado.
El modo Go emite100 checks acumulados:85 de codec/oráculo/boundary compartidos
y15 específicos de estos procesos; no se presentan como100 operaciones Go.

Un intento previo del harness trató de hacer Begin del NPC otra vez después
de retirarlo, sin otra expectativa de spawn. Falló y su log/inputs se conservan;
no se relaja la admisión del pool. Replay se valida en otro proceso con pool
fresco. El primer intento no archivó stderr Go al fallar, por lo que no se
presenta como un assert de su mensaje de error. El harness final guarda stdout
y stderr también desde finally.

Siguen como aceptación separada: producer World
original con captura por operación y Game FULL nuevo,
gates NoFight/Returning/alcance e integración opt-in sin doble daño/crédito.
No se habilita Program, ZoneLoaded, AI ni gameplay por superar este probe.
