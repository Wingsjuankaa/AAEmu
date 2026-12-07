# Binding portable CGF → stream físico, perfil acotado

El contrato nativo está congelado en `native-cgf-physics-binding.v1.md` y
`artifacts/zonego/native-navigation/cgf-physics-binding/validation.json`.
Esta unidad enlaza referencias archivadas y decodifica sus streams delimitados;
no construye colliders, StatObj, escenas ni consultas físicas.

## Contrato de implementación

LoadCGFBinding(path,SHA) carga un CGF raw verificado. BindCGFPhysics(*CGF)
reutiliza un CGF ya cargado. El resultado CGFBinding conserva el contenedor,
un Node por valor y cuatro slots de física. Las referencias se buscan por ID
i32 en el índice CGF ordenado; ningún chunk se selecciona por orden de archivo.

El perfil inicial exige:

- Contenedor CGF 744/745, FileType FFFF0000, máximo 64 MiB y 10.000 chunks.
- Exactamente un Node tipo CCCC000B/version 823, de 220 bytes y sin propiedades.
  Nombre terminado en NUL dentro de 64 bytes; sus 64 bytes se conservan completos.
- Sin ParentID positivo; matriz local 3×4 exactamente identidad con +0. No se
  ejecuta la multiplicación f32 de traducción ni aritmética de ancestros.
- Mesh referenciado por ID positivo, tipo CCCC0000/version 800 y 276 bytes.
- MaterialID positivo con referencia directa a CCCC0014/version 800 de 424 bytes.
  Esa referencia raw no valida el grafo completo de submateriales ni resuelve
  flags, surfaces o material runtime. No se interpreta como material de colisión.
- Los chunks seleccionados tienen bit 31 de versión 0 y header embebido 16B
  coincidente con su descriptor. Esa exigencia no se aplica a todos los chunks
  CGF ni se traslada al SourceInfo 745 sin header repetido.
- Se rechazan nombres de proxy especial (`$` inicial o substrings ASCII sin
  distinguir mayúsculas physicsproxy/$collision/$physics_proxy). La política
  portable explícita evita emular aquí selección StatObj/proxy/multiNode.
- Al menos un slot físico positivo. Cada referencia exige CCCC0018/version 800,
  header 40B y dataSize i32 positivo, con rango dentro del chunk. Sólo esos
  dataSize bytes desde+40 se pasan a PhysicalBlob y deben terminar en su EOF
  exacto. Un sufijo del chunk fuera de ese stream permanece raw en CGF.
- IDs de slot<=0 son ausencia y conservan su valor archivado. Los cuatro slots
  y sus tipos de registro 0x1000+i permanecen distintos. Ese registro no equivale
  al kind físico ni se incorpora a una escena.

Estos son gates adicionales declarados del perfil probado, no límites generales
del formato ni una afirmación de que el motor carezca de otras ramas. La ruta
compilada runtime puede depender de configuración no observada. El binder
decodifica referencias compiladas archivadas sin decidir que estén activas.

## Ownership y coste compartido

CGF mantiene un único buffer privado verificado y su índice 8B/chunk. PhysicalBlob
reutiliza un subspan privado de ese buffer mediante parsePhysicalBlobOwned.
En esta llamada el ownership es **compartido inmutable**, no exclusivo: ambos
lectores sólo leen el input y ninguna API pública devuelve un slice mutable.
No se modifica physicalblob.go ni se copia el CGF o el stream completo.

Referencias repetidas al mismo chunkID reutilizan el mismo PhysicalBlob de
lectura, preservando el slot y tipo por separado. La suma de tamaños de streams
únicos por ID queda acotada a 64 MiB, además del máximo de cuatro referencias.
Esto también acota el trabajo sobre rangos alias de un contenedor 745.

**Retener un PhysicalBlob puede retener el buffer CGF completo**, incluso si el
caller deja de retener el CGFBinding. El slice privado mantiene viva su backing
allocation. UniqueStreamBytes describe vistas únicas, no RAM adicional ni heap
total; no se declara ahorro de memoria de una Zone.

Node y Slot devuelven valores (incluidos arrays de bytes/header). Container
devuelve el lector CGF inmutable y Physical el lector PhysicalBlob inmutable.
Sus métodos públicos copian valores/bytes al caller. Los offsets de fuente
permanecen en coordenadas de archivo, sin desplazamientos de instancia.

## Verificación y límites

La CLI zonecgfbinding exige path y SHA; el JSON informa identidad completa,
referencias Node/Mesh/material raw, cada slot y SHA/rango del stream delimitado.
Declara explícitamente collider/consultas/runtime selection y material surfaces
fuera de alcance. No necesita extraer streams a archivos temporales.

Las tres fixtures retail son las mismas de la investigación: Node 15→Mesh 14→13,
Node 15→Mesh 14→13 y Node 23→Mesh 22→21, sólo slot 0 presente. Sus matrices son
identidad, padres−1 y stream sizes 204/17409/28865. El cotejo independiente se
hace contra `cgf-physics-binding/bindings.v1.json` y los vectores Physics previos.

Tests sintéticos cubren referencias por ID ante un decoy, slots repetidos y
ausentes, corrupción de headers/rangos/dataSize, gates no soportados, identidad
de vistas privadas, copias públicas y lifetime compartido. FuzzCGFBinding valida
inputs aceptados sin activar geometría de juego. Ejemplos sintéticos y conteos
retail se informan por separado.

Fuentes nuevas: geometry/cgfbinding.go, cgfbinding_test.go y
cmd/zonecgfbinding/main.go. Compilación/validación sólo en Linux Docker tras
congelación conjunta con los archivos compiledcell del coordinador. Resultados
y hashes finales se conservan en `native-navigation/portable-cgf-binding`.
No se editan Dockerfile/verificadores ni otros lectores congelados.

## Resultados del coordinador

Los tres archivos Go se congelaron tras gofmt Linux Docker y no cambiaron
durante la validación. El coordinador ejecutó los checks, compartidos con cell;
el autor no repitió compilaciones ni suites generales:

| Check | Resultado |
| --- | --- |
| Tests de todo el módulo y `go vet ./...` | PASS |
| FuzzCGFBinding, dos workers | PASS, 62.338 ejecuciones, 6,012s reportados por Go |
| Imagen scratch cgf-binding, UID 65532 | `sha256:54255c02b698124f2efe1260345d6e0a0c49f1bcacf9fc25d49078c5d4d473ff` |
| Tres CGF, dos procesos por fixture | PASS, JSON determinista |
| Cotejo completo por referencia nativa | PASS, tres Node/cuatro slots cada uno,tres streams presentes |
| Negativos del comparador | 12 rechazos esperados |
| SHA incorrecto CLI | 3 rechazos esperados |

El cotejo retail efectivo usó RunAa10ZoneGoCGFBindingProof.py y
VerifyAa10ZoneGoCGFBinding.py, implementados por el coordinador, con fixtures
RO y sin extraer streams. La prueba Go FrozenReferenceVectors también está
disponible mediante sus variables de entorno; no se afirma aquí que esa prueba
optativa se ejecutara dentro de la pasada general sin esos mounts.

Evidencia coordinada: `artifacts/zonego/cgf-binding/proof-latest.json`,
`timings-latest.json`, seis procesos y sus JSON de fixture; log de tests/vet/fuzz
en `compiled-cell/binding-unit-vet-fuzz-tail.log`. El snapshot del proof conserva
los SHA de fuentes, dependencias y verificadores. El review estático root no
encontró bloqueos y está en `cgf-binding/independent-review-root.json`.
El manifiesto de esta unidad referencia esos checks por hash, diferenciándolos
de la investigación nativa y de los tests sintéticos del binder.

Las vistas físicas reales suman 46.478 bytes, compartidos con los 114.108 bytes
de los tres CGF; esa suma describe rangos, no ahorro ni medición de heap/RSS.
Las APIs de CGF/PhysicalBlob siguen siendo las originales congeladas: no se
modificó su implementación para esta unidad. Quedan fuera jerarquías, alias
multiNode, selección proxy especial, superficies materiales y collider/runtime.
