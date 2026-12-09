# CStatObj: presencia, punteros físicos y camino compuesto

Para los seis CGF del [inventario sin streams](physical-model-absent-streams.v1.md), puede representarse explícitamente **ausencia de geometría producida en el perfil de carga primaria simple y fresca**. Son seis modelos existentes, no referencias inexistentes: corresponden a22 brushes. No se afirma `NoCollision` global, ausencia perpetua de entidades ni equivalencia con un estado vivo de Zone. No cambió Go, catálogo, escena, readiness ni cobertura geométrica publicada.

La conclusión requiere una carga primaria exitosa en un CStatObj recién construido, el material/subsets archivado conservado, y el CBrush inicial recién construido. Excluye caché previamente mutada, sustitución externa de material, fallos que seleccionen el CGF por defecto, LOD/streaming posteriores, subobjetos o geometrías añadidos por otros callers y lifecycle dinámico. Esta restricción queda en cada registro proyectado; no se transforma en un enum nativo supuesto.

Evidencia: `E:/AAEmu/rama_10/artifacts/zonego/native-navigation/statobj-physical-getters`. Se reutilizaron exports e índice Engine RO; las consultas nuevas fueron sólo las13 funciones identificadas por slots o dependencias directas, sin importar módulos ni editar Java. Physics no requirió consultas. Ninguna DLL se ejecutó.

## Autoridad y vtable correcta

`cry3dengine_dedicate.dll`,3164672 bytes, base30000000, SHA-256 `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`. El RTTI es **`.?AUCStatObj@@`**, no la variante AV. TypeDescriptor302d46f8, COL primario302a0310 con offset de objeto0, vtable3027ee78. Existe un COL secundario con offset30h; sus slots no se confundieron con la interfaz primaria. El constructor30028a40 escribe la vtable primaria mediante LEA30028a69.

| Virtual primario | Slot VA | Destino | Resultado/función |
|---|---|---|---|
|+60h |3027eed8 |3002f8e0 |puntero en objeto+40h, MOV/RET |
|+70h |3027eee8 |3002f8d0→3002c5b0 |puntero físico registrado, por ordinal o grupo |
|+1e0h |3027f058 |30025950 |byte boolean de presencia; no puntero |
|+1f8h |3027f070 |3002f9a0 |count de subobjetos |
|+250h |3027f0c8 |300442f0 |incorporación física de subobjetos a una entidad |

`statobj-frontier-pe.v1.json` conserva RTTI/COL y bytes de slots. `getter-closures-pe.v1.json` vuelve a contrastar20 funciones, constantes y strings con el PE; conserva fragmentos .pdata, hojas sin unwind y los rangos exactos observados. El thunk+70 suma148h al receptor y salta al buscador; no es una fábrica de geometría.

## ABI de presencia frente a recuperación de punteros

30025950 lee el vector nativo `[obj+148h,obj+150h)`, registros de16B: puntero en+0 y group ID int32 en+8. Su retorno comprueba si alguno de los **primeros cuatro punteros por posición** es no nulo; no se sustituye por una búsqueda de cuatro IDs determinados ni por una afirmación sobre entradas posteriores.

La ABI observada es `(obj, recursiveByte, out1000, out1001, outAux228, outPicking188)`. Los outputs opcionales1000h y1001h se OR-ean con la presencia del último registro coincidente, buscando desde el final. outAux228 se OR-ea con `obj+228h!=0`; outPicking188 copia el byte de `obj+188h`. Sólo si el retorno local es falso y recursiveByte es no cero recorre subobjetos strideD8h, puntero hijo+80h, y vuelve a llamar al virtual+1e0 del hijo con recursiveByte=1. No reserva buffers, no llama al manager físico ni construye malla/caja.

**CBrush30111970 llama+1e0 con recursiveByte=0 y outputs nulos. No pasa1000h como argumento de ese virtual.** Después accede por separado al vector registrado para1000h/1001h/1002h antes de AddGeometry. Esa separación corrige la atribución anterior del documento NoStream, cuya revisión editorial conserva el historial.

3002c5b0, alcanzado por+70, devuelve el puntero existente: argumentos menores que1000h se tratan como ordinal firmado, y argumentos desde1000h buscan el último group ID coincidente. Devuelve cero cuando no encuentra el grupo. El código nativo no añade una comprobación inferior para ordinal negativo; este cierre sólo utiliza ordinal0 y grupos1000h/1001h/1002h, y no presenta la ABI como un getter seguro para argumentos arbitrarios. La búsqueda no hace lazy loading, no crea geometría ni elige automáticamente un LOD.

3002f9a0 sólo lee el header de longitud del vector en `obj+260h`, data−4 con máscara3fffffffh. Son cuatro instrucciones/16B y no tiene .pdata; se verificó el rango contiguo hasta RET. El buscador3002c5b0 también es una hoja sin .pdata,38 instrucciones/116B. No se denominó “export incompleto” a la ausencia de unwind de esas hojas.

## Constructor y selección de la carga simple

30028a40 inicializa begin/end/capacity de geometrías en148h/150h/158h a cero. El vector de subobjetos+260h recibe el sentinel compartido, global302e1aa0 inicializado a `&302e1ab0`; su header302e1aac tiene bytes iniciales cero según la imagen PE y su zero fill. Esto prueba el default del constructor, no una lectura de RAM retail. El helper final300281a0 conserva la tabla vacía, pone end=begin cuando hace falta y reinicia flags, render/material y datos auxiliares. Sus llamadas de liberación se distinguen de creación de geometría.

El caller existente30120e40, CObjManager::LoadStatObj, pasa a30032de0 el boolean `strstr(path,"_lod")!=NULL`. LoadCGF transmite ese boolean a30030d90. Las seis rutas archivadas no contienen `_lod`, así que en la carga primaria nueva ese argumento es falso. El camino de caché y la sustitución por CGF por defecto si falla la carga quedan excluidos.

30030d90 cuenta nodos con CMesh y tipo nativo0; un único Node823/Mesh800 ordinario da un candidato. Sin `$joint`/`$cutdown`, y con el argumento anterior falso, toma la rama simple y pone el contador compuesto a0. Después de cargar su malla y ejecutar la selección física, el gate “menos de dos nodos y contador compuesto menor que1” salta la construcción del vector de subobjetos. El sentinel sigue vacío; no hay un hijo implícito añadido sólo porque el CGF tenga una malla visual.

La selección física ya cerrada en el inventario previo se conserva: Mesh800 marca contenido compilado; los cuatro IDs archivados son cero y sus vectores Node permanecen vacíos. El consumidor30047f40 no registra geometrías desde ellos. Aunque la opción runtime fuerce la alternativa no compilada,30049200/300483b0 reciben subsets cuyos once selectores proyectados sonffffffffh: no seleccionan índices para1000h/1001h/1002h ni1100h y no alcanzan CreateMesh. Los materiales raíz no sustituyen al hijo seleccionado; el flag archivado de override es falso.

## Post-load examinado y su alcance

Se siguieron las dependencias concretas posteriores a la selección física:

| Función | Efecto observado relevante |
|---|---|
|30030500 |malla render, bbox, estadísticas y flags de subsets; no escribe la tabla física148h/150h ni llama a su registro |
|3003ea10 |datos auxiliares touch-bending condicionados por Content+270h, reutilizando referencias ya presentes; no llena la tabla de geometrías del modelo |
|3002ff60 |propiedades textuales y flags; puede modificar referencias existentes para `no_hit_refinement`, no fabricarlas. Los seis Node tienen0bytes de propiedades |
|30026360 |elegibilidad de combinación/render a partir de hijos/materiales; su retorno sólo condiciona un flag en el caller. No es una segunda fábrica física demostrada |
|3004f490 |bytes de disponibilidad render/LODs y propagación por relaciones;+60 es MOV del puntero+40/RET |

Estas observaciones cierran la atribución de esos consumidores, no una auditoría transitiva de todos los callbacks de materiales, renderer o LOD. El loader300332f0 se preservó como evidencia separada de carga de LODs y sus objetos; **no se usa para declarar inmutabilidad perpetua de la tabla principal**. La conclusión de ausencia queda limitada a la carga primaria simple y fresca y sus productores físicos conocidos, con los datos archivados. Mutaciones externas, carga asíncrona, configuración o callbacks que cambien esa precondición requieren otra prueba.

## Compound+250 no es un fallback visual por ausencia

300442f0 comienza consultando+1f8, recorre subobjetos mediante+210, y en sus caminos de partes consume geometrías de los modelos hijos mediante+70. Considera tipo de subobjeto0/1, flags y transformaciones; contiene además tratamiento de `$joint`/`$cutdown`, parámetros de masa/densidad y modalidades de otros callers. El cuerpo no autoriza sustituir cualquier CMesh visual por colisión porque el getter de presencia sea falso.

En el caso inicial de CBrush, la llamada compuesta se hace sólo si+1f8 es positivo y pasa una matriz identidad junto con parámetros por defecto. Por tanto, en este perfil con count0 no se ejecuta+250. Incluso una llamada directa con count0 salta sus loops de subobjetos; no se presenta esa función como un no-op universal, pues contiene otras operaciones de parámetros/estado. La semántica completa de todos los modos de compound y sus materiales/joints sigue fuera del perfil portable.

El export nuevo `engine-d65abdf4d1` contiene156 instrucciones/532B del boolean, con cobertura .pdata completa, y2077 instrucciones/10053B del compound. Su .pdata abarca10056B: los tres bytes no exportados sonCC en30046179/300461d3/30046a37, tras llamadas a IAT30273320 en rutas CRT. Se conservaron sus bytes y vecinos; **no se declara cobertura .pdata100% ni se los rebautiza como padding**. No se confundió este caso con el cap parcial del CTriMesh de otra investigación.

## Resultado del caller CBrush inicial

El constructor301109b0 escribe explícitamente `brush+68h=0`; `_LoadBrush`3021e840 crea ese objeto nuevo antes de publicar matriz/modelo y llamar a Physicalize. Con el modelo simple fresco de este perfil, presencia+1e0=false y count+1f8=0: el guard de30111970 no alcanza CreateEntity ni AddGeometry, independientemente de que exista un bbox/malla visual.

La rama negativa llama al virtual brush+208h. La vtable CBrush3028aaa8 lo resuelve a3010eb00: si brush+68h es nulo retorna sin llamar al mundo físico. Si ya hay una referencia, delega al mundo+ C0h y puede cambiar ese campo según retorno; esa rama de estado reutilizado queda fuera de la conclusión fresca y no se usa como prueba global de destrucción/ausencia de colisión.

## Datos y representación futura

`project-initial-simple-load.py` volvió a leer sólo los seis CGF existentes RO y verificó tamaño/SHA/MD5 contra la extracción original. No leyó el paquete ni extrajo archivos nuevos. `initial-simple-load-projection.v1.json` conserva las rutas completas, índices de nombre, Node/Mesh IDs, hashes, condiciones y resultados proyectados:

| Modelo | Brushes | Slots archivados | Subobjetos proyectados | Geometrías registradas proyectadas |
|---|---:|---|---:|---:|
|arena_wall_out |1 |0,0,0,0 |0 |0 |
|arena_flag_c |14 |0,0,0,0 |0 |0 |
|sword_1h_06_1 |2 |0,0,0,0 |0 |0 |
|arena_flag_b |2 |0,0,0,0 |0 |0 |
|arena_flag_a |2 |0,0,0,0 |0 |0 |
|shield_31_2 |1 |0,0,0,0 |0 |0 |

Un futuro registro de catálogo podría conservar la identidad/SHA del modelo y el estado explícito `NoGeometryInInitialSimpleLoadProfile`, con sus razones y precondiciones. Es una etiqueta de perfil propuesta, no un enum nativo. No debe fabricar PhysicalBlob vacío, usar el primer chunk visual ni borrar el modelo de provenance. Debe distinguir modelo resuelto sin geometría de modelo no disponible, formato no admitido y estado runtime desconocido.

Este trabajo no suma22 a cobertura geométrica ni implementa esa representación. No implica que puedan ignorarse esos brushes en toda consulta futura, ni valida World/BVH/collider vivo, readiness o RAM de Zone. Fuentes y documentos anteriores quedaron intactos; la corrección editorial del ABI en el documento NoStream fue realizada y sellada por su autor/coordinador.

## Identidad archivada y apertura del modelo — incremento120

El registro29 de la tabla de nombres de014_014 contiene
`game/objects/env/01_nuia/001_ncom/ndeco_house_warehouse03.cgf `, con espacio
ASCII final. La identidad archivada y la clave usada al abrir el archivo son
campos distintos; no se corrige la primera para ocultar un asset no resuelto.

En Engine r575 SHA256
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`,
LoadStatObj RVA120e40 llega a LoadCGF RVA32de0. XlNormalizePath de xlcommon
SHA256 `d81ba53e5df0dc6b5031d3d423a6a2720288d6ca40be0768aae85e2f30ea4113`,
RVA1b6e0, conserva ese espacio. El Open de ArcheAgeFileSystem en crysystem
SHA256 `960eb685dfcb509fc78fe3dfefc23e4d08f5e5add6c53a31beb8c93ff006c88a`,
RVA5a250, normaliza y llama al helper RVA4aaf0. Éste pasa por el lowercase
RVA52d70 y llama a `MSVCR100!isspace` en RVA4ab48 para retirar caracteres
finales; RVA4ab75 escribe el terminador y el backend recibe el nombre resultante.
El dossier conserva instrucciones, spans PE, vtable/RTTI y hashes, sin ejecutar DLL.

[ResolveAa10ZoneGoModelSources.py](../../Scripts/ResolveAa10ZoneGoModelSources.py)
reproduce sólo el dominio necesario: rutas virtuales normalizadas ASCII imprimible,
lowercase A-Z y eliminación del sufijo0x20. Conserva `key` y `lookup_key`,
verifica SHA/estabilidad del índice y rechaza entradas ambiguas. Controles,
Unicode, separadores o componentes fuera de ese dominio quedan sin calificar;
no se deduce su semántica de locale. Dos identidades pueden resolver al mismo
archivo sin fusionarse. Ni un nombre ausente ni un fallo de carga equivalen a
NoGeometry: el camino negativo original puede devolver el modelo por defecto
del manager+168, cuyo contenido no queda resuelto por este contrato.

El nombre sin espacio existe en el índice original:160904B, offset31458494976,
MD5 `87dbc6ac2d71a3d327439296787a8361`. Las162 identidades requeridas de la
celda resuelven a161 archivos distintos; la pareja con/sin espacio explica la
alias. Seis pruebas Linux verifican alias/identidad, ausencia, límites del dominio,
colecciones defectuosas, SHA y ambigüedad. Resolver archivos no habilita física,
readiness ni la Scene142. Evidencia local:
`artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-120/filename-rule`
y `resolved-model-sources.v1.json` en el mismo incremento.
