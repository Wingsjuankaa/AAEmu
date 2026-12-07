# World threat facts: private H3 laboratory profile v1

World remains the synchronous numeric and credit authority. Go receives complete absolute owner snapshots for a bounded operational replica. This module does not calculate threat, rescale components, repeat a skill, select a target, run AI, or prove native AddAggro semantics. World death, loot and quest processing do not await this protocol.

The author source context is commit `dfa4e811611da476fb55ceb147ef717a7caf871d` (increment 61) plus exactly the four new wire/table files. Hello, actor lifecycle, life resolution, coordinator, peer and C# frontend are separate integration owners. Existing ActorV1 and DirectV2 bodies are unchanged by these four files.

## Negotiation and framing

The integration contract requires exact H3 magic/version 3/features `0x2f`: actor capabilities `0xf` plus facts bit `0x20`, without DirectV2 bit `0x10`. Facts use opcodes `0x7f05` (snapshot) and `0x7f06` (ACK). The codec cannot negotiate or authorize dispatch; actor-only and H2 sessions must reject these operations. H3 must reject DirectV2 operations. No downgrade ACK is permitted.

The snapshot body is `112 + 60 * count` bytes, at most 7,792 for 128 rows. With the existing four-byte private frame prefix the maximum snapshot frame is 7,796. The fixed ACK body is 144 bytes (148 framed). A C# frontend receiving ACKs needs only the H3 bound 148, not a 64 KiB connection buffer; V1/H2 receive bounds remain their own profile limits.

All integers are little endian. Reserved bytes and unknown flags are rejected. Decoders require exact body size and EOF before publishing a DTO. The proposed-schema Python builder in `artifacts/zonego/world-threat-facts-lab` is independent of Go source and generates fixtures, not DLL captures.

## Stable life and rows

| Life48 offset | Field |
|---:|---|
| 0 | Token u64 |
| 8 | ObjID u32 |
| 12 | Kind u8: Player 0, NPC 1 |
| 13 | Three zero reserved bytes |
| 16 | Actor snapshot SHA-256, 32 raw bytes |

Token, epoch, sequence and nonzero revisions are restricted to positive signed-64 range; ObjID is 1..0xffffff. A zero digest is structurally permitted: matching a live actor/SHA belongs to the coordinator. Only NPCs own tables. Sources may be Player or NPC, including the exact same owner life. The shared ObjID namespace prohibits two distinct lives with the same ID within one snapshot. Source tokens cannot repeat under different IDs.

A row is Life48 followed by Damage i32 at 48, Heal i32 at 52 and Direct i32 at 56. Rows must already be strictly ObjID-ascending. Encoding neither sorts nor mutates input. Raw signed zero, negative and extreme components are retained. `Total()` derives low-32-bit wrapping Damage + Heal + Direct; no total word, stats, getter, factor or float appears on this wire.

## Snapshot and ACK layout

| Snapshot offset | Field |
|---:|---|
| 0 | ASCII `AA10WTF1` |
| 8 | Schema u16 = 1 |
| 10 | Operation u16 = 1 |
| 12 | Exact body byte count u32 |
| 16 | Epoch u64 |
| 24 | Global facts sequence u64 |
| 32 | ZoneID i32, positive |
| 36 | InstanceID u32 |
| 40 | WorldRevision u64 |
| 48 | PreviousRevision u64 |
| 56 | Flags u32: baseline bit 0, ownerDead bit 1, all others zero |
| 60 | Row count u32, 0..128 |
| 64 | Owner Life48 |
| 112 | Zero or more Row60 values |

| ACK offset | Field |
|---:|---|
| 0 | ASCII `AA10WTA1` |
| 8 | Schema u16 = 1 |
| 10 | Accepted status u16 = 1; no other status supported |
| 12 | Exact body byte count u32 = 144 |
| 16..55 | Same epoch, sequence, scope and revisions as snapshot |
| 56 | SHA-256 of the complete canonical snapshot body, 32 bytes |
| 88 | Owner Life48 |
| 136 | Echo row count u32 |
| 140 | Echo baseline/ownerDead flags u32 |

The ACK is post-commit correlation, not a second calculation. A consumer must correlate all echoed fields, life and body SHA, not only sequence. Validation errors have no accepted ACK and leave the replica unchanged. Failure to write a post-commit ACK requires fail-close/purge and re-admission of the replica; it must not roll back or delay already synchronous World gameplay.

## Table state and lifecycle

`NewWorldThreatFactsLab` accepts one immutable scope `(Epoch, LocalSession, ZoneID, InstanceID)` and explicit limits: 1..10,000 owners, 1..128 rows per owner and 1..4,096 current relations. Generation is resolved locally by the coordinator and stored in the compact life key. It is not an additional wire field. The table does not retain actor SHA values or Unit references; the caller must resolve every wire life against the current actor core before calling it.

`ApplySnapshot(snapshot, canonicalSHA)` validates the entire proposed change before retaining input rows or modifying owners, metadata, global sequence or replay state. Scope, sorted rows, token/ID consistency, terminal sources, owner capacity and final relation count are checked first. It copies the accepted rows into private storage once. Accepted rows start with exact private capacity. Purge releases an empty row slice and copies surviving rows to exact capacity when retained capacity exceeds twice the current length; thus historical peaks do not accumulate across owners. Public snapshots copy rows out; lookup returns a value. Internal mutexes serialize mutations and permit concurrent quiescent reads. Caller input slices must not be mutated concurrently during a call.

A baseline is valid only for an absent owner in this replica, has PreviousRevision 0 and may start at any positive WorldRevision. Later full snapshots require PreviousRevision equal to the last confirmed owner revision and WorldRevision strictly greater, with gaps allowed for coalesced synchronous World changes. A baseline does not reset an existing owner. A Game resync must close and re-admit a replica, never rebase a terminal life.

Global sequence starts at 1 and advances exactly once per accepted new snapshot. Only the latest accepted request is replayable. A duplicate must have the same sequence, canonical wire SHA and an additional private digest of the full resolved DTO (including local generation). It returns the cached value ACK without reapplying. Altered DTOs cannot replay merely by reusing a supplied SHA. No unbounded replay journal or duplicate row set is retained. The coordinator remains responsible for computing the supplied SHA from the actual canonical body.

OwnerDead requires zero rows and leaves a terminal owner tombstone. Higher-revision empty terminal snapshots remain terminal; an alive snapshot cannot reactivate that life. Applying terminal state also removes that life as a source from other operational tables, preserving their WorldRevision and marking them OperationallyPruned. Such pruning does not claim that a new authoritative World snapshot was received.

`RemoveLife` removes the owner's table/tombstone and purges matching source relations from all remaining owners. It scans bounded compact rows instead of retaining a reverse graph. AffectedOwners are returned in ObjID order. Purge does not increase WorldRevision, cannot fail because a World revision is exhausted and invalidates the latest replay if its owner was removed or changed. After RETIRE the coordinator rejects stale life handles; this table does not retain an unbounded historical tombstone set. Close always purges owners, rows, metadata and replay state, including terminal or exhausted state, before any external observer is notified.

C# retains no quiet-view row graph in H3. It may conservatively invalidate confirmation metadata for every owner after lifecycle/UPDATE events. Terminal metadata must remain sticky for the life until RETIRE. Missing or pruned operational rows do not imply authoritative empty World aggro, native target eligibility or credit rights.

## API and validation

Wire exports `WorldThreatLife`, `WorldThreatRow`, `WorldThreatSnapshot`, `WorldThreatAck`, `Encode/DecodeWorldThreatSnapshot` and `Encode/DecodeWorldThreatAck`. `Validate()` checks shape only. The table exports scope/limits/life-key/row/snapshot/ACK/removal/summary value types and `ApplySnapshot`, `Snapshot`, `Lookup`, `IsTerminal`, `RemoveLife`, `Summary`, `Close`.

Author tests cover four independent Python vectors (empty baseline at revision 37, signed extremes/self row, terminal, 128-row maximum), exact framing, all truncation prefixes, malformed flags/reserved/ordering/life fields, input/output ownership, ACK allocation, revision gaps, replay conflict, terminal stickiness, source purge without revision invention, cache invalidation, self-edge removal, capacity and reject atomicity, revision/sequence exhaustion, detached reads and concurrency. The structured table fuzzer compares state against a separate map model; the wire fuzzer requires exact canonical round-trip for every accepted byte string.

The initial source-frozen Docker run passed eight top-level tests, vet for wire/aggro and five-second fuzz campaigns: wire 175,300 executions (5.369 s reported), table 120,030 (5.086 s). The 27.896-second complete command ran pinned Go 1.27.4, CPU2/RAM1GiB, no network, readonly root and RAM source/tmp/cache. The first attempt did not compile because a preexisting shared cache was not readable by UID65532; it is retained separately as infrastructure history. No source changed during either attempt. A subsequent RAM hardening revision changed only the table and its tests: six current table tests, aggro vet and 120,481 structured-fuzz executions (5.092 s) passed in 20.184 seconds, including peak-128 to empty purge and a cap <= 2 * current-length invariant. The unchanged wire reuses its first successful proof; its fuzz campaign was not repeated.

On this AMD64 build a compact resolved key is 24 bytes and a row is 40 bytes. Owner records, maps, slice headers, transient copies and allocator overhead are additional. Reachable table-owned row capacity is at most twice current row count after purge (zero when empty); this is not a peak-process-heap bound because replaced allocations may await GC and callers may retain detached snapshots. Zero-allocation assertions cover successful Lookup, IsTerminal and Summary, plus wire ACK encode/decode; they do not claim allocation-free mutation or a Zone memory saving. No target/AI implementation, World binding, native membership, surface/material mapping or runtime deployment is enabled by these files.
