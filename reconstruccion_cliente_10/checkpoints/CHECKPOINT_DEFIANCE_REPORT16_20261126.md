# Defiance y recarga de seis minutos

26 de noviembre de 2026. AA10 r575, reporte #16. La descripción original se
consultó en la copia de la cola de auditoría. MySQL del servidor habitual
estaba detenido. El reporte original se hizo en Zone 179.

## Primera reproducción en Zone 411

El modo GM de cooldown se dejó en `false`. Se aplicó a `Sandbox` el
aturdimiento r575 913, de 60 segundos, con el espantapájaros seleccionado
como fuente. Defiance 39036 se lanzó mientras World rechazaba el movimiento.
La habilidad quitó el aturdimiento, el usuario pudo moverse y la recarga
desapareció. El log muestra `SCSkillCooldownReset` dentro del mismo timeline.

## Causa y cambio

La SQLite completa, la compact usada por World y la compact es_ES coinciden.
Defiance tiene 360.000 ms de recarga, disipa el tag 6 de aturdimiento y aplica
la inmunidad 22968 durante 1.000 ms. El efecto oculto 22969 mantiene la ruta
de reinicio al morir. Su trigger `started` aplica 23739, que tiene
`alive_not_applicable=true` y reinicia 39036 al iniciar. Ese efecto también
permite recuperar la recarga si el personaje muere justo al usar Defiance.

El servidor cargaba `AliveNotApplicable` del catálogo y aun así admitía
23739 sobre el jugador vivo. Su callback iniciaba el reinicio en ese momento.
`Buffs.AddBuffCore` ahora respeta la restricción para aplicaciones de World
antes de insertar el efecto y sus callbacks. Las réplicas que vienen de la
Zone nativa conservan su admisión en origen.

Las capturas del servidor y las filas del catálogo se guardaron en
`E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/defiance-16`.

## Validación tras la corrección

- Se volvió a aplicar 913, instancia de buff 125. El log confirmó que el
  aturdimiento bloqueaba el movimiento y que Defiance lo retiró en el
  timeline 38, varios segundos antes de que expirara.
- La inmunidad apareció y se retiró un segundo después. El efecto oculto
  22969 seguía activo a los siete segundos. El usuario confirmó que recuperó
  el movimiento y que el icono inició la recarga. El timeline ya no envió
  `SCSkillCooldownReset`.
- El arreglo se aplicó con Hot Reload 13 → 14. World conservó el PID 364,
  el personaje el ObjId 273 y la Zone 411 su sesión nativa.
- Build Release correcto y 8.930 pruebas aprobadas. Las dos pruebas nuevas
  comprueban que el efecto 23739 conserva la recarga en un personaje vivo y
  que su callback la reinicia si el receptor está muerto.

La confirmación en cliente corresponde al sandbox. La prueba del reporte
en la Zone 179 del servidor habitual queda pendiente.
