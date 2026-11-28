# Escapar y el enfriamiento tras el éxito

26 de noviembre de 2026. AA10 r575, reporte #15. El jugador reportó que
«Escapar» se podía volver a usar en el libro sin esperar los 30 minutos.
La consulta de la base habitual requirió el contenedor MySQL, que estaba
detenido. Se usó la copia de la cola consultada durante la auditoría.

## Causa en el flujo actual

| ID | Función en r575 | Enfriamiento | Efecto habilitado |
| --- | --- | --- | --- |
| 17610 | Habilidad de misión enlazada al reporte | 30 s | Buff 7471 y Cinema 34 |
| 20297 | Escapar del libro, `default_skills` 109 | 0 | SpecialEffect 9134, tipo 74 `Escape` |
| 49423 | Habilidad de éxito, comparte tag 5701 con 20297 | 30 min | `MoveToRezPointEffect` 15 |

La SQLite autoritativa, la compact montada en World y la compact es_ES
coinciden en las tres filas. La descripción de 20297 sitúa el enfriamiento
después del escape exitoso. World ejecuta `Escape.cs`, que publica
`SCCharacterResurrected` y termina sin iniciar el paso 49423 ni armar el tag.
La búsqueda de inmediatos de ambos IDs en el cliente Bin64 tampoco identificó
un punto de activación. La transición nativa sigue pendiente de confirmar.

## Reproducción en Zone 411

Se habilitó un destino de prueba en el origen validado de la arena para el
personaje exclusivo `Sandbox`. Los puntos de resurrección del continente
quedan fuera de la geometría de este mapa reducido. La prueba conserva las
habilidades, efectos y duraciones del catálogo. Con `ignorecd false`, activar
«Escapar» desde el libro permite observar el resultado y capturar el ID que
envía el cliente, `WZSkillStarted`/`WZSkillFired`, el efecto y el cooldown.
La preparación se aplicó en caliente en World PID 364 con la misma Zone 411.

El usuario confirmó que el traslado al centro fue instantáneo. El log
registró dos lanzamientos aceptados de 20297 con cinco segundos de diferencia.
Ambos enviaron `SCCharacterResurrected` al dispararse y registraron
`cooldownMs=0` con `ignoreCooldowns=False`. El log de la prueba no registró
49423. `Sandbox` siguió conectado en la misma Zone. Build Release correcto
y 8.923 pruebas aprobadas. La captura está en
`E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/escape-15/live-cast.log`.

## Secuencia recuperada del cliente y catálogo r575

La constante `const_buff_types.escape` apunta al buff 4840. Su duración
base es de 30 segundos. El trigger 17739 escucha `timeout` y usa el efecto
97687, que remite al SpecialEffect 65979 de tipo `SkillUse` con `value1=49423`.
En Bin64, `CancelEscape` (RVA `0x7CE9D0`) busca el buff activo y envía
`CSRemoveBuff` (`0x08A`). La ventana Lua escucha `ESCAPE_START` y `ESCAPE_END`.
El código y la tabla de duración ya se distribuyen con el cliente español.

El efecto de 20297 aplica 4840. La cancelación usa la ruta normal de retirada
del buff y la expiración natural usa el trigger 17739. El servidor rechaza
solicitudes directas de 49423, verifica que exista un destino servido y arma
el enfriamiento del libro y del tag 5701 al efectuar el traslado. La duración
de recarga se toma de 49423. `SCCooldowns` sincroniza el icono del libro.

`native-escape-contract.json` conserva las filas cotejadas y los RVA dentro
del directorio de resultados de la prueba. La compact es_ES reducida carece de
`const_buff_types`. La constante está en el catálogo completo y en World.

## Validación del arreglo en Zone 411

- World conservó el PID 364 y la sesión de Zone 411. Las dos recargas CLR
  aplicaron la mecánica y el reset de los temporizadores activos del sandbox.
- La primera cuenta duró 30 segundos. El servidor ejecutó 49423 al expirar
  4840, envió el traslado y registró 1.799.999 ms de recarga. El cliente
  contestó con `CSTeleportEnded`. El usuario vio el icono en recarga y
  confirmó que podía moverse. El reset de la arena limpió el temporizador
  de 20297 para repetir en la misma sesión.
- La segunda cuenta se canceló con el botón tras tres segundos. `CSRemoveBuff`
  retiró el buff 97 de ese intento. El usuario confirmó que se cerró la
  ventana sin traslado y que el icono quedó disponible para volver a usarlo.
- Build Release correcto y 8.928 pruebas aprobadas. Las cinco pruebas nuevas
  cubren el rechazo de peticiones directas del éxito, la falta de destino
  y la cancelación por paquete aunque llegue después el vencimiento previsto.
