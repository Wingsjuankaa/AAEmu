# Observaciones de estado por vida para la simulación Go

Estado: captura y transporte de laboratorio validados para el incremento 63. Es una dependencia de
la AI completa, no aceptación de percepción, selección de target ni disponibilidad
de una Zone. No reduce el objetivo del roadmap a una réplica sin simulación.

## Autoridad y significado

World captura los valores actuales de una Unit y Go conserva la última observación
aceptada de esa vida. BEGIN sigue identificando su snapshot de admisión; UPDATE
de getters no sustituye posición, HP, visibilidad o buffs. No se modifica el SHA
de admisión al mover o curar una Unit. Una referencia completa de vida, su scope y
la revisión de estado distinguen estas actualizaciones de un ObjID reutilizado.

La observación lleva pose World en float32, rotación XYZ en radianes, Scale
efectivo y Hp/Mp signed32 crudos. No se usa la posición compacta/local del WZ
legacy ni el dominio HP multiplicado por 100. RuntimeWorldId es ParentWorld.Id,
coherente con Transform.InstanceId: WorldManager indexa por WorldInstance.Id y
Transform.InstanceId obtiene ParentWorld con esa clave. Cero es una instancia
válida si existe; uint.MaxValue es el sentinel sin instancia y se rechaza.
No se usa Transform.WorldId, que identifica la plantilla.

Flags raw: Dead=1, Visible=2, Stealth=4, NoFight=8, Returning=16. Dead equivale
a Hp<=0 en Unit; las demás fuentes son IsVisible y los tags 100/345/148. Invisible
de presentación no equivale a CanSeeTarget. Estos bits no definen hostilidad,
alcance, FOV, LOS ni CanAttack. La captura usa los getters originales de composición
de Transform.World y Scale; no vuelve a aplicar la escala de un carrier.

El llamador captura en su scheduler quiescente. Las verificaciones de identidad,
scope y referencias antes/después no hacen atómicas escrituras arbitrarias de
otros hilos. La revisión identifica una muestra, no demuestra que World haya
permanecido sin cambios desde ella. La futura selección necesita una política
de vigencia y un commit condicional World que vuelva a comprobar elegibilidad.
No se autoriza usar silenciosamente BEGIN como fallback de una observación ausente.

## Perfil y formato binario

Nuevo perfil optativo WorldStateV4: Hello32 magic `AA10GOH4`, versión 4, features
exactas 0x6f. Conserva Context96/Receipt80 y los facts H3, con sus secuencias
separadas. H1/H2/H3 no admiten los opcodes nuevos ni cambian sus bytes.

Todos los enteros y bits float32 son little-endian. Observation 0x7f07 tiene
exactamente 152 bytes, magic `AA10AOS1`, schema1/op1. ACK 0x7f08 tiene 144 bytes,
magic `AA10AOA1`, schema1/statusAccepted1. No existe ACK de rechazo parcial.

| Offset | Observación |
| --- | --- |
| 0 | Magic8 |
| 8 / 10 / 12 | Schema u16 / operación u16 / longitud u32 |
| 16 / 24 | Epoch u64 / secuencia de observaciones u64 |
| 32 / 36 | ZoneId i32 / InstanceId u32 |
| 40 / 48 | WorldStateRevision u64 / PreviousStateRevision u64 |
| 56 | Life48: token u64, ObjID u32, kind u8, reserved3 cero, SHA32 |
| 104 / 108 | RuntimeWorldId u32 / CoordinateFrame u32=1 (World) |
| 112 / 116 / 120 | Flags u32 / Hp i32 / Mp i32 |
| 124 | Scale f32 |
| 128 / 132 / 136 | WorldPosition XYZ f32 |
| 140 / 144 / 148 | WorldRotation XYZ f32, radianes |

El ACK repite los primeros 104 bytes con su propio magic/header y status; en
104 escribe SHA256 del cuerpo canónico completo de la observación y en 136/140
RuntimeWorldId/CoordinateFrame. La vida del ACK y sus revisiones son obligatorias.
El SHA incluye todos los flags y valores, aunque el ACK no los repita por separado.

Epoch, token y secuencias/revisiones positivas están acotadas a long.MaxValue.
Previous puede ser cero sólo para la primera observación de la vida. Después debe
coincidir con la revisión almacenada y New debe ser mayor; se admiten saltos de
muestras coalescidas. Kind Player/Npc y ObjID24bit son los del contrato privado.
RuntimeWorldId debe coincidir con InstanceId, diferente del sentinel. Pose/rotación
y Scale deben ser finitos, Scale>0, flags sólo 0x1f y Dead exactamente Hp<=0.

## Estado y lifecycle

La observación mutable se guarda por valor en la entrada viva ya existente del
actor core. No crea otro mapa de Units/objetos ni duplica el catálogo. Lookup
resuelve la vida completa y devuelve un valor desprendido; sin observación da
ausente, no el estado inicial. UPDATE de stats conserva observaciones. RETIRE y
Close las eliminan junto a la vida, sin alterar crédito, HP o los efectos World.

Una observación Dead seguida por Hp>0 puede representar una resurrección de la
misma vida. No revierte la terminalidad de OwnerDead en facts H3: ese es otro
contrato, ligado a la vida operativa del propietario NPC.

La secuencia de observaciones es única por asignación. Replay exacto de la última
observación devuelve el mismo ACK sin aplicar otra revisión. Retirar esa vida
invalida su replay. El coordinador resuelve token, tipo, ID, SHA y generación
local antes de mutar; se rechazan scope, revisión y vida incorrectos sin ACK de
éxito. Un fallo posterior al commit cierra la réplica. Nunca continúa gameplay
desde el ACK, nunca retrasa la muerte ni repite factores o skills.

## Evidencia y fronteras pendientes

Los cuatro vectores Python independientes son obligatorios y están versionados.
El core/wire pasa siete pruebas focales, incluidos rechazo atómico, replay,
stats, retirada/reutilización y cierre. El receptor/configuración añade tres;
la integración completa del módulo pasa 154 pruebas focales únicas y vet, con
81 fuzzers registrados. Se ejecutaron 39727 casos del fuzzer de cuerpos nuevos
y 32674 de Hello con su semilla H4 nueva, sin repetir campañas por fuentes sin
cambios.

El pase C# compila World/Game/Commons actuales en RAM Linux, pasa 155 checks
controlados y 24 del recorrido con Units originales. Ocho muestras nuevas y un
replay coinciden por bytes, SHA, vidas y valores con el store Go real. La pose
parentada, escala y tags se obtienen de sus getters originales. HP1000→0→33 son
asignaciones para observar estado, no una prueba nueva de muerte/resurrección
de gameplay. Las muestras conservan la vida y no reactivan OwnerDead en facts.
La retirada y el cierre purgan el estado. El E2E usa dos vidas sin readmisión;
reutilización de IDs se cubre separadamente en core y frontend controlado.

El puente comparte bindings y pump de facts, y captura todo el batch acotado
antes de su primer await. Sus comprobaciones posteriores al ACK son diagnósticas;
no aplican poses, HP o buffs de vuelta a World. Tampoco mantiene otra tabla de
estado World en el frontend C#. El detalle y los límites de fixtures están en
[frontend y recorrido original](go-actor-observation-frontend-lab.v1.md).

La captura Game eliminó el array de scratch por muestra mediante un buffer local
InlineArray de referencias. El delta focal pasa 20 checks; en tres pares A/B de
2000 capturas por caso elimina 536 B/captura: sin parent 536→0, con parent 584→48.
Los 48 B corresponden al getter original del fixture parentado. Son asignaciones
del hilo y esas muestras; no RAM retenida, costes de todos los buffs ni ahorro
del servidor completo. Las observaciones añaden 64 B por valor de actor Go en el
layout amd64, también para los perfiles anteriores; no son memoria gratuita.

La frecuencia de publicación, expiración/edad de observaciones, integración del
scheduler, percepción/LOS, reglas completas de target y aplicación World siguen
abiertas. Ningún conteo de snapshots o tamaño de esta estructura demuestra ahorro
del servidor completo; se mantiene el A/B de Zones funcionalmente equivalentes.
