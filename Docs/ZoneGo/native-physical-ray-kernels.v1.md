# Entradas y callers de la hoja física Ray/triángulo — v1

La hoja `3515ab20` recibe origen y desplazamiento de un segmento, tres vértices, una normal suministrada y un campo de control float32. El caller especializado de CTriMesh suministra la normal almacenada por triángulo y control `+0`; el recorrido genérico suministra otro control calculado con SSE. La dirección normalizada de CRayGeom es un dato separado del desplazamiento de entrada. Esto cierra una unidad útil para una primitiva numérica explícita, sin completar RayWorldIntersection ni un collider.

Investigación cerrada el 2026-12-07. Evidencia nueva en `artifacts/zonego/native-navigation/physics-ray-kernels/caller`; exports conservados por referencia en `native-navigation/physics-query`. No se ejecutó ninguna DLL, se alteraron Go/Java/runtime/Git ni se importaron módulos o copiaron índices/assets. Physics se abrió sólo lectura con CPU2/RAM3GiB y quedó liberado sin sesiones.

## Procedencia y alcance de exports

Todos los VA son hexadecimales, base `35000000`, módulo dedicado `cryphysics_dedicate.dll`,2192384 bytes, SHA-256 `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`. No se trasladan estos VA a la DLL normal.

| Export de Physics | Funciones usadas | Alcance |
|---|---|---|
| view-995ce901ba |351c9910,350376d0 |Reutilizado. La clasificación inicial de351c9910 como parcial por tener2000 instrucciones queda corregida por la verificación completa del incremento103, descrita abajo. |
| view-8c96da071f |3515ab20 |Reutilizado. La prueba PE de root cierra395 instrucciones/1705 bytes, seis fragmentos `.pdata` chained, sin huecos ni callees. Otros métodos de este batch no se interpretan aquí. |
| view-63ab9f40cf |3514fd70 |Reutilizado para el camino genérico y sus llamadas concretas; no se presume resuelto cada delegado. |
| view-ccd29d1304 |350fdbe0 |Reutilizado para productor de normales; no se amplían aquí las conclusiones de su otro método. |
| view-1f6935b83f |3514d950,35199f50 |Nuevo: constructor CRayGeom y bbox de su segmento. |
| view-07f31971df |3514dfd0,35158080 |Nuevo: recursión genérica/dispatch.35158080 resultó caller de heightfield, no el caller de CTriMesh; sólo se registra esa distinción. |
| view-9dede8f424 |351d3620,3519a5c0,3515b1d0 |Nuevo: contextos triangle/ray y wrapper inverso. |

`verified-caller-exports.v1.json` revalida contra el PE5465 instrucciones de16 funciones incluidas en esos siete exports, conserva los caps por función y469 filas seleccionadas. La verificación positiva de bytes de un export parcial no cierra sus instrucciones omitidas ni todos los destinos indirectos. `ray-triangle-leaf-pe.v1.json` y `geometry-vtables-pe.v1.json`, producidos por root en el directorio padre, conservan la clausura de la hoja y el slot CTriMesh351f31c8+50→351c9910. Los manifests originales conservan verificación de instrucciones/datos/strings y SHA del Java congelado `16ba11f9caabce20946ed1c62021d97cae0db3e567b408eb9991f52a177d4664`.

## Identidad del receptor de tipo3 y disposición Ray

En351c9998..351c99b4, CTriMesh obtiene la vtable del segundo receptor, llama su slot+8 y exige retorno3. `ray-caller-pe.v1.json` cierra RTTI de CRayGeom: TypeDescriptor352092e8, COL351f4d68 con ajuste this=0, vtable351eeb58. Su slot+8 apunta a35024cd0, bytes `b803000000c3`, que devuelve3. Se identifica la clase de la fábrica observada, sin afirmar que ninguna otra implementación pueda devolver ese número.

La fábrica de primitivas usa el caso3→3514bb5d, llama al allocator y después al constructor3514d950. Éste escribe la vtable CRayGeom351eeb58, instala CRayBV351edec8 en this+58 y copia:

| Destino CRayGeom | Entrada/uso probado |
|---|---|
|+30,+34,+38 |Tres floats de origen desde el primitivo+0,+4,+8. |
|+3c,+40,+44 |Tres floats de desplazamiento desde+0c,+10,+14. Se preserva su longitud. |
|+48,+4c,+50 |Dirección normalizada calculada aparte; si la norma al cuadrado no supera la constante nativa, usa(0,0,1). |
|+10 |El constructor guarda float1. No se inventa nombre/unidad general de ese escalar. |
|+68 |Puntero a this+30 para el bloque de seis floats. |

35199f50 calcula centro `origin+displacement*0.5` y semiextents `abs(displacement)*0.5` con basis identidad. Esto confirma segmento de desplazamiento; no autoriza reemplazarlo por un vector unitario en la hoja. La prueba no selecciona una variante de transformación del mundo.

## Entradas de la hoja directa

La firma funcional demostrada por instrucciones es tres punteros: RCX bloque Ray, RDX bloque triángulo, R8 bloque de resultado/control. Los tipos aparentes de Ghidra no sustituyen estos anchos.

| Buffer | Campos |
|---|---|
|Ray,24B |float32 originXYZ@0..8; displacementXYZ@0c..14. |
|Triangle,al menos48B |Tres vértices XYZ@0..20 y normalXYZ@24..2c. La normal ya viene del caller. |
|Resultado/control,al menos44B |Control float32@28 antes de llamar; con hit, punto duplicado@0..14, normal@18..20 y word de features@24. Los offsets aquí son hex. |

La hoja no calcula la normal ni normaliza el desplazamiento. Lee control[10] antes de escribir salidas, usa las constantes y secuencia de comparación/aristas cerradas por root y devuelve0/1. El word de features escrito es `20402040`; no se convierte aquí en enum de gameplay. Con miss no se afirma una salida inicializada. La selección entre normales orientadas, distancia world y contactos se realiza después en callers, no es un resultado adicional de esta hoja.

El bloqueRay local que arma CTriMesh transforma el origen y desplazamiento al sistema del mesh: si hay transform del segundo receptor lo aplica primero, después resta la traslación del mesh, aplica las columnas de su basis y el recíproco de su escala. No se cambia el parámetro del segmento por longitud unitaria. Estas operaciones no se portan en esta unidad; un consumidor de hoja debe entregar explícitamente ambos buffers ya en el mismo sistema.

## Atajo de CTriMesh: candidato previo y grids

El tramo observado de351c9910 toma la ruta especializada si tipo==3 y mesh+1dc>0. No se renombra +1dc como BVH: el cuerpo usa varios grids y sus listas de candidatos. También usa TLS, locks y buffers de contactos, que no forman parte de una hoja pura.

Primero lee un i32 del tercer argumento (transform/contexto del mesh), en offset+58; no es el stride de mesh+58. Lo toma y comprueba de forma unsigned `hint−1 < triangleCount(mesh+78)`. El pseudo-C lo muestra como float por un tipo inferido erróneo;351ca099 ejecuta `MOVSXD RDX,dword ptr [R13+58]`. Se interpreta como candidato indexado1..N, no como coordenada. Su productor y lifecycle completo de cache permanecen pendientes.

Para ese candidato y para cada candidato recogido de los grids:

- índices i32 desde mesh+38, tres por triángulo;
- vértices desde mesh+50 con stride i32 mesh+58;
- normal desde mesh+60 con stride12 y el mismo índice de triángulo;
- mismo bloque de resultado/control en RBP+200.

351c99e1 hace XORPS XMM10 y351c9a11 almacena ese `+0` en[RBP+228], es decir control[10]. Las llamadas351ca18b y351ca745 pasan R8=RBP+200. La hoja sólo sobrescribe sus primeros40 bytes con hit; no altera el control situado después. Estas filas están conservadas con bytes en el proof. Un hit del candidato previo evita recorrer las listas de grids; los fallos siguen el flujo del caller, no un contrato de selección de la hoja. El cuerpo completo se verifica en103; eso por sí solo no acredita equivalencia de un recorrido exhaustivo Go con su orden/primer hit/contactos.

El productor350fdbe0 lee los mismos vértices/índices, forma `(v1−v0)×(v2−v0)` y escribe la normal en mesh+60. Usa una norma al cuadrado y un umbral float32 `08e53c1e`≈9.99999968e−21; en la rama degenerada escribe(0,0,1), en la otra hace sqrt/división y escala por componente. El Load de CTriMesh lo invoca según el cierre previo `native-physical-geometry-reader.v1.md`. El blob archivado no contiene ese array derivado; no se deben presentar normales Go aún no calculadas con ese contrato como valores retail originales.

## Ruta genérica de árbol y control distinto

Si no aplica el fastpath o la rama observada decide fallback,351ca997 llama3514fd70. Éste arma contextos de ambas geometrías mediante virtual+1a8, obtiene sus árboles/BVs y llama3514dfd0. En ese helper se prueba un par de BVs, se compara el resultado de virtual+60, se subdivide por virtual+70/+78 y se recurre. Cuando ambos quedan en la rama de hoja, virtual+b8 suministra primitivas y un dispatcher hace la prueba numérica por par de tipos. No se implementa ni declara cerrado el formato completo/lifecycle de cada árbol o las transformaciones de sus primitivas.

Los helpers nuevos cierran los números que usa ese dispatcher:

| Contexto | Setup probado | type@118 | stride@148 |
|---|---|---:|---:|
|CTriMesh |vtable+1a8→351d3620; tree=mesh+30 |1 |52B |
|CRayGeom |vtable+1a8→3519a5c0; tree embebido ray+58 |3 |24B |

En ambos casos los offsets son hexadecimales. Tabla de64 punteros35209d50, índice `typeA*8+typeB`: fila3/columna1→3515ab20, fila1/columna3→3515b1d0. `context-slots-pe.v1.json` conserva los512 bytes y slots de setup para evitar inferir el orden desde nombres.

Antes del dispatcher,3514e29b..3514e2bc construye control[10] desde los escalares a=geomA+10 y b=geomB+10. Cada línea representa redondeo float32 separado:

```text
s = f32(a+b)
d = f32(a-b)
u = abs_bits(d)
t = f32(f32(s-u)*0.5)
control[10] = f32(t*t)
```

Es una forma algebraica de min al operar en reales, pero **no se sustituye por math.Min**: suma/resta pueden redondear o desbordar antes de la multiplicación. CRayGeom escribe1 en su escalar+10; el escalar del mesh depende de su productor. El proof conserva las instrucciones ADDSS/SUBSS/ANDPS/SUBSS/MULSS/MULSS. Por tanto el default0 del atajo no representa todas las llamadas a la hoja.

3515b1d0 intercambia RCX/RDX y llama la misma hoja, conservando R8 y EAX. Después intercambia los bytes de feature@24↔27 y25↔26 y aplica XOR de signo a normal@18/1c/20. Lo hace incluso si la hoja devolvió0; no valida salidas de miss. Su contrato de salida no es idéntico a invocar la hoja directa con el mismo orden.

35158080, consultado como caller concreto registrado de3515ab20, prepara dos triángulos desde callbacks de CHeightfield y normales por productos cruzados, no desde mesh+60. Se conserva el export íntegro sin confundirlo con la ruta CTriMesh; sus entradas y material mapping completos requieren otro cierre.

## Gates para un consumidor portable

Una primitiva IEEE finita puede recibir los tres vértices, normal, origen/desplazamiento y control explícitos, conservar el orden de instrucciones y devolver hit/point/normal/features con presencia. Rechazar no finitos o intermediarios fuera de perfil es una política portable adicional: estos callers no prueban ese rechazo nativo. La normal suministrada no debe sustituirse silenciosamente por normal de una malla visual o por la calculada en otra precisión.

No se fija MXCSR FTZ/DAZ ni el entorno de redondeo del motor. Los vectores IEEE derivados de instrucciones no son capturas de DLL y no prueban paridad runtime universal. Siguen pendientes la calificación del camino efectivo, productores/lifecycle de hint y grids, todos los delegates de BVH/materialización de primitivas, transforms/escala/caches, filtros/materiales/partFlags y selección final de hits de World. No se activa navegación, raycast de escena ni física viva. No se afirma coste o RAM equivalente a Zone.

## Incremento103: cuerpo completo y contacto simple de CTriMesh

La prueba `ai-skill-lists-103/trimesh-function-completeness.v1.json` coteja el
export nuevo con el rango PE `.pdata`351c9910..351cbe12 exclusivo:9474 bytes,
2000 instrucciones, cero bytes omitidos o adicionales. El helper Java actual
no contiene el supuesto límite2000. Se corrige expresamente aquella inferencia;
la cantidad exacta de instrucciones no prueba truncamiento. Dos exports sólo
lectura idénticos y la verificación de cada byte anclan este cierre al SHA de
Physics indicado arriba. No se ejecutó la DLL.

World351ac640 llama al slot+50 de la geometría con frame del mesh, ray frame
NULL y parámetros de contexto+60.351ac4f0 inicializa el modo de esos parámetros
a0, **no a−1**. La rama especializada351c9910 compara los campos geomB+14 y
geomA+14: los constructores CRayGeom3514d950 y CTriMesh351bf470 escriben0 y1,
respectivamente. Ese par fresco fuerza modo−1 y el salto a351cb427, sin
unprojection. La clase/estado actual y el requisito mesh+1dc>0 siguen siendo
hechos necesarios para seleccionar ese camino; el constructor deja+1dc=0.

En la rama simple, punto y normal siguen las proyecciones ya implementadas.
La distancia no es una fracción ni se reconstruye restando puntos World:

```text
localDelta = f32(localHit - localOrigin), por componente
rotated = basis * localDelta, reducciones f32 Y+X luego Z
dot = f32(f32(rotated.Y*direction.Y + rotated.X*direction.X)
          + rotated.Z*direction.Z)
distance64 = widen64(f32(dot * scale))
```

351cb57e..351cb63d conserva ese orden, incluida la conversión CVTPS2PD después
de MULSS. La dirección es la normalizada World, no el desplazamiento local.
351aa730 la construye con suma f32 X²+Y² luego Z², umbral bits1e3ce508,
fallback+Z o división por raíz f32. El fallback numérico no convierte un rayo
nulo en impacto; World tiene además su rechazo de longitud no positiva.

`TriMeshSimpleRayDistanceIEEELab` y la opción explícita
`FramedMeshRayIEEEQuery.ProjectSimpleDistance` conectan esa aritmética al
scanner existente, sólo con Control10=+0. El campo con presencia sigue siendo
un candidato. No acredita grids, flags actuales, registro, exclusiones,
vidas ni selección World. El perfil rechaza no finitos/overflow como política
portable; no atribuye esa política al nativo. No cambia el perfil por defecto.

Cinco pruebas nuevas incluyen pérdida de precisión al restar puntos World,
redondeo antes de ampliar a double, orden de reducción, escala negativa y
composición con los gates101 bajo flags controlados. Pasan también los corpus
originales de mallas/frame y mesh externo, sin saltos. La evidencia privada
queda en `ai-skill-lists-103`; no es una captura de colisión World.

## Incremento105: primitivas World del recorrido genérico

El camino genérico no equivale a proyectar el rayo a local y reutilizar la
distancia simple103.3514dfd0 toma los rangos de COBBTree y ordena ray/triangle
por field14 para despachar la hoja directa3515ab20. El control procede de los
escalares geometry+10, con barreras f32 separadas:

```text
t = f32(f32(f32(a+b) - abs_bits(f32(a-b))) * 0.5)
control10 = f32(t*t)
```

No se reemplaza por min(a,b)² ni por0. El constructor Ray fija su escalar1;
el Load mesh usa la reducción original de semiextents del bbox por el literal
f32 bits3951b717. El bbox y escalar efectivos siguen siendo inputs que debe
calificar el consumidor de una pieza.

Se cierran siete cuerpos contra los PE y todos sus fragmentos `.pdata`, con
dos exports RO idénticos por consulta:35191f10/35199cd0,351c3c60/3519a340,
351c27a0/3519a190 y3519a380. Los primeros dos son wrappers de árboles+b8 hacia
geometría+1c0. No se confunden esas vtables con la de la geometría.

CTriMesh351c3c60 prepara temporalmente vértices locales/relativos para culling,
pero351c27a0 **sobrescribe** los tres vértices y la normal antes de entregar la
primitiva: context+basis30..50, posición78..80 y scale90. Los puntos reciben
escala/traslación y la normal sólo basis, derivada de los vértices locales
originales. El rayo3519a190 usa ese mismo frame World para origen/delta. El
wrapper3519a340 pasa también el contexto por R8; el pseudo previo que mostraba
dos argumentos no describía todos los registros de la llamada.

RayGeom.virtual1b0→3519a380 registra el contacto: proyecta el punto World con
la transpuesta del frame Ray, resta el origen raw y hace dot Y+X luego Z con
la dirección normalizada raw, todo f32, ampliando al final a double. Para el
NULL ray-frame de World se conserva explícitamente identidad/posición0/scale1,
incluidas sus operaciones f32. No multiplica la distancia por meshScale. El
writer niega la normal de hoja y el epílogo3514fd70 la niega de nuevo para el
par CTriMesh14=1/CRayGeom14=0: el resultado conserva la normal World de la hoja.

`ScanMeshWorldPrimitiveRayIEEELab` incorpora esa materialización al scanner
existente mediante un frame opcional interno. Conserva el perfil local previo
con frame=nil. `GenericRayTriangleControlIEEELab` y
`GenericWorldRayDistanceIEEELab` conservan los cálculos anteriores. Los contactos
son candidatos numéricos World; no se reproyectan como si fueran locales ni se
les aplica la distancia simple103. Un punto redondeado en coordenadas grandes
puede producir distancia distinta: el test separa0 de0.5 entre ambas rutas.

El builder original también filtra/culla antes de la hoja: el byteFF signed−1
suprime el candidato; la ausencia de materiales usaFE, a diferencia de la
ausencia−1 del camino simple. Esto no se inventa como surface0 en el scanner.
Árbol/broadphase, esos filtros, orden/hints, parte instalada, exclusiones/vidas
y selección final permanecen separados. Complete agota sólo la malla/frame
suministrados; no acredita un miss World ni habilita gameplay.

Cinco tests nuevos comprueban barreras frente a min, reducción/doble, normal
sin escala, distancias y gates101 controlados, interrupción/fallo tardío y cero
asignaciones. Pasan31 regresiones focales y301 habituales+vet/382 inputs. Los
corpus originales previos de frame/malla y mesh externo vuelven a pasar por
sus caminos declarados; no se presentan como un nuevo oráculo del recorrido
genérico completo o una captura World. No se repiten App/H5 ni campañas fuzz.

La inspección de CStatObj enlaza Model1d4/400 con no_player_collide. Constructor
y carga fresca con propiedades vacías del modelo real no introducen ese bit;
no se afirma conocer por ello un estado instalado actual. El CGF real tiene
proxy y LODs con basis no exactamente identidad: el importer compound estricto
existente no acepta ese perfil. Su solución debe conservar los nodos/LOD/parents,
sin relajar silenciosamente los gates ni abrir otro harness. Evidencia privada:
`ai-skill-lists-105/generic-world-ray-source-contract.v2.json`.
