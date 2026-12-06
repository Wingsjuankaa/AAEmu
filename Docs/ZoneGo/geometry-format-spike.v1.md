# Navegación portable: spike NetMission v55

Fecha: 2026-12-05. ZG-006 en progreso; sin búsqueda de rutas, colisión ni AI.

Este documento describe el primer lector. El incremento posterior incorpora
[vértices y consultas triangulares acotadas](triangle-navigation-lab.v1.md), todavía
sin equivalencia de física ni AI nativa.

El cierre del 2026-12-06 corrige el tipo de nodo a uint16 y añade el lector
compacto de áreas. Ver [integración y límites](native-navigation-acceptance.v1.md)
y [reglas originales](native-navigation-rules.v1.md). La coincidencia inicial
con la proyección C# no probaba por sí sola todos los anchos nativos.

Se reutilizó la extracción existente de la escena retail donante 406:
`sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/zone/406/netmission0.bai`,
bajo el output forense AA10. No se duplicó ni se volvió a extraer el cliente.
El benchmark funcional de coste seguirá usando la Zone conocida 179, no esta
escena pequeña como sustituto de un mapa completo.

Input: 180.060 bytes, SHA-256
`d3f4b7870fe1d8ae8b6fd5fe3fcd3a029d1d768f278e94a51b476c589e0d181d`.
Contiene 939 nodos y 2.811 enlaces. Identidades únicas, sin enlaces a nodos
ausentes. El decoder sólo acepta la versión 55 efectivamente observada.

## Layout y almacenamiento

Little-endian: versión s32, bounds min/max (dos vec3 f32), nodeCount s32,
nodos de 60 bytes, linkCount s32 y enlaces de 44 bytes.

- Nodo: s32 ID; vec3 dirección, up y posición; s32 índice; tres s32 obstáculos;
  tipo u16 y dos bytes crudos de flags. La anchura nativa se confirmó el
  2026-12-06; el primer lector separaba erróneamente el byte alto como unknown.
  No se atribuye significado nuevo a los flags restantes.
- Enlace: u32 source/target; vec3 center; cinco f32 (radio, exposición, longitud,
  profundidad máxima/mínima); cuatro bytes de índices y flags.

Go retiene un buffer privado verificado por hash y un índice compacto de ocho
bytes por nodo. No construye diccionarios de objetos con referencias de cada
enlace a dos objetos nodo. Los accesores devuelven valores y conservan las
coordenadas locales de la plantilla; un futuro contexto de instancia añadirá
su origen sin modificar ni duplicar la geometría compartida.

El lector común `internal/asset` verifica tamaño, hash e integridad de lectura
antes de publicar los datos. Se usa también para el catálogo. Presupuesto
experimental por archivo de geometría: 64 MiB; límites de un millón de nodos y
dos millones de enlaces, sujetos además al tamaño exacto del archivo. No son
presupuestos de memoria por Zone ni prueba de capacidad de producción.

Se validan versiones, tamaños antes de asignar índices, IDs duplicados,
referencias, truncados y floats no finitos. El bbox del input tiene Z máxima
cero aunque los nodos tengan altura: se conserva como metadata, sin inventar
un plano de suelo ni recortar sus posiciones a ese bbox.

## Comparación con el consumidor C#

`Tools/AA10ZoneGoGeometryProbe` compila por enlace los seis fuentes de lectura
y entidades necesarios de C#, con Commons/NLog existentes. No inicia Game,
World, DB ni una Zone. Se compara el modelo leído completo, no sólo ejemplos.

Ambos consumidores serializan una proyección canónica de todos los registros:
cabecera, nodos ordenados por ID y enlaces en orden de archivo. El hash de esa
proyección coincide entre C# y Go y, para este input, con el hash del archivo:
`d3f4b7870fe1d8ae8b6fd5fe3fcd3a029d1d768f278e94a51b476c589e0d181d`.
También se cotejan campos y bits float32 de tres nodos y tres enlaces.

La proyección canónica aplica el `==1` de los booleanos del lector C#; la API Go
mantiene los bytes originales. La igualdad del hash prueba la lectura de ese
modelo y archivo. No cierra la interpretación de esos flags en el motor nativo,
las reglas de tránsito, el coste de navegación ni la física.

El inspector Go corre en `scratch`, UID 65532, sin red externa, filesystem de
sólo lectura y límite de 64 MiB. Pasaron pruebas positivas/negativas, vet y
fuzzing del parser. Artefactos: `artifacts/zonego/geometry` fuera de Git.

## Disciplina de disco

Una primera referencia del probe a la assembly completa Game copió unas
dependencias de compilación (38,9 MB). Se sustituyó por enlaces a sólo seis
fuentes. Dos intentos de limpieza manual fueron rechazados automáticamente con
`blocked by policy`; no se ejecutaron ni se reintentaron por otros intérpretes.
La recompilación normal de MSBuild retiró sus outputs obsoletos mediante su
registro de compilación. Verificación posterior: ocho archivos, 1.201.454 bytes.
No quedan esas copias completas de dependencias ni cambió el runtime original.

## Reproducción y siguientes pasos

```powershell
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog -WithRetailGeometry
```

Faltan vertices/obstáculos, heightmap y colisión de modelos y objetos dinámicos;
cerrar formatos y coordenadas en una escena real 179; convertir la geometría en
consultas de tránsito/LOS; y probar movimiento con contratos World/Zone. Este
spike no habilita `ZoneLoaded`, NPCs, combate o ingreso de jugadores.
