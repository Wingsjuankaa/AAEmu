# Diagnóstico de referencias físicas de celda v1

Esta fase enlaza referencias archivadas de `CompiledPlacements` con claves exactas de `PhysicalCatalog`. Conserva todos los registros y muestra los huecos. No construye colliders, escena física, pose final, superficies de material ni readiness nativa.

Con el catálogo inicial de tres CGF, la celda donor406 conocida contiene **181 registros, 116 brushes, 65 decals y 23 nombres de modelo**. Los tres modelos del catálogo cubren **24 brushes**; faltan **20 modelos que explican 92 brushes**. La salida mantiene esos 92 huecos explícitos. Los 65 decals se informan aparte y no se promueven a geometría física.

## Nombre original y política de clave

La regla `+4` se cerró mediante exports existentes, sin una nueva consulta Ghidra. Fuente: `cry3dengine_dedicate.dll`, SHA `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`.

- `engine-e20f3aa309`, función `30164f60`, lee dos tablas de registros de `0x104` bytes.
- `engine-73bc096ff4`, función `30166870`, llama a ese lector y después pasa las tablas a `30161ce0`.
- `engine-e13ba051e6`, función `30161ce0`: `30161d43` compara el byte de nombre en `fila+4`; `30161d50` multiplica el índice por `0x104`; `30161d82` suma 4 al argumento RDX; `30161d96` llama a `30120e40` (`LoadStatObj`). El camino de materiales usa también `fila*0x104+4`.

Los tres exports, sus SHA/manifiestos y las instrucciones se reverificaron contra los bytes del PE actual en Linux con el verificador existente. Evidencia: `native-name-consumer-proof.json`, SHA `a8b86137b6b14c318d19a9000bd0d63d8f9cf667931b6b17d058d03fa70fcee2`, dentro del dossier de esta fase. Se conservan referencias a los exports originales; no se copió ningún índice ni se ejecutó la DLL.

El diagnóstico toma el CString que comienza en `NameRaw260[4]`. **No atribuye significado a los cuatro bytes iniciales ni exige que sean cero**; los preserva junto con todo el relleno posterior al NUL. Se añaden gates portables: nombre no vacío, terminador NUL dentro de los 256 bytes restantes y UTF-8 válido para comparar contra las claves del catálogo. No se infieren como garantías generales del serializador nativo. Un nombre vacío se distingue con el motivo `empty_archived_name_native_skips_lookup`, pues el consumidor original omite la llamada cuando el byte `+4` es cero.

La comparación de clave es exacta por bytes. No convierte mayúsculas, separadores, extensiones ni codificación; tampoco busca por basename ni usa un modelo/material por defecto. Los motivos `no_nul_within_path256_portable_gate` y `non_utf8_catalog_key_portable_gate` mantienen el nombre completo y su diagnóstico.

## API y propiedad

`PlanPhysicalSceneReferences(*CompiledPlacements,*PhysicalCatalog)` publica un `*PhysicalScenePlan` después de resolver nombres y contabilizar todos los registros. Conserva ambos owners inmutables y un índice de **8 bytes por nombre StatObj**: fila de catálogo/estado y número de brushes que usan ese índice. No duplica los buffers, nombres, índices de placements ni streams físicos; tampoco crea metadata o geometría retenida por instancia.

`Record`, `Brush` y `Decal` consultan los lectores originales. El brush devuelto conserva `StatObjectIndex`, `MaterialIndex`, `BoundsBits[6]` y `TransformBits[12]`, incluidos negativos, NaN, infinito y ceros con signo como bits crudos. No se aplica el offset de celda ni se resuelve pose. `ModelName` devuelve una copia de `NameRaw260`, longitud de clave, motivo y contador de uso. Todos los nombres de tabla aparecen, incluidos los no utilizados. `PhysicalForBrush` devuelve una vista del catálogo existente sólo cuando la referencia está catalogada; varios brushes siguen compartiendo exactamente el mismo `PhysicalBlob`.

Los estados de brush son `catalogued`, `missing_catalog_model`, `unsupported_name_profile` y `absent_archived_reference`. Toda referencia StatObj negativa mantiene su valor original y cuenta como ausencia. Cada brush pertenece a exactamente un estado; esos cuatro conteos suman `BrushRecords`. Los decals se consultan por separado y suman `DecalRecords`. El total de ambos tipos coincide con `Records`.

`Coverage()` devuelve contadores por valor. `RequireAllBrushModels()` falla si algún brush no tiene modelo de catálogo, incluidas ausencias explícitas. Su éxito sólo significa cobertura de referencias; **no certifica readiness, instancia física, transformación o material**. En una celda sin brushes, esa condición es vacuamente verdadera y el reporte mantiene cero registros. Un plan nulo es inválido. Los accesores del consumidor no asignan por consulta ni mantienen cachés mutables; convertir una clave a string para reportar sí puede asignar.

## CLI y evidencia de la fase inicial

```text
zonephysicalscene --cell object.dat --sha256 CELL_SHA --catalog retail.pack --catalog-sha256 PACK_SHA
zonephysicalscene --cell object.dat --sha256 CELL_SHA --catalog retail.pack --catalog-sha256 PACK_SHA --require-all-brush-models
```

El catálogo se carga sin montar ni abrir CGF. Los SHA completos de celda y pack son obligatorios. Antes de escribir JSON se validan los inputs y se construye el plan. La salida recorre todos los nombres y registros en orden; publica cada cuerpo crudo mediante SHA, referencias y arrays de bits. Los decals tienen estado `decal_not_physical`. Los flags de colisión, readiness, pose y superficies permanecen en `false`.

Sin el flag estricto, un diagnóstico válido pero incompleto termina con exit 0 y muestra sus huecos. Con `--require-all-brush-models`, primero entrega **el mismo JSON completo** y después devuelve exit 1/stderr si faltan modelos. No se oculta el inventario al fallar la cobertura. Un input con SHA incorrecto falla antes de emitir JSON.

Dossier: `artifacts/zonego/physical-scene/run-20261207T011341Z/`. La celda pesa 44.680 B, SHA `29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819`. El pack inicial pesa 48.670 B, SHA `f99971d38918535f0b1b67ee0549673bbfed89a5f6b63c4ff45bfe72522f85e5`. No se modificaron ninguno de esos inputs ni los lectores existentes.

| Resultado inicial | Cantidad |
|---|---:|
| Registros / nodos de celda | 181 / 285 |
| Brushes / decals separados | 116 / 65 |
| Nombres totales / utilizados | 23 / 23 |
| Modelos catalogados / faltantes | 3 / 20 |
| Brushes catalogados / faltantes | 24 / 92 |
| Brushes con nombre no soportado / referencia ausente | 0 / 0 |
| Índice adicional de resolución | 184 B |

Los modelos iniciales son `proxy_box.cgf` (7 referencias), `arena_wall_a.cgf` (16) y `arena_proxy.cgf` (1). Los 184 B son bytes lógicos del índice de nombres, no heap total ni ahorro de una Zone.

Dos procesos CLI independientes y el modo estricto produjeron exactamente el mismo JSON de 92.230 B, SHA `8d3a21930895ca33c239856716f316bae7db5d685ed1c6c8193b1e1181967aa3`. Python contrastó los 181 registros, los 23 NameRaw260, todos los índices, bounds, matrices y hashes contra el proof de placements previamente aceptado y los bytes originales de la celda. `retail-validation.json` registra ese pase. El modo estricto terminó con exit 1 conservando el reporte completo; SHA incorrecto de celda y catálogo fueron rechazados con stdout vacío.

Tests focalizados, vet Geometry/CLI y build CLI terminaron con exit 0 en Linux Docker. `FuzzPhysicalSceneReferences`, solicitado por 5s, ejecutó 135.211 casos y cerró en 6,010s. Los snapshots de todos los Go/mod/sum antes y después de compilar coinciden. Se usó imagen `golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280`, CPU2/RAM1GiB, red desactivada, root/fuentes read-only, `CGO_ENABLED=0`, `GOTOOLCHAIN=local` y caché existente. No se repitió la suite completa del módulo.

Los sintéticos cubren referencia catalogada, case/slash/extensión sin normalización, prefix4 no cero, basura posterior al NUL conservada, nombre vacío/sin NUL/no UTF-8, referencias negativas, nombres no usados, celda vacía, tipo incorrecto, índices/nulos, inmutabilidad, streams compartidos, concurrencia y cero asignaciones en el consumidor. No afirman equivalencia de selección/carga runtime más allá de la procedencia probada del campo de nombre.

## Inventario posterior de los 20 CGF faltantes

Primero se cerró la fase inicial 24/92 descrita arriba. Después, el coordinador autorizó extraer únicamente los 20 CGF faltantes, de tamaño conjunto inferior a 2 MiB. El inventario exacto de los 23 nombres se hizo antes de extraer. Los índices efectivos nativo/cliente coinciden en nombre, tamaño, offset y MD5 para las 23 entradas; se verificaron sus SHA `4fd4c8daba2e03010db1e41838fd93a967397077c6aa0990615e3707018167ab` y `fec07f1abd6d13498ccf1b6a909608ea3f3f87f198415f1e08255e95937e9b31` y estabilidad durante lectura.

Se leyó en modo `rb` el paquete original `zones/retail-zone-server-r575/game_pak`, de 68.963.258.880 B. Footer512 SHA `60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17` verificado antes/después; tamaño/mtime/inode estables. Se reutilizó el contrato de rangos de `native-navigation/physical-assets/extract-method.txt`, se verificó MD5 por entrada y se calculó SHA-256 de cada payload. No se calculó el SHA completo del paquete ni se copió índice, cliente o runtime.

Se guardaron los 20 payloads **una sola vez**, 1.578.345 B, bajo `extracted/game/objects` del dossier. Los tres CGF previos se reutilizan en su ubicación anterior y no se copiaron. `extraction-manifest.json`, SHA `1faa0434df5dc100115dfcd49096cfe7b12f18431afea3974d81a90047174fda`, conserva entry exacta, tamaño, offset, MD5, SHA, ruta local, uso en celda y procedencia del método. `model-format-inventory.json` conserva encabezados/chunks/Node/slots/campos crudos reconocidos y los gates; no añade semántica a flags desconocidos.

Los 20 se probaron con la imagen CGFBinding ya aceptada `sha256:54255c02b698124f2efe1260345d6e0a0c49f1bcacf9fc25d49078c5d4d473ff`, lector fuente SHA `15c07c592f6f1c6f2b8bc57a3d6aff6fe3f5787612a69fe20f2fce3c7f9fb2f3`, sin compilar ni modificar lectores. La primera orquestación tuvo comillas incorrectas en el argumento mount y produjo exit125; sus logs se conservan como error de orquestación, **no como rechazo de modelo**. `binding-gates-final.json` contiene los 20 procesos correctos exit0/1, sus reportes/stderr y tiempos.

| Índice de nombre | CGF faltante | Brushes | Gate actual |
|---:|---|---:|---|
| 1 | arena_wall_out.cgf | 1 | Sin stream físico referenciado |
| 4 | test_magma.cgf | 1 | Matriz local no identidad |
| 5 | arena_wall_b_crack.cgf | 1 | Soportado |
| 6 | arena_gate_a.cgf | 2 | Soportado |
| 7 | arena_pillar_a.cgf | 14 | CTriMesh flags `0x40`, perfil actual exige `0x20` |
| 8 | arena_road_b.cgf | 1 | CTriMesh flags `0x40` |
| 9 | arena_pillar_b.cgf | 14 | Soportado |
| 10 | arena_chain_b.cgf | 2 | Soportado |
| 11 | arena_pillar_c.cgf | 2 | CTriMesh flags `0x40` |
| 12 | arena_gate_in.cgf | 2 | CTriMesh flags `0x40` |
| 13 | arena_flag_c.cgf | 14 | Sin stream físico referenciado |
| 14 | arena_chain_a.cgf | 12 | Soportado |
| 15 | sal_proxybox.cgf | 10 | Soportado |
| 16 | sword_1h_06_1.cgf | 2 | Sin stream físico referenciado |
| 17 | arena_flag_b.cgf | 2 | Sin stream físico referenciado |
| 18 | illuminator01.cgf | 4 | Más de un Node |
| 19 | shield_31_1.cgf | 1 | Matriz local no identidad |
| 20 | su_light_a.cgf | 4 | Tamaño/propiedades Node fuera del perfil |
| 21 | arena_flag_a.cgf | 2 | Sin stream físico referenciado |
| 22 | shield_31_2.cgf | 1 | Sin stream físico referenciado |

Resultado: **6 modelos adicionales soportados / 41 referencias** y **14 modelos rechazados / 51 referencias**. Los 14 se distribuyen en seis sin stream (22 referencias), cuatro con flags CTriMesh fuera del perfil (19), dos con matriz no identidad (2), uno con múltiples Node (4) y uno con tamaño/propiedades Node (4). Un rechazo por ausencia de stream no prueba que el modelo carezca de cualquier posible física nativa: sólo describe el contrato archivado actualmente admitido.

Esta entrega conserva el catálogo inicial de tres modelos y su diagnóstico **24/92**. Añadir los seis soportados a otro pack podría cubrir 65 brushes y dejaría 51 huecos; aquí esa cifra es una dependencia calculada, no una escena completa ni un pack adicional ya construido. No se ampliaron binders ni lectores para silenciar los gates.
