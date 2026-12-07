# Seis modelos sin streams físicos archivados, v1

Se cerró la ausencia de slots y el camino de omisión/generación aplicable a seis CGF reales que representan22referencias brush de donor406. **No equivale a afirmar ausencia global de colisión runtime.** No se cambió Go, `CGFBinding`, catálogo, escena, worker ni World; la cobertura publicada sigue84brushes catalogados y32faltantes.

Convención numérica: las direcciones VA y los offsets de campos son hexadecimales; los selectores de grupo se escriben explícitamente `0x1000`, `0x1001`, `0x1002` y `0x1100`. Los conteos de archivos, brushes, vértices, índices, subsets y bytes son decimales salvo prefijo `0x`. Las versiones Node823/Mesh800/material-name800 son hexadecimales (`0x823`/`0x800`), no conteos.

## Datos originales observados

Se reutilizaron seis de los veinte CGF ya extraídos y verificados por entry/offset/MD5/SHA en [physical-scene-coverage.v1.md](physical-scene-coverage.v1.md). No se extrajo ningún asset adicional. El dossier es `artifacts/zonego/native-navigation/physical-model-absent-streams/run-20261207T020748Z`.

Cada archivo contiene exactamente un Node823, su Mesh800 de276B y material-name800. Los cuatro IDs físicos del Mesh, offsets+6c/+70/+74/+78, son **0,0,0,0**. No existe ningún chunk CCCC0018, ni siquiera uno no referenciado. Los nombres Node son ordinarios: no coinciden con los marcadores nativos PhysicsProxy/$collision/$physics_proxy. Los datos visuales sí existen:

| Modelo | Índice de nombre de celda | Brushes | Vértices visuales | Índices visuales | Subsets |
|---|---:|---:|---:|---:|---:|
| arena_wall_out.cgf | 1 | 1 | 239 | 540 | 3 |
| arena_flag_c.cgf | 13 | 14 | 169 | 456 | 2 |
| sword_1h_06_1.cgf | 16 | 2 | 397 | 1128 | 1 |
| arena_flag_b.cgf | 17 | 2 | 137 | 432 | 2 |
| arena_flag_a.cgf | 21 | 2 | 137 | 432 | 2 |
| shield_31_2.cgf | 22 | 1 | 146 | 492 | 1 |

`absent-streams-observation.v1.json` conserva las rutas archivadas completas, SHA/MD5/tamaño/offset del paquete, Node/Mesh/material, IDs de slots y registros subset crudos. La existencia de vértices/índices visuales no los convierte en una superficie de colisión.

## Inicialización y carga de slots

Autoridad: `cry3dengine_dedicate.dll` dedicado, SHA `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`, base30000000. Se reutilizaron exports anteriores; sólo faltaban dos cuerpos concretos, consultados en el índice Engine existente RO de49.857.619B tras cesión explícita. No hubo nuevo índice ni ejecución de DLL:

- `engine-ea4c7c176a`,301e4ca0: constructor CNodeCGF llamado por301db9a0 después de reservar0x1a0B.
- `engine-ea19f32aec`,30034240: helper final de ese constructor.

301e4ca0 inicializa cuatro punteros consecutivos de nodo+128,+130,+138,+140 con el sentinel compartido. Su inicialización pone global302e19b8 a `&302e19c4`; el header de longitud se lee en302e19c0 (data−4), con mask0x3fffffff. Los bytes de la imagen PE inicial son cero. Esto prueba el default de longitud vacía; no es una muestra de RAM de una Zone viva.

30034240 inicializa matrices, flags y otras referencias, pero no escribe esos cuatro vectores. El material+118 ya está nulo al entrar desde el constructor, por lo que su rama de liberación de material no repuebla los slots. El lector Node copia después nombre, referencias y matrices.

301d4f20 reconoce Mesh800, escribe **Content+242=1** y llama301d3a30. El Mesh744 tiene otra ruta y no se deduce por la versión744/745 del contenedor. En301d3a30, el loop de cuatro IDs sólo llama301d1fd0 si el ID es positivo. Con los cuatro ceros observados no se copia ningún blob: permanecen los cuatro vectores vacíos.

## Camino compilado: no hay fallback visual local

30047f40 exige CMesh y manager físico, examina las cuatro longitudes y sólo prepara CMemStream/IGeomManager+80 cuando encuentra datos. Los registros se asocian después por300400d0 con tipo `0x1000+i`. Si los cuatro vectores están vacíos, recorre los cuatro y retorna; **no llama aquí al generador visual ni fabrica una caja por ausencia**.

30030d90 decide entre este consumidor y el no compilado30049200. Usa Content+242 y la selección de proxy Content+243/Node+165. Además puede forzar Content+242=0 cuando el float runtime en `DAT_302fa8d0+66c` no es cero. No se observó el valor vivo de esa opción ni se le asignó un nombre por analogía.

Por tanto, el archivo compilado por sí solo no autoriza afirmar que todo Load futuro vaya a ejecutar el camino compilado; sí permite describir con precisión lo que ocurre si ese camino es elegido. El vacío de slots no llama automáticamente al camino alternativo.

## Generación desde CMesh: selección concreta de subsets

30049200, identificado por el literal `CStatObj::Physicalize`, llama300483b0 para los grupos `0x1000`, `0x1001` y `0x1002`. El builder:

1. Requiere el entorno físico global no nulo.
2. Recorre subsets runtime stride0x40 y selecciona los cuyo word+28 coincide con el grupo; acepta `0x1100` también para `0x1000`.
3. Copia sus rangos de índices y un byte de material por triángulo.
4. Si el vector de índices resultante está vacío, libera temporales y devuelve0 antes de construir geometría.
5. Con índices seleccionados, puede preparar flags según propiedades y llamar IGeomManager+20 para crear geometría desde CMesh; después registra por300400d0.

El paso5 demuestra un camino real de generación visual condicionado, no una autorización para usar cualquier triángulo visual. La regla de selección y el retorno temprano se conservaron con instrucciones PE verificadas.

El word+28 no se obtiene del nombre de archivo ni de un surface ID. El cierre [native-physical-material-mapping.v1.md](native-physical-material-mapping.v1.md) demuestra:

- El material-name800 contiene un word crudo en+98, copiado a CMaterialCGF+9c.
- 301cf8b0 inicializa los subsets Mesh800 con selector `0x1000`.
- 301cf6c0 usa el material directo si no hay hijos; si hay hijos y el MatID entra en su lista, copia el word del hijo correspondiente a subset+28. Un MatID fuera de rango conserva el valor anterior; no se inventa un default.

En los seis CGF, Node referencia el material4 presente. Hay hijos y los once MatIDs usados son válidos. **Todos esos hijos aportan selector0xffffffff**. Algunos materiales raíz tienen word `0x1000`, pero ese word raíz no sustituye al del hijo seleccionado. Las tres tablas y su procedencia completa están en `subset-selector-projection.v1.json`.

| Modelo | MatIDs de subsets | Selectores proyectados |
|---|---|---|
| arena_wall_out |5,2,6|ffffffff,ffffffff,ffffffff|
| arena_flag_c |2,1|ffffffff,ffffffff|
| sword_1h_06_1 |0|ffffffff|
| arena_flag_b |2,1|ffffffff,ffffffff|
| arena_flag_a |2,1|ffffffff,ffffffff|
| shield_31_2 |0|ffffffff|

También se verificó el gate de sustitución de material. Los seis ExportFlags tienen bit0=0 (Content+240 falso); los entornos usan word4 y los dos items word0. 301d4560 sólo reemplaza el material Node si es nulo o Content+240 es no cero. Las referencias positivas observadas resuelven material válido, por lo que el archivo no fuerza ese reemplazo. `material-override-gates.v1.json` conserva flags y reglas, sin afirmar que no existan mutaciones externas posteriores.

Para **estos datos archivados y esos consumidores**, incluso si se fuerza el camino no compilado, ningún subset entra en `0x1000`/`0x1001`/`0x1002` ni en la alternativa `0x1100`. Los tres vectores de índices seleccionados quedan vacíos;300483b0 devuelve0 sin llegar a CreateMesh. No se denominó oficialmente0xffffffff como un enum cuyo nombre no esté probado.

## Límite de la conclusión y siguiente dependencia

Quedó demostrado `sin stream físico archivado` y, para el material/subsets archivados, `sin índices seleccionados por el generador no compilado`. No quedó demostrado `sin colisión en todo runtime`, ausencia de entidades físicas, ni que sea seguro retirar esos modelos de todas las consultas futuras.

El frente de CBrush, coordinado con el otro investigador, demuestra que30111970 comprueba presencia por el virtual del modelo+1e0 y accede a geometrías por grupo antes de AddGeometry; la rama compuesta+250 sigue pendiente. El virtual+1e0, resuelto como30025950, devuelve un boolean de presencia: no es un getter que reciba los códigos `0x1000`/`0x1001`/`0x1002`. El ABI completo del acceso por grupo, la rama compuesta y los cambios posteriores de material/estado se cierran en el frente separado del consumidor, no en esta proyección de datos archivados. Se conserva esa frontera; no se duplicaron sus queries Engine/Physics.

Para un futuro compilador Go hay tres niveles distintos:

- La referencia StatObjectIndex del brush es positiva y apunta a un modelo real; no equivale a la ausencia de referencia negativa del registro.
- El CGF tiene slots archivados vacíos, demostrado por datos y lector original.
- Su resultado físico vivo depende de consumidores/configuración/estado cuyo alcance debe declararse.

El catálogo actual exige al menos un stream por modelo y sigue rechazando estos seis por ese perfil. Un registro futuro de procedencia sin geometría tendría que ser explícito; no puede fabricarse un `PhysicalBlob` vacío, modelo/material0 o collider visual para satisfacer el gate. Esta investigación no añade22a la cobertura geométrica ni activa readiness. Los seis permanecen identificados dentro de los32brushes faltantes del pack13; no son archivos inexistentes.

## Evidencia y validación

`native-consumer-proof.v1.json` revalida16funciones y todos sus rangos exportados contra el PE original en Python Linux Docker. Incluye constructor/tail, Node/Mesh, copias de física, materiales/subsets, selección compilada y builders. Las dos consultas nuevas fueron RO, CPU2/RAM3GiB; el análisis de datos/PE usó CPU2/RAM512MiB y red desactivada. Índice y DLL estuvieron RO; ninguna DLL se ejecutó.

Se reutilizaron las extracciones y sus SHA/MD5; no se copió cliente, paquete ni índice. No hubo compilaciones, tests Go nuevos, cambios de lectores, Git, servicios ni runtime. El manifiesto final conserva hashes de este documento y de los artefactos, y mantiene separadas observación de archivo, proyección estática e incertidumbre de estado vivo.
