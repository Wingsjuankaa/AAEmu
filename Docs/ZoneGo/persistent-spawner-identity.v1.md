# Identidad del NPC en spawners persistentes

La lista WZ 0x005 guarda el NPC seleccionado dentro de un spawner de instancia.
El campo wire `type` no es el descriptor `spawnerType` del placement. Esta
distinción se conserva en el perfil de restauración de actores Go.

## Clausura nativa

Dedicate r575 x64, base `0x39000000`, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`.
Exports en `artifacts/zonego/native-population`, contrastados con el PE exacto;
Ghidra existente de sólo lectura en Linux Docker, sin ejecutar el juego ni
copiar el proyecto completo. Las direcciones de la tabla son RVA.

| Export | Evidencia |
| --- | --- |
| `decompile-8d0799ea68.json` | `0x365A20`: last/count u8, máximo 100, registros nativos de 12 B; functors `0x376C50`/`0x376D30` usan este serializador |
| `decompile-5768c19f9a.json` | `0xB13390`: id u32 en +0, type u32 en +4, state u8 en +8; 9 B por registro en wire |
| `decompile-dba703c470.json` | Binder `0x37F8D0` y callback `0x362DF0`: pasa el array recibido a `0x345F20`; last abre el gate |
| `decompile-ffea4e1f2b.json` | `0x345F20`: añade en orden, reordena a id/+0, state/+4, type/+8; **sólo state=1 es activo**; no transforma type |
| `decompile-4fced4ebcb.json` | `0x349DC0`: exige compatibilidad +0x158; inactivo envía evento 4; activo copia type a +0x15C y envía evento 3 |
| `decompile-f3c2a56ebf.json` | `0x348AF0`: busca un miembro de tipo NPC cuyo descriptor ID coincida con +0x15C; si no hay coincidencia continúa con la selección habitual |
| `decompile-62895a54f7.json` | `0x33ED40`: campo `ZoneClient+0x8C == 2`, save_indun, máximo 1 y ningún miembro grupo |
| `decompile-2ea0fe8aa9.json` | Init `0x3654B0`: modo 1 fuera de dedicate; en dedicate compara el nombre real del mundo con `main_world`, asignando 3 al principal y 2 a los restantes |

`InspectAa10ZoneGoPacketVtables.py 39fe6188 39fe76b0` enlaza las dos tablas
tipadas con los serializadores/functors. El inspector informa sólo el prefijo
ejecutable de una ventana acotada; no presenta RTTI adyacente como métodos.
Esto complementa las llamadas/bytes verificados, no prueba gameplay por sí solo.

La investigación de `0x36EDC0` y su constructor `0x36E720` identifica el objeto
como **ZoneClient**. El inicializador `0x3654B0`, llamado desde `0x332A70`,
cierra su productor: consulta `sv_map`, resuelve el mundo y compara su nombre
real con el literal `main_world`. Fuera de dedicate escribe 1; en dedicate
escribe 3 para el principal y 2 para los demás. Los casos 1/3 abren por sí mismos
el bit 2 del gate de arranque; el caso 2 espera el último WZSpawnerList.
El XML `isInstance`, el ID de instancia y la presencia de una fila IndunZone
no seleccionan ese campo. IndunZone sigue siendo contexto de contenido.

El export verifica 122 instrucciones/528 bytes, cuatro rangos de datos y cuatro
referencias a strings, incluido `main_world`, contra el PE. El descubrimiento
acotado de stores revisó 3.784.077 instrucciones de 84.880 funciones y produjo
242 candidatos; cada candidato requiere comprobar su receptor. Las coincidencias
de un offset por sí solas no prueban que pertenezca a ZoneClient. Herramienta:
`InspectAa10ZoneGoNativeField.py ... --global-stores`, con proyecto existente
read-only, presupuesto de instrucciones/salida y sin análisis automático.

## Corrección World y almacenamiento Go

`ZoneNpcSpawnerCatalog` separa el descriptor de aparición, los miembros NPC
permitidos y la fila wire. Un estado inicial usa NPC=0 para dejar la selección
habitual sin un NPC forzado. Una aparición válida guarda `SpawnNpc.TemplateId`;
una muerte conserva ese mismo NPC y cambia state a cero. Rechaza placements,
descriptores o miembros ajenos sin cambiar el estado guardado. Los arrays de
miembros se comparten entre placements de un descriptor dentro del catálogo.

Las claves siguen siendo instancia/Zone/placement. Destruir una instancia
elimina su estado antes de reciclar su ID; invalidar una Zone elimina su caché
y estados. Este almacén continúa siendo **memoria de World**, sin persistencia
nueva en base de datos ni recuperación tras reiniciar World.

World clasifica ahora el catálogo por el nombre resuelto del mundo, dentro de
su rol de servidor dedicado: `main_world` envía vacío y los restantes mundos
pueden incluir los descriptors save_indun/máximo 1/sin grupos. No se usan prefijos
de carpeta ni se deduce el modo del flag XML. Los nombres canónicos r575 que
acepta el parser Go son ASCII minúsculo; las variantes de mayúsculas no forman
parte de esta aceptación.

Go conserva el orden de llegada de chunks/filas en un slice. Durante la carga
mantiene un índice de IDs para rechazar duplicados atómicamente; al recibir
last=1 libera ese índice. `PersistentSpawners` sólo entrega un snapshot separado
cuando la lista es final. Nunca expone el buffer retenido ni una lista parcial.
Se conservan los bytes state recibidos; la aplicación debe tratar sólo
el valor 1 como activo, conforme al consumidor nativo.

## Pruebas reproducibles

`AA10ZoneGoPersistenceProbe` enlaza los fuentes de producción del catálogo,
parser SpawnNpc, paquetes y enum BaseUnitType. Usa datos/conexiones sustitutos
explícitos: no carga un Game completo ni afirma restauración de una mazmorra.
Comprueba selección NPC distinta del descriptor, muerte por raw SpawnNpc,
aislamiento de dos Zones/instancias, reciclado, invalidación, opt-out, exclusión
del mundo abierto y tres chunks reales para 201 filas. El catálogo anterior
falla la comprobación de identidad inicial; la versión corregida pasa.

El wrapper `Scripts/Test-Aa10ZoneGo.ps1` construye/ejecuta este probe en Linux y
regenera el fixture pequeño de Go. Go prueba orden, enteros altos, estado no
booleano, ownership, límites, final vacío, duplicados entre/dentro de chunks y
recuperación tras rechazar un chunk; fuzzing mezcla un primer chunk válido con
un segundo arbitrario. No se acepta mutación parcial al rechazar.

La primera comprobación real privada de Zone 241 (`instance_hadir_farm`) falló:
183 placements contienen 172 candidatos save_indun/máximo 1/sin grupos, pero
World envía cero filas. La auditoría del fallo se conserva en
`artifacts/zonego/persistence-world/first-positive-attempt-*`; el stderr detallado
de aquel primer intento no quedó retenido. El harness ahora guarda también
stdout/stderr de futuros fallos antes de limpiar sus contenedores.

La lectura dispersa de los XML retail de Hadir normal/difícil (16.106 bytes en
total, PAK de sólo lectura sin cambios) confirma `isInstance="0"` en ambos.
El filtro XML anterior de World excluía por tanto estos mapas. Su prueba negativa
se conserva en `before-instance-classification`; la corrección usa el nombre de
la definición resuelta, según el inicializador nativo, no el de una carpeta.

`python -B Scripts/RunAa10ZoneGoPersistenceWorldProof.py` exige la prueba positiva:
un lector TCP Python contrasta cada fila con SQLite/placements; dos sesiones Go
usan `world-persistent-bootstrap-lab-v1`, validan el XML por SHA/Zone y publican
una única copia separada de la lista completa para cotejar identidad, orden y
modo. El reader comparte una definición inmutable entre las sesiones y sólo
retiene nombre/flag XML/IDs de Zone, sin copiar el árbol de celdas/sectores.
El flag `--expect-empty` queda para reproducir exclusivamente el gate XML viejo;
debe fallar contra el World corregido, sin convertir ese caso en aceptación.
No crea NPCs, no envía ZoneLoaded, no expone puertos y verifica el drenaje.
Evidencia: `artifacts/zonego/persistence-world/proof-latest.json`,
`independent-wire.json` y `source/manifest.json`.

## Fronteras conservadas

El evento 3 arbitrario durante la simulación sigue deshabilitado. La aplicación
de la lista tiene una fase de arranque vacante/capacidad uno, separada y probada,
sin convertir SpawnOne en un relleno de déficit mediante SpawnAllOnce. Quedan
los fallos de preparación física y sus reintentos nativos; el perfil termina
sin transmitir un batch parcial si una preparación inesperada falla.
Tampoco se habilitan evento 9, AI o colisión.

La liberación del índice y el compartir miembros son mejoras de estructura;
todavía no constituyen una medición de ahorro de RAM de una Zone funcional.

## Restauración de actores en el arranque

Se aplica la lista una sola vez tras preparar el runtime y antes de su primer
tick/anuncio. Se validan primero definición de mundo/Zone, modo 2, fase y
compatibilidad de cada placement; conservar el orden y contar entradas que el
nativo descartaría como incompatibles. Estado distinto de 1 envía la semántica
de evento 4; estado 1 fija el NPC guardado y ejecuta un SpawnOne con contexto
vacío. El sampler debe poder seleccionar ese miembro antes de sortear pesos,
con fallback habitual cuando no exista, sin duplicar el catálogo por placement.

La capacidad uno/vacante debe ser una precondición de esta fase, no una
sustitución silenciosa del SpawnOne forzado por SpawnAllOnce. Mantener cerrado
el evento 3 arbitrario cuando ya hay población y las clasificaciones de fallo
de geometría aún no aceptadas. Compartir leases, reservas, generaciones y
retirada con el ejecutor actual.

El perfil `world-persistent-lifecycle-lab-v1` comparte el sampler y ejecutor de
anuncios/leases/slots con los otros perfiles, conservando la selección ordinaria
si el NPC guardado no es miembro. El override se escribe antes del gate de
eventos sólo para estado 1; los demás estados pasan por clear/disable, sin copiar
ese override. Hay preflight sin mutación para duplicados/capacidades no
implementadas, rechazo de aplicación tardía/repetida y cierre de respuestas
pendientes después de Stop. Un fuzzer adicional verifica ownership y drenaje.

`RunAa10ZoneGoPersistentLifecycleProof.py` distingue desconexión de retirada:
World limpia mirrors al desconectar sin llamar a SetState(false), mientras
CompleteRemove sí guarda la baja. En dos **WorldInstance reales** de Hadir
(IDs devueltos por el factory, no IDs arbitrarios de sesión), se comprobaron
172 filas: 81 activas y 91 inactivas. La fase inicial crea 81 NPC; una muerte
intencional del proceso conserva sus identidades en la caché de World. La
reentrada usa otra semilla y conserva cada template NPC elegido; otra copia simultánea
recibe sus filas iniciales independientes. La observación API de World contrasta
cada NPC, ID, OwnerInstanceId y TransformInstanceId. La retirada explícita de
ambas copias deja su siguiente reentrada sin actores. Son 243 creaciones entre
las fases, con drenaje final de conexiones, mirrors, slots y copias propias.

El auxiliar C# de laboratorio está deshabilitado por defecto y acotado a dos
copias de la definición Hadir retail; exige ausencia de jugadores, peers y
mirrors para crear/borrar. Sólo elimina referencias creadas por él, no ejecuta
SpawnAll ni inicia ZoneHost. RemoveWorld invalida la caché persistente y Dispose
libera la copia/ID. Dispose cancela los ticks de TransferManager, GimmickManager
y SphereQuestManager y la tarea periódica de SlaveManager. El probe
enlaza el gate real con asignación/peers/jugadores sustituidos y comprueba 22
condiciones, incluida concurrencia. La integración separada usa World real.

Evidencia: `artifacts/zonego/persistent-lifecycle/proof-latest.json`, snapshots y
logs de las tres fases. Es recuperación desde la memoria de World, no desde
base de datos ni después de reiniciar ese proceso. La población ordinaria queda
suspendida en este perfil; no se inventa un reloj local para Hadir ni se afirma
equivalencia funcional de la mazmorra o ahorro de RAM.

La aceptación incluye recolección real mediante referencias débiles después de
retirar las copias. La primera versión dejó dos copias con NPC retenidas, aunque
ya no figuraban en WorldManager. El grafo GC identificó dos rutas fuertes desde
`SkillTlIdManager.AssignedUnit` hasta NPC y su ParentWorld: ReleaseId liberaba el
bit de ocupación y conservaba el actor. Ahora limpia esa referencia bajo el
mismo lock. El probe del asignador usa el código de producción con actores
sustituidos: conserva dueños activos y recolecta los liberados, también después
de recorrer todo el rango de IDs; el código previo falla en esa misma prueba.
La prueba de integración en World real pasó 243 creaciones y recolección de
ambas copias con `a55ddc5b...`; la imagen final `940d9610...`, sin el diagnóstico
temporal, repitió el resultado con cero copias retenidas. El checkpoint del
incremento registra la validación consolidada y sus límites.

El primer grafo estaba truncado en diez millones de nodos y no servía para
descartar referencias. El análisis positivo usó dotnet-gcdump 10.0.750501 en Linux,
con copia del recolector modificada sólo para permitir veinte millones de nodos
y un búfer EventPipe de 2 GiB. Contuvo 19.885.515 nodos y ocupó 396.884.444 bytes;
no fue un dump completo del proceso. Las rutas positivas se guardan en
`artifacts/zonego/managed-memory/retention-cause.json`. La ausencia en un grafo
no demuestra recolección: el gate final usa referencias débiles en World.
