# Instancias archivadas y consulta acotada de mallas/cajas

`ArchivedPhysicalInstancesLab` enlaza el plan V2 compartido con un origen CellXY.
Cada instancia retiene sólo un puntero y dos int32: 16 bytes de descriptor en
amd64. No conserva poses, geometría, arrays de contactos ni cachés por brush.
Ese tamaño lógico no es una medición de heap/RSS o RAM de una Zone.

## Candidatos por demanda

`Candidate(row)` conserva el registro, referencias, matriz archivada y la vista
inmutable del modelo. Primero clasifica la referencia: ausencias bajo perfil
inicial y pendientes conservan los bits originales y no evalúan sus floats ni
fabrican pose, parte o frame. Un decal o índice inválido produce error.

Para un modelo geométrico, aplica una sola vez el origen de celda y deriva la
pose Engine y el marco Physics ya aceptados. El shift10 usa los 32 bits bajos
del int32, como SHL seguido de CVTDQ2PS en el caller original. Se suma +0 f32 a
Z, incluyendo su efecto sobre -0. La parte numérica usa posición cero,
quaternion identidad y la escala ya incorporada; no se aplica de nuevo la
escala de entidad.

`PoseAvailable` y `FrameAvailable` son independientes: una pose finita puede
desbordar al componer su marco. Los errores conservan la procedencia y nunca
se convierten en miss. La prueba de columnas y el diagnóstico de escala se
mantienen en el resultado, incluso cuando la prueba de columnas es falsa.
`NativeEligibility` permanece explícitamente `PhysicalNativeEligibilityUnknown`.
Un candidato numérico no certifica admisión física o validez del collider;
véase el [contrato mínimo](native-brush-physical-admission.v1.md).

## Enumeración geométrica

`ScanArchivedSceneRayCandidatesLab` recorre registros y slots seleccionados en
orden archivado. Es un algoritmo exhaustivo portable; no reproduce BVH,
pretests, orden, filtros ni reducción de contactos del World original.

El selector obligatorio devuelve una máscara explícita de cuatro slots; cero
excluye ese candidato geométrico. No hay slot0 implícito ni deduplicación de
instancias por puntero: dos brushes del mismo modelo se consultan con sus
respectivos marcos. Seleccionar un slot ausente se contabiliza y no hace que
otro slot se consulte automáticamente. El selector recibe sólo candidatos
numéricos válidos; devolver máscara cero no evita un error numérico ocurrido
antes al construir el candidato.

La malla usa índices remapeados y normales por demanda, rayo en local y
contacto proyectado al exterior. La caja usa su Box64 físico y el
[caller de materialización](framed-box-ray-ieee-lab.v1.md): construye la primitiva
world y materializa el rayo con frame identidad antes de la hoja directa.
Su contacto ya está en world y no se proyecta otra vez. No se fabrica una caja
desde bounds visuales. No se resuelven surfaces desde bytes de material.

Hay dos presupuestos globales independientes:

- `RecordBudget` limita todas las filas visitadas, incluidos decals, ausencias
  y pendientes. `RecordsCompleted` cuenta sólo filas terminadas.
- `LeafBudget` limita triángulos más cajas de todas las instancias/slots. Una
  caja consume una hoja; una malla consume una por triángulo. El límite de
  laboratorio por consulta es 10.000.000 de hojas, sin asignación proporcional.

Agotar exactamente las hojas no impide clasificar metadata posterior si
todavía queda presupuesto de registros. Un stop del visitor, incluso en el
último hit, devuelve incompleto. Los callbacks previos no se revierten ante
error, interrupción o cobertura pendiente. `LeafHits` cuenta candidatos de
las hojas; `HitsDelivered` cuenta callbacks exteriores. Pueden diferir si falla
la proyección de un contacto posterior. El nombre LeafHits no implica que sus
coordenadas sean locales: las hojas de caja ya consumen primitivas world.

`EnumerationComplete` indica que se terminaron de examinar las filas.
`Complete=true` con error nil indica agotamiento de la geometría seleccionada
soportada y cero referencias pendientes, bajo el perfil offline declarado.
Una referencia pendiente o forma no soportada deja `Complete=false` y error
de cobertura aunque la enumeración termine. Ninguno de esos valores acredita
una respuesta World, readiness o las condiciones runtime de ausencia inicial.

## Pruebas e identidad de datos

`python Scripts/RunAa10ZoneGoArchivedSceneProof.py` construye el módulo en
Linux/Docker desde HEAD46 y siete overlays explícitos: seis Go y el registro
de tres fuzzers. Pasan build del módulo, trece focalizadas sin saltos y vet.
El contexto excluye trabajo ajeno y no copia cliente, runtime ni índices.

La celda SHA `29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819`
y el pack V2 SHA `dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0`
producen 84 candidatos geométricos: 55 mallas y 29 cajas de 13 modelos.
Quedan separados 22 brushes bajo el perfil de ausencia inicial y 10 pendientes;
65 decals completan las 181 filas.

Se cotejan los 348 casos de matriz/pose/frame previos contra las instancias
por demanda: 252 geométricos, 66 ausencias iniciales y 30 pendientes, en tres
orígenes de celda. El componente Box coteja 922 derivaciones de instrucciones.

Un generador independiente, sin Go ni DLL, combina el parser de celda, los
spans físicos verificados y los intérpretes de instrucciones. Tres rayos
exteriores recorren todas las 84 instancias: 32.013 evaluaciones y 15 candidatos
(10, 5 y 0). Go coincide en orden, fila/slot/forma, face/material de malla,
words de hoja, fracción derivada, punto y normal exterior. Los tres reportan
enumeración completa y cobertura incompleta por las diez referencias
pendientes, incluido el rayo sin candidatos.

Los sintéticos verifican presupuestos globales, slot1 con slot0 ausente,
dos instancias del mismo blob, interrupciones, errores de selector, metadata
con NaN sin evaluación, error tardío y tres hits de hoja con sólo dos contactos
exteriores antes de desbordar. Candidate y recorrido sintético completo tienen
cero asignaciones; se comprueban consultas concurrentes sin modificar owners.

El fuzzer final de escena ejecutó 131.329 casos. Se reutilizan las pruebas
del candidato (141.453) y Box (150.269) en sus snapshots congelados; no se
repite la batería general. Hay 48 targets registrados. Una primera integración
pasó antes de la revisión del zero-value Box; su evidencia se conserva, pero
la aceptación usa el gate corregido y una nueva integración final.

Los [cuatro modelos pendientes](native-physical-pending-models.v1.md) tienen
bloqueos concretos: matriz Node, binding compuesto, propiedades y streams CMesh
externos. No se borran ni se sustituyen por bounds para completar cobertura.

Evidencia: `artifacts/zonego/archived-instances-proof`, dossiers de Box/admisión
y cierre `artifacts/zonego/accepted-increment-47`. No se habilitan consultas
World, colisión de gameplay, AI ni ZoneLoaded. La memoria/CPU de una Zone
funcional equivalente todavía debe medirse.
