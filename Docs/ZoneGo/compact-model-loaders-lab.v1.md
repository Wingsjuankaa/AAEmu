# Evidencia y geometría compactas sin CGF en el consumidor

Este incremento prepara las dependencias del catálogo ampliado: un único
inspector Node sobre fuentes completas o parciales, proof de metadata y
cargador del payload físico externo. No amplía todavía el catálogo ni el
binding de la escena. V1/V2 mantienen sus gates y las referencias pendientes.

## Metadata con un predicado

El [inspector simple compilado](portable-cgf-compiled-simple-node.v1.md)
devuelve sólo valores: hashes, descriptores, matriz raw, propiedades y slots.
No crea geometría, NoGeometry, frame o entidad. La misma función privada
valida un CGF o una fuente de metadata con rangos originales conservados.
Los owners parciales deben verificar su envelope/directorio/intervalos antes
de llamar al predicado. `NativeEligibilityUnknown` permanece explícito.

El [proof compacto](compiled-model-metadata-proof.v1.md) guarda el directorio
original y raw Node/Mesh/material/subsets/ExportFlags necesarios, más prefijos
de 40 bytes de Physical/DataStream. Incluye los 242 bytes del Node con props;
no lo trunca al header de 220. Un prefijo no se entrega como chunk completo.
No conserva geometría visual ni crea un CGF disperso de tamaño fuente.

El loader verifica rangos, filas canónicas, hashes retenidos y coherencia de
todos los intervalos conocidos. Los source offsets y los storage offsets son
espacios separados. El SHA del CGF con bytes omitidos sigue siendo procedencia
del compilador, no un hash recalculable desde el proof. Los datos de tres
fuentes suman 72.644 bytes; sus proofs suman 8.694, más descriptores/índices.
La comparación es serializada y no cuantifica RAM de proceso o Zone.

## Payload externo cargable

`LoadExternalPhysicalMeshCompact(path, expectedSHA, provenance)` carga el
envelope tipado `AA10EXT`, sin CGF. El parser privado acepta también un subspan
inmutable con capacidad recortada; puede compartir el futuro buffer V3 sin
copiar el payload. No fabrica un PhysicalBlob embebido ni una cabecera nativa.

Importación y carga comparten el validador del framing físico/remapeo:
selector externo, mapas, límites COBB, EOF y vista de compacción. El loader
comprueba además tamaños exactos de XYZ/índices/materiales, finitud, rangos,
MatID0..127 del perfil y coherencia estructural de la provenance. El directorio
declarado debe caber al menos hasta la mayor fila original referenciada. El
hash del chunk físico se recalcula desde su Header40 y blob retenidos.

La provenance se suministra por valor: CGF/header/chunks/hashes/slot. Algunos
bytes originales, como los raw Mesh/subsets o headers de streams, no forman
parte del envelope geométrico; el loader no puede autenticar sus hashes desde
este payload solo. El SHA obligatorio del payload y el manifiesto del caller
son su frontera de confianza. El catálogo V3 deberá vincular ese valor al
proof de metadata y a sus prefijos; ese enlace todavía no está implementado.

Shield conserva un payload de 5.630 bytes y ningún puntero al CGF completo.
La carga pública posee sus bytes incluso si luego cambia el archivo. La
carga privada comparte exactamente el subspan transferido. No se calculan
normales visuales ni arrays por instancia.

## Dos procesos de aceptación

`python Scripts/RunAa10ZoneGoCompactModelProof.py` construye desde HEAD48 con
ocho overlays explícitos (siete Go y el registro de tres fuzzers). El build
del módulo y vet pasan. La aceptación usa dos procesos Linux separados:

1. El productor monta los CGF originales en sólo lectura. Sus 22 pruebas
   verifican inspector/proof/importador, consulta externa, roundtrip del
   loader y negativos; emite tres proofs, payload y provenance.
2. El consumidor monta sólo esos archivos y el corpus de consultas. Dos
   pruebas rederivan la evidencia de los tres modelos y realizan nueve
   consultas/666 hojas/12 candidatos con coincidencia en bits. Comprueban
   también que el directorio original y el CGF no están disponibles.

Ninguna focalizada se salta. El fuzzer final del loader completa 1.152 casos;
se conserva como smoke limitado, junto a los del inspector (1.452) y proof
(5.340). No se repiten los fuzzers de autor ni la batería general. Hay 53
targets registrados. Los tests incluyen prefijos/truncados, source directory
inválido, corrupción de payload/provenance y ownership del subspan/archivo.

El primer wrapper de integración usó una raíz de CGF distinta de la esperada
por el corpus Node; falló una prueba por archivo inexistente. Se corrigió el
mount, conservando el intento y sin cambiar el predicado o los datos fuente.
La extracción del helper compartido tuvo un guard de edición que se detuvo
antes de escribir; el valor esperado se corrigió y los tests finales cubren
la fuente realmente publicada.

La política Node sigue cualificada por el
[contrato de carga compilada](native-cgf-node-transform-binding.v1.md): no
demuestra valores runtime de configuración, admisión ni inmutabilidad total
de CMesh tras consumidores posteriores. Estas APIs consultan datos archivados.

Evidencia en `artifacts/zonego/compact-model-proof` y cierre
`artifacts/zonego/accepted-increment-49`. El catálogo V3, sus bindings/consulta
y los cuatro brushes compuestos restantes son trabajo posterior necesario.
La escena aceptada permanece 84/22/10. No se habilitan colisión World, AI ni
ZoneLoaded; el ahorro de una Zone funcional equivalente sigue pendiente.
