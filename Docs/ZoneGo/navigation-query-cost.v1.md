# Navegación: espacio temporal acotado y medición de asignaciones

Fecha local: 2026-12-05. Optimización interna del perfil triangular existente.
ZG-006/007 siguen en progreso y ZG-008 no se acepta con este microbenchmark.

## Cambio en el worker

Antes, cada búsqueda construía vectores de costes, padres, enlaces y visitados,
una cola con registros duplicados de prioridades y resultados mediante append.
Incluso agotar pronto el presupuesto asignaba unos 43 KB.

`NavMesh.NewQuery()` crea un espacio mutable para un único propietario. Se
reutiliza en serie entre las consultas de un lote; no se crea por NPC ni se añade
al mesh inmutable compartido. `Registry.preparePaths` utiliza uno para todos los
actores del lote y no lo retiene después de planificar. No se crea una goroutine
o ticker por actor ni una cola global que bloquee otras sesiones.

La cola indexada contiene como máximo un registro por nodo; reducir una prioridad
actualiza su entrada. Se conserva el desempate por fila. Dos buffers almacenan
costes, enlaces entrantes, generaciones, posiciones de cola y heap. Sólo se
inicializan los nodos tocados; el cambio de generación invalida el estado anterior.
El wrap de generación limpia sus marcas antes de reutilizarlas.

Cada resultado tiene sus propios puntos, IDs y enlaces con tamaño exacto. No
referencia la memoria mutable del buscador: convertir la primera ruta a World
o modificarla no altera una ruta posterior. El enlace entrante permite reconstruir
el padre desde el grafo, sin guardar otro vector completo de padres.

El espacio de consulta pertenece a un único caller, se pasa por puntero y no debe
copiarse. Una segunda entrada concurrente devuelve `ErrQueryBusy`; consultas
distintas pueden compartir el mismo mesh. Para 1.547 nodos hay 37.128 bytes
lógicos de buffers por espacio, más cabeceras y redondeo del allocator.
Los buffers no crecen con el número de consultas ni con la cantidad de NPC.

La API de conveniencia `NavMesh.Route` sigue disponible. Crea su espacio temporal
si necesita buscar; los consumidores con muchas consultas deben reutilizar
`RouteQuery`. La optimización ya alimenta el movimiento retail del worker.

## A/B reproducible en Linux

```powershell
python -B Scripts/MeasureAa10ZoneGoNavigationCost.py --phase before
python -B Scripts/MeasureAa10ZoneGoNavigationCost.py --phase after
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcPath -WithRetailNavigation
```

El primer comando obtiene sólo seis archivos de producción del commit
`3c7f28ac0a7119397d4c8ca117f212211325cd10`, añade el benchmark común y compila el
baseline en un contenedor efímero. No restaura ni modifica el checkout activo.
El segundo utiliza los fuentes actuales y el mismo benchmark. Los contextos
filtrados medidos son de 40.960 y 51.200 bytes, con presupuesto de 128 KiB.
No se copia el repo completo, cliente, runtime ni SQLite.

Se usan dos inputs de la geometría `061_058`, los radios de los dos NPC del
[perfil observado por World](npc-path-world-proof.v1.md), y un caso que agota el
presupuesto de búsqueda. Los binarios de test son estáticos, compilados con la
misma imagen Go fijada por digest. Se ejecutan en contenedores Linux independientes,
no root, sin red, read-only, con 2 CPU, 64 MiB y `GOMEMLIMIT=48MiB`.

Cada fase tiene tres ejecuciones de 100 iteraciones por caso. Se conservan todos
los resultados, hashes de fuentes/binarios/inputs, firmas y logs. Las firmas
comparan puntos, IDs, enlaces, distancia, número de nodos visitados y error.
No basta con comprobar que ambas versiones devuelven alguna ruta.

El lote de 500 es una carga sintética de **500 trabajos sobre los mismos dos
inputs retail**, sin crear 500 NPC. Incluye crear el espacio de consulta una vez
por lote y conservar los 500 resultados; no se oculta ese coste en el warm-up.
La consulta individual reutilizada sí excluye construir el espacio ya preparado.

## Resultados

Asignaciones medidas por el runtime Go; no son memoria residente ni compromiso
privado del proceso. Medianas de tres ejecuciones:

| Operación | Antes | Después, reutilizando | Asignaciones antes → después |
| --- | ---: | ---: | ---: |
| Ruta NPC 8172 | 43.696 B | 192 B | 57 → 3 |
| Ruta NPC 11974 | 43.184 B | 104 B | 38 → 3 |
| Búsqueda que agota su presupuesto | 42.632 B | 0 B | 11 → 0 |
| Lote de 500 planificaciones, incluyendo espacio y resultados | 21.769.199 B | 164.176 B | 23.751 → 1.505 |

El lote reduce sus bytes asignados aproximadamente un 99,25 %. Su tiempo mediano
pasó de 61,085 a 55,472 ms en este host. Las tres ejecuciones fueron
61,921/60,614/61,085 ms antes y 55,184/55,679/55,472 ms después. Esta dispersión
y el alcance de la carga forman parte de la evidencia; no son garantías de
latencia para una Zone completa o una máquina distinta.

Las firmas son idénticas en las rutas individuales, en los errores y en los 500
resultados retenidos. Firma del lote:
`7707b68497b1d6fd744e18bbb69ada77e0e0ad031629ca0d7683698b760c06dd`.
La variante de conveniencia también baja la cantidad de asignaciones, pero no
obtiene el ahorro de bytes del espacio reutilizado.

Regresiones: decrease-key sin duplicados, límite de cola por nodos, presupuesto
agotado seguido de otra consulta, generación tras wrap, respuestas sin alias,
consultas concurrentes independientes y rechazo de un espacio ya ocupado.
Hay presupuesto de cero asignaciones para el error de búsqueda y como máximo
tres para los resultados de una consulta preparada, además del fuzzing.

Artefactos: `artifacts/zonego/navigation-cost/{before,after,comparison-latest}.json`
y seis logs de ejecución. Se retienen sólo dos binarios de test pequeños,
reemplazables, de aproximadamente 5,9 MB cada uno. Las primeras mediciones de
consulta individual también quedan registradas como informes iniciales.

## Alcance pendiente

Este cambio reduce basura temporal real del planificador utilizado por el worker.
No incluye geometría/catálogos permanentes, carga de la Zone, IA, combate, World,
DB, red ni población nativa equivalente. **No prueba un ahorro de RAM de una
Zone funcional, no acepta ZG-008 y no habilita ZoneLoaded.**

Continúan pendientes navegación mixta y entre bloques, colisión, selección de
objetivos/AI, activación y población completas y el A/B de todo el host. La
búsqueda actual aún recorre triángulos linealmente al localizar puntos; será
necesario medir y resolver ese coste para navegación a escala, conservando el
tratamiento de bordes y tolerancias.
