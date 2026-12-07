# Frontend privado de actores Go — laboratorio 60

Se incorpora un listener explícito que compone las tres clases `GoActors`
aceptadas en 58 con `Commons.Server` y `Commons.Session` reales. Permite
publicar presencia Player/NPC sólo después de recibir el recibo exacto del
receptor Go. No está enlazado desde `Program`, `ZoneProtocolHandler`,
`PlayerEnterService`, `ZoneConnection` ni el directorio legacy de Zones.
No cambia `Joined` a `Loaded`, no usa fallback a la Zone primaria y no admite
combate, aggro aplicado, geometría ni readiness de una Zone funcional.

## API y propiedad

`GoPrivateActorDirectory(assignments, firstEpoch)` recibe una allowlist de
parejas `GoActorEndpoint(ZoneId, InstanceId)` y un primer epoch de confianza.
Mantiene como máximo 1024 parejas distintas; el provisioning repetido se
reduce al conjunto de parejas. No autentica al proceso remoto: el listener
está restringido a loopback y el caller es responsable del provisioning.
Los epochs siguientes crecen internamente hasta `long.MaxValue`; no hay
callback externo bajo su gate. Persistir el contador entre reinicios de World
y autenticar workers siguen pendientes.

`GoPrivateActorNetwork(IPAddress.Loopback, port, directory, options)` requiere
puerto explícito 1024..65535. `Start/Stop/Dispose` serializan el lifecycle.
Su servidor privado deriva de `Commons.Server`, conserva su creación de
`Commons.Session` y su callback base; luego comunica la fase de transporte al
frontend. No sustituye `Session` ni modifica Commons.

Cada conexión se identifica por referencia `ISession` y un serial local
creciente. `SessionId` es un hash del endpoint y no se utiliza como identidad.
Un ticket incluye identidad del directorio, serial, pareja exacta y epoch.
Una segunda conexión a una pareja ocupada se rechaza sin desplazar al owner.
El caller debe conservar el directorio con su network, sin compartirlo entre
listeners independientes.

`WaitForAssignmentAsync(endpoint)` termina después de Hello/ACK. El ticket
permite enviar; no declara ningún actor Live. `Begin`, `Update`, `Replace` y
`Retire` retornan contextos por valor y una `Task` por operación. No se expone
cancelación individual de una operación ya enviada. El cierre o el deadline
del owner resuelve su incertidumbre cerrando la conexión cuando corresponde.

`TryGetLive` devuelve una lease por valor. `IsLive(lease)` comprueba que sigue
siendo la publicación actual; ninguna lease pasada puede mantenerse válida
después de actualización, reemplazo, retirada o desconexión. Como cualquier
vista concurrente, un resultado puede revocarse inmediatamente después de ser
leído. No es una autorización de gameplay ni un callback a `Units`.

## Bytes, recibos y límites

Se reutiliza sin cambios el protocolo privado 58: Hello32 `0x7f00`, Context96
`0x7f01` y Receipt80 `0x7f02`, con framing u16 little-endian. Son opcodes
experimentales, no opcodes nativos. El framer entrante retiene exactamente
84 bytes por conexión y rechaza longitud/opcode fuera de su fase, sin buscar
resincronización. Sólo acepta Hello inicial y después recibos; no acepta Join,
ZoneLoaded, snapshots entrantes ni retirada raw `0x0008`.

El transporte llama al `bool Session.SendAsync(byte[])`, nunca al método void
que descarta el resultado. Un `false`, excepción o agotamiento del presupuesto
de TX cierra el owner. Un solo gate del owner cubre asignación de tokens,
serialización y envío de cada batch de `GoPeerSession`. `SendAsync=true` y ACK
de Hello no publican presencia. El snapshot completo se copia/hashea según
el bridge 58; no se conserva una referencia mutable del caller como identidad.

La clave de espera contiene operación, tipo, ObjID, epoch, token, revisión y
SHA del cuerpo. Begin/Update sólo publican si `GoPeerSession` devuelve el actor
actual Live con ese contexto confirmado. Se conserva la espera en el índice
hasta terminar la publicación o fallarla: una carrera con Stop no puede dejar
su Task huérfana. Las continuaciones de TCS son asíncronas y se completan fuera
de gates, incluso con un receipt o desconexión reentrante del seam de prueba.

Replace envía el batch `Retire(old)+Begin(new)+snapshot` aceptado en 58. Las
esperas del token viejo y nuevo son distintas. Rechazar o retrasar el recibo
de la retirada vieja no elimina la publicación nueva. El timeout de esa espera
vieja la falla sin cerrar el token nuevo; el book viejo de Peer sigue acotado
y sólo un recibo real lo retira. El timeout de la operación actual cierra el
owner completo. Un fallo de validación anterior al envío restaura la lease
Live exacta si Peer todavía la conserva; un envío incierto cierra Peer.

Los defaults de laboratorio son 4 conexiones, 32 actores/peer, 1 MiB de TX
acumulado por conexión, Hello y recibos de 5 s, y poll de 50 ms. Los dominios
admitidos son 1..128 conexiones, 1..10000 actores, TX 36 bytes..16 MiB,
timeouts positivos hasta un minuto y poll 5 ms..1 s. Son presupuestos
operativos, no valores observados del cliente original. Hello y el recibo
comprueban además el deadline absoluto al ser procesados, sin ventana de
aceptación hasta el siguiente poll. No se afirma cero asignaciones: hay
snapshots, batches, tareas y metadatos temporales por operación.

## Desconexión y fase del socket

Stop se marca bajo el mismo gate que registra owners antes de enumerarlos.
Revoca el directorio y termina esperas pendientes; un OnConnect posterior no
puede crear un owner. Un callback viejo sólo retira su referencia/serial y
ticket exactos. El directorio nunca llama a owner, transporte o código del
caller bajo su gate; las llamadas de envío siguen owner→directorio.

Commons llama a `OnConnect` desde `OnConnecting`, antes de `IsConnected`.
Cerrar/disponer el socket en ese punto puede correr contra el callback base
de Server que consulta `RemoteEndPoint`. El frontend registra la fase sólo
desde OnConnect. Un rechazo temprano hace Shutdown para producir EOF sin
disponer manualmente el objeto Socket; difiere el cierre normal hasta que el
callback base termina. OnDisconnect retira el registro de fase terminal y un
cierre concurrente no puede recrearlo. La subclase privada maneja únicamente
`ObjectDisposedException` del callback base cuando Stop ya cerró el socket.

La garantía probada de Stop/EOF cubre conexiones entregadas a OnConnect. Una
conexión TCP cuya aceptación el framework interrumpe antes de ese callback
no está bajo propiedad del handler; el experimento que exigía EOF también en
ese caso falló y se conserva. No se deduce una garantía general de cierre de
todos los sockets aceptados internamente, ni F5/reinicio de servicios. La
lectura CIL del paquete exacto NetCoreServer 8.0.7 está en
`artifacts/zonego/go-private-frontend-transport-evidence` y mantiene ese límite.

## Pruebas aceptadas y procedencia

Fuente base: HEAD59 `3882fa172dda2524159f83aef8fa01c0c9a6adee` más las tres
clases nuevas y el probe. El contexto C# se arma en RAM desde blobs Git y
overlays propios. Se compila Commons desde esa fuente, con SDK por digest y
cache NuGet de sólo lectura. Docker Linux: red none, CPU2, RAM1GiB, rootfs RO,
capabilities vacías, sin puertos publicados. No se inicia ningún servicio.

El pase final `go-private-frontend-lab/run-20261207T103916561051Z` contiene:

- Probe controlado: 192 comprobaciones. TCP real con fragmentación, recibos
  coalescidos, publicación pendiente/Live, Update, reemplazo con ACK antiguo,
  rechazo por capacidad durante OnConnecting y EOF, aislamiento de instancia,
  deadlines y desconexión. Los seams separados cubren colisión SessionId,
  `false` send, TXbudget, ACK inline, reserva revocada y deadline antes del poll.
  Incluye 100 interleavings Stop/receipt con Tasks terminales y 20 cierres de
  conexiones cuyo OnConnect está confirmado; no son 120 capturas nativas.
- Proceso Go real: ELF de `zoneworker` ya construido por Root, SHA
  `739399eedcf0450a2a7c0cb8bab78ace105fd5e6d0c71fd19f7fbdfa958dbe06`.
  Se ejecuta como cliente de este servidor en el mismo contenedor aislado.
  Dos parejas 129/7 y 129/8, mismo ObjID Player, Begin/Update/Replace/Retire,
  NPC Begin/Update/Retire con pool real de contenido fijado por SHA y cierre
  limpio por su propio plazo, exit0. Once assertions C# de este pase y
  cotejo independiente de 17 eventos: 2 Ready, 3 snapshots Player, 1 NPC,
  2 actualizaciones, 3 retiradas y 2 cierres con estado Go purgado.
- Player reutiliza el corpus managed versionado 57, SHA
  `806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2`.
  NPC se genera de nuevo con el helper privado 58, idéntico byte a byte,
  utilizando assemblies originales fijados en RO. No se parchea el cuerpo.
  El bonus Character 50 produce los getters reales 150/100; su factor 1.5/1
  se coteja como bits f32 en ambos tipos. HP/MP tipados están en centésimas.
- Full World por Native: HEAD59+solamente tres clases nuevas, 0 errores,
  152 warnings baseline y ninguno en esas clases. Sin binarios host alterados.

Los pases fallidos se mantienen separados: inferencia genérica de tipo C# en
el primer build, disposición temprana del socket, y exigencia excesiva de EOF
antes de OnConnect. El primer verificador tipado esperaba HP/MP NPC en unidades
en vez de centésimas; se corrigió el método y se cotejaron los mismos logs,
sin repetir el proceso Go. El runner ejecutado y la versión reproducible que
añade ese cotejo posterior quedan identificados por separado en el sello.

La evidencia de unidad y fullmodule Go de Root, los probes 58 y este enlace
TCP son scopes distintos. No se repiten sus campañas ni se usan como sustituto
de esta conexión. Los JSONL son vistas tipadas observadas del receptor real;
su emisión aislada no publica Live en C#: lo hacen los recibos exactos.

Queda pendiente integrar productores/owner del World real, autenticación,
persistencia de epochs, routing y políticas de reconexión. Esta unidad aporta
la composición y transporte privado verificables; no los activa en Program.
