# Bola de fuego y su cadena de tres impactos

26 de noviembre de 2026. AA10 r575, reporte #11. El reporte de Zone 179
registró que Game rechazaba 24894 como habilidad no aprendida tras lanzar
Bola de fuego (10752).

## Cambios incorporados

Target `rama_10` en `3e3a21dad`, con el padre
`upstream/client_version/zone-10.0.2_r575`. Los commits comunitarios
`722cdbfeb` (#1789) y `f8ab434b5` (#1790) ajustaron la ventana de
continuación de habilidades con casteo y preservaron el proyectil ya lanzado
al aceptar la siguiente habilidad. El commit del fork `557201cb5` habilita la
continuación del combo con casteo desde la confirmación del disparo.
La build probada incorpora ambos aportes.

## Verificación en Zone 411

Hechicería activa y Bola de fuego base aprendida. La ficha r575 indica
1.000 ms de casteo para 10752 y casteo instantáneo para 24894 y 24895.

El usuario confirmó el funcionamiento con el cliente español. Entre las
23:20:42 y las 23:20:48 UTC, Zone 411 registró cinco secuencias de daño
10752 → 24894 → 24895 sobre el mismo espantapájaros, ObjId 275. Corresponden
a los timelines 10–24. La prueba utilizó World PID 586 y sesión Native
3018731587. El servidor ordinario queda pendiente de validar en Zone 179.

El catálogo y la traza se guardaron en
`E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/fireball-11`.
