# Reglas nativas de navegacion AA10 r575 - v1

Estado: evidencia estatica confirmada; consultas y movimiento WaypointHuman siguen sin habilitarse.
Primera captura horaria de este subtrabajo: 2026-12-06 22:25:29 UTC (19:25:29 Chile). Trabajo iniciado antes de esa captura; no se conserva una hora mas precisa de inicio.

## Identidad y alcance

Target: `E:/AAEmu/rama_10/server/AAEmu`, rama `rama_10`, HEAD de partida `ee8faaf49233832d71a951f06cfc997128d984ee`; fork `Wingsjuankaa/AAEmu:rama_10`; padre obligatorio `AAEmu/AAEmu:client_version/zone-10.0.2_r575` (`78533663...`, informado por coordinacion).
Autoridad binaria: `zones/retail-zone-server-r575/Bin64/cryaisystem_dedicate.dll`, PE x86-64, 2,160,640 bytes, base `0x31000000`, SHA-256 `a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921`.
Todas las direcciones de este documento pertenecen exclusivamente a ese SHA; RVA = VA - base.

Evidencia en `E:/AAEmu/rama_10/artifacts/zonego/native-navigation`. Cada `decompile-*.json` citado tiene un `*-manifest.json` que verifica instrucciones, strings y rangos de datos exportados contra el PE original. El pseudocodigo conserva advertencias y prototipos inferidos: los anchos y condiciones decisivos se contrastan con instrucciones. Ghidra se ejecuto en Linux Docker con CPU 2, RAM 3 GiB, red deshabilitada, indice existente de 37,143,760 bytes montado read-only. No se ejecuto la DLL retail ni se copiaron clientes o runtimes completos. No se modifica gameplay, CI, servicios, ramas ni herramientas de analisis.

## Tipos confirmados y despacho

`CGraph::GetEnclosing` VA `310f9028` / RVA `0f9028` consulta tipo por posicion mediante vcall `CAISystem+0x368`, exige interseccion con la mascara admitida por el llamador y despacha a la region mediante `31049208` y su vcall `+0x18`. No convierte todos los nodos en triangulos.

La coincidencia entre selector `31049208` / RVA `049208` y etiquetas del profiler `3113433c` / RVA `13433c` confirma:

| Valor | Campo del gestor | Region |
|---:|---:|---|
| 2 | +0x08 | Triangular |
| 4 | +0x10 | WaypointHuman |
| 8 | +0x18 | Waypoint3DSurface |
| 0x10 | +0x28 | Flight |
| 0x20 | +0x20 | Volume |
| 0x40 | +0x30 | Road; carga original descrita en `3107be38` |
| 0x80 | +0x40 | Smart; el dispatcher GetEnclosing inspeccionado no lo incluye entre sus casos admitidos |
| 0x100 | +0x38 | Free2D |

El selector devuelve cero para 1. El constructor original confirma tipo 1 para el nodo first/safe inicial; conserva politica propia de enlaces y no se trata como triangulo ni como un waypoint humano. El cierre no autoriza omitir registros tipo 1 arbitrarios: ver contrato safe mas abajo.

El dispatcher aplica prioridad especial a region 0x40 cuando la mascara contiene 0x40: la prueba ocurre antes de la region encontrada si no contiene 0x20; si contiene 0x20, la region 0x40 se prueba despues de que falle la region encontrada. No es autorizacion para mezclar tipos en Go.

Evidencia: `decompile-b91cf136b8.json` y `decompile-4c41d74fb8.json`.

## Registro de nodo y resolucion de Navigation Modifier

`ReadNodes/apply` VA `31102c18` / RVA `102c18` copia 0x3c bytes del descriptor archivado. En VA `31102c89`, bytes `0f b7 74 24 60`, `MOVZX ESI,word ptr [RSP+0x60]`: el tipo ocupa uint16 en offset 56 del registro; no es byte mas padding semantico desconocido.

Para nodos tipo 4 u 8:

- Inicializa buildingID runtime, nodo+0x38, en -1.
- Copia el nibble bajo del byte de flags a subtype runtime, nodo+0x3c.
- Llama `31133d7c` con posicion runtime nodo+0x18. Tipo 4 busca area MissionType 0; tipo 8 busca area MissionType 4. La expresion decompilada `-(tipo!=4)&4` se confirma por `NEG/SBB/AND 4` en `31102d9f..31102dab`.
- Del area encontrada toma +0x14 como buildingID. En `31102db9` bytes `8b4014`, y `31102dbc` bytes `894638`, lo escribe al nodo+0x38.
- No usa `Node.Index` archivado como buildingID. Si el area no existe o su ID queda negativo, emite diagnostico de AIPoint fuera de Navigation Modifier.
- Subtype 3 inserta el nodo en el mapa graph+0x1c0; subtype 3/4 en graph+0x1e0; flag archivado 0x40 en graph+0x200. Los nombres funcionales de estos mapas no se asignan por intuicion.

`31133d7c` / RVA `133d7c` recorre el conjunto de areas: exige MissionType exacto y pertenencia por `31133d2c`. Areas sin ID valido reciben un ID del asignador `31048f18`; el loader global tambien sustituye el ID leido del archivo. Por tanto, ID archivado, ID runtime y numero de nodo son contratos separados.

`31133d2c` / RVA `133d2c`: si Height > 1e-5, exige MinZ <= z <= MaxZ; luego realiza pertenencia XY por `3102d2b4` / RVA `02d2b4`, con bbox [min,max) en X/Y y cruce de rayos. No se sustituye este criterio por nearest-node. Epsilon original: VA `311cfde8`, bytes `ac c5 27 37`.
Evidencia: `decompile-4ed62a6282.json`, `decompile-b91cf136b8.json`, `decompile-12b97fa468.json`, `decompile-94ee09e747.json`.

## WaypointHuman: condiciones de GetEnclosing

Consumer identificado por literales originales: VA `311b9a88` / RVA `1b9a88`.

1. Consulta tipo/edificio por posicion, con mascara 4. buildingID negativo produce cero.
2. Busca el area mediante `310498e8 -> 31133c7c`. Area inexistente produce cero.
3. Obtiene propiedades del agente, o usa el bloque default `311ff070` si el actor es nulo.
4. Obtiene posicion de suelo por `3100e424`, con mascara 0x10107. Fallo de suelo produce cero. Es una consulta fisica, no interpolacion de heightmap.
5. Obtiene candidatos tipo 4 desde el indice espacial. `311bc9d0 -> 311bc904` elimina candidatos de otro edificio o cuya cadena de links no supera la prueba de radio `3104fb18`; subtype 6 tiene trato especial y se conserva por ese filtro.
6. Si la lista local queda vacia, recorre todos los nodos tipo 4 del edificio y aplica de nuevo la prueba de enlaces/radio. Si tampoco encuentra nodos, retorna cero.
7. En seleccion normal omite subtype 6, calcula `dx^2 + dy^2 + (2.5*dz)^2`, conserva nearest y ordena candidatos. Multiplicador 2.5 en `311d06d0`, bytes `00 00 20 40`; instruccion `311ba134: f30f590594650100`.
8. Prueba candidatos ordenados, hasta `ai_LimitNodeGetEnclosing` (default 30), y exige `3100c174` no-cero antes de retornar el candidato. `311ba2e0: e88f1ee5ff` confirma la llamada.
9. Si todos fallan, un booleano recibido del llamador permite retornar nearest; si no esta habilitado, retorna cero. `311ba429..311ba435` confirma `NEG/SBB/AND` sobre ese booleano y el ID nearest. Este fallback no demuestra transitabilidad.

La cvar se registra en `3104b3c8` / RVA `04b3c8`, default 30, flags 0x82, guardada en CAISystem+0x658. WaypointHuman lee exactamente +0x658. Esto limita pruebas de candidatos de GetEnclosing; no equivale a MaxVisited del pathfinder Go.

Suelo `3100e424` / RVA `00e424` y passability `3100c174` / RVA `00c174` estan exportados. El segundo puede obtener suelo en ambos extremos, arma una primitiva con propiedades del agente y llama al motor fisico con literal `PrimitiveWorldIntersection(AI)`. Faltan la clausura de primitivas, filtros de colision y defaults para una implementacion equivalente. No hay permiso de convertir el resultado en una linea XY libre por defecto.
Evidencia: `decompile-4ed62a6282.json`, `decompile-ab162187d4.json`, `decompile-4c41d74fb8.json`, `decompile-12b97fa468.json`.

## Layout nativo de areas y frontera de variantes

Loader global `3107ab58` / RVA `07ab58` lee uint32 version y rechaza valores <21; el mensaje indica expected 22. No contiene un limite superior 22. Esto no prueba compatibilidad de todas las versiones futuras.

`3107be38` / RVA `07be38` construye `%s/areas%s.bai`, lo carga antes que vertices/net y construye tambien net, verts, v3d, fnav, roadnav, waypt3Dsfc y free2d. En el loader global, modo editor==1 lee solamente Forbidden Area; modo distinto de 1 sigue la secuencia completa:

Forbidden Area -> Navigation Modifiers -> Designer Forbidden Area -> Forbidden Boundary -> Npc Roaming Area -> Extra Link Costs -> Dynamic Triangulation -> Designer Paths -> Shapes -> Npc Combat Area.

La variante espacial esta confirmada por `CPathfindingManager::LoadPathGraph`, VA `31149ce4` / RVA `149ce4`: construye `%s/paths/%03d_%03d/` y luego `areas%s.bai`, `verts%s.bai`, `net%s.bai`. Invoca `31149764` (areas), `311a2ac4` (vertices) y `31103e58` (net), en ese orden.
El offset recibido por los tres es `(blockX - configOriginX*4)*256`, analogo Y. El significado externo de configOrigin requiere el contrato de instancia; no sumarlo automaticamente al World otra vez.

Reader espacial `31149764` / RVA `149764`: rechaza version<21 y consume exactamente cuatro secciones, cada una con uint32 count: ForbiddenArea -> NavigationModifiers -> DesignerForbiddenArea -> ForbiddenBoundary. Se detiene despues de la cuarta y no comprueba EOF. El writer espacial `31059e38` / RVA `059e38` escribe version22 y esas mismas cuatro secciones. La parada tras cuatro secciones tiene evidencia original; no depende de la politica C# ZoneId==0. Una exigencia de EOF estricto del decoder Go seria politica adicional de laboratorio, no check observado en este reader.

El reader espacial usa `31149264` para shapes y `31149494` para modifiers. Sustituye el buildingID leido por un ID de `31048f18` antes de insertar un nombre nuevo; los nombres ya existentes no se duplican. Ambos helpers estan exportados con bytes verificados en `decompile-f4ff6380f0.json`: el modifier repite exactamente los anchos del global, y el shape conserva nameBytes<1024, pointCount<=10000 y suma offsets a X/Y manteniendo Z. Evidencia de secuencia y caller: `decompile-110cdbbe50.json`, `decompile-978bccaf3a.json`.

El writer de modifier `3104efd8` / RVA `04efd8` confirma la secuencia de anchos del layout global de abajo, sin inferencia del lector C#: escribe los dos primeros campos como int64 obtenidos por extension de signo de sus int32 runtime. Escribe puntos locales restando `blockIndex*256` a X/Y. El writer de shape `3104e118` hace la misma resta; no altera Z.

ReadForbiddenArea `3105b558` / RVA `05b558`: uint32 nameBytes + bytes[nameBytes] (limite original <1024), uint32 pointCount (<=10000), pointCount * float32[3]. No es suficiente una lectura que llegue a EOF sin demostrar los campos.

ReadNavigationModifier `31060ab8` / RVA `060ab8`, para versiones 21/22, despues del nombre:

| Secuencia | Ancho archivado | Destino runtime / interpretacion confirmada |
|---|---:|---|
| MissionType bruto | 8 | Low uint32 -> area+0x18; writer extiende signo de int32 |
| WaypointConnections bruto | 8 | Low uint32 -> area+0x28; writer extiende signo de int32 |
| Altered | 1 | boolean -> area+0x2c |
| Height | 4 | float -> area+0x08 |
| NodeAutoConnectDistance | 4 | float -> area+0x0c |
| MaxZ | 4 | float -> area+0x04 |
| MinZ | 4 | float -> area+0x00 |
| BuildingID archivado | 4 | int -> area+0x14; el loader lo sustituye despues |
| LightLevel | 1 | byte -> uint32 area+0x24 |
| PointCount | 4 | uint32 |
| Points | count*12 | float32 XYZ; parametros del helper pueden sumar offsets XY |

El helper admite rama version<17 con un float adicional despues de Height, pero el loader inspeccionado no alcanza esa version. LightLevel se lee cuando version>=18.
El loader global pasa offsets XY cero. El primer y segundo campo son lecturas reales de 8 bytes, aunque el destino solo conserva 32 bits. El C# actual conserva la longitud agregada, pero sus campos `i32 MissionType, i32 WaypointConnections, byte Altered, float junk, float junk` NO describen esa secuencia. No usar sus valores como prueba nativa.

Evidencia: `decompile-12b97fa468.json`, `decompile-94ee09e747.json`, `decompile-7895a978e9.json`.

## Nodo first/safe confirmado

`31103988` busca archivedID 1 en el mapa de IDs y reasigna graph+0x28 (puntero safe) y graph+0x30 (ID runtime), ademas de otros cursores.
`310ff348` / RVA `0ff348`, Connect, rechaza un segundo enlace al nodo safe/first. Al existir una conexion de triangulo permite enlazar el safe con ese triangulo y actualiza el cursor.
`31100cf8` / RVA `100cf8`, Validate, comprueba un unico enlace al first/safe y usa mascara 0x1fe para recorrer las otras clases.

Constructor `31103f18` / RVA `103f18` instala vtable `311e5c50`, prepara Vec3(0,0,0) y llama CreateNode con tipo 1: `3110406b: 418d5101` carga 1 en EDX, y `31104072: e881dfffff` llama `31101ff8`. Guarda el ID en graph+0x30 y el puntero en graph+0x28; inicializa linkhead en cero. Factory `3110b3b8` / RVA `10b3b8` maneja explicitamente tipo1 y llama al inicializador base con ese tipo.
Confirmado: tipo 1 es la clase del safe inicial, y archivedID1 selecciona el safe cargado por el full-reader. No se demuestra que un nodo tipo1 extra, con otro archivedID o topologia arbitraria, sea valido. Un perfil completo puede representarlo de forma especial despues de validar ID/tipo/enlaces; no incorporarlo como cara triangular ni transito normal.
Evidencia adicional: `decompile-cd4fcfc155.json`, `decompile-e5a511a21a.json`, `navigation-original-ranges.v1.json`.
Evidencia: `decompile-4ed62a6282.json`, `decompile-c42b459175.json`. El tercer export de este ultimo conjunto se resolvio a funcion contenedora `31133eac`; no se usa para la conclusion safe.

## Diferencia con el laboratorio Go

`AAEmu.ZoneGo/internal/geometry/navmesh.go` conserva un perfil triangular: tipo 4 y enlaces incidentes quedan como barrera no soportada; otros tipos desconocidos abortan la construccion. Es una limitacion de cobertura, no prueba de que el original prohiba esos enlaces.
En el snapshot inspeccionado, el buscador usa ubicacion por triangulo XY, coste geometrico por centros/portales, MaxVisited por consulta, radio positivo, MaxPassRadius archivado, ancho de portal >=2*radio y margen a bordes. Esas decisiones no se identifican aqui con las reglas completas originales.
`internal/entity/lab_navigation.go` exige lote explicito de metas, bloque/celda compatible, ruta <=100, duracion acotada y offset vertical inicial <=2. Son politicas de laboratorio. Heightmap mas offset constante no cierra la consulta de suelo original ni la colision contra modelos/estado dinamico.

No se han cerrado costes nativos completos, agua, colision dinamica, volumen vertical, smoothing/BeautifyPath, enlaces especiales, entradas/salidas ni orden de desempates. No se afirma ahorro de recursos ni equivalencia funcional.

## Proximos consumidores

1. Validacion del decodificador espacial contra bytes reales y corpus versionado, sin habilitar consultas fisicas.
2. Asignador de buildingID y orden de carga para relacionar areas con nodos sin confundir IDs archivados/runtime.
3. Perfil completo con safe representado por separado, validando el contrato ID/tipo/enlaces antes de ampliarlo.
4. Consultas originales de suelo y PrimitiveWorldIntersection, propiedades del agente y filtros fisicos antes de permitir WaypointHuman.
5. Consumers de ruta, links, costes, smoothing y transiciones entre regiones antes de declarar navegacion original completa.

Este documento permite un decodificador de datos con identidades y campos exactos; no habilita gameplay.

Indice reproducible de exports aceptados: `navigation-rules-evidence.v1.json`. Verifica hashes de exports y herramientas vigentes, y todos los manifests de instrucciones/strings/datos.

## Regresion solicitada del exportador previo

Comando `InspectAa10ZoneGoSpawnerNative.py --addresses 393654b0 3933ed40`: pasado, sin sobrescribir una clave de aceptacion anterior.
Evidencia: `E:/AAEmu/rama_10/artifacts/zonego/native-population/decompile-5db63b33ab.json` y su manifest; SHA binario `8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`.
Verifico 2 funciones, 166 instrucciones / 687 bytes, 8 rangos de datos / 128 bytes y 8 strings / 299 bytes contra el PE original. Proyecto read-only; ninguna DLL ejecutada ni copia de proyecto/cliente.
Este check prueba compatibilidad del exportador con esa seleccion anterior; no amplia la semantica de navegacion de este documento.

Fin del subtrabajo y reloj confirmado: 2026-12-06 22:39:36 UTC (19:39:36 Chile). Referencias de exports, hashes de herramientas y ausencia de corrupcion de texto verificadas en Linux Docker. No se hicieron commits, push, despliegues ni cambios de rama.
