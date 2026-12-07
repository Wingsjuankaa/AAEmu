# Primitivas archivadas sin admisión de colisión

Estado: integración de laboratorio, incremento 52. Rama `rama_10`.

El [lector raw de esfera y cilindro](portable-physical-simple-streams.v1.md)
conserva los streams nativos kind4/5 en el mismo propietario inmutable del
catálogo. La admisión de estos bytes no implementa sus finalizadores, consultas,
selección de collider ni registro en World. `NativeEligibility` sigue siendo
`Unknown`; no se habilita `ZoneLoaded`.

## Datos, presencia y etapa

`AA10DTA` mantiene versión 1 y sus cuatro filas de 64 bytes. Añade el
discriminador de fila **3: SimpleNative**, con un stream nativo autocontenido:

| Fila | Contenido | Lector |
| --- | --- | --- |
| 0 | Ausencia, fila íntegramente cero | Sin cuerpo |
| 1 | Stream nativo Box/Mesh aceptado previamente | Perfil estricto kind0/1 |
| 2 | Malla con geometría externa y procedencia | Perfil externo existente |
| 3 | Stream raw Sphere/Cylinder | Perfil raw kind4/5 |

Cada lector comprueba su discriminador y el kind del cuerpo. Cambiar la etiqueta
y recalcular el SHA del cuerpo no convierte una esfera en Box ni un Box en
primitiva raw. Las referencias al mismo chunk comparten cuerpo y objeto, con
validación del origen de cada slot. El stream debe tener el tamaño original
exacto; los overlaps conocidos se verifican contra el ledger y otros cuerpos.
Un stream kind4/5 malformado falla; no se reinterpreta como malla externa.

`Slot.Present` y `Physical(...).present` son verdaderos para estas primitivas.
`External(...).present` es falso. Los getters devuelven arrays por valor;
`Box64`, `SingleBoxTree` y `MeshHeader` conservan sus contratos anteriores.
No se añaden campos a `PhysicalBlob`, cuyo descriptor conserva 200 bytes en
linux/amd64. Este tamaño y la deduplicación describen almacenamiento del
formato; no miden el ahorro de RAM de una Zone funcional.

En V3, `DataKind=Embedded` significa que los datos fuente están archivados. La
nueva etapa **4: RawPrimitiveRuntimeUnknown** exige no presentar estos datos
como un descriptor de colisión finalizado. Se propaga al modelo compuesto si
alguna parte contiene una primitiva raw. La ausencia scoped del root no elimina
las geometrías de sus hijos.

La etapa es una clasificación con precedencia, no una máscara de capacidades:
si también hay geometría externa, se mantiene `PostRenderUnknown=2`. En ese
caso siguen pendientes tanto el finalizador de la primitiva como la etapa
externa. Los kinds y presencia de cada slot permiten observar ambos. Ningún
modelo con primitivas raw debe recibir `BlobStage=1`.

## Consulta y compatibilidad

El enumerador V3 detecta el kind4/5 presente y aumenta `UnsupportedSlots`.
Termina con error de cobertura y `Complete=false`, aunque el rayo esté lejos o
el presupuesto de hojas sea cero. No aumenta `SlotsAbsent`, no fabrica un Box
y no llama a un kernel de triángulos. Si antes evaluó una geometría admitida,
conserva sus hits parciales y sigue sin declarar cobertura completa.

Los loaders V1/V2 y `LoadPhysicalBlob` mantienen sus predicados anteriores.
Los paquetes V3 anteriores conservan sus bytes. Un lector anterior de DTA
rechaza el nuevo discriminador; no hay compatibilidad hacia delante implícita.
La compilación single sigue requiriendo su perfil de Node original; el perfil
compuesto continúa siendo un opt-in explícito.

## Evidencia y reproducción

`Scripts/RunAa10ZoneGoSimplePrimitivesProof.py` construye el módulo congelado y
ejecuta los productores y consumidores en Linux/Docker, sin servicios del juego.
El consumidor recibe sólo paquetes compactos, celda y oráculos; no monta CGFs.

- Los dos streams retail miden 156 y 176 bytes. Se prueban con sus SHAs
  esperados, bits raw, truncados, perfiles inválidos y accesores inmutables.
- Para probar el archivador se insertan estos streams en **CGFs sintéticos**.
  Sus payloads compactos miden 428 y 448 bytes. Esto prueba la conservación del
  stream; no demuestra que el CGF retail completo cumpla el perfil single o
  compuesto ni que esos modelos hayan sido registrados por el motor nativo.
- El productor recompila los paquetes retail de los incrementos 50/51 y exige
  sus SHAs anteriores. El consumidor repite la escena compuesta de siete rayos
  y 75.579 evaluaciones de hojas, además de regresiones anteriores.
- La revisión independiente prueba casos single y compuestos, ausencia scoped,
  rayos hit/miss, presupuesto cero y geometrías admitidas mezcladas con raw.
  Se ejecutan fuzz focalizado de payload y catálogo y `vet` del módulo.

La evidencia privada queda en `artifacts/zonego/simple-primitives-integration-proof`;
el dossier fuente de ambos Loads está en
`artifacts/zonego/native-navigation/physical-kind4-5-frontier`.
El desarrollo conserva los intentos fallidos. La aceptación consolidada debe
comprobar los manifiestos, SHAs, logs y revisiones, no sólo este documento.

Pendientes: finalizar descriptores kind4/5 con evidencia del motor, sus kernels,
binding de los modelos retail que usan esos streams y admisión/filtros World.
El mundo abierto completo, navegación, AI y RAM/CPU de cargas equivalentes
siguen abiertos en el objetivo de migración.
