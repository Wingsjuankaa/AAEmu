package entity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// This qualified kernel selects active None0/Sequence1 proposals. The current
// catalog loader admits original AI27/param1087 only; the bounded loops do not
// specialize skill IDs or list/sequence lengths.
// It neither runs an AI goal pipe nor authorizes Skill.Use, damage or movement.
// Source anchors: cryaction 3054cb09..cbc0 (None0/Sequence1), cryAI
// 311643a4/311585b4/31158644, server 39327a20/39329950/39328df0/39327cf0.
// The exact-byte dossier is detection-consumer-frontier/ai-skill-lists-93.
var ErrAISequenceUnsupportedLab = errors.New("unsupported qualified AI sequence facts")

const AISequenceRaw1087SHA256Lab = "d6234cc89b83bab7388b0afd95dad7e43f18f4cd2db63c479fa249ac884d0fbc"

type AISequenceSkillDefinitionLab struct {
	SkillType     uint32   `json:"skill_type"`
	Delay         int32    `json:"delay"` // Original integer; no guessed time unit.
	Strafe        bool     `json:"strafe"`
	PresentFields []string `json:"present_fields"`
}

type AISequenceListDefinitionLab struct {
	UseType       uint8                          `json:"use_type"`
	Dice          uint32                         `json:"dice"`
	HealthRange   [2]float64                     `json:"health_range"`
	Skills        []AISequenceSkillDefinitionLab `json:"skills"`
	PresentFields []string                       `json:"present_fields"`
}

type aiSequenceAtomLab struct {
	skill  uint32
	delay  int32
	strafe bool
}
type aiSequenceListLab struct {
	dice   uint32
	health [2]float64
	skills []aiSequenceAtomLab
}

// All definition storage is private and copied once at compilation. Share this
// pointer between lives; a cursor contains no slices, plan, provider or actor.
type AISequencePlanLab struct {
	lists          []aiSequenceListLab
	templateID     uint32
	valid          bool
	phaseBaseKnown bool
	phaseBaseFlags uint32
	geometry       []AISkillGeometryDefinitionLab // Shared source metadata, never per-life state.
}

type AISequenceCallerFlagsLab struct {
	AllowBase, AllowNearest, AllowOtherTargets bool
}

// PhaseBaseCallerFlagsLab describes only the source-qualified phase_base pipe.
// A definitions-only Compile plan has no caller provenance. The consumer must
// still qualify live pipe/phase activation; this supplies no target, pretest,
// active-phase result or authorization to execute a skill.
func (p *AISequencePlanLab) PhaseBaseCallerFlagsLab() (AISequenceCallerFlagsLab, bool) {
	if p == nil || !p.valid || !p.phaseBaseKnown {
		return AISequenceCallerFlagsLab{}, false
	}
	// COPUseSkill bit0/bit2 feed Pick arguments4/5; argument6 is constant1.
	return AISequenceCallerFlagsLab{p.phaseBaseFlags&1 != 0, p.phaseBaseFlags&4 != 0, true}, true
}

func CompileAISequencePlanLab(phase uint8, defs []AISequenceListDefinitionLab) (*AISequencePlanLab, error) {
	if phase != 0 || len(defs) < 1 || len(defs) > 16 {
		return nil, fmt.Errorf("AI plan requires None0 and bounded lists")
	}
	p := &AISequencePlanLab{lists: make([]aiSequenceListLab, len(defs))}
	for i, d := range defs {
		if d.UseType != 1 || d.Dice > 100 || d.HealthRange[0] < 0 || d.HealthRange[1] > 100 || d.HealthRange[0] > d.HealthRange[1] || len(d.Skills) < 1 || len(d.Skills) > 64 {
			return nil, fmt.Errorf("AI list %d is outside qualified Sequence1 domain", i)
		}
		for _, h := range d.HealthRange {
			if math.IsNaN(h) || math.IsInf(h, 0) || float64(float32(h)) != h {
				return nil, fmt.Errorf("AI health endpoint is not a native f32 value")
			}
		}
		p.lists[i].dice, p.lists[i].health = d.Dice, d.HealthRange
		p.lists[i].skills = make([]aiSequenceAtomLab, len(d.Skills))
		for j, s := range d.Skills {
			if s.SkillType == 0 || s.SkillType > 0xffffff || float64(float32(s.Delay)) != float64(s.Delay) {
				return nil, fmt.Errorf("AI skill %d:%d is outside qualified numeric domain", i, j)
			}
			p.lists[i].skills[j] = aiSequenceAtomLab{s.SkillType, s.Delay, s.Strafe}
		}
	}
	p.valid = true
	return p, nil
}

// LoadAISequencePlanLab reads the bounded compiler DTO, not Lua. Provenance is
// checked for the qualified source role; the enclosing asset loader must also
// verify its configured byte hash. No decoder/compiler version grants runtime
// capability. Unknown semantic fields fail rather than supplying defaults.
func LoadAISequencePlanLab(data []byte) (*AISequencePlanLab, error) {
	if len(data) == 0 || len(data) > 256*1024 {
		return nil, fmt.Errorf("AI catalog size")
	}
	var d struct {
		SchemaVersion int                      `json:"schema_version"`
		Geometry      []aiSkillGeometryJSONLab `json:"skill_geometry"`
		Scope         string                   `json:"scope"`
		Provenance    json.RawMessage          `json:"provenance"`
		CallerProfile *struct {
			Pipe         string  `json:"pipe"`
			Operation    string  `json:"operation"`
			Blocking     *bool   `json:"blocking"`
			Flags        *uint32 `json:"flags"`
			Lua          string  `json:"lua_sha256"`
			ActionModule string  `json:"action_module_sha256"`
			AIModule     string  `json:"ai_module_sha256"`
		} `json:"caller_profile"`
		Templates []struct {
			TemplateID      uint32 `json:"template_id"`
			AIFileID        uint32 `json:"ai_file_id"`
			AIParamID       uint32 `json:"ai_param_id"`
			SourceRowSHA256 string `json:"source_row_sha256"`
		} `json:"templates"`
		Parameters []struct {
			ID              uint32                        `json:"id"`
			RawSHA256       string                        `json:"raw_sha256"`
			SourceRowSHA256 string                        `json:"source_row_sha256"`
			Phase           *uint8                        `json:"phase_change_type"`
			PhaseOrigin     string                        `json:"phase_origin"`
			Lists           []AISequenceListDefinitionLab `json:"lists"`
		} `json:"parameters"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return nil, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("AI catalog trailing data")
	}
	if d.SchemaVersion != 3 || len(d.Templates) != 1 || len(d.Parameters) != 1 {
		return nil, fmt.Errorf("AI catalog schema/cohort")
	}
	caller := d.CallerProfile
	if caller == nil || caller.Pipe != "phase_base" || caller.Operation != "useskill" || caller.Blocking == nil || !*caller.Blocking || caller.Flags == nil || *caller.Flags != 7 || caller.Lua != "b589c94281edcdce77dbd6057f7d5f7d019878ed40e50c79c9cdcd65b6be908f" || caller.ActionModule != "a676fb8c6355f8225cde0590501ad169fc275c62170b15e29b0dffce2b27c05b" || caller.AIModule != "a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921" {
		return nil, fmt.Errorf("AI phase_base caller provenance/profile")
	}
	t, p := d.Templates[0], d.Parameters[0]
	if t.TemplateID != 8172 || t.AIFileID != 27 || t.AIParamID != 1087 || p.ID != 1087 || p.RawSHA256 != AISequenceRaw1087SHA256Lab || p.Phase == nil || p.PhaseOrigin != "original ai_file27 Lua default PHASE_TYPE_NONE" {
		return nil, fmt.Errorf("AI catalog original mapping/source")
	}
	// Effective zero is explicit in the compiler DTO. Raw-source absence is
	// represented by present_fields, never by omitting/nulling effective delay.
	var required struct {
		Parameters []struct {
			Lists []struct {
				Skills []struct {
					Delay *int32 `json:"delay"`
				} `json:"skills"`
			} `json:"lists"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(data, &required); err != nil {
		return nil, err
	}
	for _, q := range required.Parameters {
		for _, l := range q.Lists {
			for _, s := range l.Skills {
				if s.Delay == nil {
					return nil, fmt.Errorf("AI catalog effective delay missing/null")
				}
			}
		}
	}
	var provenance struct {
		Role           string `json:"source_role"`
		SQLite         string `json:"source_sqlite_sha256"`
		Lua            string `json:"lua_default_sha256"`
		Constants      string `json:"constants_module_sha256"`
		GeometryModule string `json:"native_geometry_module_sha256"`
		GeometryLoader string `json:"native_skill_loader_rva"`
		GeometryCopy   string `json:"native_skill_copy_rva"`
	}
	if err := json.Unmarshal(d.Provenance, &provenance); err != nil {
		return nil, err
	}
	if provenance.Role != "authoritative_full_r575" || provenance.SQLite != "87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f" || provenance.Lua != "0112202ae5b27b50b96382eadc057d830973a16738b62df8f83bd2dccf3105ab" || provenance.Constants != "a676fb8c6355f8225cde0590501ad169fc275c62170b15e29b0dffce2b27c05b" {
		return nil, fmt.Errorf("AI catalog provenance")
	}
	if provenance.GeometryModule != "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a" || provenance.GeometryLoader != "0xae6d50" || provenance.GeometryCopy != "0xac4c70" {
		return nil, fmt.Errorf("AI skill geometry source profile")
	}
	for _, l := range p.Lists {
		if !aiSequenceFieldsLab(l.PresentFields, []string{"useType", "dice", "healthRange", "skills"}) {
			return nil, fmt.Errorf("AI1087 list source presence")
		}
		for _, s := range l.Skills {
			if !aiSequenceFieldsLab(s.PresentFields, []string{"skillType", "delay", "strafe"}) {
				return nil, fmt.Errorf("AI1087 skill source presence")
			}
		}
	}
	// Current catalog admission remains exact1087; the same Sequence1 kernel
	// itself has bounded variable counts and no skill-ID-specific rules.
	expected := [2][3]uint32{{20276, 39547, 39549}, {39552, 39547, 39549}}
	if len(p.Lists) != 2 {
		return nil, fmt.Errorf("AI1087 list count")
	}
	for i, l := range p.Lists {
		if l.Dice != 100 || l.HealthRange != [2]float64{0, 100} || len(l.Skills) != 3 {
			return nil, fmt.Errorf("AI1087 list content")
		}
		for k, s := range l.Skills {
			if s.SkillType != expected[i][k] || s.Delay != 0 || !s.Strafe {
				return nil, fmt.Errorf("AI1087 skill content")
			}
		}
	}
	plan, err := CompileAISequencePlanLab(*p.Phase, p.Lists)
	if err == nil {
		plan.templateID = 8172
		plan.phaseBaseKnown = true
		plan.phaseBaseFlags = *caller.Flags
		plan.geometry, err = loadAISkillGeometryLab(d.Geometry, plan.lists)
		if err != nil {
			return nil, err
		}
	}
	return plan, err
}

func aiSequenceFieldsLab(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type AISequenceCursorLab struct {
	NPC, Target GoActorRef
	UseType     uint8
	ListIndex   int32
	SkillIndex  uint32
}

func aiSequenceRefLab(r GoActorRef, kind wire.GoActorKind) bool {
	return r.Kind == kind && r.ID > 0 && r.ID <= 0xffffff && r.ZoneID > 0 && r.InstanceID != math.MaxUint32 &&
		r.Epoch > 0 && r.Epoch <= wire.GoActorMaxCounter && r.WorldToken > 0 && r.WorldToken <= wire.GoActorMaxCounter &&
		r.Generation > 0 && r.Generation <= wire.GoActorMaxCounter && r.LocalSession > 0 && r.LocalSession <= wire.GoActorMaxCounter
}

func NewAISequenceCursorLab(npc, target GoActorRef) (AISequenceCursorLab, error) {
	c := AISequenceCursorLab{NPC: npc, Target: target, UseType: 5, ListIndex: -1}
	if !aiSequenceRefLab(npc, wire.GoActorNPC) || !aiSequenceRefLab(target, wire.GoActorCharacter) || npc.ID == target.ID || npc.Epoch != target.Epoch || npc.LocalSession != target.LocalSession || npc.ZoneID != target.ZoneID || npc.InstanceID != target.InstanceID {
		return AISequenceCursorLab{}, fmt.Errorf("%w: full life/scope", ErrAISequenceUnsupportedLab)
	}
	return c, nil
}

type AISequenceCheckStageLab uint8

const (
	AISequenceContinueLab AISequenceCheckStageLab = iota + 1
	AISequenceGatherLab
	AISequenceWeightedLab
	AISequenceNearestLab
	AISequenceRangeLab
)

// A provider must qualify these against the current exact World lives. Native
// test0 is a selection pretest, never World commit. CounterPresent means an
// own/tag counter >0 (39bf7f90 flag1 excludes owner/global counters), not a
// predicted cooldown time. Distinct stages preserve revalidation semantics.
type AISequenceSkillFactsLab struct {
	Stage                                    AISequenceCheckStageLab
	ListIndex, SkillIndex                    int
	SkillType                                uint32
	Known, Exists                            bool
	NativeTestCode                           uint8
	OwnTagCounterKnown, OwnTagCounterPresent bool
	RangeKnown                               bool
	RangeWord0                               uint32
	EffectiveRange32                         float32
}

type AISequenceBaseFactsLab struct {
	Known, Exists, RangeKnown bool
	SkillType                 uint32
	Delay                     int32
	Strafe                    bool
	RangeWord0                uint32
	EffectiveRange32          float32
}

type AISequenceFactsLab struct {
	NPC, Target                                            GoActorRef
	TemplateID                                             uint32
	Qualified, ActivePhaseKnown, ActivePhaseContext        bool
	TargetKnown, TargetPresent                             bool
	HealthKnown                                            bool
	HealthPercent                                          float64 // Native f32 result promoted to double, supplied rather than recomputed.
	DistanceKnown                                          bool
	Distance32                                             float32
	FlagsKnown, AllowBase, AllowNearest, AllowOtherTargets bool // Actual caller values are not inferred.
	OtherTargetsKnown                                      bool
	OtherTargetCount                                       int
	Checks                                                 []AISequenceSkillFactsLab
	Base                                                   AISequenceBaseFactsLab
}

type AISequenceDecisionLab uint8

const (
	AISequenceUnsupportedLab AISequenceDecisionLab = iota
	AISequenceNoPickLab
	AISequenceWaitLab
	AISequencePickedLab
)

type AISequencePickLab struct {
	Decision                    AISequenceDecisionLab
	Cursor                      AISequenceCursorLab
	DrawsUsed                   int
	SkillType                   uint32
	Target                      GoActorRef
	Delay                       int32
	Strafe, Base, NeedsApproach bool
	RangeWord0                  uint32
	EffectiveRange32            float32
	// Native39325ed0 is an external finalization hook, not emulated here.
	FinalizeTargetHook bool
}

// PickAISequenceLab returns a proposal and new value cursor. No supplied slices
// or actors are retained. On unsupported facts, the original cursor is returned
// and DrawsUsed still records draws already consumed; do not compensate RNG.
// This kernel admits only the active single-current-target None0/Sequence1 arm.
func PickAISequenceLab(plan *AISequencePlanLab, cursor AISequenceCursorLab, facts AISequenceFactsLab, rawRNG []uint32) (AISequencePickLab, error) {
	original := cursor
	out := AISequencePickLab{Cursor: cursor, Target: cursor.Target}
	fail := func(reason string) (AISequencePickLab, error) {
		return AISequencePickLab{Decision: AISequenceUnsupportedLab, Cursor: original, DrawsUsed: out.DrawsUsed}, fmt.Errorf("%w: %s", ErrAISequenceUnsupportedLab, reason)
	}
	if plan == nil || !plan.valid || !facts.Qualified || facts.TemplateID == 0 || (plan.templateID != 0 && facts.TemplateID != plan.templateID) || !facts.ActivePhaseKnown || !facts.ActivePhaseContext || !facts.FlagsKnown || facts.NPC != cursor.NPC || facts.Target != cursor.Target || len(facts.Checks) > 16*64*5 {
		return fail("plan/context/full lives")
	}
	if _, err := NewAISequenceCursorLab(cursor.NPC, cursor.Target); err != nil {
		return fail("full lives")
	}
	if (cursor.UseType != 1 && cursor.UseType != 5) || (cursor.UseType == 5 && (cursor.ListIndex != -1 || cursor.SkillIndex != 0)) || (cursor.UseType == 1 && (cursor.ListIndex < 0 || int(cursor.ListIndex) >= len(plan.lists) || cursor.SkillIndex > uint32(len(plan.lists[cursor.ListIndex].skills)))) {
		return fail("cursor domain")
	}
	if !facts.TargetKnown {
		return fail("target presence unknown")
	}
	if !facts.TargetPresent {
		out.Decision = AISequenceNoPickLab
		return out, nil
	}
	// This plan admits only original default time[0,0]. Native39329950 checks
	// elapsed<lower or (upper!=0 && upper<elapsed): neither can reject ANY uint32
	// elapsed at those defaults. Require no fabricated context clock for an
	// unconsumed input. Non-default time windows remain rejected by the loader.
	if !facts.HealthKnown || math.IsNaN(facts.HealthPercent) || math.IsInf(facts.HealthPercent, 0) || float64(float32(facts.HealthPercent)) != facts.HealthPercent {
		return fail("native health unknown")
	}
	lookup := func(stage AISequenceCheckStageLab, i, k int) (AISequenceSkillFactsLab, bool) {
		var v AISequenceSkillFactsLab
		count := 0
		for _, x := range facts.Checks {
			if x.Stage == stage && x.ListIndex == i && x.SkillIndex == k {
				v = x
				count++
			}
		}
		return v, count == 1 && v.Known && v.SkillType == plan.lists[i].skills[k].skill
	}
	draw := func() (uint32, bool) {
		if out.DrawsUsed >= len(rawRNG) {
			return 0, false
		}
		v := rawRNG[out.DrawsUsed]
		out.DrawsUsed++
		return v, v <= math.MaxInt32
	}
	reset := func() { cursor.UseType = 5; cursor.ListIndex = -1; cursor.SkillIndex = 0 }
	selectedI, selectedK := -1, -1
	// Continuation succeeds before the new-list search. A failed first skill
	// in another list cannot replace a valid current sequence continuation.
	if cursor.UseType == 1 && cursor.SkillIndex < uint32(len(plan.lists[cursor.ListIndex].skills)) {
		i, k := int(cursor.ListIndex), int(cursor.SkillIndex)
		v, ok := lookup(AISequenceContinueLab, i, k)
		if !ok {
			return fail("continuation test unknown")
		}
		if v.Exists && v.NativeTestCode == 0 {
			selectedI, selectedK = i, k
			cursor.SkillIndex++
		} else {
			if v.Exists && v.NativeTestCode == 8 {
				if !v.OwnTagCounterKnown {
					return fail("own/tag cooldown counter unknown")
				}
				if !v.OwnTagCounterPresent {
					out.Decision = AISequenceWaitLab
					out.Cursor = cursor
					return out, nil
				}
			}
			reset()
		}
	} else {
		reset()
	}
	eligible := func(i int) bool {
		return plan.lists[i].health[0] <= facts.HealthPercent && facts.HealthPercent <= plan.lists[i].health[1]
	}
	var admitted [16]int
	n := 0
	total := uint32(0)
	for i := range plan.lists {
		if !eligible(i) {
			continue
		}
		v, ok := lookup(AISequenceGatherLab, i, 0)
		if !ok {
			return fail("gather pretest unknown")
		}
		if v.Exists && v.NativeTestCode == 0 {
			admitted[n] = i
			n++
			total += plan.lists[i].dice
		}
	}
	if n != 0 {
		r, ok := draw()
		if !ok {
			return fail("weighted RNG unknown/domain")
		}
		denominator := total
		if denominator == 0 {
			denominator = 1
		}
		r %= denominator
		// Draw is deliberately consumed even with a prefilled continuation.
		if selectedI < 0 {
			for _, i := range admitted[:n] {
				if r < plan.lists[i].dice || total == 0 {
					v, ok := lookup(AISequenceWeightedLab, i, 0)
					if !ok {
						return fail("weighted revalidation unknown")
					}
					if v.Exists && v.NativeTestCode == 0 {
						selectedI, selectedK = i, 0
						cursor.UseType = 1
						cursor.ListIndex = int32(i)
						cursor.SkillIndex = 1
					}
					break
				}
				r -= plan.lists[i].dice
			}
		}
	}
	if selectedI < 0 && facts.AllowNearest {
		best := float32(math.MaxFloat32)
		bestI := -1
		for i := range plan.lists {
			if !eligible(i) {
				continue
			}
			v, ok := lookup(AISequenceNearestLab, i, 0)
			if !ok {
				return fail("nearest pretest unknown")
			}
			if !v.Exists {
				continue
			}
			if v.NativeTestCode == 0 {
				selectedI, selectedK = i, 0
				break
			}
			if v.NativeTestCode == 15 {
				if !facts.DistanceKnown || !finiteNumber(facts.Distance32) || facts.Distance32 < 0 || !v.RangeKnown || !finiteNumber(v.EffectiveRange32) || v.EffectiveRange32 < 0 {
					return fail("nearest distance/range unknown")
				}
				metric := float32(facts.Distance32 - v.EffectiveRange32)
				if !finiteNumber(metric) {
					return fail("nearest metric nonfinite")
				}
				if metric < best {
					best = metric
					bestI = i
				}
			}
		}
		if selectedI < 0 && bestI >= 0 {
			selectedI, selectedK = bestI, 0
			out.NeedsApproach = true
		}
		if selectedI >= 0 {
			cursor.UseType = 1
			cursor.ListIndex = int32(selectedI)
			cursor.SkillIndex = 1
		}
	}
	if selectedI < 0 && facts.AllowOtherTargets {
		if !facts.OtherTargetsKnown || facts.OtherTargetCount != 0 {
			return fail("remaining targets unknown/outside single-target cohort")
		}
	}
	if selectedI >= 0 {
		// Sequence1 yields one atom. Native still calls rand()%1 here.
		if _, ok := draw(); !ok {
			return fail("final atom RNG unknown/domain")
		}
		v, ok := lookup(AISequenceRangeLab, selectedI, selectedK)
		if !ok || !v.Exists || !v.RangeKnown || !finiteNumber(v.EffectiveRange32) || v.EffectiveRange32 < 0 {
			return fail("final range facts unknown")
		}
		atom := plan.lists[selectedI].skills[selectedK]
		out.SkillType = atom.skill
		out.Delay = atom.delay
		out.Strafe = atom.strafe
		out.RangeWord0 = v.RangeWord0
		out.EffectiveRange32 = v.EffectiveRange32
		out.Decision = AISequencePickedLab
	} else if facts.AllowBase {
		b := facts.Base
		if !b.Known {
			return fail("base descriptor unknown")
		}
		if b.Exists {
			if b.SkillType == 0 || b.SkillType > 0xffffff || !b.RangeKnown || !finiteNumber(b.EffectiveRange32) || b.EffectiveRange32 < 0 {
				return fail("base range/skill unknown")
			}
			out.Decision = AISequencePickedLab
			out.SkillType = b.SkillType
			out.Delay = b.Delay
			out.Strafe = b.Strafe
			out.Base = true
			out.RangeWord0 = b.RangeWord0
			out.EffectiveRange32 = b.EffectiveRange32
		} else {
			out.Decision = AISequenceNoPickLab
		}
	} else {
		out.Decision = AISequenceNoPickLab
	}
	out.Cursor = cursor
	out.FinalizeTargetHook = true
	return out, nil
}
