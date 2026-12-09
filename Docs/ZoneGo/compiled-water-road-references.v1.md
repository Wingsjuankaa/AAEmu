# Referencias archivadas de agua y caminos, perfil v1

IndexCompiledPlacementsWaterRoadLab valida el framing íntegro de tipos 1/2/9/11/13 en un CompiledObjectCell verificado por SHA256. Conserva los datos originales y devuelve referencias y puntos por acceso. No construye agua, caminos, mallas, materiales resueltos, entidades ni colliders. Los perfiles IndexCompiledPlacements (1/9) e IndexCompiledPlacementsVegetationLab (1/2/9) siguen rechazando 11/13.

La autoridad es cry3dengine_dedicate.dll original r575, 3.164.672 bytes, SHA256 5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf, base 0x30000000. El dispatcher 0x30225050 selecciona 11→0x30223480 (RVA 0x223480, literal _LoadWaterVolume) y 13→0x30222aa0 (RVA 0x222aa0, literal _LoadRoadObject). El dossier native-navigation/compiled-placement-type11-frontier conserva exports, instrucciones/rangos contrastados con el PE, lectura original dispersa y plan de contrato. Su validation.json SHA256 bf42f47ab70213399eae9413dca593a936d4a0eca53d4d1bc1843be49de961f7 sella la autoridad; no se ejecutó ninguna DLL.

| Campo | Tipo 11 | Tipo 13 |
|---|---|---|
| Cabecera de cuerpo, después del typeword de 4 B | 119 B (0x77) | 63 B (0x3f) |
| Tamaño total del registro | 123 + 12 × (u64(countA) + u64(countB)) | 67 + 12 × max(i32(count), 0) |
| Recuentos, relativos al cuerpo | u32 +0x67 y u32 +0x73 | i32 +0x27 |
| Material archivado | i32 +0x33; negativo conservado sin lookup | u32 +0x3b: índice low24, high8 separado |
| Otros campos expuestos | byte +0x27, u64 opaco +0x2b, cuatro words +0x47 | cuatro words +0x2b |
| Puntos XYZ, tres words u32 por punto | stream A en +119, B en +119+12×A | stream único en +63 |

BoundsBits conserva seis words desde cuerpo+0. Field47Words expone solamente las cuatro words de +0x47/+0x4b/+0x4f/+0x53; los demás bytes siguen disponibles mediante ReadRawAt. Los índices de material no negativos se validan contra la tabla local correspondiente, y los negativos de tipo 11 se preservan. El u64 opaco +0x2b no se reinterpreta como material o grupo global de vegetación.

Los caminos nativos de retorno normal consumen esas mismas colas tanto al saltarse como al activar los registros. En tipo 11 las ramas de caché y clase de volumen alteran procesamiento o mutaciones de puntos, pero no el avance ordinario del cursor. En tipo 13 un recuento negativo produce cero iteraciones de cola; la rama activa puede pasarlo con signo a una reserva y lanzar una excepción. Aceptar ese framing archivado no demuestra éxito de reserva, carga o registro nativo.

El lector usa operaciones u64 para sumar recuentos y multiplicar por 12, comprueba cabecera, cola completa, límite del archivo y MaxCompiledCellBytes antes de publicar el índice. No busca un typeword posterior para recuperarse. Un tipo desconocido —incluidos 6 y 14—, un último typeword incompleto, bytes de supuesto padding o una cola truncada rechazan el índice completo. Los límites del contenedor siguen perteneciendo al perfil portable acotado.

El índice ocupa 8 B por registro y comparte el buffer privado inmutable de la celda; no guarda tamaños por registro ni arrays de puntos expandidos. Record conserva offsets de typeword relativos a archivo y payload. PointStreams usa offsets relativos al cuerpo. WaterVolume, Road, WaterVolumePointBits y RoadPointBits devuelven valores, validan fila, clase, stream y punto, y conservan NaN, infinito y signed zero como words archivadas. No aplican offsets de celda, conversiones float ni mutaciones nativas.

La CLI zoneplacements requiere --allow-water-road-references para este perfil. Emite cabeceras fijas, metadata, SHA del cuerpo completo y todos los puntos como bits. Calcula el SHA por bloques y escribe puntos individualmente; no mantiene otra proyección completa del registro. Su salida declara collision_queries_enabled=false. La validez de una referencia local tampoco resuelve una entidad o un material del mundo.

La evidencia de autor está en artifacts/zonego/native-navigation/compiled-water-road-references. derive-reference-vectors.py deriva expectativas LE independientes de 12 registros originales pequeños: un tipo 11 y once tipo 13, con 270 triples en total. El corpus SHA256 a092e4b54fd09700a89f72d703ee25e49c758ebf60b07c7d3e5253ba8aafbe72 conserva SHA/offset/nodo de origen y bytes completos de cada registro. Sus wrappers de prueba son celdas sintéticas; no son nuevas capturas DLL ni archivos World originales completos. La lectura dispersa anterior preservó 102.003 B en 2.996 seeks, incluidos controles del footer; los digests de archivos completos citados en aquel dossier proceden del censo previo, no de recalcular esos archivos mediante la lectura dispersa.

El pase de autor usó Linux/amd64 Go 1.27.4, imagen pinned, CPU2/RAM1GiB, sin red, contexto RAM HEAD52 fac194c94b53b48c06d968aea6652b5c59ce792c con cuatro overlays Root y solamente compiledwaterroad_test.go del autor. Cinco TestCompiledWaterRoad y tres TestCompiledPlacements pasaron sin SKIP; vet geometry/CLI y build CLI pasaron. FuzzCompiledWaterRoadReferences completó 118.603 ejecuciones en 5 s solicitados (5,461 s del motor). El manifiesto conserva inicio/fin por comando y los hashes antes/después idénticos.

Las pruebas cubren offsets no alineados y mezcla preorder, identidad de metadata antigua, todos los prefijos truncados de fixtures pequeños, colas vacías, count mínimo signed y máximo u32, suma/multiplicación sin wrap, límites de material, tipos desconocidos y no resincronización, invalidación íntegra por hijo defectuoso, NaN/Inf sin interpretar y puntos originales completos. El archivo de entrada y los bytes del caller se modifican después de la carga para comprobar ownership. Los accesores de metadata/puntos y ReadRawAt medidos juntos produjeron cero asignaciones; las lecturas concurrentes no mutaron el buffer.

El test de corpus usa ZONEGO_WATER_ROAD_VECTORS y ZONEGO_WATER_ROAD_VECTORS_SHA. Sin ese recurso externo se omite solamente esa prueba opcional; el pase autor y la integración deben suministrarlo para exigir los 12 registros/270 triples. Los negativos y fuzz no usan tamaños extraídos de inputs hostiles para construir fixtures expandidos.

Este cierre certifica framing y conservación del archivo. Quedan fuera la activación de agua/caminos, las variantes de callbacks, la materialización de geometría, los flags físicos, cualquier resolución global o equivalencia con el World nativo. La aceptación de bits no finitos es conservación de bytes, no admisión numérica para una consulta física.

## Canal de movimiento de la fuente142 — incremento121

El framing anterior se conserva. Para la escena fresca014_014 se distingue
la ausencia de streams de colisión de la exclusión por clase; no se deriva
geometría del bbox archivado ni se aprueba por distancia al jugador.

En Physics SHA `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`,
base35000000, el constructor CPhysArea35042150 escribe clase5 en+47
(`3504224f:c6414705`). El área de agua tipo2 llega por Engine300f5e90,
virtual PhysicsWorld+298→35047c80. Registro35041a30 llama35080a00, que copia
`(entity[47]&7)<<20` a los bits20..22 del registro espacial. Los consumidores
originales ya cerrados351ac640/rayo y35084680/primitivas comprueban esa clase
contra entityMask. La máscara AI de suelo/paso10107 no contiene bit5: excluye
estas áreas con independencia del PCA y sus bounds. Esas áreas siguen existiendo;
no se declaran NoGeometry ni se elimina su futura mecánica de flotación.

La secuencia inicial de Engine consulta GetParams1 por virtual48→3504ee60 y
aplica SetParams12 por38→35045b50 y SetParams11 por delegación35076920. Esos
caminos concretos no cambian clase5. El tag4 de35076920 **sí puede cambiarla**;
esos overrides, objetos reutilizados y otros canales quedan fuera del perfil.
No hace falta reconstruir PCA global para esta exclusión concreta.

En Engine SHA `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`,
base30000000, road302391a0 inicializa+a0/+a8 a cero. Physicalize+190 apunta al
stub30020ad0, `RET imm16=0`: no se atribuye un valor de retorno. SetVertices
30239660 encola por302389d0;301afcc0 consume y llama302398f0. Este último lee
altura/normales y genera buffers/malla, recalcula bounds y contiene limpieza de
la referencia física antigua+a0. La inicialización fresca no aporta un stream
archivado ni un productor físico nuevo en esa secuencia. El perfil propio de
archivo compilado no implementa callbacks externos de renderer/materiales ni
geometría procedural alternativa. No es una prueba universal de ausencia de
colisión para cualquier estado de un camino. Se reutiliza3013ede0 de la clausura
brush; el GetRenderType de road3023c040 devuelve13, no las ramas2/19.

El documento `aa10-compiled-static-motion-enclosure-v2` enumera cada fila fuente,
retiene todos los brushes/vegetación y distingue las referencias9/11/13. Exige
perfil fresco `aa10-initial-water2-road13-v1`, máscara10107 en fuente y spec,
clase5/tipo2 para agua y estados precisos por tipo. No permite que una referencia
agua/camino suplante un binding CGF, ni que un brush omita partes por clase.
`SeparateSegmentForQueryLab` exige la misma máscara; la API sin canal retorna
Unknown para v2. La ruta y la Scene declaran ese canal expresamente. Fuentes v1
con todos sus bounds conservan su comportamiento.

[BuildAa10ZoneGoStaticMotionSource.py](../../Scripts/BuildAa10ZoneGoStaticMotionSource.py)
combina únicamente inputs SHA-pinned ya calificados; verifica el join completo,
conserva identidad archivada y rechaza filas faltantes/extra, tipos no admitidos,
referencias no finitas o máscara/fuente distinta. El catálogo142 contiene1757
filas/2858partes y1102302B; no carga CGF ni DLL en runtime. Las pruebas negativas
incluyen cambio de máscara que incorpora bit5 y uso de la API sin canal.

Evidencia privada: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-121`;
el frontier120 se conserva. Esto cierra el canal de la fuente estática propia,
no la paridad NativeWorld, AI completa, agua navegable ni ahorro funcional RAM.
La aceptación integrada World/Game se registra separadamente en PROGRESS.
