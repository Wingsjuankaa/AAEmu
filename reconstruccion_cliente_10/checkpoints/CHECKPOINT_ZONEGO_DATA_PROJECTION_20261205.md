# Frontera de datos ZoneGo — 2026-12-05

Alcance forense: proyección reproducible de las cinco tablas de NPC/spawner
descritas en [el formato ZGCAT001](../../Docs/ZoneGo/catalog-format.v1.md).
Consumidor posterior separado: módulo `AAEmu.ZoneGo`, experimental.

Fuente: `game_decrypted.sqlite3` de 552.178.688 bytes, SHA-256
`87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f`.
No se modificó ni se duplicó esa base. El compilador corre en un contenedor
Linux con el input montado read-only, SQLite immutable/query_only. No se genera
otra SQLite, no se modifica MySQL y no se reemplaza compact.

La proyección conserva 67.848 filas y 142 columnas, incluyendo valores null,
int64 exactos, float64 y UTF-8. Las cadenas booleanas originales se conservan;
el esquema declarado y storage observado constan en el manifest. Se rechazan
mezclas opacas y conversiones con pérdida, en vez de sustituirlas por defaults.

Paquete: 22.575.432 bytes, SHA-256
`3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7`.
Dos builds idénticos; sólo se mantiene una copia final. Manifest de columnas y
proveniencia, paquete y probe quedan fuera de Git en
`E:/AAEmu/rama_10/artifacts/zonego/catalog/`.

El consumidor Go valida hash y estructura antes de publicar acceso inmutable.
Se compararon 426 valores, distribuidos en quince filas de las cinco tablas,
con la fuente original: coincidencia. Hay negativos de truncación, pool fuera
de límites, IDs duplicados, SHA erróneo, tamaños y precisión, además de fuzzing.

**Cobertura pendiente:** todas las tablas excluidas, dependencias AI/skills/
effects/buffs, modelos/colisión, assets, geometría, reglas de activación y
contratos nativos. La identidad y valores seleccionados provienen de la SQLite;
no prueban el consumer nativo ni la mecánica. No hay reconstrucción completa
del motor, ahorro funcional medido ni aceptación retail de Zones Go.

Este checkpoint no completa Stage 10/30 ni la consolidada forense pendiente.
La autorización autónoma permite avanzar la reconstrucción, conservando la
separación entre evidencia y consumidor. No se ha hecho lifecycle del stack
existente para producir esta evidencia.
