# Offset XY de áreas sin duplicar los puntos

Fecha: 2026-12-06. La API de laboratorio
`AreaBlock.ContainsArchivedModifierOffsetIEEE(row, point, offset)` añade los
dos float32 del offset a cada vértice antes de construir bbox y evaluar cruces.
El punto consultado pertenece a ese marco explícito; no se le resta el offset.
Z, Height, MinZ y MaxZ conservan sus valores archivados. El contexto se pasa
por valor y no conserva un buffer trasladado ni estado mutable en AreaBlock.

La secuencia procede de los lectores originales de bloques y la copia de
puntos cerrados en [el contrato](native-area-query-contract.v1.md). Mantiene
el [perfil IEEE declarado](archived-area-query-ieee-lab.v1.md): operaciones
float32 separadas y subnormales preservados; no acredita MXCSR retail ni el
origen real de una instancia. El caller todavía debe cerrar ese origen y su
conversión de coordenadas. No asigna IDs, elige áreas ni habilita física/AI.

## Redondeo y validación

Restar el offset sólo al query falla en un caso concreto: un rectángulo con
X en [-0,0001; 0,0001], trasladado 16.384 unidades, tiene ambos extremos X
iguales a 16.384 después de las sumas float32. El bbox se colapsa y el query
es exterior. El atajo de restar 16.384 al query obtiene X=0 y lo declara interior
en el rectángulo archivado. El test conserva ambos resultados y la anchura cero.

La API raw anterior no añade siquiera +0: esa operación puede cambiar el signo
del cero. La API offset siempre realiza las dos sumas, incluso con offset cero;
Z no se suma. Se verifican ceros con ambos signos y subnormales por sus bits.

La revisión independiente encontró que preparar los puntos después del gate Z
ocultaba un overflow de la representación trasladada si el query estaba fuera
de altura. La corrección prepara/valida el bbox trasladado antes del gate Z
sólo en la API offset; la API raw conserva su orden anterior. El rechazo de un
intermedio no finito sigue siendo una restricción adicional del laboratorio,
no un comportamiento de errores nativo demostrado.

## Evidencia y límites

Se comparan 175 consultas de cinco polígonos, cinco offsets y siete puntos con
una representación materializada mediante las dos sumas del loader y consultada
por la API raw anterior. Es una prueba diferencial del adaptador, no un oráculo
capturado del juego. Hay casos de varios modifiers con longitudes de nombre y
alturas distintas, contexto inválido, overflow dentro/fuera de Z, inmutabilidad,
16 contextos concurrentes y cero asignaciones. No hay una copia de puntos por
contexto. El trabajo por consulta sigue siendo O(n), con bbox y cruces calculados
sobre el buffer compartido; no es todavía un índice espacial de producción.

El pase final incluye tests/vet de todo el módulo y dos fuzzers de cinco segundos:
162.313 casos del adaptador y 197.600 de la API raw modificada por la refactorización.
El primer borrador había pasado 159.383 casos antes del hallazgo de orden de
validación; ese número no se atribuye a la versión final. Se conservaron sus logs.

El worker `81f65eef...` pasó build, ocho sesiones TCP, comparación retail de las
tres entradas de áreas y regresión de rutas/NPC en World privado. Esa escena
ejercita la ruta existente, no esta API todavía sin callers. World sigue en
`46ceadb8...`; no se emite readiness de gameplay. Evidencia:
`artifacts/zonego/native-navigation/area-query-offset`.

El nuevo marco numérico no prueba equivalencia de una instancia completa:
siguen pendientes origen/offset operativo, MXCSR, selección/IDs de área,
geometría física y AI. No se extrapola su benchmark a RAM de una Zone.
