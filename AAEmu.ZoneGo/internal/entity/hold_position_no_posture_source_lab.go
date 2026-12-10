package entity

import (
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const SharedHoldNoPostureSourceSHA256Lab = "da683a439f64e6113224559d2bd9676afc4fdc1abfac7492f20c58fe1d9f6ddc"

// Native390b3440 returns null for an absent posture set;390b34d0 then does
// nothing for both enter and destructor. This is not animation0 or a World ACK.
func decodeSharedHoldNoPostureSourceLab(data []byte) (*SharedHoldPositionSourceLab, error) {
	d, err := decodeHoldPositionDocumentLab(data)
	if err != nil || d.Scope != "aa10-original-hold-position-no-posture3597-v1" || len(d.Templates) != 1 {
		return nil, fmt.Errorf("original no-posture3597 source shape required")
	}
	r := d.Templates[0]
	if r.ID != 3597 || !qualifiedHoldTemplateCoreLab(r) || r.Level != 50 || r.Faction != 101 ||
		r.WeaponPack != 130 || r.Mainhand != 0 || r.Holdable != 0 || *r.PostureSet != 0 || *r.DefaultAnim != 0 ||
		r.RowSHA != "4be4cf9da72067fa4d436bd65a45822e417ca421e3479738b3d15d6df1379716" {
		return nil, fmt.Errorf("unqualified absent default posture source")
	}
	return &SharedHoldPositionSourceLab{templates: map[uint32]holdPositionTemplateLab{3597: r}}, nil
}

func (c *Content) loadSharedHoldNoPostureSourceLab(input NavigationAsset) (*SharedHoldPositionSourceLab, error) {
	if c == nil || input.SHA256 != SharedHoldNoPostureSourceSHA256Lab {
		return nil, fmt.Errorf("pinned original no-posture source required")
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	if c.holdNoPostureAssets[input] {
		return c.holdNoPosture, nil
	}
	data, err := asset.Read(input.Path, input.SHA256, 64<<10)
	if err != nil {
		return nil, err
	}
	if c.holdNoPosture == nil {
		c.holdNoPosture, err = decodeSharedHoldNoPostureSourceLab(data)
		if err != nil {
			return nil, err
		}
	}
	if c.holdNoPostureAssets == nil {
		c.holdNoPostureAssets = make(map[NavigationAsset]bool)
	}
	c.holdNoPostureAssets[input] = true
	return c.holdNoPosture, nil
}
