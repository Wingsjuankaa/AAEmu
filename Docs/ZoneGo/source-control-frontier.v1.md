# Frontera de control de spawners: flags, torres y calendarios

Investigación nativa que alimenta la proyección compartida y la conexión gradual
del ejecutor Go. Continúa desde el [contrato de señales](spawner-signal-contract.v1.md)
y el [contexto de creación](spawn-context-lab.v1.md).

## Identidad de evidencia

Dedicate r575 x64, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `0x39000000`; SQLite autoritativa SHA-256
`87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f`.
Ghidra existente de sólo lectura y consultas SQLite inmutables en Linux Docker.
Sin ejecutar DLL ni copiar datos/proyectos completos.

Exports locales en `artifacts/zonego/native-population`:

| Archivo | Funciones/frontera |
| --- | --- |
| `decompile-fb2127ba3c.json` | Constructor `0x34A2D0`, además del serializador de contexto |
| `decompile-f3c2a56ebf.json` | `InitFromSpawnerParam`, `0x34A410` |
| `decompile-4fced4ebcb.json` | `LoadSpawners`, `0x34AD80`, y eventos de persistencia `0x349DC0` |
| `decompile-eb414de9da.json` | Inicialización de calendarios `0x335100`, reconstrucción de torres `0x35A140`, allocator `0x350410` |
| `decompile-a430c33501.json` | Iteradores `0xB326D0`/`0xB32710` y `QueueSpawnAll`, `0x343990` |
| `decompile-f6507bd94e.json` | Loaders de schedules/torres y asociaciones, Start/End de calendario |
| `decompile-737150cbb2.json` | Loader de programas `0xC85360` y copia de TowerDef `0xB47900` |
| `decompile-4f70024085.json` | Continue `0x335760` y handlers de calendario `0x364050`/`0x364070`/`0x364090` |
| `decompile-0eff62f62f.json` | Factories/lectores de las tres clases WZGameSchedule |
| `decompile-cc27cef02e.json` | Registro global de callbacks `0x36F740` |
| `decompile-80980f17aa.json` | Functors tipados Start/Continue/End `0x383990`/`0x383A40`/`0x383AF0` |
| `symbols-6f9d3d3f90.json` | Índice orientativo `GameSchedule TowerDef`; no prueba de instrucciones |

El último export contiene seis funciones, 2.222 instrucciones y 9.230 bytes de
código, 52 rangos de datos y 50 strings, contrastados exactamente con el PE.
Sus loaders son `0xB9C4D0`, `0xB9D1F0`, `0xC84A70`, `0xCD8CF0`;
Start/End son `0x3353B0` y `0x3357D0`.

## Orden observado

1. El constructor inicializa handler/active en true y torre/calendario en false
   (bytes `+0x160..+0x163`).
2. `InitFromSpawnerParam` aplica `activation_state` del descriptor. Si está
   activo prepara la cola de nacimiento; esto no demuestra que la cola vaya a
   ejecutarse después de todas las fases de carga.
3. `LoadSpawners` registra placements y, después de cargarlos todos, llama a la
   reconstrucción de torres y a la inicialización de calendarios, en ese orden.
4. La reconstrucción de torre usa plantillas de spawner para buscar los
   placements de esa Zone; marca los seleccionados como tower y active=false.
   Hay condiciones sobre programas y presencia de placements semilla que deben
   conservarse; unir sin condiciones todos los IDs de las tablas no equivale a
   reproducir esta fase.
5. La inicialización de calendario busca placements por la plantilla referida
   en sus enlaces. Envía primero evento 6 con razón 2 y después fija el flag
   gameSchedule. Start posterior envía evento 1/razón 2; End envía 6/razón 2.

Los gates nativos se aplican por separado: tower exige razón 1 y gameSchedule
exige razón 2. Si ambas marcas coinciden, ninguna razón satisface ambos filtros.
No convertir ese caso en una prioridad implícita entre torre y calendario.

Los estados persistentes son otra ruta: `0x349DC0` exige compatibilidad marcada
en `+0x158` y transforma estado recibido inactivo/activo en eventos 4/3.
No habilitar esta ruta por interpretar sólo el flag de activación del catálogo.

`QueueSpawnAll` (`0x343990`) recibe el spawner y el retraso de reintento, no el
contexto del evento. El ejecutor no debe propagar automáticamente contexto a
todas las apariciones sólo porque exista `SpawnContext`: cada rama necesita
conservar su camino de spawn inmediato, persistente o encolado.

## Asociaciones cerradas y datos disponibles

`LoadGameScheduleSpawnerDescs` (`0xCD8CF0`) lee exactamente
`id, game_schedule_id, spawner_id`. El registro de datos es un par u32:
schedule ID en +0 y spawner ID en +4. `LoadGameScheduleDescs` (`0xB9C4D0`)
lo asocia por schedule ID y guarda sus enlaces en el vector +0xD0 de la
nodo de descripción. Ese vector es el recorrido por la inicialización nativa.

`LoadTowerDefProgSpawnTargetDescs` (`0xC84A70`) lee
`id, despawn_on_next_step, spawn_target_type, spawn_target_id, tower_def_prog_id`.
El literal `NpcSpawner` se convierte en discriminador 1 y resuelve una
descripción de spawner; `DoodadAlmighty` se convierte en 2 y usa otro storage.
Un tipo desconocido registra error y produce target nulo/tipo 0.
La reconstrucción de torres sólo aplica su rama NPC al discriminador 1.

`LoadTowerDefProgDescs` (`0xC85360`) guarda el `tower_def_id` de la columna 7
en programa+0x1C. Asocia targets por el `tower_def_prog_id` del registro
target+0x10, y los incorpora al vector programa+0x60. El loader de TowerDef
asocia los programas por programa+0x1C al vector nodo+0x120. La columna
`target_npc_spawner_id` es la 16 de su SELECT y termina en descriptor+0xC8,
copiada por `0xB47900`: en el nodo del mapa es +0xE8, que consume la
reconstrucción. No confundir offsets de nodo y de descriptor.

El bloque de targets de los programas está dentro de la condición que exige
placements semilla en la Zone. Sin seed local no se marcan esos targets como
tower por esta ruta, aunque existan sus plantillas en el resto de las tablas.

Conteos de la SQLite fijada, incorporados a la proyección compartida de control:

| Tabla | Filas |
| --- | ---: |
| game_schedules | 922 |
| game_schedule_spawners | 1.240 |
| tower_defs | 177 |
| tower_def_progs | 584 |
| tower_def_prog_spawn_targets | 569 |

De los 1.240 enlaces de calendario, 85 no tienen padre en `game_schedules`;
ninguno referencia una plantilla de spawner ausente. Los programas de torre
y sus targets no tienen FK padre ausente en estas dos relaciones. Los targets
se reparten en 473 `NpcSpawner` y 96 `DoodadAlmighty`.
No clasificar esos 85 enlaces como control activo de calendario: el loader
nativo sólo añade un enlace si encuentra el padre en el mapa. Una proyección
debe registrar esa cobertura negativa y reproducir el filtro; rechazar todo
el catálogo por esos enlaces tampoco reproduce el comportamiento observado.
La causa histórica de los padres ausentes no se ha determinado.

El catálogo ambiental de cinco tablas no contiene estas asociaciones; la nueva
proyección de control las conserva en un pack separado y compartido. Las ventanas
horarias float de `npc_spawners` y los calendarios completos con fecha/día de
semana son contratos distintos; conectar el reloj horario no acepta por sí
solo la semántica de `game_schedules`.

## Autoridad del calendario en el World actual

`AAEmu.World/Core/Relay/GameScheduleRelay.cs` calcula los bordes con
`GameScheduleManager` y transmite Start/Continue/End mediante WZ 0x6A/0x6B/0x6C,
cada uno con cuerpo de cuatro bytes del schedule ID. `OnZoneLoaded` envía el
conjunto abierto como Continue; los broadcasts sólo seleccionan conexiones
en estado ZoneLoaded o posterior. El cuerpo lo escriben las tres clases de
`Core/Packets/Wz/WZWorldStatePackets.cs`.

Por tanto, el `Type=GameSchedule` del record genérico de eventos C# no prueba
que el calendario actual use ese camino. No sustituir ni corregir su relay
por deducción del nombre de ese enum. El contrato nativo descrito a continuación
no sustituye la prueba de integración por un perfil propio.
Los perfiles Go actuales no anuncian ZoneLoaded para obtener esos mensajes:
su aceptación de contexto/reloj no habilita la operación del calendario.

El export nativo de handlers confirma lectura u32 desde packet+0x10 y llamadas
a Start(false), Continue y End, respectivamente. Continue ignora un periodo
ya registrado y, si no existe, llama a Start(true). Start exige inicialización
terminada y una descripción existente, envía evento 1/razón 2 a los placements
asociados y registra el periodo en el conjunto activo. El bool sólo cambia
`Started`/`Continued` en el log del cuerpo exportado.

Las factories `0x37C330`/`0x37C410`/`0x37C4F0` confirman las clases Start,
Continue y End y sus opcodes por defecto 0x6A/0x6B/0x6C. Los lectores
`0x386600`/`0x386690`/`0x386720` consumen el campo con el slot u32 +0x80 del
serializador. El registro global `0x36F740` vincula los tres callbacks anteriores
mediante los functors tipados de cada clase. Estos exports cierran el enlace
de cuerpo/clase/callback; no se ha habilitado un decoder nuevo en Go por esta
inspección.

## Trabajo antes del ejecutor

La inspección adicional de la retirada protegida aún no cierra el significado
del estado virtual 2. `0x258710` obtiene un objeto desde Unit+0x8548 y su slot
virtual +0x3E0; el caller de retirada sigue la cadena virtual +0x1C8/+0x40/+0x80.
No basta para llamarlo estado de combate. Los exports verificados
`native-population/decompile-615cdf5487.json` y
`native-population/symbols-aba4305e94.json` conservan getter y símbolos RTTI
como punto de continuación, sin activar esa excepción en Go.
`native-population/decompile-ffc23677be.json` confirma además que el constructor
de Unit `0x261E30` pone ese puntero a cero; `0x261F80` es su destructor.
Los constructores ServerUnit no cierran la asignación posterior de la interfaz.
Ese valor inicial no demuestra el estado de un NPC ya conectado al motor.

La proyección, clasificación de todas las escenas y aplicación del arranque
controlado ya tienen implementación y pruebas en
[control compartido v1](source-control-shared.v1.md). La cobertura negativa
también retiene 20 placements sin plantilla y cuatro sin miembros. Los puntos
siguientes conservan el trabajo de conexión/aceptación pendiente.

- Aplicar los nueve planes sin perder reservas pendientes, contexto de lote,
  barreras de generaciones y propiedad de World.
  El [primer ejecutor conectado](spawner-signal-execution.v1.md) implementa
  1/2/4 y retirada ordinaria 6. Las [apariciones inmediatas](immediate-spawner-lab.v1.md)
  conectan 5/7/8; persistencia 3, grupos parciales 9 y retirada protegida conservan
  su aceptación pendiente.
- Cerrar la excepción de retirada por estado virtual 2/buff 10, grupos parciales,
  autoridad del calendario, expiración y efectos del creador.
- Probar el ejecutor con World aislado antes de aceptar waves/skills. Las
  pruebas de dos NPCs, el decoder y el plan puro no son esa aceptación.
