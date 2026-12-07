# Voxel archivado: 419 bloques y geometría portátil comprobada

Incremento55. La prueba independiente Python→Go conecta fuentes originales,
decoder de bloque, contenedor CGF y el nuevo importador físico acotado. Pasan
**419/419 bloques**, sus referencias Node/Mesh/slot, bytes geométricos y238poses
numéricas. Un suplemento comprueba nueve consultas geométricas offline sobre
tres mallas. No conecta World, worker, terreno, surfaces ni una carga activa
nativa; `NativeEligibility` permanece Unknown.

## Cadena de datos verificada

`Scripts/RunAa10ZoneGoVoxelPhysicalProof.py` construye un CLI privado sólo dentro
del tar de fuentes en RAM. La fuente base es HEAD54
`16fa0ab7c7d176bd831351810f05b76fd718d975`, con exactamente los11Go y `test.sh`
congelados que usa el wrapper de integración Root55. No crea archivos Go en el
repositorio ni copia todo el repo/cliente. El manifest distingue hashes del
source privado inicial/formateado y del ELF final.

Las42celdas originales de main_world que contienen voxels se leen una vez,
en orden, con SHA256 y MD5 comprobados. Una celda y sus requests entran en
memfd sellados. El proceso Go corre UID65532, CPU2/RAM1GiB, sin red y con raíz
RO. Se conserva un índice de celda, un CGF decodificado y un objeto físico por
iteración; los reportes guardados contienen metadata/hashes, no payloads.

Para cada bloque se comprueba:

1. Framing independiente Python de la celda, fila/node/offset/ordinal y SHA del
   bloque original. No se construye una celda híbrida para suplir procedencia.
2. [Decoder CGF](voxel-compiled-cgf-lab.v1.md) con SHA obligatorio de entrada y
   salida, longitud LE y zlib exacto. El SHA completo CGF y sus11chunks raw
   coinciden con el experimento Python previo.
3. [Importador físico](voxel-physical-mesh-lab.v1.md) separado del binder brush:
   Node/Mesh/Physics, todos sus IDs/spans/SHA, matriz16raw, nombre64,
   slot0/otros0, header40 físico, sufijo y materialID0 sin material fabricado.
4. Perfil físico raw0x100040 exacto: map0/external0/materials1/mode0/CAABB1/tag−1.
   Layout/counts, XYZ bits, índices archivadosu16 y accesores mappedu32,
   materialesbyte y sus distribuciones, nodosCAABB12/frame60/trailer16. Se
   verifican hashes de spans y hashes canónicos calculados usando accesores.

El expected procede de los oráculos congelados `block-results.v1.json` SHA
`9fb626acd7a315f7a8254bdfc7cea328cccce3cdf96a355ff62ccdbd45a1d432` y
`physical-layout-candidates.v1.json` SHA
`66a3024a8b21a7492d8da34da319acdc209603a5fa20019a3992997fb4accf08`, más los
bytes originales revalidados. El nombre histórico “candidate” del segundo
artefacto no se reescribe: corresponde a la evidencia previa al nuevo perfil.
No se usa el output Go para construir valores esperados.

Pasan cinco negativos CLI con stdout vacío: SHA de celda, bloque y CGF
incorrectos, ordinal de bloque inexistente y referencia a registro inexistente.
Se distinguen además seis falsificaciones de reportes. Un segundo proceso
para la primera celda produce stdout byteexacto. No se repiten las suites/fuzz
de los autores ni la integración consolidada de Root.

## Poses y ordinales: alcance explícito

Hay238registros voxel:238bloques ordinal0 y181ordinal1. La cadena nativa
observada entrega el auxiliar físico al bridge de **primer bloque**, condicionado
por configuración y postprocesamiento. Decodificar/importar419 archivos no
prueba que los419 se registren como partes activas. El segundo bloque sigue
siendo evidencia de archivo; no se convierte su ordinal en NativePartID.

Para cada uno de los238registros se leen los48bytes de matriz al final del
header, body+0x30847. Python Fraction modela SHL10 signed32 con wrap, conversión
RNE a f32 y ADDSS a m3/m7, incluido +0 a m11, una sola vez; después aplica la
receta Physics35135ab0/35023eb0. Coinciden matriz raw/trasladada, posición,
quaternion sin normalización final, scale, branch y flags de escritura.

`cellX/cellY` son inputs LAB explícitos tomados de los índices del nombre
archivado de celda. Esto ejercita la aritmética demostrada; **no cierra
NativeWorldMapping** ni rebasa main_world hacia la distribución del donor.
No usa BrushPose ni aplica dos veces una traducción de celda. RNE, underflow
gradual y restricciones finitas son condiciones del laboratorio, sin captura
de MXCSR/FTZ/DAZ del runtime original.

## Bytes físicos: comparación de este dataset

| Cohorte de payload | CGF raw decodificados | Streams físicos propios |
| --- | ---: | ---: |
|419ocurrencias |28.026.148B |11.374.553B |
|Identidades SHA distintas |418CGF /28.021.900B |238streams /7.298.971B |

`OwnedBytes()` del importador se comprobó igual al tamaño exacto del stream;
el owner compacto conserva ese stream y procedencia por valor, sin un puntero
al CGF ni sus seis streams visuales. Los181bloques secundarios comparten el
SHA físico de su propio primer bloque, comprobado por metadata validada.

Son bytes de payload medidos individualmente, no heap vivo/RSS, reserva de
allocator, codec working memory, metadata fija o RAM de una Zone. No se retuvo
una cohorte completa ni se implementó una cache/dedup global. Los conteos SHA
no prometen ahorro funcional ni permiten extrapolar al conjunto de Worlds.

El pase primary leyó107.403.315B; el mayor JSON fue550.252B bajo el corte32MiB.
El worker tardó2,809s y build+worker7,097s en esta ejecución. Estos son tiempos
de prueba, no tiempo de arranque/coste de física de un servidor nativo.

## Suplemento geométrico independiente: nueve rayos

Se eligen únicamente ordinal0 y tres mallas entre los238SHA físicos distintos,
ordenadas por count de triángulos: mínimo, mediana y máximo.

| Selección | Celda / node fuente | Triángulos | Rayos | Hojas evaluadas |
| --- | --- | ---: | ---: | ---: |
|Mínimo |011_012 /9413 |17 |3 |51 |
|Mediana |025_008 /11785 |1.608 |3 |4.824 |
|Máximo |017_011 /14791 |7.852 |3 |23.556 |

El generador Python sólo relee205.494B de esos tres bloques comprimidos y usa
las poses **expected** Fraction del primary sellado, no poses obtenidas de Go.
Deriva normales con la receta exacta previa, compone el frame mediante el VM de
instrucciones Physics y materializa rayos dirigidos al baricentro de una cara
con hit demostrado, el sentido inverso y un rayo local distante. La búsqueda
de cara positiva está acotada a64caras; el miss se demuestra recorriendo todas
las caras, no por una suposición de bbox.

Se preservan las operaciones forward→inverse y su doble redondeo. Control10=0
es un input explícito del laboratorio. Los VMs de hoja/frame y Fraction normal
son los mismos métodos previamente fijados por SHA; no hay ejecución de DLL.

El mismo ELF del primary, **sin rebuild**, ejecuta `ScanFramedMeshRayIEEELab`
con presupuesto exacto de triángulos y visitor que continúa. Las9consultas /
28.431hojas coinciden bit a bit en leaf10words, fraction derivada, face/order,
índices, presencia/materialraw, normalstate y punto/normal proyectados, así
como progress y SHA canónico de candidatos ordenados. Cada malla produce
conteos `[1,1,0]`: seis candidatos y tres consultas sin candidatos. Son
resultados offline de estas mallas, no un hit-count global del mundo ni prueba
del BVH, filtros, selección final o semántica de contactos World nativos.

El oráculo tarda14,992s; el contraste Go0,288s. Go relee16.935.801B de tres
celdas originales en memfd sellados. Primary+oráculo+contraste suman
**124.544.610B de payload**, más3.072B de footer, bajo128MiB en total. No se
persisten CGFs, bloques, object.dat, World ni arrays de vértices/triángulos.

## Evidencia y gates restantes

Dossier privado `artifacts/zonego/voxel-physical-proof`:

- `proof-latest.json` y `primary-validation.json`: primary419 congelado **antes**
  del suplemento, SHA `b4120a8324cd9da0be759bdf3414b4562980fdfe8fd7560fef8199690620a3c1`
  y `0e5f13bc20bec89c92feab68f519a454ca984aded5bffc9ce71ba4647d15a200`.
- `ray-supplement/derived-ray-vectors.v1.json`: oráculo independiente SHA
  `f8947bf57a9de48e0579e81e6ae2ee3be687a7e83fffd1896fe2d9b2eaf14545`.
- `ray-supplement/ray-proof.json`: contraste SHA
  `b3dbd2160d0149baf2a1beb0934a278370108e97faf8f9db70e18f1915380493`.

El ELF es `91428c880835881792a3c44d5030b11e5e2f1f3fad2316e647478215bd8b2a73`.
Los bytes CGF/físicos se validan por hashes obligatorios, no por nombres de
modelo. El codec virtual nativo sigue Unknown; raw flags0x100000 no recibe un
nombre inventado. MaterialID0 y bytes0..12 no resuelven surfaces/defaults.
Selección activa, postprocesadores, descriptor/finalizador, cvars, frame World,
tabla de materiales, terreno y admisión del worker requieren sus propios
contratos. Ningún PASS de este dossier anuncia `ZoneLoaded` o Physics ready.
