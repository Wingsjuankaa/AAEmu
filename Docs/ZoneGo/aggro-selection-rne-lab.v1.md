# Selección de cabeza de aggro: proyección escalar RNE

La unidad137 cierra tres funciones puras de laboratorio. No activa selección
multifuente ni sustituye la tabla, callbacks, orden, filtros o autoridad World.
Fuente: x2game-dev_dedicate.dll r575 x64,
SHA-256 8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a,
base0x39000000. Dossier privado: detection-consumer-frontier/ai-skill-lists-137.

3931f790 ordena sólo si existe vector no vacío y byte+74 está sucio; después
elige el ID de la primera fila. Cambiar ese ID notifica a los NPC miembros.
3933ba80 entrega OnNoAggroTarget sólo cuando el vector está vacío; no convierte
un lookup fallido del ID elegido en un nuevo criterio de selección.

En3931eb70,3931ebad..3931ebfd y3931ec10..3931ec5d convierten cada componente
unsigned32 a f32, multiplican por el factor guardado en fila+10, truncan cada
producto a signed64 y suman low32 con wrap. La cabeza compara la conversión
f32 de esa suma. No equivale a multiplicar la suma; tampoco es el cálculo de
APS de393204b0. SelectionScoreRNELab reproduce esa secuencia bajo RNE explícito;
no se observó MXCSR nativo. La API rechaza factores/productos no finitos y
conversiones fuera de signed64, sin afirmar qué hace todo el motor en esos casos.

3931ec60..3931ec7f admite un candidato cuando su raw unsigned+18 supera al de
la cabeza, o cuando la cabeza tiene+18 cero y su score f32 es estrictamente
menor que score_candidato_f32 × ratio_guardado_candidato_f32. Se toma el primer
candidato que cumple, se intercambian las filas64B y se termina ese scan. Luego
se ordena sólo el suffix. PromoteSelectionHeadRNELab prueba un candidato; no
elige un máximo global ni inventa desempate por ID. Empates no satisfacen la
comparación estricta. La ordenación del suffix usa scores raw32; no reutilizar
sin más la comparación f32 de promoción como comparator general.

3931d6f0,3931d78b..3931d7d1 usa distancia3D al cuadrado, con SUBSS/MULSS/ADDSS
separados. Por debajo de100 devuelve el word3f68ba2e; en100 o más,3f555555.
Son constantes PE exactas, no divisiones nuevas por porcentajes decimales.
SelectionSwitchRatioRNELab requiere posiciones de referencia y destino ya
calificadas. El original puede usar media de grupo o raíz del propietario;
esta función numérica no resuelve grupos ni suministra una pose por defecto.
El constructor3931f040 almacena ese ratio. AddAggro39321340 lo actualiza cuando
la suma RAW de sus inputs módulo32 es no cero. Por eso la distancia actual de
un H4 posterior no sustituye el valor guardado al mutar la fila.

La selección completa también modifica flags y usa orden e historial. Esos
efectos, el introsort completo del suffix y los productores de prioridad/
metadatos no se declaran implementados por estas tres funciones. Los hechos
Game/H3 actuales llevan vidas y componentes, pero no bastan para reconstruir
los nuevos operandos ni el orden nativo. Mantener el perfil integrado de una
fuente positiva hasta conservar y validar esos datos desde su productor.

Pruebas:105 vectores Fraction/IEEE754 independientes de Go (56 score,40
promoción,9 distancia), incluyendo unsigned, wrap, truncado por componente,
prioridad, empate y límites3D. Fixture SHA
3b5b3fb4a04366d68ba0fe9abf0a6e32816ea26483aadd8773c1b1ccbf3e3a8c.
379 pruebas Go, vet y módulo pasan. El nuevo ejecutable conserva la aceptación
original de regreso, ambos guardias y las cuatro sesiones SQL/EOF en
run-20261209T211835374213Z. No es una prueba de combate entre dos jugadores
ni de ahorro funcional equivalente de RAM. Ver PROGRESS y el contrato privado
selection-source-contract.v1.json para procedencia y fronteras.

## Captura del productor Game — unidad138

`GameAggroFactsOptions.CaptureAdditionEvidence` conserva, únicamente cuando se
solicita, los inputs de la mutación real de `AddUnitAggroObserved`. SceneV6 lo
solicita; los perfiles anteriores conservan el valor predeterminado desactivado.
La fila mantiene una referencia opcional a valores inmutables: creación, última
adición y última entrada Game no cero. No acumula una lista por golpe ni conserva
referencias nuevas a actores. Los snapshots siguen sujetos a los límites de filas
y outbox existentes; componentes y evidencia se leen bajo el mismo lock de fila.

Se conservan el tipo de adición, importe de entrada, importe tras los dos
truncados existentes y los bits f32 de los multiplicadores realmente leídos.
Para Heal, el importe aplicado es la entrada al componente, anterior al factor
0.6 de `Aggro.AddAggro`; no se etiqueta como delta final. Una entrada no cero
cuyo importe aplicado sea cero sigue siendo una entrada no cero. Los inputs
signed de Game tampoco se reinterpretan como componentes nativos unsigned sin
cerrar esa correspondencia. No se cambian la aritmética ni los eventos originales.

Las poses se obtienen en esa mutación mediante el validador existente de
observaciones y quedan separadas del H4 posterior. Ausencia, scope inválido o
geometría no finita producen pose desconocida, nunca posición cero por defecto.
Las poses son raíces World de Game: todavía no prueban la media de grupo nativa.
El identificador de captura dura lo que la fuente; el contador registra orden de
adiciones Game y no pretende representar la ordenación del vector nativo.
Resync cambia el stream de transporte sin inventar una nueva creación de fila.

Copiar componentes, adoptar una relación preexistente, resetear componentes o
escribir por la API pública sin esta captura deja su historial desconocido.
Una adición posterior no reconstruye ese pasado. Retirar la fila retira también
su evidencia; otra relación con el mismo ObjId tiene otra creación. Los valores
de snapshots anteriores permanecen inmutables.

Esta captura no amplía H3 ni activa selección multifuente. Sigue pendiente
calificar el mapeo de factor/stat, la referencia de grupo, la prioridad y el
orden/actualizaciones del vector. No calcular el ratio nativo a partir de la
última pose disponible ni tratar este contador como un desempate.

## Productores nativos calificados — unidad139

El word `row+18` es una lectura de reloj de provocación. El constructor3931f040
lo inicia en cero. `TauntedBy`39320fe0 encuentra o crea la fila, lee el proveedor
`(*(3d8b0ee0)+28).vtable+20` con EDX0, copia EAX a ese word y marca sucio
`table+74`. Su tercer argumento activa además CopyTopAggro3931fe00: no convierte
la prioridad en «máximo daño +1». `CancelTauntedBy`3931f710 puede crear la fila
ausente, escribe cero y marca sucio. La comparación unsigned32 de137 ya admite
estos words; no reinterpretarlos como bool ni como comparación temporal que
corrige wrap. La unidad139 no añade una función espejo para asignar enteros.

El consumidor de inicio de buff3944feb0 usa `descriptor+46e` bit0x10 para
provocar y bit0x20 para solicitar CopyTopAggro. El final394501e0 busca buffs
mediante TauntBuffFinder y sólo llama CancelTauntedBy cuando la búsqueda da1.
Conservar ese gate de solapamiento. Un snapshot de buffs actuales, o el hecho
de que Damage sea la única componente positiva, no demuestra todo ese historial.
La adaptación de esos eventos a Go sigue pendiente; no heredar sin más los
comentarios/decisiones de `TauntRules` del backend anterior.

Los getters nativos de atributos62/90 pasan por39258cc0 →39bf6c20. La selección
del propietario NPC usa39d46070 y la del jugador39d44a60; ambas remiten esos
IDs al caso default0 de39bf7150. Es la base nativa, anterior a modificadores,
cachés y límites, no el porcentaje absoluto de Game. El cargador39b2ea30
inicia los límites de atributos válidos en -2000000000..2000000000 y luego
aplica unit_attribute_limits. La SQLite autoritativa confirma incoming_aggro_mul62
y aggro_mul90 sin filas de límites específicas. El clamp39b2e220 se aplica
antes del retorno del getter; el consumidor toma EAX como signed32.

3931cf00 y39321340 limpian R8D antes de leer62/90. Siguen MOVD/CVTDQ2PS,
ADDSS100 y DIVSS100 separados: convertir el signed32 a f32, sumar100 con
redondeo f32 y dividir por100 con otro redondeo. El primero suministra el
factor guardado de la fila; el segundo escala cada componente de entrada del
origen. Constructor y UpdateAggro conservan el factor; no lo recalculan como
un porcentaje nuevo al comparar la cabeza.

39bf3380 combina acumuladores desofuscados de base/flat y porcentajes, realiza
el escalado double/truncado y aplica el clamp. No se han cerrado aquí todos
los productores de esos acumuladores; este consumer no autoriza convertir
cualquier lista de bonuses de Game a un operando nativo restando100.
Game empieza sus getters en100 y aplica IncomingAggroMul al acumular; el
original conserva ese factor para el score. Aplicarlo otra vez a componentes
Game ya escalados duplicaría el efecto. El transporte debe preservar componentes
y operandos calificados sin mezclar ambas representaciones ni adivinar identidad.

3931ef20 inicia el ID de grupo de la tabla con3a606298. El PE lo sitúa en la
parte de .data que el cargador rellena con ceros; la consulta acotada sólo tiene
referencias READ, sin escritura o dirección escapada observada. Esto prueba la
inicialización, no todas las mutaciones posteriores de grupo.3931d650/3931d6f0
usan la media virtual+38 cuando el grupo se resuelve; el sentinel o lookup
fallido usa la raíz del propietario. No habilitar grupos dinámicos como si esa
media fuera siempre la pose NPC.

La fuente está en ai-skill-lists-139/selection-producers-contract.v1.json:
15funciones/1693instrucciones/6530bytes nuevos verificados contra el PE, más
los exports137 y de creación reutilizados. No se ejecutó la DLL ni se copió un
índice/cliente. Este cierre cambia los requisitos de integración, sin activar
otro selector, alterar H3 o repetir la prueba138 con código idéntico.

## Transporte de la captura Game — unidad140

SceneV6 usa `AA10WTF2` en la operación privada de hechos existente0x7f05.
No es un packet nativo. Conserva el header112B, flags y ACK144B; cada fila
añade una captura Game de248B después de su vida48B y componentes12B. El
SHA del mismo snapshot y su ACK cubren también esos bytes. Los perfiles
anteriores siguen emitiendo `AA10WTF1` con filas60B; el coordinador rechaza
la variante con evidencia fuera de SceneV6. No se habilita ZoneLoaded.

| Bloque de evidencia | Bytes | Contenido |
|---|---:|---|
| Identificador de captura | 8 | Vida de la fuente Game; no es el stream de transporte |
| Creación | 80 | Secuencia, tipo, entrada/aplicado, bits de multiplicadores y poses |
| Última adición | 80 | Los mismos campos del evento más reciente |
| Última entrada no cero | 80 | Ausente sólo con sus80bytes a cero |

Cada evento contiene secuencia8B, tipo1B, máscara de poses1B, reservado2B,
input/aplicado signed32, dos words de multiplicadores y reservado4B:32B.
Le siguen dos poses24B: scope RuntimeWorld/Instance/Zone y XYZf32. Una pose
desconocida conserva cero su bloque y un bit ausente. Una captura desconocida
es el bloque completo de248B a cero; no equivale a factor1, prioridad0 o
referencia de grupo calificada. Los words de multiplicadores siguen siendo
datos Game, incluidos patrones raw no aptos para cálculo nativo.

Ambos codecs exigen counters válidos, tipos/reservados, scope y poses finitas
cuando son conocidas. Correlacionan creación/última/no-cero, incluso cuando la
última entrada es cero, preservan bits como negative-zero y rechazan births
duplicados o capturas mezcladas. C# valida el enum antes de reducirlo a byte.
El máximo sigue acotado a128filas:39536B para la variante con evidencia.

Go conserva los slots canónicos como un buffer opcional alineado a las filas
del propietario existente. No añade otra tabla de actores ni un historial por
golpe. Copia al aceptar y al publicar snapshots; la retirada compacta el slot
exacto junto con su fila. El digest privado de replay incluye modo y evidencia,
de modo que cambiarla no puede reutilizar el SHA suministrado para simular replay.
El lookup de Source mantiene token/generación/vida y el ACK conserva la revisión.

El vector binario independiente Python se comparte con C# y Go: snapshot728B,
SHA f260d399e07369b24d6d1a7ddb9fbd2213fdb0a7c3c9c3293e0eb5ddff4d9919.
Se reproduce con `python Scripts/BuildAa10GameAggroEvidenceVector.py`; sin
argumentos imprime el JSON y `--output` escribe el archivo solicitado.
No se utiliza la salida de uno como resultado esperado del otro. La selección
multifuente sigue sin activarse hasta calificar los operandos e historial nativos;
recibir esta captura demuestra el transporte, no esas decisiones.

## Calificación acumulativa de identidad — unidad141

La presencia de tres muestras no prueba todo el historial entre ellas. La
captura Game añade `UnmodifiedDamageInput`: Damage no negativo, input igual
al aplicado, multiplicadores100/100 y ausencia comprobada de bonuses estáticos
o dinámicos de los atributos90/62. Un bonus de valor cero también impide esta
prueba; comparar únicamente el porcentaje100 sería insuficiente.

La fila conserva `UnmodifiedDamageHistory` sólo mientras todas sus adiciones
cumplan y no haya overflow signed32 ni componentes Heal/Direct. Bypass,
reset/copia o una entrada incompatible no se reparan mediante un golpe posterior.
La fuente sólo emite `NativeIdentityDamage` cuando la reserva declaró un
propietario recién creado sin grupo y se conserva ese historial, no se observó
provocación y el factor entrante continúa sin modificadores. Cambios en el
atributo entrante o inicio/final de provocación invalidan de forma persistente
esa fuente, incluso si el porcentaje vuelve a100. El observador no implementa
un reloj de provocación ficticio ni modifica sus efectos/callbacks originales.

La procedencia sin grupo se suministra desde GroupType/GroupId/GroupMemberIdx
cero del spawn privado, no desde un default del decoder. Grupos dinámicos,
modificadores generales y reproducción de provocaciones quedan fuera de esta
calificación y siguen siendo trabajo del objetivo completo. El certificado
tampoco sustituye las validaciones de vida, hostilidad, visibilidad o movimiento.

La variante privada `AA10WTF3` conserva los tamaños de140. Usa el word reservado
de cada evento para bit0 `UnmodifiedDamageInput`; sólo el evento de creación
transporta además bit1 `UnmodifiedDamageHistory` y bit2 `NativeIdentityDamage`
de la fila. `AA10WTF1/2` no permiten esos bits. Los codecs normalizan sólo los
bits de fila al correlacionar eventos y conservan la comparación exacta de sus
otros bytes. Rechazan certificados contradictorios con muestras o componentes.

El generador independiente soporta `--qualified`; el snapshot WF3 tiene SHA
7661465a08c20776f6b41458ff52a587ddd81d85e40990802b4e6b711866bfdb.
El núcleo Go propone una fuente para una o dos filas certificadas: conserva
la cabeza suministrada por la atención existente, usa la primera creación si
no existe cabeza y aplica la comparación estricta137 con el ratio del último
input no cero. La pose posterior de un input cero no refresca ese ratio.
Con dos filas el suffix tiene un elemento; no se habilitan más filas como si
el introsort nativo completo ya estuviera portado.

El incremento143 activa esta propuesta para una o dos filas certificadas,
con la revisión de142 y el recorrido canónico descrito abajo. Conserva ancla,
atención confirmada y crédito durante el cambio y la retirada de la fuente
activa. No se generaliza a modificadores, grupos, provocación ni suffix mayor.

## Revisión de aggro al admitir la propuesta — unidad142

Las peticiones privadas SetTarget/UseBasicSkill admiten `AA10ZSR2`, con la
misma longitud216 y union40. El campo u64 de208..215 es `ThreatRevision`,
no la revisión H4 del objetivo de192..199. Los bytes204..207 siguen reservados.
ZSR2 exige revisión1..MaxInt64; ZSR1 mantiene toda su cola204..215 en cero.
Move/Remove/Clear no pueden usar ZSR2. No cambian los bytes H5, el ACK Scene
ni sus efectos: el SHA del request ya incluye la nueva revisión.

El event loop congela la revisión del H3 conocido junto al par de vidas/H4.
Un H3 posterior no modifica una petición pendiente ni concede atención antes
del ACK. Facts muertos o podados impiden esa propuesta. Para compatibilidad,
la ausencia de facts en los antiguos controles de una fuente conserva ZSR1;
no constituye autorización futura de retarget multifuente sin revisión.

Antes de SetTarget o la admisión de Basic, el mismo dispatcher World exige
fuente adjunta/capturando/sin unsync/viva, stream vigente, revisión idéntica y
réplica H3 confirmada para la misma vida completa y revisión. El rechazo ocurre
antes de SetTarget, crédito o Skill.Use. Después de admitir la lease original,
no se cancela una animación sólo porque avance H3: siguen vigentes las guardas
de identidad, relación, rango y elegibilidad del cuerpo original. Clear sigue
nombrando la clave anterior, incluso tras retirar la contraparte.

Los controles Go/C# comparten un vector216B construido con Python struct,
SHA256 `6518099c82f9d46443c8ff8ba74a73c921a99a0812741057e839d7ae93f05f3d`.
Rechazan downgrade, padding, revisión cero/overflow y union incorrecta. La guarda
World se verifica con revisión antigua/futura, stream cambiado, réplica pendiente,
unsync, muerte y reemplazo de token. Son controles de admisión, sin afirmar
que dos jugadores concurrentes o el retarget conservando crédito estén aceptados.


## Dos fuentes canónicas en el mismo encuentro — unidad143

El lector Game `TryCaptureNativeIdentityDamageRows` captura como máximo dos
filas con su certificado actual bajo el Gate y la revisión/stream esperados,
sin publicar ni avanzar H3. Rechaza bypass, copia, historial incompatible y
más filas. World resuelve todas las vidas/poses y conserva cada referencia
Aggro, componente y evidencia antes/después de SetTarget. La nueva rama exige
revisión no cero; la compatibilidad ZSR1 sigue limitada a una fuente.
Basic admite el mismo conjunto y revalida su certificado actual durante el
cuerpo original, sin reutilizar una revisión antigua durante la animación.
Una lease en curso impide retarget antes del commit. La retirada elimina sólo
la relación exacta y no desactiva la atención que pertenezca a otro jugador.

Go usa el helper141 con la atención existente como cabeza. La propuesta no
cambia atención ni ancla; sólo el ACK válido aplica el nuevo objetivo. Un rechazo
conserva el encuentro y permite reintentar. Si desaparece la cabeza, la fila
superviviente puede adquirir atención; sin facts válidos o con crédito pendiente
no se inicia el regreso. El evento existente expone `encounter_home` para
contrastar su invariancia, sin añadir otro estado autoritativo.

El App `run-20261209T232328293487Z` demuestra A19 → B47, Basic original a B
HP388→331, EOF de B activa, A19/atención restaurados y27pasos/2.3256888m de
regreso final. Home/encuentro1 permanecen iguales. Cinco sesiones SQL/EOF,
ambos8172 y cierre sin propietarios/leases pendientes pasan. El primer intento
falló porque A murió esperando los20s originales de inmunidad de B. Se corrigió
sólo el orden del estímulo: ambas sesiones entran antes del roaming sin provocar;
no se cambian HP, nivel, buffs ni tiempos. Los DLL Game/World son idénticos en
ese intento, el suplemento210 y el App aceptado; Go390 e imagen se reutilizan.

Ese recorrido143 retira la fuente activa. El144 verifica además la fuente
sin atención, como se describe abajo. No acreditan modificadores/provocación/
grupos generales, suffix completo, física global, AI13 completa ni ahorro
funcional equivalente de RAM.


## Retirada de crédito sin atención — unidad144

El mismo control hace que A vuelva a atacar por su conexión CS original hasta
recuperar atención, mientras B permanece conectado y conserva su fila. Sólo
entonces ejecuta EOF de B. El pase `run-20261209T233508926926Z` observa
A46→B65→A84, conserva B65 antes del EOF y mantiene la referencia/fila A84 y
sus targets después. Un H3 nuevo posterior al EOF contiene únicamente A84;
no se usa un evento anterior como prueba de limpieza. Home/encuentro permanecen
iguales y el regreso final recorre27pasos/2.326028m.

Se conserva el recorrido143 de EOF activo; no se añaden modo, sesión ni harness.
Sólo cambian dos fuentes Tool y el verificador. Go/imagen y ambos DLL Game/World
son idénticos a los aceptados, por lo que se reutilizan390pruebas Go y210controles
C#. El App nuevo comprueba ambos8172, cinco sesiones SQL/EOF,12housings y cierre
sin propietarios/leases/trabajo pendiente. No se altera la lógica de producción.
