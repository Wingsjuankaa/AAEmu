# Catálogo compartido experimental ZGCAT001

Alcance: proyección completa de valores y columnas de **cinco tablas** del catálogo
estático AA10: `npcs`, `npc_spawners`, `npc_spawner_npcs`, `npc_groups` y
`npc_group_members`. No es el catálogo completo del motor ni su clausura de
dependencias. No incluye AI ejecutable, skills/effects/buffs, assets o geometría.
No habilita una Zone ni se usa como prueba de ahorro frente al nativo.

Fuente inmutable: `game_decrypted.sqlite3`, SHA-256
`87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f`.
El compilador y verificador abren la fuente con `mode=ro&immutable=1` y
`query_only=ON`. Se montan la SQLite y los scripts de sólo lectura en Docker.

## Layout binario

Enteros little-endian. Todos los valores ocupan ocho bytes; los nulls se indican
por separado y no equivalen a cero, cadena vacía ni un default de gameplay.

```text
magic[8] = "ZGCAT001"
u32 tableCount
por tabla:
  u16 nameBytes + UTF-8 name
  u32 rowCount
  u16 columnCount
  por columna:
    u16 nameBytes + UTF-8 name
    u8 kind (1=int64, 2=float64, 3=pool offset/length)
    u32 nullBitmapBytes (= ceil(rowCount/8)) + bitmap
    u64 dataBytes (= rowCount*8) + values
u64 utf8PoolBytes + pool
```

Bit `row % 8` de byte `row / 8`: 1 indica null. Tipo 3 contiene dos u32: offset y
longitud en el pool. Las cadenas se internan una vez por paquete. Los booleanos
almacenados en SQLite como `t`/`f` conservan sus cadenas; no se inventa una
conversión por el tipo declarado. Se retiene la afinidad y los tipos observados
en el manifest. Una columna íntegramente null usa kind 1 como placeholder.

Las filas se ordenan por `id`, único, entero y no negativo. Se rechazan BLOB,
mezclas numérico/texto, valores no finitos y promociones int64→float64 que pierdan
precisión. El loader verifica hashes, límites, IDs, tamaños, UTF-8 y referencias
al pool antes de devolver el catálogo. El SHA esperado es obligatorio.

Presupuestos iniciales del loader: 128 MiB de archivo, 64 tablas, 256 columnas
por tabla, 4.096 columnas totales y 2.000.000 filas por tabla. No son metas de RAM
por Zone ni límites de contenido del producto final; aumentar el alcance exige
revisar el formato y sus pruebas.

## Propiedad y arranque

Go hace una sola asignación acotada del archivo y conserva vistas privadas a sus
columnas y pool. La API no expone bytes modificables; los valores devueltos son
copias. Una misma instancia de `Catalog` se referencia desde varios contextos.
No se crean mapas por fila ni se repiten catálogos por Zone en esta prueba.

El compilador hace una pasada secuencial por tabla. La primera versión hacía
lecturas por columna: se detuvo únicamente ese contenedor propio por su coste
innecesario de I/O en el bind mount de Docker Desktop y se sustituyó por la
pasada secuencial. No se tocó ningún servicio existente.

La publicación usa un temporal pequeño dentro del directorio de salida y rename
atómico; conserva un único paquete final. El temporal recibe modo 0644 antes del
rename para que lo lea el worker no root. El primer smoke detectó el modo 0600
de NamedTemporaryFile; se corrigió y el test como UID 65532 pasó. No se cambian
permisos de la SQLite original.

## Verificación ejecutada

Paquete real parcial: 22.575.432 bytes (21,53 MiB), 67.848 filas y 142 columnas.
Pool UTF-8: 1.375.393 bytes y 48.449 cadenas únicas. Dos builds produjeron:
`3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7`.

El inspector Go en `scratch`, UID 65532, filesystem de sólo lectura y límite
128 MiB leyó el paquete y compartió una instancia entre 16 contextos de prueba.
Se compararon 426 valores de 15 filas distribuidas por las cinco tablas contra
la SQLite original: coinciden, incluidos nulls y tipos de almacenamiento. Estos
contextos **no simulan Zones** ni certifican coste de un mundo funcional.

Tests adicionales: precisión de enteros superiores a 2^53, cadenas UTF-8, nulls,
IDs duplicados, offsets inválidos, truncados, SHA erróneo, tamaño máximo antes de
asignar memoria y fuzzing. El fixture sintético ocupa 239 bytes, sin datos retail.

Reproducir todo, manteniendo una sola copia del paquete derivado:

```powershell
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog
```

Resultados fuera de Git: `E:/AAEmu/rama_10/artifacts/zonego/catalog/`.
El siguiente incremento debe cerrar más dependencias y geometría real; ninguna
cifra de este experimento reemplaza las puertas de comparación funcional F2/F6.
