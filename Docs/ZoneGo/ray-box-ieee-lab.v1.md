# Hoja Box/Ray y wrapper Ray/Box IEEE de laboratorio v1

`IntersectBoxRayIEEELab` porta la hoja directa3515f110, y `IntersectRayBoxIEEEInOutLab` modela por separado el wrapper3515f690, incluido su cambio del featureword cuando la hoja devuelve miss. Ambas APIs reciben valores en un frame explícito y devuelven valores sin aliases, arrays persistentes ni caché. No se conectaron al World, worker, BVH, transformaciones de caller ni selección final de contactos.

El perfil adicional exige inputs consumidos e intermedios ejecutados finitos, IEEE/RNE con underflow gradual. No se observó el MXCSR retail: FTZ/DAZ, otros modos de redondeo y excepciones impiden afirmar paridad runtime universal. No se exige aquí basis ortonormal, extents positivos ni validez geométrica adicional que la hoja no comprueba.

Inicio de implementación2026-12-07 02:11:08 UTC; dos fuentes Go congeladas después de gofmt Linux02:17:22 UTC. Pruebas02:17:48..02:18:07 UTC. Dossier: `E:/AAEmu/rama_10/artifacts/zonego/native-navigation/ray-box-ieee`.

## Autoridad y selección exacta

El [contrato nativo](native-ray-box-leaf.v1.md) queda intacto. Physics dedicado r575, `cryphysics_dedicate.dll`,2192384 bytes, base35000000, SHA-256 `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`.

La selección se probó desde el dispatcher3514dfd0: `index=typeB+typeA*8`, puntero8B, stride de fila64B, tabla35209d50. El setup CBoxGeom3513a330 publica tipo0/stride64 y Ray3519a5c0 publica tipo3/stride24. Por ello `[0][3]`, slot35209d68, contiene3515f110; `[3][0]`, slot35209e10, contiene3515f690. No se eligió una dirección por analogía con CryEngine.

`physics-query/view-de1fa1fc65.json`, SHA `9afe5f9e52bf462450cd3bc7866acf6e97310ca79efea280f2c9d691a684dca3`, contiene los cuerpos completos:314 instrucciones/1392 B para la hoja y18/57 B para el wrapper. `ray-box-leaf/leaf-closure-pe.v1.json` conserva comparación de instrucciones/constantes contra el PE y cobertura .pdata completa; hoja sin callees, wrapper con la única llamada a la hoja. Este port reutilizó esos exports: cero consultas Ghidra nuevas y ninguna ejecución de DLL.

## Entrada y validez de salida

`BoxRayIEEEInput` contiene `Box64 [64]byte`, `Origin Vec3` y `Delta Vec3`, todos por valor. Box64 usa little endian:

| Byte | Campo consumido |
|---|---|
|00..20h |9 float32 de basis, filas XYZ de12 B |
|24h |word raw de orientación: no leído ni validado por esta hoja |
|28h..30h |Centro XYZ float32 |
|34h..3ch |Semiextents XYZ float32 |

Origin y Delta están en el mismo frame suministrado que la caja. Delta es desplazamiento, no dirección unitaria. Una caja archivada de un PhysicalBlob no se transforma automáticamente en la primitiva materializada por el caller. No se resuelven entidad, partScale, pose ni coordenadas de mundo. Esta hoja tampoco lee Control10 del output+28h usado por la hoja triángulo.

La llamada directa devuelve `(result, hit, error)`. Sólo con error=nil e hit=true es válido el resultado: dos puntos XYZ con los mismos bits, normal XYZ sin normalizar y `FeatureRaw=20402040h`. `RawOutputWords()` copia esos40 B a diez u32. `DerivedFraction` y `FractionDerived=true` exponen el cociente interno convertido a f32; ese valor no es un campo observado del output nativo. En miss o error se devuelve resultado cero inválido.

El wrapper recibe además `previous [10]uint32`, preservado por valor. En hit devuelve los puntos y normal directos y revierte los cuatro bytes del feature a40204020h. En miss válido conserva las primeras nueve palabras previas y revierte también el feature previo. No niega la normal. El contenido raw previo puede incluir cualquier patrón de bits, sin exigir floats finitos: en miss es memoria preservada, no un resultado de intersección válido. Ante un error adicional del perfil Go, la API devuelve previous intacto; esa política no se atribuye a un camino de excepción nativo.

`ErrBoxRayIEEENonFiniteInput` y `ErrBoxRayIEEENonFiniteIntermediate` envuelven `ErrBoxRayIEEEProfile`. Se validan21 valores consumidos:9 basis,3 centro,3 semiextents,3 origen,3 desplazamiento; el word de orientación puede contener incluso bits NaN. Overflow antes de un posible descarte produce error adicional, no un miss retail supuesto. No se publican escrituras parciales después de error.

## Orden numérico preservado

Las helpers de operaciones fijan una conversión explícita después de cada operación f32 o f64, sin FMA ni reasociación. Primero SUBSS de origen−centro; las proyecciones por fila se reducen en f32 X+Y y después Z, y sólo después se convierten a double.

Cada eje0,1,2 toma el bit de signo del desplazamiento proyectado, incluido−0. Negar un semiextent usa XOR80000000h. Los intervalos se mantienen como pares numerador/denominador, con límites iniciales(0,1)/(1,1) y ejes−1. Se conservan las comparaciones racionales y su bias double de bits2f52f8ac174d6123, las actualizaciones estrictas y el predicado final del contrato. No se sustituyen por slabs genéricos, max/min de cocientes ni pruebas inventadas de dirección cero.

Si no se actualizó ningún eje, el resultado es miss aunque el segmento esté dentro. Se elige el límite inferior si existe; si no, el superior. Denominador seleccionado cero conserva fracción+0 sin dividir. En otro caso DIVSD seguido de CVTSD2SS. Los puntos usan MULSS/ADDSS con esa fracción f32, sin clamp.

La normal es la fila seleccionada, multiplicada por el signo de la proyección f32 del punto−centro. El signo reproduce SAR30/AND−2/INC sobre los bits, no una conversión numérica float→int. Los ceros con signo son observables en puntos y normales. No se normaliza la basis ni se cambia el empate entre ejes.

## Expectativas independientes y comprobación

`derive-raybox-vectors.py` es un intérprete acotado de los332 registros de instrucciones del export, con registros GPR/XMM, memoria, ramas y llamada del wrapper. No importa el Go ni ejecuta la DLL. Hace las operaciones f32 mediante pack/unpack después de cada operación escalar y mantiene los intermedios double separados. Las dos entradas consumen el mismo corpus, pero sus buffers in/out y retorno se interpretan por instrucciones distintas. Sus límites y política de no finitos coinciden expresamente con el laboratorio; no son una emulación general de Windows/SSE/MXCSR.

`derived-vectors.v1.json`, SHA `36a2ec9d91872595de6a0eb8fbfbdc76fb4040dec4ce367defcab690dd3999f9`, contiene1712 entradas sintéticas:201 hit,1445 miss,63 errores de input y3 de intermedio. Incluye entradas/salidas en bits, fracción interna marcada, orientación ignorada, basis rotada/no unitaria, caras/aristas/vértices, empates, estacionarios, ceros con signo, subnormales y random determinista. No contiene capturas DLL ni afirma1712 casos retail. La interpretación ejecutó al menos una vez las332 direcciones estáticas; ello no demuestra todas las combinaciones de ramas. Ocho entradas distinguen el resultado del contrafactual con bias cero.

`TestBoxRayIEEEInstructionVectors` cotejó bit a bit los1712 resultados directos y los1712 buffers inversos, incluida fracción en hit y preservación/inversión del feature en miss. Ese test exige `AAEMU_BOXRAY_VECTORS` y verifica el SHA del corpus, identidad del binario/export y conteos antes del cotejo. El pase registrado lo suministró y no tuvo SKIP. Otros tests fijan expectativas pequeñas de boundary/bias/ties, errores, word ignorado, signed zero, independencia de valores, concurrencia y0 allocs por llamada en hit/miss para ambas APIs.

La ejecución fue sólo Docker Linux, CPU 2/RAM 1 GiB, red deshabilitada. El contexto se generó en RAM desde HEAD41 `6596962914d712562d96dc48d742e6fb8d62c52d` y exactamente estos dos overlays, sin incluir archivos parcialmente escritos por otros agentes. Fuente y helper de empaquetado quedaron intactos. El root publicó HEAD42 después; la validación aquí sigue identificada con su contexto probado.

| Comando | Resultado |
|---|---|
|go test geometry, `^TestBoxRayIEEE`, una pasada |4 tests PASS; corpus sin SKIP |
|go vet geometry |PASS |
|FuzzBoxRayIEEE,5 s, 2 workers |172516 ejecuciones PASS |

Los logs y `command-timings.tsv` distinguen tiempo de comando de duración interna: test 6 s, vet 2 s, fuzz 11 s de comando con 5.083 s internos del test/fuzz. No se midieron RSS, RAM de Zone ni coste de gameplay. Cero asignaciones por llamada no implica ahorro equivalente en un World.

## Fronteras pendientes

Quedan caller/materialización de caja, transformaciones locales↔mundo, filtros de partes/superficies, enumeración por BVH, presupuestos de consulta, selección final de contactos y lifecycle dinámico. Esta primitiva no integra automáticamente rayos sobre proxies ni convierte un bbox visual en collider. El perfil IEEE no sustituye la observación del MXCSR original ni prueba paridad fuera de sus inputs/intermedios admitidos.
