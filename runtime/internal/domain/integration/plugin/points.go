package plugin

import (
	"errors"
	"fmt"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Point is where other plugins can add values.
type Point struct {
	ID       ContributionID        `json:"id"`
	Contract *plugincontract.Point `json:"contract"`
}

// PointValue is what a plugin adds to a point.
type PointValue struct {
	ID       ContributionID        `json:"id"`
	Contract *plugincontract.Point `json:"contract"`
	Value    framevalue.JSON       `json:"value"`
}

func (p Point) name() string { return p.ID.String() }

func (d *Declaration) admitPoint(p *Point) error {
	if err := validateDeclarationID(p.name()); err != nil {
		return err
	}
	if p.Contract == nil {
		return errors.New("it has no contract")
	}
	for _, other := range d.Points {
		if other.ID == p.ID {
			return nil
		}
		if other.Contract.Identity() == p.Contract.Identity() {
			return fmt.Errorf("the point %q has the same contract", other.ID)
		}
	}
	return nil
}

func (v PointValue) name() string { return v.ID.String() }

func (d *Declaration) admitPointValue(v *PointValue) error {
	if err := validateDeclarationID(v.name()); err != nil {
		return err
	}
	if v.Contract == nil {
		return errors.New("it has no contract")
	}
	if _, taken := d.contribution(v.ID); taken {
		return errors.New("a contribution has the same identity")
	}
	return v.Contract.ValidateValue(v.Value)
}
