# Contexto de spawn: transporte y correlación

Perfil separado `world-npc-context-lab-v1`. Acepta un lote estático acotado y
devuelve al registro el contexto enviado a World: identidad del creador, razón
variable, flags y bits del lifetime. No acepta aún ejecución de señales,
expiración, aggro ni muerte del invocador. Nunca emite `ZoneLoaded`.

## Contrato nativo

Dedicate r575 x64, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `0x39000000`. Lectura del proyecto Ghidra existente en Linux Docker,
sin ejecutar DLL ni copiar cliente, SQLite, runtime o proyecto completos.

El wrapper RVA `0x36E0C0` llama al serializador de cuerpo `0x38E0E0`.
Éste confirma el orden ZWSpawnNpc: cabecera/pose, creador, dos strings, facción
u32, razón variable, dos flags, lifetime f32 y permiso de facción bool.
El cuerpo con defaults sigue siendo exactamente de 78 bytes.

La función `NpcSpawner::Spawn`, RVA `0x348AF0`, copia `eventData+0x48` al
campo del paquete que el serializador nombra `faction`. El productor C# actual
lo llama `Type` y permite valores de `NpcSpawnerEventType`; conservar los bits
no convierte ese campo en el gate nativo de torre/calendario. Ese gate sigue
siendo `Reason.Type`. No se cambió el productor C# ni se aceptó aplicar una
facción con este ensayo; el parser World actual omite ese u32.

Exports locales verificados contra el PE:
`native-population/decompile-0ad6aa844e.json` (`Spawn`),
`decompile-fb2127ba3c.json` (serializador y constructor de spawner) y
`decompile-81e292637d.json` (wrapper). Todos residen en artifacts, fuera de Git.
Los anchos de creador y de razón conservan la evidencia del
[contrato de señales](spawner-signal-contract.v1.md).

## Propiedad y límites

`SpawnContext` es un valor; `NewRegistryWithContext` y `RearmWithContext`
toman una copia propia por lote. Los registros pendientes del lote comparten
ese valor inmutable. No se asigna un contexto por hijo de grupo, no se añade
un timer por NPC y no se conserva historial tras resolver las peticiones.

La respuesta WZNpcState se correlaciona por clave de placement, template/grupo
y contexto. Su lifetime se compara por bits, conservando también el cero
negativo. El campo de facción no está en ese prefijo y no se incluye en esa
comparación. Si varias ocurrencias tienen exactamente los mismos campos
observables, se resuelven en orden: el protocolo no contiene un nonce.

El contexto ambiental vacío se comprueba también, para que una petición
ambiental previa no consuma una respuesta contextual del mismo spawner.
Una respuesta incompatible no consume un pendiente ni modifica un actor.
Los rechazos siguen requiriendo el eco exacto del cuerpo enviado. Cancelar
un pendiente conserva su barrera hasta recibir creación/rechazo; una creación
tardía se retira inmediatamente. La capacidad de slots permanece fija.

Los valores no canónicos, creadores fuera de los dos brazos probados, motivos
desconocidos para actores y floats no finitos se rechazan antes de mutar el
lote. El decoder de señales conserva su contrato más amplio de brazos vacíos
nativos; descodificar una señal desconocida no autoriza crear actores con ella.

## Reproducción

`python -B Scripts/RunAa10ZoneGoContextProof.py`, o el switch
`-WithNpcContext` de `Scripts/Test-Aa10ZoneGo.ps1`, requiere el World privado
sin jugadores/sesiones, catálogo fijado y evidencia de placements existente.
No utiliza Login, no publica puertos y no reinicia ni reconfigura World.
Compila el worker Linux y lo ejecuta como UID 65532, FS de sólo lectura,
sin capabilities y con límite de 128 MiB.

El ensayo recorre ambos creadores y quince razones por creador: 0, 1, 2, 4,
9 y los cinco CastAction de cada razón 3/6. Alterna las cuatro combinaciones
de flags y comprueba el cero negativo. Cada caso crea dos NPCs conocidos de
la Zone 179, los observa de forma independiente en World, retira ambos y
comprueba que no quedan mirrors ni sesiones antes de continuar.

Las pruebas Go cubren respuesta fuera de orden, propiedad del lote,
validación atómica, creación tardía cancelada, eco duplicado e incompatibilidad
de contexto. Los tests del verificador rechazan cobertura incompleta, slots
duplicados, generaciones/identidades distintas y retirada incompleta.

El resultado reproducible se guarda en
`artifacts/zonego/contexts/context-proof-latest.json`, con hashes de fuentes,
imágenes, catálogo, escena y herramientas. El límite de 128 MiB sólo acota
este laboratorio de dos NPCs: no demuestra el ahorro de una Zone funcional.

## Frontera siguiente

Conectar el plan de señales a la población requiere cerrar los flags de fuente,
calendarios, estado protegido al retirar, grupos parciales y políticas del
creador. El constructor nativo RVA `0x34A2D0` inicia handler/active en true y
torre/calendario en false; `InitFromSpawnerParam` sustituye active por el dato
del descriptor. Tras cargar todos los placements, las reconstrucciones de
torres y calendarios vuelven a cambiar estos flags. No basta con consultar
`activation_state` ni con asociar IDs de plantilla sin revisar esos loaders.
