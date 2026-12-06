# Contrato nativo de pertenencia a áreas AA10

Fecha: 2026-12-06. Target `rama_10`; frontera de investigación, sin consultas
Go implementadas ni waypoints habilitados. Autoridad: `cryaisystem_dedicate.dll`
r575 x86-64, base VA `0x31000000`, 2.160.640 bytes, SHA-256
`a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921`.
Las direcciones siguientes pertenecen exclusivamente a ese binario.

Se consultaron exports existentes y sus manifests de verificación. En el cierre
adicional de orden se ejecutaron tres consultas acotadas mediante el helper
existente al índice AI read-only, después de recibir exclusividad del agente
anterior; nunca hubo dos consultas Ghidra simultáneas. No se ejecutó la DLL ni
se modificaron Go, tests, scripts, helper o runtime.
La lectura de instrucciones prevalece sobre prototipos y expresiones ambiguas
del decompilador.

## Evidencia y alcance

| Función | RVA | Export existente | Hecho confirmado |
| --- | --- | --- | --- |
| AreaContains `31133d2c` | `0x133d2c` | `decompile-12b97fa468.json` | Height/Z y llamada al polígono |
| Polygon XY `3102d2b4` | `0x2d2b4` | `decompile-94ee09e747.json` | bbox, lista ordenada y cruce por paridad |
| Búsqueda de área `31133d7c` | `0x133d7c` | `decompile-b91cf136b8.json` | filtro MissionType y primer hit en recorrido runtime |
| Helper modifier `31060ab8` | `0x60ab8` | `decompile-94ee09e747.json` | campos runtime y llamada a `31091200` |
| Helper espacial `31149494` | `0x149494` | `decompile-f4ff6380f0.json` | mismos campos y llamada a `31091200` |
| Setter lista/bbox `31091200` | `0x91200` | `decompile-14cdf9d6a6.json` | copia de lista, semillas constantes y recorrido de puntos |
| Extensión bbox `310430d0` | `0x430d0` | `decompile-9b62769f26.json` | comparaciones y copia por componente, incluidos empates |
| Asignación de rango `3108f178` | `0x8f178` | `decompile-7c7027e21b.json` | vacía destino antes de copiar el rango |
| Inserción de rango `3108bf0c` | `0x8bf0c` | `decompile-38076f39f7.json` | avanza el origen e inserta antes de posición fija |
| Nodo XYZ `31037d38` | `0x37d38` | `decompile-94d69f98cc.json` | enlaces next/prev y copia literal de 12 bytes |

Los manifests de los siete exports del kernel y construcción afirman coincidencia
de cada instrucción/rango de datos con el PE original. Se comprobó que cada
SHA del JSON coincide con `export_sha256` de su manifest. Para los cuatro exports
iniciales se reutilizó la verificación existente; para los tres de copia, el
helper verificó nuevamente los bytes contra el PE al producirlos. Es análisis
estático y nunca una validación dinámica del código de juego.

## AreaContains: orden Z y luego XY

RCX apunta al Vec3 de consulta; RDX al área. Los campos float32 del área son
MinZ en +0x00, MaxZ en +0x04 y Height en +0x08. No se calcula Height desde los
otros dos valores durante esta consulta.

1. `31133d30..31133d3c`: MOVSS Height, COMISS contra `311cfde8`, JBE omite Z.
   El umbral es **bits f32 `0x3727c5ac`**, bytes `ac c5 27 37`, valor
   `9.999999747378752e-06`. No usar una tolerancia decimal nueva.
2. Sólo si Height es mayor que ese f32, lee query.Z. `31133d47..31133d50`
   rechaza MinZ > Z y Z > MaxZ. Para entradas finitas, ambos extremos Z son
   inclusivos: MinZ <= Z <= MaxZ. Si Height es cero, negativo o igual al umbral,
   el test Z no se ejecuta.
3. `31133d56`: R8 = área+0x50, bbox XY; `31133d5a`: RDX = área+0x38, lista.
   `31133d5e` llama a `3102d2b4`, conservando RCX como consulta.
4. `31133d63..31133d65` normaliza el AL retornado a booleano no-cero.

La expresión decompilada que aparenta pasar un float como primer argumento de
Polygon XY es un artefacto del prototipo inferido: las instrucciones conservan
el puntero RCX. No se cambia el orden de parámetros a partir del pseudocódigo.

MissionType, WaypointConnections, Altered, BuildingID y Light no se consultan
en esta función. No hay consulta física, búsqueda de nodo ni nearest-point.

## Bbox XY: mínimo incluido y máximo excluido

`3102d2ba..3102d2e9` omite el bbox sólo si R8 es nulo. AreaContains siempre pasa
su dirección área+0x50; esa llamada no usa el camino sin bbox.

| Comparación / salto | VA | Resultado para finitos |
| --- | --- | --- |
| COMISS query.X,minX; JC | `3102d2c3..3102d2c7` | Rechaza X < minX |
| COMISS maxX,query.X; JBE | `3102d2cf..3102d2d2` | Rechaza X >= maxX |
| COMISS query.Y,minY; JC | `3102d2d9..3102d2de` | Rechaza Y < minY |
| COMISS maxY,query.Y; JA hacia lista | `3102d2e6..3102d2e9` | Sólo continúa con Y < maxY |

Offsets del bbox respecto a R8: minX +0x00, minY +0x04, maxX +0x0c, maxY +0x10.
No consulta sus componentes Z. Para finitos es `[minX,maxX) × [minY,maxY)`.
Un eje de extensión cero o invertida rechaza todas las consultas finitas.
Un borde incluido por el bbox todavía debe superar el polígono; no significa
que todos los bordes mínimos de cualquier polígono sean incluidos.

El export adicional de `31091200(area,list)` cierra parte de la construcción.
Los helpers global y espacial lo llaman después de leer los puntos; el global
lo hace en `31060d14`. Si la lista recibida no es ya área+0x38, el setter llama
`3108f178` con su rango first/sentinel (`3109120f..31091227`). Después escribe
en minXYZ los bits `0x4b18967f` y en maxXYZ `0xcb18967f`, es decir,
**+9.999.999 y -9.999.999**, en `3109122c..31091245`. Recorre cada punto de la
lista final y llama `310430d0(bbox,puntoXYZ)` en `3109125b`.

`310430d0` queda cerrado por el export adicional verificado. No usa MINSS/MAXSS.
En cada eje, el mínimo ejecuta COMISS point,old y JA conserva old; de lo
contrario copia point. El máximo ejecuta COMISS old,point y JA conserva old;
de lo contrario copia point. Para finitos equivale a copiar cuando point <= min
y cuando point >= max, respectivamente. En igualdad de +0/-0 gana el punto
**más reciente en ambos lados**, no una política min=-0/max=+0.

| Componente | Comparación mínimo / JA | Comparación máximo / JA |
| --- | --- | --- |
| X | `310430d8..310430db` | `31043117..3104311a` |
| Y | `310430ee..310430f1` | `3104312a..3104312e` |
| Z | `31043105..31043108` | `3104313f..31043143` |

Las semillas finitas y los empates ya demuestran que no corresponde reemplazar
automáticamente la construcción nativa por `AreaBlock.RecordBounds`, iniciado
en el primer punto y con min/max Go. Si todos los puntos de un eje superan
+9.999.999, el mínimo nativo permanece en esa semilla; si todos están por debajo
de -9.999.999, el máximo conserva su semilla negativa. Con cero puntos conserva
las seis semillas, por lo que el bbox queda invertido y rechaza los finitos.

La copia de rango quedó cerrada por las tres consultas adicionales descritas
abajo. El kernel de consulta y la construcción sobre una lista explícita quedan
descritos. El estado MXCSR sigue sin observarse.

## Copia y orden de puntos cerrados

`31091200` evita la autoasignación cuando origen == área+0x38, pero reconstruye
el bbox en ambos casos. Si son distintos, pasa sourceFirst y sourceEnd a
`3108f178`; aquí sourceEnd es el sentinel. Los tres helpers siguientes bastan
para cerrar el camino exitoso de copia; no se siguió el allocator ni las ramas
de excepción, porque no deciden orden o contenido en ese camino.

1. `3108f178`, `3108f190..3108f1be`: reinicia los dos enlaces del sentinel
   destino y su count, recorre y destruye los nodos antiguos. En
   `3108f1c0..3108f1d9` llama `3108bf0c` con destino, posición=head vacío,
   sourceFirst y sourceEnd. No concatena contenido antiguo.
2. `3108bf0c`, `3108bf0c..3108bf0f`: rango vacío retorna. Para cada nodo fuente
   toma payload=source+0x10 (`3108bf33`), pasa la posición destino fija y su
   predecesor (`3108bf37..3108bf41`), e inserta el nodo nuevo antes de ella.
   La posición es el head/sentinel durante la asignación del área.
3. `31037d38` solicita 0x20 bytes en `31037d47..31037d55`. En el camino exitoso
   escribe new.next=posición y new.prev=predecesor
   (`31037d66..31037d69`), y copia X/Y/Z con **tres MOV de 32 bits** en
   `31037d72..31037d7f`. No hay conversión, suma, normalización de ±0/NaN,
   comparación o consulta de MXCSR al copiar esos 12 bytes.
4. El caller completa posición.prev=new y oldPrev.next=new
   (`3108bf65..3108bf6d`), incrementa count y avanza source=source.next
   (`3108bf70..3108bf82`). Al repetir antes del mismo head, el orden destino es
   A→B→C para origen A→B→C. No invierte, ordena ni deduplica puntos.

El helper de lectura global obtiene el head temporal en `31060c67`, lee cada
XYZ secuencialmente en `31060c92..31060ca3`, aplica sus ADDSS de offsets XY en
`31060cbc..31060cc0` y usa ese mismo constructor/linking al final del temporal
en `31060cd3..31060cfd`. Repite en orden de lectura antes de llamar al setter.
El helper espacial `31149494` conserva la misma secuencia. Así queda cerrado
el **orden archivado→temporal→área**, conservando duplicados y sin cambio de
orden en la copia.

Los valores de la lista ya incluyen las operaciones previas de offsets XY;
la copia exacta no prueba identidad bit a bit con los XYZ archivados originales.
Incluso sumar offset cero puede cambiar el signo de un cero, dependiendo de la
operación y el perfil IEEE. Z no recibe esa suma en estos helpers. Una primitiva
sobre coordenadas archivadas debe mantener explícito su espacio y perfil numérico.

No se afirma equivalencia de recuperación tras out-of-memory o el límite
`list<T> too long`; esos caminos no son necesarios para el kernel de un polígono
bien formado ni se implementan como política de consulta.

## Polígono XY: comparación exacta por arista

`3102d2ee..3102d2fa` obtiene el sentinel de la lista y su primer elemento.
Lista vacía retorna falso. En cada iteración A es el elemento actual y B su
siguiente; cuando el siguiente es el sentinel se sustituye por el primer
elemento (`3102d302..3102d30b`). Se visita también la arista último→primero,
sin exigir un punto final duplicado. No se ordenan ni deduplican los vértices.
El payload del nodo de lista conserva X en +0x10 e Y en +0x14.

Para valores finitos, la arista sólo es candidata si:

```text
(B.y <= query.y && query.y < A.y)
 || (A.y <= query.y && query.y < B.y)
```

Las ramas están en `3102d315..3102d331`. El extremo Y inferior se incluye y el
superior se excluye para cada arista. Una arista horizontal, incluida la de
longitud cero, no alcanza la división.

En una arista candidata, las instrucciones ejecutan operaciones escalares f32
separadas; la siguiente forma conserva sus puntos de redondeo:

```text
dy      = float32(A.y - B.y)              // SUBSS 3102d338
dx      = float32(A.x - B.x)              // SUBSS 3102d341
queryDy = float32(query.y - B.y)          // SUBSS 3102d347
product = float32(dx * queryDy)          // MULSS 3102d34d
ratio   = float32(product / dy)          // DIVSS 3102d351
crossX  = float32(ratio + B.x)           // ADDSS 3102d355
```

`3102d35b..3102d35f` hace COMISS crossX,query.X y JBE omite el cambio:
se invierte la paridad **sólo si crossX > query.X**, con igualdad excluida.
`3102d361..3102d36b` alterna el booleano inicial falso; el retorno final es esa
paridad (`3102d376..3102d379`). No usa winding number, distancia a arista,
epsilon XY, producto cruzado ni una rama especial de punto sobre segmento.

No reemplazar la secuencia por un cálculo float64 con conversión sólo al final,
ni por FMA. Para una implementación Go candidata deben forzarse los redondeos
f32 en los pasos relevantes. Preservar el orden A/B del archivo, conservado
por la copia nativa a la lista. Invertir un polígono conserva la geometría matemática,
pero no demuestra igualdad de cada resultado redondeado cerca de un borde.

## Degenerados, fronteras y selección entre áreas

No hay un check de mínimo de tres vértices, orientación, convexidad o simplicidad
en Polygon XY. Lista vacía retorna falso y un único punto no activa ninguna
arista. Dos puntos o puntos collineales se procesan como aristas ordinarias;
para ejemplos exactos su paridad puede cancelarse, pero no se generaliza eso
a todas las entradas f32, porque los dos sentidos pueden redondear distinto.
Los autocrucados conservan la regla de paridad, sin reparar su geometría.

En un cuadrado `(0,0),(4,0),(4,4),(0,4)` y bbox `[0,4)²`, `(0,2)` y `(2,0)`
son verdaderos; `(4,2)` y `(2,4)` son falsos. En el triángulo
`(0,0),(4,0),(0,4)`, `(2,2)` sobre la diagonal es falso por crossX == query.X,
aunque no está en el máximo del bbox. No existe una regla genérica
"todos los bordes están dentro".

La función externa `31133d7c` recorre el contenedor runtime en su orden de
iteración, exige MissionType exacto en `31133e22`, llama AreaContains en
`31133e2e` y retorna el primer hit en `31133e35..31133e7f`. Antes puede asignar
IDs negativos. Este export no establece el comparador del contenedor ni una
equivalencia entre ese orden y el orden archivado. Una futura consulta sobre
un modifier individual no debe prometer selección nativa entre áreas solapadas,
ordenar por ID/nombre o reutilizar BuildingID archivado como runtime.

## Vectores concretos propuestos

En `artifacts/zonego/native-navigation/area-query-contract/vectors.json` quedan
30 vectores XY, 11 de Height/Z, seis de construcción de bbox y cinco de copia,
con coordenadas,
bits f32, bbox explícito,
resultado esperado y traza de cada arista. `build_vectors.py` los deriva de las
ramas anteriores y verifica los SHA/manifests de los dos exports principales.
Se ejecutó Python en Linux Docker sin red; no es un oracle nativo ejecutado.
Las operaciones de los ejemplos usan valores pequeños exactamente representables;
no validan casos arbitrarios de división f32 ni un modo de redondeo runtime.

| Grupo | Casos clave y resultado esperado |
| --- | --- |
| Cuadrado | interior verdadero; bordes mínimos verdaderos; máximos falsos; justo antes de maxX (`0x407fffff`) verdadero |
| Orden/cierre | cuadrado invertido y con punto final repetido: interior verdadero; conservar ambas entradas como casos separados |
| Triángulo | interior `(1,1)` verdadero; diagonal `(2,2)` falso en los dos órdenes exactos; X una ULP antes de 2 verdadero y después falso para Y=2; borde X mínimo `(0,2)` verdadero |
| Cóncavo | `(2,3)` en la muesca falso; `(0.5,3)` en ala izquierda verdadero |
| Autocruzado | bowtie `(0,0),(4,4),(0,4),(4,0)`: `(2,1)` verdadero; `(2,2)` falso |
| Degenerados | 0/1 puntos con bbox explícito no vacío: falso; dos puntos y tres collineales exactos propuestos: falso |
| Bbox | extensión X cero/invertida: falso; bbox explícito que excluye `(2,2)` rechaza aunque el cuadrado lo contenga |
| Umbral Height | cero, negativo, anterior y exacto `0x3727c5ac`: omiten Z; siguiente `0x3727c5ad`: exige Z |
| Z | MinZ y MaxZ exactos verdaderos; f32 inmediatamente exterior falso; límites iguales incluyen exactamente ese Z; invertidos rechazan con Height activo |
| Construcción bbox | vacío conserva ±9.999.999; cuadrado normal; puntos enteramente fuera de las semillas; ±0 en dos órdenes muestra que ambos extremos conservan el último signo |
| Copia | tres payloads distintos en orden, origen vacío borra destino, un punto reemplaza, duplicados retenidos y autoasignación del setter omitida |

Los vectores de copia incluyen payloads opacos de 12 bytes con ceros de signo
distinto, subnormal y NaN/infinito para detectar una conversión indebida. Son
exclusivamente pruebas propuestas de MOV/copia, no inputs aceptados por el
decoder portable ni promesas de bbox/consulta para valores no finitos.

## Límites antes de una primitiva portable

1. La copia de lista y el orden archivado quedaron cerrados por los tres helpers
   adicionales. La construcción de bbox quedó cerrada por `31091200` y
   `310430d0`, sin asumir equivalencia con RecordBounds Go. No queda una
   instrucción ambigua en el camino exitoso de copia o del kernel finito descrito.
2. Un perfil portable IEEE que declare operaciones f32 separadas, redondeo
   round-to-nearest ties-to-even y preservación de subnormales es una elección reproducible,
   no evidencia del estado de la Zone retail. Los exports no fijan MXCSR,
   FTZ/DAZ, redondeo o máscaras de excepciones del
   proceso. COMISS distingue unordered mediante flags; con NaN puede además
   generar excepción según estado. No extender la garantía de finitos normales
   a NaN, infinito, subnormales o excepciones sin esa evidencia.
3. Incluso inputs finitos pueden desbordar o producir subnormales durante
   SUBSS/MULSS/DIVSS. Una política Go de rechazar esos casos debe etiquetarse
   como restricción adicional, no comportamiento nativo probado.
4. Resolver orden/comparador y ownership de IDs antes de seleccionar entre áreas.
5. Aplicar offsets de contexto sólo con el contrato confirmado del consumidor;
   estos vectores mantienen puntos y consultas en un mismo espacio explícito.

La frontera permite diseñar una consulta archivada acotada y sus regresiones.
No resuelve BuildingID runtime, GetEnclosing, suelo, passability, colisiones ni
transitabilidad de WaypointHuman; esas capacidades permanecen deshabilitadas.
