# Game facts: atomic stream lease laboratory delta

Este delta cierra la carrera entre un bridge viejo y `ResyncBaseline()`. Leer `Summary.StreamId`, comprobarlo y después llamar una operación destructiva sin lease no es atómico: un resync intermedio puede haber creado otro baseline y época de transporte sobre el mismo Source.

La API de `GameAggroFactsSource` añade:

- `bool TryDequeue(ulong expectedStream, out GameAggroFactsSnapshot? snapshot)`.
- `bool TryMarkUnsynced(ulong expectedStream, string reason)`.
- `bool TryStopCapturing(ulong expectedStream)`.
- `bool DetachAuthority(ulong expectedStream, bool bridgeDeprovisioned)`.

Las cuatro comprueban identidad de stream y ejecutan su acción dentro del mismo Source.Gate que usa ResyncBaseline. Un stream viejo, cero, mayor que `long.MaxValue`, desconocido o ya detached devuelve false. Dequeue devuelve además null y conserva la cola. Ninguna operación de un lease viejo consume el baseline, marca Unsynced, detiene captura ni libera autoridad del stream nuevo.

Un reason vacío sigue siendo un error de argumento, independientemente del lease. Para un lease vigente, Detach conserva las exigencias originales de desprovisionamiento declarado, captura detenida, ningún scope activo y cola vacía; incumplirlas lanza InvalidOperationException. Su expectedStream llega hasta DetachCore y se valida bajo el mismo gate que retira handlers y marca la autoridad detached. El gate por Unit conserva además el fence de referencia: otro Source sobre el mismo Unit no puede ser retirado por el objeto Source viejo.

Las APIs anteriores sin lease permanecen para el caller propietario confiable. Un bridge vinculado a una época debe capturar su stream y usar exclusivamente las cuatro operaciones condicionales durante lectura/cierre/detach; la consulta Summary es diagnóstica, no sustituye ese check atómico. Close puede marcar Unsynced al stream propio, preservando captura para un transporte nuevo; Dispose definitivo detiene únicamente el stream que todavía posee.

No cambia matemática, callbacks de gameplay, Unit.cs, Npc.cs, daño/muerte ni el orden de crédito. Los 122 checks y el manifiesto `game-aggro-facts-lab/validation-author.json` se conservan como historia del perfil inicial. El delta tiene otro dossier: `artifacts/zonego/game-aggro-facts-stream-lease-lab`, con probe enfocado y compilación Game+Commons en RAM Docker Linux, HEAD61 más los seis overlays Game declarados; sólo el helper cambia respecto de la captura anterior.

El probe fuerza de forma determinista un waiter con lease viejo, mantiene Source.Gate, ejecuta Resync antes de liberar el gate y comprueba las cuatro operaciones viejas. Incluye payload/cola del baseline nuevo intactos, Source viejo frente a reemplazo sobre el mismo Unit, guards actuales, dominios de contador, stream máximo positivo y rechazo de agotamiento sin wrap a una identidad inválida. El contador máximo y el gate se acceden por reflection exclusivamente como seams del proceso de prueba; no existe un reset de contador de producción. No repite la suite histórica de 122, no compila WorldServer ni ejecuta Go/TCP/Main/DB.

Pasada enfocada `run-20261207T131735565386Z`: 82 comprobaciones PASS, compilación completa Game+Commons con 0 errores/88 warnings (59,494 s total; build 57,33 s). Las seis fuentes Game y el probe no cambiaron durante la pasada. El nuevo helper es `d509bd4bafe932f6e2f1a12acd4a8f8cb318c3529a6e0637d5c509a920e6dd7c`; las otras cinco fuentes Game conservan sus hashes del manifiesto histórico c0445fdf. Game DLL queda identificada por SHA `5779dc37c061d627856de63d57d10c849aa4f796048d411354fd4e54ca3189a4`, sin persistir el assembly. La recuperación TCP del bridge es otra prueba de integración.
