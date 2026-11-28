# Cañas de pescar y requisitos de pericia

26 de noviembre de 2026. Reporte #6 de AA10 r575. Target `rama_10`, HEAD
`3e3a21dad`, padre `upstream/client_version/zone-10.0.2_r575`. El reporte
original en Zone 179 describe que se puede equipar la caña definitiva sin
tener la pericia. El catálogo de r575 separa los requisitos de equipamiento
y uso.

## Equipamiento en el cliente español

Con Pesca en 0, la caña de acero 27309 permaneció en la mochila y la caña
definitiva 46503 se equipó en la mano principal. La caña de acero se equipó
en el segundo intento, con Pesca en 10.000. El usuario confirmó ambos casos
y volvió al arma de combate antes de restaurar Pesca a 0. La caña del ID
2735 registrado en el reporte tampoco tiene requisito de pericia al equipar.

## Uso de la caña definitiva

Con la caña definitiva equipada, se ejecutó la habilidad 39905 mediante
el comando GM existente. El buff de señuelo 22921 ya estaba presente al
equiparla. Se añadió el estado de banco de peces 5767 durante el control y
se retiró al terminar. El servidor rechazó a 0 y a 149.999 con
`skill_urk_actability_point`. A 150.000 pasó los requisitos del uso y
terminó en `InvalidTarget` por apuntar fuera de un volumen de agua.
Ese primer control se hizo sobre terreno seco y comprueba el umbral del
servidor. La prueba posterior en la costa verifica el lance del cliente.

Pasaron las nueve pruebas focales de `FishingEquipmentRequirementsTests`,
incluidos los umbrales de nivel y pericia, y la conservación del objeto
cuando se rechaza equipar. World PID 586 y la sesión 3018731587 de Zone 411
continuaron durante toda la prueba. Evidencia en
`E:/AAEmu/rama_10/runtime/sandbox-aa10/test-results/fishing-rods-6`.

## Piscina de pruebas en Zone 411

El diagnóstico de World registró nivel del mar a Z100, suelo de la arena
cerca de Z256, cero volúmenes de agua cargados y la celda 0,0 sin
`object.dat` cargado por World. La piscina puede usar la geometría y el
material del juego con un volumen CryEngine tipo 11 en el `object.dat`
de la celda privada. El cliente necesita cargar la superficie y el contorno
físico, y World necesita incorporar ese mismo volumen. Su cargador actual
descarta volúmenes cuyo rectángulo envolvente es menor de 5.000 m². Para
una piscina pequeña, el volumen del sandbox debe admitirse de forma
localizada. Pesca deportiva requiere también un banco de peces, el estado
de señuelo y un objetivo de agua entre 8 y 30 m.

Se optó por la costa abierta de Solzreed en la nueva Zone 412, que
reutiliza el mar del juego. Véase `Docs/AA10SandboxCoastalZone_es.md`.

## Aceptación desde el cliente en la costa

27 de noviembre de 2026. En Zone 412 se preparó un banco de mar 6448
(ObjId 101008) en agua a Z100. El usuario aplicó el Cubo de engodo desde
el cliente y confirmó que el banco se activó. World registró la transición
a la fase 26361 y el buff 5767. También constan el señuelo y la caña
definitiva equipada.

Con 149.999 de Pesca, el cliente avisó que faltaba pericia. Con 150.000
aceptó Pesca deportiva 39905, timeline 14, con un objetivo en agua a 15,9 m
del personaje. El usuario vio el flotador y el inicio de la espera de
pesca. La comparación se hizo con el mismo personaje, equipo, banco y
sesión de la Zone. Este control valida el requisito de uso y el lanzamiento.
La aceptación de Zone 179 en el servidor habitual queda pendiente. La
traza está en `runtime/sandbox-aa10/test-results/fishing-rods-6/zone412-client-fishing.log`.

## Captura y venta de prueba

El lance enganchó un pez globo mediano (`16482`) y el usuario lo recogió
como carga `39871`, grado 0. Se devolvió la pericia temporal a 0 antes
de la venta. Para esta sesión se colocó el Estante de pescado 6507, con
la habilidad 39937 «Vender peces» y la lista de tamaños/especies r575.

El estante y el tooltip mostraron **12 oro, 75 plata y 85 cobre**. Para el
peso registrado de 169,7857, el máximo de especie 173 y un valor base de
130.000 cobres, el cálculo de grado 0 da 127.585 cobres. La venta retiró
el objeto 16777772 y el saldo guardado aumentó exactamente 127.585 cobres.
Pasaron las tres pruebas focales de `FishSalePriceTests`. Esta venta
verifica la coincidencia para la captura observada. Evidencia en
`runtime/sandbox-aa10/test-results/fishing-rods-6/zone412-fish-sale.json`.
