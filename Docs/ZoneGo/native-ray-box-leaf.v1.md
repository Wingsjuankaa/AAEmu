# Dispatch y hoja nativa box–ray/ray–box — v1

El cálculo numérico directo está en **3515f110 con argumentos Box64,Ray24,Output40**. La entrada Ray/Box de la tabla,3515f690, es un wrapper que invierte los dos punteros y revierte los cuatro bytes de feature. No niega la normal. Se cierran la selección exacta, los cuerpos y el grafo IEEE de esta unidad; no se implementa Go ni un raycast de World.

Dossier: `artifacts/zonego/native-navigation/ray-box-leaf`. Physics dedicado AA10,2192384B, base35000000, SHA `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`. Todos los VA/offsets escritos como hex son de ese módulo. No se ejecutó la DLL ni se alteraron Go/Java/Git/runtime/docs anteriores. Los dos batches reutilizaron el índice Physics existente RO; no hubo importaciones o extracción de assets.

## Elegir la entrada después de probar stride y tipos

`3514dfd0` llama el dispatcher en3514e3f7. Las instrucciones retenidas en `dispatch-selection-pe.v1.json` muestran:

```text
3514e3d0: cargar tipoA i32 desde contextoA+118
3514e3d7: cargar tipoB i32 desde contextoB+118
3514e3e3: índice = tipoB + tipoA*8
3514e3ec: base del módulo =35000000
3514e3f7: CALL qword ptr [base + índice*8 +209d50]
```

Por tanto son **8 entradas por fila, punteros8B, stride64B**, no filas de32 ni una tabla de direcciones RVA de4B. `geometry-vtables-pe.v1.json` y los cierres anteriores identifican las vtables; se revalidaron los punteros pertinentes antes de consultar kernels:

| Receptor | Slot de setup+1a8 | Tipo de primitivo que guarda en contexto+118 | Stride en contexto+148 |
|---|---|---:|---:|
|CBoxGeom,vt351ef8a8 |3513a330 |0 |64B |
|CRayGeom,vt351eeb58 |3519a5c0 ya cerrado |3 |24B |

CBoxGeom+8→350376d0 devuelve0 y CRayGeom+8→35024cd0 devuelve3, pero **no se usó sólo ese parecido para elegir el dispatcher**. Se consultó primero el setup de caja.3513a38c hace XOR R8D,R8D;3513a3b6 lo guarda en+118;3513a3bd guarda40h en+148. El setup de Ray está cerrado en `native-physical-ray-kernels.v1.md`.

| Par de tipos | Dirección de slot | Bytes del puntero LE | Destino |
|---|---|---|---|
|[0][3],Box/Ray |35209d68 |10f1153500000000 |3515f110,cálculo directo |
|[3][0],Ray/Box |35209e10 |90f6153500000000 |3515f690,wrapper inverso |

`view-7541499c30` contiene sólo3513a330. Después de ese tipo confirmado, `view-de1fa1fc65` exportó los dos destinos exactos de la tabla. Se preservan exports y manifests por referencia, no se copiaron índices. El archivo inicial de selección marca los destinos como candidatos mientras faltaba el setup; `leaf-closure-pe.v1.json` registra la resolución final.

## Clausura de cuerpos y constantes

`verify-ray-box-closure.py` revalida los bytes y reconstruye `.pdata`/unwind. No hay instrucciones omitidas ni cap del helper en estos cuerpos:

| Función | Instrucciones | Bytes | `.pdata` cubierto | Dependencias |
|---|---:|---:|---:|---|
|3513a330,setup |38 |205 |205/205 |Tiene virtual de preparación; no se cierra aquí su árbol completo. |
|3515f110,leaf Box/Ray |314 |1392 |1392/1392 |Sin callees. |
|3515f690,wrapper Ray/Box |18 |57 |57/57 |Sólo llama3515f110. |

El intervalo del leaf es3515f110..3515f680, exclusivo. El wrapper ocupa3515f690..3515f6c9. Se verificaron además3rangos/48B de constantes referenciadas del batch; los valores activos son:

| VA | Tipo/bits | Valor/uso |
|---|---|---|
|351eda90 |f64,3ff0000000000000 |1,denominadores iniciales y extremo superior inicial |
|351f2cf0 |f64,2f52f8ac174d6123 |1e−80,bias de comparación racional |
|351ed620 |word80000000 |XOR del bit de signo float32 |

No se reemplaza la constante double por un epsilon float32. El cierre completo aquí es de estas dos hojas/cuerpos;351c9910 sigue siendo parcial y no se declara cerrado el camino físico global.

## Buffers y offsets consumidos

3515f110 recibe RCX=Box64,RDX=Ray24,R8=output. Box64 usa:

| Offset hex | Datos |
|---|---|
|00..20 |9float32 de basis, tres filas de3float32,stride12B |
|24 |word de orientación archivado: **esta hoja no lo lee** |
|28,2c,30 |Centro XYZ float32 |
|34,38,3c |Semiextents XYZ float32 |

Ray24 contiene origenXYZ@00..08 y desplazamientoXYZ@0c..14. No se toma una dirección unitaria ni una longitud independiente. El output tiene dos puntosXYZ@00..14, normalXYZ@18..20 y featureword@24, total40B. **No se lee param3[10]/offset28**: el control adicional de la hoja triángulo no forma parte de este cálculo.

El lector de assets ya cerró la caja64 de proxy_box dentro del blob kind0 y su SHA. Eso demuestra una fuente de datos locales, no que el buffer bruto del archivo llegue siempre sin transformación a esta hoja: setup/materialización de primitivas, pose de instancia/escala, árboles y World son contratos separados. La hoja siempre usa la basis suministrada; no cambia a identidad por el word de orientación ni valida aquí ortogonalidad, escala, semiextents positivos o validez de una caja del mundo.

## Grafo IEEE del cálculo directo

En lo siguiente f32 y f64 indican redondeo **después de cada** operación; no se fusionan productos/sumas. Las conversiones f32→f64 son exactas. Se describe el dominio finito IEEE para fijar el grafo, no una política nativa demostrada de rechazo de no finitos.

### Proyección inicial

Calcular por SUBSS `w=f32(origin−center)`. Para cada fila r de basis:

```text
o_i = f64(f32(f32(f32(r.x*w.x)+f32(r.y*w.y))+f32(r.z*w.z)))
d_i = f64(f32(f32(f32(r.x*delta.x)+f32(r.y*delta.y))+f32(r.z*delta.z)))
```

La reducción es X+Y y después Z. Se calcula en float32 antes de almacenarse como double. Hacer la matriz completa en double cambia los inputs de las comparaciones siguientes.

Inicializar par L=(numerador0,denominador1), U=(1,1), axisL=axisU=−1. Los ejes se procesan en orden0,1,2; sólo actualizaciones estrictas cambian la elección y sus empates conservan el estado previo.

### Candidatos por eje y signo de bits

Para cada eje, tomar c=bit31(float32(d_i)). **Es SHR de los bits, no una conversión numérica a int ni comparación d<0**;−0 tiene c=1. Formar sigma=f64(1−2*c), que vale+1/−1. h es el semiextent float32:

```text
negative_h = float32_from_bits(bits(h) XOR80000000)
Nnegative = f64(f64(f64(negative_h)−o_i)*sigma)
Npositive = f64(f64(f64(h)−o_i)*sigma)
D         = f64(sigma*d_i)
```

Asignar candidato[c]=(Nnegative,D), candidato[1−c]=(Npositive,D). Así se obtienen n0,d0 y n1,d1; ambos denominadores son D pero se conservan los puntos de redondeo/almacenamiento. No se divide por cada dirección ni se usa un reciprocal aproximado para elegir intervalos.

### Comparaciones racionales con bias double

Sea E=f64 de bits2f52f8ac174d6123. Cada multiplicación, resta y suma siguiente se ejecuta por separado en binary64:

```text
pL = f64(f64(f64(L.den*n0)−f64(d0*L.num))
         +f64(f64(n0−L.num)*E))
si pL>0: L=(n0,d0);axisL=i

pU = f64(f64(f64(n1*U.den)−f64(d1*U.num))
         +f64(f64(n1−U.num)*E))
si pU<0: U=(n1,d1);axisU=i
```

Después del tercer eje:

```text
pReject = f64(f64(f64(U.den*L.num)−f64(U.num*L.den))
              +f64(f64(L.num−U.num)*E))
si pReject>0: miss
si (axisL AND axisU)==ffffffff: miss
```

Las ramas exactas son JBE para no actualizar L, JNC para no actualizar U y JA para rechazar al final. No se sustituye este grafo por max/min de cocientes, una regla genérica slab, un epsilon alternativo ni una prueba separada inventada de dirección cero. La exigencia de que algún eje se haya actualizado es una condición real de esta hoja; no se fabrica un hit por estar el segmento dentro de un volumen.

### Punto, eje seleccionado y normal

Elegir L si axisL>=0; si sigue−1,elegir U. Inicializar t64=+0; si el denominador seleccionado es distinto de0, ejecutar DIVSD(num,den). Después **t32=f32(t64)** por CVTSD2SS. t no es un campo del output nativo; es un intermedio.

Para cada componente calcular con MULSS y ADDSS `point=f32(origin+f32(delta*t32))`. Copiar esos mismos bits a ambos puntos. No clamp de t ni doble cálculo de posiciones.

Copiar como normal la fila de basis del eje seleccionado. Luego obtener:

```text
q = f32(f32(f32(f32(point.x−center.x)*normal.x)
                +f32(f32(point.y−center.y)*normal.y))
          +f32(f32(point.z−center.z)*normal.z))
s = float32(((int32(bits(q)) >>30) AND fffffffe)+1)
normal = f32(s*normal) por componente
```

Para q finito, s depende del bit de signo, incluido−0. La decompilación aparente como cast `(int)(float)` no autoriza conversión numérica:3515f5eb..3515f5ff almacena bits, cargaECX,hace SAR/AND/INC y convierte ese entero+1/−1 a float32. No se normaliza la basis ni la salida. Una basis no unitaria produce esa normal escalada; no se cambia por una normal geométrica estimada.

Finalmente se escribe feature20402040 y retornaEAX=1. Las ramas miss retornan0 antes de escribir output. No hay llamadas a SQRT/RSQRT/CRT en el leaf.

## Wrapper inverso y validez de salida

3515f690 intercambia RCX/RDX, conserva el tercer puntero en RBX, llama3515f110 y después intercambia bytes output+24↔27 y+25↔26. En hit el word pasa de20402040 a40204020. No modifica los puntos ni niega la normal y no altera EAX. Es distinto del wrapper Ray/triángulo, que sí niega normal.

El intercambio se ejecuta **también si la hoja retorna0**. El caller no puede interpretar por ello un buffer antiguo como hit válido; un API portable que devuelva objeto cero en miss debe declararlo como política de su interfaz, no como simulación de la memoria in/out original. No se le atribuye semántica adicional al featureword.

## Límites antes de portar

Este cierre fija selección/ABI/grafo para un futuro perfil explícito. No se generaron capturas DLL ni vectores numéricos nuevos y no se afirma que los estados de float o las excepciones del motor sean IEEE/RNE graduales: MXCSR FTZ/DAZ/modo de redondeo siguen pendientes. Rechazar inputs/intermediarios no finitos, matrices/semiextents no válidos o limitar el dominio serían gates adicionales del port, que deben nombrarse.

Faltan materialización/transformaciones de los buffers para cada caller, BVH/candidatos, filtros de entidades/partFlags/superficies, elección final de contactos y lifecycle dinámico del World. La caja de un CGF o su bbox visual no se promueve a collider por disponer de esta hoja. No se habilitó movimiento, navegación ni consulta física de gameplay; tampoco se afirma ahorro de memoria/CPU de una Zone.
