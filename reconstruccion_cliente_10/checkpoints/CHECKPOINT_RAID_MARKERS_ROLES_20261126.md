# Marcas y roles de raid en AA10 r575

26 de noviembre de 2026. Rama `rama_10`, reportes #12–#14.

El #12 describe una marca que no se ve, el #13 que el panel desaparece en el
jugador marcado y se recupera al reinvitarlo, y el #14 que el rol elegido con
Mayús+R no aparece. Los tres se registraron en la Zone 179.

## Contrato del cliente

En `x2game.dll` Bin64 r575, SHA-256
`405242e05fff98bd337296355941c657445a65720902db1d2c905a0cff549734`,
la RTTI identifica los siguientes serializadores compartidos.

| Acción | Paquetes | RVA | Cuerpo |
| --- | --- | --- | --- |
| Marca | CS `0x0BD`, SC `0x11A` | `0xABB9C0` | Raid `u32`, índice `i32`, destino etiquetado |
| Rol | CS `0x0BC`, SC `0x113` | `0xABB910` | Raid `u32`, personaje `u64`, rol `u8` |

El destino etiquetado se serializa en `0xAAFB20`. El tipo `0` no lleva ID,
el tipo `1` lleva ID de personaje `u64` y el tipo `2` lleva ObjId `bc` de tres
bytes. La actualización de marca usaba cuatro bytes para ID de personaje y el
receptor de rol leía su valor dentro del ID. La lista inicial de marcas de
`Team.Write` ya usaba las anchuras correctas. Se alinearon ambas actualizaciones
incrementales y se validaron el índice, el tipo y la pertenencia a la raid.

## Validación en Zone 411

- Con un cliente español y un participante en memoria se creó una raid real.
  `Sandbox` (1001) marcó al bot con la marca 2 desde el panel y eligió
  Atacante con Mayús+R. El receptor del bot registró el `0x11A` de 17 bytes
  dirigido a su ID 16777216 y el `0x113` de 13 bytes para el ID 1001, rol 3.
- Se hizo oficial al bot y se envió la marca 1 a `Sandbox`. El usuario
  confirmó en el cliente que veía la marca y el panel seguía visible.
- Se retiró y se volvió a crear el bot en la misma sesión. Añadirlo dos veces
  mantuvo la misma raid con dos plazas ocupadas. Se retiró al final y
  `Sandbox` continuó en Zone 411. World conservó el PID 364.
- Build Release correcto y 8.923 pruebas .NET aprobadas, incluidas ocho
  pruebas nuevas del protocolo. También pasaron ocho pruebas de la herramienta.

Capturas, RTTI, desensamblado y resultado de la suite en
`E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/raid-markers`. El receptor
en memoria comprueba los paquetes de servidor. La comprobación visual cubre
el cliente español conectado, incluida la dirección bot → jugador. Queda
pendiente confirmar los reportes en el servidor ordinario después de desplegar.
