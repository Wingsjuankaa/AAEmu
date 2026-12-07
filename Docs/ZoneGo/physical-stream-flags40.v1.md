# Streams físicos flags0x40 y CAABBTree crudo, v1

Se cerraron cuatro streams retail que el perfil portable anterior rechazaba por flags0x40. No bastaba sustituir ese gate: los cuatro también activan la compactación final del mesh nativo y contienen **treeKind1/CAABBTree**, no COBBTree72. La ampliación conserva el archivo y los arrays archivados/remapeados, con accesores separados para CAABB; no construye el objeto físico runtime ni afirma equivalencia de consultas.

## Fuente original y fronteras demostradas

Fuente única de formato: `cryphysics_dedicate.dll` dedicado, SHA `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`, base35000000, 2.192.384B. Se reutilizaron los exports PE-verificados de [native-physical-geometry-reader.v1.md](native-physical-geometry-reader.v1.md). Los CGF proceden de las veinte extracciones acotadas ya descritas en [physical-scene-coverage.v1.md](physical-scene-coverage.v1.md); no hubo una extracción adicional de cliente/CGF.

`351d83b0` lee Nv, Nt, fieldA8 y flags; guarda el word serializado en geometry+98 y hace OR0x8000 para su estado runtime. Sus accesos directos relevantes son:

| VA | Operación original | Efecto demostrado |
|---|---|---|
| 351d841a | store dword geometry+98 | Conserva el word de entrada |
| 351d8424 | OR geometry+98,0x8000 | Añade un bit al estado interno, no al archivo |
| 351d842e,351d848b | TEST mask1 | Preparación/propiedad de scratch de XYZ y vertexMap frente a buffers externos |
| 351d8506/351d850c | lee flags; BT bit22 | Con selector externo no cero, distingue mapa adicional de triángulos y camino embebido frente a triángulos externos |
| 351d8709 | TEST mask1 | Lee XYZ embebidos si está a cero; en la otra rama conserva puntero/stride externo |
| 351d8844 | TEST mask0x8000 | Conservación del vertexMap después del remap; el Load ya puso ese bit |
| 351d8bbd | TEST mask1 | Entrada al bloque final de compactación cuando no se prestan XYZ externos |

**Ni0x20 ni0x40 decide directamente avances del CMemStream en ese cuerpo**. Ambos dejan mask1 y bit22 a cero. El selector archivado es0 en los cuatro casos, por lo que XYZ, índices u16 y materiales se leen del blob en el mismo orden embebido. El mapa opcional se lee antes del selector, igual que en las dos fixtures0x20 originales. Los bits5/6 permanecen conservados; no se les asignó un nombre oficial ni se afirmó que todo el motor los ignore. El árbol se selecciona por su propio word archivado, no por inferir una equivalencia flags0x40→CAABB.

El Load asigna índices u32 y materiales propios; usa scratch para XYZ/mapa en esta rama y al terminar copia a buffers propios. No retiene simplemente el blob como todos los arrays del objeto nativo. Las funciones350fdbe0 y351bfa60 construyen normales/topología antes del árbol y no reciben CMemStream; sus exports congelados separan esos destinos de los arrays archivados. Los pares serializados pueden participar en propiedades runtime derivadas; Go los conserva crudos y no reproduce aquí masas, normales, topología, contactos ni opciones globales.

## Compactación: índices archivados y estado final no se confunden

El contrato completo está congelado en [native-physical-mesh-compaction.v1.md](native-physical-mesh-compaction.v1.md), SHA `2c61d1792a2be90c08e7315cfda3be08f38032bb512dce4f72008674040b7d01`. Después del remap por vertexMap, normales, topología y treeLoad, el Load obtiene B como mínimo de Nv, cada índice ya remapeado I y, cuando hay mapa, M[I]. Compacta si `Nv < 4*B`. Copia el tail `V[B:]`, resta B a cada índice conservando número/orden de triángulos y copia/renumera `M[B:]-B`.

Una entrada de mapa no utilizada puede quedar negativa; la existencia del archivo o el assert de un proyector previo no demuestran rango universal de todo mapa final. El Go mantiene Nv, mapa e índices del archivo y ofrece remap por acceso. Esos valores no se llaman arrays nativos finales. Para los cuatro assets reales, la proyección estática de los stores de compactación conserva exactamente los bytes XYZ de cada triángulo, incluidos orden y bits f32; sus fingerprints anteriores/posteriores coinciden. No se ejecutó la DLL.

| Asset | Nv archivado | Nt | B | Nv final proyectado | Nodos CAABB | Bytes de stream |
|---|---:|---:|---:|---:|---:|---:|
| arena_pillar_a.cgf | 2207 | 374 | 1678 | 529 | 270 | 36987 |
| arena_road_b.cgf | 1500 | 94 | 1413 | 87 | 188 | 24145 |
| arena_pillar_c.cgf | 2191 | 200 | 1876 | 315 | 140 | 33985 |
| arena_gate_in.cgf | 290 | 74 | 145 | 145 | 148 | 6585 |

En los cuatro: flags64, hasVertexMap1, selector0, hasMaterials1, mode0 y treeKind1. El mapa proyectado final de estas cuatro muestras no tiene entradas negativas; eso no elimina el límite general anterior.

## CAABB Load original y EOF

La vtable original CAABBTree351f30e8 tiene en slot+b0, VA351f3198, bytes `a090133500000000`: target **351390a0**. RTTI, puntero y creación del árbol en351d83b0 ya estaban en `shape-load-vtables-pe.v1.json`. Sólo se necesitó exportar esa función faltante: `view-e44df52279.json` y manifiesto, índice Physics existente read-only de31.573.238B, CPU2/RAM3GiB, Java16ba11… sin cambios, sin import ni DLL ejecutada. Se verificaron sus instrucciones y rangos contra el PE. No quedan consultas vivas propias.

351390a0 lee tag i32. Si es negativo, lee después count i32. Para tag−1 copia `count*12` bytes de nodos en su representación cruda. Para tag no negativo, el propio tag es count y expande nodos serializados de12B desde un buffer temporal mediante desplazamientos/máscaras. Para tags menores de−1 no copia el bloque de nodos antes de usar el buffer: esa variante no se promueve a un formato seguro. El perfil portable nuevo acepta **sólo tag−1**, con count positivo acotado.

Después deriva un mapa triángulo→nodo, sin leer bytes del stream. Cuando node[10] es no cero, usa el primer word como primer triángulo y ese byte como count. El portable valida esos rangos antes de publicar; conserva los demás bytes, sin inventar cobertura, partición o semántica de hoja para count0.

El resto del consumo es exacto:

| Consumo | Destino nativo |
|---|---|
| 12B | tree+20..28 |
| 12B | tree+2c..34 |
| 36B | tree+38..58 |
| cuatro words32 | en orden tree+74,+70,+6c,+78 |

El ushort de orientación en tree+5c se **deriva** de la matriz; no añade dos bytes archivados. En tag−1 el bloque de árbol ocupa `84+12*N` bytes. Sus tamaños3324/2340/1764/1860 completan los cuatro streams exactamente: cursores36987/24145/33985/6585, **cero bytes restantes**.

Se preservaron dos fallos de metodología: el proyector original de tres muestras exigía compact=false; al registrar esa nueva rama, su segundo assert exigía treeKind0. Ninguno era un error del archivo nativo. El proyector nuevo mantiene el cálculo de compactación y añade la lectura CAABB demostrada, sin quitar gates de rangos/EOF ni fingir que el árbol nuevo tiene72B por nodo.

## Ampliación portable y coste retenido

Cambios exclusivos: `internal/geometry/physicalblob.go`, sus tests y `cmd/zonephysical/main.go`, este último autorizado para inspección del árbol nuevo. `CGFBinding`, `PhysicalCatalog`, `PhysicalScene`, World y scripts existentes no se modifican.

- Flags admitidos: exactamente0x20 o0x40, no una máscara abierta. Se rechazan0x60, flags de alias y valores con8000 añadidos.
- Tree0 sigue usando COBBNode72 y trailer16.
- Tree1 admite tag−1, count, rawNodes12N, frame60 y trailer16. Tags packed/no cerrados y otros árboles siguen rechazados.
- `Layout.TreeNodes` sigue siendo exclusivo de COBB y es cero para CAABB. `TreeNode/TreeNodeRange` rechazan CAABB.
- `AABBLayout()` devuelve por valor Header8/Nodes12N/Frame60/Trailer16, calculados desde count y trailer ya validados. `AABBEncodingTag`, `AABBNodeRaw`, `AABBNodeRange` y `AABBFrame60` no exponen slices ni asignan por consulta.

No se añadieron campos retenidos al descriptor: la reflexión del test en amd64 verifica **200B**, y el pack13 final informa2600B para13descriptores. No se copiaron/expandieron arrays por nodo ni por índice. El CLI usa nombres `caabb_*` separados de `cobb_*` y declara `archived_arrays_not_native_final` para la rama nueva. Los tres JSON CLI anteriores permanecen byte-idénticos.

## Validación y entrega

Dossier propio: `artifacts/zonego/native-navigation/physical-stream-flags40/run-20261207T013835Z`. `observed-flags40-vectors.v1.json` conserva CGF/stream SHA, offsets, todos los spans, metadata y fingerprints. Los cuatro streams selectivos para CLI suman101.702B; no hay una copia nueva de sus CGF ni de un índice.

Focalizadas `TestPhysicalBlob*` con golden originales3 y CAABB4 sin skips, vet Geometry/tres CLI y builds terminaron0 en Linux Docker. FuzzPhysicalBlob ejecutó138.761casos con5s solicitados (6,078s del motor). Los snapshots Go/mod/sum completos antes/después coinciden. Imagen Go1.27.4 fijada, CPU2/RAM1GiB, red desactivada, raíz/fuentes read-only, CGO0 y GOTOOLCHAINlocal. No se repitió la suite completa.

Los tests agregan todos los truncamientos/sufijos CAABB, flags exactos y negativos, tags rechazados, presupuestos/rangos, separación de variantes, arrays/copias sin alias, concurrencia y cero asignaciones. El golden recorre íntegramente vértices, índices archivados/remapeados, materiales, nodos y campos opacos, y verifica EOF/fingerprint geométrico. CLI4 y binding4 pasan; sus campos y spans se cotejan con Python. Los tres CLI antiguos son idénticos byte por byte. Se prepararon inputs negativos flags0x60 y tag0; sus rechazos están probados por las focalizadas, sin una pasada CLI negativa adicional después del proof final de Root.

Se reutiliza el proof final independiente del coordinador en `artifacts/zonego/physical-aabb-proof/proof-latest.json`, HEAD40 más tres overlays Go, imágenes scratch UID65532, sin repetirlo. El pack13 mide387.976B, SHA `30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0`; los378.536B de streams son idénticos al CGF original. Un loader fresco sin CGF conserva el perfil común completo.

La celda mantiene181registros,23nombres y65decals separados. Su cobertura pasa a **84brushes catalogados y32faltantes de10modelos**. Dos procesos y el modo estricto conservan el reporte completo; el gate sigue fallando. Permanecen visibles los gates sin stream, matriz no identidad, multiNode y propiedades Node. Ningún resultado activa colliders, readiness, superficies o equivalencia de consultas runtime; tampoco es una medición de memoria de una Zone funcional.
