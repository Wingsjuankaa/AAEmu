# Admisión mínima de brushes y consulta offline — v1

Puede derivarse por demanda un frame numérico para los13 modelos geométricos del perfil primario simple con Node identidad y consultar explícitamente sus84 referencias archivadas. Ese plan no necesita fabricar una entidad física ni simular toda la máquina de SetParams. Debe conservar sus condiciones y su cobertura incompleta: una geometría disponible y un frame numérico no prueban que el motor admitió una entidad o que una consulta World la seleccionaría.

Este cierre sólo investiga contratos. El helper numérico de materialización Box/Ray se documenta por separado en framed-box-ray-ieee-lab.v1.md. No se cambian lectores, escena, runtime ni contratos anteriores. Inicio clock03:11:45UTC del2026-12-07; fuentes/bytes y cierre en artifacts/zonego/native-navigation/brush-physical-admission/validation.json. Las lecturas y cálculos se realizaron en Linux Docker; cero ejecución de DLL.

## Autoridad y mínimo geométrico

Engine: cry3dengine_dedicate.dll x64,3164672B, base30000000, SHA5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf.
Physics: cryphysics_dedicate.dll x64,2192384B, base35000000, SHAb558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20. VA y grupos/flags se expresan en hexadecimal; RVA=VA−base. admission-contract-pe.v1.json vuelve a comprobar los exports usados contra ambos PE y registra SHA/RVA.

El perfil archivado exige un único Node823/Mesh800, ParentID−1, matriz local identidad y vínculo explícito Node→slot→chunk→stream. Los cuatro slots producen grupos1000+i; el subset/geometry no se elige por bbox o por el material raíz visual. En este inventario cada modelo soportado tiene sólo slot0 presente, grupo1000. La identidad Node permite no aplicar otro transform de Node al candidato de este perfil; no demuestra nada sobre perfiles compuestos.

El inventario sellado del pack30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0 contiene10 modelos CTriMesh con55 referencias y3 modelos CBoxGeom con29: proxy_box7, arena_chain_a12 y sal_proxybox10. Son84 referencias de13 modelos. Son correctos55/29; un recuento preliminar9/4 de modelos comunicado en chat era erróneo y no se usa como evidencia. scene-geometry-inventory.v1.json reproduce la unión exacta con escenas/catalogue SHA.

La ampliación del catálogo aceptada en46 identifica además seis modelos existentes con22 referencias sin geometría producida bajo su perfil de carga primaria simple fresca. Las otras10 referencias siguen fuera del binder soportado. Ni22 ausencias condicionadas ni10 pendientes se convierten en miss geométrico universal. Una consulta bounded puede devolver candidatos/hits y cobertura incompleta por separado.

## Condiciones adicionales de Engine

| Función/entrada | Hecho cerrado | Dato adicional para afirmar admisión nativa |
|---|---|---|
|LoadBrush3021e840, RVA21e840 |consulta302462d0 con selector de tres bits del body y global302fa8d0+2d4 |resultado efectivo del selector/configuración runtime |
|Physicalize30111970, RVA111970 |modelo, longitudes de columnas, presencia física y count de subobjetos gobiernan la rama |estado fresco/cache, presencia/count reales y configuración |
|CStatObj30025950, RVA025950 |virtual+1e0 devuelve boolean de presencia en sus primeros cuatro registros |no sustituirlo por un puntero o por existencia del CGF |
|CStatObj3002c5b0, RVA02c5b0 |virtual+70 resuelve un puntero físico por ordinal o grupo |registro físico realmente cargado y no nulo |
|CStatObj3002f9a0, RVA02f9a0 |virtual+1f8 devuelve count de subobjetos |count0 del perfil fresco; compuestos quedan separados |
|CStatObj300442f0, RVA0442f0 |virtual+250 añade geometría de hijos con sus transformaciones |binding/partes compuestas y lifecycle fuera del perfil simple |
|CPhysicalEntity350741c0, RVA0741c0 |valida pose sin normalizar; efecto de fallo depende world+138 |valor real de esa configuración y retornos de actualización |

En Physicalize, sea M el modelo no nulo, G la prueba de longitudes de columnas, P el boolean del virtual+1e0 con recursive0 y N el count+1f8. La rama requiere M y ((G y P) o (no P y N>0)). Si N>0 puede entrar al camino compuesto; no se fuerza esa posibilidad a través del binder de Node identidad. El guard de columnas y la posterior extracción de scale por fila0 son operaciones distintas, ya portadas/documentadas en BrushPose. Un candidato numérico sigue pudiendo calcularse si G es false; ese cálculo no convierte G en true.

Después se necesita un PhysicalWorld no nulo. CBrush+68 empiezaNULL en su constructor301109b0. El camino crea o reutiliza una entidad, realiza Action, AddGeometry y SetParams, y no comprueba todos sus retornos. La creación usa un literal1; eso no prueba por sí solo una clase de selección World ni una máscara de queries. Una actualización puede estar condicionada o encolada. El archivo archivado no demuestra el estado final de una entidad viva.

La selección compiled/noCompiled depende también de la configuración Engine+66ch. El perfil de datos presupone carga primaria fresca exitosa, sin sustitución de material, cache previamente mutada, fallos/defaultCGF, LOD/streaming ni modificaciones posteriores. Esas son precondiciones visibles, no valores runtime inventados.

## Partes, flags y materiales que deben permanecer explícitos

El bucle simple de30111970 busca geometrías no nulas en grupos1000,1001 y1002. Una presencia boolean verdadera también podría provenir de otro registro de los cuatro examinados; no garantiza que ese bucle añada una parte. Nuestro inventario soportado sí conserva slot0/grupo1000 concreto.

Los parámetros iniciales demostrados del bucle llevan posición0, quaternionXYZ0/W1 y scale1. CPhysicalEntity35055ff0 incorpora el scale de entidad en posición/scale de parte. El frame posterior351ac640 compone entity+part; no debe aplicarse EntityScale otra vez. Los helpers Frame y BrushPose modelan valores explícitos, sin publicar una identidad de entidad o partID nativa.

Para grupo1000, el word bruto de flags empieza18fff o10fff cuando hay geometría1001, puede sustituirse por40 según campos del brush/model y puede recibir OR0xa según el brush. Los grupos1001/1002 usan8000/4000. AddGeometry aplica también una máscara al almacenarlo. No se asignan nombres de enums externos a esos bits.

El estado final de flags no se deduce sólo de ese valor inicial. El camino material3010f9e0 envía SetParams tipo6; la rama bulk de3506ef20 puede aplicar (flags&AND)|OR a las partes seleccionadas, y actualizar los flags secundarios. También copia una tabla de materiales/surfaces cuando se suministra, en lugar de retener el temporal del caller. Por tanto flags por parte, flags secundarios, mapping y su count requieren una proyección demostrada completa o inputs explícitos de laboratorio; no basta un flag del CGF o el byte de material del triángulo.

El descriptor geométrico proporciona defaults y su tabla; el brush puede proporcionar una sustitución de material. Material bytes por triángulo, mapping por parte y surface flags runtime son niveles distintos. No se deben fabricar IDs de surface a partir del rawbyte o tratar la ausencia de mapping como surface0. Este cierre mínimo no abre todas las variantes de SetParams ni crea un catálogo de surfaces runtime.

El consumidor de World del ray usa predicados diferentes del filtro de primitives. Para AI ray flags2000fh, el consumidor resuelve requireAll2 y requireAnyfdffh y exige ambos contra los flags actuales de parte. No se reutiliza2000fh con esa semántica para PrimitiveWorldIntersection: allí los dos argumentos son explícitos y distintos. Entity mask, estado de clase, foreign/skip, broadphase y reducción/material flags de World siguen fuera de esta consulta offline.

## Receta portable acotada

1. Mantener catálogo inmutable compartido, referencia/Node/slot/provenance y CellXY explícitos.
2. Derivar por demanda la matriz con traslación de celda aplicada una sola vez, BrushPose y PhysicalFrame. Informar G, diagnósticos de scale y errores finitos por separado de NativeEligibilityUnknown.
3. Seleccionar candidatos por un filtro offline explícito, con límite de instancias/triángulos y stop/cobertura incompleta visibles. Su orden es política declarada, no orden World supuesto.
4. Para CTriMesh usar índices remapeados del reader y normal derivada por demanda; para CBoxGeom usar su Box64 físico y materialización world de3513b580. Nunca fabricar una caja desde bounds visuales.
5. Devolver hits geométricos, source model/slot/triángulo o caja, errores y cobertura. No convertir un stop, variante no soportada o ausencia condicional en una respuesta World negativa.

El camino Box ya está cerrado hasta las primitivas que consume la hoja: orientación0 copia Bframe transpuesta; orientación no cero multiplica BoxBasis×Bframe transpuesta; centro y semiejes se escalan en el orden f32 original. CRay+180 conserva su materialización con frame identidad. No se usa inverseRay→local por analogía ni se reproyecta otra vez el contacto world. La implementación numérica separada no porta pretests/TLS ni el reductor de contactos del override completo.

Esta receta permite trabajar con las84 referencias geométricas del caso observado conservando22 ausencias condicionadas y10 pendientes. Para anunciar un collider/consulta nativa aún faltan la admisión/configuración efectiva, partes/flags/material mappings finales y masks/selección/reducción World. Esas dependencias no impiden un laboratorio offline explícito y acotado.
