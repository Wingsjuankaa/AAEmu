# Normales derivadas de CTriMesh para entradas Ray — v1

El Load nativo construye un array propio de normales, una por triángulo, **después** del remapeo de índices. Su productor350fdbe0 usa productos/restas float32, SQRTSS y DIVSS; no usa RSQRT, FMA ni CRT. Se cierra ese productor y su enlace con mesh+60, sin afirmar que cada resultado tenga longitud exactamente1 ni que los vectores derivados sean capturas de una DLL.

El dossier `artifacts/zonego/native-navigation/physics-derived-mesh` contiene evidencia PE y296 proyecciones IEEE sobre las dos mallas de los tres CGF ya conservados. La caja no tiene normales de triángulo. No se extrajeron assets, abrieron índices ni hicieron nuevas consultas Ghidra. No hubo cambios Go/Java/runtime/Git; el contrato Ray caller anterior permanece congelado.

## Evidencia original y clausura

Módulo:cryphysics_dedicate.dll dedicado,2192384 bytes, base35000000, SHA-256 `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`. VA hexadecimales; no son direcciones de otra variante.

Se reutilizan `physical-geometry-reader/view-ccd29d1304.json` (350fdbe0 y351bfa60) y `view-d3e253adcc.json` (351d83b0 y otros dos métodos no interpretados aquí), junto con sus manifests. El enlace de salida a Ray consta además en `native-physical-ray-kernels.v1.md` y sus pruebas de caller. No se altera ninguno de esos cierres.

`verify-normal-producer.py`, ejecutado en Python Linux Docker fijado, compara cada instrucción con el PE y reconstruye `.pdata`, incluidos unwind chained. `normal-producer-pe.v1.json` demuestra:

| Función | Instrucciones | Bytes | Fragmentos runtime | Bytes de fragmentos cubiertos |
|---|---:|---:|---:|---:|
|350fdbe0 normal |92 |384 |1 |384/384 |
|351d83b0 Load |733 |2779 |1 |2779/2779 |
|351bfa60 topología |475 |2162 |5 chained |2162/2162 |

Ninguna alcanza el cap2000 del helper. Esta clausura de bytes de esos cuerpos no cierra todos sus callees ni las mutaciones runtime posteriores.350fdbe0 no tiene callees. El export351c9910 de Ray sigue siendo parcial; este documento no cambia ese límite.

## Buffers, orden y conservación de índices

351d83b0 amplía los índices archivados u16 a un array runtime u32 en mesh+38. Si hay vertexMap, aplica el mapa a todos los índices antes de crear normales. Los vértices se consultan por mesh+50 con stride i32 mesh+58. No se usan los índices de la malla visual como sustituto.

Después asigna `triangleCount*12` bytes y guarda el puntero en mesh+60. Recorre i=0..triangleCount−1 llamando350fdbe0(mesh,i). El productor lee:

- Los tres índices u32 en mesh+38 +12*i.
- XYZ float32 desde mesh+50 +stride*índice.
- Guarda ny,nz,nx en direcciones +4,+8,+0 del registro mesh+60 +12*i; el array final es XYZ.

El productor no escribe vértices ni índices. El Load asigna otro array de12 bytes por triángulo en mesh+70 para351bfa60(mesh,indices,0). En la rama usada, esa función escribe vecinos/scratch y mesh+21c; su helper351bd620 recibe listas/output scratch. No se sigue su selección de vecinos más allá de lo necesario para separar esos destinos del array de normales. El caller no usa su retorno para rechazar o eliminar triángulos.

Al final del Load existe una compactación de vértices que también resta un índice base cuando cumple su condición. No se descarta esa rama por conveniencia: en las dos fixtures ya se comprobó que NO se toma (`261 < 0*4` falso;`1309 < 59*4` falso). Las proyecciones aquí usan ese perfil comprobado. Cambiar índices o compactar fuera de él necesita su propio contrato.

En el tramo observado de351c9910, las dos llamadas directas a la hoja Ray usan mesh+60 +12*índice, junto a los tres vértices del mismo triángulo. La hoja3515ab20 consume esa normal suministrada; no vuelve a calcularla ni normalizarla. No se demuestra por esto que toda llamada al motor use un mesh sin modificaciones posteriores, ni que una normal de otro caller provenga de este productor.

## Fórmula y precisión cerradas

Sean a y b las aristas, calculadas por SUBSS componente a componente:

```text
a = f32(v1-v0)
b = f32(v2-v0)
nx = f32(f32(ay*bz)-f32(by*az))
ny = f32(f32(az*bx)-f32(bz*ax))
nz = f32(f32(by*ax)-f32(ay*bx))
s = f32(f32(f32(ny*ny)+f32(nx*nx))+f32(nz*nz))
```

Cada operación marcada f32 corresponde a una instrucción separada, sin contracción FMA. El orden de la norma al cuadrado es ny²+nx², después nz². No se sustituye por una función vectorial genérica con otro orden o precisión.

350fdcfc hace COMISS contra float de351ed60c: bytes LE `08e53c1e`, bits`1e3ce508`, valor9.999999682655225e−21.350fdd03 hace JBE hacia la rama degenerada. Para entradas/intermediarios finitos:

- Si s<=epsilon, escribe exactamente los bits(00000000,00000000,3f800000), es decir(+0,+0,1).
- Si s>epsilon,350fdd0d ejecuta `SQRTSS root,s`;350fdd11 `DIVSS inv,1,root`;350fdd15/19/1d multiplican cada componente por inv, redondeando cada resultado a float32.

La raíz no es una estimación RSQRT ni una función CRT. Tampoco se divide cada componente directamente por root: el recíproco intermedio tiene su propio redondeo. Los ceros con signo de la rama normal se conservan en los vectores.

COMISS también puede producir flags unordered para NaN si la ejecución completa la comparación; JBE tomaría esa rama. No se transforma eso en una política universal de NaN del motor: excepciones/máscaras/MXCSR, overflow previo y estado runtime no se observaron. La derivación offline rechaza no finitos/intermediarios no finitos como **restricción del laboratorio**, no como error nativo demostrado.

SQRTSS, DIVSS y las multiplicaciones pueden producir un vector cuya norma redondeada no sea exactamente1. Renormalizar su salida o imponer ese invariante altera el contrato.

## Datos reales y proyecciones offline

`derive-normal-vectors.py` usa los bindings Node→Mesh→PhysicsSlot ya cerrados, no el primer chunk por orden. Verifica SHA de cada CGF, del subspan físico seleccionado y de todos los spans del lector independiente. Conserva los índices archivados/remapeados y el orden de triángulos. Los inputs se montan RO; no copia payloads completos a otro dossier.

El método numérico usa Fraction para operaciones exactas, aplica redondeo binario32 nearest/ties-to-even tras cada operación y selecciona SQRT mediante comparaciones exactas de cuadrados de los puntos medios entre floats32 adyacentes. Es una política explícita IEEE con subnormales graduales. Un segundo cálculo escalar con conversión f32 por operación coincide en los296 registros reales y7 sintéticos; no es una ejecución de la DLL.

| Asset existente | Kind | Triángulos | Bytes nominales del array nativo normal | Rama normal / degenerada |
|---|---|---:|---:|---:|
|proxy_box |CBoxGeom |0 |No aplica |No aplica |
|arena_proxy |CTriMesh |172 |2064 |172/0 |
|arena_wall_a |CTriMesh |124 |1488 |124/0 |

Los3552 bytes son tamaños nominales calculados de dos arrays, no heap/RSS medidos ni coste total del mesh/Zone. La cobertura sigue limitada a estos tres assets previos; no se amplía con otros CGF extraídos por frentes paralelos.

El JSON `derived-normal-vectors.v1.json` separa inputs reales derivados de ejemplos sintéticos. Por triángulo conserva vértices como bits, índices originales/remapeados, aristas, cross, s, raíz, recíproco y normal como bits. Hash canónico: concatenar normales XYZ float32 LE en el orden archivado de triángulos.

| Malla | SHA-256 del stream de normales derivadas | norma²f32 !=1 | Diferencias frente a política float64 y conversión final |
|---|---|---:|---:|
|arena_proxy |ae2462d307cb2c2a3c6a34994956fb158f8550c43be87b92784a1e847f257461 |82 |106 |
|arena_wall_a |671be149107f351619317a06a9f48adf11a10d23051bcddf7bf667e08e2e169f |46 |65 |

En total128 normales tienen norma²float32 recompuesta distinta de1. La mayor desviación observada de norma² respecto de1 calculada en float64 es2.758290023052723e−7. Es una observación de estas derivaciones, no un margen universal de aceptación. Las171 diferencias contra la política float64 ilustran por qué no se cambia la precisión; ninguna de las dos salidas se etiqueta como captura runtime.

## Casos sintéticos y límites

Siete ejemplos separados cubren triángulo axial, orientación inversa, vértices idénticos, colinealidad, cross pequeño bajo epsilon, cross por encima y subnormales que terminan en fallback por underflow IEEE. Hay nueve checks de SQRT, incluidos cero con signo, valores exactos y extremos finitos/subnormales. Tres negativos demuestran los gates adicionales del laboratorio: NaN, infinito y overflow desde vértices finitos. No se atribuyen estas entradas sintéticas a retail.

La unidad no implementa topología completa, construcción de BVH, normal de CHeightfield, transformaciones de instancias, superficie/partFlags, factor World ni selección de contactos. El escalar mesh+10 usado por el control de la ruta Ray genérica se calcula más tarde desde un bbox del árbol y factor bits3951b717≈0.0002; su obtención completa/semántica no se sustituye por la longitud de esta normal.

Faltan para paridad: MXCSR FTZ/DAZ/modo de redondeo y excepciones efectivos, capturas o ejecución controlada del mismo binario, ramas externas/compactación no cubiertas y mutaciones posteriores del mesh, más el caller completo/BVH/World. Estos vectores permiten alimentar explícitamente una hoja IEEE de laboratorio con su procedencia; no habilitan automáticamente colisión ni navegación.
