# Catálogo físico V3 y escena compartida de laboratorio

Incremento 50, 2026-12-07. Target `rama_10`, padre de comparación
`AAEmu/AAEmu:client_version/zone-10.0.2_r575`. Perfil offline explícito;
no activa colisión World, AI, servicios del juego ni `ZoneLoaded`.

El catálogo V3 une el V2 aceptado con fuentes compiled-single que conservan su
Node original. Permite almacenar geometría embebida, inputs externos de CMesh y
ausencia condicional en un buffer inmutable. El loader necesita el pack y su SHA
esperado; no retiene CGF originales ni buffers visuales completos.

## Contratos y propiedad

API nueva: `CompileArchivedPhysicalCatalogV3(base,sources)`,
`LoadArchivedPhysicalCatalogV3(path,SHA)`, `Model`, `Source`, `Node`,
`NodeEvidence`, `Slot`, `Physical`, `External`, `DataKind`, `SourceProfile`,
`SourceStage` y `NativeEligibility`. Los loaders V1/V2 rechazan V3 y sus
predicados anteriores se conservan. El compilador recibe un V2 explícito y
procesa los originales adicionales uno por uno.

El resultado conserva un único buffer con subspans de capacidad limitada. El
V2 incrustado permanece idéntico, sin una segunda copia retenida. Los alias
adicionales del mismo SourceSHA comparten proof, payload y descriptores físicos;
las keys siguen siendo exactas, únicas y sin normalización. Un alias contra la
base compara fuente, Node, slots y todos los bytes comunes de geometría o
metadata de ausencia. La deduplicación adicional no elimina la representación
de compatibilidad de un alias que también figure en el bloque V2.

Los bytes omitidos del CGF no se reconstruyen para recalcular su SHA completo:
SourceSHA es procedencia comprobada por el compilador original; el SHA esperado
del pack autentica el artefacto suministrado al consumidor. Los intervalos
conocidos de fuente deben ser compatibles y los intervalos de almacenamiento
compacto son un espacio distinto. Véanse [metadata](compiled-model-metadata-proof.v1.md)
y [payloads](compiled-model-payload.v1.md).

`Physical=false` sólo indica que no hay vista embebida: un slot externo mantiene
`Slot.Present=true` y entrega `External`. No se crea un PhysicalBlob ficticio.
Los slots alias externos comparten el objeto del primer slot canónico, pero
`Slot(i)` y el resultado de consulta conservan el slot solicitado y su tipo de
registro. `DataKind` separa embedded=1, external=2, conditional-absence=3 y mixed=4.
`SourceProfile` distingue la base V2 y compiled-single. `SourceStage` conserva
`PostRenderUnknown` para cualquier modelo con inputs externos. La elegibilidad
nativa permanece `Unknown` en todos los casos.

Una payload nil necesita además la
[prueba NoGeometry compiled-single](portable-compiled-simple-no-geometry.v1.md).
No basta con tener IDs no positivos. Esa prueba se aplica por cada key, incluidos
los alias, para que un nombre LOD no herede la aceptación del nombre primario.
V2 conserva su máscara de exportación 4; sólo el nuevo perfil permite 5 y exige
un único material global cuando está presente el bit0. No se interpreta ese
bit como un enum nativo NoCollision.

## Formato compacto

Magic `AA10PHY3`, header64, versión3 y filas adicionales128. Header: total@12,
baseOffset=64@16, baseBytes@20, baseModels@24, additionalModels@28, rowsOffset@32,
EOF@36 y rowBytes=128@40; bytes44..63 cero.

Cada fila contiene keyOffset/bytes@0/4, proofOffset/bytes@8/12,
payloadOffset/bytes@16/20, DataKind@24, SourceProfile@28,
NativeEligibility=0@32, SourceStage@36, SourceSHA@40..71,
payloadSHA@72..103 y reserved104..127 cero. Key, proof y payload siguen orden
canónico; alias adicionales reutilizan los spans anteriores. Ausencia requiere
payloadOffset/bytes/digest cero. Se comprueban límites, EOF exacto, versiones,
digests internos, tags derivados de los payloads y ausencia de contradicciones.
Presupuestos de laboratorio: 128 MiB, 10.000 modelos y keys UTF-8 de hasta1024B.

## Escena y consultas

`PlanArchivedPhysicalSceneV3References` conserva un índice de8B por nombre,
todos los records y los estados de referencia. `ModelForBrush=true` incluye
ausencia condicional: no equivale a collider. Un descriptor
`ArchivedPhysicalInstancesV3Lab` comparte el plan y añade CellX/Y:16B en amd64;
esa cifra no describe la memoria de una Zone completa.

El frame se deriva al consultar, usando el mismo helper numérico que V2. Las
referencias ausentes o pendientes se clasifican antes de leer floats; no se les
fabrica pose ni frame. Bajo el perfil fresh compiled-single no se aplica de
nuevo la matriz Node, incluidas la escala1.2 de su y la pequeña rotación shield.
Esa política es condicional y no prueba estado mutable posterior de CMesh.

`ScanArchivedSceneRayCandidatesV3Lab` mantiene presupuestos globales de records
y hojas, selección explícita de slots, orden de resultados y errores parciales.
Despacha Mesh embebida y externa al kernel triangular compartido; Box conserva
su leaf ya en espacio world. Los resultados señalan DataKind por slot. No hay
un segundo remapeo, escalado Node ni reproyección de Box. Una proyección tardía
puede dar `LeafHits > HitsDelivered` y devuelve su error numérico específico.
Referencias pendientes impiden Complete incluso cuando no hay contactos.

## Resultado medido

`Scripts/RunAa10ZoneGoArchivedCatalogV3Proof.py`: build del módulo completo desde
HEAD49 más14 overlays explícitos; Go1.27.4 Linux, UID65532, sin red, CPU2/RAM1GiB.
Un productor offline y un consumidor sin CGF montados ejecutan1 y24 pruebas
focalizadas, respectivamente, sin SKIP; vet pasa. Imagen
`sha256:3cb001ca7899b6f3e332f499c1f79a168817c90f68a901545d28d517de166c4a`.

| Dato | Resultado |
| --- | ---: |
| Modelos V3 |22 |
| Pack V3 |434.033 B |
| Descriptores e índices declarados |8.224 B |
| V2 incrustado sin cambios |407.996 B |
| Brushes con datos |89:88 embebidos y1 externo |
| Mesh / Box |60 /29 |
| Ausencia condicional / pendiente |23 /4 |
| Records / decals conservados |181 /65 |
| Frames originales bit a bit |89 |
| Consultas independientes V3 |3 |
| Hojas / contactos V3 |32.379 /15 |
| Regresión V2: poses, hojas, contactos |348;32.013;15 |

Pack SHA `1f53b131fffd654122895acb9b13600faed73c146018c8fab1f95265b679c6a6`.
El corpus independiente reutiliza las tres consultas originales y los
intérpretes estáticos aceptados: añade4 instancias su y1 shield, y clasifica
magma como ausencia condicional. Las nuevas5 instancias no reciben hits con
esas tres consultas; no se presentan como pruebas positivas nuevas de escena.
Las [nueve consultas externas previas](external-mesh-ray-ieee-lab.v1.md) conservan
su evidencia separada de666 hojas y12 contactos. Quedan4 brushes de illuminator
compuesto sin resolver; no se aplana su child proxy.

Las pruebas cubren keys, límites, truncados, digests refrescados, contradicciones
contra base, alias, propiedad tras destruir archivos originales, concurrencia,
ausencia sin frame, presupuestos y fallo tardío externo. Accessors y una consulta
externa sintética válida no asignan heap por llamada en las mediciones. Smokes
fuzz V3: catálogo2.571 y escena123.931; cada uno pide5s. Los autores conservan
sus smokes separados de NoGeometry16.028 y payload3.421, sin repetirlos. Hay57
targets registrados; no se ha ejecutado aquí otra campaña completa de57targets.

Se conservan los intentos de desarrollo fallidos y sus logs. Las primeras
fixtures visuales sintéticas tenían headers DataStream aleatorios incompatibles
con el nuevo proof; se corrigieron sólo las fixtures. Un primer harness privado
omitía `set -e`, por lo que su exit0 no se usó como aceptación. También se corrigió
un nombre de variable en tests antes del pase final. Evidencia en
`artifacts/zonego/archived-catalog-v3-proof` y `accepted-increment-50`.

El ahorro RSS/CPU de una Zone funcional sigue sin medirse. Este incremento
integra representación compartida y consultas de laboratorio; faltan el caso
compuesto, filtros/admisión World, navegación completa, AI y comparación del
mundo soportado con carga equivalente. Se conserva el objetivo autónomo activo.
