# Enumeración de candidatos ray–mesh local, v1

`ScanMeshRayIEEELab` conecta los índices remapeados del stream físico, las
normales calculadas bajo demanda y la hoja directa ray–triangle ya aceptada.
Recorre cada triángulo en orden archivado y entrega cada contacto al consumidor
por valor. No retiene un array de normales, contactos, triángulos o estado mutable.

Es una elección portable de algoritmo exhaustivo. Sirve como consulta local y
referencia para comprobar futuras optimizaciones de búsqueda; no porta el
caller completo CTriMesh, sus hints, grids o BVH. No selecciona un hit final ni
aplica filtros de superficie/parte. Tampoco transforma instancias o conecta
World/worker. Un conjunto local vacío no demuestra que el mundo no tenga un
obstáculo. El coste es lineal con el número de triángulos visitados; esta unidad
no afirma que ese coste sea adecuado para consultar todo el mundo sin índices.

## Contratos que se reutilizan

- `PhysicalBlob.Triangle` aplica el vertexMap al índice archivado y conserva
  el orden de las caras. `Vertex` conserva los bits de origen al convertirlos.
- El productor350fdbe0 está cerrado en
  [native-physical-derived-mesh.v1.md](native-physical-derived-mesh.v1.md).
  El enumerador reutiliza `triangleNormalIEEEVertices` sobre los tres vértices
  ya obtenidos, evitando leerlos/remapearlos dos veces.
- La hoja3515ab20 conserva el grafo IEEE declarado en
  [ray-triangle-ieee-lab.v1.md](ray-triangle-ieee-lab.v1.md): normal suministrada,
  precisión mixta, salida raw y fracción marcada como derivada.

No se normaliza otra vez la normal ni se añade rechazo de área cero. Un fallback
degenerado se identifica con su estado nativo explícito. Los gates por no finitos
son los del laboratorio ya declarado; no se presentan como errores retail.
Tampoco se observa el MXCSR del motor o se ejecuta una DLL.

## API y trabajo incompleto

La consulta recibe un `PhysicalBlob` CTriMesh verificado, Origin/Delta en su
marco local, `Control10` explícito, presupuesto positivo de triángulos y visitor
no nulo. Delta es desplazamiento. No se impone Control10=0 ni se le atribuye una
semántica de radio o tolerancia universal.

Cada contacto incluye fila de triángulo, índices archivados/remapeados, byte de
material con presencia independiente, estado de la normal y resultado de la
hoja. El byte de material no es una superficie resuelta. No se deduplican,
ordenan por fracción ni filtran contactos por semejanza.

`MeshRayIEEEProgress` informa total, triángulos procesados y contactos entregados.
Sólo `Complete=true` y error=nil prueban que terminó el recorrido de esta malla.

| Resultado | Contrato |
|---|---|
| Termina todas las caras | Complete=true, error=nil; puede contener cero contactos |
| Agota un presupuesto menor | ErrMeshRayIEEEBudget, Complete=false |
| Visitor devuelve false | ErrMeshRayIEEEStopped, Complete=false, incluso en el último contacto |
| Perfil/normal/hoja falla | Error explícito, Complete=false; la cara fallida no cuenta como procesada |

Un presupuesto igual al número de caras permite terminar. No se rellena un
resultado parcial como si fuera miss. Los callbacks anteriores a una
interrupción/error ya ocurrieron y no se revierten: el consumidor debe descartar
su resultado prospectivo si necesitaba una consulta completa. El progreso es
diagnóstico; esta versión no implementa reanudación o una transacción de mundo.

La geometría se comparte sin cache mutable ni nueva copia del pack. El visitor
es responsable del estado que decida almacenar y de su sincronización. El
enumerador no conserva la función ni los contactos después de retornar.

## Expectativas independientes sobre fuentes reales

`artifacts/zonego/mesh-ray-proof/derive-mesh-ray-vectors.py` se ejecutó en Python
Linux Docker sin red y con los CGF existentes de sólo lectura. No lee Go para
generar las expectativas ni vuelve a extraer assets. Verifica los SHA de CGF,
stream y spans de los dos perfiles de lectura ya aceptados.

Para cada cara aplica el mapa archivado y usa el oráculo racional exacto de
normales, SHA `65e6455ca84320f513f8e6eed348c398f0c8bb8533fda98551fb4540c12de4a0`.
Las expectativas de contactos las produce el intérprete de las instrucciones
3515ab20, SHA `755089dd4746bf73081d39229cf6be3992597ccf13f52ddbda72f05cc39b0f0f`.
No son capturas de un raycast nativo completo. El recorrido exhaustivo y su orden
son el contrato nuevo de Go, y no una observación del orden de un BVH retail.

Se usan las dos mallas COBB originales y cuatro CAABB recién aceptadas: 1.038
triángulos/normales. Por malla se construyen rayos de ambos lados dirigidos a
caras primera/intermedia/última, con separaciones locales nominales de 1, 30 y
45; se agregan un rayo externo y desplazamiento cero. Son inputs sintéticos
construidos sobre geometría real, no pruebas del alcance de una skill en juego.

El corpus tiene 120 consultas, 20.760 evaluaciones y 304 contactos esperados.
Se cotejan todas las normales y cada contacto: identidad de cara, ambos tipos de
índice, material/presencia/estado, diez palabras de salida y bits de la fracción
derivada. El consumidor carga el pack13 aceptado, SHA
`30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0`, sin montar CGF.

El primer intento del generador confundió los nombres de spans de las dos
proyecciones (embedded_* frente a los nombres explícitos de flags0x40).
`attempt-1-labels` conserva método y fallo. Se corrigió sólo esa selección de
labels y se verificaron los mismos spans/digests; no fue un fallo de datos ni
del Go. Los oráculos originales permanecen intactos.

## Validación y límites

`python Scripts/RunAa10ZoneGoMeshRayProof.py` construye HEAD41 más exactamente
los dos overlays propios mediante contexto RAM. Excluye el RayBox paralelo sin
commit. Prueba el módulo en build y ejecuta cuatro tests focalizados, vet y
fuzz bajo Go1.27.4 Linux/amd64, CPU2/RAM1GiB, sin red y con UID65532.
El cache del consumidor se crea sólo en tmpfs acotado y desaparece al terminar;
no se cambian permisos del pack ni del cache compartido existente.

- Corpus completo PASS sin saltos; cuatro tests focalizados PASS.
- Orden archivado distinto del orden por fracción, mapas/orientación,
  material presente0/ausente, presupuesto, visitor-stop, no finitos, error de
  intermedio, ausencia de alias y concurrencia PASS.
- Cero asignaciones por recorrido completo en la fixture sintética de tres
  triángulos; no es una medición de heap/RSS de Zone.
- Vet PASS; fuzz5s PASS, 138.235 ejecuciones, motor5.071s.

La pasada no repite la batería general de fuzz. No se mide aquí ahorro de Zone,
coste bajo población real, equivalencia del caller completo o readiness física.
La incorporación de búsqueda espacial, filtros, transforms y autoridad de
World conserva sus propias puertas de aceptación.
