# Lector portable e inmutable de bloques de áreas

Fecha: 2026-12-06. Target `rama_10`, HEAD
`ee8faaf49233832d71a951f06cfc997128d984ee`; padre comunitario
`AAEmu/AAEmu:client_version/zone-10.0.2_r575`,
`78533663d9ca93dc4aa610c088359312f91f4293`.

`AreaBlock` lee el bloque archivado de cuatro secciones con versión observada
21/22: ForbiddenArea, NavigationModifiers, DesignerForbiddenArea y
ForbiddenBoundary. Conserva un único buffer verificado, compartible entre
contextos, y un índice de 16 bytes por registro. No crea objetos por punto.
No implementa consultas espaciales, tránsito por waypoints, física, AI,
asociación con NPC ni IDs de edificio de runtime.

## Contrato y alcance nativo

Binario original `cryaisystem_dedicate.dll`, x86-64, base `0x31000000`, SHA-256
`a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921`.
Exportaciones existentes en `artifacts/zonego/native-navigation`:

| Exportación | Función / RVA | Hecho usado |
| --- | --- | --- |
| `decompile-978bccaf3a.json` | `31149764` / `0x149764` | Bloque de cuatro secciones, sin comprobación EOF al retornar |
| `decompile-f4ff6380f0.json` | `31149494` / `0x149494`; `31149264` / `0x149264` | Helpers streaming de modifier y shape |
| `decompile-94ee09e747.json` | `31060ab8` / `0x60ab8` | Helper global confirma layout del modifier |

La investigación nativa cotejó instrucciones con el binario original; este
incremento consume esa evidencia y no abre Ghidra. El writer confirmado por la
investigación usa dos escrituras de 8 bytes para enums y luego Altered de 1 byte.
El lector conserva los dos words de cada enum, sin exigir que HIGH32 sea cero
o una extensión de signo determinada. El helper de Shape exige nombre menor
de 1.024 bytes y hasta 10.000 puntos inclusive. Los offsets XY pertenecen al
contexto consumidor: este buffer guarda las coordenadas archivadas sin sumas.

Layout del modifier después de `u32 nameLength + bytes[nameLength]`:
dos bloques LOW32/HIGH32 de 8 bytes, Altered u8, Height f32,
NodeAutoConnectDistance f32, MaxZ f32, MinZ f32, ArchiveBuildingID i32,
Light u8, PointCount u32 y puntos XYZ de 12 bytes. Shape sólo tiene nombre,
PointCount u32 y puntos XYZ. Se preservan bytes de flags y enums completos.
ArchiveBuildingID no es una resolución del ID reasignado por el loader nativo;
no se relaciona con Node.Index.

## API y propiedad de los datos

Fuente: `AAEmu.ZoneGo/internal/geometry/areasmission.go`.

| API | Contrato |
| --- | --- |
| `LoadAreaBlock(path, sha)` | Perfil estricto: cuatro secciones y EOF exacto |
| `LoadAreaBlockPrefix(path, sha)` | Lee las cuatro secciones y conserva un resto UNKNOWN |
| `Record(section,row)` | Nombre string con todos sus bytes, PointCount y modifier por valor |
| `Point(section,row,point)` | Vec3 por valor, sin offsets de instancia |
| `RecordBounds(section,row)` | Bounds XYZ archivados; `present=false` si no hay puntos |
| `RecordSHA256`, `PointsSHA256` | Hash de todos los bytes del registro o sus puntos |
| `Version`, `SectionCount`, `RecordCount`, `TotalPoints` | Conteos y versión archivados |
| `Bytes`, `PrefixBytes`, `RemainingBytes` | Extensión completa, interpretada y opaca |
| `SHA256`, `PrefixSHA256`, `RemainderSHA256` | Identidad íntegra de cada extensión |
| `IndexBytes` | Bytes lógicos de índices, sin overhead del runtime |

El perfil estricto agrega una política de EOF que el lector nativo de bloques
no impone. Un sufijo produce `ErrAreaBlockRemainder`, además de `ErrAreaBlock`
para `errors.Is`. El modo prefix acepta ese sufijo pero no interpreta su
contenido. Incluso un resto vacío se describe como UNKNOWN; no se anuncia
semántica completa de un archivo global de áreas.

`asset.Read` comprueba tamaño y SHA antes de devolver un buffer privado de hasta
64MiB. No se exporta un parser que retenga slices mutables del llamador.
El parser valida todos los conteos, extensiones y floats antes de reservar
el índice exacto. Una segunda pasada llena ese índice sin volver a crear puntos.
No se exponen slices del buffer, del índice o de puntos. Name se copia a un
string Go que preserva NUL y bytes no UTF-8; la conversión de ese string a una
lista de bytes del llamador no modifica el buffer compartido.

Límites del perfil: versiones 21 y 22; 1.023 bytes por nombre; 4.096 registros
por sección; 8.192 registros y 200.000 puntos totales; 10.000 puntos por registro;
64MiB de input completo, incluido el sufijo. Se rechazan conteos desbordados,
truncados, exceso de presupuesto y floats NaN/inf. Los enums y bytes crudos no
se limitan a los valores observados: se preservan para investigación, sin activar
comportamientos a partir de ellos.

## Inspector y comprobación de todos los accessors

CLI: `AAEmu.ZoneGo/cmd/zoneareas/main.go`.

```text
zoneareas --areas /data/areasmission0.bai --sha256 <SHA256>
zoneareas --areas /data/donor406.bai --sha256 <SHA256> --prefix
```

Por defecto exige el perfil estricto. `--prefix` hace explícito el modo que
permite el sufijo opaco del donante406. JSON incluye input/hash/versión,
secciones y registros, nombres como texto de presentación más hexadecimal
sin pérdida, modifier con enums LOW32/HIGH32, bytes crudos de las cabeceras,
bounds XYZ, conteo/hash íntegro de puntos y hash de registro. No expande arrays
de puntos. No contiene timestamps, para permitir repetición byte a byte.

El inspector reserializa cada sección, nombre, word de enum, byte de flag,
escalar y punto usando exclusivamente los accessors. Compara
`accessor_prefix_sha256` con `prefix_sha256` de los bytes originales; una
diferencia rechaza la ejecución. No normaliza booleanos o floats al hacerlo.
Los campos `full_file_semantics_parsed` y `gameplay_ready` permanecen falsos.

## Inputs retail y resultados

Se reutilizan los tres inputs sellados en
`native-navigation/area-assets/inventory.json`, sin copiarlos ni reextraerlos:

| Input | SHA-256 | Registros / puntos | Consumidos / restantes |
| --- | --- | --- | --- |
| `paths/061_060`, v22 | `d06b26caa8824c433d4c5beaaec99c95a22d43c87b1f7a2cc243f8e8e4fc7961` | 189 / 5.184 | 68.451 / 0 |
| `paths/061_058`, v22 | `822eb4e5daa16a277acfd1d031588a9c2d1420858f931a1bf3faf4ddcd64b8d5` | 160 / 4.220 | 55.764 / 0 |
| `zone/406`, v21 | `6931fe87dca64a0a780505f8dc86e31ea4826ac81dda94cd65a9b7423a18b3d4` | 0 / 0 | 20 / 20 |

Dos ejecuciones de cada input producen JSON idéntico. Ambos paths pasan el
perfil estricto; donor406 pasa con `--prefix` y se rechaza en modo estricto.
El hash del resto donor es
`de47c9b27eb8d300dbb5f2c353e632c393262cf06340c4fa7f1b40c4cbd36f90`.

El cotejo con el informe Python sellado
`area-records/inspection-latest.json` cubre los 349 registros, 9.404 puntos por
hash completo y 13 modifiers. Compara todos los nombres, conteos, hashes de
registros/puntos, cabeceras crudas, enums y flags. Los bounds y escalares se
comparan como bits f32 para evitar diferencias de presentación decimal JSON.
Cada prefijo reconstruido coincide con los bytes fuente. No es paridad de
consultas espaciales ni de navegación nativa.

Artefactos en
`E:/AAEmu/rama_10/artifacts/zonego/native-navigation/portable-area-block`:
CLI Linux, seis informes retail, logs de tests/build/vet/fuzz/benchmarks,
`crosscheck.py`, `crosscheck-latest.json` y `validation-latest.json`.
Ese manifest guarda timestamps y hashes de fuentes, binario, datos de
procedencia y resultados por separado.

## Pruebas y allocations

Sólo se ejecutó tooling en Docker Linux. Imagen fijada
`golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280`;
GOTOOLCHAIN local, CGO desactivado, GOMAXPROCS=2, sin red, máximo 2 CPU/1GiB.
Las ejecuciones de CLI usan usuario65532, read-only, sin capabilities ni puertos;
los inputs siempre se montan read-only. Se reutiliza el cache Go existente.

`go test ./internal/geometry ./cmd/zoneareas -count=1` y `go vet` de ambos
paquetes pasan. Las ocho pruebas nuevas cubren campos de 64 bits, flags no
booleanos, nombres NUL/no-UTF8, límites exactos y excesos, total de registros
y puntos, todos los truncados, versiones, NaN/inf de cada escalar/eje, SHA
incorrecto, strict/prefix, mutación posterior del archivo, accessors fuera de
rango, valores devueltos independientes y lecturas concurrentes del mismo
bloque. `FuzzAreaBlock` pasó 5 segundos con 2 workers, 200.651 ejecuciones.

Se midió el loader público verificado sobre cada input real, 3 repeticiones de
100 operaciones (`BenchmarkAreaBlockVerifiedLoad`, `-benchmem`). Incluye lectura
del archivo, buffer privado, validación, hashes e índices; no incluye un runtime
de juego ni coste de abrir una Zone. Todas las repeticiones dieron:

| Input | Bytes fuente | Índice lógico | B/op asignados | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| `061_060` | 68.451 | 3.056 | 77.464 | 8 |
| `061_058` | 55.764 | 2.592 | 60.696 | 8 |
| `donor406` | 40 | 32 | 760 | 7 |

El índice lógico cuenta 16 bytes por registro más 32 de los rangos de sección;
excluye buffer, cabeceras de slices, estructura, redondeo del allocator y runtime.
B/op mide bytes asignados durante cada carga, no memoria retenida ni RSS.

Benchmarks de accessors **sintéticos**, 3 repeticiones de 100.000 operaciones:
Point por valor=0B/op y0allocs/op; Record con nombre de8 bytes=8B/op y1alloc/op
por la copia del nombre. No se mezclan esas cifras con la cobertura retail.
No hay medición de ahorro frente a una Zone nativa con capacidades equivalentes.

Trabajo iniciado a las 22:39:13 UTC. Fuentes Go congeladas después de las
verificaciones; fin y hashes finales en `validation-latest.json`. Esta unidad
no modifica scripts o Dockerfile de la suite, consumidores, SQL, UI, servicios
o Git; su integración en la suite pertenece al coordinador.
