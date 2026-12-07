# Matrices archivadas → pose brush → marco físico, v1

La integración numérica enlaza los 116 brushes de la celda original de
`instance_training_camp_1on1_ga` con la extracción de pose Engine y la composición
de marcos Physics. Se valida en Linux/Docker; no crea entidades de World ni
resuelve la admisión física de cada modelo.

## Fuente y offsets

Celda SHA-256 `29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819`:
181 registros, 116 brush y 65 decal. El registro brush completo mide 132 bytes:
tipo de cuatro bytes seguido de cuerpo de 128. La matriz empieza en **cuerpo+67,
registro completo+71**. La prueba contrasta los doce words leídos por `Brush`
con `ReadRecordAt(..., 71)` y con un parser Python independiente.

Los orígenes de celda `(0,0)`, `(1,-2)` y `(-3,2)` son fixtures explícitas. El
llamador suma una sola vez `(float32(cellX<<10), float32(cellY<<10), 0)` a las
traslaciones archivadas. `ExtractBrushPoseIEEELab` recibe esa matriz desplazada
y copia sus traslaciones; no vuelve a sumar el origen. La celda compartida y sus
words originales permanecen intactos.
El lector original suma también +0 f32 a Z. Una prueba sintética adicional
discrimina el cambio de -0 archivado a +0; omitir esa suma pasaba en los datos
de esta celda, que no contenían traslación Z igual a cero. La revisión encontró
esa omisión en la primera fixture y se corrigió en generador y consumidor antes
de la aceptación, conservando el primer resultado en el historial.

## Receta numérica y comparación

El generador `artifacts/zonego/brush-pose-proof/derive-placement-pose-vectors.py`
usa el parser de registros independiente y los intérpretes de instrucciones
PE ya verificados de Physicalize, Matrix→Quaternion y composición/proyección de
marcos. No usa Go para producir los resultados esperados ni ejecuta las DLL.
Se conservan las limitaciones de CRT suministrada, redondeo RNE y MXCSR/loader
no observados del [componente de extracción](brush-pose-ieee-lab.v1.md).

Para cada uno de los 348 casos se cotejan en bits:

- Matriz original y matriz desplazada por el llamador.
- Posición, quaternion, escala, longitudes de columnas y diagnósticos.
- Quaternion y trece words del marco compuesto.
- Rayo local→world, world→local y contacto local→world: 1.044 proyecciones.

La parte suministrada usa posición cero, quaternion identidad y escala igual
a la escala extraída, ya incorporada según la convención runtime. Corresponde
a la receta numérica inicial simple, sin multiplicar de nuevo la escala de
entidad. No afirma que cada modelo haya pasado los getters, flags, materiales
y demás gates que permiten crear esa parte en el motor original.

En esta celda las 348 evaluaciones satisfacen la comparación de longitudes de
columnas; aparecen ramas trace, X y Z. El corpus sintético del autor cubre
también Y, empates, columnas distintas, shear, diagnóstico de escala y errores.
El paso world→local conserva el segundo redondeo; no se presume una ida y vuelta
exacta a los bits iniciales.

## Validación

`python Scripts/RunAa10ZoneGoBrushPoseProof.py` construye el módulo desde HEAD44
y cuatro overlays explícitos: los dos fuentes del componente, esta integración
de prueba y el registro de su fuzzer en `scripts/test.sh`. El trabajo paralelo
del catálogo V2 queda fuera de ese contexto. Pasan el build del módulo, seis
pruebas focalizadas sin saltos y `go vet`. Se cotejan además los 1.803 vectores
del autor (1.069 de conversión y 734 de extracción). Su fuzz no se repite.

El consumidor sólo monta la celda y los JSON; no monta CGF. La caché de sus
pruebas vive en RAM efímera. La prueba del componente verifica cero asignaciones
en la extracción válida y conserva el ensayo de concurrencia. Esta integración
no mide memoria de una Zone funcional ni activa colisión, AI o `ZoneLoaded`.

La primera invocación del generador omitió un bind de su export Matrix en
`/out`; falló antes de generar casos. La corrección fue añadir ese bind de sólo
lectura, sin cambiar el método numérico. Se registra en el dossier de prueba.
