# Identidad del NPC en spawners persistentes

La lista WZ 0x005 guarda el NPC seleccionado dentro de un spawner de instancia.
El campo wire `type` no es el descriptor `spawnerType` del placement. Esta
distinción debe conservarse antes de conectar la restauración de actores Go.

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
Se conservan los bytes state recibidos; la futura aplicación debe tratar sólo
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

La rama 3 sigue deshabilitada en el runtime Go. Falta aplicar esta lista antes
del primer tick de población usando la clasificación ya cerrada, seleccionar
el miembro guardado y cerrar ownership/reservas, reintentos y aceptación de la
restauración completa. El SpawnOne nativo no equivale a rellenar un déficit de
uno mediante SpawnAllOnce. Tampoco se habilitan evento 9, AI o colisión.

La liberación del índice y el compartir miembros son mejoras de estructura;
todavía no constituyen una medición de ahorro de RAM de una Zone funcional.

## Siguiente implementación de restauración

Aplicar la lista una sola vez tras preparar el runtime y antes de su primer
tick/anuncio. Validar primero definición de mundo/Zone, modo 2, fase y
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

La aceptación posterior debe distinguir desconexión de retirada: el productor
World actual limpia mirrors al desconectar sin llamar a SetState(false), pero
CompleteRemove sí guarda la baja. Probar reentrada conservando NPC elegido,
segunda instancia independiente, baja persistida y drenaje final; no inferir
recuperación tras reiniciar World desde su caché actual en memoria.
