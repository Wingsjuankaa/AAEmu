# Contenedor CGF raw portable

Fecha: 2026-12-06. Esta unidad implementa el contenedor CGF 744/745; conserva
bytes de chunks sin interpretar mallas, nodos, materiales o física. No activa
worker, consultas físicas, AI, waypoints, IDs runtime ni asociación con NPC.

## Contrato y procedencia

Autoridad: `cry3dengine_dedicate.dll`, SHA
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`.
La cadena original es constructor CReadOnlyChunkFile 301ec270, vtable30299788,
Read+0x20→301ec760 y parser301ec3f0. Exportaciones y pruebas PE están en
`artifacts/zonego/native-navigation/physical-assets`; el dossier
`native-physical-assets.v1.md` identifica sus rutas y fixtures.

El header de 20 bytes contiene magic[8], FileType u32 en +8, versión u32 en +12 y
offset de tabla i32 en +16. En ese offset hay count u32 seguido de filas little
endian. Se aceptan versiones 744/745 y tipos FFFF0000/FFFF0001.

| Versión | Ancho | Campos de fila |
| --- | ---: | --- |
| 744 | 16B | tipo u32, versiónRaw u32, offset i32, ID i32 |
| 745 | 20B | mismos campos y tamaño i32 |

El bit 31 de versiónRaw se conserva y se expone separado de sus 31 bits bajos;
no se le asigna semántica ni se cambia la endianness del payload por ese bit.
Los tipos de chunks desconocidos se aceptan como datos raw. Los IDs negativos
se aceptan y el índice final usa orden ascendente i32. TableRow conserva el
orden original del directorio.

En 744 los chunks se ordenan temporalmente por offset i32, y cada tamaño es la
diferencia hasta el siguiente offset o EOF. En 745 se usa el tamaño explícito.
Las pruebas PE de los comparadores301e9990/301ec000 respaldan ambos órdenes.
Los hashes abarcan exactamente esos rangos íntegros: **no se descartan 16 bytes
de prefijo**. Esto preserva SourceInfo 745, que empieza directamente con ASCII,
y padding incluido dentro de un span744.

## Perfil acotado y propiedad

`LoadCGF(path, expectedSHA)` exige el SHA completo y usa `asset.Read` con máximo
64 MiB. El lector conserva ese único buffer privado y un índice de 8 bytes por
chunk: fila de tabla y tamaño resuelto. No crea un objeto por byte o vértice.
La validación del header, count, extensión del directorio y todos los rangos
explícitos precede a la asignación del índice, de máximo 10.000 entradas.
Las operaciones de rango usan límites de 64 bits antes de convertir índices.

Restricciones explícitas del perfil portable:

- Magic exacto `CryTek\0\0` y tabla a partir del final del header. Los métodos
  nativos exportados no validan magic ni exigen esa posición mínima.
- IDs duplicados se rechazan en ambas versiones. Offsets duplicados se
  rechazan en 744. Así no se inventa un desempate o estabilidad del sort nativo.
- En 745 se admiten offsets iguales con IDs distintos y tamaños explícitos.
  No se exige exclusión mutua de rangos ni se atribuye semántica a aliases.
- Offsets/tamaños negativos, rangos fuera del archivo, versiones/tipos de
  archivo fuera del perfil y límites excedidos se rechazan con ErrCGF.
- Count 0 y rangos vacíos válidos se conservan. Datos fuera de los rangos de
  chunks no se declaran interpretados; su contenido queda cubierto por SHA input.

Header y Chunk devuelven valores. CopyChunk devuelve una copia independiente;
ReadChunkAt copia a un destino del caller sin asignar memoria y devuelve EOF
en lecturas parciales. ChunkSHA256 calcula el hash del rango completo. Ninguna
API pública devuelve un slice mutable del input. El mismo CGF puede compartirse
entre lectores concurrentes; las transformaciones de instancia quedan fuera.
IndexBytes informa únicamente los 8 bytes por entrada; no representa heap total,
RSS, física nativa ni memoria de una Zone.

## Inspector y validación

`zonecgf --cgf <archivo> --sha256 <SHA256>` emite JSON determinista, sin rutas,
reloj o información del proceso. Incluye SHA input, tamaño, header, orden y cada
chunk con TableRow, tipo/versión raw, bit alto, ID signed, rango y SHA raw.
Los resultados se cotejan por TableRow contra el inventario Python independiente
de los 50 chunks de las tres fixtures retail, sin nuevas extracciones.

Los tests sintéticos están separados del cotejo retail: ambas versiones/tipos,
IDs negativos y orden de tabla distinto, flags altos, tipos desconocidos,
payloads sin prefijo repetido, máximo count, vacíos, offsets iguales745,
negativos/rangos/conteos/truncados, endianness de metadatos, SHA obligatorio,
copias independientes y acceso concurrente. FuzzCGF comprueba límites, orden,
rangos y conservación de bytes de cada entrada aceptada.

Compilación, tests, vet, fuzz y cotejo retail se ejecutan sólo en Docker Linux,
con fuentes y fixtures RO, CPU2/RAM1GiB y caché Go existente. Las fuentes se
congelan antes de compilar y se coordinan con el decoder físico del otro agente.
Resultados, comandos reproducibles y hashes finales están en
`artifacts/zonego/native-navigation/portable-cgf/validation.json`.

Pasada efectiva del 2026-12-07 UTC, con fuentes congeladas y caché compartida:

| Comando | Inicio UTC | Fin UTC | Segundos pared | Resultado |
| --- | --- | --- | ---: | --- |
| `go test ./... -count=1` | 00:03:16 | 00:03:35 | 18,51 | PASS, ambos decoders incluidos |
| `go vet ./...` | 00:03:35 | 00:03:40 | 4,90 | PASS |
| `FuzzCGF`, 5s, 2 workers | 00:03:40 | 00:03:49 | 9,66 | PASS, 185.713 ejecuciones |
| build `zonecgf` | 00:03:49 | 00:03:52 | 2,98 | PASS |

El tiempo del comando fuzz incluye compilación/preparación; la ejecución del
test reporta 5,046s. Son tiempos de estas herramientas y este entorno, con el
decoder físico compilándose por separado en paralelo; no son benchmarks del
contenedor o de una Zone. `command-timings.tsv` usa reloj UTC y duración por
uptime monotónico. `cli-timings.json` conserva inicio/fin/duración de cada uno
de los seis procesos retail y los tres negativos de SHA.

Un intento inicial no ejecutó tests porque `/tmp` estaba montado noexec:
20,85s, exit 1, logs `runner-noexec-*` preservados. Se corrigió únicamente el
runner para montar `/tmp` con exec; no hubo correcciones de fuentes ni repetición
de una pasada efectiva ya aprobada. Las fuentes Go mantuvieron sus hashes de
freeze, verificados antes y después de compilar.

El cotejo retail pasó todos los campos y hashes por TableRow en 50 chunks,
con seis procesos y JSON idéntico por pareja. Los índices de estas tres cargas
serían 112/112/176 bytes de entradas, además de cada buffer y del overhead Go;
no se midió ni se presenta aquí el heap retenido total. Los negativos CLI por
SHA ausente, erróneo o malformado devolvieron exit 1 y cero bytes en stdout.

Estas tres fixtures suman 114.108 bytes y 50 chunks, con FileType FFFF0000 y
versionHighBit 0. FileType FFFF0001 y bit alto 1 sólo tienen cobertura sintética;
el consumidor nativo respalda sus campos, sin prueba retail adicional aquí.
Un contenedor validado no demuestra que un chunk físico esté ligado a un nodo
o collider ni resuelve instancias, transformaciones o materiales runtime.
