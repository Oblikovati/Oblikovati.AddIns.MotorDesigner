// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"fmt"
	"strconv"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// PanelID is the stable dockable-window id the add-in owns.
const PanelID = "com.oblikovati.motor-designer.panel"

// ShowCommandID is the single ribbon launcher command the add-in registers on Tools >
// Electromechanical to open the Motor Designer Right Dock inspector on demand.
const ShowCommandID = "MotorDesigner.Show"

// ResetCommandID is the panel-footer Secondary command that restores DefaultSpec.
const ResetCommandID = "MotorDesigner.Reset"

// CrossSectionCanvasID identifies the live 2D radial cross-section schematic control.
const CrossSectionCanvasID = "cross_section_canvas"

// Inspector default width in logical pixels (Tier 3 Right Dock budget).
const inspectorPreferredWidthPx = 320

// Legacy panel-action control IDs kept for script/event compatibility alongside Footer commands.
const (
	generateControlID = "generate"
	resetControlID    = "reset"
)

// Headless synthesis commands callable by scripts, MCP clients, and the pinned panel footer
// without adding extra buttons to the host ribbon.
const (
	GenerateCommandID              = "MotorDesigner.Generate"
	GenerateOutrunnerCommandID     = "MotorDesigner.GenerateOutrunner"
	GenerateParallelToothCommandID = "MotorDesigner.GenerateParallelTooth"
	GenerateOpenRectCommandID      = "MotorDesigner.GenerateOpenRectangular"
	GenerateRoundBottomCommandID   = "MotorDesigner.GenerateRoundBottom"
)

// slotTypeCommands maps each headless slot-profile command to the slot type it selects.
func slotTypeCommands() map[string]SlotType {
	return map[string]SlotType{
		GenerateParallelToothCommandID: SlotParallelTooth,
		GenerateOpenRectCommandID:      SlotOpenRectangular,
		GenerateRoundBottomCommandID:   SlotRoundBottom,
	}
}

// ShowPanel opens (or refreshes) the Motor Designer Right Dock inspector in visible state,
// seeded from Spec s and its live analytical cross-section.
//
//	_, err := eng.ShowPanel(designer.DefaultSpec())
func (e *Engine) ShowPanel(s Spec) (wire.OKResult, error) {
	win, err := buildWindowSpec(s, true)
	if err != nil {
		return wire.OKResult{}, err
	}
	return e.api.DockableWindows().Set(win)
}

// registerPanel registers the Right Dock inspector with StartupOnDemand and Visible=false so
// the window appears in View > Windows without popping open eagerly on cold startup.
func (e *Engine) registerPanel(s Spec) (wire.OKResult, error) {
	win, err := buildWindowSpec(s, false)
	if err != nil {
		return wire.OKResult{}, err
	}
	return e.api.DockableWindows().Set(win)
}

// buildWindowSpec assembles the Tier 3 Right Dock inspector specification with StartupOnDemand
// placement, three collapsible accordions, and a pinned Generate/Reset footer.
func buildWindowSpec(s Spec, visible bool) (wire.DockableWindowSpec, error) {
	controls, err := panelControls(s)
	if err != nil {
		return wire.DockableWindowSpec{}, err
	}
	return wire.DockableWindowSpec{
		ID:        PanelID,
		Title:     "Motor Designer",
		IconSVG:   TopologyIconSVG(s.normType()),
		Dock:      types.DockRight,
		Visible:   visible,
		Placement: inspectorPlacement(),
		Controls:  controls,
		Footer:    inspectorFooter(),
	}, nil
}

// inspectorPlacement returns the StartupOnDemand Right Dock placement policy (320px width).
func inspectorPlacement() *wire.DockPlacementSpec {
	return &wire.DockPlacementSpec{
		Slot:           types.DockRight,
		Merge:          types.DockMergeTabbed,
		PreferredWidth: inspectorPreferredWidthPx,
		Startup:        types.StartupOnDemand,
	}
}

// inspectorFooter returns the pinned 44px footer bar with Primary Generate Motor and Reset.
func inspectorFooter() *wire.PanelFooterSpec {
	return &wire.PanelFooterSpec{
		PrimaryLabel:       "Generate Motor",
		PrimaryCommandID:   GenerateCommandID,
		SecondaryLabel:     "Reset",
		SecondaryCommandID: ResetCommandID,
	}
}

// panelControls builds the three collapsible PanelAccordion sections of the inspector.
func panelControls(s Spec) ([]wire.PanelControlSpec, error) {
	d, err := Compute(s)
	if err != nil {
		return nil, err
	}
	return []wire.PanelControlSpec{
		topologyAccordion(s),
		magneticAccordion(s),
		previewAccordion(d),
	}, nil
}

// topologyAccordion builds Accordion 1: Topology & Requirements.
func topologyAccordion(s Spec) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:  types.PanelAccordion,
		ID:    "acc_topology",
		Title: "Topology & Requirements",
		Children: []wire.PanelControlSpec{
			topologySegmentedControl(s),
			unitValueControl("torque", "Rated Torque", formatCompactFloat(s.TorqueNm), "N·m", "Continuous rated shaft torque."),
			unitValueControl("speed", "Rated Speed", formatCompactFloat(s.SpeedRPM), "rpm", "Nominal mechanical shaft speed."),
			integerStepControl("slots", "Slots", s.Slots, 3, 3, "Stator slot count Q (multiple of 3)."),
			integerStepControl("poles", "Poles", s.Poles, 2, 2, "Permanent-magnet pole count 2p (even integer >= 2)."),
			unitValueControl("stack_length", "Stack Length", fmt.Sprintf("%.1f", stackLengthMM(s)), "mm", "Active axial lamination stack length."),
		},
	}
}

// magneticAccordion builds Accordion 2: Magnetic Loading & Magnets.
func magneticAccordion(s Spec) wire.PanelControlSpec {
	children := magneticMaterialControls(s)
	children = append(children, magneticFluxAndSlotControls(s)...)
	return wire.PanelControlSpec{
		Kind:     types.PanelAccordion,
		ID:       "acc_magnetic",
		Title:    "Magnetic Loading & Magnets",
		Children: children,
	}
}

// magneticMaterialControls builds the magnet/steel grade, airgap, thickness, and pole-embrace rows.
func magneticMaterialControls(s Spec) []wire.PanelControlSpec {
	slider := client.PanelSlider("magnet_arc", "Pole Embrace", s.MagnetArc, 0.4, 1.0, 0.01)
	slider.Tooltip = "Magnet pole-arc to pole-pitch ratio (0.40–1.00)."
	return []wire.PanelControlSpec{
		dropdownControl("magnet_grade", "Magnet Grade", magnetGradeOptions, string(s.MagnetGrade), "Permanent-magnet material grade."),
		dropdownControl("steel_grade", "Core Steel", steelGradeOptions, string(s.SteelGrade), "Electrical-steel lamination grade."),
		unitValueControl("airgap", "Airgap Length", formatCompactFloat(s.AirgapMM), "mm", "Mechanical radial airgap clearance."),
		unitValueControl("magnet_mm", "Magnet Thickness", formatCompactFloat(s.MagnetMM), "mm", "Radial permanent-magnet thickness."),
		slider,
	}
}

// magneticFluxAndSlotControls builds the target flux-density inputs and stator slot profile rows.
func magneticFluxAndSlotControls(s Spec) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		unitValueControl("airgap_b", "Airgap Flux Density", formatCompactFloat(s.AirgapB), "T", "Target fundamental airgap flux density Bg."),
		unitValueControl("tooth_b", "Tooth Flux Density", formatCompactFloat(s.ToothB), "T", "Target peak stator tooth flux density Bt."),
		unitValueControl("yoke_b", "Yoke Flux Density", formatCompactFloat(s.YokeB), "T", "Target peak back-iron yoke flux density By."),
		dropdownControl("slot_type", "Slot Profile", slotTypeOptions, string(s.normSlotType()), "Stator slot cross-section profile."),
		unitValueControl("slot_open", "Slot Opening", formatCompactFloat(s.slotOpeningMM()), "mm", "Slot mouth width at the airgap."),
		unitValueControl("tooth_tip", "Tooth Tip Height", formatCompactFloat(s.toothTipHeightMM()), "mm", "Radial height of the semi-closed tooth shoe."),
	}
}

// previewAccordion builds Accordion 3: 2D Radial Cross-Section & Live Sizing.
func previewAccordion(d *Design) wire.PanelControlSpec {
	children := []wire.PanelControlSpec{crossSectionCanvasControl(d)}
	children = append(children, readoutControls(d)...)
	children = append(children, sizingCalloutControl(d, nil))
	return wire.PanelControlSpec{
		Kind:     types.PanelAccordion,
		ID:       "acc_preview",
		Title:    "2D Radial Cross-Section & Live Sizing",
		Children: children,
	}
}

// crossSectionCanvasControl wraps the live 2D radial cross-section SVG in a PanelCanvas2D widget.
func crossSectionCanvasControl(d *Design) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind: types.PanelCanvas2D,
		ID:   CrossSectionCanvasID,
		Text: "Radial Cross-Section",
		Canvas: &wire.PanelCanvas2DSpec{
			Kind:       types.Canvas2DSchematicSVG,
			Title:      "Radial Cross-Section",
			LockAspect: true,
			HeightPx:   200,
			SVG:        RenderCrossSectionSVG(d),
			Hotspots: []wire.CanvasCalloutHotspot{
				{ParameterID: "slots", ElementID: "stator-core"},
				{ParameterID: "poles", ElementID: "magnet-poles"},
				{ParameterID: "airgap", ElementID: "airgap-ring"},
			},
		},
	}
}

// readoutControls builds the live derived sizing PanelReadout rows.
func readoutControls(d *Design) []wire.PanelControlSpec {
	fillPct := int(defaultSlotFillFactor * 100)
	return []wire.PanelControlSpec{
		readoutRow("envelope", "Stator OD × Stack L", fmt.Sprintf("%.1f × %.1f", d.StatorOuterDia, d.StackLength), "mm"),
		readoutRow("bore", "Airgap Bore Ø", fmt.Sprintf("%.1f", d.BoreDiameter), "mm"),
		readoutRow("kw", "Winding Factor (k_w1)", fmt.Sprintf("%.3f%s", d.WindingFactor, windingNote(d)), ""),
		readoutRow("copper_fill", "Copper Fill / Power", fmt.Sprintf("%d%% · %.2f kW (%.1f mm²)", fillPct, ratedPowerKW(d.Spec), d.SlotAreaMM2), ""),
	}
}

// sizingCalloutControl builds the diagnostic callout banner reflecting winding balance or errors.
func sizingCalloutControl(d *Design, err error) wire.PanelControlSpec {
	if err != nil {
		return wire.PanelControlSpec{
			Kind: types.PanelCallout, ID: "sizing_status",
			CalloutSeverity: types.CalloutError, Text: err.Error(),
		}
	}
	if !d.WindingValid {
		return wire.PanelControlSpec{
			Kind: types.PanelCallout, ID: "sizing_status",
			CalloutSeverity: types.CalloutWarning,
			Text:            "Unbalanced slot/pole combination — fallback k_w1 = 0.866 applied.",
		}
	}
	return wire.PanelControlSpec{
		Kind: types.PanelCallout, ID: "sizing_status",
		CalloutSeverity: types.CalloutSuccess,
		Text:            "Balanced 3-phase winding ready for 3D synthesis.",
	}
}

// liveSizingPatch computes the incremental PatchControls slice for panel.valueChanged edits.
func liveSizingPatch(s Spec) []wire.PanelControlSpec {
	d, err := Compute(s)
	if err != nil {
		return []wire.PanelControlSpec{sizingCalloutControl(nil, err)}
	}
	patch := []wire.PanelControlSpec{crossSectionCanvasControl(d)}
	patch = append(patch, readoutControls(d)...)
	return append(patch, sizingCalloutControl(d, nil))
}

// topologySegmentedControl builds the Inrunner / Outrunner PanelSegmented selector.
func topologySegmentedControl(s Spec) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:    types.PanelSegmented,
		ID:      "type",
		Text:    "Topology",
		Options: motorTypeLabels,
		Value:   motorTypeLabel(s.normType()),
		Tooltip: "Select inner-rotor (Inrunner) or outer-rotor (Outrunner) radial arrangement.",
	}
}

// unitValueControl constructs a unit-annotated PanelValueEditor control.
func unitValueControl(id, text, value, unit, tooltip string) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind: types.PanelValueEditor, ID: id, Text: text,
		Value: value, Unit: unit, Tooltip: tooltip,
	}
}

// integerStepControl constructs an integer-stepped PanelValueEditor control.
func integerStepControl(id, text string, value int, minVal, step float64, tooltip string) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind: types.PanelValueEditor, ID: id, Text: text,
		Value: strconv.Itoa(value), Min: minVal, Step: step, Tooltip: tooltip,
	}
}

// dropdownControl constructs a PanelDropdown control with hover tooltip metadata.
func dropdownControl(id, text string, options []string, selected, tooltip string) wire.PanelControlSpec {
	ctrl := client.PanelDropdown(id, text, options, selected)
	ctrl.Tooltip = tooltip
	return ctrl
}

// readoutRow constructs a read-only 40/60 PanelReadout metric row.
func readoutRow(id, text, value, unit string) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind: types.PanelReadout, ID: id, Text: text, Value: value, Unit: unit,
	}
}

// windingNote appends an advisory tag when the slot/pole combination is unbalanced.
func windingNote(d *Design) string {
	if d.WindingValid {
		return ""
	}
	return " (unbalanced!)"
}
