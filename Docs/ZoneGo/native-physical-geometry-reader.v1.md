# Lector nativo de geometría física compilada AA10, v1

Se cierra el orden de lectura del blob físico para los tres assets observados: una CBoxGeom y dos CTriMesh con vértices, índices y materiales embebidos. Los tres llegan al final exacto de su blob mediante contratos obtenidos del binario original. Esto permite construir un importador portable acotado de esos datos; no demuestra equivalencia de raycast, barridos, contacto inicial o passability, ni habilita gameplay.

## Fuentes, identidad y ejecución

Physics: `cryphysics_dedicate.dll`, 2.192.384 bytes, SHA-256 `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`, ImageBase 35000000. El caller se revalidó contra `cry3dengine_dedicate.dll`, SHA-256 `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`, ImageBase 30000000. VA y RVA no se intercambian; RVA=VA−ImageBase del módulo indicado.

Evidencia propia: `E:/AAEmu/rama_10/artifacts/zonego/native-navigation/physical-geometry-reader`.

| Export conservado | Funciones Physics (VA) | Razón concreta |
| --- | --- | --- |
| view-02c82e02cc.json | 3514b340 | IGeomManager+80 del caller compilado |
| view-74ab882abc.json | 3514b070,3514ad50 | Delegación +70 y pool del descriptor |
| view-d3e253adcc.json | 351bf470,35037710,351d83b0 | Constructor CTriMesh y Load+d0 de los tipos presentes |
| view-f5daa2d37c.json | 3513b280,35192510 | Load+d8 de caja y Load+b0 de COBBTree observado |
| view-8cd67676dc.json | 351ae380 | Load+b0 de CSingleBoxTree de proxy_box |
| view-ccd29d1304.json | 350fdbe0,351bfa60 | Verificar normales/topología derivados y sus destinos de escritura |

Los exports, manifiestos y logs se preservan sin sobrescribir aceptaciones. El wrapper existente los genera en physics-query; aquí se conservaron copias pequeñas con los mismos hashes, no copias del módulo ni del índice. Cada instrucción y cada rango de datos referenciado se verificó con el PE. `receiver-slot-pe.v1.json` y `shape-load-vtables-pe.v1.json` conservan bytes adicionales de punteros/RTTI. `caller-compiled-inputs.v1.json` verifica las 223 instrucciones/1124 bytes del caller30047f40 contra el PE de 3dEngine y conserva el callsite300482d9.

No se importó otro módulo: se reutilizó de sólo lectura la única importación Physics existente,31.573.238 bytes. Cada consulta Linux Docker quedó acotada a CPU 2/RAM 3 GiB; sin red, DLL montadaRO, ninguna DLL ejecutada y ninguna copia completa de cliente/runtime. Se respetaron cesiones entre índices. La política posterior de root permitió dos consultas RO simultáneas en índices distintos; no habilitó escritores/importaciones paralelos.

No se modificó Java, Scripts, Go, World, Git ni documentos congelados. Java permanece SHA-256 `16ba11f9caabce20946ed1c62021d97cae0db3e567b408eb9991f52a177d4664`. Inicio por clock__curr_time:2026-12-06 23:36:48 UTC; cierre/hashes en final-manifest.v1.json.

## Puente 3dEngine → IGeomManager

30047f40 recibe blobs de hasta cuatro slots del nodo, construye un CMemStream sobre cada blob no vacío y llama el slot+80 del manager obtenido por IPhysicalWorld+48. El callsite entrega:

- RDX: CMemStream del blob.
- R8: descriptor externo de vértices, puntero mesh+18 y stride12.
- R9: descriptor externo de índices, puntero mesh+10 y stride2.
- Quinto argumento: bytes de material por triángulo generados desde subsets; stride de subset0x40, firstIndex+10, numIndex+14, materialByte+20.

Al retornar exige descriptor!=NULL y descriptor[0]!=NULL; si no, registra el literal `Bad physical data in CGF node, Physicalization Failed`. Registra los resultados válidos mediante300400d0 con slots1000+i para i=0..3. Este documento no cambia la reconstrucción del contenedor CGF/chunks ni sus transforms/subobjetos; ese es el contrato independiente investigado por physical-assets.

RTTI del objeto completo CPhysicalWorld demuestra CGeomManager e IGeomManager con mdisp16,pdisp−1. La vtable de ese subobjeto es351f09e8; su COL351f5698 tiene offset16. En351f0a68 (vtable+80), bytes `40b3143500000000` apuntan a3514b340, RVA14b340. No se dedujo el slot de headers de otro CryEngine.

## Envoltura y selección del tipo

3514b340 accede primero al mundo por IGeomManager+d0→35096a00 (`488d41f0c3`: this−16), luego IPhysicalWorld+a0→350966b0 (`488d4168c3`: world+68). Exige int32(world+258)==0. El nombre/valor runtime de esa opción no está demostrado; si no cumple, no lee el blob y devuelveNULL.

El CMemStream usado por estas funciones tiene dataPtr+8 y cursor signed32+14. En el camino permitido:

| Offset desde inicio del blob | Consumo |
| --- | --- |
| +00 | u32 requerido=1; cursor avanza4 |
| +04 |64 bytes de metadata del descriptor; cursor total68 |
| +44 hexadecimal (=68 decimal) | i32 de tipo geométrico, leído por3514b070; cursor total72 |
| +48 hexadecimal (=72 decimal) | payload de la geometría seleccionada |

El primer1 es un discriminador de envoltura aceptado por ese guard; **no es el enum de la geometría**. No se le atribuye un nombre oficial de versión sin evidencia adicional del escritor. Si el primer word es distinto de1, se consumen esos4 bytes y3514b340 devuelveNULL.

3514b070 decide por el word posterior a la metadata:

| Tipo | Construcción probada | Cobertura de este cierre |
| --- | --- | --- |
| 0 | allocate200B→35075190, CBoxGeom | Load y fixture completos |
| 1 | allocate260hexB→351bf470, CTriMesh | Load y dos fixtures completos |
| 4 | ctor35038c20 | existe rama; Load fuera del perfil comprobado |
| 5 | ctor35038960 | existe rama; Load fuera del perfil comprobado |
| 6 | ctor35038ab0 | existe rama; Load fuera del perfil comprobado |
| Otro | retornaNULL | no tratar como una forma conocida |

El constructor351bf470 escribe explícitamente vtable CTriMesh351f31c8; su Load+d0=351d83b0. Para CBoxGeom351ef8a8, Load+d0=35037710, stub que salta a virtual+d8=3513b280. Las asociaciones de clase/slot tienen RTTI y bytes PE conservados.

El wrapper3514b340 obtiene el descriptor del pool3514ad50 antes de llamar LoadGeometry+70. Un tipo desconocido puede producir un descriptor con geomPtrNULL; el caller3dEngine rechaza ambos casos (descriptorNULL o geomPtrNULL). No se equiparan esos dos retornos internos.

## Metadata y pool: campos que realmente se usan

3514ad50 administra bloques nuevos de 0x2c00 bytes,128 registros stride0x58, inicializados a cero, y una lista libre mediante registro+50. No copia un descriptor runtime completo desde el blob.

3514b340 consume64 bytes de metadata H y construye el descriptor D así:

| Destino D | Fuente/operación |
| --- | --- |
| +00 | puntero de geometría devuelto por3514b070 |
| +08,+0c,+10 | floats H+04,+08,+0c ajustados por la expresión abajo |
| +14,+18,+1c,+20 | words H+10,+14,+18,+1c |
| +24,+28,+2c,+30 | words H+20,+24,+28,+2c |
| +34 | literal1 |
| +38 | word H+34 |
| +40 | punteroNULL |
| +48 | word0 |

Para los tres floats usa la expresión SSE de valor absoluto y media `M(a,b)=(abs(a−b)+a+b)*0.5`. Calcula `t=M(M(H04,H08),H0c)*float(0x3c23d70a)`, y asigna `M(H04,t),M(H08,t),M(H0c,t)`. No reemplazar esa secuencia por math.Max sin cerrar fronteras IEEE/orden de redondeo. El factor float es0.01. H+00,H+30 y H+38..3f no se promueven a punteros ni propiedades nuevas por sus valores aparentes: el lector no los copia como campos activos en esta ruta.

Si geomVirtual+8 devuelve4, el wrapper llama geomVirtual+38 con el descriptor para completar campos. Esa finalización no participa en las fixtures de tipo0/1 y queda fuera del perfil demostrado. Los nombres físicos de los campos de metadata no se infieren sólo por correlación numérica.

## CBoxGeom y CSingleBoxTree

3513b280 copia 64 bytes del stream a geometry+30 y avanza64. Es la misma disposición de box usada por el productor AI ya documentado:9 floats de base, i32 de orientación,3 floats de centro y3 semiextents. El lector realiza además un cálculo en geometry+10 desde las tres dimensiones y su constante nativa; su unidad/nombre no se inventa aquí.

Después llama Load+b0 del árbol embebido geometry+70. RTTI de CSingleBoxTree/vtable351ee4a8 y el puntero351ee558 demuestran351ae380. Éste:

1. Guarda la referencia a geometría en tree+8.
2. Copia64 bytes del stream a tree+10 y avanza64.
3. Lee un i32 a tree+50 y avanza4.

Por tanto el blob proxy_box de 204 bytes consume exactamente:

```text
4 marker +64 descriptor metadata +4 kind
+64 geometry box +64 single-tree box +4 tree field50 =204
```

En la muestra las dos cajas son byte por byte idénticas y tree.field50=1. La base es identidad, oriented=0, centro≈(2.98e−8,0,0.54545456), semiextents≈(0.65974033,0.16729626,0.54545456). No se asigna una regla de contacto al entero final sólo por valer1.

## CTriMesh: orden de lectura y streams externos

351d83b0 lee cuatro i32 seguidos:

| Campo runtime | Fuente |
| --- | --- |
| geometry+7c | vertexCount |
| geometry+78 | triangleCount |
| geometry+a8 | tercer i32, conservado sin nombre inferido |
| geometry+98 | flags serializados; después OR0x8000 |

Luego lee un u8 hasVertexMap; si es distinto de0 consume vertexCount*u16 y amplía cada valor a32bits. A continuación lee un u8 selector de triángulos externos.

**Camino común embebido:** selector=0, o selector!=0 y flags&0x400000!=0. En el segundo caso primero consume triangleCount*u16 como mapa adicional de triángulos. Después:

- Si flags&1==0, consume vertexCount triples de float32 desde el blob, copiándolos inicialmente al buffer scratch del motor. Si flags&1!=0 conserva el puntero y stride de vértices externos; no consume esos XYZ del blob.
- Consume triangleCount*3 índices u16 del blob y los copia/amplía a un array u32 nuevo.
- Lee un u8 hasMaterials: si no es0 copia triangleCount bytes embebidos a buffer propio; si es0 limpia la referencia de materiales anterior.

**Camino de triángulos externos:** selector!=0 y flags&0x400000==0. No toma del blob los XYZ/índices/materiales anteriores. Si flags&1==0 copia los primeros vertexCount XYZ del stream externo respetando su stride; si flags&1!=0 conserva el puntero/stride externo. Si hay materiales externos crea un array byte nuevo. Después consume triangleCount*u16 del blob como triangleMap; por cada i:

```text
t=triangleMap[i]
indices[3*i+k]=u16(externalIndices + (3*t+k)*externalIndexStride), k=0..2
material[i]=externalMaterial[t], si existe ese stream
```

Con hasVertexMap!=0, una vez creado el array de índices en cualquiera de los caminos, aplica `indices[j]=vertexMap[indices[j]]` a todos los índices. El mapa puede contener duplicados: no es un reorder que se pueda sustituir por una permutación o descartar porque haya coordenadas repetidas.

Los índices u32 y los materiales quedan copiados en arrays asignados por la geometría. Los vértices pueden quedar como alias del stream externo cuando flags&1!=0; su vida útil debe conservarse. En los caminos de scratch, al final del Load se copian los vértices y, si procede, el mapa a buffers nuevos; no se retiene el puntero al blob como sustituto de todos esos arrays. Se observaron lecturas, asignaciones y alias; no se declara cerrado aquí el destructor completo, refcount ni actualizaciones posteriores de un mesh prestado.

En ambas fixtures CTriMesh: flags=0x20, hasVertexMap=1 y selector externo=0. En consecuencia **sus vértices, índices y materiales son embebidos**, aunque el caller entregue también streams de CMesh.

## Final de CTriMesh y árbol

Después de construir índices/mapas,351d83b0 genera datos derivados. Se siguieron dos consumidores concretos para separar esos resultados de los arrays leídos:

- 350fdbe0 lee vértices geometry+50/stride+58 e índices geometry+38; calcula la normal del triángulo desde (v1−v0)×(v2−v0), normaliza salvo el umbral nativo DAT_351ed60c y usa (0,0,1) en su rama degenerada. Sus stores se dirigen al array de normales geometry+60, no a vértices/índices. No se reemplaza su secuencia SSE por aritmética de otra precisión.
- 351bfa60 recibe aquí arg3=0 y utiliza como destino el array geometry+70 asignado separadamente. Construye vecinos por arista con listas de incidencia y escribe un contador en geometry+21c. No contiene stores directos al array de índices; su helper351bd620 recibe listas y output scratch, sin punteros de vértices/índices del mesh. El caller no usa su retorno para rechazar o eliminar triángulos.

No se ejecutaron esos consumidores ni se implementó toda la selección numérica de vecinos. Los vectores se etiquetan como datos de lectura/remapeo, sin promover sus normales/topología derivadas a equivalencia de consultas. En las dos fixtures, el último bloque de compactación de vértices del Load tampoco resta un offset a los índices: el test vertexCount < minReferencedIndex*4 es falso (261<0 y1309<59*4).

El lector avanza 16 bytes sin copiarlos a un campo activo y lee un i32 de modo. Si es distinto de0 crea un CSingleBoxTree por una ruta generada; no es la ruta observada. Con modo0 lee cuatro pares intercalados de words (32 bytes), calcula propiedades y lee otro i32 que selecciona el árbol:

- 0: COBBTree, vtable351f3008, Load+b0=35192510.
- 1: CAABBTree, vtable351f30e8, Load+b0=351390a0.
- 2: CSingleBoxTree, vtable351ee4a8, Load+b0=351ae380.

La existencia de las ramas1/2 no convierte sus fixtures ausentes ni todos sus consumidores posteriores en validados. Para las dos mallas presentes el modo y treeKind son0.

35192510 guarda geomPtr en tree+8, lee i32 nodeCount, asigna nodeCount*0x48 y copia ese array bruto desde el blob. Para cada registro con i32 count(+44)>0, los words first(+40)/count delimitan índices con los que rellena un mapa runtime triángulo→nodo asignado por separado. Después lee cuatro words del blob a tree+28,+2c,+30,+34. Consumo total del payload COBBTree:`4+nodeCount*72+16`.

Los otros bytes de cada nodo y los cuatro parámetros finales quedan preservados; no se les atribuye el significado de un BVH de otra versión. La decodificación de los nodos para traversal/intersección y sus kernels sigue siendo frontera independiente. El mapa runtime se deriva de rangos, no se lee como un array extra.

## Validación de los tres blobs reales

`analyze-observed-geometry.py` reproduce en Python Linux únicamente este orden de lectura observado; no ejecuta Physics. `observed-geometry-vectors.v1.json` conserva SHA de entradas, offsets/longitudes/hashes de cada lectura, arrays resultantes por digest, ejemplos de vértices/triángulos y comprobaciones de EOF/rangos. La primera versión parcial del método y sus vectores se preservan con sufijo prefix; la versión actual cierra también CSingleBoxTree.

| Asset | Blob bytes | Kind | Vértices/triángulos | Árbol | EOF observado |
| --- | --- | --- | --- | --- | --- |
| proxy_box |204 |0/CBoxGeom | box64 | CSingleBoxTree64+4 |204 |
| arena_proxy |17409 |1/CTriMesh |261/172 | COBBTree172nodos |17409 |
| arena_wall_a |28865 |1/CTriMesh |1309/124 | COBBTree132nodos |28865 |

Todos los XYZ de las dos mallas son finitos y sus índices remapeados están dentro del rango de vértices; materiales byte0 en todos sus triángulos. Sus mapas de vértices tienen duplicados. Los rangos positivos de COBBTree cubren cada triángulo exactamente una vez:86 rangos/172 triángulos y66 rangos/124 triángulos. Estos son hechos de las muestras, no invariantes inventados para todo asset.

Los blobs provienen del chunk0xCCCC0018 de los tres archivos ya extraídos selectivamente por physical-assets. No se incluyen padding CGF ni chunks posteriores en su EOF. El punto de corte chunk+40 y su tamaño siguen la evidencia independiente del lector de chunks; este método consume blobs ya delimitados y no pretende cerrar por observación los strides/versiones de todo contenedor CGF.

Los límites100000 del analizador son una política de laboratorio para estas tres fixtures. No son límites del formato ni del motor nativo. Sus checks de bounds/EOF son validación portable adicional: las funciones nativas aquí mostradas realizan muchas lecturas mediante data+cursor y no prueban todas esas longitudes antes de leer. Tampoco un EOF exacto observado demuestra que el original haga un assert de EOF.

## Perfil portable que esta evidencia permite y fronteras restantes

El primer consumidor portable puede aceptar de forma explícita la envoltura requerida, kind0 con sus dos box64+field50, y kind1 con flags0x20/selector0/mapa de vértices y COBBTree de los registros observados. Debe preservar bits float, materiales, mapas, orden de triángulos y bytes de árbol/metadata que aún no tengan semántica; validar rangos y multiplicaciones antes de asignar memoria; y rechazar variantes que aún no estén soportadas por su implementación.

Los streams externos tienen un contrato original demostrado en351d83b0, pero no una fixture de este conjunto. Tipos4/5/6, CAABBTree, modo generado y ramas de alias/triangleMap necesitan fixtures/consumidores concretos antes de ampliar ese perfil. No reinterpretar kind0 o el marker1 como “mesh visual” ni usar los índices de render sin cumplir el remapeo nativo.

Siguen necesarios el contenedor CGF completo y transforms/subobjetos, la construcción de entidades/piezas/partFlags del mundo, las asignaciones de material y el enlace del terreno CHeightfield. Para raycast/passability permanecen pendientes los kernels geométricos y sus fronteras IEEE/contacto inicial, como delimita native-physics-query-contract.v1.md. Este documento cierra la lectura de los tres blobs comprobados; no convierte esa lectura en navegación física habilitada.
