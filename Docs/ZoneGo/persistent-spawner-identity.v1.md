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

`InspectAa10ZoneGoPacketVtables.py 39fe6188 39fe76b0` enlaza las dos tablas
tipadas con los serializadores/functors. El inspector informa sólo el prefijo
ejecutable de una ventana acotada; no presenta RTTI adyacente como métodos.
Esto complementa las llamadas/bytes verificados, no prueba gameplay por sí solo.

La investigación adicional de `0x36EDC0` y su constructor `0x36E720` identifica
el objeto del primer gate como **ZoneClient**, no como un objeto World.
El callback de Join `0x3648D0` no escribe directamente ese campo. El nombre y
el productor de ese modo deben cerrarse antes de derivarlo de un campo de Join
o del simple `instance_id != 0`; la clasificación XML actual de World no es
prueba suficiente de ese flujo nativo.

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
El filtro actual de World excluye por tanto estos mapas. No se alteró por
nombre de carpeta ni se convirtió este caso en una aceptación positiva.

`python -B Scripts/RunAa10ZoneGoPersistenceWorldProof.py --expect-empty` verifica
**ese gate negativo**: un lector TCP Python contrasta el XML, los candidatos
retail y la lista vacía real; después dos sesiones Go completan bootstrap con
cero filas en IDs de instancia independientes. El informe marca
`positive_persistent_bootstrap_accepted=false`. Sin argumentos exige la prueba
positiva, que continúa pendiente de corregir/cerrar la clasificación.
No crea NPCs, no envía ZoneLoaded, no expone puertos y verifica el drenaje.
Evidencia: `artifacts/zonego/persistence-world/proof-latest.json`,
`independent-wire.json` y `source/manifest.json`.

## Fronteras conservadas

La rama 3 sigue deshabilitada en el runtime Go. Falta aplicar esta lista antes
del primer tick de población usando la clasificación real del mundo (el filtro
XML actual no habilita Hadir), seleccionar
el miembro guardado y cerrar ownership/reservas, reintentos y aceptación de la
restauración completa. El SpawnOne nativo no equivale a rellenar un déficit de
uno mediante SpawnAllOnce. Tampoco se habilitan evento 9, AI o colisión.

La liberación del índice y el compartir miembros son mejoras de estructura;
todavía no constituyen una medición de ahorro de RAM de una Zone funcional.
