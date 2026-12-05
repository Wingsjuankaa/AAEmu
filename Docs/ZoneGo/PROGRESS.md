# Continuidad ZoneGo

Actualización: 2026-12-05. Objetivo autónomo activo por petición del usuario.

## Entregado en el primer incremento

- Inventario reproducible: 133 opcodes WZ y 53 ZW en fuente. Incluye nueve ZW
  adicionales presentes como literales en `CombatRelay`, fuera de `ZwOpcodes`.
- Contrato explícito `transport-lab-v1`, codec Go con límites de frame y cuerpos,
  campos firmados/u64 y conservación de feature bits.
- Exportador de tres fixtures con fuentes C# de producción enlazados y hash de
  Commons. Fixtures sintéticos, no capturas nativas.
- Sesiones aisladas por Zone/instancia dentro de un worker, cierre coordinado,
  negativos de mensajes desconocidos, join inválido/repetido y cancelación.
- Imagen estática Linux/Docker, usuario sin privilegios; smoke con ocho joins y
  dieciséis heartbeats, sin red externa, puertos publicados ni `ZoneLoaded`.
- Wrapper `Scripts/Test-Aa10ZoneGo.ps1`: pruebas, vet, fuzzing, build y smoke en
  contenedores. Logs y manifiesto latest se reutilizan.

Validación vigente: `E:/AAEmu/rama_10/artifacts/zonego/validation-latest.json` y
`validation-latest.log`. La ejecución inicial en Go 1.25.10 hizo 258.111 casos de
fuzz de framing y 247.324 de JoinResponse; la ejecución completa en Go 1.27.4 hizo
184.661 y 201.449 respectivamente, sin fallos. Estas cifras describen ejecuciones,
no cobertura completa ni equivalencia de gameplay. Tests y vet pasaron.

El contexto Docker medido fue de 27,24 kB. No se copiaron clientes, SQLite ni
runtimes completos. Cachés y salidas pequeñas se guardan bajo `artifacts/zonego`;
no se limpiaron imágenes/volúmenes ajenos. El stack del juego y la Zone nativa
existente conservaron su lifecycle durante este incremento.

## Segundo incremento: datos compartidos

ZG-005 en progreso. Se implementaron compilador de una proyección parcial y loader
Go inmutable: cinco tablas, todas sus columnas/filas y nulls; no es todavía la
clausura completa de contenido. Ver [formato y verificación](catalog-format.v1.md).

- 67.848 filas, 142 columnas; paquete de 22.575.432 bytes (21,53 MiB).
- Dos builds idénticos y un único paquete final conservado. SQLite original
  montada de sólo lectura, sin copias completas de cliente o base.
- Loader con SHA esperado obligatorio y una asignación acotada de datos.
- Inspector en contenedor `scratch`, UID 65532, límite 128 MiB y montaje read-only:
  una instancia del catálogo referenciada desde 16 contextos de prueba.
- Comparación de 426 valores en 15 filas contra la SQLite original: coincide.
- Tests Python y Go, vet y fuzzing de los tres parsers pasan. Se corrigieron la
  lectura repetida por columnas y los permisos del archivo temporal publicado.

Validación conjunta reproducible: `Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog`.
El inspector es `aaemu10-zonego:catalog-lab`; el worker de transporte sigue siendo
`aaemu10-zonego:lab`. Ninguno sustituye al motor nativo. Los 16 contextos no son
Zones simuladas y los 21,53 MiB no son una predicción de memoria por Zone.

Se localizaron extracciones existentes de `netmission0.bai` v55 (180.060 bytes),
`vertsmission0.bai` v2 y `heightmap.dat` de la escena retail donante 406. Se usarán
para el siguiente spike de formato sin volver a extraer ni copiar el cliente.
El benchmark de comparación funcional sigue orientado a la Zone conocida 179.

## Tercer incremento: lector portable de navegación

ZG-006 en progreso. NetMission v55 se decodifica en Go sin un grafo de objetos
por nodo. Se reutiliza el buffer verificado y un índice compacto; los accesores
son de sólo lectura. Ver [spike de geometría](geometry-format-spike.v1.md).

La extracción existente de 406 contiene 939 nodos y 2.811 enlaces. El hash de
la proyección completa leída por Go coincide con C# y con el input observado:
`d3f4b7870fe1d8ae8b6fd5fe3fcd3a029d1d768f278e94a51b476c589e0d181d`.
Pruebas de truncados, referencias, versiones, flags y floats, vet y fuzzing
pasaron. El inspector usa `scratch`, UID 65532, límite 64 MiB y montaje read-only.
No hay todavía pathfinding, colisión o simulación de NPC.

El primer incremento está guardado y subido a `origin/rama_10` como `94705a0a9`.
Los cambios previos ajenos permanecen fuera de ese commit. Las implementaciones
experimentales no han sustituido servicios existentes.

## Estado real y fronteras pendientes

ZG-001..004 siguen **en progreso**, no aceptados como reemplazo funcional. Hay
transporte probado contra el contrato C#, pero faltan el bootstrap real completo,
capturas nativas de referencia y el World de laboratorio real. El ejecutable actual
sólo admite un self-test local: no conecta al World del juego ni permite jugadores.

El heartbeat nativo tiene semántica/timing aún no cerrados. Su body vacío sólo está
demostrado como entrada aceptada por el handler C# actual. Los campos `p_from`,
`p_to`, IP, puerto y cuenta del Join se preservan como datos raw del contrato; sus
defaults nativos no se adivinan. World actual usa `id` e `iid` para identificar la
sesión y registra otros campos en logs; cualquier decisión específica de Go sobre
campos no consumidos debe quedar documentada antes de conectar un World real.

Facciones, relaciones, spawners y tiempo llegan inmediatamente después del join.
El perfil de transporte los rechaza porque todavía no los implementa. No se
habilitan callbacks de `ZoneLoaded` para aparentar compatibilidad. No hay AI,
geometría integrada en la simulación, navegación funcional, entidades ni
medición de ahorro funcional de memoria.

## Siguiente trabajo

1. Completar la matriz de bootstrap con el layout de fuentes C#, fixtures y
   evidencia nativa disponible, manteniendo incertidumbres explícitas.
2. Preparar paquetes de catálogo/geometry de alcance acotado a partir de inputs
   existentes en modo read-only. Reutilizar extracciones y nunca copiar `game_pak`.
3. Crear World/DB de laboratorio privados cuando el bootstrap esté cerrado, sin
   compartir estado mutable con producción. Una base mínima nueva es preferible
   a una copia completa del servidor.
4. Probar datos compartidos en varias Zones con contenido real antes de comparar
   coste con el nativo. No usar la memoria del self-test como supuesto ahorro.

La arquitectura interna puede mejorarse por mandato del usuario. No se exige
reproducir el diseño nativo, pero los cambios de gameplay deben ser explícitos y
las fronteras de protocolo y autoridad necesitan evidencia y pruebas.
