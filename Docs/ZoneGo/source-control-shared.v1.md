# Control de spawners compartido y arranque condicionado por fuente

Incremento de datos/arranque, con dos ámbitos separados: clasificación offline
de todas las escenas main_world y población real en un World privado. No acepta
todavía eventos vivos, calendarios abiertos, AI ni retirada protegida por estado 2.
La migración completa y la comparación de memoria con una Zone funcional siguen
pendientes.

## Datos mínimos compartidos

`BuildAa10ZoneGoCatalog.py --profile source-control-v1` conserva sólo IDs y
relaciones de cinco tablas: game_schedules, game_schedule_spawners, tower_defs,
tower_def_progs y tower_def_prog_spawn_targets. Omite nombres, mensajes y fechas;
World conserva la autoridad del calendario. Valores, strings y NULL se conservan
sin coerción. El mismo formato ZGCAT001 permite proyección explícita de columnas,
sin leer los blobs/campos descartados ni crear una SQLite intermedia.

Con la SQLite AA10 fijada `87531f4b…3702f` produce **73.713 bytes**, SHA-256
`2e0883d9504c0c91bd0381f6672d448d7510c758108185962d0af79d4acd6953`.
El catálogo ambiental existente de 22.575.432 bytes permanece separado y se
reutiliza. No se copia la base ni se crea una distribución completa por Zone.

`control.Bindings` guarda una sola proyección y tres índices compartidos de
ocho bytes por asociación válida. Un bitmap compartido marca qué descripciones
tienen miembros; evita copiar el índice de miembros del catálogo ambiental.
Cada `control.Plan` comparte la escena y su índice de IDs y retiene exactamente
un byte de flags por placement. El mapa temporal de plantillas sólo existe al
construir el plan. Los getters devuelven valores y no exponen backing arrays.

## Reglas y cobertura negativa

La clasificación reproduce las relaciones cerradas en el
[dossier nativo](source-control-frontier.v1.md):

- Handler habilitado para entradas inicializables; activación procedente del
  descriptor. Enlaces de calendario válidos retienen inicialmente su población.
- Torre sólo con programas y semilla local inicializable; marca semilla y
  targets `NpcSpawner` locales. No convierte `DoodadAlmighty` en NPC ni aplica
  targets de torres sin semilla local.
- Padres inexistentes de calendario/programa/target quedan contabilizados,
  sin fabricar relaciones. Los dos gates de razón no se convierten en una
  prioridad cuando coinciden.
- Plantillas inexistentes o sin miembros quedan presentes en el resultado como
  no inicializables, con capacidad de eventos cerrada. No se inventan defaults.

El nativo `InitFromSpawnerParam`, RVA `0x34A410`, devuelve 0 ante descripción
ausente o lista de miembros vacía. `0x34A7F0` propaga ese retorno y
`LoadSpawners` no registra el objeto cuando falla. Export adicional verificado
contra PE: `native-population/decompile-b4ed9a3f17.json`. Esto permite conservar
los placements huérfanos como evidencia, sin detener todo el clasificador.

El ámbito no incluye el conjunto externo de plantillas ignoradas ni overrides
de estado persistente de World. `Initializable` expresa descriptor/miembros y
escena estructural válida, no aceptación completa de carga o simulación nativa.

## Las 115 escenas main_world

El inspector Linux `zonecontrol` carga una sola instancia de bindings para
**30.716 placements** de las 115 escenas disponibles. Un modelo Python separado,
que consulta SQLite y vuelve a leer los IDs de los ficheros, contrasta cada
política y resumen, no sólo los totales.

| Clasificación | Placements |
| --- | ---: |
| Activación de fuente inactiva | 2.272 |
| Torre | 529 |
| Calendario | 1.398 |
| Ambos gates | 0 |
| Inicialmente activos tras estos controles | 26.719 |
| Descripción ausente | 20 |
| Sin miembros | 4 |

Se conserva la cobertura de 85 enlaces sin padre de calendario y los 96 targets
DoodadAlmighty. Las pruebas sintéticas también cubren solapamiento de gates,
padres ausentes, targets desconocidos, semillas repetidas y ausentes, valores
inmutables y aislamiento entre dos escenas que comparten bindings.

El recorrido completo encontró dos variantes que no aparecían en la Zone 179:
la Zone 293 usa un espacio por nivel y la 214 contiene la única referencia
`combatArea`. Se admite la indentación coherente de uno/cuatro espacios, sin
relajar la estructura del árbol. La referencia de combate queda en una tabla
dispersa de 24 bytes por entrada; no añade un string a cada placement. Las
escenas con esa referencia usan identidad canónica ZGSCENE2; las demás
conservan ZGSCENE1. Retener el nombre no implementa su geometría/AI.

## Medición acotada

Tres contenedores independientes cargan primero catálogo ambiental y escenas;
tras GC miden el heap adicional de la proyección, sus índices y los 115 planes.
Los valores observados rondan **153.280 bytes** en total. Las banderas por Zone
suman 30.716 bytes. El JSON incluye los tres valores exactos y las imágenes.

Esta medida excluye el coste ya residente de catálogo ambiental/escenas y no
contiene actores, controladores de población, AI, navegación, física, tráfico
de jugadores ni el World C#. No es una estimación del ahorro final de Zones.

## Arranque vivo acotado

`NewControlledPopulationRuntime` aplica los flags antes de preparar trabajo.
Exige que los bindings procedan de la misma instancia del catálogo ambiental;
los perfiles antiguos conservan su política. El nuevo perfil explícito
`world-controlled-source-lifecycle-lab-v1` carga `/data/control.zgpack` una sola
vez y comparte bindings entre las Zones del worker.

En la Zone 179 identifica 32 placements de calendario, 296 inicialmente activos
tras estos controles y el descriptor inactivo original. Su población controlada
continúa usando un único heap/adaptive timer por Zone y el reloj real de World.
Los 32 placements no anuncian NPCs antes de recibir la autoridad de calendario,
que este incremento todavía no conecta. No se envía ZoneLoaded para obtenerla.

`RunAa10ZoneGoControlledWorldProof.py` exige observación independiente de todos
los NPCs creados, retirada completa y cero sesiones/mirrors al acabar. World
conserva su filtro normal y no se reinicia ni reconfigura para esta prueba.

## Reproducción

- `python -B Scripts/RunAa10ZoneGoControlProof.py`: proyección, todas las escenas,
  modelo independiente y tres mediciones de heap en Linux Docker sin red.
- `python -B Scripts/RunAa10ZoneGoControlledWorldProof.py`: arranque privado con
  retención de calendario y observación de población, después del ensayo offline.
- `Test-Aa10ZoneGo.ps1 -WithSourceControl -WithControlledSource`: incorpora ambos
  al wrapper junto a fixtures, tests, vet y fuzzing habituales.

Artefactos: `artifacts/zonego/control/control-proof-latest.json` y
`artifacts/zonego/controlled-world/controlled-world-proof-latest.json`.
El CI remoto sigue deshabilitado por petición del usuario.
