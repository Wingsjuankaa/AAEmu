# CMesh externo de shield_31_1: posiciones, índices y materiales

Se cierra la entrada externa de CTriMesh para el archivo retail `game/objects/item/shield/shield_31_1/shield_31_1.cgf`: 73 vértices, 222 índices y 74 bytes de material derivados de subsets. Los 74 triángulos físicos se pueden proyectar sin conservar normales, UV ni tangentes visuales. Esto cierra datos de entrada; **no acepta todavía su matriz Node no identidad ni cambia la cobertura de escena**.

El dossier es `E:/AAEmu/rama_10/artifacts/zonego/native-navigation/cmesh-external-streams`. `shield-external-projection.v1.json` conserva los hashes, rangos, los 74 resultados de remapeo y seis negativos sintéticos separados. No hay cambios Go, ejecución de DLL ni extracción nueva.

## Autoridad y consulta mínima

Binario Engine AA10 x64: `cry3dengine_dedicate.dll`, 3164672 bytes, SHA-256 `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`, base `0x30000000`. El único batch nuevo, `native-clock/exports/engine-ee5b0337df.json`, exporta `301e0090`, `301e0340` y `301ce660`. Sus 404 instrucciones/1733 bytes, 21 rangos de datos/336 bytes y 21 strings/705 bytes coinciden con el PE. SHA del export: `f66f1e8cf795851d4f7c4d01921398e8d76bfcb5397b7b23a663c92aea75b114`.

Se reutilizaron estos cuerpos ya exportados, revalidados contra el mismo PE en Linux:

| Export existente | Consumidor relevante |
|---|---|
| `engine-ad6e0eefb8.json` | `301d3a30`, lector Mesh800 y callsites de streams |
| `engine-48e4af37f8.json` | `301cf8b0`, Subsets800→filas CMesh de 64 bytes |
| `engine-7be99e3b25.json` | `30047f40`, construcción de material externo y llamada física |

La consulta reutilizó Engine RO de 49857619 bytes, CPU2/RAM3GiB, sin importar módulos ni modificar Java (`16ba11f9caabce20946ed1c62021d97cae0db3e567b408eb9991f52a177d4664`). El lease terminó; no hay handle activo. La proyección Python se ejecutó separadamente en Docker Linux, CPU1/RAM256MiB, sin red, con CGF/PE/scripts/exports RO.

## Fuente y unidades

El CGF existente mide 10508 bytes, SHA-256 `394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47`, MD5 `0c2e1f9fddd29eda236781fb1406d3c2`. Procede del manifest anterior `physical-scene/run-20261207T011341Z/extraction-manifest.json`, offset de paquete 41296588288. No se releyó el paquete. El contenedor es CGF `0x745`, FileType `0xffff0000`, 15 chunks; todos los offsets de datos siguientes son relativos al CGF completo.

Mesh800 ID15 contiene Nv=73 en `+0x18`, Nidx=222 en `+0x1c` y referencias de stream en `+0x2c + 4*selector`. No se elige un DataStream por orden de tabla ni por ser el primero del tipo.

| Entrada | Selector | Referencia Mesh | ID | Header/elementos | Datos en CGF |
|---|---:|---|---:|---|---|
| Posiciones |0 |`+0x2c` |9 |40 bytes +73×12 bytes |1628..2503, 876 bytes |
| Índices |5 |`+0x40` |12 |40 bytes +222×2 bytes |4084..4527, 444 bytes |

SHA XYZ crudo: `22de3e475a275b85040265d56edd2f785657e944aa8e0d3f51341eb092d9e98e`. SHA índices crudos: `366e6cab74d4acfda1acd0556d201d6a6e10a187a5385dc3c050611279acc2ac`.

## DataStream800 y operaciones del lector

Los offsets de esta tabla incluyen el header común de chunk de 16 bytes; el payload de elementos empieza en `+0x28`, no en `+0x18` ni después de quitar sólo 16 bytes.

| Offset hexadecimal | Ancho | Lectura observada |
|---|---:|---|
| `+0x00` |u32 |tipo `0xcccc0016` |
| `+0x04` |u32 |versión; compara low31 con `0x800` después de limpiar bit31 |
| `+0x08` |u32 |offset fuente del header común |
| `+0x0c` |i32 |ID del header común |
| `+0x10` |u32 |word conservado; no necesario para los dos memcpy |
| `+0x14` |u32 |selector/tipo de stream |
| `+0x18` |u32 |count |
| `+0x1c` |u32 |elementBytes |
| `+0x20`, `+0x24` |2×u32 |words conservados |
| `+0x28` |count×elementBytes |elementos |

`301e0090` obtiene por ID el chunk referenciado. Exige tipo `0xcccc0016`, versión800, selector igual al argumento, elemento12 y count igual al count esperado. Tras comprobar el descriptor CMesh de destino (`30014890`) y reservarlo (`3001d310`), copia `count*12` bytes con memcpy. Su callsite selector0 escribe el puntero CMesh`+0x18`, count CMesh`+0x8c`. No aplica matriz Node, escala, normalización ni conversión de coordenadas durante esa copia. En esta fuente son triples IEEE f32 little endian preservados por bits.

`301e0340` sigue el mismo esquema, exige elemento2 y copia `count*2` bytes. Su callsite selector5 apunta a CMesh`+0x10`, count CMesh`+0x94`. Los índices externos son u16 little endian. `301ce660` es el acceso genérico: devuelve puntero chunk`+0x28` y los tres words selector/count/elementBytes después de validar tipo/versión. No prueba por sí solo un tamaño de elemento concreto.

Los helpers contienen caminos de normalización de header para representaciones distintas; `301ce660` llama `301de2d0`. Este dossier **no porta esos helpers de endian ni admite por analogía otro perfil**. La fixture tiene header LE coherente, versión800 sin bit31 y tipos normales; los consumidores específicos llegan al memcpy sin la rama de normalización condicional. No se deduce soporte genérico big endian a partir de estos resultados.

Un ID de stream menor que1 retorna éxito sin cargar datos. Además, `301d3a30` no usa cada retorno de estos helpers como gate uniforme. El lector nativo tampoco equivale a una validación bounded del archivo hostil. Un importador portable deberá exigir presencia, count/stride/rangos completos antes de asignar, valores finitos y todos los índices válidos; no copiar esas tolerancias como contrato de seguridad. El clamp posterior de índices dañados de `301d3a30` se evita rechazando datos fuera de rango; no ocurre en shield.

## Material externo: byte de MatID, no selector físico

No hay un tercer stream de material por triángulo que deba seleccionarse en el CGF. `301cf8b0` convierte Subsets800 de 36 bytes en filas CMesh de 64 bytes y coloca:

- firstIndex en fila`+0x10`, indexCount en `+0x14`;
- MatID visual i32 en fila`+0x20`;
- selector CGF proyectado en fila`+0x28`, inicialmente `0x1000`, actualizado por `301cf6c0` cuando procede.

`30047f40` dimensiona un buffer byte a `CMesh.indexCount/3`. Para cada subset, en orden, escribe **LOW8 del MatID de fila`+0x20`** en triángulos `[firstIndex/3, firstIndex/3+indexCount/3)`. El store lee un byte de ese offset, no de `+0x28`. Ese buffer se entrega como el quinto argumento a `IGeomManager.LoadGeometry`, junto con descriptor XYZ stride12 e índices stride2.

En shield hay un subset, firstIndex0, indexCount222, firstVertex0, vertexCount73 y MatID0: cubre exactamente los74 triángulos y produce74 bytes cero, SHA `d0800cd15f8b849823220f7a12fbaa665fe426ed1ddb13b60ecb89a5d412c1de`. El selector del submaterial es `0x1000`; no se convierte en byte1000 truncado ni en surface ID. El byte0 indexará la tabla runtime que corresponda en una fase posterior todavía separada.

Un perfil portable debe comprobar alineación por3, límites, cobertura de todos los triángulos y política explícita de subsets solapados antes de aceptar ese buffer. El nativo usa un buffer estático reutilizable y escrituras por rango; este hallazgo no legitima fabricar cero para huecos ni garantizar inicialización genérica. Para evitar índices signed runtime problemáticos, un perfil inicial puede exigir MatID0..127; shield satisface0. Es una restricción portable adicional, no un rango universal demostrado del archivo nativo.

## CTriMesh: primero triangleMap, después vertexMap

El blob original4204 bytes, SHA `83f13c9b14bd669a75b4f41c8a24a425505e3a416a1a74a2a4cce3291c2e27b2`, declara Nv73/Ntri74, flags`0x20`, hasVertexMap1 y selector externo1. La lectura `351d83b0` ya cerrada usa el camino externo porque flags`0x400000` está ausente. Flags`1` también está ausente, por lo que copia XYZ externos en scratch en lugar de retener su puntero.

Para cada triángulo físico i:

```text
t = triangleMap[i]                          //74u16 desde blob+236
indexBeforeMap[3*i+k] = externalIndices[3*t+k]
material[i] = externalMaterial[t]
index[3*i+k] = vertexMap[indexBeforeMap[3*i+k]] //73u16 desde blob+89
position(i,k) = externalXYZ[index[3*i+k]]
```

Los mapas no se descartan: vertexMap no es identidad y puede repetir valores. Sus dominios y los222 índices externos resultaron válidos. El dossier conserva cada triángulo con t, índices anteriores/remapeados, nueve words XYZ y material. Se deriva el guard final de compacción con base0; `73 < 4*0` es falso, por lo que en esta fixture no se resta ninguna base a sus índices. Los74 triángulos conservan su asociación de material. Normales y topología son etapas posteriores al remapeo, conforme a sus contratos separados; este dossier no las sustituye por normales visuales del DataStream1.

El framing previamente observado sigue llegando a EOF4204 mediante COBBTree52. La proyección no interpreta el BVH como un traversal completo, no altera tree ni inventa un blob embebido nuevo.

## Payload compacto y frontera pendiente

Para una importación física offline tipada bastan estos **datos geométricos**: blob4204 +XYZ876 +índices444 +material74 =5598 bytes. No es una medición de heap ni el tamaño final de un pack: faltan schema, descriptores/hashes y evidencia de Node/Mesh/subsets/material que el formato decida retener. No se necesita conservar DataStream1 de normales visuales, UV2 ni tangentes6. El compilador puede validar el CGF original y emitir spans inmutables compactos o geometría física canónica propia, conservando procedencia; no debe reconstruir un CGF falso ni afirmar que verifica el SHA original desde visuales omitidos.

Sigue separado el Node823 con matriz XY/YX bits `b43bbd2e`/`343bbd2e`. Estos helpers no aplican esa matriz. La selección simple/compuesta, su eventual aplicación y la colocación del brush deben cerrarse antes de admitir la referencia en escena. Nada de esta unidad convierte el pendiente en collider ni cambia 84/22/10. También siguen fuera del alcance World, selección final de ray hit, runtime materials→surfaces y estado MXCSR nativo.
