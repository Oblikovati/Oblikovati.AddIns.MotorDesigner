// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

func TestManifestDeclaresInspectorTierAndV0168(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var m wire.AddInManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode manifest.json: %v", err)
	}
	if m.ID != "com.oblikovati.motor-designer" {
		t.Errorf("manifest ID = %q, want com.oblikovati.motor-designer", m.ID)
	}
	if m.UITier != types.UITierInspector {
		t.Errorf("manifest UITier = %q, want %q", m.UITier, types.UITierInspector)
	}
	if m.APICompat != "0.168" {
		t.Errorf("manifest APICompat = %q, want 0.168", m.APICompat)
	}
	if m.IconSVG != "icon.svg" {
		t.Errorf("manifest IconSVG = %q, want icon.svg", m.IconSVG)
	}
}

func TestApprovedSVGIconsAreValidPureSVG11(t *testing.T) {
	rootIcon, err := os.ReadFile(filepath.Join("..", "icon.svg"))
	if err != nil {
		t.Fatalf("read ../icon.svg: %v", err)
	}
	cases := []struct {
		name    string
		svg     string
		viewBox string
	}{
		{"icon.svg", string(rootIcon), "0 0 64 64"},
		{"cmd-motor-designer-32.svg", cmdMotorDesignerSVG, "0 0 32 32"},
		{"ctl-inrunner-16.svg", ctlInrunnerSVG, "0 0 16 16"},
		{"ctl-outrunner-16.svg", ctlOutrunnerSVG, "0 0 16 16"},
		{"ctl-generate-motor-16.svg", ctlGenerateMotorSVG, "0 0 16 16"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertPureSVG11(t, tc.svg, tc.viewBox)
		})
	}
}

func TestRenderCrossSectionSVGReflectsTopologySlotsAndPoles(t *testing.T) {
	baseSpec := DefaultSpec()
	baseDesign, err := Compute(baseSpec)
	if err != nil {
		t.Fatalf("Compute(base): %v", err)
	}
	svgBase := RenderCrossSectionSVG(baseDesign)
	assertPureSVG11(t, svgBase, "0 0 200 200")
	if got := strings.Count(svgBase, `class="f-icon-surf-front"`); got != baseSpec.Slots {
		t.Errorf("slot coil count = %d, want %d", got, baseSpec.Slots)
	}
	if got := strings.Count(svgBase, `s-icon-mod-stroke`); got != baseSpec.Poles {
		t.Errorf("magnet pole path count = %d, want %d", got, baseSpec.Poles)
	}

	altSpec := DefaultSpec()
	altSpec.Type = Outrunner
	altSpec.Slots = 18
	altSpec.Poles = 14
	altSpec.SlotType = SlotRoundBottom
	altDesign, err := Compute(altSpec)
	if err != nil {
		t.Fatalf("Compute(alt): %v", err)
	}
	svgAlt := RenderCrossSectionSVG(altDesign)
	assertPureSVG11(t, svgAlt, "0 0 200 200")
	if !strings.Contains(svgAlt, "Outrunner 18-Slot 14-Pole") {
		t.Errorf("outrunner SVG title mismatch: %s", svgAlt)
	}
	if got := strings.Count(svgAlt, `class="f-icon-surf-front"`); got != 18 {
		t.Errorf("outrunner slot coil count = %d, want 18", got)
	}
	if got := strings.Count(svgAlt, `s-icon-mod-stroke`); got != 14 {
		t.Errorf("outrunner magnet pole count = %d, want 14", got)
	}
}

func TestTopologyIconSVGAndUnbalancedWindingWarning(t *testing.T) {
	if TopologyIconSVG(Inrunner) != ctlInrunnerSVG {
		t.Error("TopologyIconSVG(Inrunner) did not return ctlInrunnerSVG")
	}
	if TopologyIconSVG(Outrunner) != ctlOutrunnerSVG {
		t.Error("TopologyIconSVG(Outrunner) did not return ctlOutrunnerSVG")
	}
	unbalanced := DefaultSpec()
	unbalanced.Slots = 12
	unbalanced.Poles = 12
	patch := liveSizingPatch(unbalanced)
	byID := flattenControls(patch)
	if byID["sizing_status"].CalloutSeverity != types.CalloutWarning {
		t.Errorf("unbalanced winding severity = %v, want CalloutWarning", byID["sizing_status"].CalloutSeverity)
	}
}

func assertPureSVG11(t *testing.T, rawSVG, wantViewBox string) {
	t.Helper()
	type svgRoot struct {
		XMLName xml.Name `xml:"svg"`
		ViewBox string   `xml:"viewBox,attr"`
	}
	var root svgRoot
	if err := xml.Unmarshal([]byte(rawSVG), &root); err != nil {
		t.Fatalf("invalid XML SVG: %v", err)
	}
	if root.ViewBox != wantViewBox {
		t.Errorf("viewBox = %q, want %q", root.ViewBox, wantViewBox)
	}
	for _, forbidden := range []string{"<style", "<script", "var(--"} {
		if strings.Contains(strings.ToLower(rawSVG), forbidden) {
			t.Errorf("SVG contains forbidden construct %q", forbidden)
		}
	}
}
