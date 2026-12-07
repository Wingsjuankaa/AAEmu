# Receptor privado World Direct V2 en Go

Estado: laboratorio optativo. El CLI de producción puede recibir Direct por el
frontend privado; todavía no habilita una Zone funcional ni el arranque normal
de World. La aritmética es el perfil World signed descrito en
[la tabla Direct](world-direct-threat-table-lab.v1.md), con vidas y frescura
resueltas por [el coordinador](go-world-direct-coordinator-lab.v1.md).

## Selección explícita

La opción existente `--lab-actor-config` acepta el perfil
`go-private-world-direct-lab-v2`. Exige `world_direct_limits` con
`max_owners` entre 1 y 10000, `max_rows_per_owner` entre 1 y 128 y
`max_relations` entre 1 y 4096. Estos límites se validan antes de conectar y
se copian por asignación. Continúan aplicándose el endpoint loopback explícito,
los plazos, el catálogo fijado y entre 1 y 32 asignaciones del perfil privado.

El perfil anterior `go-private-actors-lab-v1` conserva Hello H1, versión 1 y
features 0x0f; rechaza límites Direct y el opcode de Direct. V2 exige Hello H2,
versión 2 y features 0x1f, sin negociación descendente silenciosa. El constructor
del coordinador reclama el core únicamente después del ACK exacto. Los caminos
de worker heredados y el bootstrap normal permanecen fuera de este perfil.

## Aplicación y cierre

Cada conexión posee su core y su tabla acotada. Contextos, snapshots y retiradas
pasan por el coordinador cuando V2 está activo. Un comando 0x7f03 debe decodificar
los 200 bytes del contrato y superar todas las validaciones de vida, contexto,
frescura, secuencia y capacidad. El receptor escribe el resultado 0x7f04 de
288 bytes después del commit; nunca fabrica un rechazo como resultado aceptado.
Un replay exacto usa el resultado confirmado y no suma Direct de nuevo.

Errores de protocolo, transporte o callback cierran la conexión y purgan el
estado. El cierre del core elimina también tabla, revisiones consumidas y cache.
La observación `world_direct` contiene resultado y resumen por valor y ocurre
después de escribirlo. Un fallo de escritura posterior al commit deja un estado
incierto para World: requiere revocar la asignación, no aplicar un fallback
nativo ni asumir rollback. La observación `closed` se emite con los stores ya
purgados. Los campos exclusivos V2 se omiten del JSON de V1 cuando son cero.
Los callbacks se ejecutan sincrónicamente y deben terminar pronto; cancelar el
contexto interrumpe esperas de red, no código arbitrario de un callback.
ReadTimeout limita la lectura del siguiente frame completo; recibir un byte
no reinicia ese plazo. Un evento local `world_direct` acredita la escritura
local completada, pero no demuestra que el proceso C# remoto haya recibido o
publicado el resultado en su vista.

## Evidencia y límites

`artifacts/zonego/world-direct-peer-lab/proof-latest.json` fija HEAD60 más catorce
overlays Go, sus hashes y el método de compilación en RAM. El pase de autor
completa 16 pruebas focales: ocho del receptor anterior, tres nuevas de Direct
y cinco de configuración/arranque. Pasan vet y la compilación Linux del CLI.
Se comprueban aplicación, replay, purga, cierre, HP/MP sin cambios, rechazo de
Direct en V1, límites obligatorios y ACK de perfil exacto. No se repiten campañas
fuzz ya aceptadas para contar trabajo nuevo.

El ELF resultante tiene SHA-256
`8a00af265b2644cde119b4c85f2b8c08d9de7ce6cdb575ceccef720feaf90d6f`.
[El frontend C# V2](go-world-direct-frontend-lab.v1.md) lo reutiliza en dos
procesos frescos: cinco commits Direct y un replay, comparando resultados,
revisiones, contexto, aritmética y purgas contra los eventos Go. Esa aceptación
está sellada por separado; la prueba focal del receptor no la sustituye.

La integración del productor original de World y el build completo de World
requieren sus propios pases. No se afirman selección de target, AI nativa,
daño/heal, loot, quests, ZoneLoaded ni ahorro de RAM de una Zone funcional.
No se conectaron servicios del entorno de juego en estas pruebas.
