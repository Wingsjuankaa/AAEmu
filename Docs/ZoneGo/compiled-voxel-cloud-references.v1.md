# Referencias Voxel y Cloud archivadas — perfil v1

`IndexCompiledPlacementsVoxelArchiveLab` indexa explícitamente tipos1/2/9/11/13/6/14
en un `CompiledObjectCell` verificado. Conserva cabeceras y bloques opacos;
no construye grids voxel, clouds, meshes, colliders ni entidades. La parte tipo6
es el perfil **ArchivalVoxelSkipV5**, no una aceptación de su cargador activo.
Los tres perfiles anteriores1/9,1/2/9 y1/2/9/11/13 siguen rechazando6/14.

## Fuente original y gate activo

Autoridad: `cry3dengine_dedicate.dll` AA10 r575, SHA256
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`,
base0x30000000. Dispatcher0x30225050 selecciona6→0x302225c0 y14→0x30224170.
`_LoadVoxelObject` y `_LoadDistanceCloud` son literales originales. La evidencia
privada de `compiled-placement-type6-14-frontier/validation.json` tiene SHA256
`5e3c9fdc4ea06524f967d587d7ff9fb68b1e016789c3a96b2139abdc7f544ade`.

La frontera posterior del parser activo está sellada en
`compiled-placement-voxel-active-parser-frontier/validation.json`, SHA256
`e72d2b5f1f5e9ce76146b49a11e962c671bb9711cfb4edeab5fd535f99888786`.
Demuestra inicialización fresca y almacenamiento de longitudes, pero la llamada
condicional0x301bf950 puede alterar el vector runtime. Por tanto sigue
**Unknown** la igualdad de avance entre archivo/skip y todo camino activo.
No se deduce del éxito de este lector ni del censo Python. No se ejecutó DLL
para desarrollar o validar estas pruebas.

## Layout y restricciones portátiles

Todos los offsets siguientes son relativos al **cuerpo**, después del typeword4B.

| Región | Tipo6 Voxel | Tipo14 Cloud |
| --- | --- | --- |
| Cabecera fija |198.775B,0x30877|79B,0x4f; no cola adicional |
| Registro mínimo con typeword |198.779B|83B |
| Versión |i32LE en+0x27, exige exactamente5|Sin gate añadido de versión |
| Flags |byte+0x43, todos los bits preservados|No se inventa un campo flags |
| Bounds |6words raw32 desde+0|6words raw32 desde+0 |
| Otras referencias expuestas |Cabecera opaca compartida|PositionBits+0x27/+0x2b/+0x2f;6words+0x33..+0x47; MaterialIndex i32+0x4b |

Con `FlagsRaw&0x20==0`, tipo6 termina en la cabecera fija y **no tiene word de
count**. Si el bit está presente, sigue un `BlockCountRaw i32LE` y sólo se
recorren bloques cuando count>0. Cada bloque es length i32LE no negativo seguido
de esos bytes opacos. Count0 o negativo conserva el word y consume cero bloques.
Eso no prueba reserva/carga activa nativa exitosa. Una longitud negativa se
rechaza: el perfil portable monotónico no reproduce el cursor nativo hacia atrás.

Se valida cabecera antes de leer flags/count. Se usan u64 para offsets y sums,
con count positivo limitado inicialmente por remaining/4 antes del bucle, y
cada length/span se comprueba contra el payload del **nodo actual**. El buffer
privado ya está acotado por `MaxCompiledCellBytes`; sólo después de validar todo
se reserva el índice exacto. No se puede tomar un byte del header o payload de
un hijo para completar el padre. Versiones distintas de5 —incluido0x80000005—,
unknown intercalado, word parcial o cola truncada invalidan todo el índice,
sin buscar un typeword posterior ni fabricar padding.

Cloud conserva material negativo sin lookup/default. Un índice no negativo se
valida contra la tabla local de materiales. El resto de words puede contener
NaN/Inf/−0: son bits archivados, no admisión de coordenadas para consulta física.

## Vistas, spans e iteración

El índice sigue ocupando **8B/registro** (node y offset), sin tamaños guardados
ni índices/arrays por bloque. El dueño de cabecera y bloques es el mismo buffer
privado de la celda. Una vista retenida mantiene ese buffer completo; no hay
promesa de liberar198.775B al conservar sólo un span.

- `Voxel(row)` devuelve BoundsBits, versión, flags, span de cabecera y
  `HasBlockCount/BlockCountRaw/BlockCount`. El bool distingue count inexistente
  de un word archivado0; `BlockCount` es el count efectivo no negativo.
- `DistanceCloud(row)` devuelve los campos anteriores por valor, sin float
  conversion, traducción de celda ni resolución de materiales.
- `RawBody(row)` devuelve `CompiledPlacementBody{Bytes(),ReadAt}` sin slice
  expuesto. Su tamaño excluye typeword. `ReadAt` copia al buffer del caller y no
  vuelve a parsear lengths; mantiene la semántica EOF descrita abajo.
- `VoxelBlocks(row)` devuelve un iterador por valor. Cada `Next()` devuelve
  `{Index,LengthWordBodyOffset,Data{BodyOffset,Bytes}}`, `ok`, error. Los offsets
  de length y de datos son relativos al cuerpo, no al archivo/typeword.
- Copiar un iterador copia su cursor: ambos recorren el mismo dueño inmutable
  con posición independiente. Tras agotarse, `Next` devuelve valor cero,
  `ok=false,error=nil` repetidamente. Nil/zero iterator devuelve error.
- `VoxelBlockSpan(row,i)` permite acceso aislado sin copiar datos.

`Record` recalcula el extent tipo6 recorriendo sus lengths. Construir una vista
o iterador cuesta O(B) para Bbloques; después `Next` cuesta O(1), y recorrerlos
todos cuesta O(B). `VoxelBlockSpan` cuesta O(B+i), no acceso aleatorio O(1).
Para escanear todo, usar un solo iterador; para hash/lecturas por bloques,
retener un solo `RawBody`. Repetir `Record/RawBody` por cada trozo puede volver
cuadrático el recorrido. No se expande la cabecera densa ni el contenido voxel.

`ReadAt` rechaza offset negativo o mayor que Bytes. En EOF exacto, dst vacío
retorna0,nil y dst no vacío0,io.EOF; una lectura parcialmente disponible copia
los bytes y retorna io.EOF. Una vista zero-value retorna error, incluso con dst
vacío. Los arrays/valores devueltos no son aliases mutables del archivo.

## Pruebas de autor

Fuente RAM HEAD53 `cb02b9b4d9119be9b1819b92536ba080da6e6f15`, cuatro Go Root
congelados más **sólo** `compiledvoxelcloud_test.go` del autor. Go1.27.4 Alpine
pinneado, Docker Linux CPU2/RAM1GiB, sin red, raíz RO, CGO0 y cache existente.
No hubo full-module suite ni repetición de tests CLI de Root.

Cinco `TestCompiledVoxelCloud*` pasaron sin SKIP:

- mezcla preorder de perfiles y valores raw, count ausente/0/negativo/minsigned,
  bloque de longitud0 y no pérdida del Cloud siguiente;
- truncados en18fronteras seleccionadas del Voxel y todos los82prefijos no vacíos
  Cloud, count/length enormes y negativos, versión no canónica, node borrow,
  materiales y rechazo íntegro sin resincronización;
-28casos independientes de frontera, con SHA de cada input y expectativas del
  Python original, más los **dos registros Cloud83B originales** completos;
- ownership tras modificar archivo/caller, duración del dueño después de GC,
  nil/zero, row/block bounds y ReaderAt/EOF;
- clones de iterador, EOF repetido, cuatro lectores compartidos, inmutabilidad
  y0asignaciones medidas conjuntamente para vistas/getters/Next/ReadAt.

El caso de input0 del corpus comprueba el helper de extent de un registro; no
declara inválido un nodo que legítimamente tenga payload vacío. No se prueban
todos los prefijos de198.775B con copias completas: se evita un coste O(header²).

`go vet ./internal/geometry ./cmd/zoneplacements` pasó.
`FuzzCompiledVoxelCloudReferences` pasó24.256ejecuciones/5,266s con5s solicitados.
El fuzzer genera la cabecera sintética fija y acota la cola mutada a4KiB; prueba
determinismo, bounds, consumo total, spans/iterador y no mutación del dueño.
No es fuzz de descompresión ni validación del contenido opaco de los bloques.

Para el corpus externo se requieren:

- `ZONEGO_VOXEL_BOUNDARY_VECTORS`: `static-boundary-vectors.v1.json`, SHA256
  `11e6c018a58913f559de0b435dea7e8e8dcf752b7830f1319963c4710a4bb986`.
- `ZONEGO_VOXEL_ORIGINAL_VECTORS`: `original-record-vectors.v1.json`, SHA256
  `4f6592bfccadebb8acb9a484c531561570200173edb5bd8e9f1137c69a854d89`.

Ambos SHAs están fijados en el test. El wrapper
`artifacts/zonego/native-navigation/compiled-voxel-cloud-references/run-focused.py`
los monta explícitamente para exigir no SKIP. La suite genérica puede omitir
sólo ese test si no se proporciona el corpus. Los bytes densos Voxel de las
fixtures son sintéticos; no se copió el registro denso original. Las28expectativas
son derivaciones estáticas, no capturas de ejecución DLL.

El censo separado `open-world-geometry-inventory/voxel-archive-v5` conserva238spans
Voxel/419bloques y16Cloud. Es evidencia Python del archivo; esta entrega de
tests no lo presenta como una ejecución Go de1.225celdas. La comparación Go
all-world y la auditoría de CLI pertenecen a la integración posterior de Root.

## Alcance que permanece abierto

El éxito del perfil archivado no cierra el postprocesador0x301bf950, los
decompresores, el tamaño/cursor del camino activo, materialización, transforms,
renderer/cvars, materiales efectivos, partes físicas ni World. No se anuncian
colliders, suelo, consultas ni `NativeEligibility`; tampoco ahorro de una Zone
funcional. El cierre reproduce y conserva framing y bytes bajo ese gate.
