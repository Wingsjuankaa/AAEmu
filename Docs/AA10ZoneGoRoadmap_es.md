# Zones en Go: arquitectura y plan de sustitución

Fecha: 2026-12-05, America/Santiago. Estado: **dirección aprobada; desarrollo experimental en curso, sin sustitución funcional desplegada**.
Repositorio: `Wingsjuankaa/AAEmu`, rama `rama_10`; padre de referencia: `AAEmu/AAEmu:client_version/zone-10.0.2_r575`.

## 1. Decisión y objetivo

Reconstruiremos la simulación de Zones como un servicio Go portable a Linux y Docker, manteniendo World/Game en C# y la compatibilidad con el cliente AA10. El objetivo es alojar **todo el mundo abierto soportado simultáneamente**, con un coste razonable para una primera alpha técnica de pocos jugadores. Apagar mapas vacíos no será el mecanismo principal de ahorro.

**Mandato del usuario:** podemos rediseñar el funcionamiento cuando encontremos una solución mejor. No se requiere traducir las DLL ni copiar su organización, algoritmos, estructuras de datos o defectos. Conservaremos los contratos necesarios y el comportamiento de juego deseado; cualquier cambio visible de reglas tendrá una decisión y una prueba explícitas. Una optimización interna equivalente puede avanzar sin otra aprobación de arquitectura.

### Prioridad funcional vigente — decisión del usuario, 2026-12-07

El objetivo completo anterior se conserva. La siguiente prioridad es cerrar una escena mínima integrada sobre geometría real: **un NPC, un jugador y un obstáculo; detección, persecución sin atravesar el obstáculo, ataque con autoridad World/Game y retorno**. El recorrido debe mantener identidad por vida, estado coherente y limpieza tras retirada o desconexión. Sus pasos pueden aceptarse por separado, pero las piezas aisladas no sustituyen la demostración conjunta.

Antes de abrir cada tarea, declarar qué paso del recorrido desbloquea, cuál es el bloqueo concreto, qué evidencia falta y qué prueba permitirá cerrarlo. Si la geometría impide avanzar, acotar la investigación a esa consulta, asset o contrato de la escena; no sustituirla por una recta, colisión ficticia o datos inventados para aparentar éxito. El paralelismo debe resolver bloqueos independientes de este mismo recorrido.

Posponer optimizaciones sin un problema medido que impida el hito, generalizaciones, nuevas variantes de laboratorio y compatibilidad entre protocolos experimentales que no tengan un consumidor necesario para él. Justificar expresamente cualquier excepción. Reutilizar pruebas, herramientas y evidencia actuales; repetir o ampliar verificaciones cuando cambien sus fuentes, fallen o exista un riesgo concreto pendiente. Conservar los controles esenciales de protocolo externo, autoridad única, identidad, memoria, persistencia y regresiones afectadas.

Al cerrar cada incremento, informar qué comportamiento del recorrido ya funciona, qué bloqueo sigue abierto y cuál es la siguiente acción concreta para resolverlo. Medir avance por comportamientos integrados y validados; conteos de tests, documentos, hashes o microbenchmarks son evidencia auxiliar. No reducir el alcance final, declarar readiness ni operar Zones de jugadores por esta priorización. Esta decisión debe permanecer en el objetivo activo y en los checkpoints de continuidad hasta aceptar el recorrido; después se amplía conforme al roadmap.

**Recorrido mínimo verificado, 2026-12-07:** en el mismo laboratorio Docker, el
guardia8172 detecta al Character, persigue por geometría original, usa Basic2
en World/Game, observa HP1000→0 y regresa tras retirar la réplica del jugador.
Se preservan las vidas y se verifica el cierre. La aceptación queda acotada a
esta cohorte: ver los incrementos69–70 en [continuidad](ZoneGo/PROGRESS.md).
El70 protege el routing legacy del scope Go y conserva el recorrido. Basic2
actual aplica inline en World/Game; no acredita cancelación de efectos diferidos.
Siguen abiertos la ejecución de relays productivos, el ingreso y la medición
funcional equivalente de RAM. El incremento71 comprueba movimiento del Player por su paquete original,
nueva observación en Go, persecución actualizada, ataque y regreso. La rama CS
es local en el laboratorio. El72 conecta un gate real desde construcción de World
a Decode, tick completo y acciones Go, y repite el recorrido con contención y
regeneración originales. El73 verifica cierre con una acción Go retenida y un
Decode CS esperando, y un fallo de limpieza seguido de la reparación real:
conserva referencias durante el fallo y libera el NPC una sola vez al completar.
Reutiliza el recorrido72, sin repetirlo ni cambiar producción. El74 añade selección
explícita a la factory real y verifica MainWorld0 protegido y legacy, con sus
regiones/managers originales y persistencia vacía aislada. No habilita el arranque
Go. El75 conecta ese Main0 al único owner179 y a los transportes reales del
recorrido: CS/tick/Go con exclusión, persecución, daño original, retiro y regreso.
Corrige la prohibición contradictoria de runtime0 en la configuración Go.
El76 conecta `World:SerializeMainWorldMutations` (false por defecto) al método
real CreateStaticInstances y comprueba su selección y rechazo de cambios en
caliente. El recorrido Main0 recibe sus53 movimientos por el parser Game
original, con frames fragmentados y conexión canónica registrada, conservando
persecución, daño y regreso. Reutiliza Go237 y el mismo laboratorio.
Siguen pendientes Program/orden de listeners, socket Game con autenticación y
logout, otros productores y handoff. El parser usa un jugador provisionado en
la prueba; no acredita un login ni el arranque productivo completo.
El77 conecta una lease por sesión Game al backend: prepara antes de Spawn,
admite después de su registro y espera retirada antes del logout original.
El recorrido usa GameNetwork/Commons.Session por TCP real, y verifica guardado
SQL, token, índices y cierre. Conserva el temporizador y cargador reales de
inventario, con persistencia aislada. El Character sigue provisionado por la
prueba: no se acredita autenticación, CSNotify completo ni Program/GameService.
Las reservas activas o fallidas impiden desmontar el registro; no hay reparación
automática ni liberación por WeakReference/RAM demostradas.
El78 extrae la composición al host productivo: listeners privados, worker Go
persistente, Registry/owner, factory y captura. El mismo recorrido Main0 pasa
con TCP/SQL originales, cancelación de startup, Stop rechazado con una lease y
cierre SIGTERM/exit0 tras EOF y regreso. La cola TX se acota por datos pendientes
en vez de bytes históricos sólo en el modo persistente. Corrige la carrera entre
el evento Go de nacimiento y su publicación World, conservando las guardas.
Program/GameService sólo se compilaron y revisaron: su arranque completo y login,
el modo mixto Native/Go y la comparación funcional de RAM siguen abiertos.
El79 ejecuta World.Program/Game.Program/GameService con loaders originales,
SQLite completa y PAK RO, SQL nuevo y configuración Main0 acotada. Comprueba
ApplicationStarted, NPC/H4 y listeners, SIGTERM y cierre de host/worker/hooks.
Reutiliza ese App21 al repetir la escena, sin atribuirlo a la nueva ejecución.
Corrige falsos éxitos de startup y bind fallido; la cadencia del estímulo CS
incluye el roundtrip TCP y conserva sus límites. Quedan12housing en el World
dispuesto, dominios con exclusiones de datos y sin prueba de liberación RAM.
Siguen pendientes Character.Load/entrada/salida completas, auth/login y la
comparación funcional de memoria. No declara readiness ni opera Zones de jugadores.
El80 completa Create/Save/LoadAccount/Character.Load y4C/4E/51/52/Leave/EOF
con la aplicación original y SQL/TCP reales. El guard de AccountId0 evita crear
cuentas anónimas; las positivas actualizan su fecha original. Se comprueban tails,
identidad por vida, diez segundos de salida, persistencia y shutdown unidos.
La preautenticación es un fixture explícito, sin login/RSA ni nueva prueba de
combate/RAM. Sigue unir ese Character al recorrido con obstáculo ya aceptado;
se conservan los20 estados y el alcance global de migración.
El81 une el Character original al recorrido con obstáculo dentro del Program
real: entrada/CS, persecución, Basic original tras protección20s, daño/SQL/EOF y
regreso del mismo NPC a1,976m, con identidad y autoridad conservadas. Corrige dos
supuestos de integración (handoff antes de ObjId y OriginFaction opcional de
arena), sin inventar facciones ni quitar inmunidad. La aceptación es de cohorte;
continúan el coste funcional equivalente, escala, login, otros writers/handoff
y capacidades restantes. No hay ahorro de RAM ni migración global aceptados.
El82 repite tres veces la aplicación y el recorrido con métricas Linux ligadas a
fase/identidad: PSS activo Game/World2032,683MiB y Go45,203MiB como mediana de tres
medianas; MySQL168,850MiB separado. Es coste absoluto con instrumentación, sin
baseline Native equivalente ni proyección multizone. El host concentra el coste
medido; sigue identificar retención/carga global y reducirla preservando la escena.
La medición reutiliza el runner y no añade infraestructura ni fase previa.
El83 acota la lectura RO del PAK: elimina el buffer raw retenido256MiB y usa
128KiB temporales, conservando índice/assets/API y tres recorridos completos.
No demuestra ahorro residente total: PSS activo .NET mediano2085,489MiB frente
2032,683 del82, con rangos solapados. Sigue atribuir heap/reservas/memoria nativa
frente a PSS sin forzar GC; no se elimina contenido ni se extrapolan Zones.
El84 añade esa observación no forzada y corrige el cierre de dos transforms AES.
Mantiene bytes/API/recorrido; no demuestra ahorro PSS (comparación individual
2090,580→2143,402MiB). La estimación administrada≈1,4GiB orienta el análisis sin
atribuir objetos vivos ni nativo. Sigue ampliar el controlador único a varias
vidas activas compartiendo datos/workspace, con fuentes y geometría originales.
El objetivo global permanece activo.

La elección de Go está tomada. El ahorro todavía es una hipótesis: vendrá de compartir datos, reducir duplicaciones y representar/simular el estado con menos coste. Docker aporta distribución y límites de recursos; no reduce por sí solo la memoria de una simulación.

**Antecedente de ejecución paralela, 2026-12-06 (sustituido el2026-12-08 por un principal y como máximo un auxiliar puntual, según la política vigente enlazada):** se autorizó avanzar con un coordinador y hasta tres agentes auxiliares en tareas independientes de investigación nativa, datos/geometría y pruebas. Repartir propiedad de archivos y herramientas con estado; serializar las dependencias, la integración, el despliegue y la publicación. Respetar los presupuestos de RAM/CPU/disco y las fuentes originales. Comparar el avance con una línea base explícita y entregar la revisión solicitada tras una hora; el paralelismo no reduce los criterios de aceptación ni el alcance del objetivo. Véase [coordinación de la ejecución autónoma](ZoneGo/parallel-execution.v1.md).

Este documento autoriza la dirección del desarrollo, no declara Go desplegado ni sustituye la aceptación de cada fase. No se cambian servicios, DLL, puertos ni datos del entorno actual durante esta planificación.

## 2. Lo que sabemos y lo que falta demostrar

| Evidencia actual | Implicación para el plan |
|---|---|
| El bootstrap Rust carga `xlcommon` y `x2game-dev_dedicate`; no disponemos del motor completo en fuente | Es una reconstrucción con pruebas de contratos, no una conversión mecánica Rust/C# → Go |
| World/Game calcula valores de skills; la Zone nativa controla AI, movimiento y aggro | Mantener una sola autoridad de combate y economía en C#; portar la simulación espacial y sus contratos |
| Una Zone 179 normal con 511 unidades comprometía aproximadamente 1.319 MiB privados y residía en unos 136–149 MiB después de cargar | Separar compromiso, memoria residente, pico de arranque y carga real; no confundir compromiso con RAM física |
| El catálogo nativo informa millones de descriptores y enlaces antes de cargar el mapa | Investigar y eliminar la repetición de catálogos por partición; no atribuirle todo el heap sin medición |
| Los ensayos de allocator/heap/configuración no dieron una reducción física útil | No basar el proyecto en ajustar el allocator del proceso retail |
| Inventario inicial: 133 constantes WZ y 44 ZW; la auditoría ampliada encuentra otros 9 ZW literales de combate, 53 ZW en total | Inventariar registro, dispatch, consumidores y evidencia de cada mensaje: contar constantes o casos no demuestra cobertura |
| El manifiesto de mundo abierto aún no está cerrado | Las proyecciones de 94/164 Zones no equivalen a un despliegue completo validado |

Fuentes: [investigación de arquitectura](AA10ZoneArchitectureResearch20261205_es.md), [experimentos de memoria](AA10ZoneMemoryExperiments20261205_es.md), [inventario de protocolo con hashes](ZoneGo/source-inventory-20261205.json).

No tenemos todavía una cifra defendible de RAM final, capacidad de jugadores ni plazo de sustitución completa. El servidor de 92 GB considerado por el usuario será un candidato de despliegue, no una capacidad garantizada sin conocer CPU, disco y resultados de carga.

## 3. Arquitectura propuesta

```mermaid
flowchart LR
    C[Cliente AA10] --> W[World / Game C#]
    W --> N[Zones nativas durante la transición]
    W --> G[Worker Go: varias Zones lógicas]
    A[Compilador offline de datos y geometría] --> D[Paquetes versionados e inmutables]
    D --> G
    G --> Z1[Estado mutable Zone A]
    G --> Z2[Estado mutable Zone B]
    G --> Z3[Estado mutable de instancia]
    CC[Control Center] --> O[Control de ciclo de vida]
    O --> G
    O --> N
```

### Unidad de despliegue y memoria compartida

- Un worker Go aloja varias Zones lógicas. Comparte una copia de los catálogos inmutables que necesiten; cada Zone conserva su estado mutable y sus colas.
- Agrupar por presupuesto de memoria, CPU y riesgo de fallo, no asumir un único proceso gigante ni un contenedor por mapa. El número de workers se determina con la curva de escalado y el aislamiento requerido.
- Los heaps no se comparten entre contenedores. Levantar muchos contenedores con el catálogo completo repetiría el problema. Los archivos mapeados podrían compartir páginas inmutables en Linux si una medición lo justifica; no se presupone ese beneficio.
- Geometría base compartida por plantilla y tiles con presupuesto explícito. Las copias de una mazmorra no deben duplicar todos los datos de su plantilla.
- Mantener cargado el mundo abierto del manifiesto. En instancias privadas sí puede aplicarse creación y retirada según demanda, con políticas independientes.

### Compatibilidad inicial

Cada Zone lógica abre su propia sesión TCP WZ/ZW existente hacia World. Un worker puede tener varias sesiones; así evitamos introducir primero un protocolo multiplexado nuevo. El cliente continúa comunicándose con World mediante CS/SC.

El framing observado es `[u16 longitud][u16 opcode][cuerpo]`, con longitud que incluye opcode y cuerpo. Antes de escribir el codec se fijarán endianness, anchuras, signos, límites, fragmentación y coordenadas mediante fixtures. No extrapolar coordenadas de spawners a movimientos: [ZoneCoordBoundary](../AAEmu.Game/Core/Managers/World/ZoneCoordBoundary.cs) distingue estas rutas.

No se usará un segundo peer de la misma Zone en el World activo como prueba en sombra: el registro actual puede reemplazar la sesión indexada. La comparación se hará mediante replay o Worlds aislados hasta disponer de control de propiedad.

### Autoridad y protección frente a duplicados

| Dominio | Autoridad prevista | Obligación de integración |
|---|---|---|
| Personajes, inventario, economía, persistencia, housing | World/Game C# | Go no escribe saldos ni objetos directamente |
| Valores de skills, efectos, componentes numéricos de amenaza y crédito | World/Game C# | Cálculo y efectos síncronos una vez; publica estado confirmado con vidas/revisiones |
| AI, rutas, tabla operativa de amenaza, selección de target y movimiento | Go para la Zone asignada | Consume componentes confirmados sin recalcularlos; orden, IDs y eventos compatibles |
| Colisión, navegación y consultas de espacio | Go o biblioteca portable validada | Cobertura de terreno, objetos dinámicos y física necesaria |
| Timeline de cast, controllers, vehículos y cambios de Zone | Contrato coordinado | Una autoridad por fase; evitar aplicar efectos o movimientos dos veces |
| Asignación, readiness, drenaje y reinicio | Control de ciclo de vida + World | Propiedad única y recuperación definida |

La clave de asignación incluirá mundo/canal, Zone, instancia, backend, worker y generación. La semántica exacta de esos identificadores se cerrará en F0. World rechazará mensajes de propietarios antiguos antes de habilitar coexistencia para una misma clave. El `ZoneConnectionRegistry` actual no sustituye este control.

**Decisión de autoridad, 2026-12-07:** la revisión del recorrido real de muerte
mostró que esperar el ACK de un cálculo de amenaza remoto alteraría el orden de
HP triggers, eventos Dungeon, contribuciones, loot y el tail de DamageEffect.
World conservará los componentes y el crédito síncronos que ya consume. Go
recibirá snapshots absolutos y revisionados para su tabla operativa y AI, sin
repetir factores ni bloquear muerte por red. La caída de la réplica invalida su
uso por AI; no revierte ni repite gameplay confirmado en World. El perfil Direct
V2 del incremento61 permanece como evidencia experimental; este diseño requiere
un perfil separado y una validación vertical nueva. Véase
[autoridad de amenaza y réplica operativa](ZoneGo/world-threat-authority.v1.md).

Un fallo no dispara una sustitución nativa automática en mitad del combate. Primero se bloquean nuevos ingresos, se retira al propietario y se recupera según un contrato explícito. La persistencia duradera permanece en World. Reanudar HP, rutas, temporizadores o pasajeros exige snapshots y reglas de recuperación; el canal actual de spawners de instancias no demuestra que eso exista para mundo abierto.

### Diseño interno con libertad de mejora

Propuesta de ubicación futura: `AAEmu.ZoneGo/`, con ejecutables `cmd/zoneworker` y `cmd/zonepack`; paquetes internos para wire, catálogo, geometría, simulación, control y observabilidad. C# conserva sus adaptadores dentro de sus proyectos actuales. No crear un repositorio separado antes de justificarlo.

- Catálogos compactos con IDs, arrays y tablas de cadenas cuando reduzcan coste medido; evitar reproducir millones de objetos enlazados por inercia.
- Estado de cada Zone con propietario claro. Comenzar con procesamiento ordenado de eventos y pasos de simulación; evaluar paralelismo entre Zones antes que escrituras concurrentes dentro de una entidad.
- Colas acotadas, presupuestos por paso, prioridades y métricas de retraso. Evitar una goroutine/ticker por NPC. La frecuencia y tolerancias se fijan por comportamiento observado, no por un número arbitrario.
- Reloj y semillas controlables para replay. Los eventos que cruzan World/Zone necesitan identidad y reglas de repetición; no asumir entrega exactamente una vez porque se use TCP.
- Compilación offline reproducible desde fuentes autorizadas: SQLite, XML, navegación, terreno y colisión. Manifiestos con hashes, versión, procedencia y cobertura; un dato desconocido no se convierte silenciosamente en cero o vacío.
- Cargar dependencias completas del contenido: skills, buffs, summons, transformaciones, quests y objetos creados durante la sesión. Una lista de NPC iniciales no define por sí sola el catálogo necesario.
- No exigir Go puro si una biblioteca portable de navegación/física mejora el resultado. Probar primero la necesidad y el coste de cgo. Quedan fuera como solución final Wine, las DLL retail Windows y un servicio nativo oculto que conserve el mismo coste base.

El GC y `GOMEMLIMIT` se ajustarán con perfiles. El límite de Go es blando y no cubre toda memoria externa al runtime; no equivale al límite del contenedor. Referencias: [guía oficial de GC](https://go.dev/doc/gc-guide), [diagnóstico Go](https://go.dev/doc/diagnostics) y [límites de Docker](https://docs.docker.com/engine/containers/resource_constraints/).

## 4. Laboratorio y preservación de lo existente

Preparar un perfil separado, propuesto `runtime/zonego-aa10` y proyecto Compose `aaemu10-zonego-lab`, con puertos libres verificados, World y base de prueba aislados. No reutilizar a ciegas puertos, procesos ni personajes del entorno actual.

El sandbox 413 existente contiene muchas mecánicas y tiene un bloqueo conocido de carga de comercio; no es una escena mínima. Podremos reutilizar sus assets en un perfil independiente. No corregir ese bloqueo borrando persistencia para conseguir un arranque de Go.

Escenas de aceptación progresivas:

1. Escena vacía para handshake y ciclo de vida, sin declararla sustituto funcional.
2. Contenido fijo reproducible y geometría real: NPC estático, ruta, obstáculo y bordes.
3. Zone 179 como referencia conocida, con población y activación de spawners equivalentes a la captura nativa.
4. Dos Zones vecinas y varias instancias para probar compartición, aislamiento y transferencias.
5. Manifiesto completo de mundo abierto soportado y carga de una alpha pequeña.

Cada asignación tendrá backend `native`, `go-prototype` o `go-accepted` y una matriz de capacidades por perfil. Un heartbeat no significa que la Zone soporte combate o barcos. `ZoneLoaded` sólo se emitirá cuando cumpla la readiness del perfil; World impedirá entrar a escenarios no cubiertos. No apagar globalmente features de física, barcos o mecánicas aceptadas para ocultar huecos del prototipo.

Preservar como regresiones los arreglos propios, incluidos coordenadas, disparo de precisión/rango y desnivel, vivienda, impuestos, comercio y casts de vehículos cuando se toque su frontera. Mantener separados los casos ya aceptados de las hipótesis o pruebas todavía pendientes.

## 5. Fases, entregables y puertas de aceptación

| Fase | Trabajo y resultado revisable | Condición para avanzar |
|---|---|---|
| F0 — Contratos y coste base | Matriz WZ/ZW por consumidor; propiedad de estado; manifiesto de contenido; fixtures y benchmark nativo reproducible | Primer perfil acotado sin contratos críticos desconocidos; métricas y tolerancias fijadas antes de comparar |
| F1 — Conexión portable | Worker Go Linux/Docker, codec, join, carga, heartbeat, desconexión y perfil vacío aislado | Framing y negativos pasan; no hay dependencia de DLL Windows; no anuncia capacidades que no tiene |
| F2 — Datos y varias Zones | Compilador de catálogos, geometría mínima real, spawns/unidades; dos o más Zones en un worker | Primera comparación útil de memoria/CPU con contenido equivalente; se demuestra compartición del catálogo |
| F3 — Simulación básica | Navegación, movimiento, patrulla, aggro, AI y timeline de casts integrado con C# | Escenas de terreno/obstáculos/desnivel y replay pasan; no se duplica autoridad ni cálculo de daño |
| F4 — Mecánicas espaciales | Controllers, alcance/LOS/colisiones, buffs con movimiento, mascotas, doodads, housing, barcos/vehículos/pasajeros | Matriz por dominio y regresiones propias pasan; los dominios no cubiertos siguen fuera de perfiles aceptados |
| F5 — Mundo y operación | Fronteras e instancias, propiedad por generación, drenaje, recuperación, eventos/schedules y Control Center | Cruces nativo↔Go y Go↔Go consistentes; reinicios y fallos sin dos propietarios ni duplicación económica |
| F6 — Escala y alpha | Todas las Zones del manifiesto, carga representativa, soak y canary progresivo | Beneficio de coste demostrado, compatibilidad aceptada y reversión ensayada antes de ampliar |

Las fases delimitan aceptación; algunos trabajos de datos, física y operación podrán adelantarse si desbloquean riesgos. No se promete una fecha de reemplazo total antes de resolver los formatos de geometría, física y contratos desconocidos. El [backlog ejecutable](ZoneGo/backlog.v1.json) fija dependencias de trabajo, no fechas inventadas.

## 6. Cómo mediremos si sirve

### Matriz de medición

Medir 1, 2, 8 y 16 Zones cuando existan perfiles equivalentes, y después todo el manifiesto. Comparar el mismo contenido, número de entidades, activación de spawners, jugadores, rutas y duración. El número de Zones por worker será una variable del experimento.

Registrar versión/hash de datos y binarios, host/CPU/SO, límites, PID/contenedor, pasos de arranque, readiness, calentamiento, carga y reposo. Repetir como mínimo tres ejecuciones de las comparaciones de memoria que decidan arquitectura y conservar dispersión, no sólo el mejor caso.

| Aspecto | Medición |
|---|---|
| Windows, comparación nativa↔Go en el mismo host | Private bytes/commit, working set, pico residente, CPU, tiempo de carga y errores |
| Linux/Docker, destino del worker | RSS/PSS, `memory.current`, pico y eventos de cgroup; CPU, límites, cache de archivos y memoria externa al heap Go |
| Runtime Go | Heap vivo/reservado, allocations, goroutines, GC, perfiles CPU/heap, tiempos y colas por Zone |
| Experiencia y corrección | Retraso de eventos, p95/p99 de simulación, errores de movimiento, resultados de skills, pérdidas/duplicados y desconexiones |
| Coste total | Delta del host completo: World, workers, base, observabilidad y virtualización/WSL si aplica |

El working set de Windows no se compara directamente con `memory.current` de Linux como si fueran la misma métrica. Se hará A/B en Windows cuando sea viable para aislar lenguaje/estructura, y aceptación Linux en el destino real para valorar despliegue. Separar memoria residente, compromiso, cache recuperable y pico. Medir que el ahorro no se traslada a World o a otro servicio.

Modelo a contrastar: `memoria = catálogos compartidos por worker + geometría compartida + estado por Zone/instancia + colas y runtime`. La pendiente al añadir Zones importa tanto como el primer proceso. No extrapolar una escena vacía ni la proyección anterior como prueba de capacidad.

### Objetivos provisionales y decisiones

- **F2:** con al menos dos Zones de contenido real equivalente, objetivo de reducir al menos un 50 % el compromiso privado total atribuible a Zones frente al nativo, sin aumentar su memoria residente ni incumplir las tolerancias de CPU/latencia fijadas en F0. Es una meta, no un resultado conseguido. La corrección y las capacidades deben ser equivalentes dentro del perfil medido.
- **F6:** objetivo de reducir al menos un 50 % la memoria residente atribuible a Zones bajo el escenario de juego acordado, con el mundo soportado completo disponible y sin degradar la experiencia. El presupuesto final en GiB se fija después de medir el coste base y la población representativa; hoy no se promete una cifra.
- Mantener margen de CPU por paso: propuesta inicial p99 de procesamiento ≤70 % del intervalo de simulación de cada clase de tarea. Calibrar frecuencias y tolerancias en F0; no bajar frecuencia de AI para aparentar una mejora sin registrar el efecto visible.
- Soak propuesto: 2 h del prototipo funcional, 8 h del canary y 24 h antes de ampliar la alpha, con memoria estable tras calentamiento y ausencia de crecimiento inexplicado. Esto no demuestra ausencia absoluta de fugas.
- Si una puerta falla, perfilar y corregir antes de ampliar. No relajar objetivos retrospectivamente para declarar éxito; cualquier cambio de meta queda motivado con resultados y coste.

## 7. Pruebas que no pueden faltar

- Wire: fixtures nativos/C#, campos firmados, límites, frames fragmentados/agrupados/truncados, mensajes inválidos y fuzzing. Opcode desconocido que pueda cambiar estado no se ignora silenciosamente para aparentar compatibilidad.
- Estado: IDs reutilizados, referencias retiradas, reloj/orden de eventos, reconexión, propietario antiguo, colas saturadas y desconexión durante una skill.
- Espacio: posiciones de continente/Zone/instancia, bordes, desnivel, obstáculos, LOS, water/sea, navegación y objetos dinámicos. Conservar el caso de disparo de precisión a diferentes distancias como regresión del contrato compartido.
- Juego: spawn/despawn, patrulla/aggro/leash, daño autoritativo C#, muerte/respawn, buffs/controllers, mascotas y vehículos con pasajeros. Ampliar por perfiles hasta cubrir todas las mecánicas necesarias del manifiesto.
- Persistencia: caída/reinicio con personaje, vivienda o interacción económica en curso; ninguna pérdida o duplicación de objetos/saldos. La Zone no inventa una segunda base de autoridad.
- Operación: readiness por capacidad, cierre ordenado, drenaje, fallo de worker con varias Zones, recuperación y reversión con clientes retail.

La comparación nativa sirve para descubrir contratos. Si el comportamiento nativo es defectuoso o indeseado, se registra la divergencia intencional y se prueba la regla elegida; no se replica un bug por obtener un replay idéntico.

## 8. Operación y despliegue gradual

Control Center pasará a consumir un inventario de estado y operaciones del backend de ciclo de vida, en lugar de ser el único dueño de procesos por consola. Compartir identidad y políticas entre mundo abierto y supervisor de instancias. El alcance inicial puede ser local; no introducir un orquestador distribuido complejo sin necesidad medida.

Se contará con arranque escalonado por presupuesto, readiness real, logs estructurados, métricas, señales de apagado y drenaje. El cierre esperará operaciones en curso según contrato y descartará nuevas asignaciones; los límites Docker protegerán el host, pero se fijarán con margen medido para evitar OOM durante cargas.

Orden de adopción: laboratorio aislado → perfil funcional aceptado → una Zone canary → grupo pequeño → todo el manifiesto. Cada ampliación exige resultados guardados. Durante transición conservar el backend nativo y sus artefactos; no eliminarlo por conseguir el primer join.

La reversión inicial será operativa: cerrar ingresos, evacuar/desconectar de forma controlada, persistir en World, parar al propietario y reasignar tras reinicio seguro. La transferencia en caliente sólo se añadirá si existe un contrato de estado y fencing validado. No arrancar dos backends de la misma clave para intentar recuperarla.

## 9. Riesgos y cómo cerrarlos pronto

| Riesgo | Trabajo temprano y criterio de resolución |
|---|---|
| Formatos de colisión/nav/terreno o física incompletos | Spike de geometría real en F2; documentar cobertura y zonas imposibles antes de invertir en AI completa |
| Semántica WZ/ZW parcialmente desconocida | Matriz por opcode/consumidor y fixtures; investigación nativa dirigida sólo donde bloquee un contrato |
| Compartir worker aumenta el impacto de una caída | Presupuesto por Zone, colas acotadas, distribución entre workers y prueba de fallo de grupo |
| Ahorrar RAM empeora CPU/latencia | Perfiles y objetivos conjuntos; medir cache, GC, frecuencia y presión de colas |
| Compartir demasiado crea carreras o estado cruzado | Catálogos inmutables, propiedad mutable por Zone/instancia y negativos de aislamiento |
| Una demo parece completa por tener heartbeat | Capacidades por perfil y puertas de readiness/ingreso en World |
| World/C# domina el coste restante | Medición del host completo y backlog separado de costes C#; no esconder el traslado de memoria |
| Alcance infinito de reconstrucción | Perfil mínimo útil primero, matriz visible de cobertura y releases por grupos de capacidades |

## 10. Primer trabajo y continuidad

**Siguiente unidad: ZG-001, cerrar el contrato del primer perfil y sus pruebas.** Entregar matriz con dirección, campos, unidades/coordenadas, autoridad, orden, productor/consumidor, evidencia y negativos de join → carga → spawns/unidades → movimiento → heartbeat → desconexión. Marcar explícitamente los campos y mensajes todavía desconocidos. Fijar una escena reproducible y su manifiesto; preparar capturas aisladas cuando corresponda.

Después, ZG-002 establece la línea base reproducible; ZG-003/004 implementan codec y worker en laboratorio. No empezar por portar toda la AI ni declarar un presupuesto por Zone sin haber probado datos y geometría compartidos.

El plan inicial se creó con todo el backlog en `planned`. El objetivo autónomo posterior inició ZG-001..004: ver [continuidad y límites del incremento](ZoneGo/PROGRESS.md). Hay fixtures C# y un prototipo de transporte en contenedor; todavía no hay sustituto funcional ni ahorro de memoria demostrado. Cada entrega debe incluir qué capacidad cubre, medición comparable, regresiones y decisión de avanzar/corregir. La implementación de mejoras conserva la política de despliegue vigente, una vez completada y validada dentro del perfil autorizado.

### Referencias locales de implementación

- [WorldIntegration](../AAEmu.Game/WorldIntegration.cs): reparto World/Zone.
- [ZoneConnectionRegistry](../AAEmu.WorldServer/AAEmu.World/Core/Zone/ZoneConnectionRegistry.cs): sesiones y claves actuales.
- [ZoneProtocolHandler](../AAEmu.WorldServer/AAEmu.World/Core/Network/ZoneProtocolHandler.cs): join, heartbeat, carga, desconexión y dispatch.
- [LengthPrefixedFrames](../AAEmu.Commons/Network/LengthPrefixedFrames.cs): framing existente.
- [WzOpcodes](../AAEmu.WorldServer/AAEmu.World/Core/Packets/Wz/WzOpcodes.cs) y [ZwOpcodes](../AAEmu.WorldServer/AAEmu.World/Core/Packets/Zw/ZwOpcodes.cs): inventario inicial de protocolo.
- [WorldTemplate](../AAEmu.Game/Models/Game/World/WorldTemplate.cs): navegación/terreno en C#, útil como evidencia y posible fuente de exportación.
- [Bootstrap ZoneHost](../Tools/AAEmu.ZoneHost/README.md): alcance del fuente disponible.


## Incremento85: dos controladores activos con navegación compartida (2026-12-08)

Aceptado en el App real privado `run-20261208T173459669790Z`: dos guardias
originales8172 (100200/100203), dos Characters canónicos y un único Main0/owner179.
Ambos detectan, persiguen, aplican Basic2 mediante World/Game y regresan≤2m.
El primer EOF conserva la vida/índices y FSM del otro par; después se une el
segundo EOF y el cierre de Main/worker/capturas. El segundo Character ya tiene
HP0 y su guardia puede haber regresado: no se afirma que siga vivo o persiguiendo.

Los controladores guardan home/ruta/fase por referencia de vida completa. Las
respuestas se enrutan a la referencia congelada al emitir, incluso tras ABA;
la retirada elimina sólo esa vida. Los nacimientos correlacionan slot, los14
valores del descriptor, SHA78B y ticket completo antes de publicar World.
Se conserva el default0 del JSON antiguo para los6 metadatos ambient omitidos.

Una sola navegación preparada comparte terreno/modelos, dos bloques originales
061_058/061_059 y un workspace por owner de67296bytes lógicos (2804×24, sin
cabeceras/allocator), sin copiarlo por NPC. Las rutas resultantes sí pertenecen
a cada vida. El segundo spawn cae dentro del AABB conservador de una roca: se
refina exclusivamente row197/physical33/Node35/Mesh34/slot0 con sus1724triángulos
y4frames RNE verificados, todos los materiales y mapas; sus vértices quedan
dentro del AABB original. Los1023otros parts permanecen. Separación XY
conservadora no equivale a cápsula nativa, suelo o colisión dinámica/global.

El verificador existente admite22+14tramos de ruta y sus inversos; repite con
poses H4 iniciales reales y las cadenas de313+57ACK Move aplicados por World
(incluidas paradas), todos separados del conjunto estático configurado. No
sustituye por una recta ni usa el Z del descriptor como altura World.

Go256tests+vet y ELF5f1f026c pasan con fuentes estables. El App Linux compila y
sale0; ambos Characters conservan Create/Save/Load/4C/4E/51/52 originales,
Basic/HP, SQL y EOF. Sólo el primero añade el estímulo53CS anterior. El intento
inicial descubrió que el cliente de prueba omitía el Ping: el watchdog original
30s retiró al segundo Player antes del assert. Se corrige enviando ProxyPing
0x012/nivel2 por el mismo TCP cada10s, con Pong0x013/echo validado, escrituras
serializadas y tarea cancelada/unida antes de EOF. No se toca LastPing, flags
ni relojes directamente. Pasan2+4Ping/Pong reales y aislamiento del otro par.

Mediana PSS activa de este único pase: Go45,297MiB, host compartido2169,057MiB,
MySQL202,304MiB separados; CPU mediana Go0,826% de un núcleo y host10%.
Instrumentación incluida; no es pendiente por NPC, ahorro frente a Native ni
proyección de todas las Zones. Captura512/512unidas,501expiraciones coalescidas
y0timeouts: no se afirma una cadencia nativa50ms. Quedan12housing en la
referencia World dispuesta, con índice mundial vacío; no se atribuye liberaciónGC.

Autor privado: `artifacts/zonego/world-capture-schedule-probe/validation-main0-multi-active-guards-author.json`.
El objetivo global sigue activo, con20tareas y sus estados conservados. El
cohorte mantiene `returned` terminal: falta repetición de encuentros y retirada/
renacimiento de NPC por vida, ampliar mecánicas/población y medir escala.
No hay aceptación de Login/RSA, loot/quests, AI/física global, operación larga
ni despliegue sobre Zones de jugadores. Siguiente trabajo reutiliza estos
componentes para cerrar el ciclo repetido y su identidad; no abre otro harness.


## Incremento86: encuentros repetidos y vida recreada (2026-12-08)

El App privado `run-20261208T180903156815Z` completa dos encuentros con el mismo
NPC original, vida y home: dos Characters canónicos, daño World/Game, retorno≤2m
y rearme con facts conocidos vacíos, Clear exacto y H4/mobility posterior al Stop.
La recreación con A todavía viva se rechaza sin consumir caché; tras retiro exacto
la fábrica reutiliza ID268 con token/generación4, frente a1 de A. El retiro antiguo
no modifica B; su controlador empieza idle con contador0. Todo termina unido.

Autor y límites: `artifacts/zonego/world-capture-schedule-probe/validation-main0-repeated-encounter-author.json`.
Go261+vet, 609tramos ACKWorld auditados y regresiones H5 pasan. No es respawn
automático ni AI/física completa. Falta cerrar una ventana de retiro en caliente:
un ACKMove puede salir antes de RETIRE y una propuesta Go posterior aún de la
vida vieja puede cerrar el owner. Siguiente: retener ese callback en el mismo
control existente, reproducir y corregir rechazo/barrera sin afectar al otro NPC.
El objetivo completo sigue activo y se conservan los20estados del backlog.

## Incremento87: rechazo seguro durante retirada (2026-12-08)

Reproducida y corregida la carrera MoveACK→RETIRE: una nueva propuesta de la
vida exacta en retiro se rechaza sin World write ni cierre del owner/hermano.
Pasan el control H5 con34comprobaciones y sus regresiones, además del App real
de dos encuentros/recreación. Se conserva el binario Go ya validado y no se añade
historial terminal. Evidencia y alcance en [PROGRESS](ZoneGo/PROGRESS.md#incremento87-acción-en-tránsito-durante-la-retirada-2026-12-08)
y [contrato de acciones](ZoneGo/go-zone-actions-contract.v1.md).
Siguiente bloqueo: retirada con target Scene activo, en el mismo recorrido.
La migración completa, operación y ahorro funcional siguen pendientes.

## Incremento88: continuidad tras retirada activa (2026-12-08)

Aceptado A1 completo → A2 con target activo y retiro exacto → B1 contra el mismo
Player vivo, con nueva vida y rechazo del retiro antiguo. No cambió el código
productivo. Véanse [evidencia y límites](ZoneGo/PROGRESS.md#incremento88-retirada-con-target-activo-y-continuidad-del-jugador-2026-12-08).
Siguiente: cerrar el consumer nativo de muerte/cadáver/reposición y conectarlo al
Owner y scheduler existentes. La migración completa y su puerta de coste siguen
abiertas; no se extrapola esta escena al mundo abierto completo.


## Incremento89: muerte y reposición con cadáver independiente (2026-12-08)

El recorrido real acepta muerte original GM por GameTCP, reposición Go a10s
con nueva vida mientras el cadáver reserva su ID, continuidad del jugador y
combate/EOF/retorno de B, y expiración original de A una vez. Se mantiene el
recorrido anterior sin muerte automática. Véanse [evidencia y límites](ZoneGo/PROGRESS.md#incremento89-muerte-real-y-reposición-independiente-del-cadáver-2026-12-08).
No acredita skill letal ordinaria, extensión de loot300s, AI/física completa ni
ahorro funcional. Siguiente riesgo: retirada explícita concurrente con muerte;
la migración global permanece activa, sin otra fase previa ni nuevo harness.


## Incremento90: muerte frente a retirada reservada (2026-12-08)

Corregida la revocación del owner cuando la muerte gana el Worldgate después de
reservar una retirada completa. Se confirma muerte antes del retiro, se limpia
una vez y B automático reutiliza el ID con nueva vida, preservando el jugador.
Pasan muerte natural, Stop y H5 con el mismo código. [Evidencia y alcance](ZoneGo/PROGRESS.md#incremento90-retirada-completa-concurrente-con-muerte-2026-12-08).
Siguiente: conectar también la retirada viva a la publicación automática que el
scheduler Go ya ejecuta. No requiere otro harness ni reabrir evidencia aceptada.
La migración completa y la puerta de coste equivalente siguen pendientes.


## Incremento91: retiro vivo y publicación automática (2026-12-08)

Conectado el retiro vivo al scheduler Go existente: la reserva FULL arma su
publicación antes de Forget y B reaparece a10s con nueva vida, manteniendo al
jugador y la identidad por vida incluso si se reutiliza el ID. [Evidencia y límites](ZoneGo/PROGRESS.md#incremento91-reposición-automática-tras-retiro-vivo-2026-12-08).
Siguiente frontera funcional: quitar la dependencia del EOF controlado tras el
primer daño y validar combate Basic continuo con dos daños reales mientras el
mismo Player permanece vivo, con cálculos/cooldown World originales. La selección
de listas AI nativas, resto de mecánicas y coste equivalente siguen abiertos.

## Incremento92: combate continuo sobre la misma vida (2026-12-08)

El NPC continúa tras un daño no letal mientras el objetivo siga vivo y admitido.
World/Game conserva la aplicación y los tiempos reales; las respuestas por
cooldown no cuentan como daño. El Character creado por el flujo original a
nivel55 recibió dos impactos, permaneció vivo en el mismo TCP y guardó al salir;
el NPC regresó con target/aggro vacíos. Pasó también la regresión de retiro vivo
y reposición automática con el mismo jugador. [Pruebas y alcance](ZoneGo/PROGRESS.md#incremento92-combate-continuo-con-vida-y-sesión-originales-2026-12-08).
La siguiente brecha es el selector original de listas AI1087 y una ejecución
World seleccionada por él: repetir Basic2 no acredita esas listas ni los efectos
diferidos/Plot que contienen. La migración y el coste equivalente siguen abiertos.

## Incremento93: definiciones compartidas y selector original (2026-12-08)

Cerrado el núcleo nativo de selección para AI27/param1087: None0, Sequence1,
pesos, avance/espera/reset, nearest y fallback condicionado por el caller.
Implementado en Go sobre definiciones privadas compartidas y un cursor de valor
por vida; el compilador literal obtiene ambas listas de la SQLite original sin
ejecutar Lua. [Evidencia y límites](ZoneGo/PROGRESS.md#incremento93-núcleo-de-selección-ai-y-datos-originales-compartidos-2026-12-08).
La IA de listas **no está activada**. El recorrido integrado vigente en93 sigue
siendo92. Antes de conectarla se cerrarán los hechos de validación World y la
ejecución original con hijos/Plot/controladores, conservando sus tiempos y el
cierre por vida; no se seleccionará una habilidad más fácil para omitirlos.

## Incremento94: ejecución World de habilidades hijas y Plot (2026-12-08)

Las cuatro habilidades originales de1087 ya tienen una capacidad opt-in de
ejecución World con sus hijos, Plot y tiempos originales. Se separan aceptación
de Use, aplicación y finalización de toda la familia. Pasaron siete sesiones
canónicas con muerte porcentual real y cancelación de aplicación, Plot e hijo
pendientes; el cierre une las tareas antes de retirar las vidas. También pasó
la regresión completa de persecución, dos impactos, EOF/SQL y retorno.

El selector Go todavía no llama esta capacidad: faltan hechos de validación
calificados, caller/target nativos y autoridad Go para el Leap de39552.
[Evidencia y límites](ZoneGo/PROGRESS.md#incremento94-familias-de-ejecución-world-y-cierre-original-2026-12-08).

## Incremento95: consulta de rango y cooldown sin ejecutar (2026-12-08)

Validados el transformador de rango f32 original y una consulta World de
cooldown propio/tag sin mutación. El perfil time[0,0] ya no exige un reloj
inconsumido. Pasaron Go, tests World afectados y H5. El caller y finalizador
nativos están acotados, con el enlace Lua→GoalParams aún abierto.
[Evidencia y límites](ZoneGo/PROGRESS.md#incremento95-rangos-nativos-y-consulta-pura-de-cooldowns-2026-12-08).
No se activa AI ni se acredita el proveedor completo, Leap o ahorro equivalente.

## Incremento96: perfil original del caller (2026-12-08)

La unión Lua→GoalParams→constructor del caller ya está demostrada y compilada
en el catálogo compartido. El perfil aporta flags, conservando los guards de
fase/target/pretest. [Evidencia y límites](ZoneGo/PROGRESS.md#incremento96-flags-del-caller-desde-el-lua-original-2026-12-08).
Siguiente: hechos calificados de fase y pretest para conectar el selector;
la IA, Leap y el coste funcional equivalente siguen pendientes.

## Incremento97: cálculo entero previo al rango (2026-12-08)

Portado y validado el tail original que transforma acumuladores de modificadores
en los enteros usados por el rango. Conserva orden, precisión y clamps.
[Evidencia y límites](ZoneGo/PROGRESS.md#incremento97-aritmética-original-de-los-modificadores-de-rango-2026-12-08).
El productor de acumuladores y el pretest completo siguen abiertos; la IA
permanece desactivada y no se extrapola ahorro de RAM funcional.

## Incremento98: cálculo de distancia geométrica original (2026-12-08)

Go conserva la distancia AimSphere y el orden/umbral originales del recorrido
de cuerpos; también se identificó el bloque ActorUnitModel que lo produce.
[Evidencia y límites](ZoneGo/PROGRESS.md#incremento98-distancia-de-aimsphere-y-orden-original-2026-12-08).
Falta ligar pose/dimensiones/cuerpos vivos desde World y completar el pretest;
estas fórmulas por sí solas no activan AI ni prueban ahorro funcional.

## Incremento99: snapshot de esferas World actuales (2026-12-08)

La lectura por vida obtiene modelo, esfera, escala y pose actuales, ligados al
hash del H4 confirmado y su predecesor real. Conserva la animación original del
NPC. El perfil World sin instancia nativa de personaje y con yaw no acredita
poses de esqueletos retail, cuerpos adicionales ni permiso de ejecutar skills.

Pasaron1886 tests Skills/Units, H5 completo y siete sesiones de aplicación con
las cuatro raíces, cancelación de aplicación/Plot y EOF con hijos. Se capturaron
los modelos reales10/18, a separaciones horizontales1.971/13.971m, con cierre
sin vidas, sesiones o capturas pendientes. No se amplía el wire ni se activa AI.
Autor: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-99/validation-author.v1.json`, SHA `f5899cf5ac0fe0d189351768b9cc973d13af7abfb6958bf29f39c1afbbaa6664`.
Siguiente: pretest geométrico sobre estas formas, conservando las condiciones
originales de altura, ángulo y raycast; después los demás hechos e integración.
El alcance global, Leap pendiente y mediciones funcionales siguen vigentes.

## Incremento100: metadatos de skills y componente geométrico (2026-12-08)

Schema3 conserva cuatro filas SkillDesc compartidas con procedencia nativa y
campos requeridos. El evaluador consume esferas, palabras de rango efectivas y
metadatos calificados; respeta límites/orden de altura y genera la petición de
ray original. Ángulo direccional, fallback vivo diminuto o ray sin calificar
permanecen Unsupported. No deduce modificadores de los valores de plantilla.

Pasaron10 tests Python, DTO idénticos desde fuentes LF/CRLF,301 tests Go+vet/368 inputs y H5 completo.
Los siete snapshots99 sirven como entradas numéricas grabadas; la aplicación/C#
de99 se reutilizan con bytes idénticos. No se afirma un ray World nuevo.
Autor: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-100/validation-author.v2.json`, SHA `eeaf2599bf30ea96b198401a0f432d16be9928b5922e878205638b98f71398fa`.
El paso geométrico completo sigue abierto: consulta normal mask7/flags0x2048f,
cobertura/exclusiones reales y hechos vivos antes de integrar el selector.
Se mantienen el alcance global, Leap pendiente y mediciones funcionales.


## Incremento117: encuentro integrado con positivo físico original (2026-12-09)

La aplicación original Main0/owner179 completa el encuentro ante la fuente137:
Aim World→Go del par vivo, positivo opaco en adquisición, rodeo por060_058,
Use World/Game con HP388→0, EOF y retorno del mismo NPC a1,980m. No hay cambios
directos de pose/HP tras crear actores. Se conserva la separación580 y la
identidad completa; el cierre termina sin vidas, sesiones o capturas pendientes.
La regresión del encuentro previo con movimiento CS pasa con el mismo ELF.

La búsqueda usa los portales originales y un scratch compartido por owner;
excluye dos representantes fuera de sus triángulos como barreras. La proyección137
procede de su fuente/frame verificados, sin asumir el join197/global1507. Se
unifica la preparación estática utilizada por runtime y regresión. No se afirma
física nativa global, AI completa, login ni ahorro funcional equivalente de RAM.

La escena mínima queda aceptada en esta cohorte; las20 tareas y el objetivo
completo permanecen vigentes. Siguiente riesgo medido: una ruta no disponible
propaga un error y termina el worker experimental. Tratar ese bloqueo sin
mutar ni reutilizar una ruta vieja, conservando errores fatales de contrato/config.
Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-117/validation-author.v1.json`.


## Incremento118: una ruta imposible conserva el worker (2026-12-09)

La Scene existente trata ErrNoRoute, ErrSearchLimit y el rechazo de separación
estática del plan como una espera sin movimiento. Borra primero la ruta anterior,
no cambia la vida/objetivo World ni emite acciones, y mantiene fatales los errores
de fuente, modelo, configuración y contrato. El estado acotado por NPC conserva
la vida completa del destino y las entradas geométricas; sólo un cambio real en
ellas permite repetir la consulta. Nuevas revisiones H4 o HP, por sí solas, no
provocan consultas ni avisos repetidos. Retirada/reset/cierre eliminan ese estado;
una referencia vacía de slot no debe borrar el controlador de otro NPC.

La aplicación original probó un primer Character canónico ante el link dirigido
sin ruta:96 observaciones NPC, revisión132→198, un aviso y cero acciones/lecturas
Aim, pose/HP intactos y EOF/SQL reales. Sin reiniciar el worker ni recrear el NPC,
el segundo Character completó positivo137, rodeo, daño World/Game, EOF y retorno
(38,646s). El cierre dejó0 births/live/pending/sesiones, worker0 y listeners
cerrados, sin errores de limpieza. Go325+vet/409 inputs pasan; las62 regresiones
geométricas117 se reutilizan con fuentes sin cambios. La regresión CS del mismo
ELF se registra en la validación del incremento.

Esto acepta el comportamiento de bloqueo y recuperación de la cohorte existente,
no física global, AI completa, login ni ahorro funcional equivalente de RAM.
Las mediciones Linux de esta ejecución siguen separando worker, aplicación y
MySQL; no son compromiso privado Windows ni una comparación funcional nativa.
Las20 tareas y el objetivo completo permanecen activos, con un principal y como
máximo un auxiliar puntual justificado, sin operar Zones de jugadores.
Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-118/validation-author.v1.json`.


## Incremento119: dos owners reales comparten Main0 y worker (2026-12-09)

El host valida1..32 planes Main0 distintos antes de abrir recursos. Comparte
un proceso Go, listeners, directorio, registro y hooks; cada Zone conserva
owner/ticket, nacimientos y captura propios. Program valida todos los planes
y pide el slot inicial de cada owner antes de abrir Game. `ZoneHosts`/`ForZone`
exponen los controladores; Start/Stop/Dispose pertenecen únicamente al host raíz.
El cierre cancela y une las operaciones de todos antes de desprender los recursos
compartidos. Los eventos de nacimientos se enrutan por clave de owner antes del
slot local: dos slots0 no son la misma población. Duplicar un scope, cambiar su
runtime, vaciar spawns o superar el límite rechaza el conjunto antes del arranque.

Go conserva la Scene por defecto y admite una fuente Scene explícita por
assignment. Prepara todos los grupos antes de publicar entornos o conectar peers;
no intercambia geometría/workspace entre owners. Los catálogos de movimiento de
la misma fuente exacta se comparten desde Content, sin copiar filas por Scene.
Las pruebas de preparación comprueban aislamiento de metas, fuentes inválidas,
publicación atómica y compartición del catálogo; pasan326 comprobaciones y vet.

La aplicación original aceptó owners179/142 en un único Main0 y worker
(run-20261209T095427691463Z).179 mantiene bloqueo NoRoute, positivo137,
persecución, daño World/Game, EOF y retorno.142 aporta NPC y Character originales,
867 observaciones H4 durante la coexistencia, HP/pose intactos ante el ataque de
la otra Zone y EOF/SQL independientes. Ambos owners acaban con0 births/live/
pending/sesiones, capturas completadas sin timeout, worker0 y hooks restaurados.

**Límite de esta aceptación:**142 todavía no ejecuta Scene/AI ni concede
separación física. Su candidato terrestre usa nav056_058/terreno014_014 y se
remuestrea con GetHeight/GetZoneId originales al crear actores. El decoder
existente interpreta1757 placements completos; falta admitir modelos/frames y
agua/caminos para el gate estático. No confundir el censo antiguo incompleto con
una barrera del parser actual, ni convertir esa falta en Clear. Esta entrega
cierra composición/identidad/lifecycle, no la comparación funcional de RAM entre
dos Zones. ZG-008 y el objetivo completo siguen abiertos. La regresión vigente
se identifica en la validación del incremento.
Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-119/validation-author.v1.json`.


Regresión119: el App original de un owner con movimiento CS y el laboratorio
con controles de SHA inválido, cancelación del Hello H6 real, leases/Stop y
1310 comprobaciones terminaron correctamente; frontend privado11639 también.
El agregado original quedó rojo sólo por atribuir al App el PID del laboratorio
posterior. Se conserva ese fallo y las muestras crudas. El clasificador ahora
separa ventanas fuera del timeline terminal, conserva sus costes aparte y sigue
rechazando un proceso/worker ajeno dentro del App. Cinco pruebas Linux y el
reprocesado de ambos corpus pasan, sin repetir aplicación ni alterar evidencia.
Esto corrige atribución, no demuestra ahorro RAM ni equivalencia funcional.

## Incremento120: fuentes y poses físicas de la segunda Zone (2026-12-09)

Se resolvieron las162 identidades de modelos de014_014 contra el índice original,
conservando sus nombres archivados. Una contiene un espacio final: la regla de
apertura original permite localizar el archivo correcto sin inventar ausencia
física ni alterar la identidad. El resolver versionado verifica SHA/estabilidad,
conserva alias y pasa seis pruebas Linux. El contrato nativo queda en
[native-statobj-physical-getters.v1.md](ZoneGo/native-statobj-physical-getters.v1.md).

Los lectores y la aritmética RNE existentes producen límites finitos para los
883 brushes y703 referencias de vegetación:2858 partes, sin modelos desconocidos
en ese subconjunto. Las29 poses alineadas usan116 muestras de altura originales;
cuatro consultas requieren el terreno014_015 vecino, extraído de forma selectiva
(396472B). La comprobación analítica del segmento candidato no encuentra solapes
con esas partes, pero no es una ruta Go ni movimiento World demostrado.

**El gate completo sigue cerrado:** faltan los cuatro volúmenes de agua y cuatro
caminos, cuya mera decodificación no prueba su alcance físico. No se habilita
Scene/AI142 ni se declara ahorro RAM. Go y C# no cambian en120; se contrastan sus
409 y6 inputs respectivamente para reutilizar la regresión119. El siguiente paso
es cerrar ese soporte/canal original y admitirlo en el consumidor actual antes
de probar ambas Scenes reales. Se conservan las20 tareas, un principal y como
máximo un auxiliar puntual justificado, CI deshabilitada y Zones de jugadores
sin operar. Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-120/validation-author.v1.json`.

## Incremento121: dos escenas originales activas en un worker (2026-12-09)

Main0/Program/GameService ejecutaron simultáneamente las Scenes179 y142 con
un único worker Go. Cada NPC8172 detectó y persiguió a su Character canónico,
aplicó Basic2 mediante World/Game original (HP388→0), limpió su Player mediante
EOF/SQL y regresó con la misma vida a menos de2m:1,9797m/1,9296m. Los reportes
World conservan los pares caster/target de cada owner mientras ambas sesiones
coexisten. No hay asignaciones de pose/HP/target ni ejecución DLL desde el probe.
179 también conserva el control NoRoute y el recorrido con obstáculo137.

La fuente142 enumera1757 filas y2858 partes físicas; incluye explícitamente
las referencias9/11/13. El cierre del agua se basa en clase física5 y filtro
AI10107, no en su bbox o distancia. Se limita al perfil inicial propio de archivo
compilado y rechaza máscaras distintas. Se conservan registros, identidades y
provenance. Contrato: [compiled-water-road-references.v1.md](ZoneGo/compiled-water-road-references.v1.md).
El lector sin canal devuelve Unknown para esa fuente; el planificador real
admite ida/vuelta sobre nav194 y verifica los segmentos WORLD redondeados.

Go329+vet y cuatro pruebas Linux del compilador pasan. El primer App falló porque
el diagnóstico Describe exigía179 para el NPC142; se preserva esa evidencia.
Ahora recibe la zona declarada por el ticket y mantiene la comprobación de
identidad. El App posterior pasa en178,897s, ambos owners terminan con0 births/
live/pending y capturas unidas sin timeout; worker0, listeners cerrados y World
Main0 dispuesto/desindexado, sin errores de limpieza. Código Game/World de
producción sin cambios C#; se modifican los probes existentes, no otro harness.

Esto acepta dos recorridos de la cohorte con fuentes originales, no NativeWorld,
AI completa, flotación ni ahorro funcional de RAM. La medición Linux conservada
separa worker, aplicación C# y MySQL; aún falta comparar1/2 escenas con repetición
y baseline equivalente. ZG-008 y las20 tareas siguen activos. Sólo trabaja el
principal; auxiliares anteriores inactivos, CI deshabilitada y Zones de jugadores
sin operar. Evidencia: `artifacts/zonego/world-capture-schedule-probe/run-20261209T110902751385Z/proof.json`
y la validación de autor del incremento121.

## Incremento122: coste repetido de una y dos escenas funcionales (2026-12-09)

Se completaron tres ejecuciones originales por configuración, con el mismo ELF
Go121 y fuentes C# compiladas iguales. Se reutiliza two1 de121, verificando esos
inputs, y se ejecutan en serie one1/two2/one2/two3/one3: cinco nuevas aplicaciones,
no clones de una sola medición. Todos los recorridos, daño World/Game, EOF/SQL,
retorno y cierre pasan; cada ejecución conserva sus métricas e identidades.
Los16 inputs privados compartidos, compact552178688B, paquete y SQL coinciden.

La ventana activa comparable empieza con todos los Characters configurados
admitidos y termina en el primer EOF original. Se aceptan sólo ventanas Linux
completas con la incertidumbre de1s del reloj impreso; CPU exige además la muestra
previa de la misma identidad dentro de esa ventana. Idle anterior/posterior se
conserva por separado. No se mezcla compilación/arranque con actividad ni se
suman RSS como si fueran memoria física única. El total PSS se calcula desde
la misma secuencia del observador, con lecturas seriales, no instantánea atómica.

Mediana de las tres medianas por ejecución; entre paréntesis, su rango. PSS Linux
en MiB, incluidas capturas, diagnósticos y servicios originales:

| Proceso | Una escena | Dos escenas |
|---|---:|---:|
| Worker Go | 47.729 (45.730–47.762) | 52.484 (52.422–52.512) |
| Aplicación C# compartida | 2175.759 (2113.677–2189.208) | 2178.479 (1943.488–2218.334) |
| MySQL aislado | 173.806 (170.865–206.258) | 175.178 (172.167–207.693) |
| Suma PSS de los tres, misma secuencia | 2394.339 (2367.712–2410.491) | 2406.142 (2203.699–2442.941) |

El worker añade aproximadamente4,756MiB de PSS en esta cohorte; su RSS mediano
es47,732→52,488MiB. La aplicación C# presenta dispersión grande y rangos
solapados; no se atribuye su variación a una mejora o a una regresión por Zone.
CPU propio ponderado del worker:1,362%→1,839% de **un núcleo**, no del host.
Estas escenas usan geometrías/recorridos distintos; no se infiere coste uniforme
por mapa, capacidad de jugadores ni memoria del mundo completo.

[AnalyzeAa10ZoneGoFunctionalCost.py](../Scripts/AnalyzeAa10ZoneGoFunctionalCost.py)
reprocesa sólo evidencia existente, valida ejecuciones únicas/owners reales,
fuentes y ventanas, e informa dispersión. Host y Docker Linux/Python producen el
mismo resultado semántico (excluida la fecha de creación); los subconjuntos se
reconcilian con los rangos del clasificador ya publicado. No se cambia el worker,
Game/World, timers ni la captura para esta comparación.

**ZG-008 sigue pendiente:** no hay baseline nativo funcional equivalente,
compromiso privado Windows ni perfiles internos de heap/CPU Go. El dato antiguo
Native179 de511 unidades no es comparable con un NPC por escena. Se mantienen
las estimaciones administradas C# sin forzar GC y los costes de cgroups propios;
no incluyen todo el host/daemon. No se acredita50% de ahorro ni se extrapolan
estos resultados a todas las Zones. El siguiente bloqueo medido es obtener heap
vivo/reservado y perfiles CPU del worker en el mismo recorrido, y cerrar luego
la equivalencia del perfil nativo. Las20 tareas/globalgoal continúan activos.
Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-122/comparison-window-results.v1.json`.

## Incremento 123 — atribución real de heap y CPU del worker (2026-12-09)

Se añadió un diagnóstico **opcional y local** al mismo `zoneworker`, activado
únicamente por `AAEMU_ZONEGO_PROFILE_DIR` junto con `--lab-runtime-config`.
El directorio debe ser absoluto, nuevo y tener un padre escribible. Produce
`memory.jsonl` cada segundo, `cpu.pb.gz` durante la vida del worker y
`heap.pb.gz` al finalizar; no abre puertos, no fuerza GC y no cambia las tasas
de muestreo. Sin la variable no inicia el diagnóstico. Los errores de cierre
se reflejan en la salida del proceso, incluso tras un fallo al arrancar.
`--go-runtime-diagnostics` lo activa en el runner existente exclusivamente para
una ejecución real y nueva de la aplicación original.

Se completaron las dos aplicaciones originales, con una y dos escenas,
respectivamente: `run-20261209T115854348084Z` y
`run-20261209T120448354763Z`. Mismo ELF
`965e51dca556ab0a8a5e0ca0bce656c8b23dd3ab682372f8c1537c891bf3ef05`,
catálogos y fuentes geométricas aceptadas. Se conservaron adquisición, ruta,
daño World/Game, retorno, EOF, persistencia y limpieza; los dos workers
terminaron con código 0. Se retuvieron 60 y 56 muestras, respectivamente.
Son ejecuciones de atribución con perfilador; no sustituyen las tres
repeticiones por configuración sin diagnóstico del incremento 122.

Medianas de las muestras durante la ventana ya definida de todos los jugadores
admitidos hasta el primer EOF, en MiB:

| Medida Go | Una escena | Dos escenas |
| --- | ---: | ---: |
| `HeapAlloc` | 39,624 | 35,288 |
| `HeapSys` | 43,344 | 51,375 |
| `HeapInuse` | 40,898 | 36,789 |
| `HeapReleased` | 3,352 | 4,875 |
| `Sys` | 48,772 | 57,166 |
| `NumGC` durante esa ventana | 1 | 2 |

`HeapAlloc` incluye objetos todavía no recogidos. `HeapSys` es reserva del heap
del runtime y `Sys` no es el RSS del proceso ni el compromiso privado de Windows.
El distinto ciclo de GC impide interpretar la menor cifra `HeapAlloc` de dos
escenas como un ahorro. Las lecturas Go y Linux no son una instantánea atómica.

`go tool pprof` atribuyó **22.577.152 bytes (21,531 MiB)** a
`asset.Read` mediante `catalog.Load` en ambos perfiles de heap. El código carga
ese catálogo inmutable una sola vez antes de crear las asignaciones de zonas,
y sus columnas comparten los mismos bytes. Es un coste común del worker, no
una copia por escena. El perfil también incluye memoria del propio perfilador.
El heap muestreado depende del GC y puede omitir asignaciones recientes;
no equivale al heap instantáneo, conforme a
[pprof de Go 1.27.4](https://pkg.go.dev/runtime/pprof@go1.27.4#hdr-Heap_profile)
y [MemProfile](https://pkg.go.dev/runtime@go1.27.4#MemProfile).

CPU: perfiles completos del worker de 58,74 y 54,91 segundos, con sólo
390 y 210 ms de muestras, respectivamente. Aparecen planificación, comprobación
de geometría y scheduler, pero este tamaño de muestra y los recorridos distintos
no permiten comparar rendimiento ni decidir una optimización fina de CPU.
No se restó el coste del diagnóstico ni se retocaron tiempos de juego.

El analizador existente incorpora `--runtime-profile-run` y `--profile-output`.
La salida fue idéntica byte por byte en Python del host y Linux
(SHA-256 `8bf6bc5abf6dfcfdb6deeba73b544ec9207ca7186085227423a7427a2b52d6fb`);
las seis salidas por ejecución del 122 permanecieron iguales al releerlas.
Se aprobaron 332 pruebas Go focales, vet, la suite del módulo en el build Docker,
el transporte sin diagnóstico y la finalización de perfiles tras fallo de
arranque en la imagen scratch con usuario `65532:65532`.

La imagen local `aaemu10-zonego:increment123` incorpora el diagnóstico apagado
por defecto. No se operaron zonas de jugadores. La evidencia privada está en
`artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-123`.

**Puerta pendiente:** equivalencia funcional y de población con el baseline
Native de 511 unidades antes de aceptar el ahorro objetivo. Reutilizar ese
baseline y examinar su cohorte/carga efectiva; no extrapolar estas escenas,
eliminar entidades, forzar GC o introducir otro laboratorio para aparentar
el ahorro. ZG-008 sigue pendiente y se mantienen las veinte tareas globales.

## Incremento 124 — población equivalente y aritmética de roaming (2026-12-09)

Se verificó el contador del baseline en su commit original
`59fa0ea75eeadf93057b1e919f553841af3d444c`: las 511 unidades del API son
`ZoneConnection.Units.Count` en World. No son un censo completo de objetos
del motor ni un número enviado en el cuerpo del heartbeat. Las capturas de
memoria inspeccionadas no incluyen el roster completo para cotejar identidades.

Se reutilizó la prueba anterior `scheduled-clock-proof-latest.json`, sin
relanzar servicios: Go solicitó 559 nacimientos, World creó 511 y rechazó 48;
se retiraron los 511 sin huérfanos. Esto ya cubría población/horarios, no AI,
movimiento o colisión. Por tanto, el bloqueo no consiste en recrear un contador.
El plan inicial original tiene 527 actores, 146 plantillas y 47 modelos:

| Familia de AI | Actores iniciales |
| --- | ---: |
| roaming (13) | 231 |
| hold_position (15) | 157 |
| big_monster_roaming (20) | 70 |
| wild_boar_roaming (24) | 44 |
| big_monster_hold_position (19) | 8 |
| flytrap (18) | 7 |
| almighty_npc (27) | 5 |
| dummy (25) | 5 |

Estas son cuentas del plan inicial, no el roster de las 511 unidades nativas.
La escena funcional actual admite sólo 8172/AI27 y hasta128 slots; no se amplió
esa admisión sin contratos. Se extrajeron por lectura dispersa 26 scripts Lua/
Bin64, 94.910 bytes en total, con MD5 por entrada y estabilidad del paquete.
Se reutilizó el lector estático Lua51 para comprobar las instrucciones de
normalización y desplazamiento de `x2ai.alb`; el tag254 se conserva como
estructura int64 de esos archivos, sin afirmar una implementación completa de
la VM ni ejecutar scripts o DLL.

Se incorporaron a `entity/roaming_source_lab.go` la normalización original
(min1/max6 por defecto, clamp del mínimo antes del máximo) y el desplazamiento
por eje `(draw-0.5)*(max-min)`, restando min si es negativo y sumándolo en otro
caso. Con min1/max6 resulta -3,5 para draw0, +1 para draw0,5 y +3,5 para draw1.
No es una muestra circular ni un radio uniforme hasta6. X/Y requerirán llamadas
separadas. Se preservó el orden de redondeo de las operaciones y el salto
estricto en el punto medio; el generador aleatorio y sus extremos no se dan por
reconstruidos. Números desconocidos/no finitos se rechazan.

Fuentes exactas: `game/scripts/ai/logic/x2ai.lua`, SHA-256
`8397a54fd767a682e55468e2da660c08e62433839b073ab62ef30ebf30d0c61e`,
y Bin64 `x2ai.alb`, SHA-256
`2eed7bd4932787afc86712a619a47b2154fc2e37fbf7c90ab9f160f1150fe908`.
Validación: 335 pruebas Go focales, vet y suite del módulo en el build Docker;
413 entradas de fuente idénticas entre prueba e imagen. No se repitieron los
recorridos reales del123: sus411 fuentes no cambiaron y estas dos funciones
nuevas aún no tienen un consumidor en el runtime. Imagen local
`aaemu10-zonego:increment124`; no se operaron zonas de jugadores.

**Pendiente concreto:** conectar el roaming original al propietario autoritativo,
resolviendo sus goals/temporizadores y las consultas de terreno/agua/formación.
El candidato humano3497 comparte modelo10 y skill2, pero usa `use_range_mod=true`,
aún rechazado por la percepción actual: cerrar su consumer de fórmula5 antes
de admitirlo, sin copiar la política8172. Conservar adquisición, combate,
retorno e identidad del guardia ya aceptado. No se acepta todavía equivalencia
Native, ahorro funcional de RAM ni el objetivo global. Evidencia privada:
`artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-124`.

## Incremento 125 — fórmula de percepción por niveles (2026-12-09)

Se cerró el cálculo original de `use_range_mod=true`:
`clamp(1 + (npc_level - pc_level) * 0.03, 0.5, 1) * range`.
La fila5 de `formulas` y el enum correspondiente coinciden con el consumer
de la Zone r575 x64 SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`.

El wrapper RVA`0xb1b950` lee bytes de nivel **sin signo**, los proyecta a f32
y usa el NPC en contexto+0x48 y el objetivo en+0x4c; range está en+0x50.
La fórmula5 de RVA`0xd3b840`, bloque`0xd3b9b6`, ejecuta SUBSS, MULSS con
bits`3cf5c28f`, ADDSS1, clamp0,5..1 y MULSSrange. Devuelve el resultado f32
promovido a f64; la conversión de vuelta del wrapper conserva ese valor.
La tabla global es un dispatch de operadores de expresiones, no una tabla
indexada por ID de fórmula. Se comprobaron también suma, resta y producto f32
de ese evaluador. No se sustituyó por una evaluación global en double.

La bandera se trazó desde el ordinal97/`use_range_mod` del SELECT original,
a través del temporal NPC y la copia del registro, hasta descriptor+0x295/bit3
que lee el wrapper. Se verificaron los bytes contra el PE. Los exports Ghidra
duplicados fueron idénticos y el índice original permaneció sin modificaciones;
no se importó otro índice ni se ejecutó ninguna DLL.

Se incorporaron `OriginalNPCPerceptionRangeModLab` y la consulta de parámetros
`ScenePerceptionForLevelsLab` para niveles suministrados explícitamente. El
rango base y FOV no cambian; la corrección depende de cada objetivo para los
rangos de ataque y visión del servidor. Estas funciones no acreditan frescura,
permisos de target ni equivalencia del adaptador de rango de percepción AI.
La API del runtime actual sigue rechazando la rama si faltan niveles.
El helper numérico conserva ceros con signo, subnormales y rangos negativos
finitos; los gates de escena positivos continúan separados.

Validación: 138 vectores independientes de Fraction/IEEE754 binary32 RNE,
incluyendo límites, niveles mayores de127, clamp y subnormales; 338 pruebas Go
focales sin skips, vet y suite del módulo en Docker. Se contrastaron parámetros
originales del3497/modelo10 y la invariancia del8172 con la bandera apagada.
La aplicación original con las dos escenas pasó en
`run-20261209T124419932486Z`: adquisición, persecución, daño World/Game,
retorno, EOF y limpieza independientes. Se reutilizó tras corregir únicamente
el locator de documentación/test: el ELF completo siguió idéntico, SHA-256
`924ff065f76d49d20ee51a63e8ea8e7687372604ed993766229f69aa3507b76e`.

Imagen local `aaemu10-zonego:increment125`, usuario65532:65532, con las416
entradas de fuente iguales a las probadas. No se operaron zonas de jugadores.

**Bloqueo vigente:** H4 no lleva niveles actuales; el NPC los decodifica en el
snapshot inicial y la presencia Go no los conserva. Los niveles iniciales
tampoco cubren una subida de nivel durante la misma vida. Antes de activar
roaming3497, enlazar los operandos actuales al mismo par de vidas/revisiones y
verificar su mapeo original; rechazar un dato ausente o antiguo sin asumir cero.
Conservar los bytes/perfiles ya aceptados, el guardia8172 y su limpieza.
Después continuar goals, temporizadores y consultas espaciales de roaming.
No se acepta aún AI13 integrada, equivalencia Native, ahorro funcional ni el
objetivo global. Evidencia privada:
`artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-125`.
