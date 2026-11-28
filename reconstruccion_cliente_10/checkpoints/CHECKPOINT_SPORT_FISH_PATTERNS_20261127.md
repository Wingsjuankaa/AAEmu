# Patrones de pesca deportiva en Zone 412

27 de noviembre de 2026, hora de Chile. Fork `rama_10` (`3e3a21dad`), con padre local `upstream/client_version/zone-10.0.2_r575` (`78533663d`). Prueba con la caña definitiva, el mismo banco de mar y el personaje Sandbox. Horas de los logs en UTC del día 28.

## Tirón hacia arriba

El salto nativo `21289` apunta al pescador. La respuesta del jugador es `21290`, Gran carrete. El arreglo `398c43ba9` sigue en la rama y registra los buffs del snapshot del jugador para que Zone los retire al caducar. Durante la prueba se leyó el estado nativo de Sandbox (objeto 273) con el lector existente y la DLL r575 de SHA-256 `8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`. Zone no tenía activo `2423` y el contador de restricción de objetivo valía 0.

| Prueba | Pez y parámetros | Movimientos después de picar |
| --- | --- | --- |
| Captura anterior, con carrete | Pez globo mediano `16482`, AI `4020` | Izquierda, izquierda, se aleja, se aleja, izquierda, derecha, izquierda, izquierda, izquierda. Cero saltos e inmersiones. Hubo también un ataque básico intercalado. |
| Control sin carrete, 01:22:32 | `13084`, AI `3280` | Izquierda, se aleja, salta, derecha, se sumerge. Prefijo exacto de una secuencia del compacto. A los 30 s se registró la salida `21616`. |
| Control con carrete, 01:24:17 | `13083`, AI `3261` | Se aleja, se sumerge, salta. Prefijo exacto de una secuencia del compacto. Hubo ocho notificaciones repetidas de combate antes del salto. Gran carrete hizo daño y la captura quedó disponible para recoger. |

El usuario vio salto e inmersión en ambos controles. Las tres trazas están en `E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/fishing-patterns-20261127`.

## Repetición y escape

`21099` es el movimiento de alejarse dentro de la secuencia. `21616` retira al pez y se observó en el control sin carrete. Los catálogos `3280` y `4020` comparten la misma lista de secuencias de movimiento. La captura de `4020` registró 64 reenvíos de objetivo, amenaza y entrada en combate. El control `3261` mantuvo la secuencia durante esos reenvíos, por lo que su sola presencia no demuestra un reinicio. La causa de los saltos ausentes en la primera captura queda abierta. Si vuelve a ocurrir con `16482`, conviene correlacionar el estado nativo del objetivo y los rechazos de skill con los pasos de `4020` para distinguir un salto rechazado de un cambio de secuencia.

El padre comunitario contiene `e295f20fc` para admisión en agua y respuestas del carrete de pesca normal. Ese cambio no modifica las secuencias de los peces deportivos. El reporte #6 describe requisitos de las cañas. La base habitual de reportes estaba detenida y se usó el checkpoint del reporte ya disponible.

Se restauró Pesca a 5.000 puntos, rango 0, en Sandbox. La sesión conservó World PID 618 y Zone 412 sesión 2196295150.
