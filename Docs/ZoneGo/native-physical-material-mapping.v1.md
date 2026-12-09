# Material CGF, surface runtime y flags físicos

Se cierra una unidad de selección: el word físico del material CGF que usa un
subset, la tabla de surface IDs que produce CMatInfo, el índice que aporta la
geometría y los bits derivados que CStatObj/CBrush entregan a Physics. **No se
resuelven surface IDs concretos de las fixtures ni se habilitan colliders.**

## Fuentes y alcance

3dEngine dedicado SHA
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`,
base 30000000; Physics dedicado SHA
`b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`,
base 35000000. Se reutilizaron índices RO existentes, sin importaciones ni copias
de índices. Todas las consultas/analizadores corrieron en Linux Docker; no se
ejecutaron DLL, Go, Java modificado, Git o runtime.

Evidencia propia: `artifacts/zonego/native-navigation/physical-material-mapping`.

| Evidencia | Consumidores cerrados |
| --- | --- |
| engine-1c1e95f1e4, export inicial del coordinador |301cf6c0, selector de subsets |
| engine-a522edce47 |3010f9e0, actualización de material del brush;300400d0, asociación al StatObj |
| engine-c36264283f |301c05c0, tabla de surface IDs;30157300 es auxiliar terreno y no se interpreta aquí |
| material-vtables-pe.v1.json |RTTI, COL, punteros y prefijos de getters CMatInfo/CMaterialSurfaceType |
| physics-query/view-8c96da071f, export del coordinador |sólo 350770a0, getter de parámetros de surface |

Cada export se conserva con manifest de verificación PE o se referencia por su
SHA original. El getter Physics comparte un batch con otras funciones: no se
promueve aquí su análisis. La vtable351f0af8+f8→350770a0 está probada además
en `physics-ray-kernels/geometry-vtables-pe.v1.json` del coordinador.
Java permaneció SHA 16ba11f9caabce20946ed1c62021d97cae0db3e567b408eb9991f52a177d4664.

## Cinco dominios que no se confunden

1. **MatID visual:** entero en subset CMesh+20. Es un índice de submaterial
   dentro del material CGF cuando existe esa lista.
2. **Selector CGF:** word del material-name 800 en archivo+98, copiado a
   CMaterialCGF+9c. 301cf6c0 puede copiarlo a subset runtime+28. No es surface ID.
3. **Índice de geometría física:** byte por triángulo embebido/externo, o entero
   del descriptor para una primitiva. Selecciona una entrada de otra tabla.
4. **Surface ID runtime:** valor que proporciona IMaterial/CMatInfo y que indexa
   las tablas de parámetros Physics. No se obtiene sumando un offset al MatID.
5. **Flags/índice derivados:** bits en StatObj+1d8 y word+1dc, más words de los
   parámetros transmitidos a Physics. No se renombran por una enum genérica.

Los tipos de registro 0x1000+i de los cuatro slots físicos también son distintos
del kind 0/1 CBoxGeom/CTriMesh y de todos los dominios anteriores.

## Selector del subset:301cf6c0

301d4340 ya demostró archivo material-name+98→CMaterialCGF+9c. 301cf6c0 recibe
CMesh y su material CGF. Para cada subset:

- Si el material no tiene submateriales, asigna su word+9c a subset+28.
- Si hay submateriales y 0<=subset.MatID<submaterialCount, asigna el word+9c
  del hijo correspondiente.
- Si el índice no entra en la lista, no realiza esa asignación. No introduce
  un material 0 ni un default nuevo: permanece el valor anterior del subset.

En Mesh 800,301cf8b0 inicializa ese campo a 0x1000. Existe además una rama previa
en 301cf6c0 para Mesh no compilado sin subsets, que construye subsets desde los
MatIDs del contenido con selector inicial 0xffffffff. Ambas inicializaciones
pertenecen a sus rutas y no se intercambian.

El consumidor no compilado300483b0 selecciona subsets por ese selector para
los grupos 0x1000/1001/1002; acepta 0x1100 como alternativa al grupo0x1000.
Esto no convierte 0x1100 en surface ni en el valor de un byte por triángulo.
La física compilada puede traer sus propios materiales dentro del blob.

## Tabla runtime de surface IDs

Los callers 300400d0 y 3010f9e0 invocan virtual IMaterial+f0 con un array temporal
de 32 words. La implementación concreta CMatInfo está probada por RTTI:
vtable30297378+f0→301c05c0. Su algoritmo es:

```text
si children no vacío y (runtimeFlags+3c & 0x100) != 0:
    table[i] = child[i] ? child[i].word28 : 0
    count = número de hijos
si no:
    table[0] = root.word28
    count = 1
```

El getter CMatInfo+50→301c4030 tiene bytes `8b4128c3`: devuelve word32 de+28.
No hay límite 32 dentro de301c05c0; son sus callers los que reservan 32 elementos.
Un port debe validar count1..32 antes de almacenar, no reproducir un overflow.
Un hijo nulo aporta surface ID 0 de manera explícita; eso no significa que la
ausencia de un stream físico de materiales permita fabricar índices 0.

CMatInfo runtime no es CMaterialCGF: su flag+3c/0x100 y sus IDs+28 no equivalen
a los flags/name/submaterialCount archivados en el CGF. CBrush puede tener un
material de override procedente de la tabla de celda. Por eso tampoco se asume
que la tabla usada por el brush sea siempre la del material original del modelo.
No se observó un objeto runtime CMatInfo ni se cerró aquí el setter XML/name→+28.

## Índice físico y flags del StatObj

300400d0 obtiene la tabla anterior del material del StatObj+f8. Para grupo 1000
construye un word temporal E por cada surface ID S:

```text
E = PhysicsFlags[S] >> 16
si SurfaceTypeFlags[S] & 8: E |= 0x10000
si PhysicsFlags[S] & 0x400: E |= 0x20000
```

El getter concreto SurfaceType+20→301cd8c0 tiene bytes `8b411cc3` y devuelve
word32 de+1c. El manager se consulta por ID; si devuelve NULL, esa prueba de
bit 8 no añade 0x10000. No se asigna un nombre oficial a ese bit por analogía.

Para geometría cuyo GetType devuelve 1 o 7, recorre los bytes de material de su
GetData (puntero+8, count+40). Para cada byte M usa la entrada M si M<count;
en caso contrario usa la entrada 0. **El load es signed:** instrucción30040354
`420fbe1401` es MOVSX EDX,byte ptr[RCX+R8]. Los bytes 128..255 pueden producir
índices negativos en la secuencia original. Una política portable segura debe
rechazarlos para esta etapa, conservándolos raw en el lector de stream.

Para cada entrada E efectivamente usada:

- StatObj+1d8 bit0x80 acumula si E tiene 0x10000.
- StatObj+1d8 bit0x100 acumula si E tiene 0x20000.
- StatObj+1dc acumula máximo de `(E & 0xffff)-1`, empezando en−1.

El campo+1dc **no es el surface ID**; procede de bits altos de PhysicsFlags.
En la rama de primitivas, si el entero del descriptor+38 es no negativo,
selecciona tabla[index] o tabla[0] si excede count, y actualiza los dos bits.
El entero viene de metadata archivada+34 por3514b340, no del MatID visual.
Los otros tipos/rutas y materiales ausentes del mesh quedan fuera del perfil
seguro de este mapeo hasta cerrar su GetData/defaults concretos.

Al final, para cualquier grupo con material,300400d0 pasa el descriptor físico,
la tabla y count a IGeomManager+60. El PE Physics identifica ese slot en
351f09e8+60→3514a950 (bytes 50a9143500000000). Su cuerpo y ownership no se
siguieron en esta unidad; no se afirma que retenga el puntero temporal ni que
lo copie. `material-index-proof.v1.json` conserva la referencia exacta.

## Parámetros Physics y actualización del brush

350770a0, IPhysicalWorld+f8, admite índice unsigned 0..511. Copia tres words
desde world+1168+i*4,+1968+i*4 y+4968+i*4; el último es el word flags usado
arriba. Devuelve 1. Para index>=512 devuelve 0 sin escribir outputs. 300400d0 no
comprueba ese retorno: el último output estaba inicializado antes del loop,
por lo que una entrada inválida no autoriza asumir defaults independientes.
Un port debe resolver/validar todos los surface IDs antes de calcular flags.

30111970 entrega al AddGeometry del brush un record cuyo word+44 toma:

- Grupo 1000: 0x18fff, o 0x10fff si hay además geometría 1001.
- Si brush+bc o StatObj+1d8/0x80 están activos, sustituye por0x40.
- Según gates adicionales puede añadir0x800000 por StatObj+1d8/0x100,
  o0xa por un bit archivado del brush. El cvar+4b4 cambia esa ruta.
- Para los registros 1001 y 1002 usa respectivamente0x8000 y0x4000.

Son words y predicados observados; no se introduce una taxonomía de bits sin
el consumidor Physics correspondiente. El word+50 de ese record puede recibir
StatObj+1dc o−1 según configuración: no se sustituye por una surface.

Después,3010f9e0 puede aplicar el material de override del brush. Vuelve a
obtener su tabla 32 y consulta SurfaceTypeFlags por **todos sus IDs**, no sólo
por los materiales usados por triángulos. Si alguno tiene bit 8, marca brush+bc.
Pasa a Entity.SetParams+38 un record de tipo 6 con tabla en+88 y count en+90;
los words+44/+48 de ese record son 0 y (0x40 o 0xffffffff) según esa marca.
Hay otras rutas para materialNULL y flags del brush. No se equiparan esos
words al record AddGeometry anterior ni se afirma su combinación final AND/OR
sin seguir el SetParams/type6. Esta es una frontera concreta pendiente.

## Datos reales y vectores reproducibles

`analyze-material-mapping.py` reutiliza las referencias congeladas del binder y
los vectores Physics, sin cargar nuevos assets. Proyecta301cf6c0 en siete
subsets visuales y conserva 296 bytes de material físico de dos CTriMesh.

| Modelo | Selector CGF raíz+98 | Subsets visuales | Material físico observado |
| --- | --- | --- | --- |
| proxy_box |0x100 |0 |primitiva; índice de metadata preservado |
| arena_proxy |0x1100 |0 |172 triángulos con byte 0 |
| arena_wall_a |0x1000 |7 |124 triángulos con byte 0 |

En wall, los MatIDs visuales 1,4,3,7,2,5,6 eligen hijos cuyos selectors son
todos 0xffffffff. El hijo 0, llamado proxy, tiene selector 0x1100 y no está entre
esos subsets. Sus nombres no resuelven SurfaceTypeFlags ni un surface ID.
El byte 0 físico seleccionaría table[0] **de la tabla runtime realmente usada**;
no se lo reemplaza por un MatID visual ni se afirma surface 0 sin conocer table.

Los ejemplos sintéticos están separados: tabla raíz frente a multi-material,
hijo NULL, índice fuera de count que cae a 0, agregación de bits/word derivados.
Los IDs 9/11/33 son ejemplos, no datos retail. Cinco negativos rechazan tabla>32,
tabla vacía, byte signed alto, materiales ausentes e ID de surface>511.
El analizador no instala materiales ni ejecuta Physics; no valida colliders.

## Unidad cerrada y gates que permanecen

Queda cerrado el flujo de selección y sus predicados/offsets en Engine, más el
getter Physics que produce sus flags. Para un consumidor portable con datos
resueltos se necesitan explícitamente: tabla CMatInfo válida 1..32, IDs 0..511,
PhysicsFlags y SurfaceTypeFlags, fuente de índices válida y contexto de grupo.
No alcanza con un CGF y sus nombres.

Permanecen pendientes: catálogo/setter del material runtime→surface IDs, posibles
implementaciones IMaterial distintas de CMatInfo, ramas GetData sin materiales,
IGeomManager+60→3514a950 (instalación/ownership), Entity.SetParams/type6 (efecto final de
los words de flags/mapping) y consumo de la tabla durante ray/contacto.
Los datos concretos de surfaces del donor no se declaran resueltos. No se
modificaron Go/Java/Git/runtime ni los dossiers aceptados anteriores.

## Incremento102: surfaces originales compartidas y material del obstáculo

El catálogo Go `FreshSurfaceCatalogLab` y `SourceMaterialSurfacesLab` resuelven
datos del perfil de primera carga exitosa. No representan una instancia retail
observada ni instalan tablas en una pieza. La fuente XML y el material se leen
por SHA exacto; sus bytes se descartan después de construir el catálogo compartido
y la tabla fija de hasta32 IDs. Los getters devuelven valores, sin copiar el
catálogo por triángulo/NPC. No se afirma un ahorro RAM equivalente de una Zone.

El frente privado `ai-skill-lists-102` cierra15 funciones nuevas contra los PE
Engine/Physics ya identificados:4537 instrucciones/19637B, con dos exports
idénticos por consulta e índices existentes RO estables. No se cambió Java,
no hubo importaciones nuevas ni ejecución de DLL. Contrato estático:
`source-contract.v1.json`, SHA `ba14d37693b84959c9c3196837ce90762860b8ed96c90815d9c470dc82354d13`.

- 301cd7f0 inicializa SurfaceType+1c=0 y su ID;301cbb30 limpia el registro,
  reinicia el contador100 y registra el default especial en0.301cbf40 asigna
  los IDs normales en orden de carga; no equivalen a ordinales XML. El perfil
  seguro admite hasta254:301cb750 devuelve el default para255.
- 301cc130 carga `Libs/MaterialEffects/SurfaceTypes.xml`. Con Physics presente,
  no_collide/vehicle_only_collisions/can_shatter activan máscaras0x4/0x8/0x10. El word
  enviado a Physics es `((breakable_id+1)*65536)|pierceability`, con wrap32,
  más bit400 si break_energy!=0.35077020 lo guarda en World+4968+4*ID.
  Sin Physics no se llama ese setter: `PhysicsFlagsKnown=false`, no cero supuesto.
- 301c6200 pasa MtlFlags al creador por R8;301c9440 los combina con flags del
  CMatInfo nuevo.301c2ed0 inicializa surface+28 y flags+3c en0; los getters/setter
  301c4010/301c4020 conservan ese word. El bit100 de la raíz selecciona la tabla
  directa de hijos ya documentada en301c05c0.
- 301c35d0 llama CMatMan+80→301c4190→SurfaceManager+0=301cb9f0 por nombre,
  y conserva el ID u16 retornado. Un nombre ausente no se califica silenciosamente
  en el API exacto Go. La tabla plana usa el default0 para una hoja sin nombre;
  una raíz multi vacía no ejecuta el setter de SurfaceType y conserva0.

Las41 filas del XML original producen `mat_rock` en ID115 bajo ese perfil,
TypeFlags0 y PhysicsFlags3. Los tres submateriales del fichero original
`cliff_rocks/cliff_rock_a.mtl` usan ese mismo nombre, incluida la entrada
visual Nodraw/proxy. Shader/MtlFlags, flags del StatObj y SurfaceTypeFlags son
niveles distintos. La referencia a mat_rock, no el nombre proxy, determina
estos datos. Fuentes exactas de tests: XML13502B SHA
`806662e89eafa0d7abf9167bccdb52e8ed6a7ec969ad84e4b4fc56362ae4881a`;
MTL3812B SHA `f242cdc39dde57f02a32a059805188fc430ba7f7f4d7dad17e0f77a1c12d560b`.
Se guardan sólo estos17314B como vectores originales, con atributos Git acotados
para conservar CRLF y espacios originales. No se normalizan ni copian CGF/clientes.

`ResolveMeshByte` conserva el índice signed del camino mesh: byte presente
0..127, fuera de count cae a entrada0;128..255 y ausencia de bytes se rechazan.
El perfil XML acepta bool0/1, enteros decimales signed32, nombres únicos y tabla
plana. Duplicados, namespaces, referencias no resueltas, anidación y presupuestos
fuera de dominio fallan. No es el parser XML universal del motor ni el camino
GetData de primitivas. Tampoco incluye reload, fallos de carga, material de
override, cache mutada o mapping instalado por IGeomManager/SetParams.

35082f00 caso1 construye CPhysicalEntity con35071d30, que pone clase byte47=0;
35080a00 copia los tres bits de clase a la entrada de grid. Es evidencia del
registro fresco, no prueba de registro efectivo de ROW197 en un World vivo.
Faltan completar flags finales/skip/vínculo de vidas y el productor de contacto
CTriMesh antes de aplicar el gate101 como resultado World de skill.

Pasaron cinco tests nuevos sobre fuente real/controles de word, desconocidos,
tabla compartida y negativos, más cinco de gates101;301 habituales+vet sobre376
inputs. Los atributos de fixtures se corrigieron tras el check de whitespace,
con idéntico Go/XML/MTL y ELF antes/después; el proof final v2 fija todo el contexto.
No se repitieron App/H5 ni campañas fuzz sin cambios en sus fuentes. No se activa
AI/Leap, no se acepta ray World ni se cierra el paso geométrico o el objetivo.

## Incremento104: efectos del mesh y flags de la pieza compound

Se reutiliza una instancia tipo1 del mismo modelo: ROW137 de015014 enlaza
directamente StatObj18 y material16 con `cliff_rock_a_big.cgf` y `cliff_rock_a`.
El registro original tiene SHA `b3cf1150eb9105f1c94819d9321655b0ddec79cf1e646f09bff1d0d484c45675`;
su word raw+20 es20000008. Así se evita necesitar el join global de vegetación
de ROW197, que la evidencia anterior seguía calificando como no confirmado.
Se conserva esa evidencia condicional; no se convierte el ID XML1507 en un
índice runtime demostrado. Esto sólo cambia el candidato del estímulo existente.

El modelo tiene raíz, proxy y dos LODs. Su parte física pertenece al Node35,
mesh34, chunk33, slot0: no se aplica el default de brush simple al hijo compound.
`ProjectMeshMaterialEffectsLab` recorre sus bytes físicos compartidos, resuelve
la tabla102 y proyecta los bits80/100 y máximo breakable−1 de300400d0. Consume
PhysicsFlags sólo de entradas usadas; un byte ausente/negativo o un word
desconocido falla sin publicar un resultado parcial. No crea copias por cara.

`ProjectCompoundPrimaryPartFlagsLab` conserva las ramas de300442f0: flag previo
cuando la configuración desactiva breakage, detección exacta de colltype_player,
bit80 de StatObj+1d8, bit400 de Model+1d4 y OR800000. Distingue petición y valor
almacenado por AddGeometry35055ff0, que aplica ANDfffdffff. El word previo inicial
del bucle compound es1fdff; no se sustituye universalmente por18fff.

`ProjectBrushMaterialPartFlagsLab` conserva3010f9e0 y el bulk seleccionado de
3506ef20: primero AND0/ORa si brush14/400000, después AND40 o ANDffffffff según bit8
de **todas** las entradas del override. Una surface no usada por el mesh sí
puede alterar ese AND. El setter30110b30, resuelto por CBrush.virtual1b0, obtiene
el bit2000 de los flags del material runtime para cambiar brush14/400000.
`RootFlagsRaw` conserva el word XML validado y su presencia; no afirma conocer
flags adicionales de creación o recarga.3010fa23 escribe un qword0xa: limpia
también el word AND superior, por lo que reinicia flags a0xa. No es un OR que
conserve el valor anterior. Se mantienen explícitos los hechos
runtime que debe aportar el dueño de una pieza.

3514a950, IGeomManager+60, queda cerrado: libera su mapping anterior, copia una
tabla int32 propia en descriptor+40 y guarda count en+48, o instala NULL con el
count recibido. Sus149B abarcan tres fragmentos `.pdata`; no es un constructor
de grids.351c0d80 agrupa componentes conectados, tampoco construye el grid1dc.
La physicalización CVegetation30103dc0 aporta5974B de instrucciones verificadas;
su cadena5977B tiene tres bytesCC no exportados. Se conservan esos límites, sin
declarar cobertura byte a byte completa. La escena usa ahora la alternativa
brush; no se generaliza a vegetación por compartir un modelo.

El pase focal104 prueba el CGF original234440B leído sólo en RAM por SHA completo.
Su blob110301B,967 vértices y1724 caras tiene efectos0/breakable−1 con el material
original; bajo controles explícitos del resto de flags, conserva el bit2 que
exige0x2048f. Esto no prueba ModelFlags actuales ni instalación exitosa. Pasan
cinco tests nuevos,23 regresiones con los dos corpus originales,301 habituales
y vet sobre380 inputs, sin saltos. Se rechazan errores tardíos sin efectos
parciales y se comprueba que el recorrido no asigna por triángulo.

Sigue pendiente ligar la pieza instalada y sus hechos actuales, la selección
efectiva del contacto CTriMesh y exclusiones/vidas. El material no sustituye
esas condiciones. No se acepta aún un impacto o despejado World, AI o ahorro
funcional de RAM. Evidencia privada: `ai-skill-lists-104/source-contract.v2.json`.

## Incremento114: resolver de contacto y rama opaca

El resolver35037930 de Physics queda anclado al PE original,171B/49 instrucciones.
Con ID no negativo y mapa explícito no vacío, selecciona el ID si está dentro
de count y entrada0 si queda fuera; sin mapa devuelve el ID original. No se
amplía el perfil a IDs negativos. La fuente actual tiene tres entradas115.

351abc10 consume surfaceFlags&15. Para2048f, el ajuste por1000 es cero y el
umbral15 impide entrar en la rama pierceable; el toggle200 de World es irrelevante
aquí. PhysicsFlags3 de mat_rock queda calificado como opaco en este reductor,
sin equiparar Shader/TypeFlags con colisión. Su consumidor respeta además los
redondeos f64→f32 entre contactos. Esto no prueba la instalación de cualquier
entidad retail ni el recorrido completo de BV/World.
