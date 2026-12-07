# Coordinador de vida y amenaza Direct World

El coordinador comparte un único loop de recepción con GoActorSession y la
tabla Direct. Requiere un core vacío negociado como WorldDirectV2. ActorV1
conserva exactamente su Hello `AA10GOH1`, versión1 y features0xf; V2 usa
`AA10GOH2`, versión2 y features0x1f. Se exige coincidencia de perfil, features,
Zone e instancia entre request y ACK: no se admite un downgrade implícito.
Context y ActorReceipt conservan sus cuerpos V1 dentro del perfil nuevo.

Al reclamar el core, sus mutadores públicos rechazan llamadas directas.
El coordinador usa las operaciones internas del mismo core para Begin,
snapshot, Update y Retire. Los lectores siguen devolviendo copias. Esto evita
que otro caller retire un actor saltándose la purga de amenaza. No convierte
los stores en thread-safe: un solo loop sigue siendo su propietario.

## Operación aplicada

`ApplyDirect` valida Command200, scope y ambas vidas contra actores vivos.
Token, tipo, ObjID, digest, revisión de contexto y las cuatro palabras de
getter/factor deben coincidir exactamente con el contexto actual. Generación
y serial local se resuelven desde el core, nunca desde World. El owner debe
ser NPC; el counterpart puede ser Player o NPC. Una fila propia usa una sola
vida y un único contexto, no dos versiones del mismo ObjID.

Cada actor distinto necesita un UPDATE confirmado, con revisión al menos2 y
mayor que la consumida en la operación anterior que lo referenció. BEGIN no
cuenta como muestra fresca. Se consumen esas revisiones sólo tras un commit
exitoso. Un error de scope, vida, contexto, capacidad, revisión, secuencia o
aritmética no consume la operación ni cambia la tabla.

La tabla calcula Direct mediante el perfil World signed: primero el factor
saliente del counterpart y truncación int32; después el factor entrante del
owner y otra truncación int32. La suma de Direct usa low32 wrap. Los otros
componentes permanecen cero. No se invoca el kernel nativo unsigned ni se
interpreta el total World100 como un bono nativo100.

El resultado288 incluye el SHA del comando canónico, contextos, revisiones,
componentes anterior/nuevo y palabras aritméticas. Se construye después de
mutar la tabla, por valor. Un fallo de construcción que violase el contrato
cierra el core y la tabla; no entrega un resultado parcialmente válido.

## Secuencia, replay y retirada

La secuencia empieza en1 y avanza exactamente una unidad por operación
aceptada; no comparte contador con los UPDATE. Sólo se retiene el último
comando/resultado. Su replay exacto devuelve ese valor sin aplicar Direct otra
vez. Cambiar el comando conservando secuencia, saltar o retroceder se rechaza.
Las secuencias nunca se envuelven.

Un UPDATE de cualquiera de sus vidas invalida ese replay. Retire elimina la
vida como owner y como counterpart, purga sus revisiones consumidas e invalida
el cache. También lo invalida si la retirada de otra vida cambió la tabla del
último owner: el resultado viejo no puede republicar una revisión anterior.
Invalidar el cache no retrocede la secuencia.

La purga termina antes de devolver el ActorReceipt de Retire. Si falla, por
ejemplo por agotamiento de revisión, el coordinador cierra ambos stores y no
devuelve ese ACK. No deja un actor retirado con relaciones utilizables. El
quiet view C# debe purgar el mismo grafo e incrementar las revisiones afectadas
determinísticamente antes de publicar su ACK; el receipt80 no contiene esas
filas ni equivale a una sincronización del mirror de crédito de World.

Cerrar el coordinador o el core revoca actores, filas, índice inverso,
revisiones consumidas y último resultado. Close sigue siendo idempotente.
Las cotas de actores del core y de propietarios/relaciones de la tabla limitan
la memoria retenida; los snapshots de consulta son copias acotadas. No se
afirma ahorro de RAM de una Zone funcional.

## Verificación y límites

El pase de autor desde HEAD60 más diez overlays explícitos comprueba15 tests
focales: nueve de protocolo/core existentes, Hello de perfiles y cinco del
coordinador. Incluye frescura, replay, errores sin consumo, cambio de revisión
por retirada de otro target, ObjID reutilizado, fila propia, bloqueo de bypass,
snapshots sin alias y cierre por fallo de purga sin ACK. Vet pasa y el fuzz de
protocolo, con semilla V2 nueva, completa208212ejecuciones/5,151s. El primer
pase sólo falló en vet por dos literales de test sin nombres de campo; sus
fuentes y log se conservan. No se cambió producción para acomodarlo.

Los perfiles numéricos y sus75casos C#/IEEE están documentados por la tabla;
el coordinador los reutiliza mediante esa API. El codec sólo valida bytes y
consistencia estructural: la resolución de vidas, frescura, correlación y
commit pertenecen a este coordinador. No es una prueba de frontend, worker,
productores World, selección de target, daño/heal, loot o ZoneLoaded. Esas
integraciones necesitan su propio pase antes de aceptar una capacidad de juego.
