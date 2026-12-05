# Zones AA10: arquitectura, memoria y mundo abierto completo

Investigación del 5 de diciembre de 2026, America/Santiago. Documento para decidir el siguiente proyecto de optimización; no describe una optimización ya implementada.

## 1. Objetivo y conclusión

El objetivo confirmado por el usuario es **mantener levantadas todas las Zones del mundo abierto que decidamos soportar, consumiendo bastante menos memoria y conservando las mecánicas**. Descargar zonas vacías puede ser útil para desarrollo y copias de mazmorras; no es la solución principal para un mundo abierto ocupado.

La separación World/Zone tiene sentido como separación de simulación, distribución de carga y aislamiento de fallos. Eso no demuestra que la implementación actual sea eficiente: hoy cada partición nativa arranca su propia instancia del motor. La prioridad es identificar y reducir el coste privado repetido por instancia. Mejorar solamente el panel, las consolas o el número de arranques simultáneos no elimina ese coste permanente.

Hallazgos centrales:

1. Tenemos fuente del bootstrap Rust, de World/Game C# y del Control Center. La simulación nativa pesada está en DLL retail; no tenemos su fuente completa.
2. Hay dos gestores de procesos distintos: Control Center para particiones del mundo abierto y el supervisor C# para copias de mazmorras. Deben compartir identidad, inventario y presupuesto, aunque sus políticas de permanencia sean distintas.
3. El consumo de World/Game es independiente del consumo nativo. Con cero Zones nativas activas, el contenedor normal seguía alrededor de 3,1 GiB en la captura de hoy.
4. Dos procesos nativos históricos comprometían aproximadamente 1,71 y 1,55 GiB privados. El segundo era el sandbox plano. Es una señal de coste base alto; no es una descomposición del heap ni una prueba controlada de cuánto cuesta el terreno.
5. C# tiene carga diferida de terreno y navegación, pero la primera petición de navegación carga los `.bai` de todas las Zones de ese mundo. También crea la cuadrícula completa de `Region` por instancia.
6. No hay todavía evidencia para prometer una cantidad concreta de MiB por Zone. Falta un perfil de asignaciones nativas y una curva de escalado con varias Zones simultáneas.

## 2. Alcance, identidades y reproducibilidad

Target: `E:\AAEmu\rama_10\server\AAEmu`, rama `rama_10`, HEAD `59fa0ea75eeadf93057b1e919f553841af3d444c`.

Padre comunitario correcto: `AAEmu/AAEmu:client_version/zone-10.0.2_r575`, referencia local `78533663d9ca93dc4aa610c088359312f91f4293`. No se hizo fetch, merge ni actualización del runtime durante esta investigación.

Control Center: repositorio separado `E:\AAEmu\rama_10\tools\AAEmu.ControlCenter`, HEAD `32cd4495a8321634eb8efab843dba2fa6901cf65`, paquete fuente 0.1.9. Se encontraron 58 entradas previas modificadas/no seguidas en el servidor y 20 en el panel. El análisis incluye esos archivos locales; no equivale al código limpio de esos commits ni demuestra qué fuente exacta produjo un portable abierto anteriormente.

Identidades congeladas:

| Artefacto | SHA-256 |
| --- | --- |
| SQLite autoritativa, 552.178.688 bytes | `87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f` |
| `x2game-dev_dedicate.dll`, 24.235.008 bytes | `8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a` |
| ZoneHost instalado, 306.176 bytes | `525b02c3894b868d8cba40b3382fa666a0c02c0f2a6b359c861b87e1f58850b9` |
| `main_world/world.xml` de extracción forense existente | `83b94752055ff1750a3af8cb49fd5c57a5ac0afca8a82c419655904e6665005b` |

La extracción XML procede de `housing-h1-frontier/extracted`; no se volvió a extraer el `game_pak` actualmente montado. Sus cifras describen esa evidencia retail, no los parches custom del sandbox ni un inventario de producción ya aprobado.

Evidencia local: [directorio de auditoría](E:/AAEmu/rama_10/artifacts/zone-architecture-20261205), [snapshot y hashes](E:/AAEmu/rama_10/artifacts/zone-architecture-20261205/evidence.json), [cruce con catálogo](E:/AAEmu/rama_10/artifacts/zone-architecture-20261205/main-world-catalog-join.json), [CVars](E:/AAEmu/rama_10/artifacts/zone-architecture-20261205/native-cvar-catalog.json), [comprobación upstream](E:/AAEmu/rama_10/artifacts/zone-architecture-20261205/upstream-check.json).

El [extractor de auditoría](E:/AAEmu/rama_10/artifacts/zone-architecture-20261205/audit_static.py) sólo lee fuentes, SQLite, procesos y configuración; escribe el JSON solicitado. No arranca ni termina servicios. Ejemplo:

```powershell
python -B E:\AAEmu\rama_10\artifacts\zone-architecture-20261205\audit_static.py `
  --output E:\AAEmu\rama_10\artifacts\zone-architecture-20261205\otra-captura.json --runtime
```

Dos ejecuciones dieron idénticos hashes de fuentes, base y geometría. Los contadores vivos y las marcas de tiempo cambian. El script proyecta campos concretos y evita guardar credenciales, entornos completos o comandos de clientes. Para sandbox, `World.json` no estaba en `/app/Configurations`; los campos ausentes quedan desconocidos, no se sustituyen por defaults supuestos.

## 3. Qué es una Zone y qué no es

Conviene distinguir:

| Concepto | Significado en este proyecto |
| --- | --- |
| Mundo/template | `main_world` u otro mundo; contiene geometría y particiones. |
| Zone técnica | Partición identificada por `zoneKey`, con cobertura irregular de sectores; una unidad de alojamiento nativo. |
| Grupo de zona/mapa regional | Agrupación de contenido e interfaz; no debe equipararse automáticamente con un proceso. |
| Sector/Region | Unidad espacial de 64 metros; 16 × 16 sectores por celda de 1.024 metros en C#. |
| Instancia/copia | Una ejecución de un mundo; dos copias pueden tener el mismo `zoneKey` y diferente `instanceId`. |
| Datos de spawns | Definiciones de colocación y activación, no un servicio por sí mismos ni una copia íntegra del estado vivo. |

La SQLite contiene 319 filas en `zones` y 154 en `zone_groups`; `zones.id` y `zones.zone_key` son campos distintos. El XML examinado de `main_world` contiene 164 particiones, 199.648 sectores asignados y ninguna superposición en esas asignaciones. La cuadrícula rectangular del mundo es de 35 × 38 celdas: 340.480 posiciones de `Region` por instancia C#.

Al cruzar las 164 claves XML con la SQLite, 148 tienen fila: 94 con `closed='f'`, 54 con `closed='t'`; otras 16 no tienen correspondencia. Esto sirve para detectar diferencias de contenido y definir un manifiesto de mundo soportado. **Ni 164 ni 94 son por sí solos el número definitivo de procesos que debemos levantar**: hay que conciliar contenido, disponibilidad real, mares, fronteras y requisitos del servidor.

Una persona por mapa regional puede requerir varias particiones vecinas por desplazamiento, barcos o alcance de interés. Por tanto, diseñar sólo para una o dos Zones activas no demuestra viabilidad MMO.

Fuentes: [XmlWorld](../AAEmu.Game/Models/Game/World/Xml/XmlWorld.cs), [WorldManager](../AAEmu.Game/Core/Managers/World/WorldManager.cs), cruce y geometría de la auditoría.

## 4. Arquitectura realmente implementada

```mermaid
flowchart LR
    Client[Cliente AA10] <-->|CS / SC| World[World + Game C# en un proceso]
    World <-->|WZ / ZW por TCP| Native[ZoneHost + motor dedicate]
    World --> DB[(MySQL: estado persistente)]
    World --> Catalog[Catálogos y geometría C#]
    Native --> Assets[DLL retail + DB y assets de Zone]
    Panel[Control Center Electron en Windows] -->|helper ConPTY| Native
    Panel -->|API de estado| World
    Supervisor[Supervisor C# de mazmorras] -->|spawn si habilitado y compatible| Copies[Hosts de copias de mazmorra]
```

En el modo integrado, World aloja la entrada CS/SC de Game. La habilidad se resuelve por el pipeline C# (`Skill.Use`); se reflejan sus timelines hacia la Zone. La simulación nativa aporta AI, movimiento/aggro y física, junto con los relays de NPC, vehículos, doodads, housing y otros contratos. No es correcto decir que absolutamente todo el combate vive en la DLL ni que la Zone sea sólo un proxy gráfico.

El bootstrap Rust carga las DLL, llama a `CreateGameStartup`, inicializa un contexto y ejecuta su bucle. Su pequeño tamaño y el helper de consola no explican por sí mismos gigabytes de estado. La mayor frontera de optimización está dentro de los subsistemas que inicializa ese contexto nativo.

El fuente actual arranca un contexto por proceso. No implementa un motor compartido por varias Zones. Cargar repetidamente la misma DLL no crea automáticamente contextos independientes: los globales, singletons, allocators, identificadores y el contexto de física necesitan una revisión explícita antes de intentar esa arquitectura.

Fuentes: [WorldIntegration](../AAEmu.Game/WorldIntegration.cs), [bootstrap nativo](../Tools/AAEmu.ZoneHost/upstream/AAEmu.ZoneHost.Native/src/main.rs), [entrada World](../AAEmu.WorldServer/AAEmu.World/Program.cs).

Esta investigación describe nuestro emulador y sus binarios r575. No establece la fecha ni la motivación comercial por la que XL Games introdujo esta separación en el producto original.

## 5. Memoria: observaciones y límites

### 5.1. Métricas que debemos separar

* **Memoria privada comprometida**: compromiso de memoria privada del proceso; necesita respaldo, pero no está necesariamente residente toda en RAM.
* **Working set**: páginas residentes actualmente; puede incluir páginas compartidas y variar mucho por presión del sistema.
* **Commit global y límite de commit**: permiten detectar presión que un working set pequeño oculta.
* **Memoria del contenedor/.NET y de WSL**: capas distintas. No sumar el total de WSL y todos sus contenedores como consumos independientes.

La definición de working set y sus efectos de paginación están documentados por [Microsoft](https://learn.microsoft.com/en-us/windows/win32/memory/working-set). Recortar el working set no elimina las estructuras privadas: puede trasladar el coste a fallos de página y latencia. Debemos medir residencia y compromiso, con la misma carga.

### 5.2. Captura histórica de dos Zones

Fuente: [windows-memory.json](E:/AAEmu/rama_10/artifacts/runtime/memory-audit-20261129/windows-memory.json), UTC 2026-11-30 01:12:38, 29 de noviembre a las 22:12 en Chile.

| Proceso histórico | Privada comprometida | Working set | Handles |
| --- | ---: | ---: | ---: |
| ZoneHost PID 18220, mundo normal en la investigación anterior | 1.714 GiB | 97.9 MiB | 15.017 |
| ZoneHost PID 19808, sandbox plano en la investigación anterior | 1.547 GiB | 68.5 MiB | 15.018 |
| Helpers PID 65088 / 67436 | 1.13 / 1.05 MiB | 6.4 / 5.9 MiB | 79 / 86 |

El JSON conserva contadores/PID, no los argumentos que identificaban cada perfil; las etiquetas normal/sandbox proceden de la inspección de esa sesión. No reutilizar esos PID como identidad actual.

El commit global de esa captura era 108,67 GiB de 112,36 GiB. El bajo working set de las Zones bajo esa presión no prueba que puedan ejecutarse muchas con poca RAM sin paginar. Los ~15.000 handles merecen clasificación por tipo y seguimiento temporal; una instantánea no demuestra una fuga.

La diferencia entre ambos hosts sugiere investigar un coste base alto incluso con escena simple. No permite atribuir 1,55 GiB a un subsistema concreto ni calcular el coste del terreno restando ambas muestras: faltan controles de tiempo, estado y contenido.

### 5.3. Captura actual, sin motor nativo activo

Snapshot 5 de diciembre, aproximadamente 09:37 Chile:

* Cero procesos ZoneHost/helper, cero Zones registradas, cero jugadores y reservas de login en World normal.
* `aaemu10-game-1`: 3.106 GiB en `docker stats`.
* Sandbox Game: ~500 MiB en esa instantánea; antes durante su arranque se observaron ~2,1 GiB. Su proceso de desarrollo/compilación no ofrece una referencia estable de producción.
* DB normal/sandbox: aproximadamente 428/465 MiB; logins ~31–32 MiB cada uno.

Son instantáneas, no una prueba de carga ni tamaños de heap administrado. Confirman que existe un coste de World separado que también importa al presupuestar todo el mundo.

### 5.4. Modelo para dimensionar el mundo completo

```text
Memoria total ≈ World + DB + servicios + páginas realmente compartidas
             + suma(coste privado base de cada host + estado particular de cada Zone)
             + picos de carga y margen operativo
```

Ejemplo aritmético, no benchmark: 100 procesos a 1,6 GiB privados comprometerían ~160 GiB. Aunque sus working sets pudieran ser menores en reposo, eso no demuestra un servidor estable con jugadores y sin paginación intensa. Hay que reducir el coste repetido, no limitarse a repartirlo entre máquinas.

Un objetivo de memoria por Zone sólo tiene sentido después de fijar N y el presupuesto real. Si hipotéticamente quedaran 40 GiB para 100 hosts, el promedio disponible sería ~410 MiB por host, incluyendo su estado; no es una promesa de que el motor retail alcance esa cifra.

## 6. Candidatos de optimización con todas las Zones abiertas

| Frente | Qué está demostrado | Qué falta medir/probar | Potencial y dificultad |
| --- | --- | --- | --- |
| Inicialización base nativa | Un contexto del motor por host; coste privado histórico alto en escena plana | Desglose de heaps, reservas comprometidas, pools, subsistemas y etapas del arranque | Primera prioridad; puede afectar a cada Zone, pero requiere perfil nativo |
| Catálogos/datos inmutables | Cada proceso tiene su propio contexto; C# mantiene sus propios catálogos | Qué catálogos materializa dedicate, cuántos bytes privados y qué estructuras realmente son inmutables | Gran candidato si domina la duplicación; no basta compartir el archivo SQLite |
| Recursos de servidor | DLL dedicate, parámetros de arranque y catálogo de CVars disponibles | Flags efectivos, qué recursos/modelos se cargan y cuáles necesita AI/colisión | Se puede optimizar preservando simulación; renderer NULL no elimina necesariamente carga de recursos |
| Geometría y navegación nativa | Cada Zone aloja una partición; assets externos disponibles | Alcance real de las cargas: partición, vecindario o mundo; cachés sin uso; crecimiento | Requiere medir y seguir los consumidores, no recortar geometría a ciegas |
| Estado de NPC/objetos | Activación nativa por proximidad y mirrors en World | Bytes por NPC/AI/shape/buff; estado que permanece activo fuera de interés; pendientes retenidos | Importa con ocupación real; reducir AI a cero falsearía la prueba |
| Navegación C# | Primera demanda carga `.bai` de todas las Zones del mundo | Heap retenido y callsites que la disparan con ZoneAuthority; posible granularidad por Zone | Candidato concreto con fuente disponible; ganancia sin cuantificar |
| Cuadrícula C# | `CreateWorldInstance` crea toda la matriz y cada `Region` | Bytes retenidos, cuántas regiones se usan y compatibilidad con vecinos/iteraciones | Posible almacenamiento más disperso; no atribuirle gigabytes sólo por el número de objetos |
| Mirrors/cachés C# | Algunas entidades se representan tanto en World como en dedicate para sus contratos | Peso y necesidad por campo, vida de referencias y limpieza | Reducir representaciones duplicadas preservando autoridad y serialización |

### 6.1. Datos compartidos: distinciones decisivas

Los procesos ya pueden compartir páginas limpias del mismo binario mediante el sistema operativo. Un EXE/DLL único en disco no implica que se compartan sus heaps privados. Compartir el SQLite tampoco comparte los objetos C++ que se construyan a partir de sus filas.

Si el perfil prueba duplicación masiva de datos inmutables, las opciones serían: carga diferida real, representaciones compactas, catálogos limitados por dependencias completas, o un formato de sólo lectura mapeable entre procesos. Esta última opción requiere referencias/offsets y estructuras compatibles, no copiar un heap con punteros y vtables a memoria compartida. Las modificaciones, contadores y caches por copia deben mantenerse separadas.

Tampoco podemos limitar el catálogo sólo a los NPC que aparecen al iniciar una Zone: jugadores, pets, vehículos, summons, skills, buffs, quests y eventos introducen referencias dinámicas. Haría falta conocer el cierre de dependencias o cargar faltantes de forma segura. Mantener fidelidad es parte del objetivo.

### 6.2. Hallazgos concretos de C#

`WorldManager.CreateWorldInstance`, alrededor de la línea 570, reserva una `Region[,]` y crea una `Region` por coordenada. Para el XML estudiado son 340.480 regiones más sus locks por instancia de ese tamaño. **Sus arrays de objetos ya son diferidos**: `Region.AddObject` crea el array al primer objeto. No hay fundamento para afirmar que todas esas regiones tengan un contenedor lleno.

`WorldTemplate.EnsureZoneBaiFilesLoaded`, alrededor de la línea 226, llama una sola vez a `LoadZoneBaiFiles`, que recorre todas las `ZoneKeys`. Es diferido por mundo, no por partición. Los caches viven en el template; no encontré aquí una política de expulsión por Zone. Esto exige perfilar el template compartido y sus referencias antes de añadir unloads o locks nuevos.

En la configuración montada del mundo normal, `PreLoadTerrain=false`, `PreLoadNavmesh=false`, `GeoDataMode=true`, `MaxInstances=32`. No hay una ganancia nueva por proponer simplemente esos dos flags en false: ya están así. La auditoría recoge archivo montado y overrides de entorno relevantes; no es una introspección de cada objeto de configuración vivo.

Fuentes: [WorldTemplate](../AAEmu.Game/Models/Game/World/WorldTemplate.cs), [Region](../AAEmu.Game/Models/Game/World/Region.cs), [WorldManager](../AAEmu.Game/Core/Managers/World/WorldManager.cs).

### 6.3. CVars: evidencia disponible y límite

El catálogo existente registra `r_Driver=NULL`, `sys_preload=0`, `e_render=1`, `sys_memory_cleanup=0`, `sys_budget_system_memory=1024` y `sv_maxmemoryusage=0`. **Son valores de un dump histórico, no una lectura de procesos actuales.**

`sv_maxmemoryusage` tiene ayuda de límite de memoria del dedicado; sin trazar su consumidor no sabemos si reduce asignaciones o sólo vigila/exige terminar. `sys_budget_system_memory` y `sys_memory_cleanup` carecen de ayuda suficiente. No son optimizaciones validadas.

La línea efectiva de arranque puede incluir la primera línea de `devmode.cfg` del save directory, que el bootstrap agrega. El constructor de copias C# agrega opciones de renderer cuando corresponde; el lanzamiento del panel pasa `+zone` y usa el resto del contexto/configuración nativa. Antes de comparar flags hay que congelar todos esos inputs y sus valores efectivos.

## 7. Cómo levantamos las Zones: mejoras necesarias, pero otro tipo de ahorro

### 7.1. Control Center y mundo abierto

`ZoneOrchestrationService` ejecuta ciclos de 2 segundos; A1 arranca deshabilitado. Exige `ZoneLoaded` y heartbeat de hasta 6 segundos, timeout de 120 segundos, escalona vecinos y aplica backoff. El scheduler vive dentro de Electron y deja de ejecutar ciclos cuando se cierra el panel.

Su política pide la Zone ocupada y **todos sus vecinos directos**, además de pins y reservas. No utiliza dirección de movimiento ni distancia al borde para esa decisión. No descarga automáticamente ni impone un presupuesto global de memoria. Por ejemplo, la partición XML 129 tiene cinco vecinas: puede pedir seis hosts si el perfil los habilita y hay assets. Eso importa en desarrollo, aunque pierde relevancia como ahorro permanente cuando el objetivo es alojar todo el mundo.

`ZoneService` usa un `LaunchQueue(3)` para cargas paralelas; el orquestador tiene su propio agrupamiento de vecinos de dos. Limitar la concurrencia y reservar memoria para picos permite completar un arranque de mundo sin saturar la máquina. **No reduce el coste de todos los hosts ya cargados.**

`ZoneSessionStore` conserva la unión de Zones observadas en la sesión del panel y no la borra con muestras vacías. Restaurar esa lista no equivale a restaurar sólo las que estaban vivas en el último instante. Para operación completa es preferible un manifiesto explícito de mundo, con progreso de carga y reanudación.

Fuentes del panel: [orquestación](E:/AAEmu/rama_10/tools/AAEmu.ControlCenter/src/main/services/ZoneOrchestrationService.ts), [política](E:/AAEmu/rama_10/tools/AAEmu.ControlCenter/src/main/services/ZoneOrchestrationPolicy.ts), [procesos](E:/AAEmu/rama_10/tools/AAEmu.ControlCenter/src/main/services/ZoneService.ts), [sesión](E:/AAEmu/rama_10/tools/AAEmu.ControlCenter/src/main/services/ZoneSessionStore.ts).

### 7.2. Supervisor C# y mazmorras

`ZoneHostSupervisor` maneja copias por instancia, puertos y warm pool opcional. El warm pool tiene tamaño por template, TTL de copias no reclamadas y limpieza periódica. Una copia reclamada queda vinculada; el loader espera la Zone exacta antes de trasladar jugadores. Al destruir la mazmorra se detiene su host, se retira el WorldInstance y se limpian spawners.

En los `Config.json` inspeccionados normal/sandbox, `ZoneHost.Enabled=false`, sin warm pool explícito ni overrides de warm detectados. No atribuir el consumo actual a una precarga de mazmorras que no está habilitada en esos inputs. El World normal está en Linux; no puede ejecutar directamente este EXE Win32 mediante el factory de procesos actual.

Fuentes: [supervisor](../AAEmu.WorldServer/AAEmu.World/Core/ZoneHost/ZoneHostSupervisor.cs), [loader](../AAEmu.Game/Models/Game/Indun/DungeonLoaderTask.cs), [destrucción de dungeon](../AAEmu.Game/Models/Game/Indun/Dungeon.cs).

### 7.3. Identidad y recuperación

World registra `(zoneKey, instanceId)`. El panel busca varias asociaciones de procesos/estado sólo por `zoneKey` o ruta de EXE + Zone; eso no alcanza para representar varias copias de una misma partición. El controlador común debería identificar perfil/mundo/canal, Zone, instancia, generación del arranque, nodo, sesión y PID con fecha de creación.

Un PID existente, TCP conectado y `ZoneLoaded` no son estados equivalentes. También importan heartbeat reciente, inicialización de contenido y sesión que realmente pertenece al proceso esperado. El registro actual reemplaza la entrada indexada si llega otra conexión de la misma clave, con aviso; no constituye por sí solo un protocolo de transferencia exclusiva de autoridad.

El Stop del panel verifica proceso/ruta y termina el árbol, con escalado forzado si corresponde. Sirve como control de procesos, no como cierre coordinado de una simulación. La desconexión elimina mirrors y puede devolver jugadores a selección. Un handoff cuyo destino no esté cargado también devuelve al personaje a selección: para un mundo siempre abierto necesitamos cobertura lista, recuperación y tratamiento de degradación, no sólo un botón de arranque masivo.

Fuentes: [registro](../AAEmu.WorldServer/AAEmu.World/Core/Zone/ZoneConnectionRegistry.cs), [desconexión](../AAEmu.WorldServer/AAEmu.World/Core/Network/ZoneProtocolHandler.cs), [handoff](../AAEmu.WorldServer/AAEmu.World/Core/Relay/PlayerEnterService.cs), `Character.OnZoneChange`.

## 8. Estado vivo y persistencia: por qué no cerrar o degradar a ciegas

| Estado | Dueño/representación observada | Consecuencia para optimización |
| --- | --- | --- |
| Personaje, inventario, correo, economía, housing | World/Game y guardados MySQL; SaveManager coordina varios dominios | Mantener estas autoridades; no asumir que guardan todo el estado del motor |
| Movimiento, AI, aggro, física local | Motor nativo con mirrors/relays C# | Reducir o reemplazar estructuras exige equivalencia jugable |
| Definiciones de spawn | Archivos `.g`, catálogos y relays | Son reconstruibles; no equivalen a HP/aggro/timers actuales |
| Persistencia de spawners de instancia | `ZoneNpcSpawnerCatalog`, con estados en memoria | Contrato específico de indun, no un checkpoint completo del mundo abierto |
| Tower/eventos y entidades asociadas | Estado de ejecución en World y datos nativos | La desconexión de una copia termina su run; no garantiza reanudarla intacta |
| Vehículo, pasajeros, buffs y rutas | Repartidos entre propietarios y relays | Probar cruces y restauración; persistir el vehículo no preserva todo el contexto físico |

`ZoneNpcSpawnerCatalog` documenta que el consumidor retail de persistent spawners aplica a indun y rechaza esa lista para mundo abierto. Además, sus overlays por instancia residen en diccionarios del proceso. La existencia de SaveManager o del comando nativo `unload` no cierra un contrato de hibernación del mundo abierto.

Esto deja el apagado automático como tarea separada. Para el objetivo actual las Zones abiertas deben seguir funcionando, aunque se reduzca el coste de sus recursos y del estado que materializan.

Fuentes: [spawners persistentes](../AAEmu.WorldServer/AAEmu.World/Core/Relay/ZoneNpcSpawnerCatalog.cs), [guardados](../AAEmu.Game/Core/Managers/SaveManager.cs), [TowerDef](../AAEmu.WorldServer/AAEmu.World/Core/Relay/TowerDefScheduler.cs).

## 9. Alternativas arquitectónicas para discutir

| Alternativa | ¿Reduce el coste de tener todo abierto? | Evaluación provisional |
| --- | --- | --- |
| Reducir datos/pools/recursos privados del motor actual | Sí, si el perfil localiza asignaciones evitables | Primera línea: conservar mecánicas, medir por subsistema y validar cada cambio |
| Compartir datos realmente inmutables entre hosts | Sí, si su duplicación es importante | Prometedor pero exige ingeniería nativa y contrato de memoria; no hay implementación actual |
| Un motor por proceso que aloje varias particiones | Podría amortizar el coste base | Investigar viabilidad; bootstrap y contratos actuales no lo soportan; no basta editar `+zone` |
| Mantener particiones nativas, optimizar World C# | Reduce la base de World y duplicados propios | Trabajo concreto con fuente disponible; no elimina el coste nativo por host |
| Reemplazar gradualmente simulación nativa por servicios propios | Puede permitir otra representación y densidad | Proyecto mayor de reconstrucción con pruebas de fidelidad; evaluarlo si no se alcanza el presupuesto con la DLL |
| Distribuir hosts en más máquinas | Aumenta capacidad por nodo | Complemento operativo; no reduce por sí mismo el total de RAM requerido |
| Docker/Wine | No demostrado | Aislamiento/despliegue, no una optimización del heap; Win32 no se vuelve nativo Linux |
| Descargar vacías, limitar vecinos, warm pool selectivo | Reduce la cantidad de hosts activos en escenarios dispersos | Útil para desarrollo/mazmorras; secundario para el mundo abierto completo solicitado |

Mantener el concepto de Zones no obliga a mantener para siempre una instancia completa del motor retail por partición. Primero debemos medir si esa unidad de ejecución puede hacerse suficientemente ligera. Si su mínimo real resulta demasiado alto, habrá que cambiar cómo se aloja o se implementa la simulación, manteniendo las particiones lógicas y el contrato del cliente.

## 10. Investigación experimental que falta antes del plan de implementación

### A. Fijar el presupuesto y el conjunto de mundo abierto

Crear un manifiesto explícito de particiones soportadas, fronteras y dependencias. Fijar RAM física, margen para sistema/cliente/World/DB y objetivo de concurrencia. La aceptación debe incluir todas esas Zones abiertas; tener una persona por mapa es un caso inicial, no la carga máxima.

No inventar ahora un objetivo de 100 o 200 MiB por host. Derivarlo del presupuesto/N y compararlo con lo que muestre el motor.

### B. Perfilar el coste mínimo y su crecimiento

Medir una Zone plana, una de terreno normal, una densa y una marítima/vehículos, con el mismo binario, DB, flags y secuencia. Capturar antes/después de inicialización del motor, catálogo, mundo y spawns, reposo y entrada de jugadores. Separar coste fijo y coste proporcional a contenido/actividad.

Herramientas propuestas: [VMMap](https://learn.microsoft.com/en-us/sysinternals/downloads/vmmap) para tipos de memoria comprometida/residente; contadores de proceso/sistema, handles por tipo y curvas de carga; trazas de asignación nativa por módulo/stack si hace falta. Para World, [dotnet-counters](https://learn.microsoft.com/en-us/dotnet/core/diagnostics/dotnet-counters), inventario de objetos y perfiles de retención. VMMap no identifica por sí solo todas las clases C++: se necesita el seguimiento de asignaciones para atribuciones finas.

El primer resultado debe ser una tabla de bytes por subsistema, con porcentaje de memoria compartible, esencial, diferible y todavía desconocida. La decompilación orientada se hace sobre los consumidores dominantes identificados, no sobre todo el motor sin una pregunta concreta.

### C. Probar reducción con N constante

Para cada candidato: mismo número de Zones abiertas y mismo escenario antes/después; medir commit privado, residencia sin presión artificial, fallos de página, CPU, tiempo de arranque y latencias de simulación. Cambiar una variable por ensayo y conservar rollback.

La aceptación exige movimiento, NPC/aggro, combate/alcances, navegación, colisión, housing/doodads/timers, summons y barcos con pasajeros. Un ahorro obtenido desactivando sus mecánicas no satisface el objetivo.

### D. Demostrar escalado del mundo completo

Escalar por lotes representativos hasta el manifiesto completo, primero en reposo y luego con actividad distribuida. Medir el incremento marginal por Zone y las diferencias por tipo; comprobar crecimiento durante una sesión prolongada, ciclos de eventos y recuperación de fallos. Un simple multiplicador de dos hosts no sustituye esa curva.

No es necesario lanzar todas las Zones simultáneamente para perfilar la primera hipótesis. El arranque completo posterior debe escalonarse y presupuestar picos, preservando el estado final deseado: todas disponibles.

### E. Operación robusta del mundo siempre abierto

Extraer el control de procesos de la vida de la ventana del panel. Propuesta a evaluar: World expresa el conjunto deseado y la disponibilidad; un agente Windows aloja/reconcilia los hosts nativos; Control Center muestra estado y envía órdenes. El supervisor de mazmorras usaría el mismo agente en lugar de intentar ejecutar Win32 desde el contenedor Linux.

Conservar la simulación independiente de una caída del panel, una identidad exacta de host y reconciliación tras reiniciar el controlador. Añadir progreso de carga, arranque por grupos, límites de picos, reinicio acotado de fallos, diagnóstico persistente y recuperación de autoridad. Esta capa mejora disponibilidad y evita duplicados; sus beneficios de RAM permanente deben medirse por separado de la optimización del motor.

## 11. Revisión comunitaria y lo que sigue abierto

Se comprobó el 5 de diciembre [la comparación de ZoneHost upstream](https://github.com/NickMesser/AAEmuZoneHost/compare/8801e8272309b53288b63c4869a83f01b42eae14...55e0aeece0f2a4791b4e64053062123e78526a02): siguen siendo dos commits frente al snapshot integrado, ambos correspondientes a la corrección/merge del replay del parche de barcos, sólo en `main.rs`. No hay una optimización comunitaria de memoria en esa diferencia.

El gestor WPF del snapshot ya tiene precarga por distancia, TTL y techo de cantidad. Es referencia para operación, no una respuesta al coste de todas las Zones abiertas, ni un protocolo de guardado seguro que debamos copiar automáticamente.

Desconocidos que impiden elegir todavía una solución final:

* Qué porcentaje del coste nativo es catálogo, pools, geometría, recursos de modelos, caches o estado vivo.
* Qué asignaciones son esenciales, duplicadas o simplemente retenidas y si pueden reducirse con configuración validada.
* El mínimo alcanzable de un contexto retail dedicate y si soporta más de una partición con aislamiento correcto.
* Tamaño retenido y necesidad del navmesh C# bajo ZoneAuthority.
* Curva real con todas las particiones soportadas y jugadores distribuidos.

No hubo una Zone activa que perfilar en la captura actual; no se inició ninguna para esta investigación. Quedaron documentadas la arquitectura y las fronteras de evidencia, sin parches ni despliegues. La próxima decisión debe escoger un presupuesto y un primer experimento de perfil nativo; **el criterio de éxito es menos memoria con el mundo abierto completo, no menos mundo abierto**.
