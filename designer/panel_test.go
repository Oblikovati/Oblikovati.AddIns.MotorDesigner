// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"math"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

func TestShowPanelSetsDockableWindowWithFooterAndPlacement(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	if _, err := e.ShowPanel(DefaultSpec()); err != nil {
		t.Fatalf("ShowPanel: %v", err)
	}
	if got := lastCall(h); got != wire.MethodDockableWindowsSet {
		t.Fatalf("last call = %q, want %q", got, wire.MethodDockableWindowsSet)
	}
	win, ok := h.lastWindow()
	if !ok {
		t.Fatal("expected recorded DockableWindowSpec")
	}
	if !win.Visible || win.Dock != types.DockRight {
		t.Errorf("ShowPanel window Visible=%v Dock=%v, want Visible=true DockRight", win.Visible, win.Dock)
	}
	if win.Placement == nil || win.Placement.Startup != types.StartupOnDemand || win.Placement.PreferredWidth != 320 {
		t.Errorf("Placement = %+v, want StartupOnDemand and PreferredWidth=320", win.Placement)
	}
	if win.Footer == nil || win.Footer.PrimaryLabel != "Generate Motor" || win.Footer.PrimaryCommandID != GenerateCommandID {
		t.Errorf("Footer primary = %+v, want Generate Motor -> %s", win.Footer, GenerateCommandID)
	}
	if win.Footer.SecondaryLabel != "Reset" || win.Footer.SecondaryCommandID != ResetCommandID {
		t.Errorf("Footer secondary = %+v, want Reset -> %s", win.Footer, ResetCommandID)
	}
}

func TestPanelControlsUseThreeAccordionsAndSegmentedTopology(t *testing.T) {
	controls, err := panelControls(DefaultSpec())
	if err != nil {
		t.Fatalf("panelControls: %v", err)
	}
	if len(controls) != 3 {
		t.Fatalf("top-level controls = %d, want 3 accordions", len(controls))
	}
	wantTitles := []string{
		"Topology & Requirements",
		"Magnetic Loading & Magnets",
		"2D Radial Cross-Section & Live Sizing",
	}
	for i, want := range wantTitles {
		if controls[i].Kind != types.PanelAccordion || controls[i].Title != want {
			t.Errorf("accordion[%d] = (%v, %q), want (PanelAccordion, %q)", i, controls[i].Kind, controls[i].Title, want)
		}
	}
	flat := flattenControls(controls)
	seg, ok := flat["type"]
	if !ok || seg.Kind != types.PanelSegmented || len(seg.Options) != 2 {
		t.Fatalf("topology segmented control = %+v (ok=%v)", seg, ok)
	}
	if seg.Options[0] != "Inrunner" || seg.Options[1] != "Outrunner" {
		t.Errorf("segmented options = %v, want [Inrunner Outrunner]", seg.Options)
	}
}

func TestPanelControlsReflectSpecUnitsAndReadouts(t *testing.T) {
	controls, err := panelControls(DefaultSpec())
	if err != nil {
		t.Fatalf("panelControls: %v", err)
	}
	joined := joinLabelsRecursive(controls)
	for _, want := range []string{
		"Rated Torque", "Rated Speed", "Poles", "Slots", "Stack Length",
		"Magnet Grade", "Airgap Length", "Pole Embrace", "Slot Profile",
		"Stator OD × Stack L", "Airgap Bore Ø", "Winding Factor (k_w1)", "Copper Fill / Power",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("panel labels missing %q; got: %s", want, joined)
		}
	}
	flat := flattenControls(controls)
	wantUnits := map[string]string{
		"torque": "N·m", "speed": "rpm", "stack_length": "mm",
		"airgap": "mm", "tooth_b": "T", "yoke_b": "T", "envelope": "mm",
	}
	for id, unit := range wantUnits {
		if got := flat[id].Unit; got != unit {
			t.Errorf("control %q Unit = %q, want %q", id, got, unit)
		}
	}
}

func TestFormHasStructuredInspectorWidgets(t *testing.T) {
	controls, err := panelControls(DefaultSpec())
	if err != nil {
		t.Fatalf("panelControls: %v", err)
	}
	kinds := map[types.PanelControlKind]int{}
	countKindsRecursive(controls, kinds)
	if kinds[types.PanelAccordion] != 3 {
		t.Errorf("accordions = %d, want 3", kinds[types.PanelAccordion])
	}
	if kinds[types.PanelSegmented] != 1 {
		t.Errorf("segmented controls = %d, want 1", kinds[types.PanelSegmented])
	}
	if kinds[types.PanelDropdown] < 3 {
		t.Errorf("dropdowns = %d, want >= 3", kinds[types.PanelDropdown])
	}
	if kinds[types.PanelValueEditor] < 8 {
		t.Errorf("value editors = %d, want >= 8", kinds[types.PanelValueEditor])
	}
	if kinds[types.PanelCanvas2D] != 1 {
		t.Errorf("canvas2d widgets = %d, want 1", kinds[types.PanelCanvas2D])
	}
	if kinds[types.PanelReadout] < 4 {
		t.Errorf("readout rows = %d, want >= 4", kinds[types.PanelReadout])
	}
}

func TestApplyControlWritesSpecAndStackLength(t *testing.T) {
	s := DefaultSpec()
	applyControl(&s, "poles", "14")
	applyControl(&s, "slots", "12")
	applyControl(&s, "slot_type", string(SlotRoundBottom))
	applyControl(&s, "magnet_mm", "5 mm")
	applyControl(&s, "type", "Outrunner")
	applyControl(&s, "magnet_arc", "0.7")
	applyControl(&s, "stack_length", "60 mm")
	applyControl(&s, "torque", "not-a-number")
	if s.Poles != 14 || s.Slots != 12 {
		t.Errorf("poles/slots = %d/%d, want 14/12", s.Poles, s.Slots)
	}
	if s.SlotType != SlotRoundBottom || s.MagnetMM != 5 || s.Type != Outrunner || s.MagnetArc != 0.7 {
		t.Errorf("unexpected edited spec: %+v", s)
	}
	if s.TorqueNm != DefaultSpec().TorqueNm {
		t.Errorf("invalid numeric input overwrote TorqueNm: got %g", s.TorqueNm)
	}
	d, err := Compute(s)
	if err != nil {
		t.Fatalf("Compute after stack_length edit: %v", err)
	}
	if math.Abs(d.StackLength-60.0) > 1e-6 {
		t.Errorf("computed StackLength = %.6f mm, want 60.0 mm", d.StackLength)
	}
}

func TestNotifyPanelEditUpdatesSpecAndPatchesLiveReadoutsAndSVG(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	ev := `{"type":"` + wire.EventPanelValueChanged + `","windowId":"` + PanelID + `","controlId":"poles","value":"14"}`
	e.Notify([]byte(ev))
	if got := e.Spec().Poles; got != 14 {
		t.Fatalf("after panel edit, spec poles = %d, want 14", got)
	}
	if !h.waitForPatches(1) {
		t.Fatal("expected dockableWindows.patchControls call after panel.valueChanged")
	}
	patch, _ := h.lastPatch()
	if patch.WindowId != PanelID {
		t.Errorf("patch WindowId = %q, want %q", patch.WindowId, PanelID)
	}
	byID := flattenControls(patch.Controls)
	canvas := byID[CrossSectionCanvasID]
	if canvas.Canvas == nil || canvas.Canvas.Kind != types.Canvas2DSchematicSVG {
		t.Fatalf("missing patched Canvas2DSchematicSVG: %+v", canvas)
	}
	if !strings.Contains(canvas.Canvas.SVG, "14-Pole") {
		t.Errorf("patched SVG did not reflect 14 poles: %s", canvas.Canvas.SVG)
	}
	if kw := byID["kw"].Value; kw == "" {
		t.Errorf("expected patched kw readout, got empty")
	}
}

func TestNotifyInvalidPanelEditPatchesErrorCallout(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	ev := `{"type":"` + wire.EventPanelValueChanged + `","windowId":"` + PanelID + `","controlId":"poles","value":"7"}`
	e.Notify([]byte(ev))
	if !h.waitForPatches(1) {
		t.Fatal("expected error callout patch on invalid pole count")
	}
	patch, _ := h.lastPatch()
	byID := flattenControls(patch.Controls)
	callout := byID["sizing_status"]
	if callout.Kind != types.PanelCallout || callout.CalloutSeverity != types.CalloutError {
		t.Errorf("callout = %+v, want PanelCallout with CalloutError", callout)
	}
}

func TestRegisterCommandsLauncherAndHeadlessSynthesis(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	if err := e.RegisterCommands(); err != nil {
		t.Fatalf("RegisterCommands: %v", err)
	}
	byID := map[string]wire.CreateCommandArgs{}
	for _, c := range h.commands {
		byID[c.ID] = c
	}
	show, ok := byID[ShowCommandID]
	if !ok || show.DisplayName != "Motor Designer" || show.ButtonStyle != types.LargeIconButton {
		t.Fatalf("show button missing/misconfigured: %+v", show)
	}
	if show.Tab != "Tools" || show.Category != "Electromechanical" || show.Ribbon != types.PartRibbon {
		t.Errorf("show placement = (%q, %q, %q), want (Part, Tools, Electromechanical)", show.Ribbon, show.Tab, show.Category)
	}
	if len(show.Ribbons) != 3 || !show.Placement.ShowsInRibbon() {
		t.Errorf("show Ribbons=%v Placement=%v, want 3 ribbons and ribbon-visible", show.Ribbons, show.Placement)
	}
	if !strings.Contains(show.IconSVG, `viewBox="0 0 32 32"`) {
		t.Errorf("show button must embed cmd-motor-designer-32.svg, got %q", show.IconSVG)
	}
	for _, id := range []string{
		GenerateCommandID, GenerateOutrunnerCommandID,
		GenerateParallelToothCommandID, GenerateOpenRectCommandID, GenerateRoundBottomCommandID,
	} {
		gen, exists := byID[id]
		if !exists {
			t.Fatalf("headless synthesis command %q was not registered", id)
		}
		if gen.Placement != types.PlacementHeadless || gen.Placement.ShowsInRibbon() {
			t.Errorf("command %q Placement = %v, want PlacementHeadless", id, gen.Placement)
		}
		if !strings.Contains(gen.IconSVG, `viewBox="0 0 16 16"`) {
			t.Errorf("command %q must embed ctl-generate-motor-16.svg", id)
		}
	}
	if rst, exists := byID[ResetCommandID]; !exists || rst.Placement.ShowsInRibbon() {
		t.Errorf("reset command misconfigured: %+v (exists=%v)", rst, exists)
	}
}

func TestSetupRegistersOnDemandHiddenPanelUntilLauncherInvoked(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	if err := e.Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !sawCall(h, wire.MethodCommandsCreate) || !sawCall(h, wire.MethodDockableWindowsSet) {
		t.Fatalf("Setup must register commands and register the dockable window")
	}
	win, ok := h.lastWindow()
	if !ok || win.Visible {
		t.Fatalf("Setup must NOT pop panel open eagerly; got Visible=%v", win.Visible)
	}
	if win.Placement == nil || win.Placement.Startup != types.StartupOnDemand {
		t.Errorf("Setup window startup = %+v, want StartupOnDemand", win.Placement)
	}
	e.Notify(commandStartedEvent(ShowCommandID))
	waitFor(func() bool {
		w, ok := h.lastWindow()
		return ok && w.Visible
	})
	if opened, _ := h.lastWindow(); !opened.Visible {
		t.Errorf("invoking %s should open the inspector (Visible=true)", ShowCommandID)
	}
}

func TestNotifyResetCommandRestoresDefaultSpec(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	custom := DefaultSpec()
	custom.Poles = 16
	custom.Type = Outrunner
	e.SetSpec(custom)
	e.Notify(commandStartedEvent(ResetCommandID))
	if got := e.Spec(); got != DefaultSpec() {
		t.Errorf("after Reset command, Spec = %+v, want DefaultSpec", got)
	}
	waitFor(func() bool {
		_, ok := h.lastWindow()
		return ok
	})
}

func TestNotifyHeadlessGenerateCommandTriggersGeneration(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent(GenerateCommandID))
	if !h.waitForDocs(4) {
		t.Fatalf("headless Generate command should have built the assembly; docs=%d", h.docCount())
	}
	waitForStatus(h)
}

func TestNotifyHeadlessGenerateOutrunnerForcesTopology(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	e.Notify(commandStartedEvent(GenerateOutrunnerCommandID))
	if !h.waitForDocs(4) {
		t.Fatalf("headless GenerateOutrunner did not complete; docs=%d", h.docCount())
	}
	waitForStatus(h)
	if expr, ok := h.paramExpression("slot_bottom_r"); !ok || expr != "bore_r - slot_depth" {
		t.Errorf("slot_bottom_r = %q (ok=%v), want outrunner formula \"bore_r - slot_depth\"", expr, ok)
	}
}

func TestHeadlessSlotTypeCommandsSelectProfile(t *testing.T) {
	cases := []struct {
		cmd     string
		present []string
		absent  []string
	}{
		{GenerateOpenRectCommandID, []string{"tooth_width"}, []string{"tip_chord", "tooth_angle"}},
		{GenerateParallelToothCommandID, []string{"tooth_width", "neck_r", "tip_chord"}, []string{"tooth_angle"}},
		{GenerateRoundBottomCommandID, []string{"tooth_angle", "neck_r", "tip_chord"}, []string{"tooth_width"}},
	}
	for _, c := range cases {
		t.Run(c.cmd, func(t *testing.T) {
			h := &fakeHost{}
			NewEngine(h).Notify(commandStartedEvent(c.cmd))
			if !h.waitForDocs(4) {
				t.Fatalf("headless %s did not complete; docs=%d", c.cmd, h.docCount())
			}
			waitForStatus(h)
			dimExprs := map[string]bool{}
			for _, d := range h.dimensions {
				dimExprs[d.Expression] = true
			}
			for _, want := range c.present {
				if !dimExprs[want] {
					t.Errorf("%s: no tooth dimension references %q; got %v", c.cmd, want, dimExprs)
				}
			}
			for _, no := range c.absent {
				if dimExprs[no] {
					t.Errorf("%s: unexpected dimension %q for this profile", c.cmd, no)
				}
			}
		})
	}
}

func TestNotifyGenerateRespectsTopologySegmentedEdit(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	e.Notify(typeDropdownEvent(Outrunner))
	_ = h.waitForPatches(1)
	e.Notify(generatePanelEvent())
	if !h.waitForDocs(4) {
		t.Fatalf("generation did not complete; docs=%d", h.docCount())
	}
	waitForStatus(h)
	expr, ok := h.paramExpression("slot_bottom_r")
	if !ok || expr != "bore_r - slot_depth" {
		t.Errorf("slot_bottom_r = %q (ok=%v), want outrunner formula \"bore_r - slot_depth\"", expr, ok)
	}
}

func TestNotifySurfacesGenerateSuccessAndFailureOnStatusBar(t *testing.T) {
	hOK := &fakeHost{}
	NewEngine(hOK).Notify(generatePanelEvent())
	if !hOK.waitForDocs(4) {
		t.Fatalf("generation did not complete; docs=%d", hOK.docCount())
	}
	waitForStatus(hOK)
	if msg := hOK.lastStatus(); !strings.Contains(msg, "generated") {
		t.Errorf("status should report success, got %q", msg)
	}

	hFail := &fakeHost{failOn: wire.MethodDocumentsCreate}
	NewEngine(hFail).Notify(generatePanelEvent())
	waitForStatus(hFail)
	if msg := hFail.lastStatus(); !strings.Contains(msg, "failed") {
		t.Errorf("status should report failure, got %q", msg)
	}
}

func TestNotifyIgnoresUnrelatedEvents(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	e.Notify([]byte(`{"type":"selection.changed","count":3}`))
	e.Notify([]byte(`not json`))
	time.Sleep(50 * time.Millisecond)
	if n := h.callCount(); n != 0 {
		t.Errorf("unrelated events must not drive the host, saw %d calls", n)
	}
}

func generatePanelEvent() []byte {
	return []byte(`{"type":"` + wire.EventPanelValueChanged + `","windowId":"` + PanelID +
		`","controlId":"` + generateControlID + `","value":""}`)
}

func typeDropdownEvent(t MotorType) []byte {
	return []byte(`{"type":"` + wire.EventPanelValueChanged + `","windowId":"` + PanelID +
		`","controlId":"type","value":"` + string(t) + `"}`)
}

func commandStartedEvent(id string) []byte {
	return []byte(`{"type":"` + wire.EventCommandStarted + `","command":"` + id + `"}`)
}

func sawCall(h *fakeHost, method string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range h.calls {
		if m == method {
			return true
		}
	}
	return false
}

func waitForStatus(h *fakeHost) {
	for i := 0; i < 200; i++ {
		if h.lastStatus() != "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func lastCall(h *fakeHost) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.calls) == 0 {
		return ""
	}
	return h.calls[len(h.calls)-1]
}

func flattenControls(controls []wire.PanelControlSpec) map[string]wire.PanelControlSpec {
	out := map[string]wire.PanelControlSpec{}
	var walk func([]wire.PanelControlSpec)
	walk = func(items []wire.PanelControlSpec) {
		for _, c := range items {
			if c.ID != "" {
				out[c.ID] = c
			}
			walk(c.Children)
		}
	}
	walk(controls)
	return out
}

func countKindsRecursive(controls []wire.PanelControlSpec, counts map[types.PanelControlKind]int) {
	for _, c := range controls {
		counts[c.Kind]++
		countKindsRecursive(c.Children, counts)
	}
}

func joinLabelsRecursive(controls []wire.PanelControlSpec) string {
	var b strings.Builder
	var walk func([]wire.PanelControlSpec)
	walk = func(items []wire.PanelControlSpec) {
		for _, c := range items {
			if c.Title != "" {
				b.WriteString(c.Title + " | ")
			}
			if c.Text != "" {
				b.WriteString(c.Text + " | ")
			}
			walk(c.Children)
		}
	}
	walk(controls)
	return b.String()
}
