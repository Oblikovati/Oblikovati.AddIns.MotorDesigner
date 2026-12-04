// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"math"
	"testing"

	"oblikovati.org/api/wire"
)

// TestGenerateStampsSpecOnAssembly pins that Generate persists the design Spec onto the
// Motor assembly, so a re-opened motor is recognisable as a motor-designer assembly and its
// inputs are recoverable.
func TestGenerateStampsSpecOnAssembly(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	res, err := e.Generate(DefaultSpec())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	ok, err := e.IsMotorAssembly(res.AssemblyID)
	if err != nil {
		t.Fatalf("IsMotorAssembly: %v", err)
	}
	if !ok {
		t.Errorf("assembly %d should be recognised as a motor-designer assembly", res.AssemblyID)
	}
}

// TestSpecRoundTripsThroughAttributes pins that the persisted Spec reloads byte-for-byte,
// so a rebuild/adjust uses the exact inputs that built the motor (including the motor type).
func TestSpecRoundTripsThroughAttributes(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	want := DefaultSpec()
	want.Type = Outrunner
	want.Poles = 14
	want.Slots = 12
	res, err := e.Generate(want)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	got, ok, err := e.LoadSpec(res.AssemblyID)
	if err != nil || !ok {
		t.Fatalf("LoadSpec: ok=%v err=%v", ok, err)
	}
	if got != want {
		t.Errorf("spec round-trip mismatch:\n got %+v\nwant %+v", got, want)
	}
}

// TestLoadSpecOnNonMotorDocumentReportsAbsent pins that a document the add-in never stamped
// is not mistaken for a motor (no false rebuild offer).
func TestLoadSpecOnNonMotorDocumentReportsAbsent(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	_, ok, err := e.LoadSpec(999)
	if err != nil {
		t.Fatalf("LoadSpec: %v", err)
	}
	if ok {
		t.Errorf("an un-stamped document must not be recognised as a motor assembly")
	}
}

// attributeUnsupportedHost wraps fakeHost and rejects all attribute RPCs, simulating a minimal
// host fake that does not implement Document Attributes.
type attributeUnsupportedHost struct {
	inner *fakeHost
}

func (a *attributeUnsupportedHost) Call(method string, req []byte) ([]byte, error) {
	if method == wire.MethodAttributesSet || method == wire.MethodAttributesGet {
		return nil, errFake
	}
	return a.inner.Call(method, req)
}

func TestGenerateStampsElectromagneticMetadataAttributes(t *testing.T) {
	h := &fakeHost{}
	e := NewEngine(h)
	spec := DefaultSpec()
	res, err := e.Generate(spec)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	polesVar, ok := h.attrVariant(res.AssemblyID, MotorSpecSet, AttrPoles)
	if !ok {
		t.Fatal("missing poles attribute on assembly")
	}
	if poles, ok := polesVar.Integer(); !ok || poles != int64(spec.Poles) {
		t.Errorf("poles attribute = %d (ok=%v), want %d", poles, ok, spec.Poles)
	}
	slotsVar, _ := h.attrVariant(res.AssemblyID, MotorSpecSet, AttrSlots)
	if slots, ok := slotsVar.Integer(); !ok || slots != int64(spec.Slots) {
		t.Errorf("slots attribute = %d (ok=%v), want %d", slots, ok, spec.Slots)
	}
	brVar, _ := h.attrVariant(res.MagnetDocID, MotorSpecSet, AttrMagnetBrT)
	if br, ok := brVar.Double(); !ok || math.Abs(br-1.30) > 1e-6 {
		t.Errorf("magnet Br attribute on Magnets doc = %g (ok=%v), want 1.30 T", br, ok)
	}
	jVar, _ := h.attrVariant(res.StatorDocID, MotorSpecSet, AttrCurrentDensityAmm2)
	if j, ok := jVar.Double(); !ok || math.Abs(j-defaultCurrentDensityAmm2) > 1e-6 {
		t.Errorf("current density attribute on Stator doc = %g (ok=%v), want %g", j, ok, defaultCurrentDensityAmm2)
	}
	roleVar, _ := h.attrVariant(res.RotorDocID, MotorSpecSet, AttrComponentRole)
	if role, _ := roleVar.Str(); role != "rotor" {
		t.Errorf("rotor component_role = %q, want \"rotor\"", role)
	}
}

func TestGenerateGracefullyIgnoresUnsupportedAttributesFake(t *testing.T) {
	minimal := &attributeUnsupportedHost{inner: &fakeHost{}}
	res, err := NewEngine(minimal).Generate(DefaultSpec())
	if err != nil {
		t.Fatalf("Generate must succeed even when attributes RPC is unsupported: %v", err)
	}
	if res.AssemblyID == 0 || res.MagnetBodies != DefaultSpec().Poles {
		t.Errorf("unexpected GenerateResult under attribute-less fake: %+v", res)
	}
}
