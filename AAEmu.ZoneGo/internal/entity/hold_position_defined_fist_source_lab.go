package entity

import (
	"crypto/sha256"
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

// Compiler-qualified original AI15 definitions. This immutable catalog is not
// a placement/geometry certificate or a grant to create, fight or respawn actors.
const SharedHoldDefinedFist3SourceSHA256Lab = "c390083e34743fcdc4b92bce7cb4a100321351745d178b0c15053bb522984267"

func decodeSharedHoldDefinedFist3SourceLab(data []byte) (*SharedHoldPositionSourceLab, error) {
	// Retain exact original equipment, posture/talk and positive absence evidence;
	// a caller cannot enlarge membership by supplying plausible-looking rows.
	if fmt.Sprintf("%x", sha256.Sum256(data)) != SharedHoldDefinedFist3SourceSHA256Lab {
		return nil, fmt.Errorf("pinned original defined-posture fist3 source required")
	}
	d, err := decodeHoldPositionDocumentLab(data)
	if err != nil || d.Scope != "aa10-shared-hold-position-defined-fist3-v1" || len(d.Templates) != 332 {
		return nil, fmt.Errorf("original defined-posture fist3 source shape")
	}
	s := &SharedHoldPositionSourceLab{templates: make(map[uint32]holdPositionTemplateLab, len(d.Templates))}
	var previous uint32
	for _, r := range d.Templates {
		if r.ID <= previous || (r.Model != 10 && r.Model != 11) || !qualifiedHoldTemplateCoreModelLab(r, r.Model) ||
			r.Level < 1 || r.Level > 127 || r.Faction == 0 || r.WeaponPack == 0 || r.Mainhand != 0 || r.Holdable != 0 ||
			*r.PostureSet == 0 || *r.DefaultAnim == 0 || r.TalkAnim == nil || len(r.RowSHA) != 64 {
			return nil, fmt.Errorf("unsupported original defined-posture fist3 template")
		}
		previous = r.ID
		s.templates[r.ID] = r
	}
	return s, nil
}

func (c *Content) loadSharedHoldDefinedFist3SourceLab(input NavigationAsset) (*SharedHoldPositionSourceLab, error) {
	if c == nil || input.SHA256 != SharedHoldDefinedFist3SourceSHA256Lab {
		return nil, fmt.Errorf("qualified shared defined-posture fist3 source required")
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	if c.holdDefinedFist3Assets[input] {
		return c.holdDefinedFist3, nil
	}
	data, err := asset.Read(input.Path, input.SHA256, 512<<10)
	if err != nil {
		return nil, err
	}
	if c.holdDefinedFist3 == nil {
		source, err := decodeSharedHoldDefinedFist3SourceLab(data)
		if err != nil {
			return nil, err
		}
		c.holdDefinedFist3 = source
	}
	if c.holdDefinedFist3Assets == nil {
		c.holdDefinedFist3Assets = make(map[NavigationAsset]bool)
	}
	c.holdDefinedFist3Assets[input] = true
	return c.holdDefinedFist3, nil
}
