# Node no identidad y geometría física compilada — v1

En la carga primaria simple y fresca de un único Node ordinario Mesh800, el consumidor de geometría física compilada no vuelve a aplicar la matriz Node. Para su_light_a, la diagonal archivada3f999999 no debe multiplicarse otra vez sobre los vértices del blob ni sobre el frame del brush. Para shield_31_1, el mismo consumidor no recibe su matriz casi identidad al cargar streams CMesh externos. Su estado final previo a LoadGeometry conserva una frontera adicional de render, detallada aquí. Esta es una conclusión sobre el camino operativo demostrado, no una atribución histórica de cómo el exportador bakeó los assets.

test_magma puede proyectarse como NoGeometryProducedUnderProfile conservando su matriz archivada no identidad: tiene los cuatro slots vacíos y una matriz de Node no crea un stream físico. illuminator01 conserva una dependencia compuesta: sus dos Nodes y el transform del hijo impiden aplanar su Box dentro del frame raíz con este perfil.

Este trabajo sólo investiga y propone un perfil. No modifica Go, catálogos V1/V2, World, documentos congelados, Java o servicios; no ejecuta ninguna DLL. Se reutilizaron exports e índices RO y se leyeron111041 bytes de cuatro CGF ya extraídos. No hubo extracciones, copias de módulos ni índices nuevos. Dossier: artifacts/zonego/native-navigation/cgf-node-transform-binding. Inicio clock2026-12-07 03:47:02UTC; hashes/cierre en validation.json.

## Autoridad y nuevos cierres mínimos

Engine dedicado x64:3164672B, base30000000, SHA5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf. Physics dedicado x64:2192384B, base35000000, SHAb558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20. Direcciones, offsets, grupos y flags son hexadecimales; RVA=VA−base.

node-binding-pe.v1.json vuelve a contrastar20 funciones de15 exports con los PE originales, incluyendo instrucciones, constantes y strings. Las seis funciones nuevas de Engine fueron:

| Batch RO | Entrada/RVA | Cierre |
|---|---|---|
|engine-f5d0a05d4d |30049790/049790;30034790/034790 |diagnóstico de uniformidad y ASCII lowercase |
|engine-6526f85d67 |3001ea90/01ea90 |constructor CMesh, incluidas cuentas iniciales |
|engine-ef4bf28e91 |3001d310/01d310 |realloc/install de un stream |
|engine-a8dbb96064 |30014890/014890;3001c9a0/01c9a0 |descriptor de stream e instalación por selector |

Se reutilizó el mismo índice Engine RO de49857619B, CPU2/RAM3GiB, sin concurrencia sobre su handle ni cambios del helperJava16ba11f9caabce20946ed1c62021d97cae0db3e567b408eb9991f52a177d4664. Las cuatro sesiones terminaron/verificaron y se liberaron. No se analizó el stripifier.

El auxiliar301e05f0 no requirió otra consulta de índice: aux-stream-helper.asm conserva GNU objdump Linux de su cuerpo completo,682B en cinco fragmentos .pdata chained. cmesh-preload-invariant.v1.json vuelve a comprobar todas sus instrucciones contra el PE y sus límites, sin asumir que el primer fragmento de58B era la función completa.

## Matriz archivada, local y acumulada de Node

CLoaderCGF301db9a0 lee Node823, conserva nombre, IDs y propiedades, y reordena los doce words de matriz archivada hacia Node runtime+68h. El componente3×3 se copia por bits; las tres traslaciones se multiplican por la constante Engine3027e304, bits3c23d70a. No se aplica esa conversión a toda la matriz ni a los vértices Mesh800 por analogía.

Postprocess301d1b70 resuelve ParentID y calcula la matriz acumulada en Node+98h: parte de la local+68h y compone los padres encontrados. En un Node raíz sin padre, la acumulada es la local convertida. También conserva un indicador de identidad en+164h; que exista ese indicador no significa que sea requisito para el camino simple ni que su valor ordene aplicar el transform a cada blob.

fixed-model-node-profiles.v1.json relee los CGF originales y conserva SHA del Node completo, matriz raw por words, matriz local derivada y propiedades exactas. Las multiplicaciones de traslación se derivaron de f32 con RNE racional; no son capturas de ejecución ni una promesa sobre MXCSR del motor.

## Camino simple: no incorpora otra matriz de Node

CStatObj::LoadFromContentCGF30030d90 cuenta Nodes con CMesh no nulo y tipo ordinario0. En carga primaria fresca, si hay una sola malla ordinaria, no hay marcadores especiales $joint/$cutdown y existe el material común, toma el camino simple, carga sus propiedades y resetea el contador de subobjetos. No consulta la identidad de la matriz como condición de esa decisión.

El camino simple elige la rama compilada cuando ContentCGF+242h está activo y la configuración Engine global+66ch no la ha forzado a noCompiled. Selecciona el Node y llama30047f40. Node+98h se entrega sólo a30049790 para comprobar uniformidad: compara las diferencias de longitudes cuadradas de columnas con epsilon. No escribe la matriz ni la geometría. Si falla,30047f40 calcula longitudes para un diagnóstico y continúa; no normaliza ni aplica la matriz.

Después30047f40:

1. Recorre los cuatro vectores físicos Node+128h/+130h/+138h/+140h.
2. Fabrica los bytes de material externo desde subsets y prepara CMemStream del blob.
3. Pasa blob, CMesh.vertices con stride12, CMesh.indices con stride2 y materiales por triángulo a IGeomManager+80h/LoadGeometry.
4. Registra cada descriptor resultante mediante300400d0 con grupo1000h+i y nombre de Node.

Ninguna de esas llamadas recibe Node+68h o Node+98h como transform geométrico. La misma firma se usa para blobs embedded y externos. LoadPhysicsDataChunk301d1fd0 había copiado el payload del chunk físico, sin multiplicar sus bytes por la matriz de Node.

300400d0 instala el descriptor y su mapping de materiales; no incorpora una matriz de Node. El callback geometry+128h recibe el owner y tag0. Para CBoxGeom351ef8a8, el slot apunta a350376f0; para CTriMesh351f31c8, a350fe2d0. Se comprobaron sus bytes originales: la rama tag0 guarda el owner en geometry+20h y el tag en+28h y retorna, sin modificar posiciones, base o scale geométricos. Physics no requirió consultas Ghidra para ese cierre acotado.

La conclusión portable es **no extra Node matrix en este camino simple compilado**. El stream ya aporta las coordenadas que ese camino registra como geometría del CStatObj. No se afirma si el recurso se produjo por bake de una herramienta, si sus coordenadas coinciden con otra versión visual, ni que la matriz pueda eliminarse de provenance.

## Shield: CMesh externo antes de LoadGeometry

Era insuficiente observar que los helpers copian XYZ e índices:30030d90 llama SetFromMesh30030500 antes de30047f40 y SetFromMesh puede reprocesar CMesh. Se cerró esa dependencia concreta.

- Constructor3001ea90 inicia QWORD[CMesh+88h] en0: tanto la cuenta legacy de caras+88h como la cuenta de vértices+8ch empiezan en cero.
-3001d310 reserva/reutiliza un buffer y delega la instalación a3001c9a0;30014890 obtiene puntero y tamaño de elemento sin modificar CMesh.
- El setter sólo escribe la cuenta legacy+88h para selector3. Selector0/1 actualiza la cuenta de vértices, selector4 la de UV y selector7 la de índices.
- El camino Mesh800301d3a30 usa selectores0/2/4/5/6/7/8/9/b/d, sin selector3. Los helpers301e0090 y301e0340 conservan el selector del caller y copian XYZ12/índices2; el auxiliar301e05f0 conserva también su selector original para los streams8B. Las otras instalaciones directas tampoco usan3.
- Por tanto, en esa carga fresca exitosa, la cuenta legacy+88h permanece0. SetFromMesh omite el bloque de stripificación condicionado por+88h>0.
- La otra vía de reproc301f6100 requiere global+66ch distinto de0. El mismo perfil compilado requiere+66ch=0; si cambia, se abandona este perfil.

SetFromMesh sí deriva datos de render/materiales y puede registrar recursos; no se presenta como función pura. El cierre probado aquí es que, con esas condiciones, omite específicamente stripificación y301f6100. Después consulta virtual+178h del receptor global302fa880; si su resultado no es2, otro argumento selecciona3002fc40(CMesh) o la creación mediante global302fa888 virtual+638h y la llamada virtual+60h del receptor devuelto con CMesh. La identidad ABI de esos receptores y sus efectos sobre CMesh quedan pendientes; no se deduce su inocuidad de un nombre genérico de renderer. Sus cuerpos/selección no están cerrados en este dossier: no se afirma que toda la etapa preserve XYZ/índices externos antes de LoadGeometry. No se ejecutó ni se supuso inocuo el stripifier. Fallos de reserva, datos dañados, stream compartido mutado o carga no fresca no se convierten en éxito.

La proyección CMesh externa de Data puede consumirse como geometría archivada con provenance propia y NodeEligibilityUnknown. No hay evidencia en el consumidor compilado para multiplicar otra vez la pequeña matriz de Node; tampoco se declara equivalencia de los arrays archivados con un estado runtime posterior a los consumers de render pendientes. El importador externo y sus verificaciones siguen siendo una unidad separada; este documento no amplía por sí mismo un catálogo ni un reader.

## Propiedades: caso exacto de su_light_a

El único Node de su_light_a contiene los22 bytes ASCII LastPose = undefined seguidos de CRLF. El loader los conserva y el camino simple los copia a las propiedades del CStatObj fresco.30034790 convierte ASCIIA..Z a minúsculas, por lo que el parser posterior recibe lastpose = undefined.

3002ff60 recorre las líneas, separa '=', recorta espacios/tabs y reconoce en líneas de asignación sólo mass y density; las líneas sin '=' tienen otra whitelist explícita de flags. lastpose no coincide con ninguna asignación reconocida. No se llama atof para undefined ni se modifican flags, geometría o pose por esa línea. El escaneo posterior de deformable tampoco coincide con esos bytes.

Este cierre no autoriza ignorar propiedades arbitrarias. Deben preservarse los22 bytes originales, incluyendo mayúsculas y CRLF, junto con su span/SHA. Una implementación inicial puede aceptar sólo vacío o exactamente esta propiedad de efecto demostrado. Las variantes que contengan mass, density, deformable o flags reconocidos requieren su propio perfil y no heredan esta conclusión.

## Perfiles de los modelos concretos

| Modelo | Datos originales y referencias | Resultado proyectable |
|---|---|---|
|su_light_a |CGFSHA87ea88e2754cd722dfdf5f2e24694b376c7ecd923a49eed1a52eec3a3890e080;4refs;Node19/Parent−1/Mesh18;diagonal3f999999, props22B;slot0→chunk17 |compiled embedded CTriMesh12triángulos,blobSHA9b14cdb141068a9ae7680714a8b6cbbb3eac68a63737a9dfa4eb55a80ec8aeb4;sin matrizNode extra |
|test_magma |CGFSHA86276b490f1ca857aba3309d3d12a8162d62eda87ce7121bfd97a5b39a388401;1ref;Node14/Parent−1/Mesh13;Yrawc04fab6f;propsvacío;4slotIDs0 |NoGeometryProducedUnderProfile en carga simple fresca; matriz raw y traslación convertida conservadas |
|shield_31_1 |CGFSHA394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47;1ref;Node16/Parent−1/Mesh15;dos componentes pequeños fuera de identidad;propsvacío |el consumidor compilado no recibe matriz; arrays CMesh archivados/reader y consumers runtime de render siguen separados |
|illuminator01 |4refs;dos Nodes;raíz19 y proxy28/Parent19,propbox,traslaciónZrawc0322000;Box204B en slot0 del hijo |sigue fuera del perfil single-root; no aplanar la caja al frame raíz |

En test_magma, los subsets archivados seleccionan0 índices para cada grupo generador1000h/1001h/1002h, dato conservado en el perfil. La afirmación de ausencia se limita al perfil de carga/registro demostrado; no se anuncia NoCollision global, ausencia perpetua ni un miss World.

En illuminator01, el nombre proxy no coincide con los marcadores especiales PhysicsProxy/$collision/$physics_proxy ni empieza por '$'. Los dos Nodes ordinarios con malla alcanzan el camino de subobjetos.30030d90 copia sus matrices local y acumulada a registros de subobjeto; el consumidor compuesto+250h aplica transforms de hijos. Es una dependencia distinta del camino simple: faltan un binder compuesto explícito, política de partes y recorrido con provenance de ese hijo. El hecho de que el blob Box204 sea legible no resuelve esa composición.

## Propuesta implementable, sin cambio de formato V1

Proponer un perfil portable nuevo, por ejemplo compiled-simple-root-node-v1, separado del binder canónico V1 de identidad. Ese tag pertenece al laboratorio, no es un enum nativo.

La observación/binding debe conservar ownerCGF/SHA, Node/Mesh/material chunks y sus spans/IDs, ParentID, nombre raw64, los12 words de matriz raw, span/longitud/SHA de propiedades y los cuatro vínculos de slots. El inspector propuesto puede devolver esos metadatos por valor: nombre raw64, matriz[12]words, propiedades raw[22]bytes con longitud, slots[4]IDs, spans y SHA/header del CGF fuente. No necesita retener el CGF ni su buffer completo, replicar geometría o mantener un array de matrices por instancia.

Sus condiciones iniciales serían: un Node raíz sin padre, una malla ordinaria Mesh800, material común válido, carga primaria fresca exitosa, rama compiled con+66ch=0, sin marcadores especiales/LOD/cache mutada y propiedades vacías o la línea LastPose exacta. La matriz ya no debe exigirse identidad sólo como precaución heredada de V1. Para los casos archivados conocidos, conservar una política explícita NoExtraNodeTransformInSimpleCompiled y los inputs que la justifican; la identidad de NativeEligibility sigue desconocida.

La geometría embedded usa el stream ya verificado; la externa exige el owner de CMesh y sus spans/index/materiales verificados por la unidad ExternalMesh. El frame de instancia se deriva del brush mediante BrushPose/PhysicalFrame sin multiplicar Node1.2 o epsilon otra vez. NoGeometry es un estado explícito separado, sin partframe ni triángulos fabricados. Los Nodes compuestos quedan rechazados o pendientes.

Con esos tres perfiles nuevos aceptados e integrados en el futuro, la proyección del caso observado pasaría de84 referencias geométricas a89, y de22 ausencias condicionadas a23, dejando4 referencias compuestas pendientes. Es una cuenta propuesta, no estado del código actual ni aceptación runtime. El importador/consulta geométrica de shield puede publicarse antes con NodeEligibilityUnknown; no necesita falsificar un binder V1 o un collider.

Corrección de revisión: history/revision-1-pre-review conserva el Doc/manifiesto anteriores, cuya frase sobre preservación de todos los XYZ/índices antes de LoadGeometry era demasiado amplia. La revisión2 limita esa afirmación a los dos reprocesamientos comprobados y enumera los consumers de render pendientes. No se añadieron consultas ni cambió Go por esta precisión.

Permanecen separados la admisión/configuración nativa, entidades/partes finales, flags, mappings/material surfaces, máscaras/selección/reducción World y todo gameplay. Ningún contrato nuevo permite aplicar dos veces el scale de entidad, normalizar una base o inferir pose desde bounds visuales.

API propuesta para una implementación posterior: InspectCGFCompiledSimpleNode(*CGF) devuelve evidencia por valor y error. Sólo valida estructura/refs, nombre común terminado enNUL, Node823/Mesh800/material800, ParentID<=0, childcount0, matriz raw finita y propiedades vacías o ASCII-casefold exactamente lastpose = undefined conCRLF. La finitud/restricción de propiedades son gates del perfil portable, no rechazos universales del motor. LOD/path, cvar66ch, carga fresca/material runtime no pueden observarse desde este inspector; deben permanecer como precondiciones externas y NativeEligibilityUnknown. No publica NoGeometry, PhysicalBlob ni consultas y no modifica binders/catálogos V1/V2.
