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
