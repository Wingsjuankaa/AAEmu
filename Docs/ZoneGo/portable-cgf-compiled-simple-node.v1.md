# Inspector de Node compilado simple por valor — v1

InspectCGFCompiledSimpleNode devuelve evidencia de metadatos para un CGF con un único Node raíz ordinario y una malla Mesh800. Conserva la matriz archivada, propiedades y vínculos de slots; no los aplica ni interpreta slots como geometría presente o ausente. NativeEligibility es siempre PhysicalNativeEligibilityUnknown. Esta unidad prepara un perfil separado para un futuro pack, sin modificar los binders/catálogos V1/V2 ni publicar NoGeometry, PhysicalBlob, un frame o una consulta.

Fuentes propias nuevas: geometry/cgf_compiled_simple_node.go y su _test.go, este documento y artifacts/zonego/native-navigation/portable-cgf-compiled-simple-node. No se editaron otros Go, Java, scripts, runtime o contratos previos. El contrato nativo de referencia está congelado en native-cgf-node-transform-binding.v1.md, revisión2 publicada en48. En particular, los consumers posteriores3002fc40 y receptores virtuales de render siguen pendientes; este inspector no describe el outcome mutable de CMesh.

## API y evidencia

La función pública acepta un CGF ya cargado/verificado, rechaza nil y zero-value y llama al único predicado privado:

inspectCGFCompiledSimpleNodeMetadata(source noGeometrySource, sourceSHA [32]byte)

La misma función privada sirve a CGF y a fuentes compactas de metadatos con directorio validado. Usa Header, noGeometryChunk y noGeometryFind existentes; no construye un CGF ficticio ni necesita payloads visuales/físicos. La fuente interna conserva la semántica del directorio original inmutable, IDs únicos en orden signed y rangos/headers originales validados por su reader. El predicado comprueba los tres chunks seleccionados y sus referencias mediante los mismos helpers.

CGFCompiledSimpleNodeEvidence sólo contiene valores comparables, sin slices, strings, punteros, ownerCGF ni caches:

| Campo | Conservación |
|---|---|
|SourceCGFSHA256, SourceCGFBytes, SourceHeader |SHA32, tamaño original y CGFHeader completos |
|NodeChunk/MeshChunk/MaterialChunk |CGFChunk con TableRow, rawtype/version, signedID, offset y tamaño originales |
|NodeSHA256/MeshSHA256/MaterialSHA256 |SHA32 calculadas de cada chunk completo, incluido embedded header |
|NameRaw64 |nombre completo sin normalizar sus bytes |
|ArchivedMeshID/ParentID/MaterialID, ArchivedChildCount |referencias y count archivados |
|MatrixRaw34Bits12 |doce words raw; ni la traslación se convierte aquí |
|PropertiesRaw22, PropertiesBytes, PropertiesPolicy |bytes originales hasta la longitud0/22 y política explícita; el resto del array es capacidad, no bytes archivados |
|MeshHeaderRaw276 |chunk Mesh800 completo, incluidos words aún sin semántica |
|ArchivedSlotIDs4 |IDs signed originales, sin resolver su presencia o su payload |
|TransformPolicy |NodeTransformIgnoredOnlyInCompiledSimpleProfile |
|NativeEligibility |PhysicalNativeEligibilityUnknown, tipo compartido existente |

El tag de transform es una política condicional del perfil portable, no un enum nativo ni afirmación de que sus precondiciones runtime se hayan satisfecho. La matriz se conserva incluso si es no identidad, cero, signed zero o contiene subnormales finitos. No se extraen scale, quaternion, pose o normales.

En la ruta CGF, su reader posee el input con SHA verificada. En una fuente compacta parcial, sourceSHA es provenance del CGF original suministrada por el owner; no puede recalcularse la SHA de un archivo completo a partir de sólo sus tres payloads. El owner del proof debe validar su formato/integridad y directorio por separado. Las tres SHA de chunks sí se recalculan de sus bytes seleccionados en ambas rutas.

Un futuro pack puede almacenar el proof raw compacto y derivar esta evidencia por demanda. No necesita persistir a la vez una columna duplicada de evidencia y los mismos chunks raw. La salida por valor puede copiarse/modificarse sin retener ni alterar el input.

## Perfil estructural acotado

Se exige tipo de archivo geométricoffff0000h y exactamente un chunk Node y un chunk Mesh en el directorio. Los chunks seleccionados deben tener prefijo/header coincidente con su registro original: Node823, Mesh800 de276B y material800 directo de424B, sin bit alto de versión. Son gates del perfil seleccionado, no reglas globales del contenedor CGF.

El Node debe tener nombre no vacío terminado enNUL, no comenzar por '$' ni contener los marcadores proxy demostrados, ParentID<=0 y childcount0. MeshID y MaterialID deben ser positivos y referirse al único Mesh y al material seleccionado. El propio NodeID sigue siendo signed y genérico. No hay IDs/nombres/SHA de fixtures hardcodeados.

Los doce floats de la matriz deben ser finitos por inspección de bits. Es un gate adicional del laboratorio, no un rechazo nativo universal. Los bits se copian intactos: no se exige identidad ni se multiplica otra vez la diagonal1.2 o el epsilon de los assets observados. El inspector tampoco reproduce el cálculo de la matriz Node runtime.

Sólo se aceptan propiedades vacías o22 bytes que, tras ASCIIcasefold A..Z, coincidan exactamente con lastpose = undefined y CRLF. Se conservan los bytes originales, incluidas mayúsculas. No hay trim adicional ni casefold Unicode. El contrato nativo demostró que esa asignación no reconocida no cambia el estado en el parser examinado; otras propiedades, flags, mass, density o deformable no heredan ese cierre.

El tamaño completo del Node debe ser exactamente220+propsBytes. Rangos truncados, embedded headers discrepantes, referencias incorrectas, jerarquías, mallas adicionales y variantes no demostradas producen ErrCGFCompiledSimpleNodeProfile. Los errores no son resultados negativos de una query World.

Las precondiciones de carga primaria fresca, rama compiled/cvar66ch=0, material runtime, ausencia de cache mutada/LOD y los consumers pendientes no se observan desde este inspector. El caller mantiene esa frontera explícita. No hay un boolean de admisión afirmativa oculto en el resultado.

## Validación independiente

derive-original-evidence.py extrae campos y SHA directamente de los cuatro CGF originales existentes, sin usar Go para generar expectativas ni ejecutar DLL. El corpus fija SHA89ae24e85912e7e14925a43b6adbf50a87451ea4786d8363ff724a2769965c24 y compara todos los campos por valor para:

- su_light_a: escala raw3f999999 y propiedad LastPose22B conservadas.
- test_magma: traslación raw no identidad y slots vacíos conservados, sin convertirlos en NoGeometry.
- shield_31_1: epsilon de matriz raw y referencias externas conservadas, sin afirmar estado mutable de CMesh.
- illuminator01: rechazo por los dos Nodes; no se aplana su hijo Box.

Los tres casos positivos se comparan también mediante una fuente independiente de metadatos que retiene sólo el header/directorio y los tres payloads raw Node/Mesh/material. Reproduce exactamente la evidencia del CGF completo y rechaza solicitudes de payloads no retenidos, sin reconstruir el archivo completo.

El contexto final fue HEAD48,321bf7585a216176ec95ba9b0abb563139715dd6, más exactamente los dos overlays propios en RAM:210 archivos/1505280B. Go1.27.4 Linux/amd64, CPU2/RAM1GiB, red deshabilitada y fuentes/expectativas congeladas durante las pruebas.

Pasaron cinco focalizadas sin SKIP, vet de geometry y fuzz5s con1452 ejecuciones,6.063s de engine. Las pruebas incluyen25 mutaciones estructurales,36 matrices no finitas, variantes de propiedades, version744/745, signedIDs/Parent<=0 genéricos, zero-value, frontera entre slots raw y presencia, 0alloc en ambas rutas válidas, consultas compartidas y determinismo. El resultado no retiene tipos con referencias; conserva propiedad por valor tras liberar el CGF y cambiar el archivo fuente. No se anuncia race-detector.

El primer pase CGF-only también pasó4 focalizadas/vet y fuzz23925; está preservado en history/first-pass-cgf-only. Después se extrajo el predicado compartido solicitado para proofs compactos, sin relajar reglas ni duplicar el predicado, y se ejecutó la pasada final. Los snapshots de los dos overlays, helper de packaging y corpus antes/después coinciden.

Este inspector no cambia la cobertura de escena por sí mismo. El reader de streams externos, SourceMetadataProof, packV3, resolución de slots y cualquier binding/query quedan en sus unidades propias. El contrato de Node publicado48 y los lectores V1/V2 permanecen intactos.
