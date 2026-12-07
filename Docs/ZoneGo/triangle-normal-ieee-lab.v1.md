# Normal de triángulo IEEE por demanda v1

`TriangleNormalIEEELab` calcula una normal desde un `PhysicalBlob` inmutable usando sus índices remapeados y los bits XYZ de sus vértices. Conserva la fórmula y los redondeos del productor350fdbe0. Devuelve el resultado por valor y no crea ni mantiene un array de12 bytes por triángulo.

Es una elección portable de almacenamiento permitida para consultar datos de fuente. El motor original crea el array mesh+60 durante Load; este helper vuelve a calcular cada consulta. Ese cambio de estrategia no cierra costes de Zone, mutaciones de mesh, BVH, transformaciones, contactos ni integración de mundo. Los lectores, catálogos, RayIEEE y NativeTerrain permanecen sin cambios.

Inicio2026-12-07 01:36:22 UTC; dos fuentes Go congeladas01:43:25 UTC. Evidencia de implementación: `artifacts/zonego/native-navigation/triangle-normal-ieee` bajo `E:/AAEmu/rama_10`.

## Autoridad de la fórmula

Contrato original congelado: `native-physical-derived-mesh.v1.md`, SHA `acdf32f8f1c3b3d5e825169bfb378ba5a80af85a0235798ec4c430827e4b6c9f`. Dossier `physics-derived-mesh/validation.json`, SHA `67875a028e8d9161bf410721add5b09d206872d4c9713ac1d3ca8fc906544713`.

Physics dedicado AA10,2192384 bytes, base35000000, SHA `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`. VA350fdbe0/RVA000fdbe0 tiene92 instrucciones/384 bytes, sin callees y un fragmento pdata completamente cubierto. El cuerpo usa SUBSS/MULSS/ADDSS, comparación contra epsilon bits1e3ce508, SQRTSS, DIVSS y tres MULSS; no RSQRT, FMA o llamada CRT.

El Load original expande/remapea índices antes de construir normales. Por ello el helper llama a `PhysicalBlob.Triangle`, que aplica el vertexMap por acceso, y a `VertexBits` para esos tres índices. No sustituye por índices archivados sin remap ni por la malla visual. Esta unidad consume únicamente perfiles que ya acepta el lector PhysicalBlob; no amplía flags, árboles o variantes de ese lector.

## API y estados

```go
TriangleNormalIEEELab(blob *PhysicalBlob, triangle int) (TriangleNormalIEEEResult, error)
```

El resultado válido con error=nil contiene Normal XYZ float32 y un estado Go de procedencia de rama:

- `TriangleNormalIEEEComputed`: calculada por raíz, recíproco y multiplicaciones.
- `TriangleNormalIEEENativeDegenerateFallback`: rama original s<=epsilon; bits exactos(+0,+0,1).
- `TriangleNormalIEEEUnavailable`: valor inválido de la API, usado al devolver error; no es una rama normal nativa ni un enum serializado del motor.

`NormalBits()` devuelve tres u32 por valor, sin aliases. Nil, CBoxGeom y filas fuera del blob producen error; no obtienen una normal de sustitución. No se asigna un default no demostrado.

`ErrTriangleNormalIEEENonFiniteInput` y `ErrTriangleNormalIEEENonFiniteIntermediate` son errores adicionales del perfil IEEE finito y envuelven `ErrTriangleNormalIEEEProfile`; también hay errores explícitos de blob/índice. COMISS/JBE del original puede tomar la rama unordered para NaN si completa esa comparación. Este helper no convierte esa observación en un comportamiento universal: rechaza no finitos en vez de simular excepciones/MXCSR o fabricar fallback.

## Operaciones conservadas

Para vértices ya remapeados p0,p1,p2:

```text
a = f32(p1-p0); b = f32(p2-p0)
nx = f32(f32(ay*bz)-f32(by*az))
ny = f32(f32(az*bx)-f32(bz*ax))
nz = f32(f32(by*ax)-f32(ay*bx))
s  = f32(f32(f32(ny*ny)+f32(nx*nx))+f32(nz*nz))
```

Se redondea cada operación a float32, incluida la suma en orden ny²+nx² y después nz². Se comparan los bits originales epsilon1e3ce508 (9.999999682655225e−21). Si s<=epsilon, se devuelve exactamente la rama(+0,+0,1). En otra rama se guarda root float32, luego inv=f32(1/root) y cada salida f32(n*inv).

No se divide directamente cada componente por root, ni se normaliza otra vez a longitud exacta1. Se preservan ceros con signo de la rama calculada. En el corpus real,128 normales tienen norma² float32 recompuesta distinta de1; el helper mantiene ese resultado.

## Proyección de SQRTSS mediante sqrt binary64

La implementación usa `float32(math.Sqrt(float64(s)))`, guardando explícitamente el resultado float32 **antes** de DIVSS modelado y de las tres multiplicaciones. Es una proyección IEEE de Go bajo nearest/ties-to-even, no una ejecución de SQRTSS retail ni una estimación RSQRT/CRT.

La conversión de s float32 a binary64 es exacta. Para s positivo finito, su raíz está en el rango normal float32. Entre dos raíces float32 adyacentes de binade e, el midpoint tiene25 bits significativos y es un múltiplo impar de2^(e−24). Su cuadrado requiere49/50 bits significativos; no puede ser exactamente un input float32 de a lo sumo24 bits significativos. La distancia no nula entre s y ese cuadrado es al menos2^(2e−48). Al dividir por sqrt(s)+midpoint, menor que2^(e+2), la raíz exacta queda a más de2^(e−50) del midpoint. El error de redondear sqrt a binary64 es como máximo2^(e−53): no puede cruzar el límite de redondeo float32. Por tanto, bajo ese modelo RNE, sqrt64 correctamente redondeada seguida de conversión explícita tiene la misma proyección float32 que sqrt32.

Los casos cero/−0 se conservan por separado. No se promete que el estado de redondeo/FTZ/DAZ de un motor en ejecución sea éste. El helper no lee ni fija MXCSR. La prueba matemática y los vectores justifican el modelo declarado, no paridad runtime universal.

`derive-sqrt-projection-vectors.py` reutiliza sólo lectura el oráculo exacto de Data: operaciones Fraction/RNE y selección de raíz comparando cuadrados de midpoints racionales. Conserva el SHA del método y corpus congelados. Produce1144 proyecciones de raíz, incluyendo los s reales, extremos/subnormales/ceros, epsilon y1024 candidatos deterministas, más cinco triángulos que rodean el umbral epsilon. Todas coinciden con la proyección Go.

## Procedencia y almacenamiento

El corpus original `physics-derived-mesh/derived-normal-vectors.v1.json`, SHA `aade2d1351360e8d5591edc22a409063707048cc90f536de3cd30470f14ffc2b`, contiene296 normales derivadas de dos blobs y siete ejemplos sintéticos separados. No son capturas de una DLL. Los blobs ya existentes se montan RO y se verifican con su SHA al cargar; no se copiaron nuevos CGF/payloads.

| Fuente | Triángulos | SHA del stream XYZ de normales derivadas |
|---|---:|---|
|arena_proxy |172 |ae2462d307cb2c2a3c6a34994956fb158f8550c43be87b92784a1e847f257461 |
|arena_wall_a |124 |671be149107f351619317a06a9f48adf11a10d23051bcddf7bf667e08e2e169f |

Se cotejaron todos los índices remapeados, bits de vértices, estados, normales y ambos hashes completos. Se mantienen las171 diferencias observadas frente a hacer cross/normalización en binary64 y convertir sólo al final.

La consulta sólo usa arrays fijos pequeños por valor para los tres índices/vértices y el resultado; no agrega campos, cache o arrays al PhysicalBlob. Su buffer verificado se comparte sin mutación, incluso entre goroutines. Esta elección evita materializar **en este helper** el array nativo de normales por defecto; no es una medición de ahorro de heap/RSS ni del almacenamiento total de una Zone.

## Validación y coste local

Se compiló un contexto RAM de HEAD37 `8e18bac30e4c601b31ea94fa5e62ffbbc2c006f0` más sólo los dos overlays `trianglenormal_ieee.go` y su test. El proveedor de commit fue fijado en memoria por la orquestación, sin editar el helper ni modificar branch/checkout; `source-context-manifest.json` registra también el HEAD observado al empaquetar. El contexto tiene1116160 bytes/171 archivos y excluye trabajo ajeno sin commit.

Go1.27.4 Alpine fijado por `golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280`, Linux/amd64, GOMAXPROCS2, CPU2/RAM1GiB, sin red, CGO0; fuentes efímeras en tmpfs. Overlays/helper/corpus de normales/corpus de sqrt permanecieron iguales tras la pasada.

- Focalizadas PASS:296 reales+7 sintéticos,1144 roots y5 fronteras epsilon; package0.030s/comando5s.
- Remap presente/ausente, estados, nil/kind/índice, no finitos/overflow, ceros,0alloc para calculada y fallback, concurrencia e inmutabilidad PASS.
- Vet geometry PASS2s.
- Fuzz5s PASS,152978 ejecuciones; motor5.021s/comando10s.

El benchmark carga y verifica cada blob fuera del timer y recorre sus triángulos por índice. Incluye la selección i%triangleCount y el cálculo por demanda; no mide una consulta de Zone ni compara con acceso a un array nativo cacheado.

| Benchmark local | Iteraciones | ns/op | B/op | allocs/op |
|---|---:|---:|---:|---:|
|arena_proxy |16058514 |72.58 |0 |0 |
|arena_wall_a |16765020 |71.90 |0 |0 |

CPU reportada Intel Core i9-14900KF; GOMAXPROCS2/cuota CPU2. Son tiempos locales amortizados de benchmark, no tiempo CPU de un proceso Zone ni una garantía de rendimiento. Motor de benchmark2.542s, comando6s. El coste adicional de recomputar se paga por consulta; no se presenta como ahorro general de CPU o memoria de Zone. Comandos/start/end/exit y logs están conservados.

Quedan fuera otras variantes de reader, compactación/mutaciones no cubiertas, topología, BVH, transformaciones, selección de contactos y control del caller Ray. No se conecta automáticamente esta normal a Ray ni se habilita colisión o gameplay.
