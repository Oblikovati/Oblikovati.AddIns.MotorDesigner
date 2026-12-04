// SPDX-License-Identifier: GPL-2.0-only

package designer

import "math"

// addToothProfile lays the stator tooth sketch for the design's selected slot type: an
// open-rectangular (parallel, no shoe), a parallel-tooth (parallel body + shoe), or a
// round-bottom (radial body + shoe). Each is fully constrained (DOF=0) and driven by the
// linked assembly parameters, and each works for both motor types via the role-based seeds and
// param names (the outrunner tooth root reaches stator_yoke_r so the join fuses to one shell).
func (e *Engine) addToothProfile(sk int, d *Design, l layout) error {
	switch d.Spec.normSlotType() {
	case SlotOpenRectangular:
		return e.addOpenRectTooth(sk, openRectToothSpec(l, d))
	case SlotRoundBottom:
		return e.addShoeTooth(sk, shoeToothSpec(l, d, true))
	default: // SlotParallelTooth
		return e.addShoeTooth(sk, shoeToothSpec(l, d, false))
	}
}

// toothRootR is the cm seed radius of the tooth root arc: the slot bottom for an inrunner, but
// the yoke INNER radius for an outrunner so the tooth overlaps the whole yoke ring and the
// boolean join fuses to one shell (mirrors toothRootParam, which names the same radius).
func toothRootR(l layout) float64 {
	if l.teethFaceOut {
		return l.statorYokeR
	}
	return l.slotBottomR
}

// openRectToothSpec builds the open-rectangular tooth spec for the layout, ordering the two
// arcs by radius (inner = smaller) so the profile winds correctly for both motor types and
// matching each arc to its driving parameter name.
func openRectToothSpec(l layout, d *Design) openRectTooth {
	tip, root := l.toothTipR, toothRootR(l)
	hw := mmToCM(d.ToothWidth) / 2
	if tip <= root { // inrunner: tip at the bore is the inner (smaller-radius) arc
		return openRectTooth{rInnerSeed: tip, rOuterSeed: root, halfWidthSeed: hw,
			rInnerParam: "tooth_tip_r", rOuterParam: toothRootParam(l), widthParam: "tooth_width"}
	}
	return openRectTooth{rInnerSeed: root, rOuterSeed: tip, halfWidthSeed: hw,
		rInnerParam: toothRootParam(l), rOuterParam: "tooth_tip_r", widthParam: "tooth_width"}
}

// shoeToothSpec builds the semi-closed (parallel-tooth / round-bottom) tooth spec: the tip,
// root and neck seed radii (neck offset from the tip toward the root, clamped to 90% of the
// tip→root span), the shoe and body half-angle seeds, and the driving parameter names.
func shoeToothSpec(l layout, d *Design, radial bool) shoeTooth {
	tip, root := l.toothTipR, toothRootR(l)
	dir := math.Copysign(1, root-tip)
	tipH := mmToCM(d.Spec.toothTipHeightMM())
	neck := tip + dir*math.Min(tipH, 0.9*math.Abs(root-tip))
	opening := mmToCM(d.Spec.slotOpeningMM())
	slotPitch := 2 * math.Pi / float64(d.Spec.Slots)
	shoeHalf := math.Max(slotPitch/2-math.Asin(math.Min(1, opening/(2*tip))), math.Pi/180)
	return shoeTooth{
		radial:        radial,
		tipSeed:       tip,
		rootSeed:      root,
		neckSeed:      neck,
		bodyHalfSeed:  l.toothFrac * math.Pi / float64(d.Spec.Slots),
		shoeHalfSeed:  shoeHalf,
		halfWidthSeed: mmToCM(d.ToothWidth) / 2,
		tipParam:      "tooth_tip_r",
		rootParam:     toothRootParam(l),
		neckParam:     "neck_r",
		tipChordParam: "tip_chord",
		bodyParam:     bodyParamName(radial),
	}
}

// bodyParamName is the body-size parameter for a slot profile: a constant angle for a radial
// (round-bottom) body, a constant width for a parallel body.
func bodyParamName(radial bool) string {
	if radial {
		return "tooth_angle"
	}
	return "tooth_width"
}
