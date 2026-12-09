# Candidatos de malla con marco físico explícito, v1

`ScanFramedMeshRayIEEELab` conecta las proyecciones de
[PhysicalFrame IEEE](physical-frame-ieee-lab.v1.md) con el
[recorrido exhaustivo de malla](mesh-ray-ieee-scan-lab.v1.md). Proyecta el rayo
al marco local, calcula cada candidato y lleva su punto/normal al marco exterior.
Comparte el PhysicalBlob existente; no conserva copias de geometría por pose,
arrays de normales/contactos o una cache mutable de instancias.

Aquí “world” identifica el marco exterior numérico, no una consulta implementada
del WorldServer. Faltan selección de entidades/partes, materialización de escena,
filtros, BVH y elección final de hit. El recorrido sigue siendo lineal por malla.
No extrae una pose de la matriz brush ni implementa el CRT Engine Matrix→Pose.

## Entradas y resultados

Se reciben un PhysicalBlob CTriMesh verificado, un `PhysicalFrameIEEE` por valor,
un rayo exterior, presupuesto de triángulos y visitor. El frame contiene la
escala de parte ya incorporada; la función no vuelve a multiplicar entityScale.
La proyección local conserva la transpuesta del consumer; no calcula una inversa
afín general ni valida que el mundo original admita una basis arbitraria.

`LocalControl10` es el scalar **ya elegido en la convención de la hoja local**.
Se pasa sin modificar. No se deduce de un radio exterior, no se divide por la
escala y no se supone un valor universal para el caller nativo completo.

Cada contacto contiene:

- `Local`: cara, índices archivados/remapeados, material/presencia, estado de
  normal y resultado raw de la hoja local, incluida su fracción derivada.
- `World`: punto y normal proyectados. El punto usa escala y traslación; la
  normal usa sólo basis, sin renormalización ni corrección por escala negativa.

Por defecto no se construyen distancia, superficie, máscara de parte o feature de World.
El feature local sigue siendo procedencia de la hoja; no se lo renombra como
un contacto completo del servidor. El visitor recibe valores independientes.

## Progreso, interrupción y errores

`FramedMeshRayIEEEProgress.Mesh` conserva el progreso del recorrido local;
`WorldHitsDelivered` cuenta llamadas al visitor exterior. Son cantidades
distintas: un candidato local puede fallar al proyectarse antes de entregarlo.

Sólo `Mesh.Complete=true` y error=nil aceptan el recorrido completo de esta malla
y este frame. Presupuesto agotado, visitor=false o error conservan Complete=false.
Los callbacks anteriores no se revierten: sus resultados son prospectivos si el
consumidor requería una consulta completa. Un conjunto parcial nunca se anuncia
como miss o resultado final de World.

Ante error de proyección de contacto se devuelve ese error con la cara implicada,
conservando su clase mediante `errors.Is`; no se lo oculta con el stop interno
usado para interrumpir el enumerador. El conteo local incluye ese candidato y el
externo no. La prueba de overflow tardío usa potencias de dos exactas: tres
candidatos locales, dos entregados, tercer punto no finito y Complete=false.
Es una fixture numérica sintética no ortogonal, no una pose retail admitida.

La escala±0 produce el error adicional de inversa antes de recorrer. Inputs o
intermedios no finitos mantienen el perfil del laboratorio. No se convierten
en una política de excepción o rechazo nativo observada, y no se fija MXCSR.

## Referencia independiente sobre geometría original

`artifacts/zonego/physical-frame-proof/derive-framed-mesh-vectors.py` combina
dos modelos de instrucciones independientes: VM Frame con aritmética racional
RNE32/RNE64, SHA
`e1bbc5cdc2bba3b9940d17c6d6b5b159bbcb8eaa4b3f49b33c9ac1f0e1e03682`,
y VM Ray/Triangle, SHA
`755089dd4746bf73081d39229cf6be3992597ccf13f52ddbda72f05cc39b0f0f`.
Reutiliza las normales exactas del corpus de mallas ya aceptado, SHA
`903469e1496502f1ece247185c0693b06a3026fbe1d22c3e3dd39e1be317d9b9`.
No lee Go para generar expectativas ni ejecuta DLLs.

Se vuelven a verificar los SHA de seis CGF/streams y todos los spans de sus
lecturas ya cerradas; no se extrae otro asset. Las cinco poses son sintéticas:
identidad, traslación con escala, dos rotaciones compuestas, escala negativa y
una instancia desplazada lejana. La posición de parte ya incluye su factor de
entidad según la convención explícita; no se inventa otro factor.

El generador lleva los rayos locales al marco exterior y después los proyecta
de nuevo mediante las instrucciones. No supone un round-trip exacto: conserva
ambos redondeos antes de evaluar la geometría. Por consulta se cotejan quaternion
compuesto, frame, rayo local y todos los contactos locales/exteriores en bits.

Resultado: seis mallas, cinco poses,180consultas,31.140evaluaciones de triángulo
y381contactos. Los rayos/poses no son capturas de un servidor original. Es una
prueba de composición de los contratos numéricos declarados, no del caller
físico completo ni de una escena de juego.

## Compilación y validación

`python Scripts/RunAa10ZoneGoPhysicalFrameProof.py` construye HEAD43 más cuatro
overlays propios: Frame2Go del autor y FramedMesh2Go del coordinador. El trabajo
V2 de catálogo se excluye aunque modifique archivos actuales sin commit.
El manifiesto contiene todos los inputs del compilador y los hashes se cotejan
con el índice Git antes de publicar.

El build prueba el módulo. El consumidor Go1.27.4 Linux/amd64, UID65532,
CPU2/RAM1GiB, sin red y cache efímero acotado, carga sólo el pack13 verificado;
no recibe CGF. Pasan ocho tests focalizados sin saltos y vet geometry:

- 1.728 vectores del componente Frame con sus415instrucciones y241
  discriminadores de precisión mixta, sin repetir su fuzz164.595.
- Corpus completo180/31.140/381; mismo descriptor/blob compartido entre poses.
- Escalas positivas/negativas, normal sin escala, errores tardíos, presupuesto,
  visitor-stop, ausencia de alias y concurrencia.
- Cero asignaciones por recorrido completo en la fixture sintética de tres caras.
- Fuzz nuevo `FuzzFramedMeshRayIEEE`,5s:146.067ejecuciones PASS.

No se repite la batería general de fuzz ni se mide RAM/RSS de una Zone funcional.
La integración no activa colliders de escena, readiness, World ni worker.

## Extensión103: distancia simple explícita

`ProjectSimpleDistance=true` añade `SimpleDistance64` y su presencia al
contacto, usando el origen local y punto local de la hoja. Conserva la
proyección y suma f32 originales y amplía a double sólo después de aplicar
escala; no usa la fracción derivada ni resta puntos exteriores ya redondeados.
La dirección World se normaliza una vez por consulta con el contrato Physics.
Véase [el cierre del caller original](native-physical-ray-kernels.v1.md#incremento103-cuerpo-completo-y-contacto-simple-de-ctrimesh).

La opción exige Control10 con bits de+0 y mantiene la convención de ray frame
NULL. El valor por defecto sigue siendo false. Cualquier error de distancia
interrumpe antes del visitor exterior y deja Complete=false, conservando los
conteos local/exterior separados. No califica por sí misma la ruta nativa,
el estado de registros/partes o un resultado World. Los dos corpus originales
previos se vuelven a ejecutar sin saltos; sus expectativas de frame/hoja no
se presentan como un oráculo nuevo de distancia de la DLL.

La ruta genérica verificada en105 entrega triángulos/rayo materializados en
World antes de la hoja. Usa el nuevo `ScanMeshWorldPrimitiveRayIEEELab` y su
distancia de3519a380; no se sustituye por esta proyección inversa a local.
Ambas rutas conservan sus dominios y límites explícitos. Véase
[el contrato genérico](native-physical-ray-kernels.v1.md#incremento105-primitivas-world-del-recorrido-genérico).

## Incremento108: bbox y scalar del COBB original, antes de consultar la escena

El virtual COBBTree351f3008+10 apunta a35194210; +b0 a35192510. El loader
conserva los nodos72B y el getter copia del nodo raíz basis/centro/half al
Box64 local, fijando oriented=1. No calcula la caja desde extremos de vértices
ni usa los64B de metadata del stream como collider. El getter nuevo cubre sus
180B `.pdata` completos; se reexportó el loader previo330B y sus instrucciones
son idénticas. Ambos exports dobles coinciden y se anclaron a PE. No se
ejecutaron DLL ni se alteraron índices, Java o servicios de jugadores.

`COBBMeshLoadShapeIEEELab` lee esa raíz compartida y devuelve Box64 por valor
y el scalar10 calculado por351d83b0. `MeshLoadScalarIEEELab` conserva las
barreras f32 de `(abs(a-b)+(a+b))*.5`, primero halfX/Y y luego halfZ, y el
producto por bits3951b717. No lo sustituye por Math.Max;1+1ulp frente a1
produce1 en esta reducción, caso comprobado. Los words no consumidos por
el scalar se copian raw; sólo entradas/intermedios consumidos no finitos
producen error atómico. Otros árboles y modos permanecen fuera del perfil.

El original conserva su raíz en offset25757 del blob. La derivación racional
independiente obtiene scalar10 bits3b42d3dc y el control genérico ray/mesh
37144600 con scalar del rayo1. El escáner105 recibe ese control y el frame
real del brush137 derivado en107: un rayo de prueba numérico de80m a través
del obstáculo produce dos candidatos y agota sus1724 triángulos. Es una
prueba con el asset original y su colocación, no una captura del juego ni
un par de actores vigente. No concede collider instalado, hit/miss World,
selección nativa/BVH/material o autorización de daño.

Pasan tres tests nuevos y47 regresiones focales sin saltos,301 habituales+vet
y388 inputs idénticos. Incluyen caja original/scalar/control/rayo numérico,
copy raw sin alias, redondeo, rechazos atómicos y lectura compartida sin
asignaciones en el caso medido. Evidencia privada:
`ai-skill-lists-108/bbox-scalar-source-pe.v1.json`,
`derived-obstacle-bbox.v1.json`, `go-cobb-tests.v1.json`.

Siguiente: instalar la pieza en la escena existente con identidad/epoch y
flags vigentes; cerrar el filtro/culling requerido y enlazar las vidas y
exclusiones del par. No hace falta repetir jerarquía, frame o scalar ya
aceptados. El objetivo completo, AI, Leap y ahorro funcional siguen abiertos.

## Incremento109: BV raíz original enlazado al escáner

El par Box0/Ray3 de la tabla3520a3e0 resuelve35195ea0; Ray3/Triangle1
resuelve35195e90. Este último son los seis bytes MOV EAX,1;RET: no añade
un filtro geométrico. La consulta RO del índice no tenía esa función definida
y no produjo exports; se sustituyó por decodificación directa del PE original
con Capstone, sin crear funciones, importar o escribir en el índice. Los
cuerpos Box/Ray352B, CRayBV35199dc0 de390B y COBB351942d0 de329B cubren
sus rangos `.pdata` completos. Punteros, constantes y bytes quedan anclados
al SHA físico ya usado; los tres exports auxiliares previos se reutilizan.

`GenericWorldRayToMeshBVIEEELab` conserva el contexto relativo que3514fd70
prepara para la ray-frame World NULL/identidad y el productor35199dc0.
Calcula la traslación separada, luego transforma el origen raw y la suma.
No equivale numéricamente a restar la posición antes de rotar: el brush137
original aporta un contraejemplo por bits. `OverlapCOBBRayBVIEEELab` porta
la proyección orientada y los ejes SAT de35195ea0. Acepta contacto exacto
con la caja; no interpreta el solapamiento como impacto de un triángulo.
El perfil exige halves no negativos y datos consumidos finitos. Las tres
componentes SIMD relevantes conservan sus órdenes; bajo este perfil la
cuarta no cambia el resultado. No se inventa una inversión matricial.

El opt-in `MeshWorldPrimitiveRayIEEEQuery.UseCOBBRootBVLab` enlaza ese
recorrido al escáner105/108. `RootBVChecked/RootBVOverlap` separan la
comprobación de la raíz de `Scan.Complete`: si la caja rechaza, no se
procesan triángulos ni se anuncia agotamiento o un miss World/escena. Se
comprueban también presupuesto y control inválidos. El comportamiento
previo sigue siendo el valor por defecto; no cambia protocolo ni runtime.

La raíz original pasa el rayo80m del brush137 y siguen apareciendo los
dos candidatos. El rayo exterior2m rechaza en la caja; el punto interior
solapa su BV sin conceder hit. Tres vectores racionales independientes
verifican rayos relativos y solapamientos. Pasan tres tests nuevos y50
regresiones sin saltos,301 habituales+vet/390 inputs. Los controles incluyen
un rechazo SAT aunque se solapen las proyecciones por ejes, contacto de
borde, ceros, no finitos y helpers sin asignaciones en el caso medido.

Esto cierra sólo el BV raíz del par numérico. Recorrido de hijos, hints,
orden, clipping vigente, instalación/flags/material actuales y vidas/exclusiones
siguen separados; no se declara contacto World ni Clear. El ctor351ac4f0
inicializa pivots51ba43b7, por encima del umbral501502f9 del clip: es un
hecho de fuente fresca, no evidencia de inmutabilidad World actual.
Evidencia privada: `ai-skill-lists-109/prefilter-source-contract.v1.json`,
`derived-obstacle-bv.v1.json`, `go-bv-tests.v1.json`.

## Incremento110: fuente colocada y referencia vigente del owner

`LoadFreshStaticMeshPart137Lab` enlaza el registro137 real de object.dat con
su modelo18 y material16, verificando los cuatro archivos completos por SHA:
celda, CGF, MTL y surfaces. Contrasta los132B del registro y usa la regla ya
aceptada de nombres260B: prefix4 opaco seguido del path256. No une el brush
por ordinal aproximado ni por el grupo de vegetación1507. Conserva el enlace
Node35/Mesh34/slot0/chunk33 y reutiliza pose107, scalar108 y BV109.

Una fuente inmutable comparte CGF/blob y material/catálogo entre sesiones.
La celda y su índice se usan para validar y no se retienen en la fuente. Se
inicializa estado Go fresco explícito: propiedades vacías, relevant Model400
limpio, efectos material0/breakable−1, sin cache/reload, flags extra de creación
de material0 y breakage-disabled=false. El word inicial propio resulta18fff
tras el override. Son decisiones/estado del perfil Go fresco basadas en esos
productores; no se hacen pasar por un word capturado de retail ni por prueba
de su cvar o tabla actual. Los IDs archivados tampoco se usan como IDs nativos.

`FreshStaticMeshPartLeaseLab` contiene sólo referencia a esa fuente, scope
no cero y flags propios. La consulta verifica vigencia, máscara, material y
distancia/facing alrededor del escáner109. Devuelve únicamente un candidato
scoped, sin callback externo ni salida positiva parcial tras un error. Nunca
convierte falta de candidato o cull raíz en Clear World. `Close` invalida la
referencia y deja de retener fuente/material; cerrar una no modifica otra.

El runtime existente admite el opt-in `scene.fresh_static_part137` con paths
Cell/CGF/Material/Surfaces. `prepareRuntimeScene` carga una vez por entorno
y el owner instala una referencia después de la activación. Comprueba que
el binding pertenezca al conjunto estático configurado. El scope incorpora
identidad de escena y TODOS los campos/anchos del ticket de aprovisionamiento:
zone, instancias, generation, control serial, actor epoch64, world/transform/
spatial/spawn-route y normal session. El cierre/EOF existente la invalida.
No se crea un registro global, timer, hilo, collider retail o nueva autoridad.

Pasan tres tests geométricos nuevos y53 regresiones focales, y304 habituales
con tres tests nuevos del owner, más vet/394 inputs. La celda/modelo/material
originales producen el candidato con surface115/Physics3 y se verifican
rechazos de fuente, scopes distintos, retirada/reinicio y errores atómicos.
El test del owner usa una identidad de conjunto sintética explícita y la
geometría original; no es una captura World ni valida navegación/cobertura
del conjunto sintético. Consultas medidas no asignan geometría por llamada.

El runner habitual reutiliza su contenedor y acepta `--with-static-part-fixture`:
lee sólo CGF234440B y celda539137B del pak original a RAM, verifica sus SHAs,
footer y estabilidad, y los incluye temporalmente en el tar de entrada. No
se guardan esas fuentes en el repo/disco ni se crea otro harness. Se registran
los hashes de inputs/payload aparte del manifiesto de código.

Faltan el enlace del candidato al par actual de actores y sus exclusiones,
filtros/selección/material y clipping World restantes. El provider no
implementa `AISkillRaycastLab` ni activa AI/Use/damage. App/H5 no se reejecutaron
y no se operaron Zones de jugadores. Evidencia privada:
`ai-skill-lists-110/go-proof/proof-latest.json`,
`go-staticpart-tests.v1.json` y `source-contract.v1.json`.

## Incremento111: candidato asociado al par vigente de vidas/H4

`runtimeowner.CaptureScenePairLab` resuelve los GoActorRef completos NPC/Player
y sus últimas observaciones H4 aceptadas. Congela sólo ticket, referencias y
un testigo por valor: Available, ambos WorldThreatLife completos, revisiones
y digest ordenado del par. No conserva punteros a actores ni otro almacén.
`BindScenePairWitnessLab` contrasta los campos que ya entrega la capacidad
in-process World99 antes de fijar las referencias locales; no reconstruye
session/generation por ObjID. `CurrentScenePairLab` vuelve a resolver TODO
al usar el vínculo y rechaza revisión nueva aunque pose/HP sean iguales.

La ruta existente SetTarget/UseBasicSkill reutiliza esta captura del par para
construir su mismo baseline/solicitud. Mantiene formato/digest de protocolo
y autorización World/Game. Clear de counterpart retirado conserva su ruta
especial previa. Leer el par no consume secuencia de acciones ni asigna target.
La observación es la última aceptada por Go: no equivale a confirmación World
ni demuestra que World no haya cambiado después de capturarla.

`runtimeSceneStaticPart.pairCandidate` verifica el vínculo antes y después
del candidato110, y devuelve por valor ambos refs/observaciones/testigo junto
al candidato. Registra los dos refs Go exactos que excluir en un proveedor
completo; el almacén estático no contiene cuerpos de actores. No afirma por
ello excluir punteros físicos nativos ni cubrir las otras unidades del World.
Fallos de parte, par o vigencia no publican candidato ni snapshot parcial.

Pasan309 tests habituales+vet/397 inputs, con cuatro tests nuevos del owner
y uno de enlace en lab, sin saltos. Comprueban testigos/roles/hash/ticket,
revisión con valores iguales, retirada/reutilización de ObjID, otra sesión
local con ticket World igual, cierre, datos detached y lectura sin asignaciones
en el caso medido. La prueba de enlace usa el mismo owner semántico canónico
y geometría original110: un rayo posicional RAW controlado da candidato con
provenance del par; al avanzar H4 o retirar Player, se rechaza. Ese rayo no
se presenta como GetAimSphere nativo. Se reutilizan los fixtures/helpers, sin
otro transporte, harness, servicio o Zones de jugadores.

La geometría56 de110 se reutiliza por hashes fuente idénticos; no se atribuye
esa ejecución al ELF nuevo. App/H5 no se reejecutan ni se repiten campañas fuzz.
Evidencia privada: `ai-skill-lists-111/source-contract.v1.json`,
`go-proof/proof-latest.json` y `validation-author.v1.json`.

Falta llevar los hechos Aim actuales del capability World99 al consumidor
de esta consulta y contrastarlos con ESTE mismo baseline; el vínculo de
identidad no valida coordenadas arbitrarias como un rayo de Aim. Siguen
separados modificadores/rango/ángulo, clipping/filtros/selección World restantes
y cobertura/exclusiones físicas. No se implementa por ello AISkillRaycastLab,
ni se concede hit/clear World, AI/Use/damage o ahorro funcional de una Zone.

## Incremento112: esferas World, recepción y rayo de superficie

La extensión privada opcional de SceneV6 usa0x7f0c/0x7f0d (224/336 bytes),
con secuencia de lectura independiente, ticket56B, vidas48B, revisiones64bit,
digest ordenado y SHA de la petición. Available transporta dos esferas40B;
Unavailable conserva la identidad de petición y obliga a vaciar ambas.
Sólo se admite el dominio WorldNoCharacterInstanceYaw ya reconstruido99:
modelo Actor no big/AddBox/parent, postura admitida y transformación yaw.
World lo califica en su dispatcher; Go verifica la proyección contra el H4
exacto, incluyendo redondeos y cero con signo, sin inventar modelos/offsets.

El owner retiene como máximo una petición. Reutiliza la espera/deadline del
transporte y limpia el pendiente al cerrar. Cada vínculo de respuesta congela
refs locales y baseline111; una revisión nueva lo invalida aunque los valores
sean iguales. No bloquea cambios futuros en World ni concede derechos Use.

El consumidor aimGeometryCandidate sobrescribe shapes del llamador con el
vínculo aceptado y utiliza EvaluateAISphereGeometryLab para el extremo original
sobre la superficie del objetivo. Consulta la parte110 con cercas111 antes
y después y devuelve Unknown al callback incluso con candidato positivo.
Rango/ángulo efectivos, distancia retenida y presupuesto son entradas explícitas;
el test con geometría original usa controles matemáticos, no AI retail.

Prueba Go112:316 habituales+vet/402 inputs, siete tests nuevos y extensión del
test de enlace111, sin saltos. El golden se deriva fuera de ambos codecs con
Python struct/hashlib e incluye contadores mayores de32bit. El probe TCP C#
existente pasa11639 comprobaciones con handlers controlados; no es por sí solo
una lectura desde Go a un World real. La prueba World reutiliza el App existente.
No se repiten las56 pruebas geométricas de110: sus150 inputs son idénticos.
Evidencia privada: ai-skill-lists-112/go-proof-v3/proof-latest.json,
frontend112.json y application-command.v1.json. Las capacidades no aceptadas
no se despliegan en Zones de jugadores.

El App112 termina correctamente con siete sesiones canónicas y sus controles de
skills/cancelación/EOF. Cada familia ejercita además el handler registrado sobre
World real, hace round trip del body y comprueba disponibilidad y rechazo por
digest incorrecto. Esta llamada interna no pasa por el socket Go; se distingue
de la prueba TCP con handler controlado y de la prueba Go con respuesta controlada.
El cierre no deja births/live/pending ni sesiones Player; resta conectar la
emisión/consumo al recorrido real del worker. No se atribuye por composición
una ejecución de extremo a extremo que todavía no ocurrió.

## Incremento113: intercambio conectado del worker con World

El bucle runtime existente admite request_aim_pair sólo en SceneV6, mediante
el control local ya utilizado. Su payload contiene un testigo111, sin shapes
ni unión de acciones. Go lo enlaza con sus refs canónicos antes de emitir112.
El evento aim_read_result conserva ese testigo y omite snapshot si hay rechazo
o caducidad; el snapshot aceptado se toma en el mismo bucle propietario.

El App existente verifica siete intercambios reales sobre el socket actor y
el handler World registrado, con los valores originales de modelos10/18,
refs actuales y baseline del par. Contrasta los11 campos de cada esfera y
rechaza un par incorrecto sin snapshot. Continúan pasando los controles
World de skills/cancelación/EOF y la limpieza. No se reejecuta ni se atribuye
por ello el recorrido Basic completo, y no se activa selección AI.

Evidencia privada: ai-skill-lists-113/go-proof/proof-latest.json (317+vet/402),
application-command.v1.json y validation-author.v1.json. Los150 inputs geométricos
y el protocolo/frontend C#112 no cambian: se reutiliza su evidencia vigente.
El filtro físico final del candidato sobre el obstáculo continúa abierto;
este intercambio de esferas no autoriza convertir Unknown en hit/clear.

## Incremento114: material y slot retenido del reductor

Physics351abc10 compara contacto f64 con slot f32 promovido y almacena después
f32(contacto), entre contactos. La parte instalada usa ahora esa regla; no un
mínimo f64.351aa730 inicializa slots con el word501502f9 (1e10), no con longitud.
Con flags2048f,1000 está limpio y el umbral15 no es menor que surfaceFlags&15;
la rama es opaca. El toggle200 del helper no altera ese resultado ni la prueba
de facing. Un material desconocido no produce selección parcial.

35037930 se cierra directamente contra171B/49 instrucciones del PE original:
en el perfil de ID no negativo con mapa no vacío, fuera de count usa entrada0.
Coincide con el resolver de la fuente instalada, cuyas tres entradas son115.
Se reverifican los exports lógicos de World/reductor/contexto ya existentes;
no se confunde un fragmento pdata con la función lógica completa ni se ejecuta DLL.

El test con CGF original conserva el candidato y añade su selección opaca.
Pasan317 habituales+vet/404 inputs y59 geométricos sin saltos. La elección depende
aún del recorrido proporcionado: no afirma orden nativo de BV/contactos ni hit
World. Evidencia privada: ai-skill-lists-114/contact-material-source-contract.v1.json,
go-proof/proof-latest.json y go-staticpart-tests.v1.json. La lectura113 no cambia.

## Incremento115: ruta local de BV para el positivo seleccionado

El caller genérico fresco no swept usa3514dfd0. Con prioridad de ray0 y volumen
interno COBB positivo toma hijos locales+70→35194d70. Copia basis/center/half
originales y usa tag oriented=nodeIndex+1;35195ea0 sólo contrasta ese tag con0.
La ruta verifica cada enlace por la pareja first/first+1, rango de hoja positivo,
prioridad interna y SAT original en el mismo frame relativo. El backlink sirve
sólo para localizar el predecesor y no sustituye la comprobación de hijos.

La fuente conserva1174 nodos, con dummy1 no alcanzable. El triángulo1543 usa
[0,3,5,6,77,78,117,118,133], first1543/count4, contrastados por separado desde
el blob original. No se inventa una partición genérica ni un límite Native de
profundidad:64 es un presupuesto Go. El caso consultado no asigna memoria.

La parte instalada incorpora esta ruta al contacto114. El consumidor Aim ligado
al par actual permite Blocked sólo para el positivo opaco de esa fuente Go;
no convierte ausencia/error en Clear ni concede Use/daño. La prueba usa el owner
canónico y CGF reales con observaciones/rango controlados; aún no es el encuentro
de actores reales ante el obstáculo ni una consulta global Native.

Pasan317 habituales+vet/406 inputs y62 geométricos, con tres tests nuevos y
regresiones de falta de parte/presupuesto. Evidencia privada115:
selected-bv-route-source-contract.v1.json, go-proof-v3/proof-latest.json y
go-staticpart-tests.v1.json. Las lecturas reales113 y frontend112 se reutilizan.

## Incremento116: lectura automática en el controlador existente

El mismo bucle Scene solicita Aim al adquirir un jugador y antes de proponer
un ataque cercano. Consume sólo la respuesta del testigo solicitado; conserva
refs completas y vuelve a comprobar ambas revisiones en cada uso. Una respuesta
no disponible espera otro testigo, sin reintentos del mismo par; retirada y
cierre eliminan el binding. La lectura no crea acciones ni modifica pose/HP.

Se factoriza la construcción de rayo de39ce6c20, conservando sus redondeos,
shortcut y rechazo del fallback mutable desconocido. El controlador reutiliza
esa matemática sin fabricar un alcance/ángulo efectivo para consultar lejos.
El pretest completo sigue rechazando por su alcance antes del obstáculo.
Un positivo opaco de la fuente137 veta una propuesta; un miss continúa Unknown,
y el gate estático previo y la autoridad World/Game de Use siguen aplicándose.

El runner App existente instala137 una vez por owner con bytes originales
verificados, lecturas sparse y contexto RAM; no guarda copias de CGF/celda.
No se crea otro perfil, worker, servicio ni harness. La posición de la fuente
permanece original. La prueba de owner con CGF verifica solicitud, consumo,
positivo, invalidación por H4 y retirada, y ausencia de acciones durante el read.

La investigación puntual acota el encuentro pendiente a060_058. El candidato
(15576,14914)→(15600,14954) aún no está aceptado: la ruta analítica solapa
los enclosures137/139/140/141 del conjunto580. Los tres últimos son kind2 y
no acreditan joins físicos retail. No se retira ese gate ni se convierte su
rechazo en Clear. Evidencia privada116: navigation-proposal.v1.json; no es una
ruta Go/World demostrada. El auxiliar terminó y permanece inactivo.

App ejecutado con el ELF116: run-20261209T075005076937Z, passed; startup,
adquisición/persecución, daño World/Game, EOF y retorno confirmados. La fuente137
está instalada; el gate del controlador requiere la lectura automática antes
de adquirir/atacar. No se conserva una traza TCP cruda ni conteo separado de reads.
El recorrido mantiene la ubicación original del guardia, lejos de137: no prueba
el encuentro ante ese obstáculo. Cierre con0 births/live/pending/sesiones, worker0,
listeners detenidos y hooks restaurados; sin errores de limpieza. Los servicios
de jugadores permanecen intactos. Evidencia: ai-skill-lists-116/validation-author.v1.json.

## Incremento117: corredor original con consulta durante la búsqueda

El bloque060_058 conserva1248 triángulos transitables. Los representantes de
los nodos36/168 caen fuera de sus triángulos y quedan excluidos con todos sus
links; se conservan sus bordes como barreras y no se corrigen bytes originales.
Tipos desconocidos, referencias inválidas, degeneración y topología ambigua
siguen rechazándose. El perfil estricto NewNavMesh conserva su rechazo previo.

La búsqueda estática distingue entradas por portal y tres puntos derivados del
mismo borde original: centro y extremos con margen de radio. Cada segmento pasa
el gate de frontera y el conjunto580; no hay recta de respaldo. Una única consulta serializada
por owner comparte entre sus NPC el scratch de portales, acotado por los links
registrados, con labels/cola, presupuesto y generaciones. No se copian datos por NPC.
Los centros de triángulo dentro de una envolvente ya no cierran otra entrada válida.

La proyección precisa137 se compila desde el blob/frame ya verificados de la
fuente instalada. No usa la unión197/global1507 ni un pose aportado por el caller.
Puede coexistir con la proyección197 previa, sin alterar las otras envolventes.
No prueba flags de entidades retail, cobertura dinámica ni cápsula nativa.

Caso fijo de origen: NPC(15572,14918,148.62347), Player(15582,14920,146.6076).
El rayo derivado de definiciones originales tiene positivo opaco en321; ida y
vuelta admitidas de47,034m, con10,395m entre pies. El límite de adquisición es25m:
61 es el ID del atributo. Se descartó la primera posición porque el regreso
cruzaba el link479→478 con radio−1. No se fuerza su paso ni se elimina el gate.
El setup fijo y ambas direcciones se exportan por la prueba existente; son datos
de preparación, todavía separados de la observación de actores en el App.

Pasan324 comprobaciones habituales+vet y62 geométricas, sin saltos. Evidencia
privada117: go-proof-v14/proof-latest.json, route137.json del mismo run y
go-staticpart-tests.v1.json. El ELF no incorpora código de búsqueda del setup;
el caso final está fijado. No se añade otro perfil, CLI, servicio ni harness.

La primera ejecución real detectó que el setup de prueba adjuntaba la proyección
pero la preparación de Scene no la adjuntaba. Se corrigió con una única función
prepareRuntimeSceneStaticSources, utilizada por ambos consumidores; la regresión
comprueba que el punto inicial requiere y recibe ese refinamiento y que un SHA
incoherente no publica geometría parcial. Se conserva el fallo real; no se
presenta la prueba de fuente como sustituto del recorrido World/Game.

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
