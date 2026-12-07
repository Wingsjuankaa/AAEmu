package entity

import (
	"fmt"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var frontierActorSummarySink GoActorSessionSummary
var frontierFactsSummarySink GoWorldThreatFactsSummary

// All lives are admitted by the current core, not manufactured live-map entries.
// Fixture C#57 body is reused with only its u24 ObjID changed; each BEGIN receives
// the newly computed complete-body SHA. This is synthetic population DATA, not a
// claim of10k World clients. No NPC pool or facts rows are needed for this workload.
func frontierSummaryCore(b *testing.B, n int) *GoWorldThreatFactsCoordinator {
	b.Helper()
	request, ack := goHelloPair()
	request.Profile, request.Features = wire.GoActorProfileWorldStateV4, wire.GoActorWorldStateFeaturesV4
	ack.Profile, ack.Features = request.Profile, request.Features
	core, err := NewGoActorSession(request, ack, n, nil)
	if err != nil {
		b.Fatal(err)
	}
	c, err := NewGoWorldThreatFactsCoordinator(core, aggro.WorldThreatFactsLimitsLab{MaxOwners: 1, MaxRowsPerOwner: 1, MaxRelations: 1})
	if err != nil {
		b.Fatal(err)
	}
	body := goPlayerFixture(b)
	sequence := uint64(0)
	for i := 1; i <= n; i++ {
		body[0], body[1], body[2] = byte(i), byte(i>>8), byte(i>>16)
		ctx := goBegin(body, uint32(i), wire.GoActorCharacter, uint64(i))
		if _, has, err := c.ApplyContext(ctx); err != nil || has {
			b.Fatal("BEGIN", has, err)
		}
		if _, err := c.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); err != nil {
			b.Fatal("typed body", err)
		}
		if i%2 == 1 {
			sequence++
			observation := wire.ActorObservation{Epoch: ack.Epoch, Sequence: sequence, ZoneID: 129, InstanceID: 7,
				WorldStateRevision: 1, Actor: factsLife(ctx), State: wire.ActorObservationState{
					RuntimeWorldID: 7, CoordinateFrame: wire.ActorObservationWorldFrame,
					Flags: wire.ActorObservationVisible, HP: 1, Scale: 1}}
			if _, replayed, err := c.ApplyActorObservation(observation); err != nil || replayed {
				b.Fatal("observation", replayed, err)
			}
		}
	}
	got := core.Summary()
	if got.Players != n || got.NPCs != 0 || got.Pending != 0 || got.Observed != (n+1)/2 {
		b.Fatal("fixture summary", got)
	}
	if c.Summary().Table.Owners != 0 {
		b.Fatal("facts table workload must remain empty")
	}
	b.Cleanup(c.Close)
	return c
}

func BenchmarkSummaryCostFrontierSession(b *testing.B) {
	for _, n := range []int{1, 128, 1024, 10000} {
		b.Run(fmt.Sprintf("N%d", n), func(b *testing.B) {
			b.StopTimer()
			c := frontierSummaryCore(b, n)
			b.ReportAllocs()
			b.ResetTimer()
			b.StartTimer()
			for i := 0; i < b.N; i++ {
				frontierActorSummarySink = c.actors.Summary()
			}
			b.StopTimer()
		})
	}
}

func BenchmarkSummaryCostFrontierObservationDiagnostics(b *testing.B) {
	for _, n := range []int{1, 128, 1024, 10000} {
		b.Run(fmt.Sprintf("N%d", n), func(b *testing.B) {
			b.StopTimer()
			c := frontierSummaryCore(b, n)
			b.ReportAllocs()
			b.ResetTimer()
			b.StartTimer()
			// Exact eager Summary-expression pair currently constructed for an
			// observation Event even when Observe==nil. No wire/TCP/apply/JSON
			// time is included, and there are no facts owners/terminal scans.
			for i := 0; i < b.N; i++ {
				frontierActorSummarySink = c.actors.Summary()
				frontierFactsSummarySink = c.Summary()
			}
			b.StopTimer()
		})
	}
}
