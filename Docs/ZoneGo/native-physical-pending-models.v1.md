# Cuatro modelos y diez referencias pendientes de donor406

El reporte V2 conserva181 registros:84 brushes con geometría archivada,22 bajo `NoGeometryInInitialSimpleLoadProfile`,10 pendientes y65 decals. Los pendientes corresponden exactamente a los cuatro modelos siguientes; **los archivos no están ausentes del corpus**. Ya estaban entre los20 CGF extraídos anteriormente. No se hizo ninguna extracción nueva del paquete ni se modificó Go, catálogo, escena o runtime.

| Índice StatObj | Modelo | Brushes | Primer gate portable | Bloqueo adicional observado |
|---:|---|---:|---|---|
|4 |game/objects/effects/test_magma.cgf |1 |matriz Node no identidad |sin streams; selectorFFFFFFFF, candidato condicionado de ausencia |
|18 |game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf |4 |dos Node |padre/hijo, propiedades `box`, transformación y selección compuesta |
|19 |game/objects/item/shield/shield_31_1/shield_31_1.cgf |1 |matriz Node no identidad |CTriMesh requiere triángulos/streams externos CMesh |
|20 |game/objects/env/02_harihara/04_su/su_light_a.cgf |4 |Node con propiedades |escala Node no identidad; blob CAABB sí admitido por el reader actual |

Dossier: `E:/AAEmu/rama_10/artifacts/zonego/native-navigation/physical-pending-models`. `existing-inventory-selection.v1.json` vincula las cuatro claves exactas del reporte V2 con el inventario anterior, que mostraba sólo el primer rechazo del binder. `pending-assets-observation.v1.json` vuelve a leer los originales, preserva Node/Mesh/material/subsets/matrices/slots y las diez filas de colocación que los referencian.

## Procedencia y alcance de lectura

Los cuatro CGF suman111041B. Se verificaron tamaño, SHA-256 y MD5 contra `physical-scene/run-20261207T011341Z/extraction-manifest.json`, SHA `1faa0434df5dc100115dfcd49096cfe7b12f18431afea3974d81a90047174fda`. No se volvió a leer ni hashear el paquete de68.963.258.880B. Sus offsets originales siguen siendo procedencia del manifest anterior, no nuevas lecturas del paquete.

| Modelo | Bytes | SHA-256 CGF |
|---|---:|---|
|test_magma |8840 |86276b490f1ca857aba3309d3d12a8162d62eda87ce7121bfd97a5b39a388401 |
|illuminator01 |38397 |639fc9ddb336263df7dedf52633f331a53a01caa0b06d60300cba1079e176e02 |
|shield_31_1 |10508 |394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47 |
|su_light_a |53296 |87ea88e2754cd722dfdf5f2e24694b376c7ecd923a49eed1a52eec3a3890e080 |

Se derivaron sólo tres subspans físicos desde esos CGF existentes:204B,4204B y10585B, total14993B. Cada fragmento conserva SHA, CGF SHA/Node ID/chunk ID, header40 y offset fuente/offset original de paquete. No son nuevos CGF ni una copia de cliente/runtime. Los cuatro formatos de contenedor se decodificaron por su versión744/745, sin asumir el mismo stride para ambos.

## test_magma: no reducir su traslación a identidad

CGF745, un Node823 ID14, Mesh800 ID13 y material4. El Node tiene propiedades vacías y ParentID−1. Su matriz archivada difiere de identidad sólo en Ty: bits `c04fab6f`, f32−3.2448384761810303. El loader301db9a0 multiplica únicamente las traslaciones Node por el factor f32 `3c23d70a`; el dossier preserva también esa proyección por bits, separada de la colocación CBrush.

Los cuatro slots Mesh son0 y no existe CCCC0018. Su único subset proyecta selectorFFFFFFFF desde material directo; por los consumidores cerrados no selecciona índices para1000h/1001h/1002h ni1100h. Por tanto el primer gate de matriz ocultaba un caso de **ausencia de streams y ausencia de selección en el generador archivado**, no un blob físico desconocido.

El perfil V2 aceptado exige matriz Node identidad y sigue rechazándolo. Una extensión explícita podría conservar esta traslación y probar que no cambia la ausencia de registro en la carga simple fresca; no debe redondearla a cero ni transformar ese dato en `NoCollision` global. Esta investigación no añadió esa extensión ni incrementó el contador de ausencia.

## illuminator01: geometría del hijo, no primer chunk

CGF744 con dos Node823:

- Node19 `illuminator01`, ParentID−1, Mesh18:650 vértices/1377 índices visuales, slots0,0,0,0 y matriz identidad.
- Node28 `proxy`, ParentID19, Mesh27:counts visuales0/0, slot0→chunk26, propiedades raw `box` de3B. Su matriz tiene Tz bits `c0322000` (−2.783203125 archivado), sujeto al factor de traslación Node.

El nombre genérico `proxy` no coincide con los marcadores nativos PhysicsProxy/$collision/$physics_proxy ni empieza por `$`; no se infiere un Node de clase especial sólo de esa palabra. Los dos Mesh referencian subsets cuyos selectores proyectados sonFFFFFFFF,FFFFFFFF y00000100h. Este último **no** se renombra1000h ni se usa como surface ID. La selección física compilada sigue siendo otra capa.

El hijo referencia un CCCC0018/800 de244B con dataSize204; blob SHA `b584c1d4594da4b23dc2f3138057203297dbb1a24ebc2bdeb62544c41e65de0c`. El reader físico congelado lo acepta como CBoxGeom/CSingleBoxTree, EOF204/204, dos Box64 idénticos y word final1. La geometría no pertenece al Node raíz vacío y no se puede elegir como “primer chunk físico” sin conservar el enlace hijo/padre.

Falta una política portable explícita de binding compuesto que siga las ramas de30030d90 y300442f0: asignación de subobjetos/IDs, propiedades, matrices locales/globales y elección del hijo/slot. 301d1b70 ya prueba resolución por ParentID y composición f32 de ancestros, no por posición de tabla. Aceptar el blob aislado no cierra esa composición ni autoriza un collider vivo para las cuatro referencias.

## shield_31_1: el gate de matriz ocultaba streams externos

CGF745, un Node823 ID16, Mesh800 ID15, material4 y propiedades vacías. Dos componentes de la matriz son `b43bbd2e` y `343bbd2e`, valores−/+1.7484555314695172e−7 en XY/YX. Se conservan exactamente: no se convierten a cero por proximidad a identidad.

Slot0 referencia chunk14, header40/dataSize4204 y blob SHA `83f13c9b14bd669a75b4f41c8a24a425505e3a416a1a74a2a4cce3291c2e27b2`. Es CTriMesh, flags20h,73 vértices declarados y74 triángulos. **Selector externo=1 en byte235.** El reader portable vigente lo rechaza correctamente con `external triangle streams`; el primer rechazo del binder no mostraba este segundo requisito.

`shield-external-framing.v1.json` aplica sólo el contrato de lectura nativo ya cerrado en351d83b0/35192510:

| Offset decimal | Lectura |
|---:|---|
|88 |hasVertexMap=1 |
|89 |73u16 de vertexMap,146B; no es identidad |
|235 |selector externo1 |
|236 |74u16 de triangleMap,148B; valores0..73 |
|384 |16B opacos |
|400 |modo0 |
|404 |cuatro pares de words,32B |
|436 |treeKind0, COBBTree |
|440 |nodeCount52 |
|444 |52 nodos de72B |
|4188 |trailer16B; EOF4204 |

El framing cierra el blob y los dominios de los mapas contra los counts archivados, pero no fabrica los buffers externos. El native Load toma triángulos de CMesh mediante triangleMap, copia sus materiales externos y luego aplica vertexMap a los índices; el mapa no identidad no puede descartarse. La malla CMesh archivada tiene73 vértices y222 índices. El material/subset proyecta selector1000h; no equivale por ello a un surface ID físico.

Se preservaron los headers raw de DataStream800, sin afirmar que su semántica visual esté portada. Los candidatos observados son chunk9 (words raw tipo0,count73,elementBytes12) y chunk12 (tipo5,count222,elementBytes2). El consumidor Mesh301d3a30 ya exportado llama301e0090 con selector0 y destino CMesh+18, y301e0340 con selector5 y destino CMesh+10. El validador/locator301ce660 y esos helpers son dependencias concretas para cerrar una importación externa bounded: tamaños/stride, byte order, conversiones, índices y bytes de material deben probarse antes de habilitarla. No se asumió que la malla visual completa fuera automáticamente el collider.

## su_light_a: blob soportado, Node todavía fuera de perfil

CGF745, Node823 ID19 y Mesh800 ID18, material5. El Node tiene242B:220B de base más los22B exactos de `LastPose = undefined\r\n`. Sus tres diagonales son bits `3f999999` (f32 1.1999999284744263), no identidad. Los cuatro slots son17,0,0,0.

El blob de10585B, SHA `9b14cdb141068a9ae7680714a8b6cbbb3eac68a63737a9dfa4eb55a80ec8aeb4`, pasa el reader congelado: CTriMesh flags40h, vertexMap presente, selector externo0,725 vértices archivados,12 triángulos y CAABBTree raw tag−1 con10 nodos. El lector cierra EOF y preserva los arrays archivados; no los presenta como los arrays finales compactados del motor.

El CMesh visual declara701 vértices/1368 índices y sus dos subsets proyectanFFFFFFFF. Eso no elimina un stream compilado presente: el camino compilado consume el blob; la selección del generador no compilado es distinta y depende de configuración/estado. No se deduce `NoGeometry` a partir de los selectores mientras exista ese slot.

El bloqueo portable es la propiedad no vacía y la escala Node. Deben cerrarse la aplicación de esa matriz en el camino simple y el tratamiento de la propiedad por sus consumidores; no se declara que cualquier propiedad sea inocua por parecer una anotación del exportador. No hay necesidad de añadir otro decoder de forma para este blob ya admitido.

## Validación y siguientes unidades

`inspect-pending-assets.py` corrió en Python Linux Docker, RAM256MiB, con originales RO. El inspector `zonephysical` se reutilizó del dossier flags40, SHA `bb67492c148016c69bc3b3099b6c7a3fe83de7efb1dd2230f405b981c312236a`, ligado a su manifest aceptado. Tres procesos Linux con UID/GID65532:65532, CPU1/RAM256MiB: dos entradas admitidas y el rechazo externo esperado con stdout vacío. No se compiló ni modificó ningún Go.

Los exports existentes de301d3a30 y301d1b70 se conservaron por referencia y pseudo legible en el dossier. El contrato [native-cgf-physics-binding.v1.md](native-cgf-physics-binding.v1.md) ya fija el factor de traslación Node, padres y composición; [native-statobj-physical-getters.v1.md](native-statobj-physical-getters.v1.md) separa presencia booleana, punteros y compound. El [lector físico nativo](native-physical-geometry-reader.v1.md) cierra la rama externa y advierte sus alias/ownership; faltan los inputs CMesh para una proyección completa de shield.

Un avance revisable debe tratar por separado: ausencia con Node trasladado (test_magma), Node simple con propiedades/escala y blob ya soportado (su_light_a), binding compuesto del hijo con Box (illuminator01), y streams externos más matriz no identidad (shield). Cada extensión necesita perfil/contrato explícitos y negativos; V1/V2 actuales no se aflojaron en esta entrega.

Los diez pendientes permanecen visibles. No se produjo una escena física real, se descartaron referencias, ni se afirmó ausencia global de colisión, equivalencia de queries, ahorro de RAM de Zone o selección runtime de esos cuerpos físicos. No hubo nuevas consultas Ghidra ni uso de índices; los otros agentes conservaron sus leases.
