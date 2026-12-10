# Continuidad ZoneGo

Actualización: 2026-12-08. Objetivo autónomo activo por indicación explícita del usuario.

## Entregado en el primer incremento

- Inventario reproducible: 133 opcodes WZ y 53 ZW en fuente. Incluye nueve ZW
  adicionales presentes como literales en `CombatRelay`, fuera de `ZwOpcodes`.
- Contrato explícito `transport-lab-v1`, codec Go con límites de frame y cuerpos,
  campos firmados/u64 y conservación de feature bits.
- Exportador de tres fixtures con fuentes C# de producción enlazados y hash de
  Commons. Fixtures sintéticos, no capturas nativas.
- Sesiones aisladas por Zone/instancia dentro de un worker, cierre coordinado,
  negativos de mensajes desconocidos, join inválido/repetido y cancelación.
- Imagen estática Linux/Docker, usuario sin privilegios; smoke con ocho joins y
  dieciséis heartbeats, sin red externa, puertos publicados ni `ZoneLoaded`.
- Wrapper `Scripts/Test-Aa10ZoneGo.ps1`: pruebas, vet, fuzzing, build y smoke en
  contenedores. Logs y manifiesto latest se reutilizan.

Validación vigente: `E:/AAEmu/rama_10/artifacts/zonego/validation-latest.json` y
`validation-latest.log`. La ejecución inicial en Go 1.25.10 hizo 258.111 casos de
fuzz de framing y 247.324 de JoinResponse; la ejecución completa en Go 1.27.4 hizo
184.661 y 201.449 respectivamente, sin fallos. Estas cifras describen ejecuciones,
no cobertura completa ni equivalencia de gameplay. Tests y vet pasaron.

El contexto Docker medido fue de 27,24 kB. No se copiaron clientes, SQLite ni
runtimes completos. Cachés y salidas pequeñas se guardan bajo `artifacts/zonego`;
no se limpiaron imágenes/volúmenes ajenos. El stack del juego y la Zone nativa
existente conservaron su lifecycle durante este incremento.

## Segundo incremento: datos compartidos

ZG-005 en progreso. Se implementaron compilador de una proyección parcial y loader
Go inmutable: cinco tablas, todas sus columnas/filas y nulls; no es todavía la
clausura completa de contenido. Ver [formato y verificación](catalog-format.v1.md).

- 67.848 filas, 142 columnas; paquete de 22.575.432 bytes (21,53 MiB).
- Dos builds idénticos y un único paquete final conservado. SQLite original
  montada de sólo lectura, sin copias completas de cliente o base.
- Loader con SHA esperado obligatorio y una asignación acotada de datos.
- Inspector en contenedor `scratch`, UID 65532, límite 128 MiB y montaje read-only:
  una instancia del catálogo referenciada desde 16 contextos de prueba.
- Comparación de 426 valores en 15 filas contra la SQLite original: coincide.
- Tests Python y Go, vet y fuzzing de los tres parsers pasan. Se corrigieron la
  lectura repetida por columnas y los permisos del archivo temporal publicado.

Validación conjunta reproducible: `Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog`.
El inspector es `aaemu10-zonego:catalog-lab`; el worker de transporte sigue siendo
`aaemu10-zonego:lab`. Ninguno sustituye al motor nativo. Los 16 contextos no son
Zones simuladas y los 21,53 MiB no son una predicción de memoria por Zone.

Se localizaron extracciones existentes de `netmission0.bai` v55 (180.060 bytes),
`vertsmission0.bai` v2 y `heightmap.dat` de la escena retail donante 406. Se usarán
para el siguiente spike de formato sin volver a extraer ni copiar el cliente.
El benchmark de comparación funcional sigue orientado a la Zone conocida 179.

## Tercer incremento: lector portable de navegación

ZG-006 en progreso. NetMission v55 se decodifica en Go sin un grafo de objetos
por nodo. Se reutiliza el buffer verificado y un índice compacto; los accesores
son de sólo lectura. Ver [spike de geometría](geometry-format-spike.v1.md).

La extracción existente de 406 contiene 939 nodos y 2.811 enlaces. El hash de
la proyección completa leída por Go coincide con C# y con el input observado:
`d3f4b7870fe1d8ae8b6fd5fe3fcd3a029d1d768f278e94a51b476c589e0d181d`.
Pruebas de truncados, referencias, versiones, flags y floats, vet y fuzzing
pasaron. El inspector usa `scratch`, UID 65532, límite 64 MiB y montaje read-only.
No hay todavía pathfinding, colisión o simulación de NPC.

El primer incremento está guardado y subido a `origin/rama_10` como `94705a0a9`.
Los cambios previos ajenos permanecen fuera de ese commit. Las implementaciones
experimentales no han sustituido servicios existentes.

## Cuarto incremento: World real privado y bootstrap

Todo el runtime nuevo corre en contenedores Linux. `PrepareAa10ZoneGoLab.py`
genera un perfil privado sin Login, sin puertos publicados y con DB nueva;
comparte inputs grandes mediante montajes read-only. No clona bases o clientes.
Ver [contrato y operación](world-bootstrap-lab.v1.md).

La prueba real de 30 segundos verificó desde ambos extremos:

- Un worker Go, dos sesiones independientes: Zone 178/0 y 179/0.
- 124 facciones y 2.883 filas de relaciones por sesión, chunks completos,
  lista persistente de spawners y reloj recibidos.
- World observa ambas sesiones `Joined`, latidos recientes y `LoadedAtUtc=null`.
- Al terminar, el registro de sesiones queda vacío; cero jugadores antes/después.
- Tráfico periódico `WZGimmickMovement` antes de `ZoneLoaded` identificado en
  productor C# y decodificado con límites, sin crear objetos ficticios.

Ocho fixtures sintéticos invocan los encoders C# existentes por reflexión,
sin copiar sus assemblies transitivas ni iniciar servicios. Tests, vet y cinco
fuzzers pasan; validación conjunta con catálogo, geometría y World real:
`Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog -WithRetailGeometry -WithWorldIntegration`.
Evidencia privada latest en `artifacts/zonego/bootstrap/world-proof-latest.json`.

El primer arranque del World descubrió seis tablas persistentes ausentes en el
SQL inicial. El updater marca migraciones históricas como instaladas en una base
nueva. Se añadieron exactamente las definiciones ya existentes en las migraciones,
y se validó el inicializador en MySQL 8.0.36: 156 tablas, incluidas las seis.
Sólo se modificaron bases privadas propias. Regresión de cobertura en CI.

## Geometría real de 179

El lector AAPak nuevo extrae sólo entradas explícitas, con límites por archivo y
total, montando el paquete de 68.963.258.880 bytes de sólo lectura. Se extrajeron
cinco assets de navegación/terreno, 664.672 bytes en total; verifica MD5 de cada
entrada, SHA-256, tamaño/fecha/footer del paquete sin recalcular el hash de 69 GB.

La navegación real está en bloques `paths/061_060`, no en `zone/179`. El consumidor
C# compone 4x4 bloques por celda; su origen es `pathX*256,pathY*256`. NetMission
real contiene 78 nodos y 218 enlaces. La proyección completa C#↔Go coincide:
`3b1e5b43c945ba964b5ff930f3bd08a111a8bfbbb64ee4d28fb0bf276f5aa758`.
SHA del input: `5368fe01d67ca96639ccc4ab3e3e5615a36c0238baea7655d54a307afbf1a5cf`.

## Quinto incremento: muestras y consultas de terreno

ZG-006: heightmap v24/node5 leído sin expandir rejillas ni crear matriz de celda
adicional. Coinciden con el lector C# los 341 nodos y 271.968 muestras originales,
interceptadas antes de su conversión. Hay consultas bilineales locales analíticas,
índice de 256 hojas, negativos, cero asignaciones por consulta y fuzzing.
La prueba de 100.000 consultas comparte un único buffer entre 16 contextos.
Buffer e índice de registros: 581.581 bytes; no es una medición de Zone funcional.
Se conserva explícita la diferencia con la cuantización/upscale del C# actual.
Ver [formato, política y evidencia](terrain-source-surface.v1.md).

## Sexto incremento: ciclo de NPC reales

ZG-007 en progreso. Un worker Go usa un catálogo compartido y registros mutables
separados para 178/0 y 179/0. Se propusieron cuatro placements point reales desde
sus npc_spawners.g y la SQLite original. World asignó cuatro IDs distintos y
devolvió sus snapshots completos. El parser Go conserva identidad, recursos,
equipo compacto, apariencia, buffs y metadata, con rechazo de variantes desconocidas.

La API confirmó dos unidades por sesión, luego cero tras las retiradas explícitas
y antes de la desconexión. El registro final quedó vacío, sin jugadores ni
ZoneLoaded. Tests demuestran aislamiento de HP/morphs/retirada entre registros que
comparten contenido. Hay fixtures C# reales del serializador para cuatro tipos
de apariencia y aceptación del request por el parser ZW. Ver
[contrato, evidencia y pendientes](npc-lifecycle-lab.v1.md).

No hay aún movimiento, AI, activación completa de áreas/grupos ni equivalencia de
población. Las variantes pendientes fallan explícitamente; no se ocultan con
feature flags globales. La memoria de este perfil no se vende como ahorro de
una Zone funcional. Prueba: `Scripts/Test-Aa10ZoneGo.ps1 -WithWorldIntegration -WithNpcIntegration`.

## Séptimo incremento: movimiento visto por World

Codec Go UnitMoveType contrastado byte a byte con seis variantes C# de producción,
incluidos flags y campos opcionales. Posiciones y recursos observados desde un
endpoint World de sólo lectura, por dueño Zone/instancia y con límites.

La imagen privada se recompiló desde Git confirmado + cinco archivos propios,
excluyendo ediciones C# ajenas pendientes. Sólo se recreó ese World aislado.
Las dependencias coinciden con la base; cliente y SQLite permanecen read-only.

Cuatro NPC avanzaron 2 m mediante ocho pasos y una sola parada. La API confirmó
el desplazamiento y la parada, la retirada anterior a desconectar y el contador
global de mirrors de vuelta al valor inicial. Una barrera de nonce evita tomar
como inicial una foto tardía. No hay timers por NPC ni stands repetidos.
Ver [evidencia, límites y reproducción](movement-world-proof.v1.md).

Es movimiento programado de contrato, sin ruta aceptada contra colisión/AI.
ZG-007 continúa en progreso y el ahorro funcional de memoria sigue sin medirse.

## Octavo incremento: rutas sobre geometría retail

El lector de vértices coincide completamente con C#. En el bloque 061_060 de la
escena 179 se validan 78 triángulos, 48 vértices y 218 portales dirigidos. Hay
consultas 2D conservadoras por centros/portales con radio explícito, margen de
contorno y presupuesto de búsqueda, sin duplicar buffers por consulta.

Tres contenedores Linux independientes produjeron idénticos resultados para
6.084 consultas. Pasan negativos, rodeo de huecos, aislamiento concurrente y
fuzzing. El límite de 64 MiB del inspector no representa coste de Zone funcional.
No se afirma paridad nativa ni colisión de modelos/altura libre. Ver
[política, evidencia y reproducción](triangle-navigation-lab.v1.md).

## Noveno incremento: rutas y relieve vistos por World

Dos placements reales de 179 utilizan modelos/stance de las tablas originales,
un mesh y un heightmap compartidos, con planificación posterior al snapshot de
World. Recorren portales dirigidos, siguen las variaciones del terreno conservando
su desfase inicial y emiten una parada al llegar. La API verifica metas, altura,
recursos y retirada sin mirrors huérfanos.

Se incorpora la proyección compartida de tres tablas de movimiento y lectura de
rejillas 5×5. El nuevo bloque contiene navegación mixta: se informa la exclusión
pendiente de nodos tipo 4 y sus enlaces. No se reduce el alcance final a esa
proyección. Ver [clausura, pruebas y pendientes](npc-path-world-proof.v1.md).

## Décimo incremento: memoria temporal de navegación

El planificador reutiliza un espacio acotado por lote, cola con un registro por
nodo y resultados sin alias con el espacio mutable. En tres ejecuciones de un
lote sintético de 500 trabajos sobre dos inputs retail, las asignaciones bajan
de 21.769.199 a 164.176 bytes y el tiempo mediano de 61,085 a 55,472 ms. Las firmas
de todos los resultados permanecen iguales. El coste de crear el espacio y
retener los resultados está incluido.

La integración ya usa esta ruta en el worker. No son 500 NPC simulados ni una
medición de RAM de Zone funcional: ZG-008 sigue pendiente. Ver
[método, cifras, límites y reproducción](navigation-query-cost.v1.md).

## Undécimo incremento: escena y población ordinaria real

Se conservan los 329 placements, 950 puntos, 571 triángulos y 23 paths de la
escena 179 y se comparan todos sus campos con una proyección independiente.
El plan deriva 260 solicitudes ordinarias desde escena y catálogo compartidos,
con ledger explícito de los otros 69 placements. No convierte candidatos o
vértices en actores adicionales ni afirma soporte de áreas/grupos.

La primera carga encontró equipo completo en slot 27 y una carrera en el cierre
World que dejaba 78 mirrors huérfanos. Se amplía el codec con fixtures reales del
serializador C# para cuatro slots y tres variantes. Una vida útil por conexión
serializa la creación con la limpieza y cubre el cierre reentrante. La regresión
con la imagen defectuosa vuelve a fallar a mitad de ráfaga y deja cero huérfanos.

La carga corregida creó y retiró 244 NPC y contabilizó 16 rechazos World, con
identidades de rechazo y poses enlazadas a la fuente; las ventanas World pueden
variar el reparto. El harness distingue dueño de sesión de Zone espacial y
contrasta todas las poses con los sectores XML; conserva el placement 27083 en
origen local cero, espacialmente 221 y propiedad de la sesión 179. Sólo se actualizó el World Docker privado, excluyendo cambios
ajenos. No se ha medido todavía ahorro con simulación funcional equivalente.
Ver [contrato, fallos conservados y reproducción](npc-population-lab.v1.md).

## Duodécimo incremento: áreas, pesos y grupos en el nacimiento inicial

Se reconstruyen los índices de bucket desde 17 procedimientos nativos r575,
con dos exportaciones Linux idénticas y 2.511 instrucciones verificadas contra
el PE real. No se ejecuta la DLL ni se copia el proyecto Ghidra. Se cierran
loaders de grupos, flags de líderes, offsets y selección por déficit.

El nuevo perfil deriva 485 unidades de población / 527 actores desde 312
placements estáticamente activos, con las 50 áreas y 19 instancias de grupo.
Permanecen explícitos 16 casos temporales y uno de activación por señal.
El registro admite anuncios legítimamente repetidos, conserva su ocurrencia
interna y sólo acepta IDs de actor de World; no fabrica índices por criatura.

World creó y retiró 511 NPC, rechazó 16 solicitudes y dejó cero huérfanos.
Se comprueban IDs, templates, XY, sectores y expansión de los 61 hijos de grupo.
Las reglas de AI/aggro/respawn y colisión todavía no están aceptadas; tampoco
el ahorro de una Zone funcional. Ver [contrato, decisiones y reproducción](initial-birth-lab.v1.md).

## Decimotercer incremento: predicados temporales nativos

Se implementó la vista por valor `SpawnerTime` y sus predicados float32 de
aparición/retirada, más replay offline en Go/Linux. Se contrastaron los 22.982
spawners y 73 combinaciones de horario/activación en 27.561 muestras. El horario
de retirada es independiente del fin de aparición; se conservaron los límites,
medianoche, hora literal 24, umbral nativo de retroceso de -0,1 h y redondeos.

Once funciones nativas exportadas dos veces idénticas; 1.340 instrucciones /
5.391 bytes, 46 rangos de sólo lectura / 736 bytes y 25 strings completos /
1.594 bytes contrastados contra PE.
El tooling detecta además cambios de fuente durante el análisis y verifica
referencias a cabeceras PE. Los negativos incluyen constantes alteradas y rangos
sin respaldo. El módulo añade el undécimo fuzzer y un fixture mínimo de precisión.
Véase [contrato, evidencia y reproducción](spawner-time-predicates.v1.md).

Esto no activa los ciclos temporales del worker: permanecen excluidos sus 16
placements temporales y uno inactivo. La integración del reloj, colas, señales
y recuperación/respawn sigue pendiente. Ningún NPC adicional se declara aceptado
por haber validado un predicado. Todos los ejecutables, análisis y pruebas nuevos
corren en contenedores Linux; el host sólo orquesta y conserva el escritorio.

Pase final del 6 de diciembre: 17 etapas verdes, once fuzzers, bootstrap real
178/179 y regresión de 527 solicitudes: 511 NPC creados/retirados, 16 rechazos
contabilizados, cero sesiones o mirrors huérfanos. Worker de laboratorio
`sha256:0bd0ab910d3f4b160154671a3e5a6f83f62e3793c292b6ed73407aafd5226b49`;
World privado conserva su imagen `8f24dfdc…`. No se reinició el World ni el stack
normal. El pase anterior fue descartado por una edición de test durante el replay;
el pase final se hizo con fuentes estables y trazabilidad verificada.

## Decimocuarto incremento: codec y frontera del reloj antes de la pausa

Se cerró el codec de tres mensajes WZ de reloj y dos cuerpos ZW, con fixtures C#,
truncados/no finitos y un duodécimo fuzzer (189.815 casos). Tests/vet de todo el
módulo Go pasaron en Docker. El codec aún no tiene consumidor en el worker.

Se siguieron callbacks nativos hasta setters/getters, corrección de hora simple,
aplicación detallada y el constructor del spawner (hora anterior inicial cero).
La autoridad consultada por x2game es `TimeOfDayManager`, separada de los perfiles
visuales `CTimeOfDay`. El motor de servidor exacto se analizó en Linux Docker;
su índice propio de un solo módulo ocupa unos 47,5 MiB y se reutiliza de sólo
lectura. No se ejecutaron DLL ni se copió el proyecto original ni el runtime.
Véase [frontera, evidencias y punto de reanudación](clock-contract-frontier.v1.md).

Falta cerrar avance/tick del manager, timers, señales y la integración de los
ciclos temporales. No se despliegan esos huecos como capacidad aceptada. Se
conserva el runtime de laboratorio previo; no se reinicia el stack normal.

## Decimoquinto incremento: reloj World integrado en un perfil Go

`world-clock-lab-v1` aplica los tres mensajes de reloj y avanza desde un ancla
monotónica, con hora/velocidad de World como autoridad. Se conservaron corrección
simple, reseed detallado, pausa y UTC independiente. Hay pruebas de atomicidad,
medianoche, frecuencia de muestreo y cero asignaciones por muestra, además de
consumo/cancelación en el bucle TCP del worker. El nuevo fuzzer de estado se suma
a los doce previos. La integración no crea NPC ni publica readiness/reportes ZW.

Validación final: 17 etapas verdes, trece fuzzers, bootstrap privado 178/179 y
regresión de 527 solicitudes (511 creados/retirados, 16 rechazos, cero huérfanos).
La captura independiente final utilizó el ELF de la imagen de laboratorio
`sha256:d4dea3762fbef551599749f56b0fd8ba6a28707196512d2d7cfc8ef82fc85a92`.
Las fuentes quedaron estables durante las pruebas. El World privado anterior
se inició después de comprobar su imagen y su base, sin reconstruirlo ni tocar
el stack normal. Artefactos en `zonego/clock-world`; objetivo completo activo.

La captura TCP independiente pasó con dos Zones reales de laboratorio: 178/179.
Se verificaron cuerpos WZ, velocidades, identidad de sesión, salida limitada a
Join/heartbeat y cierre limpio. El capturador rechaza huecos/retransmisiones
contradictorias; sus dos fallos iniciales de tooling no se aceptaron como evidencia.
Véase [contrato, decisiones y alcance](world-game-clock-lab.v1.md).

El avance Go se define desde el contrato World actual (período 0..24), con
redondeos explícitos y sin integrador de presentación. El nuevo análisis nativo
de seis funciones mostró que el slot `+0x20` del manager restaura su hora después
de presentar: no cierra el tick nativo. Esa frontera y los demás períodos siguen
pendientes; no se presenta el modelo Go como réplica de ese integrador.

## Decimosexto incremento: generaciones independientes de spawns

El registro reutiliza slots sin retirar la población completa. Cada slot tiene
generación interna y barrera de respuesta pendiente; una creación que llega tras
su retirada se elimina inmediatamente. Se conserva un único ID retirado por slot
para controles posteriores de facción/vuelo y se admite el reciclaje de IDs World.
No se acumula un historial de actores/generaciones ni hay timers por NPC.

Prueba real privada de Zone 179: 539 solicitudes, 523 creaciones/retiradas y 16
rechazos. Se repusieron tres veces un NPC y un grupo de tres, observando las cuatro
generaciones por slot desde World; 507 NPCs conservaron sus IDs. Cero huérfanos
al cerrar. Los grupos usan IDs runtime nuevos. Test de 49 ciclos independientes,
negativos atómicos y fuzzer de lifecycle cubren el nuevo estado acotado.
Véase [diseño, reproducción y límites](slot-rearm-lab.v1.md).

Esto es una prueba de primitivas de ciclo de vida y replay diagnóstico, todavía
sin política de respawn de gameplay, cola de deadlines ni muestreo dinámico. La
posición del nacimiento se reutiliza sólo para aislar el protocolo y ownership.
No se afirma ahorro de una Zone funcional ni se habilita `ZoneLoaded`.

Pase final: 18 etapas verdes y catorce fuzzers en Linux Docker, con bootstrap
178/179, población completa, reposiciones y captura TCP independiente del reloj.
Imagen de laboratorio `sha256:d494caa2f116fac8e96a7b88daae19d234e3c66e3e8d7973552b833f65e9f052`;
fuentes Go y tooling estables en la prueba final. World conserva `8f24dfdc…`.
El verificador de generaciones añade cinco negativos/positivos Python, también
verificados en Linux después de completar la correlación de fase observada.
No se tocaron los servicios normales ni se hicieron copias completas.

## Decimoséptimo incremento: cola y controlador de población offline

Se implementó heap indexado acotado y controlador de reservas por unidad, con
delays float32 de fuente, gates separados de mínimo/deadline/throttle/activación,
backoff de 1/60/600 segundos, reactivación sin duplicados y tokens de intento.
No se acumulan nodos obsoletos ni se asigna memoria por ciclo estable. Se usan
milisegundos monotónicos de 64 bits con overflow/retrocesos explícitos.

Contraste completo: 22.982 spawners, 984 formas de regla, 160.874 retrasos y
20.664 pasos frente a un modelo Python independiente. Dos fuzzers nuevos y
negativos de cola, ownership, límites y replay. Evidencias y fronteras en
[contrato del núcleo](spawn-schedule-core.v1.md).

La nueva librería aún no dirige los NPCs del worker. Falta conectarla con el pool
de slots, muestreo/ocupación mutable, reloj, señales y política de grupos/cadáveres.
El análisis adicional de retirada confirma que sólo se libera la unidad cuando
el grupo queda cerrado, sin cerrar aún el respawn individual habilitado por flag.
No se afirma respawn jugable ni ahorro de una Zone funcional.

Suite final: 19 etapas y dieciséis fuzzers verdes en Linux Docker, incluyendo
replay nuevo, bootstrap privado 178/179, regresión de 511 NPC/16 rechazos,
reposición independiente de cuatro slots conservando 507 IDs y captura TCP del
reloj. Cero huérfanos. Imagen de laboratorio contrastada
`sha256:8cb8cd3d26fca648770edfc340961e74e54b45b2b9377584c571416dd115e902`.
La capacidad de scheduling sigue offline; los perfiles anteriores pasan con la
imagen reconstruida y World conserva su proceso/imagen. Fuentes estables en el
replay; no se tocó el stack normal ni se copiaron bases/clientes completos.

## Decimoctavo incremento: planificador conectado a World

`world-source-lifecycle-lab-v1` dirige la población estática completa con un
timer adaptable por Zone, índice de wakeups por placement y muestreador con
ocupación persistente. Pool fijo calculado por peor roster; generaciones separadas
de unidad/slot, retención de grupos parcialmente resueltos y drain de pendientes.
El nacimiento previo reutiliza el muestreador y conserva sus cuerpos/seed.

Prueba real: 819 solicitudes (515 creaciones/retiradas, 304 rechazos/reintentos),
775 unidades anunciadas/cerradas. El NPC y grupo seleccionados se repusieron con
sus retrasos de fuente de 10/150 s, conservando otros 507 IDs. Cuatro vidas vistas
por API World, 527 slots libres y cero huérfanos. Fuente/colas/ocupación y todas
las respuestas contrastadas por un modelo independiente.
Véase [diseño, reproducción y frontera](source-lifecycle-lab.v1.md).

Esta integración todavía no acepta skills/muerte/cadáver, recuperación parcial
de grupos, señales/horarios, AI ni colisión. Los 16 placements temporales y uno
inactivo siguen clasificados y excluidos del manifiesto estático, sin ocultarlos.
No hay `ZoneLoaded` ni afirmación de ahorro de una Zone funcional.

Pase final: 20 etapas y diecisiete fuzzers verdes, 24 tests Python, nacimiento
511/16 y captura TCP del reloj. El perfil nuevo repitió sus 819 solicitudes y
cierre íntegro. Imagen de laboratorio contrastada
`sha256:8edc388463a0e4cc90c2b71db581c0458af7846f4a7437b3ef24b0b0b779ec45`.
Fuentes y tooling estables durante la observación; World privado conserva imagen
y proceso. Los 58 cambios ajenos al objetivo permanecen fuera de este incremento.

## Decimonoveno incremento: reloj conectado a población temporal

`world-scheduled-lifecycle-lab-v1` conecta el reloj World al planificador: espera
las semillas completas, aplica ventanas y retirada estricta, cancela peticiones
pendientes y conserva el descriptor inicialmente inactivo sin activarlo.
La escena 179 prepara 329 placements, 502 unidades y capacidad de 544 actores.
La muestra habitual visita sólo los 16 placements temporales; el paso de hora
literal 24 también actualiza las puertas de día completo. El timer adaptable
por Zone y el pool de slots permanecen acotados. El muestreo estable del runtime
no asigna memoria; los anuncios, retiradas y avisos sí pueden hacerlo.

La primera prueba con hora controlada encontró el filtro horario independiente
de World: rechazó los anuncios nocturnos durante su día real. El ensayo controlado
ahora lo desactiva únicamente en el World privado y lo restaura con sus bytes
exactos al finalizar; no cambia la hora World, binarios ni datos de fuente.
La demora de observaciones API hizo fallar además una barrera del primer runner;
se separó la confirmación de reloj de las consultas de población y se ajustó la
fase diagnóstica, manteniendo los retrasos de fuente.

La prueba directa con reloj real y filtro normal pasó: 559 solicitudes, 511
creaciones/retiradas, 48 rechazos, hora de juego avanzando y cero huérfanos.
El ensayo controlado pasó seis fases: 560 creaciones/retiradas, 518 unidades
anunciadas/cerradas, 32 vidas nocturnas observadas y 526 IDs estáticos conservados.
La hora 24 bloqueó una reposición pendiente y 0,25 permitió reanudarla. Quedaron
libres los 544 slots y no hubo huérfanos. El filtro normal quedó restaurado con
bytes exactos y su activación confirmada en el nuevo arranque de World.
Véase [contrato, reproducción y límites](scheduled-population-lab.v1.md).

Pase final: 22 etapas, dieciocho fuzzers y 29 tests Python verdes en Linux Docker,
incluyendo las regresiones anteriores, captura TCP independiente y ambos perfiles
horarios. Imagen de laboratorio contrastada
`sha256:a6c19aa8e7240476175fc6ace61b4562fac0a4b095425eb82169818c5e58ca78`.
Las seis pruebas de integración conservaron sus 50 fuentes Go actuales. World
mantiene imagen `8f24dfdc…`; sólo se reinició el servicio privado para aislar y
restaurar el ensayo controlado. Los 58 archivos ajenos siguen intactos. Sin copias
completas; los contenedores de prueba quedaron retirados.

Quedan fuera la excepción nativa de retirada por consulta virtual de estado 2
(buff 10), señales, calendarios completos, combate/cadáver y recuperación parcial
de grupos. No se anuncia `ZoneLoaded` ni ahorro de una Zone funcional.

## Vigésimo incremento: contrato de señales y planes nativos

`DecodeSpawnerEvent` conserva ID de placement, código unsigned, razón, creador,
tipo final, flags y lifetime. Las dos identidades actuales preservan los campos
de 64 bits. Se cerraron las ramas de razón y las cinco formas wire de CastAction,
manteniendo esos datos sin inventar reglas de skill. Los inválidos no publican
datos parciales. `PlanSignal` produce hasta cinco instrucciones por valor para
las nueve ramas de `OnEvent`; no crea actores ni muta aún el runtime vivo.

La revisión encontró dos diferencias que impiden portar los nombres C# a ciegas:
el evento 4 cierra el handler sin llamar a retirar NPCs, y los gates de torre/
calendario miran `Reason.Type`, no el `Type` final del productor C# actual.
Éste conserva razón Default aunque escriba TowerDefense como tipo final.
La ruta de torres necesita cerrar esta separación antes de cambiar su packing;
no se alteró el productor ni se habilitó wave force para pasar pruebas.

Se verificaron 21 funciones contra PE, la tabla completa de nueve eventos y
los slots del lector binario que confirman anchos/grupos sin bytes de presencia.
88 fixtures reproducen el escritor C# actual enlazado, resolviendo su record
desde Game en su ruta de sólo lectura, sin copiar ni iniciar ese runtime.
Un modelo Python independiente pasó 23.024 casos, incluidos 3.168 inválidos,
256 códigos y ocho combinaciones de gates. Dos fuzzers nuevos, negativos de
replay y pruebas de asignación cero cubren el ámbito acotado del nuevo núcleo.
Véase [evidencia, reproducción y límites](spawner-signal-contract.v1.md).

La suite final pasó 18 etapas, veinte fuzzers y 32 tests Python en Linux Docker,
con nacimiento completo de 511 NPCs/16 rechazos y captura TCP independiente del
reloj 178/179. Imagen de laboratorio reconstruida y contrastada:
`sha256:5913d2ed10ea91aaea1cdea022a453229d966e2471d7c9f13831a040f0f21fd6`.
El replay conservó sus fuentes y el fixture enlazado se reprodujo exactamente.
World conserva imagen/proceso y no se reinició ni reconfiguró para este incremento;
los 58 archivos ajenos permanecen intactos. Cero huérfanos y sin copias completas.

Faltan flags de fuente, ejecutor de señales,
creator/lifetime/aggro, persistencia, excepción de retirada y grupos parciales.
Los perfiles vivos anteriores no aceptan señales nuevas por añadir este codec.
No se afirma disponibilidad de juego ni ahorro de una Zone funcional.

## Vigésimo primer incremento: contexto de spawn y concurrencia TCP

`SpawnContext` conserva los creadores Character/Npc, las razones variables
0/1/2/3/4/6/9, flags y lifetime por bits. Un valor inmutable compartido por
lote acompaña los pendientes iniciales y las reposiciones. El registro exige
ese contexto al consumir WZNpcState, también para el ambiental vacío; conserva
eco exacto en rechazos y retira creaciones tardías canceladas. No añade timers
por NPC ni historial de contextos. El body ambiental de 78 bytes no cambia.

El perfil `world-npc-context-lab-v1` separa esta prueba de la simulación y recorre
treinta combinaciones, con dos NPCs conocidos por caso, observación independiente
en World y cierre completo. El tipo final del evento nativo se copia al campo
de facción del paquete, separado de `Reason.Type`; el parser World lo omite y
no se acepta aplicar una facción por esta prueba. Véase
[contrato y reproducción](spawn-context-lab.v1.md).

La captura final del primer pase encontró una caída real de World: el HashSet
de sesiones TCP se modificaba sin sincronización al aceptar las Zones 178/179
simultáneamente. Se corrigieron altas/bajas y snapshots, manteniendo los
predicados fuera del lock. El probe enlazado al Server.cs real pasó 32.768
altas/bajas concurrentes; el ensayo de transporte pasó 128 conexiones reales,
en tandas de 16, y sus 128 cierres sin reinicio. La captura del reloj también
pasó tras la corrección. El intento fallido se conserva, sin presentarlo como
aceptación. Véase [causa, alcance y despliegue](network-session-regression.v1.md).

El World privado quedó en
`sha256:bed59b1a816ad170d556b99ee2dadc60a0e4fa8e657bbf0633fe489c6a31910b`.
De las 4.303 fuentes de su build sólo cambia Server.cs; los 24 JSON del perfil
conservan hashes exactos y las dependencias permanecen iguales. No se reinició
el servidor normal ni sus Zones. El worker Go mantiene imagen
`sha256:1dc4719b86a970c0a39b57d3f5022060c72acc7cc978df0613569589ab80332e`.

La investigación cerró el orden de flags por carga, relaciones de torres y
calendarios y el contrato nativo de Start/Continue/End. Se detectaron 85 enlaces
de calendario sin padre, omitidos por el loader nativo. La proyección deberá
preservar ese filtro con cobertura negativa, compartiendo sólo las relaciones
necesarias entre Zones. Véase [evidencia y frontera siguiente](source-control-frontier.v1.md).

El pase consolidado sobre el World corregido pasó las 23 etapas, veinte fuzzers
y 34 tests Python de ZoneGo en Linux Docker. Se reprodujeron las treinta
combinaciones de contexto (60 creaciones/retiradas), nacimiento de 511 NPCs,
tres reposiciones con 507 IDs conservados, contrato de 23.024 señales y la
prueba de 150 segundos: 819 solicitudes, 515 creaciones/retiradas, 775 unidades
cerradas, 527 slots libres y cero huérfanos. La captura TCP independiente del
reloj 178/179 también pasó. Las pruebas usan las 54 fuentes actuales del worker
y la imagen World corregida. Los 58 archivos ajenos conservan hashes exactos;
los contenedores de prueba quedaron retirados, sin copias completas.
Checkpoint: `artifacts/zonego/contexts/acceptance-checkpoint-latest.json`.
Faltan ejecutor vivo de señales/calendarios, excepción de retirada por estado,
grupos parciales y ejecución de lifetime/creator-death/aggro. No se afirma aún
disponibilidad de juego ni ahorro de una Zone funcional.

## Vigésimo segundo incremento: asociaciones compartidas y arranque controlado

Se proyectaron las cinco tablas de torres/calendarios a un pack de 73.713 bytes,
sin copiar la SQLite ni cargar nombres/fechas/mensajes innecesarios por Zone.
Los bindings son inmutables y compartidos; cada escena conserva un byte por
placement y reutiliza su índice existente. Un bitmap compartido detecta listas
de miembros vacías sin duplicar todo el índice de miembros.

El modelo Python y el inspector Go coinciden en los 30.716 placements de las
115 escenas main_world: 529 de torre, 1.398 de calendario, 20 sin descripción y
cuatro sin miembros. Se conservan 85 enlaces de calendario sin padre. Tres
contenedores midieron unos 153.280 bytes de heap adicional para bindings y
planes de las 115 escenas, excluyendo catálogo/escenas ya residentes. Es una
medición del subsistema de control, sin AI, física ni actores; no estima todavía
el ahorro final de una Zone funcional.

El corpus completo requirió admitir la indentación de un espacio de la Zone
293 y retener la única referencia combatArea de la 214. Se usa almacenamiento
disperso para esa referencia, sin agrandar cada placement. Las escenas anteriores
conservan su identidad canónica; la variante con combatArea usa ZGSCENE2.

El perfil separado `world-controlled-source-lifecycle-lab-v1` aplica las marcas
antes del primer anuncio, comparte la misma generación de catálogo y sigue el
reloj real. La prueba inicial de Zone 179 creó/observó/retiró 511 NPCs sin
rechazos; mantuvo dormidos 32 placements de calendario y dejó libres los 544
slots, sin huérfanos. No se habilitan aún mensajes vivos de calendario/señales
ni ZoneLoaded. Los perfiles previos mantienen su política de arranque.
Véase [evidencia, medición, reproducción y límites](source-control-shared.v1.md).

La validación consolidada pasó las 25 etapas, veinte fuzzers y 37 tests Python
de ZoneGo en Linux Docker. Las tres mediciones finales fueron exactamente
153.280 bytes. El arranque controlado creó/observó/retiró 511 NPCs; la regresión
prolongada conservó sus 819 solicitudes, 515 creaciones/retiradas, 775 unidades
cerradas y 527 slots libres. Pasaron la reposición selectiva, los 23.024 casos
de señales, 128 conexiones TCP y el reloj 178/179 con captura independiente.
Las pruebas usan las 56 fuentes actuales del worker y el mismo World privado.
El worker aceptado quedó en
`sha256:caf839e244ea0fd6e96265dc95c528f9fb938baae453056fabb7762f69ed92bb`.
Checkpoint: `artifacts/zonego/control/acceptance-checkpoint-latest.json`.

El CI remoto permanece suspendido. El objetivo completo sigue activo: faltan
el ejecutor vivo, retirada protegida por estado 2, grupos parciales, AI/colisión
y carga equivalente. Este incremento no acepta juego completo ni ahorro total
de RAM de una Zone funcional.

## Vigésimo tercer incremento: control vivo de colas y propiedad

El nuevo perfil `world-spawner-signal-lab-v1` conecta WZ 0x70 con la población
controlada: activación/desactivación (1/2), cierre de handler sin retirada (4)
y retirada ordinaria (6). Las flags mutables permanecen en cada runtime;
catálogo y plan frío siguen compartidos e inmutables. Una activación reevalúa
la ventana horaria con la muestra World ya recibida y rearma el timer existente.

La retirada mantiene pendientes sus generaciones y elimina creaciones tardías;
no libera parcialmente un grupo. Los códigos 3/5/7/8/9 y retirada razón 2 con
unidades propias se rechazan antes de mutar, hasta cerrar sus capacidades.
El camino encolado no hereda el contexto del evento. Los perfiles anteriores
conservan su despacho cerrado, sin habilitar WZ 0x70 ni ZoneLoaded.

El primer pase con World real inyectó diez fixtures C# por un puente TCP Linux
que conserva límites de trama; son entradas explícitas de laboratorio, no
mensajes atribuidos al productor World. El placement inactivo 113075 creó el
NPC 13012 en tres generaciones con IDs distintos, observadas por la API de
World. Desactivar/cerrar handler conservó sus actores; dos retiradas los
eliminaron; señales posteriores al cierre se ignoraron. El drenaje final cerró
514 creaciones/retiradas sin rechazo ni huérfanos.

El pase consolidado pasó las 27 etapas, 21 fuzzers y 39 tests Python en Linux
Docker. Repitió las diez señales (514 creaciones/retiradas), arranque controlado
(511), treinta contextos (60 actores), nacimiento/reposición selectiva y las
819 solicitudes de la regresión prolongada, con 515 creaciones/retiradas y
527 slots libres. Pasaron las 128 conexiones TCP y el reloj 178/179 con captura
independiente. No quedaron sesiones, mirrors ni contenedores de prueba.
La nueva regresión de sesión comprueba el rearme de timer tras la señal; el
fuzzer valida propiedad, reservas, slots y ocupación de grupos. Los 58 archivos
ajenos conservan hashes exactos. CI remoto suspendido, sin copias completas.
El worker aceptado es
`sha256:e0c21dccbe7041c7ed9173cac98df79c40e9e446b945fc9e7343ca0adce86e90`;
World conserva imagen y proceso. Checkpoint:
`artifacts/zonego/signal-world/acceptance-checkpoint-latest.json`.
Véase [ejecución, evidencia y fronteras](spawner-signal-execution.v1.md).

Se trazó además la [frontera de reposición parcial de grupos](partial-group-frontier.v1.md):
el supporter anuncia con razón 5 y marca cada hijo antes de su respuesta;
usa la pose de una referencia viva y registros cacheados, no el ancla inicial
sin condiciones. Quedan por cerrar referencia/índice, limpieza de mask, rechazo
y ajuste de geometría antes de conectar evento 9. El layout nativo de registros
con buffers de nombres no se replicará como memoria mutable por grupo Go.

## Vigésimo cuarto incremento: aparición inmediata y contexto por unidad

Se conectaron 5/7/8 al runtime controlado. La aparición inmediata cubre máximo
menos reservas, omite los gates de cola/hora y conserva el contexto del evento.
Evento 5 retira salvo razón 4 y termina inactivo; 7 conserva active; 8 termina
inactivo. Un grupo sigue siendo una unidad de capacidad aunque tenga varios hijos.

`announceUnit` comparte el commit de ocupación, slots y grupos entre los caminos
encolado e inmediato; el primero conserva contexto vacío. `retirePlacement`
centraliza la retirada 5/6 sin reutilizar generaciones aún pendientes. Las flags
y colas usan el controlador existente, sin otro timer o historial por NPC.
Los errores de contexto y agotamiento de namespace se validan antes de retirar.

El primer ensayo World ejecutó trece señales y observó cuatro apariciones con
IDs distintos del NPC 13012, con ambos creadores y razón 4. Cubrió reemplazo,
conservación, máximo completo, handler cerrado y drenaje de 515 creaciones/retiradas,
sin rechazos ni huérfanos. Los inputs declaran la unión de razón añadida y lifetime
60 s por encima de la duración; no se atribuyen esos bytes a tráfico World ni
se acepta aún expiración, creator-death/aggro o facción efectiva.

El consolidado corregido pasó 27 etapas, 22 fuzzers y 42 tests Python en Linux
Docker. Confirmó 515 creaciones/retiradas inmediatas, 514 en control de colas,
511 en arranque controlado y la regresión de 819 solicitudes, con 515 retiradas,
775 unidades cerradas y 527 slots libres. Pasaron reposición selectiva,
23.024 casos de señales, 128 conexiones TCP y reloj 178/179 con captura independiente.
El worker aceptado es
`sha256:55bc6894b420c4ac1faa7ec64c17645c5b7636af7c094d8d74b9e9daa3a2a6ca`;
World conserva imagen/proceso. No quedaron sesiones, mirrors o contenedores de prueba.
El fuzzer nuevo mezcla creaciones/rechazos con señales inmediatas y conserva
los invariantes de propiedad. Los 58 archivos ajenos mantienen hashes exactos
y el CI remoto sigue suspendido. Checkpoint:
`artifacts/zonego/immediate-world/acceptance-checkpoint-latest.json`. Véase
[contrato, prueba y fronteras](immediate-spawner-lab.v1.md).

El primer consolidado falló al reemplazar un archivo de órdenes compartido con
Windows; sus logs/manifest se conservaron (unos 2,7 MB). La coordinación de
órdenes se trasladó a archivos inmutables por secuencia en tmpfs Linux, y se
robusteció la limpieza ante salida concurrente/AutoRemove. La repetición verde
verifica este transporte; el fallo inicial no se presenta como aceptación.

La investigación confirmó el predicado CanSaveInstanceSpawner para la rama 3:
modo global 2, bit de descriptor, máximo 1 y ningún grupo. SpawnOne persistente
no utiliza el déficit de SpawnAllOnce; falta cerrar autoridad/restauración y
su reserva de capacidad sin duplicar buffers por todos los placements.
El objetivo completo sigue activo: 3/9, retirada protegida, calendarios, AI,
colisión y medición con carga funcional equivalente siguen pendientes.

## Vigésimo quinto incremento: identidad persistente y lista ordenada

Se cerró el trayecto WZ 0x005 desde vtables/functors y serializador hasta
AddPersistentSpawners, ApplyPersistentSpawners y selección de miembro NPC.
El campo wire `type` identifica el NPC elegido, no el descriptor del spawner.
World ahora separa ambos, valida el miembro y conserva su identidad al morir.
El estado inicial NPC=0 deja la selección habitual sin forzar un descriptor
de aparición como NPC. Los miembros se comparten por descriptor en el catálogo.

El probe enlaza catálogo, parser y encoder de producción con datos/conexiones
sustitutos explícitos. Pasó 233 comprobaciones, incluidas muerte por raw,
aislamiento, reciclado, invalidación y 201 filas en tres chunks. El mismo probe
reproduce el fallo de identidad con el catálogo anterior. No prueba aún una
restauración completa de actores dentro de una instancia real.

Go retiene el orden de chunks/filas, entrega snapshots separados sólo al
finalizar y libera el índice temporal de IDs. Prueba atomicidad, ownership,
duplicados, límites y recuperación tras rechazo; añadió un fuzzer de secuencias.
La regresión pasó 28 etapas y 23 fuzzers. Un pase adicional cubrió los 45 tests
Python de ZoneGo. Se repitieron las 233 comprobaciones y el test Go tras corregir
la descripción de un offset; los bytes de los fixtures permanecieron iguales.

Se desplegó el World privado corregido, con sus 37 configuraciones intactas.
El primer intento positivo de bootstrap persistente 241 detectó otro problema:
World usa `XmlWorld.IsInstance`, pero los XML retail de Hadir normal/difícil
traen cero. Aunque hay 172 placements candidatos, World envía una lista vacía.
La extracción fue dispersa y de sólo lectura: 16.106 bytes, sin copiar el PAK.
Se conservó la auditoría del fallo y se probó el gate negativo con lector TCP
independiente y dos sesiones Go. **No se acepta aún bootstrap persistente
positivo con World real ni restauración de actores.**

Imágenes de este incremento: worker
`sha256:64a248a58547346ea59ce68c72968d8ae3df5b0b4e9523bf63e02a6cfd0630b8`,
World privado
`sha256:2d19cf9c98e6f6b9e89f7e0750db1c20ffc637f05ee240648283ba72f441579e`.
Tras el despliegue pasaron otra vez bootstrap 178/179 y las trece señales
inmediatas: cuatro apariciones observadas del objetivo y 515 creaciones/retiradas,
sin rechazos ni huérfanos. No quedaron sesiones ni mirrors de prueba.
Los 58 archivos ajenos conservan sus hashes y ambos workflows de CI siguen
deshabilitados manualmente. Checkpoint:
`artifacts/zonego/persistence/acceptance-checkpoint-latest.json`.

La investigación identifica el gate `+0x8C == 2` en **ZoneClient**, no en un
objeto World. Su productor/significado exacto sigue pendiente; no se deriva
de un ID de instancia no nulo ni de una lista poblada. La rama 3 permanece
cerrada en Go, y el estado guardado de World sigue siendo una caché en memoria,
sin recuperación nueva desde base de datos. Véase
[evidencia, pruebas y fronteras](persistent-spawner-identity.v1.md).

## Vigésimo sexto incremento: modo nativo del mundo y bootstrap persistente positivo

Se encontró el productor del campo de ZoneClient: Init `0x3654B0` consulta
`sv_map`, resuelve el mundo y compara su nombre con `main_world`. En dedicate
asigna modo 3 al principal y modo 2 a los demás; fuera de dedicate asigna 1.
El flag XML y el catálogo IndunZone no seleccionan ese modo. La rama local
espera el último WZSpawnerList; las otras abren ese bit del gate por sí mismas.
El export, sus instrucciones y el literal están contrastados con el PE r575.

World sustituyó el filtro XML por esa clasificación del mundo resuelto. El
probe pasó 237 comprobaciones, incluidas XML=0 en un mundo local, XML=1 que
no sobreescribe main_world y un mundo local sin entrada IndunZone.
Se conserva la identidad NPC/descriptor separada y el estado por instancia.

Go carga una definición mínima inmutable del mundo, compartida por sesiones:
nombre, flag XML independiente e IDs de Zone, sin conservar celdas/sectores.
El perfil `world-persistent-bootstrap-lab-v1` exige modo dedicado local y
pertenencia de la Zone antes de conectar, y entrega una única copia separada
de las filas al completar bootstrap. No habilita actores ni ZoneLoaded.
Hay negativos de perfil, mundo principal, Zone ajena, XML malformado/duplicado,
límites y snapshot repetido. El nuevo fuzzer de XML pasó 66.923 casos en el pase.

La prueba World real positiva pasó: 172 filas de Hadir, en dos IDs de instancia,
comparadas campo por campo y en orden entre SQLite/placements, TCP Python y Go.
La definición retail tiene XML isInstance=0 y modo nativo 2. El bootstrap real
178/179 mantuvo cero filas persistentes. El fallo y gate XML anteriores se
conservan como evidencia, no como la aceptación vigente.

El World privado desplegado es
`sha256:8cca01f7b87f5a1daa2bd767c4090d8834696834745a3ebd770d52cc49c8fa47`;
el worker de este pase es
`sha256:9459143b6390ab5e12969fc09886b21408246f578a562989a3dadba378a6dacf`.
El consolidado pasó 29 etapas, 24 fuzzers y 46 tests Python en Linux Docker.
Repitió nacimiento/reposición, 23.024 casos de señales, 514/515
creaciones-retiradas en señales ordinarias/inmediatas, 128 conexiones TCP,
reloj 178/179 con captura independiente y la regresión de 819 solicitudes.
La limpieza cerró 775 unidades y dejó 527 slots libres, sin huérfanos.
Los 58 archivos ajenos y las 37 configuraciones conservaron sus hashes.
Se retiró una imagen propia intermedia descartada; no hubo limpieza global.
Checkpoint: `artifacts/zonego/world-mode/acceptance-checkpoint-latest.json`.
La restauración de actores y el evento 3 vivo siguen pendientes; la siguiente
fase aplicará la lista antes del primer tick usando este modo ya cerrado.
Véase [evidencia y siguiente implementación](persistent-spawner-identity.v1.md).

## Vigésimo séptimo incremento: restauración persistente en copias World reales

Go aplica la lista completa una sola vez antes de cualquier tick/anuncio en una
fase vacante de capacidad uno. Prevalida duplicados, pertenencia Zone/mundo,
modo nativo y capacidades; una capacidad sin implementar no se oculta como un
placement incompatible. El sampler usa el template NPC guardado antes del sorteo
ponderado, con fallback normal y sin duplicar miembros del catálogo. Conserva
leases, reservas, slots y generaciones del ejecutor común; estado distinto de
1 limpia/desactiva y el anuncio activo exitoso cierra el handler de una vez.

El nuevo perfil `world-persistent-lifecycle-lab-v1` restaura sólo los registros
guardados. La población ordinaria permanece suspendida aunque llegue un reloj
completo; Hadir no recibe un reloj inventado. El evento 3 arbitrario durante
simulación, evento 9, recuperación física parcial y gameplay siguen cerrados.
Hay negativos de fase tardía/repetida, catálogo/capacidades, batch mixto,
duplicados, gate de eventos y torre, respuesta tardía después de Stop, y un
fuzzer nuevo de ownership/drenaje.

La prueba real usa dos WorldInstance creados por el factory de World, con IDs
devueltos por él. Los IDs arbitrarios 7001/7002 del pase anterior sólo demostraban
bootstrap, no actores en mundos independientes. Hadir tiene 172 filas: 81 activas
y 91 inactivas. Se crearon 81 NPC, se mató intencionalmente el worker sin enviar
retiradas y se comprobó la limpieza de mirrors. La reentrada con otra semilla
conservó cada template NPC elegido; otra copia simultánea mantuvo su lista
inicial independiente. La API World comprobó IDs, templates y el InstanceId real
de Transform, además del ownership del peer. La retirada explícita de ambas
copias persistió la baja; la siguiente reentrada no creó actores. Las fases
sumaron 243 creaciones y terminaron sin peers, mirrors ni copias propias.
Es caché de World en memoria, no recuperación tras reiniciar World ni desde DB.

El auxiliar C# de copias está deshabilitado por defecto y sólo lo habilita el
Compose privado sin puertos. Se limita a dos Hadir retail, no llama a SpawnAll
ni a ZoneHost, exige drenaje y no elimina instancias ajenas. El probe enlazado
pasó 22 condiciones con asignación/peers/jugadores sustituidos, incluida
concurrencia; la prueba de actores usa World real. Dispose ahora cancela la
suscripción de tick de TransferManager que antes sobrevivía a la copia.

El World privado se desplegó como
`sha256:940d9610bf1742a2afa2f6a3712b9e6a4ce460fcb6a230e0f5db8f516353b34f`;
el worker construido es
`sha256:384c2ef2ce69b26d38f1c33c596dee367a90cf41c3a28da0dc1b595c5f5f2f3f`.
Se conservan los anteriores como rollback. Evidencia de actores:
`artifacts/zonego/persistent-lifecycle/proof-latest.json`, snapshots y logs.
Todavía no se afirma ahorro de RAM ni equivalencia funcional del mapa.

La comprobación adicional de colección encontró dos copias todavía retenidas
después de RemoveWorld/Dispose y GC. Se ampliaron los cierres a GimmickManager,
SphereQuestManager y la tarea periódica de SlaveManager, además de TransferManager.
El grafo GC localizó dos rutas fuertes desde SkillTlIdManager.AssignedUnit:
ReleaseId dejaba referencias a los NPC después de liberar sus identificadores.
Ahora las limpia dentro del mismo lock. El probe enlazado del asignador verificó
66.003 asignaciones y recolección real de los actores liberados; el código previo
falla en la prueba. La imagen `a55ddc5b...` pasó las 243 creaciones y recolección
de ambas copias con NPC (cero referencias débiles vivas). Se retiró el lector
temporal por reflexión; la imagen final `940d9610...` repitió las 243 creaciones
y la recolección de ambas copias con cero referencias débiles vivas.
`managed-memory/retention-cause.json` conserva las rutas positivas y sus hashes;
`first-world-collection-failure.json` conserva el fallo original. No se deduce
ahorro de una Zone funcional a partir de esta reparación de lifecycle.
El pase general anterior llegó a 28 etapas y se detuvo por hashes de procedencia
que cambiaron al añadir el diagnóstico; no presentarlo como un pase completo.
Los 88 frames del fixture no cambiaron, sólo el hash de WorldIntegration.
Las comprobaciones afectadas se repitieron con fuentes fijas: 52 tests Python,
Go test/vet y 22 condiciones del probe de copias.

El pase final, con fuentes congeladas y World `940d9610...`, terminó verde en
32 etapas: Go test/vet, 25 fuzzers, 52 tests Python más el de esquema inicial,
los probes C# (incluidos 22 gates de copias y 66.003 asignaciones de timeline),
bootstrap, nacimiento/reposición, señales ordinarias/inmediatas, ciclo largo de
150 segundos y reloj 178/179 con captura TCP independiente. La restauración de
243 NPC en dos copias reales incluye cero copias retenidas después de Dispose.
Los intentos anteriores de 28 etapas siguen siendo fallos conservados, no pases
completos. Checkpoint: `persistent-lifecycle/acceptance-checkpoint-latest.json`.
La imagen queda en el laboratorio privado; no se habilita gameplay ni se afirma
equivalencia funcional o ahorro de RAM de una Zone completa.

## Incremento 28: cierre nativo de formatos y lector compacto de áreas

Se aplicó la ejecución paralela autorizada: tres auxiliares con ownership de
archivos y herramientas; integración, build, despliegue y publicación seriales
por el coordinador. [Política](parallel-execution.v1.md).

La lectura original confirma NavigationType uint16 en offset 56 de NetMission.
Go conserva ambos bytes y rechaza aliases por truncamiento del tipo. El pase
inicial de esta corrección terminó en 20 etapas, con los 25 fuzzers anteriores,
geometría completa, tres ejecuciones de 6.084 consultas triangulares y movimiento
de NPC observado por World. Los hashes retail de proyección y rutas se conservan.
Ese pase no sustituye las 32 etapas del incremento 27: sus perfiles difieren.

Se cerraron los tipos safe/triangular/waypoint, las cuatro secciones de los
bloques de áreas, el layout del modifier y los offsets desde loader y writer
originales. No se interpreta Node.Index como buildingID runtime. El cierre
físico llega a las consultas originales de suelo y caja de passability; backend,
geometría, filtros y propiedades del actor siguen pendientes para Go.

El encabezado C# del modifier estaba desplazado: Connections y Altered se leían
desde campos distintos, aunque el offset de Height quedaba correcto. Se corrigió
a 8 + 8 + 1 bytes conforme al original. El probe de producción pasa 30 casos;
con el lector anterior falla en 26, incluidos ambos paths retail.

Go añade AreaBlock, un buffer verificado e índice de 16 bytes por registro,
compartible sin objetos por punto. Python, C# y Go coinciden en 349 registros,
9.404 puntos y 13 modifiers. El donor 406 queda explícitamente en 20/40 bytes;
no se presenta como un decoder de Zone global. La revisión independiente corrigió
los casos de -0 JSON, signos de cero en bounds derivados, Prefix sin resto y
digestión independiente del prefijo en las herramientas de verificación.

El World privado corregido está desplegado como `46ceadb8...`, sin tocar los
servicios normales ni incorporar los 58 archivos ajenos. La suite consolidada
terminó verde el 2026-12-06 a las 23:06:40 UTC: 36 etapas, 26 fuzzers, 85 tests
Python más el test de esquema, y el nuevo pase completo de áreas. Se repitieron
el movimiento con geometría real, nacimiento de 511 NPC, señales ordinarias e
inmediatas, ciclo largo de 150 segundos, reloj con captura TCP independiente
y restauración de 243 NPC en dos copias reales; ambas copias fueron recolectadas.
El worker construido es `0bfe2bfe...`; el inspector de áreas es `dc9fde85...`.
Terminaron cero jugadores, peers, mirrors y copias propias. De 37 archivos JSON
privados comparados con el baseline anterior, 33 coinciden; Compose/preparación
y los dos controles generados por la prueba de rutas son cambios propios
identificados, sin restaurar configuraciones ajenas. Las 12 evidencias principales
quedaron archivadas en `artifacts/zonego/accepted-increment-28` (1,06 MiB), separadas
de las salidas latest. Checkpoint: `native-navigation/acceptance-checkpoint-latest.json`.
[Detalles, evidencias y límites de memoria](native-navigation-acceptance.v1.md).

Los dos bloques reales asignan 77.464 y 60.696 B/op al cargarse en Go. Son
asignaciones del lector, no RSS ni RAM por Zone; la medición C# usa otro alcance
y no autoriza calcular un ahorro porcentual. Sigue pendiente el A/B funcional.

## Incremento 29: heap retenido de los lectores y cierre físico estático

Se añadió una medición separada con el mismo alcance para ambos lectores
correctos: carga desde disco después del baseline, inputs y lectores vivos,
warmup fuera de la función de medida y GC forzado. Tres procesos nuevos por
lenguaje validan ambos SHA, 349 registros, 9.404 puntos y 13 modifiers.

C# retuvo un delta de 344.624 bytes en las tres ejecuciones; Go, entre 137.248
y 142.568 bytes, con mediana de 137.264. Se conserva la dispersión y el coste
de los pequeños wrappers de retención. Son contadores de heap de estos dos
lectores y este dataset, no RSS, memoria nativa ni coste de una Zone funcional.
No se extrapolan al inventario mundial ni se calcula un ahorro porcentual.
[Método, seis resultados y reproducción](area-reader-memory.v1.md).

Los probes están aislados bajo Tools: C# referencia la assembly enlazada ya
verificada y el módulo Go importa el loader real mediante replace, sin copiar
sus fuentes. No alteran los lectores, servicios ni capacidades del worker.
El incremento 28 conserva sus 36 etapas completas y su checkpoint inmutable;
este experimento tiene manifiesto y binarios propios.

El [backend físico](navigation-physics-backend.v1.md) quedó enlazado por
inicializadores, factory, constructores y RTTI: variante dedicada de
IPhysicalWorld/CPhysicalWorld, slots de ray e intersección, y primitivos box
y sphere. Los loaders de modelos y brush distinguen la geometría física de la
visual. La selección runtime de DLL, filtros, terreno registrado y parte de
la importación de CGF siguen pendientes. CrySystem actual es una variante local
modificada; sólo se usaron rangos comprobados y contrastados, sin restaurar DLL.

El [contrato de consulta de un polígono](native-area-query-contract.v1.md)
confirma bbox, ray crossing, orden de puntos y copia exacta de XYZ. Sus vectores
son propuestas derivadas del análisis, no capturas de ejecución nativa. El
estado MXCSR runtime y la selección entre áreas solapadas no quedan aceptados.
Esto todavía no habilita consultas de waypoint ni gameplay.

## Incremento 30: consulta archivada IEEE, sin activar navegación

`ContainsArchivedModifierIEEE` consulta un modifier sobre el buffer compartido
con bbox y pasos float32 derivados de instrucciones. Mantiene explícitos el
perfil IEEE, el rechazo adicional de intermedios no finitos y los gates de
MXCSR, offsets, IDs, selección entre áreas y física. No tiene callers en worker.
[Alcance y método](archived-area-query-ieee-lab.v1.md).

Pasan 47 vectores propuestos desde análisis, negativos, subnormales, overflow,
inmutabilidad y concurrencia. El nuevo fuzzer pasó 209.383 casos en cinco
segundos; el benchmark sintético obtuvo cero asignaciones. Hay revisión
independiente y verificación de los hashes congelados.

Se aceptó con seis etapas focalizadas: tests/vet de todo el módulo, build,
ocho sesiones TCP, cotejo retail de áreas y rutas con terreno real en World
privado. Un argumento incorrecto del ejecutor inicial de smoke se corrigió,
conservando su fallo y los pasos previos exitosos. No es otro pase general de
36 etapas ni una prueba de transitabilidad waypoint. Worker `00bcd1d1...`;
World privado sigue en `46ceadb8...`. No se habilitó una capacidad de gameplay.

## Incremento 31: contratos físicos del consumidor AI

Se importó una sola vez el módulo Physics dedicado de 2.192.384 bytes en un
índice propio de 31.573.238 bytes; las consultas siguientes son read-only.
No se ejecutó una DLL ni se copiaron los otros índices. Diez funciones y
9.085 instrucciones quedaron contrastadas con el PE original. La extensión
del exportador pasó regresiones reales de AI, 3dEngine y x2game; 87 tests
Python, incluidos los límites del selector Physics, pasaron en Linux Docker.

El [contrato físico AI](native-physics-query-contract.v1.md) distingue máscaras
de entidades, filtros de pieza y flags del rayo. El mismo número 0x2000f tiene
papeles diferentes en RWI y PWI: no debe reutilizarse como un enum común.
Quedaron cerrados el camino síncrono usado por AI, requireAll/requireAny,
condiciones de descarte y los retornos consumidos por suelo y passability.
La caja rechaza un contacto aceptado; la búsqueda de suelo exige una distancia
positiva y no acepta el contacto inicial de distancia cero.

La entidad especial consultada por bit 8 llega a un método de CHeightfield,
pero falta demostrar su vínculo concreto con los assets cargados. También
siguen pendientes kernels de tangencia/penetración, carga física completa,
dinámicos y propiedades reales del agente. No se implementa ni habilita un
backend de colisión por completar estos contratos estáticos. Evidencia:
`artifacts/zonego/native-navigation/physics-query/final-manifest.v1.json`.

## Incremento 32: offsets de áreas compartidas

La consulta con offset XY aplica las sumas float32 a los vértices sin copiar
su lista por instancia. Se conserva un contraejemplo que demuestra por qué
restar sólo el offset al query cambia el resultado. La API raw mantiene su
semántica, incluidos los signos de cero; la API offset reproduce las sumas
incluso con cero y no altera Z. Una revisión independiente detectó y cerró
el orden de validación de overflow antes de descartar por altura.

Pasan 175 comparaciones con representación materializada, multi-modifier,
16 contextos concurrentes, negativos y cero asignaciones. Tests/vet de todo
el módulo y los fuzzers finales offset/raw pasaron 162.313/197.600 casos.
Worker `81f65eef...` pasó smoke, áreas retail y rutas con World privado;
World sigue en `46ceadb8...`, sin peers ni NPC de prueba al terminar.
[Alcance y evidencia](archived-area-offset-ieee-lab.v1.md).

No hay callers de gameplay ni equivalencia completa de instancias aceptada.
El origen operativo, MXCSR, selección/IDs y física continúan pendientes. Las
32/36 etapas de pases anteriores conservan su alcance y sus archivos inmutables;
estos checks focalizados no se presentan como otro pase general completo.

## Incremento 33: lectores compartidos CGF y STREAM físico

Se integran dos lectores Go independientes y sus CLI en imágenes `scratch`
sin privilegios. CGF conserva un buffer privado verificado y un índice de ocho
bytes por chunk; el lector físico conserva el stream y offsets fijos, sin
expandir arrays de vértices, índices o materiales por instancia. Los límites
adicionales del perfil portable están documentados y no se atribuyen al nativo.

El cotejo completo pasó tres CGF (50 chunks, incluidos IDs con orden firmado,
versiones raw y hashes de cada payload) y tres streams físicos: una caja y dos
mallas. Cada inspector produjo la misma salida en dos procesos frescos y
rechazó un SHA incorrecto. Pasaron tests/vet de todo el módulo, los nuevos
fuzzers CGF/STREAM con 185.713/173.341 casos y 91 tests Python. Una ejecución
inicial de tests con `/tmp` no ejecutable se corrigió; se conserva su fallo.
Las revisiones cruzadas no dejaron bloqueos. No es otro pase general de 36
etapas ni una medición de memoria de una Zone funcional.

Contratos y límites: [CGF](portable-cgf-container.v1.md),
[STREAM físico](portable-physical-blob.v1.md),
[assets originales](native-physical-assets.v1.md) y
[lector nativo](native-physical-geometry-reader.v1.md).
También se cierran por evidencia las
[propiedades del agente](native-navigation-agent-properties.v1.md) y su
[productor de descriptor](native-navigation-agent-producer.v1.md);
la procedencia de la escala sigue investigándose.

La prueba reproducible es `python Scripts/RunAa10ZoneGoCompiledAssetsProof.py`.
Construye y ejecuta todo en Linux Docker, reutilizando seis fixtures existentes;
no copia clientes, índices ni runtime. Evidencia congelada bajo
`artifacts/zonego/accepted-increment-33`. No cambia World ni los servicios.
Quedan pendientes el vínculo Node/Mesh/STREAM, placements del mundo, materiales,
registro de terreno y consultas de colisión; estos lectores no habilitan gameplay.

## Incremento 34: contenedor de celda y referencias físicas compartidas

Se aceptan dos componentes independientes: el framing raw de `object.dat` y
el enlace archivado CGF Node823 → Mesh800 → streams físicos referenciados.
El primero comparte un buffer con índice exacto de 12 bytes/nodo; el segundo
retiene el CGF completo y vistas privadas de sus streams, sin volver a copiarlos.
Ambos publican valores/copias y validan antes de exponer datos.

La celda original donor406 cierra 23/25 nombres, 285 nodos y 22.787 bytes de
payload hasta EOF. Sus registros fueron observados aparte como 116 brushes y
65 decals; el lector de framing no los interpreta ni publica poses finales.
Pasan tests/vet del módulo, cuatro tests Python, fuzz de 130.470 casos y el
cotejo completo de nombres raw, bits, relaciones, tamaños y hashes. Hay revisión
independiente sin bloqueos. [Contrato y límites](native-compiled-object-placement.v1.md).

El binder resuelve las tres cadenas por ID, sin elegir chunks por posición o
nombre. Preserva los cuatro slots y distingue ausencia de kind0. El perfil
portable exige un Node con matriz identidad y excluye jerarquías/proxies no
resueltos. Tests/vet, 62.338 casos fuzz y tres cotejos retail pasaron, junto con
12 negativos de comparación y tres rechazos de SHA. Cada CLI se contrastó en
dos procesos frescos. [Contrato original](native-cgf-physics-binding.v1.md).
El [perfil portable](portable-cgf-binding.v1.md) detalla ownership y gates.

Las dos imágenes scratch usan UID65532, sin red, privilegios ni puertos. Pruebas:
`RunAa10ZoneGoCompiledCellProof.py` y `RunAa10ZoneGoCGFBindingProof.py`.
La segunda prueba reutiliza la imagen construida durante la congelación de Go;
el snapshot de compilación se conserva junto a la evidencia. Los 32 fuzzers
registrados en el script general no se presentan como un pase general nuevo.
Evidencia congelada: `artifacts/zonego/accepted-increment-34`.

También se documentó la [procedencia del escalar AI](native-navigation-agent-scale.v1.md):
es un cache de entidad con historial y, en ramas vinculadas, una operación CRT
`powf`. No se reemplaza por `npcs.scale` ni se declara cerrada su reproducción
numérica. World, servicios y capacidades de gameplay siguen sin cambios;
faltan colocación/registro físico, materiales, kernels y equivalencia funcional.

## Incremento 35: registros archivados y contrato de terreno físico

El índice de registros del contenedor comparte sus payloads y valida todos los
nodos antes de publicar. Sólo admite tipos 1/9, con referencias por signo y
rango; conserva los doce words de transformación brush y el word de material
decal completo. Un registro desconocido o parcial rechaza el perfil completo.
No hay poses mundiales resueltas ni instanciación física.

Pasan tests de geometría/vet, 162.225 casos fuzz y la construcción scratch, cuyo
Dockerfile prueba el módulo completo. El cotejo independiente verifica todos
los bytes por hash y campos de 181 registros (116 brushes/65 decals), junto a
48 nombres y 285 nodos. Dos procesos producen la misma salida; cinco negativos
del comparador y los negativos CLI rechazan correctamente. El microbenchmark
sintético del lector combinado dio 18,20ns/op y cero asignaciones; no mide
rendimiento ni RAM de Zone. [Contrato](compiled-placement-records.v1.md).

El [contrato de registro de terreno](native-terrain-physical-registration.v1.md)
enlaza Engine con CHeightfield y sus callbacks originales. Distingue FFE0/low5
del perfil experimental TerrainSurface FFF0/low4, que se conserva. El asset real
contrastado contiene nodos side2 fuera del lector experimental. Se detectó y
corrigió antes de publicar una medición auxiliar que leía samples desde +101;
el lector Go ya usaba +45 correctamente. Se preserva la evidencia histórica con
su errata y se usa la revisión corregida. No se habilita un callback nativo por
documentar el contrato: entradas runtime y binding siguen pendientes.

Evidencia congelada en `artifacts/zonego/accepted-increment-35`. El snapshot
construido corresponde exactamente a los archivos Go de esta entrega, sin
incluir el trabajo concurrente posterior. Hay 33 fuzzers registrados; este pase
focalizado no es otro pase general de todos ellos. World y servicios no cambian.
Siguiente entrega de datos: catálogo físico que descarte chunks visuales al
cargar, manteniendo metadatos y streams compartidos del mismo perfil de consumo.

## Incremento 36: catálogo físico compacto y compilación aislada

El nuevo catálogo conserva sólo metadatos y streams físicos de los modelos;
el loader retiene un buffer privado del pack y descriptores por stream único.
No necesita ni retiene los CGF fuente. Conserva el contrato Node/Slot/Physical
del binder, incluidos IDs, nombres, matrices y offsets originales; los offsets
de almacenamiento en pack son un dominio separado. No ofrece acceso arbitrario
a chunks visuales eliminados. [Contrato](physical-model-catalog.v1.md).

La revisión cerró NodeID firmado, identidades incompatibles y contradicciones
entre modelos de un mismo SHA fuente. Una observación sobre FileType se retiró
al confirmar que el binder ya rechazaba esa variante. Pasan siete tests,
35 corrupciones, positivos NodeID0/-1/INT_MIN, vet y 12.217 casos fuzz finales.
Hay revisión independiente sin bloqueos. Los tiempos del microbenchmark inicial
permanecen como historia; las seis mediciones de memoria sí usan el binario final.

Para tres modelos originales, los 114.108 bytes de CGF se compilan en un pack
de 48.670 bytes con 46.478 bytes físicos. Sus tres streams son diferentes; esta
muestra no aprovecha deduplicación. Se cotejan todas las proyecciones comunes y
cada stream byte a byte contra los originales. En tres procesos por modo,
el delta HeapAlloc retenido es 118.616/118.616/118.616 bytes para CGF y
49.896/49.896/49.896 para pack. Son 68.720 bytes menos para esa cohorte física,
con holders e índices; no es ahorro medido de Zone, RSS ni pico de compilación.
El proceso pack no monta CGF. Se excluyen manifiesto/stat previos y reportes
posteriores, topología/normales, colliders y entidades vivas.

La imagen scratch final usa UID65532. Su primer comparador Python falló por
leer un archivo0600 de ese usuario con otro UID sin capabilities; se conserva
el fallo y el pase corregido usa el mismo UID, sin ampliar permisos. El pase
correcto verifica dos compilaciones deterministas, seis consumidores frescos,
negativos y bytes originales. No cambia World ni servicios.

`BuildAa10ZoneGoImage.py` genera sólo en RAM el contexto de 1.064.960 bytes:
fuente comprometida más cuatro overlays propios. Excluye los tres archivos Go
del frente NativeTerrain y permite validar/publicar este componente sin detener
ese trabajo ni copiar un checkout. Las fuentes Go publicadas coinciden con ese
snapshot. Hay 34 fuzzers registrados, no otro pase general de todos ellos.

También se cierran [mapeos de materiales](native-physical-material-mapping.v1.md)
y [entradas de terreno](native-terrain-inputs.v1.md), sin activar sus consumidores
de gameplay. Evidencia congelada: `artifacts/zonego/accepted-increment-36`.
Siguen pendientes colocación/registro físico completo, kernels, AI y la medición
con carga equivalente de Zones funcionales; el objetivo global permanece abierto.

## Incremento 37: fuente cuantizada de terreno con perfil explícito

`NativeTerrainCellSamplesV1` comparte su buffer SHA y arrays fijos de offsets
y hojas, 1876 bytes de índices. Lee muestras en node+45; devuelve altura de
fuente, tipo low5 con presencia y resultado de hueco por separado. El perfil
v24/unit2/sector64, celdas lógicas0..7 y qlocal0..511 está declarado. No cambia
Heightmap/TerrainSurface ni suma factores físicos o de cabecera ocultos.

La revisión independiente cerró ownership, vecinos/LOD, orden float32 y
ausencia explícita. Pasan 341 nodos/150.766 muestras por hash, 6400 consultas
derivadas Python y negativos/concurrencia/0alloc. El primer pase y fuzz40.457
usaron Go1.25.10 fijado; se conserva esa procedencia. La integración final
usa Go1.27.4: tests del módulo en build, las mismas6400 derivaciones y nuevo
fuzz de4493 casos. No se mezclan sus conteos como una sola batería.

La imagen scratch UID65532 coteja metadata/streams y seis consultas en celdas
0/7, más tres negativos CLI. Se construye desde HEAD y cuatro overlays propios,
excluyendo PhysicalScene y RayTriangle en desarrollo. Índices y datos retenidos
declarados son tamaños lógicos, no heap/RSS medidos. No se ejecutó una DLL ni
se afirma paridad runtime universal: MXCSR/FTZ/DAZ permanecen sin observar.

[Contrato](native-terrain-samples.v1.md) y evidencia congelada en
`artifacts/zonego/accepted-increment-37`. Hay 35 fuzzers registrados, no un nuevo
pase general de todos. World/worker/servicios siguen sin cambios; están fuera
cache, costuras, materiales, transformaciones físicas y consultas de colisión.

## Incremento 38: cobertura completa de referencias de una celda

El plan de referencias comparte los owners de celda/placements y catálogo,
con ocho bytes de resolución por nombre (184 bytes en esta celda), sin copiar
payloads o streams por brush. Conserva referencias negativas y estados de
modelo faltante/nombre no admitido. Los consumers originales probados usan el
C-string en row*260+4; el prefijo de cuatro bytes permanece opaco, sin asumir0.
El match de claves es byte-exacto; UTF8 y NUL acotado son gates portables.

Pasan cuatro tests, vet, 135.211 casos fuzz y dos procesos CLI deterministas.
La integración scratch de fuentes congeladas prueba el módulo y coteja todos
los 181 registros, 23 nombres, hashes, bounds, matrices y referencias contra
la celda original. El catálogo inicial cubre 24/116 brushes y deja 92 faltantes;
los 65 decals se conservan separados. El gate estricto devuelve error con el
JSON completo; dos negativos SHA fallan sin reporte parcial. No es readiness.
[Perfil inicial](physical-scene-coverage.v1.md).

Después del inventario se extrajeron una sola vez los 20 CGF faltantes,
1.578.345 bytes, con footer/índices/MD5/SHA verificados. Se reutilizaron los tres
anteriores sin copiar cliente, runtime o índices. Seis modelos pasan el binder
existente y catorce muestran su motivo de rechazo. El pack adicional de nueve
modelos, 283.377 bytes, conserva 276.834 bytes físicos originales y cubre
65/116 brushes; quedan 51 huecos explícitos. No se ampliaron lectores para
ocultarlos. [Prueba posterior](physical-scene-expanded-catalog.v1.md).

Revisión independiente sin bloqueos y evidencia congelada en
`artifacts/zonego/accepted-increment-38`. Hay 36 fuzzers registrados, no otro
pase general de todos. El índice Git se compara por blobs con el snapshot
compilado; los cambios Go posteriores sin stage de otros frentes no contaminan
esta publicación. No cambian World/worker, colisión, poses o superficies runtime.

## Incremento 39: hoja IEEE rayo-triángulo

Se integra la hoja directa3515ab20 como función pura de laboratorio con
normal y Control10 explícitos. Conserva las operaciones float32 separadas y
la reducción final double de los edges, sin clamp adicional. La fracción
expuesta se marca como derivada; no se inventa un campo del buffer original.
Los errores por no finitos son política adicional, con límites MXCSR explícitos.
[Contrato y procedencia](ray-triangle-ieee-lab.v1.md).

La revisión independiente y la compilación congelada de publicación pasan.
Se cotejan 3.732 casos contra un intérprete estático de las 395 instrucciones,
incluidos 169 que cambiarían hit/miss al reducir los edges en float32.
Son expectativas derivadas; no capturas ni ejecución de la DLL. El autor probó
187.109 casos fuzz, vet, concurrencia y cero asignaciones por hit. El build de
publicación prueba el módulo completo con Go1.27.4 y repite el corpus exacto;
no se repite toda la batería fuzz. Quedan 37 targets registrados.

También se cierra el [contrato de compactación](native-physical-mesh-compaction.v1.md):
el Load puede recortar un prefijo y renumerar índices después de construir
normales, topología y árbol. Se conserva cada triángulo XYZ bajo los rangos
verificados; algunas entradas no usadas del mapa final pueden ser negativas.
No cambia el lector Go ni se sobrescriben las proyecciones archivadas previas.

Evidencia acotada en `artifacts/zonego/accepted-increment-39`.
Sin cambios en World/worker, BVH, transformaciones o consultas físicas de juego.
Este punto no mide el ahorro de una Zone funcional.

## Incremento 40: normales de triángulo bajo demanda

El helper toma un PhysicalBlob compartido, usa sus índices remapeados y calcula
una normal por consulta. No agrega array, cache o campos al blob. Distingue la
normal calculada, el fallback nativo degenerado (+0,+0,1) y los errores del
perfil finito; un dato inválido no se convierte en fallback.
[Productor original](native-physical-derived-mesh.v1.md) y
[implementación y coste](triangle-normal-ieee-lab.v1.md).

El corpus deriva del productor original350fdbe0: operaciones float32 separadas,
norma² en orden ny²+nx²+nz², epsilon raw y recíproco redondeado antes de aplicar
las tres multiplicaciones. La proyección sqrt64→float32 se justifica bajo RNE
y se coteja con un oráculo racional exacto; no es ejecución de SQRTSS retail.

Pasan los 296 triángulos reales, siete casos sintéticos, 1.144 proyecciones de
raíz y cinco fronteras epsilon. Se preservan las 128 normas recompuestas que
no son exactamente1 y las 171 diferencias frente a normalización en double.
El autor verificó vet, fuzz152.978, remap, concurrencia e inmutabilidad, con
cero asignaciones tanto en cálculo como fallback. El build congelado sobre
HEAD39 prueba el módulo y repite los cuatro tests focalizados sin saltar corpus.
La revisión independiente queda archivada con los hashes de las fuentes.

El benchmark local mide aproximadamente72ns/consulta en las dos mallas, sin
incluir carga de blobs ni comparar con el array nativo. No demuestra ahorro
general de CPU, RSS o memoria de una Zone funcional. Hay 38 fuzzers registrados;
no se repite toda la suite fuzz ni se habilita colisión en World/worker.

Los runners congelados dejan de prohibir nombres de capacidades ya aceptadas
en HEAD: comprueban sus overlays explícitos y conservan el manifiesto completo
del compilador. Así una entrega posterior puede reutilizar las pruebas previas
sin confundir fuentes aceptadas con cambios ajenos sin commit. Sintaxis de los
cinco runners comprobada en Python Linux Docker.

Evidencia acotada en `artifacts/zonego/accepted-increment-40`.

## Incremento 41: CAABB archivado y cobertura de 13 modelos

El lector admite flags exactos0x20/0x40 y, por separado, treeKind0/COBB72 o
treeKind1/CAABB con encodingtag−1 y nodos raw12. Los demás flags/tags quedan
rechazados. CAABB conserva los vectors12+12 y matrix36 como frame raw60,
además del trailer16. Los accesores COBB rechazan CAABB; el layout nuevo se
deriva de offsets ya validados sin aumentar el descriptor PhysicalBlob200B.
[Contrato y evidencia](physical-stream-flags40.v1.md).

Se cierran los EOF de cuatro CGF originales nuevos:36.987/24.145/33.985/6.585
bytes físicos. Los arrays archivados no se renombran como arrays nativos
finales: estas cuatro mallas toman la compactación posterior del Load.
El cotejo estático separado prueba que la copia/renumeración conserva los
XYZ y el orden de triángulos. No ejecuta la DLL ni demuestra raycasts.

Pasan truncamientos completos, budgets, rangos, tags/flags, ausencia de alias,
concurrencia y accesos0alloc. El autor prueba vet, fuzz138.761 y CLI/binding4;
los tres reportes CLI anteriores permanecen byte-idénticos. El build de
publicación usa HEAD40 más sólo tres overlays, prueba el módulo y repite los
golden3+4 sin saltos. Las imágenes scratch de catálogo/escena se ejecutan con
UID65532, sin red ni CGF montados en los consumidores desde cero.
Un pase CLI posterior rechaza flags0x60 y tag0 con SHA correcto usando el
mismo binario final, sin otra compilación ni repetición de la suite Go.

El pack13 mide387.976B y conserva378.536B de streams idénticos a los CGF.
Sus perfiles completos coinciden tras recargar el pack. La comparación
independiente conserva los181 registros/23nombres y verifica todos los bytes
físicos y matrices Node; cubre84/116 brushes, frente a65 del pack9.
Quedan32 brushes de10modelos y65 decals separados. Dos procesos de escena y
el gate estricto preservan el mismo JSON completo, sin simular readiness.

Revisión independiente sin bloqueos y evidencia acotada en
`artifacts/zonego/accepted-increment-41`. Siguen38 fuzzers registrados; no otro
pase general de todos. World/worker, BVH, transformaciones e integración física
de juego quedan pendientes. No se mide aquí ahorro de una Zone funcional.

## Incremento 42: recorrido local de malla con datos compartidos

El enumerador conecta remap, normal bajo demanda y la hoja ray-triangle en un
recorrido exhaustivo por orden archivado. Obtiene los vértices una vez por cara
y no conserva arrays de normales o contactos. Material/presencia, cara, índices
raw/remapeados y diez palabras de salida se entregan por valor. No selecciona
un hit final ni aplica filtros World. Presupuesto, visitor-stop y error producen
progreso explícitamente incompleto, incluso si hubo contactos previos.
[Contrato](mesh-ray-ieee-scan-lab.v1.md).

El oráculo independiente combina normales Fraction/RNE e intérprete de opcodes,
sin leer Go ni ejecutar DLLs. Sobre seis mallas originales prueba1.038normales,
120consultas/20.760evaluaciones y304contactos bit a bit. Inputs de distancias
locales1/30/45 son sintéticos sobre geometría real, no regresión de una skill
en el cliente. Se conserva el primer fallo de labels de la proyección como
metodología; los oráculos previos no se alteraron.

El build congelado HEAD41+2overlays prueba el módulo. Cuatro focalizadas sin
saltos, vet, fuzz138.235 y concurrencia pasan; recorrido sintético completo
con0alloc. Consumidor UID65532 sin CGF, cache sólo en tmpfs acotado. El recorrido
lineal es referencia de candidatos y necesita búsqueda espacial para escalar;
no se presenta como rendimiento físico de todo el mundo. Hay39fuzzers
registrados, sin repetir la suite fuzz general.

Se publican además los contratos originales
[Box/Ray y wrapper Ray/Box](native-ray-box-leaf.v1.md) y
[brush→parte→marco físico](native-brush-physical-transforms.v1.md).
Separan la matriz raw de la pose efectiva, la escala de parte ya incorporada,
los redondeos mixtos y el CRT sqrtf. Conservan CTriMesh parcial, padding NOP y
fronteras de compound/getters/callers; no inventan un collider de mundo.

Revisión independiente y evidencia acotada en
`artifacts/zonego/accepted-increment-42`. World/worker, BVH, filtros e integración
de transformaciones siguen pendientes, junto con el ahorro de una Zone funcional.

## Incremento 43: hoja Box/Ray y enlace con Box64 archivado

Se porta3515f110 con basis/centro/semiextents y origen/desplazamiento explícitos.
Conserva proyecciones f32 y comparaciones racionales f64 con bias1e−80, empates,
signos por bits y normal sin renormalizar. El wrapper3515f690 se modela por
separado: en miss conserva las nueve primeras palabras e invierte el feature
previo; no niega la normal. Errores finitos adicionales preservan previous y
se distinguen de miss. [Perfil](ray-box-ieee-lab.v1.md).

El autor coteja1.712inputs en ambos órdenes,332instrucciones del modelo y ocho
discriminadores del bias; vet, fuzz172.516, concurrencia y0alloc hit/miss pasan.
No son capturas de DLL. Root agrega21consultas independientes sobre el Box64
original de proxy_box cargado desde el pack13:18hit/3miss, salidas y fracción
bit a bit. Cinco tests focalizados sin saltos y vet pasan con el build congelado
HEAD42+3overlays. Consumidor UID65532, sin CGF y cache efímero en RAM; no se
repite el fuzz del autor. [Prueba](ray-box-catalog-proof.v1.md).

También se publica la investigación de los
[seis modelos sin stream](physical-model-absent-streams.v1.md),22referencias.
Se prueban slots0000, ctor vacío y ausencia de índices seleccionados por el
generador con sus once subsets/materiales archivados. Los getters/compound y
estado posterior siguen abiertos: no se convierten esos22brushes en cobertura
resuelta ni se afirma ausencia global de colisión. La cobertura permanece84/32.

Revisión independiente sin bloqueos y evidencia acotada en
`artifacts/zonego/accepted-increment-43`. Hay40fuzzers registrados, sin otro pase
general. Faltan materialización de primitivas, marcos/filtros/BVH y consulta de
World, además de medir memoria/CPU con una Zone funcional equivalente.

## Incremento 44: marcos físicos y mallas compartidas entre poses

Las cuatro APIs Frame componen entidad/parte y proyectan rayo o contacto,
preservando la escala de parte ya incorporada, basis mixta y normal sin escala
ni renormalización. Inversa usa transpuesta, no inversión afín general; ±0
es error adicional sólo en la inversa. El autor coteja1.728vectores y415
instrucciones,241discriminadores de basis, vet y fuzz164.595, con0alloc en
la fixture válida. [Componente](physical-frame-ieee-lab.v1.md).

El adaptador conecta Frame→MeshScan→ContactToWorld sin copiar geometría por
pose. Conserva contadores locales y externos separados; si falla un contacto,
el error de proyección prevalece y Complete=false. LocalControl10 pasa explícito
sin inferir un radio o tolerancia exterior. No se añaden filtros o selección
de contacto de World. [Integración](framed-mesh-ray-ieee-lab.v1.md).

El oráculo independiente sobre seis mallas y cinco poses deriva180consultas,
31.140evaluaciones y381contactos. Conserva ambos redondeos world→local y coteja
frame, quaternion, rayos y contactos en bits. Los modelos y poses son fixtures
de integración, no capturas DLL ni una escena de juego declarada funcional.
El build congelado HEAD43+4overlays prueba el módulo; ocho focalizadas sin saltos,
vet y fuzz nuevo146.067 pasan, con0alloc del recorrido sintético completo y
mismo descriptor/blob entre poses. Consumidor UID65532, pack sin CGF, cache en
RAM efímero. No se repite fuzz del autor ni la batería general. Hay42targets.

Se publican los cierres de
[presencia/getters de CStatObj](native-statobj-physical-getters.v1.md) y
[CRT/Matrix→Quaternion suministrados](native-engine-matrix-pose-crt.v1.md).
Los seis modelos sin stream no producen geometría en el perfil inicial simple
y fresco, manteniendo las exclusiones de caché/material/LOD/mutaciones. La
cobertura geométrica no aumenta por esa conclusión. La CRT original concreta
usa SQRTSS para inputs finitos no negativos; se conservan loader/MXCSR no
observados y las cuatro ramas exactas del conversor, incluido el orden Y.

Revisión independiente y evidencia en `artifacts/zonego/accepted-increment-44`.
Faltan extracción Engine por instancia, materialización completa de escenas,
filtros/BVH/selección World y medir la RAM/CPU de una Zone funcional equivalente.

## Incremento 45: matriz brush archivada, pose numérica y marco

La extracción `ExtractBrushPoseIEEELab` conserva el orden numérico Engine,
el diagnóstico de escala y la presencia de columnas por cortocircuito.
El resultado es un candidato separado de la admisión física del modelo.
El autor verifica 1.803 vectores independientes, vet y fuzz 149.332, con
cero asignaciones en la extracción válida. Su revisión no tiene bloqueos.
[Componente y límites](brush-pose-ieee-lab.v1.md).

La integración lee los 116 brushes originales de la celda y prueba tres
orígenes explícitos: 348 casos de matriz→pose→marco y 1.044 proyecciones de
rayos/contactos, cotejados en bits con intérpretes de instrucciones. La
traslación de celda y la escala se incorporan una sola vez; la celda compartida
permanece intacta. El build HEAD44+4 overlays y seis focalizadas sin saltos,
incluidos los corpora del autor, pasan con vet. No se repite su fuzz ni la
batería general. Hay 43 targets registrados.
[Integración](brush-pose-placement-proof.v1.md).

Se corrige una errata documental anterior: `raw` empieza después del tipo de
cuatro bytes; matriz cuerpo+67 equivale a registro completo+71. Los lectores
Go/Python ya eran correctos. La prueba del caller, dispatcher y lector original
contrasta 793 instrucciones contra PE; el documento anterior y los manifiestos
sellados se conservan en el historial, sin reescribir la evidencia original.

Evidencia en `artifacts/zonego/accepted-increment-45`. El catálogo V2 paralelo
queda fuera de este cierre. No se habilitan colliders, consultas World, AI ni
ZoneLoaded; la equivalencia y la memoria de una Zone funcional siguen pendientes.

## Incremento 46: catálogo y escena V2 con evidencia compacta

Se acepta el perfil explícito `NoGeometryInInitialSimpleLoadProfile` sin CGF
visual retenido ni PhysicalBlob vacío. Un buffer V2 comparte el V1 físico
intacto y las pruebas mínimas de seis modelos. El loader vuelve a verificar
directorio, materiales, subsets y coherencia de todos los intervalos conocidos;
los sourceSHA omitidos conservan la confianza explícita en el compilador.
[Formato y límites](portable-profiled-physical-catalog.v2.md).

El pack de 19 modelos ocupa 407.996 bytes. Los seis CGF de ausencia sumaban
86.924 bytes; sus pruebas compactas ocupan 19.304. La comparación es de bytes
serializados, sin extrapolar a heap/RSS/CPU/Zone. La escena separa 84 brushes
con geometría, 22 con ausencia inicial demostrada y 10 pendientes, más 65 decals.
El gate de geometría y el de referencias resueltas permanecen distintos.

El autor coteja 13 streams/378.536 bytes y 48 payloads contra los originales;
23 pruebas focalizadas/regresiones, vet, build de tres CLI y 27 invocaciones
CLI pasan. Los fuzzers de 248 y 9 ejecuciones se conservan como smokes limitados.
Revisión independiente sin bloqueos, incluida la corrección de solapamientos
imposibles y del conteo del backing de punteros en IndexBytes.

El cierre HEAD45+16 overlays construye el módulo integrado, pasa siete pruebas
V2 sin saltos y vet de geometría/tres CLI. Cuatro procesos nuevos de la imagen
final verifican reportes V1/V2/ausencia-only y escena estricta sin montar CGF.
Un error del contador de subtests se corrigió reusando el build y log exitosos,
sin repetir pruebas ni fuzz. Hay 45 targets registrados.
[Aceptación integrada](profiled-physical-catalog-proof.v1.md).

Evidencia en `artifacts/zonego/accepted-increment-46`. No se modifican servicios
de juego ni se habilita colisión/AI/ZoneLoaded. Faltan los cuatro modelos de diez
referencias, admisión física por instancia, filtros/selección World y equivalencia
de una Zone funcional para medir su ahorro real.

## Incremento 47: instancias compartidas y rayos de escena sobre mallas/cajas

`ArchivedPhysicalInstancesLab` retiene 16B por instancia en amd64: owner y
CellXY, sin poses o geometría por brush. Deriva por demanda los candidatos,
separa disponibilidad de pose/frame y mantiene NativeEligibilityUnknown.
Las ausencias y los pendientes conservan raw y no adquieren partes/marcos.

`ScanArchivedSceneRayCandidatesLab` integra mallas y cajas con presupuesto
global de registros y hojas, slots explícitos y procedencia por instancia.
La materialización Box usa el caller especializado original; su hoja ya
devuelve world y no recibe otra proyección. Las cajas provienen de Box64
físico. [Algoritmo, aceptación y límites](archived-scene-ray-lab.v1.md).

En la celda real se consultan 55 mallas y 29 cajas compartidas. Tres rayos
independientes, 32.013 evaluaciones y 15 candidatos coinciden en bits/orden;
los tres dejan cobertura incompleta por las diez referencias pendientes,
incluso el rayo con cero candidatos. Los 22 casos de ausencia inicial y los
65 decals siguen separados. Se contrastan también los 348 casos de instancias
y 922 derivaciones de materialización/hoja Box.

El build HEAD46+7 overlays y trece focalizadas sin saltos pasan con vet y
fuzz Scene final131.329. Candidate141.453 y Box150.269 se conservan como
pruebas de sus snapshots; no se repite fuzz general. Hay 48 targets.
El recorrido sintético y el candidato válido verifican0alloc y owners
compartidos. La revisión corrigió el gate público de Box ante zero-value;
la aceptación final usa span validado y una prueba negativa dedicada.

Se publican el contrato de [admisión mínima](native-brush-physical-admission.v1.md)
y el diagnóstico exacto de [cuatro modelos/diez referencias](native-physical-pending-models.v1.md).
Faltan admisión/configuración, flags/maps/surfaces, filtros y reducción World,
terreno/AI completos y el coste de una Zone funcional equivalente. No se
habilita colisión de gameplay ni ZoneLoaded. Evidencia en
`artifacts/zonego/accepted-increment-47`.

## Incremento 48: mallas externas compactas y kernel de consulta común

`ExternalPhysicalMesh` importa los streams CMesh externos mediante Mesh/slot
explícitos, sin elegir Node, fabricar PhysicalBlob o retener CGF visual.
Conserva blob original, XYZ/índices/materiales necesarios y provenance por
valor. Shield ocupa 5.630B de buffer propio, sin extrapolar a heap/RSS/Zone.
[Perfil y límites](portable-external-physical-mesh.v1.md).

El kernel privado de normales/triángulos ahora comparte el recorrido de
PhysicalBlob embebido y de la vista externa. TriangleMap precede a vertexMap;
el kernel consume índices/vértices efectivos sin otro mapa ni compacción.
Las firmas y los resultados de las consultas anteriores se conservan.
[Integración](external-mesh-ray-ieee-lab.v1.md).

El importador pasa cinco pruebas, 74 triángulos reales, 24 negativos, truncados,
vet y fuzz4.867 como smoke limitado. La integración HEAD47+7 overlays pasa
build, 22 focalizadas sin saltos, vet y fuzz consulta127.253. Nueve consultas
independientes sobre tres marcos cotejan666hojas/12candidatos, además de las
regresiones120locales/180enmarcadas/tresdeescena previas. Cero asignaciones
en recorrido externo válido y ownership concurrente; hay50targets registrados.

Se cierran el contrato de [CMesh externo](native-cmesh-external-streams.v1.md)
y el efecto de [Node en carga simple compilada](native-cgf-node-transform-binding.v1.md).
El segundo demuestra que no se aplica otra matriz Node a esos streams bajo
sus precondiciones; conserva la matriz raw y no atribuye historia de bake al
exportador. Ctor/allocator/setter de CMesh cierran el gate previo de faceCount
para Mesh800 bajo la configuración exigida por el perfil. Illumi sigue compuesto.

Evidencia en `artifacts/zonego/accepted-increment-48`. La escena permanece
84/22/10: faltan binding Node explícito, formato/loader del pack ampliado y
composición, además de admisión/filtros World y la Zone funcional equivalente.
No se habilitan colisión de gameplay, AI ni ZoneLoaded.

## Incremento 49: consumers compactos de metadata y geometría sin CGF

El [inspector Node](portable-cgf-compiled-simple-node.v1.md) conserva evidencia
por valor y comparte un predicado con fuentes parciales, sin CGF ficticio.
El [proof de metadata](compiled-model-metadata-proof.v1.md) retiene raw completo
necesario y prefijos40, distinguiendo source/storage y sin payload geométrico.
Tres proofs suman8.694B frente a72.644B de fuentes; no se interpreta como RAM.

El cargador externo verifica el payload AA10EXT, ownership de archivo/subspan,
framing/mapas compartidos con importación y fuente declarada. La provenance
de bytes omitidos mantiene su confianza explícita en el caller/compilador;
V3 tendrá que unirla al proof. [Integración](compact-model-loaders-lab.v1.md).

El build HEAD48+8 overlays pasa con vet; un productor de22focalizadas emite
proofs/payload/provenance. Otro proceso, sin mounts CGF, pasa dos pruebas de
evidencia de3modelos y9queries/666hojas/12candidatos externos en bits.
No hay SKIP. Fuzzloader1.152, Inspector1.452 y Metadata5.340 se mantienen como
smokes limitados; no se repiten fuzz de autor ni general. Hay53targets.
Se preserva el intento de wrapper con raíz CGF incorrecta, ya corregido.

Evidencia en `artifacts/zonego/accepted-increment-49`. La escena sigue84/22/10;
quedan envelope/loader V3, binding explícito, composición y la integración
funcional World/AI/terreno/filtros. No se habilita gameplay ni ZoneLoaded, y
la medición equivalente de RAM/CPU sigue pendiente.

## Incremento 50: catálogo V3 y consultas de escena sin CGF

El [catálogo V3](archived-physical-catalog-v3-lab.v1.md) conserva el V2 byte a byte
y añade metadata/payloads de su, shield y magma.22modelos ocupan434.033B;
los alias adicionales comparten pruebas y geometría, sin CGF visual retenido.
Los ejes DataKind/SourceProfile/SourceStage/NativeEligibility siguen separados.
La [ausencia compiled-single](portable-compiled-simple-no-geometry.v1.md) acepta
magma sin transformar su Node; bit0 exige material único y V2 conserva máscara4.
Los [payloads](compiled-model-payload.v1.md) distinguen Physical y External,
manteniendo Slot.Present y registro por referencia en los alias.

La escena crece de84/22/10 a89brushes con datos/23ausencias condicionales/4pendientes:
88embebidos y1externo,60Mesh y29Box. Conserva181records/65decals. Un helper común
mantiene los frames V2/V3 sin segundo Node transform. Las consultas V3 conservan
budgets globales, errores parciales y Box en world; el fallo externo tardío
verifica2LeafHits/1HitsDelivered sin convertirse en interrupción del visitante.

Build completo HEAD49+14overlays; productor1/consumidor24focalizadas sin SKIP,
vet y2smokes fuzz de raíz2.571/123.931. Los autores conservan10focalizadas
NoGeometry con fuzz16.028 y5payload con fuzz3.421. Hay57targets registrados,
sin nueva campaña completa.89frames y3consultas/32.379hojas/15contactos se
contrastan con lectores e intérpretes independientes. Las5instancias añadidas
no reciben hits con esos3rayos; positivos externos anteriores9/666/12 y tests
sintéticos V3 tienen evidencia separada. Regresión V2:348poses/32.013hojas/15hits.

Evidencia `artifacts/zonego/accepted-increment-50`. Se conservan intentos de
desarrollo fallidos. Siguen pendientes el modelo compuesto, admisión/filtros
World, AI, navegación completa y RAM/CPU con capacidades/carga equivalentes.
El worker no anuncia ZoneLoaded ni colisión; el objetivo permanece activo.

## Incremento 51: partes compuestas y prioridades del mundo abierto

La [escena compuesta](compiled-compound-scene-lab.v1.md) conserva root visual e
hijo Box por separado. Perfil Source3 opt-in con root identidad, hijos planos
identity-basis y gates nativos explícitos. La ausencia scoped del root no vuelve
invisible al modelo completo. El candidato requiere PartFrame; Physical/Slot
ambiguos en el modelo fallan. Traslación/escala de parte se incorporan una vez.
El [inspector](portable-cgf-compiled-compound-node.v1.md) no infiere NativePartID.

El ledger y decoder de payload se separan del selector single sin cambiar sus
wrappers. Se validan overlaps entre todos los cuerpos, incluso si cada uno pasa
aislado y sus digests se refrescan. Un error del segundo frame conserva1hoja/
1hit entregado y su error numérico; ni se aplana ni se presenta Complete.

Build HEAD50+16overlays, productor9/consumidor46focalizadas sinSKIP/vet; V2 yV3
anteriores siguen byteexact.23modelos ocupan439880B+9544Bde índices/descriptores
declarados; no esRSS. La celda conserva181records/65decals con93geometrías
archivadas(60Mesh/33Box),23ausencias condicionales y0referencias pendientes.
El cálculo independiente verifica93frames,7rayos/75579hojas/31contactos,
incluidos4positivos childBox nuevos. Fuzzpayload15823/catálogo2407/escena123441;
autorInspector225y532RNEvectores. Hay59targets, sin campaña completa repetida.

El [inventario mundial](open-world-geometry-inventory.v1.md) verifica70XML,
1225celdasmain+49otrosámbitos, sinextraerCGFcompletos. Mainknownlowerbound:
242687brushes/5292CGFkeys;73110448Bopacos ytipo2comoprimerabarreraen77785segmentos.
Esto prioriza placements tipo2 ycompound/proxy/kinds4/5; no afirma que el perfil
identity-basis cubra toda la categoría compuesta. Se distinguen XMLkey/DBid y
world discoveryIDs; XMLisInstance0 no clasifica por sísolo mundo abierto.
Main179esSolzreed; el proofHadir usa241correctamente. No se relabeló historia.

La [frontera aggro](aggro-command-frontier.v1.md) cierra serializers y localiza
callbacks con13funciones/2276BPE; su mutación sigue desconocida. No hubo nuevo
journal, combate ni AI aplicada. Evidencia `accepted-increment-51`; origen/
metadata/corpus/negativos y primeros intentos fallidos preservados. El mundo
soportado, navegación/filtrosWorld, AI, operación y ahorro funcional siguen
pendientes; no se habilita ZoneLoaded ni se cierra el objetivo completo.

## Incremento 52: vegetación y primitivas raw con presencia explícita

El [lector de vegetación](compiled-vegetation-references.v1.md) añade tipo2 sólo
con opt-in: cuerpo64B/registro68B, índice global signed16 y campos raw packed.
No lo confunde con las tablas locales260 ni le inventa pose/modelo/collider.
El índice anterior sigue rechazando2; unknown/truncado detiene todo el perfil.
Dos celdas main originales comparadas con Python coinciden en225type2/41brush,
7673nodos y266registros completos.26falsificaciones de proyección y6negativos
CLI se rechazan; el autor verifica31vectores,8focalizadas y fuzz119949.

El [inventario ampliado](open-world-vegetation-inventory.v1.md) procesa de nuevo
1225celdas sin persistir sus payloads:102708referencias type2 conocidas/990grupos,
1026celdas completas frente a913anteriores(+113). Se recuperan7125364B de
framing; quedan199celdas parciales y65985084Bopacos. Es un censo Python, no una
ejecución Go de todo el mundo ni una clausura de geometría. Se conserva el
inventario51. Prioridad siguiente11/13/6/14 por presencia y cotas explícitas.

Los [streams Sphere/Cylinder](portable-physical-simple-streams.v1.md) kind4/5
conservan bits de shape/árbol y no agrandan PhysicalBlob. Su
[integración compacta](archived-raw-primitives.v1.md) usa filaDTA3 y etapa4
RawPrimitiveRuntimeUnknown. Present=true evita tratarlos como ausencia; consultas
seleccionadas producen Unsupported/ErrCoverage/Complete=false, conservando hits
parciales de Box/Mesh admitidos. Stage2 tiene precedencia si además hay externo.
Los dos blobs retail se archivan en envelopesCGF sintéticos explícitos:428/448B
de payload; no se afirma binding de sus modelos retail ni finalizador nativo.

Build completo HEAD51+14overlays, productor10/consumidor21 sinSKIP yvet./...;
fuzzpayload61546/catálogo1340. Autor raw:4focalizadas/fuzz124731. Los paquetes
retail V2/V3single/compuesto anteriores conservan sus bytes y la escena compuesta
repite75579hojas. Consumidor sinCGFs;63targets registrados, sin repetir una
campaña completa. No se midió ahorro de RAM/CPU de una Zone funcional.

La [frontera aggro](aggro-command-frontier.v1.md) añade4cuerpos callback/149
instrucciones/522B PE. Cierra routing Friendly/Hostile y Copy destino←origen;
true también puede ser no-op. Los helpers numéricos y parte de la fila ZW siguen
pendientes. No se implementa recepción vacía como sustituto de AI aplicada.

Evidencia `artifacts/zonego/accepted-increment-52`, con revisiones separadas y
fallos de desarrollo conservados. Permanecen abiertos el manifiesto runtime del
mundo, bindings globales, geometría/navegación, AI, operación/escala y comparación
funcional equivalente. No se modifica lifecycle ni se anuncia ZoneLoaded.

## Incremento 53: referencias variables y aritmética escalar de aggro

El [perfil water/road](compiled-water-road-references.v1.md) interpreta tipos
11/13 con listas de puntos de longitud variable. Calcula sus spans desde el
buffer inmutable y conserva el índice de8B/registro; no expande los puntos.
Los lectores anteriores siguen rechazando estos tipos. Se validan recuentos
con aritmética u64, límites de nodo/archivo y materiales locales, sin aplicar
transformaciones ni construir agua/caminos. Count13 negativo mantiene su raw
ycola vacía; no prueba allocation/load nativo exitoso.

Dos celdas originales117567B coinciden con Python en63registros/2903nodos y
270triples completos. Hay24mutaciones de proyección y10negativosCLI. La salida
Vegetation52 de dos celdas sigue byteexacta con el ELF actual, sin rebuild.
El SHA usa32KiB scratch y los puntos se emiten uno a uno; testsCLI cubren cuerpos
mayores de32KiB, distintos límites de chunk y errores de escritura.

El [censo V4](open-world-water-road-inventory.v1.md) releyó1225celdas sin guardar
sus payloads:1175completas(+149),50parciales,63136090Bopacos. Reconoce8390water/
1259road y126172triples por spans Python, no ejecución Go de todo el mundo.
Las seis celdas candidatas179/Solzreed ya tienen framing completo; esto no
demuestra ownership por registro, binding de terreno o física/AI admitidas.
Los primeros stops restantes son6/14; su volumen opaco incluye registros
posteriores y no se atribuye entero al tamaño de esos tipos.

La [fuente declarativa de vegetación](vegetation-global-group-source.v1.md)
contiene4145IDsXML/1236rutas distintas. No se convierte en binding global por
ordinal: el índice archivado4146 no tiene XMLid igual y el productor del vector
nativo sigue pendiente. No se crea un diccionario de colliders por heurística.

La [primitiva de componentes de aggro](aggro-component-transfer-lab.v1.md) ya
ejecuta la secuencia escalar local original bajo perfil RNE explícito:
stat signed/input unsigned, redondeos separados y wrap32. Está probada con50
vectores racionales independientes, límites del dominio y0alloc. No recibe WZ,
no posee tabla ni emite eventos; los caller gates, target/flags/lifecycle y
fan-out Hostile siguen pendientes. Los dos batches nativos añaden9cuerpos/
1340instrucciones/5163BPE, con `.pdata` encadenado verificado.

Build completo HEAD52+9overlays,10productor/32consumidor focalizados sinSKIP y
vet./...; paquetesV2/V3single/compuesto anteriores byteexact y75579hojas de la
escena compuesta conservadas. Autor referencias:8focales/fuzz118603; autor
scalar:4focales/fuzz197840. No se repiten esos fuzz en integración.65targets
registrados, sin campaña completa. Revisiones independientes por dominio.

Evidencia `artifacts/zonego/accepted-increment-53`. Sin cambios de lifecycle ni
ZoneLoaded. El manifiesto runtime, colisión/navegación, AI, operación/escala y
medición RAM/CPU de una Zone funcional siguen abiertos en el objetivo completo.

## Incremento 54: archivo voxel y comparación Go de todo main

El [perfil Voxel/Cloud](compiled-voxel-cloud-references.v1.md) completa los tipos
6/14 de archivo con opt-in ArchivalVoxelSkipV5. Conserva la cabecera densa como
bytes compartidos, no como un grid expandido. Version5, signedcount/presencia,
longitudes monotónicas y límites del nodo se comprueban antes de publicar el
índice8B/registro. Los perfiles anteriores continúan rechazando6/14.

RawBody retiene el propietario inmutable y permite ReadAt sin recalcular el
extent en cada chunk. El iterador recorre cada lengthword una vez después de
su construcción; los accesos aleatorios declaran el coste de recorrido. No hay
cache mutable, copia198775B por vista ni tabla por bloque. Los accesores e
iteradores medidos dieron0alloc; header/SHA/bloques de CLI usan32KiB scratch.

La [verificación completa de fuentes main](open-world-voxel-archive-inventory.v1.md)
compara Python→Go en1225/1225celdas y370906registros, sin gaps. Son238voxels/
419bloques y16clouds, además de244297brush/102776vegetation/13930decal/
8390water/1259road. Todos los headers/bloques opacos se cotejan por SHA yspans,
y los campos expuestos por JSON completo. Sólo se guardan resúmenes main;
no se persisten World/CGFs ni proyecciones completas de main.

Se recuperan63136090B de framing yno quedan segmentos opacos para este perfil.
El censo Python fue2pases415807123B; el proofGo leyó416770892B incluidas dos
muestras mínimas. Cada pase permanece bajo512MiB. Go procesó una celda por vez:
no se retuvo todo el mundo ni se midió la RAM de una Zone funcional. La carga
voxel activa sigueUnknown por postprocesos nativos; EOF no habilita colisión.

Build completo HEAD53+7overlays,10productor/39consumidor focalizados sinSKIP y
vet./...;49pruebas en total. Se conservan paquetesV2/V3single/compuesto byteexact
y75579hojas previas. AutorVoxel:5focalizadas/28fronteras+2clouds/fuzz24256.
CLI añade2pruebas de count ausente/0/negativo, cuerpo denso ybloques grandes/
errores de escritura.14negativosCLI y27falsificaciones de comparador pasan.
66targets registrados; se reutiliza el fuzz de autor sin repetir la campaña.

La [frontera aggro](aggro-command-frontier.v1.md) añade5funciones/402instrucciones/
1487BPE sobre gates, constructor yretirada. Cero inicial antes de postproceso
no demuestra cero al retornar; el evento Hostile se prepara antes del importe.
Flags/target/efectos yautoridad siguen pendientes, sin tabla Go parcial.

Evidencia `artifacts/zonego/accepted-increment-54`, revisiones separadas ysource
hashes congelados. Permanecen abiertos los bindings físicos/materiales/poses,
el manifiesto runtime de Worlds, AI, operación/escala ymedición RAM/CPU con
capacidades equivalentes. No se cambia lifecycle ni se anuncia ZoneLoaded.

## Incremento 55: voxel físico compacto y pose Physics

El [decoder](voxel-compiled-cgf-lab.v1.md) valida hashes de entrada/salida y
un único stream zlib con tamaño, checksum y EOF exactos. El
[importador](voxel-physical-mesh-lab.v1.md) verifica Node→Mesh→slot0 y copia
únicamente el stream físico seleccionado a un propietario independiente del
CGF. Conserva IDs, spans, hashes, matriz raw, material0 y suffix opaco por
valor. No usa el binder brush que exige un material positivo.

El [perfil físico separado](voxel-physical-archive-lab.v1.md) exige el tuple
observado flags0x100040/map0/external0/materials1/mode0/CAABB1/tag−1. No
enmascara el bit extra ni amplía la aceptación20/40 anterior. Los datos raw
pueden conservar NaN/Inf; los kernels de consulta aplican sus gates finitos.
El nuevo helper de pose lee los últimos48B, aplica traslación de celda una
sola vez con SHL32/ADDSS y usa el adaptador Physics35135ab0/35023eb0.
El contexto cellXY es explícito, sin inferir un binding World de un filename.

La comparación Python→Go valida419CGF/streams físicos en42celdas originales,
incluidos todos los vértices, índices archivados/mapeados, bytes de material,
spans y nodos/frame CAABB por hashes canónicos. Verifica238poses con oráculo
Fraction RNE independiente. La lectura principal fue107403315B, una celda y
un CGF por vez; no quedan copias persistidas de esos payloads. Hay238primeros
bloques candidatos y181segundos; esa distinción no equivale a419colliders.

El [proof de datos originales](voxel-physical-dataset-proof.v1.md) añade nueve
rayos sobre tres primeras mallas representativas: mínimo/mediana/máximo de
triángulos. Coteja28431evaluaciones de hojas, seis contactos y su orden,
face/materialraw, puntos y normales locales/proyectados con el oráculo
independiente. Hit/reverse/miss por malla dan1/1/0. El suplemento reutiliza
el mismo ELF y mantiene la lectura en124544610B de payload fuente más3072B
de footer, bajo128MiB en total.
Son consultas offline de esas tres mallas; no una consulta de World completa.

Los streams propietarios suman11374553B por ocurrencias frente a28026148B de
CGF decodificados. Hay238streams físicos únicos/7298971B. Son tamaños de
payload y oportunidad de compartir datos, no una medición del heap, RSS o
ahorro de una Zone funcional. Todavía no se ha mantenido el mundo entero
residente y simulado con capacidades equivalentes al nativo.

La integración compila el módulo completo HEAD54+12overlays explícitos en
RAM:67pruebas focalizadas sinSKIP (49anteriores+18nuevas), vet./... y70targets
de fuzz registrados frente a sus fuentes. Se reutilizan cuatro campañas de
autor: decoder25395, MatPose103406, perfil71040 e importador44747ejecuciones.
V2/V3single/compuesto siguen byteexact y conservan75579evaluaciones de hojas.
Getters/vistas/pose medidos no asignan memoria; el importador sí crea su
propietario compacto. No se oculta ese coste como zero-copy.

La [frontera aggro](aggro-command-frontier.v1.md) añade cuatro cuerpos nativos
y la auditoría de47fuentes World/SQLite: presencia de jugadores, baseline de
stats y sincronización del mirror de loot/quests deben integrarse antes de
aplicar una tabla de AI.22casos son propuestas, no aceptación ejecutada.

Las revisiones independientes y fuentes congeladas se conservan en
`artifacts/zonego/accepted-increment-55` al publicar. Continúan abiertos
materiales/superficies, admisión de World, manifiesto runtime completo,
navegación/AI, operación/escala y RAM/CPU de Zones funcionales. Sin lifecycle
ni ZoneLoaded y sin reactivar CI remoto.

## Incremento 56: catálogo voxel compartido sin CGF en el consumidor

El [catálogo portátil](voxel-physical-catalog-lab.v1.md) conserva una copia de
cada stream físico y un descriptor fijo por stream. Version1 contiene header32,
provenance488B/modelo, directorio40B/stream y payload contiguo. El writer
deduplica por SHA más igualdad de bytes; el lector verifica rangos/EOF,
primera referencia, streams sin usar, source overlaps y eligibilityUnknown
antes del cast. No retiene modelos de entrada, CGF o cabeceras de celdas.

`SourceCGFChunkCount` se obtiene durante la importación y se conserva para
acotar el directorio original. No altera geometría ni el perfil100040. El
accesor [raw de materiales](compiled-voxel-material-names-lab.v1.md) devuelve
32×64bytes enbody0x10047, sin expandir el header, modificar NUL/padding o
asignar SurfaceID. Cada array devuelto es independiente del propietario.

La [prueba original de compilador/consumidor](voxel-physical-catalog-proof.v1.md)
compila419referencias en un pack de7512995B, SHA
`d019e85107762c745683b0011d810dac937a5658311780e0f311d425b37702b6`.
Sus238streams únicos tienen7298971B de payload; el índice retenido mide47600B
en linux/amd64. No hay tablas expandidas por vértice, triángulo o instancia.
La lectura de fuentes fue107403315B más1024B de footer, una celda/CGF por vez;
los modelos físicos temporales del productor se descartan tras la compilación.

Otro proceso, con sólo pack y oráculos, verifica las419provenances completas,
typed accessors/hashes y SourceCount11. Reutiliza238punteros físicos para
vistas repetidas, sin Pak, cell o CGF mounts. Reproduce los nueve rayos y sus
28431hojas/seis contactos/orden del incremento55, sin una nueva lectura de
celdas. Fue el primer intento, sin retries ni rebuild del suplemento.
InputBytes/IndexBytes describen almacenamiento retenido; no equivalen a RSS
ni prueban todavía el ahorro de una Zone funcional completa.

La integración usa HEAD55+8overlays explícitos y pasa74focales sinSKIP,
vet./... y72targets de fuzz registrados frente a sus fuentes. Conserva
V2/V3/compuesto byteexact y75579evaluaciones anteriores. Autorcatálogo:
3focales/24gates+truncaciones/owner/writers y fuzz estructurado92190ejecuciones.
AutorNames/Count:8focales, vet y fuzzNames20081; sin repetir fuzzImporter.

El [contrato de materiales](voxel-material-resolution.v1.md) cierra la tabla
8×8×32 y el truncado/1024, sin módulo u origen inferido del filename. El
inventario de238tablas/42XML leyó706945B incluidos footers:789slots no vacíos,
679matches nominales únicos,14duplicados y96ausencias. Esos cotejos no prueban
los SurfaceID ni un collider perdido; faltan contexto de región/config y
productores de materiales runtime. Los nombres vacíos no se sustituyen por0.

Los expedientes y revisiones se archivan en `artifacts/zonego/accepted-increment-56`
al publicar. Player presence/stats continúa como unidad independiente; sus
fixtures preparatorios no habilitan actores, aggro o readiness en este perfil.
Permanecen abiertos el manifiesto runtime, materiales/colisión World,
navegación/AI, operación/escala y el A/B RAM/CPU con capacidades equivalentes.
Sin cambios de lifecycle, ZoneLoaded o CI remoto.

## Incremento 57: cuerpo Player completo y corpus C# obligatorio

`wire.DecodeUnitStatePlayer` consume el perfil Character de WZ0007 hastaEOF
antes de publicar una proyección independiente del buffer. Distingue ObjID
de CharacterID, conserva nombres/contexto/pose/HP/MP/flags y hash del body;
consume también equipos, apariencia, buffs, posturas, Character tail yAction.
Items fuera detail0/1, bonding y otros discriminadores siguen unsupported:
un prefijo compartido no se presenta como actor admitido.

La [especificación y sus límites](player-presence-stat-context.v1.md) fijan
fuentes C#, anchuras, gates y la diferencia entre porcentaje World y stat
nativo. El probe Linux enlaza14fuentes actuales; usa dos assemblies existentes
para writers anidados y tres inputs propios,19identidades de procedencia.
No es una compilación completa del checkout ni una captura nativa. Una
reproducción independiente produce el mismo JSON de11bodies y5casos degetters.

El corpus sintético de20425B está ahora en `internal/wire/testdata` con SHA
`806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2`.
El test lo usa por defecto y conserva el pin SHA incluso con override.
Deja de omitir las once muestras cuando no hay un montaje externo. Los
errores iniciales de preparación del probe y literal del test permanecen en
historia; no se corrigió producción para acomodarlos.

La integración HEAD56+4overlays explícitos pasa78focales sinSKIP:74de regresión
geométrica y4Player, con corpus obligatorio sin mounts opcionales. vet./...
pasa y los73targets registrados coinciden con las fuentes compiladas. Se
reutiliza fuzzPlayer192378ejecuciones/5.090s porque producción y harness de
fuzz no cambian. Las pruebas incluyen6746prefijos incompletos,17negativos,
ramas anidadas, EOF, independencia del input ylectores compartidos. Copiar los
nombres sí asigna memoria; no se afirma0alloc para el decoder.

World devuelve porcentajes con baseline100 para atributos90/62:100→factor1.
La transferencia nativeStatint32 es otro contrato; usar ese total como bono
duplicaría el factor. La propuesta Go-only de getter/factor, epoch/token y
ACK permanece separada del cuerpo nativo. No existe aún admisión Player en
Registry ni aplicación de tabla/daño. El plan de bridge exige routing exacto,
batch atómico, nueva vida por token yretiro etiquetado, sin fallback de sesión
ni tratar Joined como ZoneLoaded.

Fuente y revisiones históricas más el delta del corpus versionado quedan
en `artifacts/zonego/accepted-increment-57` al publicar. Los nuevos archivos
experimentales del bridge58 quedan fuera del índice y contexto57. Siguen
pendientes World/leases, aggro/AI, consultas espaciales aceleradas, manifiesto,
operación/escala y el A/B RAM/CPU de Zones funcionales. Sin cambios de servicios
o lifecycle y sin reactivar CI.

## Incremento 58: presencia de actores con confirmación C# a Go

Se incorporan el protocolo privado Go, el receptor `GoActorSession` y tres
clases C# de emisión/ownership. La entrada BEGIN queda pendiente hasta recibir
y validar el snapshot completo. Epoch/token/revisión/digest identifican la
vida; un retiro o ACK antiguo no modifica al reemplazo. Player comparte el
namespace de ObjID con NPC y no consume sus slots ni eventos de población.
El pool NPC tiene un propietario exclusivo; Close revoca las referencias y
lo deja fuera de reutilización.

HEAD57 más overlays explícitos pasa 87 pruebas focales sin SKIP, vet y 75
targets fuzz registrados iguales a las fuentes compiladas. Se reutilizan
219742 ejecuciones de fuzz del protocolo y 107326 del receptor sobre fuentes
sin cambios. Los negativos NPC usan digest válido para llegar al preflight
y comprueban que no se consumen solicitudes ni se altera el pool al rechazar.

La prueba TCP real aislada completa cuatro sesiones y 227 comprobaciones con
el receptor Go de producción, once cuerpos Player del writer C# y un NPC
recién generado con metadata compatible. La revisión de sus reports verifica
50 frames, seis rechazos sin mutación y cuatro cierres. El intento previo
falló en mayúsculas del helper JSON privado; se conserva su historia y no se
modifica producción. La prueba contractual C# anterior sigue siendo distinta.

Véanse [contrato y estado](go-actor-session-lab.v1.md) y
[evidencia TCP y reproducción](go-actor-bridge-proof.v1.md). La biblioteca
no está conectada a productores, worker ni routing World; no anuncia
ZoneLoaded, aplica aggro o prueba ahorro de una Zone funcional. El índice
geométrico del siguiente frente permanece separado de esta aceptación.
Se preservan 58 archivos ajenos y el CI remoto sigue deshabilitado.

## Incremento 59: índice geométrico compartido y regresión de actores

El nuevo índice IEEE LAB comparte certificados por stream físico inmutable.
Sólo poda cuando puede demostrar un miss respetando el orden numérico del
kernel anterior; incertidumbre, degeneración o control fuera del perfil usan
el escáner exacto. Conserva orden de callbacks, Stop, presupuesto lógico,
primer error y bits de salida. No cambia el escáner exhaustivo ni instala una
caché global o callers en World.

Su autor valida 120 consultas independientes/304 hits y nueve consultas
originales/seis hits. Los últimos rayos reducen las evaluaciones de hoja de
28431 a 22172. Tres muestras Go de nueve consultas completas tardan
3,139–3,233ms frente a 3,452–3,466ms; ambas rutas tienen cero asignaciones por
consulta. El índice añade 4925920B nominales para los 238 streams, con delta
HeapAlloc observado de 5261144B y construcción de 100,478ms en esa muestra.
Es un intercambio CPU/memoria que requiere compartir y presupuestar; no es
ahorro de RAM de una Zone ni equivale al BVH del motor nativo.

`RunAa10ZoneGoMeshRayIndexIntegrationProof.py` integra HEAD58 más dos fuentes
nuevas y registro de fuzz explícito. Pasa 93 pruebas focales sin SKIP, vet y
76 targets fuzz registrados iguales a sus fuentes. Los cuatro inputs del
índice son obligatorios y están fijados por SHA. Se reutilizan 111029
ejecuciones del fuzz diferencial y el benchmark de autor porque sus fuentes
no cambian; el TCP58 de cuatro sesiones/227 comprobaciones se conserva como
evidencia separada y se verifica que sus fuentes siguen idénticas.

Los controles de World, SurfaceID, contextos de celdas y selección de colliders
siguen pendientes. El índice no convierte 419 referencias en colliders ni
habilita AI, ZoneLoaded o disponibilidad de juego. Contrato, límites numéricos,
presupuestos y benchmark: [perfil de índice](mesh-ray-index-ieee-lab.v1.md).
La aceptación conserva los informes originales, la revisión independiente y
el fallo inicial de fixture corregido sólo en su test. Los 58 archivos ajenos
permanecen intactos y no se reactiva CI.

## Incremento 60: frontend C# privado y worker Go real

El nuevo frontend usa Commons.Server/Session reales y un directorio propio.
No llama al handler legacy ni registra Go en ZoneSession. SessionId es un
hash del endpoint en Commons: la identidad privada usa referencia de conexión,
serial creciente, Zone/instancia y epoch. Una asignación ya ocupada rechaza
al peer nuevo sin takeover ni PrimaryFallback. El issuer del laboratorio
crece desde una semilla explícita; no se afirma continuidad durable tras
reinicios o autenticación de backends remotos.

Hello y receipts entrantes usan un framer propietario de 84B. El transporte
comprueba el bool de Session.SendAsync y aplica un presupuesto total de envío;
send true no publica actores. Tickets y capacidades Live quedan ligados a la
vida exacta. Sólo un receipt coincidente puede confirmar Begin/Update; Retire
revoca inmediatamente la capacidad anterior y un ACK de retiro viejo no
elimina el reemplazo. Stop, deadlines absolutos y disconnect terminan waiters
y retiran owners sin callbacks de gameplay.

El adaptador Go `actorpeer.Run` ejecuta el core aceptado, con Hello/ACK exacto,
timeouts, cierre por error y observadores por valor. No fabrica receipts de
rechazo si el core no proporcionó una identidad válida. El pool se reclama
tras ACK válido; cualquier salida posterior revoca el core y retira ese pool.
La cancelación interrumpe I/O; un observer síncrono debe retornar y no puede
ser interrumpido arbitrariamente. ReadTimeout limita el siguiente frame
completo, incluida la espera sin datos, y no se reinicia por cada fragmento.

El worker existente selecciona `--lab-actor-config` como alternativa exclusiva
al self-test y bootstrap legacy. Valida todo antes de conectar; comparte un
Content inmutable entre asignaciones y crea un Registry independiente por
conexión. Los NPC configurados son expectativas locales: no se envían sus
frames de spawn legacy. Un fallo cancela los siblings; esta política acotada
de laboratorio no es recuperación de todo el mundo abierto.

HEAD59 más cinco overlays Go explícitos pasa 105 pruebas focales sin SKIP y
vet; los 76 targets fuzz registrados coinciden con las fuentes. Son las 93
pruebas anteriores más ocho del adaptador y cuatro del arranque. No se repiten
campañas históricas de fuzz. El CLI compilado se reutiliza por SHA en el pase
contra C#; no se sustituye por un cliente Go efímero del probe.

La prueba C# controlada conserva 192 comprobaciones, incluidos 20 Stop tras
OnConnect confirmado y 100 carreras Stop/receipt con tareas terminales. La
prueba del CLI Go usa dos asignaciones 129/7 y 129/8, Player/NPC, getter World
150 y Begin/Update/Replace/Retire con cierre normal al vencer su duración.
El writer NPC y los getters se ejecutan en un proceso administrado separado
con assemblies existentes fijados por SHA; no se presentan como una ejecución
del World completo. La compilación complementaria sí compila World, Game y
Commons desde HEAD59 más sólo las tres clases C# nuevas: cero errores,
152 advertencias existentes y ninguna en esas clases; no despliega binarios.

Se corrigieron carreras de waiters, el cierre físico demasiado temprano y la
validación de deadlines al recibir, conservando los intentos previos. La
lectura estática del paquete NetCoreServer exacto confirma que OnConnecting
y TryReceive preceden a Server.OnConnected. No demuestra el cierre de todos
los AcceptSocket que el framework todavía no entregó al handler. Ese límite
de operación/reinicio sigue pendiente; cero owners no sustituye esa prueba.

Contratos y límites: [adaptador Go](go-actor-peer-lab.v1.md),
[arranque](go-actor-worker-config-lab.v1.md) y dossier de frontend en
`artifacts/zonego/go-private-frontend-lab`. Las revisiones independientes y
la evidencia acotada quedan en la aceptación. Se conservan los 58 archivos
ajenos y CI deshabilitado. Siguen pendientes los hooks de World/productores,
aggro/AI, simulación y el A/B RAM/CPU con Zones funcionalmente equivalentes;
no se habilita ZoneLoaded ni disponibilidad de juego.

## Incremento 61: amenaza Direct aplicada desde World

Se implementó el perfil privado optativo World Direct V2. La tabla Go posee
relaciones ligadas a vidas completas, revisiones y cotas de memoria. Aplica
los dos factores y truncados del perfil signed de World; no confunde los
getters C# calculados con el bono estadístico del helper nativo. Sus 75 vectores
incluyen 50 llamadas al Unit original fijado por SHA y un oracle numérico separado.

El coordinador exige UPDATE confirmado y fresco de cada vida por operación,
scope exacto, secuencia y revisión de tabla. Sólo reenvía el resultado del
último comando idéntico sin sumar otra vez. Retire purga ambas direcciones
antes del ACK y un fallo de purga cierra todo sin fabricar una confirmación.
El receptor TCP y el CLI Go ejecutan ese mismo coordinador. V1 conserva su
Hello y framing; V2 se selecciona explícitamente y requiere límites de tabla.

La integración conjunta pasa 129 pruebas focales únicas y vet; los 78 targets
fuzz coinciden con el script. El frontend C# pasa 161 comprobaciones V2 y 192
de compatibilidad V1. Dos procesos del CLI de producción confirman cinco
operaciones y un replay; sus 27 eventos se cotejan con los resultados C#,
incluidos contexto, SHA, aritmética, revisiones y purgas. Estos conteos no se
suman como si cada check o caso numérico fuese una nueva prueba focal.

El productor optativo ejecuta AggroEffect original desde Game recién compilado.
Snapshots Player/NPC y getters proceden de las mismas Units. Pasa 63 comprobaciones,
con 28 llamadas al efecto original, cinco Direct aplicados y dos procesos Go
negativos adicionales sin Direct. Los resultados/vistas C# coinciden campo a
campo con 36 eventos Go; se verifican seis identidades CIL. World, Game y
Commons completos compilan desde HEAD60 más 14 overlays autorizados: cero
errores y 152 advertencias existentes, ninguna en esos overlays. Fuentes,
obj y assemblies permanecen en RAM; no se copian runtimes ni se despliegan.

La revisión corrigió carreras de publicación, retirada y disposición del CTS.
Close conserva los rechazos hasta terminar cancelación/revocación y alcanzar
quiescencia con Directory detenido. Las referencias previas permanecen protegidas
aunque pierdan scope; un scope desconocido tampoco autoriza fallback nativo.
El presupuesto de referencias fuertes es acumulado y explícito para este perfil
de laboratorio; todavía no es una política de operación indefinida del servidor.

El efecto toma una sola muestra aleatoria. El perfil Go valida su finitud y
rango int32 antes del cast; sin registro, legacy castea la misma muestra y
conserva sus ramas anteriores. Los intentos previos y sus bytes se mantienen
como historia, sin atribuir sus resultados a fuentes modificadas después.

Contratos: [tabla](world-direct-threat-table-lab.v1.md),
[wire](go-world-direct-threat-wire-lab.v1.md),
[coordinador](go-world-direct-coordinator-lab.v1.md),
[receptor](go-world-direct-peer-lab.v1.md),
[frontend](go-world-direct-frontend-lab.v1.md) y
[productor original](world-direct-world-producer-lab.v1.md).
Todavía no se actualiza Npc.AggroTable. No se repiten skills ni se anuncian AI,
ZoneLoaded, disponibilidad de juego o ahorro de RAM de una Zone funcional.

## Incremento 62: componentes World y recuperación de la réplica Go

La integración del crédito hizo necesario cerrar la autoridad numérica. World
ya consume Npc.AggroTable para contribución, relaciones, quests y muerte; sus
consumidores forman parte de una secuencia síncrona. Se conserva esa autoridad
y Go recibe una réplica compacta absoluta Damage/Heal/Direct para la futura AI.
No hay un segundo mirror de filas en C# ni una continuación de gameplay desde
el ACK. La decisión y sus límites constan en
[autoridad World](world-threat-authority.v1.md).

El perfil privado H3 negocia versión 3/features 0x2f. Sus vidas estables incluyen
token, ObjID, tipo y SHA de admisión; revisiones World pueden saltar al coalescer
snapshots completos. La tabla Go valida todo antes de aplicar, limita filas y
capacidad retenida, conserva terminales y purga vidas retiradas. UPDATE de stats
no modifica componentes confirmados. La integración pasa 144 pruebas focales
únicas y vet; el script registra 80 fuzzers. Los conteos de checks y vectores
no se suman como nuevas pruebas focales.

Game captura Add/Heal/Reset/Copy/Clear, NoFight/Returning y muerte sin repetir
los efectos. El pase original conserva 122 comprobaciones. El frontend tiene
pases controlados de 34 y 110 checks, además de 192 V1 y 161 V2; los positivos
históricos se mantienen ligados a sus fuentes exactas. El recorrido con Units
originales pasó 55 comprobaciones: 16 snapshots, un replay y tres componentes
iguales entre outbox World, C# y el store Go. La contribución y la muerte ocurren
antes de liberar el ACK retenido; sus eventos se producen una vez. No se afirma
pago de quests, XP ni botín con los fixtures de datos de este laboratorio.

La prueba posterior con el código de cierre actual pasa 14 comprobaciones y
compila World/Game/Commons completos en RAM dentro de Linux. Corta TCP con un
ACK real retenido: World conserva 12 y aplica el siguiente efecto hasta 15,
sin relay nativo ni retry. Otro epoch recupera un baseline WorldRevision 3 con
15 en el CLI Go de producción. Ambos stores se purgan al cerrar. Se reutiliza
el mismo ELF Go fijado por SHA, sin recompilarlo por cambios de C#.

El cierre antiguo no puede afectar al stream nuevo. Cuatro API Game validan su
StreamId y actúan bajo el mismo gate: dequeue, Unsynced, stop y detach. El delta
pasa 82 comprobaciones focales, incluidas esperas controladas y límites de
contador. Se preservó por SHA el helper anterior y se auditó que el delta no
cambia aritmética, captura ni efectos; los 122 y 55 históricos no se repitieron
ni se presentan como nuevas ejecuciones del helper modificado.

Contratos: [captura Game](game-aggro-facts-lab.v1.md),
[leases de stream](game-aggro-facts-stream-lease-lab.v1.md),
[tabla/wire](world-threat-facts-lab.v1.md),
[coordinador/receptor](go-world-threat-facts-core-lab.v1.md),
[frontend](go-world-threat-facts-frontend-lab.v1.md) y
[puente World](go-world-threat-facts-world-bridge-lab.v1.md).
El perfil queda explícitamente fuera de Program. No acepta target/percepción,
AI, cierre de todas las rutas de sockets del framework, operación prolongada,
ZoneLoaded o ahorro de RAM/CPU de una Zone funcional.

## Incremento 63: estado por vida, captura acotada y transporte H4

Se conectó el estado actual de Character/Npc al store Go por vida y revisión,
sin readmitir actores para moverlos o actualizar HP. El perfil H4 versiona pose
World, rotación en radianes, Scale y HP/MP signed crudos, con flags efectivos
Visible/Stealth/NoFight/Returning/Dead. No interpreta Invisible como percepción
ni deduce CanAttack o rango de esos bits. Conserva los facts numéricos H3 y sus
secuencias independientes.

Game captura con sus getters originales y devuelve un DTO por valor, sin Unit,
Transform o Buffs retenidos. El caller debe proporcionar un punto quiescente;
los checks before/after no prometen atomicidad global. World instance 0 es válida
si existe y se distingue del sentinel sin instancia. El pase inicial de captura
conserva 79 checks; el delta de scratch pasa 20 sin repetirlos. Tres pares A/B
de 2000 capturas muestran 536 B menos por captura: sin parent 536→0 B y con el
parent del fixture 584→48 B. El getter original conserva esos 48 B. El helper
anterior se reconstruye por fuente exacta y sólo se renombra para el A/B; no se
presenta como ejecución de un DLL histórico ni medida de RSS de una Zone.

Go guarda la última muestra en la entrada viva existente, sin otro mapa de
actores. Los 64 B inline por actor amd64 también afectan a perfiles anteriores.
El lookup no sustituye una muestra ausente por el snapshot BEGIN. UPDATE de
stats la conserva; retiro y cierre la purgan. Raw HP0→positivo está permitido
en la misma vida y no elimina terminalidad OwnerDead de H3.

La integración completa pasa 154 pruebas focales únicas y vet; el script registra
81 fuzzers. Cuatro vectores Python obligatorios verifican bits y offsets C#/Go,
incluidos instancia 0, signed extremos y cero con signo. Se ejecutaron 39727 casos
del fuzzer nuevo y 32674 del Hello modificado con semilla H4; no se atribuyen las
campañas de versiones previas a estas fuentes nuevas.

World/Game/Commons completos compilan desde HEAD62 más 19 overlays explícitos,
en RAM Linux. El pase combinado tiene 0 errores y 152 warnings existentes, cero
en overlays. Pasa 155 comprobaciones de wire/frontend controlado y 24 con Units
originales y el CLI Go de producción. Ocho muestras y un replay coinciden con
las capturas Game, bytes TCP, ACK y valores realmente guardados en Go; se verifican
las mismas vidas, HP/MP crudos, parent/rotación/escala/tags, stats, retiro y purga.
Se reutiliza el ELF Go fijado por SHA, sin reconstruirlo por los cambios C#.

El puente captura todo el batch antes del primer await y comparte ownership del
pump con facts. Los ACK sólo confirman muestras; no revierten cambios World ni
aplican HP, pose o buffs. La prueba asigna HP directamente; no es una aceptación
nueva de DamageEffect, muerte, resurrección o recompensas. El primer intento de
compilación se conserva: tres nombres de campo incorrectos del puente se
corrigieron y justificaron el segundo build, sin repetir Go.

La investigación cerró además una unidad local de selección nativa con siete
cuerpos, 1231 instrucciones y 4858 bytes PE: primer challenger, prioridad raw,
histéresis y claves de orden distintas del score. No demuestra un máximo global
ni estabilidad universal de empates. La
[selección/cancelación nativa](native-aggro-target-selection.v1.md) conserva las
evidencias previas, vectores estáticos y callees todavía abiertos; estas reglas
no se presentan como AI ya aplicada por Go.

Ver [contrato/alcance](actor-observation-lab.v1.md),
[captura Game](game-actor-observation-lab.v1.md) y
[frontend y prueba original](go-actor-observation-frontend-lab.v1.md).
Las muestras confirmadas no prueban vigencia actual. Siguen pendientes frecuencia,
expiración, scheduler productivo, percepción, reglas completas de target, física,
operación prolongada, routing y el A/B RAM/CPU de Zones funcionalmente equivalentes.

## Incremento 64: resúmenes constantes y replay contra el Go actual

GoActorSession conserva tres contadores por sesión, propiedad del receive loop,
para Player, NPC y vidas observadas. Summary deja de recorrer el mapa de actores.
Sólo cambian tras admisión/primera observación comprometidas o retirada de una
vida; rechazos, replay y UPDATE no los duplican. Close los pone a cero. Un rescan
independiente en los tests verifica las transiciones y el límite de 10.000 vidas.
No se introduce otro mapa por actor ni concurrencia arbitraria de la sesión.

El receptor comprueba Observe antes de construir eventos o solicitar summaries.
Cuando falta observer conserva validación de vida, ACK, deadlines y cleanup.
Los facts usan una validación del owner sin clonar sus filas; un self-row ausente
continúa siendo válido, mientras owner ausente/cerrado o vida incorrecta fallan.
El resumen de owners terminales todavía puede recorrerlos si hay observer;
este incremento no convierte toda la observabilidad de aggro en O(1).

Cinco tests nuevos, vet y 24 muestras del benchmark pasan en Docker Linux. Con
10.000 Player sintéticos admitidos y la mitad observados, Summary cambia de
197.865 a 5,014 ns/op de mediana. La pareja de summaries cambia de 423.233 a
29,41 ns/op, con cero owners de facts. Ambas versiones dan 0 B/op y 0 allocs/op.
Estos getters no miden un tick, sockets, JSON, RSS ni CPU de una Zone funcional.
Los tres contadores añaden tres int por sesión. Ver
[contrato, invariantes y medición](actor-summary-constant-lab.v1.md).

La integración completa de HEAD63 más los seis overlays Go pasa 159 focales
únicos y vet, con 81 fuzzers registrados. Se construye una sola vez el ELF actual.
Un [replay TCP](actor-observation-replay-lab.v1.md) le entrega los bytes C# del
archivo aceptado63: 18 frames World, incluido un duplicado, y 16 respuestas Go
idénticas. Los 19 eventos completos coinciden con la grabación, preservando
int64 y cero con signo. El checker independiente reconstruye estado raw, vidas,
SHA y ACK de las ocho muestras; hay nueve eventos de observación por un replay,
un terminal H3, dos retiros y cierre con purga. El CLI cierra por su duración,
sin que el servidor provoque ese cierre. Fuentes e inputs no cambian durante
las pruebas.

El tramo C#/Game conserva los bytes aceptados63. No se recompila SDK ni se
repiten como si fueran nuevas las 155+24 comprobaciones históricas. El replay
usa observer real; el camino sin observer tiene sus propios tests. No cambia
wire, gameplay, routing, scheduler, percepción ni readiness. La comparación de
RAM/CPU con una Zone funcionalmente equivalente continúa pendiente.

El avance paralelo se evalúa por puntos cerrados, integrados y validados por
hora con alcance comparable. Tareas abiertas, tests contados y mejoras de un
microbenchmark no son por sí solos una medida de productividad del desarrollo.

## Incremento 65: NPC continuos y retirada por vida World

El perfil H4 puede seleccionar un pool privado reutilizable de expectativas de
spawn validadas por catálogo. El Registry anterior consume cada petición una
vez; el pool nuevo admite una vida por slot y lo libera sólo tras RETIRE válido.
La nueva vida exige otro token/generación, incluso con ObjID o bytes de admisión
idénticos. La decodificación completa y los checks de hash, namespace, capacidad
y generación preceden al commit. No se fabrican pending Registry ni se emiten
peticiones de spawn/removal nativas. World sigue creando el NPC.

El pool no retiene otra copia completa del NPC. Guarda expectativas e índice
inmutables y estado mutable fijo de 16 B por slot amd64; GoActorView mide 472 B
con su nuevo handle privado no serializado. Ese campo afecta también al layout
de perfiles anteriores. Estas cifras no incluyen strings, mapas o runtime y no
son una medición de RSS de Zone. La cohorte explícita sigue limitada a 1024
expectativas; el manifiesto mundial y contextos dinámicos no quedan cerrados.
Ver [contrato y límites](reusable-npc-slots-lab.v1.md).

La integración Go pasa 164 focales únicos y vet, con 81 fuzzers registrados.
El pase focal anterior de este delta pasó 44 tests, incluidos cinco nuevos y
64 vidas NPC sucesivas manteniendo un Player. Sólo se construyó una vez el CLI
actual; los cambios C# posteriores reutilizan ese mismo ELF por SHA.

El [puente por actor](go-actor-bridge-lifecycle-lab.v1.md) distingue ReplicaOnly
de WorldLifeEnded. ReplicaOnly no borra relaciones ni crédito y rechaza una
dependencia entrante de otro owner registrado. Permite readmitir la misma Unit
viva con nueva vida Go y baseline/stream nuevos. WorldLifeEnded fija Ending
antes de callbacks, limpia relaciones exactas sin esperar ACK y finaliza su
Source/reserva una vez. Ended conserva un fence escalar y no vuelve a legacy
por tener SourceNULL. Las limpiezas de fuentes antiguas siguen permitidas y no
pueden eliminar una Unit nueva que reutilizó el ID.

Los pumps comparten una barrera de membresía. Un request enviado se drena antes
de RETIRE; no se validan después del await los campos de una Unit ya eliminada.
El registro durante un pump rechaza sin perder un baseline. Facts y observación
seleccionan O(batch) referencias y el retiro desvincula físicamente sus colas.
Si una limpieza no puede terminar, queda Ending en cuarentena acotada; Repair
requiere referencias, vida y stream exactos y quiescencia World. Repara lo
pendiente sin reabrir la réplica ni inventar un retiro aceptado.

La primera compilación World/Game/Commons pasó con 0 errores y 152 avisos, pero
el harness histórico62 retiraba un Player directamente por Directory y dejaba
el binding antiguo. Se conserva ese run fallido y sus fuentes reconstruidas
con SHA comprobado. Una copia nueva del helper cambia sólo nombre y esa llamada
por la API ReplicaOnly del puente; el original permanece intacto. El segundo
build, justificado por esa adaptación y los casos nuevos de cuarentena, pasa
también con 0 errores y 152 avisos. Los objetos, assemblies y contexto fuente
se construyen en RAM Linux; no se copia un runtime completo a disco.

La [prueba conectada actual](actor-bridge-lifecycle-proof-lab.v1.md) pasa 55
comprobaciones de autoridad **adaptada**, 14 de recuperación y 230 del nuevo
lifecycle/fallos; las 201 de churn sano están incluidas en esas 230. Prueba ocho
ciclos con dos NPC y dos Player, excediendo el límite histórico de cuatro
bindings, con 17 Tasks de retiro retenidos. Los NPC se registran en World y su
Delete original retira los índices antes del await/ACK. Las weak references de
16 NPC y 16 Sources retirados se recolectan mientras sobreviven puente, tareas y otras
vidas. El recorrido original ReduceCurrentHp/DoDie conserva el orden de crédito
y muerte con ACK retenido; no se presenta como aceptación completa de
DamageEffect.Apply, quests, XP o todas las rutas de loot.

El checker independiente reconstruye los ACK desde 356 frames TCP y compara
189 eventos con vidas, revisiones, estados y filas realmente guardados en Go:
20 admisiones —18 NPC y dos Player—, 20 RETIRE, 55 snapshots absolutos y 72
observaciones. Cuatro ACK reales se retienen: dos de registro y dos durante
retiro. Las filas supervivientes conservan sus componentes. Reentrancia y
cuarentena cierran la réplica, purgan Go y no reciben un RETIRE exitoso falso.
La reparación libera sólo la reserva correspondiente y conserva la otra fuente.

La investigación paralela cerró diez cuerpos originales más, 599 instrucciones
y 2535 bytes, con 25 derivaciones estáticas. Hay evidencia positiva de caminos
de muerte/resurrección para el byte8592, sin demostrar iff HP ni H4 Dead. El
helper espacial depende de fórmulas y callback aún abiertos; no prueba LOS/FOV
ni una distancia euclídea. Ver [elegibilidad espacial](native-target-eligibility-spatial.v1.md).

Esta entrega no instala hooks en Program, Npc.Delete o scheduler productivo.
Sigue pendiente consolidar bootstrap, población y H4 bajo un único owner por
ticket/Zone/instancia, resolver la identidad espacial y proteger movimientos
frente a reutilización de IDs. AI, física completa, manifiesto mundial,
operación prolongada y comparación RAM/CPU funcional continúan abiertos.

## Incremento 66: bootstrap y H4 bajo un único owner

El perfil combinado conserva un solo actor store por Zone/asignación y comparte
el catálogo. Un ticket une la referencia normal, el assignment H4 completo,
generación y mapping World; no se infiere por IP u orden. La creación se ejecuta
en la fábrica original de World y ambos canales reciben el mismo cuerpo WZ2.
El [contrato semántico](zone-runtime-owner-lab.v1.md), el
[adaptador](zone-runtime-transports-lab.v1.md) y el
[owner World](go-zone-backend-owner-lab.v1.md) documentan sus límites.

La [prueba conectada](zone-runtime-connected-proof-lab.v1.md) pasa 223 checks,
cuatro procesos, dos copias y ocho ciclos. Los checkers contrastan 15 nacimientos,
ocho RETIRE y 243 frames con vidas y objetos World reales. Ocho Npc y ocho Sources
se recolectan manteniendo otros actores y ocho Tasks terminados. Join duplicado,
ticket viejo, pérdida de cada peer y remove legacy de siete bytes no conceden
autoridad a otra vida. El cierre por duración termina incluso con stdin abierto.
Pasan 177 focales Go, vet y compilación Linux; 82 fuzz están registrados, sin
repetir sus campañas. C# compila con 0 errores/153 avisos documentados.

Dos fallos reales quedan preservados: un aviso de facción tardío tras RETIRE y
un bloqueo de stdin al finalizar. El primero ahora es diagnóstico sin mutación
de actores; el segundo usa un pipe Linux pollable y una prueba de fd0 heredado.
El SDK final prueba las correcciones con fuentes propias congeladas. Ningún
cliente, runtime o checkout completo se copia a disco; los builds viven en RAM.

La aceptación es de esta cohorte ambient, no de todos los spawns/calendarios.
No habilita movimiento por ID, PlayerEnter, ZoneLoaded, AI ni servicios del juego.
Sigue pendiente el envelope de acciones por vida sobre este mismo owner, su
integración con población/geometría, operación prolongada y comparación funcional
de RAM/CPU. El objetivo completo sigue en progreso.

## Incremento67: movimiento y retirada por vida en el mismo owner

H5 es un protocolo privado nuevo y explícito, conservando los formatos H1–H4.
El [contrato](go-zone-actions-contract.v1.md), el
[control del worker](go-zone-actions-transports-lab.v1.md), el
[aplicador World](go-zone-actions-world-lab.v1.md) y la
[prueba conectada](go-zone-actions-probe-lab.v1.md) fijan el alcance.
No añade otro registro NPC ni32 bytes por actor para un hash; calcula el baseline
desde la observación existente y conserva un pending y un resultado por owner.

Pasan203 pruebas Go sin omisiones, vet y compilación Linux;84 fuzz están
registrados. La revisión encontró y corrigió el plazo de escrituras bloqueadas:
acción, RETIRE receipt y heartbeat respetan el mismo ActionDeadline. Las campañas
de180855 y14 casos pertenecen a fuentes anteriores a los dos últimos ajustes
documentados, no se presentan como campañas actuales del build integrado.

El SDK conjunto pasa316 comprobaciones:223 del recorrido positivo, que incluyen
159 de wire y las pruebas controladas H1–H4, más93 de diez modos negativos.
Usa11 procesos Go secuenciales,494 frames y322 eventos. C# compila con0 errores
y157 avisos (153 del baseline y4 del Tool). El primer intento fallido queda
preservado: la instrumentación accedía a coordenadas privadas de Region; usa
ahora su Id público y el resolver original, sin modificar el producto por ello.

Se prueban mappings normal0/runtime7/spawnRoute7 y normal8/runtime8. La fábrica
original crea tres vidas en el recorrido positivo; Move WORLD cruza una región,
Stop se envía una vez y
el idle repetido se suprime. Sólo recibe movimiento el cliente de captura
pintado y Ready. Replay no repite efectos; baseline viejo/ausente, ticket
incorrecto, replay conflictivo, movimiento legacy, fallos de transporte y los
killswitch producen los resultados documentados. RETIRE progresa mientras la
acción espera; reutilizar el ID no concede autoridad a la referencia anterior.

El checker independiente compara siete requests con siete ACK por multiset de
SHA, reconstruye siete baselines desde observaciones confirmadas y comprueba
tres pares completos de cuerpos por scope/hash. Contrasta región/AOI en los
registros World y la secuencia causal de la observación nueva antes de rechazar
el request retenido. No convierte mensajes repetidos en nuevos commits.

Pump entre acciones es el flujo del controlador; el gate comprueba revisión
confirmada y State48 actual. Si State48 permanece idéntico, la muestra puede
seguir siendo válida: no hay un contador de consumo adicional por NPC. La prueba
usa transportes de captura y un dispatcher serial inyectado, con hold de ObjID0ms;
no acepta el hold normal60s, todos los interleavings, cliente retail ni scheduler
productivo. Continúan abiertos AI, integración con población/geometría y el
A/B funcional de RAM/CPU. El objetivo completo sigue en progreso.

## Incremento68: captura periódica y gates de movimiento para la escena integrada

Comportamiento conectado demostrado: World captura los NPC de la fábrica
original en dos copias, entrega sus observaciones al mismo store Go y agrupa
llamadas concurrentes sin una cola de vencimientos. Stop/Drain reúne el trabajo
real pendiente; Dispose libera exactamente su inscripción. Timeout, pérdida de
peer y callbacks viejos conservan la vida y el cierre de la asignación correcta.
El [dossier de ejecución](world-capture-schedule-probe-lab.v1.md) distingue los
158 checks del productor, los25 de Stop+Drain sin Dispose y los87 de elegibilidad.
Estos últimos incluyen70 del helper, no87+70. El agregado del SDK intermedio
falló después de completar StopDrain; no se presenta entero como aprobado.

La policy World rechaza modelo/stance ausentes, Root, modificador de velocidad
distinto de1 y controlador Running. Rechaza tanto Move como Stop sin cambiar
pose ni forzar idle. Los positivos de esta policy son acciones directas World
sin desplazamiento, con getters, buffs, bonus y controller originales. No prueban
persecución ni peticiones H5 de acción por TCP. La fixture inicial omitía el cache
BuffGameData; se corrigió cargando tres tablas DATA vacías con Load/PostLoad
originales y conservando por separado errores primarios y de limpieza.

Go ya puede [visitar sus slots y observaciones existentes](npc-observation-scan-lab.v1.md)
con presupuesto y cursor estables. El guard de plazos usa una cota conservadora
cacheada; su recomputación sigue siendo O(slots+contextos). No se añade otro
almacén de actores ni estado por NPC. Pasan207 pruebas Go, vet y build Linux;
84 fuzzers permanecen registrados, sin repetir campañas ni sumar los111 tests
focales previos a ese207. Las fuentes productivas C# son idénticas en los tres
pases. Los registros crudos permiten contrastar37 observaciones/ACK del productor
y12 de los suplementos; los ACK retenidos prueban emisión Go, no recepción World.

Bloqueo del recorrido completo: aún faltan la admisión de geometría de la ruta,
el jugador y su target por vida en este owner, la locomoción en combate, el
ataque World y el retorno integrado. La prioridad vigente del usuario es cerrar
esa escena antes de generalizaciones u optimizaciones adicionales. La investigación
acotada encontró un NPC existente8172 frente a la puerta real sol_villgate01:
la línea hacia una posición provisional del jugador corta un triángulo físico.
Una consulta al navmesh original ofrece un detour de26,344m y muestras de terreno
para sus23 puntos; esto no admite el corredor, sus alturas intermedias ni el
volumen del NPC. El jugador necesita una altura fundada en el terreno.

Siguiente acción: cerrar ese corredor y su regreso contra todas las referencias
físicas relevantes, y conectar detección/persecución/ataque sobre las mismas
vidas y autoridad World. El inventario ya identifica un gate necesario: la
policy actual sólo admite nonbattle, mientras el original usa flags InCombat.
También Skill.Use omite el range check para NPC bajo ZoneAuthority; el ataque
necesitará un guard World explícito basado en las reglas y datos originales.
El NPC8172 aplica además el buff pasivo3590 desde su fábrica: entre sus
modificadores figura MoveSpeedMul+300. No puede usarse una plantilla sin esos
buffs para eludir el requisito actual de multiplicador1. La escena necesita
transportar y validar su velocidad fresca junto con stance y estado de combate;
el valor final debe medirse con todas sus dependencias originales cargadas.
No se fuerza un estado fuera de combate ni se usa daño directo para ocultarlo.

La prioridad queda conservada en roadmap, política del backlog y checkpoint de
continuidad. El objetivo global permanece activo: no hay escena autónoma aceptada,
ZoneLoaded, operación de Zones de jugadores ni medición de RAM funcional equivalente.
Se mantienen las58 fuentes ajenas y el CI remoto deshabilitado.

## Incremento69: escena mínima integrada sobre geometría original

El mismo worker Go y el Tool existente en Docker completan el recorrido:
guardia8172 y Character visibles en World179/copia7, detección, persecución
por el entorno de la puerta original, Basic2 aplicado por World/Game, daño
HP1000→0, retirada ReplicaOnly del jugador, regreso y limpieza. Se conserva
NPC256/token1 y Player1698/token2 durante sus vidas. No hay control manual por
paso ni daño calculado en Go. El recorrido tarda35,42s y el regreso queda a1,981m
del origen observado, con targets nulos, aggro vacío y sin combate.

La auditoría de los frames enlaza606 requests y sus ACK por ticket, vida,
secuencia, SHA y baseline. Las365 poses Move Applied aparecen en H4 World y
suman41,15m; los597 segmentos de traslación propuestos pasan el contraste contra
las1024 partes del conjunto original configurado y el límite de velocidad
fresco. Hubo233 movimientos y4 solicitudes Basic rechazados por los guards;
no se cuentan como mecánicas aplicadas ni se relajan para mejorar la cifra.
Dos usos Basic originales terminaron aceptados. La respuesta de skill no es
prueba de daño: lo son el HP World/H4 y la aplicación original observados.

Evidencia vigente: `artifacts/zonego/world-capture-schedule-probe/`
`run-20261207T221535834018Z`: SDK PASS392, 0 errores/154 warnings, fuentes e
inputs estables; Go actual PASS235 más vet/CLI antes del SDK, sin sumar ambos
conteos. Los dos primeros pases fallidos quedan conservados: omisión de un
overlay del bridge y observador de Hello limitado aH5. Se corrigieron el mapa,
el guard previo a compilación y los dos helpers existentes, sin otro harness.

Al terminar se drenan ambos owners y la aserción ejecutada del Tool comprueba
ambos Worlds vacíos. Los owners Go cierran sin actores, births ni pendientes.
El cierre de Go7 registra read timeout por el final de duración; no se afirma
EOF limpio. Los4 ERROR/34 WARN incluyen el drop de mochila por DI DoodadManager,
loot None y gates quest/sphere sin filas: muerte/loot/quests completos no se
aceptan. `movement_or_attack_executed=false` en Describe es un disclaimer
constante heredado del setup, no un contador que invalide las poses y HP reales.

La aceptación es de esta cohorte sobre obstáculos estáticos configurados:
no cierra AI nativa completa, geometría dinámica/global, Back/timers, canary,
ZoneLoaded ni RAM de Zones funcionales equivalentes. El laboratorio mantiene
sin instalar los relays legacy de daño/points/casting-stop; su convivencia
productiva sigue abierta. No se operaron Zones de jugadores. Las58 fuentes
ajenas permanecen intactas y el CI remoto sigue deshabilitado.

Siguiente riesgo esencial: verificar retirada/desconexión mientras la aplicación
original diferida está pendiente, conservando el drain por vida y evitando
impactos tardíos sobre una vida retirada o reutilizada. Se reutiliza este Tool,
sin una fase previa ni reiniciar lo aceptado. Después se amplía por capacidades
y se mide el coste con contenido y carga equivalentes; el objetivo global y
las20 tareas permanecen abiertos en sus alcances completos.

## Incremento70: aislamiento del routing legacy por scope Go

Se corrige un desvío real: al no estar Go en ZoneLoaded, la búsqueda legacy
podía elegir otra copia Native cargada mediante fallback. El Registry existente
ahora protege el scope espacial/runtime y sus alias Join0, incluso Revoked/Closed
hasta su disposición. Rechaza reservas superpuestas y población Native previa.
PlayerEnter filtra destinos y conserva el rechazo a través de los fallbacks;
Program usa esos helpers también en buffs, gimmicks y flushes. La fábrica
original protege sus callbacks de buffs anteriores al índice World mediante
su contexto síncrono existente. No añade otro almacén de actores ni estado por Unit.

El mismo recorrido original sigue completándose: detección, persecución por
la geometría admitida, Basic2 World/Game, HP1000→0, retirada del Player, regreso
a1,980m y limpieza. El SDK Linux de
`world-capture-schedule-probe/run-20261207T230839348756Z` pasa404 comprobaciones,
con0 errores/154 warnings y fuentes estables. La auditoría enlaza542 requests/ACK,
365 movimientos aplicados con poses H4 y535 segmentos propuestos. Conserva
las vidas originales, targets nulos, aggro vacío y ambos owners Go vacíos;
World vacío sigue acreditado por la aserción ejecutada tras ambos Drain.

Con un destino Native de captura disponible y fallback habilitado, las rutas
Go permanecen nulas al admitir, retirar la réplica y cerrar. Se observan dos
callbacks reales SpawnBuff antes de indexar el NPC: ambos quedan protegidos.
Los controles también distinguen alias poblado, reserva duplicada, copia Native
permitida y Joined frente a Loaded. Los sinks Native son ISession de captura;
no son servidores Native reales. Program compila y se revisan sus consumidores,
pero Main y los delegates productivos de daño/points/stop no se instalan en el
probe. Es aislamiento de destino conocido, no prueba de fullLife para callbacks
heredados por ID, gameplay mixto ni handoff. Ver el
[dossier vigente](world-capture-schedule-probe-lab.v1.md).

Se corrige además la hipótesis del siguiente paso del incremento69: Basic2
actual aplica inline en World/Game. Su delay wire10 se convierte a0ms; las
animaciones automáticas1/2 no añaden demora. El intento de retener un callback
diferido no alcanzó ese punto y falló por timeout en
`run-20261207T223830017998Z`; se conserva y se retiró su candidato de código.
No se fuerza una demora para fabricar aceptación. La cancelación diferida queda
pendiente para una habilidad original que realmente programe efectos.

Go no cambia: se reutilizan PASS235, vet y CLI con los349 inputs idénticos al
build y al Git publicado69. No se suman esos235 al404 del SDK. Persisten los
4 ERROR/34 WARN de la fixture y el timeout de cierre por duración; muerte/loot,
quests, AI completa, geometría dinámica/global, ingreso productivo y ahorro de
RAM funcional no quedan aceptados. Las58 fuentes ajenas permanecen intactas.

Siguiente acción concreta: mover el Player vivo mediante CSMoveUnitPacket.Decode
original en este mismo Tool y comprobar Transform World→H4 de la misma vida→
replanificación NPC hacia el destino nuevo, sin control manual del NPC. La lectura
del handler publicado confirma que escribe Transform aunque no envíe un relay
WZ. Quedan por demostrar esa interacción y la serialización productiva; no se
atribuye al handler una validación de velocidad/fullLife que hoy no tiene.
El objetivo global y las20 tareas conservan su alcance; el CI remoto sigue pausado.

## Incremento71: entrada original del jugador y persecución actualizada

El Player se desplaza por el último tramo admitido de la escena mediante
CSMoveUnitPacket.Decode original, con su Character/GameConnection reales de
fixture. Go recibe la nueva pose con la misma vida y el NPC continúa la
persecución, aplica Basic2 World/Game, observa HP1000→0 y regresa tras retirar
la réplica del Player. Se conservan las mismas vidas, targets y aggro terminan
vacíos y la aserción ejecutada tras Drain verifica World vacío.

El SDK Docker `run-20261207T234106440993Z` pasa836 comprobaciones con0 errores,
154 warnings y fuentes/inputs estables. Son53 cuerpos CS36B:52 Move y1 Stop,
con3,152m de recorrido3D en5,203s. Root decodifica sus posiciones por separado
y contrasta los bits World y el límite XYZ de todos los pasos. El Player conserva
sus getters reales1×1; la cota es una condición de la fixture y no una capacidad
anticheat atribuida al handler. La rama ejecutada es la original local con
ZoneAuthority=true y RelayMoveToZone=null; no es ingreso por socket ni Main.

La auditoría enlaza H4 Playerrev102/ACK756, H4 NPCrev103 y Move posterior761
sin Basic previo; el Basic Applied128 usa la misma vida Player y su rev131 en
el digest conjunto reconstruido. El cambio de XY exige replanteo por el flujo
determinista del código Go congelado. No hay evento de replanteo ni prueba de
una dirección distinta del prefijo anterior. Las460 peticiones/ACK coinciden
por ticket, vida, SHA y baselines. Las310 poses Move Applied aparecen en H4;
los455 segmentos propuestos se separan de las1024 partes originales y cumplen
la cota3D de50ms con su movilidad fresca (2,34 o7,02m/s según estado original).
Los146 Move y1 Basic rechazados conservan sus guards. El regreso queda a1,977m.

Se conservan tres intentos fallidos: faltaba SusManager real en la fixture;
el muestreo raw de placement saltaba0,297m y excedía la cota XYZ; y el estímulo
inicial demasiado lento permitía al NPC llegar a rango antes de finalizar.
El pase vigente provisiona SusManager con el WorldManager real una vez, usa
WorldTemplate.GetHeight bilinear original sólo para el Player de este modo y
pide avances dentro del mismo límite de velocidad y tiempo real. Registra
intentos antes de validar/Decode; no cambia el código del juego ni del worker.
Las alturas C# no se declaran idénticas a las de Go o la física nativa.

Se reutilizan PASS235 Go, vet y CLI con349 inputs idénticos al build y Git70;
no se suman al836. Los dos owners Go terminan vacíos, con timeout de lectura al
acabar la duración; no EOF limpio. Persisten4 ERROR/34 WARN de las dependencias
incompletas descritas en el [dossier](world-capture-schedule-probe-lab.v1.md).
Loot/quests, CancelAndDrain diferido, AI/física completa e ingreso/dispatcher
productivos siguen abiertos. No hay medición de ahorro RAM funcional equivalente.

Siguiente bloqueo esencial: la exclusión real entre captura/commit Go y escritores
de red/Game. Identificar el punto de despacho existente que pueda proporcionar
esa autoridad por World, sin declarar TaskManager o Task.Run como serialización.
Se reutiliza la escena para probar el componente real que resulte necesario.
Las58 fuentes ajenas siguen intactas y el CI remoto permanece deshabilitado.
El objetivo global y el alcance completo de las20 tareas siguen en progreso.

## Incremento72: exclusión real entre red, tick y acciones Go

Una instancia World puede construirse con un gate síncrono propio, antes de
publicarse o admitir escritores. Se conserva el constructor público anterior;
el gate es readonly, vive con ese World exacto y no se activa, sustituye ni
libera durante Revoke/Dispose del backend. No es otro scheduler ni almacén de
actores. Monitor permite reentrancia física del mismo hilo; el permiso no se
hereda a Task.Run y se rechazan scopes anidados de otro World, incluido el bypass
sin gate. Los Worlds no seleccionados conservan su ruta histórica.

GamePacket protege Read y Execute y revalida referencias de conexión, Character
y World tras esperar. WorldManager protege el tick virtual completo de Character,
mate y slave. La reserva Go entra dentro del Action del dispatcher, conservando
fuera las esperas de transporte, recibos, cancelación y drain. La selección es
por World desde construcción; no acepta hot-attach ni handoff concurrente.

El SDK Linux `run-20261208T001105347032Z` pasa868 comprobaciones, cero errores y
154 warnings en153,687s. La cohorte optativa usa el componente productivo, sin
crear hilo ni cola de la fixture. Una acción Go original mantiene el gate mientras
un CS Decode y el ActiveRegionTick original llegan desde hilos distintos:
Started, WaitSleepJoin y WaitingWriters2, con posiciones, HP y MP intactos vistos
por el holder. Tras liberar, ejecutan sus cuerpos completos; el tick produce
HP1000→1070 y MP500→578 con getters y fórmulas originales. Es una invocación
controlada de1s, no prueba de cadencia productiva. El hold precede al closure Go
completo, no intercepta su lectura interna del digest.

Se confirma reentrancia, ausencia de permiso heredado en Task.Run y progreso de
World8 independiente de World7. El Player recorre el mismo tramo con53 cuerpos
CS36B y H4rev106/ACK784; sigue Move NPC107/global789 antes de Basic. Basic142 usa
la misma vida Player/rev151 y causa HP1070→0. Las465 peticiones/ACK conservan
ticket, vida, SHA y baselines reconstruidos;312 poses Move Applied aparecen en
H4 y los458 segmentos propuestos pasan las1024 partes originales y su cota3D
con movilidad fresca. Los147 Move y3 Basic rechazados conservan sus guards.
Hay captura y retiro ReplicaOnly concurrentes, regreso a1,976m y limpieza:
ambos owners Go vacíos y aserción ejecutada de ambos Worlds vacíos bajo sus gates
tras Drain. Un cierre Go conserva timeout; no se afirma EOF limpio general.

El primer SDK se conserva fallido: el DTO de evidencia declaraba uint[] y el
helper original devolvía int[]. No ejecutó el recorrido. Sólo se corrigieron esos
dos tipos antes del pase vigente, sin modificar el producto. Go no cambia: se
reutilizan235 pruebas, vet y CLI con349 inputs idénticos; no se suman al868.
El [dossier](world-capture-schedule-probe-lab.v1.md) distingue fuentes, ejecuciones
y límites. Persisten4 ERROR/34 WARN de dependencias de la fixture incompletas.

Esta aceptación cierra la exclusión de los escritores probados en el recorrido,
no una autoridad global ya desplegada. Faltan retirada/revocación con un writer
retenido, transferencias entre Worlds, otros skills/procs/buffs y escritores
nativos, cadencia prolongada e ingreso por socket/login/Main. No hay prueba de
ahorro RAM funcional ni de asignación real de gates desde el arranque productivo.
Siguiente: verificar cierre y cuarentena mientras el gate mantiene un writer,
sin liberar su World ni esperar teardown dentro del scope; reutilizar este Tool.
El objetivo y las20 tareas completas siguen abiertos. Se preservan las58 fuentes
ajenas, el documento ajeno adicional y el CI remoto deshabilitado.

## Incremento73: cierre con escritura retenida y reparación de la limpieza

El cierre normal y el fallo controlado de limpieza pasan sobre los mismos NPC,
Character y World con gate del recorrido aceptado. Ambos casos paran durante la
persecución, antes de Basic; la escena positiva72 se reutiliza porque producción
y Go no cambian. Sólo se amplían el Tool y su runner existente.

Se retiene un closure Go original bajo el gate de World7 y un Decode CS original
espera desde otro hilo. Revoke retorna, y la llamada real a Registry.DisposeAsync
ha devuelto su ValueTask, pero Drain y Dispose siguen pendientes. Las poses,
HP/MP, índices e IDs permanecen intactos bajo el hilo que posee el gate. Tras
liberar se invoca el wrapper original completo: RequireCurrent rechaza la acción
con el token cancelado, sin commit. El CS termina y conserva su pose cuantizada.

En el segundo caso se rechaza exactamente un dispatch CleanupAsync antes de su
Action y del gate. Drain, Dispose y un Dispose repetido fallan con esa excepción;
el owner conserva NPC, Source, IDs y fence. No es cuarentena de ActorBinding ni
una vida Ending. La API real RepairCleanupAsync, seguida de Drain y Dispose,
completa la limpieza. En ambos casos sólo se libera una vez el ID del NPC; el
Character permanece hasta la limpieza explícita de la fixture. Ambos stores Go
quedan vacíos y las aserciones bajo cada gate verifican ambos Worlds vacíos.

El SDK Linux `run-20261208T003350177356Z` pasa52+56 comprobaciones en78,40s con
una compilación: cero errores y154 warnings previos. Ambos Go salen con código1
por EOF controlado antes del deadline; no se acepta un timeout ni un fallo de
protocolo como éxito. La auditoría de bytes confirma22 H4/ACK y9 requests/ACK
con ticket, vida, SHA y baseline exactos. Los dos Move retenidos no tienen ACK
tras cerrar el canal; no se presentan como Applied. Se conservan6 ERROR/66 WARN
de los catálogos incompletos de las dos fixtures, sin afirmar un runtime limpio.

No se repiten las235 pruebas Go ni el recorrido72: sus349 inputs y el ELF siguen
idénticos en Git y en el checkout. El [dossier](world-capture-schedule-probe-lab.v1.md)
registra alcance y evidencia. Esta aceptación resuelve el riesgo de cierre de la
cohorte probada; siguen abiertos otros writers, handoff, arranque e ingreso reales
y ahorro RAM funcional. El próximo cambio concreto es conectar la selección del
gate a la factory real antes de publicar el World, preservando el modo legacy y
rechazando habilitación tardía. El objetivo global y las20 tareas permanecen abiertos.

## Incremento74: selección en frío en la factory real de World

WorldManager e IWorldManager conservan la firma anterior de cinco argumentos y
ofrecen una llamada explícita de seis para seleccionar el gate. La llamada vieja
crea un World sin gate y respeta el modo de uno existente. Una selección explícita
incompatible rechaza antes de IDs, notificación o carga; nunca habilita ni retira
un gate en caliente. Lookup, selección, construcción y publicación se serializan;
los callbacks y la carga de managers quedan fuera de ese lock.

El SDK `run-20261208T005824573440Z` pasa26+26 comprobaciones en80,42s con una
compilación, cero errores y154 warnings. Son dos procesos .NET: MainWorld0
protegido y MainWorld0 legacy, ambos creados mediante WorldManager.Load y la API
pública real, con el XML main_world original de164 zonas. Dos callers distintos
salen de una barrera con el índice vacío y obtienen la misma instancia. Se esperan
ambas llamadas antes de comprobar las340480 regiones y los managers originales;
no es una prueba de disponibilidad durante la inicialización ni una campaña de
stress. La reutilización compatible conserva la referencia, el gate y una sola
notificación; la incompatible no repite cargas ni cambia los contadores de IDs.

La factory ejecuta housing persistente incondicionalmente para MainWorld0. Para atravesar
esa ruta sin tocar datos existentes, el mismo runner usa MySQL8 efímero: dos DDL
originales, cero filas, almacenamiento tmpfs y red aislada compartida sólo con el
SDK, sin puertos del host. El log SQL confirma una lectura real de cada tabla
por caso; las entradas Prepare no se cuentan como ejecuciones. World.Dispose y
TaskManager.StopAsync se ejecutan y dejan cero tareas de las dos programadas.
No se afirma que Dispose por sí solo vacíe el índice World. Ambos contenedores se
eliminan y su ausencia queda verificada.

Se conservan dos intentos fallidos del testigo: el primero activaba el log sólo
en el servidor temporal de MySQL; el segundo leía un BLOB como String. Se corrigió
la observación, sin relajar las dos consultas ni cambiar el producto entre esos
intentos. El pase mantiene4 ERROR/10 WARN: world_spawns.json falta o está vacío y
ZoneGameDataRoot no está configurado en el entorno acotado. También hay avisos de
entities ausentes y reutilización esperada.
No se valida población persistente ni doodads. El contador raw WorldId negativo
se compara sólo por su conservación; no acredita capacidad del allocator.

Go no se ejecuta ni cambia:349 inputs y ELF idénticos. Las rutas del recorrido72
y lifecycle73 no usan esta factory y conservan su evidencia; no se suman sus checks
como nuevos. El [dossier](world-capture-schedule-probe-lab.v1.md) registra fuentes
y límites. No se activa Program, GameService, ingreso Go ni Zones de jugadores.
La siguiente acción conecta este Main0 real a los owners y transportes existentes
del recorrido179. El objetivo global y las20 tareas siguen abiertos; todavía no
hay comparación funcional de RAM.

## Incremento75: recorrido integrado sobre el MainWorld0 real

El guardia8172 y el Character completan el recorrido sobre MainWorld0 creado por
la factory pública real. Hay un solo World y un solo owner179, con Join, actor,
runtime, transform y spawn-route0 explícitos. La herramienta deja de fabricar
copias7/8 para este caso; su adaptador histórico Second es null y nunca representa
otro owner. Los casos históricos conservan sus propios datos y alcances.

Go rechazaba runtime0 en su lector de configuración, aunque ticket, Hello y
observaciones ya permitían esa identidad coherente. Se elimina sólo esa
prohibición: siguen las igualdades, sentinelas, claves únicas y límites de
contadores. El build Go nuevo pasa237 pruebas, vet y CLI en Linux; no son235
pruebas reutilizadas ni una campaña de fuzz nueva. El SDK conectado
`run-20261208T011521197236Z` pasa840 comprobaciones al primer intento en165,16s,
con cero errores de compilación y154 warnings anteriores.

Bajo el gate Main0, el closure Go completo retiene al CS y al tick originales en
hilos distintos; poses y recursos permanecen intactos hasta liberar. El tick
controlado de1s regenera HP1000→1070 y MP500→578. Los53 cuerpos CS originales
mueven al jugador3,152m; su H4rev108/ACK783 precede al Move NPC109/global788.
Basic134 se rechaza y Basic135 usa targetrev137 y causa HP1070→0. Sigue retiro
ReplicaOnly exacto y retorno a unos1,98m, sin target, aggro ni battle pendientes.
No se instrumenta un evento de replanteo; esa relación conserva su inferencia
causal y de código.

La auditoría independiente reconstruye693 pares H4/ACK y546 requests/ACK con
mapping0, ticket, vida, SHA y baselines exactos. Los541 segmentos propuestos se
contrastan con las1024 partes estáticas originales. Hay309 Move Applied con pose
confirmada en H4 y233 rechazados; propuestas no equivalen a commits. Se verifican
las cotas3D con movilidad fresca2,34/7,02 y los52 movimientos CS más su Stop.

La factory también aporta sus managers y tareas reales, con housing vacío en el
MySQL aislado ya usado. Scene.Start ejecuta TaskManager/TickManager; no se suprimen
esas tareas para parecerse a la fixture anterior. Tras reunir owner y productores,
World.Dispose detiene sus managers y StopAsync deja cero tareas. Se observa World0
sin Units, owner cerrado y store Go vacío. Dispose conserva el índice World[0];
no se presenta como Stop/RemoveWorld. La nueva condición que retiene World ante fallo tiene revisión de fuente;
su rama de fallo no se ejecuta en75. La campaña73 conserva el antecedente de
cuarentena del owner y Drain, no una ejecución de ese guard nuevo. El cierre Go conserva un read
I/O timeout y código0 al terminar el plazo; no se afirma EOF limpio.

Se mantienen6 ERROR/35 WARN del entorno acotado: catálogos incompletos, world_spawns.json ausente, ZoneGameDataRoot sin configurar,
entities ausente y death-drop con DI incompleta. No hay
aceptación de loot/quests ni población persistente. No se repiten los controles
de independencia World8 ni de routing Native, ya registrados en72/73. El
[dossier](world-capture-schedule-probe-lab.v1.md) separa la evidencia vigente.
El siguiente bloqueo es conectar esta composición al arranque y al ingreso reales
sin perder la selección fría ni la autoridad única. La migración, sus20 tareas
y la comparación funcional de RAM siguen abiertas; no se habilitan Zones de jugadores.

## Incremento76: selección en el arranque estático e ingreso por el parser Game

`World:SerializeMainWorldMutations`, false por defecto, se consume una sola vez
en CreateStaticInstances. El método real selecciona el gate antes de publicar
Main0 y antes de SpawnAll/NotifyMainWorldReady. Una selección incompatible sobre
un World existente se rechaza; no hay activación ni retirada en caliente.
Los controles gated/legacy pasan28+28 en `run-20261208T014001389463Z`.

El recorrido Main0 llama ahora ese método de arranque, observa el World protegido
en su callback ready y conserva los managers originales con persistencia vacía.
El movimiento pasa por GameProtocolHandler.OnReceive(ISession), lookup de la
conexión exacta y framing level1 original, antes de Decode. Cada frame de44B
conserva su cuerpo36B; los fragmentos de3+41B prueban buffering sin mutación,
contención en el gate y ejecución posterior. Se verifican pose y actividad,
porque un retorno del handler por sí solo no acredita éxito.

`run-20261208T014001391581Z` pasa1270 comprobaciones, con53 inputs CS que mueven
al jugador3,152m. Su observación aceptada precede al nuevo Move y al Basic real;
HP1070→0, retiro ReplicaOnly y retorno a1,9763m con target/aggro vacíos.
La auditoría reconstruye587 pares H4 y456 H6 con ticket/vida/digests exactos,
451 propuestas contrastadas con1024 partes estáticas y309 Move Applied con
pose posterior H4 y límites de velocidad. Se reúnen owner/productores; quedan
World0 vacío y dispuesto, tareas0 y store Go cerrado/vacío. El índice World[0]
permanece. Esta vez Go cierra sin error reportado; no se afirma EOF limpio.

Se reutiliza el Go237 publicado tras comprobar sus349 inputs contra GitBASE y
el working tree; no se reconstruye ni repite su campaña. Ambos SDK compilan con
cero errores y154 warnings previos. Los errores de datos acotados del laboratorio
siguen delimitados en el [dossier](world-capture-schedule-probe-lab.v1.md).

El ISession y el Character se provisionan en la prueba. No se ejecutan socket
Game, login/logout ni Program: el listener Zone sigue abriendo antes de Game.Main.
El siguiente bloqueo es integrar esa composición con el ciclo de arranque y
sesión real, conservando el cierre y la autoridad. No hay ahorro funcional de RAM
aceptado ni despliegue de Zones de jugadores. El objetivo global sigue activo.

## Incremento77: sesión Game TCP, retirada y persistencia originales

La sesión Game seleccionada posee una lease exacta de Character/backend, sin
otro almacén de actores. La preparación no emite BEGIN ni acredita readiness;
la admisión empieza después del registro del jugador. La retirada une admisión
y recibo de vida fuera del gate, antes del logout/Delete/Save original. La salida
ordenada captura la lease antes del temporizador; una sesión antigua no puede
cerrar otra vida aunque se reutilice el mismo objeto Character.

OnDisconnect publica una Task pendiente observable. Su finally retira token y
entrada de transporte sólo para la conexión exacta; un cierre obsoleto y un
connect duplicado no afectan al reemplazo. Un error de logout queda como Task
fallida. El registro retiene sus reservas mientras conserve leases. StopAsync
une sesiones antes de detener el scheduler; CSNotify, Leave y GameService están
cableados, sin atribuirles una ejecución completa en esta prueba.

`run-20261208T024504749195Z` pasa1378 comprobaciones en168,13s. Usa GameNetwork,
Commons.Session y OnConnect/Receive/Disconnect originales, con un Character y
token provisionados, sin handshake/login. Los53 frames CS de44B/fragmentos3+41
mueven al jugador3,152m; su ACK911 precede al Move916 y al Basic999. Hay daño
original HP1070→0, retirada por EOF real y regreso NPC a1,9775m. El hilo registrado
en los inputs es el emisor cliente; no se inventa el ID del callback servidor.

La auditoría reconstruye733 pares H4 y586 H6 con vida/ticket/baselines exactos,
581 propuestas separadas de1024 partes estáticas y308 Move Applied confirmados
en H4 con las cotas de movilidad. El guardia conserva su owner durante la salida
del jugador. La lease pasa1→0, desaparecen réplica, índices y token/conexión.
Después cierran owner/productores y World0 vacío/dispuesto, tareas0 e índice[0]
retenido. Go termina0 al plazo90s con un read I/O timeout explícito; no EOF limpio.

El MySQL privado usa10 DDL originales y una cuenta efímera, sin credenciales.
LoadUserItems, Inventory, allocator y ItemTimerTask reales sustituyen el bypass
histórico del caso Main0. Se verifican1 Character,29 abilities,7 containers y el
last_login actualizado. SQL conserva su precisión original; no se afirma que la
posición guardada sea idéntica bit a bit al f32 del World. Las caches de containers
pueden retener al Character: no hay aceptación de WeakReference ni ahorro RAM.

Se conservan tres intentos fallidos: import de namespace, endpoint dual IPv4/IPv6
y persistencia sin inicializar. Este último ejecutó fallo observable y rechazo
de Registry.Dispose, pero su guard antiguo sí dispuso World. El nuevo guard exige
también leases0; pasa el cierre positivo, sin atribuirle esa ejecución fallida.
El [dossier](world-capture-schedule-probe-lab.v1.md) distingue fuentes y resultados.
Se reutilizan Go237/349 inputs y los controles anteriores pertinentes; compilación
con0 errores/157 warnings, runtime8 ERROR/37 WARN con los fallos controlados
separados de los datos incompletos. No se opera ninguna Zone de jugadores.

Siguiente: bootstrap opt-in de Program y admisión completa de Character, manteniendo
identidad y cierre. Autenticación, otros writers/handoff, reparación canónica y
memoria funcional siguen abiertos; las20 tareas mantienen sus estados.

## Operación del CI remoto

El 2026-12-06 el usuario pidió detener los correos repetidos del CI. Se
deshabilitaron en GitHub los workflows `Build & Unit Test` (316382707) y
`ZoneGo containers` (442459273), verificando `disabled_manually` en ambos.
Los últimos trabajos ni siquiera arrancaban por el bloqueo de facturación.

No reactivarlos ni reintentarlos automáticamente durante este desarrollo
autónomo. Mantener las validaciones locales en contenedores Linux y registrar
sus resultados; un push no debe usarse para volver a probar el bloqueo remoto.
Esta pausa afecta al CI remoto, no al objetivo de migración ni al laboratorio.

## Fronteras pendientes de aceptación

ZG-001..006 siguen en progreso. El bootstrap C# real está probado; no es aceptación
de simulación ni equivalencia con el nativo. El heartbeat Go vacío y de 1 segundo
es una decisión explícita de laboratorio aceptada por C#, sin afirmar cadencia
nativa. El Join usa Zone/instancia; los campos restantes no consumidos se fijan
explícitamente a cero como identidad Go del perfil.

Hay nacimiento de áreas/grupos y movimiento por rutas de NPC ambientales en laboratorio;
faltan AI y colisión completas, navegación global y medición de ahorro de una Zone funcional; el incremento69 verifica únicamente la cohorte integrada descrita arriba. Faltan capturas
nativas y cerrar el resto de contratos mutadores y capacidades.
No se anuncia `ZoneLoaded` para ocultar esos huecos.

Siguiente: completar las ramas pendientes del ejecutor de señales con ownership,
cerrar su integración con calendarios/autoridad World,
la excepción de retirada y recuperación parcial de spawners;
completar navegación/collision, aggro y simulación autoritativa por capacidades;
comparar con el nativo sólo con contenido/carga equivalentes. La arquitectura se
puede rediseñar, preservando fronteras de autoridad y cambios de gameplay explícitos.

## Incremento78 — host persistente y cierre integrado

El host productivo GoZoneBackendHost compone el proceso Linux con SHA exacto,
los dos listeners privados, Registry/owner, factory de sesiones y captura
periódica. El worker combinado admite duración0 y lectura inactiva0 explícitas;
se cierra por contexto/SIGTERM, conservando deadlines de handshake, acciones,
ACK, nacimientos y escritura. El modo Go es opt-in y exclusivo para la cohorte
Main0/179; Native habitual queda por defecto. Program/GameService enlazan los
hooks, pero su arranque completo sólo se compiló y revisó, no se ejecutó.

El mismo recorrido Docker run-20261208T120843021624Z pasó1337 comprobaciones:
bad SHA antes de recursos, cancelación de un proceso real con H6 retenido,
rechazo de Stop con lease1 sin consumir el cierre, NPC original,53 entradas CS
por TCP Game, daño World/Game, EOF/logout/SQL y regreso. Root confirmó490
propuestas trasladadas contra1024 AABBs originales y regreso a1,97721394m.
SQL ejecutó el guardado original del Character,29 abilities,7 contenedores y
la actualización UTC de la cuenta fixture. Lease1→0; Stop hizo SIGTERM/exit0,
join del worker y503/503 pumps sin timeout, restauró la factory y dejó World0
vacío/dispuesto y tareas0. El índice World[0] permanece; no acredita respawn.

El probe TCP existente pasó11596 comprobaciones:1114386 bytes recibidos y
drenados sin cerrar el modo persistente, límite acumulativo legacy intacto,
y cierre real ante un lector detenido. Sólo el host activa cola persistente:
512KiB por buffer interno, hasta1MiB de payload lógico entre main/flush. Los
getters son snapshots no atómicos y esto no limita buffers del kernel ni RSS.
Go240 tests/vet/build y349 inputs exactos respaldan el ELF nuevo. SDK:157
warnings previos/0 errores; segundo proyecto reutilizó salida,0 warnings/errores.
El primer pase120325 falló tras birth_committed y retuvo World por fallo de
cleanup; la primaria fue enmascarada por el Tool y no se inventa. Se corrigió
la espera de publicación World posterior al ACK, sin relajar vida/SHA/referencias,
y se conserva la primaria junto al cleanup en el Tool. Ver el dossier conectado.

Siguen pendientes la ejecución completa Program/GameService/login, admisión
Native previa al índice para un modo mixto, otros productores/handoff y RAM
funcional equivalente. No se operaron Zones de jugadores. Los20 estados del
backlog y el objetivo global permanecen abiertos; no se declara readiness.

## Incremento79 — consumer real de aplicación y SIGTERM

World.Program→Game.Program→GameService se ejecutó en un proceso nuevo del Tool
existente, sin instalar managers/World de fixture. El pase124254 importó el SQL
original en zonego_full nuevo, abrió SQLite completa552178688B y game_pak RO,
ejecutó los loaders y llegó a ApplicationStarted. Configura Main0 sin autocrear
dungeons ni los cuatro dominios auxiliares de spawn; no es readiness global.
XML y terrain consumidos desde el PAK coinciden con los hashes de la escena.
El arranque tardó113,696s y el proceso completo114,062s; pasaron21 checks: NPC268, vida exacta,
H4/movilidad, TCP Game/Stream y SIGTERM real al proceso, Main/worker exit0,
captura10/10, owner/leases0 y cuatro hooks restaurados. No hubo Character/login.
World pasó13→12Units: son12housing originales conservados; Dispose e índice[]
no demuestran desaparición de referencias ni GC/RAM. SQL muestra157tablas y180
marcadores de updates; no prueba180 migraciones ejecutadas. accounts0→1 durante
la conexión TCP sin avatar es un efecto original observado, no autenticación.

Se corrigieron dos Fatal+return que fingían éxito de startup; cancelación escapada
ahora devuelve1 y ConsoleLifetime es explícito. Game/Stream limpian tanto bind
false como SocketException y preservan el error; ambos controles reales prueban
puerto ocupado, retry en el mismo puerto y Stop/rebind. Go teardown une sesiones
y backend con token independiente antes de detener scheduler/World.

El pase125413 terminó PASS0 en139,953s: Scene1480/frontend11600, reutilizando
App21 del124254 con Game/World/helper/entrada/Go349/SQL/configs idénticos. No
reejecutó Program/GameService; el primer conjunto124254 sigue registrado FAIL
por la escena posterior. Sólo cambió el método del estímulo CS, cuya cadencia
objetivo100ms ahora descuenta TCP, conserva elapsed real y todos los predicados.
Un intento anterior sumaba TCP al Delay y encontró Basic119 rechazado
antes del input50, con HP1070; no había daño. Los otros fallos conservados son
CS1061 del observador de puertos y el bind SocketException real. No se suman sus
comprobaciones a la aceptación. Go240/ELF y349inputs se reutilizan sin cambios.

Root y auditor raw verificaron53CS,923H4/ACK,755H6 y313poses Applied bitexactas
posteriores;748 propuestas trasladadas libres contra1024AABBs originales y
regreso a1,97751387m. Basic144 aceptado, HP1070→0, RETIRE exacto y logout SQL
original (29abilities/7contenedores/UTC12:56). El host une769/769pumps sin timeout,
worker290/exit0 y deja la escena vacía/dispuesta, tareas/leases0; su índice[0]
permanece, distinto del WorldManager.Stop real del App. El App contiene138ERROR,
550WARN y0FATAL de catálogos/orphans/raíces de datos; se registran en el dossier,
sin atribuir funcionamiento a los dominios excluidos. Smelting sigue deprecado.

Siguiente bloqueo: Character.Load y la entrada/salida canónicas CS, con servicios
y estado completos, preservando vida/autoridad/persistencia. Login real, otros
writers/handoff, limpieza física de referencias y RAM equivalente siguen abiertos.
El objetivo global y los20 estados del backlog permanecen activos/sin cerrar.

## Incremento80 — entrada y salida canónicas aceptadas

La aplicación original pasa57 checks con Character.Create/Save/LoadAccount y
Character.Load por4C, seguida de4E/51/52 y Leave por TCP real. No usa Avatar parcial
ni Spawn/índices manuales. La cuenta preautenticada es un fixture explícito, sin
login/RSA. Los tails originales, fullLife/H4 y retiro exacto se verifican además
de las flags. Leave conserva10s y une su Task backend real antes de EOF y SQL.

El guard de AccountId0 evita crear cuentas al cerrar un TCP anónimo, sin alterar
el UPDATE de una cuenta positiva; ambos casos pasan en SQL real aislado. Se
conservan los dos fallos previos del observador, corregidos sin relajar producción.
El run133512 termina Main/worker0 y175/175 capturas, owner/leases0, hooks restaurados
y World index[]. Conserva12housing en la referencia dispuesta; no demuestra GC/RAM.
El dossier habitual detalla138ERROR/573WARN/0FATAL y las exclusiones de catálogo.

El combate/obstáculo79 y Go240 se reutilizan, no se cuentan como reejecutados aquí.
Siguiente bloqueo: unir ese recorrido al Character cargado por la aplicación real;
login, otros writers/handoff y memoria equivalente siguen pendientes. Continúan
las20 tareas con sus estados anteriores; el objetivo global no está terminado.

## Incremento81 — combate integrado con Character original aceptado

La aplicación completa ejecuta el recorrido con un Hariharan creado y cargado por
los métodos originales: entra por TCP, mueve52veces y Stop, el NPC8172 persigue
sin cruzar el obstáculo configurado, Basic2 original produce HP0, EOF persiste y
retira al Player, y el mismo NPC retorna a1,976m sin target/aggro/battle. El buff
original de inmunidad20s se conserva. No hay login, arena fingida ni cambios de
HP/facción/velocidad para obtener el positivo. Go240 y los controles anteriores
se reutilizan; el conteo13648 incluye validaciones repetidas de eventos.

Se corrige el handoff preSelect de ObjId0 y la exigencia espuria OriginFaction
no-null en Target/Basic. El campo es opcional de arena; la facción actual y todas
las guardas de autoridad/vida/estado/digest siguen validadas. Los tres fallos
previos se conservan. Un presupuesto separado90s después de ApplicationStarted
permite terminar el regreso real sin relajar tiempos de juego ni phaseguards.

Root y QA independiente verifican309traslaciones frente a1024AABBs, H4/digests,
329framesGame, dañoS2C original1242 y SQLHP0/MP300/UTC14:23:34. El host termina
worker0/capturas1304/1304/owner-leases0/hooksrestaurados/Worldindex[], conservando
12housing originales. Sin ERROR tras Spawn; las138ERROR de catálogos y627WARN
quedan clasificados en el dossier. Loot, física/AI global y modo mixto no se
aceptan por esta prueba. Sigue el objetivo completo: coste funcional de host+Go,
escala y demás capacidades/20tareas; no hay ahorro de RAM ni migración terminada.

## Incremento82 — coste funcional de la aplicación integrada

Tres pases nuevos de la aplicación real repiten Character original, persecución
con obstáculo, daño, EOF/SQL y regreso, con cierre completo. El runner existente
mide procesos y cgroup por fase, con identidad exacta, sin GC forzado ni nuevos
servicios. Go240 y sus349inputs se reutilizan; no se alteran las mecánicas.

PSS activo, mediana de tres medianas: Game/World2032,683MiB (rango1703,005–2068,049),
Go45,203MiB (43,268–45,254), MySQL168,850MiB aparte. CPU propia6,667%/0,833% de un
núcleo para .NET/Go. La cadencia1s+exec sólo muestra picos muestreados. Cgroup SDK
activo2268,227MiB incluye costes distintos y no se suma al PSS. La instrumentación
permanece habilitada y las ventanas sin Character duran5s con servicios activos.

El dossier habitual registra entorno/digests, variación, fallo inicial del sampler,
cierre y auditoría independiente. Esto acepta coste absoluto de la cohorte, sin
comparación Native equivalente ni proyección a todo el mundo. El bloqueo medido
es ahora la memoria de Game/World; sigue identificar su retención/carga global y
probar una reducción sin perder el recorrido. Los20estados y el objetivo global
continúan activos; no se operan Zones de jugadores ni se declara ahorro global.

## Incremento83 — tabla del PAK en lectura con memoria acotada

Se elimina la copia cifrada de la tabla del PAK retenida por el lector global:
Length175827456B/Capacity256MiB pasa a0/0 con lectura temporal128KiB. Se conservan
índice523291/deleted3, assets originales, API raw explícita, escritura y reapertura.
Las16pruebas focales y tres recorridos completos con la aplicación original pasan.
El prototipo de lecturas pequeñas, su cancelación y el build Roslyn3GiB fallido
quedan separados de los finales válidos; el dossier documenta alcance y límites.

No hay ahorro residente total demostrado: PSS .NET activo mediano2085,489MiB
frente2032,683 del82, con rangos solapados. Se acepta retención raw acotada y
compatibilidad, sin atribución causal de esa variación. Go43,174MiB y SQL171,121MiB
se miden aparte; startup mediano109,262s. El sampler/estímulo permanece igual,
sin GC forzado. Sigue atribuir el coste de heap/reservas/nativo frente a PSS en
el mismo App antes de la siguiente optimización. SQLite no duplica la DB entera
en memoria por su fuente actual. No se cierran las20tareas ni la migración global.

## Incremento84 — memoria administrada y vida de transforms AES

El mismo recorrido aporta diez observaciones GC sin forzar colección por pase.
Al ApplicationStarted hay≈1,4GiB de estimación administrada y≈1,9GiB comprometidos
por GC; no son un censo de objetos vivos ni permiten deducir memoria nativa por
resta. El contador acumulado≈13GiB expresa asignaciones, no RAM simultánea.

Se cierran determinísticamente los dos transforms AES que devuelven byte[],
sin tocar claves/IV/modo/padding/layouts/errores ni los helpers de stream. Pasan
los16tests existentes y el recorrido completo con PAK/index/assets originales.
La comparación individual PSS2090,580→2143,402MiB no demuestra ahorro; no se afirma
rendimiento ni se repiten pases para buscar un positivo. Se conservan los límites
de cohorte, la independencia de revisión y la procedencia de la referencia SDK.

El siguiente bloqueo es pasar del controlador único a varias vidas NPC activas,
compartiendo datos y workspace. Deben correlacionarse births y conservarse FSM
por vida sin reinicio al alternar observaciones; hace falta geometría original
admitida para otro guard, sin clonar spawns ni llamar dos-AI a un segundo pasivo.
Los20estados y el objetivo completo permanecen activos.


## Incremento85: dos controladores activos con navegación compartida (2026-12-08)

Aceptado en el App real privado `run-20261208T173459669790Z`: dos guardias
originales8172 (100200/100203), dos Characters canónicos y un único Main0/owner179.
Ambos detectan, persiguen, aplican Basic2 mediante World/Game y regresan≤2m.
El primer EOF conserva la vida/índices y FSM del otro par; después se une el
segundo EOF y el cierre de Main/worker/capturas. El segundo Character ya tiene
HP0 y su guardia puede haber regresado: no se afirma que siga vivo o persiguiendo.

Los controladores guardan home/ruta/fase por referencia de vida completa. Las
respuestas se enrutan a la referencia congelada al emitir, incluso tras ABA;
la retirada elimina sólo esa vida. Los nacimientos correlacionan slot, los14
valores del descriptor, SHA78B y ticket completo antes de publicar World.
Se conserva el default0 del JSON antiguo para los6 metadatos ambient omitidos.

Una sola navegación preparada comparte terreno/modelos, dos bloques originales
061_058/061_059 y un workspace por owner de67296bytes lógicos (2804×24, sin
cabeceras/allocator), sin copiarlo por NPC. Las rutas resultantes sí pertenecen
a cada vida. El segundo spawn cae dentro del AABB conservador de una roca: se
refina exclusivamente row197/physical33/Node35/Mesh34/slot0 con sus1724triángulos
y4frames RNE verificados, todos los materiales y mapas; sus vértices quedan
dentro del AABB original. Los1023otros parts permanecen. Separación XY
conservadora no equivale a cápsula nativa, suelo o colisión dinámica/global.

El verificador existente admite22+14tramos de ruta y sus inversos; repite con
poses H4 iniciales reales y las cadenas de313+57ACK Move aplicados por World
(incluidas paradas), todos separados del conjunto estático configurado. No
sustituye por una recta ni usa el Z del descriptor como altura World.

Go256tests+vet y ELF5f1f026c pasan con fuentes estables. El App Linux compila y
sale0; ambos Characters conservan Create/Save/Load/4C/4E/51/52 originales,
Basic/HP, SQL y EOF. Sólo el primero añade el estímulo53CS anterior. El intento
inicial descubrió que el cliente de prueba omitía el Ping: el watchdog original
30s retiró al segundo Player antes del assert. Se corrige enviando ProxyPing
0x012/nivel2 por el mismo TCP cada10s, con Pong0x013/echo validado, escrituras
serializadas y tarea cancelada/unida antes de EOF. No se toca LastPing, flags
ni relojes directamente. Pasan2+4Ping/Pong reales y aislamiento del otro par.

Mediana PSS activa de este único pase: Go45,297MiB, host compartido2169,057MiB,
MySQL202,304MiB separados; CPU mediana Go0,826% de un núcleo y host10%.
Instrumentación incluida; no es pendiente por NPC, ahorro frente a Native ni
proyección de todas las Zones. Captura512/512unidas,501expiraciones coalescidas
y0timeouts: no se afirma una cadencia nativa50ms. Quedan12housing en la
referencia World dispuesta, con índice mundial vacío; no se atribuye liberaciónGC.

Autor privado: `artifacts/zonego/world-capture-schedule-probe/validation-main0-multi-active-guards-author.json`.
El objetivo global sigue activo, con20tareas y sus estados conservados. El
cohorte mantiene `returned` terminal: falta repetición de encuentros y retirada/
renacimiento de NPC por vida, ampliar mecánicas/población y medir escala.
No hay aceptación de Login/RSA, loot/quests, AI/física global, operación larga
ni despliegue sobre Zones de jugadores. Siguiente trabajo reutiliza estos
componentes para cerrar el ciclo repetido y su identidad; no abre otro harness.


## Incremento86: encuentros repetidos y vida recreada (2026-12-08)

El App privado `run-20261208T180903156815Z` completa dos encuentros con el mismo
NPC original, vida y home: dos Characters canónicos, daño World/Game, retorno≤2m
y rearme con facts conocidos vacíos, Clear exacto y H4/mobility posterior al Stop.
La recreación con A todavía viva se rechaza sin consumir caché; tras retiro exacto
la fábrica reutiliza ID268 con token/generación4, frente a1 de A. El retiro antiguo
no modifica B; su controlador empieza idle con contador0. Todo termina unido.

Autor y límites: `artifacts/zonego/world-capture-schedule-probe/validation-main0-repeated-encounter-author.json`.
Go261+vet, 609tramos ACKWorld auditados y regresiones H5 pasan. No es respawn
automático ni AI/física completa. Falta cerrar una ventana de retiro en caliente:
un ACKMove puede salir antes de RETIRE y una propuesta Go posterior aún de la
vida vieja puede cerrar el owner. Siguiente: retener ese callback en el mismo
control existente, reproducir y corregir rechazo/barrera sin afectar al otro NPC.
El objetivo completo sigue activo y se conservan los20estados del backlog.

## Incremento87: acción en tránsito durante la retirada (2026-12-08)

Se reproduce primero el fallo en `run-20261208T182741493481Z`: Move1 obtiene
ACK Applied, se retiene el callback World RETIRE y el mismo worker Go emite
Move2 sobre su vida aún visible. El rechazo de fase provoca cierre de conexión,
sin ACK2. No es una petición inventada ni una mutación del frame Go.

La corrección reconoce únicamente la Birth actual con Life/assignment exactos
y retiro solicitado o en curso. Devuelve RejectedBeforeCommit/effects0 sin
encolar trabajo World ni consultar la Unit; pose/rotación cero significan dato
ausente, nunca posición actual. Codec, ticket, hash, replay, pending y secuencia
siguiente se validan antes. Vida desconocida o token/SHA distintos siguen siendo
errores de protocolo. No se añade historial de vidas ni estado por NPC.

Pasa el control corregido con34comprobaciones, las anteriores positivas y los10
negativos en `run-20261208T183128688350Z`: Move2 no cambia World, el hermano queda
intacto, el rechazo se reproduce desde caché y el retiro se une; reuso del ID,
receipt antiguo y Remove3 mantienen el aislamiento. Los controles de token/SHA
son negativos de API directa, separados del frame emitido por Go.

Se reutiliza la evidencia IL de NetCoreServer8.0.7 y el transporte ya archivado:
Go escribe petición y receipt RETIRE por el mismo TCP; los callbacks Session son
seriales y Frontend admite la petición antes de completar el waiter posterior.
Una prueba diferida que adelantara el receipt invertiría ese orden real; no se
añade un registro terminal para admitir ese caso artificial.

El App real `run-20261208T183027982979Z` conserva dos encuentros con Character
canónico, daño World/Game, retorno y recreación con ABA real268 y nueva vida4.
Sus605tramos ACK Move aplicados están separados del conjunto estático configurado.
Capturas1725/1725 unidas, cero timeouts y cierre Main/worker0. Se reutilizan los
261tests+vet y ELF Go anteriores tras cotejar354entradas contra HEAD publicado;
no hay cambios Go ni afirmación nueva de ahorro de RAM.

Autor: `artifacts/zonego/world-capture-schedule-probe/validation-main0-hot-retire-admission-author.json`
(SHA256 `a686eb70ea9c7d9ea1dd224687695de5aa8c6dd7d0d05ef3ec746f9a041de23b`).
El control de carrera es H5; el App retira después del retorno a idle. Falta
retirar y recrear durante un target Scene activo, reutilizando este mismo
recorrido; no se acredita una carrera con Basic diferido, respawn automático,
Login/RSA, física global, operación larga o escala. El objetivo global y los20
estados del backlog siguen abiertos; no se operan Zones de jugadores.

## Incremento88: retirada con target activo y continuidad del jugador (2026-12-08)

El App real `run-20261208T185414401262Z` pasa el recorrido ampliado sin cambios
productivos: A completa su primer encuentro; en la segunda sesión se observa
SetTarget Applied y target/aggro/reverse/battle World contra el Character exacto.
Se retira A antes de Basic, con las APIs Owner/Host existentes. El Character270,
vida3, sigue vivo, indexado, conectado y con su lease; su timestamp SQL de logout
no cambia. A termina sin targets, aggro, fuente adjunta ni referencia inversa.

La fábrica reutiliza NPC268 con token/generación4, frente a1 de A. El retiro
obsoleto de A se rechaza en el mismo gate que compara B, sin alterar B ni al
jugador. B adquiere ese mismo Player, confirma sus baselines, aplica Basic real
con Caster B/Target Player y resultado no cancelado, y completa EOF/retorno≤2m.
No aparecen fases Scene de A después del RETIRE. El alcance es A1 completo,
A2 interrumpido y B1 completo; los dos encuentros completos sobre A se conservan
como evidencia86/87, no se vuelven a atribuir a este pase.

El verificador existente audita312+313tramos ACK World desde el primer H4 de cada
vida, sin unir A y B por compartir ID. Los625tramos pasan el conjunto estático
configurado. B tuvo idle0 observable en este pase; no se exige ni fuerza esa fase
antes de adquirir un Player que ya existe. Captura2020/2020 unida, cero timeouts
y cierres Main/worker0. Game y World son byte idénticos al App87; se reutilizan
Go261+vet/354entradas y el H5 anterior, sin afirmar identidad del DLL H5 con App.

El primer intento sólo falló al compilar el Tool por un acceso interno; se
corrigió usando el registro público, sin añadir API al servidor. El pase final
tiene cero errores y158warnings previos. A y su fuente se retienen adrede para
el control stale: esto no prueba liberación por GC ni ahorro funcional de RAM.
Basic2 sigue inline; no se simula ni acredita cancelación de una skill diferida.

Autor: `artifacts/zonego/world-capture-schedule-probe/validation-main0-active-target-retirement-author.json`
(SHA256 `f7fb67641cb0b8e2d84d9fbac580bca3a46c6485a59c297699e192bb2398a50f`).
Siguiente dependencia: muerte/cadáver/reposición real del8172/9075. La ruta mirror
Game actual aún llega a retirada legacy por ID; falta conectarla al Owner exacto
y scheduler existentes. El dato10s del9075 no cierra por sí solo el origen del
deadline: se confirmará el consumer nativo antes de usarlo, sin copiar el default
C#15s ni asumir10s tras RETIRE. No se abre otro harness. El objetivo global,
sus20tareas, operación, mecánicas completas y coste funcional siguen pendientes.


## Incremento89: muerte real y reposición independiente del cadáver (2026-12-08)

El App `run-20261208T195134387734Z` ejecuta A1 completo y, en la segunda
sesión canónica, selecciona A por Game054 y envía `/kill` por Game098. Son
cuentas GM50 declaradas mediante la configuración original; CommandManager,
ReduceCurrentHp y DoDie reales recorren muerte, crédito y loot. No se asigna HP,
pose o target del NPC desde el Tool, ni se acredita una skill letal aprendida.

El consumer AA10 r575 de muerte393452D0 llama39345220→39344AA0→QueueSpawn:
el9075 solo libera población al morir y encola su delay original10s. Su posterior
retirada no vuelve a liberarla. Contrato y límites en
`artifacts/zonego/npc-population-death-frontier/contract.v1.json`
(SHA256 `c6c2720181b6fcf3b8c07cd53cb1c15c1621c4d7ebfe618b391216d994f3d625`).
El plazo del cadáver nativo no está cerrado; se conserva la política original
World/Game, sin convertir timeouts Lua2/10 en una duración de corpse.

El Owner certifica el tail completo de DoDie. Una actualización de loot interna
anterior al tail reclama el scope pero no fabrica una muerte completada. Se
confirma H4 muerto y RETIRE de réplica, liberando el slot operativo Go mientras
una lease World acotada conserva cuerpo, fuente, autoridad y ObjectId. El
scheduler usa el Controller/Queue existentes y el primer H4 muerto como anclaje
observado: en este pase due=71655ms, solicitud=71683ms, diferencia10028ms desde
la muerte observada. RETIRE no reinicia ese reloj ni libera dos veces población.
No hay timer por NPC ni otro registro de actores.

A conserva ID268; B nace con ID271/token4/generación4 y convive con A a los
10,102s del tail de Game. El mismo Player270/token3 permanece admitido y B
completa Basic World, EOF y retorno. A expira una sola vez por su deadline
original20s, sin borrar ni sustituir B. Este pase no generó loot: la extensión
300s permanece sin aceptación funcional. El transcript del Tool termina tras
B/EOF/retorno; la expiración se acredita por World/Owner, sin prometer cobertura
wire posterior. Los620tramos ACK World se auditan desde el primer H4 de cada
vida (311A+309B) contra el conjunto estático real configurado.

Pasan Go268+vet, H5 completo (positivo,10negativos y control34 de retiro en
tránsito), y el App sin muerte automática `run-20261208T195504115367Z` con GM0.
La observación automática Host se registra antes del recibo, usa TCS transitorio
y conserva ticket/descriptor/raw78/fullLife exactos; no depende del ring256 ni
de serializar la espera de otros slots. Stop une Finished y Completion.
El control de Stop con cadáver pendiente se valida por separado en el mismo
App y no se confunde con la expiración natural anterior.

Sigue no aceptada la carrera de retirada explícita ya solicitada frente a
DoDie: hoy falla cerrando el owner. El siguiente control retendrá la retirada
antes de entrar al Worldgate, dejando que el GM TCP real complete DoDie, y
exigirá H4 muerto antes de retirada completa y una liberación de población.
La migración global, mecánicas restantes, operación y ahorro funcional siguen
abiertos; se conservan los20estados del backlog y las Zones de jugadores.


El control `run-20261208T201020044572Z` completa EOF/Ping/Pong/SQL y detiene Host
con A todavía a12,39s de su deadline. Se comprueban World vivo, cuerpo normal
e índice A ausentes, vida Game terminada, Owner/Corpse vacíos y Expired0 intacto;
worker0, captura1028/1028 sin timeouts y segundo Stop idempotente. Después se
restauran exactamente también el hook de cadáver y se une SIGTERM/Main0.
No existe un contador público del allocator: la liberación única se apoya en el
guard Released de la Birth y la idempotencia observada, sin fabricar ese contador.

El primer control corto encontró la exigencia correcta de Ping/Pong antes de
EOF; se espera ahora el primer Pong periódico original, sin acortar10s ni el
corpse20s. El segundo control reprodujo una carrera real: cancelar el observador
automático revocaba su conexión antes del SIGTERM y el worker salía1. Se corrigió
sólo la clasificación de cancelación/cierre tipados esperados durante Stop, sin
workerFailure; los errores de protocolo/identidad/IO siguen fatales y se conservan
el fallo original y todos los joins. El mismo control pasa después del cambio.
Game permanece byte idéntico; World cambia sólo por ese catch Host. Los positivos
GM/GM0 y H5 conservan sus fuentes y binarios previos: no se declaran reruns del
binario final ni se repiten pruebas mecánicas cuyos consumidores no cambiaron.
La métrica del control Stop cubre arranque/actividad; no tiene fase idle posterior
al retorno. No sustituye la puerta de coste funcional equivalente.

Autor: `artifacts/zonego/world-capture-schedule-probe/validation-main0-npc-death-respawn-author.json`
(SHA256 `ab092eae3b63fb3984c4695039a12fe988135575fa3a14b3ba6dac4fa325886b`).


## Incremento90: retirada completa concurrente con muerte (2026-12-08)

El control rojo `run-20261208T202557170168Z` reserva el retiro exacto dentro del
Worldgate y ejecuta enseguida el body098 por GamePacket.Decode original. HP llega
a0 con la vida todavía indexada; el tail rechaza la claim por RetireRequested/
Retiring y el owner termina revocado. El retiro en este pase falla cancelado;
el verificador comprueba también Drain y salud del owner, sin aceptar sólo el
resultado de una Task. La selección054 sí viaja por TCP canónico. La098 de este
control se inyecta en Decode para ordenar la intercalación: Read, permisos,
CommandManager, Kill, ReduceCurrentHp y DoDie son originales. La entrada098TCP
real se conserva como evidencia89; no se vuelve a atribuir a este control.

La corrección distingue la intención FULL explícita de Requested genérico y
conserva la Task FIFO ya reservada. Si DoDie completa antes de borrar World,
registra su lease exacta sin añadir otra retirada ni cambiarla a ReplicaOnly.
El retiro decide vivo/claim dentro del mismo gate que realiza la eliminación
viva. Para muerte certificada espera el ACK final H4 fuera del gate y luego hace
WorldLifeEnded, borrado y RETIRE exacto. Al completar, quita lease y entrada de
cola sin aumentar Expired. Los fallos mantienen propiedad/cuarentena.

Host captura esa Task sincrónicamente en el tail certificado, antes de que Forget
quite la lease; instala sólo la espera acotada. La continuación cede antes de
cualquier dispatch World. Tras el éxito de la Task acepta ausencia de A o una
vida más nueva que ya reutilice su número; B sigue requiriendo ticket, descriptor,
raw78, snapshot y fullLife exactos. No se añade ledger terminal, timer ni otro
registro de actores, ni se usa el stdout tardío para recuperar una lease perdida.

El verde `run-20261208T203241430979Z` conserva la claim, retira A por completo con
Expired0 y mantiene Player270/token3. Hay un death_release, ningún
alive_retire_release para A, una única solicitud automática y delay observado
10031ms (due10000ms desde H4 muerto). B reutiliza ID268 con token/generación4,
frente a1 de A, y completa Basic World, EOF y retorno contra el mismo Player.
Los311+313tramos ACK World se auditan desde el H4 inicial de cada vida, sin unir
las cadenas por el ID, y pasan el conjunto estático configurado.

Pasan además la muerte natural con cadáver retenido/expiración original20s
`run-20261208T203241432940Z`, H5 completo `run-20261208T203247672611Z` y Stop con
cadáver/reaparición pendientes `run-20261208T203725244572Z`. Este último conserva
Expired0, limpia antes de disponer World, une worker0 y restaura exactamente los
hooks. Los tres App usan Game/World/Tool byte idénticos. Go no cambió: se reutiliza
el ELF aceptado de89 y sus268tests+vet/356inputs publicados exactos.

Autor: `artifacts/zonego/world-capture-schedule-probe/validation-main0-forced-retire-death-author.json`
(SHA256 `b85a016aaabb2d9abe994222d3dbe109e78c65618108f4a64acf70cec709881f`).
No acredita todos los órdenes concurrentes, AI/física general ni ahorro funcional.
La siguiente brecha del ciclo existente es retirar un NPC vivo y dejar su
reposición al scheduler: Go ya encola10s, pero Host sólo arma su publicación desde
una muerte completada. Falta enlazar la Task de esa retirada viva antes de Forget
sin inventar cadáver ni duplicar stores. La migración global y los20estados del
backlog siguen abiertos; no se operaron Zones de jugadores.


## Incremento91: reposición automática tras retiro vivo (2026-12-08)

El rojo `run-20261208T205230650850Z` retira A con HP397392, une la Task/Drain y
conserva owner y Player270/token3 sanos. No hay corpse ni expiración. Host falla
al pedir la publicación automática porque exigía una claim de cadáver; Go ya
contempla alive_retire_release y su reposición10s. No se atribuye un B nacido a
ese rojo: la aplicación entra en cleanup al encontrar el rechazo del Host.

Owner publica ahora la reserva exacta `(fullLife, Task)` a su observador de Host
fuera del monitor. Una barrera Ready transitoria, acotada por la cola existente,
impide que otro consumidor retire/Forget antes de armar la espera. El callback
registra sólo el request acotado y no espera World ni la Task que acaba de
recibir. Ready termina con éxito o con el error del callback; se devuelve siempre
la Task ya admitida y el FIFO observa/revoca el fallo. Sin suscriptor se conserva
el camino anterior. No hay ledger, timer ni otro almacén de actores.

Host instala su delegado exacto en el perfil de población automática y conserva
su propiedad hasta OwnerClosed. Durante Stop declina nuevas observaciones sin
faultar Ready ni cerrar TCP antes del SIGTERM. La muerte que coincide con esa
reserva reutiliza el mismo request; tampoco Recreate duplica la operación ya
armada por Predecessor. El perfil sin DeathRespawn conserva sus controles
manuales. Publicar B sigue exigiendo ticket, descriptor, raw78 y fullLife exactos.

El verde `run-20261208T205755429921Z` retira A viva, deja Corpse/Expired0 y emite
un alive_retire_release, ningún death_release y una sola solicitud automática.
El delay observado es10020ms (due10000ms). B reutiliza ID268 con token/generación4
frente a1 de A y combate contra el mismo Player, seguido de EOF/retorno original.
El query existente audita622tramos World desde el primer H4 de cada vida sin
unir las cadenas por compartir ID. La098/kill no se ejecuta en este control.

La retirada concurrente con muerte vuelve a pasar en
`run-20261208T205755721003Z`, y H5 completo en `run-20261208T205805272073Z`.
La regresión de Stop se recoge con el mismo código en su evidencia de cierre.
Go no cambió: se conserva su ELF,268tests+vet y356inputs publicados exactos.
Estos resultados no acreditan ahorro funcional equivalente ni AI general.

La siguiente frontera funcional de ZG-010/011 es combate continuo. El cohorte
mínimo aún pausa `damage_observed` esperando el EOF controlado del Tool. El Lua
original almighty_attack inicia StartAiSkillLists y no contiene esa pausa, pero
su consumidor C++/selección/SkillFinish todavía no está cerrado: repetir Basic2
no se presentará como paridad de listas nativas. Se comprobarán dos outcomes
Basic originales y dos descensos HP mientras el mismo Player/TCP siga vivo,
respetando el cooldown que decida World. El parámetro level55 original de
CharacterManager.Create permite preparar el candidato sin setters HP/Stats o
inmunidad añadida; su supervivencia se medirá, no se deducirá de una fórmula.
Se conserva el objetivo global y el backlog de20tareas, sin otra fase previa.


Stop pasa en `run-20261208T210157740885Z`: worker0, World todavía vivo al comprobar
cadáver/index/raw ausentes, Expired0 intacto, segundo Stop idempotente y hooks
restaurados. Los tres App usan Game/World/Tool byte idénticos. Autor:
`artifacts/zonego/world-capture-schedule-probe/validation-main0-live-retire-auto-author.json`
(SHA256 `f7b25e97bcc0d5fbbd45ded1971d8c43b83ad7ca4591623cba795d350d96f44d`). Los fallos de observer/ready conservan el cierre del
FIFO por fuente revisada; este pase positivo no simula un callback averiado.

## Incremento92: combate continuo con vida y sesión originales (2026-12-08)

La FSM Go pausaba en `damage_observed` aunque el mismo objetivo siguiera vivo.
Un test nuevo compilado contra91 reprodujo ese fallo de conducta; no fue un
error de compilación ni un control rojo de la aplicación. La corrección conserva
el evento de cada impacto y continúa con una nueva observación/baseline del
mismo objetivo. Elimina los cierres arbitrarios por128 propuestas o16 usos sin
daño. Los contadores se saturan; el estado sigue acotado, con una acción pendiente,
el deadline original y espera de observación limitada. `NoChange` no concede
un uso y retrasa el siguiente reintento. Los300ms son un throttle del laboratorio;
Skill.Use, swing, GCD, bonos y cooldown World siguen decidiendo la aceptación.

El mismo consumidor existente usa `CharacterManager.Create(..., level:55)` antes
de los getters, equipo y Save originales; Load conserva el nivel por su flujo
normal. No añade setters de HP/estadísticas/experiencia ni buffs/invulnerabilidad.
Observado: MaxHP10758, GodMode=false. Dos aplicaciones originales, `BodyEntered`
y dos descensos H4 distintos sobre el mismo Player vivo y TCP:

- Secuencia135: HP10758→9544, daño1214.
- Secuencia142: HP9546→8329, daño1217. La diferencia intermedia es regeneración
  original; no se atribuye el descenso global al segundo golpe.

Cada delta requiere el par de baselines/digest exacto, reporte por secuencia y
H4 de la misma vida posterior, delimitado por el baseline del siguiente Basic
ACK. Ese sucesor puede ser un rechazo o NoChange, sin contar como daño. Se retiró
el fallback basado sólo en leer LastSceneSkill+HP juntos: su reporte se publica
fuera del gate World. Sin sucesor no se acepta el último impacto.

La revisión independiente reconstruyó ambos digests AA10ZAB1/AA10ZSB1 y comprobó
fullRefs, once campos del ticket, secuencias, reportes, fences y H4. El Player
mantiene sus2 Ping/Pong originales; EOF reúne retirada exacta y guardado SQL
HP8330/MP7180, con regeneración original posterior. El mismo NPC vuelve a
1,9775m del home, sin target, aggro ni battle; source sincronizado. Stop cierra
owner y leases, captura958/958 sin timeout, worker exit0 y cinco hooks restaurados.
World queda disposed/sin índices de world; conserva12 referencias de housing
previas. No se afirma que todas las Units de World hayan desaparecido.

Pruebas congeladas en Docker Linux:

- Go:274 tests, vet y formato;356 inputs; ELF
  `aa3dd0ba17567647be526fa4b6d10a503282d1aa25ca6dc43a38cc93e92ef95d`.
- Aplicación continua: `run-20261208T211948102176Z`, exit0,282,76s.
- Regresión de retiro vivo/reposición automática: `run-20261208T211948173045Z`,
  exit0,333,99s; perfil anterior nivel1, mismo Player para A→B y combate/EOF/retorno.
- Geometría:311 segmentos reales en continuo y622 en la regresión, separados
  contra el conjunto estático configurado. Consulta original22 forward/reverse;
  no se sustituye el recorrido por una recta ni se acredita física global.

Game y World mantienen exactamente los binarios de91; sólo cambian2Go,3Tool y
el runner. No se repiten las variantes de muerte/corpse Stop/H5 ya aceptadas
como si fueran evidencia nueva; sus componentes C# no cambiaron. Las dos nuevas
aplicaciones tienen cobertura de métricas requerida, fuentes estables y cierre
real de sus procesos. Sin nuevas copias completas ni operación de Zones de jugadores.

Autor privado: `artifacts/zonego/world-capture-schedule-probe/validation-main0-continuous-combat-author.json`,
SHA256 `e94f4b2d9f2033580914c2734accae2bfd04ad84471215dbc7101a595a4bcbbe`.
Fuentes, comandos y rojo/verde en `artifacts/zonego/npc-minimal-integrated-scene/continuous-combat-92`.
No acredita Login/RSA, captura EOF completa, AI nativa, colisión global ni ahorro
funcional equivalente de RAM. Se conservan20 tareas y el objetivo completo activo.

Siguiente bloqueo: `StartAiSkillLists` para PHASE_TYPE_NONE/USE_SEQUENCE decide
entre las listas AI1087 `[20276,39547,39549]` y `[39552,39547,39549]`. Datos y
entrada/salida Lua están cerrados; falta el consumidor de selección, avance,
fallo/cooldown/fallback. Localizar ese binding/consumer existente y cerrar la
ruta mínima antes de ejecutar una habilidad seleccionada original en World.
Las listas contienen Plot y efectos diferidos que la lease Basic2 aún no admite;
no basta cambiar IDs, elegir la primera lista o interpretar dice100 como prioridad.

## Incremento93: núcleo de selección AI y datos originales compartidos (2026-12-08)

Se cerró estáticamente el consumidor que faltaba, reutilizando el corpus y los
índices existentes. Tres módulos originales quedan anclados por SHA/arquitectura/
RVA: server8936ce89, cryAIa740d58c y cryaction_dedicatea676fb8c. Los nombres que
faltaban estaban en CryAction: USE_SEQUENCE=1 y PHASE_TYPE_NONE=0, con conversión
int→ScriptAny f32 verificada. No se dedujeron de sus nombres ni de AA8.

El núcleo conserva los hechos que afectan al comportamiento:

- Continuar la secuencia antes de buscar otra; avanzar el índice al pretest0,
  antes de la ejecución/ACK de World. El cuarto argumento R9D omitido por el
  pseudocódigo quedó comprobado en las instrucciones.
- Esperar con resultado8 y contador propio/tag ausente/cero; ante otro fallo o
  contador positivo, reset de Sequence1 y nueva búsqueda. Ese contador no se
  presenta como milisegundos: su productor sigue fuera del núcleo.
- Gather y pesos aun con una continuación elegida; consumir el sorteo y el
  rand%1 final. Con peso total0, denom1 y primera lista admitida; no alternar
  listas ni inventar un clamp de pesos. La referencia inicial se conserva para
 100/100 y el contrato v2 documenta la ampliación de conteos/caso cero.
- Nearest sólo cuando lo autorice el caller: test0 inmediato; test15 minimiza
  f32(distance−effectiveRange) con comparación estricta y conserva el primer
  empate. Las instrucciones corrigieron el falso menos0 del pseudocódigo.
- Datos faltantes dan Unsupported y una propuesta vacía, conservando sólo el
  cursor anterior y el número de sorteos consumidos. No habilitan Basic ni Use.

`BuildAa10ZoneGoAiSkillLists.py` lee full87531 en modo RO/immutable y califica
NPC8172→ai_file27/param1087. Su lexer/parser completo y acotado admite el literal
original; rechaza código, tokens restantes, símbolos/campos no soportados,
duplicados y nil explícito. No ejecuta Lua ni generaliza otros scripts.
Conserva presencia frente a defaults confirmados y las referencias repetidas.
Dos builds Docker idénticos produjeron4178B, SHA
`adaa710a8833d51d4dec0bf96018c0d25d30a6d769d9e675c6bd9a72541a279a`:
una definición de parámetro compartida y un mapping de plantilla.

`AISequencePlanLab` copia sus definiciones una vez, con almacenamiento privado;
no copia vectores por NPC. El cursor y resultado son valores con FullRefs, sin
Units, actorstore, proveedor retenido ni temporizador por NPC. El loader califica
el DTO1087; el núcleo Sequence1 usa conteos variables acotados16/64, sin IDs de
skills en sus reglas. Fase, salud, reloj, resultados de pretest, rangos, contador
propio/tag, flags del caller y RNG son inputs explícitos calificados. El consumidor
del asset debe verificar además el hash de bytes configurado.

Validación:8 tests Python y dos builds del dato original;286 tests Go+vet,
359 inputs congelados, ELF
`b988c7b2e3477aca1feb23dde362a12a59d907541ec84b7d586db9cdba2602bb`.
La primera corrida compiló y detectó una expectativa de test incorrecta para
MaxInt32%200=47; se corrigió sólo el test. La revisión independiente comprobó el
núcleo contra el código nativo y pidió vaciar también Target en Unsupported;
la suite final repitió286+vet después de ese ajuste. Se preservan los fallos.

Autor privado: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-93/validation-author.v1.json`,
SHA `17024dac4720f2be0d4eef176d4ed9e72786b6f05de5bdbe69e69e9fc1ec1a02`.
Contratos v1/v2, referencias, instrucciones/verificación PE y comandos permanecen
en ese mismo directorio.15 cuerpos Ghidra/21296B, siete leavesASM/423B, target
por defecto240B y registro183B/helper72B se cotejaron con originales; no se
importaron nuevos índices, ejecutaron DLLs ni copiaron runtimes completos.

**Alcance:** selector/datos, no ejecución integrada de IA. El recorrido World/TCP
vigente continúa siendo92; no se repitió ni se etiqueta como prueba de listas.
Game/World/wire/loop no cambian. Siguen abiertos los flags/arranque reales del
caller, finalización de target, el proveedor de validación/rango/cooldown y el
árbol original de ejecución. No se acredita paridad RNG de seed/bitstream,
movimiento de skill, colisión global, ZoneLoaded ni ahorro funcional de RAM.

El siguiente trabajo concreto es el grupo de ejecución World: `SkillUse` crea
hijos sin lease y `UseSkillTask` no participa en el dispatcher/drain; el Task del
Plot tampoco se une. Deben registrarse antes del Schedule/Task.Run originales,
despachar sus tramos síncronos por World sin mantener gates durante esperas y
reunir el árbol al retirar. Separar receipt de Use/aplicación del Drain completo:
esperar todos los efectos hijos para avanzar AI cambiaría el timing de secuencia.
`Skill.Use` ya muta antes de validar y no sirve como preview; `CheckCooldown`
purga entradas y usa slack250ms, distinto de remaining>0. Los hechos deben cerrar
su contrato explícito.39552 omite el controlador World por ZoneMirror/ZoneAuthority:
no se cambiará esa bandera para fingir un Leap aceptado.

Corrección de inventario histórico: np_skills19916→40917 usa condición1=in_idle
según enum original, no InCombat; es otra ruta y no parte de las listas1087.
No afecta los impactos de92 ni habilita una skill adicional en este incremento.
Se conservan20 tareas y el objetivo global activo.

## Incremento94: familias de ejecución World y cierre original (2026-12-08)

Las cuatro habilidades originales de1087 se ejecutaron sobre el NPC8172 del
Main0 real y Characters creados/cargados mediante el flujo canónico Game TCP.
20276 ejecutó su Plot687;39547 ejecutó39548;39549 ejecutó39550 y39551;
39552 ejecutó su aplicación original. Las reservas preceden al Schedule/Task.Run
originales, los efectos y RNG conservan su camino, y las secciones síncronas
entran por World. Use, aplicación y Drain de toda la familia son fronteras
distintas. El cierre espera scheduling, callbacks y Tasks reales fuera de gates.

Los datos11271–11276 declaran daño porcentual, incluyendo hijos de100%.
Se usaron siete Characters originales independientes sobre una misma vida NPC,
con HP, muertes, chance y cooldowns originales. No se elevó HP ni se alteraron
buffs, RNG, delays, TriggerTime o ZoneMirror. Los controles cancelaron una
aplicación39547 aún pendiente y un Plot20276 pendiente; EOF se unió mientras
39549 ya había aplicado y mantenía un hijo registrado. En todos quedaron cero
nodos/Plots/callbacks/schedules, sin errores. Las tareas liberadas no vuelven al
camino legacy; el timeline del Plot se completa tras unir el Task, aun sin
PlotState. Dos tests cubren esa liberación y los callbacks tardíos del hijo.

El mismo probe existente inicia World.Program/GameService, Main0/owner179 y
el host Go. Para estos controles omite la opción Scene ya existente y usa un
SetTarget tipado explícito: no acredita selección AI ni persecución. Guarda los
H4 reales por sesión y sólo observa el transcript de arranque, con50 eventos;
retener siete sesiones excedió el límite anterior del observador. El cierre
positivo termina por SIGTERM: worker exit0, capture2318/2318 sin timeouts,
owner/leases vacíos, cinco hooks restaurados e índice World vacío. Persisten los
12 objetos housing conocidos al disponer World: no se afirma cero objetos.

La regresión independiente volvió a demostrar la escena completa: mismo Player
vivo/TCP, HP10758→9551 y9553→8334 en dos Basic originales, EOF/SQL y retorno
del NPC. Los12 inputs de producción coinciden con el control final; después
sólo cambió el branch opt-in del observador del Tool. Se reutilizan geometría
calificada y Go286+vet/359 inputs idénticos de93, sin reconstruir el ELF ni
presentarlos como ejecución del selector. Pasaron1851 tests de habilidades en
el proyecto TUnit existente y todos los casos H5 del producto final. La
compilación de toda la suite agotó3GiB: se conserva ese fallo y se acota la
proyección de tests; no se afirma ejecución de la suite completa.

Autor privado: `artifacts/zonego/npc-minimal-integrated-scene/world-skill-families-94/validation-author.v1.json`,
SHA `7c83a0901750f0be88d7f3853af363d7e6ac35a2e288a098ec67fd963e717c58`.
Controles: `world-capture-schedule-probe/run-20261208T230721845490Z`;
regresión: `run-20261208T230039806710Z`; H5: `zone-actions-probe/run-20261208T230511235588Z`.
Se preservan59 archivos ajenos y los workflows disparados por rama_10 siguen
deshabilitados. Rige principal continuo y máximo un auxiliar puntual; los tres
encargos anteriores finalizaron y quedaron inactivos.

**Frontera abierta:** proveedor de validación/rango/own-tag sin usar Use como
preview, flags/arranque/finalizador nativos, wire e integración del selector y
movimiento de39552 con autoridad Go y geometría. Esto es una capacidad World
opt-in; no acredita AI completa, canales, Leap, ZoneLoaded, física global ni
ahorro funcional equivalente de RAM. Se conservan20 tareas y el objetivo activo.

## Incremento95: rangos nativos y consulta pura de cooldowns (2026-12-08)

Go produce los dos words f32 de rango con el orden y constantes originales de
39259970. Sus entradas exigen resultados enteros calificados de los modificadores
originales; no sustituyen la consulta geométrica ni autorizan Use. World añade
PeekActivity: observa cooldown propio/tag sin purgar entradas, refrescar cargas
ni armar timers, usando el mismo predicado estricto de250ms. El llamador debe
excluir escritores. Esta observación no equivale al contador nativo ni al GCD.

Se elimina la exigencia de un reloj que el perfil no consume: el time[0,0]
original no puede rechazar ningún elapsed uint32. Otras ventanas siguen
rechazadas. Pasaron287 tests Go+vet/361 inputs,1882 tests en la proyección
Skills/UnitCooldowns/Worldgate del proyecto existente y todos los casos H5 con
los bytes actuales. Se conserva el primer fallo de compilación por colisión
de nombre, corregido antes de la corrida final. No se afirma suite completa.
Las siete ejecuciones originales y la escena completa de94 se reutilizan como
evidencia previa; no se presentan como una nueva ejecución de este assembly.

Las consultas de sólo lectura confirmaron validación de source/target, opciones
0x877, rango, geometría/modelo, altura y raycast. La distancia de geometría no
queda sustituida por centro menos radios. El caller real usa flags bit0/bit2 y
param6=1; el Lua phase_base pide7. Falta demostrar el flujo completo PushGoal
arg3→GoalParams+28 y una leaf del predicado de fase: FlagsKnown sigue bloqueado.
El finalizador modifica atención CryAI, sin acreditar World.SetTarget/aggro.
El auxiliar terminó su encargo y quedó inactivo; rige máximo uno puntual.

Autor privado: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-95/validation-author.v1.json`,
SHA `1d2c0c9ac1ac88d80a5440e573675e787cb08755b70b42cd61cd4cf9d40fd5e4`. H5: `zone-actions-probe/run-20261208T233504584855Z`.
No se activa AI ni se acepta Leap o ahorro funcional de RAM. Siguiente: cerrar
el enlace Lua/caller y los hechos originales de pretest sin invocar Use como
preview, después conectar el selector y la capacidad World ya aceptados.
Se mantienen20 tareas y el objetivo global activo.

## Incremento96: flags del caller desde el Lua original (2026-12-08)

Cerrado PushGoal arg3→GoalParams+28→COPUseSkill. El primer fragmento de95
no contenía la rama useskill; los tres fragmentos originales son contiguos.
El lookup real resuelve useskill a36 y llega al constructor con los flags
numéricos del Lua phase_base:1+2+4=7. Los bits0/2 y el argumento6 constante1
producen las tres opciones del selector. La verificación cubre instrucciones
y datos PE; no ejecuta DLL/Lua ni afirma RTTI ausente en CryAI.

El catálogo compartido pasa a schema2 y conserva pipe/operación/blocking/flags
y hashes Lua/CryAction/CryAI. Sólo Load con esa procedencia ofrece el perfil;
un plan de definiciones no lo obtiene. El test confirma que esos flags no
suministran una fase activa ni permiten ejecutar una habilidad. Otros perfiles,
flags, fuentes o campos ausentes/null quedan rechazados. Pasaron8 tests Python,
dos compilaciones idénticas del original y288 tests Go+vet/361 inputs.
Se reutilizan H5 de95 y World de94, sin afirmar nuevas ejecuciones de éstos.

Autor privado: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-96/validation-author.v1.json`,
SHA `a1e02baf75135c37f2e2293c57d0c096468ece095e36b8d962b42d157fcc2e17`. El predicado311588e4 consulta virtual38 del objeto unit+d78,
luego phase.virtual8 y list.virtual8; corregida la descripción estructural
anterior, sin atribuir semántica a esa última leaf. Siguen abiertos fase viva,
pretest/geometry/cooldowns, atención del target, wire e integración y Leap.
AI sigue desactivada; no se acredita ahorro funcional ni se completa el objetivo.

## Incremento97: aritmética original de los modificadores de rango (2026-12-08)

El rango nativo pasa por39258870→39bf5720. Su tail suma enteros de64bits antes
del porcentaje acumulado, conserva exacto el caso100 y usa dos multiplicaciones
f64 con la constante0.01f promovida (`0x3f847ae140000000`), truncado CVTT y clamp.
Go implementa ese tail con límites de conversión explícitos, incluyendo overflow
de la suma. Esto preserva resultados como10 al200%→19 y(100+20) al150%→179;
no se usa el cálculo World de doubles secuenciales como prueba de equivalencia.

Pasaron289 tests Go+vet/361 inputs y12 casos nuevos de redondeo/orden/límites.
Tres consultas nativas de sólo lectura/doble export, verificadas contra PE,
cierran el wrapper, tail y selección de modificadores por atributo/skill/tag.
El colector real de buffs/descriptores/equipo todavía debe aportar acumuladores
calificados; el helper no inventa cero modificadores ni autoriza Use.
39bf7f20 consulta un tercer mapa y compara campos; no se inventan sus escritores
o unidades.39d46490 despacha una matriz4x4 por tipos geométricos: aún faltan
los bindings de shapes reales para su distancia, sin sustituirla por radios.

Autor privado: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-97/validation-author.v1.json`,
SHA `5d94c10578c0d3729d8abddfabd5ef38a7299a5f4a02ea0bbcbc7b04b2335548`. Se reutilizan H5 de95 y World de94; no cambian C#, wire o loop.
Siguiente: ligar los colectores/estados World y geometría al pretest, conservando
la fase viva, atención y ejecución final originales. No se activa AI ni se
acredita Leap, ahorro funcional o la finalización del objetivo global.

## Incremento98: distancia de AimSphere y orden original (2026-12-08)

Portados39d464f0 y el scan39ce6aa0: diferencias/suma/sqrt en f64, suma de radios
en f32 antes de promover y resultado f32, conservando solapamiento negativo.
El scan inicia en FLT_MAX y termina sólo cuando mínimo<threshold; la igualdad
continúa. El perfil acota50 esferas ya calificadas, sin retener actores/slices;
el warning nativo por encima de50 no se convierte en un supuesto límite global.
Pasaron292 tests Go+vet/363 inputs, incluyendo redondeo, orden, vacío y rechazo
de datos no finitos/overflow. No se reporta una prueba World nueva.

La matriz4x4 quedó anclada a siete cuerpos y siete delegaciones ASM originales.
RTTI liga ActorUnitModel.virtual1a0 al bloque model+220 y su actualización;
AimSphere es el cuerpo origen body+50. El setter Actor añade una esfera y,
condicionado por datos, un box. Para NPC8172 coinciden los modelos full/runtime
10/Actor1, bigfalse y add_boxfalse. Eso no certifica el cuerpo vivo del jugador.
El productor de pose/dimensiones aún debe cerrar sus campos y el ajuste Z del
actor: no se convierte Radius/posición World en un cuerpo nativo por asumirlo.
Se preservan las consultas fallidas y candidatos descartados, sin tocar índices.

Autor privado: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-98/validation-author.v1.json`,
SHA `acff1cecee39700795c06e03a5a91ab123b1e29ec7dbe9084515c49cbe73a28a`. C#, wire y loop siguen con los bytes de sus controles previos.
Siguiente: publicar los cuerpos reales por vida en el snapshot World, cerrar
ray/altura/ángulo y los demás hechos de pretest, luego conectar selección y
ejecución. AI, Leap y ahorro funcional equivalente continúan sin acreditar.

## Incremento99: cuerpos World actuales por vida (2026-12-08)

World captura las esferas desde el modelo cargado, altura/radio, escala y pose
reales. ModelManager conserva big/add_box; el perfil rechaza cuerpos adicionales,
parents y rotación no horizontal. El dominio explícito WorldNoCharacterInstanceYaw
sigue la rama original sin instancia de personaje: no acredita el ajuste Z de
un esqueleto retail poblado. Conserva la postura de reposo del NPC y AnimActionId,
verificando ambos; no modifica la animación para lograr una captura válida.

La captura exige vidas/ticket actuales y reconstruye el H4 confirmado para
comparar su hash con los valores actuales. Conserva el predecesor real del ACK
(+8 bytes por book), que puede saltar revisiones; no retiene poses o Unit graphs.
El DTO contiene words de modelo/esfera, revisiones y digest del par. Es una
lectura en World, sin extensión de wire, permiso de Use ni activación del selector.

Pasaron1886 tests del conjunto Skills/Units y H5 completo. En la aplicación real
pasaron siete Characters con las cuatro raíces originales y cancelación de
aplicación, Plot registrado y EOF con hijos pendientes. Siete capturas muestran
NPC modelo10/Actor1, escala1.05 y animación108; jugador modelo18/Actor9, escala1.
Las separaciones horizontales observadas fueron1.971 y13.971m. El probe prepara
SetTarget desde el par confirmado y cancela el Plot antes de escribir informes;
una finalización natural no cuenta como cancelación pendiente. En el control
final había un Plot registrado al cerrar y no hicieron falta reintentos.

Aplicación: `world-capture-schedule-probe/run-20261209T012911315575Z`. Al detener:
capturas2268/2268, cero timeouts, Births/Live/Pending y sesiones Player en cero,
cinco hooks restaurados e índices World vacíos; quedan12 unidades de housing.
Autor privado: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-99/validation-author.v1.json`, SHA `f5899cf5ac0fe0d189351768b9cc973d13af7abfb6958bf29f39c1afbbaa6664`.
Se reutilizan292 tests Go+vet/363 inputs de98 con bytes idénticos. La escena
Basic integrada de94 sigue siendo evidencia previa, no una repetición de99.
Siguiente: calificar el pretest geométrico39ce6c20 con estas formas; altura usa
sus centros/radios. Ray/ángulo, modificadores/cooldowns/fase/target y la integración
selección/wire aún requieren hechos originales. AI, Leap y ahorro funcional de
RAM siguen sin acreditar; se mantienen20 tareas y el objetivo global activo.

## Incremento100: datos compartidos y pretest esférico (2026-12-08)

El catálogo AI pasa a schema3 con una fila SkillDesc por cada una de las cuatro
raíces referenciadas, compartida por el plan. Guarda rango/ángulo base, slots,
altura f32, edge/obstacle/terrain, front_angle y procedencia. El loader exige
campos explícitos y origen; el getter devuelve valores sin alias. Compile de
listas sin esa procedencia no inventa metadatos. Las filas estáticas no hacen
conocidos los modificadores efectivos ni el pretest vivo.

El SELECT nativo3a0f6a10, loader39ae6d50 y copia39ac4c70 confirman campos/offsets;
se descartó una predicción alfabética que no coincidía. El componente Go conserva
el orden rango→altura→ángulo→ray: mínimo positivo rechaza igualdad, máximo/altura
la admiten; la altura edge resta la suma de radios redondeada f32. Admite las
ramas angulares no positivas y>=360 originales. Cono direccional y fallback de
vector muy pequeño siguen Unsupported, sin inventar orientación o globals vivos.

Construye el rayo hacia la superficie cercana del target con los redondeos
originales. Flags0x2048f, un hit y exclusión de entidades físicas caster/target
si existen. Las cuatro filas tienen check_obstacle=true y check_terrain=false:
mask7. Falta ligar cobertura, selección/culling y exclusiones reales de esa
consulta; un callback ausente, desconocido o fallido no devuelve despejado.
Un código geométrico conocido no es el NativeTestCode completo ni permiso Use.

Pasaron10 tests Python, compilaciones idénticas con fuentes LF/CRLF del DTO
`d9e023df764fea7f77b34917f25319ac4873c5e59cb563771c26add28577dc9f`,301 tests Go+vet/368 inputs
y H5 completo sobre el nuevo ELF. Se canonicaliza el hash del decoder a UTF-8 LF;
el binario final es idéntico al probado por H5 tras normalizar fixtures.
Los siete snapshots grabados de99 alimentan
las regresiones; no acreditan vidas actuales o ausencia de modificadores.
Los callbacks clear/hit de los tests son controles numéricos, no evidencia física
World. La aplicación de siete sesiones y1886 tests C# de99 se reutilizan con
sus bytes C# idénticos; no se presentan como nuevas ejecuciones.

Autor privado: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-100/validation-author.v2.json`, SHA `eeaf2599bf30ea96b198401a0f432d16be9928b5922e878205638b98f71398fa`.
H5: `zone-actions-probe/run-20261209T020241640811Z`. Siguiente: ligar el ray de entidades normales
a cobertura/exclusiones de la escena y calificar modificadores/fase/target vivos.
No se activa AI ni se acepta Leap o ahorro funcional. El paso geométrico completo
sigue pendiente del ray real; se conservan20 tareas y el objetivo global activo.

## Incremento101: cobertura real y gates físicos del ray de skills (2026-12-08)

El parser existente decodifica completas las seis celdas XML de Zone179:
6683 registros,3859 brushes y2234 referencias vegetation. Se leen6296585B del
paquete original por sus índices/hashes, con payloads/contexto en RAM. Eso
amplía la evidencia de fuentes; los bounds archivados de otras celdas no
certifican ausencia física. Los siete rayos grabados de99 no tienen candidato
XY entre las1024 partes admitidas de015014, pero eso no demuestra un miss World.

Las12 unidades adicionales del World son casas Lodestone reales: modelo893,
Prefab432, dos AnimObject del prefab origin_tower_base. Sus dos CGA originales
contienen streams físicos; uno tiene controladores de animación. BasicEntity
physicaliza también en Server: ni ClientOnly del FlowGraph ni distancia/ZoneID
permiten excluirlas sin cerrar sus bounds/registro. Se conservan índices,
MD5/SHA y directorios de assets, sin copiar el paquete ni esos modelos a disco.

Se portan las máscaras de pieza y gates distancia/orientación de los exports
Physics ya existentes, revalidados contra PE. El perfil exacto0x2048f exige bit2
de flags actuales y conserva comparación double/float, dot Y+X luegoZ y
producto f32 por128. Desconocimiento no se transforma en hit/miss. Detalles en
[el contrato físico](native-physics-query-contract.v1.md#incremento101-gates-del-ray-de-skills-flags0x2048f).
Pasaron cinco tests nuevos,301 habituales y vet sobre370 inputs; App/H5 previos
no se vuelven a presentar como nuevas ejecuciones ni como el nuevo ELF.

Siguiente bloqueo concreto: acreditar un impacto seleccionado en el obstáculo
real existente, con flags finales/registro y contacto original. Un impacto
válido puede probar bloqueo sin censar todo World; un despejado aún requiere
cobertura completa. No se abre otro harness ni se activa AI/Leap. Se mantienen
la prioridad NPC/jugador/obstáculo,20 tareas y el objetivo completo; un principal
y como máximo un auxiliar puntual, ninguno activo al cerrar este incremento.

## Incremento102: datos físicos originales del material del obstáculo (2026-12-09)

Go carga una vez las41 surfaces originales y comparte sus hechos entre tablas
de material. En primera carga limpia, mat_rock es ID115, TypeFlags0 y word físico3.
Las tres entradas del material original del obstáculo usan mat_rock; ninguna se
descarta por llamarse proxy o usar shader Nodraw. El registro/constructor/setter
y el contador de IDs están trazados contra el original; no se hardcodea115 en
producción. Fuente sin Physics conserva desconocido el word World correspondiente.

La tabla plana usa IDs por valor y una referencia al catálogo compartido.
Resuelve bytes mesh presentes/no negativos y su fallback de entrada0; datos
ausentes/ambiguos/no soportados fallan. Sólo se añaden17314B de vectores XML/MTL
originales, conservados byte a byte, sin CGF ni copias de cliente/runtime.
Detalles y límites del perfil en
[materiales físicos](native-physical-material-mapping.v1.md#incremento102-surfaces-originales-compartidas-y-material-del-obstáculo).

Pasaron cinco tests nuevos, cinco regresiones de filtros101 y301 habituales+vet
sobre376 inputs. Se reutilizan los App/H5 anteriores como evidencia previa,
sin presentarlos como el nuevo ELF o nuevas ejecuciones. Quince funciones nuevas
verificadas contra PE cierran las fuentes relevantes, no un impacto World.

Sigue abierto el impacto seleccionado: completar la proyección de flags/registro
de la pieza y su contacto CTriMesh original, con exclusiones y vidas actuales.
El material ya resuelto no concede NativeEligibility ni sustituye la geometría.
No se extiende el censo mundial ni se abre otro harness. AI, Leap, ahorro RAM
funcional y cierre global siguen pendientes;20 tareas, objetivo completo activo
y un único principal, sin auxiliares activos.

## Incremento103: distancia original del contacto CTriMesh (2026-12-09)

El scanner existente puede entregar, bajo opción explícita, la distancia de
la rama simple original: diferencia de puntos locales, rotación, producto por
dirección normalizada World y escala, con redondeo f32 antes de ampliar a double.
No pierde el contacto al redondear puntos World lejanos ni reutiliza una fracción
como distancia. El perfil previo sigue sin construir ese campo por defecto.
Los errores conservan recorrido incompleto y no entregan contactos inválidos.

Se corrige una conclusión anterior: las2000 instrucciones de351c9910 cubren
exactamente los9474B de su función PE, sin huecos ni exceso; no eran un recorte.
El contexto World tiene modo inicial0. El par fresco CTriMesh/CRayGeom fuerza
la rama simple mediante sus campos+14; eso no acredita el par ni los grids
actuales de una pieza viva. Detalles en
[los kernels físicos](native-physical-ray-kernels.v1.md#incremento103-cuerpo-completo-y-contacto-simple-de-ctrimesh).

Pasan cinco pruebas nuevas y18 regresiones focales, incluidos los dos corpus
originales completos de frame/malla y mesh externo, sin saltos; también301
habituales+vet sobre378 inputs. Se resolvió el acceso al catálogo original
UID65532/mode600 cargando387976B temporalmente en RAM, sin alterar sus permisos
ni copiarlo a disco. Las dos primeras tentativas quedan registradas: faltaban
inputs opcionales y luego permisos de lectura; la tercera es la aceptada.
App/H5 y C# no cambian ni se presentan como nuevas ejecuciones de este ELF.
Autor privado: `ai-skill-lists-103/validation-author.v1.json`.

El comportamiento integrado nuevo alcanza hoja→frame→distancia→gates numéricos
con flags controlados, todavía sin impacto World aceptado. El siguiente bloqueo
es calificar registro/flags actuales y camino efectivo de la pieza del obstáculo
ROW197, reutilizando la escena existente. No se abre otro harness ni se activa
AI. Leap, ahorro funcional de RAM y escena completa siguen pendientes; se
conservan20 tareas y el objetivo global activo. Un principal, sin auxiliares.

## Incremento104: material físico y flags del hijo real del obstáculo (2026-12-09)

Se identifica ROW137, brush del mismo CGF/material, con enlace directo de tablas
locales. Evita depender del join de grupo global aún no demostrado para ROW197;
reutiliza los assets y la escena. El modelo es compuesto: raíz, proxy y LODs.
La proyección Go nueva sigue los efectos del material del mesh, las ramas de
flags del hijo compound, la máscara de almacenamiento AddGeometry y el orden
reinicio→AND del override. El store qword0xa limpia también el word AND;
la revisión de instrucciones corrigió la primera versión que sólo hacía OR.
Conserva las tablas y geometría compartidas, sin arrays
nuevos por triángulo ni por instancia.

Con la malla original de1724 caras y el MTL original, se obtiene efectos0 e
índice breakable−1. Los controles de integración distinguen las ramas que
conservan o retiran bit2 del raycast. Los otros flags de modelo/instalación no
se dan por conocidos sólo por haber leído el CGF. El componente aún no concede
NativeEligibility ni acepta un ray World. Detalles en
[el contrato de material y flags](native-physical-material-mapping.v1.md#incremento104-efectos-del-mesh-y-flags-de-la-pieza-compound).

Pasan cinco tests nuevos y23 regresiones focales sin saltos, incluidos los dos
corpus originales de geometría; también301 habituales+vet/380 inputs. El CGF
234440B se lee del paquete a RAM; no se guarda otra copia del asset. Se revalida
la cadena nativa ya disponible y se cierran sólo sus métodos ausentes. App/H5
previos siguen siendo evidencia previa; sus fuentes C# no cambian y no se
presentan como nuevas ejecuciones ni como el ELF104.

Siguiente: vincular los flags de modelo y la pieza actual, y calificar su ruta
efectiva de contacto usando los readers/scanners existentes. Los helpers de
mapping y componentes conectados examinados no activan el grid CTriMesh; no
se fuerza ese camino para obtener un positivo. Continúan pendientes el impacto
World, AI, Leap y ahorro funcional de RAM. Se conservan20 tareas, objetivo
global activo y un único principal, sin auxiliares ni nuevo harness.

## Incremento105: hoja y distancia del rayo genérico en World (2026-12-09)

El scanner existente admite una materialización World antes de intersectar,
conservando la normal derivada localmente y su proyección sin escala. Se cierra
la diferencia con el camino simple103: el genérico registra distancia desde el
punto World redondeado, con operaciones f32 y ampliación a double al final.
El control genérico tampoco es min(a,b)² ni0: preserva suma/resta/abs/media y
cuadrado. Un test diferencia distancia World0 de distancia simple0.5.

La cadena nativa concreta árbol→productor de primitivas→writer de contacto queda
anclada en siete cuerpos completos. El helper del mesh sobrescribe los vértices
y normal en World después del culling; no era sólo un escritor de features.
La normal final sigue los dos cambios de signo del par ray-first. Se reutilizan
los helpers Frame y la hoja existentes; el scanner local previo queda intacto
en su perfil. Detalles en
[el contrato de kernels](native-physical-ray-kernels.v1.md#incremento105-primitivas-world-del-recorrido-genérico).

Pasan cinco tests nuevos y31 regresiones focales, incluidos los caminos previos
con los dos corpus originales, sin saltos;301 habituales+vet/382 inputs. La ruta
World nueva se prueba con controles sintéticos explícitos; los corpus previos
no se presentan como una captura World o prueba del caller genérico completo.
Los recorridos mantienen cero asignaciones por instancia/triángulo en el caso
comprobado, y presupuesto/error tardío dejan Complete=false. No se reejecutan
App/H5 ni campañas fuzz sin cambios que lo requieran.

Continúa pendiente una pieza instalada con flags actuales, scalar/bbox y los
filtros/selección de contacto, vinculada a las vidas/exclusiones del par World.
El modelo real requiere conservar proxy/LOD/parents y sus matrices; el perfil
compound de identidad no debe ampliarse por tanteo. Se reutilizará la escena
actual para ese enlace. No se acepta todavía impacto/miss World, AI, Leap o
ahorro funcional de RAM. Objetivo completo activo y20 tareas, un principal.

## Incremento106: enlace real proxy/LOD al stream físico compartido (2026-12-09)

La jerarquía fuente ahora lee el CGF original del obstáculo sin exigir que todos
sus hijos tengan física o que sus matrices sean identidad exacta. Conserva
raíz, proxy y dos LOD, los16 words de cada matriz, propiedades y parents. El
proxy35/Mesh34 enlaza explícitamente slot0/chunk33 y su blob110301B compartido;
los LOD no reciben una copia de esa geometría. El perfil compound previo sigue
intacto. No se amplían sus gates para aceptar el nuevo caso.

La misma pieza original alcanza la proyección de material104, con efectos0 y
breakable−1. Las referencias, raíz, counts y ciclos se comprueban antes de
publicar, y el acceso devuelve valores/lecturas copiadas. El CGF se conserva
una vez por vista fuente; no hay arrays World o geometría duplicada por nodo.
Detalles en [la jerarquía fuente](portable-cgf-compiled-compound-node.v1.md#incremento106-jerarquía-fuente-real-de-la-pieza-del-obstáculo).

Pasan cinco tests nuevos y37 regresiones focales sin saltos, incluidos el archivo
original y los corpus previos, más301 habituales+vet/384 inputs. Se verifican
orden fuente frente a IDs, propiedades/matrices raw, rechazo atómico, alias de
un blob y getters sin asignaciones. No se repiten App/H5 ni fuzz sin cambios
que lo requieran; no se operan Zones de jugadores ni se crea otro harness.

Siguiente: instalar esta pieza con identidad/epoch vigente y hechos de flags,
frame y bbox/scalar verificados; luego conectar el rayo World105 al par actual
de actores. La vista de datos por sí sola no concede NativeEligibility, hit,
miss o readiness. AI, Leap, impacto World y ahorro funcional de RAM continúan
pendientes; objetivo completo y20 tareas activos, un principal sin auxiliares.

## Incremento107: pose física real del proxy y su padre (2026-12-09)

El proxy35 del obstáculo original ya obtiene una pose numérica que conserva su
matriz y la del padre25. La lectura106 alimenta ahora la composición Node, los
dos normalizadores CPU, la restauración de escala y el adaptador Physics; no
se trata su pequeña rotación como identidad. Ambas ramas producen los mismos
bits y coinciden con la derivación racional independiente del motor. También
coincide el frame completo con el brush137 real, sin duplicar geometría.

Pasan cinco tests nuevos y42 regresiones focales sin saltos, más301 habituales
y vet/386 inputs. El control de una matriz donde divergen las dos ramas exige
error, sin elegir CPU por defecto; se rechazan cadenas fuera del perfil,
degeneración y no finitos sin salida parcial. El acceso compartido no asigna
en el caso medido. Se reutilizan fuentes/escena, sin nuevos exports, harness,
campañas fuzz o ejecuciones App/H5 ajenas al cambio.

Siguiente: instalar la pieza con identidad/epoch y flags actuales de la escena;
cerrar bbox/scalar y filtros necesarios antes de conectar el contacto World105
a las vidas/exclusiones vigentes. La pose numérica no es un collider instalado
ni una demostración de bloqueo del NPC. No se acepta impacto/miss World, AI,
Leap o ahorro funcional de RAM; objetivo completo y20 tareas activos.
Un principal, sin auxiliares y sin operar Zones de jugadores.

## Incremento108: rayo numérico sobre el obstáculo original colocado (2026-12-09)

El original ya alimenta el recorrido CGF→proxy compartido→pose padre/hijo→
frame del brush137→bbox/scalar del loader→control de hoja→rayo World numérico.
La caja viene del nodo raíz COBB original, conservando su orientación; no se
sustituye por bounds de vértices o metadata opaca. El valor scalar3b42d3dc
y control37144600 coinciden con la derivación racional independiente. Un
rayo de prueba80m a través de la colocación real devuelve dos candidatos
al agotar1724 triángulos. No es aún un hit de World con NPC/jugador vigente.

Pasan tres tests nuevos y47 regresiones sin saltos,301 habituales+vet/388
inputs. Se preservan las barreras f32 del máximo aritmético del loader, los
words raw y la lectura compartida sin asignaciones en el caso medido. Una
consulta dirigida obtiene el getter42 instrucciones/180B íntegros; el loader
previo se reexporta idéntico. Índices sólo lectura y cero DLL ejecutadas.
Detalles en [el contrato de rayo](framed-mesh-ray-ieee-lab.v1.md#incremento108-bbox-y-scalar-del-cobb-original-antes-de-consultar-la-escena).

Pendiente: instalación en la escena existente, identidad/epoch, flags actuales
y filtros/culling necesarios, luego enlace con vidas/exclusiones del par. No
rehacer los datos, frame o scalar aceptados ni abrir otro harness/censo.
No se acepta impacto/miss World, AI, Leap o ahorro de una Zone funcional.
Objetivo completo y20 tareas activos; un principal, sin auxiliares.

## Incremento109: caja física raíz usada por la consulta (2026-12-09)

El escáner incorpora ahora, por opt-in, el rayo relativo y la comprobación
de la caja raíz del original. El caso que cruza el obstáculo137 conserva
sus dos candidatos; el caso exterior se detiene en la caja. Ese descarte
no se presenta como revisión completa de triángulos ni como mundo libre.
El cálculo preserva la cancelación f32 en coordenadas grandes del mapa,
que difiere de restar la posición antes de rotar el origen del rayo.

La fuente confirma además que el prefiltro Ray/Triangle acepta siempre.
La consulta del índice falló por no tener definida esa función de seis
bytes; se resolvió leyendo/decodificando el PE exacto, sin writer/import
ni reintentar o duplicar índices. Se conserva la evidencia del fallo.
Tres tests nuevos y50 regresiones sin saltos más301 habituales+vet/390
inputs verifican el original, SAT, redondeos y errores del opt-in. No se
repiten App/H5, fuzz ni operaciones de Zones de jugadores.

Sigue pendiente instalar la pieza en la escena existente y vincularla con
identidad/epoch, flags y vidas/exclusiones vigentes, conservando los filtros
no cerrados como desconocidos. Los componentes fuente/pose/scalar/BV ya
aceptados deben reutilizarse. No se acepta impacto/miss World, AI, Leap
ni ahorro funcional. Objetivo completo y20 tareas activos, un principal.

## Incremento110: pieza compartida con vigencia de sesión (2026-12-09)

El runtime existente puede cargar el brush137 por opt-in e instalar una
referencia propia al activar el owner. La fuente comprueba celda→modelo→
material originales y comparte el CGF/blob; no conserva la celda completa
ni duplica geometría por NPC. Las sesiones caducan por ticket completo e
identidad de escena, y el cierre/EOF invalida la referencia. Las pruebas
rechazan consultas con ticket anterior, conservan otra sesión que comparte
la fuente y permiten una instalación nueva después del reinicio.

El word18fff corresponde al estado Go fresco controlado descrito en el
[contrato](framed-mesh-ray-ieee-lab.v1.md#incremento110-fuente-colocada-y-referencia-vigente-del-owner); no se afirma observar flags retail actuales.
El candidato conserva material115/Physics3 y las comprobaciones numéricas
aceptadas, sin convertirse en un hit/clear World o en derecho a aplicar daño.

Pasan tres tests geométricos nuevos y53 regresiones,304 habituales con tres
tests nuevos del owner y vet/394 inputs, sin saltos. El runner existente
alimenta las fuentes originales verificadas sólo a RAM para la prueba, sin
copias completas ni otro harness. No se repiten App/H5 o campañas fuzz.

Siguiente: enlazar esta pieza vigente al par de vidas/revisiones/exclusiones
del recorrido actual y cerrar los filtros World necesarios para demostrar
el bloqueo del NPC. No repetir jerarquía/pose/scalar/BV o crear otras variantes.
La instalación Go probada no es todavía bloqueo World demostrado. Siguen
abiertos AI, Leap, ahorro funcional y el objetivo completo con20 tareas.
Un principal, sin auxiliares; no se operan Zones de jugadores.

## Incremento111: vidas y revisiones del par cercadas antes de consultar (2026-12-09)

El candidato estático ya puede asociarse al par exacto NPC/Player del owner
actual. Comprueba ambas vidas y hashes BEGIN, refs locales completos, dos
revisiones H4 y digest ordenado antes y después de la consulta. Una revisión
nueva invalida el vínculo aunque no cambie posición/HP; tampoco se reasigna
una vida retirada al reutilizar el mismo ObjID. La captura se comparte con
las propuestas SetTarget/Use existentes, conservando protocolo y autoridad.

Pasan309 habituales+vet/397 inputs con cinco tests nuevos, sin saltos. El
owner semántico canónico y el obstáculo original demuestran candidato con
provenance del par y rechazo tras avanzar H4 o retirar Player. Son actores
y rayo RAW controlados: no se afirma GetAimSphere nativo, captura World real
ni exclusión de entidades físicas. Se reutilizan helpers/runner y geometría
110 sin cambios por hashes; no se repiten56 pruebas geométricas, App/H5 o fuzz.

Siguiente: consumir los hechos Aim actuales del capability World ya existente
con ese mismo baseline del par y cerrar los filtros World necesarios para
el testigo de bloqueo. No validar un rayo arbitrario sólo porque tenga refs
correctos. No repetir fuente/pose/scalar/BV/lease ni abrir otro harness/censo.
El bloqueo del NPC, hit/clear World, AI, Leap y ahorro funcional siguen
pendientes; objetivo completo y20 tareas activos, un principal sin auxiliares.

## Incremento112: lectura Aim de World ligada al par vigente (2026-12-09)

La conexión privada SceneV6 admite una lectura opcional del par Aim, sin otro
servicio ni perfil. World usa la captura existente de sus actores/modelos y
sólo entrega esferas si coinciden el ticket completo, ambas vidas, revisiones
H4 y digest ordenado. Go correlaciona una única lectura pendiente, comprueba
los words de la proyección admitida y vuelve a cercar el par en cada uso.
Un avance H4, retirada/ABA o cierre invalida el resultado; una respuesta
indisponible lleva las dos esferas vacías. No consume secuencias de acciones.

El consumidor de la parte110 utiliza las esferas recibidas con el cálculo
existente del extremo sobre la superficie objetivo. La prueba combina el
owner canónico, una respuesta controlada y el obstáculo original: hay candidato,
pero la respuesta de colisión al pretest sigue siendo Unknown. No admite que
el llamador sustituya las esferas por coordenadas arbitrarias.

Pasan316 habituales+vet/402 inputs, sin saltos, y el probe de frontend existente
con11639 comprobaciones: golden independiente C#/Go, TCP real, fragmentación,
conflictos, replay, timeout y cierre. Sus handlers TCP son controlados; no se
presentan como captura World ni lectura Go conectada de extremo a extremo.
Los150 inputs geométricos conservan hashes110: se reutiliza su evidencia56,
sin repetir esas pruebas ni campañas fuzz. El App existente también pasa sus
siete familias: con actores reales, el handler registrado devuelve los mismos
words Aim y vacía las esferas bajo un digest incorrecto. Su llamada es interna;
no demuestra todavía una petición emitida por el worker Go. Cierre sin errores,
owner sin births/live/pending y sin sesiones Player, con listeners detenidos.

Queda conectar la lectura al recorrido del worker y demostrarla con sus actores
reales, antes de cerrar los filtros y exclusiones que permitan afirmar bloqueo
World. Los modificadores efectivos siguen siendo entradas que necesitan prueba.
No hay nuevo hit/clear World, AI, Leap ni ahorro funcional medido. Continúan
el objetivo completo y sus20 tareas, con un principal y un auxiliar C# puntual
ya terminado; no se operaron Zones de jugadores.

## Incremento113: lectura Aim real Go → World → Go (2026-12-09)

El worker ya emite y consume la lectura112 por la conexión privada existente.
El control local recibe sólo el testigo del par; Go resuelve sus vidas canónicas,
consulta a World y publica un snapshot separado únicamente si el par sigue
vigente. Rechazos y respuestas caducadas conservan la identidad de petición,
sin esferas. No se mezclan con solicitudes de movimiento, retirada o skills.

El App existente pasa sus siete familias con el ELF nuevo: cada una completa
la consulta real, contrasta todos los words de las dos esferas con World y
comprueba rechazo de un par incorrecto. Ya no usa el handler simulado ni una
invocación interna para probar este intercambio. El cierre deja cero births,
live, pending y sesiones Player, sin errores. Pasan317 habituales+vet/402 inputs;
se reutilizan el frontend112 y la geometría intactos, sin repetir sus campañas.

Siguiente: usar este par vigente para cerrar la decisión de colisión del
obstáculo seleccionado dentro del recorrido existente. El candidato estático
sigue siendo candidato: faltan los filtros físicos necesarios para ese positivo.
No se afirma todavía bloqueo World, selección AI, Leap o ahorro funcional.
Objetivo completo y20 tareas activos; un principal, sin auxiliares ni Zones
de jugadores operadas.

## Incremento114: material opaco y reducción de contactos original (2026-12-09)

La parte original137 ya aplica la rama de material del reductor World y actualiza
la distancia retenida en float32 después de cada contacto. Elegir el mínimo en
float64 podía aceptar un contacto que el original rechaza tras ese redondeo;
el nuevo test reproduce esa diferencia. La distancia inicial original es1e10,
no la longitud del rayo. Se conservan entradas explícitas para consultas que ya
tengan un contacto retenido.

La fuente Physics confirma que2048f no toma la rama pierceable para ninguna
superficie válida. También se cierra el resolver de material para el perfil
usado: IDs no negativos y una tabla explícita no vacía, con fallback a entrada0.
No se ejecutó la DLL ni se modificaron índices. Pasan317 habituales+vet/404 inputs
y59 pruebas geométricas, incluidas tres nuevas y el CGF original, sin saltos.
Se reutilizan las siete lecturas reales Go/World113 y el frontend intactos.

Esto califica el material y la reducción del contacto. La exploración plana
no demuestra el orden nativo ni que sus BV hijos admitan el triángulo elegido;
el siguiente paso se limita a esa ruta del testigo y a las condiciones de
instalación que pueda necesitar. No se abre un censo global ni otro laboratorio,
y aún no se afirma bloqueo World, selección AI, Leap o ahorro funcional.

## Incremento115: ruta BV original y bloqueo de la parte Go vigente (2026-12-09)

La parte137 comprueba ahora la ruta del triángulo seleccionado por todos sus
volúmenes originales. La llamada estática usa hijos locales, tags de orientación
no cero y prioridad de volumen positiva frente al rayo. Se rechaza una ruta
interna de volumen cero aunque su caja solape el rayo. La rama swept se identificó
y quedó fuera del perfil. No se reconstruye otro árbol ni se copian vértices.

El testigo1543 llega a la hoja133 por nueve nodos originales. Con material opaco,
parte vigente y el mismo par Aim, el consumidor devuelve el código geométrico
Blocked para esta fuente estática Go. Falta de parte, error o presupuesto insuficiente
conservan Unknown; nunca se añade Clear. Pasan317 habituales+vet/406 inputs y62
geométricos, sin saltos, con ruta esperada contrastada contra los bytes originales.

Es un positivo de la fuente Go controlada, no paridad de closest-hit/entidades
retail ni una prueba de NPC real frente al obstáculo. Siguiente: llevarlo al
recorrido Scene/App existente con actores reales y posiciones transitables de
la geometría original, hasta persecución/ataque/retorno. No abrir otro harness,
censo o variante ni repetir fuente/material/BV/Aim ya aceptados. Objetivo completo
activo; un principal, sin auxiliares ni Zones de jugadores operadas.


## Incremento116: controlador Scene conectado a Aim y a la fuente instalada

El controlador existente solicita y consume sus lecturas World Aim, sin control
externo para cada lectura. Un positivo opaco veta la propuesta; el alcance básico
no se amplía y World/Game conserva la aplicación de habilidades/daño. El binding
se invalida por nuevas revisiones, retirada o cierre. La construcción de rayo se
reutiliza separada del pretest completo, con los mismos redondeos originales.

Pasan318 comprobaciones habituales y vet con406 inputs; se reutilizan las62
geométricas115 porque sus fuentes no cambian. La prueba con CGF añade el recorrido
solicitud/respuesta/consumo del controlador y sus negativos, sin confundir sus
observaciones controladas con un encuentro real. El runner App existente ahora
instala137 desde bytes originales verificados sólo en RAM.

El auxiliar puntual terminó:060_058 cubre ambos lados de137, pero la ruta candidata
solapa cuatro enclosures conservadores del conjunto580. Resolver ese corredor es
el siguiente bloqueo funcional; no abrir un inventario general ni otro harness.
La escena completa ante el obstáculo y el objetivo global siguen pendientes.

App ejecutado con el ELF116: run-20261209T075005076937Z, passed; startup,
adquisición/persecución, daño World/Game, EOF y retorno confirmados. La fuente137
está instalada; el gate del controlador requiere la lectura automática antes
de adquirir/atacar. No se conserva una traza TCP cruda ni conteo separado de reads.
El recorrido mantiene la ubicación original del guardia, lejos de137: no prueba
el encuentro ante ese obstáculo. Cierre con0 births/live/pending/sesiones, worker0,
listeners detenidos y hooks restaurados; sin errores de limpieza. Los servicios
de jugadores permanecen intactos. Evidencia: ai-skill-lists-116/validation-author.v1.json.


## Incremento117: navegación acotada alrededor de la fuente original137

La misma Scene usa el bloque original060_058 y la fuente137 ya reconstruida.
La búsqueda ahora evalúa la separación durante el recorrido y conserva entradas
por portal, con puntos derivados de los bordes originales. No hay ruta recta de
respaldo ni retirada del conjunto580. Los dos representantes fuera de triángulo
quedan como barreras con sus links; el perfil estricto no cambia. Una proyección
precisa del137 usa exclusivamente su blob/frame verificados; no resuelve ni
supone un join de los vecinos kind2.

La preparación estática de runtime y prueba comparte implementación. Se fijó
un caso con positivo opaco321 y rutas de ida/vuelta47,034m, dentro del alcance
original25m; 61 es un ID de atributo. Se descartó la ubicación que obligaba a
regresar por un link original con radio−1. No se cambian poses de actores vivos:
el App existente consume ese testigo antes de la factory NPC y del Save/entrada
del Character. Go324+vet y62 geométricas pasan; el recorrido real se valida por
separado y conserva los fallos de integración observados. No se ha aceptado por
ello ahorro de RAM, cobertura física global ni el objetivo completo.

La ejecución real run-20261209T085720405299Z pasó con el ELF117: lectura Aim
World→Go aceptada, mismo par completo NPC268/token1 y Player269/token2 y positivo
opaco en la adquisición. El World observó182 poses distintas y un rodeo hasta
Y14897,412; Use original entró y el HP del jugador bajó388→0. Tras EOF, Clear y
retorno del mismo NPC a1,980m, terminó con0 births/live/pending/sesiones, worker0,
listeners detenidos y hooks restaurados, sin errores. El recorrido duró34,339s.
No se asignaron poses/HP de actores vivos ni se operaron Zones de jugadores.
Se conserva el alcance completo de migración: esto acepta la escena acotada,
no login, física nativa global, selección AI completa ni ahorro funcional de RAM.

La regresión del recorrido anterior con movimiento CS original también pasó
(run-20261209T090506458565Z), con el mismo ELF, daño/EOF/retorno y cierre limpio.
El siguiente riesgo operativo medido es el cierre del worker ante ErrNoRoute:
conservar el rechazo de movimiento y tratar la ruta bloqueada sin perder el
owner ni reutilizar un camino obsoleto. No sustituye el alcance global.


## Incremento118: una ruta imposible conserva el worker (2026-12-09)

La Scene existente trata ErrNoRoute, ErrSearchLimit y el rechazo de separación
estática del plan como una espera sin movimiento. Borra primero la ruta anterior,
no cambia la vida/objetivo World ni emite acciones, y mantiene fatales los errores
de fuente, modelo, configuración y contrato. El estado acotado por NPC conserva
la vida completa del destino y las entradas geométricas; sólo un cambio real en
ellas permite repetir la consulta. Nuevas revisiones H4 o HP, por sí solas, no
provocan consultas ni avisos repetidos. Retirada/reset/cierre eliminan ese estado;
una referencia vacía de slot no debe borrar el controlador de otro NPC.

La aplicación original probó un primer Character canónico ante el link dirigido
sin ruta:96 observaciones NPC, revisión132→198, un aviso y cero acciones/lecturas
Aim, pose/HP intactos y EOF/SQL reales. Sin reiniciar el worker ni recrear el NPC,
el segundo Character completó positivo137, rodeo, daño World/Game, EOF y retorno
(38,646s). El cierre dejó0 births/live/pending/sesiones, worker0 y listeners
cerrados, sin errores de limpieza. Go325+vet/409 inputs pasan; las62 regresiones
geométricas117 se reutilizan con fuentes sin cambios. La regresión CS del mismo
ELF se registra en la validación del incremento.

Esto acepta el comportamiento de bloqueo y recuperación de la cohorte existente,
no física global, AI completa, login ni ahorro funcional equivalente de RAM.
Las mediciones Linux de esta ejecución siguen separando worker, aplicación y
MySQL; no son compromiso privado Windows ni una comparación funcional nativa.
Las20 tareas y el objetivo completo permanecen activos, con un principal y como
máximo un auxiliar puntual justificado, sin operar Zones de jugadores.
Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-118/validation-author.v1.json`.


## Incremento119: dos owners reales comparten Main0 y worker (2026-12-09)

El host valida1..32 planes Main0 distintos antes de abrir recursos. Comparte
un proceso Go, listeners, directorio, registro y hooks; cada Zone conserva
owner/ticket, nacimientos y captura propios. Program valida todos los planes
y pide el slot inicial de cada owner antes de abrir Game. `ZoneHosts`/`ForZone`
exponen los controladores; Start/Stop/Dispose pertenecen únicamente al host raíz.
El cierre cancela y une las operaciones de todos antes de desprender los recursos
compartidos. Los eventos de nacimientos se enrutan por clave de owner antes del
slot local: dos slots0 no son la misma población. Duplicar un scope, cambiar su
runtime, vaciar spawns o superar el límite rechaza el conjunto antes del arranque.

Go conserva la Scene por defecto y admite una fuente Scene explícita por
assignment. Prepara todos los grupos antes de publicar entornos o conectar peers;
no intercambia geometría/workspace entre owners. Los catálogos de movimiento de
la misma fuente exacta se comparten desde Content, sin copiar filas por Scene.
Las pruebas de preparación comprueban aislamiento de metas, fuentes inválidas,
publicación atómica y compartición del catálogo; pasan326 comprobaciones y vet.

La aplicación original aceptó owners179/142 en un único Main0 y worker
(run-20261209T095427691463Z).179 mantiene bloqueo NoRoute, positivo137,
persecución, daño World/Game, EOF y retorno.142 aporta NPC y Character originales,
867 observaciones H4 durante la coexistencia, HP/pose intactos ante el ataque de
la otra Zone y EOF/SQL independientes. Ambos owners acaban con0 births/live/
pending/sesiones, capturas completadas sin timeout, worker0 y hooks restaurados.

**Límite de esta aceptación:**142 todavía no ejecuta Scene/AI ni concede
separación física. Su candidato terrestre usa nav056_058/terreno014_014 y se
remuestrea con GetHeight/GetZoneId originales al crear actores. El decoder
existente interpreta1757 placements completos; falta admitir modelos/frames y
agua/caminos para el gate estático. No confundir el censo antiguo incompleto con
una barrera del parser actual, ni convertir esa falta en Clear. Esta entrega
cierra composición/identidad/lifecycle, no la comparación funcional de RAM entre
dos Zones. ZG-008 y el objetivo completo siguen abiertos. La regresión vigente
se identifica en la validación del incremento.
Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-119/validation-author.v1.json`.


Regresión119: el App original de un owner con movimiento CS y el laboratorio
con controles de SHA inválido, cancelación del Hello H6 real, leases/Stop y
1310 comprobaciones terminaron correctamente; frontend privado11639 también.
El agregado original quedó rojo sólo por atribuir al App el PID del laboratorio
posterior. Se conserva ese fallo y las muestras crudas. El clasificador ahora
separa ventanas fuera del timeline terminal, conserva sus costes aparte y sigue
rechazando un proceso/worker ajeno dentro del App. Cinco pruebas Linux y el
reprocesado de ambos corpus pasan, sin repetir aplicación ni alterar evidencia.
Esto corrige atribución, no demuestra ahorro RAM ni equivalencia funcional.

## Incremento120: fuentes y poses físicas de la segunda Zone (2026-12-09)

Se resolvieron las162 identidades de modelos de014_014 contra el índice original,
conservando sus nombres archivados. Una contiene un espacio final: la regla de
apertura original permite localizar el archivo correcto sin inventar ausencia
física ni alterar la identidad. El resolver versionado verifica SHA/estabilidad,
conserva alias y pasa seis pruebas Linux. El contrato nativo queda en
[native-statobj-physical-getters.v1.md](native-statobj-physical-getters.v1.md).

Los lectores y la aritmética RNE existentes producen límites finitos para los
883 brushes y703 referencias de vegetación:2858 partes, sin modelos desconocidos
en ese subconjunto. Las29 poses alineadas usan116 muestras de altura originales;
cuatro consultas requieren el terreno014_015 vecino, extraído de forma selectiva
(396472B). La comprobación analítica del segmento candidato no encuentra solapes
con esas partes, pero no es una ruta Go ni movimiento World demostrado.

**El gate completo sigue cerrado:** faltan los cuatro volúmenes de agua y cuatro
caminos, cuya mera decodificación no prueba su alcance físico. No se habilita
Scene/AI142 ni se declara ahorro RAM. Go y C# no cambian en120; se contrastan sus
409 y6 inputs respectivamente para reutilizar la regresión119. El siguiente paso
es cerrar ese soporte/canal original y admitirlo en el consumidor actual antes
de probar ambas Scenes reales. Se conservan las20 tareas, un principal y como
máximo un auxiliar puntual justificado, CI deshabilitada y Zones de jugadores
sin operar. Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-120/validation-author.v1.json`.

## Incremento121: dos escenas originales activas en un worker (2026-12-09)

Main0/Program/GameService ejecutaron simultáneamente las Scenes179 y142 con
un único worker Go. Cada NPC8172 detectó y persiguió a su Character canónico,
aplicó Basic2 mediante World/Game original (HP388→0), limpió su Player mediante
EOF/SQL y regresó con la misma vida a menos de2m:1,9797m/1,9296m. Los reportes
World conservan los pares caster/target de cada owner mientras ambas sesiones
coexisten. No hay asignaciones de pose/HP/target ni ejecución DLL desde el probe.
179 también conserva el control NoRoute y el recorrido con obstáculo137.

La fuente142 enumera1757 filas y2858 partes físicas; incluye explícitamente
las referencias9/11/13. El cierre del agua se basa en clase física5 y filtro
AI10107, no en su bbox o distancia. Se limita al perfil inicial propio de archivo
compilado y rechaza máscaras distintas. Se conservan registros, identidades y
provenance. Contrato: [compiled-water-road-references.v1.md](compiled-water-road-references.v1.md).
El lector sin canal devuelve Unknown para esa fuente; el planificador real
admite ida/vuelta sobre nav194 y verifica los segmentos WORLD redondeados.

Go329+vet y cuatro pruebas Linux del compilador pasan. El primer App falló porque
el diagnóstico Describe exigía179 para el NPC142; se preserva esa evidencia.
Ahora recibe la zona declarada por el ticket y mantiene la comprobación de
identidad. El App posterior pasa en178,897s, ambos owners terminan con0 births/
live/pending y capturas unidas sin timeout; worker0, listeners cerrados y World
Main0 dispuesto/desindexado, sin errores de limpieza. Código Game/World de
producción sin cambios C#; se modifican los probes existentes, no otro harness.

Esto acepta dos recorridos de la cohorte con fuentes originales, no NativeWorld,
AI completa, flotación ni ahorro funcional de RAM. La medición Linux conservada
separa worker, aplicación C# y MySQL; aún falta comparar1/2 escenas con repetición
y baseline equivalente. ZG-008 y las20 tareas siguen activos. Sólo trabaja el
principal; auxiliares anteriores inactivos, CI deshabilitada y Zones de jugadores
sin operar. Evidencia: `artifacts/zonego/world-capture-schedule-probe/run-20261209T110902751385Z/proof.json`
y la validación de autor del incremento121.

## Incremento122: coste repetido de una y dos escenas funcionales (2026-12-09)

Se completaron tres ejecuciones originales por configuración, con el mismo ELF
Go121 y fuentes C# compiladas iguales. Se reutiliza two1 de121, verificando esos
inputs, y se ejecutan en serie one1/two2/one2/two3/one3: cinco nuevas aplicaciones,
no clones de una sola medición. Todos los recorridos, daño World/Game, EOF/SQL,
retorno y cierre pasan; cada ejecución conserva sus métricas e identidades.
Los16 inputs privados compartidos, compact552178688B, paquete y SQL coinciden.

La ventana activa comparable empieza con todos los Characters configurados
admitidos y termina en el primer EOF original. Se aceptan sólo ventanas Linux
completas con la incertidumbre de1s del reloj impreso; CPU exige además la muestra
previa de la misma identidad dentro de esa ventana. Idle anterior/posterior se
conserva por separado. No se mezcla compilación/arranque con actividad ni se
suman RSS como si fueran memoria física única. El total PSS se calcula desde
la misma secuencia del observador, con lecturas seriales, no instantánea atómica.

Mediana de las tres medianas por ejecución; entre paréntesis, su rango. PSS Linux
en MiB, incluidas capturas, diagnósticos y servicios originales:

| Proceso | Una escena | Dos escenas |
|---|---:|---:|
| Worker Go | 47.729 (45.730–47.762) | 52.484 (52.422–52.512) |
| Aplicación C# compartida | 2175.759 (2113.677–2189.208) | 2178.479 (1943.488–2218.334) |
| MySQL aislado | 173.806 (170.865–206.258) | 175.178 (172.167–207.693) |
| Suma PSS de los tres, misma secuencia | 2394.339 (2367.712–2410.491) | 2406.142 (2203.699–2442.941) |

El worker añade aproximadamente4,756MiB de PSS en esta cohorte; su RSS mediano
es47,732→52,488MiB. La aplicación C# presenta dispersión grande y rangos
solapados; no se atribuye su variación a una mejora o a una regresión por Zone.
CPU propio ponderado del worker:1,362%→1,839% de **un núcleo**, no del host.
Estas escenas usan geometrías/recorridos distintos; no se infiere coste uniforme
por mapa, capacidad de jugadores ni memoria del mundo completo.

[AnalyzeAa10ZoneGoFunctionalCost.py](../../Scripts/AnalyzeAa10ZoneGoFunctionalCost.py)
reprocesa sólo evidencia existente, valida ejecuciones únicas/owners reales,
fuentes y ventanas, e informa dispersión. Host y Docker Linux/Python producen el
mismo resultado semántico (excluida la fecha de creación); los subconjuntos se
reconcilian con los rangos del clasificador ya publicado. No se cambia el worker,
Game/World, timers ni la captura para esta comparación.

**ZG-008 sigue pendiente:** no hay baseline nativo funcional equivalente,
compromiso privado Windows ni perfiles internos de heap/CPU Go. El dato antiguo
Native179 de511 unidades no es comparable con un NPC por escena. Se mantienen
las estimaciones administradas C# sin forzar GC y los costes de cgroups propios;
no incluyen todo el host/daemon. No se acredita50% de ahorro ni se extrapolan
estos resultados a todas las Zones. El siguiente bloqueo medido es obtener heap
vivo/reservado y perfiles CPU del worker en el mismo recorrido, y cerrar luego
la equivalencia del perfil nativo. Las20 tareas/globalgoal continúan activos.
Evidencia: `artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-122/comparison-window-results.v1.json`.

## Incremento 123 — atribución real de heap y CPU del worker (2026-12-09)

Se añadió un diagnóstico **opcional y local** al mismo `zoneworker`, activado
únicamente por `AAEMU_ZONEGO_PROFILE_DIR` junto con `--lab-runtime-config`.
El directorio debe ser absoluto, nuevo y tener un padre escribible. Produce
`memory.jsonl` cada segundo, `cpu.pb.gz` durante la vida del worker y
`heap.pb.gz` al finalizar; no abre puertos, no fuerza GC y no cambia las tasas
de muestreo. Sin la variable no inicia el diagnóstico. Los errores de cierre
se reflejan en la salida del proceso, incluso tras un fallo al arrancar.
`--go-runtime-diagnostics` lo activa en el runner existente exclusivamente para
una ejecución real y nueva de la aplicación original.

Se completaron las dos aplicaciones originales, con una y dos escenas,
respectivamente: `run-20261209T115854348084Z` y
`run-20261209T120448354763Z`. Mismo ELF
`965e51dca556ab0a8a5e0ca0bce656c8b23dd3ab682372f8c1537c891bf3ef05`,
catálogos y fuentes geométricas aceptadas. Se conservaron adquisición, ruta,
daño World/Game, retorno, EOF, persistencia y limpieza; los dos workers
terminaron con código 0. Se retuvieron 60 y 56 muestras, respectivamente.
Son ejecuciones de atribución con perfilador; no sustituyen las tres
repeticiones por configuración sin diagnóstico del incremento 122.

Medianas de las muestras durante la ventana ya definida de todos los jugadores
admitidos hasta el primer EOF, en MiB:

| Medida Go | Una escena | Dos escenas |
| --- | ---: | ---: |
| `HeapAlloc` | 39,624 | 35,288 |
| `HeapSys` | 43,344 | 51,375 |
| `HeapInuse` | 40,898 | 36,789 |
| `HeapReleased` | 3,352 | 4,875 |
| `Sys` | 48,772 | 57,166 |
| `NumGC` durante esa ventana | 1 | 2 |

`HeapAlloc` incluye objetos todavía no recogidos. `HeapSys` es reserva del heap
del runtime y `Sys` no es el RSS del proceso ni el compromiso privado de Windows.
El distinto ciclo de GC impide interpretar la menor cifra `HeapAlloc` de dos
escenas como un ahorro. Las lecturas Go y Linux no son una instantánea atómica.

`go tool pprof` atribuyó **22.577.152 bytes (21,531 MiB)** a
`asset.Read` mediante `catalog.Load` en ambos perfiles de heap. El código carga
ese catálogo inmutable una sola vez antes de crear las asignaciones de zonas,
y sus columnas comparten los mismos bytes. Es un coste común del worker, no
una copia por escena. El perfil también incluye memoria del propio perfilador.
El heap muestreado depende del GC y puede omitir asignaciones recientes;
no equivale al heap instantáneo, conforme a
[pprof de Go 1.27.4](https://pkg.go.dev/runtime/pprof@go1.27.4#hdr-Heap_profile)
y [MemProfile](https://pkg.go.dev/runtime@go1.27.4#MemProfile).

CPU: perfiles completos del worker de 58,74 y 54,91 segundos, con sólo
390 y 210 ms de muestras, respectivamente. Aparecen planificación, comprobación
de geometría y scheduler, pero este tamaño de muestra y los recorridos distintos
no permiten comparar rendimiento ni decidir una optimización fina de CPU.
No se restó el coste del diagnóstico ni se retocaron tiempos de juego.

El analizador existente incorpora `--runtime-profile-run` y `--profile-output`.
La salida fue idéntica byte por byte en Python del host y Linux
(SHA-256 `8bf6bc5abf6dfcfdb6deeba73b544ec9207ca7186085227423a7427a2b52d6fb`);
las seis salidas por ejecución del 122 permanecieron iguales al releerlas.
Se aprobaron 332 pruebas Go focales, vet, la suite del módulo en el build Docker,
el transporte sin diagnóstico y la finalización de perfiles tras fallo de
arranque en la imagen scratch con usuario `65532:65532`.

La imagen local `aaemu10-zonego:increment123` incorpora el diagnóstico apagado
por defecto. No se operaron zonas de jugadores. La evidencia privada está en
`artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-123`.

**Puerta pendiente:** equivalencia funcional y de población con el baseline
Native de 511 unidades antes de aceptar el ahorro objetivo. Reutilizar ese
baseline y examinar su cohorte/carga efectiva; no extrapolar estas escenas,
eliminar entidades, forzar GC o introducir otro laboratorio para aparentar
el ahorro. ZG-008 sigue pendiente y se mantienen las veinte tareas globales.

## Incremento 124 — población equivalente y aritmética de roaming (2026-12-09)

Se verificó el contador del baseline en su commit original
`59fa0ea75eeadf93057b1e919f553841af3d444c`: las 511 unidades del API son
`ZoneConnection.Units.Count` en World. No son un censo completo de objetos
del motor ni un número enviado en el cuerpo del heartbeat. Las capturas de
memoria inspeccionadas no incluyen el roster completo para cotejar identidades.

Se reutilizó la prueba anterior `scheduled-clock-proof-latest.json`, sin
relanzar servicios: Go solicitó 559 nacimientos, World creó 511 y rechazó 48;
se retiraron los 511 sin huérfanos. Esto ya cubría población/horarios, no AI,
movimiento o colisión. Por tanto, el bloqueo no consiste en recrear un contador.
El plan inicial original tiene 527 actores, 146 plantillas y 47 modelos:

| Familia de AI | Actores iniciales |
| --- | ---: |
| roaming (13) | 231 |
| hold_position (15) | 157 |
| big_monster_roaming (20) | 70 |
| wild_boar_roaming (24) | 44 |
| big_monster_hold_position (19) | 8 |
| flytrap (18) | 7 |
| almighty_npc (27) | 5 |
| dummy (25) | 5 |

Estas son cuentas del plan inicial, no el roster de las 511 unidades nativas.
La escena funcional actual admite sólo 8172/AI27 y hasta128 slots; no se amplió
esa admisión sin contratos. Se extrajeron por lectura dispersa 26 scripts Lua/
Bin64, 94.910 bytes en total, con MD5 por entrada y estabilidad del paquete.
Se reutilizó el lector estático Lua51 para comprobar las instrucciones de
normalización y desplazamiento de `x2ai.alb`; el tag254 se conserva como
estructura int64 de esos archivos, sin afirmar una implementación completa de
la VM ni ejecutar scripts o DLL.

Se incorporaron a `entity/roaming_source_lab.go` la normalización original
(min1/max6 por defecto, clamp del mínimo antes del máximo) y el desplazamiento
por eje `(draw-0.5)*(max-min)`, restando min si es negativo y sumándolo en otro
caso. Con min1/max6 resulta -3,5 para draw0, +1 para draw0,5 y +3,5 para draw1.
No es una muestra circular ni un radio uniforme hasta6. X/Y requerirán llamadas
separadas. Se preservó el orden de redondeo de las operaciones y el salto
estricto en el punto medio; el generador aleatorio y sus extremos no se dan por
reconstruidos. Números desconocidos/no finitos se rechazan.

Fuentes exactas: `game/scripts/ai/logic/x2ai.lua`, SHA-256
`8397a54fd767a682e55468e2da660c08e62433839b073ab62ef30ebf30d0c61e`,
y Bin64 `x2ai.alb`, SHA-256
`2eed7bd4932787afc86712a619a47b2154fc2e37fbf7c90ab9f160f1150fe908`.
Validación: 335 pruebas Go focales, vet y suite del módulo en el build Docker;
413 entradas de fuente idénticas entre prueba e imagen. No se repitieron los
recorridos reales del123: sus411 fuentes no cambiaron y estas dos funciones
nuevas aún no tienen un consumidor en el runtime. Imagen local
`aaemu10-zonego:increment124`; no se operaron zonas de jugadores.

**Pendiente concreto:** conectar el roaming original al propietario autoritativo,
resolviendo sus goals/temporizadores y las consultas de terreno/agua/formación.
El candidato humano3497 comparte modelo10 y skill2, pero usa `use_range_mod=true`,
aún rechazado por la percepción actual: cerrar su consumer de fórmula5 antes
de admitirlo, sin copiar la política8172. Conservar adquisición, combate,
retorno e identidad del guardia ya aceptado. No se acepta todavía equivalencia
Native, ahorro funcional de RAM ni el objetivo global. Evidencia privada:
`artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-124`.

## Incremento 125 — fórmula de percepción por niveles (2026-12-09)

Se cerró el cálculo original de `use_range_mod=true`:
`clamp(1 + (npc_level - pc_level) * 0.03, 0.5, 1) * range`.
La fila5 de `formulas` y el enum correspondiente coinciden con el consumer
de la Zone r575 x64 SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`.

El wrapper RVA`0xb1b950` lee bytes de nivel **sin signo**, los proyecta a f32
y usa el NPC en contexto+0x48 y el objetivo en+0x4c; range está en+0x50.
La fórmula5 de RVA`0xd3b840`, bloque`0xd3b9b6`, ejecuta SUBSS, MULSS con
bits`3cf5c28f`, ADDSS1, clamp0,5..1 y MULSSrange. Devuelve el resultado f32
promovido a f64; la conversión de vuelta del wrapper conserva ese valor.
La tabla global es un dispatch de operadores de expresiones, no una tabla
indexada por ID de fórmula. Se comprobaron también suma, resta y producto f32
de ese evaluador. No se sustituyó por una evaluación global en double.

La bandera se trazó desde el ordinal97/`use_range_mod` del SELECT original,
a través del temporal NPC y la copia del registro, hasta descriptor+0x295/bit3
que lee el wrapper. Se verificaron los bytes contra el PE. Los exports Ghidra
duplicados fueron idénticos y el índice original permaneció sin modificaciones;
no se importó otro índice ni se ejecutó ninguna DLL.

Se incorporaron `OriginalNPCPerceptionRangeModLab` y la consulta de parámetros
`ScenePerceptionForLevelsLab` para niveles suministrados explícitamente. El
rango base y FOV no cambian; la corrección depende de cada objetivo para los
rangos de ataque y visión del servidor. Estas funciones no acreditan frescura,
permisos de target ni equivalencia del adaptador de rango de percepción AI.
La API del runtime actual sigue rechazando la rama si faltan niveles.
El helper numérico conserva ceros con signo, subnormales y rangos negativos
finitos; los gates de escena positivos continúan separados.

Validación: 138 vectores independientes de Fraction/IEEE754 binary32 RNE,
incluyendo límites, niveles mayores de127, clamp y subnormales; 338 pruebas Go
focales sin skips, vet y suite del módulo en Docker. Se contrastaron parámetros
originales del3497/modelo10 y la invariancia del8172 con la bandera apagada.
La aplicación original con las dos escenas pasó en
`run-20261209T124419932486Z`: adquisición, persecución, daño World/Game,
retorno, EOF y limpieza independientes. Se reutilizó tras corregir únicamente
el locator de documentación/test: el ELF completo siguió idéntico, SHA-256
`924ff065f76d49d20ee51a63e8ea8e7687372604ed993766229f69aa3507b76e`.

Imagen local `aaemu10-zonego:increment125`, usuario65532:65532, con las416
entradas de fuente iguales a las probadas. No se operaron zonas de jugadores.

**Bloqueo vigente:** H4 no lleva niveles actuales; el NPC los decodifica en el
snapshot inicial y la presencia Go no los conserva. Los niveles iniciales
tampoco cubren una subida de nivel durante la misma vida. Antes de activar
roaming3497, enlazar los operandos actuales al mismo par de vidas/revisiones y
verificar su mapeo original; rechazar un dato ausente o antiguo sin asumir cero.
Conservar los bytes/perfiles ya aceptados, el guardia8172 y su limpieza.
Después continuar goals, temporizadores y consultas espaciales de roaming.
No se acepta aún AI13 integrada, equivalencia Native, ahorro funcional ni el
objetivo global. Evidencia privada:
`artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-125`.

## Incremento 126 — niveles actuales del par de vidas (2026-12-09)

World y Go intercambian ahora los niveles principales actuales del NPC y del
jugador por la conexión privada SceneV6 existente. La consulta opcional usa
0x7f0e/0x7f0f y conserva los mensajes, perfiles, Hello y cuerpos anteriores.
Cada respuesta se liga al ticket completo, ambas vidas, revisiones H4,
digest ordenado y secuencia de su consulta. Sólo admite una consulta pendiente
por propietario, con el plazo y cierre existentes. No crea objetivos ni ataques.

Se confirmó el origen en la Zone r575 x64 identificada en el incremento125:
RVA0x3932e0 lee level en UnitState+0x4f4; RVA0xd1c900 lo copia a
UnitData+0x40 y RVA0xd1c2b0 realiza la copia inversa. Heir y overrides son
campos distintos. Son exports duplicados y verificados contra el PE; índice
y helper intactos, sin ejecutar DLL. World aporta Unit.Level, dentro del
dominio0..127 de su serializer checked sbyte. Cero presente se distingue de
dato ausente; no se reutiliza el nivel del nacimiento.

La aplicación real, una sola Main0/GameService y un worker con propietarios
179/142, pasó en run-20261209T131950988558Z. Después del daño original,
AddExp(401,false) aplicó la configuración vigente y subió ambos personajes de
1 a10, rellenando sus puntos por el productor original. Go recibió10 sobre
las mismas vidas y rechazó el par anterior sin devolver operandos. No se
asignaron Level, HP ni H4 desde la herramienta. Ambas escenas conservaron
persecución, daño World/Game, retorno1,9793/1,9296m, EOF y persistencia SQL.
Los propietarios terminaron sin births/live/pending, capturas unidas sin
timeouts y worker con salida0. Las12 unidades originales restantes de World
no se confunden con vidas propias pendientes de limpiar.

Pasaron345 pruebas Go focales, vet, la suite del módulo, el golden Python/C#/Go
y el transporte TCP real con controles de fragmentación, repetición, timeout,
desvinculación y perfil incorrecto. Imagen local aaemu10-zonego:increment126,
usuario65532:65532, con las421 entradas Go iguales a las probadas; sin zonas
de jugadores. Se corrigió sólo el informe posterior del runner para registrar
el frontend ejecutado y agregar los controles, y se limitó stdout: la evidencia
de ejecución original se conserva, sin repetir la aplicación ni cambiar ELF.

**Siguiente bloqueo:** consumir estos niveles en roaming3497/AI13 y revalidarlos
dentro de la misma mutación World que seleccione el objetivo. H4 no cambia
necesariamente ante un cambio exclusivo de nivel; ni una lectura ni una
validación async son una reserva de frescura. Continúan pendientes los goals,
tiempos y consultas espaciales originales de roaming. No se acepta AI13
integrada, paridad Native, ahorro funcional de RAM ni el objetivo global.
Evidencia privada: artifacts/zonego/npc-minimal-integrated-scene/
detection-consumer-frontier/ai-skill-lists-126.

## Incremento 128 — filtro físico original y rutas de roaming3497 (2026-12-09)

Se cerró el bloqueo encontrado en127 en la posición original del singleton
27103/3394, NPC3497: WORLD15151.012,14862.69,151.477, nav059_058.
La ruta nav era válida; la selección conservadora de estáticos incluía una
pieza auxiliar del árbol sub_tree_fir02.cgf que las consultas originales no
seleccionan. Se verificó el CGF completo contra su MD5 de paquete y los spans
existentes, y los consumidores CVegetation30103dc0, CStatObj300442f0,
AddGeometry35055ff0 y PWI/RWI contra los PE identificados. No se ejecutó DLL.

El perfil explícito v3 califica exclusivamente la pieza69/Node71/Mesh70/slot1
del CGF con SHA256e7fa5bc9132dce208719b83751b945ec9cc930c582328c9f23766af119375f14.
Las alternativas originales de flags, después del almacenamiento de
AddGeometry, no satisfacen PWI(all0,any3) ni RWI(all2,anyfdff). Se conservan
los1.757 registros y las2.858 piezas con sus bindings y bounds;45 instancias
reciben la calificación de consulta. No se deduce NoGeometry del nombre ni
se elimina geometría. El perfil no acepta la esfera de suelo(any2000f),
callbacks, overrides de materiales ni flags modificados en vivo. Legacy y
v2 mantienen su comportamiento; bindings, hash, perfil o flags desconocidos
se rechazan.

Se incorporan también los helpers originales desarrollados en127: referencia
XY independiente alrededor del idle, ajuste de terreno con ambas condiciones
estrictas, rama y tiempos de Create_roaming y consumidor nativo de timeout.
Los cálculos conservan las etapas f32, el inicio y las comparaciones originales;
reciben sorteos explícitos. El generador/semilla/stream RNG nativo no está
reconstruido y no se afirma replay. Las tres referencias de prueba del3497
pasan ahora desde su posición original, con separación de estáticos en ambos
sentidos de cada segmento. Esto prueba rutas, no un actor3497 activo.

Pasaron352 pruebas Go focales, vet, suite del módulo y los controles de
protocolo/transporte incluidos; seis pruebas del compilador Python. La imagen
aaemu10-zonego:increment128 es no root65532:65532 y contiene las428 entradas Go
probadas. La aplicación original pasó en run-20261209T141756719123Z: una
Main0/GameService, un worker y propietarios179/142; la segunda escena consumió
el perfil v3. Ambos guardias8172 mantuvieron adquisición, persecución, daño
World/Game, retorno, EOF y guardado SQL. Al cerrar: births/live/pending0,
capturas unidas sin timeouts, worker exit0 y12 unidades originales restantes
conservadas en World. Sin servicios de jugadores. Los controles de nivel del126
siguen siendo evidencia previa; no se repitió AddExp en este recorrido.

**Siguiente bloqueo:** integrar referencia, goals y tiempos de roaming3497 en
el bucle por vida existente, usando sus coordenadas y geometría originales.
AI13 no agresiva sigue desactivada; no reutilizar la política agresiva del
8172. La selección reactiva debe conservar autoridad World y revalidar niveles
en la mutación, sin tratar una lectura como reserva. No se acepta paridad
Native, ahorro funcional de RAM ni el objetivo global. Evidencia privada:
artifacts/zonego/npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-128.

## Incremento 129 — productores de sorteos del roaming (2026-12-09)

Se cerró un requisito pendiente para conectar los goals originales del3497:
los sorteos Lua de destino/rama y los sorteos de timeout no usan el mismo
productor. La tabla original de cryscriptsystem apunta math.random a3555c2e0;
la llamada sin argumentos usa MSVCR100 rand, aplica resto32767 y multiplica
por el recíproco f64 original. Su resultado es menor que1; rand32767 se vuelve
cero. El CRT actualiza su palabra con214013 y2531011, conservando wrap uint32.

En cambio, AI timeout310d6b58 importa CryCompatibleRandom de xlcommon. Los
exports3301a940/3301ac20/3301adf0/3301aed0 cierran semilla, twist MT19937 en
sitio, tempering y recorte15bits, compartiendo la secuencia Cry. El estado
nativo se obtiene por TLS; su creación usa los32bits inferiores de time64.
La implementación Go exige semillas explícitas y conserva dos estados distintos;
no afirma reproducir el reloj, TLS o el orden de otros consumidores del proceso
original. No reinicia los estados al crear cada goal ni cada vida. El orden
portado es X,Y,rama Lua y después ambos sorteos Cry al construir los timeouts.
La falta de cualquiera de los productores rechaza el ciclo sin consumir el otro.

Se verificaron las instrucciones seleccionadas contra los PE originales, la
tabla Lua y sus bytes de datos, sin ejecutar DLL ni crear índices. Los vectores
MT se obtuvieron con el kernel independiente de CPython en el contenedor
Python fijado, inicializado con el estado de semilla original; cubren cruces
de dos twists y semillas con bit alto. También se comprueban bytes f64 Lua,
separación de streams, orden de consumo y el límite32767.

Pasaron355 pruebas Go focales, vet y la suite del módulo en Linux/Docker.
La imagen aaemu10-zonego:increment129 conserva usuario65532:65532 y las431
entradas Go probadas. Sólo se añaden estos productores y sus pruebas; el bucle
de NPC y World no cambian. Se reutiliza la ejecución real de ambas escenas del
incremento128; no se presenta como un nuevo recorrido ni como roaming activo.

**Siguiente acción:** enlazar estos estados al propietario existente y los goals
al controlador por vida, con navegación específica del spawn27103/3394 en su
celda original. Revalidar la entrada idle del3497 y conservar su no agresión;
la selección reactiva necesita autoridad World y frescura de niveles dentro de
la mutación. No se acepta aún AI13 integrada, replay Native, ahorro funcional
de RAM ni el objetivo global. Evidencia privada: artifacts/zonego/
npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-129.

## Incremento 130 — roaming3497 integrado por vida (2026-12-09)

El NPC original3497 del singleton27103/3394 ya camina en la aplicación real,
dentro del mismo propietario179 que el guardia8172. Conserva su ubicación
original, celda014014/nav059058 y perfil físico v3 del128. El propietario
selecciona la navegación por spawn; el estático de esa celda se comparte con
la escena142 cuando fuente y spec coinciden. Hay un workspace por entorno,
metadatos de goals por vida y dos estados RNG por propietario/entorno. No hay
otro actor store, simulación, ticker ni goroutine por NPC.

Se cerró el origen de la entrada idle: Native39265e50 crea explícitamente la
tabla idle y sólo añade NpSkills de condición1; el Basic de la descripción va
a combat.3497 no tiene esas filas ni parámetro personalizado0.39354860 vacía
el vector y confirma incluso una tabla vacía. El constructor31163974 instala
la interfaz en+900; sus virtuales180/188 son31043c8c/31043c94, correspondientes
a vector+d38 y ready+d34 del objeto principal. El reset311637b4 deja fase
índice−1;3116724c devuelve null. Así, useskill flags4 de roaming_Base, con
fallback Basic deshabilitado, termina por la hoja original3 sin inventar
una skill ni esperar el timeout de respuesta ausente. Son bytes PE verificados,
con índices RO reutilizados; no se ejecutó DLL. La hoja de fase no definida
en Ghidra se comprobó como CFG completo en bytes, sin modificar el índice.

El compilador AI existente ofrece un perfil explícito de idle3497 a partir de
full87531, sin reinterpretar el perfil AI27. La admisión Go exige el artefacto
tipado completo con hash ec96f6a9de823b866b734c980ef410f0299b2e7ad53d3ad019956ea0b0d0b581,
el descriptor solo original y semillas explícitas. Reutiliza los productores
del129, referencia y timeouts originales: espera inicial, approach no bloqueante,
espera de movimiento y nuevo ciclo. Planifica desde H4 actual tras la espera;
las propuestas usan el mismo camino de movimiento que chase/return y separación
estática de cada segmento cuantizado. Una parada rechazada se reintenta; sólo
avanza con ACK válido y H4 posterior a todo lo consumido al recibirlo. Retirar,
reutilizar un ID o cerrar elimina el controlador y sus rutas, sin reiniciar los
streams del propietario por cada vida.

El perfil no adquiere jugadores por proximidad. La política World de adquisición
Direct+1 queda limitada al8172; no autoriza al3497. Ante una relación o combate
real, este perfil idle se detiene y suspende: falta integrar su selección y
combate reactivos. No borra relaciones Game ni les añade agresión sintética.

La aplicación pasó en run-20261209T153645596632Z: una Main0/GameService y un
worker con propietarios179/142. Durante18s, el3497 produjo47 posiciones World
distintas y79 recibos Move Applied, sobre tres ciclos de la misma vida. El
jugador canónico llegó a0,8474m sin target, agresión, Basic ni daño; su HP388
se conservó. Su EOF/SQL y la retirada explícita del NPC se unieron dejando
al guardia y el worker activos. Después pasaron ambos recorridos originales
8172: persecución, daño World/Game, retorno1,9793/1,9297m y EOF/SQL. Las cuatro
sesiones terminaron correctamente. Al cerrar: births/live/pending0, capturas
unidas sin timeouts, worker exit0 y12 unidades World originales conservadas.

Se mantuvieron los intentos fallidos. El observador antiguo de ruta imposible
prohibía acciones de todos los NPC del propietario; ahora exige cero acciones
y un solo estado de bloqueo de la vida exacta del guardia, conservando sus
aserciones de pose/HP/relaciones. Se corrigió además una suposición del observador
que exigía nivel8: la fila autoritativa y la fábrica real del3497 dan4. Los
samples registran el nivel World actual; el controlador y la admisión no habían
supuesto8. No se asignó Level, pose, HP, target ni skill desde la herramienta.

Pasaron362 tests Go focales, vet y la suite del módulo;12 tests del compilador
Python y compilación del dato original. Imagen aaemu10-zonego:increment130,
no root65532:65532, con437 entradas Go iguales a las probadas y al ELF ejecutado.
Sin servicios de jugadores. No se acredita todavía AI13 reactiva completa,
replay de TLS/semilla/reloj Native, física global, escala ni ahorro funcional
de RAM. El objetivo y las20 tareas globales continúan abiertos.

**Siguiente bloqueo:** conectar la reacción a agresión Game auténtica del3497
a la selección/combate y retorno existentes. Reutilizar el núcleo de target y
los hechos actuales; no dar Direct+1 ni trasladar la política agresiva8172.
Revalidar los operandos actuales necesarios dentro de la mutación World que
seleccione, sin convertir una lectura de nivel en reserva de frescura.
Reutilizar esta misma aplicación y la evidencia vigente.
Evidencia privada: artifacts/zonego/npc-minimal-integrated-scene/
detection-consumer-frontier/ai-skill-lists-130.


## Incremento 131 — respuesta del roaming3497 al ataque real (2026-12-09)

El NPC 3497 original (spawner 27103/tipo 3394) conserva su no agresión y ahora responde cuando el
jugador lo ataca por el TCP canónico: el daño original Game publica su única
relación, Go propone el target y World vuelve a validar ambas vidas y la fila
antes de aplicarlo. No añade Direct ni altera el crédito de daño. El mismo gate
de daño actual se exige durante el lease Basic original; no se adquiere un objetivo por
proximidad ni se usa la lectura de niveles como permiso de mutación.

El Lua original y las transiciones literales del ALB enlazan
roaming.OnAggroTargetChanged -> attack y attack.OnNoAggroTarget -> return_state.
Se reutilizan 39265e50 —base2 en combat, sin filas np_skills propias ni onCombat—,
el escritor 3931f790 de una sola fila y el callback 3933ba80 del último aggro vacío.
La política nueva es explícita: world-single-damage-roaming3497-lab-v1. Exige
una fila Damage positiva, Heal 0 y Direct 0; conserva identidad completa y rechaza
multifuente/mezclas. No implementa ni infiere ranking nativo desde componentes
signed World.

La referencia de retorno se toma de la pose World confirmada al adquirir,
como el handler roaming original. Al cerrar el encuentro se recupera idlePos
para el ciclo siguiente y se mantienen los streams por propietario. El Stop
de retorno del AI13 conserva el rumbo World actual: este constructor no guarda
idleDir. Persecución, ruta, geometría y Skill.Use siguen en los consumidores
existentes, sin otro actor store, ticker ni simulación.

La aplicación original pasó en run-20261209T162058812283Z, un Main0, un worker
y propietarios 179/142. En 18 s hubo 49 posiciones World, 86 Move aplicados y tres
ciclos, con el jugador a 1,031 m sin agresión. Después CS054/CS086 originales
produjeron Damage 18/Heal 0/Direct 0: NPC 436→418 y jugador 388→330. Hubo recibos
SetTarget/Basic aplicados, EOF real, retorno a la posición observada al atacar
(distancia World 0 m) y retirada exacta. El observador une también DrainAsync
antes de exigir Pending0: terminar un Work no significa terminar el FIFO.

A continuación pasaron los dos recorridos 8172/137–142, daño letal World/Game y
retorno; las cuatro sesiones conservaron EOF y Save/SQL originales
(HP 388/0/0/330). Ambos propietarios terminaron con vidas/pending 0, capturas
1116/1116 y 1358/1358, cero timeouts; worker exit 0 y 12 unidades World ajenas
conservadas. El registro completo tuvo 7312 eventos/17.528.365 B sin overrun.
Sólo este control combinado admite un observador de 32 MiB/32768 eventos; los
límites del worker productivo y los controles anteriores permanecen vigentes.
Los puertos privados de esta aplicación aislada usan 284xx.

Go 364 + vet/module sobre 440 inputs y la imagen scratch 65532:65532 pasaron.
Dossier detection-consumer-frontier/ai-skill-lists-131; quedan preservados los
intentos fallidos y sus causas, sin presentarlos como aceptación completa.

**Siguiente bloqueo:** completar el movimiento/tiempos de attack_Base
(strafe, run, useskill/backoff) sobre este mismo 3497 y una relación real, usando
los parámetros y consumers originales. Reutilizar esta escena y su evidencia,
sin otro harness. El ranking multifuente sigue fuera del perfil. No se acepta
todavía AI13 completa, paridad de scheduler/AI nativa, ahorro funcional de RAM
ni el objetivo global; se mantiene un principal y como máximo un auxiliar
puntual sólo ante un bloqueo independiente demostrado.


## Incremento 132 — retroceso de ataque integrado del 3497 (2026-12-09)

El mismo 3497 original reacciona a Damage auténtico y ejecuta ahora el candidato
terrestre de backoff de attack_Base después del recibo Basic de World/Game.
No se añade otro actor store, simulador, ticker ni harness. El objetivo, la HP,
la pose y las decisiones de aplicación siguen bajo los propietarios existentes.

Se enlazan attack.lua/ALB y X2AI con los consumers originales de los binarios
r575: AI a740d58c, server 8936ce89 y CryAction a676fb8c. PushGoal5
310f6574→310e8748→310eaf38 conserva flags 0x100800 y dirección por defecto8.
La rama 3115aaa4/0x15 usa la distancia geométrica 392127e0→3925af80:
mínimo entre centro y geometría cualificada, sin truncar solapamientos negativos.
Distancia >0,3 vuelve a Use; igualdad permite Backoff. La separación final exige
>0,5 y la duración exige estrictamente >0,5 s desde la admisión de la ruta,
con los redondeos f32 y microticks del original.

La referencia usa el objetivo actual, el doble del pass radius y NormalizeSafe
original; conserva también la salida previa cuando la separación 3D del ancla
supera la longitud corregida. Se probaron igualdad y el siguiente ULP f32.
Una ruta desconocida/bloqueada no se sustituye por una recta. Cada paso pasa
por el planner, la geometría estática, la cuantización y la validación World
existentes. El Stop necesita ACK aplicado y H4 posterior a todos los ya consumidos.
La retirada y el retorno descartan el estado por vida; una vida posterior no
hereda ese retroceso.

La aplicación original pasó en run-20261209T172358811804Z. El jugador usa el
mismo TCP canónico y un CS de aproximación real, sin asignar poses/HP/aggro
manualmente. World confirmó un desplazamiento de unos 0,537 m, terminación por
duración, Stop y captura nueva, EOF real y retorno. También pasaron ambas escenas
8172/137–142. Las cuatro sesiones conservaron EOF y Save/SQL originales
(HP 388/0/0/302); los dos propietarios cerraron Births/Live/Pending0,
capturas 986/986 y 1318/1318, cero timeouts, worker exit0 y 12 unidades ajenas
conservadas. El observador retuvo 6943 eventos sin overrun.

Go370 + vet/module y la imagen scratch 65532:65532 pasaron sobre los mismos
444 inputs. Imagen local aaemu10-zonego:increment132,
sha256:f8025b23754c6f8b6c1c73cdc4559986ed66f2742538e43e536f5d50cb1e1004.
Se preservaron los 59 archivos ajenos. Evidencia, contratos, intentos y congelaciones
en detection-consumer-frontier/ai-skill-lists-132; el primer intento detectó
una expectativa aritmética incorrecta del test, corregida antes de la aceptación.

**Siguiente bloqueo:** cerrar el consumer de movimiento strafe/run del mismo
attack_Base y sus tiempos de integración. La proyección actual es World sin
instancia nativa de personaje: no demuestra extrapolación de todos los tipos
de attention object, física/scheduler nativos completos ni ranking multifuente.
El descriptor strafe original conserva una frontera explícita de materialización
NULL; no se inventa un descriptor por defecto. No se acepta aún AI13 completa
ni ahorro funcional de RAM. Continúan las 20 tareas y el objetivo global,
con un principal y como máximo un auxiliar puntual para un bloqueo independiente.


## Incremento 133 — strafe y giro del 3497 en World (2026-12-09)

El mismo 3497 original separa ahora la dirección de su ruta de la orientación
del cuerpo cuando el candidato strafe lo permite. Se reutilizan el propietario,
las capturas, la ruta/geometría y el escritor SDK existentes. El perfil conserva
la proyección World de raíz/yaw; no acepta todavía posiciones AI/instancias de
personaje, suavizado angular, animación o física nativa completos.

El consumer original 3116b94c calcula strafe con comparaciones estrictas de
distancia 3D y CanTurn; 3116ccbc consume el resultado para cuerpo/mirada.
La rama implementada es la literal direct-distance 2/50/1 de attack_Base,
acotada al 3497 actual. La cadena Server39212f30→39258910 exige ausencia
de stun/sleep/psychokinesis/impossible_rotate; ActorUnitModel.virtual140
392a4970 añade ausencia de SkillController. El auxiliar puntual cerró loader,
copia, visitor, caché y sincronización contra bytes originales. Un controlador
presente que no esté Running sigue impidiendo girar.

World captura esos cuatro flags y presencia de controlador en el mismo snapshot
de efectos que ya utilizaba el movimiento. La extensión privada conserva los
144 bytes: bits 4 CanTurn y 8 TurnFactsKnown; Allowed sin Known es inválido.
Los valores anteriores siguen representables; un lector antiguo rechaza los
bits nuevos y necesita la pareja World/Go correspondiente. El protocolo público
del juego no cambia. Los hechos de giro no son un permiso remoto: World vuelve
a leerlos antes de aplicar una orientación distinta. El candidato preserva
la orientación actual si el giro está bloqueado.

El constructor 31171f8c prueba la tabla primaria 311eac50 y su getter298,
31169b4c. run 2 se normaliza a 1,4 y selecciona la columna 3; no multiplica la
velocidad física. Con distancia 0, 310d6e18 desactiva/limpia la rampa de proximidad.
Los datos originales del modelo10 dan run=sprint en sus nueve stances;
la stance Combat73 usada en la aplicación tiene ambos 5,4 m/s. Se conservó
la velocidad World vigente. La producción completa de la tabla de movimiento,
stance activa y curva de reducción al girar sigue abierta.

La aplicación original pasó en run-20261209T180632825156Z: World confirmó
unos 0,81 m de retroceso con orientación hacia el jugador (producto escalar 0,9993;
desplazamiento sobre el eje del cuerpo -0,798 m), Stop, EOF real y retorno.
También pasaron las dos escenas 8172. Las cuatro sesiones conservaron Save/SQL
y EOF originales (HP 388/0/0/332); propietarios Births/Live/Pending 0,
capturas 1133/1133 y 1334/1334, cero timeouts, worker exit 0 y 12 unidades ajenas.
El observador retuvo 7259 eventos sin overrun.

Go 374 + vet/module pasaron sobre 447 inputs. El control de elegibilidad existente
pasó 91 comprobaciones, incluida presencia Created del controlador antes de
Running y Root como condición distinta de CanTurn. La imagen scratch 65532:65532
aaemu10-zonego:increment133 y su transporte aislado pasaron:
sha256:950d6eec29a04779f820b9fd5643267f8dbe89b2ac333e27bf922c691681367c.
Los 59 archivos ajenos mantienen sus hashes. Dossier:
detection-consumer-frontier/ai-skill-lists-133.

**Siguiente bloqueo funcional:** contrastar la terminación bloqueante de useskill
y autoStick originales con el recibo World de aceptación; mantener este mismo
recorrido y reutilizar el cierre 95. Después, cerrar productor de parámetros
de movimiento/stance/curva y pose/rotación nativas que siguen fuera de la
proyección actual. Se conserva explícita la frontera de materialización NULL
del descriptor strafe y el ranking multifuente pendiente. No se acepta AI13
completa, ahorro funcional de RAM ni el objetivo global. Un principal; el único
auxiliar puntual entregó y quedó inactivo.

## Incremento 134 — terminación original de Basic2 contrastada

Se cierra la duda pendiente del incremento133 sin alterar el runtime aceptado.
La cadena exacta de tablas y callbacks distingue STARTED, FIRED y ENDED y filtra
tipo e instancia de habilidad en los objetivos que esperan esas notificaciones.
Sin embargo, CGame.virtual378→392a9620→39cecb70 reconoce los tipos originales
2/3/4: para Basic2, COPUseSkill310df568 envía la solicitud a World, hace Reset y
devuelve éxito directamente. No entra en los estados4/5 de espera ni demora.
No corresponde añadir una espera fija o exigir una notificación ENDED para
este NPC. El3497 original conserva base_skill_delay0, strafe verdadero y Basic2
sin casting/channel/plot, tanto en SQLite autoritativa como runtime.

La revisión del adaptador muestra que Applied ya espera la Completion de la
lease original, que une Use, ApplyAndEnd y limpieza de Stop fuera del FIFO.
Basic2 aplica inline en el perfil actual. No se cambian acciones, daños,
temporizadores, ACKs ni protocolo; se conserva la prueba integrada133, sin
repetir builds o escenarios idénticos. Las observaciones HP siguen siendo
evidencia de daño, no permiso para ejecutar ni puerta de terminación nativa.

Los ocho exports dirigidos se comprobaron contra bytes de los módulos AA10,
con índices existentes de sólo lectura y sin ejecutar las DLL. Dossier:
detection-consumer-frontier/ai-skill-lists-134/completion-source-contract.v1.json.
Se conservaron los59 archivos ajenos y no se operaron servicios de jugadores.

**Siguiente bloqueo acotado:** cerrar productor de la tabla de velocidades y
stance efectiva del mismo3497 para contrastar la velocidad propuesta durante
persecución/retroceso. Reutilizar el getter31169b4c y la aplicación133; no abrir
otro harness ni ampliar perfiles. La pose física/AI completa, otras habilidades,
ranking multifuente y equivalencia funcional de RAM continúan pendientes.
El objetivo global de20 tareas permanece activo; un principal y, sólo si
desbloquea de forma clara una parte independiente, un auxiliar puntual.


## Incremento 135 — velocidad contrastada y guarda de orientación al regresar

Se cerró el productor dirigido de AIMovementSpeeds/directionalScale en
Server392adc00 y su copia hacia Actor+640, reutilizando el getter31169b4c.
El npc.alb original (5000 bytes) se leyó sin ejecutar Lua: su tabla inicial
coincide con npc.lua, con Walk1,8 y Sprint5,4 en las seis stances declaradas.
No se afirma equivalencia completa tras las llamadas Create/merge ni de física
o animación. roaming_Base run0 selecciona urgencia0,4/Walk; attack_Base run2
selecciona1,4/Sprint. El valor run no multiplica velocidades.

La hipótesis inicial de exceso de velocidad en reposo quedó refutada por las
posiciones World anteriores y el getter Npc.BaseMoveSpeed: World ya alternaba
walk/run por IsInBattle. Se descartó el cálculo Go duplicado, sin publicarlo.
Se conservan su velocidad, multiplicador y límite de commit como única autoridad.
La metadata existente retiene ahora el run0 del ciclo; la prueba original
comprueba explícitamente1,8 en reposo y5,4 durante el mismo combate.

Una primera ejecución terminó con timeout de regreso tras EOF; sus datos
finales no bastan para atribuir una causa única. La revisión detectó una guarda
incorrecta: el encuentro seguía activo durante el retorno y attackMoveFacing
exigía atención aunque World ya había confirmado ClearTarget. Esa comprobación
de combate termina ahora tras el ACK de limpieza. Se conserva CanTurn actual y
la orientación de ruta, sin retener después un evento de ataque vacío. La
regresión exige el clear confirmado y mantiene bloqueado un ataque incompleto.

La segunda aplicación original pasó en run-20261209T190221843266Z: deambular
sin agresión, Damage por CS canónico, Basic original, strafe/retroceso, EOF,
Stop/regreso, retirada y drenaje; también las dos escenas8172 y las cuatro
sesiones originales con SQL. World confirmó81 pasos de reposo, máximo0,08734m;
propietarios Births/Live/Pending0, capturas1157/1157 y1425/1425 sin timeouts,
7651 eventos sin overrun y worker exit0. Se conservaron las12 unidades ajenas.

Go375 y vet/module, imagen scratch65532:65532 y transporte aislado pasaron.
Imagen aaemu10-zonego:increment135:
sha256:73d8ba2ed92ce7e49a182fe8663eb2b6ddcbfb57e1599353e152ac5e196db20e.
Dossier: detection-consumer-frontier/ai-skill-lists-135; fuentes y hashes
congelados v2, sin incluir los59 archivos ajenos.

**Límite y siguiente prueba:** el regreso integrado de esta ejecución acabó a
0,537m del ancla observada, dentro de la distancia de Stop. La guarda del
trayecto largo tiene regresión específica, pero falta demostrarla en la
aplicación original: extender el estímulo CS del mismo jugador sobre geometría
calificada para que el NPC deba trasladarse después de ClearTarget. No sustituir
el caso por un cambio manual de pose ni abrir otro harness. Continúan abiertos
la migración completa, la equivalencia funcional de RAM y los demás dominios.
Un principal; ningún auxiliar nuevo.


## Incremento 136 — regreso largo y capturas coherentes para las decisiones

La prueba extendida identificó un rechazo real: Move pedía revisión841 cuando
World ya confirmaba842. Se conserva la validación exacta. World confirma ahora
el H4 del lote acotado completo antes de publicar movilidad, incluido el jugador;
publicarlo después de la decisión provocaba también rechazos de SetTarget.
Go da al NPC de esa vida una oportunidad de decisión antes de devolver el eco
privado144. Si necesita Aim/Level, mantiene una única captura pendiente hasta
consumir esas respuestas bajo el mismo H4. La acción se escribe antes del eco,
sin esperar su resultado: así reserva su posición antes de la próxima captura,
sin bloquear la cola que debe ejecutarla. No hay otro almacén de actores,
timer por NPC ni cambio de reglas nativas. Se preservan revisión, digest, vida,
CC/controlador, CanTurn, postura, velocidad y cadencia World. Ambos extremos
privados deben actualizarse juntos; el protocolo Game externo no cambia.

Las tentativas fallidas se conservaron. El primer lector de ACK ocultó H3/H4
porque comparten longitud144; se corrigió el dispatch por opcode. Liberar el eco
antes de consumir Aim invalidaba la lectura; publicarlo antes del H4 del jugador
invalidaba adquisiciones. La tormenta de rechazos agotó el registro Tool; tras
corregir la publicación, se mantiene su límite original32MiB/32768 eventos.
No se amplió el ring de producción. No se atribuye una causa no observada a
cada tentativa anterior sin desplazamiento.

Se separan dos controles del mismo harness: el predeterminado ejercita backoff,
strafe y regreso corto; --reactive-roaming3497-return-only ejercita el regreso
largo. En este último el jugador camina mediante CS hacia un destino calificado
y deja de avanzar cuando el NPC supera4m del ancla observada. Exige al menos3
ACK con traslado y más de0,5m después de ClearTarget, además de Stop/H4/EOF.
El control actual usa CSChangeTarget0 para detener el autoataque del jugador
tras el golpe inicial. No cambia HP, nivel, velocidad, daño, agresividad,
poses NPC ni duración nativa0,5s del backoff; conserva Damage canónico sin
Heal/Direct y autoridad World/Game.

Aceptación del regreso: run-20261209T203709935878Z,26 traslados,2,254915m
recorridos después del clear; separación observada inicial4,2510834m y final
1,9979699m. Aceptación del backoff: run-20261209T204535077538Z, componente
hacia atrás -0,7979893m y orientación hacia el jugador dot0,9989324, con
CanTurn/movimiento permitidos y sin CC/controlador en las muestras World.
Ambas aplicaciones originales pasan también las dos escenas8172 y las cuatro
sesiones canónicas con SQL/EOF: propietarios Births/Live/Pending0 y worker exit0.
Capturas1610/1610+1640/1640 y1437/1437+1469/1469, sin timeouts;9855 y8726
observaciones completas, bajo32MiB. Cada ejecución conserva las12 viviendas.

Go375, vet y módulo pasan con ELF
fee1ef68a484a2718e94016706f3cc314e33f5c7115f08c87bae8a22ad85d66c.
La regresión de elegibilidad91 pasó en run-20261209T203709345010Z.
Imagen local aaemu10-zonego:increment136, scratch65532:65532:
sha256:8afbd12cd5bf15c0170d4395a86c785d07947a0d2951e37b12f261520bf74d82.
Sus448 fuentes coinciden con las probadas; código/datos ELF cargables coinciden
con el ejecutable probado (la imagen elimina símbolos). El transporte aislado
pasa; no representa por sí solo una Zone funcional.

Dossier: detection-consumer-frontier/ai-skill-lists-136/checkpoint.v1.json.
Se preservan los59 archivos ajenos; no se operaron servicios de jugadores ni
se copiaron clientes, índices o runtimes completos. El objetivo global y sus20
tareas siguen activos: esta aceptación no prueba AI13 completa, física/pose
nativa general, ranking multifuente ni ahorro funcional equivalente de RAM.
Siguiente frontera acotada: establecer el contrato original de selección con
más de una fuente para este mismo NPC, antes de extender el caso a dos
jugadores. Un principal; ningún auxiliar nuevo.


## Incremento 137 — regla original de promoción de objetivo, sin activación multifuente

La regla nativa no es un simple máximo de Damage. Se cerraron selección de
cabeza, su notificación y la proyección escalar: prioridad unsigned, score con
f32/truncado por componente y wrap32, comparación estricta con ratio guardado
y primer candidato admitido; después se ordena el suffix. El ratio procede de
la distancia3D al crear/actualizar aggro, no del H4 del momento de decidir.
El detalle y los límites están en [el contrato escalar](aggro-selection-rne-lab.v1.md).

Se incorporan tres funciones Go puras, sin otro almacén, estados de actores,
mutaciones, timer ni capacidad activada. El perfil operativo sigue exigiendo
una fuente positiva de Damage. Faltan ratio/factor/prioridad calificados y
orden/historial nativo en los hechos publicados antes de ampliar el selector.
No se sustituyen por defaults ni por el ranking de C#.

Se reutilizaron los índices originales de sólo lectura:13funciones nuevas,
1600instrucciones/6408bytes anclados al PE, sin ejecutar DLL, importar índices
ni copiar clientes.105 vectores racionales RNE independientes y379 pruebas Go,
vet/módulo pasan. El ELF enlazado cambió; por eso se repitió la aceptación
original completa en run-20261209T211835374213Z: regreso trasladado, ambas
escenas8172 y las cuatro sesiones con SQL/EOF, propietarios y trabajo pendiente
vacíos, worker/World exit0 y capturas sin timeout. El backoff no cambió y
conserva su evidencia136; no se afirma una prueba multifuente nueva.

Imagen local aaemu10-zonego:increment137, scratch65532:65532:
sha256:ec6199954f94b790d8f8cb319c20a421a5cb095cdbddb55e157cdbcece060edb.
Coinciden451fuentes y las secciones cargables del ELF con la prueba; transporte
aislado aprobado. Dossier: detection-consumer-frontier/ai-skill-lists-137.
Se mantienen59 archivos ajenos intactos y CI deshabilitado. El padre exacto
sigue en78533663d9ca93dc4aa610c088359312f91f4293. Continúan activos el objetivo
global, las20tareas, la integración multifuente y la medición de RAM equivalente.
Un principal, sin auxiliar nuevo; ningún servicio de jugadores operado.

## Unidad138 — inputs de aggro en la mutación original de Game

La escena original3497 conserva ahora la evidencia del golpe canónico en su
productor real: Damage19, multiplicadores Game100/100 y poses validadas del
NPC/jugador en ese instante. Sigue completando persecución, Basic y regreso
sin asignar HP, nivel, daño o pose al NPC. No se activa todavía selección entre
varios atacantes: faltan los productores nativos de prioridad, factor, referencia
de grupo y orden/historial. El siguiente paso cierra esos datos antes de ampliar
el contrato actual; no los reemplaza por un H4 posterior o un default.

La captura opt-in de SceneV6 conserva creación, última adición y última entrada
Game no cero, bajo el lock de componentes y sin otra tabla ni referencias de
actores. No añade historial por golpe. Resync conserva la vida de captura;
reset, copia, adopción de filas y escrituras sin captura invalidan su historia.
La retirada elimina la evidencia y reutilizar ObjId crea otra relación.
Los importes y multiplicadores son los de Game, sin atribuirles automáticamente
semántica nativa. H3, el worker Go y los perfiles previos no se amplían.

El suplemento existente pasa140comprobaciones, incluidas las74de elegibilidad,
en run-20261209T213727846964Z. Cubre snapshots inmutables, cero frente a
truncado a cero, multiplicadores, reducción signed, Heal, resync, retirada/reuso,
reset/copia/adopción y pose inválida sin interrumpir la adición numérica.
El primer intento llegó a las aserciones finales y falló al serializar un Unit
en el informe Tool; se corrigió a campos separados y se repitió, sin aceptar
aquel intento ni cambiar mecánicas para obtener un positivo.

La aceptación real run-20261209T213851326161Z pasa con Program.Main y los
loaders originales:26pasos de regreso confirmados,2.2581499m, ambas escenas8172
y cuatro sesiones canónicas SQL/EOF. Al cerrar, Births/Live/Pending0 en ambos
propietarios, capturas1581/1581 y1610/1610 sin timeout, worker/World exit0;
se conservan12housings. Se reutiliza el ELF137, verificando sus451fuentes contra
el commit publicado; no se repiten sus379pruebas sin un cambio Go.

El dossier ai-skill-lists-138 conserva freeze, comandos y aceptación. Siguen
intactos59archivos ajenos, el padre exacto78533663 y ambos workflows desactivados.
Un principal, sin auxiliares ni operaciones sobre servicios de jugadores.
El objetivo global y las20tareas siguen activos; aún no se declara ahorro de
RAM con mecánicas equivalentes ni paridad completa de AI13/física nativa.

## Unidad139 — productores de los operandos de selección

Se cierra la procedencia de `row+18`: cero al crear, lectura raw32 del reloj
al provocar y cero al cancelar, con dirty de tabla. El inicio/final de buff
confirma los flags y un gate TauntBuffFinder==1 antes de cancelar; no sustituir
ese historial por «tiene sólo Damage», por un bool o por máximo daño+1. La
comparación unsigned del núcleo137 sigue siendo la requerida.

También queda cerrada la base0 de los atributos nativos62/90 y su clamp
predeterminado -2e9..2e9, frente a los getters Game que empiezan en100. El
original guarda el factor entrante para puntuar; Game ya lo usa al acumular.
Aplicarlo de nuevo duplicaría el efecto. Se conservarán componentes y operandos
calificados como representaciones distintas. La fórmula usa conversión signed32
a f32, ADDSS100 y DIVSS100 separados, no una conversión del total ya escalado.
No se declara una traducción general de bonuses/cachés por restar100.

Se verifican la inicialización del ID de grupo y el fallback a raíz cuando no
se resuelve grupo, conservando la media de grupo como camino distinto. Esto
no habilita cambios de grupo no reconstruidos. El [contrato de selección](aggro-selection-rne-lab.v1.md)
recoge los consumidores y límites; dossier privado ai-skill-lists-139,
selection-producers-contract.v1.json.15funciones/1693instrucciones/6530bytes
nuevos se anclan al PE original, reutilizando los exports y verificadores
existentes, sin ejecutar DLL, crear índices ni copiar clientes/runtimes.

El siguiente cambio de código debe trasladar los operandos calificados al
recorrido3497 con dos jugadores canónicos, mantener el historial de cabeza en
Go y permitir retarget/retirada de una fuente sin borrar el crédito de la otra.
No se activa multifuente con defaults. Sigue vigente la aceptación integrada138;
no hay cambios de código ejecutable y se reutilizan sus pruebas, sin otra build
o harness. Se conservan59archivos ajenos, los workflows desactivados y un solo
principal. El objetivo completo, sus20tareas y la medición equivalente de RAM
permanecen activos; no se operaron servicios de jugadores.

## Unidad140 — la captura del golpe llega a la tabla Go

El golpe canónico de la escena original3497 genera Damage20 y Go conserva su
captura sin cambiar entrada/aplicado, multiplicadores ni poses. Se verifica
Source Token4/Generation4/ID272 y WorldRevision3 en el mismo hecho confirmado
por ACK. Esto demuestra el productor Game → frontend → codec → coordinador →
tabla Go existente, no una selección multifuente ya activa.

SceneV6 transporta la variante privada AA10WTF2 en la operación existente.
Los perfiles anteriores conservan sus bytes AA10WTF1. La evidencia opcional
está alineada a cada vida y cubierta por el SHA del snapshot/ACK, validación
canónica y replay. Desconocido queda explícito. El buffer sólo se conserva
para el propietario existente; snapshots no exponen aliases y retirar una
fuente elimina sólo su slot, conservando el de la otra en la regresión de tabla.
No se añade otra tabla de actores, historial por golpe o timer. Ver el
[contrato y layout](aggro-selection-rne-lab.v1.md#transporte-de-la-captura-game--unidad140).

Pasan384pruebas Go, vet y build; el vector Python728B se reproduce exactamente
con el generador versionado y se verifica también en C#. El suplemento existente
pasa154comprobaciones, incluidas74de elegibilidad, en run-20261209T221654009294Z.
Se corrigieron la correlación última-entrada-cero/no-cero y los rechazos de enum
o captura inválidos; el primer App se detuvo expresamente antes de la carga
completa y no se acepta ni se diagnostica como OOM su exit137. Se mantuvieron
congeladas las fuentes hasta su salida y se repitieron las pruebas afectadas.

La aceptación final run-20261209T221654156047Z pasa con Program.Main y datos
originales:26pasos de regreso confirmados/2.2549148m, ambas escenas8172 y las
cuatro sesiones canónicas SQL/EOF. Propietarios Births/Live/Pending0, capturas
1584/1584 y1614/1614 sin timeout, World/worker exit0 y12housings preservados.
El golpe de20es el resultado observado de esta ejecución, sin fijar su daño.

Imagen local aaemu10-zonego:increment140, scratch65532:65532:
sha256:1ea942675cd38a7b758e7869c19e7858e2ef47ad9f3b47a72097e46a6710b135.
Coinciden456fuentes y las secciones cargables del ELF con la prueba; smoke de
transporte aislado aprobado. Dossier ai-skill-lists-140 con freeze, comandos,
validación y el ensayo interrumpido conservado.

Siguiente: calificar historial de modificadores/provocación/grupo y mantener
la cabeza nativa para dos jugadores canónicos, con retarget y retirada de una
fuente sin borrar el crédito de la otra. No usar defaults, ordenar por ID,
recalcular desde el H4 actual ni aplicar de nuevo el factor entrante a Game.
Siguen íntegros59archivos ajenos; un principal, sin servicios de jugadores ni
CI nuevo. El objetivo global/20tareas y el ahorro de RAM equivalente permanecen
pendientes, sin declarar paridad completa de mecánicas.

## Unidad141 — historial calificado antes de seleccionar dos fuentes

La escena original3497 demuestra ahora que su Damage19 llega a Go con
UnmodifiedDamageInput, UnmodifiedDamageHistory y NativeIdentityDamage verdaderos,
sin alterar importes, multiplicadores o poses. El transporte no deduce esos
hechos sólo del porcentaje100 o de las tres muestras disponibles: Game conserva
la compatibilidad de todas las adiciones y la invalida ante historial desconocido.

La fuente exige procedencia inicial sin grupo explícita. Cambios relevantes del
factor entrante e inicio/final de provocación invalidan de forma persistente
esa prueba, también cuando el factor vuelve a100. Un bonus de valor cero no
cuenta como ausencia. Bypass/reset/copia y una entrada incompatible impiden
reconstruir el pasado con un golpe posterior. Ningún observador inventa un
reloj de provocación, modifica su efecto original o cambia el crédito numérico.

La variante privada WF3 conserva los tamaños y cubre los bits de calificación
con el mismo SHA/ACK. WF1/2 siguen sin permitirlos. Ambos codecs rechazan
certificados contradictorios con las muestras o componentes. El generador
independiente reproduce ambos fixtures; C# y Go verifican el snapshot WF3 de
SHA7661465a08c20776f6b41458ff52a587ddd81d85e40990802b4e6b711866bfdb.

El helper Go propone una fuente para una/dos filas certificadas, conservando
la cabeza suministrada por la atención existente o la primera creación. Reusa
el núcleo137 y el ratio del último input no cero, sin refrescarlo desde la
pose posterior de un input cero. Pasan el empate estricto100/110, promoción111,
orden de creación distinto de ObjID y un caso sensible a pose guardada frente
a pose actual. No se añade otra tabla de actores ni se declara portado el
suffix general. Ver [el alcance de calificación](aggro-selection-rne-lab.v1.md#calificación-acumulativa-de-identidad--unidad141).

Pasan387pruebas Go/vet/build y179controles C# en el suplemento existente
run-20261209T224604627851Z. El App real run-20261209T224748581645Z pasa con
ambas escenas8172 y cuatro sesiones canónicas SQL/EOF:27pasos de regreso/
2.338472m, propietarios Births/Live/Pending0, capturas1586/1586 y1613/1613
sin timeout, World/worker exit0 y12housings preservados. La calificación
positiva se observa en Source Token4/Generation4/ID272, WorldRevision3.

Imagen local aaemu10-zonego:increment141, scratch65532:65532:
sha256:df21321e5e4b444e71c5f39b3ac73da8092b69201b416dc37cdcca518c0bf415.
Coinciden460fuentes y las secciones cargables del ELF con la prueba. El smoke
aislado es de transporte; la evidencia de mecánicas pertenece al App citado.

**Pendiente de integración:** el helper aún no habilita retarget World
multifuente. La próxima modificación debe vincularlo a la revisión H3 al
commit, mantener ancla/atención/crédito durante el cambio y demostrar dos
jugadores canónicos con retirada individual. El target privado existente tiene
bytes reservados para una extensión versionada de esa revisión; no repetir
investigación nativa ni abrir un harness. Modificadores/grupos/provocaciones
generales, suffix completo y el objetivo global/20tareas siguen pendientes.
Un principal,59archivos ajenos preservados, sin operar servicios de jugadores
ni declarar todavía ahorro de RAM con mecánicas equivalentes.


## Incremento142: revisión de aggro al admitir objetivo y Basic (2026-12-09)

World ya comprueba que el aggro no cambió desde la propuesta Go antes de
cambiar el objetivo o admitir Basic. La variante privada ZSR2 lleva la revisión
H3 dentro del SHA del request216B, separada de las dos revisiones H4. Exige la
misma vida completa, stream vigente, fuente viva/adjunta y réplica confirmada.
Los rechazos ocurren antes del gameplay. Un H3 nuevo no reescribe una propuesta
pendiente ni concede atención antes de su ACK. Clear conserva la clave anterior
sin depender de facts de una contraparte retirada. Los perfiles/bytes H5 y ZSR1
se conservan; el futuro retarget multifuente debe exigir ZSR2, no su bypass de
compatibilidad. [Contrato y límites](aggro-selection-rne-lab.v1.md#revisión-de-aggro-al-admitir-la-propuesta--unidad142).

Pasan389pruebas Go, vet/build y200controles C# en el suplemento existente
run-20261209T230123425634Z. El App original run-20261209T230123710325Z pasa:
3497 recibe Damage19 del CS original, responde con Basic y regresa tras EOF;
26pasos traducidos/2.2611825m después de Clear. Ambas escenas8172 con geometría
real y cuatro sesiones SQL/EOF pasan. Births/Live/Pending0, capturas1587/1587 y
1618/1618 sin timeout, worker/World exit0, cuatro personajes y12housings.

Imagen local aaemu10-zonego:increment142, scratch65532:65532,
sha256:8eeac5efb34cd7a83cb1d340cf244a1ab1da3afb6a9877fa3461bbd8a68221dd.
Coinciden461fuentes y las secciones cargables del ELF probado. No se operaron
Zones de jugadores; se conservaron59archivos ajenos y los workflows desactivados.

**Siguiente bloqueo:** activar el helper certificado de dos filas en el encuentro
actual y permitir el cambio World sin borrar crédito, reiniciar el encuentro ni
mover su ancla de regreso. Coordinarlo con la lease Basic existente y comprobar
dos jugadores canónicos concurrentes, incluida la retirada individual con crédito
restante. Reutilizar la evidencia nativa139 y el harness actual; no abrir otra
infraestructura. La selección multifuente integrada, modificadores/grupos/taunt
generales, suffix completo y medición de RAM equivalente siguen pendientes.
El objetivo global permanece activo, con un principal y sin auxiliares permanentes.


## Incremento143: cambio de objetivo y retirada con dos jugadores (2026-12-09)

La selección nativa derivada de137/141 ya controla atención en el encuentro
original3497, limitada a una/dos filas de Damage certificadas. World exige la
revisión142 y verifica todas las vidas/filas antes y después del cambio, sin
borrar crédito ni añadir Direct. Basic mantiene autoridad única Game y las
guardas del cuerpo original. Go cambia su atención sólo con ACK; conserva
home/ordinal incluso en rechazo y recupera la fila restante tras retirar la
cabeza. No regresa mientras queden créditos sin resolver.

El App real run-20261209T232328293487Z pasa: dos sesiones canónicas normales
simultáneas, Damage A19/B47, cambio A→B y Basic a B HP388→331; EOF activa de B,
fila A19 y atención restauradas, home/encuentro1 constantes. Tras EOF final de A,
27pasos traducidos/2.3256888m de regreso. Ambos8172 sobre geometría real y cinco
sesiones SQL/EOF pasan; propietarios Births/Live/Pending0, capturas1676/1676 y
1708/1708 sin timeout, World/worker exit0, cinco personajes y12housings.

Pasan390pruebas Go/vet/build y210controles C# del suplemento
run-20261209T231544946798Z. Se reutiliza ese suplemento tras corregir sólo tres
archivos Tool de coordinación; ambos DLL Game/World siguen byteidénticos en el
App final. El primer intento fallido queda conservado: el primer jugador murió
mientras esperaba la inmunidad de entrada20s del segundo. Ahora ambos entran
antes de provocar; no se ajustan estadísticas, protecciones ni temporizadores.
[Contrato y límites](aggro-selection-rne-lab.v1.md#dos-fuentes-canónicas-en-el-mismo-encuentro--unidad143).

Imagen local aaemu10-zonego:increment143, scratch65532:65532,
sha256:19001a333cc9eacd86127c50fa52298b3f05f83277480a71a4c19a1d98fe0054.
Coinciden461fuentes y las secciones cargables del ELF probado. Un auxiliar
puntual entregó las seis rutas de autoridad World/Game y quedó inactivo; el
principal integró y validó. Se conservan59archivos ajenos, sin nuevas copias
completas, consultas nativas ni operaciones sobre Zones de jugadores.

**Siguiente riesgo concreto:** la limpieza de crédito de un jugador que ya no
es objetivo. Usar el mismo recorrido: A recupera atención mediante CS original
antes del EOF de B; comprobar que crédito/atención de A sobreviven. Conservar
la evidencia143 de retirada activa y reutilizar el harness. Los20trabajos y el
objetivo global siguen activos: modificadores/grupos/taunt generales, suffix,
otras mecánicas y puertas de coste/escala permanecen pendientes.


## Incremento144: retirada de fuente no seleccionada (2026-12-09)

El App real run-20261209T233508926926Z pasa el mismo recorrido con una
retirada distinta: ataques CS originales producen A46→B65→A84. B conserva
65de crédito y sigue conectado cuando A recupera atención; su EOF elimina
sólo B, mantiene A84 y los dos targets, y un H3 posterior confirma la única
fila A84. Home/encuentro no cambian. Tras el EOF final de A,27pasos/
2.326028m de regreso; ambos8172 y cinco sesiones SQL/EOF pasan.

Propietarios Births/Live/Pending0, capturas1711/1711 y1742/1742 sin timeout,
worker/World exit0, cinco personajes y12housings. Se conserva143 como prueba
de retirada activa. Sólo cambian dos fuentes Tool y el verificador: se reutilizan
Go390, imagen increment143 y suplemento210; ambos DLL Game/World del App son
byteidénticos a los de ese suplemento. No se alteran estadísticas ni protecciones,
no se crean otras copias/harness ni se operan Zones de jugadores;59rutas ajenas
conservan sus hashes. Un principal, sin auxiliar en este incremento.

**Siguiente bloqueo de alcance:** el prototipo sigue limitado por IDs de NPC.
La compact original contiene175plantillas que coinciden con los campos estáticos
conocidos adicionales de modelo10/AI13/param0/Base2/noagresión/strafe/delay0/
activación/client-param; ese inventario NO acepta su comportamiento. Contrastar
los consumidores originales de skills/defaults y relacionar spawns solo reales
antes de ampliar una cohorte compartida, usando el harness y geometría actuales.
Ese paso permitirá ampliar población real hacia la puerta de coste, sin presentar
una demo reducida como ahorro equivalente. El objetivo global y sus20tareas
siguen activos; otras AI, modificadores/grupos/taunt, suffix y coste/escala siguen
pendientes.


## Incremento145: definición original compartida de roaming (2026-12-09)

El compilador usa la SQLite completa r575 y los consumidores originales ya
trazados en130/139. Obtiene 158 plantillas con modelo10/AI13/param0/Base2 y
campos explícitos compatibles; excluye 17 con skills adicionales. No convierte
NULL ni una fuente desconocida en una lista vacía. Content guarda una sola
definición inmutable por catálogo y valida cada spawn contra datos/pertenencia;
no copia el catálogo por NPC. El preflight idle admite esa fuente compartida;
el combate conserva el descriptor3497 ya aprobado hasta calificar World para
otras plantillas. [Contrato y límites](npc-autonomous-owner-contract.v1.md#definición-compartida-de-roaming-original-incremento145).

Pasan 15 pruebas del compilador y 394 comprobaciones Go, vet/build. La imagen
local aaemu10-zonego:increment145, usuario65532:65532, coincide en las 464
entradas de compilación y las secciones cargables del ELF probado. El App real
run-20261210T000659970073Z pasa usando la fuente compartida: CS originales
A19→B28→A46, EOF inactiva de B sin perder A46/atención, H3 fresco de una fila
y regreso de 27 pasos/2.326028m. Ambos8172 y cinco sesiones SQL/EOF pasan;
Births/Live/Pending y sesiones finales0, capturas sin timeout y worker/World0.
Se reutiliza el suplemento C#210 porque ambos DLL Game/World siguen idénticos.

El NPC3626/4643/type3523 de owner178 pasa datos/pertenencia, todavía sin escena
integrada. Se extrajeron sólo 11 entradas necesarias (5,29MB) de su celda014013
y nav059053. Su fuente tiene 3.183 registros; 265 de sus 354 identidades brush
no están en el conjunto físico120 reutilizado. Es un bloqueo de geometría,
no un resultado Clear. Además su facción está protegida por la zona: conservar
el rechazo legal de ataque, sin cambiar facción, estadísticas ni posición.
No se presenta otro spawn3497 como prueba de una plantilla distinta.

Un auxiliar puntual entregó el inventario y quedó inactivo; el principal
implementó y validó. Se conservan las 59 rutas ajenas, los workflows desactivados
y los servicios de jugadores. El siguiente paso es calificar la geometría y el
consumidor World necesarios para ampliar la población real en el mismo harness.
El objetivo completo y sus 20 tareas siguen activos; otras AI, modificadores,
grupos/taunt, suffix y las puertas de coste/escala siguen pendientes. No se ha
medido todavía ahorro funcional de RAM equivalente.


## Incremento146: fuente actual World y nueva celda física (2026-12-09)

World reemplaza la dependencia del ID3497 por calificación estricta del perfil
original actual. Conserva presencia/tipos por plantilla, client-param nullable
y la ausencia real de NpSkills sólo después de completar su SELECT. Revalida
antes de seleccionar, admitir Basic y aplicar su cuerpo. Datos desconocidos o
skills añadidas no heredan permisos. La limpieza de crédito depende de la
fuente/relación exactas, incluso tras perder elegibilidad. Guard8172, facciones,
vida/revisión/H3, leases y Skill.Use conservan sus controles. Nuevas plantillas
requieren H3 certificado. [Contrato y límites](npc-autonomous-owner-contract.v1.md#calificación-world-de-la-cohorte-compartida-incremento146).

Pasan 316 controles del suplemento C# run-20261210T002311073933Z y el App real
run-20261210T003232941621Z: CS originales A19→B36→A48, EOF inactiva de B conserva
A48 y atención; regreso de 27 pasos/2.3252292m. Ambos8172 y cinco sesiones SQL/EOF
pasan; propietarios Births/Live/Pending0, capturas1605/1605 y1640/1640 sin timeout,
worker/World0, cinco personajes y12housings. Game/World son byteidénticos a los
del suplemento. Go394 e imagen145 se reutilizan: sus 464 entradas no cambiaron.

Se conservan los fallos previos. El primer suplemento encontró una excepción
real diferente al omitir una columna SQLite; se corrigió el rechazo de esa
familia de excepción. El primer App pasó retarget/EOF pero el jugador murió
durante el desplazamiento. El estímulo usaba distancia de80ms aunque cada
intervalo real era mayor; ahora usa el tiempo real con margen y comprueba el
presupuesto XYZ cuantizado en cada CS. La prueba final conserva velocidad1m/s,
49 entradas y HP mínimo52; no se cambian estadísticas, protecciones ni timers.

La nueva celda014013/nav059053 ya tiene una fuente compilada de1.761.312B,
3.183 registros y4.227 partes. Resuelve368 identidades, reutiliza128 modelos,
lee240 modelos nuevos mediante slices y calcula24 alineaciones con96 muestras
de altura dentro de su propio terreno. Las dos esferas se anclaron al
materializador/getter AA10 mediante dos exports idénticos y cotejo PE; las
fuentes vacías se limitan a productores del archivo compilado, incluidos sus
LODs presentes, sin prometer ausencia NativeWorld. El compilador admite otras
celdas sólo si sus enclosures declaran el mismo SHA de celda; pasan ocho pruebas
Python, incluida la negativa que impide reutilizar cotas de otra celda.

**Siguiente bloqueo:** cargar esa fuente y demostrar rutas del NPC original
3626/4643/type3523 owner178 en el runner Go existente; después integrar el tercer
propietario y jugador en el mismo App. Conservar su facción protegida y el
rechazo de ataque original, sin reubicar NPCs ni sustituirlos por otro3497.
Esta fuente compilada todavía no acepta una nueva escena, NativeEligibility,
equivalencia completa ni ahorro funcional de RAM. El objetivo global y sus
20 tareas se conservan. Un único auxiliar entregó World y quedó inactivo;
el principal revisó, corrigió y validó. Las59 rutas ajenas permanecen intactas;
no se operaron servicios de jugadores ni se crearon copias completas.


### Incremento147 — tercer propietario original con facción protegida (2026-12-10)

El App real run-20261210T095203982739Z acepta ahora el NPC3626, spawn4643/type3523
en owner178, además de179/142, dentro del mismo Main0 y worker Go. Consume su
nav059053, terreno014013 y fuente estática propia; las tres rutas originales
pasan el preflight productivo Go. El NPC conserva modelo10, fuente roaming y
facción101/madre148 en su zona148: realiza movimientos World sin provocación,
sin SetTarget ni Basic, y mantiene su identidad durante el recorrido.

El Player canónico lanza CS Basic2 a1.9782243m, dentro de la banda original0..4,
tras expirar LoggedOn. La captura confirma SCSkillFired del par exacto; World
conserva HP, aggro vacío y ausencia de combate. Selección, EOF, SQL y RETIRE/ACK
cierran sin cambiar posición, HP, facción, target o skill del NPC. Esto acredita
el caso protegido, no combate reactivo para3626 ni AI/physics completa.

Se preservan las escenas de ambos8172 y del3497: créditos A19→B46→A55, EOF
inactiva de B conserva A55, y regreso de26pasos/2.2584932m. Seis sesiones SQL/EOF,
seis personajes y12housings; los tres owners quedan Births/Live/Pending0.
Capturas2654/2654,2709/2709 y2689/2689 sin timeouts; worker/World cierran.
El App tarda256.746s incluido startup110.380s. Game/World son byteidénticos al
suplemento316 previamente aceptado, que se reutiliza; Go395/vet/build y la imagen147
se conservan sin recompilar mecánicas ni ampliar el runtime de producción.

Los fallos previos se conservan: el primer ataque quedó fuera de rango; una
cancelación Aggregate esperada ocultó el fallo primario; hubo un import omitido
y después el registro Tool alcanzó32MiB en13.932eventos. Sólo el Tool ajusta su
capacidad a64MiB y plazo a210s para este recorrido adicional; retiene20.537eventos
(50.105.847B), sin pérdidas, con el mismo tope32.768eventos y ring productivo.
El runner final corrige también etiquetas históricas de scope de uno/dos owners;
la evidencia cruda y su método original permanecen inmutables.

El objetivo global y20tareas siguen abiertos. No hay aceptación de escala,
equivalencia global ni ahorro funcional de RAM. Siguiente bloqueo funcional:
calificar otro recorrido que permita combate legal desde su fuente original,
incluyendo arma/rango y geometría, reutilizando el mismo App. Ninguna facción
protegida se convierte en hostil para producir un positivo. Principal único,
sin auxiliares activos;59rutas ajenas intactas y ningún servicio de jugadores operado.


### Incremento148 — segundo roaming con combate original integrado (2026-12-10)

App run-20261210T104908346114Z pasa con owners179/142/149 en un Main0 y worker.
El NPC1599 conserva spawn36555/type1575, modelo10, nivel29, facción115 y equipo138
(maza13881/holdable12 y escudo originales). El jugador entra mediante Create29,
Save/Load/Select/Spawn/Notify/TCP originales: no hay asignaciones manuales de
HP, target, aggro, equipo, nivel ni posición del NPC. Primero deambula sin
provocación; después recibe Damage original, World fija el objetivo y aplica
Basic2 original. Tras el EOF regresa24pasos/2.0854762m y se retira su vida exacta.
La captura contiene SCSkillFired del Player/NPC exactos y la persistencia normal.

La misma definición compartida se especializa por datos originales, sin nuevos
catálogos ni reglas por ID en la simulación. El compilador cruza equip_pack_weapons,
item_weapons y holdables:21plantillas cumplen arma explícita min0/max4;137 sin arma
quedan fuera del perfil reactivo, sin convertir joins desconocidos en puño.
El hash44516415 fija el subconjunto, separado de la caché idle158. El source
completo conserva su límite reactivo histórico; sólo el subconjunto armado
puede salir del descriptor3497. World comprueba además el arma ACTUAL antes de
admitir/revalidar créditos, conserva H3 certificado para otras plantillas,
CanAttack, visibilidad, leases, revisión y Skill.Use. No se autorizan21escenas
por haber calificado sus datos: sólo3497 y1599 tienen esta evidencia reactiva.

La celda012011/nav050045 contiene1.433registros y1.704partes en722.939B; se
reutilizaron120definiciones y se leyeron76nuevas por slices, sin CGFs completos.
Las196entradas se cotejaron con la FAT original porque el índice localizado
difiere del hash histórico. No se sustituyó el hash silenciosamente. El perfil
mixto excluye seis triángulos originales de área XY exactamente cero y todos
sus enlaces: no crea cobertura ni repara coordenadas. Mantiene fronteras,
fuente raw y rechazo estricto, de referencias inválidas, áreas casi nulas,
tipos desconocidos y topología ambigua. Dos controles nuevos prueban barrera,
ruta restante válida, fuente intacta y rechazo cuando no queda cobertura.
El perfil compartido usa el lector estricto v2 sin exigir el binding de fir
ausente; perfiles desconocidos siguen rechazados.

El destino Player+10m quedó fuera de cobertura; se conservó ese fallo y se
calificó el nodo original981 con una ruta de8puntos. Los CS siguen los puntos
y paran al demostrar persecución suficiente, sin exigir llegar al final ni
atribuir este estímulo a un sorteo nativo del NPC. No se usa una recta como
prueba de colisión. Go398/vet/build y17controles del compilador pasan; C#317
run-20261210T104246907579Z se reutiliza con Game/World byteidénticos en el App.

Las regresiones conservan A28→B50→A65; EOF inactiva de B deja A65. El3497
regresa26pasos/2.2664115m. Pasan ambos8172 y seis SQL/EOF; seis personajes,
87items y12housings. Owners Births/Live/Pending0; capturas2421/2421,2463/2463 y
2458/2458 sin timeout,18.455eventos sin overrun y worker/World cerrados. El App
tarda242.980s con startup109.140s. La imagen148 scratch65532:65532 pasa transporte
aislado; sus465entradas y once secciones ELF asignadas no pertenecientes a
metadatos coinciden con la prueba. Release quita debug y cambia los build IDs;
no se afirma igualdad del ELF completo. No se operaron servicios de jugadores.

El alcance global y20tareas permanecen. Faltan, entre otros, puño sin arma,
población/lifecycle completo, AI/skills amplias, fronteras/instancias, escala
y equivalencia funcional de RAM. El siguiente bloqueo del mismo perfil es la
prohibición actual de death_respawn en roaming: reutilizar el lifecycle ya
probado del guard para calificar muerte/cadáver/delay/vida nueva de una fuente
roaming original, antes de tratar su población como equivalente. No abrir otra
celda/harness para ello. Las59rutas ajenas se conservan; principal sin auxiliares.

## Incremento149 — roaming: muerte original y nueva vida, 2026-12-10

El focal `run-20261210T120733255685Z` pasa sobre el mismo3497 original
27103/type3394/owner179, enlazado junto al guard en Main0. Character.Create4,
acceso0 y CS Basic2 originales matan A; no hay setter de HP, DoDie manual ni
comando GM. World reclama el cadáver y confirma H4/ReplicaRETIRE. Go libera
slot1 en32212ms, conserva el delay original50000ms, vence82212ms y solicita
B en82250ms. B tiene ID/token/generación nuevos y comienza su propio roaming.
La sesión completa EOF y SQL antes de esperar el plazo de loot original320s;
A caduca sin retimarlo y después se retira B. Los tres owners terminan con
Births/Live/Pending0, capturas cerradas sin timeout, worker exit0 y World
desindexado. El focal acredita una sesión y su lifecycle, no los casos omitidos.

Se corrigieron dos bloqueos demostrados por el combate real. El autoataque
programado ahora conserva el World opt-in original y ejecuta dentro de su gate,
rechazando vidas/contextos obsoletos; el camino Native sin gate se conserva.
La entrada de aggro rechaza fuentes Game terminales: el golpe mortal ya no
recrea la fila después de la limpieza original de DoDie. Se conserva el rechazo
estricto de cadáver con aggro. El control negativo aislado stop-drain256 pasa.
Esto no cierra todos los escritores ni todas las familias de skills.

Go usa reglas inmutables por tipo original y controllers por slot; bindings
desactivados conservan su camino normal. World lee la selección de respawn de
cada binding y filtra sus observadores. Se verifican las filas10/50/85s del
catálogo; sólo el lifecycle roaming50s se activa y acepta aquí, no el1599/85s.
Go401/vet/build pasan y la imagen149 scratch65532:65532 conserva las465entradas
y once secciones ELF asignadas de la prueba; smoke aislado correcto. No hay
aceptación de ahorro funcional de RAM.

El runner/Tool existentes incorporan `--focus-scenario` sin reemplazar default.
Roaming-lifecycle pasa; reactive-roaming, aggro-two-players y other-roaming tienen
dispatch pero su ejecución focal independiente aún no se acepta. El Tool espera
su copia del evento antes de exigir el receipt; termina su muestreo tras EOF/SQL
para no acumular minutos de H4 ni perder recibos del ring durante la caducidad.
La captura productiva permanece viva. Default
`run-20261210T121801151424Z` pasa con seis sesiones: ambos8172,3497 con retarget,
EOF inactiva/retorno y1599 con Damage/Target/Basic/retorno. Conserva87items,
42containers,12housings y cleanup sin errores;18.738eventos sin overrun.

Se adopta el plan de eficiencia en `parallel-execution.v1.md` y la continuidad
existente, conservando objetivo y20tareas. `--preflight-only` sigue pendiente;
no se acepta todavía el método completo ni se promete aceleración porcentual.
El siguiente trabajo es preflight/focal incremental y el consumidor original
de combate sin arma. El compilador vigente revalida158definiciones:21armadas y
137excluidas (132mainhand vacío,5sin pack). Full87531 contiene holdable0 fist,
rango0..3; su enlace nativo al consumidor Basic2 sigue abierto. Son definiciones,
no137actores simulados. No se abrieron celdas, harness ni auxiliares, ni se
operaron Zones de jugadores. Se conservan las59rutas ajenas y CI deshabilitado.

## Incremento 150 — preflight compartido y focal reactivo (2026-12-10)

El runner y Tool existentes añaden `--preflight-only` para el cohorte canónico source137 ya calificado; otros
perfiles de personaje se rechazan explícitamente. La misma preparación Go
y el parser original del host validan catálogo, escenas, navegación, hashes y
spawns sin conexiones ni actores. La sesión canónica y el preflight comparten
la lectura original de adquisición y su relación de niveles admitida. Se
comprueban referencias de facción, equipo original y puertos de la configuración
aislada; permisos, equipo vivo y estado siguen sujetos a World. No se crean
World, Character ni MySQL en este modo.

El nivel 55 incompatible se rechaza por la rama original formula5/clamp1 en
0,687 s tras compilar; nivel 4 pasa en 0,634 s. El preflight del recorrido
completo también pasa. Son comprobaciones de fuentes, sin aceptación de juego.
La compilación tarda alrededor de un minuto y se registra por separado.

El focal `reactive-roaming` pasa en `run-20261210T124909940175Z`: entrada
canónica, Damage, objetivo World, Basic original del NPC, retorno, EOF/SQL y
limpieza completa. No acredita los escenarios omitidos. Junto al lifecycle
aceptado en 149, se añade el focal independiente aggro-two-players en v3; other-roaming
conserva dispatch pendiente de validación focal independiente.
La primera regresión default detectó una carrera de preparación del retarget:
se acumulaban 198 de Damage del primer jugador al esperar Basic/recibos antes
de parar su autoataque. La prueba adelanta el CS normal de selección a la
primera Damage observada, sin tocar HP, crédito, buff, NPC ni reglas productivas.
El focal v3 `run-20261210T130302721981Z` pasa con A=19 y B=38 de Damage
original, recuperación de atención por A, A con 219 HP antes del EOF de B,
crédito retenido y limpieza completa. La regresión default v3 `run-20261210T130653632651Z` pasa en 310,787 s:
ambos guardias, ruta no disponible, 3497 con retarget/EOF inactiva/retorno y
1599 reactivo. Sesiones canónicas válidas y limpieza sin errores.

Go pasa 402 pruebas, vet y build. La imagen increment150 usa UID/GID 65532,
coincide con los 465 inputs compilados y las secciones ELF asignadas ajenas a
notas de build, y supera el smoke aislado. Game/World conservan los mismos DLL
que 149. No se acepta ahorro funcional de RAM ni readiness global.

La consulta nativa acotada distingue `holdables`: registro de 0xa0 bytes,
max_range en +0x70, min_range en +0x74 y angle en +0x04. Los getters previamente
consultados devuelven angle, por lo que no prueban el alcance sin arma. La
plantilla original 3626 tiene mainhand vacío y geometría previamente admitida;
el consumidor de alcance sigue abierto. Se conserva el objetivo completo, las
20 tareas, un principal, CI deshabilitado y los 59 archivos ajenos.
