# Verificación adicional de catálogo para la misma celda

El [perfil inicial](physical-scene-coverage.v1.md) conserva su fase de tres
modelos: 24 brushes catalogados y 92 faltantes. La prueba posterior de este
documento usa los mismos lectores y los seis modelos adicionales admitidos;
no modifica el contrato ni borra los huecos de la celda.

El pack adicional contiene nueve modelos/streams y ocupa 283.377 bytes,
SHA256 `6c37574c4c34422e66cc14c6e189eeb88ceebbe899f3bacdecd482d253599edb`.
Se cotejaron los 276.834 bytes físicos completos contra sus slices CGF originales.
Los consumidores de escena montaron sólo la celda y el pack, sin CGF.

Se conservan los 181 registros, 23 nombres y 65 decals separados. La cobertura
de brush pasa a **65 catalogados / 51 faltantes**, con 14 modelos ausentes.
Dos procesos produjeron el mismo JSON SHA256
`afffd5a67d70c1dd5f6f64eb3c6f9d23dc927288c2f49eacbbec08000d956062`.
El modo estricto conserva ese reporte completo y devuelve exit1.

Los 51 huecos corresponden a seis modelos sin stream compilado referenciado
(22 brushes), cuatro con flags CTriMesh0x40 fuera del perfil actual (19), dos
con matriz local no identidad (2), uno multiNode (4) y uno con propiedades/tamaño
de Node fuera del perfil (4). Ausencia de stream compilado no demuestra ausencia
de toda física nativa. Ninguno de esos casos recibe geometría o defaults inventados.

Evidencia: `artifacts/zonego/physical-scene/run-20261207T011341Z/additional-pack9`.
Su `validation.json` SHA256
`17b5c4fbd66c1cd374a0c05527de76eecdb3a31781c1595535786de6834d0222`
preserva hashes y relación con la fase inicial. No hubo compilación Go nueva,
cambio de lector, activación de colisión/readiness ni medición de RAM funcional.
