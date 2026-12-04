// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"fmt"
	"math"
	"strings"
)

const (
	svgViewportSize = 200.0
	svgCenterCoord  = 100.0
	svgOuterRadius  = 86.0
)

// RenderCrossSectionSVG renders a Pure SVG 1.1 dual-theme 2D radial cross-section schematic
// of the sized stator laminations, slot windings, airgap, rotor iron, and alternating PM poles.
//
//	d, _ := designer.Compute(designer.DefaultSpec())
//	svg := designer.RenderCrossSectionSVG(d)
func RenderCrossSectionSVG(d *Design) string {
	cs := BuildCrossSection(d)
	l := resolveLayout(d)
	scale := svgScaleForLayout(l)
	var b strings.Builder
	writeSVGHeader(&b, d)
	writeStatorLayer(&b, cs, scale)
	writeSlotCoilsLayer(&b, d, l, scale)
	writeRotorLayer(&b, cs, scale)
	writeMagnetPolesLayer(&b, cs.Magnets, scale)
	writeAirgapOverlay(&b, l, scale)
	b.WriteString("</svg>")
	return b.String()
}

// svgScaleForLayout maps centimetre sketch radii onto the 200x200 SVG viewport.
func svgScaleForLayout(l layout) float64 {
	maxR := math.Max(l.statorYokeR, l.rotorYokeR)
	if maxR <= 0 {
		return 1
	}
	return svgOuterRadius / maxR
}

// writeSVGHeader writes the root Pure SVG 1.1 tag and accessible title/description metadata.
func writeSVGHeader(b *strings.Builder, d *Design) {
	topo := motorTypeLabel(d.Spec.normType())
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img" aria-label="%s %dS/%dP Radial Cross-Section">`,
		svgViewportSize, svgViewportSize, svgViewportSize, svgViewportSize, topo, d.Spec.Slots, d.Spec.Poles)
	fmt.Fprintf(b, `<title>%s %d-Slot %d-Pole Cross-Section</title>`, topo, d.Spec.Slots, d.Spec.Poles)
	fmt.Fprintf(b, `<desc>Stator OD %.1f mm, Bore %.1f mm, Airgap %.2f mm.</desc>`,
		d.StatorOuterDia, d.BoreDiameter, d.Spec.AirgapMM)
}

// writeStatorLayer writes the slotted stator iron lamination using an even-odd compound path.
func writeStatorLayer(b *strings.Builder, cs CrossSection, scale float64) {
	b.WriteString(`<g id="stator-core">`)
	fmt.Fprintf(b, `<path fill-rule="evenodd" d="%s %s" class="f-icon-body-front s-icon-body-stroke" fill="#9EA6B8" stroke="#181B22" stroke-width="1.0"/>`,
		closedSVGPath(cs.StatorOuter, scale), closedSVGPath(cs.StatorBore, scale))
	b.WriteString(`</g>`)
}

// writeSlotCoilsLayer draws one Amber copper winding marker centered in each stator slot.
func writeSlotCoilsLayer(b *strings.Builder, d *Design, l layout, scale float64) {
	b.WriteString(`<g id="slot-coils">`)
	step := 2 * math.Pi / float64(d.Spec.Slots)
	rMid := (l.toothTipR + l.slotBottomR) / 2
	coilR := math.Max(1.6, math.Min(4.2, math.Abs(l.slotBottomR-l.toothTipR)*scale*0.22))
	for i := 0; i < d.Spec.Slots; i++ {
		ang := (float64(i) + 0.5) * step
		cx := svgCenterCoord + rMid*math.Cos(ang)*scale
		cy := svgCenterCoord - rMid*math.Sin(ang)*scale
		fmt.Fprintf(b, `<circle cx="%.1f" cy="%.1f" r="%.1f" class="f-icon-surf-front" fill="#F59E0B"/>`, cx, cy, coilR)
	}
	b.WriteString(`</g>`)
}

// writeRotorLayer writes the smooth rotor back-iron annulus using an even-odd compound path.
func writeRotorLayer(b *strings.Builder, cs CrossSection, scale float64) {
	b.WriteString(`<g id="rotor-core">`)
	fmt.Fprintf(b, `<path fill-rule="evenodd" d="%s %s" class="f-icon-void-side s-icon-body-stroke" fill="#64748B" stroke="#181B22" stroke-width="1.0"/>`,
		closedSVGPath(cs.RotorOuter, scale), closedSVGPath(cs.RotorInner, scale))
	b.WriteString(`</g>`)
}

// writeMagnetPolesLayer draws alternating North (Coral) and South (Indigo) PM pole sectors.
func writeMagnetPolesLayer(b *strings.Builder, magnets [][]Point2, scale float64) {
	b.WriteString(`<g id="magnet-poles">`)
	for i, loop := range magnets {
		cls, hex := magnetPolePaint(i)
		fmt.Fprintf(b, `<path d="%s" class="%s s-icon-mod-stroke" fill="%s" stroke="#1D1840" stroke-width="0.9"/>`,
			closedSVGPath(loop, scale), cls, hex)
	}
	b.WriteString(`</g>`)
}

// magnetPolePaint alternates dual-theme semantic classes and fallback fills for N/S poles.
func magnetPolePaint(poleIndex int) (classAttr, fillHex string) {
	if poleIndex%2 == 0 {
		return "f-status-error", "#EF4444"
	}
	return "f-icon-mod-front", "#8172FA"
}

// writeAirgapOverlay writes the dashed airgap reference circle and central shaft axis marker.
func writeAirgapOverlay(b *strings.Builder, l layout, scale float64) {
	rGap := airgapMidRadiusCM(l) * scale
	b.WriteString(`<g id="airgap-ring">`)
	fmt.Fprintf(b, `<circle cx="%.0f" cy="%.0f" r="%.1f" fill="none" class="s-accent-selection-bright" stroke="#2DD4BF" stroke-width="0.9" stroke-dasharray="3,2"/>`,
		svgCenterCoord, svgCenterCoord, rGap)
	fmt.Fprintf(b, `<circle cx="%.0f" cy="%.0f" r="2.2" class="f-accent-selection-bright" fill="#2DD4BF"/>`,
		svgCenterCoord, svgCenterCoord)
	b.WriteString(`</g>`)
}

// airgapMidRadiusCM returns the midpoint radius [cm] between the stator tooth tip and magnet face.
func airgapMidRadiusCM(l layout) float64 {
	if l.teethFaceOut {
		return (l.toothTipR + l.magnetBackR) / 2
	}
	return (l.toothTipR + l.magnetTipR) / 2
}

// closedSVGPath serializes a 2D cm loop into an SVG path string in viewport coordinates.
func closedSVGPath(loop []Point2, scale float64) string {
	if len(loop) == 0 {
		return ""
	}
	var b strings.Builder
	for i, p := range loop {
		cmd := 'L'
		if i == 0 {
			cmd = 'M'
		}
		fmt.Fprintf(&b, "%c%.1f,%.1f", cmd, svgCenterCoord+p.X*scale, svgCenterCoord-p.Y*scale)
	}
	b.WriteByte('Z')
	return b.String()
}
