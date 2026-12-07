# Summary constante y observer opcional

Este incremento elimina el recorrido de todos los actores de `GoActorSession.Summary()` y evita construir eventos/summaries cuando `actorpeer.Options.Observe` es nil. Conserva los bytes y las secuencias de los protocolos H1/H2/H3/H4, los checks de vida/commit, ACK, deadlines y cleanup. No cambia cálculo de amenaza, observaciones, callbacks World ni política de target.

## Counters y propiedad

La sesión mantiene tres int, `players`, `npcs` y `observed`, propiedad del mismo receive loop. Summary lee estos valores, len(pending) y los counters de identidad ya existentes; no itera live ni introduce otro mapa o mutex. Es O(1) respecto al número de actores. El incremento de memoria es tres int por **sesión**, no una tabla adicional por actor; no se mide RSS/RAM de Zone aquí.

| Punto | Cambio |
|---|---|
| Constructor | Los tres contadores comienzan en cero. Capacidad admitida1..10000. |
| BEGIN/replay/rechazo/pending RETIRE | No cambia contadores live. Pending sigue siendo len(pending). |
| ApplySnapshot commit | Tras decode/hash/identidad y preflight/consumo NPC correctos, inserta live e incrementa su tipo una vez. |
| Context UPDATE | No cambia los tres contadores; conserva la observación. |
| Primera observación aceptada | Detecta revisión almacenada cero antes de reemplazarla; incrementa observed en el mismo punto de commit. |
| Observación posterior/replay/rechazo | No incrementa observed. |
| RETIRE live | Borra la vida, resta el tipo y resta observed sólo si esa entrada tenía observación. Reutilizar ObjID no hereda el estado anterior. |
| Close | Purga mapas y pone los tres en cero; conserva idempotencia. |

`lastToken`/`generation` siguen siendo acumulativos y no sustituyen a los nuevos counts. No hay saturación que esconda underflow. El rescan que verifica la invariancia se ejecuta sólo en los tests. Sigue siendo necesario un único dueño de la sesión; estos campos no agregan seguridad para lectores/escritores concurrentes arbitrarios.

## Fast path nil y guard sin copia

Go evaluaba `owner.Summary()` y `facts.Summary()` antes de entrar a `observe(nil,event)`. Cada evento de observación hacía así dos recorridos de live. Ahora el guard nil precede a la construcción del evento en ready, closed, context/snapshot, Direct, facts y observación. No hay closure lazy por mensaje. Con observer presente se conservan contenido, orden y política de panic/errores del callback.

El cierre de conexión, `owner.Close`, revocación del state owner y stop/join de cancelación siguen siendo obligatorios aun sin observer. Los checks de actor/observación comprometidos y los errores de transporte también permanecen fuera del diagnóstico opcional.

Para facts, `ThreatSnapshot` clona filas únicamente cuando el evento las necesita. El camino nil utiliza la nueva API:

```go
func (c *GoWorldThreatFactsCoordinator) ValidateThreatOwner(owner GoActorRef) error
```

Resuelve la misma vida NPC completa y verifica la existencia/identidad del owner y que la tabla siga abierta usando `Lookup(ownerKey, ownerKey)`. Un self-row ausente es válido; no convierte un owner vacío/terminal en ausencia. Mantiene los errores closed/missing/stale y no clona filas. No entrega una quietview ni sustituye un commit/correlación ACK. Lookup puede hacer búsqueda binaria entre las filas acotadas del owner, sin recorrer la población de actores.

`WorldThreatFactsLab.Summary()` conserva su recorrido de owners terminales cuando realmente se solicita un diagnóstico. Este cambio no afirma que **todos** los summaries de aggro sean constantes en el número de owners. La nueva guarda nil evita solicitarlo en el camino sin observer.

## Validación y coste local

Base HEAD63 `bec4770ef9ff5953aad48b94fb6f8491d83ef267`, seis overlays Go propios (tres producciones y tres tests/benchmark nuevos). Fuente/testbinario sólo en RAM Linux Docker, Go1.27.4 fijado por digest, CPU2/RAM1GiB, red none, GOMAXPROCS1. No SDK, C#, worker ELF ni suites Game79/20. Fuentes before/after idénticas. Cinco tests focales nuevos y vet de entity/actorpeer pasaron en el primer pase, sin SKIP.

Un rescan independiente contrasta cada transición, incluyendo Player+NPC, cuerpo rechazado, pending retire, NPC preflight que no consume el pool, UPDATE/replay, primera/segunda observación, retiro observado, reutilización, Close y capacidad10000. El fallo de generation antes de commit no altera counts. El guard sin copia comprueba missing, referencia stale, Player inválido, owner sin self-row, terminal vacío, tabla cerrada y cero allocations de éxito. Transporte net.Pipe con observer realmente nil cubre los cuatro perfiles, Direct/replay, H3 facts y terminal vacío, H4 observación/replay preservado por UPDATE/facts, RETIRE, cancelación, frame inválido sin receipt y pool no reutilizable tras cleanup. Los helpers anteriores que siempre instalaban un recorder no se usan para simular nil.

El benchmark conserva exactamente la lógica del probe previo (sólo gofmt): N Player admitidos por BEGIN+WZ7 completo, cada ID impar observado por el API H4 real; setup fuera del timer. Es población sintética aceptada por el core, no N clientes World. Tres muestras/200ms por combinación, benchmark CPU1. Medianas ns/op:

| Vidas | Summary previo | Summary actual | Pareja diagnóstica previa | Pareja actual |
|---:|---:|---:|---:|---:|
| 1 | 35,54 | 5,229 | 85,51 | 28,72 |
| 128 | 1.348 | 5,000 | 2.698 | 29,55 |
| 1.024 | 12.619 | 5,003 | 27.242 | 29,08 |
| 10.000 | 197.865 | 5,014 | 423.233 | 29,41 |

Todas las24 muestras actuales y las24 previas reportaron0B/op y0allocs/op. La pareja diagnóstica mide `owner.Summary()+facts.Summary()` con **cero facts owners**; no mide el fast path nil completo ni una tabla poblada de terminales. El perfil nil evita esa pareja, pero no se convierte este microbenchmark en una medida de socket/JSON/Game capture/Go tick o throughput de servidor. No hay afinidad a un core físico dedicado ni extrapolación de RSS o ahorro de Zone. El coste de eventos con observer, fuentes/filas de aggro, snapshots y otras mecánicas mantiene sus límites propios.

Evidencia: `artifacts/zonego/actor-summary-constant-lab` (proof, logs, comparación y author). El baseline privado está en `actor-summary-cost-frontier`, fijado a HEAD62+13 fuentes que corresponden al código Go publicado63; no se reescribe. La integración de módulo completo y cualquier replay frontend son checks del coordinador separados de este pase focal. No se activa ningún hook World, AI, target, percepción ni readiness/ZoneLoaded.
