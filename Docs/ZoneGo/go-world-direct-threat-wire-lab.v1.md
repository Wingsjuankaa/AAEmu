# Go-private World Direct wire laboratory profile

This codec carries a new, explicit World signed Direct-component operation. It does not implement NativeAddAggro, target selection, damage/heal, credit or an AI state machine. ActorV1 remains its original Hello1/version1/features0xf contract. The session selecting the new profile must negotiate Hello2/version2/features **exactly0x1f** in both directions before using the new opcodes; no subset ACK or downgrade is allowed. The body codec itself cannot authorize that session.

The implementation is `internal/wire/go_actor_world_direct_lab.go`. Its author context is published60 (`7f08a504f427e31e2e394741f0a53028e543cbcb`) plus only its two new Go files. Profile/actor/session integration belongs to the separately tested coordinator. Fresh getters, liveness and sequence state are not properties a stateless codec can prove.

## Fixed layout

All numbers are little endian. DirectCommand opcode **0x7f03**, body200B; DirectResult opcode **0x7f04**, body288B. The existing length prefix includes opcode and excludes itself, giving total frames204B and292B. These are private laboratory IDs, not native WZ/ZW IDs. No optional tails or resynchronization exist.

A `WorldDirectLife` occupies72B: token u64@0, expected context revision u64@8, ObjID u32@16, kind u8@20, zero padding@21..23, snapshot SHA256@24..55, then four getter/factor u32 words@56..71 in the ActorContext order (outgoing getter, incoming getter, outgoing factor, incoming factor). Kind0 is Player,1 is NPC. Revision must be at least2, with positive signed63-bit token/revision. Getters/factors must be finite and factors must preserve the exact existing float32 getter/100f relation, including signedzero. The session must additionally require a fresh UPDATE for each operation. An NPC self-row has identical owner/counterpart descriptors, so one UPDATE is sufficient.

| Command offset | Bytes | Meaning |
|---:|---:|---|
|0|8|AA10DTC1|
|8|2|body schema1|
|10|2|operation1 Direct|
|12|4|body bytes200|
|16|8|epoch|
|24|8|operation sequence|
|32|8|expected table revision|
|40|4|ZoneID i32|
|44|4|InstanceID u32|
|48|4|signed amount i32|
|52|4|zero reserved|
|56|72|owner NPC life/context|
|128|72|counterpart Player/NPC life/context|

Scope is shared by both lives; a different assignment cannot be expressed. Counterpart is the source and unit in charge in this profile; there is no third ambiguous ID. ObjIDs are1..0xffffff. Go-only generation and LocalSession are resolved locally and never accepted from World. Epoch/sequence are1..INT64_MAX; expected table revision is0..INT64_MAX-1. InstanceID retains its full uint32 domain.

| Result offset | Bytes | Meaning |
|---:|---:|---|
|0|8|AA10DTR1|
|8|2|schema1|
|10|2|operation1 Direct|
|12|4|body bytes288|
|16|8|epoch|
|24|8|sequence|
|32|8|previous table revision|
|40|8|new table revision|
|48|4|ZoneID i32|
|52|4|InstanceID u32|
|56|32|SHA256 of exact command body|
|88|72|owner echo|
|160|72|counterpart echo|
|232|16|before Direct/Damage/Heal/total, i32 each|
|248|16|after Direct/Damage/Heal/total, i32 each|
|264|4|source product f32 bits|
|268|4|incoming product f32 bits|
|272|4|source truncated i32|
|276|4|applied delta i32|
|280|4|flags: Created bit0 only|
|284|4|signed amount echo|

New revision is previous+1 without counter wrap. Before/after Damage and Heal are zero; total is the signed interpretation of the low32 component sum, therefore equal to Direct in this profile. AfterDirect is low32(beforeDirect+delta). Created requires zero before components; an existing zero row remains distinguishable. A zero delta still commits once and advances revision. Product words are finite and within the supported signed32 truncation range [-2^31,2^31); separate casts must match SourceTruncated/Delta. The codec does not recompute the multiplications or correlate amount/SHA against an outstanding request. The coordinator uses the independently validated World arithmetic table kernel, and the receiver validates that exact pending request/result pair.

## API and boundaries

`EncodeWorldDirectCommand` / `EncodeWorldDirectResult` return arrays by value (`[200]byte` / `[288]byte`) plus error; `DecodeWorldDirectCommand` / `DecodeWorldDirectResult` require exact slices and return detached values. Types expose `Validate()`. Invalid encoding returns an allzero output array and an error matching both `ErrBody` and `ErrWorldDirectWireLab`. No input slice, pointer or snapshot buffer is retained. Successful encode/decode allocate zero bytes in the author check.

`WorldDirectCommand` contains scope/epoch/sequence, ExpectedTableRevision, Amount, Owner and Counterpart. `WorldDirectResult` contains echoed scope/sequence/Amount/lives, RequestSHA256, PreviousTableRevision/TableRevision, Before/After `[3]int32`, BeforeTotal/AfterTotal, Arithmetic and Created. `WorldDirectArithmetic` contains product words and SourceTruncated/Delta. There is no Rejected-result status: validation/arithmetic/capacity errors must precede Direct commit, and the runtime closes on protocol failure rather than fabricating a success receipt. Once committed, transport failure is not rollback.

The integration contract additionally requires one receive-loop owner for actor core and table; exactnext operation sequence; one last-request-digest/result cache; UPDATE revision consumption per distinct life; purge as owner and counterpart before RETIRE ACK; and unconditional Close purge before observer. Cache invalidation includes any purge that changes the cached owner's table revision, even retirement of a different counterpart. C# must serialize fresh UPDATEACKs and Direct against external updates/lifecycle, keep pending completion indexed until quiet-view publication, and reject old assignment/life results. These are coordinator responsibilities, not satisfied by calling Decode alone.

The existing ActorV1 C# receive buffer stays84B. Only the explicitly negotiated Direct profile needs a maximum292B receive buffer for its fixed result; Hello remains36B. Snapshot framing on the Go receive side retains its existing bound. This does not require a64KiB C# scratch allocation per connection. Fragmentation must preserve absolute deadlines and must not reset the complete-frame deadline.

A separate quiet view may apply accepted component rows without calling `AddUnitAggro`, skill effects, HP changes, credit or target selection again. Existing `PublishAggro` is a potential explicit producer, but its uint amount/Hostile/CastAction behavior is broader than this signed Direct-only contract. Routing requires explicit caller gates; no blanket legacy relay replacement is implied.

## Evidence and limits

The private approved layout, original source map and proposed fixtures are in `artifacts/zonego/world-direct-threat-wire-frontier` (contract.v2.md; v1 preserved). The canonical bytes derive from a Python struct builder, not native captures: amount7, source factor1.5 and incoming factor1.25 produce10.5→10→12.5→12. The exact command SHA is `5bde4a21fa9571dfa294115971c2dc22d7f6f81f99a4ce686bacec39e1fc2ac9`; result SHA is `46173bf764427afd54ec3051c7f3b863b3f6919ff77e2308b740ea85cd008570`.

Author proof and source hashes are in `artifacts/zonego/world-direct-threat-wire-lab/validation.json`. The focused suite covers fixed layout, every truncation, reserved/unknown words, life and counter domains, signedzero/negative factors, strict int32 endpoints, wrapped delta, alias/ownership and zero allocation; a short structured fuzz run checks canonical decode/encode and input immutability. These checks do not establish negotiated runtime behavior, World thread ownership, atomic lifecycle integration, native MXCSR parity or a functional Zone. Those require the separate integration acceptance.
