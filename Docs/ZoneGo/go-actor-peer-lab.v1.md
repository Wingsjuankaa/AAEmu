# Adaptador de conexión del peer de actores Go

`actorpeer.Run` conecta el protocolo privado58 al core real `entity.GoActorSession`. Emite Hello1 para una asignación explícita, exige ACK2 válido y procesa Context/Character7/Npc2 en un único loop. No usa Join legacy, no modifica worker, no instala hooks World ni habilita ZoneLoaded, aggro o disponibilidad de juego.

## API y fases

```go
func Run(ctx context.Context, conn net.Conn, options Options) error

type Options struct {
    Hello wire.GoActorHello
    Capacity int
    NPCPool *entity.Registry
    HandshakeTimeout, WriteTimeout, ReadTimeout time.Duration
    Observe func(Event)
}
type Event struct {
    Kind string
    Summary entity.GoActorSessionSummary
    Actor entity.GoActorView
    HasActor bool
    Receipt wire.GoActorReceipt
    HasReceipt bool
}
```

`Hello` debe ser el request1 del protocolo: ZoneID positivo, InstanceID explícito, features exactamente0xf y epoch0. El ACK debe tener kind2, el mismo Zone/Instance, features0xf y epoch válido no0. No se adopta el WorldID/RegionID de un snapshot como asignación de conexión.

Capacity admite1..10000. Cada timeout debe estar entre1ms y1h, inclusive; no hay valores por defecto implícitos ni timeout0 infinito. Estas opciones escalares y el contexto no nulo se validan antes de enviar bytes. El pool opcional es una precondición de ownership que valida el core al construir la sesión, después del ACK; no se fabrica una sesión o epoch para comprobarlo antes.

HandshakeTimeout es un plazo absoluto común para escribir Hello y leer ACK. La escritura Hello además respeta WriteTimeout. Los tres límites se reducen al deadline del contexto si es anterior. Después del ACK se limpia ese deadline; cada lectura recibe un ReadTimeout nuevo y cada receipt un WriteTimeout nuevo, también limitados por el contexto. ReadTimeout es un idle timeout configurado por el caller, no un heartbeat nativo reconstruido. Fragmentar una trama no reinicia su plazo: `wire.ReadFrame` debe completar todo el frame bajo el mismo deadline.

Se reutilizan `wire.ReadFrame/WriteFrame`, con body máximo65533B y framing `[length u16 LE][opcode u16 LE][body]`. No se usa ReadAll, resync ni codec alternativo. ACK duplicado, opcodes desconocidos, raw WZ8 y cualquier frame/schema/core inválido terminan la conexión. El retorno EOF también es un error de terminación; no se presenta como scan completo o aceptación de gameplay.

## Política de receipts y errores

Este adaptador usa un perfil **fail-close**. Sólo escribe receipts que devuelve el core tras una operación exitosa. BEGIN solo conserva pending y no produce success ACK. El snapshot completo, tipo, ObjID, digest y pending NPC deben pasar el core antes de su receipt. UPDATE y RETIRE usan las mismas reglas de vida/revisión ya aceptadas.

Cualquier error de lectura, deadline, escritura, decode o Apply cierra la conexión y revoca el owner. No se sintetiza un RejectedReceipt a partir de campos recibidos o del último BEGIN. El wire define Rejected, pero este perfil no convierte por sí mismo un error en esa identidad. Es una diferencia explícita respecto al adaptador privado de la prueba TCP58 que construía rechazos para observar sus escenarios. El frontend C# debe invalidar su book cuando se cierra la conexión; no puede inventar un ACK o mantener Live por ausencia de respuesta.

Un fallo al escribir un receipt puede ocurrir después del commit local. El owner se cierra inmediatamente y se revocan sus actores; no se promete revertir bytes ya entregados al otro extremo. Tampoco se presume que `WriteFrame` exitoso pruebe que World procesó el receipt.

## Ownership, cancelación y observer

Run adquiere la conexión inmediatamente, incluso si las opciones son inválidas, y siempre la cierra al retornar. Un conn nulo falla con ErrOptions. El caller no debe seguir usando la conexión en paralelo después de entregarla.

NPCPool es opcional, fresco y exclusivo. El caller prepara sus solicitudes con Start si corresponde, pero este adaptador no envía los frames legacy resultantes. El pool se reclama sólo al construir el core tras ACK válido. Un fallo anterior no altera un pool no reclamado; el caller conserva su responsabilidad sobre él. Después de reclamarlo, cualquier terminación ejecuta `GoActorSession.Close`, purga la presencia activa/pending y deja el pool retirado y no reutilizable. La ausencia del evento ready no prueba por sí sola que no hubo claim: la cancelación puede llegar entre construcción y notificación. Conviene crear un pool nuevo por conexión, no reciclar uno dudoso.

El core y las operaciones del pool permanecen en un único loop. No se exponen punteros al core o al pool en los eventos. El owner conserva sus límites sobre namespaces, tokens, generaciones, serial local y asignación; las vistas incluyen únicamente valores, strings y arrays fijos. Retener un evento antiguo conserva una fotografía, no un lease vivo para actuar después del cierre.

Un `context.AfterFunc` cierra el transporte al cancelar, desbloqueando reads/writes conforme al contrato net.Conn. Al salir se cancela el callback pendiente o se espera a que termine si ya comenzó. No se crea una goroutine receptora adicional ni un watcher por frame. No se afirma seguridad para implementaciones net.Conn que incumplan Close/deadlines.

Observe es opcional y síncrono. Debe retornar con prontitud y no volver a mutar el pool. La cancelación puede interrumpir el I/O; no puede abortar código arbitrario de un callback bloqueado sin romper ese contrato síncrono. Un panic del observer se captura como ErrObserver. Antes de notificar closed se cierran tanto transporte como owner, también si el panic ocurre después de un snapshot/receipt.

Los eventos tienen kinds constantes `EventReady="ready"`, `EventContext="context"`, `EventSnapshot="snapshot"`, `EventClosed="closed"`. Ready aparece después de construir el owner. Context y Snapshot siguen una operación exitosa y, si hay receipt, su escritura exitosa. BEGIN genera Context con pending y HasReceipt=false. Actor/HasActor reflejan la vista que todavía existe después de la operación; un retiro no expone un actor vivo. Closed contiene Summary.Closed=true sin Actor/Receipt, tras cleanup. Con opciones/contexto inválidos antes de iniciar el adaptador sólo se garantiza cierre de conn, sin callback. ErrOptions, ErrProtocol y ErrObserver son sentinels exportados; los errores I/O/core preservan sus causas.

## Validación ejecutada

Contexto aislado: HEAD59 `3882fa172dda2524159f83aef8fa01c0c9a6adee` más únicamente los dos Go nuevos; TAR RAM276 archivos/2222080B. Go1.27.4 linux/amd64 fijado por digest, Docker CPU2/RAM1GiB, UID/GID65532, red externa deshabilitada y raíz readonly. No se compiló código host ni se copiaron índices/cliente/runtime. Sólo se ejecutaron tests y vet del paquete nuevo.

El pase final `artifacts/zonego/actor-peer-lab/run-20261207T102321106828Z` pasó **8 tests principales y36 subcasos, sin SKIP**, y `go vet ./internal/actorpeer`. Duración de orquestación8,251s; tests0,154s en esa ejecución. No son benchmarks ni medidas de una Zone.

Se prueban:

- net.Pipe: BEGIN sin ACK, snapshot completo/receipt, UPDATE sin reaplicar HP/MP, retiros, reutilización de ObjID, eventos sin alias y reconexión con igual epoch pero nueva referencia local.
- TCP127.0.0.1 efímero: ACK fragmentado incluso en el primer byte y frames ACK/BEGIN/snapshot coalescidos; lectura y commit reales del adaptador.
- Opciones/capacidad/timeouts inválidos antes de enviar, ACK de scope/kind/features/extent incorrectos, core inválido y máximo frame65533B, sin fabricar receipts.
- Cancelación bloqueada en Hello o idle; deadline del contexto; timeout de handshake, Hello write, lectura y escritura de receipt; errores inyectados de deadline/write.
- Panic del observer tanto en ready como después del commit y escritura del receipt; cierre y pool retirado en ambos casos.
- Prefix/body truncados; NPC válido sobre pool público, fallo preflight con digest coherente, limpieza del pool reclamado y conservación del no reclamado en fallo de handshake.

Player usa el JSON C# sintético versionado SHA806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2. El test NPC es un **híbrido explícito**: toma el fixture C# versionado SHA35541d23226229f70f704428164e0b9261f6d0e17eb4e6924ce9bf7ca2febb83 y normaliza metadata ambient tal como los tests entity previos; no se presenta como nuevos bytes retail o salida C# intacta. El catálogo de prueba es sintético, SHA62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485.

Hubo dos pases previos exitosos con cobertura menor. Después se aplicó el límite WriteTimeout también al Hello y se añadió su negativo; los fuentes anteriores y los logs/manifiestos se conservan en history y sus carpetas run. No se oculta un cambio de producción como mera edición de test. El hash final de producción es `0035201bcb1e39250a8343a5b616f5cd7ca89a1db4149247afb05ea945629899`; test `4064b8cb4ca5e9211c0f91f50681e9453e0229848f956bfd2e342e70ae06c3fb`.

No se añadió fuzzer de transporte ni registro test.sh: las pruebas deterministas ejercitan los waits, fases y cleanup del nuevo adaptador; las campañas previas del protocolo/core no se repitieron. `validation.json` enlaza por hash las fuentes, dependencias, pruebas y evidencia previa revisada. El autor no cambia worker, el core, los runners previos, Git, CI o servicios.

## Frontera de integración

El caller debe seleccionar expresamente este perfil, suministrar conn/context/options, preparar un pool exclusivo por conexión y manejar EOF/errores como retiro del peer. El emisor de epochs, los hooks y routing World, la frescura de stats y la autoridad sobre comandos, movimiento, aggro y combate siguen siendo contratos separados. Este paquete no hace discovery, SQL, Login, World bootstrap, tablas de aggro, NPC automático, readiness ni despliegue.
