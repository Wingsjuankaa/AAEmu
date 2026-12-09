# Compiled compound identity-basis Node — laboratorio v1

El inspector separa una raíz visual sin geometría producida bajo condiciones explícitas de los hijos con slots físicos. No aplana matrices Node, no fabrica CGF ni presenta el modelo compuesto como NoGeometry global. NativeEligibility permanece Unknown. El helper numérico deriva una pose de parte explícita; no crea entidades ni selecciona PhysicalWorld.

## API y ownership

InspectCGFCompiledCompound(*CGF) y el predicado privado inspectCGFCompiledCompoundMetadata(c noGeometrySource, sourceSHA [32]byte) devuelven *CGFCompiledCompoundMetadata. La vista comparte el propietario inmutable y un índice compacto de4B/Node; no copia el CGF ni almacena matrices por brush. El propietario runtime puede ser un ledger metadata ya validado.

La summary conserva SourceCGFSHA256, SourceCGFBytes y SourceHeader originales. NodeCount, Node(row), RootNoGeometryEvidence y RootSubset(row) devuelven valores. Cada Node conserva chunks/SHAs completos Node/Mesh/material, nombre, IDs/ParentID/childcount, doce words raw, propiedades, MeshHeaderRaw y cuatro slots. ProfilePartRow es raíz0 y luego hijos ordenados por SourceTableRow original: política del perfil, nunca NativePartID ni afirmación de orden loader. SourceTableRow permanece en NodeChunk.TableRow.

La fuente parcial debe validar primero schema, directorio original completo, IDs signed únicos/ordenados, rangos, headers/prefixes y bytes retenidos. El inspector contrasta además sus intervalos conocidos. SourceSHA es provenance del archivo completo, no un hash recalculado desde el subconjunto. Propietario y summary se comparten para lectura; cambiar evidencia Node devuelta no cambia la fuente.

## Gates

CGF geometry744/745, entre2 y1024 Nodes y el mismo número de Mesh, relación1:1. Una raíz de ID positivo, ParentID no positivo, childcount=N−1, matriz identidad positiva completa y props vacías. Hijos planos de esa raíz, sin hijos, base identidad positiva exacta y traducción f32 finita. El gate de base rechaza−0 en sus ceros; la traslación admite ambos signos de cero. No se redondean bases casi identidad.

Nombres ASCII imprimibles terminados y no vacíos: restricción adicional lab. Se rechazan ramas especiales $, PhysicsProxy, shadowproxy, colltype_player, childof_, group y main. Propiedades hijas vacías o tokenbox casefold:3002ff60 lo ignora, no fabrica una caja. Mesh800 completo276B, flags0 y counts acotados. Todos los Nodes conservan la misma referencia material raíz800. ExportFlagsRaw0: sin inferir sustitución CommonMaterial.

La raíz exige cuatro slots exactamente0 y ausencia SCOPED a su Mesh: árbol material acotado sin ciclos, subsets/rangos completos; cada subset con numIndices>0 resuelveFFFFFFFF. Cero índices conserva selector raw opaco. No se atribuye semántica física a00000100.

Cada hijo exige slot0 positivo y slots1..3 exactamente0. La referencia resuelve descriptorCCCC0018/800, tamaño≥40B; cualquier chunk físico del directorio debe estar referido por un hijo. Se valida enlace/versión/span/count/flags y selección material por MatID de subsets hijos, sin correr el kernel visual de la raíz sobre placeholdersNv0. La inspección NO decodifica el blob ni certifica streams visuales/outcomeCMesh mutable. Un descriptor físico referenciado no equivale a PhysicalBlob válido; cada payload se valida aparte.

## Trayecto nativo

compiled-composite-frontier/verified-native-and-source.v1.json contrasta quince funciones con PE: instrucciones/datos/strings/SHA/VA/RVA. Engine SHA5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf, base30000000; Physics SHAb558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20, base35000000. Sólo tres consultas RO nuevas:30049da0/300347e0 Engine y35023eb0 Physics. Cero DLL ejecutadas.

301db9a0 convierte sólo traducciones Node por factor f32bits3c23d70a.301d1b70 compone por ParentID y conserva acumulada+98.30030d90 selecciona compuesto para dos Mesh ordinarios, crea los CStatObj de subobjetos y copia acumulada a subobject+1c;300347e0 prueba memcpy30h de acumulada/local.30047f40 registra streams por Node/CStatObj sin otra matriz sobre el blob. La raíz vacía no toma fallback visual implícito.

CBrush30111970 llama300442f0 con matriz identidad. Éste copia la matriz de subobjeto, ortonormaliza columnas con30049da0, restaura escala de columna0 ORIGINAL y compone el argumento. El puntero matriz llega a geomParams+30 de AddGeometry35055ff0.35135ab0 deriva posición, escala por fila0 y quaternion con Physics35023eb0, NO Engine300237e0.

30049da0 tiene rama DPPS/SQRTPS/DIVPS y rama escalar CRT con epsilon00800000. Con base identidad positiva ambas reducen a identidad RNE: longitudes unitarias más epsilon redondean a1 y los cross siguen siendo ejes. No se cerró la política300494e0 para otras bases.35023eb0 usa SQRTSS: identidad→trace3/sqrt4=2/qXYZ+0,W1. No se afirma equivalencia general entre conversores Engine/Physics.

## Pose de parte y ejemplo original

CompiledCompoundPartPoseIEEELab(nodeEvidence, entityScale) devuelve PhysicalPartPoseIEEE porvalor. Es aritmética explícita, no validador de provenance. Comprueba base/entradas finitas; aplica factorNode una vez y reducciones identidad del padre/caller con redondeos f32 explícitos. Incorpora escala por actualización newScale/oldScale, oldScale1. Position/Scale ya contienen ese factor: el caller usa ComposePhysicalFrameIEEELab con la pose de entidad, sin multiplicarlo otra vez.

Escalas explícitas finitas negativas/cero se preservan como aritmética, sin certificar admisión nativa. Los errores de entrada/intermedio no finito y perfil son restricciones lab. Sin renormalización final. RNE no promete MXCSR FTZ/DAZ nativo universal.

illuminator01 CGF38397B SHA639fc9ddb336263df7dedf52633f331a53a01caa0b06d60300cba1079e176e02: raízNode19/Mesh18 y childNode28/Mesh27/Parent19. La raíz conserva650vertices/1377indices, slots0; subsets417idx→Mat6/FFFFFFFF,960idx→Mat5/FFFFFFFF y0idx→Mat7/00000100 prueban ausencia scoped sin borrar chunk26. Export0, ambosNodesMat4, sin CommonMaterial override.

El hijo preserva box y Tzrawc0322000. Loader/parentidentidad→Tzbce40000. Slot0/chunk26 contieneBox204 SHAb584c1d4594da4b23dc2f3138057203297dbb1a24ebc2bdeb62544c41e65de0c. Las cuatro colocaciones tienen escala3f4ccccd: part.pos.Z=bcb66667 ypart.scale=3f4ccccd. Derivaciones de instrucciones, NO capturas DLL. No se sumaCellXY aNode ni se fabrica posiciónWorld sin celda explícita.

## Pruebas y límites

AutorHEAD50b7d8444b72d063a1ba4e52b969a5cc14f58742ca+exactamente2overlays propios,227archivos/1730560B; Root/DataWIP excluidos. LinuxGo1.27.4 por digest,CPU2/RAM1GiB,fuenteRAM,sinred. Cinco focales sinSKIP,vetGeometry yFuzz225(5s solicitados/6,029s motor) PASS; tiemposUTC y hashes antes/después conservados.

532vectores Fraction/RNE independientes:405 salidas porbits y127 errores adicionales, incluyendo±0/subnormales/escalas/extremos/overflow. Original/sintéticos744/745 prueban CGF vs fuenteparcial, gates/negativos, budget1024, shared-read sinmutación y detachedvalues. Node getter yPartPose midieron0alloc/op en los casos comprobados; constructor usa temporales acotados y no se anuncia0alloc.

Historial conserva fallos de fixtures: IDs cruzados del budget, edición incompleta de ese fixture y count viejo del hijo al ampliar subsetcompartido; también la pasada anterior al gate childSubsets. No son capturas/fallos del motor.

No se modifica singletonV1/V2, formatos previos, catálogos/Scene/World, masks, runtime materiales/surfaces ni collider readiness. Fresh compiledload exitoso, configuración/fallback/defaultCGF/cache/LOD/streaming y callbacks renderer pendientes siguen siendo precondiciones/fronteras. ElegibilidadUnknown. Ledger/payload/catálogo/escena compuestos se integran por separado.

## Incremento106: jerarquía fuente real de la pieza del obstáculo

El CGF `cliff_rock_a_big.cgf` no cumple el perfil anterior: conserva pequeñas
rotaciones en sus matrices y dos LOD sin física. `CGFPartHierarchyLab` añade una
lectura explícita de datos; el importer compound de identidad sigue rechazando
ese archivo y no se cambian sus contratos, formatos ni consumidores.

La lectura por SHA completo conserva todos los Node823 en orden de tabla
fuente, sus nombres raw,16 words de matriz, rango completo de propiedades y
referencias Node→Mesh→slot→chunk físico y Node→material. Retiene índices de4B
por nodo y comparte el CGF inmutable y un descriptor por chunk físico único.
Dos bindings al mismo chunk devuelven el mismo PhysicalBlob; no se copian sus
vértices/índices por nodo ni se materializan vértices World al cargarlo.

La prueba original obtiene raíz25/Mesh24, proxy35/Mesh34 y LOD44/53. Las cuatro
matrices conservan sus words pequeños no nulos, y sus propiedades tienen0B.
El proxy referencia slot0/chunk33, stream110301B SHA
`d6bdf9c857078488b3cef2376df4b33cc490eedcd7b096bbdfdcfe8821c3f5f8`.
Los LOD conservan slots archivados0; no se les asigna la física del proxy.
Ese blob compartido alimenta la proyección de material104 y produce efectos0,
breakable−1 con el MTL/surfaces originales. El CGF234440B tiene SHA
`359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8`.
Se leyó del paquete sólo a RAM, sin guardar otro CGF.

El constructor valida raíz única, referencias, tamaños, terminadores, counts
de hijos y ausencia de ciclos/ancestros faltantes. Rechaza física no referida,
slots negativos fuera del perfil, blobs inválidos y truncaciones antes de
publicar una jerarquía. El límite explícito es1024 nodos; este perfil exige
Mesh/material positivos por nodo, y blobs físicos de tipos ya admitidos0/1.
Los demás tipos requieren otro consumer; no se descartan como NoCollision.

Los words de matriz y propiedades son datos: pueden conservar NaN/−0 sin que
eso conceda una pose utilizable. Los getters devuelven valores y lecturas
copiadas; no exponen buffers mutables. No se clasifica un nombre `$LOD` como
partID runtime ni se interpreta un slot0 vacío como ausencia física universal.
La instalación, flags actuales, frames/bbox/scalar y lifecycle siguen siendo
obligaciones separadas del dueño de la escena.

Pasan cinco tests nuevos,37 regresiones focales y301 habituales+vet/384 inputs,
sin saltos. Incluyen el original, orden diferente de IDs, propiedades opacas,
NaN raw, errores atómicos y dos nodos compartiendo el mismo blob. Los getters
medidos no asignan; el constructor sí conserva el CGF y usa temporales acotados.
No se declara ahorro de RAM de una Zone funcional. Evidencia privada:
`ai-skill-lists-106/source-contract.v1.json` y `validation-author.v1.json`.

## Incremento107: pose del proxy original con padre no identidad

`CompoundChildPartPoseIEEELab` usa la jerarquía106 y una parte física de un
hijo directo de la raíz. Convierte cada traslación Node una sola vez, compone
las bases padre/hijo en orden Z+Y+X, ejecuta30049da0 por sus dos ramas, restaura
la longitud de columna0 original y ejecuta la matriz identidad del caller.
El adaptador35135ab0 usa longitud de fila0 y35023eb0 su rama trace positivo.
La posición/escala de parte incorpora la escala de entidad una vez antes de
`ComposePhysicalFrameIEEELab`. No se reemplaza el conversor Physics por Engine.

No se conoce la selección CPU300494e0. Se exige igualdad por bits de las dos
poses finales, incluidos ceros con signo; una discrepancia devuelve error sin
pose parcial. Trace no positivo, cadenas más profundas, entradas/intermedios
no finitos y degeneración quedan fuera del perfil. No se reclasifican nombres,
LOD o elegibilidad nativa a partir de esta aritmética. RNE y subnormales graduales
son un modelo portable explícito; no se ejecutó CRT/DLL ni se observó MXCSR.

El CGF original234440B pasa con su raíz25 y proxy35. La quaternion XYZW de la
parte conserva los words `[876330286,0,0,1065353216]`: su rotación pequeña no
se redondea a identidad. Las dos ramas coinciden con la derivación racional
independiente reutilizada, que encierra todos los órdenes de suma de cuadrados.
Se comprueban cinco entradas de escala1/2/−2/1.05 y la escala del brush137
original, además del frame completo compuesto con su pose Engine. El stream
compartido y todos los LOD permanecen intactos; no se materializan vértices World.

Pasan cinco tests nuevos y42 regresiones focales sin saltos,301 habituales+vet,
386 inputs idénticos entre ejecuciones. Hay controles de traslación/escala,
rechazos atómicos, discrepancia CPU y lectura compartida sin asignaciones. Se
reutilizan los seis exports PE; no se abren consultas nativas ni otro harness.
Evidencia privada: `ai-skill-lists-107/derived-obstacle-pose.v1.json`,
`reused-part-pose-source-pe.v1.json`, `go-childpose-tests.v1.json`.

Continúan pendientes instalación con identidad/epoch, flags actuales, bbox y
scalar efectivos y filtros del rayo en la escena vigente. Esta pose no concede
hit/miss World, activación AI, Leap ni ahorro de memoria funcional.
