# Main_world: censo tras referencias water/road11/13

El censo de framing identifica8.390 registros water/type11 y1.259 road/type13, y completa149 celdas adicionales. Quedan50 celdas parciales. Son registros y puntos archivados, no mallas trianguladas, colliders ni habilitación de agua/camino como suelo. El inventario Vegetation52 permanece intacto.

## Fuentes y método

Se releyeron las1.225 celdas primarias main_world:415.807.123B, CPU2/RAM1GiB DockerLinux/Python pinneado,10,894s, presupuesto512MiB/pase/16MiB por celda. Cada MD5 coincide con el índice y cada SHA con el censo anterior. Paquete Zone retail r575 de68.963.258.880B, metadata yfooter512 SHA60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17 estables. No hubo rehash del paquete entero, extracción object.dat/World/CGF, Go all-world ni rebuild para el censo.

El método V4 reutiliza por SHA el V3 Python y su parser anterior. Añade sólo dos anchos de normal-return demostrados en Engine AA10 SHA5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf:

-11,30223480/_LoadWaterVolume: cuerpo fijo119B ydos streams de triples12B; total123+12×(u32body67h+u32body73h).
-13,30222aa0/_LoadRoadObject: cuerpo fijo63B ystream12B; total67+12×max(i32body27h,0).

El typeword4B queda separado del cuerpo. Count negativo13 conserva su valor raw ycola vacía; no prueba allocation/load exitoso nativo. Se verifican header yspan completo antes de contar, sin asignar un array por punto. Desconocidos6/14 yotros tipos no habilitados detienen exactamente el segmento; no hay búsqueda del siguiente typeword.

La autoridad nativa está en `native-navigation/compiled-placement-type11-frontier/validation.json`; los dos exports originales están SHA-pinned en el método yel sello. La prueba independiente Python→Go aceptada está en `water-road-reference-proof/proof-latest.json`, SHA1d88e81b903c69a58e139c3f16a8ffe3a40e722aa85e223ff683d13451ff493b: dos fuentes117.567B,2.903nodes,51brush+1water+11road,270triples. Todos los campos/header/spans/SHA de cuerpo ycada word de punto coinciden, dos procesos por celda. Esa comparación Go no se extrapola a1.225 celdas.

## Cambios frente a VegetationV3

| Medida | V3 tipos1/2/9 | V4 tipos1/2/9/11/13 |
| --- | ---: | ---: |
| Celdas con framing completo |1.026|1.175|
| Celdas parciales |199|50|
| Nodos |8.967.912|8.967.912|
| Brushes conocidos |242.687|244.241|
| Referencias vegetation |102.708|102.776|
| Decals conocidos |13.853|13.930|
| Referencias water |no interpretadas|8.390|
| Referencias road |no interpretadas|1.259|
| Registros conocidos totales |359.248|370.596|
| Payload todavía opaco |65.985.084B|63.136.090B|
| Claves CGF de brush referenciadas distintas |5.292|5.300|

Water conserva64.948 triples y1.811.346B de registros; road61.224 triples y819.041B. No se expandieron ni transformaron esos126.172 triples en este censo: sólo se validaron sus spans ycontadores. Los2.848.994B recuperados cuadran exactamente conlos bytes de11/13,1.554×132brush,68×68vegetation y77×115decal adicionales. Todos los conteos de las1.026 celdas antes completas permanecen iguales.

Las4.513/1.088 fronteras antiguas de11/13 no eran conteos de instancias. Los8.390/1.259 actuales son mínimos observados, pues pueden existir más registros detrás de6/14. Ocho claves CGF antes nombradas pero no referenciadas pasan a tener un brush conocido cadauna; la lista exacta ycell_rows está en coverage-delta-and-checks.v4.json. No se extrajeron esos modelos ni se atribuyó geometría por nombre.

Hay990 grupos vegetation distintos,19..4146, mismos límites ysin join de NameTable260. Grupo107 sube a8.501 referencias;4146 sigue enseis referencias/unacelda ysin XMLid igual en el diccionario anterior. Eso conserva el gate del productor global; no autoriza un offset o renumeración.

## Frontera restante y selección de ámbito

Sólo aparecen ahora como primeros stops6(238segmentos/42celdas) y14(16/9). Las50celdas parciales incluyen superposición de esos conjuntos. En celdas cuyo único primer-stop es6 quedan62.226.301B opacos detrás de esa barrera; sólo14 deja1.245B. Esos volúmenes NO son tamaños de objetos6/14: pueden contener otros registros posteriores. Cotas upper de celdas mixtas se solapan yno se suman.

Tipo6 es la siguiente prioridad por ese volumen. La fuente mínima exclusiva sigue main/cells/016_019/client/object.dat,277.595B,offsetPak64.883.055.104,SHA01c7a9a11e1f824aeac15f1a7ad1b5b227cdc8a353da613a2e63d17ddc8cad98. Tipo14 tiene muestra025_005,686.174B. Los metadatos completos MD5/SHA yspans de archivo están enel dossier; no se releyeron esas fuentes aparte del censo ni se dedujo su formato.

Las seis celdas de membresía XML candidata179/Solzreed quedan6/6 con framing consumido, frente a2/6:3.859brush,2.234vegetation,8water y65road;0B opacos en ese subconjunto. Esto no da ownership exacto por registro ni IDs nativos. Sigue siendo w_solzreed_3,DBid125, no Hadir. No se rebasa/rescala ninguna coordenada ni se vincula el perfil de terreno local donor a main_world.

## Proofs y límites

La regresión Vegetation52 usó el ELF actual ya construido sin otro build: ambas celdas antiguas004_008/009 produjeron stdout literal yJSON completo byteexactos contra los originales SHA-pinned. Evidencia nueva `vegetation-v52-parity.json`, SHA73b464d59abd5b1818f4e01a060efe59e444f9f041cb576d61c763afc5d06fed; proof principal yScripts aceptados permanecen intactos.

Los checks del censo incluyen7bordes originales, counts variables enormes no contados antes de publicar nada, type2 truncado, count13 negativo/cola0 yparada desconocida sin resync. Los puntos no se reinterpretan como float ni se convierten a World. Framing completo significa consumo según los anchos cerrados; el censo no ejecuta todos los gates de references/materiales del lector Go ni certifica que cada celda pase ese perfil. Dos fuentes reales sí fueron cotejadas por la CLI.

El nuevo dossier `open-world-geometry-inventory/water-road-v4` conserva hashes/MD5 de cada celda, métodos, censo, grupos, reutilización de modelos ychecks. No modificaV3/Doc52/Go. Renderer/cvars, activación, materiales efectivos, grupo→modelo, transforms, triangulación/physicalization, consultas World yNativeEligibility siguen pendientes. No se afirma mapa físico completo, equivalencia runtime ni ahorroRAM/RSS.
