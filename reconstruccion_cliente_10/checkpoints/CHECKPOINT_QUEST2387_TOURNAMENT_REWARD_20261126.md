# Rumbo al torneo y recompensas elegibles en doodads

Fecha 2026-11-26. Rama rama_10, cliente AA10 r575. Reportes 10 y 19.

La misión 2387 se reporta en el doodad 14178. La full, el montaje ordinario y la compact es_ES suelta coinciden. El componente Reward 10264 contiene los actos selectivos 3682, 3683 y 3684, que conceden los ítems 47982, 47983 y 47984. El flag Selective de la misión corresponde a la evaluación de objetivos alternativos y vale falso en este caso.

DoodadFuncQuest ejecutaba la entrega directamente con selección 0. El loader numera las tres opciones desde 1. Por eso se podían ejecutar las recompensas fijas y completar la misión sin entregar ninguna caja. El flujo de UI nativo presenta los ítems en el diálogo y envía la opción elegida al confirmar. La apertura por doodad se recuperó del contrato SCDoodadCompleteQuest 0x193 y la selección llega por CSCompleteQuestContext 0x118.

El servidor abre el diálogo al interactuar con un doodad de reporte si la misión tiene un acto elegible en la etapa Reward y está lista para entrega. Valida la selección antes de disparar el evento de reporte. Cada acto de entrega por doodad filtra el ID de misión además del template del actor, lo que separa misiones simultáneas que se entregan al mismo elfo. Las recompensas fijas mantienen el flujo de entrega anterior.

## Validación

En Zone411 se creó un actor temporal 14178 y se preparó la misión 2387 en Ready mediante comandos GM en el personaje Sandbox. La prueba cubrió la entrega y la selección, desde ese punto del recorrido.

- El usuario confirmó que se mostraron tres cajas. La misión seguía Ready y el inventario no había recibido ninguna.
- Al confirmar la segunda opción, el log registró Selected 2 y SCQuestContextCompleted. El diferencial del inventario fue 47983 ×1, 23633 ×1 y 18791 ×5. Las cajas 47982 y 47984 mantuvieron su cantidad.
- Hot Reload subió de 2 a 5 en el mismo World PID 364. El actor temporal fue retirado al finalizar. El personaje conservó la recompensa de su prueba.
- Build Release correcto y 8.915 pruebas aprobadas, incluidas la selección exacta de índices de la 2387 y la entrega fija de la 2388.

Evidencia local en E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/quest2387. La aceptación en el servidor ordinario de los reportes 10 y 19 queda pendiente de desplegar el código y repetir allí.
