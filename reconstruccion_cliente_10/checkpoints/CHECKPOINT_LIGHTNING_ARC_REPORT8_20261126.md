# Arco de rayos y relanzamiento tras cancelar

26 de noviembre de 2026. AA10 r575, reporte #8. Se usó la copia de auditoría
del reporte efectuado en Zone 129. MySQL del servidor habitual estaba detenido.

## Contrato y corrección existente

Arco de rayos 10670 pertenece a Hechicería. La compact montada en World y la
compact del cliente es_ES indican 3.200 ms de lanzamiento, 12.000 ms de
recarga, 23 m de alcance y plot 279. El plot tiene una fase de casteo y una
posterior de disparo. Los efectos visuales de preparación preceden el disparo.

El historial local identifica el cambio comunitario `f8ab434b5` (PR #1790,
20 de octubre de 2026). Está en el padre r575 y es ancestro de `rama_10`.
Antes del cambio, el cierre del plot armaba recarga incluso al cancelar. El
código actual devuelve la recarga si el plot termina antes del disparo y
la conserva cuando el lanzamiento se completó. Esa era una causa suficiente
para el bloqueo descrito. La sesión original carece de una traza del casteo.

## Reproducción en Zone 411

Hechicería activa y `ignorecd false`. El cliente español lanzó contra el
espantapájaros ObjId 283. Al moverse, el cliente envió `CSStopCasting` con
el timeline del plot 44. World respondió con `SCPlotCastingStopped`,
`SCPlotEnded` y `SCSkillCooldownReset`. En ese mismo segundo recibió y
aceptó un nuevo lanzamiento de 10670 como timeline 45. El segundo intento
también se canceló antes del disparo, con la misma secuencia de limpieza.
El usuario confirmó que pudo relanzarlo.

Al completar los timelines 46 y 47, Zone411 recibió `WZUnitDamaged` de
10670 sobre el mismo objetivo. El usuario vio daño y el icono en recarga.
Estos timelines cerraron sin `SCSkillCooldownReset`. World conservó el PID
364 y la Zone su sesión. La reparación comunitaria ya estaba cargada
antes de la prueba. Queda pendiente la comprobación en el servidor habitual.

Los datos del catálogo, el plot y la traza se guardaron en
`E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/lightning-arc-8`.
