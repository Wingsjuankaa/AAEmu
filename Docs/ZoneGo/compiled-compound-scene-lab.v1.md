# Partes compuestas y escena física archivada

Incremento51, 2026-12-07. Target `rama_10`, padre de comparación
`AAEmu/AAEmu:client_version/zone-10.0.2_r575`. Implementación Linux/Docker de
laboratorio: no cambia servicios de juego, AI, filtros World ni ZoneLoaded.

## Problema resuelto

Illuminator contiene una raíz visual sin stream físico y un hijo con Box.
Leer el primer chunk o asignar una única matriz al modelo perdería el vínculo
padre–hijo. La nueva ruta preserva ambos Nodes y calcula el frame físico de cada
parte por separado. Véase el [contrato nativo y sus gates](portable-cgf-compiled-compound-node.v1.md).

En el original, root19/Mesh18 tiene cuatro slots0 y materiales que no generan
índices físicos en el perfil declarado. El subset vacío conserva selector raw
`0x00000100`: no se convierte en `0x1000` ni en un surface ID. Child28/Mesh27 referencia Physical26;
su stream204B es un Box ya soportado. La propiedad literal box no crea ese Box.
La ausencia de raíz es **scoped a esa parte**, nunca ausencia del modelo entero.

## Ledger y payload por Mesh

Se extrae el ledger de metadata de la selección de Node. Las APIs anteriores
`compile/parseCompiledModelMetadataProof` y `compile/parseCompiledModelPayload`
mantienen sus predicados single-Node y rechazan compound. Nuevas funciones
privadas de ledger y Mesh seleccionado comparten validación de fuente, spans,
digests y geometría. Un contexto Mesh no fabrica evidencia de un Node simple.

El ledger conserva los mismos bytes AA10CMP: metadata completa seleccionada y
prefijos40, sin CGF visual ni reconstrucción sparse. Una selección válida sigue
requiriendo su inspector de binding: aceptar almacenamiento no prueba jerarquía,
ausencia, collider o admisión nativa. Los tres proofs single anteriores siguen
sumando8694B y el V3 anterior conserva exactamente su SHA.

El payload compuesto AA10CDT tiene header16 (magic8/version1/count) y filas64:
ProfilePartRow@0, NodeID@4, MeshID@8, payloadOffset/bytes@12/16, DataKind@20,
payloadSHA@24..55 y reserved56..63 cero. Cada bloque no vacío es un DTA ya
validado en el contexto de ese Mesh. Root tiene span/digest cero y tag de ausencia
scoped; los hijos requieren geometría. Bloques iguales comparten storage, sin
perder provenance externa por Mesh. No se infiere NativePartID.

El parser contrasta todos los cuerpos entre partes, además de header/directory
y metadata/prefijos. Un solapamiento contradictorio profundo entre dos streams
se rechaza aunque ambos DTA pasen por separado y todos sus digests se refresquen.
Se mantienen presupuestos de64MiB y1024Nodes por perfil, orden canónico y EOF.

## Opt-in V3 y frames

`CompileArchivedPhysicalCatalogV3CompoundLab` permite explícitamente el nuevo
SourceProfile3; `CompileArchivedPhysicalCatalogV3` conserva su alcance anterior.
La envolvente V3 y sus filas128 no cambian. El loader valida el tag conocido;
lectores anteriores que no conozcan3 lo rechazan. No se reinterpreta como single.

`Model.PartCount/Part` conserva vistas compartidas. En compound, las APIs de
modelo Physical/External/Slot devuelven error y exigen elegir parte. NodeEvidence
simple devuelve no disponible. `Part.CompoundNodeEvidence`, Node, Slot, Physical
y External conservan identidades y raw metadata. Los alias SourceSHA comparten
ledger, payload y vistas de partes. El buffer privado V3 es el único owner de
bytes; cada subspan tiene capacidad limitada y no retiene un CGF original.

El perfil requiere raíz identidad, hijos planos con basis positiva identidad,
traslación finita, material común, ExportFlags0, nombres/propiedades acotados y
slot0 físico por hijo. Las ramas generales de rotación, proxy especial, instancing
de Mesh y materiales/flags distintos permanecen fuera del perfil. La categoría
multi-Node del inventario mundial es más amplia que este inspector.

La traslación Node pasa por el factor float32 3c23d70a y las composiciones
demostradas. La ortonormalización y Matrix→Quaternion se reducen bajo los gates
de identidad; no se sustituyen por el extractor Engine de CBrush. El runtime part
position/scale incorpora entityScale una sola vez antes de ComposePhysicalFrame.
En Illumi, Tzrawc0322000 produce NodeTzbce40000; no se multiplica de nuevo al
componer. Se conservan operaciones, signed zero y errores finitos del perfil RNE.

El candidato conserva la pose de entidad, pero FrameAvailable=false para compound:
no existe un único frame físico del modelo. `candidate.PartFrame(row)` entrega
el frame elegido y rechaza la raíz sin geometría. El scanner selecciona slots
en cada parte, conserva presupuestos globales y emite ProfilePartRow/ArchivedNodeID
por contacto. ProfilePartRow es un índice estable del perfil archivado; no es un
ID nativo de parte. Box ya está en world y no recibe una segunda proyección.

## Prueba integrada

`python Scripts/RunAa10ZoneGoCompiledCompoundProof.py`: build completo HEAD50
más16overlays explícitos, Go1.27.4 Linux, CPU2/RAM1GiB, UID65532 y sin red.
Imagen `sha256:81e5bdc46662aeedabeadb39243b1a6bb5846f3769aad3da4883bf699cbad2e6`.
Productor9 y consumidor46 focalizadas sin SKIP, vet y tres smokes fuzz pasan.
El consumidor no monta CGF ni ejecuta DLL.

| Resultado | Valor |
| --- | ---: |
| Modelos / bytes de catálogo |23 /439880 |
| Descriptores/índices declarados |9544 B |
| Ledger / payload compuesto |5043 /620 B |
| Original Illumi |38397 B |
| Referencias con datos |93:92 embebidas y1 externa |
| Mesh / Box |60 /33 |
| Ausencia condicional / pendientes |23 /0 |
| Records / decals |181 /65 |
| Frames independientes |93 |
| Consultas / hojas / contactos |7 /75579 /31 |

Pack SHA `e32c72312772dfefcabb00f61a0643f7bc4a9094bce8c929d13e5ab827c310ef`.
Los V2/V3 anteriores conservan bytes y SHA, con regresiones348poses,32013hojas
V2 y32379hojas V3. Las tres consultas previas dan10/5/0hits; cuatro rayos nuevos
derivados contra los Box dan4/4/4/4. Cada uno alcanza su hijo objetivo y tres
objetos anteriores: cuatro contactos positivos nuevos de partes y doce cruzados.
El corpus Python independiente conserva93frames y produce10797hojas por consulta.

Se verifican alias, dedup de spans, checksums renovados, material/subsets,
prefijos, límites, truncados, ownership tras destruir archivos originales,
concurrencia, error de API ambigua y ausencia de aplanado. Un error tardío del
segundo part frame conserva1Leaf/1Hit/1Delivered y devuelve NonFiniteIntermediate,
sin convertirlo en stop del visitante ni Complete. La consulta sintética válida
no asigna heap por llamada. Esto no describe el coste de una Zone completa.

Smokes raíz: payload15823, catálogo2407 y escena123441 ejecuciones,5s pedidos
cada uno; Inspector225 se conserva como smoke de autor, sin repetir su fuzz.
Hay59targets registrados y no se ejecutó otra campaña completa de59targets.
El autor coteja532vectores RNE, incluyendo127errores numéricos adicionales.

Evidencia: `artifacts/zonego/compiled-compound-proof`, dossier del inspector y
`accepted-increment-51`. Se conservan dos errores de fixtures del autor antes
del freeze (IDs sintéticos duplicados y count de subset desactualizado), corregidos
sin relajar producción. La primera suite integrada de Root y la final pasaron.

Complete significa agotamiento del scope archivado seleccionado. La elegibilidad
nativa permanece Unknown; renderer/cvars/MXCSR y filtros World no se han observado.
Cerrar esta celda no cierra el [mundo abierto](open-world-geometry-inventory.v1.md),
aggro, navegación completa, mecánicas, operación ni ahorro RSS/CPU funcional.
