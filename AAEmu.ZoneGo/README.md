# AA10 ZoneGo

Worker experimental para sustituir la simulación nativa de Zones. Dirección y
aceptación: [roadmap](../Docs/AA10ZoneGoRoadmap_es.md).

**Estado actual:** transporte y bootstrap contra un World real privado en Docker,
sin Login ni jugadores. Dos identidades (178/179) comparten un proceso Go y
reciben facciones, relaciones, spawners persistentes y tiempo. Ver
[perfil y prueba de integración](../Docs/ZoneGo/world-bootstrap-lab.v1.md).
El [perfil de NPC](../Docs/ZoneGo/npc-lifecycle-lab.v1.md) ya crea y retira entidades
reales de ambas zonas, con snapshots completos y un catálogo compartido.
Hay [movimiento programado observado desde World](../Docs/ZoneGo/movement-world-proof.v1.md).
El [perfil de rutas retail](../Docs/ZoneGo/npc-path-world-proof.v1.md) integra
modelos reales, navegación triangular y seguimiento de terreno observado por World.
Faltan AI, navegación con colisión y combate; no se emite `ZoneLoaded`.
La memoria de estos prototipos no demuestra ahorro de una Zone funcional.
El [perfil combinado de owner único](../Docs/ZoneGo/zone-runtime-connected-proof-lab.v1.md)
ya une bootstrap normal y H4 para una cohorte ambient en dos copias. Usa la
fábrica original de NPCs, un único store operativo por asignación y retiro por
vida. Su entrega66 pasó177 pruebas Go y223 comprobaciones conectadas.
El [perfil H5 de acciones por vida](../Docs/ZoneGo/go-zone-actions-probe-lab.v1.md)
añade movimiento WORLD, stop/idle, fanout original y retirada al mismo owner.
La entrega67 pasó203 pruebas Go y316 comprobaciones SDK (incluidas159
de wire), con diez modos negativos. No activa AI, población completa ni operación
productiva, y todavía no acredita ahorro de RAM de una Zone funcional.
La [captura periódica por owner](../Docs/ZoneGo/world-capture-schedule-probe-lab.v1.md)
ya coalesce capturas, respeta Stop/Drain/Dispose y comprueba gates World de
inmovilización, controller, modelo/stance y velocidad. La
[visita de observaciones](../Docs/ZoneGo/npc-observation-scan-lab.v1.md) usa slots
existentes y presupuesto explícito. Son prerrequisitos: todavía no ejecutan
la escena autónoma. La siguiente prioridad es unir un NPC, un jugador y un
obstáculo real, con detección, persecución, ataque World/Game y regreso, según
[el mandato vigente](../Docs/AA10ZoneGoRoadmap_es.md#prioridad-funcional-vigente--decisión-del-usuario-2026-12-07).
La [optimización del espacio de búsqueda](../Docs/ZoneGo/navigation-query-cost.v1.md)
reduce asignaciones temporales del planificador y conserva las rutas medidas.

También hay un [catálogo columnar parcial](../Docs/ZoneGo/catalog-format.v1.md):
cinco tablas reales compartidas por referencia, con hash obligatorio y sin
duplicar la SQLite. Alimenta el perfil experimental de NPC ambientales.
Se añadió un [lector experimental NetMission v55](../Docs/ZoneGo/geometry-format-spike.v1.md),
contrastado con C# en todos los registros de un input existente. Las
[consultas triangulares 2D](../Docs/ZoneGo/triangle-navigation-lab.v1.md) añaden rutas
acotadas con vértices retail, sin aceptar aún colisión física ni movimiento con AI.

El [cierre nativo de formatos](../Docs/ZoneGo/native-navigation-acceptance.v1.md)
conserva NavigationType de 16 bits y corrige el encabezado del modifier en C#.
El [lector AreaBlock](../Docs/ZoneGo/portable-area-block.v1.md) comparte un buffer
verificado sin objetos por punto. El inspector `zoneareas` compara su proyección
íntegra con Python y C#; el perfil Prefix conserva cualquier resto como UNKNOWN.
El decoder no activa consultas del mundo ni waypoints.
Una [medición de heap retenido](../Docs/ZoneGo/area-reader-memory.v1.md) compara
ambos lectores con inputs incluidos y tres procesos nuevos por lenguaje;
no extrapola esos resultados a la RAM de una Zone.
La [consulta IEEE de un modifier archivado](../Docs/ZoneGo/archived-area-query-ieee-lab.v1.md)
añade una primitiva sin callers en el worker; mantiene pendientes MXCSR retail,
instancias trasladadas, selección de áreas y física.
El [adaptador de offset XY](../Docs/ZoneGo/archived-area-offset-ieee-lab.v1.md)
reproduce las sumas float32 del loader sin copiar los puntos por contexto;
el origen operativo y la equivalencia de una instancia completa siguen pendientes.

Las [consultas experimentales de terreno](../Docs/ZoneGo/terrain-source-surface.v1.md)
conservan las rejillas originales y comparten un buffer por celda. Se verificaron
todas las muestras contra C# antes de su rescale/upscale. Son consultas de altura
locales que alimentan el perfil experimental de rutas; la colisión física sigue pendiente.

## Ejecución y pruebas

Todo el código Go y el exportador C# de fixtures se compilan y ejecutan en
contenedores Linux. No es necesario instalar SDK Go ni abrir consolas nativas.

Desde el repositorio, en PowerShell:

```powershell
./Scripts/Test-Aa10ZoneGo.ps1
# Añadir compilación determinista y verificación contra la SQLite original:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog
# Incluir el input de navegación ya extraído y la comparación C#↔Go:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog -WithRetailGeometry
# Con el World privado ya preparado y arrancado:
./Scripts/Test-Aa10ZoneGo.ps1 -WithWorldIntegration
# Incluir terreno real ya extraído de la celda 015_015:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailTerrain -WithWorldIntegration
# Navegación triangular retail, sin iniciar servicios:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailNavigation
# Áreas: tres lectores, todos los registros y prefijo opaco, sin iniciar servicios:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailAreas
# Añadir creación/retirada de NPC reales en las dos sesiones privadas:
./Scripts/Test-Aa10ZoneGo.ps1 -WithWorldIntegration -WithNpcIntegration
# Con la imagen privada de World con observación ya construida/desplegada:
./Scripts/Test-Aa10ZoneGo.ps1 -WithWorldIntegration -WithNpcIntegration -WithNpcMotion
# Rutas, modelos y terreno real en el World privado:
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcPath
# Escena completa y solicitudes ordinarias derivadas de fuente, con rechazos World:
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcPopulation -WithNpcPath -WithWorldIntegration
# Nacimiento estático: áreas, pesos y grupos completos de este perfil:
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcBirth -WithNpcPath -WithWorldIntegration
./Scripts/Test-Aa10ZoneGo.ps1 -WithSpawnerTime
./Scripts/Test-Aa10ZoneGo.ps1 -WithWorldClock -WithNpcBirth -WithWorldIntegration
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcRearm -WithNpcBirth -WithWorldIntegration
./Scripts/Test-Aa10ZoneGo.ps1 -WithSpawnSchedule -WithNpcRearm -WithWorldIntegration
./Scripts/Test-Aa10ZoneGo.ps1 -WithSourceLifecycle -WithSpawnSchedule -WithNpcBirth -WithWorldIntegration
```

El script verifica el inventario, genera fixtures de transporte y ocho de bootstrap usando el encoder
y decoder C# de producción enlazados, ejecuta pruebas Go, vet y fuzzing, construye
la imagen y prueba ocho sesiones TCP en un worker. Los inputs de los fixtures
son sentinelas sintéticos, **no capturas nativas**. Se registra el hash de la
pequeña assembly Commons existente utilizada por `PacketStream`.

La [prueba de población](../Docs/ZoneGo/npc-population-lab.v1.md) conserva todos los
placements de la escena 179 y solicita el subconjunto ordinario cerrado, con ledger
de exclusiones y rechazos. Añade fixtures de equipo completo y una regresión de
limpieza concurrente/reentrante de NPC en World. No acepta aún AI ni áreas/grupos.

El perfil separado de [nacimiento inicial](../Docs/ZoneGo/initial-birth-lab.v1.md)
incluye áreas y grupos: 527 solicitudes derivadas de fuente, 511 NPC observados
y retirados en la primera prueba. Los índices de spawner pueden repetirse y se
conservan; World asigna los IDs de actor. Hay corpus nativo reproducible y anclado
al PE, sin copia de proyectos ni ejecución de DLL en Windows. AI, colisión,
respawn y aceptación de coste funcional siguen pendientes.

El evaluador offline de [horarios de spawner](../Docs/ZoneGo/spawner-time-predicates.v1.md)
contrasta aparición y retirada float32 con todos los registros fuente. No ejecuta
todavía el reloj, las señales ni las colas del worker; las exclusiones temporales
de los perfiles anteriores se conservan. `-WithSpawnerTime` no conecta a World.

El perfil [de reloj World](../Docs/ZoneGo/world-game-clock-lab.v1.md) aplica la
hora/velocidad publicadas y avanza desde un ancla monotónica. La prueba contrasta
dos sesiones con captura TCP independiente, sin publicar readiness ni conectar
todavía ese reloj al nacimiento/retirada de NPC. La captura tiene su propio
namespace compartido con el worker y permisos acotados de diagnóstico; no cambia
sysctls globales ni publica puertos.

El perfil separado de [población temporal](../Docs/ZoneGo/scheduled-population-lab.v1.md)
conecta ese reloj con las ventanas y retiradas de los 329 placements de la Zone
179. Conserva el descriptor inicialmente inactivo sin activarlo. Una prueba usa
el reloj real y filtro normal de World; otra controla los mensajes horarios para
recorrer sus fronteras, desactivando temporalmente sólo el filtro del World
privado y restaurándolo al cerrar. `-WithTemporalLifecycle` ejecuta ambas.
No acepta calendarios, excepción nativa de retirada por estado, AI ni combate.

El [contrato de señales de spawner](../Docs/ZoneGo/spawner-signal-contract.v1.md)
añade decoder de WZ 0x70 y planes acotados para las nueve ramas nativas. La razón
de aparición y el tipo final son campos separados. `-WithSignalContracts`
contrasta el escritor C# actual, el PE y un modelo independiente offline;
todavía no conecta esas acciones al runtime vivo ni habilita waves/skills.

El [laboratorio de contexto de spawn](../Docs/ZoneGo/spawn-context-lab.v1.md)
transporta creador, razón variable, flags y lifetime por el World privado.
El perfil `world-npc-context-lab-v1` y `-WithNpcContext` prueban treinta
combinaciones con retirada y observación independiente de los NPCs. Los
contextos son inmutables y compartidos por lote; la correlación incluye también
el contexto ambiental vacío. No habilita aún ejecución de eventos, lifetime,
aggro ni muerte del creador.

La suite incluye un probe del registro TCP de producción y, con
`-WithWorldIntegration`, conexiones reales simultáneas al World aislado.
La [regresión de concurrencia encontrada y corregida](../Docs/ZoneGo/network-session-regression.v1.md)
documenta la caída original, el alcance del fix y su imagen privada.

El [control compartido de spawners](../Docs/ZoneGo/source-control-shared.v1.md)
proyecta sólo asociaciones de torres/calendarios. `-WithSourceControl` compara
las 115 escenas main_world con un modelo independiente y mide su heap adicional
en tres contenedores. `-WithControlledSource` aplica ese arranque en World,
retiene los 32 placements de calendario de la Zone 179 y verifica la población
observada y su retirada. No acepta todavía eventos vivos ni calendarios abiertos.

El [ejecutor de señales conectado](../Docs/ZoneGo/spawner-signal-execution.v1.md)
añade activación/desactivación de colas, cierre de handler y retirada ordinaria
en un perfil separado. `-WithSpawnerSignals` inyecta fixtures C# por un puente
TCP Linux y observa el resultado en World. Las nueve ramas completas, retirada
protegida y calendarios siguen pendientes; el perfil frío anterior conserva sus gates.

Las [señales de aparición inmediata](../Docs/ZoneGo/immediate-spawner-lab.v1.md)
5/7/8 cubren el déficit sin esperar la cola ni la ventana horaria y transportan el contexto del lote.
`-WithImmediateSignals` contrasta reemplazo, conservación por razón 4 y ambas
identidades de creador contra World. Persistencia, grupos parciales y AI siguen pendientes.

El wrapper está pensado para este checkout de desarrollo: requiere las assemblies
Release existentes de Commons/NLog y las imágenes indicadas por hash. El inventario
es un snapshot del árbol local, incluidos cambios C# pendientes. Si cambia, auditar
el diff y regenerarlo explícitamente con `Scripts/AuditAa10ZoneGoContracts.py`;
no aceptar un cambio de contrato por actualizar hashes sin revisión. El módulo Go
y su Dockerfile se pueden probar por separado con los fixtures ya versionados.

La imagen final usa `scratch`, binario estático y usuario 65532. El smoke test
corre sin red externa, sistema de archivos de sólo lectura, sin capabilities,
con límites de CPU, memoria y procesos. No se publican puertos.

La imagen Go está fijada por digest. Se reutilizó Go 1.25.10 local para el primer
bootstrap; la construcción vigente usa Go 1.27.4, comprobado en la
[lista oficial de versiones](https://go.dev/dl/?mode=json). No se confunde la
versión mínima del módulo con el toolchain efectivo registrado en cada ejecución.

El inspector `cell-inspector` conserva las dos tablas de nombres de 260 bytes
y el framing del octree compilado. Comparte el buffer de celda con un índice
de 12 bytes por nodo; sus payloads no crean objetos ni colliders.
`python Scripts/RunAa10ZoneGoCompiledCellProof.py` verifica una celda original
de 285 nodos, con el [contrato documentado](../Docs/ZoneGo/native-compiled-object-placement.v1.md).

`cgf-binding-inspector` resuelve las referencias Node/Mesh/Physics de un perfil
de un solo Node con matriz identidad. Retiene el CGF completo y comparte sus
streams físicos sin copiarlos. `RunAa10ZoneGoCGFBindingProof.py` coteja tres
assets por ID y rango; no selecciona la rama runtime ni crea colliders.
Véase el [perfil portable](../Docs/ZoneGo/portable-cgf-binding.v1.md).

`placement-inspector` indexa los registros brush/decal admitidos sin copiar sus
payloads. Mantiene referencias y bits archivados; no aplica posiciones mundiales
ni crea colliders. `RunAa10ZoneGoPlacementsProof.py` coteja 181 registros de una
celda original. El [perfil](../Docs/ZoneGo/compiled-placement-records.v1.md)
separa el índice de 8 bytes por registro del buffer de celda compartido.

`physical-catalog` compila un catálogo físico offline con streams deduplicados
y metadatos archivados; cargarlo no requiere los CGF visuales. Conserva el mismo
contrato Node/Slot/Physical del binder. `RunAa10ZoneGoPhysicalCatalogProof.py`
construye desde HEAD y cuatro overlays propios en un tar de módulo sólo en RAM,
coteja los tres modelos completos y mide tres procesos por modo. El
[perfil y las mediciones](../Docs/ZoneGo/physical-model-catalog.v1.md) separan
heap del catálogo de RAM/RSS de una Zone funcional.

`native-terrain-inspector` consulta el perfil explícito de muestras de terreno
con FFE0/low5 y orden float32 documentado. Conserva el buffer u16 y 1876 bytes
de índices, sin grids de alturas expandidos; no sustituye TerrainSurface ni
registra colisión. `RunAa10ZoneGoNativeTerrainProof.py` valida 6400 derivaciones,
los streams completos y consultas CLI en una imagen con fuentes congeladas.
Véase el [alcance](../Docs/ZoneGo/native-terrain-samples.v1.md).

`physical-scene-inspector` enlaza las referencias archivadas de cada brush con
claves exactas del catálogo, compartiendo celda y modelos. Su JSON recorre todos
los nombres y registros e informa los faltantes. `--require-all-brush-models`
conserva ese reporte y termina con error ante huecos; no es readiness de mundo.
`RunAa10ZoneGoPhysicalSceneProof.py` coteja la celda completa sin montar CGF.
Véanse [perfil inicial](../Docs/ZoneGo/physical-scene-coverage.v1.md) y
[catálogo ampliado](../Docs/ZoneGo/physical-scene-expanded-catalog.v1.md).

La ampliación [CAABB raw-node](../Docs/ZoneGo/physical-stream-flags40.v1.md)
conserva el descriptor de 200 bytes en amd64. El catálogo de 13 modelos cubre
84/116 brushes de la celda; los 32 faltantes siguen explícitos.
`python Scripts/RunAa10ZoneGoPhysicalAABBProof.py` prueba el lector y las
imágenes finales de catálogo/escena sobre fuentes congeladas.

Los inspectores `cgf-inspector` y `physical-inspector` leen contenedores CGF
744/745 y el perfil documentado de streams físicos. Comparten buffers privados
inmutables y devuelven valores o copias; no registran colliders en el worker.
`python Scripts/RunAa10ZoneGoCompiledAssetsProof.py` construye las dos imágenes
y coteja seis inputs originales en contenedores sin red ni privilegios.
Véanse [CGF](../Docs/ZoneGo/portable-cgf-container.v1.md) y
[STREAM físico](../Docs/ZoneGo/portable-physical-blob.v1.md) para sus límites.

La hoja numérica interna `IntersectRayTriangleIEEELab` tiene inputs explícitos
de normal y Control10. Su corpus derivado de instrucciones se valida con
`python Scripts/RunAa10ZoneGoRayTriangleProof.py` desde la raíz del repositorio.
Véase el [perfil IEEE](../Docs/ZoneGo/ray-triangle-ieee-lab.v1.md): no conecta
colisión, BVH ni World.

`TriangleNormalIEEELab` calcula la normal de un triángulo desde los índices
remapeados y vértices compartidos, sin retener un array de normales. Su
[perfil y coste local](../Docs/ZoneGo/triangle-normal-ieee-lab.v1.md) se verifican
con `python Scripts/RunAa10ZoneGoTriangleNormalProof.py`.

`ScanMeshRayIEEELab` enumera candidatos en el marco local de una malla,
compartiendo el pack y calculando normales bajo demanda. Presupuesto agotado,
visitor-stop y errores son resultados incompletos explícitos. Véanse el
[contrato y los límites](../Docs/ZoneGo/mesh-ray-ieee-scan-lab.v1.md) y
`python Scripts/RunAa10ZoneGoMeshRayProof.py`; no selecciona contactos de World.

`IntersectBoxRayIEEELab` y `IntersectRayBoxIEEEInOutLab` separan la hoja directa
del wrapper inverso, que modifica el feature incluso en miss. El
[perfil IEEE](../Docs/ZoneGo/ray-box-ieee-lab.v1.md) y la
[prueba con Box64 archivado](../Docs/ZoneGo/ray-box-catalog-proof.v1.md) se
validan con `python Scripts/RunAa10ZoneGoBoxRayProof.py`.

Los [marcos físicos explícitos](../Docs/ZoneGo/physical-frame-ieee-lab.v1.md)
componen poses y proyectan rayos/contactos sin duplicar la escala de entidad.
`ScanFramedMeshRayIEEELab` los conecta al recorrido compartido de mallas, con
[contadores y errores explícitos](../Docs/ZoneGo/framed-mesh-ray-ieee-lab.v1.md).
`python Scripts/RunAa10ZoneGoPhysicalFrameProof.py` prueba ambos componentes;
el marco exterior numérico todavía no es una consulta del WorldServer.

`ExtractBrushPoseIEEELab` deriva una pose numérica de los doce words de una
matriz brush ya desplazada por su celda. La [integración con matrices
archivadas](../Docs/ZoneGo/brush-pose-placement-proof.v1.md) coteja 116 brushes
y tres orígenes de celda, pose, marco y proyecciones en bits. Se reproduce con
`python Scripts/RunAa10ZoneGoBrushPoseProof.py`; la elegibilidad de modelos
y la publicación de colliders mantienen sus gates separados.

El [catálogo V2 de perfiles físicos](../Docs/ZoneGo/portable-profiled-physical-catalog.v2.md)
añade evidencia compacta de ausencia inicial sin retener buffers visuales.
Las tres herramientas de binding, catálogo y escena requieren el flag explícito
`--allow-no-geometry-initial-simple`; sus defaults V1 conservan el rechazo
anterior. [Prueba integrada](../Docs/ZoneGo/profiled-physical-catalog-proof.v1.md):
`python Scripts/RunAa10ZoneGoProfiledCatalogProof.py`.

La [escena geométrica archivada](../Docs/ZoneGo/archived-scene-ray-lab.v1.md)
deriva instancias por demanda y recorre mallas/cajas con presupuestos globales
de registros y hojas, compartiendo el catálogo. La cobertura pendiente impide
declarar completo un rayo sin candidatos. Se reproduce con
`python Scripts/RunAa10ZoneGoArchivedSceneProof.py`; permanece fuera del World
y de la admisión física runtime.

La [malla física externa compacta](../Docs/ZoneGo/portable-external-physical-mesh.v1.md)
se consulta mediante el mismo kernel que las mallas embebidas, preservando
triangleMap, vertexMap, materiales y compacción por vista. La
[prueba integrada](../Docs/ZoneGo/external-mesh-ray-ieee-lab.v1.md) se reproduce
con `python Scripts/RunAa10ZoneGoExternalMeshProof.py`. La importación offline
no amplía por sí sola el binding de Node ni la cobertura de la escena.

El [consumidor compacto de modelos](../Docs/ZoneGo/compact-model-loaders-lab.v1.md)
carga proofs Node y geometría externa sin montar CGFs. El payload conserva
provenance explícita; la unión al catálogo ampliado mantiene un paso separado.
`python Scripts/RunAa10ZoneGoCompactModelProof.py` prueba productor y consumidor
en procesos Linux distintos.

El [catálogo y escena V3](../Docs/ZoneGo/archived-physical-catalog-v3-lab.v1.md)
unen esa evidencia al V2 sin cambios y comparten22modelos en434.033B. La escena
conserva89brushes con datos,23ausencias condicionales y4referencias compuestas
pendientes; verifica89frames y32.379hojas sin CGFs en el consumidor.
`python Scripts/RunAa10ZoneGoArchivedCatalogV3Proof.py` reproduce la integración.
La geometría externa sigue en estado PostRenderUnknown; no habilita colisión
World ni demuestra ahorro RSS de una Zone funcional.

La [extensión compuesta](../Docs/ZoneGo/compiled-compound-scene-lab.v1.md) añade
partes explícitas a V3 mediante opt-in:23modelos,93referencias con datos y23
ausencias condicionales resuelven la celda de prueba. Sus93frames y7consultas
independientes pasan sin CGF en runtime; la raíz vacía no oculta el Box del hijo.
`python Scripts/RunAa10ZoneGoCompiledCompoundProof.py` reproduce el pase.
El [inventario mundial](../Docs/ZoneGo/open-world-geometry-inventory.v1.md) fija
fuentes y prioridades; los segmentos de placements aún opacos impiden extender
esa cobertura a todo main_world. La [frontera de aggro](../Docs/ZoneGo/aggro-command-frontier.v1.md)
separa cuerpos recibidos de la aplicación AI todavía pendiente.

Las [referencias de vegetación](../Docs/ZoneGo/compiled-vegetation-references.v1.md)
añaden un lector opt-in de placements tipo2. Sus índices globales no se resuelven
con las tablas locales del cell. `RunAa10ZoneGoVegetationProof.py` contrasta dos
celdas originales completas con Python, sin guardar sus payloads en disco.
El [censo ampliado de main](../Docs/ZoneGo/open-world-vegetation-inventory.v1.md)
reconoce102708referencias type2 y113celdas adicionales completas, sin equiparar
ese framing con geometría física resuelta.
El [archivo de primitivas raw](../Docs/ZoneGo/archived-raw-primitives.v1.md)
conserva los kinds4/5 y los comparte desde V3, manteniendo pendiente su etapa
runtime. `python Scripts/RunAa10ZoneGoSimplePrimitivesProof.py` prueba productor,
consumidor sin CGFs y consultas con cobertura incompleta explícita. Ninguna de
estas extensiones habilita colisión World ni demuestra ahorro funcional de RAM.

Las [referencias water/road](../Docs/ZoneGo/compiled-water-road-references.v1.md)
añaden otro opt-in con puntos de longitud variable, compartidos desde la celda.
El [censo ampliado](../Docs/ZoneGo/open-world-water-road-inventory.v1.md) deja
1.175 de 1.225 celdas con framing completo; no equivale a geometría admitida.
`python Scripts/RunAa10ZoneGoWorldReferencesProof.py` reproduce el build y la
integración sin CGFs en el consumidor. La
[aritmética escalar de aggro](../Docs/ZoneGo/aggro-component-transfer-lab.v1.md)
tiene un perfil RNE puro y probado; todavía no aplica una tabla ni eventos AI.
La [fuente XML de vegetación](../Docs/ZoneGo/vegetation-global-group-source.v1.md)
está identificada; el binding de sus IDs con el vector nativo sigue pendiente.

El [lector Voxel/Cloud](../Docs/ZoneGo/compiled-voxel-cloud-references.v1.md)
añade vistas de cuerpo e iteradores de bloques que comparten el propietario.
El [inventario archivado de main](../Docs/ZoneGo/open-world-voxel-archive-inventory.v1.md)
ya pasa Python→Go en1.225/1.225celdas con370.906registros bajo SkipArchiveV5.
`python Scripts/RunAa10ZoneGoVoxelCloudIntegrationProof.py` reproduce la
integración de49pruebas; `RunAa10ZoneGoVoxelCloudProof.py` contrasta las fuentes.
EOF completo no habilita el cargador voxel activo, colisión World ni AI.

El [perfil físico voxel compacto](../Docs/ZoneGo/voxel-physical-archive-lab.v1.md)
añade un lector separado para rawflags0x100040 y una pose de carga fresca con
traslado de celda aplicado una sola vez. El
[decoder de bloques](../Docs/ZoneGo/voxel-compiled-cgf-lab.v1.md) verifica el
stream zlib y su CGF; el
[importador](../Docs/ZoneGo/voxel-physical-mesh-lab.v1.md) conserva únicamente
el stream físico elegido, con provenance por valor y sin retener el CGF visual.
El [adaptador de matriz Physics](../Docs/ZoneGo/physics-matrix-pose-ieee-lab.v1.md)
tiene contrato numérico propio. Leer geometría y consultar contactos en
laboratorio no decide superficies, admisión nativa ni disponibilidad de World.
La [prueba original completa](../Docs/ZoneGo/voxel-physical-dataset-proof.v1.md)
contrasta419bloques y238poses; el suplemento comprueba nueve rayos sobre tres
mallas originales representativas. El propietario físico no retiene el CGF
visual que se utilizó para compilarlo.

El [catálogo voxel compartido](../Docs/ZoneGo/voxel-physical-catalog-lab.v1.md)
guarda una copia de cada stream físico y un descriptor fijo por stream.
Varias vistas de un mismo catálogo reutilizan esos descriptores. La
[prueba de consumidor compacto](../Docs/ZoneGo/voxel-physical-catalog-proof.v1.md)
lee419referencias/238streams sin montar Pak, celdas ni CGF. El pack mide7512995B;
sus47600B de índice son una cuenta de descriptores, no la RAM de una Zone.
Los [nombres archivados y la resolución de materiales](../Docs/ZoneGo/voxel-material-resolution.v1.md)
mantienen separados los datos raw, los matches nominales y los SurfaceID de World.

El [índice compartido de rayos IEEE](../Docs/ZoneGo/mesh-ray-index-ieee-lab.v1.md)
acelera el escáner LAB conservando orden, errores y presupuesto lógico. El
caller decide su uso y comparte un índice por stream: los 238 streams del
corpus requieren 4925920B adicionales nominales. El benchmark local de nueve
consultas tarda 3,14–3,23ms frente a 3,45–3,47ms exhaustivos; no mide una Zone
ni activa colliders. La integración con actores pasa 93 pruebas focales,
incluidas las 120 consultas independientes y nueve del pack original.

El [codec Player](../Docs/ZoneGo/player-presence-stat-context.v1.md) consume el
cuerpo Character completo de WZ0007 antes de devolver datos. Rechaza las
variantes no admitidas; no crea un NPC ficticio para representar al jugador.
Once snapshots sintéticos del writer C# actual quedan versionados para que la
prueba se ejecute sin un montaje opcional. La admisión de actores se valida
en el puente Go de sesión/lease y su confirmación; el codec por sí solo no habilita
Registry, aggro, ZoneLoaded ni disponibilidad de juego.

El [puente de actores privado](../Docs/ZoneGo/go-actor-session-lab.v1.md)
ya dispone de emisor C# y receptor Go con pendientes, leases y receipts.
Su [prueba TCP real](../Docs/ZoneGo/go-actor-bridge-proof.v1.md) valida cuatro
sesiones y 227 comprobaciones, conservando separados Player y el pool NPC.
La integración del módulo pasa 87 pruebas focales y vet. Estos componentes
siguen sin hooks de productores ni routing World habilitados.

El [adaptador de conexión Go](../Docs/ZoneGo/go-actor-peer-lab.v1.md) y el
[arranque desde zoneworker](../Docs/ZoneGo/go-actor-worker-config-lab.v1.md)
ya ejecutan este contrato sobre TCP con plazos y limpieza del owner. El
frontend C# privado usa Commons.Server/Session reales, un directorio separado
y asignación por conexión concreta, Zone e instancia. La prueba conjunta usa
el CLI Go de producción como cliente y valida presencia Player/NPC y getters
World en dos instancias. La integración Go pasa 105 pruebas focales y vet;
World completo compila con las tres clases nuevas. El listener sigue sin
hook en Program: su aceptación es de laboratorio.

El perfil optativo [World Direct V2](../Docs/ZoneGo/go-world-direct-peer-lab.v1.md)
añade una tabla de amenaza ligada a vidas Player/NPC y una cola C# acotada.
Cada operación requiere getters World frescos; el resultado confirma la
mutación en Go y se publica en una vista C# de diagnóstico. Replay, retirada
y cierre conservan la identidad de las vidas y purgan sus relaciones. La
integración Go pasa 129 pruebas focales y vet, con 78 fuzzers registrados;
el frontend conserva 161 comprobaciones V2 y 192 de compatibilidad V1. El
[productor desde AggroEffect original](../Docs/ZoneGo/world-direct-world-producer-lab.v1.md)
pasa 63 comprobaciones con World/Game completos: 28 llamadas al efecto original,
cinco Direct aplicados y dos procesos Go negativos. Todavía no actualiza el mirror de crédito de World ni habilita AI,
daño/heal, ZoneLoaded o una sustitución funcional de las Zones.

El nuevo [perfil H3 de hechos World](../Docs/ZoneGo/world-threat-authority.v1.md)
conserva el cálculo y los efectos síncronos en Game y replica en Go los componentes
absolutos Damage/Heal/Direct. Evita recalcular factores o esperar un ACK para la
muerte y el crédito. La integración Go pasa 144 pruebas focales y vet, con 80
fuzzers registrados. El [puente World](../Docs/ZoneGo/go-world-threat-facts-world-bridge-lab.v1.md)
dispone de evidencia con Units y AggroEffect originales, muerte con ACK retenido,
replay y reutilización de vidas. Una prueba posterior de recuperación corta TCP,
conserva los efectos locales y publica un baseline en otro epoch. Las API con
lease impiden que el bridge antiguo consuma o detenga el stream nuevo.
El frontend conserva sólo metadata de confirmación; no añade otra tabla C# de
filas. Es aceptación de laboratorio: faltan AI, operación prolongada, routing
productivo y medición del coste total con Zones funcionalmente equivalentes.

## Almacenamiento y límites de alcance

El perfil [de observaciones H4](../Docs/ZoneGo/actor-observation-lab.v1.md) actualiza
por vida y revisión la pose World, escala, HP/MP crudos y flags de estado; UPDATE
de getters y el snapshot inicial ya no se confunden con esas muestras. Conserva
los facts H3 y no aplica valores de vuelta a Game desde un ACK. La integración
Go pasa 154 pruebas focales y vet, con 81 fuzzers registrados. El
[recorrido C#/Game/TCP](../Docs/ZoneGo/go-actor-observation-frontend-lab.v1.md)
incluye 155 checks controlados y 24 con el CLI Go de producción. La captura Game
elimina 536 B temporales por llamada en el A/B local; esto no mide ahorro de una
Zone funcional. Frecuencia, vigencia de muestras, percepción y AI siguen abiertas.

El [resumen de actores constante](../Docs/ZoneGo/actor-summary-constant-lab.v1.md)
evita recorrer la población para contar Player/NPC/observados. El receptor omite
eventos y copias diagnósticas cuando no hay observer, conservando validación,
ACK y limpieza. En el microbenchmark de 10.000 vidas sintéticas, Summary pasa
de 197.865 a 5,014 ns/op; ambas versiones asignan 0 B/op. Es coste del getter,
no rendimiento de una Zone. La integración del incremento 64 pasa 159 pruebas focales y
vet; mantiene 81 fuzzers registrados sin repetir campañas anteriores.
El [replay TCP actual](../Docs/ZoneGo/actor-observation-replay-lab.v1.md)
reproduce los bytes C# archivados del incremento 63 contra el ELF Go nuevo:
16 respuestas exactas y 19 eventos completos iguales. Reutiliza la evidencia
del tramo C#/Game que no cambió; no vuelve a ejecutar sus 179 comprobaciones.

El [pool privado reutilizable de NPC](../Docs/ZoneGo/reusable-npc-slots-lab.v1.md)
permite nuevas vidas sobre slots autorizados tras RETIRE, sin duplicar el
snapshot NPC en otro Registry. Es una política H4 explícita; el modo anterior
conserva su configuración. La integración Go del incremento 65 pasa 164 focales y vet,
con 81 fuzzers registrados. Los 16 B de estado mutable por slot y los 472 B del
view amd64 son cuentas locales; no representan el coste total de una Zone.

El [ciclo de vida del puente](../Docs/ZoneGo/go-actor-bridge-lifecycle-lab.v1.md)
separa ReplicaOnly de WorldLifeEnded. La limpieza de Game corre en el scheduler
antes de devolver el Task de transporte; los ACK no ejecutan muerte ni crédito.
La [prueba conjunta](../Docs/ZoneGo/actor-bridge-lifecycle-proof-lab.v1.md)
verifica NPC y Player, World.AddObject/Delete originales, IDs reutilizados,
ACK retenidos, reentrancia, cuarentena y reparación. Las referencias retiradas
se recolectan manteniendo el puente, sus supervivientes y Tasks completados.
Son 55 comprobaciones de autoridad adaptada, 14 de recuperación y 230 del nuevo
ciclo de vida y fallos. El checker independiente correlaciona 356 frames con
189 eventos del Go actual, incluyendo 20 admisiones y 20 retiradas.

La [continuación de elegibilidad nativa](../Docs/ZoneGo/native-target-eligibility-spatial.v1.md)
documenta fórmulas y caminos de muerte/resurrección del original sin asumir
equivalencia con flags H4 o distancia/LOS. La cohorte combinada tiene owner único;
AI, integración de todos los perfiles de población, resto de acciones, routing
productivo y coste de una Zone funcional siguen pendientes.

- Contexto Docker: sólo este módulo; nunca el cliente, bases retail o runtime.
- Caché Go y resultados: `E:/AAEmu/rama_10/artifacts/zonego`, una ubicación reutilizada.
- Logs y manifiesto `latest` se reemplazan; no se acumulan snapshots completos.
- BuildKit reutiliza una caché de compilador propia del módulo; queda fuera de
  las imágenes finales y evita repetirla en cada capa de cambios de fuente.
- El exportador enlaza unos pocos fuentes y assemblies existentes. Sus salidas
  pequeñas quedan fuera del repo; sólo los fixtures sintéticos pequeños se versionan.
- Los contenedores de prueba usan `--rm`. No se ejecuta limpieza global de Docker
  ni se borran imágenes o volúmenes de otros proyectos.
- Bootstrap probado no completa F0/F1: quedan capturas nativas, coordenadas,
  geometría integrada, entidades y capacidades de simulación verificadas.

El perfil rechaza mensajes desconocidos y limita la memoria de sus colecciones.
Los movimientos World-owned recibidos antes de `ZoneLoaded` se decodifican y
retienen como poses pendientes; todavía no crean objetos ni colisiones.
El stack de laboratorio tiene base nueva propia, red interna y ningún puerto
publicado. No puede sustituir al motor nativo ni anunciar disponibilidad de juego.

La lista persistente conserva orden y ownership, libera su índice al terminar
y distingue el NPC guardado del descriptor del spawner. La restauración de
actores tiene un perfil de laboratorio separado; véase
[identidad, evidencia y pruebas](../Docs/ZoneGo/persistent-spawner-identity.v1.md).

`world-persistent-bootstrap-lab-v1` comparte una definición mínima del mundo y
valida su modo dedicado y pertenencia de Zone antes de conectar. El pase real
de Hadir contrasta 172 filas completas con un lector TCP independiente; todavía
no restaura actores. Se incluye con `Test-Aa10ZoneGo.ps1 -WithPersistentBootstrap`.

`world-persistent-lifecycle-lab-v1` aplica esa lista una sola vez en la fase
vacante de arranque. Restaura el miembro NPC guardado, comparte el lifecycle de
leases/slots y deja suspendida la población ordinaria. Requiere catálogo,
bindings de control, placements, definición del mundo y retirada acotada.
`Test-Aa10ZoneGo.ps1 -WithPersistentLifecycle` prueba la reentrada en dos copias
reales de Hadir, desconexión abrupta, identidad, aislamiento y baja explícita.
El auxiliar de copias sólo se habilita con `AAEMU_ZONEGO_LAB_INSTANCES=1` en el
World privado: máximo dos, sin jugadores/peers durante cambios de lifecycle,
sin SpawnAll/ZoneHost y sin poder borrar instancias ajenas. No habilita
ZoneLoaded, AI, colisión, persistencia en base de datos ni el evento 3 arbitrario.
