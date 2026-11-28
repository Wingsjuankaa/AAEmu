# Onda abisal y el alcance de Proyectiles de maná

26 de noviembre de 2026. Reporte #9 de AA10 r575. El reporte de Zone 129
registró la habilidad 14810 y describió que, con Mirada de serpiente, el
golpe solo llegaba a corta distancia.

## Variante que activa Mirada de serpiente

Mirada de serpiente (39012) aplica el buff 22958 durante 10 segundos. Tanto el
catálogo del cliente del sandbox como el cargado por World sustituyen
Proyectiles de maná (39007) y sus variantes ancestrales (39163 y 39166) por
Onda abisal (39013). El otro Proyectiles de maná (14810), que figura en el
reporte original, pertenece a otra especialización y queda fuera de la
sustitución. Onda abisal tiene 20 m en su ficha y usa el plot 3523.

## Prueba en la Zone 411

Como referencia, Proyectiles de maná sin Mirada (39007, timeline 48) golpeó
al espantapájaros 283. Con Mirada activa, World registró la sustitución y
los eventos de daño de Onda abisal. Los timelines 53 y 56 golpearon al
espantapájaros 282 con el 283 seleccionado. El 59 alcanzó al 283, al 284 y
al 285. El plot busca posibles objetivos frontales y aplica el daño en un
corredor cuya dirección depende del anclaje del plot. La selección del
jugador no fija esa dirección por sí sola.

Para probar el alcance, el usuario se situó de frente al espantapájaros 282
con el indicador del cliente cerca de 20 m. World registró la misma posición
del jugador antes y después de la prueba (555.8926, 501.80078). La posición
del dummy era (575, 511), a 21,207 m medidos en horizontal entre centros.
Los timelines 63, 64 y 67 de Onda abisal enviaron daño al 282, y el usuario
confirmó el impacto. Esta medición comprueba que el golpe llega al alcance
anunciado sin determinar su límite exacto.

En el sandbox no se reprodujo la limitación a corta distancia. Los lanzamientos
alineados al borde tampoco mostraron un fallo de alineación. La prueba con
varios dummies confirma que el objetivo seleccionado y los afectados pueden
diferir; por sí sola no mide la alineación visual de la animación. Se usó el
código existente y se conservó la sesión de la Zone 411 (1326550226). Queda
pendiente reproducir las condiciones originales de Zone 129.

Catálogo, posiciones y traza de combate en
`E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/mana-projectiles-9`.
