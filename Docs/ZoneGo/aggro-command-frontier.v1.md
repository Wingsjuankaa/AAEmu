# Frontera de recepción de aggro

Incremento51, 2026-12-07. Dossier `artifacts/zonego/aggro-contract-frontier`;
validation SHA `6147399c1494d27c4cc109a04faa26a13d10218d0247291dfa78ebb44a3b20ec`.
Se inspeccionaron fuentes C# y13funciones originales mediante dos batches RO,
596instrucciones/2276B verificados contra PE. Sin ejecución de DLL ni cambios
en worker, World o combate. No se presenta recepción como AI aplicada.

| Comando WZ | Cuerpo cerrado |
| --- | --- |
|0x0044 UpdateAggro |3IDs Bc24, word32 de aggro, bytehostile y CastAction0..4 |
|0x0045 AggroReset |ID Bc24 y4campos i32 |
|0x0047 AggroCopy |2IDs Bc24 |

Se preservan los32bits y la unión completa de CastAction; comments/fallback C#
no prueban signedness del cálculo original, componentes, saturación, rankings o
efectos de reset/copy. Los serializers originales y productores actuales se
identifican por separado. Los tres functors delegan en un callback registrado;
sus cuerpos de mutación siguen pendientes:39363890/3936e200/39364ef0. El helper
de fila ZWAiAggro3938e790 es otra dependencia concreta; no se abrió una búsqueda
general ni se afirma un algoritmo por nombres o por vtables.

Los consumidores C# actuales esperan6B en ZWAggroTargetChanged0x002E,
count+filas19B en ZWAiAggro0x0034 y7B en AggroRemove0x0041. El original del
vector AiAggro cierra count/Bc, pero delega su fila en3938e790: sus19B no se
presentan todavía como cierre nativo de esa fila.
El máximo128 del relay actual es un gate C#, no un límite nativo demostrado.
No se confunde ZW0x0034 con la estructura SC AiAggro distinta. Los actuales helpers
World usan lookups globales; su ownership por conexión debe revisarse antes de
habilitar salidas Go con efectos. Esta entrega no modifica esos helpers.

Un siguiente vertical puede recibir los tres WZ en un journal por sesión,
acotado y validado antes del commit, con fixtures C#/nativos y rechazo atómico.
No debe aplicar una tabla numérica hasta cerrar callbacks y lifecycle. El wire
no incluye generación/nonce: la generación interna invalida trabajo local, pero
no distingue un paquete viejo tras reutilizar el mismo Bc. El perfil inicial
debe evitar esa reutilización o cerrar la sesión. Retiro/desconexión debe purgar
ambos extremos de relaciones y trabajo pendiente; una contraparte desconocida
no crea un actor ficticio. No se emiten ZW de combate ni ZoneLoaded por recibir
correctamente estos cuerpos. El objetivo funcional de AI continúa abierto.
