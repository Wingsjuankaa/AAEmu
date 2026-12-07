# Índice compartido de registros compilados de celda

Perfil de laboratorio `compiled-placement-records-types-1-9-v1`, sobre un
`CompiledObjectCell` ya verificado. Conserva registros archivados, referencias
y patrones de bits; no crea objetos runtime, colliders ni poses mundiales finales.

## Contrato original y límites del perfil

El despachador `30225050` de `cry3dengine_dedicate.dll` original, SHA256
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`,
avanza 128 bytes para tipo1 después de la palabra tipo de cuatro bytes.
`_LoadDecal`, `30222f10`, avanza 111 bytes después de esa palabra para tipo9.
Los exports `engine-e8d62daf75` y `engine-3ff3712617`, con instrucciones
cotejadas contra el PE, son autoridad de longitudes y offsets. Véase el
predecesor `native-compiled-object-placement.v1.md`.

| Tipo | Registro completo | Body raw nativo | Referencias |
| --- | ---: | ---: | --- |
| 1, brush | 132 bytes | 128 bytes | material int32 raw+115; StatObj int32 raw+123 |
| 9, decal | 115 bytes | 111 bytes | word uint32 raw+107: índice material low24, otros bits high8 |

El índice portable admite únicamente esos dos tipos. Un tipo diferente,
palabra parcial, registro truncado o byte sobrante dentro de cualquier payload
rechaza el perfil completo. No intenta deducir tamaños de otros tipos que el
despachador nativo sí conoce. EOF del archivo, tablas y árbol son responsabilidad
del contenedor estricto; cada payload debe cerrarse además exactamente con registros.

Las referencias brush no negativas deben estar dentro de sus tablas respectivas.
Los negativos se conservan exactamente, incluidos valores distintos de -1:
el consumidor nativo comprueba el signo antes de indexar. No se inventa un modelo,
material o sustituto cuando falta una referencia. Un material negativo tampoco
prueba que el objeto runtime carecería de su material propio. El índice de decal
es siempre low24, aun si el word completo tendría signo negativo; su high8 no se
descarta ni se convierte en ausencia. El rechazo de referencias fuera de tablas
es validación portable de seguridad, no una afirmación sobre cómo se comportaría
un nativo ante un archivo inválido.

## Ownership y APIs

`IndexCompiledPlacements(cell)` realiza dos recorridos. El primero valida todos
los payloads y cuenta registros. Sólo después asigna el índice exacto y lo llena
en el segundo recorrido. Ante error devuelve `nil`; no publica un prefijo válido
cuando falla un nodo posterior.

`CompiledPlacements` retiene un puntero privado al contenedor y dos uint32 por
registro: nodo y offset relativo a su payload, incluido el typeword. Son **8 bytes
por registro**; no duplica payload, nombres ni el índice de nodos de 12 bytes del
contenedor. Los presupuestos de 64 MiB, 100.000 nombres por tabla, 200.000 nodos
y 64 niveles se heredan del contenedor. Las longitudes mínimas conocidas acotan
el número de registros dentro de ese presupuesto; no hay crecimiento geométrico
de capacidad ni un slice temporal de todas las proyecciones.

| API | Resultado |
| --- | --- |
| `RecordCount`, `IndexBytes` | cantidad y bytes exclusivos del índice de registros |
| `Record(row)` | metadata por valor: nodo, offset en payload, offset de archivo, tipo y longitud |
| `Brush(row)` | seis bounds words y doce transform words originales, más ambos índices int32 |
| `Decal(row)` | word de material completo, índice low24 y byte high8 |
| `ReadRecordAt` | copia a memoria del caller; offset relativo al registro completo |
| `ReadRawAt` | copia a memoria del caller; offset relativo al body tras el typeword |

Los doce `TransformBits` de brush son exactamente raw+67..114. Se conservan
ceros con signo, subnormales, infinitos, payloads NaN y cualquier otro word sin
convertir a float ni aplicar offsets de celda. Tampoco se alteran los bounds
archivados. Los bytes todavía sin campos tipados siguen disponibles mediante
los lectores raw; los nombres de 260 bytes se consultan en el contenedor original.

Las proyecciones son valores independientes y ningún accessor devuelve un slice
al buffer privado. Pedir una proyección de otro tipo o un índice inválido produce
`ErrCompiledPlacements`. Los lectores no asignan memoria; copian lo disponible
y retornan `io.EOF` si el destino pide más. Un destino vacío en EOF es válido;
offsets negativos o mayores que la longitud son errores. Las lecturas simultáneas
no modifican el contenedor ni el índice.

## CLI archivada

```text
zoneplacements --cell /fixture/object.dat --sha256 <SHA256 esperado>
```

Verifica primero el contenedor y el perfil completo antes de escribir JSON.
Emite conteos, SHA y tamaño de entrada, bytes separados para ambos índices,
nombres raw una sola vez y cada registro en streaming. `raw_sha256` cubre el
body posterior al typeword, igual que la observación Python independiente.
Los offsets JSON `offset` y `payload_relative_offset` apuntan al typeword.

Brush publica índices con signo y `matrix12_words`; decal publica
`material_word`, `material_low24` y `material_high8`. La salida usa enteros de
bits, no números float que perderían signos o NaN. No interpreta decals como
geometría física ni carga archivos StatObj/material a partir de esas referencias.

## Validación focalizada Linux

Fuentes Go congeladas antes y después: snapshot completo de 138 archivos de
fuente/módulo sin diferencias. Imagen fijada:
`golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280`.
Docker sin red, rootfs read-only, módulo read-only al probar, CGO deshabilitado,
toolchain local, 2 CPU y 1 GiB; cache de compilación compartido autorizado.

- Tests focalizados Geometry y vet de Geometry/CLI: exit0.
- Negativos: todos los prefijos incompletos de ambos tamaños; tipos desconocidos
  y word completo distinto aunque su byte bajo sea 1; referencias positivas
  fuera de tablas; último nodo inválido tras uno válido; material low24 inválido;
  tabla material vacía para decal; índices, tipos y offsets inválidos.
- Positivos: negativos brush originales, high8 de decal, orden multinodo,
  bytes desconocidos, bits no finitos, inmutabilidad, lecturas concurrentes y
  cero asignaciones de accessors.
- `FuzzCompiledPlacements`, presupuesto 5s y dos workers: 162.225 ejecuciones,
  sin fallos; el reporte del motor cerró a 6s.
- `BenchmarkCompiledPlacementReads`: 18,20 ns/op, 0 B/op y 0 allocs/op para el acceso
  sintético combinado Brush+ReadRawAt. Es un microbenchmark local de lector;
  no mide throughput de Zone, RSS o memoria funcional de escenas.

Fixture existente donor406:
`worlds/instance_training_camp_1on1_ga/cells/000_000/client/object.dat`,
44.680 bytes, SHA256
`29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819`.
La CLI coincide registro a registro con
`compiled-object-placement/prefix-observation.v1.json`, incluidos SHA raw,
referencias y los doce words: 285 nodos, 48 nombres, 181 registros
(116 brushes y 65 decals). Índice de registros 1448B e índice de nodos compartido 3420B.
Esos tamaños son almacenamiento modelado de índices, no RAM del proceso o de Zone.

Los negativos CLI de SHA incorrecto y celda válida con tipo2 rechazan con
exit1 y cero bytes stdout. Evidencia propia, sin sobrescribir pases anteriores:
`artifacts/zonego/compiled-placement-records/run-20261207T003614Z/`.
La integración del coordinador también pasó en target scratch, UID 65532,
con imagen `sha256:ebd55e15ca0d0f9137278784a1b25b5a4cdda7175c9e6986b665ce56c894a2f6`:
dos procesos producen exactamente el mismo JSON, cotejo completo de 181 registros,
cinco negativos del verificador y SHA incorrecto rechazado. Su evidencia está en
`artifacts/zonego/compiled-placements/proof-latest.json`; el SHA de salida coincide
con el pase focalizado propio. La validación conjunta del módulo corresponde al
coordinador.

## Gates mantenidos

El índice no aplica la traslación que `_LoadBrush` añade a algunas entradas,
no muta el buffer temporal como `_LoadDecal`, no resuelve la pose final ni
reproduce gates de capa/configuración. Una referencia válida no demuestra que
el objeto nativo llegue a instanciarse. Materiales, partFlags, StatObj/CGF,
registro de collider y kernels físicos conservan sus contratos pendientes.
No se anuncia `ZoneLoaded` ni se activa navegación desde esta API.
