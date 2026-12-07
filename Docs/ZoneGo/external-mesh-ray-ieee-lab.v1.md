# Mallas físicas externas en el recorrido común de rayos

`ScanExternalMeshRayIEEELab` y `ScanFramedExternalMeshRayIEEELab` conectan la
[vista externa compacta](portable-external-physical-mesh.v1.md) al mismo kernel
de normales y triángulos que consume `PhysicalBlob` embebido. Una interfaz
privada proporciona count, vértices, triángulos, índices archivados y material.
Las APIs anteriores conservan sus firmas, gates y resultados.

La vista entrega índices efectivos ya remapeados y vértices compatibles con su
base de compacción. El kernel no aplica un segundo vertexMap ni otra resta de
base. TriangleMap se resuelve en el importador antes de leer índices/material
externos; el orden de faces y los triángulos repetidos se conservan.
No se fabrica un PhysicalBlob embebido ni un header físico para representar
los streams externos.

## Marcos y alcance

El recorrido local usa las mismas operaciones IEEE aceptadas: vértices
efectivos, normal por demanda y hoja Ray/Triangle. El recorrido enmarcado usa
un `PhysicalFrameIEEE` explícito, proyecta el rayo a local y devuelve punto y
normal exteriores. Mantiene contadores de candidatos de hoja y callbacks
exteriores separados; un error de proyección posterior no declara éxito.
Los presupuestos y la interrupción del visitor conservan la semántica del
recorrido anterior, incluido stop en el último candidato.

Estas APIs no escogen un Node ni aplican su matriz. No acreditan admisión
nativa, surfaces, filtros, hit final de World o una entidad física viva. El
[contrato de carga simple compilada](native-cgf-node-transform-binding.v1.md)
cierra por separado la ausencia de una transformación Node adicional y los
gates que omiten dos reprocesadores concretos. No demuestra inmutabilidad
total de CMesh: quedan los consumidores posteriores `3002fc40` y renderer
virtual `+60`, condicionado por `+178`. La coincidencia con cualquier CMesh
mutable runtime mantiene esa dependencia, además de carga fresca, configuración
y ausencia de sustituciones. La API consulta la geometría archivada explícita.
El binding de Node y los formatos V1/V2 no se relajan.

## Validación del importador y la integración

El importador usa un buffer propio: para shield son 5.630 bytes (32 de
envelope tipado y 5.598 de payload). Retiene descriptores/hashes de procedencia
por valor y no conserva un puntero al CGF completo, normales visuales, UV o
tangentes. El importe es tamaño serializado del buffer, no heap/RSS o ahorro
de una Zone funcional.

Las cinco pruebas del autor cotejan 74 triángulos reales, 24 negativos,
truncados, ownership, remapeos, materiales y compacción por vista. Su fuzz de
4.867 ejecuciones se conserva como smoke limitado. La revisión independiente
de ese componente se archiva sin modificarla.

`python Scripts/RunAa10ZoneGoExternalMeshProof.py` construye el módulo desde
HEAD47 y siete overlays explícitos: seis Go y dos nuevos registros de fuzz
en `test.sh`. Pasa el build del módulo y 22 focalizadas sin saltos, con vet
y fuzz de consultas externas de 127.253 ejecuciones. No se repite el fuzz del
importador ni la batería general; hay 50 targets registrados.

Un generador independiente parte del CGF original y de su proyección CMesh,
verifica SHA y mapas, y reutiliza los intérpretes de normal/hoja/frame sin Go
ni ejecución de DLL. Nueve consultas con tres marcos explícitos (identidad,
rotación/posición/escala2 y escala−2) verifican 666 evaluaciones y 12 candidatos.
Se comparan índice físico/externo, material, normal, words de hoja, fracción
derivada, punto y normal exterior. World→local conserva ambos redondeos.

Las regresiones revalidan los corpus embebidos existentes:

- 120 consultas locales y 304 candidatos.
- 180 consultas enmarcadas y 381 candidatos.
- Tres rayos de la escena, 32.013 evaluaciones y 15 candidatos; siguen
  incompletos por diez referencias pendientes.

Los sintéticos nuevos comprueban base de compacción distinta de cero, uso
único del mapa, face/material repetido por triangleMap, errores de perfiles y
zero-value, límites/stop y error de proyección. El recorrido externo válido
verifica cero asignaciones y consultas concurrentes sobre la misma vista.

El proceso de pruebas monta el CGF en sólo lectura para la importación offline;
las consultas usan después la vista compacta. No se afirma todavía un loader
de pack externo independiente del CGF ni un formato de catálogo ampliado.
La caché del consumidor vive en RAM efímera y los cálculos se ejecutan sólo
en Linux/Docker.

Se conservan dos errores iniciales del coordinador: una fixture utilizó un
helper limitado a `*testing.T` desde `testing.TB`, y el wrapper omitió el alias
SHA singular del corpus enmarcado previo. Se corrigieron fixture/orquestación;
los intentos están registrados y no se identifican como fallos numéricos de
producción.

Evidencia en `artifacts/zonego/external-mesh-proof` y cierre
`artifacts/zonego/accepted-increment-48`. El catálogo y escena mantienen
84 brushes con geometría, 22 de ausencia inicial y diez pendientes. Integrar
el Node, el pack tipado y el binding compuesto sigue siendo trabajo necesario.
No se cambian servicios de juego, colisión World, AI ni ZoneLoaded.
