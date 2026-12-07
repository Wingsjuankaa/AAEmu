# Geometría voxel compacta y pose física: laboratorio

Target `Wingsjuankaa/AAEmu:rama_10`, padre `AAEmu/AAEmu:client_version/zone-10.0.2_r575`.
Este perfil transforma geometría archivada en una representación Go verificable.
La admisión en una Zone y las superficies de juego continúan siendo contratos
independientes. No modifica el entorno de jugadores.

## Lector físico separado

`LoadPhysicalVoxelMeshBlobLab` admite el tuple observado en los bloques voxel:
marker1, CTriMesh1, flags raw **0x100040**, map0, selector externo0,
materiales1, mode0 y CAABBTree1/tag−1. Comparte las validaciones de spans,
conteos, índices y EOF del lector físico anterior. Conserva todos los bits;
no elimina el bit0x100000 ni le asigna una semántica no demostrada.

El lector anterior `LoadPhysicalBlob` conserva su aceptación exacta de
flags0x20/0x40 y sus otros gates. La nueva entrada rechaza Box y cualquier
tuple distinto, incluso flags0x40. El tuple es una restricción explícita del
archivo de laboratorio, no una afirmación de que sea el único formato nativo.
XYZ, metadata y frame archivados permanecen raw; no se interpretan campos
opacos como floats. Las consultas tienen sus propias restricciones finitas.

El descriptor conserva offsets y una única asignación propietaria de bytes.
El importador offline debe copiar únicamente el stream físico elegido: una
subslice del CGF, aun con capacidad recortada, retendría también su geometría
visual. Los bytes de material son índices locales raw, sin convertir la
ausencia de un Material chunk en SurfaceID0.

## Matriz y traslación de una carga fresca

`CompiledVoxelPoseIEEELab(p,row,cellX,cellY)` devuelve valores independientes:
SHA de la celda, fila/registro, coordenadas explícitas, doce palabras raw,
doce palabras después del traslado y resultado del adaptador Physics.
No retiene el archivo ni asigna un objeto por componente de la matriz.

El loader Engine `302225c0` copia0x30877 bytes a `[RBP-0x70]`. Las lecturas
`[RBP+0x307d7]..[RBP+0x30803]` corresponden por tanto a los últimos48 bytes,
body0x30847. La conversión aplica SHL10 con wrap signed32 y conversión a
float32 para X/Y; suma esos valores a M3/M7 y +0 a M11, una sola vez.
Incluso el cambio de −0 a +0 por esa suma queda representado. No infiere las
coordenadas de los bounds del nodo ni confirma un binding de World por el
nombre del archivo.

Después usa `PhysicalMatrix34PoseIEEELab`, contrato Physics35135ab0 y
35023eb0, sin transponer la matriz ni normalizar al final el quaternion.
Véase [adaptador de matriz física](physics-matrix-pose-ieee-lab.v1.md).
Los errores de finitud, intermedios y escala0 son restricciones del modelo
RNE/gradual-underflow de laboratorio. El valor devuelto en error está vacío.

La evidencia Engine está anclada al PE SHA256
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`,
base30000000, RVA2225c0 y1baa50. Physics usa el PE SHA256
`b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`,
base35000000, RVA135ab0 y23eb0. Los dossiers privados conservan las
instrucciones cotejadas con esos binarios, sin ejecutar las DLL.

## Selección, consultas y límites

En el caller301bf950 inspeccionado, sólo block0 entra en el puente físico y
requiere config+0x3b4 no nulo. Los419 bloques archivados representan238
primeros candidatos y181 segundos bloques; no son419 colliders de World.
Otro caller y los postprocesos no quedan aceptados por leerlos correctamente.

El puente301baa50 consume un slot físico, streams y tabla32 de materiales,
crea una entidad e invoca AddGeometry/SetParams. Resolver esos materiales,
resultados, filtros y estado final exige evidencia adicional. El codec zlib
del conjunto archivado está probado aparte del backend virtual nativo.
Estas dependencias no se sustituyen con un material por defecto.

Las pruebas locales del perfil físico cubren gates exactos, rangos, EOF,
propiedad, acceso compartido y separación del lector anterior. La pose cubre
traslado único, ties de redondeo, signed wrap, valores no finitos, escala0,
índices inválidos y cero asignaciones. La integración reproducible está en
[RunAa10ZoneGoVoxelPhysicalIntegrationProof.py](../../Scripts/RunAa10ZoneGoVoxelPhysicalIntegrationProof.py).
La comparación de datos originales mantiene su prueba separada; los conteos
y resultados definitivos se registran en `PROGRESS.md` al aceptar la unidad.

No hay todavía una medición RAM/CPU de Zones funcionalmente equivalentes.
Comparar bytes de streams y CGFs describe el formato compacto, no el coste
del servidor completo ni una garantía sobre el servidor de92GB.
