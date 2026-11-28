# Costa de prácticas AA10

26 de noviembre de 2026. `rama_10`, HEAD `3e3a21dad`, padre
`upstream/client_version/zone-10.0.2_r575`. Todo el trabajo vive en E.

La escena predeterminada `aa10_sandbox_coast` tiene ID 412. Reutiliza 646 sectores
de seis celdas de Solzreed, unos 2,65 km², en sus coordenadas originales.
El World privado conserva el ID 0 y asigna esa superficie a un solo
perfil de Zone. Los heightmaps, mallas, materiales y colisiones de las
celdas permanecen en sus entradas originales. El mar está a Z100.
Se incluyen las condiciones de cielo e iluminación de la costa original.

## Puestos preparados

| Puesto | Coordenadas de referencia | Qué permite probar |
| --- | --- | --- |
| Entrada y combate | 15566, 15388, 126,3 | Cuatro dummies, a 10, 20, 30 y 45 m hacia el sur. |
| Servicios | 15566, 15394 | Toosten, Tiri, Vigdia y Giyolla, a los lados del punto central. |
| Pesca | Orilla 15646, 15424 y banco 15665, 15427 | Objetivo de agua a unos 19,2 m. Banco de mar 6448 reutilizado del mismo archivo de celda. |
| Barcos | 15692, 15436 | Agua con unos 26 m de profundidad según el heightmap. |
| Misiones y botín | 15576, 15400 y 15555, 15373 | Reservas de espacio para cargar casos reproducibles con actores del catálogo. |

Los puntos de tierra se midieron en el heightmap y se comprobaron contra
los sectores. El contacto con colisiones de modelos queda para la visita
con el cliente. Se conserva el reset de actores y el desarrollo de código
en caliente del sandbox. Los puestos de combate y servicios tienen un
preset de escena. Los de misiones y botín reservan posiciones. Las mesas
de oficios, parcelas y otros casos requieren sus actores o datos de prueba.
El banco está en el recurso de la Zone, con el modelo y fases de pesca del
catálogo. Queda por comprobar su presencia y el lance desde el cliente.

## Construcción y ensayo

`Scripts/BuildAa10CoastalSandbox.py --output <directorio-nuevo>` prepara
las entradas, tres catálogos privados y los planes del cliente y Native.
Deriva el selector automático de la versión aceptada del sandbox y
conserva las tablas y filas previas. El grupo privado 160 lleva los paquetes
de pesca de tierra 11947 y de mar 11946 de Solzreed.

`Scripts/BuildAa10CoastalSandbox.py --verify <deployment.json>` extrae
las entradas desde dos paquetes dispersos de ensayo con el lector C#
habitual. Se comprobaron 14 entradas del cliente y 13 de Native, incluidos
los recursos de control. Los registros ajenos y tombstones conservaron
sus bytes. Pasaron 87 pruebas del conjunto de scripts del sandbox.

## Instalación como predeterminada

El plan y el ensayo están en
`E:/AAEmu/rama_10/artifacts/sandbox/zone412-open-lab/release-b`.
`MaterializeAa10CoastalSandbox.py` crea los paquetes físicos independientes
en E y verifica su SHA-256 completo. `ActivateAa10CoastalSandbox.py` verifica
el plan, guarda ambos paquetes de la 411 y las configuraciones privadas,
instala la 412 y relanza únicamente World y Native del sandbox. Si el
arranque falla, el aplicador recupera la 411. Pasaron 90 pruebas de los
scripts del sandbox tras añadir la instalación.

El segundo cliente de raid conserva el paquete anterior. El acceso
`E:/AAEmu/rama_10/runtime/sandbox-aa10/Iniciar sandbox AA10.cmd` apunta
a la costa. World bajo `dotnet watch` confirmó `ZWJoin`, `ZoneLoaded` y
Native registró `Load Zone Finished` para el terreno de las seis celdas.
La captura se guardó como `20261127T010531Z-zone412-server-ready.json`
en `runtime/sandbox-aa10/captures`. El cliente español entró con Sandbox
en la Zone 412. World registró movimiento desde el inicio y el estado
`ready`, con los cuatro dummies y los cuatro puestos. El usuario confirmó
la entrada y aceptó el terreno como sandbox. En la prueba del reporte #6
se activó el banco con engodo y el cliente completó el lance de Pesca
deportiva al llegar a 150.000 de pericia. El banco de prueba se preparó
desde World para esa sesión. Se colocó también el Estante de pescado
6507 y se vendió una captura. Coincidieron el precio mostrado, el cálculo
por peso y el abono del servidor. La navegación sigue pendiente.
