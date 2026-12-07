# Bloque voxel archivado → contenedor CGF verificado

`DecodeVoxelBlockCGFLab` añade una capacidad de laboratorio explícita: desde un
bloque ya indexado de tipo6, comprueba su SHA256, decodifica el formato observado
`u32LE outputLength + un stream zlib`, comprueba el SHA256 de salida y valida el
contenedor CGF raw. No cambia los perfiles de placements ni admite geometría,
colliders, materiales, poses, consultas World o una carga activa nativa.

## Evidencia y alcance

El experimento independiente Python de55 comprobó **419/419** bloques reales:
longitud exacta, EOF, checksum y ausencia de datos pendientes/extra. Todas las
salidas validan como CGF745/FFFF0000 de11chunks. Dossier privado
`native-navigation/voxel-zlib-dataset-probe/validation.json`, SHA256
`90d8e2bbffc3ddb64efa0c554367be4e7dfe3a55236f948ff7d07b9ceae41e10`.
Su corpus `block-results.v1.json` tiene SHA256
`9fb626acd7a315f7a8254bdfc7cea328cccce3cdf96a355ff62ccdbd45a1d432`.
Son datos de archivos retail y una derivación portátil; no capturas de DLL.

El wrapper original301bfdb0 demuestra que el primer u32 se usa como capacidad/
longitud solicitada de salida. El backend se invoca por virtual+448; su codec,
tolerancias y efectos siguen **Unknown**. Que zlib reproduzca exactamente el
dataset no prueba identidad con ese backend ni que la rama activa seleccione
todos los bloques. Se mantiene separado el cierre de gramática SkipArchive54.

Los419 outputs contienen una referencia archivada Node11→Mesh10→Physics9 en
slot0, pero materialID0 y flags físicos0x100040 pertenecen a contratos separados.
Esta API no llama a un binder, decoder físico, renderer o finalizador. El tipo
retornado `*CGF` representa un contenedor raw verificado, no `PhysicsReady` ni
`NativeEligibility`. No convierte una falta/error de stream en NoGeometry.

## API y procedencia por valor

```go
DecodeVoxelBlockCGFLab(
    p *CompiledPlacements, row, block int,
    expectedBlockSHA, expectedCGFSHA string,
) (*CGF, VoxelBlockCGFProvenance, error)
```

`row` es la fila del índice de placements; `block` es el ordinal archivado de
ese registro voxel, no un ID de parte nativa. Se rechazan nil/zero, índices
negativos/fuera de rango, otro tipo de placement o un count sin bloques.
Ante cualquier error devuelve `nil`, procedencia completamente cero y un error
que incluye `ErrVoxelBlockCGF`. Los errores del parser CGF se conservan envueltos.

`VoxelBlockCGFProvenance` no contiene punteros, slices ni strings:

| Campo | Alcance |
| --- | --- |
| SourceCellSHA256 / SourceCellBytes | Identidad verificada del object.dat propietario |
| PlacementRow | Fila solicitada del índice |
| Record | Node, offset de archivo/typeword, offset relativo a payload, kind y bytes |
| Block | Ordinal, offset del length y span de datos relativos al cuerpo |
| BlockFileOffset | Inicio del bloque en object.dat: u32LE de longitud de salida seguido de zlib |
| DeclaredCGFBytes | Longitud de salida admitida |
| BlockSHA256 | SHA de todo el bloque, incluidos los cuatro bytes de longitud |
| CGFSHA256 | SHA del contenedor completo producido |

Offsets del cuerpo comienzan después del typeword4B del registro. Los offsets
de archivo son relativos al object.dat, no al Pak ni a coordenadas del mundo.
Ambos SHA esperados son obligatorios, hex64, y se comparan como32bytes; el case
hex no cambia su valor. Un SHA del bloque0 no autoriza el bloque1.

## Límites, lectura exacta y dueño

El perfil acota cada bloque comprimido a **4MiB**, límite portátil adicional
que cubre las419 muestras, no un máximo atribuido al nativo. La longitud LE debe
ser al menos20B y como máximo `MaxCGFBytes` (64MiB). El parser raw exige luego
los rangos/tabla reales del contenedor y máximo10.000chunks.

Se resuelven `RawBody` y `VoxelBlockSpan` sobre el dueño inmutable, se comprueban
sus spans con aritmética ancha y se crea sólo una vista privada del comprimido,
con capacidad recortada al final del bloque. No se copia ese input ni se presta
su slice. Su SHA se verifica **antes** de crear el codec y reservar output.

`bytes.Reader` implementa `io.ByteReader`: permite comprobar el remanente sin
que un buffer de lectura oculte bytes extra. Tras abrir zlib se hace una sola
reserva `make([]byte, declared)`, `io.ReadFull` y un probe adicional de1byte.
Sólo se acepta probe `0,io.EOF`, que obliga a finalizar/verificar checksum;
además se exige `Close` sin error y reader sin bytes restantes. No se usa
`ReadAll`, crecimiento de output, flush expansivo, multistream ni fallback a
gzip/raw-deflate. Un output mayor/menor, stream truncado, checksum inválido,
suffix o segundo stream falla aunque el SHA de salida parezca autorizado.

Se verifica SHA del output antes de `parseCGFOwned`. El CGF retiene ese único
buffer nuevo y su índice compacto de8B/chunk. El codec sí tiene su memoria de
trabajo propia; la API no promete una sola asignación total. El resultado y la
procedencia no retienen la celda, la cabecera densa198.775B ni el comprimido
padre. Mientras el caller conserve `p` o sus vistas, aquéllos siguen reteniendo
la celda por su contrato independiente. Cada decode solicitado crea un CGF;
no hay cache global, deduplicación ni owner mutable compartido.

El output raw puede incluir streams visuales; no es el diseño final de un
catálogo geométrico compacto. No se instancia todo el dataset para obtener un
contenedor ni se infieren costes Go a partir del loader nativo. Una política de
cache/dedup, perfiles físicos y selección de fuentes requiere otra unidad.

## Validación de autor

Contexto RAM HEAD54 `16fa0ab7c7d176bd831351810f05b76fd718d975` más exactamente
`voxelcgf_lab.go` y su test:251archivos/1.966.080B. Docker Linux Go1.27.4
pinneado, CPU2/RAM1GiB, sin red y raíz RO; otros WIP de Root no se incluyeron.

Tres tests focalizados sintéticos pasan sin SKIP. Dos CGF sintéticos744/745
ejercitan IDs negativos/desorden de tabla, versiones raw/highbit y payloads
desconocidos sin promoverlos a física. Se comprueban procedencia contextual,
fallo atómico, nil/índices/counts vacíos, hashes cruzados y buffers separados.
Diecisiete subcasos de streams cubren rawCGF, gzip/raw-deflate, tamaño0/19/
sobre64MiB, input sobre4MiB, longitudes declaradas menor/mayor, checksum
corrupto/truncado, suffix, multistream y salida noCGF. También se exige rechazar
un output noCGF autorizado con su SHA correcto. Las mutaciones de caller y las
lecturas concurrentes no alteran source/output; el resultado sigue válido tras
soltar/mutar el source privado en el test y forzar GC.

`go vet ./internal/geometry` pasó. `FuzzVoxelBlockCGFLab` pasó25.395ejecuciones
en6,008s con5s solicitados y dos workers. Su presupuesto adicional de fuzz
limita input a4KiB y output declarado a1MiB para no gastar64MiB repetidamente;
no modifica los límites públicos ni afirma explorar cada output64MiB.

Un test de originales separado se ejecutó dos veces, con celdas retail
006_012 y007_012 sólo en memfd sellados, UID65532, sin guardar payloads. Verifica
sus SHA/MD5 de entrada y el corpus Python fijado por SHA. Los **tres bloques**
seleccionados, incluidos block0/block1 de una misma celda, y sus33chunks
coinciden en SHA, tamaños, headers, IDs, tipos y spans. Se leyeron3.220.163B más
footer1.024B; el Pak quedó estable. No se presenta este test como un pase Go de
419bloques: esa integración completa corresponde a un proof posterior.

El corpus externo usa `ZONEGO_VOXEL_CGF_CELL`, `ZONEGO_VOXEL_CGF_CELL_SHA` y
`ZONEGO_VOXEL_CGF_CORPUS`. Si no se proporcionan, sólo ese test opcional se omite;
el runner de autor lo ejecutó explícitamente sobre las dos fuentes. Se guardan
logs/timings, el manifest de contexto y hashes en
`native-navigation/portable-voxel-cgf-lab`; no hay nuevos fixtures CGF completos,
bloques comprimidos ni salidas descomprimidas persistidos.
