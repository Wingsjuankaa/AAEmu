package entity

import (
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const SharedHoldNoPostureSourceSHA256Lab = "da683a439f64e6113224559d2bd9676afc4fdc1abfac7492f20c58fe1d9f6ddc"
const SharedHoldNoPostureArmedSourceSHA256Lab = "563dd5466969e4ca38b4cc4b6474a4a6a636a1a7097f615bff3a0ea514cb0b01"

// Native390b3440 returns null for an absent posture set;390b34d0 then does
// nothing for both enter and destructor. This is not animation0 or a World ACK.
func decodeSharedHoldNoPostureSourceLab(data []byte) (*SharedHoldPositionSourceLab, error) {
	d, err := decodeHoldPositionDocumentLab(data)
	if err != nil || len(d.Templates) != 1 {
		return nil, fmt.Errorf("original no-posture source shape required")
	}
	r := d.Templates[0]
	var level, faction, pack, hand, holdable uint32
	var rowSHA string
	switch r.ID {
	case 3597:
		level, faction, pack, hand, holdable = 50, 101, 130, 0, 0
		rowSHA = "4be4cf9da72067fa4d436bd65a45822e417ca421e3479738b3d15d6df1379716"
	case 10584:
		level, faction, pack, hand, holdable = 7, 115, 38, 1830, 9
		rowSHA = "62f0722a2475678c021bba519774ef34426e3549124d1009c82568435245f017"
	default:
		return nil, fmt.Errorf("unqualified no-posture template")
	}
	if d.Scope != fmt.Sprintf("aa10-original-hold-position-no-posture%d-v1", r.ID) ||
		!qualifiedHoldTemplateCoreLab(r) || r.Level != level || r.Faction != faction ||
		r.WeaponPack != pack || r.Mainhand != hand || r.Holdable != holdable || *r.PostureSet != 0 || *r.DefaultAnim != 0 || r.RowSHA != rowSHA {
		return nil, fmt.Errorf("unqualified absent default posture source")
	}
	return &SharedHoldPositionSourceLab{templates: map[uint32]holdPositionTemplateLab{r.ID: r}}, nil
}

func (c *Content) loadSharedHoldNoPostureSourceLab(input NavigationAsset) (*SharedHoldPositionSourceLab, error) {
	if c == nil || (input.SHA256 != SharedHoldNoPostureSourceSHA256Lab && input.SHA256 != SharedHoldNoPostureArmedSourceSHA256Lab) {
		return nil, fmt.Errorf("pinned original no-posture source required")
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	if c.holdNoPostureAssets[input] {
		return c.holdNoPostureBySHA[input.SHA256], nil
	}
	data, err := asset.Read(input.Path, input.SHA256, 64<<10)
	if err != nil {
		return nil, err
	}
	source := c.holdNoPostureBySHA[input.SHA256]
	if source == nil {
		source, err = decodeSharedHoldNoPostureSourceLab(data)
		if err != nil {
			return nil, err
		}
		if c.holdNoPostureBySHA == nil {
			c.holdNoPostureBySHA = make(map[string]*SharedHoldPositionSourceLab)
		}
		c.holdNoPostureBySHA[input.SHA256] = source
	}
	if c.holdNoPostureAssets == nil {
		c.holdNoPostureAssets = make(map[NavigationAsset]bool)
	}
	c.holdNoPostureAssets[input] = true
	return source, nil
}
