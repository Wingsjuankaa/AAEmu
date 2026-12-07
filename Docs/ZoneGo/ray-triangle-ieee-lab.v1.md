# Hoja ray–triangle IEEE de laboratorio v1

`IntersectRayTriangleIEEELab` porta la aritmética de la hoja directa3515ab20 con origin/displacement, tres vértices, normal y Control10 explícitos. Conserva el orden y las precisiones intermedias demostradas. No introduce un algoritmo geométrico alternativo, normalización, rechazo por área cero, clamp de fracción ni un default universal para Control10.

Es una primitiva numérica interna de laboratorio: no integra caller físico, BVH, worker, mundo, importer de malla ni collider. Los errores por inputs/intermedios no finitos son política adicional del perfil Go; no se atribuyen al retorno retail. El estado MXCSR del motor, incluidas FTZ/DAZ, no se observó y no se promete paridad runtime universal.

Inicio2026-12-07 01:12:26 UTC; fuentes congeladas01:25:40 UTC. Evidencia: `artifacts/zonego/native-navigation/ray-triangle-ieee` bajo la raíz canónica `E:/AAEmu/rama_10`.

## Autoridad original

Physics dedicado AA10: `cryphysics_dedicate.dll`,2192384 bytes, SHA-256 `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`, base35000000. VA3515ab20 corresponde a RVA0015ab20. El intervalo3515ab20..3515b1c9 abarca395 instrucciones/1705 bytes, sin huecos y sin callees; seis fragmentos pdata encadenados cubren la función completa.

El export `view-8c96da071f.json`, SHA `c471aaf8e98963a36c984003d6324a93399a9d6e6d9bc22f4d22664b774130bf`, y `ray-triangle-leaf-pe.v1.json` conservan la evidencia de Root. `leaf-export-pe-verification.v1.json` volvió a comparar las395 instrucciones y siete rangos de constantes (112 bytes) con el PE exacto. Los otros dos getters incluidos en el export compartido no forman parte de este port.

No hubo importaciones, consultas Ghidra nuevas, modificaciones de Java/Scripts, ejecución de DLL ni cambios de código previo. Sólo se añadieron `geometry/raytriangle_ieee.go`, su test y este documento; no hizo falta un CLI.

## ABI de la hoja y API de laboratorio

| Original | Input explícito |
|---|---|
| param1[0..2] | Origin XYZ float32 |
| param1[3..5] | Delta XYZ float32: desplazamiento, no dirección unitaria |
| param2[0..8] | Tres vértices XYZ float32 |
| param2[9..11] | Normal suministrada XYZ float32 |
| param3[10], byte+28h | Control10 float32 de entrada |

`RayTriangleIEEEInput` pasa esos19 valores por valor. La función devuelve `(result, hit, error)`. Sólo con error=nil/hit=true es válido `RayTriangleIEEEResult`:

| Bytes del output original | Resultado |
|---|---|
| +00..+0b | Points[0] |
| +0c..+17 | Points[1], misma secuencia de bits |
| +18..+23 | Normal copiada, sin normalizar ni invertir |
| +24..+27 | FeatureRaw=20402040h |

`RawOutputWords()` proyecta esas diez palabras u32. El scalar Control10 que estaba en +28h no se sobrescribe por la hoja; en la API sigue siendo un input independiente. No se asigna significado adicional a los bytes de FeatureRaw.

`DerivedFraction` y `FractionDerived=true` exponen de forma marcada el cociente interno N/D. **Ese cociente no es un campo de fracción observado en el buffer nativo de salida.** En miss/error, la API devuelve un objeto cero inválido y hit=false; no simula un buffer in/out previo ni escrituras parciales fuera del perfil finito.

Los inputs son finitos; cada operación ejecutada se controla antes de publicar resultado. `ErrRayTriangleIEEENonFiniteInput` y `ErrRayTriangleIEEENonFiniteIntermediate` envuelven `ErrRayTriangleIEEEProfile`. Bajo este perfil, un caso geométricamente fuera puede producir error adicional si antes ejecutó un overflow; no se transforma ese error en un miss nativo supuesto. Subnormales y ceros con signo se evalúan con float32 Go, sin fijar MXCSR del motor.

## Grafo numérico conservado

Constantes originales:1f,−1f,2f; máscara absoluta7fffffff; nearParallel bits322bcc76; umbral double +0, bits0000000000000000. Los bloques de instrucciones relevantes son:

| VA | Operación |
|---|---|
|3515ab4e..ab85 | dot y rechazo near-parallel |
|3515ab8e..abcf | signo−1 si dot<0; +1 en otra rama, incluido−0 |
|3515abcf..ad0f | numerador, denominador positivo y punto escalado; factor de normal |
|3515ad0f..ad2b | predicado de tramo absoluto, sin cociente |
|3515ad34..ae75 | edge0 |
|3515ae7b..afb1 | edge1 |
|3515afb7..b0de | edge2 |
|3515b12e..b1b3 | división y diez palabras de salida |

Todos los productos/sumas nombrados f32 se redondean por separado. El dot reduce **Y+X, luego Z**. Se rechaza si `f32(dot*dot) <= f32(Control10*nearParallel)`. Tras elegir signo, N es el dot de vertex0−origin con la normal, en el mismo orden, multiplicado por signo; D=signo*dot.

Se forma `Q=f32(f32(origin*D)+f32(delta*N))` por componente. El factor K es el cuadrado de normal con reducción X+Y, luego Z, multiplicado por D, todo f32, y después convertido a double. El predicado de tramo es `abs32(f32(f32(N*2)−D)) <= D`. No se sustituye por 0<=N/D<=1.

Por cada edge se resta el vértice de Q usando la secuencia **MULSS(vertex,D)→conversión a double→SUBSD(Q,product)→CVTSD2SS**. Sus componentes entran en productos/restas f32 de cross/dot, reduciendo el término Y más X y después Z. El signed-square `f32(abs32(edgeDet)*edgeDet)` mantiene el signo del determinante.

La reducción final del edge es **double**: se suma ese signed-square convertido a double con el producto double de dos factores previamente redondeados f32, edgeLenSquared*Control10 y K. COMISD acepta >=double0. Rehacer esa suma/producto final en f32 cambia decisiones. Sólo si pasan los tres edges se calcula fraction=f32(N/D) y `point=f32(f32(delta*fraction)+origin)`.

Los casts explícitos de Go impiden eliminar redondeos mediante fusión. Los productos/sumas independientes pueden agruparse en variables distintas a los registros, pero se conserva el grafo de dependencias y los puntos de conversión de las instrucciones. El port no toma un cross/dot completo en float64 como atajo.

## Casos que no deben corregirse por intuición

- En el origen, un caso entregado por la hoja tiene fracción derivada−0 (80000000), con punto en el plano.
- `originZ=−1e−10, deltaZ=−1` puede pasar el predicado redondeado y producir una fracción apenas negativa y puntoZ=0. El port no agrega clamp.
- Un triangle de área cero con normal suministrada no nula puede pasar estos predicados. La hoja no calcula ni valida esa normal; el port tampoco inventa una regla de área mínima.
- El rayo puede entrar desde ambos lados y la normal de salida sigue siendo la suministrada. Winding/normal sí afectan los signed edge predicates.
- Control10 finito, incluso negativo en experimentos de esta hoja, se evalúa como scalar explícito. Eso no demuestra que un caller de producción genere valores negativos ni autoriza atribuirle un nombre físico nuevo.

## Callers como provenance separada

`native-physical-ray-kernels.v1.md` cierra el contexto de la hoja directa: el fastpath de CTriMesh escribe Control10=+0; el camino genérico prepara el scalar con la expresión SSE `t=((a+b)−abs(a−b))*0.5`, seguida de `t*t`, con redondeos separados y a/b desde +10 de los receptores. No debe reemplazarse por math.Min ni imponerse+0 universalmente.

La tabla original despacha [kind3][kind1] a3515ab20. El wrapper inverso3515b1d0 cambia el orden de argumentos y modifica feature/normal incluso después de miss; **no** es la API implementada aquí. La normal suministrada procede de otro flujo del mesh, cuya producción se investiga por separado. Este port no genera normales ni acepta un World/BVH por disponer de una hoja aritmética.

## Referencia Python independiente

`derive-raytriangle-vectors.py` interpreta los opcodes y el control flow del export, con memoria/GPR y los valores escalares SSE necesarios. No es una emulación completa de CPU, excepciones, ABI observable de registros o MXCSR. Los high lanes no se usan como observación numérica de la hoja; UNPCKLPS usa el mismo src/dst y no hay extracción de high-half que altere el resultado escalar modelado.

Las expectativas se generan ejecutando esa interpretación estática con redondeo IEEE nearest/even y gradual underflow, no copiando la fórmula Go ni ejecutando DLLs. Incluye casos cerrados, vecinos de thresholds, geometría sintética con normal suministrada, random determinista, ceros/overflow y no finitos rechazados por la política adicional. Los normals sintéticos usados para construir algunos casos no se presentan como normales producidas por CTriMesh retail.

Corpus `derived-vectors.v1.json`:3732 casos,2159 hit,1506 miss,57 errores de input y10 de intermedio. Se ejecutaron las395 direcciones de instrucciones de la hoja en el modelo; esto no significa cobertura de estados de un motor real. **169 casos distinguen una reducción edge f64 de una variante toda f32**. La auditoría contrafactual `mixed-precision-discriminators.v1.json` confirma que los169 cambian también el resultado final hit/miss al reducir en f32; no es sólo una diferencia interna sin efecto. Esa variante no genera las expectativas nativas.

## Validación y límites

Fuentes Go congeladas01:25:40 UTC; ninguna edición posterior. `source-context-manifest.json` identifica HEAD `8e18bac30e4c601b31ea94fa5e62ffbbc2c006f0` más exactamente los dos overlays propios: contexto en RAM de1116160 bytes/171 archivos. No incluye trabajo ajeno sin commit y no se creó copia de checkout/cliente/índice/runtime.

Go1.27.4 Linux/amd64/v1, imagen fijada `golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280`, CPU2/RAM1GiB, sin red, CGO0. El tar de fuentes se extrae sólo en tmpfs efímero; los hashes de overlays y helper permanecieron iguales.

- Focalizadas PASS,3732 vectores bit a bit, incluida fracción derivada y diez palabras de salida; package0.020s/comando5s.
- Fronteras origen/extremo/edges/vértices/parallel/control/zero, normales/copia raw, área cero, overflows, pureza/concurrencia y AllocsPerRun0 en hit PASS.
- Vet geometry PASS2s.
- Fuzz5s PASS:187109 ejecuciones, motor5.105s; comando10s con preparación.

No se repitió fullmodule ni se añadió CLI. El primer intento de orquestación terminó antes de tar/compilación por CRLF del script; `attempt-1-crlf` conserva ese fallo. Se corrigió sólo el runner a LF y se ejecutaron las comprobaciones anteriores sobre las mismas fuentes congeladas.

Persisten los límites de perfil finito/MXCSR y de caller/BVH/mundo. Una futura integración debe suministrar y verificar sus propios inputs, transformaciones, normal y Control10, y decidir cómo tratar los errores adicionales. No se habilitó ninguna consulta física de gameplay.
