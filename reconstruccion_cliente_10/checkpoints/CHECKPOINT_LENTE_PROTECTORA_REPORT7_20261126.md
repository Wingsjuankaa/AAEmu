# Lente protectora y absorción de daño

26 de noviembre de 2026. AA10 r575, reporte #7. El reporte original indica
que al pulsar Lente protectora no aparecía el escudo. La copia de la cola
registra Zone 129. MySQL del servidor habitual estaba detenido.

## Contrato verificado

La SQLite completa, la compact montada en World y la compact es_ES concuerdan.
Lente protectora 10153 pertenece a Hechicería (7), requiere nivel 10 de esa
rama y tiene 1.500 ms de lanzamiento base. El efecto 68337 es
`ExtendChargeEffect` 1 y crea o recarga el escudo 95. Su reserva se compone
de la potencia mágica, el componente de nivel y un 5 % del maná máximo.
El buff dura 40.000 ms y usa absorción por cantidad.

## Prueba de la aplicación

El usuario activó Hechicería y lanzó la habilidad sobre `Sandbox` desde el
cliente español. El timeline 40 creó el buff 95 con 2.715 puntos de carga.
El usuario confirmó que veía el escudo.

El primer golpe controlado por el comando GM `damage` usó al propio
personaje como atacante. Restó 500 PV con el escudo todavía presente y no
emitió actualización de su carga. Ese personaje tenía 693 por mil de
penetración de escudos, por lo que el golpe no servía para aislar la
absorción. Se habilitó un golpe ambiental de 500 puntos en la API local del
sandbox. La sonda usa la ruta normal `ReduceCurrentHp` y registra PV y carga
antes y después.

Las observaciones se guardaron en
`E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/lente-protectora-7`.

## Medición de la absorción

| Caso | Daño ambiental | PV antes | PV después | Carga antes | Carga después |
| --- | ---: | ---: | ---: | ---: | ---: |
| Referencia | 500 | 36.467 | 35.967 | — | — |
| Lente protectora activa | 500 | 36.467 | 36.467 | 2.715 | 2.215 |

El segundo lanzamiento en cliente fue el timeline 41. World creó el buff 95,
instancia 129, y envió a Zone411 `WZBuffUpdated` con carga 2.215. El escudo
absorbió exactamente los 500 puntos. La sonda se aplicó con Hot Reload 14 → 16
en World PID 364, con la misma sesión de juego. Pasaron 8.930 pruebas.

El síntoma de falta de escudo sigue pendiente de reproducir con las condiciones
del reporte original en Zone129. En Zone411 se verificaron aplicación y
absorción con el cliente español y la especialización Hechicería activa.
