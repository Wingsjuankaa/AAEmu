# Aparición inmediata de población por señales 5, 7 y 8

Continúa la [ejecución de señales](spawner-signal-execution.v1.md), conservando
los gates por razón y las generaciones pendientes. El worker sigue siendo de
laboratorio: no anuncia ZoneLoaded ni acepta todavía el conjunto completo de
mecánicas, calendarios, persistencia o AI de una Zone.

## Contrato y representación Go

Dedicate AA10 r575 x64, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `0x39000000`. `OnEvent` RVA `0x349800`, `SpawnAllOnce` `0x349730` y
`Spawn` `0x348AF0` están exportados/verificados en
`native-population/decompile-25a4391c4f.json`, `decompile-59e063edb8.json`
y `decompile-f3c2a56ebf.json`.

SpawnAllOnce limpia la cola, calcula máximo menos reservas e intenta cada unidad
hasta diez veces ante fallo síncrono. Llama directamente a Spawn(force=1,
eventContext, retry=0), sin pasar por el throttle, deadline o ventana de Update.
El rechazo asíncrono de World no es ese fallo síncrono.

| Evento | Acciones implementadas |
| --- | --- |
| 5 | Activa, retira salvo razón 4, limpia la cola, cubre el déficit inmediato y queda inactivo. |
| 7 | Activa, limpia la cola, cubre el déficit inmediato y conserva active. |
| 8 | Activa, limpia la cola, cubre el déficit inmediato y queda inactivo. |

El controlador separa `ClearQueue`, `SetActive` y `BeginImmediate`. Este último
reserva sólo unidades vacantes, sin añadir un segundo scheduler ni un temporizador
por actor. Las unidades pendientes cuentan contra el máximo. Una señal llena no
repite sus anuncios; razón 4 conserva también los IDs ya vivos.

`announceUnit` comparte la preparación/commit de propiedad entre cola e inmediato:
muestreador, slots, nueva identidad de grupo y reserva del controlador. Los hijos
de un grupo reciben una única copia inmutable de contexto por lote. El observer
recibe otra copia por valor; no puede modificar la correlación pendiente. Las
apariciones encoladas continúan usando contexto ambiental vacío.

`retirePlacement` centraliza la retirada usada por 5/6. Una solicitud aún sin
respuesta no cede su slot: se retira su creación tardía y sólo entonces cierra
su unidad. El déficit inmediato se calcula con esas reservas aún presentes;
no se añaden apariciones diferidas con el contexto del evento para compensarlas.

El presupuesto de reintento es acotado y observable. Los errores Go previos al
commit usan la política corta existente; un fallo de invariantes después del
commit es terminal. Esto no acepta la clasificación completa de fallos físicos
nativos (1/60/600 s), ni suspensión, raycasts o ajuste de altura del motor, que
siguen fuera del perfil. El catálogo/geometría admitidos se validan antes de
ejecutar. Los contextos no soportados y agotamiento de namespace se rechazan
antes de retirar población existente.

## Prueba viva y negativos

`RunAa10ZoneGoSignalWorldProof.py --immediate` usa el mismo puente TCP Linux y
World privado que el ensayo de control de colas. Inyecta trece comandos:
`8,7,5,5,8,6,7,2,6,5,4,8,5`. Los inputs derivan del escritor C# enlazado, con
dos transformaciones declaradas: razón nativa 4/u32 en los comandos 3 y 10,
y lifetime=60 s, superior a la duración de la prueba. No se atribuyen esos bytes
derivados al escritor actual ni a tráfico producido por World.

El placement real 113075/NPC 13012 nace cuatro veces con IDs distintos. Se
comprueban reemplazo con retirada, conservación por razón 4, máximo completo,
active final de cada rama y handler cerrado. Ambos tipos de creador conservan
sus campos anchos y se coteja el contexto con un decoder Python independiente;
World debe devolver snapshots que satisfagan la correlación Go.

El primer pase creó/retiró 515 NPCs, sin rechazo ni huérfanos. La observación API
de World es independiente del log del worker. Lifetime, muerte de creador,
aggro, facción efectiva y expiración aún no se aceptan por transportar sus campos.

Los tests cubren grupos de varios hijos, respuestas tardías durante reemplazo,
rechazos asíncronos sin reintento inmediato, ventana cerrada, contexto inválido
sin mutación y contadores de capacidad. El nuevo fuzzer interleva creaciones y
rechazos, señales y pasos verificando slots, reservas y ocupación de grupos.
Los negativos Python rechazan pérdida de contexto, doble presupuesto y drenaje
incompleto. El wrapper añade `-WithImmediateSignals`.

El pase consolidado corregido pasó 27 etapas, 22 fuzzers y 42 tests Python,
incluyendo controles previos, nacimiento/reposición selectiva, regresión larga
y reloj 178/179 con captura independiente. El worker aceptado es
`sha256:55bc6894b420c4ac1faa7ec64c17645c5b7636af7c094d8d74b9e9daa3a2a6ca`;
World conserva imagen y proceso. Artefactos reemplazables:
`artifacts/zonego/immediate-world/immediate-world-proof-latest.json` y su checkpoint.

El primer consolidado se detuvo por WinError 5 al reemplazar un archivo de órdenes
que leía el contenedor desde el bind mount Windows. No se acepta ese intento:
sus logs y manifest están en `immediate-world/failed-share-command` (unos 2,7 MB,
sin copias de cliente, base o repositorio). Se verificó drenaje tras el fallo.
Las órdenes ahora se publican mediante `docker exec` en un tmpfs Linux de 128 KiB,
con un archivo inmutable por secuencia y rechazo de duplicados. El puente verifica
el transporte y conserva su audit. La limpieza tolera la carrera normal entre
inspect/stop y AutoRemove, exige que termine el proceso propio y confirma la
desaparición del contenedor. La repetición focalizada pasó con 515 retiradas y
cero huérfanos; el consolidado verde incorpora y verifica esta corrección.

## Por qué la rama 3 sigue separada

La rama persistente llama Spawn(force=1, context=null, retry=0) una sola vez;
sólo el éxito desactiva active y cierra el handler. No usa el presupuesto de
SpawnAllOnce, y el cuerpo de Spawn no aplica un máximo de población. Sustituirla
por «una unidad del déficit» cambiaría su comportamiento cuando ya está lleno.

El nuevo export verificado `native-population/decompile-62895a54f7.json`, RVA
`0x33ED40`/CanSaveInstanceSpawner, cierra el predicado que marca +0x158 durante
Init: valor global de modo en +0x8C igual a 2, bit 0x2 del descriptor+0x60,
máximo 1 y ausencia de miembros grupo. No se deduce el modo del Join Go por
coincidencia numérica. La investigación posterior cerró su productor en Init:
modo dedicado 3 para `main_world` y 2 para los otros mundos resueltos.
El perfil persistente ahora restaura en la fase vacante de capacidad uno,
compartiendo buffers/leases, sin habilitar el evento 3 arbitrario con población
existente. Evento 9 y retirada protegida por estado 2 permanecen pendientes,
al igual que AI, colisión y benchmark funcional completo.

La ruta de restauración `0x349DC0` (`decompile-4fced4ebcb.json`) recorre registros
nativos de 12 bytes: ID en +0, estado leído en +4 y un u32 en +8 que copia al
spawner+0x15C antes del evento 3. Spawn compara ese override con IDs de miembros
NPC, antes del muestreo ponderado. No debe sustituirse automáticamente por el
template del spawner. La discrepancia observada en el catálogo C# anterior quedó
cerrada siguiendo el lector/normalizador nativo y el productor de estado World:
`PersistentSpawnerEntry.Type` conserva el template NPC elegido, con cero como
valor inicial. El orden wire confirmado sigue siendo `id u32, type u32, state u8`;
no se confunde con el padding/orden del registro en memoria nativa. Véase
[contrato e integración actuales](persistent-spawner-identity.v1.md).
