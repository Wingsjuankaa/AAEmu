# Main_world: inventario tras cerrar referencias type2

El censo reconoce **102.708 registros type2 archivados** en main_world y completa113 celdas adicionales. Son referencias CVegetation a grupos globales todavía sin resolver; no son nuevos modelos/colliders ni IDs de las tablas locales260. El censo anterior se conserva intacto. “Vegetation-v3” identifica esta revisión del inventario, no otra versión de object.dat o del catálogo físico.

## Alcance y autoridad

Se leyeron otra vez las1.225 celdas primarias `game/worlds/main_world/cells/NNN_NNN/client/object.dat`:415.807.123B, en orden de offset del índice efectivo existente. Los1.831 object.dat siguen inventariados por metadata previa; este pase no abre otros worlds ni `client/terrain/object.dat`.

Todos los MD5 actuales coinciden con el índice y todos los SHA256 de celdas con el censo previo. Paquete Zone retail r575 de68.963.258.880B, metadata estable y footer512 SHA60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17 estable antes/después. No se rehashó todo el paquete ni se extrajo/copió ningún object.dat/World/CGF.

La autoridad de ancho2 es `native-navigation/compiled-placement-type2-frontier/validation.json`, SHA335b24dc8816a1f5f1c3e9e0c6c9183c373d1533bd9f48a3a306d8bc7f48d0cf: dispatcher y _LoadVegetation prueban4B typeword+64B body, con group signedI16 a raw+37h. El proof independiente Python→Go sobre004_008/009 cotejó225type2/41brush/7.673nodes; no se extrapola ese pase Go a todas las celdas.

El método privado reutiliza por SHA el parser Python anterior a981c03d5aac5df631df67c6ce0c3e30e5e4ac2d7df9d1d42b0febff72fcdc14. Sólo añade ancho68, conteo2 y extracción signedI16; conserva tablas260, preorder33/version2, anchos1=132/9=115, límites depth64/nodes200.000 por celda y parada exacta ante desconocidos. Siete vectores originales de frontera, stops11/13/6/14 y truncado2 se verifican antes del pase. Linux Docker Python pinneado,CPU2/RAM1GiB, límite512MiB/pase/16MiB por archivo; duración10,704s. No hubo Go rebuild ni ejecución Go all-world.

## Resultado medido

| Medida | Antes tipos1/9 | Ahora tipos1/2/9 |
| --- | ---: | ---: |
| Celdas enmarcadas v2 |1.225|1.225|
| Celdas con todos sus registros interpretados |913|1.026|
| Celdas aún parciales |312|199|
| Nodos |8.967.912|8.967.912|
| Brushes conocidos |242.687|242.687|
| Decals conocidos |12.625|13.853|
| Referencias vegetation conocidas |no interpretadas|102.708|
| Registros conocidos totales |255.312|359.248|
| Payload todavía opaco |73.110.448B|65.985.084B|
| Claves CGF de brush referenciadas distintas |5.292|5.292|

Los7.125.364B recuperados cuadran exactamente con102.708×68 más1.228×115. No aparecieron brushes adicionales detrás de type2 en este pase. Todas las913 celdas previamente completas mantienen sus conteos sin cambios. Los102.708 registros son un **mínimo observado**: pueden existir más type2 detrás de los tipos aún opacos. Las77.785 observaciones antiguas contaban segmentos cuyo primer desconocido era2, nunca instancias; no se sustituyen ambos números como si midieran lo mismo.

## Grupos y reutilización

Hay990 valores globalGroupI16 distintos entre19 y4.146, todos positivos en los registros observados; cero referencias0/negativas en este dataset no cambia su tipo signed. El proof sintético separado conserva−32768 y scaleNaN. No se consultan las tablas locales260 para resolver estos grupos.

`global-group-distribution.v3.json` conserva conteo por grupo y bitmap exacto de presencia entre celdas. BitN corresponde a cell_rowN del manifiesto ordenado por offset de paquete, little-endian. Grupo107 tiene8.482 referencias/60celdas;2004 tiene3.459/16;108 tiene3.433/39. Top16/32/128 grupos concentran41.043/54.149/80.708 referencias conocidas. Esto prioriza el cierre del productor de la tabla global; no identifica sus CGF ni demuestra ahorroRAM.

Las seis celdas candidatas de zone_key179/w_solzreed_3/DBid125 pasan de0 a2 completas y aportan2.234 referencias type2 conocidas,3.859brushes y48.418B aún opacos. Es agregación por membresía XML de celda, no ownership exacto por registro. Sigue siendo Solzreed/main, no Hadir. No se resuelve nativeWorld/region/terrain mapping ni se rebasa/rescala ninguna posición.

## Próximas barreras

| Primer tipo aún desconocido | Segmentos detenidos | Celdas donde aparece |
| --- | ---: | ---: |
|11|4.513|172|
|13|1.088|66|
|6|238|42|
|14|16|9|

Tipo13 añade44 fronteras visibles tras consumir type2; los otros conteos permanecen. Son primeros stops, no conteos totales de entidades de esos tipos. La prioridad11 tiene la mayor presencia entre celdas/segmentos; tipo6 merece atención paralela por volumen opaco: celdas con sólo stops6 retienen3.893.584B detrás de esa barrera, frente a1.013.659B de celdas sólo11. Esos bytes incluyen cualquier registro posterior desconocido y **no son el tamaño de las instancias del tipo**. Las cotas por celdas mixtas se solapan y no se suman ni se usan para atribuir bytes exactos por tipo.

`coverage-delta-and-priorities.v3.json` conserva esas cotas y fuentes pequeñas con MD5/SHA/offset/tamaño para siguiente consulta acotada: sólo11 en003_030(36.735B); sólo6 en016_019(277.595B); sólo13 en024_025(80.832B); sólo14 en025_005(686.174B). No se leyó/traversó payload de esos tipos ni se inventaron sus anchos. No se hace resincronización.

## Entrega y límites

Dossier nuevo `artifacts/zonego/open-world-geometry-inventory/vegetation-v3`: métodos SHA-pinned, censo por celda, resumen, distribución de grupos, reutilización de brushes y manifiesto de validación. El SHA actual de cada celda está registrado; los buffers se descartan tras procesarla. El censo anterior/publicación51, Root3 y Script de proof quedan inmutables.

No se equipara CVegetation con geometría producida: siguen pendientes grupo→modelo, pose/scale/orientación nativa, materialización/physicalization, filtros/World y renderer/cvars. Los perfiles locales de terreno donor no quedan habilitados para main. Los recuentos no son mapa físico completo, paridad nativa, RAM/RSS ni ahorro de memoria.
