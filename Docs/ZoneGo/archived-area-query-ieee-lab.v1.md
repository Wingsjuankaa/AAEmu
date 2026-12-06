# Consulta de un modifier archivado: perfil IEEE de laboratorio

Fecha: 2026-12-06. La API `AreaBlock.ContainsArchivedModifierIEEE(row, point)`
consulta un modifier concreto en coordenadas archivadas. El perfil declarado es
`laboratory-ieee754-f32-rne-preserve-subnormals-v1`; no acredita el estado MXCSR,
FTZ/DAZ ni excepciones del proceso retail. No tiene callers en el worker.

Parte del [contrato original cerrado](native-area-query-contract.v1.md): copia
de XYZ y orden, gate Height, rango Z inclusivo, bbox XY semiabierto y ray crossing
en el orden de operaciones float32 observado. Las conversiones explícitas fijan
los pasos de redondeo; no se usa float64 ni se contraen en una expresión FMA.

El bbox usa semillas ±9.999.999 y sustituye cada extremo en igualdad, como el
helper original; los empates de ceros conservan el último punto en ambos extremos.
No se reutiliza RecordBounds, que es un diagnóstico con otro criterio de ceros
y de inicialización. La consulta recorre el buffer privado sin copiar nombres,
puntos o crear un cache mutable. Calcula el bbox y luego los cruces: coste O(n),
sin almacenamiento adicional por punto. Es una primera primitiva, no un índice
de búsqueda espacial del mundo.

Rechaza fila inválida, entrada no finita e intermedios aritméticos no finitos.
El último rechazo es una restricción adicional explícita del laboratorio, no
una política de errores demostrada del nativo. No repara polígonos degenerados,
cambia su orden ni introduce una aceptación por distancia.

## Coordenadas y cobertura

El loader original suma offset XY en float32 a cada vértice antes de construir
el bbox y consultar. Restar ese offset solamente al query no demuestra la misma
secuencia de redondeo. Esta API no acepta equivalencia con una instancia
trasladada; un futuro adaptador debe cerrar esas operaciones sin modificar el
buffer compartido. Tampoco aplica reglas de selección entre áreas solapadas,
MissionType, IDs de edificio, suelo, física ni transitabilidad.

## Validación

Pasan 47 vectores propuestos desde instrucciones verificadas: 30 XY, 11 Z y 6
bbox. Son entradas sintéticas con resultados derivados del análisis, no capturas
de ejecución nativa. Tres bbox artificiales sólo prueban el helper privado;
la API pública siempre usa el bbox construido desde su modifier.

Se probaron negativos, overflow, subnormales, inmutabilidad, consultas
concurrentes y cero asignaciones. `FuzzArchivedModifierIEEE` pasó 209.383 casos
en cinco segundos. El benchmark de un fixture sintético de cinco puntos obtuvo
0 B/op y 0 allocs/op; su tiempo no es una medida de carga de NPC o Zone.
La [revisión independiente](area-query-review.v1.md) no identificó bloqueos
para este perfil y comprobó los 47 vectores como float32.

La integración repite tests y vet de todo el módulo, build del worker, smoke
de ocho sesiones, cotejo completo de áreas y movimiento con rutas/terreno real
en World privado. El pase general de 36 etapas anterior permanece como
predecesor: esta validación focalizada no se presenta como otra ejecución
general de 36 etapas. El movimiento real prueba regresión de la ruta existente;
no ejercita la nueva API ni acredita consultas waypoint nativas.

La integración terminó verde en seis etapas focalizadas. El worker construido
es `sha256:00bcd1d14a1c20b2028ed2561fdb1dbde315a825a23b1f391eb581c51442271f`.
El primer ejecutor de smoke usó un argumento incorrecto y se conservó como fallo
de orquestación; se corrigió al argumento real y se completaron smoke, áreas y
rutas sin repetir los tests/vet/build que ya habían pasado. Evidencia:
`artifacts/zonego/native-navigation/archived-area-query`, `area-query-review`
y `area-query-acceptance`. No se habilita gameplay ni se mide RAM de una Zone
funcional con esta consulta.
