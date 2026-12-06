# Backend físico de navegación AA10 r575 — v1

El receptor estático de AI queda identificado como IPhysicalWorld/CPhysicalWorld, con ajuste this=0. En la DLL dedicada inspeccionada, los slots +0x150 y +0x200 apuntan a 351aa730 y 350964f0. CrySystem selecciona entre la DLL dedicada y normal mediante un byte runtime; esta investigación no observa su valor ni una Zone viva.

Inicio confirmado: 2026-12-06 22:48:51 UTC / 19:48:51 Chile. Investigación exclusiva; no habilita gameplay ni completa pathfinding.

## Identidad y procedencia

Todos los VA/RVA se interpretan exclusivamente con el SHA y base siguientes.

| Archivo | Bytes | Base | SHA-256 |
|---|---:|---:|---|
| cryaisystem_dedicate.dll | 2160640 | 31000000 | a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921 |
| cryphysics_dedicate.dll | 2192384 | 35000000 | b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20 |
| cryphysics.dll | 2231808 | 35000000 | c79bcc22c83f3986a2832797f60e14e2b421290a148df2eb375a781ac97f70ed |
| cry3dengine_dedicate.dll | 3164672 | 30000000 | 5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf |
| cryentitysystem_dedicate.dll | 1051136 | 32000000 | eadc46ff915dca687700aa15d7f3aa4892954336da5d65cb523918288ea3e413 |
| crysystem.dll actual, variante local modificada | 1420288 | 36500000 | 960eb685dfcb509fc78fe3dfefc23e4d08f5e5add6c53a31beb8c93ff006c88a |

CrySystem actual NO se clasifica como original intacta. Difiere en 27 bytes del archivo denominado crysystem.dll.20260803T031727Z.syscfg.bak, SHA 5252aa3889e8b188ed47061e9d7df6cee1eb3e9938b4a508601f97aeaf0f3f24, de igual tamaño. Se registraron los 27 offsets y ambos bytes.

Cada rango CrySystem usado — getters, vtable, loader de Physics y loader de AI — coincide byte a byte con ese backup. Esto acredita solamente esos rangos. No demuestra procedencia integral del backup, originalidad de toda la DLL ni estado runtime; cualquier conclusión dependiente de los 27 bytes o de procedencia no demostrada sigue pendiente. No se restauró ni cambió DLL alguna.

Evidencia: E:/AAEmu/rama_10/artifacts/zonego/native-navigation/physics-backend. El manifiesto system-backup-and-getters.v1.json conserva las diferencias y todas las comparaciones positivas.

## Cadena AI → entorno → receptor

En AI, CreateAISystem VA 3109fe8c / RVA 09fe8c llama a 3109fd6c / RVA 09fd6c. Ese inicializador limpia DAT_31209c98 y, si recibe sistema no nulo, obtiene el entorno por virtual +0x30 y lo guarda en ese global. El constructor 3107fd08 conserva el sistema recibido en AI+0x28.
Exports verificados: decompile-21578ce5a5.json, decompile-5739a5edcb.json y decompile-2d37f10f7d.json.

RTTI x64 de CrySystem vincula CSystem con ISystem en mdisp=0/pdisp=-1. Su vtable primaria es 3660e0c8 / RVA 10e0c8. El slot +0x30 apunta a 3650b3d0 / RVA 00b3d0: bytes 48 8d 41 50 c3, retorna this+0x50. Por tanto Env=CSystem+0x50.

El getter virtual +0x1e0 apunta a 365546e0 / RVA 0546e0: bytes 48 8b 81 c0 00 00 00 c3, devuelve el puntero de CSystem+0xc0.

El loader físico 365bc9e0 / RVA 0bc9e0 selecciona CryPhysics_dedicate.dll o CryPhysics.dll. Resuelve CreatePhysicalWorld mediante KERNEL32.GetProcAddress (IAT 36603460), llama con RCX=CSystem y guarda RAX en CSystem+0xc0: VA 365bca82, bytes 48 89 86 c0 00 00 00.

CSystem+0xc0 = (CSystem+0x50)+0x70 = Env+0x70.

El loader de AI 365bc820 / RVA 0bc820 resuelve CreateAISystem, carga RCX con el mismo CSystem, llama en 365bc8e4 y guarda AI en CSystem+0xd0. Esto enlaza el entorno compartido; no es sólo semejanza de nombres.

El selector de variante es ISystem virtual +0x368 → 3650b9c0 / RVA 00b9c0, que lee el byte CSystem+0xa01. No cero elige dedicated; cero o ausencia del sistema global elige normal. No se inventa el nombre de la función a partir de un header genérico. El valor runtime y la influencia eventual de modificaciones locales sobre su inicialización no se observaron.

Evidencia: system-rtti-vtable.v1.json, backend-iat-and-function-ranges.v1.json, system-ai-loader.asm, system-physics-loader.asm y sus verificaciones de bytes.

## Clase e interfaces del backend dedicado

CreatePhysicalWorld 351dfef0 / RVA 1dfef0 obtiene también el entorno por ISystem+0x30, pasa tamaño 0x5838 al callee allocator 351eb000 y hace tail jump en 351dff91 al constructor 350827b0 / RVA 0827b0.

El constructor escribe la vtable 351f0af8 en this+0: VA 3508280f, bytes 4c 89 1f. Instala tablas secundarias en +8/+16 y retorna el objeto base, MOV RAX,RDI en 35082eec.

La asociación de nombres se prueba mediante TypeDescriptor, CompleteObjectLocator, ClassHierarchyDescriptor y PMD; no solamente mediante strings.

| Subobjeto/interfaz | Ajuste this | Vtable |
|---|---:|---:|
| CPhysicalWorld / IPhysicalWorld | 0 | 351f0af8 |
| IPhysUtils | 8 | 351f0ac8 |
| CGeomManager / IGeomManager | 16 | 351f09e8 |

COL principal 351f5560 / RVA 1f5560: firma 1, offset 0, TypeDescriptor 352096e8 / RVA 2096e8 con nombre .?AVCPhysicalWorld@@. La jerarquía contiene .?AUIPhysicalWorld@@ en mdisp=0/pdisp=-1.

| Slot de IPhysicalWorld | Destino dedicado | RVA | Papel demostrado por caller |
|---:|---:|---:|---|
| +0x48 | 35096690 | 096690 | IGeomManager en this+0x10, o nulo si this es nulo |
| +0x150 | 351aa730 | 1aa730 | query empaquetada por AI como RayWorldIntersection(AI) |
| +0x200 | 350964f0 | 0964f0 | query usada por AI como PrimitiveWorldIntersection(AI) |

Estos destinos pertenecen exclusivamente al SHA dedicado b558…; no se reutilizan como RVA de cryphysics.dll normal. Identificar clase/interfaz no completa filtros ni todo el cuerpo de las consultas.

physical-world-rtti-vtable.v1.json conserva los bytes y la cadena RTTI. Las tablas secundarias se acotan antes de la siguiente tabla, sin atribuirles slots pertenecientes a otra interfaz.

## IDs de primitivas comprobados en la fábrica

IGeomManager+0x38 alcanza 3514b9f0 / RVA 14b9f0. Despacha IDs 0..6 mediante la tabla 3514bbb4, cuyos 28 bytes están conservados.

| ID de CreatePrimitive | Rama | Constructor | Vptr final | RTTI |
|---:|---:|---:|---:|---|
| 0 | 3514bae7 | 35075190 | 351ef8a8 | CBoxGeom |
| 4 | 3514baa6 | 35038c20 | 351ee968 | CSphereGeom |

La caja cacheada por passability AI usa CreatePrimitive 0, por lo que su clase queda demostrada. El fallback de suelo entrega centro XYZ+radio y argumento 4 a la intersección, coherente con la esfera de esta fábrica. No se presume por ello auditado todo el dispatcher de PrimitiveWorldIntersection ni sus excepciones/contactos/flags. No se empleó un enum externo de CryEngine.

Evidencia: primitive-ids-original-rtti.v1.json, primitive-factory-window.asm e id0/id4-constructor-prefix.asm. Las ventanas pueden incluir padding o tablas; las tablas se interpretan como datos, no como instrucciones ejecutadas.

## Geometría del mundo: hechos y fronteras

Se consultaron read-only los índices existentes de AI (37.143.760 bytes) y 3dEngine (49.857.619 bytes). No se importó Physics, CrySystem ni EntitySystem. Linux objdump produjo ventanas acotadas de sus PE; cada fila de bytes se comparó con el archivo fijado por SHA.

### Terreno

3dEngine 30159470 / RVA 159470 abre client/terrain/heightmap.dat y llama a 300d0d50 / RVA 0d0d50, que delega en 300e8fb0 / RVA 0e8fb0 sobre un árbol de nodos.

300e8fb0 carga rejillas: lee lado UInt16, solicita lado² elementos de dos bytes desde un offset de archivo conservado en el nodo, copia las muestras y recorre cuatro hijos. Quedan confirmados archivo, muestras y árbol.

No se cerró la llamada que registra todas esas muestras, materiales, agujeros y callbacks en IPhysicalWorld. Este hallazgo no convierte la interpolación Go en un raycast nativo equivalente.

### Objetos de celda, modelos y materiales

301637c0 / RVA 1637c0 abre client/object.dat. 30166870 / RVA 166870, identificado por C3DEngine::LoadOctreeObjectsOld, lee tablas de stat objects/materiales por 30164f60 y 30161ce0 y entrega instancias a 30228e90.

30161ce0 recorre entradas de 0x104 bytes con nombre en +4: carga modelos por 30120e40 y materiales por una interfaz +0x30. Esto confirma separación entre catálogo, materiales e instancias; falta completar cada registro/octree. No se identifica automáticamente esa tabla embebida con el formato del archivo independiente statobjs.dat.

El consumer identificado por CStatObj::Physicalize, 30049200 / RVA 049200, tiene camino non-compiled cgf physics y procesa tipos 0x1000/0x1001/0x1002 por 300483b0 / RVA 0483b0. Ese helper selecciona subsets por tipo — incluye 0x1100 como alternativa de 0x1000 —, reconstruye índices triangulares y bytes de material, crea geometría por IGeomManager+0x20, registra por +0x48 y la asocia al stat object.

La propiedad textual puede seleccionar box, sphere, cylinder, capsule o mesh y cambiar flags. No basta cargar una malla visual o fabricar una caja desde su bbox de render. La ruta CGF compilada y el significado completo de subtipos/flags siguen pendientes.

El consumer identificado por CBrush::Physicalize, 30111970 / RVA 111970, obtiene el mismo mundo mediante ISystem+0x1e0. Crea entidad por mundo+0xb0 con argumento tipo 1, guarda el retorno en brush+0x68, consulta geometrías del modelo por tipos 0x1000/0x1001/0x1002, las añade por entidad+0x58 y aplica parámetros de transformación/escala y flags por entidad+0x38. Es un enlace positivo de objeto colocado/modelo físico al mundo consultado por AI; no asigna nombres a bits por analogía.

Evidencia: engine-cab370ffdb.json, engine-73bc096ff4.json y engine-e13ba051e6.json, con manifests de instrucciones/datos/strings comprobados contra el PE.

### Ejemplo conservado de celda donante 406

Se reutilizaron 13 archivos ya extraídos de worlds/instance_training_camp_1on1_ga/cells/000_000/client. Todos coinciden en tamaño y MD5 con effective-native-index.tsv, SHA 4fd4c8daba2e03010db1e41838fd93a967397077c6aa0990615e3707018167ab.

Incluyen big_object.dat, brush.dat, entities.xml, leveldata.xml, material_list.dat, materials.dat, object.dat, statobjs.dat, terrain/cover.ctc, terrain/heightmap.dat, vegetation.dat, visareas.dat y shaderslist.txt. donor-cell-geometry-assets.v1.json conserva SHA-256 y cabeceras sin duplicar payloads.

statobjs.dat tiene 5892 bytes, SHA 637a91717d8226b48f04b20c69cf6493051d25d4503f1d8aacfc50198851e81c, y contiene 23 rutas CGF. Todas están en el índice, con 1.692.453 bytes indexados agregados. No se extrajeron CGF nuevos ni se afirmó que cada uno aporte colisión.

Entre los nombres hay proxy_box.cgf, arena_proxy.cgf, paredes, puertas, pilares y otros objetos. Los nombres no sustituyen inspeccionar geometría física. Esta celda es ejemplo 406 y no representa cobertura ni coste de una Zone 179 completa. Se confirma presencia de brush/statobjs/vegetation y otros archivos; sus decoders completos y todas las ramas de registro físico permanecen abiertos.

### Geometría dinámica y otros providers

cryentitysystem_dedicate.dll contiene literales CPhysicalProxy::PhysicalizeArea, CPhysicalProxy::PhysicalizeCharacter, Physicalize y PhysicalizeSlot. Quedaron fijados módulo, SHA y literales; el módulo no se importó ni se decompilaron esos consumers.

NPCs, personajes, doodads y estado dinámico requieren esa clausura y lifecycle propio. Agua/volúmenes, foliage on demand, agujeros y materiales tampoco se atribuyen a bits de 0x10107 sin recorrer su consumer.

## Qué falta para Go

Confirmado estáticamente: receptor e interfaces del backend dedicado, factory/constructor/vtables, enlace CSystem/Env/AI, archivos observados y caminos de creación/registro de geometría de stat objects/brushes.

Pendiente antes de equivalencia:

1. Cuerpos completos de 351aa730 y 350964f0 y delegados: filtros 0x10107/0x2000f, flags 3, entidades incluidas, contactos, prioridades y retorno.
2. Selección runtime de DLL y procedencia integral de CrySystem/backup. Los 27 bytes locales no amplían contratos.
3. Registro de terreno, materiales/agujeros, agua y callbacks.
4. Ruta CGF compilada, layouts/subtipos/índices/materiales y relación completa con object/brush/statobjs/vegetation, transformaciones e instancias.
5. Providers y lifecycle dinámicos de EntitySystem, más propiedades reales de agentes.

Esto no habilita movimiento waypoint ni completa pathfinding. No afirma ahorro, equivalencia funcional o aceptación runtime.

## Comprobación adicional solicitada: bbox de áreas

Por coordinación se exportaron 31091200 y 310430d0 para navigation_regression, conservados en native-navigation/decompile-14cdf9d6a6.json y decompile-9b62769f26.json, con manifests.

El primero construye bbox+0x50 recorriendo la lista; el segundo une min/max por componente con COMISS+JA y toma el último punto en igualdad. El equipo de regresión conserva el contrato/vector y límites IEEE/MXCSR en su documento. No se modifica aquí la primitiva Go.

## Verificación y cierre

Fin confirmado: 2026-12-06 23:10:26 UTC / 20:10:26 Chile.
Se aceptaron seis exports Ghidra sobre índices existentes: 13 funciones, 2617 instrucciones / 11233 bytes, 61 rangos de datos / 976 bytes y 59 strings / 1503 bytes. Los siete archivos objdump conservan ventanas acotadas y cada fila de bytes coincide con su PE fijado por SHA; los rangos CrySystem usados también coinciden con el backup nombrado.

Los documentos rules y physics anteriores conservan sus hashes. No hubo imports nuevos, copias de índices, ejecución de DLL, restauración de binarios, cambios de código/scripts/tests/Git/runtime ni servicios. Esta verificación es estática y no equivale a probar el backend en vivo.
