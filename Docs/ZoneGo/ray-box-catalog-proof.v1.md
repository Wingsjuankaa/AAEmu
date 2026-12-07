# Box64 archivado y hoja IEEE: prueba de integración v1

Se verifica el enlace `PhysicalCatalog → PhysicalBlob kind0 → Box64 → hoja
Box/Ray y wrapper Ray/Box`, sin retener otra copia del CGF ni una lista mutable
de geometrías. El cálculo conserva el [perfil de laboratorio](ray-box-ieee-lab.v1.md)
ya declarado; esta prueba no materializa una caja de instancia ni consulta World.

El consumidor carga sólo el pack13 aceptado, SHA
`30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0`.
Busca la clave exacta `game/objects/env/01_nuia/001_ncom/proxy_box.cgf` y verifica
slot0, tipo y SHA del stream
`40db6358b80590394ef81855a8913088564971b98cfd346490b05d614db609a6`.
Los64 bytes de caja tienen SHA
`3c21c9399e10d90269f85f8a8d2e055cd328798250c3a300bfed705bfdbd8324`.
El acceso devuelve un valor; las consultas no alteran el buffer compartido.

## Referencia independiente

`artifacts/zonego/box-ray-proof/derive-retail-box-vectors.py` lee el CGF ya
extraído y verifica su SHA, el stream204B y la caja64B. Invoca el intérprete de
las instrucciones3515f110/3515f690 del autor, sin leer Go ni ejecutar la DLL.
El SHA del intérprete es
`5e6add527e0c742e10e2a6bd8574e2d27a977729177a9f8df32e31ebbb2b5d5b`.

Construye21 inputs locales sobre esa caja: ejesXYZ, ambos sentidos, separaciones
nominales1/30/45, estacionario, segmento interno corto y rayo externo paralelo.
Son consultas sintéticas sobre datos archivados; no son21capturas retail ni
pruebas de alcance de skills. La referencia produce18hit y3miss.

Se cotejan ambos órdenes de llamada, los40B de salida en hit y los bits de la
fracción interna marcada. En miss directo se exige el resultado cero inválido
de la API Go; en el wrapper se coteja el buffer previo con feature invertido,
sin negar la normal ni interpretar palabras antiguas como un hit válido.

## Build, ejecución y límites

`python Scripts/RunAa10ZoneGoBoxRayProof.py` fija HEAD42 más exactamente tres
overlays: los dos fuentes del autor y el test de integración del coordinador.
La rama paralela de marcos físicos no entra en el contexto del compilador.

El build prueba el módulo completo; después pasan cinco tests focalizados sin
SKIP: los cuatro del autor, incluido el corpus1712 en ambos órdenes, y los21
casos del Box64 original. Vet geometry pasa también. Go1.27.4 Linux/amd64,
CPU2/RAM1GiB, red deshabilitada, consumidor UID65532, cache temporal acotado en
RAM y ningún CGF montado en el consumidor. No se repite el fuzz172.516 del autor.

El primer intento de gofmt sobre un archivo montado individualmente falló al
crear su temporal en la raíz read-only. Se corrigió el montaje del directorio
y se nombró únicamente el test propio. El error quedó registrado como
orquestación anterior a compilación; no fue un fallo del motor o de la hoja.

Los límites IEEE/finito/MXCSR permanecen. Faltan materialización local↔mundo,
poses, filtros, BVH y selección final. La caja archivada no se anuncia como
collider vivo y no se mide ahorro de RAM/CPU de una Zone funcional.
