// SPDX-License-Identifier: GPL-2.0-only

package designer

import (
	"encoding/json"
	"fmt"

	"oblikovati.org/api/types"
)

// MotorSpecSet is the attribute-set name the add-in stamps on generated Motor documents to
// mark them and carry their design + electromagnetic CAE metadata. A document carrying spec
// under this set is a motor-designer assembly that can be rebuilt from its stored Spec.
const MotorSpecSet = "com.oblikovati.motor-designer"

// specAttr is the attribute name under MotorSpecSet holding the JSON-serialized Spec (the full
// design, stamped on the assembly — the form repopulates from it when the assembly is opened).
const specAttr = "spec"

// memberAttr marks EVERY document the add-in generated (parts + assembly), so a regenerate can
// find and close the whole previous motor instead of colliding on its document names.
const memberAttr = "member"

// Electromagnetic attribute keys stamped under [MotorSpecSet] on generated documents for
// downstream CAE (FEMMBridge / GetDP) handoff.
const (
	AttrTopology           = "topology"
	AttrComponentRole      = "component_role"
	AttrPoles              = "poles"
	AttrSlots              = "slots"
	AttrAirgapMM           = "airgap_mm"
	AttrStackLengthMM      = "stack_length_mm"
	AttrMagnetGrade        = "magnet_grade"
	AttrMagnetBrT          = "magnet_br_t"
	AttrMagnetHcjKAm       = "magnet_hcj_kam"
	AttrSteelGrade         = "steel_grade"
	AttrCurrentDensityAmm2 = "current_density_a_mm2"
	AttrElectricLoadAm     = "electric_loading_a_m"
	AttrWindingFactor      = "winding_factor"
)

// namedVariant pairs one attribute key under MotorSpecSet with its typed Variant payload.
type namedVariant struct {
	name  string
	value types.Variant
}

// markMotorMember stamps the member marker on a generated document.
func (e *Engine) markMotorMember(documentID uint64) error {
	_, err := e.api.Attributes().Set(documentID, MotorSpecSet, memberAttr, types.StringVariant("1"))
	return err
}

// isMotorMember reports whether a document carries the motor-member marker (part or assembly).
func (e *Engine) isMotorMember(documentID uint64) (bool, error) {
	res, err := e.api.Attributes().Get(documentID, MotorSpecSet, memberAttr)
	if err != nil {
		return false, err
	}
	return res.Found, nil
}

// saveSpec stamps the design Spec onto a document as a JSON attribute, so re-opening the
// assembly later (or another add-in session) can recover the exact inputs that built it.
// Storing the whole Spec as one JSON string keeps the attribute schema-stable as the Spec
// grows (no per-field attribute churn).
func (e *Engine) saveSpec(documentID uint64, s Spec) error {
	blob, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("marshal spec: %w", err)
	}
	_, err = e.api.Attributes().Set(documentID, MotorSpecSet, specAttr, types.StringVariant(string(blob)))
	if err != nil {
		return fmt.Errorf("save motor spec: %w", err)
	}
	return nil
}

// stampElectromagneticAttributes persists key electromagnetic parameters (poles, slots, airgap,
// magnet grade/Br, current density, electric loading) onto the assembly and component parts.
// Attribute calls are best-effort so minimal host fakes without attribute storage still pass.
func (e *Engine) stampElectromagneticAttributes(d *Design, res *GenerateResult) {
	e.stampCoreEMAttributes(res.AssemblyID, "assembly", d)
	e.stampAssemblyExcitationAttributes(res.AssemblyID, d)
	for _, comp := range []struct {
		docID uint64
		role  string
	}{
		{res.StatorDocID, "stator"},
		{res.RotorDocID, "rotor"},
		{res.MagnetDocID, "magnets"},
	} {
		e.stampCoreEMAttributes(comp.docID, comp.role, d)
	}
}

// stampCoreEMAttributes writes the core topology, slot/pole counts, airgap, magnet Br, and J.
func (e *Engine) stampCoreEMAttributes(docID uint64, role string, d *Design) {
	e.setBestEffortAttrs(docID, []namedVariant{
		{AttrComponentRole, types.StringVariant(role)},
		{AttrTopology, types.StringVariant(string(d.Spec.normType()))},
		{AttrPoles, types.IntegerVariant(int64(d.Spec.Poles))},
		{AttrSlots, types.IntegerVariant(int64(d.Spec.Slots))},
		{AttrAirgapMM, types.UnitVariant(d.Spec.AirgapMM, "mm")},
		{AttrStackLengthMM, types.UnitVariant(d.StackLength, "mm")},
		{AttrMagnetGrade, types.StringVariant(string(d.Spec.MagnetGrade))},
		{AttrMagnetBrT, types.UnitVariant(d.Magnet.Br, "T")},
		{AttrCurrentDensityAmm2, types.UnitVariant(defaultCurrentDensityAmm2, "A/mm^2")},
	})
}

// stampAssemblyExcitationAttributes writes coercivity, steel grade, and linear current loading.
func (e *Engine) stampAssemblyExcitationAttributes(docID uint64, d *Design) {
	e.setBestEffortAttrs(docID, []namedVariant{
		{AttrMagnetHcjKAm, types.UnitVariant(d.Magnet.HcjKAm, "kA/m")},
		{AttrSteelGrade, types.StringVariant(string(d.Spec.SteelGrade))},
		{AttrElectricLoadAm, types.UnitVariant(d.ElectricLoad, "A/m")},
		{AttrWindingFactor, types.DoubleVariant(d.WindingFactor)},
	})
}

// setBestEffortAttrs writes each attribute onto docID, ignoring transport errors on minimal fakes.
func (e *Engine) setBestEffortAttrs(docID uint64, attrs []namedVariant) {
	if docID == 0 {
		return
	}
	for _, a := range attrs {
		_, _ = e.api.Attributes().Set(docID, MotorSpecSet, a.name, a.value)
	}
}

// LoadSpec reads the design Spec previously stamped on a document, returning ok=false when
// the document is not a motor-designer assembly (no spec attribute).
//
//	spec, ok, err := eng.LoadSpec(docID)
func (e *Engine) LoadSpec(documentID uint64) (Spec, bool, error) {
	res, err := e.api.Attributes().Get(documentID, MotorSpecSet, specAttr)
	if err != nil {
		return Spec{}, false, fmt.Errorf("read motor spec: %w", err)
	}
	if !res.Found {
		return Spec{}, false, nil
	}
	str, ok := res.Attribute.Value.Str()
	if !ok {
		return Spec{}, false, fmt.Errorf("motor spec attribute is not a string (got %s)", res.Attribute.Value.Type())
	}
	var s Spec
	if err := json.Unmarshal([]byte(str), &s); err != nil {
		return Spec{}, false, fmt.Errorf("decode motor spec %q: %w", str, err)
	}
	return s, true, nil
}

// IsMotorAssembly reports whether a document carries the motor-designer attribute set — i.e.
// it was generated by this add-in.
//
//	ok, err := eng.IsMotorAssembly(docID)
func (e *Engine) IsMotorAssembly(documentID uint64) (bool, error) {
	_, ok, err := e.LoadSpec(documentID)
	return ok, err
}
