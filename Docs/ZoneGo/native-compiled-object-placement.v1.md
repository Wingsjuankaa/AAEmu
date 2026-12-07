# Framing y registros de objetos compilados de celda

Fuente: `cry3dengine_dedicate.dll` dedicado, SHA256
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`.
Análisis en Linux Docker, índice existente read-only de49.857.619B; no se ejecutó
la DLL ni se creó/copió otro índice. Los exports y sus manifiestos contrastan
instrucciones y datos con el PE. Este contrato distingue contenedor, registro,
instanciación y backend físico.

## Tablas y árbol

`30164f60` lee un contador int32, después registros de260bytes mediante
`30164e60`, luego repite la operación para la segunda tabla. El helper exige
el número de registros solicitado y descuenta `count*0x104` del contador de
bytes restantes. Las tablas observadas contienen nombres de StatObj y material;
el perfil portable conserva los260bytes de cada fila. No impone UTF-8,
normalización de ruta, terminador o relleno cero como regla nativa.

`30228e90` delega a `30229200`. Existe un gate global `world+0x37c!=0`.
El lector consume33bytes por nodo:

| Offset | Dato |
| --- | --- |
| 0 | int32 versión, debe ser2 |
| 4..27 | seis palabras archivadas, conservadas sin resolver coordenadas |
| 28 | int32 número de bytes del payload |
| 32 | uint8 máscara de hijos |

Lee el payload y visita recursivamente los hijos presentes en orden de bits
0a7. `30226e60`, identificado por el literal
`COctreeNode::SerializeCellObjects`, recorre cada payload con una palabra de
tipo y delega en `30225050`. El retorno del despachador puede ser nulo sin
impedir el avance del cursor. Los nodos runtime pueden retirarse posteriormente;
no se infiere que todos los nodos archivados permanezcan como entidades vivas.

El lector Go raw exige contadores y tamaños no negativos, rangos dentro del
buffer, exactamente un árbol completo y EOF. Añade presupuestos explícitos:
64MiB,100.000filas por tabla,200.000nodos y64niveles. Esos límites y el rechazo
de bytes sobrantes son políticas portables, no supuestos límites del nativo.
Hace dos recorridos para asignar una sola vez el índice exacto de12bytes/nodo.
Los payloads y nombres comparten el buffer privado verificado por SHA.

## Tipos observados y transformaciones pendientes

`30225050` prepara `(float(cellX<<10),float(cellY<<10),0)` y despacha tipos
1,2,6,13,9,11,14,12,16,23. Un tipo no reconocido emite un error nativo;
no hay permiso para deducir su longitud ni saltarlo mediante heurísticas.

Para tipo1, el despachador avanza128bytes después de la palabra tipo. El
índice StatObj int32 está en raw+123 y el material int32 en raw+115; los
valores no negativos indexan sus tablas. `_LoadBrush` (`3021e840`) copia
los12words raw+67..114 a runtime+0x70..0x9f y suma el offset de celda sólo
a las tres entradas de traslación raw+79/+95/+111. Copia también seis palabras
raw+0..23 a runtime+0xa4..0xbb, sumando el offset a ambos triples. El gate
de capas y configuración puede impedir la creación aun con registro válido.
Estas operaciones no prueban por sí solas los parámetros del collider final.

Tipo9 llega a `_LoadDecal` (`30222f10`), que avanza111bytes después del tipo
antes de sus gates. El índice de material es raw+107 en sus24bits inferiores;
los8bits altos tienen otro uso. El cargador modifica coordenadas en su buffer
temporal. El lector compartido conserva los bytes originales y nunca aplica
esa mutación a todas las instancias. Decals no se convierten en colisión.

Los loaders de tipos2 (`302221d0`) y6 (`302225c0`) están exportados, pero no
son parte del perfil de registros aceptado todavía. La implementación raw
del contenedor no interpreta ningún tipo de objeto, matriz o material.

## Evidencia real y límites

Fixture existente de donor406, sin nueva extracción:
`worlds/instance_training_camp_1on1_ga/cells/000_000/client/object.dat`,
44.680B, SHA256
`29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819`.

La observación independiente Python en Linux obtiene23/25filas de nombres,
inicio del árbol12488,285nodos hasta EOF44680, profundidad máxima9 y102nodos
con payload. Los22.787bytes de payload se cierran exactamente con181registros:
116brushes de132bytes y65decals de115bytes. Los índices observados están en
rango. Esto verifica esa muestra, no cobertura mundial ni memoria funcional.

Exports en `artifacts/zonego/native-clock/exports`, cada uno con
`-manifest.json`:

- `engine-e20f3aa309`:30164f60,30228e90.
- `engine-bfb27a4e32`:30164e60,30229200.
- `engine-8f120cba8e`:30226e60.
- `engine-e8d62daf75`:30225050 y dos funciones de terreno coordinadas.
- `engine-3ff3712617`:3021e840,302221d0,302225c0,30222f10 y300d4450.

Observaciones y método:
`artifacts/zonego/native-navigation/compiled-object-placement/`.
Siguen pendientes los detalles de material/partFlags, la activación runtime,
registro físico, kernels y enlace completo entre celda, StatObj y collider.
No se anuncia `ZoneLoaded` ni se habilitan consultas físicas por este lector.
